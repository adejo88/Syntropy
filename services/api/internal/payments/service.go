package payments

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/credentials"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/gateway"
	"github.com/salanium/syntropy/services/api/internal/packages"
	"github.com/salanium/syntropy/services/api/internal/paystack"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrInvalidInput = errors.New("invalid input")
	ErrNoPaystack   = errors.New("paystack not configured")
	ErrNoProvider   = errors.New("payment provider not configured")
)

// Service creates payment intents and handles paid transitions.
type Service struct {
	pool     *pgxpool.Pool
	fleet    *fleet.Service
	pkgs     *packages.Service
	creds    *credentials.Service
	paystack *paystack.Client
	gateways gateway.Registry
	portal   string
}

// NewService constructs payments Service.
func NewService(pool *pgxpool.Pool, fl *fleet.Service, pkgs *packages.Service, creds *credentials.Service, ps *paystack.Client, portalBase string) *Service {
	return &Service{pool: pool, fleet: fl, pkgs: pkgs, creds: creds, paystack: ps, portal: portalBase}
}

// WithGateways attaches multi-provider registry.
func (s *Service) WithGateways(reg gateway.Registry) *Service {
	s.gateways = reg
	return s
}

// CreateIntentRequest is portal intent create.
type CreateIntentRequest struct {
	PackageID         uuid.UUID
	RouterSlug        string
	Provider          string // paystack | monnify | opay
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
	Provider           string          `json:"provider,omitempty"`
	ProviderReference  string          `json:"provider_reference,omitempty"`
	PaystackReference  string          `json:"paystack_reference"` // legacy alias
	PackageSnapshot    json.RawMessage `json:"package_snapshot"`
	AuthorizationURL   string          `json:"authorization_url,omitempty"`
	CheckoutURL        string          `json:"checkout_url,omitempty"`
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

// RecentPayment is a compact dashboard row.
type RecentPayment struct {
	ID          uuid.UUID `json:"id"`
	Status      string    `json:"status"`
	AmountKobo  int64     `json:"amount_kobo"`
	Currency    string    `json:"currency"`
	Provider    string    `json:"provider"`
	PackageName string    `json:"package_name"`
	Phone       *string   `json:"phone,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
}

// ListRecentPayments returns latest payment intents for an org.
func (s *Service) ListRecentPayments(ctx context.Context, orgID uuid.UUID, limit int) ([]RecentPayment, error) {
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, status, amount_kobo, currency, COALESCE(provider,'paystack'),
		       COALESCE(package_snapshot->>'name',''), phone, created_at, paid_at
		FROM payment_intents
		WHERE org_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RecentPayment
	for rows.Next() {
		var p RecentPayment
		if err := rows.Scan(&p.ID, &p.Status, &p.AmountKobo, &p.Currency, &p.Provider,
			&p.PackageName, &p.Phone, &p.CreatedAt, &p.PaidAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CreateIntent freezes package snapshot and initializes selected payment provider.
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

	// Provider-agnostic: pick requested gateway, else first enabled org plugin (Strategy via Registry).
	provider := strings.TrimSpace(req.Provider)
	if provider == "" {
		if s.creds != nil {
			if enabled, e := s.creds.ListEnabledProvidersForOrg(ctx, rt.OrgID); e == nil && len(enabled) > 0 {
				provider = enabled[0].Provider
			}
		}
		if provider == "" {
			provider = gateway.Paystack
		}
	}
	if provider != gateway.Paystack && provider != gateway.Monnify && provider != gateway.Opay {
		return IntentView{}, ErrInvalidInput
	}

	// Idempotency
	if req.IdempotencyKey != "" {
		var existing IntentView
		var prov, pref string
		err := s.pool.QueryRow(ctx, `
			SELECT id, status, amount_kobo, currency, paystack_reference,
			       COALESCE(provider,'paystack'), COALESCE(provider_reference, paystack_reference),
			       package_snapshot,
			       COALESCE(authorization_url,''), COALESCE(access_code,''), payment_intent_expires_at
			FROM payment_intents WHERE org_id = $1 AND idempotency_key = $2
		`, rt.OrgID, req.IdempotencyKey).Scan(
			&existing.ID, &existing.Status, &existing.AmountKobo, &existing.Currency, &existing.PaystackReference,
			&prov, &pref,
			&existing.PackageSnapshot, &existing.AuthorizationURL, &existing.AccessCode, &existing.ExpiresAt,
		)
		if err == nil {
			existing.Provider = prov
			existing.ProviderReference = pref
			existing.CheckoutURL = existing.AuthorizationURL
			if prov == gateway.Paystack {
				if pub, e := s.creds.GetPaystack(ctx, rt.OrgID); e == nil {
					existing.PublicKey = pub.PublicKey
				}
			}
			return existing, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return IntentView{}, err
		}
	}

	creds, err := s.creds.DecryptProvider(ctx, rt.OrgID, provider)
	if err != nil {
		if provider == gateway.Paystack {
			return IntentView{}, ErrNoPaystack
		}
		return IntentView{}, ErrNoProvider
	}

	snapMap := map[string]any{
		"id": pkg.ID, "name": pkg.Name, "service_type": pkg.ServiceType,
		"price_kobo": pkg.PriceKobo, "duration_sec": pkg.DurationSec,
		"data_bytes": pkg.DataBytes, "rate_limit": pkg.RateLimit, "shared_users": pkg.SharedUsers,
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

	var init gateway.InitResult
	gw := s.gateways.Get(provider)
	if gw == nil && provider == gateway.Paystack && s.paystack != nil {
		// Fallback path
		initRes, err := s.paystack.Initialize(ctx, creds.SecretKey, paystack.InitRequest{
			Email: email, Amount: pkg.PriceKobo, Reference: ref,
			Callback: s.portal + "/p/" + req.RouterSlug + "/intent-return",
			Metadata: map[string]any{"router_slug": req.RouterSlug, "package_id": pkg.ID.String()},
		})
		if err != nil {
			return IntentView{}, err
		}
		init = gateway.InitResult{
			CheckoutURL: initRes.AuthorizationURL, ProviderReference: initRes.Reference, AccessCode: initRes.AccessCode,
		}
	} else if gw == nil {
		return IntentView{}, ErrNoProvider
	} else {
		init, err = gw.Initialize(ctx, creds, gateway.InitRequest{
			Email: email, AmountKobo: pkg.PriceKobo, Reference: ref,
			CallbackURL: s.portal + "/p/" + req.RouterSlug + "/intent-return",
			Phone: req.Phone, CustomerName: "Customer",
			ContractCode: creds.ContractCode,
			Metadata: map[string]any{
				"router_slug": req.RouterSlug, "package_id": pkg.ID.String(), "provider": provider,
			},
		})
		if err != nil {
			return IntentView{}, err
		}
	}
	if init.ProviderReference == "" {
		init.ProviderReference = ref
	}

	meta, _ := json.Marshal(init.Metadata)
	if len(meta) == 0 {
		meta = []byte("{}")
	}

	expires := time.Now().UTC().Add(time.Hour)
	var id uuid.UUID
	err = s.pool.QueryRow(ctx, `
		INSERT INTO payment_intents (
			org_id, router_id, package_id, amount_kobo, package_snapshot, phone, email,
			paystack_reference, provider, provider_reference, provider_metadata,
			status, channel_preference, payment_intent_expires_at,
			idempotency_key, access_code, authorization_url
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb,
			'awaiting_customer_payment',$12,$13,$14,$15,$16
		) RETURNING id
	`, rt.OrgID, rt.ID, pkg.ID, pkg.PriceKobo, snap, nullStr(req.Phone), nullStr(req.Email),
		init.ProviderReference, provider, init.ProviderReference, string(meta),
		nullStr(req.ChannelPreference), expires, nullStr(req.IdempotencyKey), init.AccessCode, init.CheckoutURL,
	).Scan(&id)
	if err != nil {
		// Fallback insert without new columns if migration not applied
		err = s.pool.QueryRow(ctx, `
			INSERT INTO payment_intents (
				org_id, router_id, package_id, amount_kobo, package_snapshot, phone, email,
				paystack_reference, status, channel_preference, payment_intent_expires_at,
				idempotency_key, access_code, authorization_url
			) VALUES (
				$1,$2,$3,$4,$5,$6,$7,$8,'awaiting_customer_payment',$9,$10,$11,$12,$13
			) RETURNING id
		`, rt.OrgID, rt.ID, pkg.ID, pkg.PriceKobo, snap, nullStr(req.Phone), nullStr(req.Email),
			init.ProviderReference, nullStr(req.ChannelPreference), expires, nullStr(req.IdempotencyKey),
			init.AccessCode, init.CheckoutURL,
		).Scan(&id)
		if err != nil {
			return IntentView{}, err
		}
	}

	return IntentView{
		ID:                id,
		Status:            "awaiting_customer_payment",
		AmountKobo:        pkg.PriceKobo,
		Currency:          "NGN",
		Provider:          provider,
		ProviderReference: init.ProviderReference,
		PaystackReference: init.ProviderReference,
		PackageSnapshot:   snap,
		AuthorizationURL:  init.CheckoutURL,
		CheckoutURL:       init.CheckoutURL,
		AccessCode:        init.AccessCode,
		PublicKey:         creds.PublicKey,
		ExpiresAt:         expires,
	}, nil
}

// GetIntent loads intent by id (public portal).
func (s *Service) GetIntent(ctx context.Context, intentID uuid.UUID) (IntentView, error) {
	var v IntentView
	var orgID uuid.UUID
	var prov, pref string
	err := s.pool.QueryRow(ctx, `
		SELECT id, org_id, status, amount_kobo, currency, paystack_reference,
		       COALESCE(provider,'paystack'), COALESCE(provider_reference, paystack_reference),
		       package_snapshot,
		       COALESCE(authorization_url,''), COALESCE(access_code,''), payment_intent_expires_at
		FROM payment_intents WHERE id = $1
	`, intentID).Scan(
		&v.ID, &orgID, &v.Status, &v.AmountKobo, &v.Currency, &v.PaystackReference,
		&prov, &pref,
		&v.PackageSnapshot, &v.AuthorizationURL, &v.AccessCode, &v.ExpiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return IntentView{}, ErrNotFound
	}
	if err != nil {
		// Fallback without multi-provider columns
		err = s.pool.QueryRow(ctx, `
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
		prov, pref = gateway.Paystack, v.PaystackReference
	}
	v.Provider = prov
	v.ProviderReference = pref
	v.CheckoutURL = v.AuthorizationURL
	if prov == gateway.Paystack {
		if pub, e := s.creds.GetPaystack(ctx, orgID); e == nil {
			v.PublicKey = pub.PublicKey
		}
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

// MarkPaidFromWebhook is the Paystack-compatible path (numeric transaction id).
func (s *Service) MarkPaidFromWebhook(ctx context.Context, orgID uuid.UUID, reference string, txID int64, amountKobo int64, channel string, raw json.RawMessage) error {
	return s.MarkPaid(ctx, orgID, MarkPaidInput{
		Provider:          gateway.Paystack,
		Reference:         reference,
		ProviderTxID:      strconv.FormatInt(txID, 10),
		NumericTxID:       txID,
		AmountKobo:        amountKobo,
		Channel:           channel,
		Raw:               raw,
	})
}

// MarkPaidInput is provider-agnostic paid fulfillment.
type MarkPaidInput struct {
	Provider     string
	Reference    string
	ProviderTxID string
	NumericTxID  int64 // legacy payments.paystack_transaction_id
	AmountKobo   int64
	Channel      string
	Raw          json.RawMessage
}

// MarkPaid inserts payment idempotently and enqueues provision for any gateway.
func (s *Service) MarkPaid(ctx context.Context, orgID uuid.UUID, in MarkPaidInput) error {
	if in.Reference == "" {
		return ErrInvalidInput
	}
	if in.Provider == "" {
		in.Provider = gateway.Paystack
	}
	txID := in.NumericTxID
	if txID == 0 {
		if n, err := strconv.ParseInt(in.ProviderTxID, 10, 64); err == nil && n > 0 {
			txID = n
		} else {
			txID = syntheticNumericTxID(in.Provider, firstNonEmpty(in.ProviderTxID, in.Reference))
		}
	}
	providerTx := in.ProviderTxID
	if providerTx == "" {
		providerTx = strconv.FormatInt(txID, 10)
	}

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
	// Match multi-provider reference first, then legacy paystack_reference
	err = tx.QueryRow(ctx, `
		SELECT id, status, amount_kobo, package_snapshot, router_id, phone
		FROM payment_intents
		WHERE org_id = $1 AND (
			provider_reference = $2
			OR paystack_reference = $2
		)
		ORDER BY CASE WHEN provider_reference = $2 THEN 0 ELSE 1 END
		LIMIT 1
		FOR UPDATE
	`, orgID, in.Reference).Scan(&intentID, &status, &amount, &snap, &routerID, &phone)
	if errors.Is(err, pgx.ErrNoRows) {
		// Migration may not have provider_reference
		err = tx.QueryRow(ctx, `
			SELECT id, status, amount_kobo, package_snapshot, router_id, phone
			FROM payment_intents WHERE org_id = $1 AND paystack_reference = $2
			FOR UPDATE
		`, orgID, in.Reference).Scan(&intentID, &status, &amount, &snap, &routerID, &phone)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	// Already paid path: ensure payment row exists
	if status == "paid" || status == "fulfillment_pending" || status == "fulfilled" {
		_ = s.insertPaymentRow(ctx, tx, orgID, intentID, in.Reference, txID, amount, in.Channel, in.Raw, in.Provider, providerTx)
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

	if in.AmountKobo > 0 && in.AmountKobo != amount {
		return fmt.Errorf("%w: amount mismatch", ErrInvalidInput)
	}

	if err := s.insertPaymentRow(ctx, tx, orgID, intentID, in.Reference, txID, amount, in.Channel, in.Raw, in.Provider, providerTx); err != nil {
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
	svcType := "hotspot"
	if st, ok := m["service_type"].(string); ok && st != "" {
		svcType = st
	}

	var entID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO entitlements (
			org_id, router_id, site_id, service_type, source, source_id, package_snapshot,
			starts_at, expires_at, bytes_limit, status, phone, payment_intent_id
		) VALUES (
			$1,$2,$3,$4,'payment',$5,$6,$7,$8,$9,'pending_fulfillment',$10,$5
		) RETURNING id
	`, orgID, routerID, siteID, svcType, intentID, snap, now, exp, bytesLimit, phone).Scan(&entID)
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
			"body":       fmt.Sprintf("Syntropy: Payment received. Ref %s", in.Reference),
		})
		_, _ = tx.Exec(ctx, `
			INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload, status)
			VALUES ($1, 'payment_intent', $2, 'send_sms', $3, 'pending')
		`, orgID, intentID, smsPayload)
	}

	return tx.Commit(ctx)
}

func (s *Service) insertPaymentRow(ctx context.Context, tx pgx.Tx, orgID, intentID uuid.UUID, reference string, txID, amount int64, channel string, raw json.RawMessage, provider, providerTx string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO payments (
			org_id, intent_id, paystack_reference, paystack_transaction_id,
			amount_kobo, channel, paid_at, raw_event, provider, provider_transaction_id
		) VALUES ($1,$2,$3,$4,$5,$6,NOW(),$7,$8,$9)
		ON CONFLICT (paystack_transaction_id) DO NOTHING
	`, orgID, intentID, reference, txID, amount, channel, raw, provider, providerTx)
	if err != nil {
		// Fallback without multi-provider columns
		_, err = tx.Exec(ctx, `
			INSERT INTO payments (org_id, intent_id, paystack_reference, paystack_transaction_id, amount_kobo, channel, paid_at, raw_event)
			VALUES ($1,$2,$3,$4,$5,$6,NOW(),$7)
			ON CONFLICT (paystack_transaction_id) DO NOTHING
		`, orgID, intentID, reference, txID, amount, channel, raw)
	}
	return err
}

func syntheticNumericTxID(provider, ref string) int64 {
	sum := sha256.Sum256([]byte(provider + ":" + ref))
	n := int64(binary.BigEndian.Uint64(sum[:8]) & 0x7fffffffffffffff)
	if n == 0 {
		return 1
	}
	return n
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// RevokeByReference handles refund/dispute → revoke + CoA outbox.
func (s *Service) RevokeByReference(ctx context.Context, orgID uuid.UUID, reference, reason string) error {
	var intentID uuid.UUID
	err := s.pool.QueryRow(ctx, `
		SELECT id FROM payment_intents
		WHERE org_id = $1 AND (provider_reference = $2 OR paystack_reference = $2)
		LIMIT 1
	`, orgID, reference).Scan(&intentID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = s.pool.QueryRow(ctx, `
			SELECT id FROM payment_intents WHERE org_id = $1 AND paystack_reference = $2
		`, orgID, reference).Scan(&intentID)
	}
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
