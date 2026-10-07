package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/acctsync"
	"github.com/salanium/syntropy/services/api/internal/comms"
	"github.com/salanium/syntropy/services/api/internal/compensation"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/grace"
	"github.com/salanium/syntropy/services/api/internal/payments"
	"github.com/salanium/syntropy/services/api/internal/privacy"
	"github.com/salanium/syntropy/services/api/internal/push"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
	"github.com/salanium/syntropy/services/api/internal/retention"
)

// Runner claims outbox events and runs periodic sweepers.
type Runner struct {
	pool           *pgxpool.Pool
	provision      *radiuswriter.Provisioner
	hub            *fleet.HubClient
	fleet          *fleet.Service
	comms          *comms.Service
	grace          *grace.Service
	pay            *payments.Service
	radiusSecret   string
	interval       time.Duration
	acctEvery      time.Duration
	sweepEvery     time.Duration
	handshakeEvery time.Duration
	reconcileEvery time.Duration
	lastAcct       time.Time
	lastSweep      time.Time
	lastHandshake  time.Time
	lastReconcile  time.Time
	lastPrivacy    time.Time
	privacyEvery   time.Duration
	comp           *compensation.Service
	compEvery      time.Duration
	lastComp       time.Time
	ghostEvery     time.Duration
	lastGhost      time.Time
	retention      *retention.Service
	remindEvery    time.Duration
	lastRemind     time.Time
	renewEvery     time.Duration
	lastRenew      time.Time
	// drainPerTick bounds how many outbox events are drained back-to-back
	// within one ticker interval so bursts (e.g. a 200-event CoA sweep) do not
	// sit at 30 events/min behind head-of-line blocking.
	drainPerTick int
	pushes       *push.Service
	fcm          push.Sender
}

// NewRunner constructs outbox Runner.
func NewRunner(pool *pgxpool.Pool, prov *radiuswriter.Provisioner, hub *fleet.HubClient, cm *comms.Service, gr *grace.Service) *Runner {
	return &Runner{
		pool: pool, provision: prov, hub: hub, comms: cm, grace: gr,
		interval: 2 * time.Second, acctEvery: 30 * time.Second, sweepEvery: 15 * time.Second,
		handshakeEvery: 10 * time.Second,
		reconcileEvery: 60 * time.Second,
		privacyEvery:   6 * time.Hour,
		compEvery:      time.Minute,
		ghostEvery:     time.Hour,
		remindEvery:    5 * time.Minute,
		renewEvery:     5 * time.Minute,
		drainPerTick:   50,
	}
}

// WithRetention enables the expiry-reminder and wallet auto-renewal sweeps
// (audit §9 HP-21/23).
func (r *Runner) WithRetention(rt *retention.Service) *Runner {
	r.retention = rt
	return r
}

// WithCompensation enables the allowance re-injection engine for router outages.
func (r *Runner) WithCompensation(c *compensation.Service) *Runner {
	r.comp = c
	return r
}

// WithPush sends router presence notifications. A nil sender marks events done as unconfigured.
func (r *Runner) WithPush(svc *push.Service, sender push.Sender) *Runner {
	r.pushes = svc
	r.fcm = sender
	return r
}

// WithFleet enables WireGuard handshake sync into routers.status / last_handshake_at.
func (r *Runner) WithFleet(f *fleet.Service) *Runner {
	r.fleet = f
	return r
}

// WithPayments attaches webhook fulfill/verify worker side.
func (r *Runner) WithPayments(p *payments.Service) *Runner {
	r.pay = p
	return r
}

// WithRadiusSecret sets the platform RADIUS packet secret used for CoA.
func (r *Runner) WithRadiusSecret(secret string) *Runner {
	r.radiusSecret = strings.TrimSpace(secret)
	return r
}

// Run loops until context cancel.
func (r *Runner) Run(ctx context.Context) {
	t := time.NewTicker(r.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			for i := 0; i < r.drainPerTick; i++ {
				claimed, err := r.claimOnce(ctx)
				if err != nil {
					slog.Error("outbox claim", "error", err, "component", "worker")
				}
				if !claimed {
					break
				}
			}
			if time.Since(r.lastAcct) >= r.acctEvery {
				if err := acctsync.Sync(ctx, r.pool); err != nil {
					slog.Error("acct sync", "error", err, "component", "worker")
				}
				r.lastAcct = time.Now()
			}
			if time.Since(r.lastSweep) >= r.sweepEvery {
				if r.grace != nil {
					if n, err := r.grace.SweepExpired(ctx); err != nil {
						slog.Error("grace sweep", "error", err, "component", "worker")
					} else if n > 0 {
						slog.Info("grace sweep", "expired_intents", n, "component", "worker")
					}
				}
				// Hard-stop expired entitlements: CoA disconnect; keep radcheck until revoke
				if n, err := r.sweepExpiredEntitlements(ctx); err != nil {
					slog.Error("entitlement expiry sweep", "error", err, "component", "worker")
				} else if n > 0 {
					slog.Info("entitlement expiry sweep", "expired", n, "component", "worker")
				}
				if n, err := acctsync.CloseStale(ctx, r.pool, 4*time.Minute); err != nil {
					slog.Error("stale acct sweep", "error", err, "component", "worker")
				} else if n > 0 {
					slog.Info("stale acct sweep", "closed", n, "component", "worker")
				}
				r.lastSweep = time.Now()
			}
			// Hourly ghost-session remediation: orphaned radacct rows (NAS never
			// sent Stop) are closed with acctstoptime = last activity so user
			// quotas / Simultaneous-Use slots are released without inflating
			// billed duration. Backstop behind the 15s CloseStale fast path.
			if r.lastGhost.IsZero() || time.Since(r.lastGhost) >= r.ghostEvery {
				if n, err := acctsync.PurgeGhosts(ctx, r.pool, time.Hour); err != nil {
					slog.Error("ghost acct purge", "error", err, "component", "worker")
				} else if n > 0 {
					slog.Info("ghost acct purge", "purged", n, "component", "worker")
				}
				r.lastGhost = time.Now()
			}
			// Retention loops (HP-21/23): expiry reminders + wallet auto-renew.
			if r.retention != nil && (r.lastRemind.IsZero() || time.Since(r.lastRemind) >= r.remindEvery) {
				if n, err := r.retention.SweepReminders(ctx); err != nil {
					slog.Error("reminder sweep", "error", err, "component", "worker")
				} else if n > 0 {
					slog.Info("reminder sweep", "sent", n, "component", "worker")
				}
				r.lastRemind = time.Now()
			}
			if r.retention != nil && (r.lastRenew.IsZero() || time.Since(r.lastRenew) >= r.renewEvery) {
				if n, err := r.retention.SweepRenewals(ctx); err != nil {
					slog.Error("auto-renew sweep", "error", err, "component", "worker")
				} else if n > 0 {
					slog.Info("auto-renew sweep", "renewed", n, "component", "worker")
				}
				r.lastRenew = time.Now()
			}
			// Allowance re-injection: heartbeat loss > 30 min extends active
			// vouchers by outage duration + 15 min buffer (billing integrity).
			if r.comp != nil && (r.lastComp.IsZero() || time.Since(r.lastComp) >= r.compEvery) {
				if err := r.comp.Sweep(ctx); err != nil {
					slog.Error("compensation sweep", "error", err, "component", "worker")
				}
				r.lastComp = time.Now()
			}
			if r.fleet != nil && time.Since(r.lastHandshake) >= r.handshakeEvery {
				if n, err := r.fleet.SyncHandshakes(ctx); err != nil {
					slog.Error("wg handshake sync", "error", err, "component", "worker")
				} else if n > 0 {
					slog.Info("wg handshake sync", "updated", n, "component", "worker")
				}
				// Pull CPU/memory from RouterOS API over WG when credentials exist
				if n, err := r.fleet.SyncRouterMetrics(ctx); err != nil {
					slog.Error("ros metrics sync", "error", err, "component", "worker")
				} else if n > 0 {
					slog.Info("ros metrics sync", "updated", n, "component", "worker")
				}
				r.lastHandshake = time.Now()
			}
			// Reconcile DB peers → hub (recovers from silent upsert failures / restarts)
			if r.fleet != nil && (r.lastReconcile.IsZero() || time.Since(r.lastReconcile) >= r.reconcileEvery) {
				if n, err := r.fleet.ReconcileHubPeers(ctx); err != nil {
					slog.Error("wg peer reconcile", "error", err, "component", "worker")
				} else if n > 0 {
					slog.Info("wg peer reconcile", "peers", n, "component", "worker")
				}
				r.lastReconcile = time.Now()
			}
			if r.lastPrivacy.IsZero() || time.Since(r.lastPrivacy) >= r.privacyEvery {
				if n, err := privacy.SweepExpiredIdentifiers(ctx, r.pool, privacy.DefaultRetentionDays); err != nil {
					slog.Error("privacy retention", "error", err, "component", "worker")
				} else if n > 0 {
					slog.Info("privacy retention", "cleared", n, "component", "worker")
				}
				r.lastPrivacy = time.Now()
			}
		}
	}
}

// claimOnce claims and processes at most one event. Returns claimed=false when
// the queue is empty so callers can stop draining.
func (r *Runner) claimOnce(ctx context.Context) (bool, error) {
	// Reclaim crashed workers; poison after 25 attempts (Microsoft outbox).
	_, _ = r.pool.Exec(ctx, `
		UPDATE outbox SET status = 'pending', last_error = 'reclaimed stale processing',
		       next_attempt_at = NOW(), updated_at = NOW()
		WHERE status = 'processing' AND COALESCE(updated_at, created_at) < NOW() - interval '2 minutes'
		  AND attempts < 25
	`)
	_, _ = r.pool.Exec(ctx, `
		UPDATE outbox SET status = 'dead', last_error = 'max attempts exceeded', updated_at = NOW()
		WHERE status IN ('pending', 'processing') AND attempts >= 25
	`)

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var (
		id        uuid.UUID
		orgID     uuid.UUID
		eventType string
		payload   json.RawMessage
		attempts  int
	)
	err = tx.QueryRow(ctx, `
		SELECT id, org_id, event_type, payload, attempts
		FROM outbox
		WHERE status = 'pending' AND next_attempt_at <= NOW()
		ORDER BY 
			CASE WHEN event_type IN ('provision', 'verify_and_fulfill') THEN 1 ELSE 2 END ASC,
			created_at ASC
		FOR UPDATE SKIP LOCKED
		LIMIT 1
	`).Scan(&id, &orgID, &eventType, &payload, &attempts)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE outbox SET status = 'processing', attempts = attempts + 1, updated_at = NOW() WHERE id = $1`, id); err != nil {
		return true, err
	}
	if err := tx.Commit(ctx); err != nil {
		return true, err
	}

	var processErr error
	switch eventType {
	case "upgrade":
		processErr = r.handleCoA(ctx, id, orgID, payload, "upgrade")
	case "provision":
		var p struct {
			EntitlementID string `json:"entitlement_id"`
		}
		_ = json.Unmarshal(payload, &p)
		entID, err := uuid.Parse(p.EntitlementID)
		if err != nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'dead', last_error = $2 WHERE id = $1`, id, "bad entitlement_id")
			return true, nil
		}
		processErr = r.provision.ProcessProvision(ctx, id, orgID, entID)
		if processErr == nil && r.comms != nil {
			// best-effort receipt SMS after provision
			var phone *string
			var amount int64
			var ref string
			_ = r.pool.QueryRow(ctx, `
				SELECT e.phone, pi.amount_kobo, pi.paystack_reference
				FROM entitlements e
				LEFT JOIN payment_intents pi ON pi.id = e.payment_intent_id
				WHERE e.id = $1
			`, entID).Scan(&phone, &amount, &ref)
			if phone != nil && *phone != "" {
				_ = r.comms.SendSMS(ctx, orgID, *phone, "payment_receipt", comms.ReceiptBody(amount, ref))
			}
		}
	case "revoke", "coa_disconnect":
		processErr = r.handleCoA(ctx, id, orgID, payload, "disconnect")
	case "send_sms":
		processErr = r.handleSMS(ctx, id, orgID, payload)
	case "send_whatsapp":
		processErr = r.handleWA(ctx, id, orgID, payload)
	case "send_telegram":
		processErr = r.handleTG(ctx, id, orgID, payload)
	case "router_push":
		if r.pushes == nil || r.fcm == nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'fcm_unconfigured' WHERE id = $1`, id)
			return true, nil
		}
		processErr = r.pushes.Deliver(ctx, orgID, payload, r.fcm)
	case "router_hardening":
		if r.fleet == nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'fleet_unconfigured' WHERE id = $1`, id)
			return true, nil
		}
		var p struct {
			RouterID string `json:"router_id"`
		}
		if err := json.Unmarshal(payload, &p); err != nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'dead', last_error = $2 WHERE id = $1`, id, "bad router_hardening payload")
			return true, nil
		}
		rid, err := uuid.Parse(p.RouterID)
		if err != nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'dead', last_error = $2 WHERE id = $1`, id, "bad router_id")
			return true, nil
		}
		// RB-06: the auto-push re-enqueues itself via the next SyncHandshakes
		// sweep until it succeeds (hardening_pushed_at stays NULL on failure),
		// so worker-level retries add little — mark terminal outcomes done.
		processErr = r.fleet.AutoHardeningPush(ctx, orgID, rid)
		if processErr != nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = $2 WHERE id = $1`, id, "hardening push deferred: "+processErr.Error())
			return true, nil
		}
	case "verify_and_fulfill":
		if r.pay == nil {
			processErr = errors.New("payments fulfiller not configured")
			break
		}
		var hint payments.PaidHint
		if err := json.Unmarshal(payload, &hint); err != nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'dead', last_error = $2 WHERE id = $1`, id, "bad paid hint")
			return true, nil
		}
		processErr = r.pay.FulfillPaidHint(ctx, orgID, hint)
		if errors.Is(processErr, payments.ErrNotPaid) {
			// Provider says not paid — do not retry forever.
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'not_paid' WHERE id = $1`, id)
			return true, nil
		}
		if errors.Is(processErr, payments.ErrConflict) {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'terminal' WHERE id = $1`, id)
			return true, nil
		}
	default:
		_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'noop event' WHERE id = $1`, id)
		return true, nil
	}

	if processErr != nil {
		if attempts >= 3 {
			_, _ = r.pool.Exec(ctx, `
				UPDATE outbox SET status = 'dead', last_error = $2, processed_at = NOW()
				WHERE id = $1 AND status = 'processing'
			`, id, "max_retries_exceeded: "+processErr.Error())
			slog.Warn("outbox event permanently failed after retries", "id", id, "type", eventType, "attempts", attempts, "error", processErr)
			return true, nil
		}
		_, _ = r.pool.Exec(ctx, `
			UPDATE outbox SET status = 'pending', last_error = $2, next_attempt_at = NOW() + interval '10 seconds'
			WHERE id = $1 AND status = 'processing'
		`, id, processErr.Error())
		return true, processErr
	}
	// provision marks done itself; ensure others marked done
	if eventType != "provision" {
		_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW() WHERE id = $1`, id)
	}
	return true, nil
}

func (r *Runner) handleCoA(ctx context.Context, outboxID, orgID uuid.UUID, payload json.RawMessage, action string) error {
	var p struct {
		EntitlementID  string `json:"entitlement_id"`
		Reason         string `json:"reason"`
		SessionTimeout string `json:"session_timeout"`
		RateLimit      string `json:"rate_limit"`
	}
	_ = json.Unmarshal(payload, &p)
	entID, err := uuid.Parse(p.EntitlementID)
	if err != nil {
		return err
	}
	var (
		username, nasID string
		acct            *string
		wgIP            *string
		routerWG        *string
	)
	err = r.pool.QueryRow(ctx, `
		SELECT COALESCE(sb.radius_username,''), COALESCE(sb.nas_identifier, r.nas_identifier, ''),
		       sb.acct_session_id, sb.wg_coa_target_ip::text, r.wg_allowed_ip::text
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		LEFT JOIN routers r ON r.id = COALESCE(sb.nas_id, e.router_id)
		WHERE e.id = $1
	`, entID).Scan(&username, &nasID, &acct, &wgIP, &routerWG)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	// Device-verified (2026-10-05): the binding's acct_session_id goes stale on
	// every re-auth (80000015 → 80000016 on the bench) and RouterOS CoA with a
	// stale id is silently dropped. Prefer the LIVE open-session id from
	// radacct; fall back to the binding snapshot.
	if username != "" {
		var live *string
		if err := r.pool.QueryRow(ctx, `
			SELECT acctsessionid FROM radacct
			WHERE username = $1 AND acctstoptime IS NULL
			ORDER BY acctstarttime DESC LIMIT 1
		`, username).Scan(&live); err == nil && live != nil && *live != "" {
			acct = live
		}
	}
	target := ""
	if wgIP != nil && *wgIP != "" {
		target = strings.Split(*wgIP, "/")[0]
	} else if routerWG != nil && *routerWG != "" {
		target = strings.Split(*routerWG, "/")[0]
	}
	sess := ""
	if acct != nil {
		sess = *acct
	}
	secret := r.packetSecret(ctx)
	if action != "upgrade" {
		// Keep radcheck on time expiry so Expiration/Session-Timeout still
		// reject reconnects without a "user vanished" race. Wipe only on
		// revoke, admin kick, or data exhaust — before CoA so re-login
		// cannot succeed while DM is in flight.
		wipe := p.Reason != "time_expired" && p.Reason != "expired"
		if wipe && username != "" {
			_, _ = r.pool.Exec(ctx, `DELETE FROM radcheck WHERE username = $1`, username)
			_, _ = r.pool.Exec(ctx, `DELETE FROM radreply WHERE username = $1`, username)
		}
		newStatus := "revoked"
		if p.Reason == "time_expired" || p.Reason == "data_exhausted" || p.Reason == "expired" {
			newStatus = "expired"
		}
		_, _ = r.pool.Exec(ctx, `
			UPDATE entitlements SET status = $2, updated_at = NOW()
			WHERE id = $1 AND status IN ('active','grace','pending_fulfillment')
		`, entID, newStatus)
		// Device-verified (2026-10-05): RouterOS silently ignores CoA for a
		// session that no longer exists, so a double kick retried until the
		// poison limit. If nothing is open for this user, the disconnect is
		// already complete — mark done with the honest note.
		var openSessions int
		if username != "" {
			_ = r.pool.QueryRow(ctx,
				`SELECT count(*) FROM radacct WHERE username = $1 AND acctstoptime IS NULL`,
				username).Scan(&openSessions)
		}
		if openSessions == 0 {
			_, _ = r.pool.Exec(ctx,
				`UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'session already closed' WHERE id = $1`,
				outboxID)
			return nil
		}
	}
	if r.hub != nil && target != "" && username != "" {
		attrs := map[string]string{}
		if action == "upgrade" && p.SessionTimeout != "" {
			attrs["Session-Timeout"] = p.SessionTimeout
		}
		if action == "upgrade" && p.RateLimit != "" {
			attrs["Mikrotik-Rate-Limit"] = p.RateLimit
		}
		resp, err := r.hub.SendCoA(ctx, fleet.CoARequest{
			TargetIP: target, NasIdentifier: nasID, AcctSessionID: sess,
			Username: username, Action: action, Secret: secret, Port: 3799,
			Attributes: attrs,
		})
		// RB bench fallback (2026-10-05): RouterOS 7.24 silently drops CoA for
		// sessions whose acct-session-id it does not recognize. When a
		// DISCONNECT gets no ACK and the fleet push plane is available, remove
		// the hotspot session via the guarded ROS op instead — same outcome,
		// proven channel.
		if err != nil && action == "disconnect" && r.fleet != nil && target != "" && username != "" {
			fbOut, _ := r.fleet.HotspotDisconnectByBinding(ctx, entID)
			if fbOut.Applied {
				slog.Info("disconnect applied via ros fallback", "target", target, "user", username, "component", "worker")
				return nil
			}
			slog.Warn("disconnect ros fallback did not apply", "reason", fbOut.Reason, "component", "worker")
		}
		if err != nil {
			if action == "upgrade" && upgradeNAKDone(resp.Code) {
				slog.Info("coa upgrade session already gone", "target", target, "user", username, "code", resp.Code, "component", "worker")
				return nil
			}
			slog.Warn("coa send", "error", err, "target", target, "user", username, "code", resp.Code)
			return err
		}
		if action != "upgrade" && resp.Accepted && username != "" {
			_, _ = r.pool.Exec(ctx, `
				UPDATE radacct
				SET acctstoptime = NOW(),
				    acctterminatecause = 'Admin-Reset'
				WHERE username = $1 AND acctstoptime IS NULL
				  AND ($2 = '' OR acctsessionid = $2)
			`, username, sess)
		}
	}
	_ = outboxID
	return nil
}

// upgradeNAKDone is true when the router answered but has no session left.
// The extended Expiration is already in SQL; retrying cannot recreate the session.
func upgradeNAKDone(code string) bool {
	return code == "CoA-NAK"
}

func (r *Runner) packetSecret(ctx context.Context) string {
	if r.radiusSecret != "" {
		return r.radiusSecret
	}
	var secret string
	err := r.pool.QueryRow(ctx, `
		SELECT secret FROM nas WHERE nasname = '0.0.0.0/0' ORDER BY id DESC LIMIT 1
	`).Scan(&secret)
	if err == nil && secret != "" {
		return secret
	}
	return ""
}

// sweepExpiredEntitlements hard-stops packages past expires_at (time exhaustion).
func (r *Runner) sweepExpiredEntitlements(ctx context.Context) (int, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT e.id, e.org_id FROM entitlements e
		WHERE e.status IN ('active','grace') AND e.expires_at <= NOW()
		LIMIT 200
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var entID, orgID uuid.UUID
		if err := rows.Scan(&entID, &orgID); err != nil {
			return n, err
		}
		payload, _ := json.Marshal(map[string]string{
			"entitlement_id": entID.String(),
			"reason":         "time_expired",
		})
		_, _ = r.pool.Exec(ctx, `
			INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
			VALUES ($1, 'entitlement', $2, 'coa_disconnect', $3)
		`, orgID, entID, payload)
		// Mark expired immediately so UI reflects stop even if CoA is slow.
		_, _ = r.pool.Exec(ctx, `
			UPDATE entitlements SET status = 'expired', updated_at = NOW() WHERE id = $1
		`, entID)
		n++
	}
	return n, rows.Err()
}

func (r *Runner) handleSMS(ctx context.Context, id, orgID uuid.UUID, payload json.RawMessage) error {
	var p struct {
		Phone string `json:"phone"`
		Body  string `json:"body"`
		Event string `json:"event_type"`
	}
	_ = json.Unmarshal(payload, &p)
	if p.Event == "" {
		p.Event = "payment_receipt"
	}
	if r.comms == nil {
		return nil
	}
	return r.comms.SendSMS(ctx, orgID, p.Phone, p.Event, p.Body)
}

func (r *Runner) handleWA(ctx context.Context, id, orgID uuid.UUID, payload json.RawMessage) error {
	var p struct {
		Phone string `json:"phone"`
		Event string `json:"event_type"`
	}
	_ = json.Unmarshal(payload, &p)
	if p.Event == "" {
		p.Event = "payment_receipt"
	}
	if r.comms == nil {
		return nil
	}
	return r.comms.SendWhatsApp(ctx, orgID, p.Phone, p.Event)
}

func (r *Runner) handleTG(ctx context.Context, id, orgID uuid.UUID, payload json.RawMessage) error {
	var p struct {
		ChatID string `json:"chat_id"`
		Text   string `json:"text"`
		Event  string `json:"event_type"`
	}
	_ = json.Unmarshal(payload, &p)
	if p.Event == "" {
		p.Event = "admin_alert"
	}
	if r.comms == nil {
		return nil
	}
	return r.comms.SendTelegram(ctx, orgID, p.ChatID, p.Event, p.Text)
}
