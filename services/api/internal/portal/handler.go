package portal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/acctsync"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/credentials"
	"github.com/salanium/syntropy/services/api/internal/customeraccounts"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/gateway"
	"github.com/salanium/syntropy/services/api/internal/grace"
	"github.com/salanium/syntropy/services/api/internal/packages"
	"github.com/salanium/syntropy/services/api/internal/payments"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platformbilling"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
	"github.com/salanium/syntropy/services/api/internal/restore"
)

// Handler serves public portal routes.
type Handler struct {
	fleet        *fleet.Service
	pkgs         *packages.Service
	pay          *payments.Service
	creds        *credentials.Service
	grace        GraceStarter
	restore      Restorer
	phoneRecover paidLoginRecoverer
	pool         *pgxpool.Pool
	devices      deviceRestorer
	rl           *rateLimiter
	recoverRL    *rateLimiter
}

// GraceStarter starts unpaid grace windows.
type GraceStarter interface {
	StartGrace(ctx context.Context, intentID uuid.UUID, mac, ip, phone string) (time.Time, error)
}

// Restorer redeems restore tokens and loads RADIUS login.
type Restorer interface {
	Redeem(ctx context.Context, rawToken, mac string) (uuid.UUID, error)
	LoadSession(ctx context.Context, entitlementID uuid.UUID) (restore.Session, error)
	RotatePaymentPassword(ctx context.Context, entitlementID uuid.UUID) (restore.Session, error)
	IssueToken(ctx context.Context, entitlementID uuid.UUID) (string, error)
}

// deviceRestorer records the phone a restore token brought back and kicks
// the session its previous MAC still holds (agents.Service.DeviceRestored).
type deviceRestorer interface {
	DeviceRestored(ctx context.Context, entitlementID uuid.UUID, mac string)
}

// WithDeviceRestorer attaches the restore device hook.
func (h *Handler) WithDeviceRestorer(d deviceRestorer) *Handler {
	h.devices = d
	return h
}

// paidLoginRecoverer turns the checkout phone into the paid hotspot login.
type paidLoginRecoverer interface {
	RecoverByIntentPhone(ctx context.Context, intentID uuid.UUID, phone string) (payments.PaidLogin, error)
	RecoverByRouterPhone(ctx context.Context, routerSlug, phone string) (payments.PaidLogin, error)
}

// NewHandler constructs portal Handler.
func NewHandler(fl *fleet.Service, pkgs *packages.Service, pay *payments.Service, gr GraceStarter, rst Restorer) *Handler {
	return &Handler{
		fleet: fl, pkgs: pkgs, pay: pay, grace: gr, restore: rst,
		rl: newRateLimiter(60, time.Minute), recoverRL: newRateLimiter(5, 15*time.Minute),
	}
}

// WithCredentials attaches credentials for payment-method listing.
func (h *Handler) WithCredentials(c *credentials.Service) *Handler {
	h.creds = c
	return h
}

// WithPool attaches database pool for session state synchronization.
func (h *Handler) WithPool(pool *pgxpool.Pool) *Handler {
	h.pool = pool
	return h
}

// ListPaymentMethods GET /v1/portal/{routerSlug}/payment-methods
func (h *Handler) ListPaymentMethods(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "routerSlug")
	if !h.rl.allow("pm:" + r.RemoteAddr + ":" + slug) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests")
		return
	}
	if h.creds == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"items": []map[string]any{{
				"provider": gateway.Paystack, "label": "Paystack", "environment": "test",
			}},
		})
		return
	}
	rt, _, err := h.fleet.ResolveRouterBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, fleet.ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "PORTAL_NOT_FOUND", "Router not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "lookup failed")
		return
	}
	r = r.WithContext(auth.WithResolvedOrg(r.Context(), rt.OrgID))
	enabled, err := h.creds.ListEnabledProvidersForOrg(r.Context(), rt.OrgID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list methods failed")
		return
	}
	type item struct {
		Provider    string `json:"provider"`
		Label       string `json:"label"`
		Environment string `json:"environment"`
	}
	out := make([]item, 0, len(enabled))
	for _, p := range enabled {
		out = append(out, item{
			Provider:    p.Provider,
			Label:       providerLabel(p.Provider),
			Environment: p.Environment,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func providerLabel(id string) string {
	switch id {
	case gateway.Paystack:
		return "Paystack"
	case gateway.Monnify:
		return "Monnify"
	case gateway.Opay:
		return "OPay"
	default:
		return id
	}
}

// ListPackages GET /v1/portal/{routerSlug}/packages
func (h *Handler) ListPackages(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "routerSlug")
	if !h.rl.allow("pkg:" + r.RemoteAddr + ":" + slug) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests")
		return
	}
	rt, siteName, err := h.fleet.ResolveRouterBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, fleet.ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "PORTAL_NOT_FOUND", "Router not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "lookup failed")
		return
	}
	r = r.WithContext(auth.WithResolvedOrg(r.Context(), rt.OrgID))
	items, err := h.pkgs.ListActiveForOrg(r.Context(), rt.OrgID, rt.SiteID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list packages failed")
		return
	}
	// Load site branding for captive portal theme.
	var branding any
	if site, err := h.fleet.GetSite(r.Context(), rt.OrgID, rt.SiteID); err == nil && len(site.Branding) > 0 {
		_ = json.Unmarshal(site.Branding, &branding)
	}
	type item struct {
		ID          uuid.UUID `json:"id"`
		Name        string    `json:"name"`
		ServiceType string    `json:"service_type"`
		PriceKobo   int64     `json:"price_kobo"`
		Currency    string    `json:"currency"`
		DurationSec int       `json:"duration_sec"`
		DataBytes   *int64    `json:"data_bytes"`
		RateLimit   string    `json:"rate_limit"`
		SharedUsers int       `json:"shared_users"`
	}
	out := make([]item, 0, len(items))
	for _, p := range items {
		shared := p.SharedUsers
		if shared <= 0 {
			shared = 1
		}
		out = append(out, item{
			ID: p.ID, Name: p.Name, ServiceType: p.ServiceType, PriceKobo: p.PriceKobo,
			Currency: "NGN", DurationSec: p.DurationSec, DataBytes: p.DataBytes, RateLimit: p.RateLimit,
			SharedUsers: shared,
		})
	}
	var dnsName string
	if rt.HotspotDNSName != nil {
		dnsName = strings.TrimSpace(*rt.HotspotDNSName)
	}
	hosts := payments.RouterHotspotLoginHosts(dnsName, rt.HotspotLoginBaseURL)
	if hosts == nil {
		hosts = []string{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"router_slug":            rt.PortalSlug,
		"site_name":              siteName,
		"branding":               branding,
		"hotspot_dns_name":       dnsName,
		"hotspot_login_base_url": rt.HotspotLoginBaseURL,
		"hotspot_login_hosts":    hosts,
		// This router's own bridge address: the DNS-free login target. Empty
		// when unknown, and the portal then uses the router's link-login.
		"hotspot_gateway_ip": h.fleet.RouterHotspotGatewayIP(r.Context(), rt.ID),
		"items":              out,
	})
}

// CreateIntent POST /v1/portal/intents
func (h *Handler) CreateIntent(w http.ResponseWriter, r *http.Request) {
	if !h.rl.allow("intent:" + r.RemoteAddr) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests")
		return
	}
	// 30 per hour per observed client IP. The per-org cap is applied inside
	// CreateIntent after the slug resolves the organization.
	if !ratelimit.AllowIntentIP(httpx.ClientIP(r)) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests")
		return
	}
	var req struct {
		PackageID         string `json:"package_id"`
		RouterSlug        string `json:"router_slug"`
		Provider          string `json:"provider"`
		ChannelPreference string `json:"channel_preference"`
		Phone             string `json:"phone"`
		Email             string `json:"email"`
		MacAddress        string `json:"mac_address"`
		ClientIP          string `json:"client_ip"`
		LinkLogin         string `json:"link_login"`
		Dst               string `json:"dst"`
		Fulfillment       string `json:"fulfillment"`
		PromoCode         string `json:"promo_code"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "invalid json")
		return
	}
	pkgID, err := uuid.Parse(req.PackageID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "package_id required")
		return
	}
	idem := r.Header.Get("Idempotency-Key")
	view, err := h.pay.CreateIntent(r.Context(), payments.CreateIntentRequest{
		PackageID: pkgID, RouterSlug: req.RouterSlug, Provider: req.Provider,
		ChannelPreference: req.ChannelPreference,
		Phone:             req.Phone, Email: req.Email, MacAddress: req.MacAddress, ClientIP: req.ClientIP,
		LinkLogin:      req.LinkLogin,
		Dst:            req.Dst,
		Fulfillment:    req.Fulfillment,
		IdempotencyKey: idem,
		PromoCode:      req.PromoCode,
	})
	if err != nil {
		if customeraccounts.WritePublicError(w, err) {
			return
		}
		if platformbilling.WriteHTTP(w, err) {
			return
		}
		switch {
		case errors.Is(err, payments.ErrNoPaystack), errors.Is(err, payments.ErrNoProvider):
			httpx.WriteError(w, http.StatusUnprocessableEntity, "PAY_NOT_CONFIGURED", "Selected payment method is not configured")
		case errors.Is(err, payments.ErrConflict):
			httpx.WriteError(w, http.StatusConflict, "CHECKOUT_CONFLICT", "This checkout retry does not match the original purchase")
		case errors.Is(err, payments.ErrPhoneRequired):
			httpx.WriteError(w, http.StatusBadRequest, "PORTAL_PHONE_REQUIRED", "Enter an 11-digit phone number like 08012345678")
		case errors.Is(err, payments.ErrBlocked):
			httpx.WriteError(w, http.StatusForbidden, "CUSTOMER_BLOCKED", "This phone cannot purchase access. Contact the operator.")
		case errors.Is(err, payments.ErrCheckout):
			httpx.WriteError(w, http.StatusUnprocessableEntity, "PAY_CHECKOUT_FAILED", "Could not start Paystack checkout. In Settings → Payments, paste pk_test_/sk_test_ keys (not an email).")
		case errors.Is(err, payments.ErrPromo):
			httpx.WriteError(w, http.StatusUnprocessableEntity, "PROMO_INVALID", "That promo code is not valid for this plan")
		case errors.Is(err, payments.ErrInvalidInput) && strings.Contains(err.Error(), "minimum"):
			httpx.WriteError(w, http.StatusUnprocessableEntity, "PROMO_INVALID", "That promo code drops the price below the minimum")
		case errors.Is(err, payments.ErrRateLimited):
			httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests")
		case errors.Is(err, payments.ErrInvalidInput), errors.Is(err, fleet.ErrNotFound), errors.Is(err, packages.ErrNotFound):
			httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "invalid package, router, or provider")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "create intent failed")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, view)
}

// GetIntent GET /v1/portal/intents/{intentId}
func (h *Handler) GetIntent(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "intentId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "invalid intent id")
		return
	}
	view, err := h.pay.GetIntent(r.Context(), id, handoffToken(r))
	if err != nil {
		if customeraccounts.WritePublicError(w, err) {
			return
		}
		if errors.Is(err, payments.ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "PAY_NOT_FOUND", "intent not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "get intent failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, view)
}

// ConfirmIntent POST /v1/portal/intents/{intentId}/confirm
func (h *Handler) ConfirmIntent(w http.ResponseWriter, r *http.Request) {
	if !h.rl.allow("confirm:" + r.RemoteAddr) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "intentId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "invalid intent id")
		return
	}
	view, err := h.pay.ConfirmIntent(r.Context(), id, handoffToken(r))
	if err != nil {
		if customeraccounts.WritePublicError(w, err) {
			return
		}
		if errors.Is(err, payments.ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "PAY_NOT_FOUND", "intent not found")
			return
		}
		httpx.WriteError(w, http.StatusBadGateway, "PAY_VERIFY_FAILED", "could not confirm payment")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, view)
}

// StartGrace POST /v1/portal/intents/{intentId}/grace
func (h *Handler) StartGrace(w http.ResponseWriter, r *http.Request) {
	if h.grace == nil {
		httpx.WriteError(w, http.StatusNotImplemented, "GRACE_UNAVAILABLE", "grace not configured")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "intentId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "invalid intent id")
		return
	}
	var req struct {
		MacAddress string `json:"mac_address"`
		ClientIP   string `json:"client_ip"`
		Phone      string `json:"phone"`
	}
	_ = httpx.DecodeJSON(r, &req)
	// Never trust body client_ip — use the socket/proxy-observed address.
	ip := observedIP(r)
	exp, err := h.grace.StartGrace(r.Context(), id, req.MacAddress, ip, req.Phone)
	if err != nil {
		if customeraccounts.WritePublicError(w, err) {
			return
		}
		switch {
		case errors.Is(err, grace.ErrRateLimited):
			httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "grace rate limited")
		case errors.Is(err, grace.ErrInvalidInput):
			httpx.WriteError(w, http.StatusBadRequest, "GRACE_IDENTITY_REQUIRED", "mac or network identity required")
		case errors.Is(err, grace.ErrNotAllowed), errors.Is(err, grace.ErrNotFound):
			httpx.WriteError(w, http.StatusUnprocessableEntity, "GRACE_NOT_ALLOWED", "grace not allowed")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "grace failed")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status":             "grace_active",
		"grace_access_until": exp,
	})
}

// Restore POST /v1/portal/restore
func (h *Handler) Restore(w http.ResponseWriter, r *http.Request) {
	if h.restore == nil {
		httpx.WriteError(w, http.StatusNotImplemented, "RESTORE_UNAVAILABLE", "restore not configured")
		return
	}
	var req struct {
		Token string `json:"token"`
		Mac   string `json:"mac_address"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Token == "" {
		httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "token required")
		return
	}
	entID, err := h.restore.Redeem(r.Context(), req.Token, req.Mac)
	if err != nil {
		if customeraccounts.WritePublicError(w, err) {
			return
		}
		switch {
		case errors.Is(err, restore.ErrExpired):
			httpx.WriteError(w, http.StatusGone, "SESSION_EXPIRED", "Your session ended. Buy a plan or redeem a new voucher.")
		case errors.Is(err, restore.ErrNotFound), errors.Is(err, restore.ErrInvalidInput):
			httpx.WriteError(w, http.StatusNotFound, "RESTORE_INVALID", "Restore code is invalid or expired.")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "restore failed")
		}
		return
	}
	if h.devices != nil {
		h.devices.DeviceRestored(r.Context(), entID, req.Mac)
	}
	sess, err := h.restore.LoadSession(r.Context(), entID)
	if err != nil {
		if customeraccounts.WritePublicError(w, err) {
			return
		}
		if errors.Is(err, restore.ErrExpired) {
			httpx.WriteError(w, http.StatusGone, "SESSION_EXPIRED", "Your session ended. Buy a plan or redeem a new voucher.")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "restore failed")
		return
	}
	out := map[string]any{
		"entitlement_id": sess.EntitlementID,
		"status":         sess.Status,
		"restored":       true,
		"source":         sess.Source,
	}
	if sess.Username != "" && sess.Password != "" {
		out["hotspot_login"] = map[string]string{"username": sess.Username, "password": sess.Password}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// RestoreRotate POST /v1/portal/restore/rotate
func (h *Handler) RestoreRotate(w http.ResponseWriter, r *http.Request) {
	if h.restore == nil {
		httpx.WriteError(w, http.StatusNotImplemented, "RESTORE_UNAVAILABLE", "restore not configured")
		return
	}
	var req struct {
		Token string `json:"token"`
		Mac   string `json:"mac_address"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Token == "" {
		httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "token required")
		return
	}
	entID, err := h.restore.Redeem(r.Context(), req.Token, req.Mac)
	if err != nil {
		if customeraccounts.WritePublicError(w, err) {
			return
		}
		switch {
		case errors.Is(err, restore.ErrExpired):
			httpx.WriteError(w, http.StatusGone, "SESSION_EXPIRED", "Your session ended. Buy a plan or redeem a new voucher.")
		case errors.Is(err, restore.ErrNotFound), errors.Is(err, restore.ErrInvalidInput):
			httpx.WriteError(w, http.StatusNotFound, "RESTORE_INVALID", "Restore code is invalid or expired.")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "restore failed")
		}
		return
	}
	if h.devices != nil {
		// Before CloseUsername below, so the old MAC's open row is still visible.
		h.devices.DeviceRestored(r.Context(), entID, req.Mac)
	}
	sess, err := h.restore.RotatePaymentPassword(r.Context(), entID)
	if err != nil {
		if customeraccounts.WritePublicError(w, err) {
			return
		}
		if errors.Is(err, restore.ErrWrongSource) {
			httpx.WriteError(w, http.StatusUnprocessableEntity, "RESTORE_NO_ROTATE", "Voucher sessions use the printed code; enter that instead.")
			return
		}
		if errors.Is(err, restore.ErrExpired) {
			httpx.WriteError(w, http.StatusGone, "SESSION_EXPIRED", "Your session ended. Buy a plan or redeem a new voucher.")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "rotate failed")
		return
	}
	if h.pool != nil && sess.Username != "" {
		_, _ = acctsync.CloseUsername(r.Context(), h.pool, sess.Username)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"entitlement_id": sess.EntitlementID,
		"status":         sess.Status,
		"restored":       true,
		"rotated":        true,
		"hotspot_login":  map[string]string{"username": sess.Username, "password": sess.Password},
	})
}

// simple in-memory rate limiter
type rateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	buckets map[string][]time.Time
}

func (h *Handler) recoverer() paidLoginRecoverer {
	if h.phoneRecover != nil {
		return h.phoneRecover
	}
	return h.pay
}

// RecoverIntent POST /v1/portal/intents/{intentId}/recover
// The checkout phone is the fallback when the bank app drops the handoff token.
func (h *Handler) RecoverIntent(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "intentId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "invalid intent id")
		return
	}
	h.writePhoneRecovery(w, r, "recover:"+r.RemoteAddr+":"+id.String(), func() (payments.PaidLogin, error) {
		var req struct {
			Phone string `json:"phone"`
		}
		if err := httpx.DecodeJSON(r, &req); err != nil {
			return payments.PaidLogin{}, payments.ErrInvalidInput
		}
		rec := h.recoverer()
		if rec == nil {
			return payments.PaidLogin{}, payments.ErrRecoverDenied
		}
		return rec.RecoverByIntentPhone(r.Context(), id, req.Phone)
	})
}

// RecoverRouter POST /v1/portal/{routerSlug}/recover
func (h *Handler) RecoverRouter(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "routerSlug")
	h.writePhoneRecovery(w, r, "recover:"+r.RemoteAddr+":"+slug, func() (payments.PaidLogin, error) {
		var req struct {
			Phone string `json:"phone"`
		}
		if err := httpx.DecodeJSON(r, &req); err != nil {
			return payments.PaidLogin{}, payments.ErrInvalidInput
		}
		rec := h.recoverer()
		if rec == nil {
			return payments.PaidLogin{}, payments.ErrRecoverDenied
		}
		return rec.RecoverByRouterPhone(r.Context(), slug, req.Phone)
	})
}

func (h *Handler) writePhoneRecovery(w http.ResponseWriter, r *http.Request, limitKey string, load func() (payments.PaidLogin, error)) {
	lim := h.recoverRL
	if lim == nil {
		lim = h.rl
	}
	if lim != nil && !lim.allow(limitKey) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many attempts. Wait a few minutes and try the phone number again.")
		return
	}
	login, err := load()
	if err != nil {
		switch {
		case errors.Is(err, payments.ErrInvalidInput):
			httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "Enter the phone number used at checkout.")
		case errors.Is(err, payments.ErrProvisionPending):
			httpx.WriteError(w, http.StatusConflict, "PROVISION_PENDING", "Payment received. Access is still activating — try again in a few seconds.")
		case errors.Is(err, payments.ErrSessionExpired):
			httpx.WriteError(w, http.StatusGone, "SESSION_EXPIRED", "That payment's access has ended. Buy a new plan.")
		case errors.Is(err, payments.ErrRecoverDenied):
			httpx.WriteError(w, http.StatusUnauthorized, "RECOVER_DENIED", "That phone number does not match an active payment.")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not restore access")
		}
		return
	}
	out := map[string]any{
		"intent_id":   login.IntentID,
		"fulfillment": login.Fulfillment,
	}
	if login.EntitlementID != uuid.Nil {
		out["entitlement_id"] = login.EntitlementID
	}
	if login.Username != "" && login.Password != "" {
		out["hotspot_login"] = map[string]string{"username": login.Username, "password": login.Password}
		if h.restore != nil && login.EntitlementID != uuid.Nil {
			if tok, err := h.restore.IssueToken(r.Context(), login.EntitlementID); err == nil && tok != "" {
				out["restore_token"] = tok
			}
		}
	}
	if login.VoucherCode != "" {
		out["voucher_code"] = login.VoucherCode
		out["voucher_hint"] = login.VoucherHint
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func handoffToken(r *http.Request) string {
	if t := strings.TrimSpace(r.Header.Get("X-Handoff-Token")); t != "" {
		return t
	}
	return strings.TrimSpace(r.URL.Query().Get("handoff"))
}

func observedIP(r *http.Request) string {
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	return strings.Trim(host, "[]")
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, window: window, buckets: map[string][]time.Time{}}
}

func (r *rateLimiter) allow(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	cut := now.Add(-r.window)
	var kept []time.Time
	for _, t := range r.buckets[key] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	// Bug #8: evict empty keys to prevent unbounded map growth.
	if len(kept) == 0 {
		delete(r.buckets, key)
	}
	if len(kept) >= r.limit {
		r.buckets[key] = kept
		return false
	}
	kept = append(kept, now)
	r.buckets[key] = kept
	return true
}
