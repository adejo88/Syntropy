package platformadmin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

func sendRec(router http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestPlatformConsoleReadsAndRoles(t *testing.T) {
	adminPool, app := platformDB(t)
	ctx := context.Background()
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	h := NewHandler(app, tokens)
	router := platformRouter(h, tokens)

	home, org := uuid.New(), uuid.New()
	superID, supportID, member := uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := adminPool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id, name) VALUES ($1,'Console Home'),($2,'Console Fixture')`, home, org)
	// First flagged admin defaults to superadmin, the next to support.
	exec(`INSERT INTO users(id, email, password_hash, is_platform_admin) VALUES ($1,'super@example.test','x',true)`, superID)
	exec(`INSERT INTO users(id, email, password_hash, is_platform_admin) VALUES ($1,'support@example.test','x',true)`, supportID)
	exec(`INSERT INTO users(id, email, password_hash) VALUES ($1,'tenant.owner@example.test','x')`, member)
	exec(`INSERT INTO org_members(org_id, user_id, role, status, joined_at) VALUES
		($1,$2,'owner','active',now()),($1,$3,'owner','active',now()),($4,$5,'owner','active',now())`,
		home, superID, supportID, org, member)
	site := uuid.New()
	exec(`INSERT INTO sites(id, org_id, name) VALUES ($1,$2,'Main')`, site, org)
	exec(`INSERT INTO routers(org_id, site_id, name, portal_slug, nas_identifier, router_admin_password, telemetry_token, wg_public_key, last_handshake_at)
		VALUES ($1,$2,'r-online','slug-on','nas-on','ROUTER_PW_SECRET','TELEMETRY_SECRET','WGKEY_SECRET',now()),
		       ($1,$2,'r-offline','slug-off','nas-off',NULL,NULL,NULL,now()-interval '2 hours')`, org, site)

	var role string
	if err := adminPool.QueryRow(ctx, `SELECT platform_role FROM users WHERE id=$1`, supportID).Scan(&role); err != nil || role != "support" {
		t.Fatalf("second admin role %q %v", role, err)
	}
	issue := func(id uuid.UUID, email string) string {
		tok, _, err := tokens.IssueAccessFull(id, home, auth.RoleOwner, email, "member", true)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	sup := issue(superID, "super@example.test")
	ro := issue(supportID, "support@example.test")

	// Direct calls without the GUC see nothing.
	if _, err := app.Exec(ctx, `SELECT platform_stats()`); err == nil {
		t.Fatal("platform_stats without the platform GUC must fail")
	}

	rec := getRec(router, "/v1/platform/stats", ro)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"routers_total": 2`) && !strings.Contains(rec.Body.String(), `"routers_total":2`) {
		t.Fatalf("stats: %d %s", rec.Code, rec.Body.String())
	}

	rec = getRec(router, "/v1/platform/routers?org_id="+org.String(), ro)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, `"total":2`) {
		t.Fatalf("fleet: %d %s", rec.Code, body)
	}
	for _, leak := range []string{"ROUTER_PW_SECRET", "TELEMETRY_SECRET", "WGKEY_SECRET"} {
		if strings.Contains(body, leak) {
			t.Fatalf("fleet leaked %s", leak)
		}
	}
	rec = getRec(router, "/v1/platform/routers?status=offline_1h", ro)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "r-offline") || strings.Contains(rec.Body.String(), "r-online") {
		t.Fatalf("fleet filter: %s", rec.Body.String())
	}
	if c := getRec(router, "/v1/platform/routers?status=bogus", ro).Code; c != 400 {
		t.Fatalf("bad filter %d", c)
	}
	var list struct {
		Routers []FleetRouter `json:"routers"`
	}
	_ = json.Unmarshal([]byte(body), &list)
	rec = getRec(router, "/v1/platform/routers/"+list.Routers[0].ID.String(), ro)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "SECRET") {
		t.Fatalf("router detail: %d %s", rec.Code, rec.Body.String())
	}
	if c := getRec(router, "/v1/platform/routers/"+uuid.NewString(), ro).Code; c != 404 {
		t.Fatalf("missing router %d", c)
	}

	// Users search never returns hashes.
	rec = getRec(router, "/v1/platform/users?q=tenant.", ro)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Console Fixture") || strings.Contains(rec.Body.String(), "password") {
		t.Fatalf("users: %d %s", rec.Code, rec.Body.String())
	}
	// LIKE wildcards are literal.
	rec = getRec(router, "/v1/platform/users?q=%25", ro)
	if strings.Contains(rec.Body.String(), "tenant.owner") {
		t.Fatalf("wildcard matched: %s", rec.Body.String())
	}
	if c := getRec(router, "/v1/platform/users/"+member.String(), ro).Code; c != 200 {
		t.Fatalf("get user %d", c)
	}

	// Support cannot write; the denial is audited.
	rec = sendRec(router, http.MethodPut, "/v1/platform/orgs/"+org.String()+"/limits", ro, `{"max_routers":5,"reason":"pilot"}`)
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), "PLATFORM_ROLE_FORBIDDEN") {
		t.Fatalf("support write: %d %s", rec.Code, rec.Body.String())
	}
	if c := post(router, "/v1/platform/orgs/"+org.String()+"/suspend", ro, `{"confirm_name":"Console Fixture"}`); c != 403 {
		t.Fatalf("support suspend %d", c)
	}

	// Superadmin sets and clears limits.
	if c := sendRec(router, http.MethodPut, "/v1/platform/orgs/"+org.String()+"/limits", sup, `{"max_routers":5}`).Code; c != 400 {
		t.Fatalf("limits without reason %d", c)
	}
	rec = sendRec(router, http.MethodPut, "/v1/platform/orgs/"+org.String()+"/limits", sup, `{"max_routers":5,"reason":"pilot site"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"max_routers": 5`) && !strings.Contains(rec.Body.String(), `"max_routers":5`) {
		t.Fatalf("limits: %d %s", rec.Code, rec.Body.String())
	}
	rec = getRec(router, "/v1/platform/orgs/"+org.String()+"/usage", ro)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "pilot site") {
		t.Fatalf("usage: %d %s", rec.Code, rec.Body.String())
	}
	if c := sendRec(router, http.MethodDelete, "/v1/platform/orgs/"+org.String()+"/limits", sup, "").Code; c != 200 {
		t.Fatalf("clear %d", c)
	}
	if c := sendRec(router, http.MethodDelete, "/v1/platform/orgs/"+org.String()+"/limits", sup, "").Code; c != 404 {
		t.Fatalf("clear twice %d", c)
	}

	// Audit log shows the writes and the denial; filters work.
	rec = getRec(router, "/v1/platform/audit-logs?action=platform.org_limits", ro)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "platform.org_limits_set") || !strings.Contains(rec.Body.String(), "platform.org_limits_clear") {
		t.Fatalf("audit: %d %s", rec.Code, rec.Body.String())
	}
	rec = getRec(router, "/v1/platform/audit-logs?action=platform.role_denied&actor="+supportID.String(), ro)
	if !strings.Contains(rec.Body.String(), `"total":2`) {
		t.Fatalf("denials: %s", rec.Body.String())
	}
	if c := getRec(router, "/v1/platform/audit-logs?from=yesterday", ro).Code; c != 400 {
		t.Fatalf("bad date %d", c)
	}

	// Admin list, roles, last superadmin.
	rec = getRec(router, "/v1/platform/admins", ro)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"role":"support"`) || !strings.Contains(rec.Body.String(), "mfa_enrolled") {
		t.Fatalf("admins: %s", rec.Body.String())
	}
	rec = sendRec(router, http.MethodPatch, "/v1/platform/admins/"+superID.String(), sup, `{"role":"support"}`)
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "LAST_SUPERADMIN") {
		t.Fatalf("demote last superadmin: %d %s", rec.Code, rec.Body.String())
	}
	rec = postRec(router, "/v1/platform/admins/"+superID.String()+"/revoke", sup, "")
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "LAST_SUPERADMIN") {
		t.Fatalf("revoke last superadmin: %d %s", rec.Code, rec.Body.String())
	}
	if c := sendRec(router, http.MethodPatch, "/v1/platform/admins/"+supportID.String(), sup, `{"role":"owner"}`).Code; c != 400 {
		t.Fatalf("bad role %d", c)
	}
	if c := sendRec(router, http.MethodPatch, "/v1/platform/admins/"+supportID.String(), sup, `{"role":"superadmin"}`).Code; c != 200 {
		t.Fatalf("promote %d", c)
	}
	// Promoted role applies on the next request (live lookup).
	if c := sendRec(router, http.MethodPut, "/v1/platform/orgs/"+org.String()+"/limits", ro, `{"max_sites":3,"reason":"now allowed"}`).Code; c != 200 {
		t.Fatalf("promoted write %d", c)
	}
	rec = getRec(router, "/v1/platform/me", ro)
	if !strings.Contains(rec.Body.String(), `"role":"superadmin"`) {
		t.Fatalf("me: %s", rec.Body.String())
	}
	// Grant defaults to support.
	rec = postRec(router, "/v1/platform/admins", sup, `{"email":"tenant.owner@example.test"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"role":"support"`) {
		t.Fatalf("grant: %d %s", rec.Code, rec.Body.String())
	}
}
