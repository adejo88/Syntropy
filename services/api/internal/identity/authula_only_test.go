package identity

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestAuthulaOnlyNeverFallsBackToLocalStaff(t *testing.T) {
	local := &stubProvider{session: Session{AccessToken: "legacy-access"}}
	authula := &stubProvider{session: Session{AccessToken: "authula-access"}}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, AuthulaOnly: true,
		Users: &memUsers{}, Links: &memLinks{},
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	ctx := context.Background()
	if _, err := d.Login(ctx, LoginCommand{Email: "unknown@example.com", Password: "secret"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown staff error %v", err)
	}
	if local.loginN != 0 || authula.loginN != 0 {
		t.Fatalf("legacy fallback local=%d authula=%d", local.loginN, authula.loginN)
	}

	authula.refreshErr = ErrInvalidRefresh
	if _, err := d.Refresh(ctx, RefreshCommand{RefreshToken: "legacy-refresh"}); !errors.Is(err, ErrInvalidRefresh) {
		t.Fatalf("legacy refresh error %v", err)
	}
	if local.refreshN != 0 {
		t.Fatal("legacy refresh reached the local provider")
	}
	if _, err := d.SwitchOrganization(ctx, SwitchCommand{AccessToken: "legacy-access"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("legacy switch error %v", err)
	}
	if local.switchN != 0 {
		t.Fatal("legacy switch reached the local provider")
	}
}

func TestUnlinkedStaffIsNotProvisionedAtLogin(t *testing.T) {
	userID := uuid.New()
	local := &stubProvider{session: Session{AccessToken: "legacy-access"}}
	authula := &stubProvider{session: Session{AccessToken: "authula-access"}}
	provision := &memProvision{subject: "subject-only"}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula,
		Users: &memUsers{byEmail: map[string]DirectoryUser{
			"owner@example.com": {ID: userID, LocalTOTP: true},
		}},
		Links: &memLinks{}, Provision: provision, Binder: &memLinks{}, Verifier: &memStaff{},
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	_, err := d.Login(context.Background(), LoginCommand{
		Email: "owner@example.com", Password: "secret", TOTPCode: "123456",
	})
	if !errors.Is(err, ErrInvalidCredentials) || local.loginN != 0 || authula.loginN != 0 || provision.n != 0 {
		t.Fatalf("err=%v local=%d authula=%d provision=%d", err, local.loginN, authula.loginN, provision.n)
	}
}

func TestAuthulaOnlyRejectsLegacyMemberButAllowsAgentAndSupport(t *testing.T) {
	member := unsignedClaims("HS256", "syntropy", map[string]string{"case": "member"})
	agent := unsignedClaims("HS256", "syntropy", map[string]string{"case": "agent"})
	support := unsignedClaims("HS256", "syntropy", map[string]string{"case": "support"})
	local := &credentialProvider{byToken: map[string]Principal{
		member:  {Provider: ProviderLocal, Typ: "member"},
		agent:   {Provider: ProviderLocal, Typ: "agent"},
		support: {Provider: ProviderLocal, Typ: "member", Sup: true},
	}}
	d := NewDispatch(DispatchConfig{
		Local: local, AuthulaOnly: true,
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	if _, err := d.ValidateAccess(context.Background(), member); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("legacy member error %v", err)
	}
	if _, err := d.ValidateAccess(context.Background(), agent); err != nil {
		t.Fatalf("agent credential rejected: %v", err)
	}
	if _, err := d.ValidateAccess(context.Background(), support); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("support token err=%v", err)
	}
}

func TestAuthulaOnlyRevokeSkipsLegacyStaffStore(t *testing.T) {
	userID, orgID := uuid.New(), uuid.New()
	local := &stubProvider{}
	ender := &memEnder{}
	sessions := &memSessions{loads: map[string]StaffSession{
		"sess-only": {SessionID: "sess-only", UserID: userID, OrgID: orgID, Role: "owner"},
	}}
	d := NewDispatch(DispatchConfig{
		Local: local, AuthulaOnly: true,
		Links:    &memLinks{linked: map[uuid.UUID]bool{userID: true}, subjectOf: map[uuid.UUID]string{userID: "subject-only"}},
		Sessions: sessions, Ender: ender,
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	if err := d.RevokeMembership(context.Background(), userID, orgID); err != nil {
		t.Fatal(err)
	}
	if local.revokeMemberN != 0 || len(ender.sessions) != 1 || ender.sessions[0] != "sess-only" {
		t.Fatalf("local=%d sessions=%v", local.revokeMemberN, ender.sessions)
	}
	if len(ender.subjects) != 0 {
		t.Fatalf("membership revoke deleted the authula user sessions wholesale: %v", ender.subjects)
	}
}

type credentialProvider struct {
	stubProvider
	byToken map[string]Principal
}

func (p *credentialProvider) ValidateAccess(_ context.Context, raw string) (Principal, error) {
	principal, ok := p.byToken[raw]
	if !ok {
		return Principal{}, ErrInvalidCredentials
	}
	return principal, nil
}
