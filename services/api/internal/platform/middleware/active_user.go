package middleware

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// ActiveUserLookup reports whether a user may still act.
type ActiveUserLookup func(ctx context.Context, userID uuid.UUID) (bool, error)

// DBActiveUserLookup reads users.status.
func DBActiveUserLookup(pool *pgxpool.Pool) ActiveUserLookup {
	return func(ctx context.Context, userID uuid.UUID) (bool, error) {
		var ok bool
		err := pool.QueryRow(ctx, `SELECT COALESCE((SELECT status = 'active' FROM users WHERE id = $1), false)`, userID).Scan(&ok)
		return ok, err
	}
}

// RequireActiveUser refuses a still-valid access token whose user was locked
// (FR-54), so a lock takes effect on the next request, not at token expiry.
func RequireActiveUser(lookup ActiveUserLookup) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, ok := Principal(r.Context())
			if !ok {
				httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
				return
			}
			active, err := lookup(r.Context(), c.UserID)
			if err != nil {
				httpx.WriteError(w, http.StatusServiceUnavailable, "AUTH_CHECK_UNAVAILABLE", "Could not verify the account")
				return
			}
			if !active {
				httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Account is locked")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
