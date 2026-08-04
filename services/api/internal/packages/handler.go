package packages

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Handler serves package routes.
type Handler struct{ svc *Service }

// NewHandler constructs packages Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	activeOnly := r.URL.Query().Get("active") == "true"
	items, err := h.svc.List(r.Context(), c.OrgID, activeOnly, r.URL.Query().Get("service_type"))
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list packages failed")
		return
	}
	if items == nil {
		items = []Package{}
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
		Name        string  `json:"name"`
		ServiceType string  `json:"service_type"`
		PriceKobo   int64   `json:"price_kobo"`
		DurationSec int     `json:"duration_sec"`
		DataBytes   *int64  `json:"data_bytes"`
		RateLimit   string  `json:"rate_limit"`
		SharedUsers int     `json:"shared_users"`
		FramedPool  *string `json:"framed_pool"`
		Active      *bool   `json:"active"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PKG_INVALID_REQUEST", "invalid json")
		return
	}
	p, err := h.svc.Create(r.Context(), c.OrgID, c.Role, WriteInput{
		Name: req.Name, ServiceType: req.ServiceType, PriceKobo: req.PriceKobo,
		DurationSec: req.DurationSec, DataBytes: req.DataBytes, RateLimit: req.RateLimit,
		SharedUsers: req.SharedUsers, FramedPool: req.FramedPool, Active: req.Active,
	})
	if err != nil {
		writePkgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, p)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "packageId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PKG_INVALID_REQUEST", "invalid id")
		return
	}
	p, err := h.svc.Get(r.Context(), c.OrgID, id)
	if err != nil {
		writePkgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "packageId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PKG_INVALID_REQUEST", "invalid id")
		return
	}
	if err := h.svc.SoftDelete(r.Context(), c.OrgID, id, c.Role); err != nil {
		writePkgErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writePkgErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "PKG_NOT_FOUND", "Package not found")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "PKG_CONFLICT", "Package conflict")
	case errors.Is(err, ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "PKG_INVALID_REQUEST", "price_kobo>=5000, duration_sec>0, name and rate_limit required")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "package operation failed")
	}
}
