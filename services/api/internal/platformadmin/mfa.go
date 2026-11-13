package platformadmin

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// FR-50: a platform admin turns TOTP on or off for their own account.
// Enroll stores a pending secret; confirm with a valid code turns it on;
// disable needs a current code.

// WithKMS sets the provider that seals TOTP secrets.
func (h *Handler) WithKMS(p kms.Provider) *Handler {
	h.svc.kms = p
	return h
}

func (h *Handler) MFAStatus(w http.ResponseWriter, r *http.Request) {
	c, ok := h.principal(w, r)
	if !ok {
		return
	}
	st, err := auth.LoadTOTP(r.Context(), h.svc.pool, c.UserID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not read MFA state")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"enabled": st.Enabled, "pending": st.HasSecret && !st.Enabled})
}

func (h *Handler) MFAEnroll(w http.ResponseWriter, r *http.Request) {
	c, ok := h.principal(w, r)
	if !ok {
		return
	}
	if h.svc.kms == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "MFA_UNAVAILABLE", "MFA is not configured")
		return
	}
	ctx := r.Context()
	st, err := auth.LoadTOTP(ctx, h.svc.pool, c.UserID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not read MFA state")
		return
	}
	if st.Enabled {
		httpx.WriteError(w, http.StatusConflict, "MFA_ALREADY_ENABLED", "Turn MFA off before enrolling again")
		return
	}
	secret, err := auth.NewTOTPSecret()
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not create a secret")
		return
	}
	env, err := auth.SealTOTP(h.svc.kms, c.UserID, secret)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not seal the secret")
		return
	}
	if _, err := h.svc.pool.Exec(ctx, `UPDATE users SET totp_ciphertext=$2, totp_dek=$3, totp_key_id=$4, totp_key_version=$5,
		totp_enabled_at=NULL, totp_last_step=NULL WHERE id=$1`, c.UserID, env.Ciphertext, env.DEKWrapped, env.KeyID, env.KeyVersion); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not save the secret")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"secret":      auth.TOTPSecretString(secret),
		"otpauth_uri": auth.TOTPURI("Syntropy Console", c.Email, secret),
	})
}

func (h *Handler) mfaCode(w http.ResponseWriter, r *http.Request, wantEnabled bool) (auth.TOTPState, bool) {
	c, ok := h.principal(w, r)
	if !ok {
		return auth.TOTPState{}, false
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil || body.Code == "" {
		httpx.WriteError(w, http.StatusBadRequest, "MFA_INVALID_REQUEST", "code is required")
		return auth.TOTPState{}, false
	}
	st, err := auth.LoadTOTP(r.Context(), h.svc.pool, c.UserID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not read MFA state")
		return st, false
	}
	if !st.HasSecret || st.Enabled != wantEnabled {
		httpx.WriteError(w, http.StatusConflict, "MFA_WRONG_STATE", "MFA is not in the state this action needs")
		return st, false
	}
	if err := auth.CheckTOTP(r.Context(), h.svc.pool, h.svc.kms, c.UserID, st, body.Code, time.Now()); err != nil {
		if errors.Is(err, auth.ErrMFAInvalid) {
			httpx.WriteError(w, http.StatusUnauthorized, "MFA_INVALID", "Authenticator code is wrong")
		} else {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not check the code")
		}
		return st, false
	}
	return st, true
}

func (h *Handler) MFAConfirm(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.mfaCode(w, r, false); !ok {
		return
	}
	c, _ := h.principal(w, r)
	if _, err := h.svc.pool.Exec(r.Context(), `UPDATE users SET totp_enabled_at = now() WHERE id = $1`, c.UserID); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not turn MFA on")
		return
	}
	_, _ = h.svc.pool.Exec(r.Context(), `SELECT syntropy_platform_audit(NULL, $1, 'platform.mfa_enabled', 'user', $1, '{}'::jsonb)`, c.UserID)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"enabled": true})
}

func (h *Handler) MFADisable(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.mfaCode(w, r, true); !ok {
		return
	}
	c, _ := h.principal(w, r)
	if _, err := h.svc.pool.Exec(r.Context(), `UPDATE users SET totp_ciphertext=NULL, totp_dek=NULL, totp_key_id=NULL,
		totp_key_version=NULL, totp_enabled_at=NULL, totp_last_step=NULL WHERE id=$1`, c.UserID); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not turn MFA off")
		return
	}
	_, _ = h.svc.pool.Exec(r.Context(), `SELECT syntropy_platform_audit(NULL, $1, 'platform.mfa_disabled', 'user', $1, '{}'::jsonb)`, c.UserID)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"enabled": false})
}

// ResetAdminMFA handles POST /v1/platform/admins/{userId}/mfa/reset.
// Superadmin only (route group). A superadmin cannot reset their own MFA
// (Q13); they turn it off themselves with an authenticator code.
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
