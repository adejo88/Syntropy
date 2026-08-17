package privacy

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const DefaultRetentionDays = 90

// SweepExpiredIdentifiers nulls MAC/Calling-Station-Id older than retentionDays.
func SweepExpiredIdentifiers(ctx context.Context, pool *pgxpool.Pool, retentionDays int) (int64, error) {
	if retentionDays < 1 {
		retentionDays = DefaultRetentionDays
	}
	var n int64
	tag, err := pool.Exec(ctx, `
		UPDATE radacct SET callingstationid = NULL
		WHERE acctstarttime < NOW() - ($1::int * interval '1 day')
		  AND callingstationid IS NOT NULL AND callingstationid <> ''
	`, retentionDays)
	if err == nil {
		n += tag.RowsAffected()
	}
	tag, err = pool.Exec(ctx, `
		UPDATE session_bindings SET mac_address = NULL
		WHERE updated_at < NOW() - ($1::int * interval '1 day')
		  AND mac_address IS NOT NULL
	`, retentionDays)
	if err != nil {
		return n, err
	}
	return n + tag.RowsAffected(), nil
}

// EraseSubject removes phone/MAC personal data for one subscriber in an org (NDPA erasure).
func EraseSubject(ctx context.Context, pool *pgxpool.Pool, orgID uuid.UUID, phone string) (int64, error) {
	phone = strings.TrimSpace(phone)
	if orgID == uuid.Nil || phone == "" {
		return 0, nil
	}
	var n int64
	tag, err := pool.Exec(ctx, `
		UPDATE entitlements SET phone = NULL, updated_at = NOW()
		WHERE org_id = $1 AND phone = $2
	`, orgID, phone)
	if err != nil {
		return 0, err
	}
	n += tag.RowsAffected()
	tag, err = pool.Exec(ctx, `
		UPDATE radacct SET callingstationid = NULL
		WHERE username IN (
			SELECT radius_username FROM entitlements
			WHERE org_id = $1 AND (phone = $2 OR radius_username = $2)
		)
	`, orgID, phone)
	if err == nil {
		n += tag.RowsAffected()
	}
	_, _ = pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1, 'user', 'privacy.erase', 'organization', $1, jsonb_build_object('phone_len', $2::int))
	`, orgID, len(phone))
	return n, nil
}
