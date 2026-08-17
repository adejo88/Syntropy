package radiusops

import (
	"net/http"
	"strconv"

	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Handler serves RADIUS ops routes.
type Handler struct{ svc *Service }

// NewHandler constructs radiusops Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// ListRadcheck GET /v1/radius/radcheck
func (h *Handler) ListRadcheck(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.svc.ListRadcheck(r.Context(), c.OrgID, limit)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list radcheck failed")
		return
	}
	if items == nil {
		items = []CheckRow{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"note":  "Cleartext passwords are never returned. Rows scoped to this organization via session_bindings.",
	})
}

// ListRadacct GET /v1/radius/radacct
func (h *Handler) ListRadacct(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	activeOnly := r.URL.Query().Get("active") == "1" || r.URL.Query().Get("active") == "true"
	items, err := h.svc.ListRadacct(r.Context(), c.OrgID, activeOnly, limit)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list radacct failed")
		return
	}
	if items == nil {
		items = []AcctRow{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// Overview GET /v1/aaa/overview — live RADIUS counters.
func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	o, err := h.svc.LiveOverview(r.Context(), c.OrgID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "aaa overview failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, o)
}
