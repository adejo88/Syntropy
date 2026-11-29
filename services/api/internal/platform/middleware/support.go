package middleware

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

const supportOrgHeader = "X-Syntropy-Support-Org"

// ApplySupportGrant rewrites a platform session onto a tenant the actor has a
// live support grant for. The Authula session stays the actor. A missing header
// leaves the request unchanged.
func ApplySupportGrant(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := strings.TrimSpace(r.Header.Get(supportOrgHeader))
			if raw == "" {
				next.ServeHTTP(w, r)
				return
			}
			orgID, err := uuid.Parse(raw)
			if err != nil {
				httpx.WriteError(w, http.StatusBadRequest, "SUPPORT_INVALID", "invalid support organization")
				return
			}
			principal, ok := Principal(r.Context())
			if !ok || !principal.Plat || principal.Typ != "member" {
				httpx.WriteError(w, http.StatusForbidden, "SUPPORT_FORBIDDEN", "support access requires a platform session")
				return
			}
			if pool == nil {
				httpx.WriteError(w, http.StatusServiceUnavailable, "AUTH_PROVIDER_UNAVAILABLE", "authentication provider unavailable")
				return
			}
			var grantID uuid.UUID
			err = pool.QueryRow(r.Context(), `
				SELECT id FROM support_grants
				WHERE actor_user_id = $1 AND org_id = $2
				  AND purpose = 'read'
				  AND ended_at IS NULL AND expires_at > now()
				ORDER BY created_at DESC
				LIMIT 1
			`, principal.UserID, orgID).Scan(&grantID)
			if err != nil {
				if err != pgx.ErrNoRows {
					httpx.WriteError(w, http.StatusServiceUnavailable, "AUTH_PROVIDER_UNAVAILABLE", "authentication provider unavailable")
					return
				}
				httpx.WriteError(w, http.StatusForbidden, "SUPPORT_FORBIDDEN", "no live support grant")
				return
			}
			rewritten := *principal
			rewritten.OrgID = orgID
			rewritten.Role = auth.RoleViewer
			rewritten.Plat = false
			rewritten.Sup = true
			ctx := auth.WithClaims(r.Context(), &rewritten)
			ctx = WithResolvedOrg(ctx, orgID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// SupportReadOnly rejects mutations made with a support grant.
func SupportReadOnly() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := Principal(r.Context())
			if ok && principal.Sup && r.Method != http.MethodGet && r.Method != http.MethodHead {
				httpx.WriteError(w, http.StatusForbidden, "SUPPORT_READ_ONLY", "Support access is read-only")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
