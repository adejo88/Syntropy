package platformadmin

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

type confirmBody struct {
	ConfirmName string `json:"confirm_name"`
	Confirm     string `json:"confirm,omitempty"`
}

// ListOrgs handles GET /v1/platform/orgs.
func (h *Handler) ListOrgs(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	orgs, err := h.svc.List(r.Context())
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"organizations": orgs})
}

// GetOrg handles GET /v1/platform/orgs/{orgId}.
func (h *Handler) GetOrg(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	orgID, ok := pathOrg(w, r)
	if !ok {
		return
	}
	org, err := h.svc.Get(r.Context(), orgID)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, org)
}

// GetSubscription handles GET /v1/platform/orgs/{orgId}/subscription.
func (h *Handler) GetSubscription(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	orgID, ok := pathOrg(w, r)
	if !ok {
		return
	}
	sub, err := h.svc.Subscription(r.Context(), orgID)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sub)
}

// ListPlans handles GET /v1/platform/plans.
func (h *Handler) ListPlans(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	plans, err := h.svc.ListPlans(r.Context())
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"plans": plans})
}

// Suspend handles POST /v1/platform/orgs/{orgId}/suspend.
func (h *Handler) Suspend(w http.ResponseWriter, r *http.Request) {
	h.changeStatus(w, r, "suspended")
}

// Restore handles POST /v1/platform/orgs/{orgId}/restore.
func (h *Handler) Restore(w http.ResponseWriter, r *http.Request) {
	h.changeStatus(w, r, "active")
}

// Delete handles POST /v1/platform/orgs/{orgId}/delete.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	h.changeStatus(w, r, "deleted")
}

func (h *Handler) changeStatus(w http.ResponseWriter, r *http.Request, status string) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	orgID, ok := pathOrg(w, r)
	if !ok {
		return
	}
	if status != "active" && orgID == protectedOrgID {
		httpx.WriteError(w, http.StatusConflict, "LIVE_ORG_PROTECTED", "This organization cannot be suspended or deleted")
		return
	}
	var body confirmBody
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid json")
		return
	}
	if body.ConfirmName == "" {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "confirm_name is required")
		return
	}
	if err := h.svc.SetStatus(r.Context(), actor.UserID, orgID, status, body.ConfirmName, body.Confirm); err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "status": status})
}

// StartSupport handles POST /v1/platform/orgs/{orgId}/support-session.
func (h *Handler) StartSupport(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	orgID, ok := pathOrg(w, r)
	if !ok {
		return
	}
	token, exp, err := h.svc.StartSupport(r.Context(), actor.UserID, orgID, actor.Email)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token": token,
		"expires_in":   int(time.Until(exp).Seconds()),
		"token_type":   "Bearer",
	})
}

// EndSupport handles POST /v1/platform/orgs/{orgId}/support-session/end.
func (h *Handler) EndSupport(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	orgID, ok := pathOrg(w, r)
	if !ok {
		return
	}
	if err := h.svc.EndSupport(r.Context(), actor.UserID, orgID); err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// Export handles POST /v1/platform/orgs/{orgId}/export.
func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	orgID, ok := pathOrg(w, r)
	if !ok {
		return
	}
	if orgID == protectedOrgID {
		httpx.WriteError(w, http.StatusConflict, "LIVE_ORG_PROTECTED", "This organization cannot be exported")
		return
	}
	id, err := h.svc.Export(r.Context(), actor.UserID, orgID)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"export_id": id})
}

// DownloadExport handles GET /v1/platform/orgs/{orgId}/exports/{exportId}.
// The row is deleted only after the body has been fully written.
func (h *Handler) DownloadExport(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	orgID, ok := pathOrg(w, r)
	if !ok {
		return
	}
	exportID, err := uuid.Parse(chi.URLParam(r, "exportId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid export id")
		return
	}
	payload, err := h.svc.ReadExport(r.Context(), orgID, exportID)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="org-export.json.gz"`)
	n, err := w.Write(payload)
	if err != nil || n != len(payload) {
		slog.Error("platform export download incomplete", "org_id", orgID, "export_id", exportID)
		return
	}
	if err := h.svc.ConsumeExport(r.Context(), actor.UserID, orgID, exportID); err != nil {
		slog.Error("platform export consume", "error", err, "org_id", orgID, "export_id", exportID)
	}
}

// GrantAdmin handles POST /v1/platform/admins.
func (h *Handler) GrantAdmin(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	var body struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid json")
		return
	}
	if body.Role == "" {
		body.Role = middleware.PlatformRoleSupport
	}
	if body.Role != middleware.PlatformRoleSuperadmin && body.Role != middleware.PlatformRoleSupport {
		writeOrgErr(w, ErrInvalidRole)
		return
	}
	userID, err := h.svc.GrantAdmin(r.Context(), actor.UserID, body.Email)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	if err := h.svc.SetRole(r.Context(), actor.UserID, userID, body.Role); err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"user_id":           userID,
		"is_platform_admin": true,
		"role":              body.Role,
	})
}

// RevokeAdmin handles POST /v1/platform/admins/{userId}/revoke.
func (h *Handler) RevokeAdmin(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	userID, err := uuid.Parse(chi.URLParam(r, "userId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid user id")
		return
	}
	if last, err := h.svc.lastSuperadmin(r.Context(), userID); err != nil {
		writeOrgErr(w, err)
		return
	} else if last {
		writeOrgErr(w, ErrLastSuperadmin)
		return
	}
	if err := h.svc.RevokeAdmin(r.Context(), actor.UserID, userID); err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) principal(w http.ResponseWriter, r *http.Request) (*auth.Claims, bool) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return nil, false
	}
	return c, true
}

func pathOrg(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "orgId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid organization id")
		return uuid.Nil, false
	}
	return id, true
}

// Undelete handles POST /v1/platform/orgs/{orgId}/undelete.
func (h *Handler) Undelete(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	orgID, ok := pathOrg(w, r)
	if !ok {
		return
	}
	var body confirmBody
	if err := httpx.DecodeJSON(r, &body); err != nil || body.ConfirmName == "" {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "confirm_name is required")
		return
	}
	org, err := h.svc.Undelete(r.Context(), actor.UserID, orgID, body.ConfirmName)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, org)
}

func writeOrgErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrOrgPurged):
		httpx.WriteError(w, http.StatusGone, "ORG_PURGED", "Organization data was purged and cannot be restored")
	case errors.Is(err, ErrOrgDeleted):
		httpx.WriteError(w, http.StatusConflict, "ORG_DELETED", "Organization is deleted; use undelete")
	case errors.Is(err, ErrNotDeleted):
		httpx.WriteError(w, http.StatusConflict, "ORG_NOT_DELETED", "Organization is not deleted")
	case errors.Is(err, ErrUndeleteWindow):
		httpx.WriteError(w, http.StatusConflict, "RESTORE_WINDOW_CLOSED", "The 30-day restore window has ended")
	case errors.Is(err, ErrExportNotFound):
		httpx.WriteError(w, http.StatusNotFound, "EXPORT_NOT_FOUND", "Export not found")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "ORG_NOT_FOUND", "Organization not found")
	case errors.Is(err, ErrNoSubscription):
		httpx.WriteError(w, http.StatusNotFound, "SUBSCRIPTION_NOT_FOUND", "Subscription not found")
	case errors.Is(err, ErrNameMismatch):
		httpx.WriteError(w, http.StatusConflict, "ORG_NAME_MISMATCH", "Organization name does not match")
	case errors.Is(err, ErrLiveOrg):
		httpx.WriteError(w, http.StatusConflict, "LIVE_ORG_PROTECTED", "This organization cannot be suspended, deleted, or exported")
	case errors.Is(err, ErrConfirm):
		httpx.WriteError(w, http.StatusConflict, "CONFIRM_DELETE_REQUIRED", `confirm must be "delete"`)
	case errors.Is(err, ErrUserNotFound):
		httpx.WriteError(w, http.StatusNotFound, "USER_NOT_FOUND", "User not found")
	case errors.Is(err, ErrNotAdmin):
		httpx.WriteError(w, http.StatusNotFound, "PLATFORM_ADMIN_NOT_FOUND", "User is not a platform administrator")
	case errors.Is(err, ErrUserNotActive):
		httpx.WriteError(w, http.StatusConflict, "USER_NOT_ACTIVE", "User is not active")
	case errors.Is(err, ErrNoMembership):
		httpx.WriteError(w, http.StatusConflict, "MEMBERSHIP_REQUIRED", "User has no active membership")
	case errors.Is(err, ErrLastAdmin):
		httpx.WriteError(w, http.StatusConflict, "LAST_PLATFORM_ADMIN", "At least one platform administrator must remain")
	case errors.Is(err, ErrLastSuperadmin):
		httpx.WriteError(w, http.StatusConflict, "LAST_SUPERADMIN", "At least one superadmin must remain")
	case errors.Is(err, ErrInvalidRole):
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_ROLE", `role must be "superadmin" or "support"`)
	case errors.Is(err, ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "email is required")
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Platform admin required")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Platform request failed")
	}
}
