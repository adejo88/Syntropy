package orgs

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Handler serves org routes.
type Handler struct {
	svc *Service
}

// NewHandler constructs org Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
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
		Email    string    `json:"email"`
		Role     auth.Role `json:"role"`
		Password string    `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ORG_INVALID_REQUEST", "Invalid JSON body")
		return
	}
	m, err := h.svc.InviteMember(r.Context(), c.OrgID, c.UserID, c.Role, req.Email, req.Role, req.Password)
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
