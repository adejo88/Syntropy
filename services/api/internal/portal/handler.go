package portal

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/grace"
	"github.com/salanium/syntropy/services/api/internal/packages"
	"github.com/salanium/syntropy/services/api/internal/payments"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/restore"
)

// Handler serves public portal routes.
type Handler struct {
	fleet   *fleet.Service
	pkgs    *packages.Service
	pay     *payments.Service
	grace   GraceStarter
	restore Restorer
	rl      *rateLimiter
}

// GraceStarter starts unpaid grace windows.
type GraceStarter interface {
	StartGrace(ctx context.Context, intentID uuid.UUID, mac, ip, phone string) (time.Time, error)
}

// Restorer redeems restore tokens.
type Restorer interface {
	Redeem(ctx context.Context, rawToken, mac string) (uuid.UUID, error)
}

// NewHandler constructs portal Handler.
func NewHandler(fl *fleet.Service, pkgs *packages.Service, pay *payments.Service, gr GraceStarter, rst Restorer) *Handler {
	return &Handler{fleet: fl, pkgs: pkgs, pay: pay, grace: gr, restore: rst, rl: newRateLimiter(60, time.Minute)}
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
	items, err := h.pkgs.ListActiveForOrg(r.Context(), rt.OrgID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list packages failed")
		return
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
	}
	out := make([]item, 0, len(items))
	for _, p := range items {
		out = append(out, item{
			ID: p.ID, Name: p.Name, ServiceType: p.ServiceType, PriceKobo: p.PriceKobo,
			Currency: "NGN", DurationSec: p.DurationSec, DataBytes: p.DataBytes, RateLimit: p.RateLimit,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"router_slug": slug,
		"site_name":   siteName,
		"items":       out,
	})
}

// CreateIntent POST /v1/portal/intents
func (h *Handler) CreateIntent(w http.ResponseWriter, r *http.Request) {
	if !h.rl.allow("intent:" + r.RemoteAddr) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests")
		return
	}
	var req struct {
		PackageID         string `json:"package_id"`
		RouterSlug        string `json:"router_slug"`
		ChannelPreference string `json:"channel_preference"`
		Phone             string `json:"phone"`
		Email             string `json:"email"`
		MacAddress        string `json:"mac_address"`
		ClientIP          string `json:"client_ip"`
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
		PackageID: pkgID, RouterSlug: req.RouterSlug, ChannelPreference: req.ChannelPreference,
		Phone: req.Phone, Email: req.Email, MacAddress: req.MacAddress, ClientIP: req.ClientIP,
		IdempotencyKey: idem,
	})
	if err != nil {
		switch {
		case errors.Is(err, payments.ErrNoPaystack):
			httpx.WriteError(w, http.StatusUnprocessableEntity, "PAY_NOT_CONFIGURED", "Paystack not configured for this org")
		case errors.Is(err, payments.ErrInvalidInput), errors.Is(err, fleet.ErrNotFound), errors.Is(err, packages.ErrNotFound):
			httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "invalid package or router")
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
	view, err := h.pay.GetIntent(r.Context(), id)
	if err != nil {
		if errors.Is(err, payments.ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "PAY_NOT_FOUND", "intent not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "get intent failed")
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
	exp, err := h.grace.StartGrace(r.Context(), id, req.MacAddress, req.ClientIP, req.Phone)
	if err != nil {
		switch {
		case errors.Is(err, grace.ErrRateLimited):
			httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "grace rate limited")
		case errors.Is(err, grace.ErrNotAllowed), errors.Is(err, grace.ErrNotFound):
			httpx.WriteError(w, http.StatusUnprocessableEntity, "GRACE_NOT_ALLOWED", err.Error())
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
		switch {
		case errors.Is(err, restore.ErrNotFound), errors.Is(err, restore.ErrExpired):
			httpx.WriteError(w, http.StatusNotFound, "RESTORE_INVALID", "invalid or expired token")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "restore failed")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"entitlement_id": entID,
		"status":         "rebound",
	})
}

// simple in-memory rate limiter
type rateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	buckets map[string][]time.Time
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
	if len(kept) >= r.limit {
		r.buckets[key] = kept
		return false
	}
	kept = append(kept, now)
	r.buckets[key] = kept
	return true
}
