package accounting

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"time"
)

type ExpensePaymentInput struct {
	ExpenseID uuid.UUID `json:"expense_id"`
	Amount    int64     `json:"amount_kobo"`
	Method    string    `json:"funding_method"`
	Date      string    `json:"payment_date"`
	Evidence  string    `json:"evidence_reference"`
	Key       string    `json:"idempotency_key"`
}

func (s *Service) PayExpense(ctx context.Context, org, actor uuid.UUID, in ExpensePaymentInput) (uuid.UUID, error) {
	if in.ExpenseID == uuid.Nil || in.Amount <= 0 || in.Amount > 9_000_000_000_000 || (in.Method != "cash" && in.Method != "bank") || !requiredText(in.Evidence, 3, 1000) || !requiredText(in.Key, 8, 200) {
		return uuid.Nil, ErrInvalid
	}
	at, e := effectiveDate(in.Date)
	if e != nil || at.After(time.Now()) {
		return uuid.Nil, ErrInvalid
	}
	tx, e := s.pool.Begin(ctx)
	if e != nil {
		return uuid.Nil, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, org.String()+":expense-payment:"+in.Key); e != nil {
		return uuid.Nil, e
	}
	var id uuid.UUID
	var same bool
	e = tx.QueryRow(ctx, `SELECT id,expense_id=$3 AND amount_kobo=$4 AND funding_method=$5 AND payment_date=$6::date AND evidence_reference=$7 FROM finance_expense_payments WHERE org_id=$1 AND idempotency_key=$2`, org, in.Key, in.ExpenseID, in.Amount, in.Method, in.Date, in.Evidence).Scan(&id, &same)
	if e == nil {
		if !same {
			return uuid.Nil, ErrConflict
		}
		return id, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return uuid.Nil, e
	}
	var amount, paid int64
	var voided bool
	e = tx.QueryRow(ctx, `SELECT amount_kobo,voided_at IS NOT NULL FROM expense_ledger WHERE org_id=$1 AND id=$2 FOR UPDATE`, org, in.ExpenseID).Scan(&amount, &voided)
	if errors.Is(e, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if e != nil {
		return uuid.Nil, e
	}
	e = tx.QueryRow(ctx, `SELECT COALESCE(sum(amount_kobo),0) FROM finance_expense_payments WHERE expense_id=$1`, in.ExpenseID).Scan(&paid)
	if e != nil {
		return uuid.Nil, e
	}
	if voided || in.Amount > amount-paid {
		return uuid.Nil, ErrConflict
	}
	e = tx.QueryRow(ctx, `INSERT INTO finance_expense_payments(org_id,expense_id,amount_kobo,funding_method,payment_date,evidence_reference,idempotency_key,actor_id) VALUES($1,$2,$3,$4,$5::date,$6,$7,$8) RETURNING id`, org, in.ExpenseID, in.Amount, in.Method, in.Date, in.Evidence, in.Key, actor).Scan(&id)
	if e != nil {
		return uuid.Nil, e
	}
	_, e = post(ctx, tx, org, "expense-payment:"+id.String(), "expense.paid", at, actor, "Expense payment", in, []Line{{Account: "expense_payable", Debit: in.Amount, SubjectID: &in.ExpenseID}, {Account: in.Method, Credit: in.Amount, SubjectID: &in.ExpenseID}})
	if e != nil {
		return uuid.Nil, e
	}
	return id, tx.Commit(ctx)
}
