package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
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
