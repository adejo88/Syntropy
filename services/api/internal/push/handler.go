package push

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

type Store interface {
	Upsert(ctx context.Context, orgID, userID uuid.UUID, platform, token, version string) (Device, error)
	Delete(ctx context.Context, userID, id uuid.UUID) error
}

type Handler struct{ store Store }

func NewHandler(store Store) *Handler { return &Handler{store: store} }

func allowed(role auth.Role) bool {
	switch role {
	case auth.RoleOwner, auth.RoleAdmin, auth.RoleCashier, auth.RoleViewer:
		return true
	default:
		return false
	}
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	if !allowed(c.Role) {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		return
	}
	var req struct {
		Platform   string `json:"platform"`
		PushToken  string `json:"push_token"`
		AppVersion string `json:"app_version"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.PushToken == "" || (req.Platform != "ios" && req.Platform != "android") || req.AppVersion == "" {
		httpx.WriteError(w, http.StatusBadRequest, "PUSH_INVALID_REQUEST", "platform, push_token, and app_version are required")
		return
	}
	device, err := h.store.Upsert(r.Context(), c.OrgID, c.UserID, req.Platform, req.PushToken, req.AppVersion)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "register device failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": device.ID, "platform": device.Platform, "app_version": device.AppVersion})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	if !allowed(c.Role) {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PUSH_INVALID_REQUEST", "invalid id")
		return
	}
	if err := h.store.Delete(r.Context(), c.UserID, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "PUSH_NOT_FOUND", "Device not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "delete device failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
