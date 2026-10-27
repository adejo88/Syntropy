package reports

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/accounting"
	"strings"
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
	Evidence    string     `json:"evidence_reference"`
	PaidKobo    int64      `json:"paid_kobo"`
	VoidedAt    *time.Time `json:"voided_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// CreateExpense inserts expense.
type ExpenseEvidence struct {
	Key       string
	Reference string
}

func (s *Service) CreateExpense(ctx context.Context, orgID, userID uuid.UUID, role auth.Role, category, title string, amountKobo int64, date, notes string, evidence ...ExpenseEvidence) (Expense, error) {
	if !auth.CanWriteOrg(role) {
		return Expense{}, ErrForbidden
	}
	allowed := map[string]bool{"bandwidth_transit": true, "tower_rent": true, "electricity_fuel": true, "hardware": true, "staff_salary": true, "other": true}
	if !allowed[category] || len(title) < 2 || amountKobo <= 0 || amountKobo > 9_000_000_000_000 || len(evidence) != 1 || len(evidence[0].Key) < 1 || len(evidence[0].Key) > 200 || len(strings.TrimSpace(evidence[0].Reference)) < 3 || len(evidence[0].Reference) > 1000 {
		return Expense{}, ErrInvalidInput
	}
	if _, err := accounting.DateRange(date, date, time.Now()); err != nil {
		return Expense{}, ErrInvalidInput
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Expense{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, orgID.String()+":expense:"+evidence[0].Key); err != nil {
		return Expense{}, err
	}
	var e Expense
	var same bool
	err = tx.QueryRow(ctx, `SELECT id,category,title,amount_kobo,expense_date::text,notes,voided_at,created_at, category=$3 AND title=$4 AND amount_kobo=$5 AND expense_date=$6::date AND COALESCE(notes,'')=$7 AND evidence_reference=$8 FROM expense_ledger WHERE org_id=$1 AND idempotency_key=$2`, orgID, evidence[0].Key, category, title, amountKobo, date, notes, evidence[0].Reference).Scan(&e.ID, &e.Category, &e.Title, &e.AmountKobo, &e.ExpenseDate, &e.Notes, &e.VoidedAt, &e.CreatedAt, &same)
	if err == nil {
		if !same {
			return Expense{}, fmt.Errorf("%w: idempotency payload conflict", accounting.ErrConflict)
		}
		return e, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Expense{}, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO expense_ledger(org_id,category,title,amount_kobo,expense_date,notes,created_by_user_id,idempotency_key,evidence_reference)
 VALUES($1,$2,$3,$4,$5::date,NULLIF($6,''),$7,$8,$9) RETURNING id,category,title,amount_kobo,expense_date::text,notes,voided_at,created_at`, orgID, category, title, amountKobo, date, notes, userID, evidence[0].Key, evidence[0].Reference).Scan(&e.ID, &e.Category, &e.Title, &e.AmountKobo, &e.ExpenseDate, &e.Notes, &e.VoidedAt, &e.CreatedAt)
	if err != nil {
		return Expense{}, err
	}
	return e, tx.Commit(ctx)
}

// ListExpenses retains reversals and evidence within the selected period.
func (s *Service) ListExpenses(ctx context.Context, orgID uuid.UUID, periods ...accounting.Period) ([]Expense, error) {
	p, err := accounting.DateRange("", "", time.Now())
	if err != nil {
		return nil, err
	}
	if len(periods) > 0 {
		p = periods[0]
	}
	rows, err := s.pool.Query(ctx, `SELECT e.id,e.category,e.title,e.amount_kobo,e.expense_date::text,e.notes,e.voided_at,e.created_at,e.evidence_reference,COALESCE((SELECT sum(amount_kobo) FROM finance_expense_payments p WHERE p.expense_id=e.id),0) FROM expense_ledger e WHERE org_id=$1 AND ($2::text='' OR expense_date>=NULLIF($2,'')::date) AND ($3::text='' OR expense_date<=NULLIF($3,'')::date) ORDER BY expense_date DESC,created_at DESC LIMIT 500`, orgID, p.From, p.To)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Expense{}
	for rows.Next() {
		var e Expense
		if err = rows.Scan(&e.ID, &e.Category, &e.Title, &e.AmountKobo, &e.ExpenseDate, &e.Notes, &e.VoidedAt, &e.CreatedAt, &e.Evidence, &e.PaidKobo); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// VoidExpense soft-voids.
func (s *Service) VoidExpense(ctx context.Context, orgID, id, actor uuid.UUID, role auth.Role, reason string) error {
	if !auth.CanWriteOrg(role) {
		return ErrForbidden
	}
	if len(reason) < 5 || len(reason) > 1000 {
		return ErrInvalidInput
	}
	tag, err := s.pool.Exec(ctx, `UPDATE expense_ledger SET voided_at=now(),voided_by=$3,void_reason=$4,updated_at=now() WHERE id=$1 AND org_id=$2 AND voided_at IS NULL`, id, orgID, actor, reason)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
