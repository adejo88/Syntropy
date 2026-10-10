package accounting

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"math/big"
)

type AccountBalance struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Opening int64  `json:"opening_kobo"`
	Debit   int64  `json:"debit_kobo"`
	Credit  int64  `json:"credit_kobo"`
	Closing int64  `json:"closing_kobo"`
}
type Report struct {
	Period
	Currency          string           `json:"currency"`
	Timezone          string           `json:"timezone"`
	Policy            string           `json:"revenue_policy"`
	Earned            int64            `json:"earned_revenue_kobo"`
	Returns           int64            `json:"sales_returns_kobo"`
	Revenue           int64            `json:"revenue_kobo"`
	Expenses          int64            `json:"expenses_kobo"`
	Fees              int64            `json:"fees_kobo"`
	Profit            int64            `json:"profit_kobo"`
	Collections       int64            `json:"collections_kobo"`
	AgentTopups       int64            `json:"agent_topups_kobo"`
	Refunds           int64            `json:"refunds_kobo"`
	Deferred          int64            `json:"deferred_revenue_kobo"`
	AgentCredit       int64            `json:"agent_credit_kobo"`
	CustomerCredit    int64            `json:"customer_credit_kobo"`
	Unallocated       int64            `json:"unallocated_kobo"`
	Unverified        int64            `json:"unverified_funding_kobo"`
	VoucherCash       int64            `json:"voucher_cash_kobo"`
	VoucherSales      int64            `json:"voucher_sales_kobo"`
	Clearing          int64            `json:"provider_clearing_kobo"`
	InTransit         int64            `json:"settlement_transit_kobo"`
	Bank              int64            `json:"bank_kobo"`
	Payable           int64            `json:"expense_payable_kobo"`
	TrialBalance      []AccountBalance `json:"trial_balance"`
	Balanced          bool             `json:"balanced"`
	LastRecognition   *time.Time       `json:"last_recognition_at"`
	LastClose         *string          `json:"closed_through"`
	LegacyEntries     int64            `json:"legacy_entries"`
	UnscheduledGrants int64            `json:"unscheduled_legacy_grants"`
	GeneratedAt       time.Time        `json:"generated_at"`
}

func (s *Service) Report(ctx context.Context, org uuid.UUID, p Period) (Report, error) {
	r := Report{Period: p, Currency: "NGN", Timezone: "Africa/Lagos", Policy: Policy, TrialBalance: []AccountBalance{}, GeneratedAt: time.Now().UTC()}
	tx, e := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return r, e
	}
	defer tx.Rollback(ctx)
	rows, e := tx.Query(ctx, `SELECT a.code,a.name,a.kind,
 COALESCE(sum(l.debit_kobo-l.credit_kobo) FILTER(WHERE j.effective_at<$2),0),
 COALESCE(sum(l.debit_kobo) FILTER(WHERE j.effective_at>=$2),0),
 COALESCE(sum(l.credit_kobo) FILTER(WHERE j.effective_at>=$2),0),
 COALESCE(sum(l.debit_kobo-l.credit_kobo),0)
 FROM finance_accounts a LEFT JOIN (finance_lines l JOIN finance_journals j ON j.id=l.journal_id AND j.org_id=$1 AND j.environment<>'test' AND j.effective_at<$3)
 ON l.account_code=a.code GROUP BY a.code,a.name,a.kind ORDER BY a.kind,a.code`, org, p.Start, p.End)
	if e != nil {
		return r, e
	}
	defer rows.Close()
	var net big.Int
	for rows.Next() {
		var b AccountBalance
		if e = rows.Scan(&b.Code, &b.Name, &b.Kind, &b.Opening, &b.Debit, &b.Credit, &b.Closing); e != nil {
			return r, e
		}
		r.TrialBalance = append(r.TrialBalance, b)
		net.Add(&net, big.NewInt(b.Closing))
		switch b.Code {
		case "service_revenue":
			r.Earned = b.Credit - b.Debit
		case "sales_returns":
			r.Returns = b.Debit - b.Credit
		case "operating_expense":
			r.Expenses = b.Debit - b.Credit
		case "gateway_fees":
			r.Fees = b.Debit - b.Credit
		case "deferred_revenue":
			r.Deferred = -b.Closing
		case "agent_credit":
			r.AgentCredit = -b.Closing
		case "customer_credit":
			r.CustomerCredit = -b.Closing
		case "unallocated_receipts":
			r.Unallocated = -b.Closing
		case "unverified_funding":
			r.Unverified = b.Closing
		case "voucher_cash":
			r.VoucherCash = b.Closing
		case "provider_clearing":
			r.Clearing = b.Closing
		case "settlement_transit":
			r.InTransit = b.Closing
		case "bank":
			r.Bank = b.Closing
		case "expense_payable":
			r.Payable = -b.Closing
		}
	}
	if e = rows.Err(); e != nil {
		return r, e
	}
	rows.Close()
	r.Balanced = net.Sign() == 0
	r.Revenue = r.Earned - r.Returns
	r.Profit = r.Revenue - r.Expenses - r.Fees
	e = tx.QueryRow(ctx, `SELECT
 COALESCE(sum(l.debit_kobo) FILTER(WHERE j.event_type='payment.received' AND l.account_code='provider_clearing'),0),
 COALESCE(sum(l.credit_kobo) FILTER(WHERE j.event_type='agent.topup' AND l.account_code='agent_credit'),0),
 COALESCE(sum(l.credit_kobo) FILTER(WHERE j.event_type IN ('refund.processed','chargeback.processed') AND l.account_code='provider_clearing'),0),
 COALESCE(sum(l.debit_kobo) FILTER(WHERE j.event_type='voucher.cash_sale' AND l.account_code='voucher_cash'),0)
 FROM finance_journals j JOIN finance_lines l ON l.journal_id=j.id WHERE j.org_id=$1 AND j.environment<>'test' AND j.effective_at >=$2 AND j.effective_at<$3`, org, p.Start, p.End).Scan(&r.Collections, &r.AgentTopups, &r.Refunds, &r.VoucherSales)
	if e != nil {
		return r, e
	}
	e = tx.QueryRow(ctx, `SELECT max(recorded_at) FILTER(WHERE event_type='service.earned'),count(*) FILTER(WHERE environment='legacy') FROM finance_journals WHERE org_id=$1 AND environment<>'test' AND effective_at<$2`, org, p.End).Scan(&r.LastRecognition, &r.LegacyEntries)
	if e != nil {
		return r, e
	}
	e = tx.QueryRow(ctx, `SELECT max(through_date)::text FROM finance_period_closes WHERE org_id=$1`, org).Scan(&r.LastClose)
	if e != nil {
		return r, e
	}
	e = tx.QueryRow(ctx, `SELECT count(*) FROM entitlements e WHERE e.org_id=$1 AND e.source IN ('payment','voucher','auto_renew') AND e.status IN ('active','expired') AND NOT EXISTS(SELECT 1 FROM finance_contracts c WHERE c.entitlement_id=e.id)`, org).Scan(&r.UnscheduledGrants)
	if e != nil {
		return r, e
	}
	return r, tx.Commit(ctx)
}

type Journal struct {
	ID          uuid.UUID       `json:"id"`
	SourceKey   string          `json:"source_key"`
	Event       string          `json:"event_type"`
	Environment string          `json:"environment"`
	Effective   time.Time       `json:"effective_at"`
	Recorded    time.Time       `json:"recorded_at"`
	Description string          `json:"description"`
	Actor       *uuid.UUID      `json:"actor_id"`
	Metadata    json.RawMessage `json:"metadata"`
	Lines       []Line          `json:"lines"`
}
type JournalPage struct {
	Items      []Journal `json:"items"`
	NextCursor string    `json:"next_cursor,omitempty"`
}

func (s *Service) Journals(ctx context.Context, org uuid.UUID, p Period, account, subject, cursor string, limit int) (JournalPage, error) {
	return journals(ctx, s.pool, org, p, account, subject, cursor, limit)
}

type journalQuery interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func journals(ctx context.Context, db journalQuery, org uuid.UUID, p Period, account, subject, cursor string, limit int) (JournalPage, error) {
	result := JournalPage{Items: []Journal{}}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	var beforeTime any
	var beforeID any
	var subjectID any
	if subject != "" {
		id, e := uuid.Parse(subject)
		if e != nil {
			return result, ErrInvalid
		}
		subjectID = id
	}
	if cursor != "" {
		b, e := base64.RawURLEncoding.DecodeString(cursor)
		if e != nil {
			return result, ErrInvalid
		}
		parts := strings.Split(string(b), "|")
		if len(parts) != 2 {
			return result, ErrInvalid
		}
		t, e := time.Parse(time.RFC3339Nano, parts[0])
		if e != nil {
			return result, ErrInvalid
		}
		id, e := uuid.Parse(parts[1])
		if e != nil {
			return result, ErrInvalid
		}
		beforeTime = t
		beforeID = id
	}
	rows, e := db.Query(ctx, `SELECT j.id,j.source_key,j.event_type,j.environment,j.effective_at,j.recorded_at,j.description,j.actor_id,j.metadata,
 (SELECT jsonb_agg(jsonb_build_object('account',l.account_code,'subject_id',l.subject_id,'debit_kobo',l.debit_kobo,'credit_kobo',l.credit_kobo) ORDER BY l.line_no) FROM finance_lines l WHERE l.journal_id=j.id)
 FROM finance_journals j WHERE j.org_id=$1 AND j.environment<>'test' AND j.effective_at >=$2 AND j.effective_at<$3
 AND ($4='' OR EXISTS(SELECT 1 FROM finance_lines l WHERE l.journal_id=j.id AND l.account_code=$4))
 AND ($5::uuid IS NULL OR EXISTS(SELECT 1 FROM finance_lines l WHERE l.journal_id=j.id AND l.subject_id=$5))
 AND ($6::timestamptz IS NULL OR (j.recorded_at,j.id)<($6,$7::uuid)) ORDER BY j.recorded_at DESC,j.id DESC LIMIT $8`, org, p.Start, p.End, account, subjectID, beforeTime, beforeID, limit+1)
	if e != nil {
		return result, e
	}
	defer rows.Close()
	for rows.Next() {
		var j Journal
		var lines []byte
		if e = rows.Scan(&j.ID, &j.SourceKey, &j.Event, &j.Environment, &j.Effective, &j.Recorded, &j.Description, &j.Actor, &j.Metadata, &lines); e != nil {
			return result, e
		}
		if e = json.Unmarshal(lines, &j.Lines); e != nil {
			return result, e
		}
		result.Items = append(result.Items, j)
	}
	if e = rows.Err(); e != nil {
		return result, e
	}
	if len(result.Items) > limit {
		result.Items = result.Items[:limit]
		last := result.Items[limit-1]
		result.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%s|%s", last.Recorded.Format(time.RFC3339Nano), last.ID)))
	}
	return result, nil
}

// ExportJournals holds one database snapshot across every page of the export.
func (s *Service) ExportJournals(ctx context.Context, org uuid.UUID, p Period, account, subject string) ([]Journal, error) {
	tx, e := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	out := []Journal{}
	cursor := ""
	for {
		page, e := journals(ctx, tx, org, p, account, subject, cursor, 200)
		if e != nil {
			return nil, e
		}
		out = append(out, page.Items...)
		if len(out) > 20000 {
			return nil, fmt.Errorf("%w: narrow the date range for exports above 20,000 entries", ErrInvalid)
		}
		cursor = page.NextCursor
		if cursor == "" {
			break
		}
	}
	return out, tx.Commit(ctx)
}
