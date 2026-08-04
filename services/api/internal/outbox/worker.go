package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

// Runner claims outbox events and dispatches provision/acct work.
type Runner struct {
	pool      *pgxpool.Pool
	provision *radiuswriter.Provisioner
	interval  time.Duration
	acctEvery time.Duration
	lastAcct  time.Time
}

// NewRunner constructs outbox Runner.
func NewRunner(pool *pgxpool.Pool, prov *radiuswriter.Provisioner) *Runner {
	return &Runner{pool: pool, provision: prov, interval: 2 * time.Second, acctEvery: 30 * time.Second}
}

// Run loops until context cancel.
func (r *Runner) Run(ctx context.Context) {
	t := time.NewTicker(r.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := r.claimOnce(ctx); err != nil {
				slog.Error("outbox claim", "error", err, "component", "worker")
			}
			if time.Since(r.lastAcct) >= r.acctEvery {
				if err := r.syncAcct(ctx); err != nil {
					slog.Error("acct sync", "error", err, "component", "worker")
				}
				r.lastAcct = time.Now()
			}
		}
	}
}

func (r *Runner) claimOnce(ctx context.Context) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var (
		id        uuid.UUID
		orgID     uuid.UUID
		eventType string
		payload   json.RawMessage
	)
	err = tx.QueryRow(ctx, `
		SELECT id, org_id, event_type, payload
		FROM outbox
		WHERE status = 'pending' AND next_attempt_at <= NOW()
		ORDER BY created_at
		FOR UPDATE SKIP LOCKED
		LIMIT 1
	`).Scan(&id, &orgID, &eventType, &payload)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE outbox SET status = 'processing', attempts = attempts + 1 WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	switch eventType {
	case "provision":
		var p struct {
			EntitlementID string `json:"entitlement_id"`
		}
		_ = json.Unmarshal(payload, &p)
		entID, err := uuid.Parse(p.EntitlementID)
		if err != nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'dead', last_error = $2 WHERE id = $1`, id, "bad entitlement_id")
			return nil
		}
		if err := r.provision.ProcessProvision(ctx, id, orgID, entID); err != nil {
			_, _ = r.pool.Exec(ctx, `
				UPDATE outbox SET status = 'pending', last_error = $2, next_attempt_at = NOW() + interval '10 seconds'
				WHERE id = $1
			`, id, err.Error())
			return err
		}
	default:
		_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'noop event' WHERE id = $1`, id)
	}
	return nil
}

// syncAcct updates session_bindings + bytes_used from radacct (PR-14).
func (r *Runner) syncAcct(ctx context.Context) error {
	rows, err := r.pool.Query(ctx, `
		SELECT sb.entitlement_id, sb.radius_username,
		       COALESCE(SUM(ra.acctinputoctets),0) + COALESCE(SUM(ra.acctoutputoctets),0) AS bytes,
		       MAX(ra.acctsessionid) FILTER (WHERE ra.acctstoptime IS NULL) AS sess
		FROM session_bindings sb
		JOIN entitlements e ON e.id = sb.entitlement_id AND e.status = 'active'
		LEFT JOIN radacct ra ON ra.username = sb.radius_username
		GROUP BY sb.entitlement_id, sb.radius_username
	`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var entID uuid.UUID
		var user string
		var bytes int64
		var sess *string
		if err := rows.Scan(&entID, &user, &bytes, &sess); err != nil {
			return err
		}
		_, _ = r.pool.Exec(ctx, `
			UPDATE entitlements SET bytes_used = $2, updated_at = NOW() WHERE id = $1
		`, entID, bytes)
		if sess != nil {
			_, _ = r.pool.Exec(ctx, `
				UPDATE session_bindings SET acct_session_id = $2, updated_at = NOW() WHERE entitlement_id = $1
			`, entID, *sess)
		}
		// threshold revoke
		var limit *int64
		_ = r.pool.QueryRow(ctx, `SELECT bytes_limit FROM entitlements WHERE id = $1`, entID).Scan(&limit)
		if limit != nil && *limit > 0 && bytes >= *limit {
			payload, _ := json.Marshal(map[string]string{"entitlement_id": entID.String()})
			var orgID uuid.UUID
			_ = r.pool.QueryRow(ctx, `SELECT org_id FROM entitlements WHERE id = $1`, entID).Scan(&orgID)
			_, _ = r.pool.Exec(ctx, `
				INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
				VALUES ($1, 'entitlement', $2, 'revoke', $3)
			`, orgID, entID, payload)
			_, _ = r.pool.Exec(ctx, `UPDATE entitlements SET status = 'expired', updated_at = NOW() WHERE id = $1`, entID)
		}
	}
	return rows.Err()
}
