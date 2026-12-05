package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

// RunMigrations applies embedded SQL migrations (dir is usually ".").
func RunMigrations(databaseURL string, migrationsFS embed.FS, dir string) error {
	src, err := iofs.New(migrationsFS, dir)
	if err != nil {
		return fmt.Errorf("migration source: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, databaseURL)
	if err != nil {
		return fmt.Errorf("migrate init: %w", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate up: %w", err)
	}

	// Keep ordinary application grants synchronized without undoing the
	// explicit financial and audit privilege restrictions in migrations.
	if err := syncAppPermissions(databaseURL); err != nil {
		return fmt.Errorf("sync app permissions: %w", err)
	}

	return nil
}

func syncAppPermissions(databaseURL string) error {
	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err = db.ExecContext(ctx, `
		DO $$
        DECLARE t record;
		BEGIN
			IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
				FOR t IN SELECT tablename FROM pg_tables WHERE schemaname='public'
                  AND tablename NOT LIKE 'finance\_%' ESCAPE '\'
                  AND tablename NOT LIKE 'audit\_%' ESCAPE '\'
                  AND tablename NOT IN ('payments','wallet_ledger','customer_wallet_txns','webhook_events','platform_plans')
                LOOP
                  EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON TABLE public.%I TO syntropy_app',t.tablename);
                END LOOP;
				GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO syntropy_app;
				ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO syntropy_app;
				ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO syntropy_app;
				-- Later GRANT ALL TABLES migrations (000089 and earlier) reopen
				-- these. Restore the 000047–000049 restrictions every startup.
				IF to_regclass('public.finance_journals') IS NOT NULL THEN
					REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON finance_accounts, finance_journals, finance_lines FROM syntropy_app;
					GRANT SELECT ON finance_accounts, finance_journals, finance_lines TO syntropy_app;
				END IF;
				IF to_regclass('public.finance_contracts') IS NOT NULL THEN
					REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON finance_contracts FROM syntropy_app;
					GRANT SELECT ON finance_contracts TO syntropy_app;
				END IF;
				IF to_regclass('public.payments') IS NOT NULL THEN
					REVOKE UPDATE, DELETE, TRUNCATE ON payments FROM syntropy_app;
				END IF;
				IF to_regclass('public.customer_wallet_txns') IS NOT NULL THEN
					REVOKE UPDATE, DELETE, TRUNCATE ON customer_wallet_txns FROM syntropy_app;
				END IF;
				IF to_regclass('public.wallet_ledger') IS NOT NULL THEN
					REVOKE UPDATE, DELETE, TRUNCATE ON wallet_ledger FROM syntropy_app;
				END IF;
				IF to_regclass('public.audit_logs') IS NOT NULL THEN
					REVOKE UPDATE, DELETE, TRUNCATE ON audit_logs FROM syntropy_app;
				END IF;
				IF to_regclass('public.platform_plans') IS NOT NULL THEN
					REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON platform_plans FROM syntropy_app;
					GRANT SELECT ON platform_plans TO syntropy_app;
				END IF;
			END IF;
		END $$;
		DO $$
		DECLARE r text;
		BEGIN
			IF to_regclass('public.nas') IS NULL THEN
				RETURN;
			END IF;
			FOREACH r IN ARRAY ARRAY['syntropy_app', 'syntropy_worker', 'syntropy_radius']
			LOOP
				IF EXISTS (SELECT FROM pg_roles WHERE rolname = r) THEN
					EXECUTE format('REVOKE SELECT ON TABLE public.nas FROM %I', r);
					EXECUTE format('GRANT SELECT (id, nasname, shortname, type, ports, server, community, description, org_id, router_id) ON TABLE public.nas TO %I', r);
				END IF;
			END LOOP;
		END $$;
	`)
	return err
}
