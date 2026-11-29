package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/identity"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// Authenticate validates a bearer access token through the identity provider
// and stores the same claims Principal already returns.
func Authenticate(provider identity.Provider) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if provider == nil {
				httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "identity provider not configured")
				return
			}
			h := r.Header.Get("Authorization")
			if h == "" || !strings.HasPrefix(h, "Bearer ") {
				httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Missing or invalid Authorization header")
				return
			}
			raw := strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
			principal, err := provider.ValidateAccess(r.Context(), raw)
			if err != nil {
				if errors.Is(err, identity.ErrProviderUnavailable) {
					httpx.WriteError(w, http.StatusServiceUnavailable, "AUTH_PROVIDER_UNAVAILABLE", "authentication provider unavailable")
					return
				}
				httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Invalid or expired token")
				return
			}
			claims := &auth.Claims{
				UserID:    principal.UserID,
				OrgID:     principal.OrgID,
				Role:      auth.Role(principal.Role),
				Typ:       principal.Typ,
				Email:     principal.Email,
				Plat:      principal.Plat,
				Sup:       principal.Sup,
				SessionID: principal.SessionID,
			}
			ctx := auth.WithClaims(r.Context(), claims)
			ctx = WithResolvedOrg(ctx, claims.OrgID)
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

// ForbidPlat rejects a platform access token on tenant routes. Platform routes
// do not mount this. A support token has plat=false and is not rejected.
func ForbidPlat() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, ok := Principal(r.Context())
			if !ok {
				httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
				return
			}
			if c.Plat {
				httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Platform token cannot call tenant routes")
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
			ctx := r.Context()
			if r.URL.Path == "/v1/platform" || strings.HasPrefix(r.URL.Path, "/v1/platform/") {
				ctx = WithPlatformAdmin(ctx)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// Principal returns member claims if present.
func Principal(ctx context.Context) (*auth.Claims, bool) {
	return auth.ClaimsFrom(ctx)
}

// WithResolvedOrg stores an org chosen by the server after a definer or a JWT.
func WithResolvedOrg(ctx context.Context, orgID uuid.UUID) context.Context {
	return auth.WithResolvedOrg(ctx, orgID)
}

// WithPlatformAdmin marks the syntropy.platform_admin GUC. Call it only for
// /v1/platform/* handlers.
func WithPlatformAdmin(ctx context.Context) context.Context {
	return auth.WithPlatformAdmin(ctx)
}

// PlatformAdmin reports the platform-handler mark.
func PlatformAdmin(ctx context.Context) bool {
	return auth.PlatformAdminFrom(ctx)
}

// OrgID is the server-resolved org, otherwise the JWT org. It is never taken
// from a request body.
func OrgID(ctx context.Context) (uuid.UUID, bool) {
	if id, ok := auth.ResolvedOrg(ctx); ok {
		return id, true
	}
	c, ok := Principal(ctx)
	if !ok || c.OrgID == uuid.Nil {
		return uuid.Nil, false
	}
	return c.OrgID, true
}
