package outbox

import (
	"context"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/migrations"
)

func TestPacketSecretDoesNotQueryNAS(t *testing.T) {
	const platform = "platform-fixture-secret"
	r := NewRunner(nil, nil, nil, nil, nil).WithRadiusSecret(platform)
	if got := r.packetSecret(context.Background()); got != platform {
		t.Fatal("packetSecret must return the env platform secret")
	}
	empty := NewRunner(nil, nil, nil, nil, nil)
	if got := empty.packetSecret(context.Background()); got != "" {
		t.Fatal("empty env must not fall back to nas.secret")
	}
	if got := empty.secretForNAS(context.Background(), "10.0.0.9"); got != "" {
		t.Fatal("missing pool must stay on the platform secret")
	}
}

func TestSecretForNASStaysPlatformUntilSeen(t *testing.T) {
	pool := coaTestPool(t)
	ctx := context.Background()
	orgID, routerID := uuid.New(), uuid.New()
	if orgID.String() == "506a3ec4-2337-492c-9897-8a0d213bace8" || routerID.String() == "bbccb1b3-ad51-463b-a6bc-3fec691eb21b" {
		t.Fatal("fixture collided with the live org or router")
	}
	const peer = "10.0.0.9"
	if peer == "10.0.0.2" {
		t.Fatal("fixture peer must not be the live router")
	}
	nasID := "syn-" + strings.ReplaceAll(routerID.String()[:12], "-", "")
	const (
		platformSecret = "platform-fixture-secret"
		orgSecret      = "org-coa-fixture-secret"
		catchAll       = "catch-all-fixture-secret"
	)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations (id, name) VALUES ($1, 'CoA fixture')`, orgID)
	siteID := uuid.New()
	exec(`INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Site')`, siteID, orgID)
	exec(`INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, wg_allowed_ip, status)
		VALUES ($1, $2, $3, 'Peer', $4, $5, $6, 'online')`,
		routerID, orgID, siteID, routerID.String(), nasID, peer)
	exec(`DELETE FROM nas WHERE nasname = '0.0.0.0/0' OR shortname = 'syntropy-cgnat' OR shortname = $1`, nasID)
	exec(`INSERT INTO nas (nasname, shortname, type, secret, description)
		VALUES ('0.0.0.0/0', 'syntropy-cgnat', 'other', $1, 'catch-all')`, catchAll)
	exec(`INSERT INTO nas (nasname, shortname, type, secret, description, org_id, router_id)
		VALUES ($1, $2, 'other', $3, 'tier A tunnel client', $4, $5)`,
		peer, nasID, orgSecret, orgID, routerID)

	bare := NewRunner(pool, nil, nil, nil, nil)
	if got := bare.packetSecret(ctx); got != "" {
		t.Fatal("packetSecret must not read the catch-all secret")
	}
	if got := bare.secretForNAS(ctx, peer); got != "" {
		t.Fatal("CoA must not use the org secret before radius_client_seen")
	}

	worker := NewRunner(rolePool(t, "syntropy_worker"), nil, nil, nil, nil).WithRadiusSecret(platformSecret)
	if got := worker.secretForNAS(ctx, peer); got != platformSecret {
		t.Fatal("CoA must stay on the platform secret before radius_client_seen")
	}
	if got := worker.secretForNAS(ctx, "0.0.0.0/0"); got != platformSecret {
		t.Fatal("catch-all nasname must stay on the platform secret")
	}
	var seen int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM radius_client_seen WHERE nas_identifier = $1`, nasID).Scan(&seen); err != nil {
		t.Fatal(err)
	}
	if seen != 0 {
		t.Fatal("secretForNAS must not insert radius_client_seen")
	}

	// The post-auth unlang inserts this row. This test only observes it.
	exec(`INSERT INTO radius_client_seen (nas_identifier, src, seen_at) VALUES ($1, $2::inet, clock_timestamp())`, nasID, peer)
	if got := worker.secretForNAS(ctx, peer+"/32"); got != orgSecret {
		t.Fatal("CoA must use the org secret after radius_client_seen matches the peer")
	}
	exec(`UPDATE radius_client_seen SET src = '10.0.0.8' WHERE nas_identifier = $1`, nasID)
	if got := worker.secretForNAS(ctx, peer); got != platformSecret {
		t.Fatal("a seen row from another address must keep CoA on the platform secret")
	}

	var workerExec, appExec bool
	if err := pool.QueryRow(ctx, `SELECT has_function_privilege('syntropy_worker', 'syntropy_coa_secret(text)', 'EXECUTE')`).Scan(&workerExec); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT has_function_privilege('syntropy_app', 'syntropy_coa_secret(text)', 'EXECUTE')`).Scan(&appExec); err != nil {
		t.Fatal(err)
	}
	if !workerExec || appExec {
		t.Fatal("syntropy_coa_secret must be executable by syntropy_worker only")
	}
	app := rolePool(t, "syntropy_app")
	var secret string
	err := app.QueryRow(ctx, `SELECT secret FROM nas WHERE nasname = $1`, peer).Scan(&secret)
	if err == nil {
		t.Fatal("syntropy_app must not read nas.secret")
	}
}

var (
	coaSchemaOnce sync.Once
	coaSchemaErr  error
)

func coaTestPool(t *testing.T) *pgxpool.Pool {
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
	coaSchemaOnce.Do(func() {
		coaSchemaErr = prepareCoaSchema(dsn)
	})
	if coaSchemaErr != nil {
		t.Fatal(coaSchemaErr)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func prepareCoaSchema(dsn string) error {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `
		DO $$ BEGIN
			IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_migrate') THEN
				CREATE ROLE syntropy_migrate NOLOGIN;
			END IF;
			IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
				CREATE ROLE syntropy_app NOLOGIN;
			END IF;
			IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN
				CREATE ROLE syntropy_worker NOLOGIN;
			END IF;
			IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_radius') THEN
				CREATE ROLE syntropy_radius NOLOGIN;
			END IF;
		END $$
	`); err != nil {
		return err
	}
	if err := db.RunMigrations(dsn, migrations.FS, "."); err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		DO $$ DECLARE r record; BEGIN
			FOR r IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' LOOP
				EXECUTE format('ALTER TABLE public.%I OWNER TO syntropy_migrate', r.tablename);
			END LOOP;
			-- 000060 grants this only when syntropy_worker already exists; another
			-- package may have migrated this shared DB before the role was created.
			REVOKE ALL ON FUNCTION syntropy_coa_secret(text) FROM PUBLIC;
			GRANT EXECUTE ON FUNCTION syntropy_coa_secret(text) TO syntropy_worker;
		END $$
	`)
	return err
}

func rolePool(t *testing.T, role string) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("CUSTOMER_ACCOUNTS_TEST_DATABASE_URL")
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("options", "-c role="+role)
	u.RawQuery = q.Encode()
	pool, err := pgxpool.New(context.Background(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var who string
	if err := pool.QueryRow(context.Background(), `SELECT current_user`).Scan(&who); err != nil {
		t.Fatal(err)
	}
	if who != role {
		t.Fatalf("connected as %s", who)
	}
	return pool
}
