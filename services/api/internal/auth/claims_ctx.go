package auth

import "context"

// The principal context key lives here rather than in platform/middleware so
// the auth package (its handlers need the principal for audit attribution)
// can read claims without importing middleware, which imports this package.

type principalKeyType struct{}

var principalKey principalKeyType

// WithClaims attaches parsed access-token claims to ctx.
// middleware.Authenticate sets it; middleware.WithPrincipal delegates here
// for handlers and tests.
func WithClaims(ctx context.Context, claims *Claims) context.Context {
	return context.WithValue(ctx, principalKey, claims)
}

// ClaimsFrom returns the authenticated principal's claims, if present.
func ClaimsFrom(ctx context.Context) (*Claims, bool) {
	c, ok := ctx.Value(principalKey).(*Claims)
	return c, ok
}
