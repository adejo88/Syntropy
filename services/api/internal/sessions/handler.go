package sessions

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Handler serves live session routes.
type Handler struct{ svc *Service }

// NewHandler constructs sessions Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// List handles GET /v1/sessions.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	items, err := h.svc.ListActive(r.Context(), c.OrgID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list sessions failed")
		return
	}
	if items == nil {
		items = []LiveSession{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// Kick handles POST /v1/sessions/{entitlementId}/kick.
func (h *Handler) Kick(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "entitlementId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "SESSION_INVALID_REQUEST", "invalid entitlement id")
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = httpx.DecodeJSON(r, &req)

	if err := h.svc.Kick(r.Context(), c.OrgID, id, c.UserID, c.Role, req.Reason); err != nil {
		switch {
		case errors.Is(err, ErrForbidden):
			httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		case errors.Is(err, ErrNotFound):
			httpx.WriteError(w, http.StatusNotFound, "SESSION_NOT_FOUND", "Entitlement not found")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "kick failed")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"entitlement_id": id,
		"status":         "kick_enqueued",
	})
}
