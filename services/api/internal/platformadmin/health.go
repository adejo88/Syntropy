package platformadmin

import (
	"encoding/json"
	"net/http"

	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// Health serves FR-52 from heartbeat rows. It makes no live calls.
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	var raw []byte
	if err := h.svc.pool.QueryRow(r.Context(), `SELECT platform_health()`).Scan(&raw); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not read health")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, json.RawMessage(raw))
}
