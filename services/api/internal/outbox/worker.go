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
	"github.com/salanium/syntropy/services/api/internal/accounting"
	"github.com/salanium/syntropy/services/api/internal/acctsync"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/comms"
	"github.com/salanium/syntropy/services/api/internal/compensation"
	"github.com/salanium/syntropy/services/api/internal/customeraccounts"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/grace"
	"github.com/salanium/syntropy/services/api/internal/metrics"
	"github.com/salanium/syntropy/services/api/internal/payments"
	"github.com/salanium/syntropy/services/api/internal/platformadmin"
	"github.com/salanium/syntropy/services/api/internal/platformbilling"
	"github.com/salanium/syntropy/services/api/internal/privacy"
	"github.com/salanium/syntropy/services/api/internal/push"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
	"github.com/salanium/syntropy/services/api/internal/retention"
	"github.com/salanium/syntropy/services/api/internal/support"
)

// Runner claims outbox events and runs periodic sweepers.
type Runner struct {
	pool                *pgxpool.Pool
	provision           *radiuswriter.Provisioner
	hub                 *fleet.HubClient
	fleet               *fleet.Service
	comms               *comms.Service
	grace               *grace.Service
	pay                 *payments.Service
	radiusSecret        string
	interval            time.Duration
	acctEvery           time.Duration
	sweepEvery          time.Duration
	handshakeEvery      time.Duration
	reconcileEvery      time.Duration
	lastAcct            time.Time
	lastSweep           time.Time
	lastHandshake       time.Time
	lastReconcile       time.Time
	lastAcctHealth      time.Time
	acctHealthStreak    int
	lastPrivacy         time.Time
	privacyEvery        time.Duration
	zeroSince           time.Time
	acctBase            float64
	comp                *compensation.Service
	compEvery           time.Duration
	lastComp            time.Time
	ghostEvery          time.Duration
	lastGhost           time.Time
	retention           *retention.Service
	remindEvery         time.Duration
	lastRemind          time.Time
	renewEvery          time.Duration
	lastRenew           time.Time
	auditEvery          time.Duration
	lastAudit           time.Time
	archiveEvery        time.Duration
	lastArchive         time.Time
	lastFinance         time.Time
	platformSweep       bool
	platformPastDueDays int
	// drainPerTick bounds how many outbox events are drained back-to-back
	// within one ticker interval so bursts (e.g. a 200-event CoA sweep) do not
	// sit at 30 events/min behind head-of-line blocking.
	drainPerTick   int
	pushes         *push.Service
	fcm            push.Sender
	acctFreshAfter time.Duration
	acctStaleAfter time.Duration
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
		auditEvery:     6 * time.Hour,
		archiveEvery:   24 * time.Hour,
		drainPerTick:   50,
		acctFreshAfter: 150 * time.Second,
		acctStaleAfter: 4 * time.Minute,
	}
}

// WithAccountingWindows sets the live-session and stale-close thresholds.
func (r *Runner) WithAccountingWindows(fresh, stale time.Duration) *Runner {
	if fresh > 0 {
		r.acctFreshAfter = fresh
	}
	if stale > 0 {
		r.acctStaleAfter = stale
	}
	return r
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

// WithPlatformSweep runs the subscription sweep beside the minute finance loop.
// Operator rows are skipped inside the sweep. Off unless the billing flag is on.
func (r *Runner) WithPlatformSweep(pastDueDays int) *Runner {
	r.platformSweep = true
	if pastDueDays <= 0 {
		pastDueDays = 7
	}
	r.platformPastDueDays = pastDueDays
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
				started := time.Now()
				err := acctsync.Sync(ctx, r.pool)
				metrics.NoteAccountingSync(err)
				metrics.NoteAccountingSyncDuration(time.Since(started))
				if err != nil {
					slog.Error("acct sync", "error", err, "component", "worker")
				}
				r.lastAcct = time.Now()
			}
			if time.Since(r.lastAcctHealth) >= r.reconcileEvery {
				health, err := acctsync.ReadHealth(ctx, r.pool, r.acctFreshAfter)
				if err != nil {
					slog.Error("accounting health", "error", err, "component", "worker")
				} else {
					metrics.SetAccountingHealth(health.MissingStarts, health.StaleOpenSessions, health.UsageMismatches, health.CounterRegressions, health.FreshClosedSessions)
					if health.MissingStarts+health.StaleOpenSessions+health.UsageMismatches+health.CounterRegressions+health.FreshClosedSessions > 0 {
						r.acctHealthStreak++
					} else {
						r.acctHealthStreak = 0
					}
					metrics.AccountingMismatchStreak.Store(int64(r.acctHealthStreak))
					snap := acctsync.Snapshot{Health: health, ConsecutiveMismatches: r.acctHealthStreak}
					if n := metrics.AccountingSyncSuccessNanos.Load(); n > 0 {
						snap.SyncLagSeconds = int(time.Since(time.Unix(0, n)).Seconds())
					}
					alerts := acctsync.Evaluate(snap)
					ids := make([]string, 0, len(alerts))
					critical := false
					for _, a := range alerts {
						ids = append(ids, a.ID)
						if a.Severity == "critical" {
							critical = true
						}
					}
					if r.acctHealthStreak >= 2 || critical {
						slog.Warn("accounting health mismatch", "alerts", ids, "missing_starts", health.MissingStarts,
							"stale_open", health.StaleOpenSessions, "usage_mismatches", health.UsageMismatches,
							"counter_regressions", health.CounterRegressions, "fresh_closed_sessions", health.FreshClosedSessions, "consecutive_checks", r.acctHealthStreak, "component", "worker")
					}
				}
				r.lastAcctHealth = time.Now()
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
				if n, processed, err := acctsync.ReconcileNASGenerations(ctx, r.pool, r.acctStaleAfter); err != nil {
					slog.Error("NAS generation reconciliation", "error", err, "component", "worker")
				} else {
					metrics.AddAccountingStaleClosed(int(n))
					if processed > 0 {
						slog.Info("NAS generation reconciliation", "closed", n, "events", processed, "component", "worker")
					}
				}
				if n, err := acctsync.CloseStale(ctx, r.pool, r.acctStaleAfter); err != nil {
					slog.Error("stale acct sweep", "error", err, "component", "worker")
				} else if n > 0 {
					metrics.AddAccountingStaleClosed(n)
					slog.Info("stale acct sweep", "closed", n, "component", "worker")
				}
				if n, err := acctsync.ReconcileReservations(ctx, r.pool, r.acctStaleAfter); err != nil {
					slog.Error("authorization reservation sweep", "error", err, "component", "worker")
				} else if n > 0 {
					slog.Info("authorization reservation sweep", "released", n, "component", "worker")
				}
				if n, err := platformadmin.SweepExpiredExports(ctx, r.pool); err != nil {
					slog.Error("platform export sweep", "error", err, "component", "worker")
				} else if n > 0 {
					slog.Info("platform export sweep", "deleted", n, "component", "worker")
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
				if err := customeraccounts.Cleanup(ctx, r.pool); err != nil {
					slog.Error("customer session cleanup", "error", err, "component", "worker")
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
			if r.lastFinance.IsZero() || time.Since(r.lastFinance) >= time.Minute {
				finance := accounting.NewService(r.pool)
				if _, err := finance.Recognize(ctx); err != nil {
					slog.Error("financial recognition failed", "error", err)
				}
				if r.pay != nil {
					if _, err := r.pay.RecoverPending(ctx, 30); err != nil {
						slog.Error("payment recovery failed", "error", err)
					}
					if _, err := r.pay.ProcessAdjustments(ctx, 30); err != nil {
						slog.Error("financial adjustment processing failed", "error", err)
					}
				}
				r.lastFinance = time.Now()
				if r.platformSweep {
					if n, err := platformbilling.Sweep(ctx, r.pool, r.platformPastDueDays); err != nil {
						slog.Error("platform subscription sweep", "error", err, "component", "worker")
					} else if n > 0 {
						slog.Info("platform subscription sweep", "updated", n, "component", "worker")
					}
				}
			}

			// Allowance re-injection: heartbeat loss credits each entitlement
			// for the paid time that overlapped the outage.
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
				// Same sweep as the MAC scrub. Deletes stopped rows only.
				if n, err := privacy.DeleteStoppedRadacct(ctx, r.pool); err != nil {
					slog.Error("radacct retention", "error", err, "component", "worker")
				} else {
					metrics.AddRadacctRowsDeleted(n)
					r.noteRadacctRetention(ctx, n)
				}
				r.lastPrivacy = time.Now()
			}
			// Audit integrity (000047): verify the hash chain on a schedule —
			// the verification row doubles as proof the control operates —
			// and keep the hot window to ~90 days.
			if r.lastAudit.IsZero() || time.Since(r.lastAudit) >= r.auditEvery {
				r.verifyAuditChain(ctx)
				r.lastAudit = time.Now()
			}
			if r.lastArchive.IsZero() || time.Since(r.lastArchive) >= r.archiveEvery {
				if n, err := auditlog.ArchiveCold(ctx, r.pool, 90); err != nil {
					slog.Error("audit archive", "error", err, "component", "worker")
				} else if n > 0 {
					slog.Info("audit archive", "archived", n, "component", "worker")
				}
				r.lastArchive = time.Now()
			}
		}
	}
}

// radacctAlertWindow is how long a zero-delete streak may climb before the
// retention job logs an alert. A worker restart clears the streak.
const radacctAlertWindow = 7 * 24 * time.Hour

// noteRadacctRetention logs radacct_rows_deleted for this run and the
// planner's row estimate. If that estimate climbs for seven days while
// every run deletes nothing, log an alert. Do not raise the SQL pool.
func (r *Runner) noteRadacctRetention(ctx context.Context, deleted int64) {
	var estimate float64
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(c.reltuples, -1)::float8
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relname = 'radacct' AND n.nspname = 'public'
	`).Scan(&estimate)
	if err != nil {
		slog.Error("radacct retention estimate", "error", err, "component", "worker")
		estimate = -1
	}
	slog.Info("radacct_rows_deleted",
		"count", deleted,
		"total", metrics.RadacctRowsDeleted.Load(),
		"estimate", estimate,
		"component", "worker",
	)
	// A delete, or no estimate, ends the streak. Zero deletes remember the
	// estimate at the start of the streak. Flat samples do not reset it.
	if deleted > 0 || estimate < 0 {
		r.zeroSince = time.Time{}
		return
	}
	now := time.Now()
	if r.zeroSince.IsZero() {
		r.zeroSince = now
		r.acctBase = estimate
		return
	}
	if estimate > r.acctBase && now.Sub(r.zeroSince) >= radacctAlertWindow {
		slog.Error("radacct retention alert",
			"alert", "radacct_rows_deleted zero for seven days while row estimate climbed",
			"radacct_rows_deleted", deleted,
			"radacct_rows_estimate", estimate,
			"component", "worker",
		)
	}
}

// verifyAuditChain walks the full audit hash chain and records the outcome.
// A broken chain is the loudest signal this system can produce: history was
// altered after the fact (PCI DSS 10.3 / NIST AU-9).
func (r *Runner) verifyAuditChain(ctx context.Context) {
	rep, err := auditlog.VerifyChain(ctx, r.pool)
	if err != nil {
		slog.Error("audit chain verify failed to run", "error", err, "component", "worker")
		return
	}
	outcome, reason := auditlog.OutcomeSuccess, ""
	if rep.Broken > 0 {
		outcome, reason = auditlog.OutcomeFailure, "AUDIT_CHAIN_BROKEN"
		slog.Error("AUDIT CHAIN BROKEN — audit history tampered or corrupted",
			"broken", rep.Broken, "total", rep.Total,
			"first_broken_id", rep.FirstBrokenID, "component", "worker")
	}
	auditlog.RecordStandalone(ctx, r.pool, auditlog.Event{
		ActorType:  auditlog.ActorSystem,
		Action:     "audit.chain_verify",
		EntityType: "audit",
		Outcome:    outcome,
		Reason:     reason,
		Metadata: map[string]any{
			"total":           rep.Total,
			"broken":          rep.Broken,
			"first_broken_id": rep.FirstBrokenID,
		},
	})
}

// auditDeadLetter records an outbox event that will never be retried. A dead
// letter is an invisible operational failure — a refund not sent, a session
// not revoked — so it belongs in the audit trail, not just the logs.
func (r *Runner) auditDeadLetter(ctx context.Context, orgID, id uuid.UUID, eventType, lastError string) {
	if len(lastError) > 300 {
		lastError = lastError[:300]
	}
	auditlog.RecordStandalone(ctx, r.pool, auditlog.Event{
		OrgID:      &orgID,
		ActorType:  auditlog.ActorSystem,
		Action:     "outbox.dead_letter",
		EntityType: "outbox",
		EntityID:   &id,
		Outcome:    auditlog.OutcomeFailure,
		Reason:     "OUTBOX_DEAD",
		Metadata: map[string]any{
			"event_type": eventType,
			"last_error": lastError,
		},
	})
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
	deadRows, err := r.pool.Query(ctx, `
		UPDATE outbox SET status = 'dead', last_error = 'max attempts exceeded', updated_at = NOW()
		WHERE status IN ('pending', 'processing') AND attempts >= 25
		RETURNING id, org_id, event_type
	`)
	if err == nil {
		for deadRows.Next() {
			var deadID, deadOrg uuid.UUID
			var deadEvent string
			if err := deadRows.Scan(&deadID, &deadOrg, &deadEvent); err != nil {
				break
			}
			r.auditDeadLetter(ctx, deadOrg, deadID, deadEvent, "max attempts exceeded")
		}
		deadRows.Close()
	}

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
	defer func() {
		switch eventType {
		case "coa_disconnect", "provision", "send_sms":
			support.ObserveOutboxOutcome(ctx, r.pool, id)
		}
	}()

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
		if eventType == "coa_disconnect" && isTakeoverPayload(payload) {
			// Keeps credentials: only the old phone's session ends.
			processErr = r.TakeoverKicker().Kick(ctx, orgID, payload)
			break
		}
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
	case "router_stage2":
		if r.fleet == nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'fleet_unconfigured' WHERE id = $1`, id)
			return true, nil
		}
		var sp struct {
			RouterID string `json:"router_id"`
			ApplyID  string `json:"apply_id"`
		}
		if err := json.Unmarshal(payload, &sp); err != nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'dead', last_error = $2 WHERE id = $1`, id, "bad router_stage2 payload")
			return true, nil
		}
		sid, err := uuid.Parse(sp.RouterID)
		if err != nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'dead', last_error = $2 WHERE id = $1`, id, "bad router_id")
			return true, nil
		}
		var applyID uuid.UUID
		if sp.ApplyID != "" {
			applyID, err = uuid.Parse(sp.ApplyID)
			if err != nil {
				_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'dead', last_error = $2 WHERE id = $1`, id, "bad apply_id")
				return true, nil
			}
		}
		processErr = r.fleet.ApplyStage2(ctx, orgID, sid, applyID)
		if processErr != nil {
			if fleet.IsTransientStage2Error(processErr.Error()) {
				return true, processErr
			}
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = $2 WHERE id = $1`, id, "stage2 deferred: "+processErr.Error())
			return true, nil
		}
	case "router_inspect":
		if r.fleet == nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'fleet_unconfigured' WHERE id = $1`, id)
			return true, nil
		}
		var sp struct {
			RouterID string `json:"router_id"`
		}
		if err := json.Unmarshal(payload, &sp); err != nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'dead', last_error = $2 WHERE id = $1`, id, "bad router_inspect payload")
			return true, nil
		}
		sid, err := uuid.Parse(sp.RouterID)
		if err != nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'dead', last_error = $2 WHERE id = $1`, id, "bad router_id")
			return true, nil
		}
		processErr = r.fleet.InspectStage2Network(ctx, orgID, sid)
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
	case EventSiteNASRefresh:
		processErr = r.handleSiteNASRefresh(ctx, orgID, payload)
		if isBadPayload(processErr) {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'dead', last_error = $2 WHERE id = $1`, id, "bad radius_site_nas_refresh payload")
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
		if errors.Is(processErr, payments.ErrConflict) {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'terminal' WHERE id = $1`, id)
			return true, nil
		}
	default:
		_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'noop event' WHERE id = $1`, id)
		return true, nil
	}

	if processErr != nil {
		if attempts >= 24 {
			_, _ = r.pool.Exec(ctx, `
				UPDATE outbox SET status = 'dead', last_error = $2, processed_at = NOW()
				WHERE id = $1 AND status = 'processing'
			`, id, "max_retries_exceeded: "+processErr.Error())
			r.auditDeadLetter(ctx, orgID, id, eventType, "max_retries_exceeded: "+processErr.Error())
			slog.Warn("outbox event permanently failed after retries", "id", id, "type", eventType, "attempts", attempts, "error", processErr)
			return true, nil
		}
		_, _ = r.pool.Exec(ctx, `
			UPDATE outbox SET status = 'pending', last_error = $2, next_attempt_at = NOW() + LEAST(3600,10 * power(2,LEAST(attempts,9))) * interval '1 second'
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
		EntitlementID       string `json:"entitlement_id"`
		Reason              string `json:"reason"`
		SessionTimeout      string `json:"session_timeout"`
		RateLimit           string `json:"rate_limit"`
		AcctUniqueID        string `json:"acct_unique_id"`
		PreserveEntitlement bool   `json:"preserve_entitlement"`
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
		SELECT COALESCE(NULLIF(sb.radius_username, ''), NULLIF(e.radius_username, ''), ''), COALESCE(sb.nas_identifier, r.nas_identifier, ''),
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
	liveSess, liveTarget, err := r.liveSessionUniqueChecked(ctx, orgID, username, p.AcctUniqueID)
	if err != nil {
		return err
	}
	if p.AcctUniqueID != "" && liveSess == "" {
		_, _ = r.pool.Exec(ctx,
			`UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'target session already closed' WHERE id = $1`,
			outboxID)
		return nil
	}
	if liveSess != "" {
		acct = &liveSess
	}
	target := ""
	if liveTarget != "" {
		// Site roaming: the phone may now be on a sibling router of the site.
		target = liveTarget
	} else if wgIP != nil && *wgIP != "" {
		target = strings.Split(*wgIP, "/")[0]
	} else if routerWG != nil && *routerWG != "" {
		target = strings.Split(*routerWG, "/")[0]
	}
	sess := ""
	if acct != nil {
		sess = *acct
	}
	secret := r.secretForNAS(ctx, target)
	sessionOpen := false
	if action != "upgrade" {
		if !p.PreserveEntitlement {
			// Keep radcheck on time expiry so Expiration/Session-Timeout still
			// reject reconnects without a "user vanished" race. Wipe only on
			// revoke or data exhaust — before CoA so re-login cannot succeed
			// while DM is in flight. Explicit admin session kicks preserve access.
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
		}
		// A missing target is already complete. For a session-scoped kick, other
		// open devices do not make this operation incomplete.
		var openSessions int
		if username != "" {
			_ = r.pool.QueryRow(ctx,
				`SELECT count(*) FROM radacct
				 WHERE username = $1 AND acctstoptime IS NULL
				   AND ($2 = '' OR acctuniqueid = $2)`,
				username, p.AcctUniqueID).Scan(&openSessions)
		}
		if openSessions == 0 {
			_, _ = r.pool.Exec(ctx,
				`UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'session already closed' WHERE id = $1`,
				outboxID)
			return nil
		}
		sessionOpen = true
	} else if username != "" && !sessionStillOpen(ctx, r, username) {
		// An upgrade for a session that already stopped has nothing to change.
		// Retrying it used to sit on a silent NAS until the outbox lag tripped /readyz.
		_, _ = r.pool.Exec(ctx,
			`UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'session already closed' WHERE id = $1`,
			outboxID)
		return nil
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
		metrics.NoteCoAResponse(resp.Code, resp.Accepted, err)
		// RB bench fallback (2026-10-05): RouterOS 7.24 silently drops CoA for
		// sessions whose acct-session-id it does not recognize. When a
		// DISCONNECT gets no ACK and the fleet push plane is available, remove
		// the hotspot session via the guarded ROS op instead — same outcome,
		// proven channel.
		if err != nil && (action == "disconnect" || action == "upgrade") && r.fleet != nil && target != "" && username != "" {
			var fbOut fleet.PushOutcome
			if p.AcctUniqueID != "" {
				fbOut, _ = r.fleet.HotspotDisconnectSessionByBinding(ctx, entID, p.AcctUniqueID)
			} else {
				fbOut, _ = r.fleet.HotspotDisconnectByBinding(ctx, entID)
			}
			if fbOut.Applied {
				metrics.NoteCoARouterFallback()
				slog.Info("session reset via ros fallback", "target", target, "user", username, "action", action, "component", "worker")
				return nil
			}
			slog.Warn("session reset ros fallback did not apply", "reason", fbOut.Reason, "action", action, "component", "worker")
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
			sessionOpen = false
		}
	}
	if sessionOpen {
		return errors.New("hotspot session still open")
	}
	_ = outboxID
	return nil
}

// upgradeNAKDone is true when the router answered but has no session left.
// The extended Expiration is already in SQL; retrying cannot recreate the session.
// liveSession is the newest open accounting session for username and, when
// its NAS address belongs to one of orgID's routers, that router's tunnel IP.
// A NAS no router of this org owns yields no target (never a foreign CoA).
func (r *Runner) liveSession(ctx context.Context, orgID uuid.UUID, username string) (sess, target string) {
	return r.liveSessionUnique(ctx, orgID, username, "")
}

func (r *Runner) liveSessionUnique(ctx context.Context, orgID uuid.UUID, username, acctUniqueID string) (sess, target string) {
	sess, target, _ = r.liveSessionUniqueChecked(ctx, orgID, username, acctUniqueID)
	return sess, target
}

func (r *Runner) liveSessionUniqueChecked(ctx context.Context, orgID uuid.UUID, username, acctUniqueID string) (sess, target string, err error) {
	if username == "" {
		return "", "", nil
	}
	var s, t *string
	err = r.pool.QueryRow(ctx, `
		SELECT ra.acctsessionid, host(rt.wg_allowed_ip)
		FROM radacct ra
		LEFT JOIN LATERAL (
			SELECT wg_allowed_ip FROM routers
			WHERE org_id = $2 AND wg_allowed_ip IS NOT NULL AND host(wg_allowed_ip) = host(ra.nasipaddress)
			LIMIT 1
		) rt ON true
		WHERE ra.username = $1 AND ra.acctstoptime IS NULL
		  AND ($3 = '' OR ra.acctuniqueid = $3)
		ORDER BY ra.acctstarttime DESC LIMIT 1
	`, username, orgID, acctUniqueID).Scan(&s, &t)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	if s != nil {
		sess = *s
	}
	if t != nil {
		target = *t
	}
	return sess, target, nil
}

func upgradeNAKDone(code string) bool {
	return code == "CoA-NAK"
}

func sessionStillOpen(ctx context.Context, r *Runner, username string) bool {
	var open int
	_ = r.pool.QueryRow(ctx,
		`SELECT count(*) FROM radacct WHERE username = $1 AND acctstoptime IS NULL`,
		username).Scan(&open)
	return open > 0
}

// packetSecret is the platform env secret. syntropy_worker cannot read
// nas.secret; the old SELECT fallback is gone. An empty env stays empty.
func (r *Runner) packetSecret(_ context.Context) string {
	return r.radiusSecret
}

// secretForNAS returns the org secret only after radius_client_seen shows this
// peer used the secret on its nas row. Until that observation, CoA stays on
// the platform secret. This process does not insert radius_client_seen.
func (r *Runner) secretForNAS(ctx context.Context, nasname string) string {
	platform := r.packetSecret(ctx)
	if r.pool == nil {
		return platform
	}
	host := strings.TrimSpace(nasname)
	if i := strings.IndexByte(host, '/'); i >= 0 {
		host = host[:i]
	}
	if host == "" || host == "0.0.0.0" {
		return platform
	}
	var secret *string
	err := r.pool.QueryRow(ctx, `SELECT syntropy_coa_secret($1)`, host).Scan(&secret)
	if err != nil || secret == nil || *secret == "" {
		return platform
	}
	return *secret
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
		auditlog.RecordStandalone(ctx, r.pool, auditlog.Event{
			OrgID:      &orgID,
			ActorType:  auditlog.ActorSystem,
			Action:     "sweep.entitlement_hard_stop",
			EntityType: "entitlement",
			EntityID:   &entID,
			Metadata:   map[string]any{"reason": "time_expired"},
		})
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
