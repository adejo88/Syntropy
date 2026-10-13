package payments

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/salanium/syntropy/services/api/internal/gateway"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *Service) insertVerifiedPayment(ctx context.Context, tx pgx.Tx, org, intent, account uuid.UUID, in MarkPaidInput) error {
	paidAt := in.PaidAt
	if paidAt.IsZero() {
		paidAt = time.Now().UTC()
	}
	// Legacy numeric ID is retained only for read compatibility, never identity.
	_, err := tx.Exec(ctx, `INSERT INTO payments(org_id,intent_id,paystack_reference,paystack_transaction_id,amount_kobo,channel,paid_at,raw_event,provider,provider_transaction_id,provider_account_id,environment,currency)
 VALUES($1,$2,$3,0,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT DO NOTHING`, org, intent, in.Reference, in.AmountKobo, in.Channel, paidAt, in.Raw, in.Provider, in.ProviderTxID, account, in.Environment, in.Currency)
	if err != nil {
		return err
	}
	var same bool
	err = tx.QueryRow(ctx, `SELECT org_id=$2 AND provider=$3 AND provider_transaction_id=$4 AND amount_kobo=$5 AND currency=$6 AND provider_account_id=$7 AND (environment=$8 OR environment='legacy') FROM payments WHERE intent_id=$1`, intent, org, in.Provider, in.ProviderTxID, in.AmountKobo, in.Currency, account, in.Environment).Scan(&same)
	if err != nil || !same {
		return fmt.Errorf("%w: receipt identity or amount mismatch", ErrConflict)
	}
	return nil
}

// RecoverPending is independent of webhook delivery. Failures stay observable
// and eligible for a later sweep instead of being marked successfully processed.
func (s *Service) RecoverPending(ctx context.Context, limit int) (int, error) {
	if limit < 1 || limit > 100 {
		limit = 30
	}
	rows, err := s.pool.Query(ctx, `WITH due AS (SELECT id FROM payment_intents
 WHERE status IN ('created','checkout_opened','awaiting_customer_payment','initialization_unknown','grace_active','grace_expired','expired','payment_rejected')
 AND created_at>now()-interval '30 days' AND (last_verified_at IS NULL OR last_verified_at<now()-interval '5 minutes')
 ORDER BY last_verified_at NULLS FIRST,created_at LIMIT $1 FOR UPDATE SKIP LOCKED)
 UPDATE payment_intents pi SET last_verified_at=now() FROM due WHERE pi.id=due.id RETURNING pi.id,pi.org_id`, limit)
	if err != nil {
		return 0, err
	}
	type pending struct{ id, org uuid.UUID }
	var work []pending
	for rows.Next() {
		var p pending
		if err = rows.Scan(&p.id, &p.org); err != nil {
			rows.Close()
			return 0, err
		}
		work = append(work, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range work {
		_, e := s.confirm(ctx, p.org, p.id, "", true, "")
		var message any
		if e != nil {
			message = e.Error()
		} else {
			n++
		}
		if _, e = s.pool.Exec(ctx, `UPDATE payment_intents SET verification_error=$2 WHERE id=$1`, p.id, message); e != nil {
			return n, e
		}
	}
	return n, nil
}

func (s *Service) recordObservation(ctx context.Context, org uuid.UUID, provider, reference string, result gateway.VerifyResult) error {
	payload, err := json.Marshal(result)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(payload)
	_, err = s.pool.Exec(ctx, `INSERT INTO finance_payment_observations(org_id,provider,reference,evidence_hash,payload) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, org, provider, reference, hex.EncodeToString(sum[:]), payload)
	return err
}
