package entitlements

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Handler serves entitlement admin routes.
type Handler struct{ svc *Service }

// NewHandler constructs entitlements Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// List GET /v1/entitlements
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	items, err := h.svc.List(r.Context(), c.OrgID, ListFilter{
		Status: r.URL.Query().Get("status"),
		Phone:  r.URL.Query().Get("phone"),
		Limit:  100,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list entitlements failed")
		return
	}
	if items == nil {
		items = []Entitlement{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// Revoke POST /v1/entitlements/{id}/revoke
func (h *Handler) Revoke(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ENT_INVALID_REQUEST", "invalid id")
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = httpx.DecodeJSON(r, &req)
	if err := h.svc.Revoke(r.Context(), c.OrgID, id, c.UserID, c.Role, req.Reason); err != nil {
		writeEntErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": "revoked"})
}

// Extend POST /v1/entitlements/{id}/extend
func (h *Handler) Extend(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ENT_INVALID_REQUEST", "invalid id")
		return
	}
	var req struct {
		ExtendSec int `json:"extend_sec"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.ExtendSec < 60 {
		httpx.WriteError(w, http.StatusBadRequest, "ENT_INVALID_REQUEST", "extend_sec must be >= 60")
		return
	}
	ent, err := h.svc.Extend(r.Context(), c.OrgID, id, c.UserID, c.Role, req.ExtendSec)
	if err != nil {
		writeEntErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ent)
}

// RegenerateCredentials POST /v1/entitlements/{id}/regenerate-credentials
func (h *Handler) RegenerateCredentials(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ENT_INVALID_REQUEST", "invalid id")
		return
	}
	if err := h.svc.RegenerateCredentials(r.Context(), c.OrgID, id, c.UserID, c.Role); err != nil {
		writeEntErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": "credentials_rotated"})
}

// ManualGrant POST /v1/entitlements/grant
func (h *Handler) ManualGrant(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		PackageID   string `json:"package_id"`
		RouterID    string `json:"router_id"`
		Phone       string `json:"phone"`
		DurationSec int    `json:"duration_sec"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ENT_INVALID_REQUEST", "invalid json")
		return
	}
	pkgID, err := uuid.Parse(req.PackageID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ENT_INVALID_REQUEST", "package_id required")
		return
	}
	var routerID *uuid.UUID
	if req.RouterID != "" {
		rid, err := uuid.Parse(req.RouterID)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "ENT_INVALID_REQUEST", "invalid router_id")
			return
		}
		routerID = &rid
	}
	id, err := h.svc.ManualGrant(r.Context(), c.OrgID, c.UserID, c.Role, pkgID, routerID, req.Phone, req.DurationSec)
	if err != nil {
		writeEntErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"id": id, "status": "pending_fulfillment"})
}

func writeEntErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "ENT_NOT_FOUND", "Entitlement not found")
	case errors.Is(err, ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "ENT_INVALID_REQUEST", err.Error())
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "ENT_CONFLICT", "Entitlement not in a mutable state")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "entitlement operation failed")
	}
}
