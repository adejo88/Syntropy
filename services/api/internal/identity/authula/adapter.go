package authula

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

// Adapter is the Authula identity.Provider.
// Agent and support tokens are not minted here. Those stay on the local HS256 adapter.
type Adapter struct {
	client Client
	links  identity.LinkDirectory
}

// New builds an adapter over a client and the Syntropy link directory.
// A nil client fails closed. The directory is not asked to insert a row.
func New(client Client, links identity.LinkDirectory) *Adapter {
	return &Adapter{client: client, links: links}
}

var _ identity.Provider = (*Adapter)(nil)

// Login checks the password with Authula and resolves the Syntropy user.
// An unlinked subject returns ErrNotLinked and does not insert a link.
func (a *Adapter) Login(ctx context.Context, cmd identity.LoginCommand) (identity.Session, error) {
	if a == nil || a.client == nil {
		return identity.Session{}, identity.ErrProviderUnavailable
	}
	tokens, err := a.client.SignIn(ctx, cmd.Email, cmd.Password, cmd.TOTPCode)
	if err != nil {
		return identity.Session{}, classify(err)
	}
	return a.session(ctx, tokens)
}

// Refresh rotates one Authula refresh token and resolves the same link.
func (a *Adapter) Refresh(ctx context.Context, cmd identity.RefreshCommand) (identity.Session, error) {
	if a == nil || a.client == nil {
		return identity.Session{}, identity.ErrProviderUnavailable
	}
	if cmd.RefreshToken == "" {
		return identity.Session{}, identity.ErrInvalidRefresh
	}
	tokens, err := a.client.Refresh(ctx, cmd.RefreshToken)
	if err != nil {
		return identity.Session{}, classify(err)
	}
	return a.session(ctx, tokens)
}

// Logout revokes one Authula refresh token. An empty token succeeds.
func (a *Adapter) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	if a == nil || a.client == nil {
		return identity.ErrProviderUnavailable
	}
	return classify(a.client.SignOut(ctx, refreshToken))
}

// ValidateAccess checks an EdDSA access token with Authula, then reads the link.
// It does not read an Authula role or organization as a Syntropy membership.
func (a *Adapter) ValidateAccess(ctx context.Context, raw string) (identity.Principal, error) {
	if a == nil || a.client == nil {
		return identity.Principal{}, identity.ErrProviderUnavailable
	}
	actor, err := a.client.Validate(ctx, raw)
	if err != nil {
		return identity.Principal{}, classify(err)
	}
	userID, err := a.userID(ctx, actor.Subject)
	if err != nil {
		return identity.Principal{}, err
	}
	return principal(userID, actor.Email, actor.SessionID, actor.AuthTime), nil
}

// SwitchOrganization is a Syntropy membership change. This adapter refuses it.
func (a *Adapter) SwitchOrganization(context.Context, identity.SwitchCommand) (identity.Session, error) {
	return identity.Session{}, errLocalMembership
}

// RevokeUser does not delete Authula sessions in this phase.
func (a *Adapter) RevokeUser(context.Context, uuid.UUID) error {
	return errRevokeLater
}

// RevokeMembership does not delete Authula sessions in this phase.
func (a *Adapter) RevokeMembership(context.Context, uuid.UUID, uuid.UUID) error {
	return errRevokeLater
}

// StartStepUp is not a public flow.
func (a *Adapter) StartStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, identity.ErrStepUpUnsupported
}

// VerifyStepUp is not a public flow.
func (a *Adapter) VerifyStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, identity.ErrStepUpUnsupported
}

// UserIDBySubject reads identity_links. It does not call Authula.
func (a *Adapter) UserIDBySubject(ctx context.Context, subject string) (uuid.UUID, error) {
	if a == nil {
		return uuid.Nil, identity.ErrProviderUnavailable
	}
	return a.userID(ctx, subject)
}

func (a *Adapter) session(ctx context.Context, tokens Tokens) (identity.Session, error) {
	userID, err := a.userID(ctx, tokens.Subject)
	if err != nil {
		return identity.Session{}, err
	}
	return identity.Session{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		ExpiresIn:    tokens.ExpiresIn,
		Principal:    principal(userID, tokens.Email, tokens.SessionID, tokens.AuthTime),
	}, nil
}

func (a *Adapter) userID(ctx context.Context, subject string) (uuid.UUID, error) {
	if a.links == nil {
		return uuid.Nil, identity.ErrNotLinked
	}
	return a.links.UserID(ctx, subject)
}

func principal(userID uuid.UUID, email, sessionID string, authTime time.Time) identity.Principal {
	return identity.Principal{
		Provider:  identity.ProviderAuthula,
		UserID:    userID,
		Email:     email,
		Typ:       "member",
		SessionID: sessionID,
		AuthTime:  authTime,
	}
}

var (
	errLocalMembership = errors.New("organization switch stays on the local provider")
	errRevokeLater     = errors.New("authula session revoke is not available")
)
