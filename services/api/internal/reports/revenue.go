package reports

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/accounting"
)

type PnL struct {
	RevenueKobo         int64  `json:"revenue_kobo"`
	GatewayRevenueKobo  int64  `json:"gateway_revenue_kobo"`
	AgentTopupKobo      int64  `json:"agent_topup_kobo"`
	VoucherRedeemedKobo int64  `json:"voucher_redeemed_kobo"`
	VoucherSalesKobo    int64  `json:"voucher_sales_kobo"`
	ExpensesKobo        int64  `json:"expenses_kobo"`
	FeesKobo            int64  `json:"fees_kobo"`
	ProfitKobo          int64  `json:"profit_kobo"`
	PnlKobo             int64  `json:"pnl_kobo"`
	Currency            string `json:"currency"`
	From                string `json:"from"`
	To                  string `json:"to"`
	RevenuePolicy       string `json:"revenue_policy"`
	CollectionsKobo     int64  `json:"collections_kobo"`
	DeferredKobo        int64  `json:"deferred_revenue_kobo"`
	RefundsKobo         int64  `json:"refunds_kobo"`
}

func (s *Service) ComputePnL(ctx context.Context, org uuid.UUID, from, to string) (PnL, error) {
	p, e := accounting.DateRange(from, to, time.Now())
	if e != nil {
		return PnL{}, e
	}
	r, e := accounting.NewService(s.pool).Report(ctx, org, p)
	if e != nil {
		return PnL{}, e
	}
	return PnL{RevenueKobo: r.Revenue, ExpensesKobo: r.Expenses, FeesKobo: r.Fees, ProfitKobo: r.Profit, PnlKobo: r.Profit, Currency: r.Currency, From: p.From, To: p.To, RevenuePolicy: r.Policy, CollectionsKobo: r.Collections, AgentTopupKobo: r.AgentTopups, VoucherSalesKobo: r.VoucherSales, DeferredKobo: r.Deferred, RefundsKobo: r.Refunds}, nil
}

type RevenueRow struct {
	Key        string `json:"key"`
	AmountKobo int64  `json:"amount_kobo"`
	Count      int64  `json:"count"`
}
type RevenueReport struct {
	From      string       `json:"from"`
	To        string       `json:"to"`
	Currency  string       `json:"currency"`
	TotalKobo int64        `json:"total_kobo"`
	GroupBy   string       `json:"group_by"`
	Rows      []RevenueRow `json:"rows"`
	Policy    string       `json:"revenue_policy"`
}

func (s *Service) RevenueGrouped(ctx context.Context, org uuid.UUID, from, to, group string, lagos bool) (RevenueReport, error) {
	p, e := accounting.DateRange(from, to, time.Now())
	if e != nil {
		return RevenueReport{}, e
	}
	if group == "" {
		group = "day"
	}
	var key string
	switch group {
	case "day":
		key = "(j.effective_at AT TIME ZONE 'Africa/Lagos')::date::text"
	case "site":
		key = "COALESCE(si.name,'Unassigned')"
	case "package":
		key = "COALESCE(e.package_snapshot->>'name','Refund / adjustment')"
	case "channel":
		key = "COALESCE(p.provider,e.source,'adjustment')"
	default:
		return RevenueReport{}, ErrInvalidInput
	}
	q := fmt.Sprintf(`SELECT %s,COALESCE(sum(l.credit_kobo-l.debit_kobo),0),count(DISTINCT j.id)
 FROM finance_journals j JOIN finance_lines l ON l.journal_id=j.id
 LEFT JOIN entitlements e ON e.id=l.subject_id AND e.org_id=j.org_id
 LEFT JOIN finance_contracts c ON c.entitlement_id=e.id
 LEFT JOIN payments p ON p.id=COALESCE(c.payment_id,CASE WHEN j.metadata ? 'payment_id' THEN (j.metadata->>'payment_id')::uuid END) AND p.org_id=j.org_id
 LEFT JOIN sites si ON si.id=e.site_id AND si.org_id=j.org_id
 WHERE j.org_id=$1 AND j.environment<>'test' AND j.effective_at>=$2 AND j.effective_at<$3 AND l.account_code IN ('service_revenue','sales_returns')
 GROUP BY 1 ORDER BY 1`, key)
	rows, e := s.pool.Query(ctx, q, org, p.Start, p.End)
	if e != nil {
		return RevenueReport{}, e
	}
	defer rows.Close()
	out := RevenueReport{From: p.From, To: p.To, Currency: "NGN", GroupBy: group, Rows: []RevenueRow{}, Policy: accounting.Policy}
	for rows.Next() {
		var row RevenueRow
		if e = rows.Scan(&row.Key, &row.AmountKobo, &row.Count); e != nil {
			return out, e
		}
		out.Rows = append(out.Rows, row)
		out.TotalKobo += row.AmountKobo
	}
	return out, rows.Err()
}
