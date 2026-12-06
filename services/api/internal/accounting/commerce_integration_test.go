package accounting_test

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	. "github.com/salanium/syntropy/services/api/internal/accounting"
	"github.com/salanium/syntropy/services/api/internal/agents"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/gateway"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/payments"
	"github.com/salanium/syntropy/services/api/internal/reports"
	"github.com/salanium/syntropy/services/api/internal/voucherhash"
	"sync"
	"testing"
	"time"
)

func TestWalletFundingConcurrentReplay(t *testing.T) {
	p := financeDB(t)
	ctx := context.Background()
	f := seed(t, p)
	agent := uuid.New()
	if _, err := p.Exec(ctx, `INSERT INTO agents(id,org_id,name,phone,pin_hash) VALUES($1,$2,'Test agent',$3,'test-only')`, agent, f.org, agent.String()); err != nil {
		t.Fatal(err)
	}
	s := agents.NewService(p, nil)
	evidence := agents.FundingEvidence{Method: "bank", Reference: "bank-001"}
	key := uuid.NewString()
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.WalletTopUp(ctx, f.org, agent, f.actor, auth.RoleOwner, 20000, key, evidence)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.WalletTopUp(ctx, f.org, agent, f.actor, auth.RoleOwner, 20001, key, evidence); !errors.Is(err, agents.ErrConflict) {
		t.Fatalf("changed replay: %v", err)
	}
	if _, err := s.WalletTopUp(ctx, f.org, agent, f.actor, auth.RoleViewer, 20000, uuid.NewString(), evidence); !errors.Is(err, agents.ErrForbidden) {
		t.Fatalf("viewer funding: %v", err)
	}
	var balance int64
	if err := p.QueryRow(ctx, `SELECT wallet_balance_kobo FROM agents WHERE id=$1`, agent).Scan(&balance); err != nil || balance != 20000 {
		t.Fatalf("concurrent balance %d %v", balance, err)
	}
	r, err := NewService(p).Report(ctx, f.org, currentPeriod(t))
	if err != nil || r.AgentCredit != 20000 || r.Bank != 20000 || r.Revenue != 0 {
		t.Fatalf("topup liability %+v %v", r, err)
	}
}
func TestExpensePaymentAndReversal(t *testing.T) {
	p := financeDB(t)
	ctx := context.Background()
	f := seed(t, p)
	svc := reports.NewService(p)
	finance := NewService(p)
	date := currentPeriod(t).To
	evidence := reports.ExpenseEvidence{Key: uuid.NewString(), Reference: "invoice-001"}
	expense, err := svc.CreateExpense(ctx, f.org, f.actor, auth.RoleOwner, "hardware", "Router purchase", 5000, date, "", evidence)
	if err != nil {
		t.Fatal(err)
	}
	again, err := svc.CreateExpense(ctx, f.org, f.actor, auth.RoleOwner, "hardware", "Router purchase", 5000, date, "", evidence)
	if err != nil || again.ID != expense.ID {
		t.Fatalf("expense replay %v", err)
	}
	if _, err = svc.CreateExpense(ctx, f.org, f.actor, auth.RoleOwner, "hardware", "Router purchase", 5001, date, "", evidence); !errors.Is(err, ErrConflict) {
		t.Fatalf("expense conflict %v", err)
	}
	in := ExpensePaymentInput{ExpenseID: expense.ID, Amount: 5000, Method: "bank", Date: date, Evidence: "bank-payment-001", Key: uuid.NewString()}
	if _, err = finance.PayExpense(ctx, f.org, f.actor, in); err != nil {
		t.Fatal(err)
	}
	if _, err = finance.PayExpense(ctx, f.org, f.actor, in); err != nil {
		t.Fatal(err)
	}
	in.Key = uuid.NewString()
	if _, err = finance.PayExpense(ctx, f.org, f.actor, in); !errors.Is(err, ErrConflict) {
		t.Fatalf("paid twice: %v", err)
	}
	r, err := finance.Report(ctx, f.org, currentPeriod(t))
	if err != nil || r.Expenses != 5000 || r.Payable != 0 || r.Bank != -5000 {
		t.Fatalf("expense report %+v %v", r, err)
	}
	if err = svc.VoidExpense(ctx, f.org, expense.ID, f.actor, auth.RoleOwner, "Supplier credit note CN001"); err != nil {
		t.Fatal(err)
	}
	r, err = finance.Report(ctx, f.org, currentPeriod(t))
	if err != nil || r.Expenses != 0 || r.Payable != -5000 || r.Bank != -5000 {
		t.Fatalf("reversal must not invent cash refund %+v %v", r, err)
	}
	items, err := svc.ListExpenses(ctx, f.org, currentPeriod(t))
	if err != nil || len(items) != 1 || items[0].VoidedAt == nil || items[0].PaidKobo != 5000 {
		t.Fatalf("expense trace: %+v %v", items, err)
	}
	pnl, err := svc.ComputePnL(ctx, f.org, date, date)
	if err != nil || pnl.RevenuePolicy != Policy {
		t.Fatalf("legacy report policy %v", err)
	}
	for _, group := range []string{"day", "site", "package", "channel"} {
		if _, err = svc.RevenueGrouped(ctx, f.org, date, date, group, true); err != nil {
			t.Fatal(err)
		}
	}
}
func TestVerifiedPaymentAndAdjustmentReplay(t *testing.T) {
	p := financeDB(t)
	ctx := context.Background()
	f := seed(t, p)
	s := payments.NewService(p, nil, nil, nil, nil, "")
	intent := uuid.New()
	ref := intent.String()
	if _, err := p.Exec(ctx, `INSERT INTO payment_intents(id,org_id,router_id,package_id,amount_kobo,package_snapshot,paystack_reference,provider_reference,status,payment_intent_expires_at,provider_account_id,provider_environment) VALUES($1,$2,$3,$4,10000,'{"duration_sec":100,"service_type":"hotspot"}',$5,$5,'awaiting_customer_payment',now()+interval '1 hour',$6,'live')`, intent, f.org, f.router, f.pkg, ref, f.account); err != nil {
		t.Fatal(err)
	}
	paid := payments.MarkPaidInput{Provider: "paystack", ProviderAccountID: f.account, Reference: ref, ProviderTxID: "native-" + ref, AmountKobo: 10000, Currency: "NGN", Environment: "live", PaidAt: time.Now(), Raw: json.RawMessage(`{}`)}
	if err := s.MarkPaid(ctx, f.org, paid); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkPaid(ctx, f.org, paid); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM entitlements WHERE payment_intent_id=$1`, intent).Scan(&n); err != nil || n != 1 {
		t.Fatalf("duplicate grant %d %v", n, err)
	}
	paid.AmountKobo++
	if err := s.MarkPaid(ctx, f.org, paid); !errors.Is(err, payments.ErrConflict) {
		t.Fatalf("changed verification: %v", err)
	}
	// A pending notification has no financial effect; processed evidence posts once.
	event := gateway.WebhookEvent{AccountID: f.account, Environment: "live", Kind: "refund", EventID: "refund-001", ProviderReference: ref, Status: "pending", Currency: "NGN", AmountKobo: 10000, Raw: []byte(`{"event":"refund.pending"}`)}
	if err := s.AcceptAdjustment(ctx, f.org, "paystack", event); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ProcessAdjustments(ctx, 30); err != nil {
		t.Fatal(err)
	}
	r, err := NewService(p).Report(ctx, f.org, currentPeriod(t))
	if err != nil || r.Refunds != 0 {
		t.Fatalf("pending refund moved money %+v %v", r, err)
	}
	event.Status = "processed"
	event.Raw = []byte(`{"event":"refund.processed"}`)
	if err = s.AcceptAdjustment(ctx, f.org, "paystack", event); err != nil {
		t.Fatal(err)
	}
	if err = s.AcceptAdjustment(ctx, f.org, "paystack", event); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ProcessAdjustments(ctx, 30); err != nil {
		t.Fatal(err)
	}
	r, err = NewService(p).Report(ctx, f.org, currentPeriod(t))
	if err != nil || r.Refunds != 10000 || r.Clearing != 0 || r.Deferred != 0 {
		t.Fatalf("processed refund %+v %v", r, err)
	}
	event.Raw = []byte(`{"event":"refund.processed","retry":true}`)
	if err = s.AcceptAdjustment(ctx, f.org, "paystack", event); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ProcessAdjustments(ctx, 30); err != nil {
		t.Fatal(err)
	}
	r, err = NewService(p).Report(ctx, f.org, currentPeriod(t))
	if err != nil || r.Refunds != 10000 {
		t.Fatalf("refund replay %+v %v", r, err)
	}
	paid.AmountKobo = 10000
	if err = s.MarkPaid(ctx, f.org, paid); !errors.Is(err, payments.ErrConflict) {
		t.Fatalf("refunded intent revived: %v", err)
	}
}
func TestPaidVoucherDoesNotDoubleCount(t *testing.T) {
	p := financeDB(t)
	ctx := context.Background()
	f := seed(t, p)
	intent, payment := receipt(t, p, f, 10000, "live")
	voucher := uuid.New()
	if _, err := p.Exec(ctx, `INSERT INTO vouchers(id,org_id,code_hash,package_snapshot,price_kobo) VALUES($1,$2,$3,'{}',10000)`, voucher, f.org, []byte(voucher.String())); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, `UPDATE payment_intents SET voucher_id=$2,fulfillment='voucher' WHERE id=$1`, intent, voucher); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, `INSERT INTO finance_refunds(org_id,payment_id,provider_refund_id,kind,amount_kobo,occurred_at,evidence) VALUES($1,$2,'before-activation','refund',3000,now(),'{}')`, f.org, payment); err != nil {
		t.Fatal(err)
	}
	ent := uuid.New()
	start := time.Now().Add(time.Minute)
	end := start.Add(time.Hour)
	if _, err := p.Exec(ctx, `INSERT INTO entitlements(id,org_id,source,source_id,package_snapshot,starts_at,expires_at,status) VALUES($1,$2,'voucher',$3,'{}',$4,$5,'active')`, ent, f.org, voucher, start, end); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, `SELECT finance_recognize_contract($1,$2)`, ent, end); err != nil {
		t.Fatal(err)
	}
	r, err := NewService(p).Report(ctx, f.org, currentPeriod(t))
	if err != nil || r.Revenue != 7000 || r.Deferred != 0 || r.Collections != 10000 {
		t.Fatalf("voucher revenue %+v %v", r, err)
	}
	if _, err = p.Exec(ctx, `INSERT INTO finance_refunds(org_id,payment_id,provider_refund_id,kind,amount_kobo,occurred_at,evidence) VALUES($1,$2,'after-activation','refund',7000,$3,'{}')`, f.org, payment, end); err != nil {
		t.Fatal(err)
	}
	var status string
	if err = p.QueryRow(ctx, `SELECT status FROM entitlements WHERE id=$1`, ent).Scan(&status); err != nil || status != "revoked" {
		t.Fatalf("voucher-linked access %s %v", status, err)
	}
}

func TestAgentVoucherSpendIsAtomic(t *testing.T) {
	p := financeDB(t)
	ctx := context.Background()
	f := seed(t, p)
	agent := uuid.New()
	if _, err := p.Exec(ctx, `INSERT INTO agents(id,org_id,name,phone,pin_hash) VALUES($1,$2,'Test agent',$3,'test-only')`, agent, f.org, agent.String()); err != nil {
		t.Fatal(err)
	}
	hasher, err := voucherhash.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	kmsProvider, err := kms.NewLocalProvider(make([]byte, 32), "finance-test", 1)
	if err != nil {
		t.Fatal(err)
	}
	svc := agents.NewService(p, nil).WithCodeHasher(hasher).WithKMS(kmsProvider)
	if _, err = svc.WalletTopUp(ctx, f.org, agent, f.actor, auth.RoleOwner, 10000, uuid.NewString(), agents.FundingEvidence{Method: "cash", Reference: "receipt-002"}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, e := svc.IssueBatch(ctx, f.org, agent, f.pkg, 1, 10000, &f.actor, uuid.NewString(), agents.CodeFormat{}, 1)
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	success, insufficient := 0, 0
	for e := range errs {
		if e == nil {
			success++
		} else if errors.Is(e, agents.ErrInsufficientFunds) {
			insufficient++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || insufficient != 1 {
		t.Fatalf("concurrent spending success=%d insufficient=%d", success, insufficient)
	}
	r, err := NewService(p).Report(ctx, f.org, currentPeriod(t))
	if err != nil || r.AgentCredit != 0 || r.Deferred != 10000 || r.Revenue != 0 {
		t.Fatalf("voucher inventory balances %+v %v", r, err)
	}
}
