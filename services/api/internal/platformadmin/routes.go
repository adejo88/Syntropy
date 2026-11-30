package platformadmin

import (
	"github.com/go-chi/chi/v5"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Mount registers the console routes. The caller has already mounted
// Authenticate, RequireTyp("member"), RequirePlatformAdmin and
// RequireLivePlatformRole. Reads are open to support and superadmin; every
// write needs superadmin (FR-51).
func (h *Handler) Mount(r chi.Router) {
	r.Get("/platform/me", h.Me)
	r.Get("/platform/stats", h.Stats)
	r.Get("/platform/orgs", h.ListOrgs)
	r.Get("/platform/orgs/{orgId}", h.GetOrg)
	r.Get("/platform/orgs/{orgId}/subscription", h.GetSubscription)
	r.Get("/platform/orgs/{orgId}/usage", h.OrgUsage)
	r.Get("/platform/orgs/{orgId}/members", h.OrgMembers)
	r.Get("/platform/plans", h.ListPlans)
	r.Get("/platform/analytics/revenue", h.GetRevenueAnalytics)
	r.Get("/platform/routers", h.ListRouters)
	r.Get("/platform/routers/{routerId}", h.GetRouter)
	r.Get("/platform/users", h.SearchUsers)
	r.Get("/platform/users/{userId}", h.GetUser)
	r.Get("/platform/audit-logs", h.ListAudit)
	r.Get("/platform/audit-logs/verify", h.VerifyAudit)
	r.Get("/platform/admins", h.ListAdmins)
	r.Get("/platform/emails", h.ListEmails)
	r.Get("/platform/health", h.Health)
	r.Get("/platform/registrations", h.ListRegistrations)
	r.Get("/platform/registrations/counts", h.RegistrationCounts)
	r.Get("/platform/registrations/{registrationId}", h.GetRegistration)
	// Self-service MFA for any platform role.
	r.Get("/platform/mfa", h.MFAStatus)
	r.Post("/platform/mfa/enroll", h.MFAEnroll)
	r.Post("/platform/mfa/confirm", h.MFAConfirm)
	r.Post("/platform/mfa/disable", h.MFADisable)

	r.Group(func(r chi.Router) {
		r.Use(middleware.RequirePlatformRole(h.RoleDenied, middleware.PlatformRoleSuperadmin))
		r.Post("/platform/orgs", h.CreateOrg)
		r.Post("/platform/registrations/{registrationId}/approve", h.ApproveRegistration)
		r.Post("/platform/registrations/{registrationId}/reject", h.RejectRegistration)
		r.Patch("/platform/orgs/{orgId}", h.UpdateOrg)
		r.Post("/platform/orgs/{orgId}/owner", h.TransferOwner)
		r.Post("/platform/orgs/{orgId}/subscription/extend", h.ExtendTrial)
		r.Post("/platform/orgs/{orgId}/subscription/comp", h.Comp)
		r.Post("/platform/orgs/{orgId}/suspend", h.Suspend)
		r.Post("/platform/orgs/{orgId}/restore", h.Restore)
		r.Post("/platform/orgs/{orgId}/delete", h.Delete)
		r.Post("/platform/orgs/{orgId}/undelete", h.Undelete)
		r.Post("/platform/orgs/{orgId}/support-session", h.StartSupport)
		r.Post("/platform/orgs/{orgId}/support-session/end", h.EndSupport)
		r.Post("/platform/orgs/{orgId}/export", h.Export)
		r.Get("/platform/orgs/{orgId}/exports/{exportId}", h.DownloadExport)
		r.Put("/platform/orgs/{orgId}/limits", h.SetLimits)
		r.Delete("/platform/orgs/{orgId}/limits", h.ClearLimits)
		r.Post("/platform/users/{userId}/lock", h.LockUser)
		r.Post("/platform/users/{userId}/unlock", h.UnlockUser)
		r.Post("/platform/users/{userId}/password-reset", h.PasswordReset)
		r.Post("/platform/users/{userId}/sessions/revoke", h.RevokeSessions)
		r.Post("/platform/plans", h.CreatePlan)
		r.Patch("/platform/plans/{planId}", h.UpdatePlan)
		r.Delete("/platform/plans/{planId}", h.DeletePlan)
		r.Post("/platform/admins", h.GrantAdmin)
		r.Patch("/platform/admins/{userId}", h.SetAdminRole)
		r.Post("/platform/admins/{userId}/revoke", h.RevokeAdmin)
		r.Post("/platform/admins/{userId}/mfa/reset", h.ResetAdminMFA)
	})
}
