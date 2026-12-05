package support

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
)

// ObserveOutboxOutcome records the terminal ACK/NAK/failure of a support-queued
// outbox job onto the matching support_actions row and case timeline. Raw
// payloads, credentials, and error strings never enter case evidence.
func ObserveOutboxOutcome(ctx context.Context, pool *pgxpool.Pool, outboxID uuid.UUID) {
	if pool == nil || outboxID == uuid.Nil {
		return
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)

	var orgID uuid.UUID
	var status, lastError, eventType string
	err = tx.QueryRow(ctx, `
		SELECT org_id, status, COALESCE(last_error, ''), event_type
		FROM outbox WHERE id=$1 FOR UPDATE
	`, outboxID).Scan(&orgID, &status, &lastError, &eventType)
	if err != nil {
		return
	}
	if status != "done" && status != "dead" {
		return
	}

	var actionID uuid.UUID
	var caseID, actor *uuid.UUID
	var raw json.RawMessage
	err = tx.QueryRow(ctx, `
		SELECT id, case_id, created_by, result
		FROM support_actions
		WHERE result->>'outbox_id'=$1
		FOR UPDATE
	`, outboxID.String()).Scan(&actionID, &caseID, &actor, &raw)
	if errors.Is(err, pgx.ErrNoRows) || err != nil {
		return
	}

	var result map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &result)
	}
	if result == nil {
		result = map[string]any{}
	}
	if existing, _ := result["outcome"].(string); strings.TrimSpace(existing) != "" {
		return
	}

	outcome := classifyOutboxOutcome(status, lastError)
	acctUnique, _ := result["acct_unique_id"].(string)
	observedStop := false
	if acctUnique != "" {
		_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM radacct WHERE acctuniqueid=$1 AND acctstoptime IS NOT NULL)`, acctUnique).Scan(&observedStop)
	}
	result["outcome"] = outcome
	result["observed_stop"] = observedStop
	result["outbox_status"] = status
	updated, _ := json.Marshal(result)
	if _, err := tx.Exec(ctx, `UPDATE support_actions SET result=$2::jsonb WHERE id=$1`, actionID, updated); err != nil {
		return
	}

	eventName := observedEventName(result, eventType)
	meta := map[string]any{
		"outbox_id":     outboxID,
		"outcome":       outcome,
		"observed_stop": observedStop,
		"outbox_status": status,
		"action_id":     actionID,
		"idempotent":    true,
	}
	if caseID != nil {
		actorID := uuid.Nil
		if actor != nil {
			actorID = *actor
		}
		if err := recordObservedEvent(ctx, tx, orgID, *caseID, actorID, eventName, meta); err != nil {
			return
		}
	}
	_ = tx.Commit(ctx)
}

func classifyOutboxOutcome(status, lastError string) string {
	if status == "dead" {
		cls := outboxFailureClass(lastError)
		if cls == "" {
			return "failed"
		}
		return cls
	}
	cls := outboxFailureClass(lastError)
	lower := strings.ToLower(lastError)
	switch {
	case cls == "nak":
		return "nak"
	case strings.Contains(lower, "ack"), lastError == "", strings.Contains(lower, "already closed"),
		strings.Contains(lower, "kicked"), strings.Contains(lower, "noop"), strings.Contains(lower, "terminal"):
		return "acked"
	case cls != "":
		return cls
	default:
		return "completed"
	}
}

func observedEventName(result map[string]any, eventType string) string {
	action, _ := result["action"].(string)
	switch {
	case action == "retry_provision" || eventType == "provision":
		return "provision.retry_observed"
	case action == "retry_delivery" || eventType == "send_sms":
		return "delivery.retry_observed"
	case action == "transfer_device":
		return "device.transfer_observed"
	default:
		return "session.disconnect_observed"
	}
}

func recordObservedEvent(ctx context.Context, tx pgx.Tx, orgID, caseID, actor uuid.UUID, eventType string, metadata map[string]any) error {
	raw, _ := json.Marshal(metadata)
	var actorArg any
	if actor != uuid.Nil {
		actorArg = actor
	}
	if _, err := tx.Exec(ctx, `INSERT INTO support_case_events (org_id,case_id,event_type,reason,metadata,actor_user_id) VALUES ($1,$2,$3,'',$4::jsonb,$5)`, orgID, caseID, eventType, raw, actorArg); err != nil {
		return err
	}
	evt := auditlog.Event{
		OrgID:      &orgID,
		ActorType:  auditlog.ActorSystem,
		Action:     "support." + eventType,
		EntityType: "support_case",
		EntityID:   &caseID,
		Metadata:   metadata,
	}
	if actor != uuid.Nil {
		evt.ActorUserID = &actor
		evt.ActorType = auditlog.ActorUser
	}
	return auditlog.Record(ctx, tx, evt)
}
