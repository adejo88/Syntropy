package platformadmin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Console read and write routes added for PRD v2.1.0 Phase 1.

var (
	ErrLastSuperadmin = errors.New("platformadmin: last superadmin")
	ErrInvalidRole    = errors.New("platformadmin: invalid role")
)

// Stats is GET /v1/platform/stats (FR-37).
func (s *Service) Stats(ctx context.Context) (json.RawMessage, error) {
	var raw json.RawMessage
	if err := s.pool.QueryRow(ctx, `SELECT platform_stats()`).Scan(&raw); err != nil {
		return nil, mapDBErr(err)
	}
	return raw, nil
}

// FleetRouter is a cross-tenant router row (FR-38). No credentials.
type FleetRouter struct {
	ID              uuid.UUID  `json:"id"`
	OrgID           uuid.UUID  `json:"org_id"`
	OrgName         string     `json:"org_name"`
	SiteName        *string    `json:"site_name"`
	Name            string     `json:"name"`
	NASIdentifier   *string    `json:"nas_identifier"`
	WGAddress       *string    `json:"wg_address"`
	Status          *string    `json:"status"`
	SetupState      *string    `json:"setup_state"`
	ProvisionStage  *string    `json:"provision_stage"`
	Online          bool       `json:"online"`
	LastSeenAt      *time.Time `json:"last_seen_at"`
	OSVersion       *string    `json:"os_version"`
	BoardName       *string    `json:"board_name"`
	Firmware        *string    `json:"firmware"`
	BootstrapFrozen bool       `json:"bootstrap_frozen"`
	CreatedAt       time.Time  `json:"created_at"`
}

// ListRouters returns one page of routers and the total.
func (s *Service) ListRouters(ctx context.Context, org *uuid.UUID, filter string, limit, offset int) ([]FleetRouter, int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT * FROM platform_list_routers($1, $2, $3, $4)`, org, filter, limit, offset)
	if err != nil {
		return nil, 0, mapDBErr(err)
	}
	defer rows.Close()
	out := []FleetRouter{}
	var total int64
	for rows.Next() {
		var f FleetRouter
		if err := rows.Scan(&f.ID, &f.OrgID, &f.OrgName, &f.SiteName, &f.Name, &f.NASIdentifier, &f.WGAddress,
			&f.Status, &f.SetupState, &f.ProvisionStage, &f.Online, &f.LastSeenAt, &f.OSVersion, &f.BoardName,
			&f.Firmware, &f.BootstrapFrozen, &f.CreatedAt, &total); err != nil {
			return nil, 0, err
		}
		out = append(out, f)
	}
	return out, total, rows.Err()
}

// GetRouter returns the read-only router detail (FR-39).
func (s *Service) GetRouter(ctx context.Context, id uuid.UUID) (json.RawMessage, error) {
	var raw []byte
	if err := s.pool.QueryRow(ctx, `SELECT platform_get_router($1)`, id).Scan(&raw); err != nil {
		return nil, mapDBErr(err)
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, ErrNotFound
	}
	return raw, nil
}

// OrgUsage returns counts against effective limits (FR-40).
func (s *Service) OrgUsage(ctx context.Context, org uuid.UUID) (json.RawMessage, error) {
	var raw []byte
	if err := s.pool.QueryRow(ctx, `SELECT platform_org_usage($1)`, org).Scan(&raw); err != nil {
		return nil, mapDBErr(err)
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, ErrNotFound
	}
	return raw, nil
}

// LimitsInput is the FR-41 override body.
type LimitsInput struct {
	MaxSites   *int       `json:"max_sites"`
	MaxRouters *int       `json:"max_routers"`
	Reason     string     `json:"reason"`
	ExpiresAt  *time.Time `json:"expires_at"`
}

// SetLimits stores an override. Existing routers and sites are never removed.
func (s *Service) SetLimits(ctx context.Context, actor, org uuid.UUID, in LimitsInput) error {
	in.Reason = strings.TrimSpace(in.Reason)
	if len(in.Reason) < 3 || len(in.Reason) > 500 {
		return ErrInvalidInput
	}
	if in.MaxSites == nil && in.MaxRouters == nil {
		return ErrInvalidInput
	}
	for _, v := range []*int{in.MaxSites, in.MaxRouters} {
		if v != nil && (*v < 1 || *v > 10000) {
			return ErrInvalidInput
		}
	}
	if in.ExpiresAt != nil && !in.ExpiresAt.After(time.Now()) {
		return ErrInvalidInput
	}
	_, err := s.pool.Exec(ctx, `SELECT syntropy_platform_set_limits($1, $2, $3, $4, $5, $6)`,
		actor, org, in.MaxSites, in.MaxRouters, in.Reason, in.ExpiresAt)
	return mapDBErr(err)
}

// ClearLimits removes the override.
func (s *Service) ClearLimits(ctx context.Context, actor, org uuid.UUID) error {
	var removed bool
	if err := s.pool.QueryRow(ctx, `SELECT syntropy_platform_clear_limits($1, $2)`, actor, org).Scan(&removed); err != nil {
		return mapDBErr(err)
	}
	if !removed {
		return ErrNotFound
	}
	return nil
}

// UserRow is a cross-tenant user (FR-53). No password or token hash.
type UserRow struct {
	ID              uuid.UUID       `json:"id"`
	Email           string          `json:"email"`
	DisplayName     *string         `json:"display_name"`
	Status          string          `json:"status"`
	IsPlatformAdmin bool            `json:"is_platform_admin"`
	PlatformRole    *string         `json:"platform_role"`
	LastLoginAt     *time.Time      `json:"last_login_at"`
	CreatedAt       time.Time       `json:"created_at"`
	Memberships     json.RawMessage `json:"memberships"`
}

// SearchUsers finds users by email or name prefix, or exact id.
func (s *Service) SearchUsers(ctx context.Context, q string, limit int) ([]UserRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT * FROM platform_search_users($1, $2)`, q, limit)
	if err != nil {
		return nil, mapDBErr(err)
	}
	defer rows.Close()
	out := []UserRow{}
	for rows.Next() {
		var u UserRow
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName, &u.Status, &u.IsPlatformAdmin, &u.PlatformRole,
			&u.LastLoginAt, &u.CreatedAt, &u.Memberships); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// AuditRow is one audit entry (FR-46).
type AuditRow struct {
	ID          uuid.UUID       `json:"id"`
	CreatedAt   time.Time       `json:"created_at"`
	OrgID       *uuid.UUID      `json:"org_id"`
	OrgName     *string         `json:"org_name"`
	ActorUserID *uuid.UUID      `json:"actor_user_id"`
	ActorEmail  *string         `json:"actor_email"`
	ActorType   *string         `json:"actor_type"`
	Action      string          `json:"action"`
	EntityType  *string         `json:"entity_type"`
	EntityID    *uuid.UUID      `json:"entity_id"`
	Metadata    json.RawMessage `json:"metadata"`
	Outcome     *string         `json:"outcome"`
}

// AuditFilter narrows ListAudit.
type AuditFilter struct {
	Org    *uuid.UUID
	Actor  *uuid.UUID
	Action string
	From   *time.Time
	To     *time.Time
	Limit  int
	Offset int
}

// ListAudit is read-only; there is no edit or delete path.
func (s *Service) ListAudit(ctx context.Context, f AuditFilter) ([]AuditRow, int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT * FROM platform_list_audit($1, $2, $3, $4, $5, $6, $7)`,
		f.Org, f.Actor, f.Action, f.From, f.To, f.Limit, f.Offset)
	if err != nil {
		return nil, 0, mapDBErr(err)
	}
	defer rows.Close()
	out := []AuditRow{}
	var total int64
	for rows.Next() {
		var a AuditRow
		if err := rows.Scan(&a.ID, &a.CreatedAt, &a.OrgID, &a.OrgName, &a.ActorUserID, &a.ActorEmail, &a.ActorType,
			&a.Action, &a.EntityType, &a.EntityID, &a.Metadata, &a.Outcome, &total); err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}

// AdminRow is one platform admin (FR-50).
type AdminRow struct {
	UserID      uuid.UUID  `json:"user_id"`
	Email       string     `json:"email"`
	DisplayName *string    `json:"display_name"`
	Role        string     `json:"role"`
	Status      string     `json:"status"`
	MFAEnrolled bool       `json:"mfa_enrolled"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

// ListAdmins lists every platform admin with MFA status.
func (s *Service) ListAdmins(ctx context.Context) ([]AdminRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT * FROM platform_list_admins()`)
	if err != nil {
		return nil, mapDBErr(err)
	}
	defer rows.Close()
	out := []AdminRow{}
	for rows.Next() {
		var a AdminRow
		if err := rows.Scan(&a.UserID, &a.Email, &a.DisplayName, &a.Role, &a.Status, &a.MFAEnrolled,
			&a.LastLoginAt, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SetRole changes an admin's role. The last superadmin cannot be demoted.
func (s *Service) SetRole(ctx context.Context, actor, user uuid.UUID, role string) error {
	if role != middleware.PlatformRoleSuperadmin && role != middleware.PlatformRoleSupport {
		return ErrInvalidRole
	}
	var outcome string
	if err := s.pool.QueryRow(ctx, `SELECT syntropy_platform_set_role($1, $2, $3)`, actor, user, role).Scan(&outcome); err != nil {
		return mapDBErr(err)
	}
	switch outcome {
	case "ok":
		return nil
	case "not_admin":
		return ErrNotAdmin
	case "last_superadmin":
		return ErrLastSuperadmin
	default:
		return fmt.Errorf("platformadmin: set role %s", outcome)
	}
}

// lastSuperadmin reports whether user is the only active superadmin.
func (s *Service) lastSuperadmin(ctx context.Context, user uuid.UUID) (bool, error) {
	admins, err := s.ListAdmins(ctx)
	if err != nil {
		return false, err
	}
	target, others, active := false, 0, 0
	for _, a := range admins {
		if a.Status == "active" {
			active++
		}
		if a.Role != middleware.PlatformRoleSuperadmin || a.Status != "active" {
			continue
		}
		if a.UserID == user {
			target = true
		} else {
			others++
		}
	}
	if active <= 1 {
		// The definer reports the generic last-admin case.
		return false, nil
	}
	return target && others == 0, nil
}

// AuditDenied records a role denial (FR-51). Errors are ignored: the request
// is refused either way.
func (s *Service) AuditDenied(ctx context.Context, actor uuid.UUID, role, method, path string) {
	meta, _ := json.Marshal(map[string]string{"role": role, "method": method, "path": path})
	_, _ = s.pool.Exec(ctx, `SELECT syntropy_platform_audit(NULL, $1, 'platform.role_denied', 'user', $1, $2::jsonb)`, actor, string(meta))
}

// RoleDenied is the callback for middleware.RequirePlatformRole.
func (h *Handler) RoleDenied(r *http.Request, role string) {
	if h == nil || h.svc == nil {
		return
	}
	if c, ok := middleware.Principal(r.Context()); ok {
		h.svc.AuditDenied(r.Context(), c.UserID, role, r.Method, r.URL.Path)
	}
}

// ---- handlers ----

// Stats handles GET /v1/platform/stats.
func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	raw, err := h.svc.Stats(r.Context())
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(raw)
}

func pageParams(r *http.Request) (int, int) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func optUUID(raw string) (*uuid.UUID, error) {
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

var fleetFilters = map[string]bool{"": true, "online": true, "offline": true, "offline_1h": true, "apply_failed": true}

// ListRouters handles GET /v1/platform/routers.
func (h *Handler) ListRouters(w http.ResponseWriter, r *http.Request) {
	org, err := optUUID(r.URL.Query().Get("org_id"))
	filter := r.URL.Query().Get("status")
	if err != nil || !fleetFilters[filter] {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid filter")
		return
	}
	limit, offset := pageParams(r)
	items, total, err := h.svc.ListRouters(r.Context(), org, filter, limit, offset)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"routers": items, "total": total, "limit": limit, "offset": offset})
}

// GetRouter handles GET /v1/platform/routers/{routerId}.
func (h *Handler) GetRouter(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid router id")
		return
	}
	raw, err := h.svc.GetRouter(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "ROUTER_NOT_FOUND", "Router not found")
		return
	}
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(raw)
}

// OrgUsage handles GET /v1/platform/orgs/{orgId}/usage.
func (h *Handler) OrgUsage(w http.ResponseWriter, r *http.Request) {
	org, ok := pathOrg(w, r)
	if !ok {
		return
	}
	raw, err := h.svc.OrgUsage(r.Context(), org)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(raw)
}

// SetLimits handles PUT /v1/platform/orgs/{orgId}/limits.
func (h *Handler) SetLimits(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	org, ok := pathOrg(w, r)
	if !ok {
		return
	}
	var in LimitsInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid json")
		return
	}
	if err := h.svc.SetLimits(r.Context(), actor.UserID, org, in); err != nil {
		if errors.Is(err, ErrInvalidInput) {
			httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "Give a limit from 1 to 10000, a reason of 3 to 500 characters, and a future expiry if any")
			return
		}
		writeOrgErr(w, err)
		return
	}
	h.OrgUsage(w, r)
}

// ClearLimits handles DELETE /v1/platform/orgs/{orgId}/limits.
func (h *Handler) ClearLimits(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	org, ok := pathOrg(w, r)
	if !ok {
		return
	}
	if err := h.svc.ClearLimits(r.Context(), actor.UserID, org); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "LIMITS_NOT_FOUND", "No override is set")
			return
		}
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// SearchUsers handles GET /v1/platform/users?q=.
func (h *Handler) SearchUsers(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) > 200 {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "query too long")
		return
	}
	limit, _ := pageParams(r)
	users, err := h.svc.SearchUsers(r.Context(), q, limit)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	h.auditSearch(r, q, len(users))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"users": users})
}

// GetUser handles GET /v1/platform/users/{userId}.
func (h *Handler) GetUser(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "userId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid user id")
		return
	}
	users, err := h.svc.SearchUsers(r.Context(), id.String(), 1)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	if len(users) == 0 || users[0].ID != id {
		writeOrgErr(w, ErrUserNotFound)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, users[0])
}

func optTime(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ListAudit handles GET /v1/platform/audit-logs.
func (h *Handler) ListAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var f AuditFilter
	var err1, err2, err3, err4 error
	f.Org, err1 = optUUID(q.Get("org_id"))
	f.Actor, err2 = optUUID(q.Get("actor"))
	f.From, err3 = optTime(q.Get("from"))
	f.To, err4 = optTime(q.Get("to"))
	f.Action = strings.TrimSpace(q.Get("action"))
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || len(f.Action) > 100 {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid filter")
		return
	}
	f.Limit, f.Offset = pageParams(r)
	rows, total, err := h.svc.ListAudit(r.Context(), f)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"entries": rows, "total": total, "limit": f.Limit, "offset": f.Offset})
}

// VerifyAudit handles GET /v1/platform/audit-logs/verify. It reports the
// hash-chain status and makes no change.
func (h *Handler) VerifyAudit(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	var total, broken int64
	var first *uuid.UUID
	if err := h.svc.pool.QueryRow(r.Context(), `SELECT total, broken, first_broken FROM platform_audit_chain_verify()`).Scan(&total, &broken, &first); err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"ok":           broken == 0,
		"total":        total,
		"broken":       broken,
		"first_broken": first,
	})
}

// ListAdmins handles GET /v1/platform/admins.
func (h *Handler) ListAdmins(w http.ResponseWriter, r *http.Request) {
	admins, err := h.svc.ListAdmins(r.Context())
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"admins": admins})
}

// SetAdminRole handles PATCH /v1/platform/admins/{userId}.
func (h *Handler) SetAdminRole(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "userId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid user id")
		return
	}
	var body struct {
		Role string `json:"role"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid json")
		return
	}
	if err := h.svc.SetRole(r.Context(), actor.UserID, id, body.Role); err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user_id": id, "role": body.Role})
}

// Me handles GET /v1/platform/me: the caller's live role.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	c, ok := h.principal(w, r)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"user_id": c.UserID, "email": c.Email, "role": middleware.PlatformRole(r.Context()),
	})
}
