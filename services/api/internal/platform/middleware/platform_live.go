package middleware

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// PlatformAdminLookup reports whether userID is still an active platform admin.
type PlatformAdminLookup func(ctx context.Context, userID uuid.UUID) (bool, error)

// DBPlatformAdminLookup reads users.is_platform_admin and users.status. users
// has no RLS, so this works as syntropy_app without org context.
func DBPlatformAdminLookup(pool *pgxpool.Pool) PlatformAdminLookup {
	return func(ctx context.Context, userID uuid.UUID) (bool, error) {
		var ok bool
		err := pool.QueryRow(ctx, `
			SELECT COALESCE((SELECT is_platform_admin AND status = 'active' FROM users WHERE id = $1), false)
		`, userID).Scan(&ok)
		return ok, err
	}
}

// RequireLivePlatformAdmin re-checks the plat claim against the database on
// every platform request. Without it a revoked or disabled platform admin
// keeps full console access until the access token expires. Mount it after
// Authenticate and RequirePlatformAdmin.
func RequireLivePlatformAdmin(lookup PlatformAdminLookup) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, ok := Principal(r.Context())
			if !ok {
				httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
				return
			}
			live, err := lookup(r.Context(), c.UserID)
			if err != nil {
				slog.Error("platform admin recheck", "error", err)
				httpx.WriteError(w, http.StatusServiceUnavailable, "PLATFORM_CHECK_FAILED", "Could not verify platform admin")
				return
			}
			if !live {
				httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Platform admin required")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
