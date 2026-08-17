package audit

import (
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Handler lists audit logs.
type Handler struct {
	pool *pgxpool.Pool
}

// NewHandler constructs audit Handler.
func NewHandler(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool} }

// List GET /v1/orgs/me/audit-logs
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	// viewers can read
	if c.Role == auth.RoleCashier {
		// cashiers may still read limited — allow all members
	}
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			if n > 200 {
				n = 200
			}
			limit = n
		}
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT a.id, a.actor_user_id, a.actor_type, a.action, a.entity_type, a.entity_id,
		       a.metadata, host(a.ip), a.created_at, a.actor_agent_id,
		       u.email, u.display_name, ag.name
		FROM audit_logs a
		LEFT JOIN users u ON u.id = a.actor_user_id
		LEFT JOIN agents ag ON ag.id = a.actor_agent_id
		WHERE a.org_id = $1
		ORDER BY a.created_at DESC LIMIT $2
	`, c.OrgID, limit)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list audit failed")
		return
	}
	defer rows.Close()
	type item struct {
		ID             uuid.UUID  `json:"id"`
		ActorUserID    *uuid.UUID `json:"actor_user_id,omitempty"`
		ActorType      string     `json:"actor_type"`
		ActorEmail     *string    `json:"actor_email,omitempty"`
		ActorName      *string    `json:"actor_name,omitempty"`
		ActorAgentID   *uuid.UUID `json:"actor_agent_id,omitempty"`
		ActorAgentName *string    `json:"actor_agent_name,omitempty"`
		Action         string     `json:"action"`
		EntityType     *string    `json:"entity_type,omitempty"`
		EntityID       *uuid.UUID `json:"entity_id,omitempty"`
		Metadata       jsonRaw    `json:"metadata"`
		IP             *string    `json:"ip,omitempty"`
		CreatedAt      time.Time  `json:"created_at"`
	}
	var items []item
	for rows.Next() {
		var it item
		var meta []byte
		if err := rows.Scan(
			&it.ID, &it.ActorUserID, &it.ActorType, &it.Action, &it.EntityType, &it.EntityID,
			&meta, &it.IP, &it.CreatedAt, &it.ActorAgentID,
			&it.ActorEmail, &it.ActorName, &it.ActorAgentName,
		); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "scan failed")
			return
		}
		it.Metadata = meta
		items = append(items, it)
	}
	if items == nil {
		items = []item{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

type jsonRaw []byte

func (j jsonRaw) MarshalJSON() ([]byte, error) {
	if len(j) == 0 {
		return []byte("{}"), nil
	}
	return j, nil
}
