package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrForbidden = errors.New("forbidden")
)

// LiveSession is an active entitlement binding optionally joined to radacct.
type LiveSession struct {
	EntitlementID  uuid.UUID  `json:"entitlement_id"`
	RadiusUsername string     `json:"radius_username"`
	DisplayName    string     `json:"display_name"`
	PackageName    string     `json:"package_name,omitempty"`
	MacAddress     *string    `json:"mac_address,omitempty"`
	FramedIP       *string    `json:"framed_ip,omitempty"`
	NasIdentifier  *string    `json:"nas_identifier,omitempty"`
	AcctSessionID  *string    `json:"acct_session_id,omitempty"`
	Phone          *string    `json:"phone,omitempty"`
	ServiceType    string     `json:"service_type"`
	Source         string     `json:"source,omitempty"`
	Status         string     `json:"status"`
	ExpiresAt      time.Time  `json:"expires_at"`
	BytesUsed      int64      `json:"bytes_used"`
	BytesLimit     *int64     `json:"bytes_limit,omitempty"`
	RouterName     *string    `json:"router_name,omitempty"`
	SiteName       *string    `json:"site_name,omitempty"`
	SiteID         *uuid.UUID `json:"site_id,omitempty"`
	SessionTimeSec *int64     `json:"session_time_sec,omitempty"`
	// InputOctets is RADIUS Acct-Input-Octets: octets the access point received from the device (upload).
	InputOctets *int64 `json:"input_octets,omitempty"`
	// OutputOctets is RADIUS Acct-Output-Octets: octets the access point sent to the device (download).
	OutputOctets  *int64     `json:"output_octets,omitempty"`
	TotalOctets   int64      `json:"total_octets"`
	Online        bool       `json:"online"`
	AcctStartTime *time.Time `json:"acct_start_time,omitempty"`
	VoucherCode   *string    `json:"voucher_code,omitempty"`
}

// Service lists sessions and enqueues CoA disconnects.
type Service struct {
	pool *pgxpool.Pool
}

// NewService constructs sessions Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// ListActive returns active/grace entitlements with live radacct stats when present.
// Also surfaces open radacct rows for the org so "online" is trustworthy.
func (s *Service) ListActive(ctx context.Context, orgID uuid.UUID) ([]LiveSession, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT
			e.id,
			COALESCE(sb.radius_username, COALESCE(e.pppoe_username, '')),
			e.package_snapshot->>'name',
			COALESCE(sb.mac_address::text, ra.callingstationid),
			COALESCE(host(sb.framed_ip), host(ra.framedipaddress)),
			sb.nas_identifier,
			COALESCE(sb.acct_session_id, ra.acctsessionid),
			e.phone,
			e.service_type,
			e.source,
			e.status,
			e.expires_at,
			GREATEST(e.bytes_used, COALESCE(ra.acctinputoctets,0) + COALESCE(ra.acctoutputoctets,0)),
			e.bytes_limit,
			r.name,
			si.name,
			si.id,
			ra.acctsessiontime,
			ra.acctinputoctets,
			ra.acctoutputoctets,
			(ra.radacctid IS NOT NULL) AS online,
			ra.acctstarttime,
			`+voucherHintSelect+`
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		LEFT JOIN routers r ON r.id = COALESCE(sb.nas_id, e.router_id)
		LEFT JOIN sites si ON si.id = COALESCE(e.site_id, r.site_id)
		LEFT JOIN LATERAL (
			SELECT radacctid, acctsessionid, acctsessiontime, acctinputoctets, acctoutputoctets,
			       framedipaddress, callingstationid, acctstarttime
			FROM radacct
			WHERE username = COALESCE(NULLIF(sb.radius_username,''), NULLIF(e.pppoe_username,''), '')
			  AND acctstoptime IS NULL
			ORDER BY acctstarttime DESC NULLS LAST
			LIMIT 1
		) ra ON true
		WHERE e.org_id = $1
		  AND e.status IN ('active', 'grace', 'pending_fulfillment')
		ORDER BY online DESC, e.expires_at ASC
		LIMIT 500
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []LiveSession
	seen := map[uuid.UUID]bool{}
	for rows.Next() {
		var ls LiveSession
		var online bool
		var pkg *string
		if err := rows.Scan(
			&ls.EntitlementID,
			&ls.RadiusUsername,
			&pkg,
			&ls.MacAddress,
			&ls.FramedIP,
			&ls.NasIdentifier,
			&ls.AcctSessionID,
			&ls.Phone,
			&ls.ServiceType,
			&ls.Source,
			&ls.Status,
			&ls.ExpiresAt,
			&ls.BytesUsed,
			&ls.BytesLimit,
			&ls.RouterName,
			&ls.SiteName,
			&ls.SiteID,
			&ls.SessionTimeSec,
			&ls.InputOctets,
			&ls.OutputOctets,
			&online,
			&ls.AcctStartTime,
			&ls.VoucherCode,
		); err != nil {
			return nil, err
		}
		if pkg != nil {
			ls.PackageName = *pkg
		}
		ls.Online = online
		var in, outb int64
		if ls.InputOctets != nil {
			in = *ls.InputOctets
		}
		if ls.OutputOctets != nil {
			outb = *ls.OutputOctets
		}
		if in+outb > ls.TotalOctets {
			ls.TotalOctets = in + outb
		}
		if ls.TotalOctets == 0 {
			ls.TotalOctets = ls.BytesUsed
		}
		ls.DisplayName = sessionDisplay(ls)
		seen[ls.EntitlementID] = true
		out = append(out, ls)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Also pull any open radacct sessions for this org not already listed
	// (edge case: binding missing but radacct username still maps via entitlement).
	extra, err := s.pool.Query(ctx, `
		SELECT e.id, ra.username, e.package_snapshot->>'name',
		       ra.callingstationid, host(ra.framedipaddress), sb.nas_identifier, ra.acctsessionid,
		       e.phone, e.service_type, e.source, e.status, e.expires_at,
		       COALESCE(ra.acctinputoctets,0)+COALESCE(ra.acctoutputoctets,0),
		       e.bytes_limit, r.name, si.name, si.id,
		       ra.acctsessiontime, ra.acctinputoctets, ra.acctoutputoctets, ra.acctstarttime,
		       `+voucherHintSelect+`
		FROM radacct ra
		JOIN session_bindings sb ON sb.radius_username = ra.username
		JOIN entitlements e ON e.id = sb.entitlement_id AND e.org_id = $1
		LEFT JOIN routers r ON r.id = COALESCE(sb.nas_id, e.router_id)
		LEFT JOIN sites si ON si.id = COALESCE(e.site_id, r.site_id)
		WHERE ra.acctstoptime IS NULL
		ORDER BY ra.acctstarttime DESC NULLS LAST
		LIMIT 200
	`, orgID)
	if err != nil {
		return out, nil // best-effort
	}
	defer extra.Close()
	for extra.Next() {
		var ls LiveSession
		var pkg *string
		if err := extra.Scan(
			&ls.EntitlementID, &ls.RadiusUsername, &pkg,
			&ls.MacAddress, &ls.FramedIP, &ls.NasIdentifier, &ls.AcctSessionID,
			&ls.Phone, &ls.ServiceType, &ls.Source, &ls.Status, &ls.ExpiresAt,
			&ls.BytesUsed, &ls.BytesLimit, &ls.RouterName, &ls.SiteName, &ls.SiteID,
			&ls.SessionTimeSec, &ls.InputOctets, &ls.OutputOctets, &ls.AcctStartTime, &ls.VoucherCode,
		); err != nil {
			continue
		}
		if seen[ls.EntitlementID] {
			// Upgrade existing row to online if we found open acct
			for i := range out {
				if out[i].EntitlementID == ls.EntitlementID && !out[i].Online {
					out[i].Online = true
					out[i].SessionTimeSec = ls.SessionTimeSec
					out[i].InputOctets = ls.InputOctets
					out[i].OutputOctets = ls.OutputOctets
					out[i].AcctStartTime = ls.AcctStartTime
					out[i].FramedIP = ls.FramedIP
					out[i].MacAddress = ls.MacAddress
					if out[i].VoucherCode == nil {
						out[i].VoucherCode = ls.VoucherCode
					}
					var in, outb int64
					if ls.InputOctets != nil {
						in = *ls.InputOctets
					}
					if ls.OutputOctets != nil {
						outb = *ls.OutputOctets
					}
					out[i].TotalOctets = in + outb
					out[i].BytesUsed = out[i].TotalOctets
				}
			}
			continue
		}
		if pkg != nil {
			ls.PackageName = *pkg
		}
		ls.Online = true
		var in, outb int64
		if ls.InputOctets != nil {
			in = *ls.InputOctets
		}
		if ls.OutputOctets != nil {
			outb = *ls.OutputOctets
		}
		ls.TotalOctets = in + outb
		ls.DisplayName = sessionDisplay(ls)
		seen[ls.EntitlementID] = true
		out = append(out, ls)
	}
	return out, nil
}

// voucherHintSelect is the masked code an operator can recognise. The full
// code is not stored in clear text after it is issued.
const voucherHintSelect = `(SELECT NULLIF(btrim(v.code_hint), '')
 FROM vouchers v
 WHERE v.org_id = e.org_id
   AND (v.redeemed_entitlement_id = e.id OR (e.source = 'voucher' AND e.source_id = v.id))
 ORDER BY (v.redeemed_entitlement_id = e.id) DESC, v.redeemed_at DESC NULLS LAST
 LIMIT 1)`

func sessionDisplay(ls LiveSession) string {
	if ls.Phone != nil && *ls.Phone != "" {
		return *ls.Phone
	}
	if u := strings.TrimSpace(ls.RadiusUsername); u != "" && !strings.HasPrefix(u, "e_") && !strings.HasPrefix(u, "p_") {
		return u
	}
	if ls.PackageName != "" {
		return ls.PackageName + " · " + friendlyUser(ls.RadiusUsername)
	}
	return friendlyUser(ls.RadiusUsername)
}

func friendlyUser(u string) string {
	u = strings.TrimSpace(u)
	if u == "" {
		return "Guest"
	}
	if strings.HasPrefix(u, "e_") && len(u) > 10 {
		return "Guest-" + u[2:10]
	}
	if strings.HasPrefix(u, "p_") && len(u) > 10 {
		return "PPPoE-" + u[2:10]
	}
	if len(u) > 18 {
		return u[:18] + "…"
	}
	return u
}

// Kick enqueues CoA disconnect. Paid entitlement stays active (use Revoke to cancel).
func (s *Service) Kick(ctx context.Context, orgID, entitlementID, actor uuid.UUID, role auth.Role, reason string) error {
	if !auth.CanWriteOrg(role) {
		return ErrForbidden
	}
	if reason == "" {
		reason = "admin_coa_kick"
	}

	var status string
	err := s.pool.QueryRow(ctx, `
		SELECT status FROM entitlements WHERE id = $1 AND org_id = $2
	`, entitlementID, orgID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	payload, _ := json.Marshal(map[string]any{
		"entitlement_id": entitlementID.String(),
		"reason":         reason,
	})

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
		VALUES ($1, 'entitlement', $2, 'coa_disconnect', $3)
	`, orgID, entitlementID, payload)
	if err != nil {
		return err
	}

	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1, $2, 'user', 'session.kick', 'entitlement', $3, $4::jsonb)
	`, orgID, actor, entitlementID, string(payload))

	return tx.Commit(ctx)
}
