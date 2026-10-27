package accounting_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/salanium/syntropy/services/api/internal/accounting"
)

// issueVoucher inserts one voucher row through a batch, mirroring the columns
// issueBatch writes. reseller is nil for org-issued stock.
func issueVoucher(t *testing.T, p *pgxpool.Pool, f fixture, reseller *uuid.UUID, maxR *int, price int64) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	batch := uuid.New()
	if _, err := p.Exec(ctx, `INSERT INTO voucher_batches(id,org_id,agent_id,package_id,quantity,unit_price_kobo,total_debit_kobo,package_snapshot)
 VALUES($1,$2,$3,$4,1,$5,$5,'{}')`, batch, f.org, reseller, f.pkg, price); err != nil {
		t.Fatal(err)
	}
	v := uuid.New()
	maxRedemptions := 1
	if maxR != nil {
		maxRedemptions = *maxR
	}
	if _, err := p.Exec(ctx, `INSERT INTO vouchers(id,org_id,code_hash,code_hint,package_snapshot,price_kobo,reseller_id,batch_id,max_redemptions)
 VALUES($1,$2,$3,$4,'{}',$5,$6,$7,$8)`, v, f.org, []byte("vh:"+uuid.NewString()), "TEST", price, reseller, batch, maxRedemptions); err != nil {
		t.Fatal(err)
	}
	return v
}

// activateVoucherEntitlement inserts an active voucher-sourced entitlement,
// which is the exact trigger input production provisioning produces.
func activateVoucherEntitlement(t *testing.T, p *pgxpool.Pool, f fixture, voucher uuid.UUID, start, end time.Time) uuid.UUID {
	t.Helper()
	ent := uuid.New()
	if _, err := p.Exec(context.Background(),
		`INSERT INTO entitlements(id,org_id,source,source_id,package_snapshot,starts_at,expires_at,status)
 VALUES($1,$2,'voucher',$3,'{}',$4,$5,'active')`, ent, f.org, voucher, start, end); err != nil {
		t.Fatal(err)
	}
	return ent
}

func cashSaleJournals(t *testing.T, p *pgxpool.Pool, org uuid.UUID) int {
	t.Helper()
	var n int
	if err := p.QueryRow(context.Background(),
		`SELECT count(*) FROM finance_journals WHERE org_id=$1 AND event_type='voucher.cash_sale'`, org).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOrgVoucherCashSaleRecognition(t *testing.T) {
	pool := financeDB(t)
	ctx := context.Background()
	f := seed(t, pool)
	svc := NewService(pool)
	voucher := issueVoucher(t, pool, f, nil, nil, 10000)

	// Future start allows exact recognition boundaries independent of runtime.
	start := time.Now().UTC().Add(time.Minute).Truncate(time.Second)
	end := start.Add(100 * time.Second)
	ent := activateVoucherEntitlement(t, pool, f, voucher, start, end)

	var amount int64
	var serviceFrom time.Time
	if err := pool.QueryRow(ctx, `SELECT amount_kobo,service_from FROM finance_contracts WHERE entitlement_id=$1`, ent).Scan(&amount, &serviceFrom); err != nil {
		t.Fatalf("org voucher must get a recognition contract: %v", err)
	}
	if amount != 10000 || !serviceFrom.Equal(start) {
		t.Fatalf("contract amount/window: %d %v", amount, serviceFrom)
	}
	if n := cashSaleJournals(t, pool, f.org); n != 1 {
		t.Fatalf("exactly one cash sale journal expected, got %d", n)
	}
	r, err := svc.Report(ctx, f.org, currentPeriod(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.VoucherCash != 10000 || r.VoucherSales != 10000 || r.Deferred != 10000 || r.Earned != 0 {
		t.Fatalf("sale must land as cash + deferred, unearned: %+v", r)
	}
	if _, err = pool.Exec(ctx, `SELECT finance_recognize_contract($1,$2)`, ent, start.Add(50*time.Second)); err != nil {
		t.Fatal(err)
	}
	r, err = svc.Report(ctx, f.org, currentPeriod(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.Earned != 5000 || r.Deferred != 5000 || r.VoucherCash != 10000 {
		t.Fatalf("halfway recognition: %+v", r)
	}

	// Re-activation cycles must not post the sale twice.
	if _, err = pool.Exec(ctx, `UPDATE entitlements SET status='pending_fulfillment' WHERE id=$1`, ent); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE entitlements SET status='active' WHERE id=$1`, ent); err != nil {
		t.Fatal(err)
	}
	if n := cashSaleJournals(t, pool, f.org); n != 1 {
		t.Fatalf("re-activation duplicated the sale: %d", n)
	}
}

func TestFundedVouchersHaveNoCashSaleEntry(t *testing.T) {
	pool := financeDB(t)
	ctx := context.Background()
	f := seed(t, pool)
	agent := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO agents(id,org_id,name,phone,pin_hash) VALUES($1,$2,'Test agent',$3,'test-only')`, agent, f.org, agent.String()); err != nil {
		t.Fatal(err)
	}
	window := time.Now().UTC().Add(time.Minute).Truncate(time.Second)

	agentVoucher := issueVoucher(t, pool, f, &agent, nil, 10000)
	agentEnt := activateVoucherEntitlement(t, pool, f, agentVoucher, window, window.Add(time.Hour))

	// Gateway purchase: a captured payment bound to the voucher's intent.
	gwVoucher := issueVoucher(t, pool, f, nil, nil, 10000)
	intent, _ := receipt(t, pool, f, 10000, "live")
	if _, err := pool.Exec(ctx, `UPDATE payment_intents SET voucher_id=$2 WHERE id=$1`, intent, gwVoucher); err != nil {
		t.Fatal(err)
	}
	gwEnt := activateVoucherEntitlement(t, pool, f, gwVoucher, window, window.Add(time.Hour))

	for _, ent := range []uuid.UUID{agentEnt, gwEnt} {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM finance_contracts WHERE entitlement_id=$1)`, ent).Scan(&exists); err != nil || !exists {
			t.Fatalf("funded voucher contract %v %v", exists, err)
		}
	}
	if n := cashSaleJournals(t, pool, f.org); n != 0 {
		t.Fatalf("funded vouchers must not post cash sales, got %d", n)
	}
}

func TestMultiUseAndFreeVouchersStayNonFinancial(t *testing.T) {
	pool := financeDB(t)
	ctx := context.Background()
	f := seed(t, pool)
	multi := 3
	window := time.Now().UTC().Add(time.Minute).Truncate(time.Second)

	for _, v := range []uuid.UUID{
		issueVoucher(t, pool, f, nil, &multi, 10000),
		issueVoucher(t, pool, f, nil, nil, 0),
	} {
		ent := activateVoucherEntitlement(t, pool, f, v, window, window.Add(time.Hour))
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM finance_contracts WHERE entitlement_id=$1)`, ent).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if exists {
			t.Fatal("multi-use or zero-price voucher must stay non-financial")
		}
	}
	if n := cashSaleJournals(t, pool, f.org); n != 0 {
		t.Fatalf("non-financial vouchers posted cash sales: %d", n)
	}
}
