package platformbilling_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/identity/local"
	"github.com/salanium/syntropy/services/api/internal/paystack"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
	"github.com/salanium/syntropy/services/api/internal/platformbilling"
	"github.com/salanium/syntropy/services/api/migrations"
)

const (
	liveOrg    = "506a3ec4-2337-492c-9897-8a0d213bace8"
	hmacSecret = "platform-hmac-test"
	planAmount = int64(2_500_000)
)

func TestPlatformBilling(t *testing.T) {
	pool := applyMigrations(t)
	ctx := context.Background()
	owner := insertUser(t, ctx, pool, "owner-a@platform.test")
	admin := insertUser(t, ctx, pool, "admin-a@platform.test")
	cashier := insertUser(t, ctx, pool, "cashier-a@platform.test")
	orgA := insertOrg(t, ctx, pool, "Org A")
	orgB := insertOrg(t, ctx, pool, "Org B")
	orgMis := insertOrg(t, ctx, pool, "Org Mismatch")
	orgOff := insertOrg(t, ctx, pool, "Org Disable")
	orgRenew := insertOrg(t, ctx, pool, "Org Renew")
	orgOp := insertOrg(t, ctx, pool, "Org Operator")
	orgTrial := insertOrg(t, ctx, pool, "Org Trial")
	orgCoded := insertOrg(t, ctx, pool, "Org Coded Trial")
	orgEnroll := insertOrg(t, ctx, pool, "Org Enroll")
	orgMissing := insertOrg(t, ctx, pool, "Org Missing")
	orgBackfill := insertOrg(t, ctx, pool, "Org Backfill")
	orgKeep := insertOrg(t, ctx, pool, "Org Operator Keep")

	exec(t, ctx, pool, `DELETE FROM org_subscriptions WHERE org_id = $1`, orgBackfill)
	if _, err := platformbilling.Backfill(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if status, source := subOf(t, ctx, pool, orgBackfill); status != "active" || source != "operator" {
		t.Fatalf("backfill %s/%s", status, source)
	}
	exec(t, ctx, pool, `UPDATE org_subscriptions SET status = 'suspended', billing_source = 'paystack' WHERE org_id = $1`, orgBackfill)
	n, err := platformbilling.Backfill(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("backfill rewrote %d rows", n)
	}
	if status, _ := subOf(t, ctx, pool, orgBackfill); status != "suspended" {
		t.Fatalf("backfill changed suspended row to %s", status)
	}

	past := time.Now().Add(-time.Hour)
	future := time.Now().Add(48 * time.Hour)
	exec(t, ctx, pool, `UPDATE org_subscriptions SET status = 'trialing', billing_source = 'paystack' WHERE org_id = $1`, orgA)
	exec(t, ctx, pool, `UPDATE org_subscriptions SET status = 'trialing', billing_source = 'paystack', paystack_customer_code = 'CUS_b' WHERE org_id = $1`, orgB)
	exec(t, ctx, pool, `UPDATE org_subscriptions SET status = 'trialing', billing_source = 'paystack' WHERE org_id = $1`, orgMis)
	exec(t, ctx, pool, `UPDATE org_subscriptions SET status = 'active', billing_source = 'paystack' WHERE org_id = $1`, orgOff)
	exec(t, ctx, pool, `UPDATE org_subscriptions SET status = 'active', billing_source = 'paystack', cancel_at_period_end = false WHERE org_id = $1`, orgRenew)
	exec(t, ctx, pool, `UPDATE org_subscriptions SET status = 'trialing', billing_source = 'operator', trial_ends_at = $2 WHERE org_id = $1`, orgOp, past)
	exec(t, ctx, pool, `UPDATE org_subscriptions SET status = 'trialing', billing_source = 'paystack', trial_ends_at = $2, paystack_subscription_code = NULL WHERE org_id = $1`, orgTrial, past)
	exec(t, ctx, pool, `UPDATE org_subscriptions SET status = 'trialing', billing_source = 'paystack', trial_ends_at = $2, paystack_subscription_code = 'SUB_coded' WHERE org_id = $1`, orgCoded, past)
	exec(t, ctx, pool, `INSERT INTO radcheck (username, attribute, op, value) VALUES ('keep-me', 'Cleartext-Password', ':=', 'x')`)
	radBefore := mustCount(t, ctx, pool, `SELECT count(*) FROM radcheck`)

	tokens := auth.NewTokenService(bytes.Repeat([]byte("a"), 32), bytes.Repeat([]byte("b"), 32), time.Hour, time.Hour)
	unpriced := platformbilling.New(pool, paystack.NewClient(true), platformbilling.Config{Secret: hmacSecret})
	h0 := platformbilling.NewHandler(unpriced)
	srv0 := memberRouter(h0, tokens)
	if code, body := do(srv0, ownerToken(t, tokens, owner, orgA, auth.RoleOwner), http.MethodGet, "/v1/platform/billing", nil); code != http.StatusServiceUnavailable || !strings.Contains(body, "PLAN_NOT_CONFIGURED") {
		t.Fatalf("unpriced get %d %s", code, body)
	}
	if code, body := do(srv0, ownerToken(t, tokens, owner, orgA, auth.RoleOwner), http.MethodPost, "/v1/platform/billing/checkout", []byte(`{}`)); code != http.StatusServiceUnavailable || !strings.Contains(body, "PLAN_NOT_CONFIGURED") {
		t.Fatalf("unpriced checkout %d %s", code, body)
	}

	svc := platformbilling.New(pool, paystack.NewClient(true), platformbilling.Config{Secret: hmacSecret, AmountKobo: planAmount, PastDueDays: 7, TrialDays: 14})
	h := platformbilling.NewHandler(svc)
	srv := memberRouter(h, tokens)
	ownerTok := ownerToken(t, tokens, owner, orgA, auth.RoleOwner)
	code, body := do(srv, ownerTok, http.MethodPost, "/v1/platform/billing/checkout", []byte(`{"org_id":"`+orgB.String()+`"}`))
	if code != http.StatusOK || !strings.Contains(body, "authorization_url") {
		_, cerr := svc.Checkout(ctx, orgA, owner)
		t.Fatalf("checkout %d %s direct=%v", code, body, cerr)
	}
	if strings.Contains(body, hmacSecret) || strings.Contains(body, "authorization_code") || strings.Contains(body, orgB.String()) {
		t.Fatal("checkout response leaked secret, authorization code, or the other org")
	}
	var invoiceOrg uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT org_id FROM platform_invoices WHERE org_id = $1`, orgA).Scan(&invoiceOrg); err != nil {
		t.Fatal(err)
	}
	if invoiceOrg != orgA {
		t.Fatalf("invoice org %s", invoiceOrg)
	}
	if mustCount(t, ctx, pool, `SELECT count(*) FROM platform_invoices WHERE org_id = $1`, orgB) != 0 {
		t.Fatal("checkout wrote the other org")
	}
	var planCode string
	var amount int64
	if err := pool.QueryRow(ctx, `SELECT paystack_plan_code, amount_kobo FROM platform_plans WHERE code = 'syntropy-monthly'`).Scan(&planCode, &amount); err != nil {
		t.Fatal(err)
	}
	if planCode != "PLN_mock" || amount != planAmount {
		t.Fatalf("stored plan %s %d", planCode, amount)
	}
	if code, body := do(srv, ownerTok, http.MethodPost, "/v1/platform/billing/checkout", []byte(`{"org_id":"`+orgB.String()+`"}`)); code != http.StatusOK {
		t.Fatalf("second checkout %d %s", code, body)
	}
	if mustCount(t, ctx, pool, `SELECT count(*) FROM platform_plans WHERE code = 'syntropy-monthly'`) != 1 {
		t.Fatal("checkout created a second plan")
	}
	adminTok := ownerToken(t, tokens, admin, orgA, auth.RoleAdmin)
	if code, body := do(srv, adminTok, http.MethodPost, "/v1/platform/billing/checkout", []byte(`{}`)); code != http.StatusForbidden || !strings.Contains(body, "AUTH_FORBIDDEN") {
		t.Fatalf("admin checkout %d %s", code, body)
	}
	if code, body := do(srv, ownerToken(t, tokens, cashier, orgA, auth.RoleCashier), http.MethodGet, "/v1/platform/billing", nil); code != http.StatusForbidden {
		t.Fatalf("cashier get %d %s", code, body)
	}
	if code, body := do(srv, adminTok, http.MethodGet, "/v1/platform/billing", nil); code != http.StatusOK || !strings.Contains(body, `"status":"trialing"`) || !strings.Contains(body, `"amount_kobo":2500000`) || strings.Contains(body, hmacSecret) || strings.Contains(body, "authorization_code") || strings.Contains(body, "PLN_mock") {
		t.Fatalf("admin get %d %s", code, body)
	}
	_ = future

	intents := mustCount(t, ctx, pool, `SELECT count(*) FROM payment_intents`)
	payments := mustCount(t, ctx, pool, `SELECT count(*) FROM payments`)
	hooks := mustCount(t, ctx, pool, `SELECT count(*) FROM webhook_events`)
	journals := mustCount(t, ctx, pool, `SELECT count(*) FROM finance_journals`)

	okBody := []byte(`{"event":"charge.success","id":"evt_ok","data":{"amount":2500000,"reference":"ref_ok","status":"success","customer":{"customer_code":"CUS_a"},"metadata":{"org_id":"` + orgA.String() + `"}}}`)
	if code, _ := postHook(h, okBody, "nope"); code != http.StatusUnauthorized {
		t.Fatalf("bad hmac %d", code)
	}
	if mustCount(t, ctx, pool, `SELECT count(*) FROM platform_webhook_events`) != 0 {
		t.Fatal("bad hmac wrote an event")
	}
	if code, _ := postHook(h, okBody, paystack.SignHMAC(hmacSecret, okBody)); code != http.StatusOK {
		t.Fatal("charge.success")
	}
	if code, _ := postHook(h, okBody, paystack.SignHMAC(hmacSecret, okBody)); code != http.StatusOK {
		t.Fatal("replay")
	}
	if mustCount(t, ctx, pool, `SELECT count(*) FROM platform_webhook_events WHERE provider_event_key = 'paystack:evt_ok'`) != 1 {
		t.Fatal("replay inserted a second event")
	}
	if status, _ := subOf(t, ctx, pool, orgA); status != "active" {
		t.Fatalf("charge.success status %s", status)
	}
	if status, _ := subOf(t, ctx, pool, orgB); status != "trialing" {
		t.Fatalf("org B changed to %s", status)
	}
	if mustCount(t, ctx, pool, `SELECT count(*) FROM payment_intents`) != intents ||
		mustCount(t, ctx, pool, `SELECT count(*) FROM payments`) != payments ||
		mustCount(t, ctx, pool, `SELECT count(*) FROM webhook_events`) != hooks ||
		mustCount(t, ctx, pool, `SELECT count(*) FROM finance_journals`) != journals {
		t.Fatal("platform charge wrote a venue book")
	}
	var successInvoices int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM platform_invoices WHERE org_id = $1 AND status = 'success' AND amount_kobo = $2`, orgA, planAmount).Scan(&successInvoices); err != nil {
		t.Fatal(err)
	}
	if successInvoices != 1 {
		t.Fatalf("success invoices %d", successInvoices)
	}

	badAmt := []byte(`{"event":"charge.success","id":"evt_bad","data":{"amount":1,"reference":"ref_bad","metadata":{"org_id":"` + orgMis.String() + `"}}}`)
	if code, _ := postHook(h, badAmt, paystack.SignHMAC(hmacSecret, badAmt)); code != http.StatusOK {
		t.Fatal("mismatch webhook")
	}
	if status, _ := subOf(t, ctx, pool, orgMis); status != "trialing" {
		t.Fatalf("mismatch activated %s", status)
	}
	if mustCount(t, ctx, pool, `SELECT count(*) FROM platform_invoices WHERE org_id = $1 AND status = 'failed' AND amount_kobo = 1`, orgMis) != 1 {
		t.Fatal("mismatch invoice not stored")
	}

	exec(t, ctx, pool, `INSERT INTO radcheck (username, attribute, op, value) VALUES ('keep-me-2', 'Cleartext-Password', ':=', 'x')`)
	disable := []byte(`{"event":"subscription.disable","id":"evt_off","data":{"subscription_code":"SUB_off","metadata":{"org_id":"` + orgOff.String() + `"}}}`)
	if code, _ := postHook(h, disable, paystack.SignHMAC(hmacSecret, disable)); code != http.StatusOK {
		t.Fatal("disable")
	}
	if status, _ := subOf(t, ctx, pool, orgOff); status != "suspended" {
		t.Fatalf("disable status %s", status)
	}
	var orgStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM organizations WHERE id = $1`, orgOff).Scan(&orgStatus); err != nil {
		t.Fatal(err)
	}
	if orgStatus != "active" {
		t.Fatalf("organizations.status %s", orgStatus)
	}
	if mustCount(t, ctx, pool, `SELECT count(*) FROM radcheck`) < radBefore+1 {
		t.Fatal("disable deleted radcheck")
	}
	if status, _ := subOf(t, ctx, pool, orgB); status != "trialing" {
		t.Fatal("disable touched another org")
	}

	renew := []byte(`{"event":"subscription.not_renew","id":"evt_nr","data":{"metadata":{"org_id":"` + orgRenew.String() + `"}}}`)
	if code, _ := postHook(h, renew, paystack.SignHMAC(hmacSecret, renew)); code != http.StatusOK {
		t.Fatal("not_renew")
	}
	var cancel bool
	var renewStatus string
	if err := pool.QueryRow(ctx, `SELECT status, cancel_at_period_end FROM org_subscriptions WHERE org_id = $1`, orgRenew).Scan(&renewStatus, &cancel); err != nil {
		t.Fatal(err)
	}
	if renewStatus != "active" || !cancel {
		t.Fatalf("not_renew %s cancel=%v", renewStatus, cancel)
	}

	opFail := []byte(`{"event":"invoice.payment_failed","id":"evt_op_fail","data":{"amount":2500000,"reference":"ref_op_fail","metadata":{"org_id":"` + orgKeep.String() + `"}}}`)
	opOff := []byte(`{"event":"subscription.disable","id":"evt_op_off","data":{"subscription_code":"SUB_op","customer":{"customer_code":"CUS_op"},"metadata":{"org_id":"` + orgKeep.String() + `"}}}`)
	if code, _ := postHook(h, opFail, paystack.SignHMAC(hmacSecret, opFail)); code != http.StatusOK {
		t.Fatal("operator payment_failed")
	}
	if code, _ := postHook(h, opOff, paystack.SignHMAC(hmacSecret, opOff)); code != http.StatusOK {
		t.Fatal("operator disable")
	}
	var keepStatus, keepSource string
	var keepCancel bool
	var keepCustomer, keepSub *string
	if err := pool.QueryRow(ctx, `
		SELECT status, billing_source, cancel_at_period_end, paystack_customer_code, paystack_subscription_code
		FROM org_subscriptions WHERE org_id = $1
	`, orgKeep).Scan(&keepStatus, &keepSource, &keepCancel, &keepCustomer, &keepSub); err != nil {
		t.Fatal(err)
	}
	if keepStatus != "active" || keepSource != "operator" || keepCancel || keepCustomer != nil || keepSub != nil {
		t.Fatalf("operator webhook changed row status=%s source=%s cancel=%v", keepStatus, keepSource, keepCancel)
	}
	if mustCount(t, ctx, pool, `SELECT count(*) FROM platform_invoices WHERE org_id = $1`, orgKeep) != 0 {
		t.Fatal("operator webhook wrote an invoice")
	}
	if mustCount(t, ctx, pool, `SELECT count(*) FROM platform_webhook_events WHERE org_id = $1`, orgKeep) != 2 {
		t.Fatal("operator webhook was not recorded")
	}

	other := []byte(`{"event":"transfer.success","id":"evt_other"}`)
	if code, _ := postHook(h, other, paystack.SignHMAC(hmacSecret, other)); code != http.StatusOK {
		t.Fatal("ignored event")
	}
	if mustCount(t, ctx, pool, `SELECT count(*) FROM platform_webhook_events WHERE event_name = 'transfer.success'`) != 1 {
		t.Fatal("ignored event was not recorded")
	}

	if _, err := platformbilling.Sweep(ctx, pool, 7); err != nil {
		t.Fatal(err)
	}
	if status, source := subOf(t, ctx, pool, orgOp); status != "trialing" || source != "operator" {
		t.Fatalf("sweep operator %s/%s", status, source)
	}
	if status, _ := subOf(t, ctx, pool, orgCoded); status != "trialing" {
		t.Fatalf("sweep coded trial %s", status)
	}
	if status, _ := subOf(t, ctx, pool, orgTrial); status != "past_due" {
		t.Fatalf("sweep trial %s", status)
	}
	var until *time.Time
	if err := pool.QueryRow(ctx, `SELECT past_due_until FROM org_subscriptions WHERE org_id = $1`, orgTrial).Scan(&until); err != nil || until == nil || !until.After(time.Now()) {
		t.Fatal("past_due_until was not pushed forward")
	}
	if n, err := platformbilling.Sweep(ctx, pool, 7); err != nil || n != 0 {
		t.Fatalf("second sweep n=%d err=%v", n, err)
	}
	if status, _ := subOf(t, ctx, pool, orgTrial); status != "past_due" {
		t.Fatal("second sweep moved the row again")
	}
	exec(t, ctx, pool, `UPDATE org_subscriptions SET past_due_until = $2 WHERE org_id = $1`, orgTrial, past)
	if _, err := platformbilling.Sweep(ctx, pool, 7); err != nil {
		t.Fatal(err)
	}
	if status, _ := subOf(t, ctx, pool, orgTrial); status != "suspended" {
		t.Fatalf("elapsed past_due %s", status)
	}
	var trialOrgStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM organizations WHERE id = $1`, orgTrial).Scan(&trialOrgStatus); err != nil || trialOrgStatus != "active" {
		t.Fatalf("sweep changed organizations.status to %s", trialOrgStatus)
	}
	if _, err := platformbilling.Sweep(ctx, pool, 7); err != nil {
		t.Fatal(err)
	}
	if status, _ := subOf(t, ctx, pool, orgTrial); status != "suspended" {
		t.Fatal("third sweep moved suspended")
	}
	if mustCount(t, ctx, pool, `SELECT count(*) FROM radcheck`) < radBefore+1 {
		t.Fatal("sweep deleted radcheck")
	}

	fl := fleet.NewService(pool, nil, nil, "127.0.0.1", "127.0.0.1:51820", "", "http://localhost", "http://localhost")
	exec(t, ctx, pool, `UPDATE org_subscriptions SET status = 'suspended', billing_source = 'paystack' WHERE org_id = $1`, orgEnroll)
	if _, err := fl.CreateSite(ctx, orgEnroll, auth.RoleOwner, "Flag Off", "Africa/Lagos"); err != nil {
		t.Fatal(err)
	}
	site, err := fl.CreateSite(ctx, orgEnroll, auth.RoleOwner, "Home", "Africa/Lagos")
	if err != nil {
		t.Fatal(err)
	}
	router, err := fl.CreateRouter(ctx, orgEnroll, owner, auth.RoleOwner, fleet.CreateRouterRequest{
		SiteID: site.ID, Name: "Edge", PortalSlug: "edge-" + strings.ReplaceAll(uuid.NewString()[:8], "-", ""),
	})
	if err != nil {
		t.Fatal(err)
	}
	if router.ID.String() == "bbccb1b3-ad51-463b-a6bc-3fec691eb21b" {
		t.Fatal("refusing live router")
	}
	if _, err := fl.IssueEnrollToken(ctx, orgEnroll, router.ID); err != nil {
		t.Fatal(err)
	}
	fl.WithPlatformBilling(true)
	if _, err := fl.CreateSite(ctx, orgEnroll, auth.RoleOwner, "Blocked", "Africa/Lagos"); !errors.Is(err, platformbilling.ErrSubscriptionBlocked) {
		t.Fatalf("flag on create site: %v", err)
	}
	if _, err := fl.IssueEnrollToken(ctx, orgEnroll, router.ID); !errors.Is(err, platformbilling.ErrSubscriptionBlocked) {
		t.Fatalf("flag on enroll: %v", err)
	}
	exec(t, ctx, pool, `DELETE FROM org_subscriptions WHERE org_id = $1`, orgMissing)
	if err := platformbilling.Allow(ctx, pool, orgMissing, platformbilling.ActSell); !errors.Is(err, platformbilling.ErrSubscriptionRequired) {
		t.Fatalf("missing row: %v", err)
	}
	exec(t, ctx, pool, `UPDATE org_subscriptions SET status = 'past_due', billing_source = 'paystack', past_due_until = $2 WHERE org_id = $1`, orgB, future)
	if err := platformbilling.Allow(ctx, pool, orgB, platformbilling.ActSell); err != nil {
		t.Fatalf("past_due sell: %v", err)
	}
	if err := platformbilling.Allow(ctx, pool, orgB, platformbilling.ActNewSite); !errors.Is(err, platformbilling.ErrSubscriptionBlocked) {
		t.Fatalf("past_due site: %v", err)
	}
	if err := platformbilling.Allow(ctx, pool, orgB, platformbilling.ActEnroll); err != nil {
		t.Fatalf("past_due enroll: %v", err)
	}
}

func memberRouter(h *platformbilling.Handler, tokens *auth.TokenService) http.Handler {
	r := chi.NewRouter()
	r.Route("/v1", func(r chi.Router) {
		platformbilling.MountPublic(r, h)
		r.Group(func(r chi.Router) {
			r.Use(middleware.Authenticate(local.New(auth.NewService(nil, tokens), tokens)))
			r.Use(middleware.RequireTyp("member"))
			platformbilling.MountMember(r, h)
		})
	})
	return r
}

func ownerToken(t *testing.T, tokens *auth.TokenService, user, org uuid.UUID, role auth.Role) string {
	t.Helper()
	tok, _, err := tokens.IssueAccess(user, org, role, "owner@platform.test")
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func do(h http.Handler, token, method, path string, body []byte) (int, string) {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr.Code, rr.Body.String()
}

func postHook(h *platformbilling.Handler, body []byte, sig string) (int, string) {
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/platform/paystack", bytes.NewReader(body))
	req.Header.Set("x-paystack-signature", sig)
	rr := httptest.NewRecorder()
	h.Paystack(rr, req)
	return rr.Code, rr.Body.String()
}

func insertOrg(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if id.String() == liveOrg {
		t.Fatal("refusing live org")
	}
	exec(t, ctx, pool, `INSERT INTO organizations (id, name, status) VALUES ($1, $2, 'active')`, id, name)
	exec(t, ctx, pool, `INSERT INTO org_subscriptions (org_id, status, billing_source) VALUES ($1, 'active', 'operator')`, id)
	return id
}

func insertUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, email string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	exec(t, ctx, pool, `INSERT INTO users (id, email) VALUES ($1, $2)`, id, email)
	return id
}

func subOf(t *testing.T, ctx context.Context, pool *pgxpool.Pool, org uuid.UUID) (string, string) {
	t.Helper()
	var status, source string
	if err := pool.QueryRow(ctx, `SELECT status, billing_source FROM org_subscriptions WHERE org_id = $1`, org).Scan(&status, &source); err != nil {
		t.Fatal(err)
	}
	return status, source
}

func exec(t *testing.T, ctx context.Context, pool *pgxpool.Pool, q string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(ctx, q, args...); err != nil {
		t.Fatal(err)
	}
}

func mustCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, q string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func applyMigrations(t *testing.T) *pgxpool.Pool {
	t.Helper()
	admin := testAdmin(t)
	ctx := context.Background()
	name := "platform_bill_" + strings.ReplaceAll(uuid.NewString(), "-", "") + "_test"
	if !strings.HasSuffix(name, "_test") {
		t.Fatal("child database name must end in _test")
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	cfg := admin.Config().Copy()
	cfg.ConnConfig.Database = name
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("connect child database")
	}
	t.Cleanup(func() {
		p.Close()
		if _, e := admin.Exec(ctx, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); e != nil {
			t.Error(e)
		}
	})
	for _, role := range []string{"syntropy_app", "syntropy_worker", "syntropy_radius", "syntropy_migrate"} {
		if _, err := p.Exec(ctx, "CREATE ROLE "+role+" NOLOGIN"); err != nil && !strings.Contains(err.Error(), "already exists") {
			t.Fatal(err)
		}
	}
	files, err := migrations.FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var ups []string
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".up.sql") {
			ups = append(ups, f.Name())
		}
	}
	sort.Strings(ups)
	for _, file := range ups {
		script, e := migrations.FS.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		conn, e := p.Acquire(ctx)
		if e != nil {
			t.Fatal(e)
		}
		_, e = conn.Exec(ctx, string(script))
		conn.Release()
		if e != nil {
			t.Fatalf("%s: %v", file, e)
		}
	}
	return p
}

func testAdmin(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("FINANCE_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("CUSTOMER_ACCOUNTS_TEST_DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("FINANCE_TEST_DATABASE_URL is not set")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("requires a disposable database whose name ends in _test")
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal("connect test database")
	}
	t.Cleanup(pool.Close)
	return pool
}
