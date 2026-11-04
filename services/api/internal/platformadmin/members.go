package platformadmin

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// OrgMember is one membership row for the owner-transfer picker (FR-44).
type OrgMember struct {
	UserID      uuid.UUID `json:"user_id"`
	Email       string    `json:"email"`
	DisplayName *string   `json:"display_name"`
	Role        string    `json:"role"`
	Status      string    `json:"status"`
	UserStatus  string    `json:"user_status"`
}

// Members lists an org's members (max 500).
func (s *Service) Members(ctx context.Context, orgID uuid.UUID) ([]OrgMember, error) {
	if _, err := s.Get(ctx, orgID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT user_id, email, display_name, role, status, user_status FROM platform_org_members($1)`, orgID)
	if err != nil {
		return nil, mapDBErr(err)
	}
	defer rows.Close()
	out := []OrgMember{}
	for rows.Next() {
		var m OrgMember
		if err := rows.Scan(&m.UserID, &m.Email, &m.DisplayName, &m.Role, &m.Status, &m.UserStatus); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// OrgMembers handles GET /v1/platform/orgs/{orgId}/members.
func (h *Handler) OrgMembers(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	orgID, ok := pathOrg(w, r)
	if !ok {
		return
	}
	members, err := h.svc.Members(r.Context(), orgID)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"members": members})
}
