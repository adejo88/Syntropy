package platformbilling

import (
	"context"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

// ClaimParserForTest reads a member token the test already signed and returns
// its claims as an identity Principal. Staff sessions live in Authula, so the
// local adapter no longer accepts member tokens; billing tests only need the
// role and org on the request. It does not mint or store a session.
type ClaimParserForTest struct {
	Tokens *auth.TokenService
}

func (p ClaimParserForTest) ValidateAccess(_ context.Context, raw string) (identity.Principal, error) {
	claims, err := p.Tokens.ParseAccess(raw)
	if err != nil || claims.Typ != "member" {
		return identity.Principal{}, identity.ErrInvalidCredentials
	}
	return identity.Principal{
		UserID: claims.UserID,
		OrgID:  claims.OrgID,
		Role:   string(claims.Role),
		Email:  claims.Email,
		Typ:    claims.Typ,
		Plat:   claims.Plat,
		Sup:    claims.Sup,
	}, nil
}

func (ClaimParserForTest) Login(context.Context, identity.LoginCommand) (identity.Session, error) {
	return identity.Session{}, identity.ErrProviderUnavailable
}
func (ClaimParserForTest) Refresh(context.Context, identity.RefreshCommand) (identity.Session, error) {
	return identity.Session{}, identity.ErrProviderUnavailable
}
func (ClaimParserForTest) Logout(context.Context, string) error {
	return identity.ErrProviderUnavailable
}
func (ClaimParserForTest) SwitchOrganization(context.Context, identity.SwitchCommand) (identity.Session, error) {
	return identity.Session{}, identity.ErrProviderUnavailable
}
func (ClaimParserForTest) RevokeUser(context.Context, uuid.UUID) error {
	return identity.ErrProviderUnavailable
}
func (ClaimParserForTest) RevokeMembership(context.Context, uuid.UUID, uuid.UUID) error {
	return identity.ErrProviderUnavailable
}
func (ClaimParserForTest) StartStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, identity.ErrProviderUnavailable
}
func (ClaimParserForTest) VerifyStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, identity.ErrProviderUnavailable
}
func (ClaimParserForTest) UserIDBySubject(context.Context, string) (uuid.UUID, error) {
	return uuid.Nil, identity.ErrProviderUnavailable
}
