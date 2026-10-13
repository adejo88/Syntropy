package audit

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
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
// Query: limit (≤200), cursor (id of the last row of the previous page),
// outcome (success|failure|denied), action (exact, or LIKE with %),
// from/to (RFC3339), actor_user_id (uuid). The audit trail is
// management-visible: owner/admin members only (PCI DSS 10.2.1.3-style
// need-to-know).
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	if !auth.CanManageMembers(c.Role) {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Owner or admin role required")
		return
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
	where := "WHERE a.org_id = $1"
	args := []any{c.OrgID}
	// Cursor pagination: keyset on (created_at, id). The cursor row may have
	// been archived since it was issued — an unknown cursor restarts from the
	// top rather than erroring the caller.
	if v := r.URL.Query().Get("cursor"); v != "" {
		if cur, err := uuid.Parse(v); err == nil {
			var curTS time.Time
			err := h.pool.QueryRow(r.Context(), `
				SELECT created_at FROM audit_logs WHERE id = $1 AND org_id = $2
			`, cur, c.OrgID).Scan(&curTS)
			if err == nil {
				args = append(args, curTS, cur)
				where += fmt.Sprintf(" AND (a.created_at, a.id) < ($%d, $%d)", len(args)-1, len(args))
			}
		}
	}
	if v := r.URL.Query().Get("outcome"); v != "" {
		args = append(args, v)
		where += fmt.Sprintf(" AND a.outcome = $%d", len(args))
	}
	if v := strings.TrimSpace(r.URL.Query().Get("action")); v != "" {
		args = append(args, v)
		if strings.Contains(v, "%") || strings.Contains(v, "_") {
			where += fmt.Sprintf(" AND a.action LIKE $%d", len(args))
		} else {
			where += fmt.Sprintf(" AND a.action = $%d", len(args))
		}
	}
	if v := r.URL.Query().Get("from"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			args = append(args, t)
			where += fmt.Sprintf(" AND a.created_at >= $%d", len(args))
		}
	}
	if v := r.URL.Query().Get("to"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			args = append(args, t)
			where += fmt.Sprintf(" AND a.created_at <= $%d", len(args))
		}
	}
	if v := r.URL.Query().Get("actor_user_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			args = append(args, id)
			where += fmt.Sprintf(" AND a.actor_user_id = $%d", len(args))
		}
	}
	args = append(args, limit)
	rows, err := h.pool.Query(r.Context(), `
		SELECT a.id, a.actor_user_id, a.actor_type, a.action, a.entity_type, a.entity_id,
		       a.metadata, host(a.ip), a.created_at, a.actor_agent_id,
		       u.email, u.display_name, ag.name,
		       a.outcome, a.reason, a.request_id, a.user_agent,
		       a.actor_device_id, a.seq::text, a.row_hash, a.prev_hash
		FROM audit_logs a
		LEFT JOIN users u ON u.id = a.actor_user_id
		LEFT JOIN agents ag ON ag.id = a.actor_agent_id
		`+where+`
		ORDER BY a.created_at DESC, a.id DESC LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list audit failed")
		return
	}
	defer rows.Close()
	type item struct {
		ActorDeviceID  *uuid.UUID `json:"actor_device_id,omitempty"`
		Seq            string     `json:"seq"`
		RowHash        *string    `json:"row_hash,omitempty"`
		PrevHash       *string    `json:"prev_hash,omitempty"`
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
		Outcome        string     `json:"outcome"`
		Reason         *string    `json:"reason,omitempty"`
		RequestID      *string    `json:"request_id,omitempty"`
		UserAgent      *string    `json:"user_agent,omitempty"`
	}
	var items []item
	for rows.Next() {
		var it item
		var meta []byte
		if err := rows.Scan(
			&it.ID, &it.ActorUserID, &it.ActorType, &it.Action, &it.EntityType, &it.EntityID,
			&meta, &it.IP, &it.CreatedAt, &it.ActorAgentID,
			&it.ActorEmail, &it.ActorName, &it.ActorAgentName,
			&it.Outcome, &it.Reason, &it.RequestID, &it.UserAgent,
			&it.ActorDeviceID, &it.Seq, &it.RowHash, &it.PrevHash,
		); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "scan failed")
			return
		}
		it.Metadata = meta
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list audit failed")
		return
	}
	if items == nil {
		items = []item{}
	}
	out := map[string]any{"items": items}
	if len(items) == limit {
		out["next_cursor"] = items[len(items)-1].ID
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type jsonRaw []byte

func (j jsonRaw) MarshalJSON() ([]byte, error) {
	if len(j) == 0 {
		return []byte("{}"), nil
	}
	return j, nil
}
