package platformadmin

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// GetRevenueAnalytics handles GET /v1/platform/analytics/revenue.
func (h *Handler) GetRevenueAnalytics(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	analytics, err := h.svc.GetRevenueAnalytics(r.Context())
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, analytics)
}

// ListPlans handles GET /v1/platform/plans.
func (h *Handler) ListPlans(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	plans, err := h.svc.ListPlans(r.Context())
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"plans": plans})
}

// CreatePlan handles POST /v1/platform/plans.
func (h *Handler) CreatePlan(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	var input CreatePlanInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid json")
		return
	}
	plan, err := h.svc.CreatePlan(r.Context(), actor.UserID, input)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, plan)
}

// UpdatePlan handles PATCH /v1/platform/plans/{planId}.
func (h *Handler) UpdatePlan(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	planID, err := uuid.Parse(chi.URLParam(r, "planId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid plan id")
		return
	}
	var input UpdatePlanInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid json")
		return
	}
	plan, err := h.svc.UpdatePlan(r.Context(), actor.UserID, planID, input)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, plan)
}

// DeletePlan handles DELETE /v1/platform/plans/{planId}.
func (h *Handler) DeletePlan(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	planID, err := uuid.Parse(chi.URLParam(r, "planId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid plan id")
		return
	}
	if err := h.svc.DeletePlan(r.Context(), actor.UserID, planID); err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GetOrgSubscription handles GET /v1/platform/orgs/{orgId}/subscription.
func (h *Handler) GetOrgSubscription(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	orgID, ok := pathOrg(w, r)
	if !ok {
		return
	}
	sub, err := h.svc.GetSubscription(r.Context(), orgID)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sub)
}

// GetSubscription handles GET /v1/platform/orgs/{orgId}/subscription.
// The definer returns status and amount and omits Paystack identifiers.
func (h *Handler) GetSubscription(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	orgID, ok := pathOrg(w, r)
	if !ok {
		return
	}
	sub, err := h.svc.Subscription(r.Context(), orgID)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sub)
}
