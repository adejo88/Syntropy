package platformadmin

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/orgpurge"
)

func TestSoftDeleteUndeleteAndPurge(t *testing.T) {
	adminPool, app := platformDB(t)
	ctx := context.Background()
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	router := platformRouter(NewHandler(app, tokens), tokens)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := adminPool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	home, old, recent, live := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	adminID, oldUser, recentUser, shared := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	const pw = "fixture-password-1"
	hash, err := auth.HashPassword(pw)
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO organizations(id, name) VALUES ($1,'Home'),($2,'Old Org'),($3,'Recent Org'),($4,'Live Org')`, home, old, recent, live)
	exec(`INSERT INTO users(id, email, password_hash, is_platform_admin, platform_role) VALUES ($1,'padmin@example.test',$5,true,'superadmin'),
		($2,'old@example.test',$5,false,NULL),($3,'recent@example.test',$5,false,NULL),($4,'shared@example.test',$5,false,NULL)`,
		adminID, oldUser, recentUser, shared, hash)
	exec(`INSERT INTO org_members(org_id, user_id, role, status, joined_at) VALUES
		($1,$2,'owner','active',now()),($3,$4,'owner','active',now()),($5,$6,'owner','active',now()),
		($3,$7,'viewer','active',now()),($8,$7,'owner','active',now())`,
		home, adminID, old, oldUser, recent, recentUser, shared, live)
	exec(`INSERT INTO customers(org_id, phone, name) VALUES ($1,'08030000001','Ada'),($2,'08030000002','Bola')`, old, recent)
	plat, _, err := tokens.IssueAccessFull(adminID, home, auth.RoleOwner, "padmin@example.test", "member", true)
	if err != nil {
		t.Fatal(err)
	}

	for _, org := range []struct {
		id   uuid.UUID
		name string
	}{{old, "Old Org"}, {recent, "Recent Org"}} {
		if rec := postRec(router, "/v1/platform/orgs/"+org.id.String()+"/delete", plat, `{"confirm_name":"`+org.name+`","confirm":"delete"}`); rec.Code != http.StatusOK {
			t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
		}
	}
	var scheduled int
	if err := adminPool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='platform.org_purge_scheduled' AND metadata ? 'purge_after'`).Scan(&scheduled); err != nil || scheduled != 2 {
		t.Fatalf("purge scheduled audits %d %v", scheduled, err)
	}
	// Plain restore no longer brings back a deleted org.
	if rec := postRec(router, "/v1/platform/orgs/"+recent.String()+"/restore", plat, `{"confirm_name":"Recent Org"}`); rec.Code != http.StatusConflict {
		t.Fatalf("restore of deleted: %d", rec.Code)
	}
	rec := getRec(router, "/v1/platform/orgs/"+recent.String(), plat)
	var got Org
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.PurgeAfter == nil || got.PurgeAfter.Before(time.Now().Add(29*24*time.Hour)) {
		t.Fatalf("purge_after: %s %v", rec.Body.String(), err)
	}
	exec(`UPDATE organizations SET deleted_at = now() - interval '31 days' WHERE id = $1`, old)
	exec(`UPDATE organizations SET deleted_at = now() - interval '29 days' WHERE id = $1`, recent)

	// The api role cannot purge.
	if _, err := app.Exec(ctx, `SELECT syntropy_purge_org($1)`, old); err == nil {
		t.Fatal("syntropy_app could purge")
	}
	worker := workerPool(t, adminPool)
	res, err := orgpurge.RunOnce(ctx, worker, 10)
	if err != nil || len(res) != 1 || res[0].OrgID != old || res[0].Outcome != "purged" {
		t.Fatalf("purge run: %+v %v", res, err)
	}
	var n int
	if err := adminPool.QueryRow(ctx, `SELECT count(*) FROM customers WHERE org_id=$1`, old).Scan(&n); err != nil || n != 0 {
		t.Fatalf("old customers %d %v", n, err)
	}
	if err := adminPool.QueryRow(ctx, `SELECT count(*) FROM customers WHERE org_id=$1`, recent).Scan(&n); err != nil || n != 1 {
		t.Fatalf("recent customers %d %v", n, err)
	}
	var email, status string
	if err := adminPool.QueryRow(ctx, `SELECT email, status FROM users WHERE id=$1`, oldUser).Scan(&email, &status); err != nil || email == "old@example.test" || status != "disabled" {
		t.Fatalf("old user not anonymized: %s %s %v", email, status, err)
	}
	if err := adminPool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE org_id=$1 AND action='platform.org_purge' AND actor_type='system'`, old).Scan(&n); err != nil || n != 1 {
		t.Fatalf("purge audit %d %v", n, err)
	}
	if err := adminPool.QueryRow(ctx, `SELECT count(*) FROM organizations WHERE id=$1 AND purged_at IS NOT NULL`, old).Scan(&n); err != nil || n != 1 {
		t.Fatalf("tombstone %d %v", n, err)
	}
	// Rerun purges nothing.
	if res, err := orgpurge.RunOnce(ctx, worker, 10); err != nil || len(res) != 0 {
		t.Fatalf("rerun: %+v %v", res, err)
	}
	var out []byte
	if err := worker.QueryRow(ctx, `SELECT syntropy_purge_org($1)`, old).Scan(&out); err != nil || !json.Valid(out) || string(out) != `{"outcome": "already_purged"}` {
		t.Fatalf("direct rerun: %s %v", out, err)
	}
	if err := worker.QueryRow(ctx, `SELECT syntropy_purge_org('506a3ec4-2337-492c-9897-8a0d213bace8')`).Scan(&out); err != nil || string(out) != `{"outcome": "protected"}` {
		t.Fatalf("protected: %s %v", out, err)
	}

	if rec := postRec(router, "/v1/platform/orgs/"+old.String()+"/undelete", plat, `{"confirm_name":"Old Org"}`); rec.Code != http.StatusGone {
		t.Fatalf("undelete purged: %d %s", rec.Code, rec.Body.String())
	}
	if rec := postRec(router, "/v1/platform/orgs/"+recent.String()+"/undelete", plat, `{"confirm_name":"wrong"}`); rec.Code != http.StatusConflict {
		t.Fatalf("undelete wrong name: %d", rec.Code)
	}
	authSvc := auth.NewService(app, tokens)
	if _, err := authSvc.Login(ctx, "recent@example.test", pw, false); err == nil {
		t.Fatal("login on deleted org")
	}
	if rec := postRec(router, "/v1/platform/orgs/"+recent.String()+"/undelete", plat, `{"confirm_name":"Recent Org"}`); rec.Code != http.StatusOK {
		t.Fatalf("undelete: %d %s", rec.Code, rec.Body.String())
	}
	if s := orgStatus(t, adminPool, recent); s != "active" {
		t.Fatalf("restored status %s", s)
	}
	if _, err := authSvc.Login(ctx, "recent@example.test", pw, false); err != nil {
		t.Fatalf("login after undelete: %v", err)
	}
	// The shared member also belongs to Live Org, so it is untouched.
	if err := adminPool.QueryRow(ctx, `SELECT email FROM users WHERE id=$1`, shared).Scan(&email); err != nil || email != "shared@example.test" {
		t.Fatalf("shared user changed: %s %v", email, err)
	}
	if rec := postRec(router, "/v1/platform/orgs/"+recent.String()+"/undelete", plat, `{"confirm_name":"Recent Org"}`); rec.Code != http.StatusConflict {
		t.Fatalf("undelete active: %d", rec.Code)
	}
}

func workerPool(t *testing.T, admin *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	cfg := admin.Config().Copy()
	cfg.ConnConfig.RuntimeParams["role"] = "syntropy_worker"
	p, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}
