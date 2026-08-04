package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/comms"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/grace"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

// Runner claims outbox events and runs periodic sweepers.
type Runner struct {
	pool       *pgxpool.Pool
	provision  *radiuswriter.Provisioner
	hub        *fleet.HubClient
	comms      *comms.Service
	grace      *grace.Service
	interval   time.Duration
	acctEvery  time.Duration
	sweepEvery time.Duration
	lastAcct   time.Time
	lastSweep  time.Time
}

// NewRunner constructs outbox Runner.
func NewRunner(pool *pgxpool.Pool, prov *radiuswriter.Provisioner, hub *fleet.HubClient, cm *comms.Service, gr *grace.Service) *Runner {
	return &Runner{
		pool: pool, provision: prov, hub: hub, comms: cm, grace: gr,
		interval: 2 * time.Second, acctEvery: 30 * time.Second, sweepEvery: 15 * time.Second,
	}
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
			if r.grace != nil && time.Since(r.lastSweep) >= r.sweepEvery {
				if n, err := r.grace.SweepExpired(ctx); err != nil {
					slog.Error("grace sweep", "error", err, "component", "worker")
				} else if n > 0 {
					slog.Info("grace sweep", "expired_intents", n, "component", "worker")
				}
				r.lastSweep = time.Now()
			}
		}
	}
}

func (r *Runner) claimOnce(ctx context.Context) error {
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
	if _, err := tx.Exec(ctx, `UPDATE outbox SET status = 'processing', attempts = attempts + 1 WHERE id = $1`, id); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	var processErr error
	switch eventType {
	case "provision", "upgrade":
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
		EntitlementID string `json:"entitlement_id"`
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
	)
	err = r.pool.QueryRow(ctx, `
		SELECT sb.radius_username, COALESCE(sb.nas_identifier,''), sb.acct_session_id, sb.wg_coa_target_ip::text
		FROM session_bindings sb WHERE sb.entitlement_id = $1
	`, entID).Scan(&username, &nasID, &acct, &wgIP)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	target := "10.66.0.2"
	if wgIP != nil && *wgIP != "" {
		target = *wgIP
	}
	sess := ""
	if acct != nil {
		sess = *acct
	}
	if r.hub != nil {
		_, _ = r.hub.SendCoA(ctx, fleet.CoARequest{
			TargetIP: target, NasIdentifier: nasID, AcctSessionID: sess,
			Username: username, Action: action,
		})
	}
	// remove RADIUS rows on revoke/disconnect
	if username != "" {
		_, _ = r.pool.Exec(ctx, `DELETE FROM radcheck WHERE username = $1`, username)
		_, _ = r.pool.Exec(ctx, `DELETE FROM radreply WHERE username = $1`, username)
	}
	_, _ = r.pool.Exec(ctx, `UPDATE entitlements SET status = 'revoked', updated_at = NOW() WHERE id = $1 AND status <> 'revoked'`, entID)
	_ = orgID
	_ = outboxID
	return nil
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
		var limit *int64
		_ = r.pool.QueryRow(ctx, `SELECT bytes_limit FROM entitlements WHERE id = $1`, entID).Scan(&limit)
		if limit != nil && *limit > 0 && bytes >= *limit {
			payload, _ := json.Marshal(map[string]string{"entitlement_id": entID.String()})
			var orgID uuid.UUID
			_ = r.pool.QueryRow(ctx, `SELECT org_id FROM entitlements WHERE id = $1`, entID).Scan(&orgID)
			_, _ = r.pool.Exec(ctx, `
				INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
				VALUES ($1, 'entitlement', $2, 'coa_disconnect', $3)
			`, orgID, entID, payload)
			_, _ = r.pool.Exec(ctx, `UPDATE entitlements SET status = 'expired', updated_at = NOW() WHERE id = $1`, entID)
		}
	}
	return rows.Err()
}
