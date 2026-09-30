package compensation

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"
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
		SELECT ro.id, ro.org_id, ro.router_id, ro.started_at, ro.last_compensated_at,
		       ro.compensated_sec,
		       GREATEST(r.last_handshake_at, r.telemetry_at)
		FROM router_outages ro
		JOIN routers r ON r.id = ro.router_id AND r.status <> 'disabled'
		WHERE ro.resolved_at IS NULL
		FOR UPDATE OF ro SKIP LOCKED
	`)
	if err != nil {
		return err
	}
	var open []openOutage
	for rows.Next() {
		var o openOutage
		if err := rows.Scan(&o.ID, &o.OrgID, &o.RouterID, &o.StartedAt, &o.LastComp, &o.Compensated, &o.Heartbeat); err != nil {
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
		recovered := o.Heartbeat != nil && now.Sub(*o.Heartbeat) < HeartbeatLossAfter
		res := PlanCompensation(Plan{
			StartedAt: o.StartedAt, LastCompensatedAt: o.LastComp,
			CompensatedSec: o.Compensated, Recovered: recovered,
		}, now)
		if !res.Apply && !res.Resolve {
			continue
		}
		if res.Apply {
			n, err := s.extendRouterEntitlements(ctx, o.OrgID, o.RouterID, o.StartedAt, int(res.ExtendSec))
			if err != nil {
				slog.Error("compensation extend", "error", err, "router", o.RouterID, "component", "worker")
				continue
			}
			if n > 0 || res.Buffered {
				slog.Info("compensation applied",
					"router", o.RouterID, "entitlements", n,
					"extend_sec", res.ExtendSec, "buffered", res.Buffered, "component", "worker")
			}
		}
		if res.Resolve {
			_, _ = s.pool.Exec(ctx, `
				UPDATE router_outages SET resolved_at = NOW(), updated_at = NOW() WHERE id = $1
			`, o.ID)
		}
	}
	return nil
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

// extendRouterEntitlements adds sec to every active and downtime-expired customer
// entitlement on the router and refreshes the live RADIUS session limits (same
// mechanics as entitlements.Service.Extend, driven by the worker instead of a member JWT).
func (s *Service) extendRouterEntitlements(ctx context.Context, orgID, routerID uuid.UUID, startedAt time.Time, sec int) (int, error) {
	if sec < int(MinExtendSec) {
		sec = int(MinExtendSec)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	type grant struct {
		id       uuid.UUID
		expires  time.Time
		status   string
		username string
	}
	rows, err := tx.Query(ctx, `
		SELECT e.id, e.expires_at, e.status, COALESCE(sb.radius_username, '')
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
		if err := rows.Scan(&g.id, &g.expires, &g.status, &g.username); err != nil {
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
			remain := int(newExp.Sub(now).Seconds())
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
		meta, _ := json.Marshal(map[string]any{
			"extend_sec":     sec,
			"new_expires_at": newExp.UTC().Format(time.RFC3339),
			"reason":         "service_interruption",
		})
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
			VALUES ($1,NULL,'system','voucher.compensate','entitlement',$2,$3::jsonb)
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
	return n, tx.Commit(ctx)
}
