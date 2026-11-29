// Package orgpurge removes tenant data 30 days after an org is deleted
// (FR-76). It runs in the worker as syntropy_worker; each org is purged in
// its own transaction by syntropy_purge_org, which is idempotent.
package orgpurge

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Result is one org's purge outcome.
type Result struct {
	OrgID   uuid.UUID
	Outcome string
}

// RunOnce purges up to limit due orgs. One failing org does not stop others.
func RunOnce(ctx context.Context, pool *pgxpool.Pool, limit int) ([]Result, error) {
	rows, err := pool.Query(ctx, `SELECT syntropy_purge_due_orgs($1)`, limit)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(ids))
	for _, id := range ids {
		var raw []byte
		if err := pool.QueryRow(ctx, `SELECT syntropy_purge_org($1)`, id).Scan(&raw); err != nil {
			slog.Error("org purge failed", "org_id", id, "err", err)
			out = append(out, Result{OrgID: id, Outcome: "error"})
			continue
		}
		var r struct {
			Outcome string `json:"outcome"`
		}
		_ = json.Unmarshal(raw, &r)
		slog.Info("org purge", "org_id", id, "outcome", r.Outcome)
		out = append(out, Result{OrgID: id, Outcome: r.Outcome})
	}
	return out, nil
}

// Loop runs RunOnce every interval until ctx ends.
func Loop(ctx context.Context, pool *pgxpool.Pool, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if _, err := RunOnce(ctx, pool, 10); err != nil && ctx.Err() == nil {
			slog.Error("org purge run failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
