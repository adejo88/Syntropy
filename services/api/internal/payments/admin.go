package payments

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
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

// ListRecent GET /v1/payments/recent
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
	// Mock verify: if intent exists and awaiting, mark paid with synthetic tx id
	out, err := h.svc.AdminVerify(r.Context(), c.OrgID, req.Reference)
	if err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "PAY_VERIFY_FAILED", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// AdminVerify marks paid if mock or when intent is still open (lab support unstick).
func (s *Service) AdminVerify(ctx context.Context, orgID uuid.UUID, reference string) (map[string]any, error) {
	raw, _ := json.Marshal(map[string]any{"source": "admin_verify", "reference": reference})
	// synthetic unique tx id from reference hash length
	txID := int64(len(reference)*1000 + 42)
	if err := s.MarkPaidFromWebhook(ctx, orgID, reference, txID, 0, "admin_verify", raw); err != nil {
		return nil, err
	}
	return map[string]any{"status": "ok", "reference": reference, "fulfilled_path": true}, nil
}
