package middleware

import (
	"context"

	"github.com/salanium/syntropy/services/api/internal/auth"
)

// WithPrincipal attaches member claims. Handlers and tests use it.
func WithPrincipal(ctx context.Context, claims *auth.Claims) context.Context {
	return context.WithValue(ctx, principalKey, claims)
}
