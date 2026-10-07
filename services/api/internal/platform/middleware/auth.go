package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

type principalKeyType struct{}

var principalKey principalKeyType

// Authenticate validates Bearer access JWT and stores Claims on the context.
func Authenticate(tokens *auth.TokenService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			if h == "" || !strings.HasPrefix(h, "Bearer ") {
				httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Missing or invalid Authorization header")
				return
			}
			raw := strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
			claims, err := tokens.ParseAccess(raw)
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Invalid or expired token")
				return
			}
			ctx := context.WithValue(r.Context(), principalKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireTyp allows only listed JWT typ values (member | agent).
func RequireTyp(types ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(types))
	for _, t := range types {
		allowed[t] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, ok := Principal(r.Context())
			if !ok {
				httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
				return
			}
			if _, ok := allowed[c.Typ]; !ok {
				httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Wrong principal type")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireRoles allows only listed member roles.
func RequireRoles(roles ...auth.Role) func(http.Handler) http.Handler {
	allowed := make(map[auth.Role]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, ok := Principal(r.Context())
			if !ok {
				httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
				return
			}
			if _, ok := allowed[c.Role]; !ok {
				httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequirePlatformAdmin allows only member tokens whose plat claim is set. The
// claim is minted only from users.is_platform_admin, so a stolen org-owner
// token carries no platform authority; tokens predating the claim fail closed.
func RequirePlatformAdmin() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, ok := Principal(r.Context())
			if !ok {
				httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
				return
			}
			if c.Typ != "member" || !c.Plat {
				httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Platform admin required")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Principal returns member claims if present.
func Principal(ctx context.Context) (*auth.Claims, bool) {
	c, ok := ctx.Value(principalKey).(*auth.Claims)
	return c, ok
}

// OrgID is a convenience accessor.
func OrgID(ctx context.Context) (uuid.UUID, bool) {
	c, ok := Principal(ctx)
	if !ok {
		return uuid.Nil, false
	}
	return c.OrgID, true
}
