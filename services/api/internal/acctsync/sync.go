package acctsync

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

// QuotaExhausted is true when a finite byte cap has been reached or exceeded.
func QuotaExhausted(used int64, limit *int64) bool {
	return limit != nil && *limit > 0 && used >= *limit
}

// Sync advances durable stopped-session checkpoints, then sets bytes_used to
// the closed high-water total plus octets of sessions that are still open.
// A stopped session that ages out of any window stays in bytes_closed.
// It also rewrites Session-Timeout to the seconds still left, slows a session
// that has crossed its fair-use threshold, and disconnects an exhausted cap.
func Sync(ctx context.Context, pool *pgxpool.Pool) error {
	if err := foldStopped(ctx, pool); err != nil {
		return err
	}
	if err := refreshOpenUsage(ctx, pool); err != nil {
		return err
	}
	return enforceActive(ctx, pool)
}

// foldStopped advances a durable high-water checkpoint for each stopped
// session. A late final Stop can add usage even when an earlier close was
// already folded; duplicate packets add nothing and regressions never subtract.
func foldStopped(ctx context.Context, pool *pgxpool.Pool) error {
	const q = `
		WITH picked AS (
			SELECT ra.radacctid, ra.acctuniqueid, ra.acctsessionid, ra.username,
			       ra.nasipaddress, COALESCE((SELECT r.nas_identifier FROM routers r WHERE host(r.wg_allowed_ip) = host(ra.nasipaddress) LIMIT 1), '') AS nas_identifier,
			       ra.acctstarttime, COALESCE(ra.acctupdatetime, ra.acctstoptime, ra.acctstarttime) AS observed_at,
			       ra.acctterminatecause,
			       GREATEST(COALESCE(ra.acctinputoctets, 0), 0) AS input_octets,
			       GREATEST(COALESCE(ra.acctoutputoctets, 0), 0) AS output_octets,
			       e.id AS entitlement_id, e.org_id,
			       cp.folded_input_octets AS previous_input,
			       cp.folded_output_octets AS previous_output
			FROM radacct ra
			JOIN entitlements e ON e.radius_username = ra.username
			LEFT JOIN entitlement_usage_sessions cp ON cp.acct_unique_id = ra.acctuniqueid
			WHERE ra.acctstoptime IS NOT NULL
			  AND (cp.acct_unique_id IS NULL
			       OR COALESCE(ra.acctinputoctets, 0) > cp.folded_input_octets
			       OR COALESCE(ra.acctoutputoctets, 0) > cp.folded_output_octets
			       OR ((COALESCE(ra.acctinputoctets, 0) < cp.folded_input_octets
			            OR COALESCE(ra.acctoutputoctets, 0) < cp.folded_output_octets)
			           AND NOT cp.counter_regression)
			       OR COALESCE(ra.acctupdatetime, ra.acctstoptime, ra.acctstarttime) > cp.last_observed_at)
			ORDER BY ra.radacctid
			LIMIT 500
			FOR UPDATE OF ra SKIP LOCKED
		), checkpointed AS (
			INSERT INTO entitlement_usage_sessions (
				org_id, entitlement_id, acct_unique_id, acct_session_id, radius_username,
				nas_ip_address, nas_identifier,
				folded_input_octets, folded_output_octets,
				first_observed_at, last_observed_at, last_folded_at, first_folded_at,
				close_reason, counter_regression, stop_time_estimated
			)
			SELECT org_id, entitlement_id, acctuniqueid, acctsessionid, username,
			       nasipaddress, nas_identifier,
			       input_octets, output_octets, acctstarttime, observed_at,
			       clock_timestamp(), clock_timestamp(), acctterminatecause,
			       (COALESCE(previous_input, 0) > input_octets OR COALESCE(previous_output, 0) > output_octets),
			       acctterminatecause IN ('Stale-Session', 'NAS-Reboot-Reconciled', 'NAS-Shutdown-Reconciled')
			FROM picked
			ON CONFLICT (acct_unique_id) DO UPDATE SET
				acct_session_id = EXCLUDED.acct_session_id,
				nas_ip_address = EXCLUDED.nas_ip_address,
				nas_identifier = EXCLUDED.nas_identifier,
				folded_input_octets = GREATEST(entitlement_usage_sessions.folded_input_octets, EXCLUDED.folded_input_octets),
				folded_output_octets = GREATEST(entitlement_usage_sessions.folded_output_octets, EXCLUDED.folded_output_octets),
				last_observed_at = GREATEST(entitlement_usage_sessions.last_observed_at, EXCLUDED.last_observed_at),
				last_folded_at = EXCLUDED.last_folded_at,
				first_folded_at = COALESCE(entitlement_usage_sessions.first_folded_at, EXCLUDED.first_folded_at),
				close_reason = EXCLUDED.close_reason,
				counter_regression = entitlement_usage_sessions.counter_regression OR EXCLUDED.counter_regression,
				stop_time_estimated = EXCLUDED.stop_time_estimated
		), deltas AS (
			SELECT entitlement_id,
			       SUM(GREATEST(input_octets - COALESCE(previous_input, 0), 0) +
			           GREATEST(output_octets - COALESCE(previous_output, 0), 0))::bigint AS octets
			FROM picked GROUP BY entitlement_id
		), projected AS (
			UPDATE entitlements e
			SET bytes_closed = e.bytes_closed + deltas.octets, updated_at = NOW()
			FROM deltas
			WHERE e.id = deltas.entitlement_id AND deltas.octets > 0
			RETURNING e.id
		)
		UPDATE radacct ra
		SET usage_folded_at = clock_timestamp()
		FROM picked
		WHERE ra.radacctid = picked.radacctid
	`
	for i := 0; i < 20; i++ {
		tag, err := pool.Exec(ctx, q)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
	}
	return nil
}

// refreshOpenUsage sets bytes_used = bytes_closed + octets of still-open sessions.
func refreshOpenUsage(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		UPDATE entitlements e
		SET bytes_used = e.bytes_closed + COALESCE(live.octets, 0),
		    updated_at = NOW()
		FROM session_bindings sb
		LEFT JOIN LATERAL (
			SELECT SUM(COALESCE(acctinputoctets, 0) + COALESCE(acctoutputoctets, 0)) AS octets
			FROM radacct
			WHERE username = sb.radius_username
			  AND acctstoptime IS NULL
		) live ON true
		WHERE e.id = sb.entitlement_id
		  AND e.status = 'active'
		  AND e.bytes_used IS DISTINCT FROM (e.bytes_closed + COALESCE(live.octets, 0))
	`)
	return err
}

func enforceActive(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, `
		SELECT e.id, e.org_id, sb.radius_username, e.bytes_used, e.bytes_limit, e.expires_at,
		       COALESCE(e.package_snapshot->>'rate_limit', ''),
		       COALESCE(e.package_snapshot->>'fup_rate_limit', ''),
		       COALESCE(e.package_snapshot->>'fup_threshold_bytes', ''),
		       MAX(ra.acctsessionid) FILTER (WHERE ra.acctstoptime IS NULL) AS sess,
		       st.value, rl.value
		FROM session_bindings sb
		JOIN entitlements e ON e.id = sb.entitlement_id AND e.status = 'active'
		LEFT JOIN radacct ra ON ra.username = sb.radius_username
		LEFT JOIN radreply st ON st.username = sb.radius_username AND st.attribute = 'Session-Timeout'
		LEFT JOIN radreply rl ON rl.username = sb.radius_username AND rl.attribute = 'Mikrotik-Rate-Limit'
		GROUP BY e.id, e.org_id, sb.radius_username, e.bytes_used, e.bytes_limit, e.expires_at,
		         e.package_snapshot, st.value, rl.value
	`)
	if err != nil {
		return err
	}
	defer rows.Close()
	now := time.Now().UTC()
	for rows.Next() {
		var (
			entID, orgID uuid.UUID
			user         string
			bytes        int64
			limit        *int64
			expires      time.Time
			planRate     string
			fupRate      string
			fupRaw       string
			sess         *string
			storedTO     *string
			storedRate   *string
		)
		if err := rows.Scan(&entID, &orgID, &user, &bytes, &limit, &expires, &planRate, &fupRate, &fupRaw, &sess, &storedTO, &storedRate); err != nil {
			return err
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
		if QuotaExhausted(bytes, limit) {
			sessionIDs, err := openSessionIDs(ctx, pool, user)
			if err != nil {
				return err
			}
			if len(sessionIDs) == 0 {
				sessionIDs = []string{""}
			}
			for _, sessionID := range sessionIDs {
				payload, _ := json.Marshal(map[string]string{
					"entitlement_id": entID.String(),
					"reason":         "data_exhausted",
					"acct_unique_id": sessionID,
				})
				_, _ = pool.Exec(ctx, `
					INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
					VALUES ($1, 'entitlement', $2, 'coa_disconnect', $3)
				`, orgID, entID, payload)
			}
			_, _ = pool.Exec(ctx, `UPDATE entitlements SET status = 'expired', updated_at = NOW() WHERE id = $1`, entID)
			if user != "" {
				_, _ = pool.Exec(ctx, `DELETE FROM radcheck WHERE username = $1`, user)
				_, _ = pool.Exec(ctx, `DELETE FROM radreply WHERE username = $1`, user)
			}
			continue
		}
		if user == "" {
			continue
		}
		pushTimeout, pushRate := refreshReplyLimits(ctx, pool, user, expires, now, bytes, planRate, fupRate, fupRaw, storedTO, storedRate)
		if pushTimeout != "" || pushRate != "" {
			payload, _ := json.Marshal(map[string]string{
				"entitlement_id":  entID.String(),
				"reason":          "session_refresh",
				"session_timeout": pushTimeout,
				"rate_limit":      pushRate,
			})
			// One in-flight refresh per entitlement. A silent NAS used to leave the
			// previous upgrade pending, and the next sync inserted another.
			_, _ = pool.Exec(ctx, `
				INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
				SELECT $1, 'entitlement', $2, 'upgrade', $3
				WHERE NOT EXISTS (
					SELECT 1 FROM outbox
					WHERE aggregate_id = $2 AND event_type = 'upgrade' AND status IN ('pending', 'processing')
				)
			`, orgID, entID, payload)
		}
	}
	return rows.Err()
}

func openSessionIDs(ctx context.Context, pool *pgxpool.Pool, username string) ([]string, error) {
	if username == "" {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `SELECT acctuniqueid FROM radacct WHERE username=$1 AND acctstoptime IS NULL ORDER BY acctuniqueid`, username)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// refreshReplyLimits writes the seconds still left and the fair-use rate into radreply.
// It returns the values that must be pushed to a live session. A matching stored
// value returns empty so the next sync does not send another CoA.
func refreshReplyLimits(ctx context.Context, pool *pgxpool.Pool, user string, expires, now time.Time, used int64, planRate, fupRate, fupRaw string, storedTO, storedRate *string) (pushTimeout, pushRate string) {
	remain := radiuswriter.RemainingSeconds(expires, now)
	if remain > 0 {
		want := strconv.Itoa(remain)
		have := ""
		if storedTO != nil {
			have = *storedTO
		}
		if have != want {
			_, _ = pool.Exec(ctx, `UPDATE radreply SET value = $2 WHERE username = $1 AND attribute = 'Session-Timeout'`, user, want)
			stored := 0
			if n, err := strconv.Atoi(have); err == nil {
				stored = n
			}
			if s, ok := ShouldPushTimeout(stored, remain); ok {
				pushTimeout = s
			}
		}
	}
	var threshold *int64
	if n, err := strconv.ParseInt(fupRaw, 10, 64); err == nil && n > 0 {
		threshold = &n
	}
	wantRate := radiuswriter.FUPRate(planRate, fupRate, used, threshold)
	haveRate := ""
	if storedRate != nil {
		haveRate = *storedRate
	}
	fupOn := threshold != nil && used >= *threshold && fupRate != ""
	if fupOn && haveRate != wantRate {
		tag, _ := pool.Exec(ctx, `UPDATE radreply SET value = $2 WHERE username = $1 AND attribute = 'Mikrotik-Rate-Limit'`, user, wantRate)
		if tag.RowsAffected() == 0 {
			_, _ = pool.Exec(ctx, `INSERT INTO radreply (username, attribute, op, value) VALUES ($1,'Mikrotik-Rate-Limit','=',$2)`, user, wantRate)
		}
		pushRate = wantRate
	}
	return pushTimeout, pushRate
}

// CloseStale closes open radacct rows with no interim for staleAfter so
// Simultaneous-Use / simul_count_query do not count ghosts.
func CloseStale(ctx context.Context, pool *pgxpool.Pool, staleAfter time.Duration) (int, error) {
	if staleAfter <= 0 {
		staleAfter = 4 * time.Minute
	}
	tag, err := pool.Exec(ctx, `
		UPDATE radacct
		SET acctstoptime = COALESCE(acctupdatetime, acctstarttime),
		    acctsessiontime = COALESCE(acctsessiontime, EXTRACT(EPOCH FROM (COALESCE(acctupdatetime, acctstarttime) - acctstarttime))::bigint),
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
