package acctsync

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// QuotaExhausted is true when a finite byte cap has been reached or exceeded.
func QuotaExhausted(used int64, limit *int64) bool {
	return limit != nil && *limit > 0 && used >= *limit
}

// Sync folds radacct octet counters into entitlements.bytes_used and enqueues
// Disconnect-Request when a data cap is exhausted.
//
// The aggregate is windowed to open/recent sessions: closed radacct history is
// already folded into bytes_used by earlier runs (or provisioning), so joining
// the full table would rescan the largest table in the system every tick.
func Sync(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, `
		SELECT sb.entitlement_id, sb.radius_username,
		       COALESCE(SUM(ra.acctinputoctets),0) + COALESCE(SUM(ra.acctoutputoctets),0) AS bytes,
		       MAX(ra.acctsessionid) FILTER (WHERE ra.acctstoptime IS NULL) AS sess
		FROM session_bindings sb
		JOIN entitlements e ON e.id = sb.entitlement_id AND e.status = 'active'
		LEFT JOIN radacct ra
		       ON ra.username = sb.radius_username
		      AND (ra.acctstoptime IS NULL OR ra.acctstoptime > NOW() - interval '24 hours')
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
		// Skip no-op writes: an unconditional UPDATE per binding every 30s
		// churns WAL and autovacuum for zero information.
		tag, _ := pool.Exec(ctx, `UPDATE entitlements SET bytes_used = $2, updated_at = NOW() WHERE id = $1 AND bytes_used IS DISTINCT FROM $2`, entID, bytes)
		if tag.RowsAffected() == 0 && sess == nil {
			continue
		}
		if sess != nil {
			_, _ = pool.Exec(ctx, `UPDATE session_bindings SET acct_session_id = $2, updated_at = NOW() WHERE entitlement_id = $1 AND acct_session_id IS DISTINCT FROM $2`, entID, *sess)
		}
		if user != "" {
			_, _ = pool.Exec(ctx, `
				UPDATE session_bindings sb
				SET mac_address = NULLIF(replace(ra.callingstationid, '-', ':'), '')::macaddr,
				    updated_at = NOW()
				FROM radacct ra
				WHERE sb.entitlement_id = $1
				  AND sb.mac_address IS NULL
				  AND ra.username = sb.radius_username
				  AND ra.callingstationid IS NOT NULL
				  AND btrim(ra.callingstationid) <> ''
			`, entID)
		}
		var limit *int64
		_ = pool.QueryRow(ctx, `SELECT bytes_limit FROM entitlements WHERE id = $1`, entID).Scan(&limit)
		if QuotaExhausted(bytes, limit) {
			payload, _ := json.Marshal(map[string]string{
				"entitlement_id": entID.String(),
				"reason":         "data_exhausted",
			})
			var orgID uuid.UUID
			_ = pool.QueryRow(ctx, `SELECT org_id FROM entitlements WHERE id = $1`, entID).Scan(&orgID)
			_, _ = pool.Exec(ctx, `
				INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
				VALUES ($1, 'entitlement', $2, 'coa_disconnect', $3)
			`, orgID, entID, payload)
			_, _ = pool.Exec(ctx, `UPDATE entitlements SET status = 'expired', updated_at = NOW() WHERE id = $1`, entID)
			if user != "" {
				_, _ = pool.Exec(ctx, `DELETE FROM radcheck WHERE username = $1`, user)
				_, _ = pool.Exec(ctx, `DELETE FROM radreply WHERE username = $1`, user)
			}
		}
	}
	return rows.Err()
}

// CloseStale closes open radacct rows with no interim for staleAfter so
// Simultaneous-Use / simul_count_query do not count ghosts.
func CloseStale(ctx context.Context, pool *pgxpool.Pool, staleAfter time.Duration) (int, error) {
	if staleAfter <= 0 {
		staleAfter = 4 * time.Minute
	}
	tag, err := pool.Exec(ctx, `
		UPDATE radacct
		SET acctstoptime = NOW(),
		    acctsessiontime = COALESCE(acctsessiontime, EXTRACT(EPOCH FROM (NOW() - acctstarttime))::bigint),
		    acctterminatecause = 'Stale-Session'
		WHERE acctstoptime IS NULL
		  AND COALESCE(acctupdatetime, acctstarttime) < NOW() - make_interval(secs => $1)
	`, int(staleAfter.Seconds()))
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// PurgeGhosts is the hourly billing-integrity backstop for orphaned sessions
// (NAS crashed/rebooted without sending a Stop packet). It closes anything the
// faster CloseStale sweeper missed — e.g. rows that accumulated during worker
// downtime — so Simultaneous-Use slots and user quotas are released.
//
// Per the SQL spec, acctstoptime is set to the last observed activity
// (FreeRADIUS acctupdatetime; "last_update" in the spec), never NOW(), so the
// billed session duration does not inflate past real usage.
func PurgeGhosts(ctx context.Context, pool *pgxpool.Pool, staleAfter time.Duration) (int, error) {
	if staleAfter <= 0 {
		staleAfter = time.Hour
	}
	tag, err := pool.Exec(ctx, `
		UPDATE radacct
		SET acctstoptime = COALESCE(acctupdatetime, acctstarttime),
		    acctsessiontime = COALESCE(
		        acctsessiontime,
		        EXTRACT(EPOCH FROM (COALESCE(acctupdatetime, acctstarttime) - acctstarttime))::bigint
		    ),
		    acctterminatecause = 'Stale-Session'
		WHERE acctstoptime IS NULL
		  AND COALESCE(acctupdatetime, acctstarttime) < NOW() - make_interval(secs => $1)
	`, int(staleAfter.Seconds()))
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// CloseUsername ends open radacct rows for one RADIUS user (password rotate / new device).
func CloseUsername(ctx context.Context, pool *pgxpool.Pool, username string) (int, error) {
	if username == "" {
		return 0, nil
	}
	tag, err := pool.Exec(ctx, `
		UPDATE radacct
		SET acctstoptime = NOW(),
		    acctsessiontime = COALESCE(acctsessiontime, EXTRACT(EPOCH FROM (NOW() - acctstarttime))::bigint),
		    acctterminatecause = 'Admin-Reset'
		WHERE username = $1 AND acctstoptime IS NULL
	`, username)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}
