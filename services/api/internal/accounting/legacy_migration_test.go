package accounting_test

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/salanium/syntropy/services/api/internal/accounting"
	"github.com/salanium/syntropy/services/api/migrations"
	"sort"
	"strings"
	"testing"
)

func TestHistoricalBackfillPreservesUnknownDelivery(t *testing.T) {
	admin := financeDB(t)
	ctx := context.Background()
	name := "finance_legacy_" + strings.ReplaceAll(uuid.NewString(), "-", "") + "_test"
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	cfg := admin.Config().Copy()
	cfg.ConnConfig.Database = name
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		p.Close()
		if _, e := admin.Exec(ctx, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); e != nil {
			t.Error(e)
		}
	}()
	files, err := migrations.FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".up.sql") {
			names = append(names, f.Name())
		}
	}
	sort.Strings(names)
	apply := func(name string) {
		t.Helper()
		script, e := migrations.FS.ReadFile(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = p.Exec(ctx, string(script)); e != nil {
			t.Fatalf("%s: %v", name, e)
		}
	}
	for _, n := range names {
		if n < "000048" {
			apply(n)
		}
	}
	f := seed(t, p)
	intent, payment, ent := uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := p.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(`INSERT INTO payment_intents(id,org_id,router_id,package_id,amount_kobo,package_snapshot,paystack_reference,status,payment_intent_expires_at) VALUES($1,$2,$3,$4,10000,'{}',$5,'fulfilled',now())`, intent, f.org, f.router, f.pkg, intent.String())
	exec(`INSERT INTO payments(id,org_id,intent_id,paystack_reference,paystack_transaction_id,provider_transaction_id,amount_kobo,paid_at) VALUES($1,$2,$3,$4,12345,'old-native',10000,now())`, payment, f.org, intent, intent.String())
	exec(`INSERT INTO entitlements(id,org_id,source,payment_intent_id,package_snapshot,starts_at,expires_at,status) VALUES($1,$2,'payment',$3,'{}',now()-interval '1 day',now()-interval '1 hour','expired')`, ent, f.org, intent)
	agent := uuid.New()
	exec(`INSERT INTO agents(id,org_id,name,phone,pin_hash,wallet_balance_kobo) VALUES($1,$2,'Legacy agent',$3,'test-only',20000)`, agent, f.org, agent.String())
	exec(`INSERT INTO wallet_ledger(org_id,agent_id,entry_type,amount_kobo,balance_after_kobo,idempotency_key) VALUES($1,$2,'topup',20000,20000,'legacy-funding')`, f.org, agent)
	for _, n := range names {
		if n >= "000048" {
			apply(n)
		}
	}
	r, e := NewService(p).Report(ctx, f.org, currentPeriod(t))
	if e != nil {
		t.Fatal(e)
	}
	if r.Earned != 0 || r.Collections != 10000 || r.Deferred != 10000 || r.Unverified != 20000 || r.AgentCredit != 20000 || r.LegacyEntries != 1 || r.UnscheduledGrants != 1 || !r.Balanced {
		t.Fatal(fmt.Sprintf("legacy evidence mismatch: %+v", r))
	}
}
