package agents

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/voucherhash"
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

func TestRedeemVoucherOtherOrgSlugNotFound(t *testing.T) {
	pool := isolationDB(t)
	ctx := context.Background()
	orgA, orgB := uuid.New(), uuid.New()
	siteA, siteB := uuid.New(), uuid.New()
	routerA, routerB := uuid.New(), uuid.New()
	slugA, slugB := routerA.String(), routerB.String()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Isolation A'),($2,'Isolation B')`, orgA, orgB)
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site'),($3,$4,'Site')`, siteA, orgA, siteB, orgB)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Router',$4,$5)`, routerA, orgA, siteA, slugA, "syn-"+strings.ReplaceAll(routerA.String()[:12], "-", ""))
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Router',$4,$5)`, routerB, orgB, siteB, slugB, "syn-"+strings.ReplaceAll(routerB.String()[:12], "-", ""))

	hasher, err := voucherhash.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	const code = "ABCDEF2345"
	hash, err := hasher.CodeHash(orgA, code)
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO vouchers(org_id,code_hash,code_hash_keyed,package_snapshot,price_kobo) VALUES($1,$2,true,'{"duration_sec":3600,"name":"One hour","rate_limit":"1M/1M"}',10000)`, orgA, hash)

	s := NewService(pool, nil).WithCodeHasher(hasher)
	if _, err = s.RedeemVoucher(ctx, code, slugB, "AA:BB:CC:DD:EE:FF"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("redeem org A code on org B slug: %v", err)
	}
	var status string
	if err = pool.QueryRow(ctx, `SELECT status FROM vouchers WHERE org_id=$1 AND code_hash=$2`, orgA, hash).Scan(&status); err != nil || status != "unused" {
		t.Fatalf("voucher status %q after cross-org redeem: %v", status, err)
	}
	if _, err = s.RedeemVoucher(ctx, code, slugA, "AA:BB:CC:DD:EE:FF"); err != nil {
		t.Fatal(err)
	}
}
