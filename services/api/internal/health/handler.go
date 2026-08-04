package health

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// Handler serves liveness and readiness probes.
type Handler struct {
	pool *pgxpool.Pool
}

// NewHandler constructs health Handler. pool may be nil for liveness-only.
func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{pool: pool}
}

// Live handles GET /healthz.
func (h *Handler) Live(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Ready handles GET /readyz (PostgreSQL reachable).
func (h *Handler) Ready(w http.ResponseWriter, r *http.Request) {
	if h.pool == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "NOT_READY", "Database not configured")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := h.pool.Ping(ctx); err != nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "NOT_READY", "Database unreachable")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}
