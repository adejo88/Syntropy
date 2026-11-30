package platformadmin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

// Plans CRUD runs as syntropy_app, which has SELECT only on platform_plans:
// every write must go through the definers and leave an audit row.
func TestPlanWritesUseDefinersAndAudit(t *testing.T) {
	adminPool, app := platformDB(t)
	ctx := context.Background()
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	router := platformRouter(NewHandler(app, tokens), tokens)

	home, superID, supportID := uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := adminPool.Exec(ctx, q, args...); err != nil {
			t.Fatal(q, err)
		}
	}
	exec(`INSERT INTO organizations(id, name) VALUES ($1,'Plans Home')`, home)
	exec(`INSERT INTO users(id, email, password_hash, is_platform_admin, platform_role) VALUES
		($1,'p-super@example.test','x',true,'superadmin'),($2,'p-support@example.test','x',true,'support')`, superID, supportID)
	tok := func(id uuid.UUID, email string) string {
		s, _, _ := tokens.IssueAccessFull(id, home, auth.RoleOwner, email, "member", true)
		return s
	}
	sup, ro := tok(superID, "p-super@example.test"), tok(supportID, "p-support@example.test")

	var direct bool
	if err := adminPool.QueryRow(ctx, `SELECT has_table_privilege('syntropy_app', 'platform_plans', 'INSERT')`).Scan(&direct); err != nil || direct {
		t.Fatalf("syntropy_app must not insert into platform_plans directly (%v)", err)
	}

	// Only the unbilled operator plan is seeded; no invented prices.
	rec := getRec(router, "/v1/platform/plans", ro)
	var list struct {
		Plans []Plan `json:"plans"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Plans) != 1 || list.Plans[0].Code != "operator" || list.Plans[0].AmountKobo != nil ||
		list.Plans[0].MaxSites != 1 || list.Plans[0].MaxRouters != 2 {
		t.Fatalf("seeded plans %d %s", rec.Code, rec.Body.String())
	}
	operatorID := list.Plans[0].ID

	if c := postRec(router, "/v1/platform/plans", ro, `{"code":"growth","amount_kobo":500000,"max_sites":2,"max_routers":4}`).Code; c != 403 {
		t.Fatalf("support create %d", c)
	}
	for _, bad := range []string{
		`{"code":"Bad Code","amount_kobo":500000,"max_sites":2,"max_routers":4}`,
		`{"code":"growth","amount_kobo":0,"max_sites":2,"max_routers":4}`,
		`{"code":"growth","amount_kobo":500000,"max_sites":2,"max_routers":4,"interval":"weekly"}`,
		`{"code":"growth","amount_kobo":500000,"max_sites":2,"max_routers":4,"currency":"USD"}`,
	} {
		if c := postRec(router, "/v1/platform/plans", sup, bad).Code; c != 400 {
			t.Fatalf("bad plan %s -> %d", bad, c)
		}
	}
	rec = postRec(router, "/v1/platform/plans", sup, `{"code":"growth","amount_kobo":500000,"max_sites":2,"max_routers":4}`)
	var growth Plan
	_ = json.Unmarshal(rec.Body.Bytes(), &growth)
	if rec.Code != 201 || growth.AmountKobo == nil || *growth.AmountKobo != 500000 || !growth.Active {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	if c := postRec(router, "/v1/platform/plans", sup, `{"code":"growth","amount_kobo":500000,"max_sites":2,"max_routers":4}`).Code; c != 409 {
		t.Fatalf("duplicate %d", c)
	}
	planPath := "/v1/platform/plans/" + growth.ID.String()
	if rec := patchRec(router, planPath, sup, `{"amount_kobo":600000,"max_routers":5}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"amount_kobo":600000`) {
		t.Fatalf("update unused %d %s", rec.Code, rec.Body.String())
	}

	// Paying org on growth; a trial and a comped org on the same plan; one
	// operator org. Only the paying one is MRR.
	paying, trial, comped, operatorOrg := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO organizations(id, name) VALUES ($1,'Paying'),($2,'Trial'),($3,'Comped'),($4,'Operator')`, paying, trial, comped, operatorOrg)
	exec(`INSERT INTO org_subscriptions(org_id, plan_id, status, billing_source) VALUES
		($1,$5,'active','paystack'),($2,$5,'trialing','paystack'),($3,$5,'active','operator'),($4,$6,'active','operator')`,
		paying, trial, comped, operatorOrg, growth.ID, operatorID)

	if rec := patchRec(router, planPath, sup, `{"amount_kobo":700000}`); rec.Code != 409 || !strings.Contains(rec.Body.String(), "PLAN_IN_USE") {
		t.Fatalf("re-price in use %d %s", rec.Code, rec.Body.String())
	}
	if rec := patchRec(router, planPath, sup, `{"max_sites":3,"active":false}`); rec.Code != 200 {
		t.Fatalf("caps on used plan %d %s", rec.Code, rec.Body.String())
	}
	if rec := deleteRec(router, planPath, sup); rec.Code != 409 {
		t.Fatalf("delete used %d", rec.Code)
	}
	if rec := deleteRec(router, "/v1/platform/plans/"+operatorID.String(), sup); rec.Code != 409 {
		t.Fatalf("delete operator %d %s", rec.Code, rec.Body.String())
	}

	rec = getRec(router, "/v1/platform/analytics/revenue", ro)
	var rev RevenueAnalytics
	_ = json.Unmarshal(rec.Body.Bytes(), &rev)
	if rec.Code != 200 || rev.TotalMRRKobo != 600000 || rev.ProjectedARRKobo != 7200000 || rev.ActiveSubscriptions != 1 ||
		rev.TrialingSubscriptions != 1 || rev.OperatorCompedCount != 2 || rev.ARPUKobo != 600000 || len(rev.MonthlyTrend) != 6 {
		t.Fatalf("revenue %d %s", rec.Code, rec.Body.String())
	}
	for _, p := range rev.PlanBreakdown {
		switch p.Code {
		case "operator":
			if p.TotalMRRKobo != 0 || p.SubscriberCount != 1 || p.PayingCount != 0 {
				t.Fatalf("operator breakdown %+v", p)
			}
		case "growth":
			if p.TotalMRRKobo != 600000 || p.SubscriberCount != 3 || p.PayingCount != 1 {
				t.Fatalf("growth breakdown %+v", p)
			}
		}
	}

	if rec := getRec(router, "/v1/platform/orgs/"+paying.String()+"/subscription", ro); rec.Code != 200 ||
		!strings.Contains(rec.Body.String(), `"amount_kobo":600000`) || !strings.Contains(rec.Body.String(), `"status":"active"`) {
		t.Fatalf("subscription detail %d %s", rec.Code, rec.Body.String())
	}

	// An unused priced plan contributes nothing (it used to show its price).
	if c := postRec(router, "/v1/platform/plans", sup, `{"code":"spare","amount_kobo":900000,"max_sites":1,"max_routers":1}`).Code; c != 201 {
		t.Fatalf("spare %d", c)
	}
	rec = getRec(router, "/v1/platform/analytics/revenue", ro)
	_ = json.Unmarshal(rec.Body.Bytes(), &rev)
	for _, p := range rev.PlanBreakdown {
		if p.Code == "spare" && (p.TotalMRRKobo != 0 || p.SubscriberCount != 0) {
			t.Fatalf("unused plan shows revenue %+v", p)
		}
	}
	spare := ""
	for _, p := range rev.PlanBreakdown {
		if p.Code == "spare" {
			spare = p.PlanID.String()
		}
	}
	if rec := deleteRec(router, "/v1/platform/plans/"+spare, sup); rec.Code != 200 {
		t.Fatalf("delete unused %d %s", rec.Code, rec.Body.String())
	}

	for action, want := range map[string]int{"platform.plan_create": 2, "platform.plan_update": 2, "platform.plan_delete": 1} {
		var n int
		_ = adminPool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action=$1 AND actor_user_id=$2`, action, superID).Scan(&n)
		if n != want {
			t.Fatalf("%s audits %d want %d", action, n, want)
		}
	}
}
