package acctsync

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ReconcileNASGenerations closes only stale sessions that predate an observed
// Accounting-On/Off generation on the same router. A fresh Start after the
// event is never closed. Estimated stop time is the last accounting activity;
// the event's reconciled_at records the separate administrative repair time.
func ReconcileNASGenerations(ctx context.Context, pool *pgxpool.Pool, staleAfter time.Duration) (closed, processed int64, err error) {
	if staleAfter <= 0 {
		staleAfter = 4 * time.Minute
	}
	err = pool.QueryRow(ctx, `
		WITH candidates AS MATERIALIZED (
			SELECT ev.id, ev.router_id, ev.event_type, ev.event_at
			FROM nas_accounting_events ev
			WHERE ev.reconciled_at IS NULL
			  AND ev.received_at <= clock_timestamp() - make_interval(secs => $1)
			ORDER BY ev.received_at, ev.id
			LIMIT 25
			FOR UPDATE OF ev SKIP LOCKED
		), closed AS (
			UPDATE radacct ra
			SET acctstoptime = COALESCE(ra.acctupdatetime, ra.acctstarttime),
			    acctsessiontime = EXTRACT(EPOCH FROM (
			        COALESCE(ra.acctupdatetime, ra.acctstarttime) - ra.acctstarttime
			    ))::bigint,
			    acctterminatecause = CASE c.event_type
			        WHEN 'Accounting-On' THEN 'NAS-Reboot-Reconciled'
			        ELSE 'NAS-Shutdown-Reconciled'
			    END
			FROM candidates c
			JOIN routers r ON r.id = c.router_id
			WHERE ra.acctstoptime IS NULL
			  AND host(ra.nasipaddress) = host(r.wg_allowed_ip)
			  AND COALESCE(ra.acctupdatetime, ra.acctstarttime) < c.event_at
			  AND COALESCE(ra.acctupdatetime, ra.acctstarttime)
			      < clock_timestamp() - make_interval(secs => $1)
			RETURNING ra.radacctid, c.id AS event_id
		), marked AS (
			UPDATE nas_accounting_events ev
			SET reconciled_at = clock_timestamp(),
			    sessions_closed = (SELECT COUNT(*) FROM closed WHERE event_id = ev.id)
			FROM candidates c
			WHERE ev.id = c.id
			RETURNING ev.id
		)
		SELECT (SELECT COUNT(*) FROM closed), (SELECT COUNT(*) FROM marked)
	`, int(staleAfter.Seconds())).Scan(&closed, &processed)
	return closed, processed, err
}
