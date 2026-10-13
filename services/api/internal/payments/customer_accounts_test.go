package payments

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/agents"
	"github.com/salanium/syntropy/services/api/internal/credentials"
	"github.com/salanium/syntropy/services/api/internal/customeraccess"
	"github.com/salanium/syntropy/services/api/internal/voucherhash"
)

func accountsDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("CUSTOMER_ACCOUNTS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated CUSTOMER_ACCOUNTS_TEST_DATABASE_URL")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("requires disposable _test database")
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}
func TestOwnedPaymentFulfillmentAndGuestRecovery(t *testing.T) {
	pool := accountsDB(t)
	ctx := context.Background()
	org, site, router, pkg, owner, merchant, intent := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ref := intent.String()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Owned payment integration')`, org)
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Test site')`, site, org)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Test router',$4,$4)`, router, org, site, router.String())
	exec(`INSERT INTO packages(id,org_id,name,price_kobo,duration_sec,rate_limit) VALUES($1,$2,'One hour',10000,3600,'1M/1M')`, pkg, org)
	exec(`INSERT INTO customer_accounts(id,org_id,phone,password_hash) VALUES($1,$2,'08012345678','unusable')`, owner, org)
	exec(`INSERT INTO payment_intents(id,org_id,router_id,package_id,amount_kobo,package_snapshot,paystack_reference,provider_reference,status,payment_intent_expires_at,customer_account_id,phone,provider_account_id,provider_environment) VALUES($1,$2,$3,$4,10000,'{"duration_sec":3600,"name":"One hour","rate_limit":"1M/1M"}',$5,$5,'grace_active',now()+interval '1 hour',$6,'08012345678',$7,'test')`, intent, org, router, pkg, ref, owner, merchant)
	grace := uuid.New()
	exec(`INSERT INTO entitlements(id,org_id,router_id,source,source_id,payment_intent_id,package_snapshot,starts_at,expires_at,status) VALUES($1,$2,$3,'grace',$4,$4,'{}',now(),now()+interval '10 minutes','grace')`, grace, org, router, intent)
	s := NewService(pool, nil, nil, credentials.NewService(pool, nil, "https://portal.test"), nil, "https://portal.test")
	in := MarkPaidInput{Provider: "paystack", ProviderAccountID: merchant, Reference: ref, ProviderTxID: "receipt-" + ref, AmountKobo: 10000, Currency: "NGN", Environment: "test", PaidAt: time.Now(), Raw: []byte(`{}`)}
	// Duplicate worker deliveries must produce one receipt, grant and provision job.
	var wg sync.WaitGroup
	results := make(chan error, 3)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- s.MarkPaid(ctx, org, in) }()
	}
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	var count int
	var ent uuid.UUID
	var actual uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id,customer_account_id FROM entitlements WHERE payment_intent_id=$1 AND source='payment'`, intent).Scan(&ent, &actual); err != nil || actual != owner {
		t.Fatal("missing transactionally inherited owner", actual, err)
	}
	for _, query := range []string{`SELECT count(*) FROM payments WHERE intent_id=$1`, `SELECT count(*) FROM entitlements WHERE payment_intent_id=$1 AND source='payment'`, `SELECT count(*) FROM outbox WHERE payload->>'payment_intent_id'=$1::text AND event_type='provision'`} {
		if err := pool.QueryRow(ctx, query, intent).Scan(&count); err != nil || count != 1 {
			t.Fatal("duplicate fulfillment", count, err)
		}
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbox WHERE aggregate_id=$1 AND event_type='send_sms'`, intent).Scan(&count); err != nil || count != 0 {
		t.Fatal("owned checkout sent SMS", count, err)
	}
	if _, err := s.GetIntent(ctx, intent, ""); !errors.Is(err, customeraccess.ErrDenied) {
		t.Fatal("public order exposed", err)
	}
	ownerCtx := customeraccess.WithPrincipal(ctx, customeraccess.Principal{OrgID: org, AccountID: owner})
	if _, err := s.GetIntent(ownerCtx, intent, ""); err != nil {
		t.Fatal("owner read failed", err)
	}
	if _, err := s.RecoverByIntentPhone(ctx, intent, "08012345678"); !errors.Is(err, ErrRecoverDenied) {
		t.Fatal("phone bypass", err)
	}
	if _, err := s.AdminVerify(ctx, org, ref); err != nil {
		t.Fatal("background verification requires browser session", err)
	}
	if _, err := s.AdminVerify(ctx, uuid.New(), ref); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross org admin verify", err)
	}
	var graceStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM entitlements WHERE id=$1`, grace).Scan(&graceStatus); err != nil || graceStatus != "revoked" {
		t.Fatal("grace not revoked", graceStatus, err)
	}
}
func TestVoucherRedeemerOwnsGrant(t *testing.T) {
	pool := accountsDB(t)
	ctx := context.Background()
	org, site, router, owner := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Voucher account integration')`, org)
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Test site')`, site, org)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Router',$4,$4)`, router, org, site, router.String())
	exec(`INSERT INTO customer_accounts(id,org_id,phone,password_hash) VALUES($1,$2,'08012345678','unusable')`, owner, org)
	exec(`INSERT INTO customer_account_settings(org_id,registration_enabled,purchases_enabled) VALUES($1,true,true)`, org)
	hasher, err := voucherhash.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	code := "ABCDEF2345"
	hash, err := hasher.CodeHash(org, code)
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO vouchers(org_id,code_hash,code_hash_keyed,package_snapshot,price_kobo) VALUES($1,$2,true,'{"duration_sec":3600,"name":"One hour","rate_limit":"1M/1M"}',10000)`, org, hash)
	s := agents.NewService(pool, nil).WithCodeHasher(hasher)
	ownerCtx := customeraccess.WithPrincipal(ctx, customeraccess.Principal{OrgID: org, AccountID: owner})
	result, err := s.RedeemVoucher(ownerCtx, code, router.String(), "AA:BB:CC:DD:EE:FF")
	if err != nil {
		t.Fatal(err)
	}
	var actual uuid.UUID
	if err = pool.QueryRow(ctx, `SELECT customer_account_id FROM entitlements WHERE id=$1`, result.EntitlementID).Scan(&actual); err != nil || actual != owner {
		t.Fatal("voucher owner missing", actual, err)
	}
	if _, err = s.RedeemVoucher(ctx, code, router.String(), "AA:BB:CC:DD:EE:FF"); !errors.Is(err, customeraccess.ErrDenied) {
		t.Fatal("spent voucher bypassed account", err)
	}
}
