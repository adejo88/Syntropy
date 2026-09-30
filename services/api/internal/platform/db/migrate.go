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

	// Post-migration hook: guarantee syntropy_app has full CRUD on all tables and sequences,
	// and that future tables automatically inherit default privileges.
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
		BEGIN
			IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
				GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
				GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO syntropy_app;
				ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO syntropy_app;
				ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO syntropy_app;
			END IF;
		END $$;
	`)
	return err
}
