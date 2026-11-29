package identity

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestStaffLoginRefreshLogoutAndAccessUseAuthula(t *testing.T) {
	userID, orgID := uuid.New(), uuid.New()
	access := unsignedClaims("EdDSA", "authula", map[string]string{"session_id": "sess-staff"})
	refresh := unsignedClaims("EdDSA", "authula", map[string]string{"session_id": "sess-staff"})
	local := &stubProvider{session: Session{AccessToken: "hs256-access", RefreshToken: "hs256-refresh"}}
	authula := &stubProvider{
		session: Session{
			AccessToken:  access,
			RefreshToken: refresh,
			Principal:    Principal{Provider: ProviderAuthula, UserID: userID, SessionID: "sess-next", Typ: "member"},
		},
		principal: Principal{Provider: ProviderAuthula, UserID: userID, SessionID: "sess-staff", Typ: "member"},
	}
	sessions := &memSessions{}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula,
		Users:       &memUsers{byEmail: map[string]DirectoryUser{"owner@example.com": {ID: userID}}},
		Links:       &memLinks{linked: map[uuid.UUID]bool{userID: true}, subjectOf: map[uuid.UUID]string{userID: "subject-1"}},
		Members:     &memStaff{principal: Principal{UserID: userID, OrgID: orgID, Role: "owner", Email: "owner@example.com"}},
		Sessions:    sessions,
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	ctx := context.Background()
	got, err := d.Login(ctx, LoginCommand{Email: "owner@example.com", Password: "secret"})
	if err != nil || tokenAlg(got.AccessToken) != "EdDSA" || local.loginN != 0 || authula.loginN != 1 {
		t.Fatalf("login %+v err=%v local=%d authula=%d", got, err, local.loginN, authula.loginN)
	}
	if _, err = d.Refresh(ctx, RefreshCommand{RefreshToken: refresh}); err != nil || tokenAlg(authula.session.AccessToken) != "EdDSA" || local.refreshN != 0 {
		t.Fatalf("refresh err=%v local=%d", err, local.refreshN)
	}
	if err = d.Logout(ctx, refresh); err != nil || local.logoutN != 0 || authula.logoutN != 1 {
		t.Fatalf("logout err=%v local=%d authula=%d", err, local.logoutN, authula.logoutN)
	}
	member := unsignedClaims("HS256", "syntropy", nil)
	local.principal = Principal{Provider: ProviderLocal, Typ: "member", UserID: userID}
	if _, err = d.ValidateAccess(ctx, member); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("staff HS256 err=%v", err)
	}
	agent := unsignedClaims("HS256", "syntropy", nil)
	local.principal = Principal{Provider: ProviderLocal, Typ: "agent", UserID: userID}
	if _, err = d.ValidateAccess(ctx, agent); err != nil || local.validateN == 0 {
		t.Fatalf("agent err=%v", err)
	}
}

func TestUnknownEmailDoesNotCreateAnAuthulaUser(t *testing.T) {
	local := &stubProvider{session: Session{AccessToken: "hs256-access"}}
	authula := &stubProvider{session: Session{AccessToken: "authula-access"}}
	provision := &memProvision{subject: "should-not-exist"}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, Provision: provision, Binder: &memLinks{},
		Users: &memUsers{}, Links: &memLinks{},
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	_, err := d.Login(context.Background(), LoginCommand{Email: "missing@example.com", Password: "secret"})
	if !errors.Is(err, ErrInvalidCredentials) || local.loginN != 0 || authula.loginN != 0 || provision.n != 0 {
		t.Fatalf("err=%v local=%d authula=%d provision=%d", err, local.loginN, authula.loginN, provision.n)
	}
}

func TestUnlinkedStaffDoesNotReceiveAToken(t *testing.T) {
	userID := uuid.New()
	local := &stubProvider{session: Session{AccessToken: "hs256-access"}}
	authula := &stubProvider{session: Session{AccessToken: "authula-access"}}
	provision := &memProvision{subject: "new-subject"}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, Provision: provision, Binder: &memLinks{}, Verifier: &memStaff{},
		Users:       &memUsers{byEmail: map[string]DirectoryUser{"staff@example.com": {ID: userID, LocalTOTP: true}}},
		Links:       &memLinks{},
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	_, err := d.Login(context.Background(), LoginCommand{Email: "staff@example.com", Password: "secret", TOTPCode: "123456"})
	if !errors.Is(err, ErrInvalidCredentials) || local.loginN != 0 || authula.loginN != 0 || provision.n != 0 {
		t.Fatalf("err=%v local=%d authula=%d provision=%d", err, local.loginN, authula.loginN, provision.n)
	}
}

func TestStaffSignInDoesNotCallTheLocalTokenIssuer(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..")
	checks := map[string][]string{
		"internal/identity/dispatch.go": {
			".local.Login(",
			".local.Refresh(",
			".local.SwitchOrganization(",
			"IssueAccess",
		},
		"internal/auth/handler.go": {
			"LoginCode(",
			".svc.Login(",
			".svc.Refresh(",
		},
		"internal/auth/service.go": {
			"IssueAccessFull(",
			"INSERT INTO refresh_tokens",
			"password_hash",
		},
		"internal/identity/local/adapter.go": {
			"LoginCode(",
			"IssueAccess",
			".SwitchOrg(",
			"RevokeUserSessions(",
			"RevokeMembershipSessions(",
		},
	}
	for rel, needles := range checks {
		body, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		for _, needle := range needles {
			if strings.Contains(text, needle) {
				t.Errorf("%s still calls the local staff issuer via %s", rel, needle)
			}
		}
	}
}
