// Package local reads Syntropy membership for a person Authula has authenticated
// and parses agent access tokens. It does not issue staff sessions. This
// package does not import Authula.
package local

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

// Adapter reads membership and parses agent tokens. It does not mint a staff session.
type Adapter struct {
	svc    *auth.Service
	tokens *auth.TokenService
}

// New builds the local provider. tokens may be nil when svc carries them.
func New(svc *auth.Service, tokens *auth.TokenService) *Adapter {
	if tokens == nil && svc != nil {
		tokens = svc.Tokens()
	}
	return &Adapter{svc: svc, tokens: tokens}
}

// Login does not issue a staff session.
func (a *Adapter) Login(context.Context, identity.LoginCommand) (identity.Session, error) {
	return identity.Session{}, identity.ErrInvalidCredentials
}

// Refresh does not rotate a staff session.
func (a *Adapter) Refresh(context.Context, identity.RefreshCommand) (identity.Session, error) {
	return identity.Session{}, identity.ErrInvalidRefresh
}

// Logout does not revoke a staff refresh token. An empty token succeeds.
func (a *Adapter) Logout(_ context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	return identity.ErrInvalidRefresh
}

// ValidateAccess accepts an agent HS256 access token. Staff member tokens are rejected.
func (a *Adapter) ValidateAccess(_ context.Context, raw string) (identity.Principal, error) {
	if a.tokens == nil {
		return identity.Principal{}, fmt.Errorf("token service not configured")
	}
	claims, err := a.tokens.ParseAccess(raw)
	if err != nil {
		return identity.Principal{}, err
	}
	if claims.Typ != "agent" {
		return identity.Principal{}, identity.ErrInvalidCredentials
	}
	return principalFromClaims(claims), nil
}

// RoleIn is the live membership role. It does not mint a token.
func (a *Adapter) RoleIn(ctx context.Context, userID, orgID uuid.UUID) (string, error) {
	if a == nil || a.svc == nil {
		return "", identity.ErrProviderUnavailable
	}
	role, err := a.svc.MemberRole(ctx, userID, orgID)
	if err != nil {
		return "", fromAuth(err)
	}
	return string(role), nil
}

// SwitchOrganization does not mint a staff token. The dispatcher rebinds an EdDSA session.
func (a *Adapter) SwitchOrganization(context.Context, identity.SwitchCommand) (identity.Session, error) {
	return identity.Session{}, identity.ErrInvalidCredentials
}

// RevokeMembership does not touch a staff session store.
func (a *Adapter) RevokeMembership(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}

// RevokeUser does not touch a staff session store.
func (a *Adapter) RevokeUser(context.Context, uuid.UUID) error {
	return nil
}

// StartStepUp is not a public flow. No grant table is created for it.
func (a *Adapter) StartStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, identity.ErrStepUpUnsupported
}

// VerifyStepUp is not a public flow.
func (a *Adapter) VerifyStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, identity.ErrStepUpUnsupported
}

// UserIDBySubject stays unlinked here. The link table is read by the Authula adapter.
func (a *Adapter) UserIDBySubject(context.Context, string) (uuid.UUID, error) {
	return uuid.Nil, identity.ErrNotLinked
}

// VerifyStaff does not check a staff password. Authula owns that credential.
func (a *Adapter) VerifyStaff(context.Context, identity.LoginCommand) (identity.Principal, error) {
	return identity.Principal{}, identity.ErrInvalidCredentials
}

// Membership loads the Syntropy organization for a user Authula authenticated.
func (a *Adapter) Membership(ctx context.Context, userID uuid.UUID, allowPlat bool) (identity.Principal, error) {
	if a == nil || a.svc == nil {
		return identity.Principal{}, identity.ErrProviderUnavailable
	}
	member, err := a.svc.Membership(ctx, userID, allowPlat)
	if err != nil {
		return identity.Principal{}, fromAuth(err)
	}
	return principalFromMember(member), nil
}

// RecordLogin stamps last_login_at after an Authula sign-in.
func (a *Adapter) RecordLogin(ctx context.Context, userID uuid.UUID) {
	if a == nil || a.svc == nil {
		return
	}
	a.svc.RecordLogin(ctx, userID)
}

func principalFromMember(member auth.MemberInfo) identity.Principal {
	return identity.Principal{
		Provider: identity.ProviderLocal,
		UserID:   member.UserID,
		OrgID:    member.OrgID,
		Role:     string(member.Role),
		Email:    member.Email,
		Typ:      "member",
		Plat:     member.IsPlatformAdmin,
	}
}

func principalFromClaims(c *auth.Claims) identity.Principal {
	p := identity.Principal{
		Provider: identity.ProviderLocal,
		UserID:   c.UserID,
		OrgID:    c.OrgID,
		Role:     string(c.Role),
		Email:    c.Email,
		Typ:      c.Typ,
		Plat:     c.Plat,
		Sup:      c.Sup,
	}
	if c.IssuedAt != nil {
		p.AuthTime = c.IssuedAt.Time
	}
	return p
}

func fromAuth(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, auth.ErrInvalidCredentials):
		return identity.ErrInvalidCredentials
	case errors.Is(err, auth.ErrMFARequired):
		return identity.ErrMFARequired
	case errors.Is(err, auth.ErrMFAInvalid):
		return identity.ErrMFAInvalid
	case errors.Is(err, auth.ErrInvalidRefresh):
		return identity.ErrInvalidRefresh
	case errors.Is(err, auth.ErrOrgNotActive):
		return identity.ErrOrgNotActive
	case errors.Is(err, auth.ErrMemberInactive):
		return identity.ErrMemberInactive
	case errors.Is(err, auth.ErrUserDisabled):
		return identity.ErrUserDisabled
	default:
		return err
	}
}
