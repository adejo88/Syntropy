package accounting

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Exception struct {
	Kind    string    `json:"kind"`
	Subject uuid.UUID `json:"subject_id"`
	Amount  int64     `json:"amount_kobo"`
	Since   time.Time `json:"since"`
	Detail  string    `json:"detail"`
}

// Every exception is computed from evidence. A UI dismissal cannot conceal drift.
func (s *Service) Exceptions(ctx context.Context, org uuid.UUID) ([]Exception, error) {
	rows, e := s.pool.Query(ctx, `WITH issues AS (
 SELECT 'agent_wallet_drift' kind,a.id subject,a.wallet_balance_kobo-COALESCE((SELECT sum(amount_kobo) FROM wallet_ledger w WHERE w.agent_id=a.id AND w.org_id=a.org_id),0) amount,a.created_at since,'Wallet balance differs from recorded movements' detail FROM agents a WHERE a.org_id=$1
 UNION ALL
 SELECT 'customer_wallet_drift',c.id,c.balance_kobo-COALESCE((SELECT sum(delta_kobo) FROM customer_wallet_txns w WHERE w.customer_id=c.id AND w.org_id=c.org_id),0),c.created_at,'Customer balance differs from recorded movements' FROM customers c WHERE c.org_id=$1
 UNION ALL
 SELECT 'paid_unfulfilled',p.id,p.amount_kobo,p.created_at,'Payment recorded; access is still awaiting fulfillment' FROM payments p JOIN payment_intents pi ON pi.id=p.intent_id WHERE p.org_id=$1 AND p.environment<>'test' AND pi.status='fulfillment_pending' AND p.created_at<now()-interval '5 minutes'
 UNION ALL
 SELECT 'underpaid_receipt',p.id,p.amount_kobo,p.created_at,'Verified payment is below the order amount; held as unallocated funds, access not granted' FROM payments p JOIN payment_intents pi ON pi.id=p.intent_id WHERE p.org_id=$1 AND p.environment<>'test' AND p.amount_kobo<pi.amount_kobo
 UNION ALL
 SELECT 'verification_review',o.id,COALESCE((o.payload->>'AmountKobo')::bigint,0),o.received_at,'Verified funds have no accepted receipt (including incomplete payments): '||o.provider||' '||o.reference FROM finance_payment_observations o WHERE o.org_id=$1 AND NOT EXISTS(SELECT 1 FROM payments p WHERE p.org_id=o.org_id AND p.provider=o.provider AND p.paystack_reference=o.reference)
 UNION ALL
 SELECT 'missing_receipt',pi.id,pi.amount_kobo,pi.created_at,'Paid intent has no payment receipt' FROM payment_intents pi WHERE pi.org_id=$1 AND pi.status IN ('paid','fulfilled','fulfillment_pending') AND NOT EXISTS(SELECT 1 FROM payments p WHERE p.intent_id=pi.id)
 UNION ALL
 SELECT 'legacy_refund',pi.id,p.amount_kobo,pi.updated_at,'Legacy refund needs provider evidence and a financial reversal' FROM payment_intents pi JOIN payments p ON p.intent_id=pi.id WHERE pi.org_id=$1 AND pi.status='refunded' AND NOT EXISTS(SELECT 1 FROM finance_refunds r WHERE r.payment_id=p.id)
 UNION ALL
 SELECT 'financial_job_failed',o.id,0,o.created_at,'Financial outbox job requires investigation: '||COALESCE(o.last_error,'') FROM outbox o WHERE o.org_id=$1 AND o.status='dead' AND o.event_type IN ('verify_and_fulfill','provision','coa_disconnect')
 UNION ALL
 SELECT 'provider_event_pending',e.id,0,e.received_at,'Provider event needs processing: '||COALESCE(e.last_error,e.event_type) FROM finance_provider_events e WHERE e.org_id=$1 AND e.processed_at IS NULL
 UNION ALL
 SELECT 'recognition_overdue',c.entitlement_id,c.amount_kobo-c.recognized_kobo,COALESCE(c.last_recognized_at,c.service_from),'Revenue recognition is more than five minutes behind service delivery' FROM finance_contracts c WHERE c.org_id=$1 AND c.environment<>'test' AND c.recognized_kobo<c.amount_kobo AND COALESCE(c.last_recognized_at,c.service_from)<LEAST(now()-interval '5 minutes',c.service_to,COALESCE(c.stopped_at,now()))
 UNION ALL
 SELECT 'refund_incomplete',e.id,COALESCE((e.payload->>'AmountKobo')::bigint,0),e.received_at,'Refund has no completed financial evidence: '||COALESCE(e.payload->>'Status','') FROM finance_provider_events e WHERE e.org_id=$1 AND e.event_type='refund' AND e.payload->>'Status' IN ('pending','processing','failed') AND NOT EXISTS(SELECT 1 FROM finance_refunds r JOIN payments p ON p.id=r.payment_id WHERE r.org_id=e.org_id AND p.provider=e.provider AND r.provider_refund_id=e.payload->>'EventID')
 UNION ALL
 SELECT 'settlement_unmatched',s.id,s.net_kobo,s.recorded_at,'Settlement has no matching bank receipt' FROM finance_settlements s WHERE s.org_id=$1 AND NOT EXISTS(SELECT 1 FROM finance_bank_matches b WHERE b.settlement_id=s.id)
 UNION ALL
 SELECT 'receipt_unsettled',p.id,p.amount_kobo-COALESCE((SELECT sum(amount_kobo) FROM finance_refunds r WHERE r.payment_id=p.id),0),p.created_at,'Receipt has no provider settlement evidence' FROM payments p WHERE p.org_id=$1 AND p.environment<>'test' AND NOT EXISTS(SELECT 1 FROM finance_settlement_payments s WHERE s.payment_id=p.id)
 UNION ALL
 SELECT 'unverified_agent_funding',w.id,w.amount_kobo,w.created_at,'Historic or manual top-up has no cash/bank evidence' FROM wallet_ledger w WHERE w.org_id=$1 AND w.entry_type='topup' AND w.funding_method='unverified'
 UNION ALL
 SELECT 'unallocated_overpayment',p.id,p.amount_kobo-pi.amount_kobo-COALESCE((SELECT sum(amount_kobo) FROM finance_refunds r WHERE r.payment_id=p.id),0),p.created_at,'Overpayment requires allocation or a provider refund' FROM payments p JOIN payment_intents pi ON pi.id=p.intent_id WHERE p.org_id=$1 AND p.environment<>'test' AND p.amount_kobo>pi.amount_kobo
 UNION ALL
 SELECT 'legacy_service_review',e.id,0,e.created_at,'No recognition schedule: verify legacy funding and service evidence' FROM entitlements e WHERE e.org_id=$1 AND e.source IN ('payment','auto_renew') AND e.status IN ('active','expired') AND NOT EXISTS(SELECT 1 FROM finance_contracts c WHERE c.entitlement_id=e.id)
 ) SELECT kind,subject,amount,since,detail FROM issues WHERE
 (kind NOT IN ('agent_wallet_drift','customer_wallet_drift','receipt_unsettled','unallocated_overpayment') OR amount<>0)
 AND (kind<>'unallocated_overpayment' OR amount>0) ORDER BY since,subject LIMIT 1001`, org)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Exception{}
	for rows.Next() {
		var v Exception
		if e = rows.Scan(&v.Kind, &v.Subject, &v.Amount, &v.Since, &v.Detail); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type Receipt struct {
	ID          uuid.UUID  `json:"id"`
	IntentID    uuid.UUID  `json:"intent_id"`
	Provider    string     `json:"provider"`
	AccountID   *uuid.UUID `json:"provider_account_id"`
	Environment string     `json:"environment"`
	Reference   string     `json:"reference"`
	Amount      int64      `json:"amount_kobo"`
	Refunded    int64      `json:"refunded_kobo"`
	PaidAt      time.Time  `json:"paid_at"`
	Settled     bool       `json:"settled"`
}

func (s *Service) Receipts(ctx context.Context, org uuid.UUID, p Period) ([]Receipt, error) {
	rows, e := s.pool.Query(ctx, `SELECT p.id,p.intent_id,p.provider,p.provider_account_id,p.environment,p.paystack_reference,p.amount_kobo,
 COALESCE((SELECT sum(amount_kobo) FROM finance_refunds r WHERE r.payment_id=p.id),0),COALESCE(p.paid_at,p.created_at),EXISTS(SELECT 1 FROM finance_settlement_payments s WHERE s.payment_id=p.id)
 FROM payments p WHERE p.org_id=$1 AND p.environment<>'test' AND COALESCE(p.paid_at,p.created_at)>=$2 AND COALESCE(p.paid_at,p.created_at)<$3 ORDER BY p.created_at DESC,p.id LIMIT 500`, org, p.Start, p.End)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Receipt{}
	for rows.Next() {
		var r Receipt
		if e = rows.Scan(&r.ID, &r.IntentID, &r.Provider, &r.AccountID, &r.Environment, &r.Reference, &r.Amount, &r.Refunded, &r.PaidAt, &r.Settled); e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (s *Service) ClosePeriod(ctx context.Context, org, actor uuid.UUID, date, reason string) error {
	at, e := effectiveDate(date)
	if e != nil || !requiredText(reason, 5, 1000) {
		return ErrInvalid
	}
	if !at.AddDate(0, 0, 1).Before(time.Now()) {
		return fmt.Errorf("%w: only completed days may close", ErrInvalid)
	}
	tx, e := s.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('finance:'||$1::text,0))`, org)
	if e != nil {
		return e
	}
	var pending bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM finance_contracts WHERE org_id=$1 AND COALESCE(last_recognized_at,service_from)<LEAST(service_to,$2::timestamptz,COALESCE(stopped_at,$2)) AND recognized_kobo<amount_kobo)`, org, at.AddDate(0, 0, 1)).Scan(&pending)
	if e != nil {
		return e
	}
	if pending {
		return fmt.Errorf("%w: recognition must catch up before closing", ErrConflict)
	}
	_, e = tx.Exec(ctx, `INSERT INTO finance_period_closes(org_id,through_date,actor_id,reason) VALUES($1,$2::date,$3,$4) ON CONFLICT DO NOTHING`, org, date, actor, reason)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO audit_logs(org_id,actor_user_id,actor_type,action,entity_type,metadata) VALUES($1,$2,'user','finance.period_close','finance_period',jsonb_build_object('through_date',$3::text,'reason',$4::text))`, org, actor, date, reason)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
