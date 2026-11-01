package fleet

import (
	"context"
	"errors"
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

// testNAS is CreateRouter's identifier: the first 12 UUID characters with the hyphen removed.
func testNAS(id uuid.UUID) string {
	return "syn-" + strings.ReplaceAll(id.String()[:12], "-", "")
}

func TestCrossTenantRouterGet(t *testing.T) {
	pool := isolationDB(t)
	ctx := context.Background()
	orgA, orgB := uuid.New(), uuid.New()
	siteA, siteB := uuid.New(), uuid.New()
	routerA, routerB := uuid.New(), uuid.New()
	nasA, nasB := testNAS(routerA), testNAS(routerB)
	if len(nasA) != len("syn-")+11 || len(nasB) != len("syn-")+11 || nasA == nasB {
		t.Fatalf("NAS identifiers must be syn- plus 11 hex digits")
	}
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

	s := NewService(pool, nil, nil, "", "", "", "", "")
	got, err := s.GetRouter(ctx, orgA, routerA)
	if err != nil || got.OrgID != orgA || got.NasIdentifier != nasA {
		t.Fatalf("org A router: org=%s nas=%s err=%v", got.OrgID, got.NasIdentifier, err)
	}
	if _, err = s.GetRouter(ctx, orgB, routerA); !errors.Is(err, ErrNotFound) {
		t.Fatalf("org B read org A router: %v", err)
	}
}
