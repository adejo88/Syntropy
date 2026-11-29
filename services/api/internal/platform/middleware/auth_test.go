package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/identity"
	"github.com/salanium/syntropy/services/api/internal/identity/local"
)

func TestForbidPlatLeavesSupportShapedToken(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	probe := ForbidPlat()
	orgID := uuid.New()

	run := func(claims *auth.Claims) int {
		req := httptest.NewRequest(http.MethodGet, "/v1/packages", nil)
		if claims != nil {
			req = req.WithContext(WithPrincipal(req.Context(), claims))
		}
		rec := httptest.NewRecorder()
		probe(next).ServeHTTP(rec, req)
		return rec.Code
	}

	plat := &auth.Claims{UserID: uuid.New(), OrgID: orgID, Role: auth.RoleOwner, Typ: "member", Plat: true}
	if got := run(plat); got != http.StatusForbidden {
		t.Fatalf("plat token: %d, want 403", got)
	}
	// A support token is plat=false. Do not block it on a tenant route.
	support := &auth.Claims{UserID: uuid.New(), OrgID: orgID, Role: auth.RoleViewer, Typ: "member", Plat: false}
	if got := run(support); got != http.StatusOK {
		t.Fatalf("plat=false member: %d, want 200", got)
	}
	if got := run(nil); got != http.StatusUnauthorized {
		t.Fatalf("no principal: %d, want 401", got)
	}
}

func TestRequirePlatformAdmin(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	probe := RequirePlatformAdmin()

	run := func(claims *auth.Claims) int {
		req := httptest.NewRequest(http.MethodPost, "/v1/activation/codes", nil)
		req = req.WithContext(WithPrincipal(req.Context(), claims))
		rec := httptest.NewRecorder()
		probe(next).ServeHTTP(rec, req)
		return rec.Code
	}

	orgID := uuid.New()
	if got := run(&auth.Claims{UserID: uuid.New(), OrgID: orgID, Role: auth.RoleOwner, Typ: "member"}); got != http.StatusForbidden {
		t.Fatalf("member without plat: %d, want 403", got)
	}
	if got := run(&auth.Claims{UserID: uuid.New(), OrgID: orgID, Role: auth.RoleOwner, Typ: "member", Plat: false}); got != http.StatusForbidden {
		t.Fatalf("explicit plat=false: %d, want 403", got)
	}
	if got := run(&auth.Claims{UserID: uuid.New(), OrgID: orgID, Role: auth.Role("agent"), Typ: "agent", Plat: true}); got != http.StatusForbidden {
		t.Fatalf("agent with plat: %d, want 403 (agents are never platform admins)", got)
	}
	if got := run(&auth.Claims{UserID: uuid.New(), OrgID: orgID, Role: auth.RoleOwner, Typ: "member", Plat: true}); got != http.StatusOK {
		t.Fatalf("member with plat: %d, want 200", got)
	}
	// No principal at all must be 401, not 403.
	req := httptest.NewRequest(http.MethodPost, "/v1/activation/codes", nil)
	rec := httptest.NewRecorder()
	probe(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no principal: %d, want 401", rec.Code)
	}
}

func TestAuthenticateRejectsStaffHS256AndAcceptsAgent(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Minute, time.Hour)
	idp := local.New(auth.NewService(nil, tokens), tokens)
	userID, orgID := uuid.New(), uuid.New()

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := Principal(r.Context())
		if !ok || c.Typ != "agent" {
			t.Fatalf("principal %+v ok=%v", c, ok)
		}
		w.WriteHeader(http.StatusOK)
	})
	raw, _, err := tokens.IssueAccessFull(userID, orgID, auth.RoleOwner, "ops@example.com", "member", true)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/v1/packages", nil)
	req.Header.Set("Authorization", "Bearer "+raw)
	rec := httptest.NewRecorder()
	Authenticate(idp)(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("staff hs256: %d %s", rec.Code, rec.Body.String())
	}

	agent, _, err := tokens.IssueAccessTyped(userID, orgID, auth.RoleViewer, "agent@example.com", "agent")
	if err != nil {
		t.Fatal(err)
	}
	agentReq := httptest.NewRequest(http.MethodGet, "/v1/packages", nil)
	agentReq.Header.Set("Authorization", "Bearer "+agent)
	agentRec := httptest.NewRecorder()
	Authenticate(idp)(RequireTyp("member")(next)).ServeHTTP(agentRec, agentReq)
	if agentRec.Code != http.StatusForbidden {
		t.Fatalf("agent typ: %d %s", agentRec.Code, agentRec.Body.String())
	}

	badReq := httptest.NewRequest(http.MethodGet, "/v1/packages", nil)
	badReq.Header.Set("Authorization", "Bearer not-an-hs256-token")
	badRec := httptest.NewRecorder()
	Authenticate(idp)(next).ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnauthorized || !strings.Contains(badRec.Body.String(), "AUTH_UNAUTHORIZED") {
		t.Fatalf("bad token: %d %s", badRec.Code, badRec.Body.String())
	}
}

func TestAuthenticateProviderDownIsUnavailable(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	down := Authenticate(mwProvider{err: identity.ErrProviderUnavailable})
	req := httptest.NewRequest(http.MethodGet, "/v1/packages", nil)
	req.Header.Set("Authorization", "Bearer eddsa-token")
	rec := httptest.NewRecorder()
	down(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "AUTH_PROVIDER_UNAVAILABLE") || !strings.Contains(rec.Body.String(), "authentication provider unavailable") {
		t.Fatalf("down %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "dial") || strings.Contains(rec.Body.String(), "eddsa-token") {
		t.Fatalf("body leaked %s", rec.Body.String())
	}

	bad := Authenticate(mwProvider{err: identity.ErrInvalidCredentials})
	badReq := httptest.NewRequest(http.MethodGet, "/v1/packages", nil)
	badReq.Header.Set("Authorization", "Bearer not-a-token")
	badRec := httptest.NewRecorder()
	bad(next).ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnauthorized || !strings.Contains(badRec.Body.String(), "AUTH_UNAUTHORIZED") {
		t.Fatalf("bad %d %s", badRec.Code, badRec.Body.String())
	}
}

type mwProvider struct{ err error }

func (p mwProvider) Login(context.Context, identity.LoginCommand) (identity.Session, error) {
	return identity.Session{}, p.err
}
func (p mwProvider) Refresh(context.Context, identity.RefreshCommand) (identity.Session, error) {
	return identity.Session{}, p.err
}
func (p mwProvider) Logout(context.Context, string) error { return p.err }
func (p mwProvider) ValidateAccess(context.Context, string) (identity.Principal, error) {
	return identity.Principal{}, p.err
}
func (p mwProvider) SwitchOrganization(context.Context, identity.SwitchCommand) (identity.Session, error) {
	return identity.Session{}, p.err
}
func (p mwProvider) RevokeUser(context.Context, uuid.UUID) error { return p.err }
func (p mwProvider) RevokeMembership(context.Context, uuid.UUID, uuid.UUID) error {
	return p.err
}
func (p mwProvider) StartStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, p.err
}
func (p mwProvider) VerifyStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, p.err
}
func (p mwProvider) UserIDBySubject(context.Context, string) (uuid.UUID, error) {
	return uuid.Nil, p.err
}

func TestPlatformClaimSurvivesTokenRoundTrip(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	svc := auth.NewTokenService(secret, secret, time.Minute, time.Hour)
	orgID := uuid.New()
	tok, _, err := svc.IssueAccessFull(uuid.New(), orgID, auth.RoleOwner, "ops@example.com", "member", true)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	claims, err := svc.ParseAccess(tok)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !claims.Plat {
		t.Fatal("plat claim lost in round trip")
	}

	plain, _, err := svc.IssueAccess(uuid.New(), orgID, auth.RoleAdmin, "a@example.com")
	if err != nil {
		t.Fatalf("issue plain: %v", err)
	}
	pClaims, err := svc.ParseAccess(plain)
	if err != nil {
		t.Fatalf("parse plain: %v", err)
	}
	if pClaims.Plat {
		t.Fatal("default tokens must not carry plat")
	}
}

func TestPlatformAdminGUCOnlyOnPlatformPath(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if PlatformAdmin(r.Context()) {
			w.Header().Set("X-Platform-Admin", "on")
		}
		w.WriteHeader(http.StatusOK)
	})
	probe := RequirePlatformAdmin()
	claims := &auth.Claims{UserID: uuid.New(), OrgID: uuid.New(), Role: auth.RoleOwner, Typ: "member", Plat: true}

	activation := httptest.NewRequest(http.MethodPost, "/v1/activation/codes", nil)
	activation = activation.WithContext(WithPrincipal(activation.Context(), claims))
	rec := httptest.NewRecorder()
	probe(next).ServeHTTP(rec, activation)
	if rec.Code != http.StatusOK {
		t.Fatalf("activation: %d", rec.Code)
	}
	if rec.Header().Get("X-Platform-Admin") != "" {
		t.Fatal("plat claim on a tenant route set syntropy.platform_admin")
	}

	platform := httptest.NewRequest(http.MethodPost, "/v1/platform/orgs", nil)
	platform = platform.WithContext(WithPrincipal(platform.Context(), claims))
	rec = httptest.NewRecorder()
	probe(next).ServeHTTP(rec, platform)
	if rec.Code != http.StatusOK {
		t.Fatalf("platform: %d", rec.Code)
	}
	if rec.Header().Get("X-Platform-Admin") != "on" {
		t.Fatal("platform route did not set syntropy.platform_admin")
	}
}
