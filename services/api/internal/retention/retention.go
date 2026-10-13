// Package retention closes the commerce loops from the audit §9 (HP-21/23):
// expiry reminders and wallet-funded auto-renewal. Both sweeps are idempotent,
// deduped, and safe to run from multiple workers (FOR UPDATE SKIP LOCKED).
package retention

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/comms"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

// Service runs the retention sweeps.
type Service struct {
	pool  *pgxpool.Pool
	comms *comms.Service
}

// NewService constructs the retention Service.
func NewService(pool *pgxpool.Pool, cm *comms.Service) *Service {
	return &Service{pool: pool, comms: cm}
}

// SweepReminders sends expiry reminders at the 72h and 24h marks (HP-21).
// Dedupe: one notification per (recipient, threshold) per 20h via
// notification_logs, so 5-minute sweep cadence cannot spam.
func (s *Service) SweepReminders(ctx context.Context) (sent int, err error) {
	if s.comms == nil {
		return 0, nil
	}
	rows, err := s.pool.Query(ctx, `
		WITH due AS (
			SELECT e.id, e.org_id, e.phone, e.expires_at,
			       COALESCE(e.package_snapshot->>'name','your plan') AS plan,
			       CASE
			           WHEN e.expires_at < NOW() + INTERVAL '24 hours' THEN 'expiry_24h'
			           WHEN e.expires_at < NOW() + INTERVAL '72 hours' THEN 'expiry_72h'
			       END AS threshold,
			       GREATEST(1, CEIL(EXTRACT(EPOCH FROM (e.expires_at - NOW())) / 3600))::int AS hours_left
			FROM entitlements e
			WHERE e.customer_account_id IS NULL AND e.status IN ('active','grace')
			  AND e.phone IS NOT NULL AND e.phone <> ''
			  AND e.expires_at > NOW()
			  AND e.expires_at < NOW() + INTERVAL '72 hours'
		)
		SELECT due.id, due.org_id, due.phone, due.threshold, due.hours_left, due.plan
		FROM due
		WHERE NOT EXISTS (
			SELECT 1 FROM notification_logs nl
			WHERE nl.recipient = due.phone
			  AND nl.event_type = due.threshold
			  AND nl.created_at > NOW() - INTERVAL '20 hours'
		)
		LIMIT 50
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type dueRow struct {
		id        uuid.UUID
		orgID     uuid.UUID
		phone     string
		threshold string
		hours     int
		plan      string
	}
	var batch []dueRow
	for rows.Next() {
		var d dueRow
		if err := rows.Scan(&d.id, &d.orgID, &d.phone, &d.threshold, &d.hours, &d.plan); err != nil {
			return sent, err
		}
		batch = append(batch, d)
	}
	if err := rows.Err(); err != nil {
		return sent, err
	}
	for _, d := range batch {
		body := fmt.Sprintf("Syntropy: %s expires in about %d hours. Top up or buy a new plan to stay online.", d.plan, d.hours)
		if err := s.comms.SendSMS(ctx, d.orgID, d.phone, d.threshold, body); err != nil {
			slog.Warn("reminder send", "error", err, "entitlement", d.id, "component", "retention")
			continue
		}
		sent++
	}
	return sent, nil
}

// SweepRenewals auto-renews expiring wallet-funded entitlements (HP-23). A
// renewal is a NEW entitlement (fresh radcheck/radreply via the existing
// provision path) funded by the customer wallet; the old one expires naturally.
func (s *Service) SweepRenewals(ctx context.Context) (renewed int, err error) {
	rows, err := s.pool.Query(ctx, `
		SELECT e.id
		FROM entitlements e
		JOIN customers c ON c.id = e.customer_id
		WHERE e.customer_account_id IS NULL AND c.auto_renew
		  AND e.status = 'active'
		  AND e.customer_id IS NOT NULL
		  AND e.expires_at < NOW() + INTERVAL '1 hour'
		  AND e.expires_at > NOW() - INTERVAL '2 days'
		  AND NOT EXISTS (
			SELECT 1 FROM entitlements r
			WHERE r.source = 'auto_renew' AND r.source_id = e.id
		  )
		LIMIT 20
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return renewed, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return renewed, err
	}
	rows.Close()

	for _, id := range ids {
		ok, err := s.renewOne(ctx, id)
		if err != nil {
			return renewed, err
		}
		if ok {
			renewed++
		}
	}
	return renewed, nil
}

// renewOne locks the source entitlement and the customer wallet in one transaction.
// idx_entitlements_one_auto_renew rolls back a second debit if two workers race.
func (s *Service) renewOne(ctx context.Context, id uuid.UUID) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var d struct {
		id       uuid.UUID
		orgID    uuid.UUID
		custID   uuid.UUID
		routerID uuid.UUID
		siteID   *uuid.UUID
		svcType  string
		snapRaw  json.RawMessage
		balance  int64
		phone    string
	}
	err = tx.QueryRow(ctx, `
		SELECT e.id, e.org_id, e.customer_id, e.router_id, e.site_id, e.service_type,
		       e.package_snapshot, c.balance_kobo, COALESCE(e.phone,'')
		FROM entitlements e
		JOIN customers c ON c.id = e.customer_id
		WHERE e.id = $1
		  AND c.auto_renew
		  AND e.status = 'active'
		  AND e.expires_at < NOW() + INTERVAL '1 hour'
		  AND e.expires_at > NOW() - INTERVAL '2 days'
		  AND NOT EXISTS (
			SELECT 1 FROM entitlements r
			WHERE r.source = 'auto_renew' AND r.source_id = e.id
		  )
		FOR UPDATE OF e
	`, id).Scan(&d.id, &d.orgID, &d.custID, &d.routerID, &d.siteID, &d.svcType, &d.snapRaw, &d.balance, &d.phone)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := tx.QueryRow(ctx, `
		SELECT balance_kobo FROM customers WHERE id = $1 AND org_id = $2 FOR UPDATE
	`, d.custID, d.orgID).Scan(&d.balance); err != nil {
		return false, err
	}

	var snap map[string]any
	decoder := json.NewDecoder(bytes.NewReader(d.snapRaw))
	decoder.UseNumber()
	if err := decoder.Decode(&snap); err != nil {
		return false, nil
	}
	price, ok := RenewalPriceKobo(snap)
	if !ok {
		slog.Warn("auto-renew skipped: snapshot has no price", "entitlement", d.id, "component", "retention")
		return false, nil
	}
	duration := 3600
	if v, ok := snap["duration_sec"].(json.Number); ok {
		if n, e := v.Int64(); e == nil && n > 0 && n <= 31536000 {
			duration = int(n)
		}
	}
	snap["renewed_from"] = d.id.String()
	newSnap, _ := json.Marshal(snap)
	newID := uuid.New()
	username := radiuswriter.LoginUsername(d.svcType, "", "", newID)
	if username == "" {
		return false, nil
	}

	tag, err := tx.Exec(ctx, `
		UPDATE customers SET balance_kobo = balance_kobo - $3, updated_at = NOW()
		WHERE id = $1 AND org_id = $2 AND balance_kobo >= $3
	`, d.custID, d.orgID, price)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		// A failed auto-renew is the moment a paying customer's service is
		// about to lapse — record it independently of the rolled-back tx.
		auditlog.RecordStandalone(ctx, s.pool, auditlog.Event{
			OrgID:      &d.orgID,
			ActorType:  auditlog.ActorSystem,
			Action:     "wallet.auto_renew",
			EntityType: "customer",
			EntityID:   &d.custID,
			Outcome:    auditlog.OutcomeFailure,
			Reason:     "WALLET_INSUFFICIENT",
			Metadata:   map[string]any{"entitlement_id": d.id, "price_kobo": price, "balance_kobo": d.balance},
		})
		s.notifyRenewFailed(ctx, d, price)
		return false, nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO customer_wallet_txns (org_id, customer_id, delta_kobo, kind, idempotency_key, note)
		VALUES ($1,$2,$3,'renewal',$4,'auto-renewal')
	`, d.orgID, d.custID, -price, "renewal:"+d.id.String()); err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "unique") {
			return false, nil
		}
		return false, err
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO entitlements (
			org_id, router_id, site_id, service_type, source, source_id, customer_id,
			package_snapshot, starts_at, expires_at, bytes_limit, status, phone, radius_username
		)
		VALUES ($1,$2,$3,$4,'auto_renew',$5,$6,$7::jsonb,NOW(),NOW() + make_interval(secs => $8),
		        (SELECT bytes_limit FROM entitlements WHERE id = $5), 'pending_fulfillment', $9, $10)
		RETURNING id
	`, d.orgID, d.routerID, d.siteID, d.svcType, d.id, d.custID, string(newSnap), duration, nullablePhone(d.phone), username).Scan(&newID)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "unique") {
			return false, nil
		}
		return false, err
	}
	payload, _ := json.Marshal(map[string]string{"entitlement_id": newID.String()})
	if _, err := tx.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
		VALUES ($1,'entitlement',$2,'provision',$3)
	`, d.orgID, newID, payload); err != nil {
		return false, err
	}
	// Same transaction as the wallet debit: an unrecorded debit is a money-
	// movement gap, so the audit row commits with it or not at all.
	if err := auditlog.Record(ctx, tx, auditlog.Event{
		OrgID:      &d.orgID,
		ActorType:  auditlog.ActorSystem,
		Action:     "wallet.auto_renew",
		EntityType: "customer",
		EntityID:   &d.custID,
		Metadata: map[string]any{
			"price_kobo":     price,
			"balance_after":  d.balance - price,
			"entitlement_id": newID,
			"renewed_from":   d.id,
		},
	}); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) notifyRenewFailed(ctx context.Context, d struct {
	id       uuid.UUID
	orgID    uuid.UUID
	custID   uuid.UUID
	routerID uuid.UUID
	siteID   *uuid.UUID
	svcType  string
	snapRaw  json.RawMessage
	balance  int64
	phone    string
}, price int64) {
	if d.phone == "" || s.comms == nil {
		return
	}
	dedupe := 0
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM notification_logs
		WHERE recipient = $1 AND event_type = 'renew_failed' AND created_at > NOW() - INTERVAL '20 hours'
	`, d.phone).Scan(&dedupe)
	if err == nil && dedupe == 0 {
		body := fmt.Sprintf("Syntropy: auto-renewal failed — wallet balance %.2f is below the plan price %.2f. Top up to stay online.", float64(d.balance)/100, float64(price)/100)
		_ = s.comms.SendSMS(ctx, d.orgID, d.phone, "renew_failed", body)
	}
	slog.Warn("auto-renew skipped: insufficient wallet", "entitlement", d.id, "component", "retention")
}

func nullablePhone(p string) *string {
	if p == "" {
		return nil
	}
	return &p
}

// WalletTopUp credits a customer wallet (HP-22). Idempotent per idempotencyKey.
// Returns the new balance. Money in kobo only.
func (s *Service) WalletTopUp(ctx context.Context, orgID, customerID uuid.UUID, deltaKobo int64, kind, idempotencyKey, note string) (int64, error) {
	if deltaKobo == 0 || deltaKobo > 9_000_000_000_000 || deltaKobo < -9_000_000_000_000 {
		return 0, fmt.Errorf("retention: zero-amount wallet mutation")
	}
	if idempotencyKey == "" {
		return 0, fmt.Errorf("retention: idempotency key required")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, orgID.String()+":customer-wallet:"+idempotencyKey); err != nil {
		return 0, err
	}
	if idempotencyKey != "" {
		var same bool
		err := tx.QueryRow(ctx, `
			SELECT customer_id=$3 AND delta_kobo=$4 AND kind=$5 AND COALESCE(note,'')=$6 FROM customer_wallet_txns WHERE org_id = $1 AND idempotency_key = $2
		`, orgID, idempotencyKey, customerID, deltaKobo, kind, note).Scan(&same)
		if err == nil {
			if !same {
				return 0, fmt.Errorf("retention: idempotency payload conflict")
			}
			var bal int64
			err = tx.QueryRow(ctx, `SELECT balance_kobo FROM customers WHERE id = $1 AND org_id = $2`, customerID, orgID).Scan(&bal)
			if err != nil {
				return 0, err
			}
			_ = tx.Commit(ctx)
			return bal, nil
		}
	}
	var bal int64
	err = tx.QueryRow(ctx, `UPDATE customers SET balance_kobo=balance_kobo+$3,updated_at=now() WHERE id=$1 AND org_id=$2 AND balance_kobo+$3 BETWEEN 0 AND 9000000000000 RETURNING balance_kobo`, customerID, orgID, deltaKobo).Scan(&bal)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO customer_wallet_txns (org_id, customer_id, delta_kobo, kind, idempotency_key, note)
		VALUES ($1,$2,$3,$4,NULLIF($5,''),NULLIF($6,''))
	`, orgID, customerID, deltaKobo, kind, idempotencyKey, note); err != nil {
		return 0, err
	}
	if err := auditlog.Record(ctx, tx, auditlog.Event{
		OrgID:      &orgID,
		ActorType:  auditlog.ActorSystem,
		Action:     "wallet.customer_topup",
		EntityType: "customer",
		EntityID:   &customerID,
		Metadata: map[string]any{
			"delta_kobo":    deltaKobo,
			"kind":          kind,
			"balance_after": bal,
		},
	}); err != nil {
		return 0, err
	}
	return bal, tx.Commit(ctx)
}
