package auth

import (
	"errors"
	"net/http"
	"time"

	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
)

var loginLimit = ratelimit.New(20, time.Minute)

// Handler serves /v1/auth/* routes.
type Handler struct {
	svc *Service
}

// NewHandler constructs an auth Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type logoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// Login handles POST /v1/auth/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if !loginLimit.Allow("ip:" + r.RemoteAddr) {
		h.svc.RecordAudit(r.Context(), auditlog.Event{
			Action:   "auth.login",
			Outcome:  auditlog.OutcomeDenied,
			Reason:   "LOGIN_THROTTLED",
			Metadata: map[string]any{},
		})
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many login attempts")
		return
	}
	var req loginRequest
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Email == "" || req.Password == "" {
		httpx.WriteError(w, http.StatusBadRequest, "AUTH_INVALID_REQUEST", "email and password are required")
		return
	}
	pair, err := h.svc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidCredentials), errors.Is(err, ErrUserDisabled), errors.Is(err, ErrMemberInactive), errors.Is(err, ErrOrgNotActive):
			// Failed logins are written outside any transaction and before
			// the response, so the evidence survives even though nothing
			// else happened (PCI DSS 10.2.1.4). No org is attributable on
			// a failed login — the row is platform-scope. ORG_NOT_ACTIVE
			// stays in the audit reason and is not the client code.
			h.svc.RecordAudit(r.Context(), auditlog.Event{
				Action:   "auth.login",
				Outcome:  auditlog.OutcomeFailure,
				Reason:   loginFailReason(err),
				Metadata: map[string]any{"email": req.Email},
			})
			httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Invalid credentials")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Login failed")
		}
		return
	}
	orgID := pair.Member.OrgID
	userID := pair.Member.UserID
	h.svc.RecordAudit(r.Context(), auditlog.Event{
		OrgID:       &orgID,
		ActorUserID: &userID,
		Action:      "auth.login",
		Metadata:    map[string]any{"email": req.Email},
	})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token":  pair.AccessToken,
		"token_type":    "Bearer",
		"expires_in":    pair.ExpiresIn,
		"refresh_token": pair.RefreshToken,
		"member":        pair.Member,
	})
}

// loginFailReason maps a login sentinel to its audit reason code.
func loginFailReason(err error) string {
	switch {
	case errors.Is(err, ErrUserDisabled):
		return "AUTH_USER_DISABLED"
	case errors.Is(err, ErrMemberInactive):
		return "AUTH_MEMBER_INACTIVE"
	case errors.Is(err, ErrOrgNotActive):
		return "ORG_NOT_ACTIVE"
	default:
		return "AUTH_INVALID_CREDENTIALS"
	}
}

// Refresh handles POST /v1/auth/refresh.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	if !loginLimit.Allow("refresh:" + r.RemoteAddr) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many refresh attempts")
		return
	}
	var req refreshRequest
	if err := httpx.DecodeJSON(r, &req); err != nil || req.RefreshToken == "" {
		httpx.WriteError(w, http.StatusBadRequest, "AUTH_INVALID_REQUEST", "refresh_token is required")
		return
	}
	pair, err := h.svc.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		if errors.Is(err, ErrInvalidRefresh) || errors.Is(err, ErrOrgNotActive) {
			// A rejected refresh token is replay or theft evidence; never
			// log the token itself, only the rejection. A non-active org
			// uses the same client response. ORG_NOT_ACTIVE is the audit
			// reason only.
			reason := "AUTH_INVALID_REFRESH"
			if errors.Is(err, ErrOrgNotActive) {
				reason = "ORG_NOT_ACTIVE"
			}
			h.svc.RecordAudit(r.Context(), auditlog.Event{
				Action:   "auth.refresh",
				Outcome:  auditlog.OutcomeFailure,
				Reason:   reason,
				Metadata: map[string]any{},
			})
			httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Invalid refresh token")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Refresh failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token":  pair.AccessToken,
		"token_type":    "Bearer",
		"expires_in":    pair.ExpiresIn,
		"refresh_token": pair.RefreshToken,
		"member":        pair.Member,
	})
}

// Logout handles POST /v1/auth/logout.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var req logoutRequest
	_ = httpx.DecodeJSON(r, &req) // body optional
	if err := h.svc.Logout(r.Context(), req.RefreshToken); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Logout failed")
		return
	}
	if req.RefreshToken != "" {
		// Only a logout that actually revoked something is an event; an
		// access-only logout changed no server state.
		if c, ok := ClaimsFrom(r.Context()); ok {
			orgID, userID := c.OrgID, c.UserID
			h.svc.RecordAudit(r.Context(), auditlog.Event{
				OrgID:       &orgID,
				ActorUserID: &userID,
				Action:      "auth.logout",
			})
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
