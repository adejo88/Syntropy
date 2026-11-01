package payments

import (
	"net/http"

	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// AdminHandler serves admin payment verify.
type AdminHandler struct {
	svc *Service
}

// NewAdminHandler constructs AdminHandler.
func NewAdminHandler(svc *Service) *AdminHandler { return &AdminHandler{svc: svc} }

// ListRecent GET /v1/payments/recent.
// Cashier and viewer may read recent payments. Finance journals do not.
func (h *AdminHandler) ListRecent(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	items, err := h.svc.ListRecentPayments(r.Context(), c.OrgID, 20)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list payments failed")
		return
	}
	if items == nil {
		items = []RecentPayment{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// VerifyPaystack POST /v1/payments/verify
func (h *AdminHandler) VerifyPaystack(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	if !auth.CanWriteOrg(c.Role) {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		return
	}
	var req struct {
		Reference string `json:"reference"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Reference == "" {
		httpx.WriteError(w, http.StatusBadRequest, "PAY_INVALID_REQUEST", "reference required")
		return
	}
	out, err := h.svc.AdminVerify(r.Context(), c.OrgID, req.Reference)
	if err != nil {
		auditlog.RecordStandalone(r.Context(), h.svc.pool, auditlog.Event{
			OrgID:       &c.OrgID,
			ActorUserID: &c.UserID,
			Action:      "payment.manual_verify",
			EntityType:  "payment",
			Outcome:     auditlog.OutcomeFailure,
			Reason:      "PAY_VERIFY_FAILED",
			Metadata:    map[string]any{"reference": req.Reference},
		})
		httpx.WriteError(w, http.StatusUnprocessableEntity, "PAY_VERIFY_FAILED", err.Error())
		return
	}
	auditlog.RecordStandalone(r.Context(), h.svc.pool, auditlog.Event{
		OrgID:       &c.OrgID,
		ActorUserID: &c.UserID,
		Action:      "payment.manual_verify",
		EntityType:  "payment",
		Metadata: map[string]any{
			"reference": req.Reference,
			"result":    out["status"],
			"intent_id": out["intent_id"],
		},
	})
	httpx.WriteJSON(w, http.StatusOK, out)
}
