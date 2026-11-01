package migrations

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Org B's allocator must see org A's tunnel address as taken even though RLS
// hides org A's wg_peers and routers rows from syntropy_app.
func TestWGIPTakenIsGlobalAcrossOrgs(t *testing.T) {
	admin := commerceAdmin(t)
	ctx := context.Background()
	name := "wg_ip_" + strings.ReplaceAll(uuid.NewString(), "-", "") + "_test"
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
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := p.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(`DO $$ BEGIN
		IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_migrate') THEN CREATE ROLE syntropy_migrate NOLOGIN; END IF;
		IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN CREATE ROLE syntropy_app NOLOGIN; END IF;
		IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN CREATE ROLE syntropy_worker NOLOGIN; END IF;
		IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_radius') THEN CREATE ROLE syntropy_radius NOLOGIN; END IF;
	END $$`)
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
	for _, file := range ups {
		script, e := FS.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = p.Exec(ctx, string(script)); e != nil {
			t.Fatalf("%s: %v", file, e)
		}
	}
	exec(`GRANT USAGE ON SCHEMA public TO syntropy_app`)
	exec(`GRANT SELECT ON wg_peers, routers TO syntropy_app`)

	orgA, orgB := uuid.New(), uuid.New()
	siteA, routerA := uuid.New(), uuid.New()
	exec(`INSERT INTO organizations (id, name) VALUES ($1, 'WG A'), ($2, 'WG B')`, orgA, orgB)
	exec(`INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Site A')`, siteA, orgA)
	exec(`INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, wg_allowed_ip, status)
		VALUES ($1, $2, $3, 'Gate', 'wga-gate', 'syn-aaaaaaaaaaa', '10.0.0.9', 'online')`, routerA, orgA, siteA)
	exec(`INSERT INTO wg_peers (router_id, org_id, public_key, allowed_ip, endpoint, persistent_keepalive)
		VALUES ($1, $2, 'pubkey-a', '10.0.0.7/32', '', 25)`, routerA, orgA)

	tx, err := p.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE syntropy_app`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('syntropy.org_id', $1, true)`, orgB.String()); err != nil {
		t.Fatal(err)
	}
	var visible bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM wg_peers WHERE host(allowed_ip) = '10.0.0.7')`).Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if visible {
		t.Fatal("fixture: RLS should hide org A's peer from org B")
	}
	for host, want := range map[string]bool{"10.0.0.7": true, "10.0.0.9": true, "10.0.0.8": false} {
		var got bool
		if err := tx.QueryRow(ctx, `SELECT syntropy_wg_ip_taken($1)`, host).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("syntropy_wg_ip_taken(%s) = %v, want %v", host, got, want)
		}
	}
}
