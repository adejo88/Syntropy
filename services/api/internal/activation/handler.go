package activation

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/onboard"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
)

// Public redemption budgets per client IP. Codes are 100-bit secrets under an
// HMAC pepper, so these defend against log noise and keyed probing of the
// note/expiry oracle, not brute force.
var (
	validateRL = ratelimit.New(10, time.Hour)
	redeemRL   = ratelimit.New(6, time.Hour)
)

// Handler serves activation routes.
type Handler struct {
	svc *Service
}

// NewHandler constructs the activation Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Validate handles POST /v1/activation/validate (public): confirms a code is
// live and returns its note/expiry so the customer knows they typed it right
// before filling the rest of the form. Consumes nothing.
func (h *Handler) Validate(w http.ResponseWriter, r *http.Request) {
	if !validateRL.Allow("ip:" + httpx.ClientIP(r)) {
		httpx.WriteError(w, http.StatusTooManyRequests, "ACTIVATION_THROTTLED", "Too many attempts. Try again later.")
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ACTIVATION_INVALID_REQUEST", "invalid json")
		return
	}
	info, err := h.svc.Validate(r.Context(), req.Code)
	if err != nil {
		writePublicErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, info)
}

// Redeem handles POST /v1/activation/redeem (public): consumes the code and
// creates the tenant. Response mirrors POST /onboarding/organizations so the
// web flow can hand the result straight to /onboarding/provisioning.
func (h *Handler) Redeem(w http.ResponseWriter, r *http.Request) {
	if !redeemRL.Allow("ip:" + httpx.ClientIP(r)) {
		httpx.WriteError(w, http.StatusTooManyRequests, "ACTIVATION_THROTTLED", "Too many attempts. Try again later.")
		return
	}
	var req struct {
		Code string `json:"code"`
		onboard.CreateRequest
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ACTIVATION_INVALID_REQUEST", "invalid json")
		return
	}
	out, err := h.svc.Redeem(r.Context(), req.Code, req.CreateRequest)
	if err != nil {
		writePublicErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

// Mint handles POST /v1/activation/codes (platform admin). The minted codes
// are in this one response only.
func (h *Handler) Mint(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req MintRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ACTIVATION_INVALID_REQUEST", "invalid json")
		return
	}
	codes, err := h.svc.Mint(r.Context(), c.UserID, c.OrgID, req)
	if err != nil {
		writeAdminErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"codes": codes})
}

// List handles GET /v1/activation/codes (platform admin).
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	codes, err := h.svc.List(r.Context())
	if err != nil {
		writeAdminErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"codes": codes})
}

// Void handles POST /v1/activation/codes/{codeId}/void (platform admin).
func (h *Handler) Void(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "codeId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ACTIVATION_INVALID_REQUEST", "invalid code id")
		return
	}
	if err := h.svc.Void(r.Context(), c.UserID, c.OrgID, id); err != nil {
		writeAdminErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func writePublicErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidCode):
		httpx.WriteError(w, http.StatusBadRequest, "ACTIVATION_INVALID", "That activation code is not valid, or it has already been used.")
	case errors.Is(err, onboard.ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "ONBOARD_CONFLICT", "Email or organization already exists")
	case errors.Is(err, onboard.ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "ONBOARD_INVALID_REQUEST", err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Activation failed")
	}
}

func writeAdminErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidArg):
		httpx.WriteError(w, http.StatusBadRequest, "ACTIVATION_INVALID_REQUEST", "count (1-50), expires_in_days (1-365) or note (max 200 chars) out of range")
	case errors.Is(err, ErrInvalidCode):
		httpx.WriteError(w, http.StatusConflict, "ACTIVATION_NOT_VOIDABLE", "Only unused codes can be voided")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "ACTIVATION_NOT_FOUND", "Not found")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Activation admin failed")
	}
}
