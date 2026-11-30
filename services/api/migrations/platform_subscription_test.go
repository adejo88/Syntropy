package migrations

import (
	"context"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPlatformSubscriptionUpFile(t *testing.T) {
	up, err := os.ReadFile("000061_platform_subscription.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := os.ReadFile("000061_platform_subscription.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`(?i)\bCOMMIT\b`).Match(up) {
		t.Fatal("up migration contains COMMIT")
	}
	if regexp.MustCompile(`(?i)\bCOMMIT\b`).Match(down) {
		t.Fatal("down migration contains COMMIT")
	}
	if strings.Contains(strings.ToUpper(string(up)), "FORCE ROW LEVEL SECURITY") {
		t.Fatal("FORCE ROW LEVEL SECURITY")
	}
	text := string(up)
	for _, bad := range []string{
		"idx_entitlements_radius_username_lookup",
		"idx_radacct_retain",
		"syntropy_site_authorize",
		"coa_disconnect",
		"DELETE FROM radcheck",
		"DELETE FROM radreply",
		"finance_journals",
	} {
		if strings.Contains(text, bad) {
			t.Fatalf("up migration contains %s", bad)
		}
	}
	insertAt := strings.Index(text, "INSERT INTO platform_plans")
	fnAt := strings.Index(text, "FUNCTION syntropy_platform_store_plan")
	if insertAt >= 0 && (fnAt < 0 || insertAt < fnAt) {
		t.Fatal("migration seeds platform_plans")
	}
	downText := strings.ToLower(string(down))
	for _, bad := range []string{"organizations", "radcheck", "radreply", "finance_journals", "syntropy_site_authorize"} {
		if strings.Contains(downText, bad) {
			t.Fatalf("down migration mentions %s", bad)
		}
	}
}

func TestPlatformSubscriptionMigration(t *testing.T) {
	admin := commerceAdmin(t)
	ctx := context.Background()
	name := "platform_sub_" + strings.ReplaceAll(uuid.NewString(), "-", "") + "_test"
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
	defer func() {
		p.Close()
		if _, e := admin.Exec(ctx, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); e != nil {
			t.Error(e)
		}
	}()

	for _, role := range []string{"syntropy_migrate", "syntropy_app", "syntropy_worker", "syntropy_radius"} {
		if _, err := p.Exec(ctx, "CREATE ROLE "+role+" NOLOGIN"); err != nil && !strings.Contains(err.Error(), "already exists") {
			t.Fatal(err)
		}
	}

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
	apply := func(file string) {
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
		if _, e = conn.Exec(ctx, string(script)); e != nil {
			_, _ = conn.Exec(ctx, "ROLLBACK")
			t.Fatalf("%s: %v", file, e)
		}
	}
	orgID := uuid.New()
	if orgID.String() == "506a3ec4-2337-492c-9897-8a0d213bace8" {
		t.Fatal("refusing live org")
	}
	for _, file := range ups {
		if file == "000061_platform_subscription.up.sql" {
			if _, e := p.Exec(ctx, `INSERT INTO organizations (id, name, status) VALUES ($1, 'Backfill Co', 'active')`, orgID); e != nil {
				t.Fatal(e)
			}
		}
		apply(file)
	}

	var monthly int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM platform_plans WHERE code = 'syntropy-monthly'`).Scan(&monthly); err != nil {
		t.Fatal(err)
	}
	if monthly != 0 {
		t.Fatal("syntropy-monthly must be created at checkout, not by a migration")
	}
	var catalog int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM platform_plans WHERE code IN ('starter-monthly','growth-monthly','scale-monthly','enterprise-monthly')`).Scan(&catalog); err != nil {
		t.Fatal(err)
	}
	if catalog != 0 {
		t.Fatalf("priced catalog plans must not be seeded: %d", catalog)
	}
	var operatorPlans int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM platform_plans WHERE code = 'operator' AND amount_kobo IS NULL AND max_sites = 1 AND max_routers = 2`).Scan(&operatorPlans); err != nil {
		t.Fatal(err)
	}
	if operatorPlans != 1 {
		t.Fatalf("operator plan: %d", operatorPlans)
	}
	var status, source string
	if err := p.QueryRow(ctx, `SELECT status, billing_source FROM org_subscriptions WHERE org_id = $1`, orgID).Scan(&status, &source); err != nil {
		t.Fatal(err)
	}
	if status != "active" || source != "operator" {
		t.Fatalf("backfill = %s/%s", status, source)
	}
	var orgStatus string
	if err := p.QueryRow(ctx, `SELECT status FROM organizations WHERE id = $1`, orgID).Scan(&orgStatus); err != nil {
		t.Fatal(err)
	}
	if orgStatus != "active" {
		t.Fatalf("organization status changed to %s", orgStatus)
	}
	var radiusSelect bool
	if err := p.QueryRow(ctx, `SELECT has_table_privilege('syntropy_radius', 'org_subscriptions', 'SELECT')`).Scan(&radiusSelect); err != nil {
		t.Fatal(err)
	}
	if radiusSelect {
		t.Fatal("syntropy_radius can select org_subscriptions")
	}
	var appSelect bool
	if err := p.QueryRow(ctx, `SELECT has_table_privilege('syntropy_app', 'platform_plans', 'SELECT')`).Scan(&appSelect); err != nil {
		t.Fatal(err)
	}
	if !appSelect {
		t.Fatal("syntropy_app cannot select platform_plans")
	}
	var radiusExec bool
	if err := p.QueryRow(ctx, `SELECT has_function_privilege('syntropy_radius', 'syntropy_platform_apply_webhook(text, text, uuid, bigint, text, text, text, text, timestamptz, timestamptz, bytea, integer, text)', 'EXECUTE')`).Scan(&radiusExec); err != nil {
		t.Fatal(err)
	}
	if radiusExec {
		t.Fatal("syntropy_radius can execute apply_webhook")
	}

	// Later migrations reference platform_plans. Roll them back in order
	// before 000061's down, which drops the billing tables.
	var downs []string
	all, err := FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range all {
		if strings.HasSuffix(f.Name(), ".down.sql") && f.Name() >= "000061_" {
			downs = append(downs, f.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(downs)))
	for _, file := range downs {
		down, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Exec(ctx, string(down)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	var left int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name IN ('platform_plans','org_subscriptions','platform_invoices','platform_webhook_events')`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("down left %d tables", left)
	}
	if err := p.QueryRow(ctx, `SELECT status FROM organizations WHERE id = $1`, orgID).Scan(&orgStatus); err != nil || orgStatus != "active" {
		t.Fatalf("org after down: %s %v", orgStatus, err)
	}
}
