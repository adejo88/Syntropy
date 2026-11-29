package identity

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// ActorKind distinguishes non-staff human identities. These values are token
// routing hints only; Syntropy resolves the corresponding live actor record.
type ActorKind string

const (
	ActorSubscriber ActorKind = "subscriber"
	ActorAgent      ActorKind = "agent"
)

// ActorCommand names a tenant-scoped phone credential. ActorID is the Syntropy
// customer account or agent id and is never used as proof of ownership.
type ActorCommand struct {
	Kind        ActorKind
	TenantID    uuid.UUID
	ActorID     uuid.UUID
	Phone       string
	Secret      string
	DeviceLabel string
	IPAddress   string
}

// ActorSession contains only credentials needed by the relevant client. Agent
// sessions have an access token and no refresh token. Subscriber sessions have
// an opaque cookie value backed by an Authula session.
type ActorSession struct {
	Subject     string
	Kind        ActorKind
	TenantID    uuid.UUID
	SessionID   string
	AccessToken string
	CookieToken string
	ExpiresIn   int
	ExpiresAt   time.Time
}

// ActorProvider owns non-staff human credentials and authentication sessions.
// migrate is true only after the caller verified the legacy credential. A
// normal registration or agent creation passes false and cannot replace an
// existing provider credential.
type ActorProvider interface {
	ProvisionActor(ctx context.Context, cmd ActorCommand, migrate bool) (string, error)
	CheckActor(ctx context.Context, cmd ActorCommand) (string, error)
	LoginActor(ctx context.Context, cmd ActorCommand) (ActorSession, error)
	ValidateActorCookie(ctx context.Context, raw string) (ActorSession, error)
	ReplaceActorSecret(ctx context.Context, cmd ActorCommand) error
	RevokeActor(ctx context.Context, subject, sessionID string, all bool) error
}

// ActorLink identifies one active tenant-owned actor linked to Authula.
type ActorLink struct {
	Kind     ActorKind
	TenantID uuid.UUID
	ActorID  uuid.UUID
	Subject  string
}

// ActorLinkDirectory resolves provider subjects through Syntropy-owned links.
// ResolveActor also checks the live actor and tenant status.
type ActorLinkDirectory interface {
	ActorSubject(ctx context.Context, kind ActorKind, tenantID, actorID uuid.UUID) (string, error)
	ResolveActor(ctx context.Context, kind ActorKind, subject string) (ActorLink, error)
}
