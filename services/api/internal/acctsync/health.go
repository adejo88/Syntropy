package acctsync

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Health summarizes accounting conditions that require operator attention.
// Counts are evidence snapshots, not customer connection states.
type Health struct {
	MissingStarts       int `json:"missing_starts"`
	StaleOpenSessions   int `json:"stale_open_sessions"`
	UsageMismatches     int `json:"usage_mismatches"`
	CounterRegressions  int `json:"counter_regressions"`
	FreshClosedSessions int `json:"fresh_closed_sessions"`
}

func ReadHealth(ctx context.Context, pool *pgxpool.Pool, freshAfter time.Duration) (Health, error) {
	if freshAfter <= 0 {
		freshAfter = 150 * time.Second
	}
	var h Health
	err := pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM radpostauth pa
			 JOIN entitlements e ON e.radius_username = pa.username
			 WHERE pa.reply = 'Access-Accept'
			   AND pa.authdate BETWEEN NOW() - INTERVAL '24 hours' AND NOW() - INTERVAL '90 seconds'
			   AND NOT EXISTS (SELECT 1 FROM radacct ra
			       WHERE ra.username = pa.username
			         AND ra.acctstarttime >= pa.authdate - INTERVAL '5 seconds')),
			(SELECT COUNT(*) FROM radacct
			 WHERE acctstoptime IS NULL
			   AND COALESCE(acctupdatetime, acctstarttime) <= NOW() - make_interval(secs => $1)),
			(SELECT COUNT(*) FROM entitlements e
			 LEFT JOIN LATERAL (
				SELECT SUM(COALESCE(acctinputoctets, 0) + COALESCE(acctoutputoctets, 0))::bigint AS octets
				FROM radacct WHERE username = e.radius_username AND acctstoptime IS NULL
			 ) live ON true
			 WHERE e.status = 'active'
			   AND e.bytes_used IS DISTINCT FROM e.bytes_closed + COALESCE(live.octets, 0)),
			(SELECT COUNT(*) FROM entitlement_usage_sessions WHERE counter_regression),
			(SELECT COUNT(*) FROM entitlement_usage_sessions cp
			 JOIN radacct ra ON ra.acctuniqueid=cp.acct_unique_id
			 WHERE cp.first_folded_at IS NOT NULL AND cp.first_observed_at IS NOT NULL
			   AND cp.first_folded_at <= cp.first_observed_at + make_interval(secs => $1)
			   AND ra.acctupdatetime > cp.first_folded_at
			   AND ra.acctupdatetime > NOW() - INTERVAL '24 hours')
	`, int(freshAfter.Seconds())).Scan(&h.MissingStarts, &h.StaleOpenSessions, &h.UsageMismatches, &h.CounterRegressions, &h.FreshClosedSessions)
	return h, err
}
