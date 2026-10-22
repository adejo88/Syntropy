package payments

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/gateway"
	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/migrations"
)

// Database tests run only when SYNTROPY_TEST_DATABASE_URL points at a
// disposable Postgres database. Migrations are applied on start.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("SYNTROPY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("SYNTROPY_TEST_DATABASE_URL not set; skipping Postgres test")
	}
	if err := db.RunMigrations(url, migrations.FS, "."); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type fixture struct {
	org, router, pkg, intent uuid.UUID
	ref                      string
}

func seedIntent(t *testing.T, pool *pgxpool.Pool, status string) fixture {
	t.Helper()
	ctx := context.Background()
	f := fixture{ref: "test-" + uuid.NewString()}
	var site uuid.UUID
	mustQ := func(q string, args ...any) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := pool.QueryRow(ctx, q, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
		return id
	}
	f.org = mustQ(`INSERT INTO organizations (name) VALUES ('test org') RETURNING id`)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, f.org) })
	site = mustQ(`INSERT INTO sites (org_id, name) VALUES ($1, 'site') RETURNING id`, f.org)
	suffix := uuid.NewString()[:8]
	f.router = mustQ(`INSERT INTO routers (org_id, site_id, name, portal_slug, nas_identifier)
		VALUES ($1, $2, 'r1', $3, $3) RETURNING id`, f.org, site, "slug-"+suffix)
	f.pkg = mustQ(`INSERT INTO packages (org_id, name, price_kobo, duration_sec, rate_limit)
		VALUES ($1, '1h', 150000, 3600, '2M/2M') RETURNING id`, f.org)
	snap, _ := json.Marshal(map[string]any{"duration_sec": 3600, "service_type": "hotspot"})
	f.intent = mustQ(`INSERT INTO payment_intents (org_id, router_id, package_id, amount_kobo, package_snapshot,
		paystack_reference, status, payment_intent_expires_at)
		VALUES ($1, $2, $3, 150000, $4, $5, $6, NOW() + interval '1 hour') RETURNING id`,
		f.org, f.router, f.pkg, snap, f.ref, status)
	return f
}

func TestMarkPaidDuringGraceRevokesGraceEntitlement(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	f := seedIntent(t, pool, "grace_active")

	var graceID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO entitlements (org_id, router_id, source, source_id, package_snapshot, starts_at, expires_at, status, payment_intent_id)
		VALUES ($1, $2, 'grace', $3, '{}', NOW(), NOW() + interval '5 minutes', 'grace', $3) RETURNING id
	`, f.org, f.router, f.intent).Scan(&graceID); err != nil {
		t.Fatalf("seed grace entitlement: %v", err)
	}

	svc := NewService(pool, nil, nil, nil, nil, "")
	err := svc.MarkPaid(ctx, f.org, MarkPaidInput{
		Provider: gateway.Paystack, Reference: f.ref, NumericTxID: time.Now().UnixNano(),
		AmountKobo: 150000, Channel: "card", Raw: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("MarkPaid: %v", err)
	}

	var st string
	if err := pool.QueryRow(ctx, `SELECT status FROM entitlements WHERE id = $1`, graceID).Scan(&st); err != nil {
		t.Fatal(err)
	}
	if st != "revoked" {
		t.Errorf("grace entitlement status = %q, want revoked", st)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbox WHERE aggregate_id = $1 AND event_type = 'coa_disconnect'`, graceID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("coa_disconnect outbox rows = %d, want 1", n)
	}
	var paidEnts int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM entitlements WHERE payment_intent_id = $1 AND source = 'payment'`, f.intent).Scan(&paidEnts); err != nil {
		t.Fatal(err)
	}
	if paidEnts != 1 {
		t.Errorf("paid entitlements = %d, want 1", paidEnts)
	}
}

func TestInsertPaymentRowFallbackAfterFirstInsertFails(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	f := seedIntent(t, pool, "fulfilled")

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	svc := NewService(pool, nil, nil, nil, nil, "")
	// "bogus" violates payments_provider_check, so the first insert fails and
	// the legacy fallback (no provider columns) must still succeed.
	txID := time.Now().UnixNano()
	if err := svc.insertPaymentRow(ctx, tx, f.org, f.intent, f.ref, txID, 150000, "card", json.RawMessage(`{}`), "bogus", "ptx-1"); err != nil {
		t.Fatalf("insertPaymentRow fallback: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM payments WHERE intent_id = $1`, f.intent).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("payments rows = %d, want 1", n)
	}
}
