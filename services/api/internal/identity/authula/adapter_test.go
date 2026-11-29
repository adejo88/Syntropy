package authula

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

func TestLoginResolvesLinkAndDoesNotMintAgentOrSupport(t *testing.T) {
	userID := uuid.New()
	when := time.Now().UTC().Truncate(time.Second)
	client := &fakeClient{tokens: Tokens{
		AccessToken: "eddsa-access", RefreshToken: "eddsa-refresh", ExpiresIn: 900,
		Subject: "subject-1", SessionID: "sess-1", Email: "a@example.com", AuthTime: when,
	}}
	links := &memDirectory{bySubject: map[string]uuid.UUID{"subject-1": userID}}
	adp := New(client, links)
	sess, err := adp.Login(context.Background(), identity.LoginCommand{
		Email: "a@example.com", Password: "secret", TOTPCode: "123456",
	})
	if err != nil {
		t.Fatal(err)
	}
	if client.signInN != 1 || client.email != "a@example.com" || client.password != "secret" || client.totp != "123456" {
		t.Fatalf("client call %+v", client)
	}
	p := sess.Principal
	if sess.AccessToken != "eddsa-access" || p.Provider != identity.ProviderAuthula || p.UserID != userID {
		t.Fatalf("session %+v", sess)
	}
	if p.Typ != "member" || p.Sup || p.Plat || p.Role != "" || p.OrgID != uuid.Nil || p.SessionID != "sess-1" || !p.AuthTime.Equal(when) {
		t.Fatalf("principal %+v", p)
	}
	if links.inserts != 0 {
		t.Fatal("login inserted a link")
	}
}

func TestUnlinkedLoginDoesNotInsertOrStayLinked(t *testing.T) {
	client := &fakeClient{tokens: Tokens{Subject: "new-subject", AccessToken: "a", Email: "a@example.com"}}
	links := &memDirectory{}
	adp := New(client, links)
	_, err := adp.Login(context.Background(), identity.LoginCommand{Email: "a@example.com", Password: "secret"})
	if !errors.Is(err, identity.ErrNotLinked) {
		t.Fatal(err)
	}
	if links.inserts != 0 || len(links.bySubject) != 0 {
		t.Fatal("unlinked login stored a subject")
	}
}

func TestValidateMapsOutageAndDoesNotFallOpen(t *testing.T) {
	userID := uuid.New()
	links := &memDirectory{bySubject: map[string]uuid.UUID{"subject-1": userID}}
	client := &fakeClient{validateErr: errors.New("dial tcp 127.0.0.1:54329: connect: connection refused")}
	adp := New(client, links)
	_, err := adp.ValidateAccess(context.Background(), "eddsa")
	if !errors.Is(err, identity.ErrProviderUnavailable) {
		t.Fatal(err)
	}
	if strings.Contains(err.Error(), "dial") || strings.Contains(err.Error(), "54329") {
		t.Fatalf("outage error leaked: %v", err)
	}

	client.validateErr = fmtWrap(identity.ErrProviderUnavailable, "dial tcp 127.0.0.1:1: connect: connection refused")
	_, err = adp.ValidateAccess(context.Background(), "eddsa")
	if !errors.Is(err, identity.ErrProviderUnavailable) || strings.Contains(err.Error(), "dial") {
		t.Fatalf("wrapped outage leaked: %v", err)
	}

	client.validateErr = nil
	client.actor = Actor{Subject: "subject-1", Email: "a@example.com", SessionID: "sess-1"}
	got, err := adp.ValidateAccess(context.Background(), "eddsa")
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != userID || got.Role != "" || got.OrgID != uuid.Nil || got.Typ != "member" || got.Sup || got.Plat {
		t.Fatalf("principal %+v", got)
	}

	client.actor.Subject = "missing"
	if _, err = adp.ValidateAccess(context.Background(), "eddsa"); !errors.Is(err, identity.ErrNotLinked) {
		t.Fatal(err)
	}
}

func TestCredentialAndStepUpErrors(t *testing.T) {
	adp := New(&fakeClient{signInErr: identity.ErrMFARequired}, &memDirectory{})
	ctx := context.Background()
	if _, err := adp.Login(ctx, identity.LoginCommand{}); !errors.Is(err, identity.ErrMFARequired) {
		t.Fatal(err)
	}
	adp = New(&fakeClient{signInErr: identity.ErrInvalidCredentials}, &memDirectory{})
	if _, err := adp.Login(ctx, identity.LoginCommand{}); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal(err)
	}
	adp = New(&fakeClient{refreshErr: identity.ErrInvalidRefresh}, &memDirectory{})
	if _, err := adp.Refresh(ctx, identity.RefreshCommand{RefreshToken: "spent"}); !errors.Is(err, identity.ErrInvalidRefresh) {
		t.Fatal(err)
	}
	if _, err := adp.Refresh(ctx, identity.RefreshCommand{}); !errors.Is(err, identity.ErrInvalidRefresh) {
		t.Fatal(err)
	}
	client := &fakeClient{}
	adp = New(client, &memDirectory{})
	if err := adp.Logout(ctx, ""); err != nil || client.signOutN != 0 {
		t.Fatalf("empty logout called client: %v %d", err, client.signOutN)
	}
	if _, err := adp.StartStepUp(ctx, identity.StepUpCommand{}); !errors.Is(err, identity.ErrStepUpUnsupported) {
		t.Fatal(err)
	}
	if _, err := adp.VerifyStepUp(ctx, identity.StepUpCommand{}); !errors.Is(err, identity.ErrStepUpUnsupported) {
		t.Fatal(err)
	}
	if _, err := adp.SwitchOrganization(ctx, identity.SwitchCommand{}); err == nil {
		t.Fatal("switch accepted")
	}
	if err := adp.RevokeUser(ctx, uuid.New()); err == nil {
		t.Fatal("revoke accepted")
	}
	if _, err := New(nil, &memDirectory{}).Login(ctx, identity.LoginCommand{}); !errors.Is(err, identity.ErrProviderUnavailable) {
		t.Fatal(err)
	}
}

func TestPackageDoesNotImportAuthulaOrInsertLinks(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		body, err := os.ReadFile(filepath.Clean(name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		if name != "live.go" && strings.Contains(text, "github.com/Authula/authula") {
			t.Fatalf("%s imports Authula", name)
		}
		if strings.Contains(strings.ToUpper(text), "INSERT INTO IDENTITY_LINKS") {
			t.Fatalf("%s inserts identity_links", name)
		}
	}
}

type memDirectory struct {
	bySubject map[string]uuid.UUID
	inserts   int
}

func (m *memDirectory) UserID(_ context.Context, subject string) (uuid.UUID, error) {
	id, ok := m.bySubject[subject]
	if !ok {
		return uuid.Nil, identity.ErrNotLinked
	}
	return id, nil
}

func (m *memDirectory) Linked(_ context.Context, userID uuid.UUID) (bool, error) {
	for _, id := range m.bySubject {
		if id == userID {
			return true, nil
		}
	}
	return false, nil
}

func (m *memDirectory) Subject(_ context.Context, userID uuid.UUID) (string, error) {
	for subject, id := range m.bySubject {
		if id == userID {
			return subject, nil
		}
	}
	return "", identity.ErrNotLinked
}

func (m *memDirectory) Bind(_ context.Context, userID uuid.UUID, subject string) error {
	if m.bySubject == nil {
		m.bySubject = map[string]uuid.UUID{}
	}
	m.bySubject[subject] = userID
	return nil
}

type fakeClient struct {
	tokens      Tokens
	actor       Actor
	signInErr   error
	refreshErr  error
	validateErr error
	signOutErr  error
	signInN     int
	refreshN    int
	signOutN    int
	validateN   int
	email       string
	password    string
	totp        string
}

func (f *fakeClient) SignIn(_ context.Context, email, password, totp string) (Tokens, error) {
	f.signInN++
	f.email, f.password, f.totp = email, password, totp
	if f.signInErr != nil {
		return Tokens{}, f.signInErr
	}
	return f.tokens, nil
}

func (f *fakeClient) Refresh(context.Context, string) (Tokens, error) {
	f.refreshN++
	if f.refreshErr != nil {
		return Tokens{}, f.refreshErr
	}
	return f.tokens, nil
}

func (f *fakeClient) SignOut(context.Context, string) error {
	f.signOutN++
	return f.signOutErr
}

func (f *fakeClient) Validate(context.Context, string) (Actor, error) {
	f.validateN++
	if f.validateErr != nil {
		return Actor{}, f.validateErr
	}
	return f.actor, nil
}

type wrappedError struct {
	sentinel error
	text     string
}

func (e wrappedError) Error() string { return e.sentinel.Error() + ": " + e.text }
func (e wrappedError) Unwrap() error { return e.sentinel }

func fmtWrap(sentinel error, text string) error {
	return wrappedError{sentinel: sentinel, text: text}
}
