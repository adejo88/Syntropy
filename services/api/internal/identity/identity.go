// Package identity is the staff authentication boundary.
//
// A person has one identity. Authula names that person and mints the session.
// This package does not store a password, a TOTP secret, or a refresh token,
// and it does not decide tenant membership or permissions. Those stay in
// PostgreSQL (users, org_members, and the role checks on each request). The
// local adapter parses agent tokens and reads membership. This package does
// not import the Authula module.
package identity

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ProviderName is the store that authenticated a person.
type ProviderName string

const (
	// ProviderLocal names an agent credential parsed by the local adapter.
	ProviderLocal ProviderName = "local"
	// ProviderAuthula names a session the Authula adapter minted. Authula is the
	// only staff session provider.
	ProviderAuthula ProviderName = "authula"
)

// DirectoryUser is a Syntropy user found by email. The lookup does not check
// a password. LocalTOTP is unused. Staff authenticators live in Authula.
type DirectoryUser struct {
	ID        uuid.UUID
	LocalTOTP bool
}

// UserDirectory reads users by email. An unknown email is ErrNotLinked.
type UserDirectory interface {
	Find(ctx context.Context, email string) (DirectoryUser, error)
}

var (
	ErrInvalidCredentials  = errors.New("invalid credentials")
	ErrMFARequired         = errors.New("mfa code required")
	ErrMFAInvalid          = errors.New("mfa code invalid")
	ErrInvalidRefresh      = errors.New("invalid refresh token")
	ErrOrgNotActive        = errors.New("organization not active")
	ErrMemberInactive      = errors.New("member inactive")
	ErrUserDisabled        = errors.New("user disabled")
	ErrNotLinked           = errors.New("identity subject is not linked")
	ErrStepUpUnsupported   = errors.New("step-up is not available")
	ErrProviderUnavailable = errors.New("identity provider unavailable")
)

// Principal is who authenticated. Role, Plat, and Sup echo the access token
// so existing checks can keep reading them. They are not a permission decision.
type Principal struct {
	Provider  ProviderName
	UserID    uuid.UUID
	OrgID     uuid.UUID
	Role      string
	Email     string
	Typ       string // member | agent
	Plat      bool
	Sup       bool
	SessionID string // Authula session id. Empty on an agent token.
	AuthTime  time.Time
}

// Session is an access and refresh pair plus the principal those tokens carry.
type Session struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
	Principal    Principal
}

// LoginCommand is a staff email and password sign-in.
type LoginCommand struct {
	Email     string
	Password  string
	TOTPCode  string
	AllowPlat bool
}

// RefreshCommand rotates one refresh token.
type RefreshCommand struct {
	RefreshToken string
	AllowPlat    bool
}

// SwitchCommand asks for a session in another organization the person belongs to.
// SessionID and AccessToken identify an EdDSA session. That session keeps its
// access token. Plat stays false.
type SwitchCommand struct {
	UserID      uuid.UUID
	OrgID       uuid.UUID
	Email       string
	SessionID   string
	AccessToken string
}

// StepUpCommand is an action-bound authenticator check. No route calls it yet.
type StepUpCommand struct {
	UserID   uuid.UUID
	Action   string
	TargetID string
	TOTPCode string
}

// StepUp is a short grant. The local adapter does not issue one.
type StepUp struct {
	ID        uuid.UUID
	ExpiresAt time.Time
}

// Provider checks an Authula staff session and reads Syntropy membership.
// Agent PIN login stays on the auth package.
type Provider interface {
	Login(ctx context.Context, cmd LoginCommand) (Session, error)
	Refresh(ctx context.Context, cmd RefreshCommand) (Session, error)
	Logout(ctx context.Context, refreshToken string) error
	ValidateAccess(ctx context.Context, raw string) (Principal, error)
	SwitchOrganization(ctx context.Context, cmd SwitchCommand) (Session, error)
	RevokeUser(ctx context.Context, userID uuid.UUID) error
	RevokeMembership(ctx context.Context, userID, orgID uuid.UUID) error
	StartStepUp(ctx context.Context, cmd StepUpCommand) (StepUp, error)
	VerifyStepUp(ctx context.Context, cmd StepUpCommand) (StepUp, error)
	UserIDBySubject(ctx context.Context, subject string) (uuid.UUID, error)
}
