package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/platformbilling"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

// VoucherUsage is accounting attached to a redeemed voucher.
type VoucherUsage struct {
	EntitlementID     *uuid.UUID `json:"entitlement_id,omitempty"`
	NetworkSessionID  string     `json:"network_session_id,omitempty"`
	Phone             *string    `json:"phone,omitempty"`
	CustomerID        *uuid.UUID `json:"customer_id,omitempty"`
	RouterName        *string    `json:"router_name,omitempty"`
	BytesUsed         int64      `json:"bytes_used"`
	BytesLimit        *int64     `json:"bytes_limit,omitempty"`
	EntitlementStatus string     `json:"entitlement_status,omitempty"`
	MacAddress        *string    `json:"mac_address,omitempty"`
	RedeemedAt        *time.Time `json:"redeemed_at,omitempty"`
	Redemptions       int        `json:"redemptions"`
	OpenSessions      int        `json:"open_sessions"`
	UsageAsOf         *time.Time `json:"usage_as_of,omitempty"`
}

// VoucherDetail is the admin voucher page payload (never includes full code).
type VoucherDetail struct {
	ID              uuid.UUID       `json:"id"`
	CodeHint        string          `json:"code_hint"`
	Kind            string          `json:"kind"`
	Status          string          `json:"status"`
	PriceKobo       int64           `json:"price_kobo"`
	PackageName     string          `json:"package_name"`
	PackageSnapshot json.RawMessage `json:"package_snapshot,omitempty"`
	BatchID         *uuid.UUID      `json:"batch_id,omitempty"`
	Note            *string         `json:"note,omitempty"`
	MaxRedemptions  int             `json:"max_redemptions"`
	RedemptionsUsed int             `json:"redemptions_used"`
	ExpiresAt       *time.Time      `json:"expires_at,omitempty"`
	RedeemBy        *time.Time      `json:"redeem_by,omitempty"`
	RedeemedAt      *time.Time      `json:"redeemed_at,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	Reprintable     bool            `json:"reprintable"`
	Format          json.RawMessage `json:"format,omitempty"`
	Usage           VoucherUsage    `json:"usage"`
	Grants          []VoucherUsage  `json:"grants"`
}

// IssueSpecial creates one vanity voucher with an operator-chosen code.
func (s *Service) IssueSpecial(ctx context.Context, orgID, packageID uuid.UUID, rawCode string, maxRedemptions int, note string, expiresAt *time.Time, byUser *uuid.UUID) (VoucherIssued, error) {
	norm := radiuswriter.NormalizeVoucherCode(rawCode)
	// AAA-05: NIST SP 800-63B §5.1.2.1 sets a 20-bit floor on look-up secrets.
	// This code is operator-chosen, not drawn from an alphabet, so it gets no
	// credit for 5 bits/char: someone types "2026" or "SUMMER". 8 characters
	// clears the floor even if every one is a digit (10^8 = 26.6 bits) and still
	// prints on a voucher. Random batch codes are a separate question — 13
	// Crockford chars do reach 65 bits — and they are rate limited anyway
	// (AAA-04), because operators reuse and print them.
	if len(norm) < 8 || len(norm) > 24 {
		return VoucherIssued{}, fmt.Errorf("%w: special code must be 8–24 letters or digits", ErrInvalidInput)
	}
	if maxRedemptions < 1 {
		maxRedemptions = 1
	}
	if maxRedemptions > 10000 {
		return VoucherIssued{}, fmt.Errorf("%w: max_redemptions too large", ErrInvalidInput)
	}
	if s.platformBilling {
		if err := platformbilling.Allow(ctx, s.pool, orgID, platformbilling.ActSell); err != nil {
			return VoucherIssued{}, err
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return VoucherIssued{}, err
	}
	defer tx.Rollback(ctx)

	var snap json.RawMessage
	var pkgPrice int64
	err = tx.QueryRow(ctx, `
		SELECT price_kobo, jsonb_build_object(
			'id', id, 'name', name, 'service_type', service_type,
			'price_kobo', price_kobo, 'list_price_kobo', price_kobo, 'duration_sec', duration_sec,
			'data_bytes', data_bytes, 'rate_limit', rate_limit, 'shared_users', shared_users,
			'fup_rate_limit', fup_rate_limit, 'fup_threshold_bytes', fup_threshold_bytes
		) FROM packages WHERE id=$1 AND org_id=$2
	`, packageID, orgID).Scan(&pkgPrice, &snap)
	if errors.Is(err, pgx.ErrNoRows) {
		return VoucherIssued{}, ErrPackageNotFound
	}
	if err != nil {
		return VoucherIssued{}, err
	}

	grouped := radiuswriter.GroupVoucherCode(norm)
	sum, err := s.hashCode(orgID, norm)
	if err != nil {
		return VoucherIssued{}, err
	}
	hint := CodeHint(grouped)
	var env kms.Envelope
	if s.kms != nil {
		env, err = s.kms.Encrypt([]byte(grouped), kms.AAD(orgID, kms.PurposeVoucher))
		if err != nil {
			return VoucherIssued{}, err
		}
	}

	var batchID uuid.UUID
	formatJSON, _ := json.Marshal(map[string]any{"kind": "special"})
	err = tx.QueryRow(ctx, `
		INSERT INTO voucher_batches (org_id, package_id, quantity, unit_price_kobo, total_debit_kobo, package_snapshot, code_format)
		VALUES ($1,$2,1,$3,$3,$4,$5::jsonb) RETURNING id
	`, orgID, packageID, pkgPrice, snap, formatJSON).Scan(&batchID)
	if err != nil {
		err = tx.QueryRow(ctx, `
			INSERT INTO voucher_batches (org_id, package_id, quantity, unit_price_kobo, total_debit_kobo, package_snapshot)
			VALUES ($1,$2,1,$3,$3,$4) RETURNING id
		`, orgID, packageID, pkgPrice, snap).Scan(&batchID)
	}
	if err != nil {
		return VoucherIssued{}, err
	}

	exp := time.Now().UTC().Add(90 * 24 * time.Hour)
	if expiresAt != nil {
		exp = expiresAt.UTC()
	}
	notePtr := strings.TrimSpace(note)
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO vouchers (
			org_id, code_hash, code_hash_keyed, code_hint, package_snapshot, price_kobo, batch_id, expires_at, redeem_by,
			code_ciphertext, code_dek_wrapped, code_kms_key_id, code_key_version,
			kind, max_redemptions, note
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$8,$9,$10,$11,$12,'special',$13, NULLIF($14,''))
		RETURNING id
	`, orgID, sum, true, hint, snap, pkgPrice, batchID, exp,
		nullBytes(env.Ciphertext), nullBytes(env.DEKWrapped), nullStr(env.KeyID), nullInt(env.KeyVersion),
		maxRedemptions, notePtr,
	).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate") {
			return VoucherIssued{}, ErrConflict
		}
		return VoucherIssued{}, err
	}
	// An operator-chosen code is the highest-abuse issuance path; its audit
	// row commits with the voucher.
	specialMeta := map[string]any{
		"package_id":      packageID,
		"max_redemptions": maxRedemptions,
		"code_hint":       hint,
		"batch_id":        batchID,
	}
	if notePtr != "" {
		specialMeta["note"] = notePtr
	}
	if expiresAt != nil {
		specialMeta["expires_at"] = exp.Format(time.RFC3339)
	}
	if err := auditlog.Record(ctx, tx, auditlog.Event{
		OrgID:        &orgID,
		ActorUserID:  byUser,
		ActorAgentID: nil,
		Action:       "voucher.special_issue",
		EntityType:   "voucher",
		EntityID:     &id,
		Metadata:     specialMeta,
	}); err != nil {
		return VoucherIssued{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return VoucherIssued{}, err
	}
	return VoucherIssued{ID: id, Code: grouped, CodeHint: hint, PriceKobo: pkgPrice}, nil
}

// VoidVoucher marks an unused voucher void.
func (s *Service) VoidVoucher(ctx context.Context, orgID, voucherID, byUser uuid.UUID, role auth.Role) error {
	if !auth.CanWriteOrg(role) {
		return ErrForbidden
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE vouchers SET status = 'void',
		    code_ciphertext=NULL, code_dek_wrapped=NULL, code_kms_key_id=NULL, code_key_version=NULL
		WHERE id = $1 AND org_id = $2 AND status = 'unused'
	`, voucherID, orgID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		// Another org's (or a missing) voucher is 404, not 409: only a voucher
		// this org owns can be "already used/voided".
		var exists bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vouchers WHERE id = $1 AND org_id = $2)`, voucherID, orgID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		return ErrConflict
	}
	s.recordAudit(ctx, auditlog.Event{
		OrgID:       &orgID,
		ActorUserID: &byUser,
		Action:      "voucher.void",
		EntityType:  "voucher",
		EntityID:    &voucherID,
	})
	return nil
}

// GetVoucher returns admin detail + usage. Full code is never included.
func (s *Service) GetVoucher(ctx context.Context, orgID, voucherID uuid.UUID) (VoucherDetail, error) {
	var d VoucherDetail
	var snap json.RawMessage
	var kind *string
	var maxR, used *int
	err := s.pool.QueryRow(ctx, `
		SELECT v.id, COALESCE(v.code_hint,''), COALESCE(v.kind,'random'), v.status, v.price_kobo,
		       v.package_snapshot, v.batch_id, v.note, COALESCE(v.max_redemptions,1), COALESCE(v.redemptions_used,0),
		       v.expires_at, v.redeem_by, v.redeemed_at, v.created_at,
		       (v.code_ciphertext IS NOT NULL AND octet_length(v.code_ciphertext) > 0),
		       b.code_format,
		       e.id, e.phone, e.customer_id, e.status,
		       sb.mac_address::text, r.name,
		       COALESCE(usage.bytes_used, 0), usage.bytes_limit,
		       COALESCE(usage.open_sessions, 0),
		       GREATEST(usage.usage_as_of, (
		           SELECT MAX(cp.last_observed_at) FROM entitlement_usage_sessions cp
		           JOIN entitlements ce ON ce.id=cp.entitlement_id
		           WHERE ce.org_id=v.org_id
		             AND (ce.id=v.redeemed_entitlement_id OR (ce.source='voucher' AND ce.source_id=v.id))
		       )),
		       CASE WHEN COALESCE(usage.open_sessions, 0) = 1 THEN
		       COALESCE((SELECT ra2.acctuniqueid FROM radacct ra2
		         WHERE ra2.username = e.radius_username AND ra2.acctstoptime IS NULL
		         ORDER BY ra2.acctstarttime DESC LIMIT 1), '')
		       END
		FROM vouchers v
		LEFT JOIN voucher_batches b ON b.id = v.batch_id
		LEFT JOIN entitlements e ON e.id = v.redeemed_entitlement_id
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		LEFT JOIN routers r ON r.id = e.router_id
		LEFT JOIN LATERAL (
			SELECT SUM(e2.bytes_closed + COALESCE(live.octets, 0))::bigint AS bytes_used,
			       CASE WHEN COUNT(*) FILTER (WHERE e2.bytes_limit IS NULL) > 0 THEN NULL
			            ELSE SUM(e2.bytes_limit)::bigint END AS bytes_limit,
			       COALESCE(SUM(live.open_sessions), 0)::int AS open_sessions,
			       MAX(live.usage_as_of) AS usage_as_of
			FROM entitlements e2
			LEFT JOIN LATERAL (
				SELECT SUM(COALESCE(ra.acctinputoctets, 0) + COALESCE(ra.acctoutputoctets, 0)) AS octets,
				       COUNT(*) AS open_sessions,
				       MAX(COALESCE(ra.acctupdatetime, ra.acctstarttime)) AS usage_as_of
				FROM radacct ra WHERE ra.username=e2.radius_username AND ra.acctstoptime IS NULL
			) live ON true
			WHERE e2.org_id = v.org_id
			  AND (e2.id = v.redeemed_entitlement_id OR (e2.source = 'voucher' AND e2.source_id = v.id))
		) usage ON true
		WHERE v.id = $1 AND v.org_id = $2
	`, voucherID, orgID).Scan(
		&d.ID, &d.CodeHint, &d.Kind, &d.Status, &d.PriceKobo,
		&snap, &d.BatchID, &d.Note, &d.MaxRedemptions, &d.RedemptionsUsed,
		&d.ExpiresAt, &d.RedeemBy, &d.RedeemedAt, &d.CreatedAt, &d.Reprintable, &d.Format,
		&d.Usage.EntitlementID, &d.Usage.Phone, &d.Usage.CustomerID,
		&d.Usage.EntitlementStatus, &d.Usage.MacAddress, &d.Usage.RouterName,
		&d.Usage.BytesUsed, &d.Usage.BytesLimit, &d.Usage.OpenSessions, &d.Usage.UsageAsOf,
		&d.Usage.NetworkSessionID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return VoucherDetail{}, ErrNotFound
	}
	if err != nil {
		// Fallback without customer_id / kind columns
		err = s.pool.QueryRow(ctx, `
			SELECT v.id, COALESCE(v.code_hint,''), v.status, v.price_kobo, v.package_snapshot,
			       v.batch_id, v.expires_at, v.redeemed_at, v.created_at,
			       (v.code_ciphertext IS NOT NULL AND octet_length(v.code_ciphertext) > 0)
			FROM vouchers v WHERE v.id=$1 AND v.org_id=$2
		`, voucherID, orgID).Scan(
			&d.ID, &d.CodeHint, &d.Status, &d.PriceKobo, &snap, &d.BatchID,
			&d.ExpiresAt, &d.RedeemedAt, &d.CreatedAt, &d.Reprintable,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return VoucherDetail{}, ErrNotFound
		}
		if err != nil {
			return VoucherDetail{}, err
		}
		d.Kind = "random"
		d.MaxRedemptions = 1
	}
	_ = kind
	_ = maxR
	_ = used
	d.PackageSnapshot = snap
	d.PackageName = snapshotName(snap)
	d.Usage.RedeemedAt = d.RedeemedAt
	d.Usage.Redemptions = d.RedemptionsUsed
	if d.Usage.Redemptions == 0 && d.Status == "redeemed" {
		d.Usage.Redemptions = 1
	}
	grants, err := s.voucherGrants(ctx, orgID, voucherID)
	if err != nil {
		return VoucherDetail{}, err
	}
	d.Grants = grants
	return d, nil
}

func (s *Service) voucherGrants(ctx context.Context, orgID, voucherID uuid.UUID) ([]VoucherUsage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT e.id, e.phone, e.customer_id,
		       e.bytes_closed + COALESCE(live.input_octets, 0) + COALESCE(live.output_octets, 0),
		       e.bytes_limit, e.status, sb.mac_address::text, r.name, e.created_at,
		       COALESCE(live.open_sessions, 0), GREATEST(live.usage_as_of, final.usage_as_of),
		       CASE WHEN COALESCE(live.open_sessions, 0) = 1 THEN
		           COALESCE((SELECT ra2.acctuniqueid FROM radacct ra2
		               WHERE ra2.username=e.radius_username AND ra2.acctstoptime IS NULL), '')
		       ELSE '' END
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id=e.id
		LEFT JOIN routers r ON r.id=e.router_id
		LEFT JOIN LATERAL (
			SELECT SUM(COALESCE(acctinputoctets, 0)) AS input_octets,
			       SUM(COALESCE(acctoutputoctets, 0)) AS output_octets,
			       COUNT(*) AS open_sessions,
			       MAX(COALESCE(acctupdatetime, acctstarttime)) AS usage_as_of
			FROM radacct
			WHERE username=e.radius_username AND acctstoptime IS NULL
		) live ON true
		LEFT JOIN LATERAL (
			SELECT MAX(last_observed_at) AS usage_as_of
			FROM entitlement_usage_sessions WHERE entitlement_id=e.id
		) final ON true
		WHERE e.org_id=$2 AND (
			e.id=(SELECT v.redeemed_entitlement_id FROM vouchers v WHERE v.id=$1 AND v.org_id=$2)
			OR (e.source='voucher' AND e.source_id=$1)
		)
		ORDER BY e.created_at DESC, e.id DESC
	`, voucherID, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := make([]VoucherUsage, 0)
	for rows.Next() {
		var grant VoucherUsage
		if err := rows.Scan(
			&grant.EntitlementID, &grant.Phone, &grant.CustomerID, &grant.BytesUsed,
			&grant.BytesLimit, &grant.EntitlementStatus, &grant.MacAddress,
			&grant.RouterName, &grant.RedeemedAt, &grant.OpenSessions,
			&grant.UsageAsOf, &grant.NetworkSessionID,
		); err != nil {
			return nil, err
		}
		grants = append(grants, grant)
	}
	return grants, rows.Err()
}
