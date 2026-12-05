package agents

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

// IssuedReplacement is the support-safe result of minting a linked voucher.
// The plaintext code is never returned.
type IssuedReplacement struct {
	ID       uuid.UUID
	CodeHint string
}

// InsertLinkedReplacement mints one unused voucher matching the original
// package snapshot and price. The original row is left for the caller to void
// and link. The plaintext code is encrypted when KMS is configured and is
// never returned to support.
func (s *Service) InsertLinkedReplacement(ctx context.Context, tx pgx.Tx, orgID, originalID, actor uuid.UUID) (IssuedReplacement, error) {
	var snap json.RawMessage
	var price int64
	var maxRedemptions int
	var expiresAt, redeemBy any
	var kind string
	err := tx.QueryRow(ctx, `
		SELECT package_snapshot, price_kobo, COALESCE(max_redemptions,1), expires_at, redeem_by, COALESCE(kind,'random')
		FROM vouchers WHERE id=$1 AND org_id=$2
		FOR UPDATE
	`, originalID, orgID).Scan(&snap, &price, &maxRedemptions, &expiresAt, &redeemBy, &kind)
	if err != nil {
		return IssuedReplacement{}, err
	}

	code, err := randomCode(10)
	if err != nil {
		return IssuedReplacement{}, err
	}
	norm := radiuswriter.NormalizeVoucherCode(code)
	grouped := radiuswriter.GroupVoucherCode(norm)
	sum, err := s.hashCode(orgID, norm)
	if err != nil {
		return IssuedReplacement{}, err
	}
	hint := CodeHint(grouped)
	var env kms.Envelope
	if s.kms != nil {
		env, err = s.kms.Encrypt([]byte(grouped), kms.AAD(orgID, kms.PurposeVoucher))
		if err != nil {
			return IssuedReplacement{}, err
		}
	}

	var id uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO vouchers (
			org_id, code_hash, code_hash_keyed, code_hint, package_snapshot, price_kobo,
			expires_at, redeem_by, kind, max_redemptions, replaces_voucher_id, note,
			code_ciphertext, code_dek_wrapped, code_kms_key_id, code_key_version
		) VALUES ($1,$2,true,$3,$4,$5,$6,$7,$8,$9,$10,'support replacement',$11,$12,$13,$14)
		RETURNING id
	`, orgID, sum, hint, snap, price, expiresAt, redeemBy, kind, maxRedemptions, originalID,
		nullBytes(env.Ciphertext), nullBytes(env.DEKWrapped), nullStr(env.KeyID), nullInt(env.KeyVersion),
	).Scan(&id); err != nil {
		return IssuedReplacement{}, err
	}

	if err := auditlog.Record(ctx, tx, auditlog.Event{
		OrgID:       &orgID,
		ActorUserID: &actor,
		ActorType:   auditlog.ActorUser,
		Action:      "voucher.replace_issue",
		EntityType:  "voucher",
		EntityID:    &id,
		Metadata: map[string]any{
			"replaces_voucher_id": originalID,
			"code_hint":           hint,
			"price_kobo":          price,
		},
	}); err != nil {
		return IssuedReplacement{}, err
	}
	return IssuedReplacement{ID: id, CodeHint: hint}, nil
}
