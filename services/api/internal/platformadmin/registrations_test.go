package platformadmin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/registration"
)

func regApp(email, company string) registration.Application {
	return registration.Application{
		CompanyName: company, ContactName: "Ada Obi", Email: email, PhoneE164: "+2348031234567",
		State: "Lagos", City: "Lekki", BusinessType: "hotel", ExpectedSites: "1", ExpectedRouters: "1-2",
		ConsentVersion: registration.ConsentVersion,
	}
}

// TestCompanyRegistrationFlow runs the public definers as syntropy_app with
// no GUCs, then the console review as superadmin and support.
func TestCompanyRegistrationFlow(t *testing.T) {
	adminPool, app := platformDB(t)
	ctx := context.Background()
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	prov := &fakeProvisioner{pool: adminPool}
	h := NewHandler(app, tokens).WithLifecycle(Lifecycle{Provisioner: prov, AppBase: "https://app.example.test", EmailEnabled: true})
	router := platformRouter(h, tokens)
	pub := registration.NewService(app, "https://app.example.test", true)

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := adminPool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := adminPool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	home, superID, supportID := uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO organizations(id, name) VALUES ($1,'Reg Home')`, home)
	exec(`INSERT INTO users(id, email, password_hash, is_platform_admin, platform_role) VALUES
		($1,'reg-super@example.test','x',true,'superadmin'),($2,'reg-support@example.test','x',true,'support')`, superID, supportID)
	planID := uuid.New()
	exec(`INSERT INTO platform_plans (id, code, interval, amount_kobo, currency, max_sites, max_routers, active)
		VALUES ($1,'operator-reg','monthly',NULL,'NGN',1,2,true)`, planID)
	tok := func(id uuid.UUID, email string) string {
		s, _, err := tokens.IssueAccessFull(id, home, auth.RoleOwner, email, "member", true)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	sup, ro := tok(superID, "reg-super@example.test"), tok(supportID, "reg-support@example.test")

	// The app role cannot read the table directly without the platform GUC.
	var direct int
	if err := app.QueryRow(ctx, `SELECT count(*) FROM company_registrations`).Scan(&direct); err == nil && direct != 0 {
		t.Fatalf("app role saw %d rows without the platform GUC", direct)
	}

	// Submit (email on): pending_verification + one verify email, IP hashed.
	out, err := pub.Submit(ctx, regApp("ada@lekki.test", "Lekki Hotspots"), []byte("iphash"))
	if err != nil || out != "created" {
		t.Fatalf("submit %q %v", out, err)
	}
	if n := count(`SELECT count(*) FROM company_registrations WHERE email='ada@lekki.test' AND status='pending_verification' AND verify_token_hash IS NOT NULL`); n != 1 {
		t.Fatalf("pending rows %d", n)
	}
	if n := count(`SELECT count(*) FROM platform_emails WHERE kind='registration_verify' AND to_email='ada@lekki.test'`); n != 1 {
		t.Fatalf("verify emails %d", n)
	}
	var verifyBody string
	if err := adminPool.QueryRow(ctx, `SELECT body_text FROM platform_emails WHERE kind='registration_verify' AND to_email='ada@lekki.test'`).Scan(&verifyBody); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(verifyBody, "Lekki Hotspots") {
		t.Fatal("the verification email must not echo applicant text")
	}

	// Resubmit rotates the link: still one row, the first link stops working.
	firstRaw := linkToken(t, verifyBody)
	if out, _ := pub.Submit(ctx, regApp("ada@lekki.test", "Lekki Hotspots"), nil); out != "resent" {
		t.Fatalf("resubmit %q", out)
	}
	if n := count(`SELECT count(*) FROM company_registrations WHERE email='ada@lekki.test'`); n != 1 {
		t.Fatalf("duplicate rows %d", n)
	}
	if err := pub.Verify(ctx, firstRaw); err != registration.ErrInvalidToken {
		t.Fatalf("rotated link still works: %v", err)
	}
	var latest string
	_ = adminPool.QueryRow(ctx, `SELECT body_text FROM platform_emails WHERE kind='registration_verify' AND to_email='ada@lekki.test' ORDER BY created_at DESC LIMIT 1`).Scan(&latest)
	raw := linkToken(t, latest)

	// Not in the review queue until verified.
	rec := getRec(router, "/v1/platform/registrations?status=pending_review", ro)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "ada@lekki.test") {
		t.Fatalf("unverified in queue: %d %s", rec.Code, rec.Body.String())
	}
	if err := pub.Verify(ctx, raw); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := pub.Verify(ctx, raw); err != registration.ErrInvalidToken {
		t.Fatalf("link reused: %v", err)
	}
	if n := count(`SELECT count(*) FROM platform_emails WHERE kind='registration_received' AND to_email='ada@lekki.test'`); n != 1 {
		t.Fatalf("received emails %d", n)
	}

	// An address with an account gets the same outcome path, no row, one
	// account-exists email per day.
	for i := 0; i < 2; i++ {
		if out, _ := pub.Submit(ctx, regApp("reg-super@example.test", "Other"), nil); out != "account_exists" {
			t.Fatalf("existing account %q", out)
		}
	}
	if n := count(`SELECT count(*) FROM company_registrations WHERE email='reg-super@example.test'`); n != 0 {
		t.Fatal("existing account must not create an application")
	}
	if n := count(`SELECT count(*) FROM platform_emails WHERE kind='registration_account_exists'`); n != 1 {
		t.Fatalf("account-exists emails %d", n)
	}

	// Console: list, counts, detail (support can read).
	rec = getRec(router, "/v1/platform/registrations?status=pending_review", ro)
	var list struct {
		Registrations []RegistrationRow `json:"registrations"`
		Total         int64             `json:"total"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || list.Total != 1 || !list.Registrations[0].EmailVerified {
		t.Fatalf("queue: %d %s", rec.Code, rec.Body.String())
	}
	regID := list.Registrations[0].ID
	rec = getRec(router, "/v1/platform/registrations/counts", ro)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"pending_review":1`) {
		t.Fatalf("counts %d %s", rec.Code, rec.Body.String())
	}
	rec = getRec(router, "/v1/platform/registrations/"+regID.String(), ro)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"phone_e164":"+2348031234567"`) {
		t.Fatalf("detail %d %s", rec.Code, rec.Body.String())
	}
	if c := getRec(router, "/v1/platform/registrations?status=bogus", ro).Code; c != 400 {
		t.Fatalf("bad status %d", c)
	}

	// Support cannot decide.
	approve := `{"plan_id":"` + planID.String() + `"}`
	if c := postRec(router, "/v1/platform/registrations/"+regID.String()+"/approve", ro, approve).Code; c != 403 {
		t.Fatalf("support approve %d", c)
	}
	if c := postRec(router, "/v1/platform/registrations/"+regID.String()+"/reject", ro, `{"reason":"spam"}`).Code; c != 403 {
		t.Fatalf("support reject %d", c)
	}
	if prov.calls != 0 {
		t.Fatal("support must not create anything")
	}

	// Superadmin approves: org + owner invite through the console path.
	rec = postRec(router, "/v1/platform/registrations/"+regID.String()+"/approve", sup, approve)
	if rec.Code != 201 {
		t.Fatalf("approve %d %s", rec.Code, rec.Body.String())
	}
	var approved ApproveResult
	_ = json.Unmarshal(rec.Body.Bytes(), &approved)
	if approved.OrgID == uuid.Nil || approved.Delivery != "email" || approved.RegistrationID != regID {
		t.Fatalf("approve result %+v", approved)
	}
	if n := count(`SELECT count(*) FROM company_registrations WHERE id=$1 AND status='approved' AND org_id=$2 AND reviewed_by=$3`, regID, approved.OrgID, superID); n != 1 {
		t.Fatal("application not closed")
	}
	if n := count(`SELECT count(*) FROM platform_emails WHERE kind='owner_invite' AND to_email='ada@lekki.test'`); n != 1 {
		t.Fatalf("owner invites %d", n)
	}
	if c := postRec(router, "/v1/platform/registrations/"+regID.String()+"/approve", sup, approve).Code; c != 409 {
		t.Fatalf("second approve %d", c)
	}

	// Reject path: verified application, notify with shared reason.
	if _, err := pub.Submit(ctx, regApp("bola@ikeja.test", "Ikeja Net"), nil); err != nil {
		t.Fatal(err)
	}
	var bolaBody string
	_ = adminPool.QueryRow(ctx, `SELECT body_text FROM platform_emails WHERE kind='registration_verify' AND to_email='bola@ikeja.test'`).Scan(&bolaBody)
	if err := pub.Verify(ctx, linkToken(t, bolaBody)); err != nil {
		t.Fatal(err)
	}
	var bolaID uuid.UUID
	_ = adminPool.QueryRow(ctx, `SELECT id FROM company_registrations WHERE email='bola@ikeja.test'`).Scan(&bolaID)
	if c := postRec(router, "/v1/platform/registrations/"+bolaID.String()+"/reject", sup, `{"reason":"x"}`).Code; c != 400 {
		t.Fatalf("short reason %d", c)
	}
	rec = postRec(router, "/v1/platform/registrations/"+bolaID.String()+"/reject", sup, `{"reason":"Outside coverage area","notify":true,"share_reason":true}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"notified":true`) {
		t.Fatalf("reject %d %s", rec.Code, rec.Body.String())
	}
	var rejBody string
	_ = adminPool.QueryRow(ctx, `SELECT body_text FROM platform_emails WHERE kind='registration_rejected' AND to_email='bola@ikeja.test'`).Scan(&rejBody)
	if !strings.Contains(rejBody, "Outside coverage area") {
		t.Fatal("shared reason missing from the email")
	}
	if c := postRec(router, "/v1/platform/registrations/"+bolaID.String()+"/approve", sup, approve).Code; c != 409 {
		t.Fatalf("approve after reject %d", c)
	}

	// Audit trail: public steps (system actor, hashed email) and decisions.
	for _, action := range []string{"registration.submitted", "registration.verification_resent", "registration.email_verified",
		"registration.duplicate_account", "platform.registration_approve", "platform.registration_reject", "platform.role_denied"} {
		if n := count(`SELECT count(*) FROM audit_logs WHERE action=$1`, action); n == 0 {
			t.Errorf("no audit row for %s", action)
		}
	}
	if n := count(`SELECT count(*) FROM audit_logs WHERE action LIKE 'registration.%' AND metadata::text LIKE '%@%'`); n != 0 {
		t.Fatal("audit metadata must not hold raw email addresses")
	}

	// Retention: old unverified and rejected rows go; approved PII is scrubbed.
	if _, err := pub.Submit(ctx, regApp("old@stale.test", "Stale"), nil); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE company_registrations SET created_at = now() - interval '31 days' WHERE email='old@stale.test'`)
	exec(`UPDATE company_registrations SET reviewed_at = now() - interval '91 days' WHERE id=$1`, bolaID)
	exec(`UPDATE company_registrations SET reviewed_at = now() - interval '181 days' WHERE id=$1`, regID)
	purged := purgeAsWorker(t, adminPool)
	if purged != 3 {
		t.Fatalf("purged %d", purged)
	}
	if n := count(`SELECT count(*) FROM company_registrations WHERE id=$1 AND phone_e164 IS NULL AND pii_scrubbed_at IS NOT NULL`, regID); n != 1 {
		t.Fatal("approved PII not scrubbed")
	}
	if n := count(`SELECT count(*) FROM company_registrations`); n != 1 {
		t.Fatalf("rows left %d", n)
	}
}

// TestRegistrationEmailOff queues straight to review, flagged unverified, and
// approval returns a one-time console link.
func TestRegistrationEmailOff(t *testing.T) {
	adminPool, app := platformDB(t)
	ctx := context.Background()
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	prov := &fakeProvisioner{pool: adminPool}
	h := NewHandler(app, tokens).WithLifecycle(Lifecycle{Provisioner: prov, AppBase: "https://app.example.test", EmailEnabled: false})
	router := platformRouter(h, tokens)
	pub := registration.NewService(app, "https://app.example.test", false)

	home, superID, planID := uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO organizations(id, name) VALUES ($1,'Off Home')`, []any{home}},
		{`INSERT INTO users(id, email, password_hash, is_platform_admin, platform_role) VALUES ($1,'off-super@example.test','x',true,'superadmin')`, []any{superID}},
		{`INSERT INTO platform_plans (id, code, interval, amount_kobo, currency, max_sites, max_routers, active) VALUES ($1,'operator-off','monthly',NULL,'NGN',1,2,true)`, []any{planID}},
	} {
		if _, err := adminPool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	sup, _, _ := tokens.IssueAccessFull(superID, home, auth.RoleOwner, "off-super@example.test", "member", true)

	if out, err := pub.Submit(ctx, regApp("chi@abuja.test", "Abuja Wave"), nil); err != nil || out != "created" {
		t.Fatalf("submit %q %v", out, err)
	}
	var emails int
	_ = adminPool.QueryRow(ctx, `SELECT count(*) FROM platform_emails`).Scan(&emails)
	if emails != 0 {
		t.Fatal("no mail may be queued when email is off")
	}
	rec := getRec(router, "/v1/platform/registrations?status=pending_review", sup)
	var list struct {
		Registrations []RegistrationRow `json:"registrations"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Registrations) != 1 || list.Registrations[0].EmailVerified {
		t.Fatalf("queue %s", rec.Body.String())
	}
	id := list.Registrations[0].ID
	rec = postRec(router, "/v1/platform/registrations/"+id.String()+"/approve", sup, `{"plan_id":"`+planID.String()+`","company_name":"Abuja Wave Ltd"}`)
	var res ApproveResult
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	if rec.Code != 201 || res.Delivery != "console_link" || !strings.HasPrefix(res.InviteURL, "https://app.example.test/set-password?t=") {
		t.Fatalf("approve %d %s", rec.Code, rec.Body.String())
	}
	var name string
	_ = adminPool.QueryRow(ctx, `SELECT name FROM organizations WHERE id=$1`, res.OrgID).Scan(&name)
	if name != "Abuja Wave Ltd" {
		t.Fatalf("org name %q", name)
	}
}

// purgeAsWorker runs the retention function with the worker role's grants.
func purgeAsWorker(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SET ROLE syntropy_worker`); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(ctx, `RESET ROLE`) //nolint:errcheck
	var n int
	if err := conn.QueryRow(ctx, `SELECT syntropy_registration_purge()`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func linkToken(t *testing.T, body string) string {
	t.Helper()
	i := strings.Index(body, "/register/verify?t=")
	if i < 0 {
		t.Fatalf("no link in %q", body)
	}
	rest := body[i+len("/register/verify?t="):]
	if j := strings.IndexAny(rest, " \n"); j >= 0 {
		rest = rest[:j]
	}
	return rest
}
