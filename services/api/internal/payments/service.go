package payments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/credentials"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/packages"
	"github.com/salanium/syntropy/services/api/internal/paystack"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrInvalidInput = errors.New("invalid input")
	ErrNoPaystack   = errors.New("paystack not configured")
)

// Service creates payment intents and handles paid transitions.
type Service struct {
	pool     *pgxpool.Pool
	fleet    *fleet.Service
	pkgs     *packages.Service
	creds    *credentials.Service
	paystack *paystack.Client
	portal   string
}

// NewService constructs payments Service.
func NewService(pool *pgxpool.Pool, fl *fleet.Service, pkgs *packages.Service, creds *credentials.Service, ps *paystack.Client, portalBase string) *Service {
	return &Service{pool: pool, fleet: fl, pkgs: pkgs, creds: creds, paystack: ps, portal: portalBase}
}

// CreateIntentRequest is portal intent create.
type CreateIntentRequest struct {
	PackageID         uuid.UUID
	RouterSlug        string
	ChannelPreference string
	Phone             string
	Email             string
	MacAddress        string
	ClientIP          string
	IdempotencyKey    string
}

// IntentView is API response for intent create/poll.
type IntentView struct {
	ID                 uuid.UUID       `json:"id"`
	Status             string          `json:"status"`
	AmountKobo         int64           `json:"amount_kobo"`
	Currency           string          `json:"currency"`
	PaystackReference  string          `json:"paystack_reference"`
	PackageSnapshot    json.RawMessage `json:"package_snapshot"`
	AuthorizationURL   string          `json:"authorization_url,omitempty"`
	AccessCode         string          `json:"access_code,omitempty"`
	PublicKey          string          `json:"public_key,omitempty"`
	ExpiresAt          time.Time       `json:"payment_intent_expires_at"`
	HotspotLogin       *HotspotLogin   `json:"hotspot_login,omitempty"`
	HotspotLoginReveal bool            `json:"hotspot_login_revealed"`
	EntitlementID      *uuid.UUID      `json:"entitlement_id,omitempty"`
}

// HotspotLogin is username/password handoff.
type HotspotLogin struct {
	Username  string `json:"username"`
	Password  string `json:"password"`
	LinkLogin string `json:"link_login,omitempty"`
}

// CreateIntent freezes package snapshot and initializes Paystack.
func (s *Service) CreateIntent(ctx context.Context, req CreateIntentRequest) (IntentView, error) {
	if req.PackageID == uuid.Nil || req.RouterSlug == "" {
		return IntentView{}, ErrInvalidInput
	}
	rt, _, err := s.fleet.ResolveRouterBySlug(ctx, req.RouterSlug)
	if err != nil {
		return IntentView{}, err
	}
	pkg, err := s.pkgs.Get(ctx, rt.OrgID, req.PackageID)
	if err != nil {
		return IntentView{}, err
	}
	if !pkg.Active {
		return IntentView{}, ErrInvalidInput
	}

	// Idempotency
	if req.IdempotencyKey != "" {
		var existing IntentView
		err := s.pool.QueryRow(ctx, `
			SELECT id, status, amount_kobo, currency, paystack_reference, package_snapshot,
			       COALESCE(authorization_url,''), COALESCE(access_code,''), payment_intent_expires_at
			FROM payment_intents WHERE org_id = $1 AND idempotency_key = $2
		`, rt.OrgID, req.IdempotencyKey).Scan(
			&existing.ID, &existing.Status, &existing.AmountKobo, &existing.Currency, &existing.PaystackReference,
			&existing.PackageSnapshot, &existing.AuthorizationURL, &existing.AccessCode, &existing.ExpiresAt,
		)
		if err == nil {
			pub, _ := s.creds.GetPaystack(ctx, rt.OrgID)
			existing.PublicKey = pub.PublicKey
			return existing, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return IntentView{}, err
		}
	}

	secret, err := s.creds.DecryptPaystackSecret(ctx, rt.OrgID)
	if err != nil {
		return IntentView{}, ErrNoPaystack
	}
	pub, err := s.creds.GetPaystack(ctx, rt.OrgID)
	if err != nil {
		return IntentView{}, ErrNoPaystack
	}

	snapMap := map[string]any{
		"id":           pkg.ID,
		"name":         pkg.Name,
		"service_type": pkg.ServiceType,
		"price_kobo":   pkg.PriceKobo,
		"duration_sec": pkg.DurationSec,
		"data_bytes":   pkg.DataBytes,
		"rate_limit":   pkg.RateLimit,
		"shared_users": pkg.SharedUsers,
	}
	if pkg.FramedPool != nil && *pkg.FramedPool != "" {
		snapMap["framed_pool"] = *pkg.FramedPool
	}
	snap, _ := json.Marshal(snapMap)

	ref := paystack.NewReference()
	email := req.Email
	if email == "" {
		email = "customer+" + ref + "@portal.syntropy.local"
	}

	init, err := s.paystack.Initialize(ctx, secret, paystack.InitRequest{
		Email:     email,
		Amount:    pkg.PriceKobo,
		Reference: ref,
		Callback:  s.portal + "/p/" + req.RouterSlug + "/return",
		Metadata: map[string]any{
			"router_slug": req.RouterSlug,
			"package_id":  pkg.ID.String(),
		},
	})
	if err != nil {
		return IntentView{}, err
	}

	// grace TTL from org default 3600s
	expires := time.Now().UTC().Add(time.Hour)
	var id uuid.UUID
	err = s.pool.QueryRow(ctx, `
		INSERT INTO payment_intents (
			org_id, router_id, package_id, amount_kobo, package_snapshot, phone, email,
			paystack_reference, status, channel_preference, payment_intent_expires_at,
			idempotency_key, access_code, authorization_url
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,'awaiting_customer_payment',$9,$10,$11,$12,$13
		) RETURNING id
	`, rt.OrgID, rt.ID, pkg.ID, pkg.PriceKobo, snap, nullStr(req.Phone), nullStr(req.Email),
		ref, nullStr(req.ChannelPreference), expires, nullStr(req.IdempotencyKey), init.AccessCode, init.AuthorizationURL,
	).Scan(&id)
	if err != nil {
		return IntentView{}, err
	}

	return IntentView{
		ID:                id,
		Status:            "awaiting_customer_payment",
		AmountKobo:        pkg.PriceKobo,
		Currency:          "NGN",
		PaystackReference: ref,
		PackageSnapshot:   snap,
		AuthorizationURL:  init.AuthorizationURL,
		AccessCode:        init.AccessCode,
		PublicKey:         pub.PublicKey,
		ExpiresAt:         expires,
	}, nil
}

// GetIntent loads intent by id (public portal).
func (s *Service) GetIntent(ctx context.Context, intentID uuid.UUID) (IntentView, error) {
	var v IntentView
	var orgID uuid.UUID
	err := s.pool.QueryRow(ctx, `
		SELECT id, org_id, status, amount_kobo, currency, paystack_reference, package_snapshot,
		       COALESCE(authorization_url,''), COALESCE(access_code,''), payment_intent_expires_at
		FROM payment_intents WHERE id = $1
	`, intentID).Scan(
		&v.ID, &orgID, &v.Status, &v.AmountKobo, &v.Currency, &v.PaystackReference, &v.PackageSnapshot,
		&v.AuthorizationURL, &v.AccessCode, &v.ExpiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return IntentView{}, ErrNotFound
	}
	if err != nil {
		return IntentView{}, err
	}
	if pub, err := s.creds.GetPaystack(ctx, orgID); err == nil {
		v.PublicKey = pub.PublicKey
	}

	// Attach entitlement + optional hotspot login if fulfilled
	var entID uuid.UUID
	var entStatus string
	var delivered *time.Time
	err = s.pool.QueryRow(ctx, `
		SELECT id, status, credentials_delivered_at FROM entitlements
		WHERE payment_intent_id = $1 ORDER BY created_at DESC LIMIT 1
	`, intentID).Scan(&entID, &entStatus, &delivered)
	if err == nil {
		v.EntitlementID = &entID
		if delivered != nil {
			v.HotspotLoginReveal = true
		}
	}
	return v, nil
}

// MarkPaidFromWebhook inserts payment idempotently and enqueues provision.
func (s *Service) MarkPaidFromWebhook(ctx context.Context, orgID uuid.UUID, reference string, txID int64, amountKobo int64, channel string, raw json.RawMessage) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var intentID uuid.UUID
	var status string
	var amount int64
	var snap json.RawMessage
	var routerID uuid.UUID
	var phone *string
	err = tx.QueryRow(ctx, `
		SELECT id, status, amount_kobo, package_snapshot, router_id, phone
		FROM payment_intents WHERE org_id = $1 AND paystack_reference = $2
		FOR UPDATE
	`, orgID, reference).Scan(&intentID, &status, &amount, &snap, &routerID, &phone)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	// Already paid path: ensure payment row exists
	if status == "paid" || status == "fulfillment_pending" || status == "fulfilled" {
		_, err = tx.Exec(ctx, `
			INSERT INTO payments (org_id, intent_id, paystack_reference, paystack_transaction_id, amount_kobo, channel, paid_at, raw_event)
			VALUES ($1,$2,$3,$4,$5,$6,NOW(),$7)
			ON CONFLICT (paystack_transaction_id) DO NOTHING
		`, orgID, intentID, reference, txID, amountKobo, channel, raw)
		return tx.Commit(ctx)
	}

	// Paid during grace: drop grace entitlements then continue fulfill
	if status == "grace_active" {
		rows, _ := tx.Query(ctx, `
			SELECT id FROM entitlements WHERE payment_intent_id = $1 AND source = 'grace'
		`, intentID)
		for rows != nil && rows.Next() {
			var ge uuid.UUID
			_ = rows.Scan(&ge)
			_, _ = tx.Exec(ctx, `UPDATE entitlements SET status = 'revoked', updated_at = NOW() WHERE id = $1`, ge)
			payload, _ := json.Marshal(map[string]string{"entitlement_id": ge.String()})
			_, _ = tx.Exec(ctx, `
				INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
				VALUES ($1, 'entitlement', $2, 'coa_disconnect', $3)
			`, orgID, ge, payload)
		}
		if rows != nil {
			rows.Close()
		}
	}

	if amountKobo > 0 && amountKobo != amount {
		return fmt.Errorf("%w: amount mismatch", ErrInvalidInput)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO payments (org_id, intent_id, paystack_reference, paystack_transaction_id, amount_kobo, channel, paid_at, raw_event)
		VALUES ($1,$2,$3,$4,$5,$6,NOW(),$7)
		ON CONFLICT (paystack_transaction_id) DO NOTHING
	`, orgID, intentID, reference, txID, amount, channel, raw)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		UPDATE payment_intents SET status = 'fulfillment_pending', paid_at = NOW(),
		    late_fulfill_until = NOW() + interval '7 days', updated_at = NOW()
		WHERE id = $1
	`, intentID)
	if err != nil {
		return err
	}

	// Create entitlement skeleton
	var siteID uuid.UUID
	_ = tx.QueryRow(ctx, `SELECT site_id FROM routers WHERE id = $1`, routerID).Scan(&siteID)
	var duration int
	_ = json.Unmarshal(snap, &struct {
		DurationSec *int `json:"duration_sec"`
	}{DurationSec: &duration})
	if duration == 0 {
		// parse properly
		var m map[string]any
		_ = json.Unmarshal(snap, &m)
		if d, ok := m["duration_sec"].(float64); ok {
			duration = int(d)
		}
	}
	if duration <= 0 {
		duration = 3600
	}
	now := time.Now().UTC()
	exp := now.Add(time.Duration(duration) * time.Second)
	var bytesLimit *int64
	var m map[string]any
	_ = json.Unmarshal(snap, &m)
	if db, ok := m["data_bytes"].(float64); ok {
		v := int64(db)
		bytesLimit = &v
	}

	var entID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO entitlements (
			org_id, router_id, site_id, service_type, source, source_id, package_snapshot,
			starts_at, expires_at, bytes_limit, status, phone, payment_intent_id
		) VALUES (
			$1,$2,$3,'hotspot','payment',$4,$5,$6,$7,$8,'pending_fulfillment',$9,$4
		) RETURNING id
	`, orgID, routerID, siteID, intentID, snap, now, exp, bytesLimit, phone).Scan(&entID)
	if err != nil {
		return err
	}

	// Outbox provision
	payload, _ := json.Marshal(map[string]any{
		"entitlement_id":    entID.String(),
		"payment_intent_id": intentID.String(),
		"router_id":         routerID.String(),
	})
	_, err = tx.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload, status)
		VALUES ($1, 'entitlement', $2, 'provision', $3, 'pending')
	`, orgID, entID, payload)
	if err != nil {
		return err
	}

	if phone != nil && *phone != "" {
		smsPayload, _ := json.Marshal(map[string]string{
			"phone":      *phone,
			"event_type": "payment_receipt",
			"body":       fmt.Sprintf("Syntropy: Payment received. Ref %s", reference),
		})
		_, _ = tx.Exec(ctx, `
			INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload, status)
			VALUES ($1, 'payment_intent', $2, 'send_sms', $3, 'pending')
		`, orgID, intentID, smsPayload)
	}

	return tx.Commit(ctx)
}

// RevokeByReference handles refund/dispute → revoke + CoA outbox.
func (s *Service) RevokeByReference(ctx context.Context, orgID uuid.UUID, reference, reason string) error {
	var intentID uuid.UUID
	err := s.pool.QueryRow(ctx, `
		SELECT id FROM payment_intents WHERE org_id = $1 AND paystack_reference = $2
	`, orgID, reference).Scan(&intentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	status := "refunded"
	if reason == "charge.dispute.create" || reason == "charge.dispute.remind" {
		status = "disputed"
	}
	_, _ = s.pool.Exec(ctx, `
		UPDATE payment_intents SET status = $2, updated_at = NOW() WHERE id = $1
	`, intentID, status)
	rows, err := s.pool.Query(ctx, `
		SELECT id FROM entitlements WHERE payment_intent_id = $1 AND status IN ('active','pending_fulfillment','grace')
	`, intentID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var entID uuid.UUID
		_ = rows.Scan(&entID)
		payload, _ := json.Marshal(map[string]string{"entitlement_id": entID.String(), "reason": reason})
		_, _ = s.pool.Exec(ctx, `
			INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
			VALUES ($1, 'entitlement', $2, 'coa_disconnect', $3)
		`, orgID, entID, payload)
	}
	return nil
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
