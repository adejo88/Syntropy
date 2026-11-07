package platformbilling

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/paystack"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Handler is the platform Paystack webhook and the owner billing routes.
// It does not load tenant Paystack credentials.
type Handler struct {
	svc *Service
}

// NewHandler constructs the platform billing HTTP handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// MountPublic registers the webhook. Call it only when platform billing is on,
// and not behind member authentication.
func MountPublic(r chi.Router, h *Handler) {
	if h == nil {
		return
	}
	r.Post("/webhooks/platform/paystack", h.Paystack)
}

// MountMember registers the JWT-org billing routes. Not platform-admin routes.
func MountMember(r chi.Router, h *Handler) {
	if h == nil {
		return
	}
	r.Get("/platform/billing", h.Get)
	r.Post("/platform/billing/checkout", h.Checkout)
}

// Paystack is POST /v1/webhooks/platform/paystack.
func (h *Handler) Paystack(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "WEBHOOK_INVALID", "body read failed")
		return
	}
	sig := r.Header.Get("x-paystack-signature")
	if !paystack.VerifyHMAC(h.svc.secret, body, sig) {
		httpx.WriteError(w, http.StatusUnauthorized, "WEBHOOK_HMAC_INVALID", "invalid signature")
		return
	}
	if _, err := h.svc.ApplyWebhook(r.Context(), body); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "WEBHOOK_FAILED", "could not record event")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Get is GET /v1/platform/billing for the JWT org.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	if c.Role != auth.RoleOwner && c.Role != auth.RoleAdmin {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		return
	}
	view, err := h.svc.Get(r.Context(), c.OrgID)
	if err != nil {
		if WriteHTTP(w, err) {
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "billing lookup failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, view)
}

// Checkout is POST /v1/platform/billing/checkout. A body org_id is ignored.
func (h *Handler) Checkout(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	if c.Role != auth.RoleOwner {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Owner role required")
		return
	}
	var discard struct {
		OrgID string `json:"org_id"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&discard)
	}
	_ = discard.OrgID
	url, err := h.svc.Checkout(r.Context(), c.OrgID, c.UserID)
	if err != nil {
		if errors.Is(err, ErrOrgInactive) {
			httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Organization cannot check out")
			return
		}
		if errors.Is(err, ErrCheckoutStatus) {
			httpx.WriteError(w, http.StatusConflict, "SUBSCRIPTION_BLOCKED", "Subscription cannot check out")
			return
		}
		if WriteHTTP(w, err) {
			return
		}
		httpx.WriteError(w, http.StatusBadGateway, "PAY_CHECKOUT_FAILED", "Could not start checkout")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"authorization_url": url})
}
