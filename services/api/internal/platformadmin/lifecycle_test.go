package platformadmin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/onboard"
	"github.com/salanium/syntropy/services/api/internal/platformmail"
)

// fakeProvisioner stands in for the onboarding pipeline: org, owner, member.
type fakeProvisioner struct {
	pool  *pgxpool.Pool
	calls int
}

func (f *fakeProvisioner) CreateOrganization(ctx context.Context, req onboard.CreateRequest) (onboard.CreateResult, error) {
	f.calls++
	var exists bool
	_ = f.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email=$1)`, req.Email).Scan(&exists)
	if exists {
		return onboard.CreateResult{}, onboard.ErrConflict
	}
	org, user := uuid.New(), uuid.New()
	if _, err := f.pool.Exec(ctx, `INSERT INTO organizations(id, name) VALUES ($1,$2)`, org, req.OrgName); err != nil {
		return onboard.CreateResult{}, err
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO users(id, email, password_hash) VALUES ($1,$2,'discard')`, user, req.Email); err != nil {
		return onboard.CreateResult{}, err
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO org_members(org_id, user_id, role, status, joined_at) VALUES ($1,$2,'owner','active',now())`, org, user); err != nil {
		return onboard.CreateResult{}, err
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO org_subscriptions(org_id, status, billing_source) VALUES ($1,'active','operator')`, org); err != nil {
		return onboard.CreateResult{}, err
	}
	return onboard.CreateResult{OrgID: org, OrgName: req.OrgName, Email: req.Email}, nil
}

func TestPlatformTenantLifecycleAndEmail(t *testing.T) {
	adminPool, app := platformDB(t)
	ctx := context.Background()
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	prov := &fakeProvisioner{pool: adminPool}
	h := NewHandler(app, tokens).WithLifecycle(Lifecycle{Provisioner: prov, AppBase: "https://app.example.test", EmailEnabled: true})
	router := platformRouter(h, tokens)

	home, superID, supportID := uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := adminPool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id, name) VALUES ($1,'Lifecycle Home')`, home)
	exec(`INSERT INTO users(id, email, password_hash, is_platform_admin, platform_role) VALUES
		($1,'life-super@example.test','x',true,'superadmin'),($2,'life-support@example.test','x',true,'support')`, superID, supportID)
	planID := uuid.New()
	exec(`INSERT INTO platform_plans (id, code, interval, amount_kobo, currency, max_sites, max_routers, active)
		VALUES ($1,'lifecycle-monthly','monthly',2500000,'NGN',1,2,true)`, planID)
	tok := func(id uuid.UUID, email string) string {
		s, _, err := tokens.IssueAccessFull(id, home, auth.RoleOwner, email, "member", true)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	sup, ro := tok(superID, "life-super@example.test"), tok(supportID, "life-support@example.test")

	body := `{"name":"Acme Wifi","owner_email":"Owner@Acme.test","plan_id":"` + planID.String() + `"}`
	if c := postRec(router, "/v1/platform/orgs", ro, body).Code; c != 403 {
		t.Fatalf("support create %d", c)
	}
	if c := postRec(router, "/v1/platform/orgs", sup, `{"name":"Acme","owner_email":"not-an-email","plan_id":"`+planID.String()+`"}`).Code; c != 400 {
		t.Fatalf("bad email %d", c)
	}
	if c := postRec(router, "/v1/platform/orgs", sup, `{"name":"Acme","owner_email":"a@b.test","plan_id":"`+uuid.NewString()+`"}`).Code; c != 400 {
		t.Fatalf("bad plan %d", c)
	}
	if prov.calls != 0 {
		t.Fatal("validation failures must not create anything")
	}
	rec := postRec(router, "/v1/platform/orgs", sup, body)
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created CreateOrgResult
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.Delivery != "email" || created.InviteURL != "" || created.EmailID == nil {
		t.Fatalf("email mode must not return the link: %+v", created)
	}
	var planOut uuid.UUID
	var subStatus, source string
	if err := adminPool.QueryRow(ctx, `SELECT plan_id, status, billing_source FROM org_subscriptions WHERE org_id=$1`, created.OrgID).Scan(&planOut, &subStatus, &source); err != nil || planOut != planID || subStatus != "active" || source != "operator" {
		t.Fatalf("subscription %v %s %s %v", planOut, subStatus, source, err)
	}
	var queued int
	_ = adminPool.QueryRow(ctx, `SELECT count(*) FROM platform_emails WHERE org_id=$1 AND status='queued' AND to_email='owner@acme.test'`, created.OrgID).Scan(&queued)
	if queued != 1 {
		t.Fatalf("queued invites %d", queued)
	}
	if c := postRec(router, "/v1/platform/orgs", sup, body).Code; c != 409 {
		t.Fatalf("duplicate owner %d", c)
	}

	// Worker sends through a fake Resend; body is cleared; a retry is safe.
	var hits int32
	var gotLink string
	resend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&hits, 1)
		if r.Header.Get("Authorization") != "Bearer re_test_key" || r.Header.Get("Idempotency-Key") == "" {
			w.WriteHeader(401)
			return
		}
		if n == 1 {
			w.WriteHeader(503)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var m struct {
			Text string   `json:"text"`
			To   []string `json:"to"`
		}
		_ = json.Unmarshal(b, &m)
		if i := strings.Index(m.Text, "https://app.example.test/set-password?t="); i >= 0 {
			gotLink = strings.Fields(m.Text[i:])[0]
		}
		_, _ = w.Write([]byte(`{"id":"re_123"}`))
	}))
	defer resend.Close()
	runner := platformmail.NewRunner(adminPool, &platformmail.Resend{APIKey: "re_test_key", From: "Syntropy <no-reply@example.test>", BaseURL: resend.URL})
	if n, err := runner.Tick(ctx); err != nil || n != 1 {
		t.Fatalf("tick1 %d %v", n, err)
	}
	exec(`UPDATE platform_emails SET next_attempt_at = now() WHERE org_id=$1`, created.OrgID)
	if n, err := runner.Tick(ctx); err != nil || n != 1 {
		t.Fatalf("tick2 %d %v", n, err)
	}
	var status string
	var bodyLeft *string
	_ = adminPool.QueryRow(ctx, `SELECT status, body_text FROM platform_emails WHERE org_id=$1`, created.OrgID).Scan(&status, &bodyLeft)
	if status != "sent" || bodyLeft != nil || gotLink == "" {
		t.Fatalf("after send: %s body=%v link=%q", status, bodyLeft, gotLink)
	}
	if n, _ := runner.Tick(ctx); n != 0 {
		t.Fatal("sent mail must not be sent again")
	}
	// The emailed link sets the owner's password once.
	raw := strings.TrimPrefix(gotLink, "https://app.example.test/set-password?t=")
	if err := CompleteSetup(ctx, app, raw, "owner-password-1"); err != nil {
		t.Fatalf("setup with invite: %v", err)
	}
	if err := CompleteSetup(ctx, app, raw, "owner-password-2"); err == nil {
		t.Fatal("invite link must be single-use")
	}
	rec = getRec(router, "/v1/platform/emails?status=sent", ro)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "owner@acme.test") || strings.Contains(rec.Body.String(), "set-password") {
		t.Fatalf("emails log: %s", rec.Body.String())
	}
	rec = getRec(router, "/v1/platform/audit-logs?org_id="+created.OrgID.String(), ro)
	for _, a := range []string{"platform.org_create", "platform.owner_invite_sent", "platform.email_sent"} {
		if !strings.Contains(rec.Body.String(), a) {
			t.Fatalf("audit missing %s: %s", a, rec.Body.String())
		}
	}
	if strings.Contains(rec.Body.String(), "owner@acme.test") {
		t.Fatal("audit must hash the owner email")
	}

	// Console-link mode returns the link once and queues nothing.
	h.svc.life.EmailEnabled = false
	rec = postRec(router, "/v1/platform/orgs", sup, `{"name":"Beta Net","owner_email":"beta@example.test","plan_id":"`+planID.String()+`"}`)
	var beta CreateOrgResult
	_ = json.Unmarshal(rec.Body.Bytes(), &beta)
	if rec.Code != 201 || beta.Delivery != "console_link" || !strings.HasPrefix(beta.InviteURL, "https://app.example.test/set-password?t=") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("console link: %d %s", rec.Code, rec.Body.String())
	}
	_ = adminPool.QueryRow(ctx, `SELECT count(*) FROM platform_emails WHERE org_id=$1`, beta.OrgID).Scan(&queued)
	if queued != 0 {
		t.Fatal("console-link mode must not queue mail")
	}

	// FR-43 rename.
	rec = sendRec(router, http.MethodPatch, "/v1/platform/orgs/"+beta.OrgID.String(), sup, `{"name":"Beta Networks"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Beta Networks") {
		t.Fatalf("rename %d %s", rec.Code, rec.Body.String())
	}
	if c := sendRec(router, http.MethodPatch, "/v1/platform/orgs/"+beta.OrgID.String(), sup, `{"name":" "}`).Code; c != 400 {
		t.Fatalf("blank rename %d", c)
	}

	// FR-44 transfer.
	second := uuid.New()
	exec(`INSERT INTO users(id, email, password_hash) VALUES ($1,'beta-admin@example.test','x')`, second)
	exec(`INSERT INTO org_members(org_id, user_id, role, status, joined_at) VALUES ($1,$2,'admin','active',now())`, beta.OrgID, second)
	path := "/v1/platform/orgs/" + beta.OrgID.String() + "/owner"
	if c := postRec(router, path, sup, `{"user_id":"`+second.String()+`","confirm_name":"Beta Net"}`).Code; c != 409 {
		t.Fatalf("stale name %d", c)
	}
	if c := postRec(router, path, sup, `{"user_id":"`+superID.String()+`","confirm_name":"Beta Networks"}`).Code; c != 409 {
		t.Fatalf("non-member %d", c)
	}
	if c := postRec(router, path, sup, `{"user_id":"`+second.String()+`","confirm_name":"Beta Networks"}`).Code; c != 200 {
		t.Fatalf("transfer %d", c)
	}
	var owners int
	var oldRole string
	_ = adminPool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE role='owner'), max(role) FILTER (WHERE user_id=$2) FROM org_members WHERE org_id=$1`, beta.OrgID, beta.OwnerID).Scan(&owners, &oldRole)
	if owners != 1 || oldRole != "admin" {
		t.Fatalf("owners=%d old=%s", owners, oldRole)
	}
	if c := postRec(router, "/v1/platform/orgs/"+protectedOrgID.String()+"/owner", sup, `{"user_id":"`+second.String()+`","confirm_name":"x"}`).Code; c != 409 {
		t.Fatalf("protected transfer %d", c)
	}

	// FR-45 extend and comp, database only.
	exec(`UPDATE org_subscriptions SET status='trialing', trial_ends_at=now()+interval '2 days' WHERE org_id=$1`, beta.OrgID)
	var before time.Time
	_ = adminPool.QueryRow(ctx, `SELECT trial_ends_at FROM org_subscriptions WHERE org_id=$1`, beta.OrgID).Scan(&before)
	ext := "/v1/platform/orgs/" + beta.OrgID.String() + "/subscription/extend"
	if c := postRec(router, ext, sup, `{"days":30}`).Code; c != 400 {
		t.Fatalf("extend without reason %d", c)
	}
	if c := postRec(router, ext, sup, `{"days":30,"reason":"pilot extension"}`).Code; c != 200 {
		t.Fatalf("extend %d", c)
	}
	var after time.Time
	_ = adminPool.QueryRow(ctx, `SELECT trial_ends_at FROM org_subscriptions WHERE org_id=$1`, beta.OrgID).Scan(&after)
	if d := after.Sub(before); d < 30*24*time.Hour-time.Minute || d > 30*24*time.Hour+time.Minute {
		t.Fatalf("extended by %v", d)
	}
	comp := "/v1/platform/orgs/" + beta.OrgID.String() + "/subscription/comp"
	if c := postRec(router, comp, ro, `{"reason":"partner"}`).Code; c != 403 {
		t.Fatalf("support comp %d", c)
	}
	if c := postRec(router, comp, sup, `{"reason":"partner"}`).Code; c != 200 {
		t.Fatalf("comp %d", c)
	}
	_ = adminPool.QueryRow(ctx, `SELECT status, billing_source FROM org_subscriptions WHERE org_id=$1`, beta.OrgID).Scan(&subStatus, &source)
	if subStatus != "active" || source != "operator" {
		t.Fatalf("comp result %s %s", subStatus, source)
	}
	if c := postRec(router, ext, sup, `{"days":5,"reason":"after comp"}`).Code; c != 409 {
		t.Fatalf("extend active %d", c)
	}
}

func TestResendPermanentError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(422)
		_, _ = w.Write([]byte(`{"name":"validation_error","message":"bad from"}`))
	}))
	defer srv.Close()
	_, err := (&platformmail.Resend{APIKey: "k", From: "x", BaseURL: srv.URL}).Send(context.Background(), platformmail.Message{ID: uuid.New(), To: "a@b.test"})
	if err == nil || !strings.Contains(err.Error(), "permanent") || strings.Contains(err.Error(), "k") && strings.Contains(err.Error(), "Bearer") {
		t.Fatalf("err %v", err)
	}
	if s, why := platformmail.FromEnv(func(string) string { return "" }); s != nil || why == "" {
		t.Fatal("no key must disable mail")
	}
	if platformmail.Backoff(1) != time.Minute || platformmail.Backoff(20) != 2*time.Hour {
		t.Fatal("backoff")
	}
}
