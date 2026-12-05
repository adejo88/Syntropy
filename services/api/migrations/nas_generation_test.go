package migrations

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/acctsync"
)

func TestNASGenerationReconciliationClosesOnlyEligibleSessions(t *testing.T) {
	pool := migratedTestDB(t)
	ctx := context.Background()
	orgA, orgB := uuid.New(), uuid.New()
	siteA, siteB := uuid.New(), uuid.New()
	routerA, routerB := uuid.New(), uuid.New()
	entA, entB := uuid.New(), uuid.New()
	userA := "e_" + uuid.NewString()
	userB := "e_" + uuid.NewString()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO organizations(id,name) VALUES($1,'NAS A'),($2,'NAS B')`, []any{orgA, orgB}},
		{`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site A'),($3,$4,'Site B')`, []any{siteA, orgA, siteB, orgB}},
		{`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier,wg_allowed_ip) VALUES
			($1,$2,$3,'Router A','nas-generation-a','syn-aaaaaaaaaaa','10.66.10.1'),
			($4,$5,$6,'Router B','nas-generation-b','syn-bbbbbbbbbbb','10.66.10.2')`, []any{routerA, orgA, siteA, routerB, orgB, siteB}},
		{`INSERT INTO entitlements(id,org_id,router_id,site_id,source,package_snapshot,starts_at,expires_at,status,radius_username) VALUES
			($1,$2,$3,$4,'admin','{}',NOW()-interval '1 day',NOW()+interval '1 day','active',$5),
			($6,$7,$8,$9,'admin','{}',NOW()-interval '1 day',NOW()+interval '1 day','active',$10)`, []any{entA, orgA, routerA, siteA, userA, entB, orgB, routerB, siteB, userB}},
		{`INSERT INTO radacct(acctsessionid,acctuniqueid,username,nasipaddress,acctstarttime,acctupdatetime,acctinputoctets,acctoutputoctets) VALUES
			('old-a','old-a',$1,'10.66.10.1',NOW()-interval '1 hour',NOW()-interval '10 minutes',10,20),
			('fresh-a','fresh-a',$1,'10.66.10.1',NOW()-interval '1 minute',NOW()-interval '30 seconds',1,2),
			('old-b','old-b',$2,'10.66.10.2',NOW()-interval '1 hour',NOW()-interval '10 minutes',30,40)`, []any{userA, userB}},
		{`INSERT INTO nas_accounting_events(org_id,router_id,nas_identifier,src,event_type,event_at,received_at)
			VALUES($1,$2,'syn-aaaaaaaaaaa','10.66.10.1','Accounting-On',NOW()-interval '5 minutes',NOW()-interval '5 minutes')`, []any{orgA, routerA}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}

	closed, processed, err := acctsync.ReconcileNASGenerations(ctx, pool, 4*time.Minute)
	if err != nil || closed != 1 || processed != 1 {
		t.Fatalf("reconcile closed=%d processed=%d err=%v", closed, processed, err)
	}
	var stopEqual bool
	var cause string
	if err := pool.QueryRow(ctx, `SELECT acctstoptime=acctupdatetime,acctterminatecause FROM radacct WHERE acctuniqueid='old-a'`).Scan(&stopEqual, &cause); err != nil {
		t.Fatal(err)
	}
	if !stopEqual || cause != "NAS-Reboot-Reconciled" {
		t.Fatalf("estimated stop=%v cause=%q", stopEqual, cause)
	}
	for _, id := range []string{"fresh-a", "old-b"} {
		if got := mustInt(t, pool, ctx, `SELECT COUNT(*) FROM radacct WHERE acctuniqueid=$1 AND acctstoptime IS NULL`, id); got != 1 {
			t.Fatalf("%s was incorrectly closed", id)
		}
	}
	if got := mustInt(t, pool, ctx, `SELECT sessions_closed FROM nas_accounting_events WHERE router_id=$1 AND reconciled_at IS NOT NULL`, routerA); got != 1 {
		t.Fatalf("event reconciliation count=%d", got)
	}

	if err := acctsync.Sync(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if got := mustInt(t, pool, ctx, `SELECT COUNT(*) FROM entitlement_usage_sessions WHERE acct_unique_id='old-a' AND stop_time_estimated`); got != 1 {
		t.Fatal("estimated stop provenance was not folded")
	}
	closed, processed, err = acctsync.ReconcileNASGenerations(ctx, pool, 4*time.Minute)
	if err != nil || closed != 0 || processed != 0 {
		t.Fatalf("idempotent replay closed=%d processed=%d err=%v", closed, processed, err)
	}
}
