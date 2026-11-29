package accounting_test

import (
	"context"
	"errors"
	. "github.com/salanium/syntropy/services/api/internal/accounting"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run only against an explicitly supplied disposable, migrated database.
func financeDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("FINANCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("FINANCE_TEST_DATABASE_URL is not set")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("finance integration tests require a database ending in _test")
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type fixture struct{ org, actor, router, pkg, account uuid.UUID }

func seed(t *testing.T, p *pgxpool.Pool) fixture {
	t.Helper()
	f := fixture{uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	site := uuid.New()
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := p.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Finance integration')`, f.org)
	// Legacy-migration tests seed before 000085 drops users.password_hash.
	var legacyPassword bool
	if err := p.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'users' AND column_name = 'password_hash')`).Scan(&legacyPassword); err != nil {
		t.Fatal(err)
	}
	if legacyPassword {
		exec(`INSERT INTO users(id,email,password_hash) VALUES($1,$2,'test-only')`, f.actor, f.actor.String()+"@finance.invalid")
	} else {
		exec(`INSERT INTO users(id,email) VALUES($1,$2)`, f.actor, f.actor.String()+"@finance.invalid")
	}
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Test site')`, site, f.org)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Test router',$4,$4)`, f.router, f.org, site, "finance-"+f.router.String())
	exec(`INSERT INTO packages(id,org_id,name,price_kobo,duration_sec,rate_limit) VALUES($1,$2,'Test plan',10000,100,'1M/1M')`, f.pkg, f.org)
	return f
}
func receipt(t *testing.T, p *pgxpool.Pool, f fixture, amount int64, env string) (uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	intent, id := uuid.New(), uuid.New()
	ref := "finance-" + intent.String()
	_, err := p.Exec(ctx, `INSERT INTO payment_intents(id,org_id,router_id,package_id,amount_kobo,package_snapshot,paystack_reference,provider_reference,status,payment_intent_expires_at,provider_account_id,provider_environment) VALUES($1,$2,$3,$4,10000,'{}',$5,$5,'fulfilled',now()+interval '1 day',$6,$7)`, intent, f.org, f.router, f.pkg, ref, f.account, env)
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.Exec(ctx, `INSERT INTO payments(id,org_id,intent_id,paystack_reference,paystack_transaction_id,provider_transaction_id,amount_kobo,paid_at,provider_account_id,environment) VALUES($1,$2,$3,$4,0,$4,$5,now(),$6,$7)`, id, f.org, intent, ref, amount, f.account, env)
	if err != nil {
		t.Fatal(err)
	}
	return intent, id
}
func currentPeriod(t *testing.T) Period {
	t.Helper()
	d := time.Now().UTC().Add(time.Hour).Format("2006-01-02")
	p, err := DateRange(d, d, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func TestFinancialLifecycle(t *testing.T) {
	pool := financeDB(t)
	ctx := context.Background()
	f := seed(t, pool)
	svc := NewService(pool)
	intent, payment := receipt(t, pool, f, 12000, "live")
	r, err := svc.Report(ctx, f.org, currentPeriod(t))
	if err != nil {
		t.Fatal(err)
	}
	if !r.Balanced || r.Collections != 12000 || r.Deferred != 10000 || r.Unallocated != 2000 || r.Revenue != 0 {
		t.Fatalf("receipt is not deferred: %+v", r)
	}
	// Future start allows exact recognition boundaries independent of test runtime.
	ent := uuid.New()
	start := time.Now().UTC().Add(time.Minute).Truncate(time.Second)
	end := start.Add(100 * time.Second)
	_, err = pool.Exec(ctx, `INSERT INTO entitlements(id,org_id,source,payment_intent_id,package_snapshot,starts_at,expires_at,status) VALUES($1,$2,'payment',$3,'{}',$4,$5,'active')`, ent, f.org, intent, start, end)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `SELECT finance_recognize_contract($1,$2)`, ent, start.Add(50*time.Second)); err != nil {
		t.Fatal(err)
	}
	r, err = svc.Report(ctx, f.org, currentPeriod(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.Earned != 5000 || r.Deferred != 5000 {
		t.Fatalf("halfway recognition: %+v", r)
	}
	// First refund returns the overpayment, then 4,000 of undelivered service.
	refund := func(amount int64, at time.Time) {
		t.Helper()
		_, err := pool.Exec(ctx, `INSERT INTO finance_refunds(org_id,payment_id,provider_refund_id,kind,amount_kobo,occurred_at,evidence) VALUES($1,$2,$3,'refund',$4,$5,'{}')`, f.org, payment, uuid.NewString(), amount, at)
		if err != nil {
			t.Fatal(err)
		}
	}
	refund(6000, start.Add(50*time.Second))
	if _, err = pool.Exec(ctx, `SELECT finance_recognize_contract($1,$2)`, ent, end); err != nil {
		t.Fatal(err)
	}
	r, err = svc.Report(ctx, f.org, currentPeriod(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.Earned != 6000 || r.Deferred != 0 || r.Unallocated != 0 || r.Refunds != 6000 {
		t.Fatalf("partial refund recognition: %+v", r)
	}
	refund(6000, end)
	r, err = svc.Report(ctx, f.org, currentPeriod(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.Revenue != 0 || r.Returns != 6000 || r.Clearing != 0 || !r.Balanced {
		t.Fatalf("full reversal: %+v", r)
	}
	var status string
	if err = pool.QueryRow(ctx, `SELECT status FROM entitlements WHERE id=$1`, ent).Scan(&status); err != nil || status != "revoked" {
		t.Fatalf("refund access: %s %v", status, err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO finance_refunds(org_id,payment_id,provider_refund_id,kind,amount_kobo,occurred_at,evidence) VALUES($1,$2,'too-much','refund',1,now(),'{}')`, f.org, payment); err == nil {
		t.Fatal("over-refund accepted")
	}
	// Reads and repeat recognition never manufacture revenue.
	if _, err = pool.Exec(ctx, `SELECT finance_recognize_contract($1,$2)`, ent, end); err != nil {
		t.Fatal(err)
	}
	page, err := svc.Journals(ctx, f.org, currentPeriod(t), "", "", "", 2)
	if err != nil || len(page.Items) != 2 || page.NextCursor == "" {
		t.Fatalf("journal paging: %+v %v", page, err)
	}
	next, err := svc.Journals(ctx, f.org, currentPeriod(t), "", "", page.NextCursor, 2)
	if err != nil || next.Items[0].ID == page.Items[0].ID {
		t.Fatalf("next page: %v", err)
	}
	if _, err = svc.Exceptions(ctx, f.org); err != nil {
		t.Fatal(err)
	}
}
func TestSettlementAndIsolation(t *testing.T) {
	pool := financeDB(t)
	ctx := context.Background()
	f := seed(t, pool)
	svc := NewService(pool)
	_, p := receipt(t, pool, f, 10000, "live")
	receipt(t, pool, f, 10000, "test")
	date := currentPeriod(t).To
	in := SettlementInput{Provider: "paystack", AccountID: f.account, Reference: uuid.NewString(), PaymentIDs: []uuid.UUID{p}, Gross: 10000, Fee: 100, Net: 9900, Date: date, Evidence: "provider-statement-1"}
	id, err := svc.RecordSettlement(ctx, f.org, f.actor, in)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := svc.RecordSettlement(ctx, f.org, f.actor, in)
	if err != nil || replay != id {
		t.Fatalf("settlement replay: %v", err)
	}
	in.Fee = 200
	in.Net = 9800
	if _, err = svc.RecordSettlement(ctx, f.org, f.actor, in); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed settlement: %v", err)
	}
	bank := BankMatchInput{SettlementID: id, Reference: "bank-" + id.String(), Evidence: "bank-statement-1", Amount: 9900, Date: date}
	if _, err = svc.MatchBank(ctx, uuid.New(), f.actor, bank); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-org match: %v", err)
	}
	if _, err = svc.MatchBank(ctx, f.org, f.actor, bank); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.MatchBank(ctx, f.org, f.actor, bank); err != nil {
		t.Fatal(err)
	}
	r, err := svc.Report(ctx, f.org, currentPeriod(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.Collections != 10000 || r.Bank != 9900 || r.Clearing != 0 || r.InTransit != 0 || r.Fees != 100 || !r.Balanced {
		t.Fatalf("settlement balances/test exclusion: %+v", r)
	}
	if items, err := svc.Settlements(ctx, f.org, currentPeriod(t)); err != nil || len(items) != 1 || !items[0].Matched {
		t.Fatalf("settlement list: %v", err)
	}
	if items, err := svc.Receipts(ctx, f.org, currentPeriod(t)); err != nil || len(items) != 1 || !items[0].Settled {
		t.Fatalf("receipt list: %v", err)
	}
	other, err := svc.Report(ctx, uuid.New(), currentPeriod(t))
	if err != nil || other.Collections != 0 {
		t.Fatalf("tenant isolation: %v", err)
	}
}
func TestJournalImmutabilityAndClose(t *testing.T) {
	pool := financeDB(t)
	ctx := context.Background()
	f := seed(t, pool)
	svc := NewService(pool)
	_, payment := receipt(t, pool, f, 5000, "live")
	r, err := svc.Report(ctx, f.org, currentPeriod(t))
	if err != nil || r.Unallocated != 5000 || r.Deferred != 0 {
		t.Fatalf("underpayment: %+v %v", r, err)
	}
	if _, err = pool.Exec(ctx, `UPDATE payments SET amount_kobo=5001 WHERE id=$1`, payment); err == nil {
		t.Fatal("receipt editable")
	}
	if _, err = pool.Exec(ctx, `DELETE FROM finance_journals WHERE org_id=$1`, f.org); err == nil {
		t.Fatal("journal deletable")
	}
	var id uuid.UUID
	at := time.Now().UTC().Truncate(time.Microsecond)
	q := `SELECT finance_post($1,'retry','test.post','live',$2,'Test',$3,'{}',finance_pair('cash','opening_equity',$4,NULL))`
	if err = pool.QueryRow(ctx, q, f.org, at, f.actor, 100).Scan(&id); err != nil {
		t.Fatal(err)
	}
	var again uuid.UUID
	if err = pool.QueryRow(ctx, q, f.org, at, f.actor, 100).Scan(&again); err != nil || again != id {
		t.Fatalf("journal replay: %v", err)
	}
	if err = pool.QueryRow(ctx, q, f.org, at, f.actor, 101).Scan(&again); err == nil {
		t.Fatal("changed journal replay accepted")
	}
	if _, err = pool.Exec(ctx, `SELECT finance_post($1,'bad','test.post','live',now(),'Test',NULL,'{}','[{"account":"cash","debit_kobo":1},{"account":"opening_equity","credit_kobo":2}]')`, f.org); err == nil {
		t.Fatal("unbalanced accepted")
	}
	yesterday := at.Add(-24 * time.Hour).In(time.FixedZone("Lagos", 3600)).Format("2006-01-02")
	if err = svc.ClosePeriod(ctx, f.org, f.actor, yesterday, "Reviewed and reconciled"); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `SELECT finance_post($1,'late','test.post','live',now()-interval '2 days','Late',NULL,'{}',finance_pair('cash','opening_equity',100,NULL))`, f.org); err == nil {
		t.Fatal("closed period accepted")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SET LOCAL ROLE syntropy_app`); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `TRUNCATE finance_lines`); err == nil {
		t.Fatal("app can truncate financial evidence")
	}
}
