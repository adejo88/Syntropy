// Package platformhealth writes component heartbeats for the console health
// page (FR-52). Everything here reads the database only: no RADIUS, CoA,
// router or tunnel traffic is generated.
package platformhealth

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/acctsync"
)

// Interval is how often a component reports.
const Interval = 30 * time.Second

// Report upserts one heartbeat row.
func Report(ctx context.Context, pool *pgxpool.Pool, component, status string, detail map[string]any, interval time.Duration) error {
	if detail == nil {
		detail = map[string]any{}
	}
	b, _ := json.Marshal(detail)
	_, err := pool.Exec(ctx, `SELECT syntropy_report_heartbeat($1, $2, $3::jsonb, $4)`, component, status, string(b), int(interval.Seconds()))
	return err
}

// ReportAPI writes the api heartbeat.
func ReportAPI(ctx context.Context, pool *pgxpool.Pool) error {
	return Report(ctx, pool, "api", "ok", nil, Interval)
}

// ReportWorker writes the worker, outbox, radius and wireguard rows from data
// already in the database.
func ReportWorker(ctx context.Context, pool *pgxpool.Pool) error {
	return ReportWorkerAccounting(ctx, pool, 0)
}

// ReportWorkerAccounting includes an accounting health snapshot in the worker
// heartbeat. freshAfter 0 uses the 150-second default.
func ReportWorkerAccounting(ctx context.Context, pool *pgxpool.Pool, freshAfter time.Duration) error {
	workerStatus := "ok"
	workerDetail := map[string]any{}
	if snap, err := acctsync.ReadSnapshot(ctx, pool, freshAfter); err == nil {
		workerDetail["missing_starts"] = snap.MissingStarts
		workerDetail["stale_open_sessions"] = snap.StaleOpenSessions
		workerDetail["usage_mismatches"] = snap.UsageMismatches
		workerDetail["counter_regressions"] = snap.CounterRegressions
		workerDetail["fresh_closed_sessions"] = snap.FreshClosedSessions
		workerDetail["dead_accounting_jobs"] = snap.DeadAccountingJobs
		workerDetail["sync_lag_seconds"] = snap.SyncLagSeconds
		alerts := acctsync.Evaluate(snap)
		if len(alerts) > 0 {
			workerDetail["alerts"] = alerts
			workerStatus = "degraded"
		}
	}
	if err := Report(ctx, pool, "worker", workerStatus, workerDetail, Interval); err != nil {
		return err
	}
	var pending, dead int64
	var oldest *float64
	if err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status = 'pending'),
			count(*) FILTER (WHERE status = 'dead'),
			EXTRACT(EPOCH FROM now() - min(created_at) FILTER (WHERE status = 'pending'))
		FROM outbox`).Scan(&pending, &dead, &oldest); err != nil {
		return err
	}
	st := "ok"
	if oldest != nil && *oldest > 900 {
		st = "degraded"
	}
	if err := Report(ctx, pool, "outbox", st, map[string]any{"pending": pending, "dead": dead, "oldest_pending_seconds": oldest}, Interval); err != nil {
		return err
	}
	var lastAuth, lastAcct *time.Time
	if err := pool.QueryRow(ctx, `SELECT (SELECT max(authdate) FROM radpostauth),
		(SELECT max(GREATEST(acctupdatetime, acctstarttime)) FROM radacct)`).Scan(&lastAuth, &lastAcct); err != nil {
		return err
	}
	if err := Report(ctx, pool, "radius", "ok", map[string]any{"last_auth_at": lastAuth, "last_acct_at": lastAcct}, Interval); err != nil {
		return err
	}
	var peers int64
	var latest *time.Time
	if err := pool.QueryRow(ctx, `SELECT count(*), max(last_handshake_at) FROM wg_peers`).Scan(&peers, &latest); err != nil {
		return err
	}
	return Report(ctx, pool, "wireguard", "ok", map[string]any{"peers": peers, "latest_handshake_at": latest}, Interval)
}

// Loop runs fn now and every Interval until ctx ends.
func Loop(ctx context.Context, name string, fn func(context.Context) error) {
	t := time.NewTicker(Interval)
	defer t.Stop()
	for {
		if err := fn(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("heartbeat", "component", name, "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
