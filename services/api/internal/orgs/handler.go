package orgs

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
	"github.com/salanium/syntropy/services/api/internal/privacy"
)

// Handler serves org routes.
type Handler struct {
	svc  *Service
	auth *auth.Service
}

// NewHandler constructs org Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// WithAuth attaches auth service for multi-org switcher endpoints.
func (h *Handler) WithAuth(a *auth.Service) *Handler {
	h.auth = a
	return h
}

// Create handles POST /v1/orgs.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name          string `json:"name"`
		OwnerEmail    string `json:"owner_email"`
		OwnerPassword string `json:"owner_password"`
		OwnerName     string `json:"owner_name"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "Invalid JSON body")
		return
	}
	org, err := h.svc.Create(r.Context(), CreateOrgRequest{
		Name:          req.Name,
		OwnerEmail:    req.OwnerEmail,
		OwnerPassword: req.OwnerPassword,
		OwnerName:     req.OwnerName,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidInput):
			httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "name, owner_email, and owner_password (min 10) required")
		case errors.Is(err, ErrConflict):
			httpx.WriteError(w, http.StatusConflict, "ORG_CONFLICT", "Owner email already registered")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create organization")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, org)
}

// GetMe handles GET /v1/orgs/me.
func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	org, err := h.svc.Get(r.Context(), c.OrgID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "ORG_NOT_FOUND", "Organization not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load organization")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, org)
}

// PatchMe handles PATCH /v1/orgs/me.
func (h *Handler) PatchMe(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		Name        *string         `json:"name"`
		GracePolicy json.RawMessage `json:"grace_policy"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "Invalid JSON body")
		return
	}
	org, err := h.svc.Patch(r.Context(), c.OrgID, c.UserID, c.Role, PatchRequest{
		Name:        req.Name,
		GracePolicy: req.GracePolicy,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrForbidden):
			httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		case errors.Is(err, ErrInvalidInput):
			httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "Invalid grace_policy")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update organization")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, org)
}

// EraseSubject POST /v1/orgs/me/privacy/erase — NDPA erasure for a phone.
func (h *Handler) EraseSubject(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	if !auth.CanManageMembers(c.Role) {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		return
	}
	var req struct {
		Phone string `json:"phone"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Phone == "" {
		httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "phone required")
		return
	}
	n, err := privacy.EraseSubject(r.Context(), h.svc.Pool(), c.OrgID, req.Phone, c.UserID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "erasure failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"erased_rows": n})
}

// ListMembers handles GET /v1/orgs/me/members.
func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	list, err := h.svc.ListMembersPage(r.Context(), c.OrgID, MemberQuery{
		Q:      q.Get("q"),
		Role:   q.Get("role"),
		Status: q.Get("status"),
		Page:   page,
		Limit:  limit,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", err.Error())
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list members")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, list)
}

// InviteMember handles POST /v1/orgs/me/members.
func (h *Handler) InviteMember(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		Email    string `json:"email"`
		Role     string `json:"role"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "Invalid JSON body")
		return
	}
	role, ok := auth.ParseInviteRole(req.Role)
	if !ok {
		httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "role must be admin, cashier, or viewer")
		return
	}
	m, err := h.svc.InviteMember(r.Context(), c.OrgID, c.UserID, c.Role, req.Email, role, req.Password)
	if err != nil {
		writeMemberErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusCreated, m)
}

// UpdateMember handles PATCH /v1/orgs/me/members/{memberId}.
func (h *Handler) UpdateMember(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "memberId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "invalid member id")
		return
	}
	var req struct {
		Role   *string `json:"role"`
		Status *string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "Invalid JSON body")
		return
	}
	var role *auth.Role
	if req.Role != nil {
		parsed, ok := auth.ParseInviteRole(*req.Role)
		if !ok {
			httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "role must be admin, cashier, or viewer")
			return
		}
		role = &parsed
	}
	m, err := h.svc.UpdateMember(r.Context(), c.OrgID, c.UserID, c.Role, id, role, req.Status)
	if err != nil {
		writeMemberErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, m)
}

// RemoveMember handles DELETE /v1/orgs/me/members/{memberId}.
func (h *Handler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "memberId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "invalid member id")
		return
	}
	if err := h.svc.RemoveMember(r.Context(), c.OrgID, c.UserID, c.Role, id); err != nil {
		writeMemberErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ResendInvite handles POST /v1/orgs/me/members/{memberId}/resend.
func (h *Handler) ResendInvite(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "memberId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "invalid member id")
		return
	}
	m, err := h.svc.ResendInvite(r.Context(), c.OrgID, c.UserID, c.Role, id)
	if err != nil {
		writeMemberErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, m)
}

// TransferOwnership handles POST /v1/orgs/me/transfer-ownership.
func (h *Handler) TransferOwnership(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		UserID      string `json:"user_id"`
		ConfirmName string `json:"confirm_name"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "Invalid JSON body")
		return
	}
	uid, err := uuid.Parse(strings.TrimSpace(req.UserID))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "user_id is required")
		return
	}
	if err := h.svc.TransferOwnership(r.Context(), c.OrgID, c.UserID, c.Role, uid, req.ConfirmName); err != nil {
		writeMemberErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func writeMemberErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "You need an owner or admin account to manage the team.")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "ORG_CONFLICT", "That person is already a member of this organization.")
	case errors.Is(err, ErrPasswordNotAllowed):
		httpx.WriteError(w, http.StatusBadRequest, "ORG_PASSWORD_NOT_ALLOWED", "Invitees set their own password through a one-time link. Do not send a password.")
	case errors.Is(err, ErrLastOwner):
		httpx.WriteError(w, http.StatusConflict, "ORG_LAST_OWNER", "This organization must keep at least one owner.")
	case errors.Is(err, ErrSelfAction):
		httpx.WriteError(w, http.StatusConflict, "ORG_SELF_ACTION", "You cannot disable your own access.")
	case errors.Is(err, ErrOwnerTarget):
		httpx.WriteError(w, http.StatusForbidden, "ORG_OWNER_PROTECTED", "An owner's role can only change through an ownership transfer.")
	case errors.Is(err, ErrInviteNotPending):
		httpx.WriteError(w, http.StatusConflict, "ORG_INVITE_NOT_PENDING", "That invitation is no longer pending.")
	case errors.Is(err, ErrNameMismatch):
		httpx.WriteError(w, http.StatusBadRequest, "ORG_NAME_MISMATCH", "Type the organization's exact name to confirm the transfer.")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "ORG_MEMBER_NOT_FOUND", "Member not found")
	case errors.Is(err, ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update team membership")
	}
}

// ListMemberships handles GET /v1/auth/memberships.
func (h *Handler) ListMemberships(w http.ResponseWriter, r *http.Request) {
	if h.auth == nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "auth service not configured")
		return
	}
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	items, err := h.auth.ListMemberships(r.Context(), c.UserID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list memberships failed")
		return
	}
	if items == nil {
		items = []auth.OrgMembership{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "current_org_id": c.OrgID})
}

// SwitchOrg handles POST /v1/auth/switch-org.
func (h *Handler) SwitchOrg(w http.ResponseWriter, r *http.Request) {
	if h.auth == nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "auth service not configured")
		return
	}
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		OrgID string `json:"org_id"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.OrgID == "" {
		httpx.WriteError(w, http.StatusBadRequest, "AUTH_INVALID_REQUEST", "org_id is required")
		return
	}
	orgID, err := uuid.Parse(req.OrgID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AUTH_INVALID_REQUEST", "invalid org_id")
		return
	}
	pair, err := h.auth.SwitchOrg(r.Context(), c.UserID, orgID, c.Email)
	if err != nil {
		if errors.Is(err, auth.ErrMemberInactive) || errors.Is(err, auth.ErrOrgNotActive) {
			// Missing membership and a non-active org share the client
			// response. The audit reason differs. The row stays on the
			// caller's org; the target id is metadata. ORG_NOT_ACTIVE is
			// not an HTTP code.
			reason := "ORG_NOT_MEMBER"
			if errors.Is(err, auth.ErrOrgNotActive) {
				reason = "ORG_NOT_ACTIVE"
			}
			caller := c.OrgID
			h.auth.RecordAudit(r.Context(), auditlog.Event{
				OrgID:       &caller,
				ActorUserID: &c.UserID,
				Action:      "auth.org_switch",
				Outcome:     auditlog.OutcomeDenied,
				Reason:      reason,
				Metadata:    map[string]any{"from_org_id": c.OrgID, "target_org_id": orgID, "email": c.Email},
			})
			httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Not a member of that organization")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "switch org failed")
		return
	}
	h.auth.RecordAudit(auth.WithResolvedOrg(r.Context(), orgID), auditlog.Event{
		OrgID:       &orgID,
		ActorUserID: &c.UserID,
		Action:      "auth.org_switch",
		Metadata:    map[string]any{"from_org_id": c.OrgID, "email": c.Email},
	})
	// switch-org always mints plat=false. The cookie follows WantsRefreshCookie.
	// The JSON refresh token stays.
	if auth.WantsRefreshCookie(r) {
		auth.SetRefreshCookie(w, r, pair.RefreshToken, h.auth.Tokens().RefreshTTL())
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token":  pair.AccessToken,
		"token_type":    "Bearer",
		"expires_in":    pair.ExpiresIn,
		"refresh_token": pair.RefreshToken,
		"member":        pair.Member,
	})
}
