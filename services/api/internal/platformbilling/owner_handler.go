package platformbilling

import (
	"errors"
	"io"
	"net/http"

	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Handler serves owner billing routes and the platform Paystack webhook.
type OwnerHandler struct {
	svc *OwnerService
}

func NewOwnerHandler(svc *OwnerService) *OwnerHandler {
	return &OwnerHandler{svc: svc}
}

// Get handles GET /v1/orgs/me/billing.
func (h *OwnerHandler) Get(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	view, err := h.svc.Get(r.Context(), c.OrgID, c.Role, c.Plat)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not load billing")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, view)
}

// Checkout handles POST /v1/orgs/me/billing/checkout.
func (h *OwnerHandler) Checkout(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		PlanCode string `json:"plan_code"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "BILLING_INVALID_REQUEST", "Invalid JSON body")
		return
	}
	out, err := h.svc.Checkout(r.Context(), c.OrgID, c.Role, c.Plat, c.Email, req.PlanCode)
	if err != nil {
		writeBillingErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

// Cancel handles POST /v1/orgs/me/billing/cancel.
func (h *OwnerHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	if err := h.svc.Cancel(r.Context(), c.OrgID, c.Role, c.Plat); err != nil {
		writeBillingErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"cancel_at_period_end": true})
}

// Webhook handles POST /v1/webhooks/platform/paystack.
func (h *OwnerHandler) Webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "BILLING_INVALID_REQUEST", "Could not read the event")
		return
	}
	if err := h.svc.Webhook(r.Context(), body, r.Header.Get("x-paystack-signature")); err != nil {
		switch {
		case errors.Is(err, errSignature):
			httpx.WriteError(w, http.StatusUnauthorized, "WEBHOOK_SIGNATURE", "Invalid signature")
		case errors.Is(err, errInvalidEvent):
			httpx.WriteError(w, http.StatusBadRequest, "BILLING_INVALID_REQUEST", "Invalid event")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not record the event")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func writeBillingErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "BILLING_FORBIDDEN", "Only the organization owner can change the Syntropy plan.")
	case errors.Is(err, ErrBillingClosed):
		httpx.WriteError(w, http.StatusConflict, "BILLING_CLOSED", "Card checkout is not open on this server.")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "PLAN_NOT_FOUND", "That plan is not available.")
	case errors.Is(err, ErrSamePlan):
		httpx.WriteError(w, http.StatusConflict, "PLAN_CURRENT", "This company is already on that plan.")
	case errors.Is(err, ErrNotCancelable):
		httpx.WriteError(w, http.StatusConflict, "BILLING_NOT_CANCELABLE", "This subscription is not a Paystack renewal that the owner can cancel.")
	case errors.Is(err, ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "BILLING_INVALID_REQUEST", "Choose a plan. The owner account needs an email address.")
	case errors.Is(err, ErrCheckout):
		httpx.WriteError(w, http.StatusBadGateway, "BILLING_CHECKOUT_FAILED", "Paystack did not start checkout. Try again.")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not update billing")
	}
}
