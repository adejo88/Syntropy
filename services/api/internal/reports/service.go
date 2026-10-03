package reports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

var (
	ErrForbidden    = errors.New("forbidden")
	ErrInvalidInput = errors.New("invalid input")
	ErrNotFound     = errors.New("not found")
)

// Service handles expenses and P&L.
type Service struct {
	pool *pgxpool.Pool
}

// NewService constructs reports Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Expense row.
type Expense struct {
	ID          uuid.UUID  `json:"id"`
	Category    string     `json:"category"`
	Title       string     `json:"title"`
	AmountKobo  int64      `json:"amount_kobo"`
	ExpenseDate string     `json:"expense_date"`
	Notes       *string    `json:"notes,omitempty"`
	VoidedAt    *time.Time `json:"voided_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// CreateExpense inserts expense.
func (s *Service) CreateExpense(ctx context.Context, orgID, userID uuid.UUID, role auth.Role, category, title string, amountKobo int64, date, notes string) (Expense, error) {
	if !auth.CanWriteOrg(role) {
		return Expense{}, ErrForbidden
	}
	if category == "" || title == "" || amountKobo <= 0 || date == "" {
		return Expense{}, ErrInvalidInput
	}
	var e Expense
	var notesPtr *string
	if notes != "" {
		notesPtr = &notes
	}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO expense_ledger (org_id, category, title, amount_kobo, expense_date, notes, created_by_user_id)
		VALUES ($1,$2,$3,$4,$5::date,$6,$7)
		RETURNING id, category, title, amount_kobo, expense_date::text, notes, voided_at, created_at
	`, orgID, category, title, amountKobo, date, notesPtr, userID).Scan(
		&e.ID, &e.Category, &e.Title, &e.AmountKobo, &e.ExpenseDate, &e.Notes, &e.VoidedAt, &e.CreatedAt,
	)
	return e, err
}

// ListExpenses lists non-void expenses.
func (s *Service) ListExpenses(ctx context.Context, orgID uuid.UUID) ([]Expense, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, category, title, amount_kobo, expense_date::text, notes, voided_at, created_at
		FROM expense_ledger WHERE org_id=$1 AND voided_at IS NULL
		ORDER BY expense_date DESC, created_at DESC LIMIT 200
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Expense
	for rows.Next() {
		var e Expense
		if err := rows.Scan(&e.ID, &e.Category, &e.Title, &e.AmountKobo, &e.ExpenseDate, &e.Notes, &e.VoidedAt, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// VoidExpense soft-voids.
func (s *Service) VoidExpense(ctx context.Context, orgID, id uuid.UUID, role auth.Role) error {
	if !auth.CanWriteOrg(role) {
		return ErrForbidden
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE expense_ledger SET voided_at=NOW(), updated_at=NOW()
		WHERE id=$1 AND org_id=$2 AND voided_at IS NULL
	`, id, orgID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// PnL is revenue − expenses in kobo with channel breakdown.
//
// Revenue recognition (hotspot best practice):
//  1. Gateway payments — when Paystack/Monnify/OPay marks paid (cash in).
//  2. Agent wallet top-ups — cash received from resellers (agent float).
//  3. Owner-issued vouchers — recognized on REDEMPTION (when customer uses code).
//     Agent-issued vouchers are NOT re-counted on redeem (already covered by top-up).
//
// Printing a voucher does not create revenue by itself (inventory / deferred sale).
type PnL struct {
	RevenueKobo         int64  `json:"revenue_kobo"`
	GatewayRevenueKobo  int64  `json:"gateway_revenue_kobo"`
	AgentTopupKobo      int64  `json:"agent_topup_kobo"`
	VoucherRedeemedKobo int64  `json:"voucher_redeemed_kobo"`
	ExpensesKobo        int64  `json:"expenses_kobo"`
	ProfitKobo          int64  `json:"profit_kobo"`
	PnlKobo             int64  `json:"pnl_kobo"`
	Currency            string `json:"currency"`
	From                string `json:"from,omitempty"`
	To                  string `json:"to,omitempty"`
	RevenuePolicy       string `json:"revenue_policy"`
}

// ComputePnL aggregates payments + agent topups + owner voucher redemptions vs expenses.
func (s *Service) ComputePnL(ctx context.Context, orgID uuid.UUID, from, to string) (PnL, error) {
	var gateway, topup, voucher, exp int64
	args := []any{orgID}
	dateFilterPay := ""
	dateFilterTop := ""
	dateFilterVch := ""
	dateFilterExp := ""
	if from != "" && to != "" {
		dateFilterPay = ` AND paid_at::date >= $2::date AND paid_at::date <= $3::date`
		dateFilterTop = ` AND created_at::date >= $2::date AND created_at::date <= $3::date`
		dateFilterVch = ` AND redeemed_at::date >= $2::date AND redeemed_at::date <= $3::date`
		dateFilterExp = ` AND expense_date >= $2::date AND expense_date <= $3::date`
		args = append(args, from, to)
	}

	if err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(amount_kobo),0) FROM payments WHERE org_id=$1`+dateFilterPay,
		args...).Scan(&gateway); err != nil {
		return PnL{}, err
	}
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount_kobo),0) FROM wallet_ledger
		WHERE org_id=$1 AND entry_type='topup' AND amount_kobo > 0`+dateFilterTop,
		args...).Scan(&topup); err != nil {
		return PnL{}, err
	}
	// Owner-printed vouchers only (reseller_id IS NULL) — revenue on redeem.
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(price_kobo),0) FROM vouchers
		WHERE org_id=$1 AND status='redeemed' AND reseller_id IS NULL`+dateFilterVch,
		args...).Scan(&voucher); err != nil {
		return PnL{}, err
	}
	if err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(amount_kobo),0) FROM expense_ledger WHERE org_id=$1 AND voided_at IS NULL`+dateFilterExp,
		args...).Scan(&exp); err != nil {
		return PnL{}, err
	}

	rev := gateway + topup + voucher
	return PnL{
		RevenueKobo:         rev,
		GatewayRevenueKobo:  gateway,
		AgentTopupKobo:      topup,
		VoucherRedeemedKobo: voucher,
		ExpensesKobo:        exp,
		ProfitKobo:          rev - exp,
		PnlKobo:             rev - exp,
		Currency:            "NGN",
		From:                from,
		To:                  to,
		RevenuePolicy:       "gateway_on_paid + agent_topup_on_cash + owner_voucher_on_redeem",
	}, nil
}

// RevenueRow is one group bucket for charts.
type RevenueRow struct {
	Key        string `json:"key"`
	AmountKobo int64  `json:"amount_kobo"`
	Count      int64  `json:"count"`
}

// RevenueReport matches admin P&L UI.
type RevenueReport struct {
	From      string       `json:"from"`
	To        string       `json:"to"`
	Currency  string       `json:"currency"`
	TotalKobo int64        `json:"total_kobo"`
	GroupBy   string       `json:"group_by"`
	Rows      []RevenueRow `json:"rows"`
	Policy    string       `json:"revenue_policy"`
}

// RevenueGrouped builds breakdown for day|channel|package|site.
func (s *Service) RevenueGrouped(ctx context.Context, orgID uuid.UUID, from, to, groupBy string, lagos bool) (RevenueReport, error) {
	if groupBy == "" {
		groupBy = "day"
	}
	if from == "" || to == "" {
		to = time.Now().UTC().Format("2006-01-02")
		from = time.Now().UTC().AddDate(0, 0, -30).Format("2006-01-02")
	}

	// Unified revenue events CTE:
	//  - payments (gateway)
	//  - agent topups
	//  - owner voucher redemptions
	var q string
	switch groupBy {
	case "channel":
		q = `
			WITH events AS (
				SELECT paid_at::date AS d, amount_kobo AS amt, 'gateway' AS channel, 'payment' AS pkg, NULL::uuid AS site_id
				FROM payments WHERE org_id=$1 AND paid_at::date >= $2::date AND paid_at::date <= $3::date
				UNION ALL
				SELECT created_at::date, amount_kobo, 'agent_topup', 'agent_float', NULL
				FROM wallet_ledger WHERE org_id=$1 AND entry_type='topup' AND amount_kobo > 0
				  AND created_at::date >= $2::date AND created_at::date <= $3::date
				UNION ALL
				SELECT redeemed_at::date, price_kobo, 'voucher_redeem',
				       COALESCE(package_snapshot->>'name','voucher'), NULL
				FROM vouchers WHERE org_id=$1 AND status='redeemed' AND reseller_id IS NULL
				  AND redeemed_at::date >= $2::date AND redeemed_at::date <= $3::date
			)
			SELECT channel AS key, COALESCE(SUM(amt),0), COUNT(*) FROM events GROUP BY 1 ORDER BY 2 DESC`
	case "package":
		q = `
			WITH events AS (
				SELECT pi.package_snapshot->>'name' AS pkg, p.amount_kobo AS amt
				FROM payments p
				JOIN payment_intents pi ON pi.id = p.intent_id
				WHERE p.org_id=$1 AND p.paid_at::date >= $2::date AND p.paid_at::date <= $3::date
				UNION ALL
				SELECT 'Agent float (top-up)', amount_kobo
				FROM wallet_ledger WHERE org_id=$1 AND entry_type='topup' AND amount_kobo > 0
				  AND created_at::date >= $2::date AND created_at::date <= $3::date
				UNION ALL
				SELECT COALESCE(package_snapshot->>'name','Voucher'), price_kobo
				FROM vouchers WHERE org_id=$1 AND status='redeemed' AND reseller_id IS NULL
				  AND redeemed_at::date >= $2::date AND redeemed_at::date <= $3::date
			)
			SELECT COALESCE(pkg,'(unknown)') AS key, COALESCE(SUM(amt),0), COUNT(*) FROM events GROUP BY 1 ORDER BY 2 DESC`
	case "site":
		q = `
			WITH events AS (
				SELECT COALESCE(si.name, 'Unassigned') AS site, p.amount_kobo AS amt
				FROM payments p
				JOIN payment_intents pi ON pi.id = p.intent_id
				JOIN routers r ON r.id = pi.router_id
				LEFT JOIN sites si ON si.id = r.site_id
				WHERE p.org_id=$1 AND p.paid_at::date >= $2::date AND p.paid_at::date <= $3::date
				UNION ALL
				SELECT 'Agent float', amount_kobo
				FROM wallet_ledger WHERE org_id=$1 AND entry_type='topup' AND amount_kobo > 0
				  AND created_at::date >= $2::date AND created_at::date <= $3::date
				UNION ALL
				SELECT COALESCE(si.name, 'Unassigned'), v.price_kobo
				FROM vouchers v
				LEFT JOIN entitlements e ON e.id = v.redeemed_entitlement_id
				LEFT JOIN routers r ON r.id = e.router_id
				LEFT JOIN sites si ON si.id = COALESCE(e.site_id, r.site_id)
				WHERE v.org_id=$1 AND v.status='redeemed' AND v.reseller_id IS NULL
				  AND v.redeemed_at::date >= $2::date AND v.redeemed_at::date <= $3::date
			)
			SELECT site AS key, COALESCE(SUM(amt),0), COUNT(*) FROM events GROUP BY 1 ORDER BY 2 DESC`
	default: // day
		q = `
			WITH events AS (
				SELECT paid_at::date AS d, amount_kobo AS amt FROM payments
				WHERE org_id=$1 AND paid_at::date >= $2::date AND paid_at::date <= $3::date
				UNION ALL
				SELECT created_at::date, amount_kobo FROM wallet_ledger
				WHERE org_id=$1 AND entry_type='topup' AND amount_kobo > 0
				  AND created_at::date >= $2::date AND created_at::date <= $3::date
				UNION ALL
				SELECT redeemed_at::date, price_kobo FROM vouchers
				WHERE org_id=$1 AND status='redeemed' AND reseller_id IS NULL
				  AND redeemed_at::date >= $2::date AND redeemed_at::date <= $3::date
			)
			SELECT d::text AS key, COALESCE(SUM(amt),0), COUNT(*) FROM events GROUP BY 1 ORDER BY 1 DESC`
	}
	if lagos {
		q = ApplyLagosDates(q)
	}

	rows, err := s.pool.Query(ctx, q, orgID, from, to)
	if err != nil {
		return RevenueReport{}, err
	}
	defer rows.Close()
	var out []RevenueRow
	var total int64
	for rows.Next() {
		var r RevenueRow
		if err := rows.Scan(&r.Key, &r.AmountKobo, &r.Count); err != nil {
			return RevenueReport{}, err
		}
		total += r.AmountKobo
		out = append(out, r)
	}
	if out == nil {
		out = []RevenueRow{}
	}
	return RevenueReport{
		From:      from,
		To:        to,
		Currency:  "NGN",
		TotalKobo: total,
		GroupBy:   groupBy,
		Rows:      out,
		Policy:    "gateway_on_paid + agent_topup_on_cash + owner_voucher_on_redeem",
	}, rows.Err()
}

// RevenueByDay kept for compatibility.
func (s *Service) RevenueByDay(ctx context.Context, orgID uuid.UUID, days int) ([]map[string]any, error) {
	if days <= 0 {
		days = 30
	}
	to := time.Now().UTC().Format("2006-01-02")
	from := time.Now().UTC().AddDate(0, 0, -days).Format("2006-01-02")
	rep, err := s.RevenueGrouped(ctx, orgID, from, to, "day", false)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rep.Rows))
	for _, r := range rep.Rows {
		out = append(out, map[string]any{"day": r.Key, "amount_kobo": r.AmountKobo, "count": r.Count})
	}
	return out, nil
}
