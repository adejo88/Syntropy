package health

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/metrics"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// MaxOutboxLag is how old the oldest pending/processing row may be before /readyz fails.
const MaxOutboxLag = 5 * time.Minute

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

// Ready handles GET /readyz (PostgreSQL reachable + outbox not stuck).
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
	snap, err := OutboxSnapshot(ctx, h.pool)
	if err != nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "NOT_READY", "Outbox unreachable")
		return
	}
	if snap.OldestAgeSec > int64(MaxOutboxLag.Seconds()) && snap.Pending+snap.Processing > 0 {
		httpx.WriteError(w, http.StatusServiceUnavailable, "NOT_READY",
			fmt.Sprintf("outbox lag %ds exceeds %s", snap.OldestAgeSec, MaxOutboxLag))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status": "ready",
		"outbox": snap,
	})
}

// OutboxLag is pending/processing/dead counts plus oldest age.
type OutboxLag struct {
	Pending      int64 `json:"pending"`
	Processing   int64 `json:"processing"`
	Dead         int64 `json:"dead"`
	OldestAgeSec int64 `json:"oldest_age_sec"`
}

// OutboxSnapshot reads outbox queue health.
func OutboxSnapshot(ctx context.Context, pool *pgxpool.Pool) (OutboxLag, error) {
	var s OutboxLag
	err := pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE status = 'pending'),
			COUNT(*) FILTER (WHERE status = 'processing'),
			COUNT(*) FILTER (WHERE status = 'dead'),
			COALESCE(EXTRACT(EPOCH FROM (NOW() - MIN(created_at)
				FILTER (WHERE status IN ('pending','processing'))))::bigint, 0)
		FROM outbox
	`).Scan(&s.Pending, &s.Processing, &s.Dead, &s.OldestAgeSec)
	return s, err
}

// Metrics GET /metrics (Prometheus text). Not proxied by Caddy.
func (h *Handler) Metrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "syntropy_webhook_ack_total %d\n", metrics.WebhookAcks.Load())
	if h.pool == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	snap, err := OutboxSnapshot(ctx, h.pool)
	if err == nil {
		fmt.Fprintf(w, "syntropy_outbox_pending %d\n", snap.Pending)
		fmt.Fprintf(w, "syntropy_outbox_processing %d\n", snap.Processing)
		fmt.Fprintf(w, "syntropy_outbox_dead %d\n", snap.Dead)
		fmt.Fprintf(w, "syntropy_outbox_oldest_age_seconds %d\n", snap.OldestAgeSec)
	}
	var accepts, rejects int64
	_ = h.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE reply ILIKE '%accept%'),
			COUNT(*) FILTER (WHERE reply ILIKE '%reject%')
		FROM radpostauth
		WHERE authdate > NOW() - interval '1 hour'
	`).Scan(&accepts, &rejects)
	fmt.Fprintf(w, "syntropy_radius_accept_1h %d\n", accepts)
	fmt.Fprintf(w, "syntropy_radius_reject_1h %d\n", rejects)
}
