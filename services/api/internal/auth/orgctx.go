package auth

import (
	"context"

	"github.com/google/uuid"
)

type resolvedOrgKey struct{}
type platformAdminKey struct{}

// WithResolvedOrg marks the org a definer or a verified JWT just established.
// A client body field is not a source for this value.
func WithResolvedOrg(ctx context.Context, orgID uuid.UUID) context.Context {
	if orgID == uuid.Nil {
		return ctx
	}
	return context.WithValue(ctx, resolvedOrgKey{}, orgID)
}

// ResolvedOrg is the org set by WithResolvedOrg.
func ResolvedOrg(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(resolvedOrgKey{}).(uuid.UUID)
	if !ok || id == uuid.Nil {
		return uuid.Nil, false
	}
	return id, true
}

// WithPlatformAdmin marks a /v1/platform/* handler. A plat claim on any other
// route does not set this.
func WithPlatformAdmin(ctx context.Context) context.Context {
	return context.WithValue(ctx, platformAdminKey{}, true)
}

// PlatformAdminFrom reports whether this context is a platform handler.
func PlatformAdminFrom(ctx context.Context) bool {
	v, _ := ctx.Value(platformAdminKey{}).(bool)
	return v
}
