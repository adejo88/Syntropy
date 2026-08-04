package reports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

// PnL is revenue − expenses in kobo.
type PnL struct {
	RevenueKobo  int64  `json:"revenue_kobo"`
	ExpensesKobo int64  `json:"expenses_kobo"`
	ProfitKobo   int64  `json:"profit_kobo"`
	From         string `json:"from,omitempty"`
	To           string `json:"to,omitempty"`
}

// ComputePnL aggregates payments vs expenses.
func (s *Service) ComputePnL(ctx context.Context, orgID uuid.UUID, from, to string) (PnL, error) {
	var rev, exp int64
	// default all time if empty
	qPay := `SELECT COALESCE(SUM(amount_kobo),0) FROM payments WHERE org_id=$1`
	qExp := `SELECT COALESCE(SUM(amount_kobo),0) FROM expense_ledger WHERE org_id=$1 AND voided_at IS NULL`
	argsPay := []any{orgID}
	argsExp := []any{orgID}
	if from != "" && to != "" {
		qPay += ` AND paid_at::date >= $2::date AND paid_at::date <= $3::date`
		qExp += ` AND expense_date >= $2::date AND expense_date <= $3::date`
		argsPay = append(argsPay, from, to)
		argsExp = append(argsExp, from, to)
	}
	if err := s.pool.QueryRow(ctx, qPay, argsPay...).Scan(&rev); err != nil {
		return PnL{}, err
	}
	if err := s.pool.QueryRow(ctx, qExp, argsExp...).Scan(&exp); err != nil {
		return PnL{}, err
	}
	return PnL{RevenueKobo: rev, ExpensesKobo: exp, ProfitKobo: rev - exp, From: from, To: to}, nil
}

// RevenueByDay returns daily payment totals.
func (s *Service) RevenueByDay(ctx context.Context, orgID uuid.UUID, days int) ([]map[string]any, error) {
	if days <= 0 {
		days = 30
	}
	rows, err := s.pool.Query(ctx, `
		SELECT paid_at::date::text AS day, COALESCE(SUM(amount_kobo),0) AS amount_kobo
		FROM payments WHERE org_id=$1 AND paid_at >= NOW() - ($2::text || ' days')::interval
		GROUP BY 1 ORDER BY 1 DESC
	`, orgID, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var day string
		var amt int64
		if err := rows.Scan(&day, &amt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"day": day, "amount_kobo": amt})
	}
	if out == nil {
		out = []map[string]any{}
	}
	return out, rows.Err()
}

// Ensure pgx used
var _ = pgx.ErrNoRows
