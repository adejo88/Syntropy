package auth

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// GetMe handles GET /v1/me.
func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	c, ok := ClaimsFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	p, err := h.svc.GetProfile(r.Context(), c.UserID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not load your account")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

// PatchMe handles PATCH /v1/me.
func (h *Handler) PatchMe(w http.ResponseWriter, r *http.Request) {
	c, ok := ClaimsFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		DisplayName     *string `json:"display_name"`
		Email           string  `json:"email"`
		CurrentPassword string  `json:"current_password"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AUTH_INVALID_REQUEST", "Invalid JSON body")
		return
	}
	p, err := h.svc.UpdateProfile(r.Context(), c.UserID, req.DisplayName, req.Email, req.CurrentPassword)
	if err != nil {
		writeAccountErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

// ChangePassword handles POST /v1/me/password.
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	c, ok := ClaimsFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AUTH_INVALID_REQUEST", "Invalid JSON body")
		return
	}
	if err := h.svc.ChangePassword(r.Context(), c.UserID, req.CurrentPassword, req.NewPassword, currentRefreshHash(r)); err != nil {
		writeAccountErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ListSessions handles GET /v1/me/sessions.
func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) {
	c, ok := ClaimsFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	items, err := h.svc.ListSessions(r.Context(), c.UserID, currentRefreshHash(r))
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not list sessions")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// RevokeSession handles DELETE /v1/me/sessions/{sessionId}.
func (h *Handler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	c, ok := ClaimsFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "sessionId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AUTH_INVALID_REQUEST", "invalid session id")
		return
	}
	if err := h.svc.RevokeSession(r.Context(), c.UserID, id); err != nil {
		writeAccountErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// RevokeOtherSessions handles POST /v1/me/sessions/revoke-others.
func (h *Handler) RevokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	c, ok := ClaimsFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	n, err := h.svc.RevokeOtherSessions(r.Context(), c.UserID, currentRefreshHash(r))
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not revoke sessions")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"revoked": n})
}

func currentRefreshHash(r *http.Request) []byte {
	if c, err := r.Cookie(RefreshCookieName); err == nil {
		if raw := strings.TrimSpace(c.Value); raw != "" {
			return HashRefreshToken(raw)
		}
	}
	return nil
}

func writeAccountErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrWrongPassword):
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_WRONG_PASSWORD", "The current password is wrong.")
	case errors.Is(err, ErrWeakPassword):
		httpx.WriteError(w, http.StatusBadRequest, "AUTH_WEAK_PASSWORD", "The new password must be at least 10 characters.")
	case errors.Is(err, ErrEmailTaken):
		httpx.WriteError(w, http.StatusConflict, "AUTH_EMAIL_TAKEN", "That email is already registered.")
	case errors.Is(err, ErrUserDisabled):
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "This account is disabled.")
	case errors.Is(err, errNotFound):
		httpx.WriteError(w, http.StatusNotFound, "SESSION_NOT_FOUND", "Session not found")
	case errors.Is(err, errInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "AUTH_INVALID_REQUEST", err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not update your account")
	}
}
