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
	// The ledger trigger revokes the grant when the refunds cover the
	// capture. Delete the RADIUS password here as well: the disconnect job
	// can finish without reaching the router, and the password would keep
	// working until that job ran.
	if err = cutCoveredRefundAccess(ctx, tx, org, payment); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE finance_provider_events SET processed_at=now(),last_error=NULL WHERE id=$1`, id)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// cutCoveredRefundAccess marks the checkout refunded and removes hotspot
// credentials once refunds cover the captured amount. A partial refund does
// not call this. Rows the ledger trigger already revoked still lose their
// RADIUS password here.
func cutCoveredRefundAccess(ctx context.Context, tx pgx.Tx, orgID, paymentID uuid.UUID) error {
	var captured, refunded int64
	var intentID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT p.amount_kobo, p.intent_id, COALESCE((SELECT sum(r.amount_kobo) FROM finance_refunds r WHERE r.payment_id=p.id),0)
		FROM payments p WHERE p.id=$1 AND p.org_id=$2
	`, paymentID, orgID).Scan(&captured, &intentID, &refunded)
	if err != nil {
		return err
	}
	if !RefundCutsAccess(refunded, captured) {
		return nil
	}
	if _, err = tx.Exec(ctx, `UPDATE payment_intents SET status='refunded', updated_at=now() WHERE id=$1 AND org_id=$2`, intentID, orgID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `
		UPDATE vouchers SET status='void'
		WHERE org_id=$1 AND status='unused'
		  AND id=(SELECT voucher_id FROM payment_intents WHERE id=$2 AND org_id=$1)
	`, orgID, intentID); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `
		SELECT e.id, COALESCE(NULLIF(e.radius_username, ''), NULLIF(sb.radius_username, ''), '')
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		WHERE e.org_id = $1
		  AND e.status IN ('active', 'pending_fulfillment', 'grace', 'revoked')
		  AND (
		    e.payment_intent_id = $2
		    OR (e.source = 'voucher' AND e.source_id = (SELECT voucher_id FROM payment_intents WHERE id = $2 AND org_id = $1))
		  )
		FOR UPDATE OF e
	`, orgID, intentID)
	if err != nil {
		return err
	}
	type grant struct {
		id   uuid.UUID
		user string
	}
	var grants []grant
	for rows.Next() {
		var g grant
		if err = rows.Scan(&g.id, &g.user); err != nil {
			rows.Close()
			return err
		}
		grants = append(grants, g)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, g := range grants {
		tag, err := tx.Exec(ctx, `
			UPDATE entitlements SET status='revoked', updated_at=now()
			WHERE id=$1 AND org_id=$2 AND status IN ('active','pending_fulfillment','grace')
		`, g.id, orgID)
		if err != nil {
			return err
		}
		wiped := false
		if g.user != "" {
			del, err := tx.Exec(ctx, `DELETE FROM radcheck WHERE username=$1`, g.user)
			if err != nil {
				return err
			}
			reply, err := tx.Exec(ctx, `DELETE FROM radreply WHERE username=$1`, g.user)
			if err != nil {
				return err
			}
			wiped = del.RowsAffected()+reply.RowsAffected() > 0
		}
		if tag.RowsAffected() == 0 && !wiped {
			continue
		}
		payload, _ := json.Marshal(map[string]string{
			"entitlement_id": g.id.String(),
			"reason":         "full_refund",
		})
		if _, err = tx.Exec(ctx, `
			INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
			VALUES ($1, 'entitlement', $2, 'coa_disconnect', $3)
		`, orgID, g.id, payload); err != nil {
			return err
		}
	}
	return nil
}
