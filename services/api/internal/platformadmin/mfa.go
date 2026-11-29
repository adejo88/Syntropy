package platformadmin

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// WithKMS keeps the handler constructor used by the process. Staff MFA is
// Authula's TOTP plugin, so this provider is not used to seal a local secret.
func (h *Handler) WithKMS(p kms.Provider) *Handler {
	if h != nil && h.svc != nil {
		h.svc.kms = p
	}
	return h
}

func (h *Handler) MFAStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"enabled": false, "pending": false})
}

func refuseLocalMFA(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusGone, "MFA_AUTHENTICATOR", "Staff MFA is managed by the authenticator")
}

func (h *Handler) MFAEnroll(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	refuseLocalMFA(w)
}

func (h *Handler) MFAConfirm(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	refuseLocalMFA(w)
}

func (h *Handler) MFADisable(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	refuseLocalMFA(w)
}

// ResetAdminMFA handles POST /v1/platform/admins/{userId}/mfa/reset.
// Local enrollment is gone, so a platform admin is reported as not enrolled.
func (h *Handler) ResetAdminMFA(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "userId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid user id")
		return
	}
	var outcome string
	if err := h.svc.pool.QueryRow(r.Context(), `SELECT syntropy_platform_reset_admin_mfa($1, $2)`, actor.UserID, id).Scan(&outcome); err != nil {
		writeOrgErr(w, mapDBErr(err))
		return
	}
	switch outcome {
	case "ok":
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
	case "self":
		httpx.WriteError(w, http.StatusConflict, "CANNOT_RESET_OWN_MFA", "You cannot reset your own MFA. Turn it off from Security with an authenticator code.")
	case "not_found":
		httpx.WriteError(w, http.StatusNotFound, "USER_NOT_FOUND", "User not found")
	case "not_admin":
		httpx.WriteError(w, http.StatusNotFound, "PLATFORM_ADMIN_NOT_FOUND", "User is not a platform administrator")
	case "not_enrolled":
		httpx.WriteError(w, http.StatusConflict, "MFA_NOT_ENROLLED", "This administrator does not have MFA enrolled")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unexpected outcome")
	}
}
