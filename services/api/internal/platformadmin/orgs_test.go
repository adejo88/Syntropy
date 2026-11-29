package platformadmin

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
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
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/identity"
	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
	"github.com/salanium/syntropy/services/api/migrations"
)

func TestPlatformRouteGuards(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	h := &Handler{}
	router := platformRouter(h, tokens)
	orgID := uuid.New()
	userID := uuid.New()

	member, _, err := tokens.IssueAccessFull(userID, orgID, auth.RoleOwner, "ops@example.com", "member", false)
	if err != nil {
		t.Fatal(err)
	}
	plat, _, err := tokens.IssueAccessFull(userID, orgID, auth.RoleOwner, "ops@example.com", "member", true)
	if err != nil {
		t.Fatal(err)
	}

	status := post(router, "/v1/platform/orgs/"+orgID.String()+"/suspend", member, `{"confirm_name":"x"}`)
	if status != http.StatusForbidden {
		t.Fatalf("non-plat token suspend: %d, want 403", status)
	}
	for _, path := range []string{
		"/v1/platform/orgs",
		"/v1/platform/orgs/" + orgID.String() + "/subscription",
		"/v1/platform/plans",
	} {
		if code := getRec(router, path, member).Code; code != http.StatusForbidden {
			t.Fatalf("owner token %s: %d, want 403", path, code)
		}
	}
	status = post(router, "/v1/platform/orgs/"+orgID.String()+"/suspend", member, `{"confirm_name":"x"}`)
	if status != http.StatusForbidden {
		t.Fatalf("non-plat token suspend: %d, want 403", status)
	}

	live := protectedOrgID.String()
	for _, path := range []string{"/suspend", "/delete", "/export"} {
		rec := postRec(router, "/v1/platform/orgs/"+live+path, plat, `{"confirm_name":"live","confirm":"delete"}`)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "LIVE_ORG_PROTECTED") {
			t.Fatalf("%s live org: %d %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestPlatformOrgDirectorySuspendAndSupport(t *testing.T) {
	adminPool, app := platformDB(t)
	ctx := context.Background()
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	h := NewHandler(app, tokens)
	router := platformRouter(h, tokens)

	home := uuid.New()
	fixture := uuid.New()
	if home == protectedOrgID || fixture == protectedOrgID {
		t.Fatal("fixture collided with the live organization")
	}
	adminID := uuid.New()
	fixtureUser := uuid.New()
	otherID := uuid.New()
	noMember := uuid.New()
	entID := uuid.New()
	const (
		password    = "fixture-password-1"
		adminEmail  = "platform-admin@example.test"
		fixtureMail = "fixture-member@example.test"
		otherMail   = "other-member@example.test"
		phone       = "08039990001"
		nasSecret   = "nas-secret-not-for-export"
	)
	adminEmailAddr := adminEmail
	_ = adminEmailAddr
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := adminPool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id, name) VALUES ($1,'Platform Home'),($2,'Fixture Org')`, home, fixture)
	exec(`UPDATE organizations SET radius_secret_ciphertext = '\xdeadbeef' WHERE id = $1`, fixture)
	exec(`INSERT INTO users(id, email, is_platform_admin) VALUES
		($1,$2,true),($3,$4,false),($5,$6,false),($7,'nomember@example.test',false)`,
		adminID, adminEmail, fixtureUser, fixtureMail, otherID, otherMail, noMember)
	exec(`INSERT INTO org_members(org_id, user_id, role, status, joined_at) VALUES
		($1,$2,'owner','active',now()),($3,$4,'owner','active',now()),($1,$5,'viewer','active',now())`,
		home, adminID, fixture, fixtureUser, otherID)
	exec(`INSERT INTO customers(org_id, phone) VALUES ($1,$2)`, fixture, phone)
	exec(`INSERT INTO nas(nasname, shortname, secret, org_id) VALUES ($1,$2,$3,$4)`,
		"10.9.9."+fixture.String()[:3], "pr6-"+fixture.String()[:8], nasSecret, fixture)
	exec(`INSERT INTO entitlements(id, org_id, source, package_snapshot, starts_at, expires_at, status)
		VALUES ($1,$2,'admin','{}',now(),now()+interval '1 day','active')`, entID, fixture)
	username := "e_" + entID.String()
	exec(`INSERT INTO radcheck(username, attribute, op, value) VALUES ($1,'Cleartext-Password',':=','radius-still-there')`, username)
	exec(`INSERT INTO platform_plans (code, interval, amount_kobo, currency, max_sites, max_routers, paystack_plan_code, active)
		VALUES ('syntropy-monthly','monthly',2500000,'NGN',1,2,'PLN_secret',true)`)
	trialEnd := time.Now().Add(48 * time.Hour).UTC()
	exec(`INSERT INTO org_subscriptions (org_id, status, billing_source, trial_ends_at, paystack_customer_code, paystack_subscription_code)
		VALUES ($1,'trialing','operator',$2,'CUS_secret','SUB_secret')`, fixture, trialEnd)

	var hidden int
	if err := app.QueryRow(ctx, `SELECT count(*) FROM platform_list_organizations()`).Scan(&hidden); err != nil || hidden != 0 {
		t.Fatalf("directory without platform GUC: %d %v", hidden, err)
	}

	plat, _, err := tokens.IssueAccessFull(adminID, home, auth.RoleOwner, adminEmail, "member", true)
	if err != nil {
		t.Fatal(err)
	}
	authSvc := auth.NewService(app, tokens)
	if _, err := authSvc.Membership(ctx, fixtureUser, false); err != nil {
		t.Fatal(err)
	}

	ownerTok, _, err := tokens.IssueAccessFull(fixtureUser, fixture, auth.RoleOwner, fixtureMail, "member", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"/v1/platform/orgs",
		"/v1/platform/orgs/" + fixture.String() + "/subscription",
		"/v1/platform/plans",
	} {
		if code := getRec(router, path, ownerTok).Code; code != http.StatusForbidden {
			t.Fatalf("owner token %s: %d, want 403", path, code)
		}
	}

	rec := getRec(router, "/v1/platform/orgs", plat)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Fixture Org") {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var directory struct {
		Organizations []struct {
			ID                 string  `json:"id"`
			Name               string  `json:"name"`
			Status             string  `json:"status"`
			SubscriptionStatus *string `json:"subscription_status"`
		} `json:"organizations"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &directory); err != nil {
		t.Fatal(err)
	}
	var sawFixture bool
	for _, org := range directory.Organizations {
		if org.ID != fixture.String() {
			continue
		}
		sawFixture = true
		if org.Name != "Fixture Org" || org.Status != "active" || org.SubscriptionStatus == nil || *org.SubscriptionStatus != "trialing" {
			t.Fatalf("directory shape: %+v", org)
		}
	}
	if !sawFixture {
		t.Fatalf("directory missing fixture: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "CUS_secret") || strings.Contains(rec.Body.String(), "SUB_secret") || strings.Contains(rec.Body.String(), "PLN_secret") {
		t.Fatal("directory contained a paystack identifier")
	}
	rec = getRec(router, "/v1/platform/orgs/"+fixture.String(), plat)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"active"`) {
		t.Fatalf("get: %d %s", rec.Code, rec.Body.String())
	}
	rec = getRec(router, "/v1/platform/orgs/"+fixture.String()+"/subscription", plat)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"trialing"`) || !strings.Contains(rec.Body.String(), `"billing_source":"operator"`) || !strings.Contains(rec.Body.String(), `"amount_kobo":2500000`) {
		t.Fatalf("subscription: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "CUS_secret") || strings.Contains(rec.Body.String(), "SUB_secret") || strings.Contains(rec.Body.String(), "PLN_secret") || strings.Contains(rec.Body.String(), "paystack") {
		t.Fatal("subscription read contained a paystack identifier")
	}
	var unseen int
	if err := app.QueryRow(ctx, `SELECT count(*) FROM platform_read_org_subscription($1)`, fixture).Scan(&unseen); err != nil || unseen != 0 {
		t.Fatalf("subscription visible without platform GUC: %d %v", unseen, err)
	}
	rec = getRec(router, "/v1/platform/plans", plat)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"code":"syntropy-monthly"`) || !strings.Contains(rec.Body.String(), `"amount_kobo":2500000`) || strings.Contains(rec.Body.String(), "PLN_secret") {
		t.Fatalf("plans: %d %s", rec.Code, rec.Body.String())
	}

	rec = postRec(router, "/v1/platform/orgs/"+fixture.String()+"/suspend", plat, `{"confirm_name":"wrong"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "ORG_NAME_MISMATCH") {
		t.Fatalf("mismatch: %d %s", rec.Code, rec.Body.String())
	}
	if status := orgStatus(t, adminPool, fixture); status != "active" {
		t.Fatalf("status after mismatch %s", status)
	}

	_, err = app.Exec(ctx, `SELECT syntropy_platform_set_org_status($1,'suspended',$2)`, fixture, adminID)
	if err == nil {
		t.Fatal("status definer ran without the platform GUC")
	}
	if status := orgStatus(t, adminPool, fixture); status != "active" {
		t.Fatalf("status after ungated call %s", status)
	}

	rec = postRec(router, "/v1/platform/orgs/"+fixture.String()+"/suspend", plat, `{"confirm_name":"Fixture Org"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("suspend: %d %s", rec.Code, rec.Body.String())
	}
	if status := orgStatus(t, adminPool, fixture); status != "suspended" {
		t.Fatalf("status %s", status)
	}
	if _, err := authSvc.Membership(ctx, fixtureUser, false); !errors.Is(err, auth.ErrOrgNotActive) {
		t.Fatalf("membership after suspend: %v", err)
	}
	var radValue string
	if err := adminPool.QueryRow(ctx, `SELECT value FROM radcheck WHERE username=$1 AND attribute='Cleartext-Password'`, username).Scan(&radValue); err != nil || radValue != "radius-still-there" {
		t.Fatalf("radius row after suspend: %q %v", radValue, err)
	}
	var coa int
	if err := adminPool.QueryRow(ctx, `
		SELECT count(*) FROM outbox
		WHERE org_id=$1 AND event_type='coa_disconnect' AND payload->>'entitlement_id'=$2
	`, fixture, entID.String()).Scan(&coa); err != nil || coa != 1 {
		t.Fatalf("coa rows %d %v", coa, err)
	}
	var action string
	if err := adminPool.QueryRow(ctx, `
		SELECT action FROM audit_logs WHERE org_id=$1 AND action='platform.org_suspend'
	`, fixture).Scan(&action); err != nil {
		t.Fatal(err)
	}

	rec = postRec(router, "/v1/platform/orgs/"+fixture.String()+"/support-session", plat, "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "refresh_token") {
		t.Fatalf("support: %d %s", rec.Code, rec.Body.String())
	}
	var issued struct {
		GrantID     uuid.UUID `json:"grant_id"`
		ReadOnly    bool      `json:"read_only"`
		AccessToken string    `json:"access_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &issued); err != nil || issued.GrantID == uuid.Nil || !issued.ReadOnly || issued.AccessToken != "" {
		t.Fatalf("support grant: %v %s", err, rec.Body.String())
	}
	if post(router, "/v1/platform/orgs/"+fixture.String()+"/support-session/end", plat, "") != http.StatusOK {
		t.Fatal("end support")
	}
	if err := adminPool.QueryRow(ctx, `
		SELECT action FROM audit_logs WHERE org_id=$1 AND action='platform.support_exit'
	`, fixture).Scan(&action); err != nil {
		t.Fatal(err)
	}

	rec = postRec(router, "/v1/platform/orgs/"+fixture.String()+"/export", plat, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("export: %d %s", rec.Code, rec.Body.String())
	}
	var exported struct {
		ExportID uuid.UUID `json:"export_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &exported); err != nil || exported.ExportID == uuid.Nil {
		t.Fatalf("export id: %v %s", err, rec.Body.String())
	}
	if err := app.QueryRow(ctx, `SELECT count(*) FROM platform_org_exports`).Scan(&hidden); err != nil || hidden != 0 {
		t.Fatalf("tenant saw export rows: %d %v", hidden, err)
	}
	var stored int
	if err := adminPool.QueryRow(ctx, `SELECT count(*) FROM platform_org_exports WHERE id=$1`, exported.ExportID).Scan(&stored); err != nil || stored != 1 {
		t.Fatalf("stored export %d %v", stored, err)
	}

	failReq := exportRequest(adminID, home, adminEmail, fixture, exported.ExportID)
	h.DownloadExport(&failWriter{}, failReq)
	if err := adminPool.QueryRow(ctx, `SELECT count(*) FROM platform_org_exports WHERE id=$1`, exported.ExportID).Scan(&stored); err != nil || stored != 1 {
		t.Fatalf("failed write deleted the export: %d %v", stored, err)
	}

	rec = getRec(router, "/v1/platform/orgs/"+fixture.String()+"/exports/"+exported.ExportID.String(), plat)
	if rec.Code != http.StatusOK || len(rec.Body.Bytes()) < 2 || rec.Body.Bytes()[0] != 0x1f || rec.Body.Bytes()[1] != 0x8b {
		t.Fatalf("download: %d %d bytes", rec.Code, rec.Body.Len())
	}
	plain := gunzip(t, rec.Body.Bytes())
	if !bytes.Contains(plain, []byte(phone)) || !bytes.Contains(plain, []byte("Fixture Org")) {
		t.Fatal("export omitted the organization or customer phone")
	}
	if bytes.Contains(plain, []byte(nasSecret)) || bytes.Contains(plain, []byte("deadbeef")) || bytes.Contains(plain, []byte(password)) {
		t.Fatal("export contained a secret or password hash")
	}
	if getRec(router, "/v1/platform/orgs/"+fixture.String()+"/exports/"+exported.ExportID.String(), plat).Code != http.StatusNotFound {
		t.Fatal("second download was not 404")
	}
	if err := adminPool.QueryRow(ctx, `
		SELECT action FROM audit_logs WHERE org_id=$1 AND action='platform.org_export_download'
	`, fixture).Scan(&action); err != nil {
		t.Fatal(err)
	}

	if post(router, "/v1/platform/orgs/"+fixture.String()+"/restore", plat, `{"confirm_name":"Fixture Org"}`) != http.StatusOK {
		t.Fatal("restore")
	}
	if _, err := authSvc.Membership(ctx, fixtureUser, false); err != nil {
		t.Fatalf("membership after restore: %v", err)
	}

	var usersBefore int
	if err := adminPool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&usersBefore); err != nil {
		t.Fatal(err)
	}
	rec = postRec(router, "/v1/platform/admins", plat, `{"email":"missing@example.test"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing user: %d %s", rec.Code, rec.Body.String())
	}
	rec = postRec(router, "/v1/platform/admins", plat, `{"email":"nomember@example.test"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "MEMBERSHIP_REQUIRED") {
		t.Fatalf("no membership: %d %s", rec.Code, rec.Body.String())
	}
	var usersAfter int
	if err := adminPool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&usersAfter); err != nil || usersAfter != usersBefore {
		t.Fatalf("grant created a user: %d -> %d %v", usersBefore, usersAfter, err)
	}
	var orgs int
	if err := adminPool.QueryRow(ctx, `SELECT count(*) FROM organizations`).Scan(&orgs); err != nil || orgs != 2 {
		t.Fatalf("org count %d", orgs)
	}
	rec = postRec(router, "/v1/platform/admins", plat, `{"email":"`+otherMail+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("grant: %d %s", rec.Code, rec.Body.String())
	}
	var flagged bool
	if err := adminPool.QueryRow(ctx, `SELECT is_platform_admin FROM users WHERE id=$1`, otherID).Scan(&flagged); err != nil || !flagged {
		t.Fatalf("flag %v %v", flagged, err)
	}
	if err := adminPool.QueryRow(ctx, `
		SELECT action FROM audit_logs WHERE action='platform.admin_grant' AND entity_id=$1 AND org_id IS NULL
	`, otherID).Scan(&action); err != nil {
		t.Fatal(err)
	}
	if post(router, "/v1/platform/admins/"+otherID.String()+"/revoke", plat, "") != http.StatusOK {
		t.Fatal("revoke")
	}
	if err := adminPool.QueryRow(ctx, `SELECT is_platform_admin FROM users WHERE id=$1`, otherID).Scan(&flagged); err != nil || flagged {
		t.Fatalf("flag still set %v %v", flagged, err)
	}
	rec = postRec(router, "/v1/platform/admins/"+adminID.String()+"/revoke", plat, "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "LAST_PLATFORM_ADMIN") {
		t.Fatalf("last admin: %d %s", rec.Code, rec.Body.String())
	}
	if err := adminPool.QueryRow(ctx, `SELECT is_platform_admin FROM users WHERE id=$1`, adminID).Scan(&flagged); err != nil || !flagged {
		t.Fatalf("last flag cleared %v %v", flagged, err)
	}

	rec = postRec(router, "/v1/platform/orgs/"+fixture.String()+"/delete", plat, `{"confirm_name":"Fixture Org","confirm":"no"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("bad confirm: %d %s", rec.Code, rec.Body.String())
	}
	if post(router, "/v1/platform/orgs/"+fixture.String()+"/delete", plat, `{"confirm_name":"Fixture Org","confirm":"delete"}`) != http.StatusOK {
		t.Fatal("delete")
	}
	if status := orgStatus(t, adminPool, fixture); status != "deleted" {
		t.Fatalf("deleted status %s", status)
	}
	if _, err := authSvc.Membership(ctx, fixtureUser, false); !errors.Is(err, auth.ErrOrgNotActive) {
		t.Fatalf("membership after delete: %v", err)
	}

	oldID := uuid.New()
	exec(`INSERT INTO platform_org_exports(id, org_id, requested_by, payload, created_at)
		VALUES ($1,$2,$3,'\x1f8b',$4)`, oldID, home, adminID, time.Now().Add(-25*time.Hour))
	n, err := SweepExpiredExports(ctx, adminPool)
	if err != nil || n < 1 {
		t.Fatalf("sweep %d %v", n, err)
	}
	if err := adminPool.QueryRow(ctx, `SELECT count(*) FROM platform_org_exports WHERE id=$1`, oldID).Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("old export remained %d %v", stored, err)
	}
}

func platformRouter(h *Handler, tokens *auth.TokenService) http.Handler {
	r := chi.NewRouter()
	r.Route("/v1", func(r chi.Router) {
		r.Use(middleware.Authenticate(claimParser{tokens: tokens}))
		r.Use(middleware.RequireTyp("member"))
		r.Group(func(r chi.Router) {
			r.Use(middleware.RequirePlatformAdmin())
			lookup := func(context.Context, uuid.UUID) (string, error) { return middleware.PlatformRoleSuperadmin, nil }
			if h.svc != nil {
				lookup = middleware.DBPlatformRoleLookup(h.svc.pool)
			}
			r.Use(middleware.RequireLivePlatformRole(lookup))
			h.Mount(r)
		})
	})
	return r
}

// claimParser reads a token the test already signed. It does not mint a session.
type claimParser struct {
	tokens *auth.TokenService
}

func (p claimParser) ValidateAccess(_ context.Context, raw string) (identity.Principal, error) {
	claims, err := p.tokens.ParseAccess(raw)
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

func (p claimParser) Login(context.Context, identity.LoginCommand) (identity.Session, error) {
	return identity.Session{}, identity.ErrProviderUnavailable
}
func (p claimParser) Refresh(context.Context, identity.RefreshCommand) (identity.Session, error) {
	return identity.Session{}, identity.ErrProviderUnavailable
}
func (p claimParser) Logout(context.Context, string) error { return identity.ErrProviderUnavailable }
func (p claimParser) SwitchOrganization(context.Context, identity.SwitchCommand) (identity.Session, error) {
	return identity.Session{}, identity.ErrProviderUnavailable
}
func (p claimParser) RevokeUser(context.Context, uuid.UUID) error {
	return identity.ErrProviderUnavailable
}
func (p claimParser) RevokeMembership(context.Context, uuid.UUID, uuid.UUID) error {
	return identity.ErrProviderUnavailable
}
func (p claimParser) StartStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, identity.ErrProviderUnavailable
}
func (p claimParser) VerifyStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, identity.ErrProviderUnavailable
}
func (p claimParser) UserIDBySubject(context.Context, string) (uuid.UUID, error) {
	return uuid.Nil, identity.ErrProviderUnavailable
}

func patchRec(router http.Handler, path, token, body string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(http.MethodPatch, path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func deleteRec(router http.Handler, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodDelete, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func post(router http.Handler, path, token, body string) int {
	return postRec(router, path, token, body).Code
}

func postRec(router http.Handler, path, token, body string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(http.MethodPost, path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func getRec(router http.Handler, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func orgStatus(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) string {
	t.Helper()
	if id == protectedOrgID {
		t.Fatal("refusing to read a status check that could target the live organization update path")
	}
	var status string
	if err := pool.QueryRow(context.Background(), `SELECT status FROM organizations WHERE id=$1 AND id <> $2`, id, protectedOrgID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func gunzip(t *testing.T, raw []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func exportRequest(userID, home uuid.UUID, email string, orgID, exportID uuid.UUID) *http.Request {
	ctx := middleware.WithPlatformAdmin(middleware.WithPrincipal(context.Background(), &auth.Claims{
		UserID: userID,
		OrgID:  home,
		Role:   auth.RoleOwner,
		Typ:    "member",
		Email:  email,
		Plat:   true,
	}))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("orgId", orgID.String())
	rctx.URLParams.Add("exportId", exportID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req := httptest.NewRequest(http.MethodGet, "/v1/platform/orgs/"+orgID.String()+"/exports/"+exportID.String(), nil)
	return req.WithContext(ctx)
}

type failWriter struct {
	h    http.Header
	code int
}

func (f *failWriter) Header() http.Header {
	if f.h == nil {
		f.h = http.Header{}
	}
	return f.h
}

func (f *failWriter) WriteHeader(code int) { f.code = code }

func (f *failWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func platformDB(t *testing.T) (admin *pgxpool.Pool, app *pgxpool.Pool) {
	t.Helper()
	dsn := platformAdminDSN(t)
	ctx := context.Background()
	parent, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(parent.Close)
	name := "pr6" + strings.ReplaceAll(uuid.NewString(), "-", "") + "_test"
	if !strings.HasSuffix(name, "_test") {
		t.Fatal("child database name must end in _test")
	}
	if _, err := parent.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = parent.Exec(context.Background(), "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
	})
	adminURL, err := url.Parse(dsn)
	if err != nil || adminURL.Scheme == "" {
		t.Fatal("requires a postgres URL for a disposable _test database")
	}
	adminURL.Path = "/" + name
	admin, err = pgxpool.New(ctx, adminURL.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	ensureRole(t, admin, "syntropy_app", `CREATE ROLE syntropy_app NOLOGIN`)
	ensureRole(t, admin, "syntropy_migrate", `CREATE ROLE syntropy_migrate NOLOGIN`)
	ensureRole(t, admin, "syntropy_worker", `CREATE ROLE syntropy_worker BYPASSRLS NOLOGIN`)
	if err := db.RunMigrations(adminURL.String(), migrations.FS, "."); err != nil {
		t.Fatal(err)
	}
	appURL := *adminURL
	q := appURL.Query()
	q.Set("options", "-c role=syntropy_app")
	appURL.RawQuery = q.Encode()
	app, err = db.Connect(ctx, appURL.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	var who string
	if err := app.QueryRow(ctx, `SELECT current_user`).Scan(&who); err != nil || who != "syntropy_app" {
		t.Fatalf("connection user %s %v", who, err)
	}
	return admin, app
}

func platformAdminDSN(t *testing.T) string {
	t.Helper()
	for _, key := range []string{"CUSTOMER_ACCOUNTS_TEST_DATABASE_URL", "FINANCE_TEST_DATABASE_URL"} {
		dsn := os.Getenv(key)
		if dsn == "" {
			continue
		}
		cfg, err := pgxpool.ParseConfig(dsn)
		if err != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
			t.Fatal("requires a disposable database whose name ends in _test")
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
	if !exists {
		if _, err := pool.Exec(context.Background(), create); err != nil {
			t.Fatal(err)
		}
	}
}
