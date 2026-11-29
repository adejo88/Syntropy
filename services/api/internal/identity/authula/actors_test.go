package authula

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Authula/authula/models"
	jwttypes "github.com/Authula/authula/plugins/jwt/types"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

func TestActorHandleIsOpaqueDeterministicAndScoped(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	tenant := uuid.New()
	phone := "08012345678"
	got, err := actorHandle(key, identity.ActorSubscriber, tenant, phone)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := actorHandle(key, identity.ActorSubscriber, tenant, phone)
	otherTenant, _ := actorHandle(key, identity.ActorSubscriber, uuid.New(), phone)
	otherKind, _ := actorHandle(key, identity.ActorAgent, tenant, phone)
	if got != again || got == otherTenant || got == otherKind {
		t.Fatalf("handle scoping failed: %q %q %q", got, otherTenant, otherKind)
	}
	if strings.Contains(got, phone) || !strings.HasSuffix(got, "@actors.syntropy.invalid") {
		t.Fatalf("unsafe provider handle %q", got)
	}
	if _, err := actorHandle(key, "staff", tenant, phone); err == nil {
		t.Fatal("unknown actor kind accepted")
	}
	if _, err := actorHandle(key, identity.ActorSubscriber, uuid.Nil, phone); err == nil {
		t.Fatal("missing tenant accepted")
	}
}

func TestActorProvisioningCannotOverwriteWithoutMigrationEvidence(t *testing.T) {
	core := newFakeActorCore()
	ctx := context.Background()
	cmd := identity.ActorCommand{
		Kind: identity.ActorSubscriber, TenantID: uuid.New(), ActorID: uuid.New(),
		Phone: "08012345678", Secret: "first memorable passphrase",
	}
	subject, err := core.ProvisionActor(ctx, cmd, false)
	if err != nil || subject == "" {
		t.Fatalf("provision subject=%q err=%v", subject, err)
	}
	again, err := core.ProvisionActor(ctx, cmd, false)
	if err != nil || again != subject {
		t.Fatalf("idempotent provision subject=%q err=%v", again, err)
	}
	withNewSecret := cmd
	withNewSecret.Secret = "attacker controlled replacement"
	if _, err := core.ProvisionActor(ctx, withNewSecret, false); err != nil {
		t.Fatal(err)
	}
	if _, err := core.CheckActor(ctx, cmd); err != nil {
		t.Fatalf("original credential was replaced: %v", err)
	}
	if _, err := core.CheckActor(ctx, withNewSecret); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("replacement credential accepted: %v", err)
	}
	if _, err := core.ProvisionActor(ctx, withNewSecret, true); err != nil {
		t.Fatal(err)
	}
	if _, err := core.CheckActor(ctx, withNewSecret); err != nil {
		t.Fatalf("verified migration did not store credential: %v", err)
	}
}

func TestActorSessionsUseAuthulaAndPreserveActorHints(t *testing.T) {
	core := newFakeActorCore()
	ctx := context.Background()
	base := identity.ActorCommand{
		TenantID: uuid.New(), ActorID: uuid.New(), Phone: "08012345678",
		Secret: "a memorable subscriber passphrase", DeviceLabel: "browser", IPAddress: "192.0.2.1",
	}
	subscriber := base
	subscriber.Kind = identity.ActorSubscriber
	if _, err := core.ProvisionActor(ctx, subscriber, false); err != nil {
		t.Fatal(err)
	}
	logged, err := core.LoginActor(ctx, subscriber)
	if err != nil {
		t.Fatal(err)
	}
	if logged.CookieToken == "" || logged.AccessToken != "" || logged.SessionID == "" {
		t.Fatalf("subscriber session %+v", logged)
	}
	validated, err := core.ValidateActorCookie(ctx, logged.CookieToken)
	if err != nil || validated.Subject != logged.Subject || validated.TenantID != subscriber.TenantID || validated.Kind != identity.ActorSubscriber {
		t.Fatalf("validated %+v err=%v", validated, err)
	}
	if err := core.RevokeActor(ctx, logged.Subject, logged.SessionID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := core.ValidateActorCookie(ctx, logged.CookieToken); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("revoked cookie accepted: %v", err)
	}

	agent := base
	agent.Kind = identity.ActorAgent
	agent.Secret = "123456"
	if _, err := core.ProvisionActor(ctx, agent, false); err != nil {
		t.Fatal(err)
	}
	agentSession, err := core.LoginActor(ctx, agent)
	if err != nil {
		t.Fatal(err)
	}
	if agentSession.AccessToken != "signed-agent-access" || agentSession.CookieToken != "" {
		t.Fatalf("agent session %+v", agentSession)
	}
	claims := core.jwt.(*fakeActorJWT).claims
	if claims["syntropy_actor"] != string(identity.ActorAgent) || claims["organization_id"] != agent.TenantID.String() {
		t.Fatalf("agent claims %#v", claims)
	}
	if err := core.RevokeActor(ctx, agentSession.Subject, "", true); err != nil {
		t.Fatal(err)
	}
	if len(core.sessions.(*fakeActorSessions).byToken) != 0 {
		t.Fatal("agent Authula sessions survived revoke-all")
	}
}

func TestActorCookieFailsClosedOnMetadataAndExpiry(t *testing.T) {
	core := newFakeActorCore()
	ctx := context.Background()
	cmd := identity.ActorCommand{Kind: identity.ActorSubscriber, TenantID: uuid.New(), Phone: "08012345678", Secret: "a memorable passphrase"}
	if _, err := core.ProvisionActor(ctx, cmd, false); err != nil {
		t.Fatal(err)
	}
	logged, err := core.LoginActor(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	user := core.users.(*fakeActorUsers).byID[logged.Subject]
	user.Metadata["organization_id"] = uuid.NewString()
	if _, err := core.ValidateActorCookie(ctx, logged.CookieToken); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("metadata-only tenant switch accepted: %v", err)
	}
	user.Metadata["organization_id"] = cmd.TenantID.String()
	core.sessions.(*fakeActorSessions).byID[logged.SessionID].ExpiresAt = time.Now().Add(-time.Second)
	if _, err := core.ValidateActorCookie(ctx, logged.CookieToken); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("expired cookie accepted: %v", err)
	}
	if _, err := core.ValidateActorCookie(ctx, "not-a-session"); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("unknown cookie accepted: %v", err)
	}
}

type fakeActorCore struct {
	users    *fakeActorUsers
	accounts *fakeActorAccounts
	sessions *fakeActorSessions
	tokens   *fakeActorTokens
	jwt      *fakeActorJWT
}

func newFakeActorCore() *actorCore {
	fakes := &fakeActorCore{
		users:    &fakeActorUsers{byID: map[string]*models.User{}, byEmail: map[string]*models.User{}},
		accounts: &fakeActorAccounts{byUser: map[string]*models.Account{}},
		sessions: &fakeActorSessions{byID: map[string]*models.Session{}, byToken: map[string]*models.Session{}},
		tokens:   &fakeActorTokens{},
		jwt:      &fakeActorJWT{},
	}
	return &actorCore{
		users: fakes.users, accounts: fakes.accounts, sessions: fakes.sessions,
		tokens: fakes.tokens, jwt: fakes.jwt, passwords: actorPasswords{},
		handleKey: []byte("0123456789abcdef0123456789abcdef"), accessTTL: 15 * time.Minute, sessionTTL: 30 * 24 * time.Hour,
	}
}

type actorPasswords struct{}

func (actorPasswords) Hash(secret string) (string, error) { return "hash:" + secret, nil }
func (actorPasswords) Verify(secret, encoded string) bool { return encoded == "hash:"+secret }

type fakeActorUsers struct {
	byID    map[string]*models.User
	byEmail map[string]*models.User
	next    int
}

func (f *fakeActorUsers) Create(_ context.Context, name, email string, verified bool, _ *string, metadata map[string]any) (*models.User, error) {
	if f.byEmail[email] != nil {
		return nil, errors.New("email in use")
	}
	f.next++
	user := &models.User{ID: fmt.Sprintf("subject-%d", f.next), Name: name, Email: email, EmailVerified: verified, Metadata: metadata}
	f.byID[user.ID], f.byEmail[email] = user, user
	return user, nil
}
func (f *fakeActorUsers) GetByID(_ context.Context, id string) (*models.User, error) {
	return f.byID[id], nil
}
func (f *fakeActorUsers) GetByEmail(_ context.Context, email string) (*models.User, error) {
	return f.byEmail[email], nil
}

type fakeActorAccounts struct{ byUser map[string]*models.Account }

func (f *fakeActorAccounts) Create(_ context.Context, userID, accountID, providerID string, password *string) (*models.Account, error) {
	if f.byUser[userID] != nil {
		return nil, errors.New("account exists")
	}
	account := &models.Account{ID: "account-" + userID, UserID: userID, AccountID: accountID, ProviderID: providerID, Password: password}
	f.byUser[userID] = account
	return account, nil
}
func (f *fakeActorAccounts) GetByUserIDAndProvider(_ context.Context, userID, provider string) (*models.Account, error) {
	account := f.byUser[userID]
	if account == nil || account.ProviderID != provider {
		return nil, nil
	}
	return account, nil
}
func (f *fakeActorAccounts) Update(_ context.Context, account *models.Account) (*models.Account, error) {
	f.byUser[account.UserID] = account
	return account, nil
}

type fakeActorSessions struct {
	byID    map[string]*models.Session
	byToken map[string]*models.Session
	next    int
}

func (f *fakeActorSessions) Create(_ context.Context, userID, hashedToken string, ip, agent *string, maxAge time.Duration) (*models.Session, error) {
	f.next++
	session := &models.Session{ID: fmt.Sprintf("session-%d", f.next), UserID: userID, Token: hashedToken, IPAddress: ip, UserAgent: agent, ExpiresAt: time.Now().Add(maxAge)}
	f.byID[session.ID], f.byToken[hashedToken] = session, session
	return session, nil
}
func (f *fakeActorSessions) GetByToken(_ context.Context, hash string) (*models.Session, error) {
	return f.byToken[hash], nil
}
func (f *fakeActorSessions) GetByID(_ context.Context, id string) (*models.Session, error) {
	return f.byID[id], nil
}
func (f *fakeActorSessions) Delete(_ context.Context, id string) error {
	session := f.byID[id]
	if session != nil {
		delete(f.byToken, session.Token)
	}
	delete(f.byID, id)
	return nil
}
func (f *fakeActorSessions) DeleteAllByUserID(_ context.Context, userID string) error {
	for id, session := range f.byID {
		if session.UserID == userID {
			delete(f.byToken, session.Token)
			delete(f.byID, id)
		}
	}
	return nil
}

type fakeActorTokens struct{ next int }

func (f *fakeActorTokens) Generate() (string, error) {
	f.next++
	return fmt.Sprintf("raw-cookie-%d", f.next), nil
}
func (f *fakeActorTokens) Hash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

type fakeActorJWT struct{ claims map[string]any }

func (f *fakeActorJWT) GenerateUserToken(_ context.Context, _, _ string, claims map[string]any) (*jwttypes.TokenPair, error) {
	f.claims = claims
	return &jwttypes.TokenPair{AccessToken: "signed-agent-access", RefreshToken: "unstored-refresh", ExpiresIn: 15 * time.Minute, TokenType: "Bearer"}, nil
}
