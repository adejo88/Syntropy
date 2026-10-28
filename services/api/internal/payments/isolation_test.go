package payments

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/credentials"
	"github.com/salanium/syntropy/services/api/internal/customeraccess"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/packages"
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

func TestCrossTenantPackageAndIntent(t *testing.T) {
	pool := isolationDB(t)
	ctx := context.Background()
	orgA, orgB := uuid.New(), uuid.New()
	siteA, siteB := uuid.New(), uuid.New()
	routerA, routerB := uuid.New(), uuid.New()
	pkgA, pkgB := uuid.New(), uuid.New()
	accountA := uuid.New()
	intentA := uuid.New()
	slugA := routerA.String()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Isolation A'),($2,'Isolation B')`, orgA, orgB)
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site'),($3,$4,'Site')`, siteA, orgA, siteB, orgB)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Router',$4,$5)`, routerA, orgA, siteA, slugA, "syn-"+strings.ReplaceAll(routerA.String()[:12], "-", ""))
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Router',$4,$5)`, routerB, orgB, siteB, routerB.String(), "syn-"+strings.ReplaceAll(routerB.String()[:12], "-", ""))
	exec(`INSERT INTO packages(id,org_id,name,price_kobo,duration_sec,rate_limit) VALUES($1,$2,'Hour A',10000,3600,'1M/1M')`, pkgA, orgA)
	exec(`INSERT INTO packages(id,org_id,name,price_kobo,duration_sec,rate_limit) VALUES($1,$2,'Hour B',10000,3600,'1M/1M')`, pkgB, orgB)
	exec(`INSERT INTO customer_accounts(id,org_id,phone,password_hash) VALUES($1,$2,'08012345678','unusable')`, accountA, orgA)
	exec(`INSERT INTO payment_intents(id,org_id,router_id,package_id,amount_kobo,package_snapshot,paystack_reference,status,payment_intent_expires_at,customer_account_id,phone) VALUES($1,$2,$3,$4,10000,'{}',$5,'awaiting_customer_payment',now()+interval '1 hour',$6,'08012345678')`, intentA, orgA, routerA, pkgA, intentA.String(), accountA)

	pkgs := packages.NewService(pool)
	if _, err := pkgs.Get(ctx, orgA, pkgA); err != nil {
		t.Fatal(err)
	}
	if _, err := pkgs.Get(ctx, orgB, pkgA); !errors.Is(err, packages.ErrNotFound) {
		t.Fatalf("org B read org A package: %v", err)
	}

	fl := fleet.NewService(pool, nil, nil, "", "", "", "", "")
	if _, _, err := fl.ResolveRouterBySlug(ctx, slugA); err != nil {
		t.Fatal(err)
	}
	pay := NewService(pool, fl, pkgs, credentials.NewService(pool, nil, "https://portal.test"), nil, "https://portal.test")
	ownerCtx := customeraccess.WithPrincipal(ctx, customeraccess.Principal{OrgID: orgA, AccountID: accountA})
	if _, err := pay.GetIntent(ownerCtx, intentA, ""); err != nil {
		t.Fatal(err)
	}
	otherCtx := customeraccess.WithPrincipal(ctx, customeraccess.Principal{OrgID: orgB, AccountID: uuid.New()})
	if _, err := pay.GetIntent(otherCtx, intentA, ""); !errors.Is(err, customeraccess.ErrDenied) {
		t.Fatalf("org B read org A intent: %v", err)
	}
	recent, err := pay.ListRecentPayments(ctx, orgB, 20)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range recent {
		if row.ID == intentA {
			t.Fatal("org B list included org A intent")
		}
	}

	_, err = pay.CreateIntent(ctx, CreateIntentRequest{PackageID: pkgB, RouterSlug: slugA, Phone: "08012345678"})
	if !errors.Is(err, packages.ErrNotFound) {
		t.Fatalf("CreateIntent for org A slug and org B package: %v", err)
	}

	// The service rejects a cross-org package, but a raw insert of B's package_id
	// onto A's payment intent still satisfies the single-column foreign key
	// (payment_intents.package_id REFERENCES packages(id)). Not fixed in this PR.
	hole := uuid.New()
	if _, err = pool.Exec(ctx, `
		INSERT INTO payment_intents(
			id, org_id, router_id, package_id, amount_kobo, package_snapshot,
			paystack_reference, status, payment_intent_expires_at
		) VALUES ($1,$2,$3,$4,10000,'{}',$5,'awaiting_customer_payment', now()+interval '1 hour')
	`, hole, orgA, routerA, pkgB, "hole-"+hole.String()); err != nil {
		t.Fatalf("cross-org package_id was rejected; the single-column FK still allows it: %v", err)
	}
	var storedOrg, storedPkg uuid.UUID
	if err = pool.QueryRow(ctx, `SELECT org_id, package_id FROM payment_intents WHERE id=$1`, hole).Scan(&storedOrg, &storedPkg); err != nil {
		t.Fatal(err)
	}
	if storedOrg != orgA || storedPkg != pkgB {
		t.Fatalf("cross-org intent stored org=%s package=%s", storedOrg, storedPkg)
	}
}
