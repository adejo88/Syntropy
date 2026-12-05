package support

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	items, err := h.svc.ListCases(r.Context(), c.OrgID, c.Role, r.URL.Query().Get("status"))
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req Case
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_INPUT", "Invalid support case")
		return
	}
	item, err := h.svc.CreateCase(r.Context(), c.OrgID, c.UserID, c.Role, req)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) Timeline(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	caseID, err := uuid.Parse(chi.URLParam(r, "caseId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_INPUT", "Invalid case id")
		return
	}
	timeline, err := h.svc.Timeline(r.Context(), c.OrgID, caseID, c.Role)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, timeline)
}

func (h *Handler) Event(w http.ResponseWriter, r *http.Request) {
	c, caseID, ok := h.casePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		EventType  string `json:"event_type"`
		Reason     string `json:"reason"`
		Resolution string `json:"resolution"`
		Status     string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_INPUT", "Invalid case event")
		return
	}
	if err := h.svc.AddEvent(r.Context(), c.OrgID, caseID, c.UserID, c.Role, req.EventType, req.Reason, req.Resolution, req.Status); err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "recorded"})
}

func (h *Handler) Credit(w http.ResponseWriter, r *http.Request) {
	c, caseID, ok := h.casePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		EntitlementID  uuid.UUID `json:"entitlement_id"`
		Kind           string    `json:"kind"`
		Amount         int64     `json:"amount"`
		Reason         string    `json:"reason"`
		IdempotencyKey string    `json:"idempotency_key"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_INPUT", "Invalid credit request")
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		key = req.IdempotencyKey
	}
	result, err := h.svc.Credit(r.Context(), c.OrgID, caseID, req.EntitlementID, c.UserID, c.Role, req.Kind, req.Amount, req.Reason, key)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) RetryProvision(w http.ResponseWriter, r *http.Request) {
	c, caseID, ok := h.casePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		EntitlementID  uuid.UUID `json:"entitlement_id"`
		IdempotencyKey string    `json:"idempotency_key"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_INPUT", "Invalid retry request")
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		key = req.IdempotencyKey
	}
	result, err := h.svc.RetryProvision(r.Context(), c.OrgID, caseID, req.EntitlementID, c.UserID, c.Role, key)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) Disconnect(w http.ResponseWriter, r *http.Request) {
	c, caseID, ok := h.casePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		EntitlementID  uuid.UUID `json:"entitlement_id"`
		AcctUniqueID   string    `json:"acct_unique_id"`
		Reason         string    `json:"reason"`
		IdempotencyKey string    `json:"idempotency_key"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_INPUT", "Invalid disconnect request")
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		key = req.IdempotencyKey
	}
	result, err := h.svc.Disconnect(r.Context(), c.OrgID, caseID, req.EntitlementID, c.UserID, c.Role, req.AcctUniqueID, req.Reason, key)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) ReleaseReservation(w http.ResponseWriter, r *http.Request) {
	c, caseID, ok := h.casePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		ReservationID  uuid.UUID `json:"reservation_id"`
		Reason         string    `json:"reason"`
		IdempotencyKey string    `json:"idempotency_key"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_INPUT", "Invalid reservation release")
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		key = req.IdempotencyKey
	}
	result, err := h.svc.ReleaseReservation(r.Context(), c.OrgID, caseID, req.ReservationID, c.UserID, c.Role, req.Reason, key)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) TransferDevice(w http.ResponseWriter, r *http.Request) {
	c, caseID, ok := h.casePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		EntitlementID  uuid.UUID `json:"entitlement_id"`
		NewMAC         string    `json:"new_mac"`
		Reason         string    `json:"reason"`
		IdempotencyKey string    `json:"idempotency_key"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_INPUT", "Invalid device transfer")
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		key = req.IdempotencyKey
	}
	result, err := h.svc.TransferDevice(r.Context(), c.OrgID, caseID, req.EntitlementID, c.UserID, c.Role, req.NewMAC, req.Reason, key)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) ReplaceVoucher(w http.ResponseWriter, r *http.Request) {
	c, caseID, ok := h.casePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		VoucherID      uuid.UUID `json:"voucher_id"`
		Reason         string    `json:"reason"`
		IdempotencyKey string    `json:"idempotency_key"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_INPUT", "Invalid voucher replacement")
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		key = req.IdempotencyKey
	}
	result, err := h.svc.ReplaceVoucher(r.Context(), c.OrgID, caseID, req.VoucherID, c.UserID, c.Role, req.Reason, key)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) RequestRefund(w http.ResponseWriter, r *http.Request) {
	c, caseID, ok := h.casePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		PaymentIntentID uuid.UUID `json:"payment_intent_id"`
		AmountKobo      int64     `json:"amount_kobo"`
		Reason          string    `json:"reason"`
		IdempotencyKey  string    `json:"idempotency_key"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_INPUT", "Invalid refund request")
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		key = req.IdempotencyKey
	}
	result, err := h.svc.RequestRefund(r.Context(), c.OrgID, caseID, c.UserID, c.Role, req.PaymentIntentID, req.AmountKobo, req.Reason, key)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) Approve(w http.ResponseWriter, r *http.Request) {
	c, caseID, ok := h.casePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		ApprovalID     uuid.UUID `json:"approval_id"`
		Reason         string    `json:"reason"`
		IdempotencyKey string    `json:"idempotency_key"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_INPUT", "Invalid approval")
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		key = req.IdempotencyKey
	}
	result, err := h.svc.Approve(r.Context(), c.OrgID, caseID, req.ApprovalID, c.UserID, c.Role, req.Reason, key)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) RetryDelivery(w http.ResponseWriter, r *http.Request) {
	c, caseID, ok := h.casePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		EntitlementID  uuid.UUID `json:"entitlement_id"`
		Reason         string    `json:"reason"`
		IdempotencyKey string    `json:"idempotency_key"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_INPUT", "Invalid delivery retry")
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		key = req.IdempotencyKey
	}
	result, err := h.svc.RetryDelivery(r.Context(), c.OrgID, caseID, req.EntitlementID, c.UserID, c.Role, req.Reason, key)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) casePrincipal(w http.ResponseWriter, r *http.Request) (*auth.Claims, uuid.UUID, bool) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return nil, uuid.Nil, false
	}
	caseID, err := uuid.Parse(chi.URLParam(r, "caseId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_INPUT", "Invalid case id")
		return nil, uuid.Nil, false
	}
	return c, caseID, true
}

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient support permission")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "SUPPORT_NOT_FOUND", "Support case or linked resource not found")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "SUPPORT_CONFLICT", "Support action conflicts with the current state")
	case errors.Is(err, ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_INPUT", "Invalid support request or insufficient permission")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Support operation failed")
	}
}
