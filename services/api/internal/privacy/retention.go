package privacy

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
)

const DefaultRetentionDays = 90

// stoppedRadacctBatch is the LIMIT in deleteStoppedRadacctSQL. PostgreSQL
// DELETE has no LIMIT, so the worker repeats the statement until a batch is
// shorter than this. Do not raise the FreeRADIUS SQL pool to make the
// deletes cheaper; the pool stays 24. If a run cannot keep up, shorten the
// sweep interval.
const stoppedRadacctBatch = 1000

// deleteStoppedRadacctSQL removes stopped rows older than 90 days. Open rows
// (acctstoptime IS NULL) stay. Durable commercial usage remains in
// entitlement_usage_sessions and entitlements.bytes_closed. This statement does
// not touch radcheck.
const deleteStoppedRadacctSQL = `
DELETE FROM radacct
WHERE ctid IN (
    SELECT ctid FROM radacct
    WHERE acctstoptime IS NOT NULL
      AND acctstoptime < now() - interval '90 days'
    LIMIT 1000
)`

// evidenceKeyMac is the audit_evidence_keys purpose for MAC pseudonymisation.
const evidenceKeyMac = "mac"

// SweepExpiredIdentifiers nulls MAC/Calling-Station-Id older than retentionDays.
// Before nulling radacct addresses it stores a keyed HMAC
// (callingstationid_hmac) so a disputed session stays linkable to a device
// without keeping the address itself — privacy by elimination, evidence by
// pseudonym.
func SweepExpiredIdentifiers(ctx context.Context, pool *pgxpool.Pool, retentionDays int) (int64, error) {
	if retentionDays < 1 {
		retentionDays = DefaultRetentionDays
	}
	var n int64
	tag, err := pool.Exec(ctx, `
		WITH k AS (SELECT key_hex FROM audit_evidence_keys WHERE purpose = $2)
		UPDATE radacct r
		SET callingstationid_hmac = encode(hmac(r.callingstationid::text, decode(k.key_hex, 'hex'), 'sha256'), 'hex'),
		    callingstationid = NULL
		FROM k
		WHERE r.acctstarttime < NOW() - ($1::int * interval '1 day')
		  AND r.callingstationid IS NOT NULL AND r.callingstationid <> ''
		  AND r.callingstationid_hmac IS NULL
	`, retentionDays, evidenceKeyMac)
	if err != nil {
		// The column arrives with migration 000047; on a not-yet-migrated
		// database fall back to the plain scrub rather than skipping privacy.
		slog.Warn("mac hmac scrub unavailable, falling back to plain null",
			"error", err, "component", "privacy")
		tag, err = pool.Exec(ctx, `
			UPDATE radacct SET callingstationid = NULL
			WHERE acctstarttime < NOW() - ($1::int * interval '1 day')
			  AND callingstationid IS NOT NULL AND callingstationid <> ''
		`, retentionDays)
		if err != nil {
			return 0, err
		}
	}
	n += tag.RowsAffected()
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

// DeleteStoppedRadacct deletes stopped radacct rows older than 90 days, in
// batches of 1000, until a batch is short. An open row has no stop time and
// is not deleted. radcheck is not modified.
func DeleteStoppedRadacct(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		tag, err := pool.Exec(ctx, deleteStoppedRadacctSQL)
		if err != nil {
			return total, err
		}
		n := tag.RowsAffected()
		total += n
		if n < stoppedRadacctBatch {
			return total, nil
		}
	}
}

// EnsureEvidenceKey returns the hex key for a pseudonymisation purpose,
// generating and persisting one on first use.
func EnsureEvidenceKey(ctx context.Context, pool *pgxpool.Pool, purpose string) (string, error) {
	var key string
	err := pool.QueryRow(ctx, `SELECT key_hex FROM audit_evidence_keys WHERE purpose = $1`, purpose).Scan(&key)
	if err == nil {
		return key, nil
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	gen := hex.EncodeToString(raw)
	if _, err := pool.Exec(ctx, `
		INSERT INTO audit_evidence_keys (purpose, key_hex) VALUES ($1, $2)
		ON CONFLICT (purpose) DO NOTHING
	`, purpose, gen); err != nil {
		return "", err
	}
	err = pool.QueryRow(ctx, `SELECT key_hex FROM audit_evidence_keys WHERE purpose = $1`, purpose).Scan(&key)
	return key, err
}

// EraseSubject removes phone/MAC personal data for one subscriber in an org
// (NDPA erasure). The actor is recorded so a rights request leaves evidence
// of who actioned it.
func EraseSubject(ctx context.Context, pool *pgxpool.Pool, orgID uuid.UUID, phone string, actorUserID uuid.UUID) (int64, error) {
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
		UPDATE radacct SET callingstationid = NULL, callingstationid_hmac = NULL
		WHERE username IN (
			SELECT radius_username FROM entitlements
			WHERE org_id = $1 AND (phone = $2 OR radius_username = $2)
		)
	`, orgID, phone)
	if err == nil {
		n += tag.RowsAffected()
	}
	auditlog.RecordStandalone(ctx, pool, auditlog.Event{
		OrgID:       &orgID,
		ActorUserID: &actorUserID,
		Action:      "privacy.erase",
		EntityType:  "organization",
		EntityID:    &orgID,
		Metadata:    map[string]any{"phone_len": len(phone), "rows_cleared": n},
	})
	return n, nil
}
