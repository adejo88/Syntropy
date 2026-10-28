package migrations

import (
	"context"
	"errors"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCommerceOrgForeignKeyRejectsCrossOrgPackage(t *testing.T) {
	admin := commerceAdmin(t)
	ctx := context.Background()
	name := "commerce_org_keys_" + strings.ReplaceAll(uuid.NewString(), "-", "") + "_test"
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	cfg := admin.Config().Copy()
	cfg.ConnConfig.Database = name
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		p.Close()
		if _, e := admin.Exec(ctx, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); e != nil {
			t.Error(e)
		}
	}()

	files, err := FS.ReadDir(".")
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
	apply := func(file string) error {
		t.Helper()
		script, e := FS.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		conn, e := p.Acquire(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer conn.Release()
		_, e = conn.Exec(ctx, string(script))
		if e != nil {
			_, _ = conn.Exec(ctx, "ROLLBACK")
		}
		return e
	}
	for _, file := range ups {
		if file >= "000056" {
			continue
		}
		if e := apply(file); e != nil {
			t.Fatalf("%s: %v", file, e)
		}
	}

	orgA, orgB := uuid.New(), uuid.New()
	siteA, siteB := uuid.New(), uuid.New()
	routerA := uuid.New()
	pkgA, pkgB := uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := p.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Org A'),($2,'Org B')`, orgA, orgB)
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site'),($3,$4,'Site')`, siteA, orgA, siteB, orgB)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Router',$4,$4)`, routerA, orgA, siteA, routerA.String())
	exec(`INSERT INTO packages(id,org_id,name,price_kobo,duration_sec,rate_limit) VALUES($1,$2,'Hour A',10000,3600,'1M/1M')`, pkgA, orgA)
	exec(`INSERT INTO packages(id,org_id,name,price_kobo,duration_sec,rate_limit) VALUES($1,$2,'Hour B',10000,3600,'1M/1M')`, pkgB, orgB)
	insertIntent := func(id, pkg uuid.UUID) error {
		t.Helper()
		_, e := p.Exec(ctx, `
			INSERT INTO payment_intents(
				id, org_id, router_id, package_id, amount_kobo, package_snapshot,
				paystack_reference, status, payment_intent_expires_at
			) VALUES ($1,$2,$3,$4,10000,'{}',$5,'awaiting_customer_payment', now()+interval '1 hour')
		`, id, orgA, routerA, pkg, id.String())
		return e
	}
	same := uuid.New()
	if e := insertIntent(same, pkgA); e != nil {
		t.Fatal(e)
	}
	dirty := uuid.New()
	if e := insertIntent(dirty, pkgB); e != nil {
		t.Fatalf("cross-org package_id before migration: %v", e)
	}
	if e := apply("000056_commerce_org_keys.up.sql"); e == nil || !strings.Contains(e.Error(), "cross-org row: payment_intents.package") {
		t.Fatalf("dirty migration: %v", e)
	}
	exec(`DELETE FROM payment_intents WHERE id=$1`, dirty)
	if e := apply("000056_commerce_org_keys.up.sql"); e != nil {
		t.Fatal(e)
	}

	var pkgCol, bindingOrg int
	if e := p.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_schema='public' AND table_name='vouchers' AND column_name='package_id'`).Scan(&pkgCol); e != nil || pkgCol != 0 {
		t.Fatalf("vouchers.package_id count=%d err=%v", pkgCol, e)
	}
	if e := p.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_schema='public' AND table_name='session_bindings' AND column_name='org_id'`).Scan(&bindingOrg); e != nil || bindingOrg != 0 {
		t.Fatalf("session_bindings.org_id count=%d err=%v", bindingOrg, e)
	}
	var oldFK int
	if e := p.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE conname='payment_intents_package_id_fkey'`).Scan(&oldFK); e != nil || oldFK != 0 {
		t.Fatalf("single-column package fk still present: %d %v", oldFK, e)
	}

	again := uuid.New()
	if e := insertIntent(again, pkgA); e != nil {
		t.Fatal(e)
	}
	crossed := uuid.New()
	err = insertIntent(crossed, pkgB)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" || pgErr.ConstraintName != "payment_intents_org_package_fkey" {
		t.Fatalf("cross-org package_id after migration: %v", err)
	}

	if e := apply("000056_commerce_org_keys.down.sql"); e != nil {
		t.Fatal(e)
	}
	restored := uuid.New()
	if e := insertIntent(restored, pkgB); e != nil {
		t.Fatalf("cross-org package_id after down: %v", e)
	}
	if e := p.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE conname='payment_intents_package_id_fkey'`).Scan(&oldFK); e != nil || oldFK != 1 {
		t.Fatalf("single-column package fk after down: %d %v", oldFK, e)
	}
}

func commerceAdmin(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("FINANCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("FINANCE_TEST_DATABASE_URL is not set")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("requires disposable _test database")
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}
