package radiuswriter

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func isolationDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("CUSTOMER_ACCOUNTS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CUSTOMER_ACCOUNTS_TEST_DATABASE_URL must name a disposable migrated test database")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("refusing non-test database")
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func testNAS(id uuid.UUID) string {
	return "syn-" + strings.ReplaceAll(id.String()[:12], "-", "")
}

func TestProcessProvisionDoesNotWriteOtherOrgNAS(t *testing.T) {
	pool := isolationDB(t)
	ctx := context.Background()
	orgA, orgB := uuid.New(), uuid.New()
	siteA, siteB := uuid.New(), uuid.New()
	routerA, routerB := uuid.New(), uuid.New()
	nasA, nasB := testNAS(routerA), testNAS(routerB)
	if len(nasA) != len("syn-")+11 || len(nasB) != len("syn-")+11 || nasA == nasB {
		t.Fatal("NAS identifiers must be syn- plus 11 hex digits")
	}
	ent := uuid.New()
	outboxID := uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Isolation A'),($2,'Isolation B')`, orgA, orgB)
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site'),($3,$4,'Site')`, siteA, orgA, siteB, orgB)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Router',$4,$5)`, routerA, orgA, siteA, routerA.String(), nasA)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Router',$4,$5)`, routerB, orgB, siteB, routerB.String(), nasB)
	exec(`INSERT INTO entitlements(id,org_id,router_id,source,package_snapshot,starts_at,expires_at,status) VALUES($1,$2,$3,'payment','{"duration_sec":3600,"rate_limit":"1M/1M","shared_users":1}',now(),now()+interval '1 hour','pending_fulfillment')`, ent, orgA, routerA)
	exec(`INSERT INTO outbox(id,org_id,aggregate_type,aggregate_id,event_type,payload) VALUES($1,$2,'entitlement',$3,'provision','{}')`, outboxID, orgA, ent)

	if err := NewProvisioner(pool).ProcessProvision(ctx, outboxID, orgA, ent); err != nil {
		t.Fatal(err)
	}
	username := LoginUsername("hotspot", "", "", ent)
	rows, err := pool.Query(ctx, `SELECT value FROM radcheck WHERE username=$1 AND attribute='NAS-Identifier'`, username)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		values = append(values, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(values) != 1 || values[0] != nasA {
		t.Fatalf("NAS-Identifier = %q, want [%s]", values, nasA)
	}
	for _, v := range values {
		if v == nasB {
			t.Fatal("ProcessProvision wrote org B NAS-Identifier for org A entitlement")
		}
	}
	var bound string
	if err := pool.QueryRow(ctx, `SELECT nas_identifier FROM session_bindings WHERE entitlement_id=$1`, ent).Scan(&bound); err != nil || bound != nasA {
		t.Fatalf("session binding nas=%q err=%v", bound, err)
	}
}

func TestProcessProvisionWritesSimultaneousUseOne(t *testing.T) {
	pool := isolationDB(t)
	ctx := context.Background()
	org, site, router, ent, outboxID := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	nas := testNAS(router)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Cannot share')`, org)
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site')`, site, org)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Router',$4,$5)`, router, org, site, router.String(), nas)
	exec(`INSERT INTO entitlements(id,org_id,router_id,source,package_snapshot,starts_at,expires_at,status) VALUES($1,$2,$3,'voucher','{"duration_sec":3600,"rate_limit":"1M/1M","shared_users":1}',now(),now()+interval '1 hour','pending_fulfillment')`, ent, org, router)
	exec(`INSERT INTO outbox(id,org_id,aggregate_type,aggregate_id,event_type,payload) VALUES($1,$2,'entitlement',$3,'provision','{}')`, outboxID, org, ent)

	if err := NewProvisioner(pool).ProcessProvision(ctx, outboxID, org, ent); err != nil {
		t.Fatal(err)
	}
	username := LoginUsername("hotspot", "", "", ent)
	var val string
	if err := pool.QueryRow(ctx, `SELECT value FROM radcheck WHERE username=$1 AND attribute='Simultaneous-Use'`, username).Scan(&val); err != nil {
		t.Fatal(err)
	}
	if val != "1" {
		t.Fatalf("Simultaneous-Use=%q, want 1", val)
	}
}
