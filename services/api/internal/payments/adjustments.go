package payments

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/gateway"
)

// AcceptAdjustment acknowledges only after retaining the signed provider evidence.
// Processing may wait for the original payment to arrive (out-of-order delivery).
func (s *Service) AcceptAdjustment(ctx context.Context, org uuid.UUID, provider string, event gateway.WebhookEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(event.Raw)
	_, err = s.pool.Exec(ctx, `INSERT INTO finance_provider_events(org_id,provider,evidence_hash,event_type,reference,payload) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, org, provider, hex.EncodeToString(sum[:]), event.Kind, event.ProviderReference, payload)
	return err
}
func (s *Service) ProcessAdjustments(ctx context.Context, limit int) (int, error) {
	if limit < 1 || limit > 100 {
		limit = 30
	}
	rows, err := s.pool.Query(ctx, `SELECT id FROM finance_provider_events WHERE processed_at IS NULL ORDER BY last_attempt_at NULLS FIRST,received_at LIMIT $1`, limit)
	if err != nil {
		return 0, err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		if e := s.processAdjustment(ctx, id); e != nil {
			_, err = s.pool.Exec(ctx, `UPDATE finance_provider_events SET last_error=$2,last_attempt_at=now() WHERE id=$1`, id, e.Error())
			if err != nil {
				return n, err
			}
		} else {
			n++
		}
	}
	return n, nil
}
func (s *Service) processAdjustment(ctx context.Context, id uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var org uuid.UUID
	var provider string
	var raw []byte
	var received time.Time
	err = tx.QueryRow(ctx, `SELECT org_id,provider,payload,received_at FROM finance_provider_events WHERE id=$1 AND processed_at IS NULL FOR UPDATE SKIP LOCKED`, id).Scan(&org, &provider, &raw, &received)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var event gateway.WebhookEvent
	if err = json.Unmarshal(raw, &event); err != nil {
		return err
	}
	if event.Kind == "refund" && (event.Status == "pending" || event.Status == "processing" || event.Status == "failed") {
		_, err = tx.Exec(ctx, `UPDATE finance_provider_events SET processed_at=now(),last_error=NULL WHERE id=$1`, id)
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if event.Kind != "refund" || event.Status != "processed" || event.EventID == "" || event.AmountKobo <= 0 || event.Currency != "NGN" {
		return fmt.Errorf("provider evidence requires review: %s %s; no automatic financial reversal", event.Kind, event.Status)
	}
	var payment uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM payments WHERE org_id=$1 AND provider=$2 AND paystack_reference=$3 AND provider_account_id=$4 AND (environment=$5 OR environment='legacy') FOR UPDATE`, org, provider, event.ProviderReference, event.AccountID, event.Environment).Scan(&payment)
	if err != nil {
		return err
	}
	at := event.OccurredAt
	if at.IsZero() {
		at = received
	}
	if at.After(time.Now().Add(5 * time.Minute)) {
		return ErrInvalidInput
	}
	var existing int64
	err = tx.QueryRow(ctx, `SELECT amount_kobo FROM finance_refunds WHERE payment_id=$1 AND provider_refund_id=$2 AND kind='refund'`, payment, event.EventID).Scan(&existing)
	if err == nil {
		if existing != event.AmountKobo {
			return ErrConflict
		}
	} else if errors.Is(err, pgx.ErrNoRows) {
		_, err = tx.Exec(ctx, `INSERT INTO finance_refunds(org_id,payment_id,provider_refund_id,kind,amount_kobo,occurred_at,evidence) VALUES($1,$2,$3,'refund',$4,$5,$6)`, org, payment, event.EventID, event.AmountKobo, at, raw)
		if err != nil {
			return err
		}
	} else {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE finance_provider_events SET processed_at=now(),last_error=NULL WHERE id=$1`, id)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
