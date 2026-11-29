package platformadmin

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// FR-54/55: user lock, unlock, reset link, session revoke. Superadmin only.

const resetTTL = 24 * time.Hour

func (h *Handler) userTarget(w http.ResponseWriter, r *http.Request) (actor, target uuid.UUID, ok bool) {
	c, ok := h.principal(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, err := uuid.Parse(chi.URLParam(r, "userId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid user id")
		return uuid.Nil, uuid.Nil, false
	}
	return c.UserID, id, true
}

func writeUserOutcome(w http.ResponseWriter, outcome string) bool {
	switch outcome {
	case "ok":
		return true
	case "invalid":
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "A reason of 3 to 500 characters is required")
	case "not_found":
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "User not found")
	case "self":
		httpx.WriteError(w, http.StatusConflict, "CANNOT_LOCK_SELF", "You cannot lock your own account")
	case "last_superadmin":
		httpx.WriteError(w, http.StatusConflict, "LAST_SUPERADMIN", "The last superadmin cannot be locked")
	case "not_active":
		httpx.WriteError(w, http.StatusConflict, "USER_NOT_ACTIVE", "The user is not active")
	case "platform_admin":
		httpx.WriteError(w, http.StatusConflict, "PLATFORM_ADMIN_TARGET", "Reset links cannot be issued for platform administrators")
	case "not_locked":
		httpx.WriteError(w, http.StatusConflict, "USER_NOT_LOCKED", "The user is not locked by the platform")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unexpected outcome")
	}
	return false
}

func (h *Handler) lockOrUnlock(w http.ResponseWriter, r *http.Request, fn string) (uuid.UUID, bool) {
	actor, target, ok := h.userTarget(w, r)
	if !ok {
		return uuid.Nil, false
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid json")
		return uuid.Nil, false
	}
	var outcome string
	if err := h.svc.pool.QueryRow(r.Context(), `SELECT `+fn+`($1, $2, $3)`, actor, target, body.Reason).Scan(&outcome); err != nil {
		writeOrgErr(w, mapDBErr(err))
		return uuid.Nil, false
	}
	if !writeUserOutcome(w, outcome) {
		return uuid.Nil, false
	}
	return target, true
}

func (h *Handler) endStaffSessions(w http.ResponseWriter, r *http.Request, userID uuid.UUID) bool {
	if h.sessions == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "AUTH_PROVIDER_UNAVAILABLE", "authentication provider unavailable")
		return false
	}
	if err := h.sessions.RevokeUser(r.Context(), userID); err != nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "AUTH_PROVIDER_UNAVAILABLE", "authentication provider unavailable")
		return false
	}
	return true
}

// LockUser handles POST /v1/platform/users/{userId}/lock.
func (h *Handler) LockUser(w http.ResponseWriter, r *http.Request) {
	target, ok := h.lockOrUnlock(w, r, "syntropy_platform_lock_user")
	if !ok {
		return
	}
	if !h.endStaffSessions(w, r, target) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// UnlockUser handles POST /v1/platform/users/{userId}/unlock.
func (h *Handler) UnlockUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.lockOrUnlock(w, r, "syntropy_platform_unlock_user"); !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// RevokeSessions handles POST /v1/platform/users/{userId}/sessions/revoke.
func (h *Handler) RevokeSessions(w http.ResponseWriter, r *http.Request) {
	actor, target, ok := h.userTarget(w, r)
	if !ok {
		return
	}
	var n int
	if err := h.svc.pool.QueryRow(r.Context(), `SELECT syntropy_platform_revoke_sessions($1, $2)`, actor, target).Scan(&n); err != nil {
		writeOrgErr(w, mapDBErr(err))
		return
	}
	if n < 0 {
		writeUserOutcome(w, "not_found")
		return
	}
	if !h.endStaffSessions(w, r, target) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"sessions_revoked": n})
}

// PasswordReset handles POST /v1/platform/users/{userId}/password-reset. The
// admin never sees or sets the password. With email off the link is returned
// once; with email on it is queued and not returned.
func (h *Handler) PasswordReset(w http.ResponseWriter, r *http.Request) {
	actor, target, ok := h.userTarget(w, r)
	if !ok {
		return
	}
	life := h.svc.life
	if life == nil || life.AppBase == "" {
		httpx.WriteError(w, http.StatusServiceUnavailable, "RESET_UNAVAILABLE", "Reset links are not configured")
		return
	}
	raw, hash, err := newSetupToken()
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not create a link")
		return
	}
	expires := time.Now().Add(resetTTL).UTC()
	link := h.svc.setPasswordURL(raw)
	var subject, body *string
	if life.EmailEnabled {
		s, b := resetEmail(link, expires)
		subject, body = &s, &b
	}
	var outcome string
	var emailID *uuid.UUID
	if err := h.svc.pool.QueryRow(r.Context(), `SELECT outcome, email_id FROM syntropy_platform_issue_reset($1, $2, $3, $4, $5, $6)`,
		actor, target, hash, expires, subject, body).Scan(&outcome, &emailID); err != nil {
		writeOrgErr(w, mapDBErr(err))
		return
	}
	if !writeUserOutcome(w, outcome) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	out := map[string]any{"expires_at": expires, "delivery": "email", "email_id": emailID}
	if !life.EmailEnabled {
		out["delivery"] = "console_link"
		out["reset_url"] = link
		delete(out, "email_id")
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// auditSearch records FR-53 platform.user_search with a hash of the query.
func (h *Handler) auditSearch(r *http.Request, q string, results int) {
	c, ok := middleware.Principal(r.Context())
	if !ok || q == "" {
		return
	}
	sum := sha256.Sum256([]byte(strings.ToLower(q)))
	meta, _ := json.Marshal(map[string]any{"query_sha256": hex.EncodeToString(sum[:]), "results": results})
	_, _ = h.svc.pool.Exec(r.Context(), `SELECT syntropy_platform_audit(NULL, $1, 'platform.user_search', 'user', NULL, $2::jsonb)`, c.UserID, string(meta))
}
