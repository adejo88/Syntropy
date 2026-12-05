package support

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	defaultCreditTimeDualAfterSec   int64 = 86400
	defaultCreditDataDualAfterBytes int64 = 5 * 1024 * 1024 * 1024
	defaultRefundDualAfterKobo      int64 = 500000
)

type Policy struct {
	CreditTimeDualAfterSec   int64
	CreditDataDualAfterBytes int64
	ReplacementDualApproval  bool
	RefundDualAfterKobo      int64
}

func loadPolicy(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, orgID uuid.UUID) (Policy, error) {
	p := Policy{
		CreditTimeDualAfterSec:   defaultCreditTimeDualAfterSec,
		CreditDataDualAfterBytes: defaultCreditDataDualAfterBytes,
		RefundDualAfterKobo:      defaultRefundDualAfterKobo,
	}
	err := q.QueryRow(ctx, `
		SELECT credit_time_dual_after_sec, credit_data_dual_after_bytes, replacement_dual_approval, refund_dual_after_kobo
		FROM support_policy WHERE org_id=$1
	`, orgID).Scan(&p.CreditTimeDualAfterSec, &p.CreditDataDualAfterBytes, &p.ReplacementDualApproval, &p.RefundDualAfterKobo)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	return p, err
}

func (p Policy) creditNeedsApproval(kind string, amount int64) bool {
	if kind == "time_seconds" {
		return amount > p.CreditTimeDualAfterSec
	}
	return amount > p.CreditDataDualAfterBytes
}
