package compensation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

const (
	// HeartbeatLossAfter is how long a silent router counts as an outage
	// (heartbeat = WG handshake or edge telemetry push; spec: 30 minutes).
	HeartbeatLossAfter = 30 * time.Minute
	// MinExtendSec is the smallest top-up worth applying on an open outage.
	// It mirrors the admin extend floor so sub-minute steps do not churn RADIUS.
	// Recovery still pays a smaller positive tail.
	MinExtendSec       = int64(60)
	creditModelFlat    = "flat"
	creditModelOverlap = "overlap"
)

// Service monitors router heartbeats and re-injects voucher allowance for
// outage time (satellite rain-fade, hardware failure) so customers keep the
// time/data they paid for.
type Service struct {
	pool *pgxpool.Pool
}

// NewService constructs compensation Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// GapObservation is the heartbeat and uptime we are about to overwrite.
type GapObservation struct {
	PreviousHeartbeat *time.Time
	ObservedAt        time.Time
	PreviousUptime    *int64
	NewUptime         *int64
}

// ShouldOpenGap reports a blackout that must be credited even though the
// router is already back. A silent tunnel of HeartbeatLossAfter counts.
// A shorter gap counts only when uptime fell, which is a power-cycle.
func ShouldOpenGap(o GapObservation) (started time.Time, open bool) {
	if o.PreviousHeartbeat == nil || o.ObservedAt.IsZero() {
		return time.Time{}, false
	}
	gap := o.ObservedAt.Sub(*o.PreviousHeartbeat)
	if gap < time.Duration(MinExtendSec)*time.Second {
		return time.Time{}, false
	}
	if gap >= HeartbeatLossAfter || uptimeRestarted(o.PreviousUptime, o.NewUptime) {
		return o.PreviousHeartbeat.UTC(), true
	}
	return time.Time{}, false
}

// uptimeRestarted is true when the board was up for at least two minutes and
// the new reading is at least a minute behind that, i.e. it rebooted.
func uptimeRestarted(prev, next *int64) bool {
	if prev == nil || next == nil {
		return false
	}
	if *prev < 120 {
		return false
	}
	return *next+60 < *prev
}

type openOutage struct {
	ID          uuid.UUID
	OrgID       uuid.UUID
	RouterID    uuid.UUID
	StartedAt   time.Time
	CreditModel string
	Heartbeat   *time.Time
}

// Sweep runs one monitoring pass: opens outage rows for routers whose heartbeat
// has been lost > HeartbeatLossAfter, injects allowance into their active
// vouchers, and resolves outages whose router came back.
func (s *Service) Sweep(ctx context.Context) error {
	opened, err := s.openOutages(ctx)
	if err != nil {
		return err
	}
	if opened > 0 {
		slog.Warn("compensation: heartbeat loss detected", "routers", opened, "component", "worker")
	}
	rows, err := s.pool.Query(ctx, `
		SELECT ro.id
		FROM router_outages ro
		JOIN routers r ON r.id = ro.router_id AND r.status <> 'disabled'
		WHERE ro.resolved_at IS NULL
	`)
	if err != nil {
		return err
	}
	var open []openOutage
	for rows.Next() {
		var o openOutage
		if err := rows.Scan(&o.ID); err != nil {
			rows.Close()
			return err
		}
		open = append(open, o)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	now := time.Now().UTC()
	for _, o := range open {
		if err := s.compensateOne(ctx, o.ID, now); err != nil {
			slog.Error("compensation extend", "error", err, "outage", o.ID, "component", "worker")
		}
	}
	return nil
}

// compensateOne locks one outage row and applies its credit in that same
// transaction, so a second worker cannot pay the same interval.
func (s *Service) compensateOne(ctx context.Context, id uuid.UUID, now time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var o openOutage
	err = tx.QueryRow(ctx, `
		SELECT ro.id, ro.org_id, ro.router_id, ro.started_at, ro.credit_model,
		       GREATEST(r.last_handshake_at, r.telemetry_at)
		FROM router_outages ro
		JOIN routers r ON r.id = ro.router_id AND r.status <> 'disabled'
		WHERE ro.id = $1 AND ro.resolved_at IS NULL
		FOR UPDATE OF ro SKIP LOCKED
	`, id).Scan(&o.ID, &o.OrgID, &o.RouterID, &o.StartedAt, &o.CreditModel, &o.Heartbeat)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	recovered := o.Heartbeat != nil && now.Sub(*o.Heartbeat) < HeartbeatLossAfter
	// Flat rows were already paid as one shared duration. Adding the overlap
	// on top would pay those customers a second time. Let the row resolve
	// when the router returns and leave the earlier credit in place.
	if o.CreditModel == creditModelFlat {
		if !recovered {
			return nil
		}
		if _, err := tx.Exec(ctx, `
			UPDATE router_outages SET resolved_at = NOW(), updated_at = NOW() WHERE id = $1
		`, o.ID); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	n, err := extendInTx(ctx, tx, o.OrgID, o.RouterID, o.ID, o.StartedAt, now, recovered)
	if err != nil {
		return err
	}
	elapsed := int64(now.Sub(o.StartedAt) / time.Second)
	if elapsed < 0 {
		elapsed = 0
	}
	if _, err := tx.Exec(ctx, `
		UPDATE router_outages
		SET last_compensated_at = $2,
		    compensated_sec = GREATEST(compensated_sec, $3),
		    resolved_at = CASE WHEN $4 THEN $2 ELSE resolved_at END,
		    updated_at = $2
		WHERE id = $1
	`, o.ID, now, elapsed, recovered); err != nil {
		return err
	}
	if n > 0 {
		slog.Info("compensation applied",
			"router", o.RouterID, "entitlements", n,
			"recovered", recovered, "component", "worker")
	}
	return tx.Commit(ctx)
}

// OpenRecoveredGap records a blackout at the moment a fresh heartbeat would
// erase it. The next sweep pays it, because compensated_sec stays 0.
func (s *Service) OpenRecoveredGap(ctx context.Context, routerID uuid.UUID, prevHeartbeat time.Time, prevUptime, newUptime *int64, observedAt time.Time) error {
	if s.pool == nil {
		return nil
	}
	started, ok := ShouldOpenGap(GapObservation{
		PreviousHeartbeat: &prevHeartbeat,
		ObservedAt:        observedAt,
		PreviousUptime:    prevUptime,
		NewUptime:         newUptime,
	})
	if !ok {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO router_outages (org_id, router_id, started_at, detected_at, last_compensated_at, credit_model)
		SELECT r.org_id, r.id, $2, NOW(), $2, $3
		FROM routers r
		WHERE r.id = $1 AND r.status <> 'disabled'
		  AND NOT EXISTS (
		      SELECT 1 FROM router_outages ro
		      WHERE ro.router_id = r.id AND ro.resolved_at IS NULL
		  )
		ON CONFLICT (router_id) WHERE resolved_at IS NULL DO NOTHING
	`, routerID, started, creditModelOverlap)
	return err
}

// openOutages inserts outage rows for routers whose heartbeat is stale past the
// threshold; started_at is the last heartbeat (when connectivity actually died).
func (s *Service) openOutages(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO router_outages (org_id, router_id, started_at, detected_at, last_compensated_at, credit_model)
		SELECT r.org_id, r.id, GREATEST(r.last_handshake_at, r.telemetry_at), NOW(), GREATEST(r.last_handshake_at, r.telemetry_at), $2
		FROM routers r
		WHERE r.status <> 'disabled'
		  AND GREATEST(r.last_handshake_at, r.telemetry_at) < NOW() - make_interval(secs => $1)
		  AND NOT EXISTS (
		      SELECT 1 FROM router_outages ro
		      WHERE ro.router_id = r.id AND ro.resolved_at IS NULL
		  )
	`, int(HeartbeatLossAfter.Seconds()), creditModelOverlap)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// extendInTx restores each entitlement by the paid time that overlapped this
// outage. pushSession queues one CoA when the router is back. One SMS goes out
// when that entitlement's overlap is fully known.
func extendInTx(ctx context.Context, tx pgx.Tx, orgID, routerID, outageID uuid.UUID, startedAt, now time.Time, pushSession bool) (int, error) {
	type grant struct {
		id          uuid.UUID
		starts      time.Time
		expires     time.Time
		username    string
		phone       string
		paidExpires *time.Time
		credited    int64
		notified    bool
		hasLedger   bool
	}
	rows, err := tx.Query(ctx, `
		SELECT e.id, e.starts_at, e.expires_at,
		       COALESCE(sb.radius_username, ''), COALESCE(e.phone, ''),
		       c.paid_expires_at, COALESCE(c.credited_sec, 0),
		       (c.notified_at IS NOT NULL), (c.entitlement_id IS NOT NULL)
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		LEFT JOIN entitlement_outage_credits c
		  ON c.entitlement_id = e.id AND c.outage_id = $3
		WHERE e.router_id = $1 AND e.org_id = $2
		  AND e.source IN ('voucher', 'payment', 'admin', 'recharge')
		  AND e.status IN ('active', 'expired')
		  AND e.starts_at < $4
		  AND (
		      c.entitlement_id IS NOT NULL
		      OR e.expires_at > $5
		  )
		FOR UPDATE OF e
	`, routerID, orgID, outageID, now, startedAt)
	if err != nil {
		return 0, err
	}
	var grants []grant
	for rows.Next() {
		var g grant
		if err := rows.Scan(&g.id, &g.starts, &g.expires, &g.username, &g.phone, &g.paidExpires, &g.credited, &g.notified, &g.hasLedger); err != nil {
			rows.Close()
			return 0, err
		}
		grants = append(grants, g)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()

	n := 0
	for _, g := range grants {
		paidEnd := g.expires
		if g.hasLedger && g.paidExpires != nil {
			paidEnd = *g.paidExpires
		}
		target, lost, apply := entitlementRestore(g.starts, paidEnd, g.expires, startedAt, now, g.credited, pushSession)
		delta := lost - g.credited
		if delta < 0 {
			delta = 0
		}
		settled := creditSettled(paidEnd, now, pushSession)
		notify := apply && !g.notified && settled && lost >= MinExtendSec && g.phone != ""
		if !apply && !(pushSession && lost > 0 && g.username != "") {
			continue
		}
		newExp := g.expires
		if apply {
			newExp = target
			if _, err := tx.Exec(ctx, `
				UPDATE entitlements SET expires_at = $2, status = 'active', updated_at = $3 WHERE id = $1
			`, g.id, newExp, now); err != nil {
				return n, err
			}
		}
		if g.username != "" && (apply || pushSession) {
			remain := radiuswriter.RemainingSeconds(newExp, now)
			if remain < 1 {
				remain = 1
			}
			if _, err := tx.Exec(ctx, `DELETE FROM radreply WHERE username = $1 AND attribute = 'Session-Timeout'`, g.username); err != nil {
				return n, err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO radreply (username, attribute, op, value) VALUES ($1,'Session-Timeout','=',$2)
			`, g.username, strconv.Itoa(remain)); err != nil {
				return n, err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM radcheck WHERE username = $1 AND attribute = 'Expiration'`, g.username); err != nil {
				return n, err
			}
			if attr, op, val, ok := radiuswriter.BuildExpirationCheck(newExp); ok {
				if _, err := tx.Exec(ctx, `
					INSERT INTO radcheck (username, attribute, op, value) VALUES ($1,$2,$3,$4)
				`, g.username, attr, op, val); err != nil {
					return n, err
				}
			}
			if pushSession {
				payload, _ := json.Marshal(map[string]string{
					"entitlement_id":  g.id.String(),
					"reason":          "outage_compensation",
					"session_timeout": strconv.Itoa(remain),
				})
				if _, err := tx.Exec(ctx, `
					INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
					VALUES ($1, 'entitlement', $2, 'upgrade', $3)
				`, orgID, g.id, payload); err != nil {
					return n, err
				}
			}
		}
		if notify {
			minutes := int(lost / 60)
			if minutes < 1 {
				minutes = 1
			}
			sms, _ := json.Marshal(map[string]string{
				"phone":      g.phone,
				"event_type": "outage_compensation",
				"body":       fmt.Sprintf("Syntropy: Service was interrupted. We added %d minutes to your Wi-Fi.", minutes),
			})
			if _, err := tx.Exec(ctx, `
				INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
				VALUES ($1, 'entitlement', $2, 'send_sms', $3)
			`, orgID, g.id, sms); err != nil {
				return n, err
			}
		}
		if apply && delta > 0 {
			meta, _ := json.Marshal(map[string]any{
				"extend_sec":      delta,
				"credited_sec":    lost,
				"paid_expires_at": paidEnd.UTC().Format(time.RFC3339),
				"new_expires_at":  newExp.UTC().Format(time.RFC3339),
				"reason":          "service_interruption",
			})
			if _, err := tx.Exec(ctx, `
				INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
				VALUES ($1,NULL,'system','entitlement.compensate','entitlement',$2,$3::jsonb)
			`, orgID, g.id, string(meta)); err != nil {
				return n, err
			}
			n++
		}
		if apply && (!g.hasLedger || lost > g.credited || notify) {
			var notifiedAt *time.Time
			if notify {
				notifiedAt = &now
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO entitlement_outage_credits
				    (outage_id, entitlement_id, paid_expires_at, credited_sec, notified_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6)
				ON CONFLICT (outage_id, entitlement_id) DO UPDATE
				SET credited_sec = EXCLUDED.credited_sec,
				    notified_at = COALESCE(entitlement_outage_credits.notified_at, EXCLUDED.notified_at),
				    updated_at = EXCLUDED.updated_at
			`, outageID, g.id, paidEnd, lost, notifiedAt, now); err != nil {
				return n, err
			}
		}
	}
	return n, nil
}
