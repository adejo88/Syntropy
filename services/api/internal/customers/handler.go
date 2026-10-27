package customers

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Handler serves /v1/customers.
type Handler struct{ svc *Service }

// NewHandler constructs customers Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	items, err := h.svc.List(r.Context(), c.OrgID, r.URL.Query().Get("q"), 100)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list customers failed")
		return
	}
	if items == nil {
		items = []Customer{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		Phone string `json:"phone"`
		Name  string `json:"name"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "CUSTOMER_INVALID", "invalid json")
		return
	}
	cust, err := h.svc.Create(r.Context(), c.OrgID, c.Role, req.Phone, req.Name)
	if err != nil && !errors.Is(err, ErrBlocked) {
		writeErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, cust)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "customerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "CUSTOMER_INVALID", "invalid id")
		return
	}
	cust, err := h.svc.Get(r.Context(), c.OrgID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, cust)
}

func (h *Handler) Patch(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "customerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "CUSTOMER_INVALID", "invalid id")
		return
	}
	var req struct {
		Name             *string `json:"name"`
		Email            *string `json:"email"`
		Notes            *string `json:"notes"`
		Status           *string `json:"status"`
		ConsentMarketing *bool   `json:"consent_marketing"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "CUSTOMER_INVALID", "invalid json")
		return
	}
	cust, err := h.svc.Patch(r.Context(), c.OrgID, id, c.Role, req.Name, req.Email, req.Notes, req.Status, req.ConsentMarketing)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, cust)
}

func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "customerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "CUSTOMER_INVALID", "invalid id")
		return
	}
	body, err := h.svc.Export(r.Context(), c.OrgID, id, c.Role)
	if err != nil {
		writeErr(w, err)
		return
	}
	// A PII export is itself a privacy-relevant event: record who pulled it.
	auditlog.RecordStandalone(r.Context(), h.svc.pool, auditlog.Event{
		OrgID:       &c.OrgID,
		ActorUserID: &c.UserID,
		Action:      "customer.export",
		EntityType:  "customer",
		EntityID:    &id,
	})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (h *Handler) Erase(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "customerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "CUSTOMER_INVALID", "invalid id")
		return
	}
	if err := h.svc.Erase(r.Context(), c.OrgID, id, c.Role); err != nil {
		writeErr(w, err)
		return
	}
	auditlog.RecordStandalone(r.Context(), h.svc.pool, auditlog.Event{
		OrgID:       &c.OrgID,
		ActorUserID: &c.UserID,
		Action:      "customer.erase",
		EntityType:  "customer",
		EntityID:    &id,
		Metadata:    map[string]any{"regulation": "NDPR"},
	})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"erased": true})
}

func (h *Handler) Entitlements(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "customerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "CUSTOMER_INVALID", "invalid id")
		return
	}
	cust, err := h.svc.Get(r.Context(), c.OrgID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	rows, err := h.svc.pool.Query(r.Context(), `
		SELECT id, status, service_type, source, starts_at, expires_at, bytes_used, bytes_limit
		FROM entitlements
		WHERE org_id=$1 AND (customer_id=$2 OR phone=$3)
		ORDER BY created_at DESC LIMIT 100
	`, c.OrgID, id, cust.Phone)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list failed")
		return
	}
	defer rows.Close()
	type row struct {
		ID          uuid.UUID `json:"id"`
		Status      string    `json:"status"`
		ServiceType string    `json:"service_type"`
		Source      string    `json:"source"`
		StartsAt    time.Time `json:"starts_at"`
		ExpiresAt   time.Time `json:"expires_at"`
		BytesUsed   int64     `json:"bytes_used"`
		BytesLimit  *int64    `json:"bytes_limit,omitempty"`
	}
	var items []row
	for rows.Next() {
		var it row
		if err := rows.Scan(&it.ID, &it.Status, &it.ServiceType, &it.Source, &it.StartsAt, &it.ExpiresAt, &it.BytesUsed, &it.BytesLimit); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "scan failed")
			return
		}
		items = append(items, it)
	}
	if items == nil {
		items = []row{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "CUSTOMER_NOT_FOUND", "Not found")
	case errors.Is(err, ErrBlocked):
		httpx.WriteError(w, http.StatusForbidden, "CUSTOMER_BLOCKED", "Customer is blocked")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "CUSTOMER_CONFLICT", err.Error())
	case errors.Is(err, ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "CUSTOMER_INVALID", "Invalid phone or fields")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Customer operation failed")
	}
}
