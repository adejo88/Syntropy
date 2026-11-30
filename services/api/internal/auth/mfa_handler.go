package auth

import (
	"errors"
	"net/http"
	"time"

	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// MFAStatus handles GET /v1/me/mfa.
func (h *Handler) MFAStatus(w http.ResponseWriter, r *http.Request) {
	c, ok := ClaimsFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	st, err := LoadTOTP(r.Context(), h.svc.pool, c.UserID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not read MFA state")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"enabled": st.Enabled, "pending": st.HasSecret && !st.Enabled})
}

// MFAEnroll handles POST /v1/me/mfa/enroll.
func (h *Handler) MFAEnroll(w http.ResponseWriter, r *http.Request) {
	c, ok := ClaimsFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	if h.svc.mfa == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "MFA_UNAVAILABLE", "MFA is not configured on this server.")
		return
	}
	ctx := r.Context()
	st, err := LoadTOTP(ctx, h.svc.pool, c.UserID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not read MFA state")
		return
	}
	if st.Enabled {
		httpx.WriteError(w, http.StatusConflict, "MFA_ALREADY_ENABLED", "Turn MFA off before enrolling again.")
		return
	}
	secret, err := NewTOTPSecret()
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not create a secret")
		return
	}
	env, err := SealTOTP(h.svc.mfa, c.UserID, secret)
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
		"secret":      TOTPSecretString(secret),
		"otpauth_uri": TOTPURI("Syntropy", c.Email, secret),
	})
}

func (h *Handler) mfaCode(w http.ResponseWriter, r *http.Request, wantEnabled bool) bool {
	c, ok := ClaimsFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return false
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil || body.Code == "" {
		httpx.WriteError(w, http.StatusBadRequest, "MFA_INVALID_REQUEST", "An authenticator code is required.")
		return false
	}
	st, err := LoadTOTP(r.Context(), h.svc.pool, c.UserID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not read MFA state")
		return false
	}
	if !st.HasSecret || st.Enabled != wantEnabled {
		httpx.WriteError(w, http.StatusConflict, "MFA_WRONG_STATE", "MFA is not in the state this action needs.")
		return false
	}
	if err := CheckTOTP(r.Context(), h.svc.pool, h.svc.mfa, c.UserID, st, body.Code, time.Now()); err != nil {
		if errors.Is(err, ErrMFAInvalid) {
			httpx.WriteError(w, http.StatusUnauthorized, "MFA_INVALID", "The authenticator code is wrong.")
		} else {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not check the code")
		}
		return false
	}
	return true
}

// MFAConfirm handles POST /v1/me/mfa/confirm.
func (h *Handler) MFAConfirm(w http.ResponseWriter, r *http.Request) {
	if !h.mfaCode(w, r, false) {
		return
	}
	c, _ := ClaimsFrom(r.Context())
	if _, err := h.svc.pool.Exec(r.Context(), `UPDATE users SET totp_enabled_at = now() WHERE id = $1`, c.UserID); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not turn MFA on")
		return
	}
	h.svc.RecordAudit(r.Context(), auditlog.Event{OrgID: &c.OrgID, ActorUserID: &c.UserID, Action: "auth.mfa_enabled", EntityType: "user", EntityID: &c.UserID})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"enabled": true})
}

// MFADisable handles POST /v1/me/mfa/disable.
func (h *Handler) MFADisable(w http.ResponseWriter, r *http.Request) {
	if !h.mfaCode(w, r, true) {
		return
	}
	c, _ := ClaimsFrom(r.Context())
	if _, err := h.svc.pool.Exec(r.Context(), `UPDATE users SET totp_ciphertext=NULL, totp_dek=NULL, totp_key_id=NULL,
		totp_key_version=NULL, totp_enabled_at=NULL, totp_last_step=NULL WHERE id=$1`, c.UserID); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not turn MFA off")
		return
	}
	h.svc.RecordAudit(r.Context(), auditlog.Event{OrgID: &c.OrgID, ActorUserID: &c.UserID, Action: "auth.mfa_disabled", EntityType: "user", EntityID: &c.UserID})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"enabled": false})
}
