package payments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/agents"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/credentials"
	"github.com/salanium/syntropy/services/api/internal/customeraccess"
	"github.com/salanium/syntropy/services/api/internal/customeraccounts"
	"github.com/salanium/syntropy/services/api/internal/customers"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/gateway"
	"github.com/salanium/syntropy/services/api/internal/packages"
	"github.com/salanium/syntropy/services/api/internal/paystack"
	"github.com/salanium/syntropy/services/api/internal/platformbilling"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
)

var (
	ErrNotFound         = errors.New("not found")
	ErrConflict         = errors.New("conflict")
	ErrInvalidInput     = errors.New("invalid input")
	ErrNoPaystack       = errors.New("paystack not configured")
	ErrNoProvider       = errors.New("payment provider not configured")
	ErrNotPaid          = errors.New("payment not confirmed by provider")
	ErrPhoneRequired    = errors.New("phone required")
	ErrCheckout         = errors.New("checkout failed")
	ErrBlocked          = errors.New("customer is blocked")
	ErrRecoverDenied    = errors.New("recover denied")
	ErrProvisionPending = errors.New("provision pending")
	ErrSessionExpired   = errors.New("session expired")
	ErrPromo            = errors.New("promo code is not valid")
	ErrRateLimited      = errors.New("rate limited")
)

// PaidLogin is a checkout-phone recovery of an already-paid session or voucher.
type PaidLogin struct {
	IntentID      uuid.UUID
	EntitlementID uuid.UUID
	Fulfillment   string
	Username      string
	Password      string
	VoucherCode   string
	VoucherHint   string
}

// Service creates payment intents and handles paid transitions.
type Service struct {
	pool            *pgxpool.Pool
	fleet           *fleet.Service
	pkgs            *packages.Service
	creds           *credentials.Service
	paystack        *paystack.Client
	gateways        gateway.Registry
	portal          string
	vouchers        *agents.Service
	customers       *customers.Service
	platformBilling bool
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

// WithVouchers enables pay-to-voucher fulfillment.
func (s *Service) WithVouchers(a *agents.Service) *Service {
	s.vouchers = a
	return s
}

// WithCustomers enables blocked-phone checks and lazy customer attach.
func (s *Service) WithCustomers(c *customers.Service) *Service {
	s.customers = c
	return s
}

// WithPlatformBilling turns on the sell gate. Off by default.
func (s *Service) WithPlatformBilling(on bool) *Service {
	s.platformBilling = on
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
	LinkLogin         string
	Dst               string // post-login landing page carried through checkout
	Fulfillment       string // session | voucher
	IdempotencyKey    string
	PromoCode         string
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
	Fulfillment        string          `json:"fulfillment,omitempty"`
	VoucherCode        string          `json:"voucher_code,omitempty"`
	VoucherHint        string          `json:"voucher_hint,omitempty"`
	ClaimToken         string          `json:"claim_token,omitempty"`
	HandoffToken       string          `json:"handoff_token,omitempty"`
}

// HotspotLogin is username/password handoff.
type HotspotLogin struct {
	Username  string `json:"username"`
	Password  string `json:"password"`
	LinkLogin string `json:"link_login,omitempty"`
}

// RecentPayment is a compact dashboard row.
type RecentPayment struct {
	ID          uuid.UUID  `json:"id"`
	Status      string     `json:"status"`
	AmountKobo  int64      `json:"amount_kobo"`
	Currency    string     `json:"currency"`
	Provider    string     `json:"provider"`
	PackageName string     `json:"package_name"`
	Phone       *string    `json:"phone,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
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
	// Org id comes from the slug lookup, not the request body. Counted before
	// the provider call so a capped venue does not open another checkout.
	if !ratelimit.AllowIntentOrg(rt.OrgID) {
		return IntentView{}, ErrRateLimited
	}
	ctx = auth.WithResolvedOrg(ctx, rt.OrgID)
	if s.platformBilling {
		if err := platformbilling.Allow(ctx, s.pool, rt.OrgID, platformbilling.ActSell); err != nil {
			return IntentView{}, err
		}
	}
	owner, err := customeraccounts.PurchaseOwner(ctx, s.pool, rt.OrgID)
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
	if provider != gateway.Paystack && provider != gateway.Monnify && provider != gateway.Opay && provider != gateway.Nomba {
		return IntentView{}, ErrInvalidInput
	}

	// The replay must match economic intent and authenticated owner.
	if req.IdempotencyKey != "" {
		var match bool
		e := s.pool.QueryRow(ctx, `SELECT customer_account_id IS NOT DISTINCT FROM $3::uuid AND package_id=$4 AND router_id=$5 AND provider=$6 AND fulfillment=$7 AND COALESCE(package_snapshot->>'promo_code','')=$8 AND COALESCE(phone,'')=$9 FROM payment_intents WHERE org_id=$1 AND idempotency_key=$2`, rt.OrgID, req.IdempotencyKey, owner, req.PackageID, rt.ID, provider, func() string {
			if req.Fulfillment == "voucher" {
				return "voucher"
			}
			return "session"
		}(), strings.TrimSpace(req.PromoCode), NormalizeNGPhone(req.Phone)).Scan(&match)
		if e == nil && !match {
			return IntentView{}, ErrConflict
		}
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return IntentView{}, e
		}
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

	now := time.Now().UTC()
	offer := PromoOffer{ExpiresAt: pkg.PromoExpiresAt, MaxRedemptions: pkg.PromoMaxRedemptions}
	if pkg.PromoCode != nil {
		offer.Code = *pkg.PromoCode
	}
	if pkg.PromoPercent != nil {
		offer.Percent = *pkg.PromoPercent
	}
	if strings.TrimSpace(req.PromoCode) != "" {
		if err := s.pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM payment_intents
			WHERE org_id = $1 AND package_id = $2
			  AND status IN ('fulfillment_pending', 'fulfilled')
			  AND lower(COALESCE(package_snapshot->>'promo_code','')) = lower($3)
		`, rt.OrgID, pkg.ID, offer.Code).Scan(&offer.PaidRedemptions); err != nil {
			return IntentView{}, err
		}
	}
	charged, promoApplied, err := ApplyPromo(pkg.PriceKobo, offer, req.PromoCode, now)
	if err != nil {
		return IntentView{}, err
	}

	snapMap := map[string]any{
		"id": pkg.ID, "name": pkg.Name, "service_type": pkg.ServiceType,
		"list_price_kobo": pkg.PriceKobo, "price_kobo": charged, "duration_sec": pkg.DurationSec,
		"data_bytes": pkg.DataBytes, "rate_limit": pkg.RateLimit, "shared_users": pkg.SharedUsers,
	}
	if pkg.FramedPool != nil && *pkg.FramedPool != "" {
		snapMap["framed_pool"] = *pkg.FramedPool
	}
	if pkg.FUPRateLimit != nil && strings.TrimSpace(*pkg.FUPRateLimit) != "" {
		snapMap["fup_rate_limit"] = radiuswriter.NormalizeMikrotikRate(*pkg.FUPRateLimit)
	}
	if pkg.FUPThresholdBytes != nil && *pkg.FUPThresholdBytes > 0 {
		snapMap["fup_threshold_bytes"] = *pkg.FUPThresholdBytes
	}
	if promoApplied {
		snapMap["promo_code"] = strings.TrimSpace(offer.Code)
		snapMap["promo_percent"] = offer.Percent
	}
	snap, _ := json.Marshal(snapMap)

	phone := NormalizeNGPhone(req.Phone)
	if !ValidNGPhone11(phone) {
		return IntentView{}, ErrPhoneRequired
	}
	if s.customers != nil {
		blocked, err := s.customers.IsBlocked(ctx, rt.OrgID, phone)
		if err == nil && blocked {
			return IntentView{}, ErrBlocked
		}
	}
	email := CustomerEmail(req.Email, phone)
	if email == "" {
		return IntentView{}, ErrPhoneRequired
	}

	fulfillment := strings.ToLower(strings.TrimSpace(req.Fulfillment))
	if fulfillment != "voucher" {
		fulfillment = "session"
	}

	var dnsName string
	if rt.HotspotDNSName != nil {
		dnsName = *rt.HotspotDNSName
	}
	if req.LinkLogin != "" && !AllowedHotspotLogin(req.LinkLogin, RouterHotspotLoginHosts(dnsName, rt.HotspotLoginBaseURL)...) {
		req.LinkLogin = ""
	}
	id := uuid.New()
	ref := paystack.NewReference()
	expires := time.Now().UTC().Add(time.Hour)
	handoffRaw, handoffHash, herr := NewHandoffToken()
	if herr != nil {
		return IntentView{}, herr
	}
	callback := IntentReturnURL(s.portal, req.RouterSlug, id, req.MacAddress, req.ClientIP, req.LinkLogin, req.Dst, handoffRaw)

	if creds.AccountID == uuid.Nil {
		return IntentView{}, fmt.Errorf("%w: configure provider credentials before checkout", ErrNoProvider)
	}
	// Persist the order, owner and fresh guest claim atomically before checkout.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return IntentView{}, err
	}
	defer tx.Rollback(ctx)
	claimRaw := ""
	// Persist the order and merchant context before any external request.
	err = tx.QueryRow(ctx, `
		INSERT INTO payment_intents (
			id, org_id, router_id, package_id, amount_kobo, package_snapshot, phone, email,
			mac_address, client_ip,
			paystack_reference, provider, provider_reference, provider_metadata,
			status, channel_preference, payment_intent_expires_at,
			idempotency_key, access_code, authorization_url, fulfillment, handoff_token_hash,provider_account_id,provider_environment,customer_account_id
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$17::macaddr,$18::inet,$9,$10,$11,'{}'::jsonb,
			'awaiting_customer_payment',$12,$13,$14,'','',$15,$16,$19,$20,$21
		) RETURNING id
	`, id, rt.OrgID, rt.ID, pkg.ID, charged, snap, nullStr(phone), nullStr(email),
		ref, provider, ref,
		nullStr(req.ChannelPreference), expires, nullStr(req.IdempotencyKey), fulfillment, handoffHash,
		optionalMAC(req.MacAddress), optionalInet(req.ClientIP), creds.AccountID, creds.Environment, owner,
	).Scan(&id)
	if err != nil {
		return IntentView{}, err
	}

	if owner == nil && fulfillment == "session" {
		claimRaw, err = customeraccounts.NewClaim(ctx, tx, rt.OrgID, id)
		if err != nil {
			return IntentView{}, err
		}
	}
	if err = customeraccounts.RecordAction(ctx, tx, "checkout", "payment_intent", id); err != nil {
		return IntentView{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return IntentView{}, err
	}
	var init gateway.InitResult
	gw := s.gateways.Get(provider)
	desc := CheckoutDescription(pkg.Name)
	initReq := gateway.InitRequest{
		Email: email, AmountKobo: charged, Reference: ref,
		CallbackURL: callback, Phone: phone, CustomerName: "Customer",
		ContractCode: creds.ContractCode,
		Description:  desc,
		Metadata: map[string]any{
			"router_slug": req.RouterSlug, "package_id": pkg.ID.String(),
			"package": pkg.Name, "provider": provider, "intent_id": id.String(),
			"custom_fields": []map[string]any{
				{"display_name": "Purpose", "variable_name": "purpose", "value": desc},
				{"display_name": "Package", "variable_name": "package", "value": pkg.Name},
				{"display_name": "Phone", "variable_name": "phone", "value": phone},
			},
		},
	}
	if s.creds != nil {
		if list, e := s.creds.ListProviders(ctx, rt.OrgID); e == nil {
			for _, p := range list {
				if p.Provider == provider && p.WebhookURL != "" {
					initReq.WebhookURL = p.WebhookURL
					break
				}
			}
		}
	}
	if gw == nil && provider == gateway.Paystack && s.paystack != nil {
		initRes, err := s.paystack.Initialize(ctx, creds.SecretKey, paystack.InitRequest{
			Email: email, Amount: charged, Reference: ref,
			Callback: callback, Description: desc,
			Metadata: initReq.Metadata,
		})
		if err != nil {
			_, _ = s.pool.Exec(ctx, `UPDATE payment_intents SET status='initialization_unknown',verification_error='checkout initialization outcome unknown',updated_at=now() WHERE id=$1 AND status='awaiting_customer_payment'`, id)
			return IntentView{}, fmt.Errorf("%w: %v", ErrCheckout, err)
		}
		init = gateway.InitResult{
			CheckoutURL: initRes.AuthorizationURL, ProviderReference: initRes.Reference, AccessCode: initRes.AccessCode,
		}
	} else if gw == nil {
		return IntentView{}, ErrNoProvider
	} else {
		init, err = gw.Initialize(ctx, creds, initReq)
		if err != nil {
			_, _ = s.pool.Exec(ctx, `UPDATE payment_intents SET status='initialization_unknown',verification_error='checkout initialization outcome unknown',updated_at=now() WHERE id=$1 AND status='awaiting_customer_payment'`, id)
			return IntentView{}, fmt.Errorf("%w: %v", ErrCheckout, err)
		}
	}
	if init.ProviderReference == "" {
		init.ProviderReference = ref
	}
	if init.CheckoutURL == "" {
		_, _ = s.pool.Exec(ctx, `UPDATE payment_intents SET status='initialization_unknown',verification_error='checkout initialization outcome unknown',updated_at=now() WHERE id=$1 AND status='awaiting_customer_payment'`, id)
		return IntentView{}, fmt.Errorf("%w: provider returned no checkout URL (check API keys)", ErrCheckout)
	}

	meta, _ := json.Marshal(init.Metadata)
	if len(meta) == 0 {
		meta = []byte("{}")
	}
	if _, err = s.pool.Exec(ctx, `UPDATE payment_intents SET authorization_url=$2,access_code=$3,paystack_reference=$4,provider_reference=$4,provider_metadata=$5::jsonb,updated_at=now() WHERE id=$1`, id, init.CheckoutURL, init.AccessCode, init.ProviderReference, string(meta)); err != nil {
		return IntentView{}, fmt.Errorf("%w: persist provider reference: %v", ErrCheckout, err)
	}

	return IntentView{
		ID:                id,
		Status:            "awaiting_customer_payment",
		AmountKobo:        charged,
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
		Fulfillment:       fulfillment,
		HandoffToken:      handoffRaw,
		ClaimToken:        claimRaw,
	}, nil
}

// GetIntent loads intent by id (public portal). Secrets require a valid handoff token.
func (s *Service) GetIntent(ctx context.Context, intentID uuid.UUID, handoff string) (IntentView, error) {
	var orgID uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT org_id FROM syntropy_payment_intent_org($1)`, intentID).Scan(&orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return IntentView{}, customeraccess.ErrDenied
	}
	if err != nil {
		return IntentView{}, err
	}
	ctx = auth.WithResolvedOrg(ctx, orgID)
	if err := customeraccess.Check(ctx, s.pool, "intent", intentID); err != nil {
		return IntentView{}, err
	}
	return s.intentView(ctx, intentID, handoff)
}

// intentView is private: background verification already scopes the order to
// an org and never receives a browser proof or exposes a response to a guest.
func (s *Service) intentView(ctx context.Context, intentID uuid.UUID, handoff string) (IntentView, error) {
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

	var fulfill string
	var voucherID *uuid.UUID
	var revealed *time.Time
	_ = s.pool.QueryRow(ctx, `
		SELECT COALESCE(fulfillment,'session'), voucher_id, voucher_revealed_at
		FROM payment_intents WHERE id = $1
	`, intentID).Scan(&fulfill, &voucherID, &revealed)
	if fulfill == "" {
		fulfill = "session"
	}
	v.Fulfillment = fulfill
	if fulfill == "voucher" && voucherID != nil && s.vouchers != nil {
		var stored []byte
		_ = s.pool.QueryRow(ctx, `SELECT handoff_token_hash FROM payment_intents WHERE id = $1`, intentID).Scan(&stored)
		canReveal := HandoffOK(handoff, stored)
		if p, ok := customeraccess.From(ctx); ok && p.OrgID == orgID {
			var owner *uuid.UUID
			_ = s.pool.QueryRow(ctx, `SELECT customer_account_id FROM payment_intents WHERE id=$1`, intentID).Scan(&owner)
			canReveal = canReveal || (owner != nil && *owner == p.AccountID)
		}
		hint, code := s.revealVoucher(ctx, orgID, *voucherID, canReveal)
		v.VoucherHint = hint
		if canReveal {
			v.VoucherCode = code
			if code != "" && revealed == nil {
				_, _ = s.pool.Exec(ctx, `UPDATE payment_intents SET voucher_revealed_at = NOW() WHERE id = $1`, intentID)
			}
		}
	}

	// Attach entitlement + optional hotspot login if fulfilled
	var entID uuid.UUID
	var entStatus string
	var delivered *time.Time
	err = s.pool.QueryRow(ctx, `
		SELECT id, status, credentials_delivered_at FROM entitlements
		WHERE payment_intent_id = $1 AND source = 'payment'
		ORDER BY created_at DESC LIMIT 1
	`, intentID).Scan(&entID, &entStatus, &delivered)
	if err == nil {
		v.EntitlementID = &entID
		if delivered != nil {
			v.HotspotLoginReveal = true
		}
	}
	return v, nil
}

// RecoverByIntentPhone returns the paid login when phone matches this intent.
// A wrong phone and a missing intent are both ErrRecoverDenied.
func (s *Service) RecoverByIntentPhone(ctx context.Context, intentID uuid.UUID, phone string) (PaidLogin, error) {
	if s.pool == nil || !ValidNGPhone11(phone) {
		return PaidLogin{}, ErrRecoverDenied
	}
	row := s.pool.QueryRow(ctx, `
		SELECT pi.id, pi.org_id, COALESCE(pi.phone,''), pi.status, COALESCE(pi.fulfillment,'session'), pi.voucher_id,
		       e.id, COALESCE(e.status,''), e.expires_at, COALESCE(sb.radius_username,'')
		FROM payment_intents pi
		LEFT JOIN entitlements e ON e.payment_intent_id = pi.id AND e.source = 'payment'
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		WHERE pi.id = $1 AND pi.customer_account_id IS NULL AND e.customer_account_id IS NULL
		ORDER BY e.created_at DESC NULLS LAST
		LIMIT 1
	`, intentID)
	return s.finishPhoneRecovery(ctx, row, phone)
}

// RecoverByRouterPhone returns the newest paid login for this hotspot and phone.
func (s *Service) RecoverByRouterPhone(ctx context.Context, routerSlug, phone string) (PaidLogin, error) {
	phone = NormalizeNGPhone(phone)
	if s.pool == nil || !ValidNGPhone11(phone) || strings.TrimSpace(routerSlug) == "" {
		return PaidLogin{}, ErrRecoverDenied
	}
	row := s.pool.QueryRow(ctx, `
		SELECT pi.id, pi.org_id, COALESCE(pi.phone,''), pi.status, COALESCE(pi.fulfillment,'session'), pi.voucher_id,
		       e.id, COALESCE(e.status,''), e.expires_at, COALESCE(sb.radius_username,'')
		FROM payment_intents pi
		JOIN routers r ON r.id = pi.router_id
		LEFT JOIN entitlements e ON e.payment_intent_id = pi.id AND e.source = 'payment'
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		WHERE r.portal_slug = $1
		  AND pi.phone = $2 AND pi.customer_account_id IS NULL AND e.customer_account_id IS NULL
		  AND pi.status IN ('paid','fulfillment_pending','fulfilled')
		ORDER BY pi.paid_at DESC NULLS LAST, e.created_at DESC NULLS LAST
		LIMIT 1
	`, routerSlug, phone)
	return s.finishPhoneRecovery(ctx, row, phone)
}

func (s *Service) finishPhoneRecovery(ctx context.Context, row pgx.Row, phone string) (PaidLogin, error) {
	var (
		out       PaidLogin
		orgID     uuid.UUID
		stored    string
		status    string
		fulfill   string
		voucherID *uuid.UUID
		entID     *uuid.UUID
		entStatus string
		expires   *time.Time
		username  string
	)
	err := row.Scan(&out.IntentID, &orgID, &stored, &status, &fulfill, &voucherID, &entID, &entStatus, &expires, &username)
	if errors.Is(err, pgx.ErrNoRows) {
		return PaidLogin{}, ErrRecoverDenied
	}
	if err != nil {
		return PaidLogin{}, err
	}
	var exp time.Time
	if expires != nil {
		exp = *expires
	}
	kind := DecidePaidRecovery(PaidRecoveryInput{
		PhoneOK:           CheckoutPhoneMatches(stored, phone),
		IntentStatus:      status,
		Fulfillment:       fulfill,
		EntitlementStatus: entStatus,
		ExpiresAt:         exp,
		HasUsername:       strings.TrimSpace(username) != "",
		Now:               time.Now().UTC(),
	})
	switch kind {
	case RecoveryPending:
		return PaidLogin{}, ErrProvisionPending
	case RecoveryExpired:
		return PaidLogin{}, ErrSessionExpired
	case RecoveryDenied:
		return PaidLogin{}, ErrRecoverDenied
	case RecoveryVoucher:
		out.Fulfillment = "voucher"
		if voucherID != nil {
			out.VoucherHint, out.VoucherCode = s.revealVoucher(ctx, orgID, *voucherID, true)
		}
		if out.VoucherCode == "" {
			return PaidLogin{}, ErrProvisionPending
		}
		return out, nil
	default:
		out.Fulfillment = "session"
		if entID != nil {
			out.EntitlementID = *entID
		}
		out.Username = username
		err = s.pool.QueryRow(ctx, `
			SELECT value FROM radcheck WHERE username = $1 AND attribute = 'Cleartext-Password' LIMIT 1
		`, username).Scan(&out.Password)
		if err != nil || out.Password == "" {
			return PaidLogin{}, ErrProvisionPending
		}
		return out, nil
	}
}

// ValidHandoffForEntitlement is true when the reveal token matches the entitlement or its intent.
func (s *Service) ValidHandoffForEntitlement(ctx context.Context, entitlementID uuid.UUID, raw string) bool {
	if raw == "" {
		return false
	}
	var hash []byte
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(e.handoff_token_hash, pi.handoff_token_hash)
		FROM entitlements e
		LEFT JOIN payment_intents pi ON pi.id = e.payment_intent_id
		WHERE e.id = $1
	`, entitlementID).Scan(&hash)
	if err != nil {
		return false
	}
	return HandoffOK(raw, hash)
}

// ConfirmIntent verifies the intent with the provider and fulfills if paid.
// Safe to call from the public portal return page. Pending payments return the current view.
func (s *Service) ConfirmIntent(ctx context.Context, intentID uuid.UUID, handoff string) (IntentView, error) {
	if err := customeraccess.Check(ctx, s.pool, "intent", intentID); err != nil {
		return IntentView{}, err
	}
	view, err := s.confirm(ctx, uuid.Nil, intentID, "", false, handoff)
	return view, err
}

// AdminVerify looks up a reference for an org and fulfills only if the provider says paid.
func (s *Service) AdminVerify(ctx context.Context, orgID uuid.UUID, reference string) (map[string]any, error) {
	view, err := s.confirm(ctx, orgID, uuid.Nil, reference, true, "")
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"status":         view.Status,
		"reference":      firstNonEmpty(view.ProviderReference, view.PaystackReference),
		"intent_id":      view.ID,
		"fulfilled_path": view.Status == "fulfillment_pending" || view.Status == "fulfilled" || view.Status == "paid",
	}, nil
}

func (s *Service) confirm(ctx context.Context, orgID, intentID uuid.UUID, reference string, failIfUnpaid bool, handoff string) (IntentView, error) {
	var (
		id, org uuid.UUID
		status  string
		amount  int64
		prov    string
		pref    string
	)
	var err error
	if intentID != uuid.Nil {
		err = s.pool.QueryRow(ctx, `
			SELECT id, org_id, status, amount_kobo,
			       COALESCE(provider,'paystack'),
			       COALESCE(NULLIF(provider_reference,''), paystack_reference)
			FROM payment_intents WHERE id = $1
		`, intentID).Scan(&id, &org, &status, &amount, &prov, &pref)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			err = s.pool.QueryRow(ctx, `
				SELECT id, org_id, status, amount_kobo, 'paystack', paystack_reference
				FROM payment_intents WHERE id = $1
			`, intentID).Scan(&id, &org, &status, &amount, &prov, &pref)
		}
	} else {
		err = s.pool.QueryRow(ctx, `
			SELECT id, org_id, status, amount_kobo,
			       COALESCE(provider,'paystack'),
			       COALESCE(NULLIF(provider_reference,''), paystack_reference)
			FROM payment_intents
			WHERE org_id = $1 AND (provider_reference = $2 OR paystack_reference = $2)
			ORDER BY created_at DESC LIMIT 1
		`, orgID, reference).Scan(&id, &org, &status, &amount, &prov, &pref)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			err = s.pool.QueryRow(ctx, `
				SELECT id, org_id, status, amount_kobo, 'paystack', paystack_reference
				FROM payment_intents WHERE org_id = $1 AND paystack_reference = $2
			`, orgID, reference).Scan(&id, &org, &status, &amount, &prov, &pref)
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return IntentView{}, ErrNotFound
	}
	if err != nil {
		return IntentView{}, err
	}
	if orgID != uuid.Nil && orgID != org {
		return IntentView{}, ErrNotFound
	}
	view := func() (IntentView, error) {
		if orgID != uuid.Nil {
			return s.intentView(ctx, id, "")
		}
		return s.GetIntent(ctx, id, handoff)
	}
	if IsTerminalMoneyStatus(status) {
		return IntentView{}, ErrConflict
	}
	if status == "paid" || status == "fulfillment_pending" || status == "fulfilled" {
		return view()
	}

	creds, err := s.creds.DecryptProviderForWebhook(ctx, org, prov)
	if err != nil {
		if prov == gateway.Paystack {
			return IntentView{}, ErrNoPaystack
		}
		return IntentView{}, ErrNoProvider
	}
	gw := s.gateways.Get(prov)
	if gw == nil {
		return IntentView{}, ErrNoProvider
	}
	vr, err := gw.Verify(ctx, creds, pref)
	if err != nil {
		return IntentView{}, err
	}
	if vr.Paid || vr.AmountKobo > 0 {
		if err = s.recordObservation(ctx, org, prov, pref, vr); err != nil {
			return IntentView{}, err
		}
		if vr.ProviderReference != pref {
			return IntentView{}, fmt.Errorf("%w: verified reference mismatch", ErrConflict)
		}
	}
	if !vr.Paid {
		if failIfUnpaid {
			return IntentView{}, ErrNotPaid
		}
		return view()
	}
	if err := s.MarkPaid(ctx, org, MarkPaidInput{
		ProviderAccountID: creds.AccountID,
		Provider:          prov,
		Reference:         firstNonEmpty(vr.ProviderReference, pref),
		ProviderTxID:      vr.ProviderTxID,
		AmountKobo:        vr.AmountKobo,
		Currency:          vr.Currency, Environment: vr.Environment, PaidAt: vr.PaidAt,
		Channel: firstNonEmpty(vr.Channel, "checkout"),
		Raw:     vr.Raw,
	}); err != nil {
		return IntentView{}, err
	}
	return view()
}

// PaidHint is a verified-signature webhook that still needs provider Verify + MarkPaid.
type PaidHint struct {
	Provider     string
	Reference    string
	ProviderTxID string
	AmountKobo   int64
	Channel      string
	Raw          json.RawMessage
}

// EnqueuePaidHint records the webhook and enqueues worker verify+fulfill (ACK-fast).
func (s *Service) EnqueuePaidHint(ctx context.Context, orgID uuid.UUID, in PaidHint) error {
	if in.Reference == "" && in.ProviderTxID == "" {
		return ErrInvalidInput
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	inserted, err := tx.Exec(ctx, `
		INSERT INTO webhook_events (org_id, provider, provider_reference, provider_transaction_id, amount_kobo, raw_event)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT DO NOTHING
	`, orgID, in.Provider, in.Reference, firstNonEmpty(in.ProviderTxID, in.Reference), in.AmountKobo, in.Raw)
	if err != nil {
		return err
	}
	if inserted.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	payload, _ := json.Marshal(in)
	agg := orgID
	if _, err := tx.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload, status)
		VALUES ($1, 'payment_intent', $2, 'verify_and_fulfill', $3, 'pending')
	`, orgID, agg, payload); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// FulfillPaidHint is the worker side: Verify with the provider, then MarkPaid.
func (s *Service) FulfillPaidHint(ctx context.Context, orgID uuid.UUID, in PaidHint) error {
	if in.Provider == "" {
		in.Provider = gateway.Paystack
	}
	ref := firstNonEmpty(in.Reference, in.ProviderTxID)
	creds, err := s.creds.DecryptProviderForWebhook(ctx, orgID, in.Provider)
	if err != nil {
		if in.Provider == gateway.Paystack {
			return ErrNoPaystack
		}
		return ErrNoProvider
	}
	gw := s.gateways.Get(in.Provider)
	if gw == nil {
		return ErrNoProvider
	}
	vr, err := gw.Verify(ctx, creds, ref)
	if err != nil {
		return err
	}
	if vr.Paid || vr.AmountKobo > 0 {
		if err = s.recordObservation(ctx, orgID, in.Provider, ref, vr); err != nil {
			return err
		}
		if vr.ProviderReference != ref {
			return fmt.Errorf("%w: verified reference mismatch", ErrConflict)
		}
	}
	if !vr.Paid {
		return ErrNotPaid
	}
	return s.MarkPaid(ctx, orgID, MarkPaidInput{
		ProviderAccountID: creds.AccountID,
		Provider:          in.Provider,
		Reference:         firstNonEmpty(vr.ProviderReference, ref),
		ProviderTxID:      firstNonEmpty(vr.ProviderTxID, in.ProviderTxID),
		AmountKobo:        vr.AmountKobo,
		Currency:          vr.Currency, Environment: vr.Environment, PaidAt: vr.PaidAt,
		Channel: firstNonEmpty(vr.Channel, in.Channel),
		Raw:     firstRaw(vr.Raw, in.Raw),
	})
}

func firstRaw(a, b json.RawMessage) json.RawMessage {
	if len(a) > 0 {
		return a
	}
	return b
}

// MarkPaidInput is provider-agnostic paid fulfillment.
type MarkPaidInput struct {
	ProviderAccountID uuid.UUID
	Currency          string
	Environment       string
	PaidAt            time.Time
	Provider          string
	Reference         string
	ProviderTxID      string
	NumericTxID       int64 // legacy payments.paystack_transaction_id
	AmountKobo        int64
	Channel           string
	Raw               json.RawMessage
}

// MarkPaid inserts payment idempotently and enqueues provision for any gateway.
func (s *Service) MarkPaid(ctx context.Context, orgID uuid.UUID, in MarkPaidInput) error {
	if in.Reference == "" {
		return ErrInvalidInput
	}
	if in.Provider == "" {
		in.Provider = gateway.Paystack
	}
	if in.Currency != "NGN" || (in.Environment != "live" && in.Environment != "test") || in.ProviderTxID == "" {
		return fmt.Errorf("%w: missing or invalid verification identity", ErrInvalidInput)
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
	var fulfillment string
	var packageID uuid.UUID
	var accountID *uuid.UUID
	var environment string
	// Match multi-provider reference first, then legacy paystack_reference
	err = tx.QueryRow(ctx, `
		SELECT id, status, amount_kobo, package_snapshot, router_id, phone,
		       COALESCE(fulfillment,'session'), package_id,provider_account_id,provider_environment
		FROM payment_intents
		WHERE org_id = $1 AND provider=$3 AND (
			provider_reference = $2
			OR paystack_reference = $2
		)
		ORDER BY CASE WHEN provider_reference = $2 THEN 0 ELSE 1 END
		LIMIT 1
		FOR UPDATE
	`, orgID, in.Reference, in.Provider).Scan(&intentID, &status, &amount, &snap, &routerID, &phone, &fulfillment, &packageID, &accountID, &environment)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	if environment != "legacy" && environment != in.Environment {
		return fmt.Errorf("%w: payment environment mismatch", ErrInvalidInput)
	}
	currentAccount := in.ProviderAccountID
	if accountID == nil || currentAccount == uuid.Nil || *accountID != currentAccount {
		return fmt.Errorf("%w: verified merchant does not match checkout; review payment", ErrConflict)
	}

	if IsTerminalMoneyStatus(status) {
		return fmt.Errorf("%w: intent is %s", ErrConflict, status)
	}
	if in.AmountKobo <= 0 {
		return ErrInvalidInput
	}
	if err = s.insertVerifiedPayment(ctx, tx, orgID, intentID, currentAccount, in); err != nil {
		return err
	}
	if amountErr := AcceptPaidAmount(in.AmountKobo, amount); amountErr != nil {
		if _, err = tx.Exec(ctx, `UPDATE payment_intents SET status='payment_rejected',verification_error=$2,updated_at=now() WHERE id=$1`, intentID, amountErr.Error()); err != nil {
			return err
		}
		if err = tx.Commit(ctx); err != nil {
			return err
		}
		return amountErr
	}
	paymentGrants := 0
	if status == "fulfilled" && fulfillment != "voucher" {
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM entitlements WHERE payment_intent_id = $1 AND source = 'payment'`, intentID).Scan(&paymentGrants); err != nil {
			return err
		}
	}
	if fulfillment == "voucher" && !CanFulfillStatus(status) {
		return tx.Commit(ctx)
	}
	if fulfillment != "voucher" && !SessionGrantNeeded(status, fulfillment, paymentGrants) {
		return tx.Commit(ctx)
	}

	// Revoke grace and enqueue disconnect atomically before provisioning paid access.
	// A grace provision used to mark this intent fulfilled. The paid grant is
	// still missing, and the short grace login must not stay online beside it.
	if status == "grace_active" || (status == "fulfilled" && paymentGrants == 0) {
		rows, e := tx.Query(ctx, `SELECT id FROM entitlements WHERE payment_intent_id=$1 AND source='grace'`, intentID)
		if e != nil {
			return e
		}
		var ids []uuid.UUID
		for rows.Next() {
			var id uuid.UUID
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return e
			}
			ids = append(ids, id)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, id := range ids {
			if _, e = tx.Exec(ctx, `UPDATE entitlements SET status='revoked',updated_at=now() WHERE id=$1`, id); e != nil {
				return e
			}
			payload, _ := json.Marshal(map[string]string{"entitlement_id": id.String()})
			if _, e = tx.Exec(ctx, `INSERT INTO outbox(org_id,aggregate_type,aggregate_id,event_type,payload) VALUES($1,'entitlement',$2,'coa_disconnect',$3)`, orgID, id, payload); e != nil {
				return e
			}
		}
	}

	if fulfillment == "voucher" && s.vouchers != nil && packageID != uuid.Nil {
		issued, _, err := s.vouchers.InsertPaidVoucher(ctx, tx, orgID, packageID, snap, amount)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE payment_intents SET status = 'fulfilled', paid_at = NOW(),
			    voucher_id = $2, updated_at = NOW()
			WHERE id = $1
		`, intentID, issued.ID)
		if err != nil {
			return err
		}
		if phone != nil && *phone != "" && !customeraccounts.IntentOwned(ctx, tx, intentID) {
			smsPayload, _ := json.Marshal(map[string]string{
				"phone":      *phone,
				"event_type": "payment_receipt",
				"body":       fmt.Sprintf("Syntropy: Paid. Voucher %s", issued.Code),
			})
			_, _ = tx.Exec(ctx, `
				INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload, status)
				VALUES ($1, 'payment_intent', $2, 'send_sms', $3, 'pending')
			`, orgID, intentID, smsPayload)
		}
		return tx.Commit(ctx)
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

	entID := uuid.New()
	login := radiuswriter.LoginUsername(svcType, "", "", entID)
	err = tx.QueryRow(ctx, `
		INSERT INTO entitlements (
			id, org_id, router_id, site_id, service_type, source, source_id, package_snapshot,
			starts_at, expires_at, bytes_limit, status, phone, payment_intent_id, radius_username
		) VALUES (
			$1,$2,$3,$4,$5,'payment',$6,$7,$8,$9,$10,'pending_fulfillment',$11,$6,$12
		) RETURNING id
	`, entID, orgID, routerID, siteID, svcType, intentID, snap, now, exp, bytesLimit, phone, login).Scan(&entID)
	if err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		UPDATE entitlements SET handoff_token_hash = pi.handoff_token_hash
		FROM payment_intents pi WHERE entitlements.id = $1 AND pi.id = $2
	`, entID, intentID)

	// Outbox provision
	var intentMAC string
	_ = tx.QueryRow(ctx, `SELECT COALESCE(mac_address::text,'') FROM payment_intents WHERE id = $1`, intentID).Scan(&intentMAC)
	payload, _ := json.Marshal(map[string]any{
		"entitlement_id":    entID.String(),
		"payment_intent_id": intentID.String(),
		"router_id":         routerID.String(),
		"mac_address":       intentMAC,
	})
	_, err = tx.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload, status)
		VALUES ($1, 'entitlement', $2, 'provision', $3, 'pending')
	`, orgID, entID, payload)
	if err != nil {
		return err
	}

	if phone != nil && *phone != "" && !customeraccounts.IntentOwned(ctx, tx, intentID) {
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

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if phone != nil && *phone != "" && s.customers != nil {
		if cust, err := s.customers.FindOrCreate(ctx, orgID, *phone, "payment"); err == nil {
			s.customers.AttachEntitlement(ctx, orgID, entID, cust.ID)
		}
	}
	return nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
