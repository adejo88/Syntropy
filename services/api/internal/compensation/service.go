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
	// BufferSec is added once per outage on top of the outage duration
	// (spec: "Outage Duration + 15 mins buffer").
	BufferSec = int64(900)
	// MinExtendSec is the smallest top-up worth applying — mirrors the admin
	// extend floor so sub-minute tails do not churn RADIUS rows.
	MinExtendSec = int64(60)
)

// Service monitors router heartbeats and re-injects voucher allowance for
// outage time (satellite rain-fade, hardware failure) so customers keep the
// time/data they paid for.
type Service struct {
	pool *pgxpool.Pool
}

// NewService constructs compensation Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Plan is the decision input for one open outage row.
type Plan struct {
	StartedAt         time.Time // outage began at last heartbeat
	LastCompensatedAt time.Time // allowance already paid up to here
	CompensatedSec    int64     // total seconds already injected this outage (0 = buffer not yet granted)
	Recovered         bool      // heartbeat is fresh again
}

// PlanResult is what to do for an outage on this sweep.
type PlanResult struct {
	ExtendSec int64 // seconds to inject into each active voucher now
	Buffered  bool  // true when BufferSec was included (first payment of an outage)
	Resolve   bool  // close the outage row (router heartbeat recovered)
	Apply     bool  // run the extension (false = skip, e.g. tiny recovery tail)
}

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

// PlanCompensation computes the allowance re-injection for one sweep.
//
// First payment of an outage: elapsed-so-far + one-time BufferSec.
// Ongoing outage sweeps: only the uncompensated elapsed time (the buffer and
// prior durations were already granted), so total ≈ full outage + buffer.
// Recovery: pay any remaining tail since the last sweep, then resolve.
func PlanCompensation(p Plan, now time.Time) PlanResult {
	due := int64(now.Sub(p.LastCompensatedAt).Seconds())
	if due < 0 {
		due = 0
	}
	if p.Recovered {
		if p.CompensatedSec == 0 {
			// Outage crossed the threshold but no sweep compensated yet:
			// pay the whole outage + buffer once.
			total := int64(now.Sub(p.StartedAt).Seconds()) + BufferSec
			if total < MinExtendSec {
				total = MinExtendSec
			}
			return PlanResult{ExtendSec: total, Buffered: true, Resolve: true, Apply: true}
		}
		return PlanResult{ExtendSec: due, Resolve: true, Apply: due >= MinExtendSec}
	}
	if p.CompensatedSec == 0 {
		initial := int64(now.Sub(p.StartedAt).Seconds())
		if initial < 0 {
			initial = 0
		}
		return PlanResult{ExtendSec: initial + BufferSec, Buffered: true, Apply: true}
	}
	return PlanResult{ExtendSec: due, Apply: due >= MinExtendSec}
}

type openOutage struct {
	ID          uuid.UUID
	OrgID       uuid.UUID
	RouterID    uuid.UUID
	StartedAt   time.Time
	LastComp    time.Time
	Compensated int64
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
		SELECT ro.id, ro.org_id, ro.router_id, ro.started_at, ro.last_compensated_at,
		       ro.compensated_sec,
		       GREATEST(r.last_handshake_at, r.telemetry_at)
		FROM router_outages ro
		JOIN routers r ON r.id = ro.router_id AND r.status <> 'disabled'
		WHERE ro.id = $1 AND ro.resolved_at IS NULL
		FOR UPDATE OF ro SKIP LOCKED
	`, id).Scan(&o.ID, &o.OrgID, &o.RouterID, &o.StartedAt, &o.LastComp, &o.Compensated, &o.Heartbeat)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	recovered := o.Heartbeat != nil && now.Sub(*o.Heartbeat) < HeartbeatLossAfter
	res := PlanCompensation(Plan{
		StartedAt: o.StartedAt, LastCompensatedAt: o.LastComp,
		CompensatedSec: o.Compensated, Recovered: recovered,
	}, now)
	if !res.Apply && !res.Resolve {
		return nil
	}
	if res.Apply {
		n, err := extendInTx(ctx, tx, o.OrgID, o.RouterID, o.StartedAt, int(res.ExtendSec), res.Resolve, res.Buffered)
		if err != nil {
			return err
		}
		if n > 0 || res.Buffered {
			slog.Info("compensation applied",
				"router", o.RouterID, "entitlements", n,
				"extend_sec", res.ExtendSec, "buffered", res.Buffered, "component", "worker")
		}
	}
	if res.Resolve {
		if _, err := tx.Exec(ctx, `
			UPDATE router_outages SET resolved_at = NOW(), updated_at = NOW() WHERE id = $1
		`, o.ID); err != nil {
			return err
		}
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
		INSERT INTO router_outages (org_id, router_id, started_at, detected_at, last_compensated_at)
		SELECT r.org_id, r.id, $2, NOW(), $2
		FROM routers r
		WHERE r.id = $1 AND r.status <> 'disabled'
		  AND NOT EXISTS (
		      SELECT 1 FROM router_outages ro
		      WHERE ro.router_id = r.id AND ro.resolved_at IS NULL
		  )
		ON CONFLICT (router_id) WHERE resolved_at IS NULL DO NOTHING
	`, routerID, started)
	return err
}

// openOutages inserts outage rows for routers whose heartbeat is stale past the
// threshold; started_at is the last heartbeat (when connectivity actually died).
func (s *Service) openOutages(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO router_outages (org_id, router_id, started_at, detected_at, last_compensated_at)
		SELECT r.org_id, r.id, GREATEST(r.last_handshake_at, r.telemetry_at), NOW(), GREATEST(r.last_handshake_at, r.telemetry_at)
		FROM routers r
		WHERE r.status <> 'disabled'
		  AND GREATEST(r.last_handshake_at, r.telemetry_at) < NOW() - make_interval(secs => $1)
		  AND NOT EXISTS (
		      SELECT 1 FROM router_outages ro
		      WHERE ro.router_id = r.id AND ro.resolved_at IS NULL
		  )
	`, int(HeartbeatLossAfter.Seconds()))
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// extendInTx adds sec to every active and downtime-expired customer entitlement
// on the router and refreshes RADIUS limits. pushSession queues one CoA, used
// when the router is back. notify sends one SMS for the first credit of the outage.
func extendInTx(ctx context.Context, tx pgx.Tx, orgID, routerID uuid.UUID, startedAt time.Time, sec int, pushSession, notify bool) (int, error) {
	if sec < int(MinExtendSec) {
		sec = int(MinExtendSec)
	}

	type grant struct {
		id       uuid.UUID
		expires  time.Time
		status   string
		username string
		phone    string
	}
	rows, err := tx.Query(ctx, `
		SELECT e.id, e.expires_at, e.status, COALESCE(sb.radius_username, ''), COALESCE(e.phone, '')
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		WHERE e.router_id = $1 AND e.org_id = $2
		  AND e.source IN ('voucher', 'payment', 'admin', 'recharge')
		  AND (e.status = 'active' OR (e.status = 'expired' AND e.expires_at >= $3))
		FOR UPDATE OF e
	`, routerID, orgID, startedAt)
	if err != nil {
		return 0, err
	}
	var grants []grant
	for rows.Next() {
		var g grant
		if err := rows.Scan(&g.id, &g.expires, &g.status, &g.username, &g.phone); err != nil {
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

	now := time.Now().UTC()
	n := 0
	for _, g := range grants {
		base := g.expires
		if base.Before(now) {
			base = now
		}
		newExp := base.Add(time.Duration(sec) * time.Second)
		if _, err := tx.Exec(ctx, `
			UPDATE entitlements SET expires_at = $2, status = 'active', updated_at = NOW() WHERE id = $1
		`, g.id, newExp); err != nil {
			return n, err
		}
		if g.username != "" {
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
		if notify && g.phone != "" {
			minutes := sec / 60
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
		meta, _ := json.Marshal(map[string]any{
			"extend_sec":     sec,
			"new_expires_at": newExp.UTC().Format(time.RFC3339),
			"reason":         "service_interruption",
		})
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
			VALUES ($1,NULL,'system','entitlement.compensate','entitlement',$2,$3::jsonb)
		`, orgID, g.id, string(meta)); err != nil {
			return n, err
		}
		n++
	}
	if _, err := tx.Exec(ctx, `
		UPDATE router_outages
		SET last_compensated_at = NOW(),
		    compensated_sec = compensated_sec + $2,
		    updated_at = NOW()
		WHERE router_id = $1 AND resolved_at IS NULL
	`, routerID, sec); err != nil {
		return n, err
	}
	return n, nil
}
