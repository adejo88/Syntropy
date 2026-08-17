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
	"github.com/salanium/syntropy/services/api/internal/comms"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/grace"
	"github.com/salanium/syntropy/services/api/internal/payments"
	"github.com/salanium/syntropy/services/api/internal/privacy"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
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
}

// NewRunner constructs outbox Runner.
func NewRunner(pool *pgxpool.Pool, prov *radiuswriter.Provisioner, hub *fleet.HubClient, cm *comms.Service, gr *grace.Service) *Runner {
	return &Runner{
		pool: pool, provision: prov, hub: hub, comms: cm, grace: gr,
		interval: 2 * time.Second, acctEvery: 30 * time.Second, sweepEvery: 15 * time.Second,
		handshakeEvery: 10 * time.Second,
		reconcileEvery: 60 * time.Second,
		privacyEvery:   6 * time.Hour,
	}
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
			if err := r.claimOnce(ctx); err != nil {
				slog.Error("outbox claim", "error", err, "component", "worker")
			}
			if time.Since(r.lastAcct) >= r.acctEvery {
				if err := r.syncAcct(ctx); err != nil {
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
				if n, err := r.closeStaleAcct(ctx); err != nil {
					slog.Error("stale acct sweep", "error", err, "component", "worker")
				} else if n > 0 {
					slog.Info("stale acct sweep", "closed", n, "component", "worker")
				}
				r.lastSweep = time.Now()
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

func (r *Runner) claimOnce(ctx context.Context) error {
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
		return err
	}
	defer tx.Rollback(ctx)

	var (
		id        uuid.UUID
		orgID     uuid.UUID
		eventType string
		payload   json.RawMessage
	)
	err = tx.QueryRow(ctx, `
		SELECT id, org_id, event_type, payload
		FROM outbox
		WHERE status = 'pending' AND next_attempt_at <= NOW()
		ORDER BY created_at
		FOR UPDATE SKIP LOCKED
		LIMIT 1
	`).Scan(&id, &orgID, &eventType, &payload)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE outbox SET status = 'processing', attempts = attempts + 1, updated_at = NOW() WHERE id = $1`, id); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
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
			return nil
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
	case "verify_and_fulfill":
		if r.pay == nil {
			processErr = errors.New("payments fulfiller not configured")
			break
		}
		var hint payments.PaidHint
		if err := json.Unmarshal(payload, &hint); err != nil {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'dead', last_error = $2 WHERE id = $1`, id, "bad paid hint")
			return nil
		}
		processErr = r.pay.FulfillPaidHint(ctx, orgID, hint)
		if errors.Is(processErr, payments.ErrNotPaid) {
			// Provider says not paid — do not retry forever.
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'not_paid' WHERE id = $1`, id)
			return nil
		}
		if errors.Is(processErr, payments.ErrConflict) {
			_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'terminal' WHERE id = $1`, id)
			return nil
		}
	default:
		_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'noop event' WHERE id = $1`, id)
		return nil
	}

	if processErr != nil {
		_, _ = r.pool.Exec(ctx, `
			UPDATE outbox SET status = 'pending', last_error = $2, next_attempt_at = NOW() + interval '10 seconds'
			WHERE id = $1 AND status = 'processing'
		`, id, processErr.Error())
		return processErr
	}
	// provision marks done itself; ensure others marked done
	if eventType != "provision" && eventType != "upgrade" {
		_, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW() WHERE id = $1`, id)
	}
	return nil
}

func (r *Runner) handleCoA(ctx context.Context, outboxID, orgID uuid.UUID, payload json.RawMessage, action string) error {
	var p struct {
		EntitlementID  string `json:"entitlement_id"`
		Reason         string `json:"reason"`
		SessionTimeout string `json:"session_timeout"`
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
	if r.hub != nil && target != "" && username != "" {
		attrs := map[string]string{}
		if action == "upgrade" && p.SessionTimeout != "" {
			attrs["Session-Timeout"] = p.SessionTimeout
		}
		_, err := r.hub.SendCoA(ctx, fleet.CoARequest{
			TargetIP: target, NasIdentifier: nasID, AcctSessionID: sess,
			Username: username, Action: action, Secret: secret, Port: 3799,
			Attributes: attrs,
		})
		if err != nil {
			slog.Warn("coa send", "error", err, "target", target, "user", username)
		}
	}
	if action == "upgrade" {
		_ = outboxID
		return nil
	}
	// Keep radcheck on time expiry so Expiration/Session-Timeout still
	// reject reconnects without a "user vanished" race. Wipe only on
	// revoke, admin kick, or data exhaust.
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
	_ = outboxID
	return nil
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

// closeStaleAcct closes open radacct rows with no interim for 4+ minutes
// so Simultaneous-Use does not reject the next login.
func (r *Runner) closeStaleAcct(ctx context.Context) (int, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE radacct
		SET acctstoptime = NOW(),
		    acctsessiontime = COALESCE(acctsessiontime, EXTRACT(EPOCH FROM (NOW() - acctstarttime))::bigint),
		    acctterminatecause = 'Stale-Session'
		WHERE acctstoptime IS NULL
		  AND COALESCE(acctupdatetime, acctstarttime) < NOW() - interval '4 minutes'
	`)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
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

func (r *Runner) syncAcct(ctx context.Context) error {
	rows, err := r.pool.Query(ctx, `
		SELECT sb.entitlement_id, sb.radius_username,
		       COALESCE(SUM(ra.acctinputoctets),0) + COALESCE(SUM(ra.acctoutputoctets),0) AS bytes,
		       MAX(ra.acctsessionid) FILTER (WHERE ra.acctstoptime IS NULL) AS sess
		FROM session_bindings sb
		JOIN entitlements e ON e.id = sb.entitlement_id AND e.status = 'active'
		LEFT JOIN radacct ra ON ra.username = sb.radius_username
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
		_, _ = r.pool.Exec(ctx, `UPDATE entitlements SET bytes_used = $2, updated_at = NOW() WHERE id = $1`, entID, bytes)
		if sess != nil {
			_, _ = r.pool.Exec(ctx, `UPDATE session_bindings SET acct_session_id = $2, updated_at = NOW() WHERE entitlement_id = $1`, entID, *sess)
		}
		// MAC is a session binding only (ADR 0006) — never a radcheck pin.
		if user != "" {
			_, _ = r.pool.Exec(ctx, `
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
		_ = r.pool.QueryRow(ctx, `SELECT bytes_limit FROM entitlements WHERE id = $1`, entID).Scan(&limit)
		if limit != nil && *limit > 0 && bytes >= *limit {
			payload, _ := json.Marshal(map[string]string{
				"entitlement_id": entID.String(),
				"reason":         "data_exhausted",
			})
			var orgID uuid.UUID
			_ = r.pool.QueryRow(ctx, `SELECT org_id FROM entitlements WHERE id = $1`, entID).Scan(&orgID)
			_, _ = r.pool.Exec(ctx, `
				INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
				VALUES ($1, 'entitlement', $2, 'coa_disconnect', $3)
			`, orgID, entID, payload)
			_, _ = r.pool.Exec(ctx, `UPDATE entitlements SET status = 'expired', updated_at = NOW() WHERE id = $1`, entID)
			// Immediate credential kill so re-login is impossible while CoA is in flight.
			if user != "" {
				_, _ = r.pool.Exec(ctx, `DELETE FROM radcheck WHERE username = $1`, user)
				_, _ = r.pool.Exec(ctx, `DELETE FROM radreply WHERE username = $1`, user)
			}
		}
	}
	return rows.Err()
}
