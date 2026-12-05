package support

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/agents"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

type voucherMinter interface {
	InsertLinkedReplacement(ctx context.Context, tx pgx.Tx, orgID, originalID, actor uuid.UUID) (agents.IssuedReplacement, error)
}

func (s *Service) WithVouchers(v voucherMinter) *Service {
	s.vouchers = v
	return s
}

type ApprovalEvidence struct {
	ID          uuid.UUID       `json:"id"`
	ActionType  string          `json:"action_type"`
	Status      string          `json:"status"`
	Reason      string          `json:"reason"`
	RequestedBy *uuid.UUID      `json:"requested_by,omitempty"`
	DecidedBy   *uuid.UUID      `json:"decided_by,omitempty"`
	Payload     json.RawMessage `json:"payload"`
	CreatedAt   string          `json:"created_at"`
}

type RefundEvidence struct {
	ID              uuid.UUID  `json:"id"`
	PaymentID       *uuid.UUID `json:"payment_id,omitempty"`
	PaymentIntentID *uuid.UUID `json:"payment_intent_id,omitempty"`
	AmountKobo      int64      `json:"amount_kobo"`
	Currency        string     `json:"currency"`
	Status          string     `json:"status"`
	Reason          string     `json:"reason"`
	CreatedAt       string     `json:"created_at"`
}

func (s *Service) queueApproval(ctx context.Context, tx pgx.Tx, orgID, caseID, actionID, actor uuid.UUID, actionType, reason string, payload map[string]any) (ActionResult, error) {
	var approvalID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO support_approvals (org_id,case_id,action_id,action_type,payload,reason,requested_by)
		VALUES ($1,$2,$3,$4,$5::jsonb,$6,$7) RETURNING id
	`, orgID, caseID, actionID, actionType, mustJSON(payload), reason, actor).Scan(&approvalID); err != nil {
		return ActionResult{}, err
	}
	result := ActionResult{Action: actionType, Status: "pending_approval", ApprovalID: &approvalID}
	if eid, ok := payload["entitlement_id"].(uuid.UUID); ok {
		result.EntitlementID = eid
	}
	if err := recordEvent(ctx, tx, orgID, caseID, actor, actionType+".pending_approval", reason, map[string]any{
		"approval_id": approvalID, "action_type": actionType, "payload": payload, "idempotency_key": payload["idempotency_key"],
	}); err != nil {
		return ActionResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE support_actions SET result=$2::jsonb WHERE id=$1`, actionID, mustJSON(result)); err != nil {
		return ActionResult{}, err
	}
	return result, tx.Commit(ctx)
}

// ReplaceVoucher voids an unused or unused-in-practice voucher and issues a
// linked replacement of the same package. Material usage is a conflict; use
// credit or a refund request instead. The plaintext code never enters evidence.
func (s *Service) ReplaceVoucher(ctx context.Context, orgID, caseID, voucherID, actor uuid.UUID, role auth.Role, reason, key string) (ActionResult, error) {
	if role != auth.RoleOwner {
		return ActionResult{}, ErrForbidden
	}
	reason, key = strings.TrimSpace(reason), strings.TrimSpace(key)
	if voucherID == uuid.Nil || reason == "" || key == "" {
		return ActionResult{}, ErrInvalidInput
	}
	if s.vouchers == nil {
		return ActionResult{}, ErrConflict
	}
	tx, actionID, replay, err := s.beginIdempotentAction(ctx, orgID, caseID, actor, "replace_voucher", key)
	if err != nil {
		return ActionResult{}, err
	}
	defer tx.Rollback(ctx)
	if replay != nil {
		return *replay, nil
	}
	if err := validateCaseVoucher(ctx, tx, orgID, caseID, voucherID); err != nil {
		return ActionResult{}, err
	}

	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM vouchers WHERE id=$1 AND org_id=$2 FOR UPDATE`, voucherID, orgID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ActionResult{}, ErrNotFound
		}
		return ActionResult{}, err
	}
	if status == "void" {
		return ActionResult{}, ErrConflict
	}

	var used int64
	var open int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE((SELECT SUM(GREATEST(e.bytes_used, e.bytes_closed)) FROM entitlements e
		                 WHERE e.org_id=$2 AND e.source='voucher' AND e.source_id=$1),0),
		       COALESCE((SELECT COUNT(*) FROM radacct ra
		                 JOIN entitlements e ON e.radius_username=ra.username
		                 WHERE e.org_id=$2 AND e.source='voucher' AND e.source_id=$1 AND ra.acctstoptime IS NULL),0)
	`, voucherID, orgID).Scan(&used, &open); err != nil {
		return ActionResult{}, err
	}
	if status != "unused" && (used > 0 || open > 0) {
		return ActionResult{}, ErrConflict
	}

	policy, err := loadPolicy(ctx, tx, orgID)
	if err != nil {
		return ActionResult{}, err
	}
	if policy.ReplacementDualApproval {
		return s.queueApproval(ctx, tx, orgID, caseID, actionID, actor, "replace_voucher", reason, map[string]any{
			"voucher_id": voucherID, "reason": reason, "idempotency_key": key,
		})
	}
	result, err := s.applyReplacement(ctx, tx, orgID, caseID, voucherID, actor, reason, key)
	if err != nil {
		return ActionResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE support_actions SET result=$2::jsonb WHERE id=$1`, actionID, mustJSON(result)); err != nil {
		return ActionResult{}, err
	}
	return result, tx.Commit(ctx)
}

func (s *Service) applyReplacement(ctx context.Context, tx pgx.Tx, orgID, caseID, voucherID, actor uuid.UUID, reason, key string) (ActionResult, error) {
	issued, err := s.vouchers.InsertLinkedReplacement(ctx, tx, orgID, voucherID, actor)
	if err != nil {
		return ActionResult{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE vouchers SET status='void', replaced_by_voucher_id=$3,
		       code_ciphertext=NULL, code_dek_wrapped=NULL, code_kms_key_id=NULL, code_key_version=NULL
		WHERE id=$1 AND org_id=$2 AND status IN ('unused','redeemed','expired')
	`, voucherID, orgID, issued.ID); err != nil {
		return ActionResult{}, err
	}

	grantRows, err := tx.Query(ctx, `
		SELECT id FROM entitlements
		WHERE org_id=$1 AND source='voucher' AND source_id=$2 AND status IN ('active','grace','pending_fulfillment','expired')
		FOR UPDATE
	`, orgID, voucherID)
	if err != nil {
		return ActionResult{}, err
	}
	var grants []uuid.UUID
	for grantRows.Next() {
		var id uuid.UUID
		if err := grantRows.Scan(&id); err != nil {
			grantRows.Close()
			return ActionResult{}, err
		}
		grants = append(grants, id)
	}
	grantRows.Close()
	if err := grantRows.Err(); err != nil {
		return ActionResult{}, err
	}
	for _, grant := range grants {
		if _, err := tx.Exec(ctx, `UPDATE entitlements SET status='revoked', updated_at=NOW() WHERE id=$1 AND org_id=$2`, grant, orgID); err != nil {
			return ActionResult{}, err
		}
		if err := queueOutbox(ctx, tx, orgID, grant, "coa_disconnect", map[string]any{
			"entitlement_id": grant, "reason": "support_replacement", "preserve_entitlement": false,
		}); err != nil {
			return ActionResult{}, err
		}
	}

	result := ActionResult{
		Action: "replace_voucher", Status: "issued",
		ReplacementVoucherID: &issued.ID, CodeHint: issued.CodeHint,
	}
	if err := recordEvent(ctx, tx, orgID, caseID, actor, "voucher.replaced", reason, map[string]any{
		"original_voucher_id": voucherID, "replacement_voucher_id": issued.ID, "code_hint": issued.CodeHint,
		"revoked_entitlements": grants, "before": "original preserved as void", "after": "linked unused replacement",
		"idempotency_key": key,
	}); err != nil {
		return ActionResult{}, err
	}
	return result, nil
}

// RequestRefund records a finance refund request against an existing payment.
// It never inserts finance_refunds or cuts access; provider evidence still posts money.
func (s *Service) RequestRefund(ctx context.Context, orgID, caseID, actor uuid.UUID, role auth.Role, paymentIntentID uuid.UUID, amountKobo int64, reason, key string) (ActionResult, error) {
	if role != auth.RoleOwner {
		return ActionResult{}, ErrForbidden
	}
	reason, key = strings.TrimSpace(reason), strings.TrimSpace(key)
	if paymentIntentID == uuid.Nil || amountKobo <= 0 || reason == "" || key == "" {
		return ActionResult{}, ErrInvalidInput
	}
	tx, actionID, replay, err := s.beginIdempotentAction(ctx, orgID, caseID, actor, "refund_request", key)
	if err != nil {
		return ActionResult{}, err
	}
	defer tx.Rollback(ctx)
	if replay != nil {
		return *replay, nil
	}

	var captured int64
	var paymentID *uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT pi.amount_kobo, p.id
		FROM payment_intents pi
		LEFT JOIN payments p ON p.intent_id=pi.id AND p.org_id=pi.org_id
		WHERE pi.id=$1 AND pi.org_id=$2
	`, paymentIntentID, orgID).Scan(&captured, &paymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ActionResult{}, ErrNotFound
	}
	if err != nil {
		return ActionResult{}, err
	}
	if amountKobo > captured {
		return ActionResult{}, ErrInvalidInput
	}
	var linked bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM support_cases c
			WHERE c.id=$2 AND c.org_id=$1 AND (
				c.payment_intent_id=$3
				OR EXISTS (SELECT 1 FROM entitlements e WHERE e.payment_intent_id=$3 AND e.org_id=$1
					AND (c.entitlement_id=e.id OR (c.voucher_id IS NOT NULL AND e.source='voucher' AND e.source_id=c.voucher_id)))
			)
		)
	`, orgID, caseID, paymentIntentID).Scan(&linked); err != nil {
		return ActionResult{}, err
	}
	if !linked {
		return ActionResult{}, ErrConflict
	}

	policy, err := loadPolicy(ctx, tx, orgID)
	if err != nil {
		return ActionResult{}, err
	}
	if amountKobo > policy.RefundDualAfterKobo {
		return s.queueApproval(ctx, tx, orgID, caseID, actionID, actor, "refund_request", reason, map[string]any{
			"payment_intent_id": paymentIntentID, "amount_kobo": amountKobo, "reason": reason, "idempotency_key": key,
		})
	}
	result, err := s.applyRefundRequest(ctx, tx, orgID, caseID, actor, paymentIntentID, paymentID, amountKobo, reason, key)
	if err != nil {
		return ActionResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE support_actions SET result=$2::jsonb WHERE id=$1`, actionID, mustJSON(result)); err != nil {
		return ActionResult{}, err
	}
	return result, tx.Commit(ctx)
}

func (s *Service) applyRefundRequest(ctx context.Context, tx pgx.Tx, orgID, caseID, actor, paymentIntentID uuid.UUID, paymentID *uuid.UUID, amountKobo int64, reason, key string) (ActionResult, error) {
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO support_refund_requests (org_id,case_id,payment_id,payment_intent_id,amount_kobo,reason,status,idempotency_key,requested_by)
		VALUES ($1,$2,$3,$4,$5,$6,'awaiting_provider',$7,$8)
		RETURNING id
	`, orgID, caseID, paymentID, paymentIntentID, amountKobo, reason, key, actor).Scan(&id); err != nil {
		return ActionResult{}, err
	}
	result := ActionResult{
		Action: "refund_request", Status: "awaiting_provider",
		RefundRequestID: &id, PaymentIntentID: &paymentIntentID, AmountKobo: amountKobo,
	}
	if err := recordEvent(ctx, tx, orgID, caseID, actor, "financial.refund_requested", reason, map[string]any{
		"refund_request_id": id, "payment_intent_id": paymentIntentID, "payment_id": paymentID,
		"amount_kobo": amountKobo, "status": "awaiting_provider", "idempotency_key": key,
		"posts_money": false,
	}); err != nil {
		return ActionResult{}, err
	}
	return result, nil
}

// Approve applies a pending dual-control request. The decider must be a
// different owner from the requester.
func (s *Service) Approve(ctx context.Context, orgID, caseID, approvalID, actor uuid.UUID, role auth.Role, reason, key string) (ActionResult, error) {
	if role != auth.RoleOwner {
		return ActionResult{}, ErrForbidden
	}
	reason, key = strings.TrimSpace(reason), strings.TrimSpace(key)
	if approvalID == uuid.Nil || reason == "" || key == "" {
		return ActionResult{}, ErrInvalidInput
	}
	tx, actionID, replay, err := s.beginIdempotentAction(ctx, orgID, caseID, actor, "approve", key)
	if err != nil {
		return ActionResult{}, err
	}
	defer tx.Rollback(ctx)
	if replay != nil {
		return *replay, nil
	}

	var status, actionType string
	var requestedBy *uuid.UUID
	var origAction uuid.UUID
	var payload json.RawMessage
	err = tx.QueryRow(ctx, `
		SELECT status, action_type, requested_by, COALESCE(action_id, '00000000-0000-0000-0000-000000000000'), payload
		FROM support_approvals WHERE id=$1 AND org_id=$2 AND case_id=$3 FOR UPDATE
	`, approvalID, orgID, caseID).Scan(&status, &actionType, &requestedBy, &origAction, &payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return ActionResult{}, ErrNotFound
	}
	if err != nil {
		return ActionResult{}, err
	}
	if status != "pending" {
		return ActionResult{}, ErrConflict
	}
	if requestedBy != nil && *requestedBy == actor {
		return ActionResult{}, ErrForbidden
	}

	var body map[string]any
	_ = json.Unmarshal(payload, &body)
	origReason, _ := body["reason"].(string)
	origKey, _ := body["idempotency_key"].(string)
	var result ActionResult
	switch actionType {
	case "credit":
		entitlementID, err := parseUUID(body["entitlement_id"])
		if err != nil {
			return ActionResult{}, ErrInvalidInput
		}
		kind, _ := body["kind"].(string)
		amount := int64From(body["amount"])
		result, err = s.applyCredit(ctx, tx, orgID, caseID, entitlementID, actor, kind, amount, origReason, origKey)
		if err != nil {
			return ActionResult{}, err
		}
	case "replace_voucher":
		voucherID, err := parseUUID(body["voucher_id"])
		if err != nil {
			return ActionResult{}, ErrInvalidInput
		}
		result, err = s.applyReplacement(ctx, tx, orgID, caseID, voucherID, actor, origReason, origKey)
		if err != nil {
			return ActionResult{}, err
		}
	case "refund_request":
		intentID, err := parseUUID(body["payment_intent_id"])
		if err != nil {
			return ActionResult{}, ErrInvalidInput
		}
		amount := int64From(body["amount_kobo"])
		var paymentID *uuid.UUID
		_ = tx.QueryRow(ctx, `SELECT id FROM payments WHERE intent_id=$1 AND org_id=$2`, intentID, orgID).Scan(&paymentID)
		result, err = s.applyRefundRequest(ctx, tx, orgID, caseID, actor, intentID, paymentID, amount, origReason, origKey)
		if err != nil {
			return ActionResult{}, err
		}
	default:
		return ActionResult{}, ErrInvalidInput
	}

	if _, err := tx.Exec(ctx, `
		UPDATE support_approvals SET status='approved', decided_by=$2, decided_at=clock_timestamp()
		WHERE id=$1
	`, approvalID, actor); err != nil {
		return ActionResult{}, err
	}
	if origAction != uuid.Nil {
		if _, err := tx.Exec(ctx, `UPDATE support_actions SET result=$2::jsonb WHERE id=$1`, origAction, mustJSON(result)); err != nil {
			return ActionResult{}, err
		}
	}
	if err := recordEvent(ctx, tx, orgID, caseID, actor, actionType+".approved", reason, map[string]any{
		"approval_id": approvalID, "action_type": actionType, "result": result, "idempotency_key": key,
	}); err != nil {
		return ActionResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE support_actions SET result=$2::jsonb WHERE id=$1`, actionID, mustJSON(result)); err != nil {
		return ActionResult{}, err
	}
	return result, tx.Commit(ctx)
}

func validateCaseVoucher(ctx context.Context, tx pgx.Tx, orgID, caseID, voucherID uuid.UUID) error {
	var valid bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM support_cases c
			WHERE c.id=$2 AND c.org_id=$1 AND (
				c.voucher_id=$3
				OR EXISTS (SELECT 1 FROM entitlements e WHERE e.id=c.entitlement_id AND e.source='voucher' AND e.source_id=$3)
			)
		)
	`, orgID, caseID, voucherID).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return ErrConflict
	}
	return nil
}

func parseUUID(v any) (uuid.UUID, error) {
	switch t := v.(type) {
	case uuid.UUID:
		return t, nil
	case string:
		return uuid.Parse(t)
	default:
		return uuid.Nil, ErrInvalidInput
	}
}

func int64From(v any) int64 {
	switch t := v.(type) {
	case int64:
		return t
	case float64:
		return int64(t)
	case json.Number:
		n, _ := t.Int64()
		return n
	case int:
		return int64(t)
	default:
		return 0
	}
}
