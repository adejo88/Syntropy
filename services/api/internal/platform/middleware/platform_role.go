package middleware

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// Platform roles (PRD v2.1.0 FR-51). support is read-only.
const (
	PlatformRoleSuperadmin = "superadmin"
	PlatformRoleSupport    = "support"
)

type platformRoleKey struct{}

// PlatformRoleLookup returns the live platform role for userID, or "" when the
// user is not an active platform admin.
type PlatformRoleLookup func(ctx context.Context, userID uuid.UUID) (string, error)

// DBPlatformRoleLookup reads the role through syntropy_platform_live_role.
func DBPlatformRoleLookup(pool *pgxpool.Pool) PlatformRoleLookup {
	return func(ctx context.Context, userID uuid.UUID) (string, error) {
		var role *string
		if err := pool.QueryRow(ctx, `SELECT syntropy_platform_live_role($1)`, userID).Scan(&role); err != nil {
			return "", err
		}
		if role == nil {
			return "", nil
		}
		return *role, nil
	}
}

// RequireLivePlatformRole re-checks the platform flag and reads the role on
// every request (SEC-1). A lookup error fails closed with 503. Mount it after
// Authenticate and RequirePlatformAdmin.
func RequireLivePlatformRole(lookup PlatformRoleLookup) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, ok := Principal(r.Context())
			if !ok {
				httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
				return
			}
			role, err := lookup(r.Context(), c.UserID)
			if err != nil {
				slog.Error("platform admin recheck", "error", err)
				httpx.WriteError(w, http.StatusServiceUnavailable, "PLATFORM_CHECK_FAILED", "Could not verify platform admin")
				return
			}
			if role != PlatformRoleSuperadmin && role != PlatformRoleSupport {
				httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Platform admin required")
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), platformRoleKey{}, role)))
		})
	}
}

// PlatformRole is the role set by RequireLivePlatformRole, or "".
func PlatformRole(ctx context.Context) string {
	role, _ := ctx.Value(platformRoleKey{}).(string)
	return role
}

// WithPlatformRole stores a role. Tests and RequireLivePlatformRole use it.
func WithPlatformRole(ctx context.Context, role string) context.Context {
	return context.WithValue(ctx, platformRoleKey{}, role)
}

// RequirePlatformRole allows only the listed roles. Mount it on write routes
// after RequireLivePlatformRole. The denial is logged for the audit trail by
// the handler layer through the denied callback when one is given.
func RequirePlatformRole(denied func(r *http.Request, role string), roles ...string) func(http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, role := range roles {
		allowed[role] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role := PlatformRole(r.Context())
			if !allowed[role] {
				if denied != nil {
					denied(r, role)
				}
				httpx.WriteError(w, http.StatusForbidden, "PLATFORM_ROLE_FORBIDDEN", "Your platform role cannot do this")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
