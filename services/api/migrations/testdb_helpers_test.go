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

// migratedTestDB creates a throwaway database, applies every *.up.sql in
// order and drops it when the test ends.
func migratedTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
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
	t.Cleanup(func() {
		p.Close()
		if _, e := admin.Exec(ctx, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); e != nil {
			t.Error(e)
		}
	})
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
	// Production tables are owned by syntropy_migrate, as are the definer
	// functions that read them.
	if _, e := p.Exec(ctx, `DO $$ DECLARE r record; BEGIN
		FOR r IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' LOOP
			EXECUTE format('ALTER TABLE public.%I OWNER TO syntropy_migrate', r.tablename);
		END LOOP;
	END $$`); e != nil {
		t.Fatal(e)
	}
	return p
}
