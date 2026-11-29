package customeraccounts_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/salanium/syntropy/services/api/internal/agents"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/credentials"
	"github.com/salanium/syntropy/services/api/internal/customeraccounts"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/identity"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/orgs"
	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
	"github.com/salanium/syntropy/services/api/internal/webhooks"
	"github.com/salanium/syntropy/services/api/migrations"
)

const liveOrgID = "506a3ec4-2337-492c-9897-8a0d213bace8"

// rlsStaff signs the fixture in and switches by the live membership row.
// It does not mint an HS256 staff token.
type rlsStaff struct {
	auth     *auth.Service
	userID   uuid.UUID
	orgA     uuid.UUID
	email    string
	password string
}

func (p rlsStaff) Login(_ context.Context, cmd identity.LoginCommand) (identity.Session, error) {
	if cmd.Email != p.email || cmd.Password != p.password {
		return identity.Session{}, identity.ErrInvalidCredentials
	}
	return identity.Session{
		AccessToken:  "eddsa-access",
		RefreshToken: "eddsa-refresh",
		ExpiresIn:    900,
		Principal: identity.Principal{
			UserID: p.userID,
			OrgID:  p.orgA,
			Email:  p.email,
			Role:   "owner",
			Typ:    "member",
		},
	}, nil
}

func (p rlsStaff) SwitchOrganization(ctx context.Context, cmd identity.SwitchCommand) (identity.Session, error) {
	role, err := p.auth.MemberRole(ctx, cmd.UserID, cmd.OrgID)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrOrgNotActive):
			return identity.Session{}, identity.ErrOrgNotActive
		case errors.Is(err, auth.ErrMemberInactive):
			return identity.Session{}, identity.ErrMemberInactive
		default:
			return identity.Session{}, err
		}
	}
	return identity.Session{
		AccessToken: cmd.AccessToken,
		ExpiresIn:   900,
		Principal: identity.Principal{
			UserID: cmd.UserID,
			OrgID:  cmd.OrgID,
			Email:  cmd.Email,
			Role:   string(role),
			Typ:    "member",
		},
	}, nil
}

func (p rlsStaff) Refresh(context.Context, identity.RefreshCommand) (identity.Session, error) {
	return identity.Session{}, identity.ErrInvalidRefresh
}
func (p rlsStaff) Logout(context.Context, string) error { return nil }
func (p rlsStaff) ValidateAccess(context.Context, string) (identity.Principal, error) {
	return identity.Principal{}, identity.ErrInvalidCredentials
}
func (p rlsStaff) RevokeUser(context.Context, uuid.UUID) error { return nil }
func (p rlsStaff) RevokeMembership(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
func (p rlsStaff) StartStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, identity.ErrStepUpUnsupported
}
func (p rlsStaff) VerifyStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, identity.ErrStepUpUnsupported
}
func (p rlsStaff) UserIDBySubject(context.Context, string) (uuid.UUID, error) {
	return uuid.Nil, identity.ErrNotLinked
}

func TestRLS(t *testing.T) {
	adminDSN := rlsAdminDSN(t)
	ctx := context.Background()
	parent, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(parent.Close)

	name := "rlspr5" + strings.ReplaceAll(uuid.NewString(), "-", "") + "_test"
	if !strings.HasSuffix(name, "_test") {
		t.Fatal("child database name must end in _test")
	}
	if _, err := parent.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = parent.Exec(context.Background(), "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
	})

	adminURL, err := url.Parse(adminDSN)
	if err != nil || adminURL.Scheme == "" {
		t.Fatal("requires a postgres URL disposable _test database")
	}
	adminURL.Path = "/" + name
	childDSN := adminURL.String()
	child, err := pgxpool.New(ctx, childDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(child.Close)

	ensureRole(t, child, "syntropy_app", `CREATE ROLE syntropy_app NOLOGIN`)
	ensureRole(t, child, "syntropy_migrate", `CREATE ROLE syntropy_migrate NOLOGIN`)
	ensureRole(t, child, "syntropy_radius", `CREATE ROLE syntropy_radius NOLOGIN`)
	ensureRole(t, child, "syntropy_worker", `CREATE ROLE syntropy_worker BYPASSRLS NOLOGIN`)
	var super, bypass bool
	if err := child.QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname='syntropy_app'`).Scan(&super, &bypass); err != nil {
		t.Fatal(err)
	}
	if super || bypass {
		t.Fatal("syntropy_app must not bypass row level security")
	}

	if err := db.RunMigrations(childDSN, migrations.FS, "."); err != nil {
		t.Fatal(err)
	}

	appURL := *adminURL
	q := appURL.Query()
	q.Set("options", "-c role=syntropy_app")
	appURL.RawQuery = q.Encode()
	app, err := db.Connect(ctx, appURL.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	var who string
	if err := app.QueryRow(ctx, `SELECT current_user`).Scan(&who); err != nil {
		t.Fatal(err)
	}
	if who != "syntropy_app" {
		t.Fatalf("connection user %s", who)
	}

	orgA, orgB, orgC := uuid.New(), uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{orgA, orgB, orgC} {
		if id.String() == liveOrgID {
			t.Fatal("fixture collided with the live organization")
		}
	}
	userID := uuid.New()
	pass := "correct-horse"
	email := "rls-" + userID.String() + "@example.test"
	mustExec(t, child, `INSERT INTO organizations (id, name, status) VALUES ($1,'Org A','active'),($2,'Org B','suspended'),($3,'Org C','active')`, orgA, orgB, orgC)
	mustExec(t, child, `INSERT INTO users (id, email) VALUES ($1,$2)`, userID, email)
	mustExec(t, child, `INSERT INTO org_members (org_id, user_id, role, status, joined_at) VALUES ($1,$2,'owner','active',$3)`, orgA, userID, time.Now())
	siteA, siteB := uuid.New(), uuid.New()
	routerA, routerB := uuid.New(), uuid.New()
	mustExec(t, child, `INSERT INTO sites (id, org_id, name) VALUES ($1,$2,'A'),($3,$4,'B')`, siteA, orgA, siteB, orgB)
	mustExec(t, child, `INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier) VALUES
		($1,$2,$3,'gate','alpha1','nas-a'),($4,$5,$6,'gate','beta02','nas-b')`,
		routerA, orgA, siteA, routerB, orgB, siteB)
	mustExec(t, child, `INSERT INTO packages (org_id, name, price_kobo, duration_sec, rate_limit) VALUES
		($1,'day',5000,3600,'1M/1M'),($2,'day',5000,3600,'1M/1M')`, orgA, orgB)
	pin, err := bcrypt.GenerateFromPassword([]byte("1234"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, child, `INSERT INTO agents (org_id, name, phone, pin_hash) VALUES ($1,'Ada','08011112222',$2)`, orgA, string(pin))
	mustExec(t, child, `INSERT INTO nas (nasname, shortname, type, secret, description) VALUES ('10.1.1.1','rls-nas','other','not-a-real-secret','rls')`)

	kmsKey := []byte("0123456789abcdef0123456789abcdef")
	provider, err := kms.NewLocalProvider(kmsKey, "rls-test", 1)
	if err != nil {
		t.Fatal(err)
	}
	env, err := provider.Encrypt([]byte("whsec-test"), kms.AAD(orgA, kms.PurposePaystack))
	if err != nil {
		t.Fatal(err)
	}
	token := "wh-rls-" + uuid.NewString()
	mustExec(t, child, `INSERT INTO paystack_credentials (
		org_id, public_key, secret_ciphertext, secret_dek_wrapped, kms_key_id, key_version, webhook_path_token
	) VALUES ($1,'pk_test',$2,$3,$4,$5,$6)`, orgA, env.Ciphertext, env.DEKWrapped, env.KeyID, env.KeyVersion, token)
	mustExec(t, child, `INSERT INTO enrollment_tokens (router_id, org_id, token_hash, expires_at) VALUES ($1,$2,'enroll-hash',now()+interval '1 hour')`, routerA, orgA)
	acct := uuid.New()
	mustExec(t, child, `INSERT INTO customer_accounts (id, org_id, phone, password_hash) VALUES ($1,$2,'08000000001','x')`, acct, orgA)
	sess := make([]byte, 32)
	copy(sess, []byte("session-hash-for-rls-test-32b!!"))
	mustExec(t, child, `INSERT INTO customer_account_sessions (org_id, account_id, token_hash) VALUES ($1,$2,$3)`, orgA, acct, sess)
	mustExec(t, child, `INSERT INTO router_bootstrap_artifacts (
		org_id, router_id, path_token, rsc_body, zero_touch_cmd, download_url, expires_at
	) VALUES ($1,$2,'boot-rls','# rsc','/system','http://example.invalid',now()+interval '1 day')`, orgA, routerA)

	var n int
	if err := app.QueryRow(ctx, `SELECT count(*) FROM packages`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("empty GUC packages: %d %v", n, err)
	}
	if err := app.QueryRow(ctx, `SELECT count(*) FROM paystack_credentials`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("empty GUC paystack credentials: %d %v", n, err)
	}
	ctxA := auth.WithResolvedOrg(ctx, orgA)
	if err := app.QueryRow(ctxA, `SELECT count(*) FROM packages`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("org A packages: %d %v", n, err)
	}
	if err := app.QueryRow(ctxA, `SELECT count(*) FROM packages WHERE org_id=$1`, orgB).Scan(&n); err != nil || n != 0 {
		t.Fatalf("org A saw org B packages: %d %v", n, err)
	}
	var seen uuid.UUID
	if err := app.QueryRow(ctxA, `SELECT id FROM organizations`).Scan(&seen); err != nil || seen != orgA {
		t.Fatalf("org A organizations: %s %v", seen, err)
	}

	var plat, orgGUC string
	platCtx := middleware.WithPrincipal(ctx, &auth.Claims{UserID: userID, OrgID: orgA, Role: auth.RoleOwner, Typ: "member", Plat: true})
	if err := app.QueryRow(platCtx, `SELECT current_setting('syntropy.platform_admin', true), current_setting('syntropy.org_id', true)`).Scan(&plat, &orgGUC); err != nil {
		t.Fatal(err)
	}
	if plat == "on" || orgGUC != orgA.String() {
		t.Fatalf("plat claim on a tenant session set platform=%q org=%q", plat, orgGUC)
	}
	onCtx := auth.WithPlatformAdmin(ctx)
	if err := app.QueryRow(onCtx, `SELECT current_setting('syntropy.platform_admin', true)`).Scan(&plat); err != nil || plat != "on" {
		t.Fatalf("platform handler GUC: %q %v", plat, err)
	}

	tokens := auth.NewTokenService([]byte("0123456789abcdef0123456789abcdef"), []byte("abcdef0123456789abcdef0123456789"), time.Hour, 24*time.Hour)
	authSvc := auth.NewService(app, tokens)
	idp := rlsStaff{auth: authSvc, userID: userID, orgA: orgA, email: email, password: pass}
	authH := auth.NewHandler(authSvc).WithIdentity(idp)
	loginReq := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"email":"`+email+`","password":"`+pass+`"}`))
	loginRec := httptest.NewRecorder()
	authH.Login(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status %d", loginRec.Code)
	}
	var logged struct {
		Refresh string `json:"refresh_token"`
	}
	if err := json.Unmarshal(loginRec.Body.Bytes(), &logged); err != nil || logged.Refresh == "" {
		t.Fatal("login refresh missing")
	}
	var loginOrg *uuid.UUID
	if err := child.QueryRow(ctx, `SELECT org_id FROM audit_logs WHERE action='auth.login' AND metadata->>'email'=$1 AND outcome='success'`, email).Scan(&loginOrg); err != nil || loginOrg == nil || *loginOrg != orgA {
		t.Fatalf("login success audit: %v %v", loginOrg, err)
	}
	badReq := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"email":"`+email+`","password":"wrong-password"}`))
	badRec := httptest.NewRecorder()
	authH.Login(badRec, badReq)
	if badRec.Code != http.StatusUnauthorized {
		t.Fatalf("failed login status %d", badRec.Code)
	}
	var failNull bool
	if err := child.QueryRow(ctx, `SELECT org_id IS NULL FROM audit_logs WHERE action='auth.login' AND metadata->>'email'=$1 AND reason='AUTH_INVALID_CREDENTIALS'`, email).Scan(&failNull); err != nil || !failNull {
		t.Fatalf("failed login audit NULL: %v %v", failNull, err)
	}

	members, err := authSvc.ListMemberships(ctx, userID)
	if err != nil || len(members) != 1 || members[0].OrgID != orgA {
		t.Fatalf("list memberships: %+v %v", members, err)
	}

	orgH := orgs.NewHandler(orgs.NewService(app, provider)).WithAuth(authSvc).WithIdentity(idp)
	caller := &auth.Claims{UserID: userID, OrgID: orgA, Role: auth.RoleOwner, Typ: "member", Email: email}
	denyID := uuid.New()
	switchReq := httptest.NewRequest(http.MethodPost, "/v1/auth/switch-org", strings.NewReader(`{"org_id":"`+denyID.String()+`"}`))
	switchReq = switchReq.WithContext(middleware.WithPrincipal(switchReq.Context(), caller))
	switchRec := httptest.NewRecorder()
	orgH.SwitchOrg(switchRec, switchReq)
	if switchRec.Code != http.StatusForbidden {
		t.Fatalf("switch denial status %d", switchRec.Code)
	}
	var denyOrg uuid.UUID
	if err := child.QueryRow(ctx, `SELECT org_id FROM audit_logs WHERE action='auth.org_switch' AND metadata->>'target_org_id'=$1`, denyID.String()).Scan(&denyOrg); err != nil || denyOrg != orgA {
		t.Fatalf("switch denial audit org: %s %v", denyOrg, err)
	}
	mustExec(t, child, `INSERT INTO org_members (org_id, user_id, role, status, joined_at) VALUES ($1,$2,'admin','active',$3)`, orgC, userID, time.Now().Add(-time.Hour))
	okReq := httptest.NewRequest(http.MethodPost, "/v1/auth/switch-org", strings.NewReader(`{"org_id":"`+orgC.String()+`"}`))
	okReq = okReq.WithContext(middleware.WithPrincipal(okReq.Context(), caller))
	okRec := httptest.NewRecorder()
	orgH.SwitchOrg(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("switch success status %d", okRec.Code)
	}
	var switched uuid.UUID
	if err := child.QueryRow(ctx, `SELECT org_id FROM audit_logs WHERE action='auth.org_switch' AND outcome='success' AND metadata->>'from_org_id'=$1`, orgA.String()).Scan(&switched); err != nil || switched != orgC {
		t.Fatalf("switch success audit org: %s %v", switched, err)
	}
	members, err = authSvc.ListMemberships(ctx, userID)
	if err != nil || len(members) != 2 {
		t.Fatalf("list memberships after second org: %d %v", len(members), err)
	}

	fl := fleet.NewService(app, provider, nil, "127.0.0.1", "127.0.0.1:51820", "", "localhost", "http://localhost")
	rt, _, err := fl.ResolveRouterBySlug(ctx, "alpha1")
	if err != nil || rt.OrgID != orgA || rt.PortalSlug != "alpha1" {
		t.Fatalf("fleet slug: %+v %v", rt.PortalSlug, err)
	}
	accounts := customeraccounts.NewService(app)
	gotOrg, gotID, canonical, err := accounts.RouterBySlugForTest(ctx, "alpha1")
	if err != nil || gotOrg != orgA || gotID != routerA || canonical != "alpha1" {
		t.Fatalf("routerBySlug: %s %s %s %v", gotOrg, gotID, canonical, err)
	}
	if _, _, err := fl.ResolveRouterBySlug(ctx, "main"); !errors.Is(err, fleet.ErrNotFound) {
		t.Fatalf("fleet sole count should not collapse onto the active router: %v", err)
	}
	soleOrg, soleID, soleSlug, err := accounts.RouterForTest(ctx, "main")
	if err != nil || soleOrg != orgA || soleID != routerA || soleSlug != "alpha1" {
		t.Fatalf("customer sole fallback: %s %s %s %v", soleOrg, soleID, soleSlug, err)
	}
	if _, _, _, err := accounts.RouterBySlugForTest(ctx, "main"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("routerBySlug must not fall back: %v", err)
	}

	var enrollOrg uuid.UUID
	if err := app.QueryRow(ctx, `SELECT org_id FROM syntropy_enrollment_org($1)`, "enroll-hash").Scan(&enrollOrg); err != nil || enrollOrg != orgA {
		t.Fatalf("enrollment definer: %s %v", enrollOrg, err)
	}
	var sessOrg *uuid.UUID
	if err := app.QueryRow(ctx, `SELECT syntropy_customer_session_org($1)`, sess).Scan(&sessOrg); err != nil || sessOrg == nil || *sessOrg != orgA {
		t.Fatalf("customer session definer: %v %v", sessOrg, err)
	}
	var bootOrg uuid.UUID
	if err := app.QueryRow(ctx, `SELECT org_id FROM syntropy_bootstrap_artifact($1)`, "boot-rls").Scan(&bootOrg); err != nil || bootOrg != orgA {
		t.Fatalf("bootstrap definer: %s %v", bootOrg, err)
	}

	agentH := agents.NewHandler(agents.NewService(app, tokens))
	agentReq := httptest.NewRequest(http.MethodPost, "/v1/auth/agent/login", strings.NewReader(`{"phone":"08011112222","pin":"1234"}`))
	agentRec := httptest.NewRecorder()
	agentH.Login(agentRec, agentReq)
	if agentRec.Code != http.StatusOK {
		t.Fatalf("agent login status %d", agentRec.Code)
	}
	var agentAudit uuid.UUID
	if err := child.QueryRow(ctx, `SELECT org_id FROM audit_logs WHERE action='auth.agent_login' AND metadata->>'phone'='08011112222' AND outcome='success'`).Scan(&agentAudit); err != nil || agentAudit != orgA {
		t.Fatalf("agent audit: %s %v", agentAudit, err)
	}

	creds := credentials.NewService(app, provider, "http://localhost")
	if _, err := creds.ResolveOrgByWebhookToken(ctx, "paystack", token); err != nil {
		t.Fatalf("webhook org lookup: %v", err)
	}
	if _, err := creds.DecryptPaystackSecret(ctx, orgA); err == nil {
		t.Fatal("empty GUC read a paystack secret")
	}
	wh := webhooks.NewHandler(app, nil, creds)
	unknownRec := httptest.NewRecorder()
	wh.Paystack(unknownRec, webhookRequest("no-such-token"))
	if unknownRec.Code != http.StatusNotFound {
		t.Fatalf("unknown webhook status %d", unknownRec.Code)
	}
	var unknownNull bool
	if err := child.QueryRow(ctx, `SELECT org_id IS NULL FROM audit_logs WHERE action='payment.webhook' AND reason='WEBHOOK_TOKEN_UNKNOWN'`).Scan(&unknownNull); err != nil || !unknownNull {
		t.Fatalf("unknown webhook audit: %v %v", unknownNull, err)
	}
	knownRec := httptest.NewRecorder()
	wh.Paystack(knownRec, webhookRequest(token))
	if knownRec.Code != http.StatusUnauthorized {
		t.Fatalf("webhook signature status %d", knownRec.Code)
	}
	var hookOrg uuid.UUID
	if err := child.QueryRow(ctx, `SELECT org_id FROM audit_logs WHERE action='payment.webhook' AND reason='WEBHOOK_SIGNATURE_INVALID'`).Scan(&hookOrg); err != nil || hookOrg != orgA {
		t.Fatalf("webhook audit org: %s %v", hookOrg, err)
	}

	created, err := orgs.NewService(app, provider).Create(ctx, orgs.CreateOrgRequest{
		Name: "Created", OwnerEmail: "owner-" + uuid.NewString() + "@example.test", OwnerPassword: "long-enough-password", OwnerName: "Owner",
	})
	if err != nil || created.ID == uuid.Nil || created.ID.String() == liveOrgID {
		t.Fatalf("org create: %+v %v", created.ID, err)
	}
	if err := app.QueryRow(ctx, `SELECT count(*) FROM organizations WHERE id=$1`, created.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("empty GUC saw created org: %d %v", n, err)
	}
	if err := app.QueryRow(auth.WithResolvedOrg(ctx, created.ID), `SELECT name FROM organizations WHERE id=$1`, created.ID).Scan(&who); err != nil || who != "Created" {
		t.Fatalf("created org read: %s %v", who, err)
	}
	if _, err := app.Exec(ctxA, `INSERT INTO organizations (id, name) VALUES ($1,'other company')`, uuid.New()); err == nil {
		t.Fatal("tenant inserted another organization")
	}

	assertNasColumn(t, child, "syntropy_app")
	assertNasColumn(t, child, "syntropy_worker")
	assertNasColumn(t, child, "syntropy_radius")
	if err := queryDenied(app.Query(ctx, `SELECT secret FROM nas`)); err != nil {
		t.Fatal(err)
	}
	if err := app.QueryRow(ctx, `SELECT nasname FROM nas WHERE shortname='rls-nas'`).Scan(&who); err != nil || who != "10.1.1.1" {
		t.Fatalf("nasname: %s %v", who, err)
	}
}

func webhookRequest(token string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("pathToken", token)
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/paystack/"+token, strings.NewReader(`{}`))
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func rlsAdminDSN(t *testing.T) string {
	t.Helper()
	for _, key := range []string{"CUSTOMER_ACCOUNTS_TEST_DATABASE_URL", "FINANCE_TEST_DATABASE_URL"} {
		dsn := os.Getenv(key)
		if dsn == "" {
			continue
		}
		cfg, err := pgxpool.ParseConfig(dsn)
		if err != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
			t.Fatal("requires disposable _test database")
		}
		return dsn
	}
	t.Skip("CUSTOMER_ACCOUNTS_TEST_DATABASE_URL and FINANCE_TEST_DATABASE_URL are unset")
	return ""
}

func ensureRole(t *testing.T, pool *pgxpool.Pool, name, create string) {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname=$1)`, name).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		return
	}
	if _, err := pool.Exec(context.Background(), create); err != nil {
		t.Fatal(err)
	}
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func assertNasColumn(t *testing.T, pool *pgxpool.Pool, role string) {
	t.Helper()
	conn, err := pool.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(context.Background(), "SET ROLE "+pgx.Identifier{role}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(context.Background(), "RESET ROLE")
	if err := queryDenied(conn.Query(context.Background(), `SELECT secret FROM nas`)); err != nil {
		t.Fatalf("%s secret: %v", role, err)
	}
	var name string
	if err := conn.QueryRow(context.Background(), `SELECT nasname FROM nas LIMIT 1`).Scan(&name); err != nil || name == "" {
		t.Fatalf("%s nasname: %v", role, err)
	}
}

func queryDenied(rows pgx.Rows, err error) error {
	if err != nil {
		if pgDenied(err) {
			return nil
		}
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return errors.New("nas.secret was readable")
	}
	if err = rows.Err(); err != nil {
		if pgDenied(err) {
			return nil
		}
		return err
	}
	return errors.New("nas.secret was readable")
}

func pgDenied(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42501"
}
