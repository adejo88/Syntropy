package auth_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/identity"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// The live organization must never be touched by this fixture.
const liveOrgID = "506a3ec4-2337-492c-9897-8a0d213bace8"

func TestPlatformRefreshCookie(t *testing.T) {
	pool := authTestPool(t)
	ctx := context.Background()
	orgID := uuid.New()
	if orgID.String() == liveOrgID {
		t.Fatal("refusing the live organization")
	}
	userID := uuid.New()
	email := "cookie-" + userID.String() + "@example.com"
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'auth cookie test')`, orgID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM org_members WHERE user_id = $1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1 AND id <> $2`, orgID, liveOrgID)
	})
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, email, is_platform_admin)
		VALUES ($1, $2, TRUE)
	`, userID, email); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO org_members (org_id, user_id, role, status)
		VALUES ($1, $2, 'owner', 'active')
	`, orgID, userID); err != nil {
		t.Fatal(err)
	}

	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, 15*time.Minute, 168*time.Hour)
	svc := auth.NewService(pool, tokens)
	idp := &cookieIDP{userID: userID, orgID: orgID, email: email, dead: map[string]struct{}{}}
	router := cookieTestRouter(svc, idp)

	orgLogin := postLogin(t, router, email, "https://syntropy.com.ng")
	if orgLogin.Code != http.StatusOK {
		t.Fatalf("org login status %d", orgLogin.Code)
	}
	if setCookieLineOrEmpty(orgLogin.Result()) != "" {
		t.Fatal("syntropy.com.ng login set a cookie")
	}
	orgBody := decodeBody(t, orgLogin)
	orgRefresh, _ := orgBody["refresh_token"].(string)
	orgAccess, _ := orgBody["access_token"].(string)
	if orgRefresh == "" || orgAccess == "" {
		t.Fatal("org login omitted a token")
	}
	if memberPlat(t, orgBody) {
		t.Fatal("syntropy.com.ng login minted plat")
	}

	planted := postLoginHeader(t, router, email, "https://syntropy.com.ng", "admin")
	if planted.Code != http.StatusOK {
		t.Fatalf("org login with client header status %d", planted.Code)
	}
	if setCookieLineOrEmpty(planted.Result()) != "" {
		t.Fatal("syntropy.com.ng login with X-Syntropy-Client set a cookie")
	}
	plantedBody := decodeBody(t, planted)
	plantedRefresh, _ := plantedBody["refresh_token"].(string)
	if plantedRefresh == "" {
		t.Fatal("syntropy.com.ng login with X-Syntropy-Client omitted refresh_token")
	}
	plantedAccess, _ := plantedBody["access_token"].(string)
	if plantedAccess == "" || memberPlat(t, plantedBody) {
		t.Fatal("syntropy.com.ng login with X-Syntropy-Client minted plat")
	}

	adminLogin := postLogin(t, router, email, auth.DefaultAdminOrigin)
	if adminLogin.Code != http.StatusOK {
		t.Fatalf("admin login status %d", adminLogin.Code)
	}
	adminRaw := setCookieLine(t, adminLogin.Result())
	assertCookieFlags(t, adminRaw)
	adminCookie := refreshCookie(t, adminLogin.Result())
	adminBody := decodeBody(t, adminLogin)
	if _, ok := adminBody["refresh_token"]; ok {
		t.Fatal("admin login returned refresh_token")
	}
	adminAccess, _ := adminBody["access_token"].(string)
	if adminAccess == "" || !memberPlat(t, adminBody) {
		t.Fatal("admin login did not mint plat")
	}
	if code := authed(t, router, http.MethodGet, "/v1/packages", adminAccess); code != http.StatusForbidden {
		t.Fatalf("plat token on /v1/packages: %d, want 403", code)
	}
	if code := authed(t, router, http.MethodGet, "/v1/activation/codes", adminAccess); code != http.StatusOK {
		t.Fatalf("plat token on platform route: %d, want 200", code)
	}
	if code := authed(t, router, http.MethodGet, "/v1/packages", orgAccess); code != http.StatusOK {
		t.Fatalf("plat=false token on /v1/packages: %d, want 200", code)
	}

	noHeader := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", strings.NewReader("{}"))
	noHeader.Header.Set("Content-Type", "application/json")
	noHeader.Header.Set("Origin", auth.DefaultAdminOrigin)
	noHeader.AddCookie(adminCookie)
	noHeaderRec := httptest.NewRecorder()
	router.ServeHTTP(noHeaderRec, noHeader)
	if noHeaderRec.Code != http.StatusForbidden {
		t.Fatalf("cookie refresh without header: %d, want 403", noHeaderRec.Code)
	}

	payload, err := json.Marshal(map[string]string{"refresh_token": orgRefresh})
	if err != nil {
		t.Fatal(err)
	}
	jsonReq := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", strings.NewReader(string(payload)))
	jsonReq.Header.Set("Content-Type", "application/json")
	jsonReq.Header.Set("Origin", "https://syntropy.com.ng")
	jsonReq.AddCookie(adminCookie)
	jsonRec := httptest.NewRecorder()
	router.ServeHTTP(jsonRec, jsonReq)
	if jsonRec.Code != http.StatusOK {
		t.Fatalf("json refresh with cookie: %d, want 200", jsonRec.Code)
	}
	if setCookieLineOrEmpty(jsonRec.Result()) != "" {
		t.Fatal("json refresh on syntropy.com.ng set a cookie")
	}
	jsonBody := decodeBody(t, jsonRec)
	nextRefresh, _ := jsonBody["refresh_token"].(string)
	nextAccess, _ := jsonBody["access_token"].(string)
	if nextRefresh == "" || nextAccess == "" {
		t.Fatal("json refresh did not return a body")
	}
	if memberPlat(t, jsonBody) {
		t.Fatal("json refresh minted plat")
	}

	cookieReq := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", strings.NewReader("{}"))
	cookieReq.Header.Set("Content-Type", "application/json")
	cookieReq.Header.Set("Origin", auth.DefaultAdminOrigin)
	cookieReq.Header.Set(auth.ClientHeader, "admin")
	cookieReq.AddCookie(adminCookie)
	cookieRec := httptest.NewRecorder()
	router.ServeHTTP(cookieRec, cookieReq)
	if cookieRec.Code != http.StatusOK {
		t.Fatalf("cookie refresh: %d, want 200", cookieRec.Code)
	}
	cookieBody := decodeBody(t, cookieRec)
	if _, ok := cookieBody["refresh_token"]; ok {
		t.Fatal("cookie refresh returned refresh_token")
	}
	cookieAccess, _ := cookieBody["access_token"].(string)
	if cookieAccess == "" || !memberPlat(t, cookieBody) {
		t.Fatal("cookie refresh did not mint plat")
	}
	rotated := refreshCookie(t, cookieRec.Result())
	assertCookieFlags(t, setCookieLine(t, cookieRec.Result()))

	logoutReq := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", strings.NewReader(""))
	logoutReq.Header.Set(auth.ClientHeader, "admin")
	logoutReq.AddCookie(rotated)
	logoutRec := httptest.NewRecorder()
	router.ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusNoContent {
		t.Fatalf("logout: %d, want 204", logoutRec.Code)
	}
	cleared := setCookieLine(t, logoutRec.Result())
	assertCookieFlags(t, cleared)
	if !strings.Contains(cleared, "Max-Age=0") {
		t.Fatal("logout did not clear the cookie")
	}

	again := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", strings.NewReader("{}"))
	again.Header.Set(auth.ClientHeader, "admin")
	again.Header.Set("Origin", auth.DefaultAdminOrigin)
	again.AddCookie(rotated)
	againRec := httptest.NewRecorder()
	router.ServeHTTP(againRec, again)
	if againRec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked cookie refresh: %d, want 401", againRec.Code)
	}
}

func authTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("SYNTROPY_AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SYNTROPY_AUTH_TEST_DATABASE_URL is not set")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatalf("auth cookie tests refuse database %q; name must end in _test", cfg.ConnConfig.Database)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func cookieTestRouter(svc *auth.Service, idp identity.Provider) http.Handler {
	h := auth.NewHandler(svc).WithIdentity(idp)
	r := chi.NewRouter()
	r.Post("/v1/auth/login", h.Login)
	r.Post("/v1/auth/refresh", h.Refresh)
	r.Post("/v1/auth/logout", h.Logout)
	r.Group(func(r chi.Router) {
		r.Use(middleware.Authenticate(idp))
		r.Use(middleware.RequireTyp("member"))
		r.Use(middleware.ForbidPlat())
		r.Get("/v1/packages", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	})
	r.Group(func(r chi.Router) {
		r.Use(middleware.Authenticate(idp))
		r.Use(middleware.RequireTyp("member"))
		r.Use(middleware.RequirePlatformAdmin())
		r.Get("/v1/activation/codes", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	})
	return r
}

func postLogin(t *testing.T, h http.Handler, email, origin string) *httptest.ResponseRecorder {
	t.Helper()
	return postLoginHeader(t, h, email, origin, "")
}

func postLoginHeader(t *testing.T, h http.Handler, email, origin, client string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"email":"` + email + `","password":"correct-horse-battery"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	if client != "" {
		req.Header.Set(auth.ClientHeader, client)
	}
	req.RemoteAddr = "203.0.113.10:1"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func authed(t *testing.T, h http.Handler, method, path, access string) int {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("Authorization", "Bearer "+access)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json: %v", err)
	}
	return body
}

func memberPlat(t *testing.T, body map[string]any) bool {
	t.Helper()
	member, _ := body["member"].(map[string]any)
	plat, _ := member["is_platform_admin"].(bool)
	return plat
}

// cookieIDP is an Authula stand-in. Access tokens are opaque strings. Plat
// follows the origin flag and is not a claim inside the token.
type cookieIDP struct {
	userID uuid.UUID
	orgID  uuid.UUID
	email  string
	dead   map[string]struct{}
	n      int
}

func (p *cookieIDP) issue(allow bool) identity.Session {
	p.n++
	access := "eddsa-access"
	if allow {
		access = "eddsa-access-plat"
	}
	return identity.Session{
		AccessToken:  access,
		RefreshToken: "eddsa-refresh-" + strconv.Itoa(p.n),
		ExpiresIn:    900,
		Principal: identity.Principal{
			UserID: p.userID,
			OrgID:  p.orgID,
			Email:  p.email,
			Role:   "owner",
			Typ:    "member",
			Plat:   allow,
		},
	}
}

func (p *cookieIDP) Login(_ context.Context, cmd identity.LoginCommand) (identity.Session, error) {
	if cmd.Email != p.email || cmd.Password != "correct-horse-battery" {
		return identity.Session{}, identity.ErrInvalidCredentials
	}
	return p.issue(cmd.AllowPlat), nil
}

func (p *cookieIDP) Refresh(_ context.Context, cmd identity.RefreshCommand) (identity.Session, error) {
	if cmd.RefreshToken == "" {
		return identity.Session{}, identity.ErrInvalidRefresh
	}
	if _, dead := p.dead[cmd.RefreshToken]; dead {
		return identity.Session{}, identity.ErrInvalidRefresh
	}
	p.dead[cmd.RefreshToken] = struct{}{}
	return p.issue(cmd.AllowPlat), nil
}

func (p *cookieIDP) Logout(_ context.Context, refresh string) error {
	if refresh != "" {
		p.dead[refresh] = struct{}{}
	}
	return nil
}

func (p *cookieIDP) ValidateAccess(_ context.Context, raw string) (identity.Principal, error) {
	plat := false
	switch raw {
	case "eddsa-access-plat":
		plat = true
	case "eddsa-access":
	default:
		return identity.Principal{}, identity.ErrInvalidCredentials
	}
	return identity.Principal{
		UserID: p.userID,
		OrgID:  p.orgID,
		Email:  p.email,
		Role:   "owner",
		Typ:    "member",
		Plat:   plat,
	}, nil
}

func (p *cookieIDP) SwitchOrganization(context.Context, identity.SwitchCommand) (identity.Session, error) {
	return identity.Session{}, identity.ErrProviderUnavailable
}
func (p *cookieIDP) RevokeUser(context.Context, uuid.UUID) error { return nil }
func (p *cookieIDP) RevokeMembership(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
func (p *cookieIDP) StartStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, identity.ErrStepUpUnsupported
}
func (p *cookieIDP) VerifyStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, identity.ErrStepUpUnsupported
}
func (p *cookieIDP) UserIDBySubject(context.Context, string) (uuid.UUID, error) {
	return uuid.Nil, identity.ErrNotLinked
}

func setCookieLineOrEmpty(res *http.Response) string {
	for _, line := range res.Header.Values("Set-Cookie") {
		if strings.HasPrefix(line, auth.RefreshCookieName+"=") {
			return line
		}
	}
	return ""
}

func setCookieLine(t *testing.T, res *http.Response) string {
	t.Helper()
	line := setCookieLineOrEmpty(res)
	if line == "" {
		t.Fatal("missing syntropy_refresh Set-Cookie")
	}
	return line
}

func refreshCookie(t *testing.T, res *http.Response) *http.Cookie {
	t.Helper()
	for _, c := range res.Cookies() {
		if c.Name == auth.RefreshCookieName {
			return c
		}
	}
	t.Fatal("parsed cookie missing")
	return nil
}

func assertCookieFlags(t *testing.T, raw string) {
	t.Helper()
	if !strings.Contains(raw, "HttpOnly") || !strings.Contains(raw, "Secure") || !strings.Contains(raw, "SameSite=Strict") {
		t.Fatal("cookie flags")
	}
	if strings.Contains(strings.ToLower(raw), "domain=") {
		t.Fatal("Domain attribute must be absent")
	}
	if !strings.Contains(raw, "Path="+auth.RefreshCookiePath) {
		t.Fatal("Path does not cover refresh and logout")
	}
}
