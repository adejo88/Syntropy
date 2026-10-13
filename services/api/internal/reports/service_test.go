package reports

import (
	"encoding/json"
	"github.com/salanium/syntropy/services/api/internal/accounting"
	"testing"
)

func TestPnLCompatibilityUsesEarnedRevenue(t *testing.T) {
	p := PnL{RevenueKobo: 6000, CollectionsKobo: 10000, AgentTopupKobo: 5000, ExpensesKobo: 1000, FeesKobo: 100, ProfitKobo: 4900, PnlKobo: 4900, Currency: "NGN", RevenuePolicy: accounting.Policy}
	b, e := json.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	var fields map[string]any
	if e = json.Unmarshal(b, &fields); e != nil {
		t.Fatal(e)
	}
	if fields["revenue_policy"] != accounting.Policy || fields["pnl_kobo"] != fields["profit_kobo"] || fields["collections_kobo"] != float64(10000) {
		t.Fatalf("invalid report contract %s", b)
	}
}
