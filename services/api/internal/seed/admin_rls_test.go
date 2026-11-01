package seed

import (
	"context"
	"os"
	"testing"

	"github.com/salanium/syntropy/services/api/internal/platform/db"
)

// RLS_TEST_DATABASE_URL must be a syntropy_app (RLS-enforced) DSN for a DB
// where SEED_RLS_TEST_EMAIL already exists with an active owner membership.
// Admin() on an existing user only reads, so re-running is safe.
func TestAdminExistingUserUnderRLS(t *testing.T) {
	dsn, email := os.Getenv("RLS_TEST_DATABASE_URL"), os.Getenv("SEED_RLS_TEST_EMAIL")
	if dsn == "" || email == "" {
		t.Skip("RLS_TEST_DATABASE_URL / SEED_RLS_TEST_EMAIL not set")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var visible int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM org_members`).Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if visible != 0 {
		t.Fatalf("precondition: DSN must be RLS-enforced with no org context, saw %d org_members", visible)
	}
	for i := 0; i < 2; i++ { // restart idempotency
		if err := Admin(ctx, pool, nil, AdminConfig{Email: email, Password: "unused-existing-user"}); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
}
