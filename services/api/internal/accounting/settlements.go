package accounting

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type SettlementInput struct {
	Provider   string      `json:"provider"`
	AccountID  uuid.UUID   `json:"provider_account_id"`
	Reference  string      `json:"reference"`
	PaymentIDs []uuid.UUID `json:"payment_ids"`
	Gross      int64       `json:"gross_kobo"`
	Fee        int64       `json:"fee_kobo"`
	Net        int64       `json:"net_kobo"`
	Date       string      `json:"settlement_date"`
	Evidence   string      `json:"evidence_reference"`
}
type Settlement struct {
	ID uuid.UUID `json:"id"`
	SettlementInput
	Matched  bool      `json:"bank_matched"`
	Recorded time.Time `json:"recorded_at"`
}

func (s *Service) RecordSettlement(ctx context.Context, org, actor uuid.UUID, in SettlementInput) (uuid.UUID, error) {
	if (in.Provider != "paystack" && in.Provider != "monnify" && in.Provider != "opay") || in.AccountID == uuid.Nil || !requiredText(in.Reference, 1, 150) || !requiredText(in.Evidence, 3, 1000) || len(in.PaymentIDs) == 0 || len(in.PaymentIDs) > 500 || in.Gross <= 0 || in.Gross > 9_000_000_000_000 || in.Fee < 0 || in.Net <= 0 || in.Fee > in.Gross || in.Gross-in.Fee != in.Net {
		return uuid.Nil, ErrInvalid
	}
	at, e := effectiveDate(in.Date)
	if e != nil {
		return uuid.Nil, e
	}
	if at.After(time.Now()) {
		return uuid.Nil, ErrInvalid
	}
	ids := append([]uuid.UUID(nil), in.PaymentIDs...)
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	for i, id := range ids {
		if id == uuid.Nil || (i > 0 && ids[i-1] == id) {
			return uuid.Nil, ErrInvalid
		}
	}
	tx, e := s.pool.Begin(ctx)
	if e != nil {
		return uuid.Nil, e
	}
	defer tx.Rollback(ctx)
	// Serialize retries before reading the original result; all inputs must match.
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, org.String()+":settlement:"+in.Provider+":"+in.AccountID.String()+":"+in.Reference)
	if e != nil {
		return uuid.Nil, e
	}
	var id uuid.UUID
	var same bool
	e = tx.QueryRow(ctx, `SELECT id,gross_kobo=$5 AND fee_kobo=$6 AND net_kobo=$7 AND settlement_date=$8::date AND evidence_reference=$9
 AND ARRAY(SELECT payment_id FROM finance_settlement_payments WHERE settlement_id=s.id ORDER BY payment_id)=$10::uuid[]
 FROM finance_settlements s WHERE org_id=$1 AND provider=$2 AND provider_account_id=$3 AND reference=$4`, org, in.Provider, in.AccountID, in.Reference, in.Gross, in.Fee, in.Net, in.Date, in.Evidence, ids).Scan(&id, &same)
	if e == nil {
		if !same {
			return uuid.Nil, ErrConflict
		}
		return id, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return uuid.Nil, e
	}
	rows, e := tx.Query(ctx, `SELECT id,amount_kobo-(SELECT COALESCE(sum(amount_kobo),0) FROM finance_refunds r WHERE r.payment_id=p.id),
 EXISTS(SELECT 1 FROM finance_settlement_payments sp WHERE sp.payment_id=p.id)
 FROM payments p WHERE org_id=$1 AND provider=$2 AND provider_account_id=$3 AND environment<>'test' AND id=ANY($4) ORDER BY id FOR UPDATE`, org, in.Provider, in.AccountID, ids)
	if e != nil {
		return uuid.Nil, e
	}
	var total int64
	var count int
	for rows.Next() {
		var pid uuid.UUID
		var amount int64
		var used bool
		if e = rows.Scan(&pid, &amount, &used); e != nil {
			rows.Close()
			return uuid.Nil, e
		}
		if used || amount <= 0 {
			rows.Close()
			return uuid.Nil, ErrConflict
		}
		total += amount
		count++
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return uuid.Nil, e
	}
	if count != len(ids) || total != in.Gross {
		return uuid.Nil, fmt.Errorf("%w: settlement must equal the selected unsettled receipts, less confirmed refunds", ErrInvalid)
	}
	e = tx.QueryRow(ctx, `INSERT INTO finance_settlements(org_id,provider,provider_account_id,reference,gross_kobo,fee_kobo,net_kobo,settlement_date,evidence_reference,actor_id)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8::date,$9,$10) RETURNING id`, org, in.Provider, in.AccountID, in.Reference, in.Gross, in.Fee, in.Net, in.Date, in.Evidence, actor).Scan(&id)
	if e != nil {
		return uuid.Nil, e
	}
	for _, pid := range ids {
		if _, e = tx.Exec(ctx, `INSERT INTO finance_settlement_payments(org_id,settlement_id,payment_id) VALUES($1,$2,$3)`, org, id, pid); e != nil {
			return uuid.Nil, e
		}
	}
	lines := []Line{{Account: "settlement_transit", Debit: in.Net, SubjectID: &id}, {Account: "provider_clearing", Credit: in.Gross, SubjectID: &in.AccountID}}
	if in.Fee > 0 {
		lines = append(lines, Line{Account: "gateway_fees", Debit: in.Fee, SubjectID: &id})
	}
	if _, e = post(ctx, tx, org, "settlement:"+id.String(), "settlement.recorded", at, actor, "Provider settlement "+in.Reference, in, lines); e != nil {
		return uuid.Nil, e
	}
	return id, tx.Commit(ctx)
}

type BankMatchInput struct {
	SettlementID uuid.UUID `json:"settlement_id"`
	Reference    string    `json:"bank_reference"`
	Evidence     string    `json:"evidence_reference"`
	Amount       int64     `json:"amount_kobo"`
	Date         string    `json:"received_date"`
}

func (s *Service) MatchBank(ctx context.Context, org, actor uuid.UUID, in BankMatchInput) (uuid.UUID, error) {
	if in.SettlementID == uuid.Nil || !requiredText(in.Reference, 1, 150) || !requiredText(in.Evidence, 3, 1000) || in.Amount <= 0 {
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
	var net int64
	e = tx.QueryRow(ctx, `SELECT net_kobo FROM finance_settlements WHERE org_id=$1 AND id=$2 FOR UPDATE`, org, in.SettlementID).Scan(&net)
	if errors.Is(e, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if e != nil {
		return uuid.Nil, e
	}
	if net != in.Amount {
		return uuid.Nil, fmt.Errorf("%w: bank receipt must equal net settlement", ErrInvalid)
	}
	var id uuid.UUID
	var same bool
	e = tx.QueryRow(ctx, `SELECT id,bank_reference=$3 AND evidence_reference=$4 AND amount_kobo=$5 AND received_date=$6::date FROM finance_bank_matches WHERE org_id=$1 AND settlement_id=$2`, org, in.SettlementID, in.Reference, in.Evidence, in.Amount, in.Date).Scan(&id, &same)
	if e == nil {
		if !same {
			return uuid.Nil, ErrConflict
		}
		return id, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return uuid.Nil, e
	}
	e = tx.QueryRow(ctx, `INSERT INTO finance_bank_matches(org_id,settlement_id,bank_reference,evidence_reference,amount_kobo,received_date,actor_id) VALUES($1,$2,$3,$4,$5,$6::date,$7) RETURNING id`, org, in.SettlementID, in.Reference, in.Evidence, in.Amount, in.Date, actor).Scan(&id)
	if e != nil {
		return uuid.Nil, e
	}
	_, e = post(ctx, tx, org, "bank:"+id.String(), "bank.matched", at, actor, "Bank receipt "+in.Reference, in, []Line{{Account: "bank", Debit: net, SubjectID: &in.SettlementID}, {Account: "settlement_transit", Credit: net, SubjectID: &in.SettlementID}})
	if e != nil {
		return uuid.Nil, e
	}
	return id, tx.Commit(ctx)
}
func (s *Service) Settlements(ctx context.Context, org uuid.UUID, p Period) ([]Settlement, error) {
	rows, e := s.pool.Query(ctx, `SELECT s.id,s.provider,s.provider_account_id,s.reference,s.gross_kobo,s.fee_kobo,s.net_kobo,s.settlement_date::text,s.evidence_reference,s.recorded_at,
 EXISTS(SELECT 1 FROM finance_bank_matches b WHERE b.settlement_id=s.id),ARRAY(SELECT payment_id FROM finance_settlement_payments WHERE settlement_id=s.id ORDER BY payment_id)
 FROM finance_settlements s WHERE org_id=$1 AND settlement_date>=$2::date AND settlement_date<=$3::date ORDER BY settlement_date DESC,id LIMIT 500`, org, p.From, p.To)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Settlement{}
	for rows.Next() {
		var v Settlement
		if e = rows.Scan(&v.ID, &v.Provider, &v.AccountID, &v.Reference, &v.Gross, &v.Fee, &v.Net, &v.Date, &v.Evidence, &v.Recorded, &v.Matched, &v.PaymentIDs); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
