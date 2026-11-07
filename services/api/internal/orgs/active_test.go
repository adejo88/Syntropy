package orgs

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const liveOrgID = "506a3ec4-2337-492c-9897-8a0d213bace8"

func activeDB(t *testing.T) *pgxpool.Pool {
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

func setOrgStatus(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, status string) {
	t.Helper()
	if id.String() == liveOrgID {
		t.Fatal("refusing to update the live organization")
	}
	tag, err := pool.Exec(context.Background(), `
		UPDATE organizations SET status = $2
		WHERE id = $1 AND id <> '506a3ec4-2337-492c-9897-8a0d213bace8'::uuid
	`, id, status)
	if err != nil {
		t.Fatal(err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("status update affected %d rows", tag.RowsAffected())
	}
}

func TestRequireActive(t *testing.T) {
	pool := activeDB(t)
	ctx := context.Background()
	org := uuid.New()
	if org.String() == liveOrgID {
		t.Fatal("fixture collided with the live organization")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO organizations(id,name) VALUES($1,'RequireActive')`, org); err != nil {
		t.Fatal(err)
	}
	svc := NewService(pool, nil)
	if err := svc.RequireActive(ctx, org); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"suspended", "deleted"} {
		setOrgStatus(t, pool, org, status)
		err := svc.RequireActive(ctx, org)
		if !errors.Is(err, ErrNotActive) {
			t.Fatalf("%s: %v", status, err)
		}
	}
	if err := svc.RequireActive(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing org: %v", err)
	}
}
