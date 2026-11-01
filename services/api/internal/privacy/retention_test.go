package privacy

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func retentionDB(t *testing.T) *pgxpool.Pool {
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

// An open session (no stop time) stays, even when it started long ago.
// A stopped row older than 90 days is removed. A recent stop stays.
// radcheck is not deleted.
func TestDeleteStoppedRadacctLeavesOpenRow(t *testing.T) {
	pool := retentionDB(t)
	ctx := context.Background()
	openID := "ret-open-" + uuid.NewString()
	oldID := "ret-old-" + uuid.NewString()
	freshID := "ret-fresh-" + uuid.NewString()
	user := "ret-check-" + uuid.NewString()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO radacct(acctuniqueid, username, nasipaddress, acctstarttime, acctstoptime)
		VALUES ($1, $2, '0.0.0.0', now() - interval '120 days', NULL)`, openID, user)
	exec(`INSERT INTO radacct(acctuniqueid, username, nasipaddress, acctstarttime, acctstoptime)
		VALUES ($1, $2, '0.0.0.0', now() - interval '120 days', now() - interval '120 days')`, oldID, user)
	exec(`INSERT INTO radacct(acctuniqueid, username, nasipaddress, acctstarttime, acctstoptime)
		VALUES ($1, $2, '0.0.0.0', now() - interval '1 day', now() - interval '1 day')`, freshID, user)
	exec(`INSERT INTO radcheck(username, attribute, op, value) VALUES ($1, 'Cleartext-Password', ':=', 'secret')`, user)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM radacct WHERE acctuniqueid IN ($1, $2, $3)`, openID, oldID, freshID)
		_, _ = pool.Exec(ctx, `DELETE FROM radcheck WHERE username = $1`, user)
	})

	if _, err := DeleteStoppedRadacct(ctx, pool); err != nil {
		t.Fatal(err)
	}

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM radacct WHERE acctuniqueid = $1 AND acctstoptime IS NULL`, openID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("open radacct rows = %d, want 1", n)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM radacct WHERE acctuniqueid = $1`, oldID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("stopped row older than 90 days still present (%d)", n)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM radacct WHERE acctuniqueid = $1`, freshID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("recent stopped row = %d, want 1", n)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM radcheck WHERE username = $1`, user).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("radcheck rows = %d, want 1", n)
	}
}
