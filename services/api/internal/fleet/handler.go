package fleet

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Handler serves fleet routes.
type Handler struct{ svc *Service }

// NewHandler constructs fleet Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) ListSites(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	items, err := h.svc.ListSites(r.Context(), c.OrgID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list sites failed")
		return
	}
	if items == nil {
		items = []Site{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) CreateSite(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		Name     string `json:"name"`
		Timezone string `json:"timezone"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid json")
		return
	}
	site, err := h.svc.CreateSite(r.Context(), c.OrgID, c.Role, req.Name, req.Timezone)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, site)
}

func (h *Handler) ListRouters(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var siteID *uuid.UUID
	if s := r.URL.Query().Get("site_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid site_id")
			return
		}
		siteID = &id
	}
	items, err := h.svc.ListRouters(r.Context(), c.OrgID, siteID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list routers failed")
		return
	}
	if items == nil {
		items = []Router{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) CreateRouter(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		SiteID              string `json:"site_id"`
		Name                string `json:"name"`
		PortalSlug          string `json:"portal_slug"`
		EnforcementMode     string `json:"enforcement_mode"`
		HotspotLoginBaseURL string `json:"hotspot_login_base_url"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid json")
		return
	}
	siteID, err := uuid.Parse(req.SiteID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "site_id required")
		return
	}
	rt, err := h.svc.CreateRouter(r.Context(), c.OrgID, c.Role, CreateRouterRequest{
		SiteID: siteID, Name: req.Name, PortalSlug: req.PortalSlug,
		EnforcementMode: req.EnforcementMode, HotspotLoginBaseURL: req.HotspotLoginBaseURL,
	})
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, rt)
}

func (h *Handler) GetRouter(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	rt, err := h.svc.GetRouter(r.Context(), c.OrgID, id)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rt)
}

func (h *Handler) Bootstrap(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	out, err := h.svc.Bootstrap(r.Context(), c.OrgID, id, c.UserID, c.Role)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func writeFleetErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "FLEET_NOT_FOUND", "Not found")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "FLEET_CONFLICT", "Conflict")
	case errors.Is(err, ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Fleet operation failed")
	}
}
