package platformadmin

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/identity"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
)

// setupLimit throttles token guesses per client IP. The token itself is 256
// bits, so this defends hygiene (log noise, keyed probing) rather than entropy.
var setupLimit = ratelimit.New(10, time.Hour)

// setupFunc is the handler's seam for tests.
type setupFunc func(ctx context.Context, rawToken, password string) error

// Handler serves platform-admin routes.
type Handler struct {
	setup     setupFunc
	svc       *Service
	passwords StaffPassword
	sessions  StaffSessions
}

// NewHandler constructs the handler against the real service.
func NewHandler(pool *pgxpool.Pool, tokens *auth.TokenService) *Handler {
	h := &Handler{svc: NewService(pool, tokens)}
	h.setup = func(ctx context.Context, rawToken, password string) error {
		return completeSetup(ctx, pool, rawToken, password, h.passwords)
	}
	return h
}

// WithStaffPassword updates the linked authenticator when a setup link sets a password.
func (h *Handler) WithStaffPassword(p StaffPassword) *Handler {
	if h == nil {
		return nil
	}
	h.passwords = p
	return h
}

// WithStaffSessions ends Authula sessions when a platform admin locks a user
// or revokes that user's sessions.
func (h *Handler) WithStaffSessions(s StaffSessions) *Handler {
	if h == nil {
		return nil
	}
	h.sessions = s
	return h
}

// CompleteSetup handles POST /v1/platform/admin/setup (public, one-time token).
func (h *Handler) CompleteSetup(w http.ResponseWriter, r *http.Request) {
	if !setupLimit.Allow("ip:" + httpx.ClientIP(r)) {
		httpx.WriteError(w, http.StatusTooManyRequests, "SETUP_THROTTLED", "Too many attempts. Try again later.")
		return
	}
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "SETUP_INVALID_REQUEST", "invalid json")
		return
	}
	if err := h.setup(r.Context(), req.Token, req.Password); err != nil {
		switch {
		case errors.Is(err, ErrWeakPassword):
			httpx.WriteError(w, http.StatusBadRequest, "SETUP_WEAK_PASSWORD", "Password must be at least 10 characters")
		case errors.Is(err, ErrInvalidToken):
			httpx.WriteError(w, http.StatusBadRequest, "SETUP_TOKEN_INVALID", "This setup link is invalid, expired, or already used. A fresh link is printed in the api logs on restart.")
		case errors.Is(err, identity.ErrProviderUnavailable):
			httpx.WriteError(w, http.StatusServiceUnavailable, "AUTH_PROVIDER_UNAVAILABLE", "authentication provider unavailable")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Setup failed")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
