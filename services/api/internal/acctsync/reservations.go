package acctsync

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func ReconcileReservations(ctx context.Context, pool *pgxpool.Pool, staleAfter time.Duration) (int64, error) {
	if staleAfter <= 0 {
		staleAfter = 4 * time.Minute
	}
	var expired, orphaned int64
	if err := pool.QueryRow(ctx, `
		WITH expired AS (
			UPDATE authorization_session_reservations
			SET status='expired',released_at=clock_timestamp(),release_reason='authorization_timeout'
			WHERE status='pending' AND expires_at<=clock_timestamp()
			RETURNING id
		), orphaned AS (
			UPDATE authorization_session_reservations r
			SET status='released',released_at=clock_timestamp(),release_reason='missing_accounting_session'
			WHERE r.status='started' AND r.last_seen_at<clock_timestamp()-make_interval(secs=>$1)
			  AND NOT EXISTS (
			      SELECT 1 FROM radacct ra
			      WHERE ra.username=r.radius_username AND ra.acctstoptime IS NULL
			        AND (r.acct_unique_id IS NULL OR ra.acctuniqueid=r.acct_unique_id)
			  )
			RETURNING r.id
		)
		SELECT (SELECT COUNT(*) FROM expired),(SELECT COUNT(*) FROM orphaned)
	`, int(staleAfter.Seconds())).Scan(&expired, &orphaned); err != nil {
		return 0, err
	}
	return expired + orphaned, nil
}
