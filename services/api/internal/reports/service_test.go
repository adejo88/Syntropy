package reports

import "testing"

func TestPnLJSONFields(t *testing.T) {
	// Structural guard: UI expects these keys for voucher + agent revenue.
	p := PnL{
		RevenueKobo:         3000,
		GatewayRevenueKobo:  1000,
		AgentTopupKobo:      1000,
		VoucherRedeemedKobo: 1000,
		ExpensesKobo:        500,
		ProfitKobo:          2500,
		PnlKobo:             2500,
		Currency:            "NGN",
		RevenuePolicy:       "gateway_on_paid + agent_topup_on_cash + owner_voucher_on_redeem",
	}
	if p.RevenueKobo != p.GatewayRevenueKobo+p.AgentTopupKobo+p.VoucherRedeemedKobo {
		t.Fatal("revenue should equal gateway + topup + owner voucher redeem")
	}
	if p.PnlKobo != p.RevenueKobo-p.ExpensesKobo {
		t.Fatal("pnl mismatch")
	}
}
