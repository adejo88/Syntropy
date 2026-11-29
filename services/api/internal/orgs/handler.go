package orgs

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/identity"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
	"github.com/salanium/syntropy/services/api/internal/privacy"
)

// Handler serves org routes.
type Handler struct {
	svc  *Service
	auth *auth.Service
	idp  identity.Provider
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

// WithIdentity routes organization switch through the identity provider.
// Audit and the refresh-cookie lifetime stay on the auth service.
func (h *Handler) WithIdentity(p identity.Provider) *Handler {
	h.idp = p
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
	items, err := h.svc.ListMembers(r.Context(), c.OrgID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list members")
		return
	}
	if items == nil {
		items = []Member{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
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
		switch {
		case errors.Is(err, ErrForbidden):
			httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		case errors.Is(err, ErrConflict):
			httpx.WriteError(w, http.StatusConflict, "ORG_CONFLICT", "Member already exists")
		case errors.Is(err, ErrInvalidInput):
			httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", err.Error())
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to invite member")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, m)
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
	access, refresh, expires, member, err := h.switchSession(r, *c, orgID)
	if err != nil {
		if reason, denied := switchDenied(err); denied {
			// Missing membership and a non-active org share the client
			// response. The audit reason differs. The row stays on the
			// caller's org; the target id is metadata. ORG_NOT_ACTIVE is
			// not an HTTP code.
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
	// switch-org always mints plat=false. An EdDSA switch keeps the current
	// access token and does not replace the refresh cookie with an empty value.
	body := map[string]any{
		"access_token": access,
		"token_type":   "Bearer",
		"expires_in":   expires,
		"member":       member,
	}
	if refresh != "" {
		if auth.WantsRefreshCookie(r) {
			auth.SetRefreshCookie(w, r, refresh, h.auth.Tokens().RefreshTTL())
		}
		body["refresh_token"] = refresh
	}
	httpx.WriteJSON(w, http.StatusOK, body)
}

func (h *Handler) switchSession(r *http.Request, c auth.Claims, orgID uuid.UUID) (string, string, int, auth.MemberInfo, error) {
	if h.idp != nil {
		sess, err := h.idp.SwitchOrganization(r.Context(), identity.SwitchCommand{
			UserID:      c.UserID,
			OrgID:       orgID,
			Email:       c.Email,
			SessionID:   c.SessionID,
			AccessToken: bearerToken(r),
		})
		if err != nil {
			return "", "", 0, auth.MemberInfo{}, err
		}
		return sess.AccessToken, sess.RefreshToken, sess.ExpiresIn, auth.MemberInfo{
			UserID:          sess.Principal.UserID,
			OrgID:           sess.Principal.OrgID,
			Role:            auth.Role(sess.Principal.Role),
			Email:           sess.Principal.Email,
			IsPlatformAdmin: sess.Principal.Plat,
		}, nil
	}
	return "", "", 0, auth.MemberInfo{}, identity.ErrProviderUnavailable
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(h, prefix) {
		return ""
	}
	return strings.TrimSpace(h[len(prefix):])
}

func switchDenied(err error) (string, bool) {
	switch {
	case errors.Is(err, identity.ErrOrgNotActive), errors.Is(err, auth.ErrOrgNotActive):
		return "ORG_NOT_ACTIVE", true
	case errors.Is(err, identity.ErrMemberInactive), errors.Is(err, auth.ErrMemberInactive):
		return "ORG_NOT_MEMBER", true
	default:
		return "", false
	}
}
