package support

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/agents"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

func (s *Service) beginIdempotentAction(ctx context.Context, orgID, caseID, actor uuid.UUID, actionType, key string) (tx pgx.Tx, actionID uuid.UUID, replay *ActionResult, err error) {
	tx, err = s.pool.Begin(ctx)
	if err != nil {
		return nil, uuid.Nil, nil, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO support_actions (org_id,case_id,action_type,idempotency_key,created_by) VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING RETURNING id`, orgID, caseID, actionType, key, actor).Scan(&actionID)
	if errors.Is(err, pgx.ErrNoRows) {
		var result ActionResult
		if err := tx.QueryRow(ctx, `SELECT result FROM support_actions WHERE org_id=$1 AND action_type=$2 AND idempotency_key=$3`, orgID, actionType, key).Scan(&result); err != nil {
			tx.Rollback(ctx)
			return nil, uuid.Nil, nil, err
		}
		return tx, uuid.Nil, &result, nil
	}
	if err != nil {
		tx.Rollback(ctx)
		return nil, uuid.Nil, nil, err
	}
	return tx, actionID, nil, nil
}

// ReleaseReservation frees one stale authorization reservation. Fresh NAS
// accounting for the same slot is left untouched.
func (s *Service) ReleaseReservation(ctx context.Context, orgID, caseID, reservationID, actor uuid.UUID, role auth.Role, reason, key string) (ActionResult, error) {
	if !auth.CanWriteOrg(role) {
		return ActionResult{}, ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	key = strings.TrimSpace(key)
	if reservationID == uuid.Nil || reason == "" || key == "" {
		return ActionResult{}, ErrInvalidInput
	}
	tx, actionID, replay, err := s.beginIdempotentAction(ctx, orgID, caseID, actor, "release_reservation", key)
	if err != nil {
		return ActionResult{}, err
	}
	defer tx.Rollback(ctx)
	if replay != nil {
		return *replay, nil
	}

	var entitlementID uuid.UUID
	var status string
	if err := tx.QueryRow(ctx, `
		SELECT r.entitlement_id, r.status
		FROM authorization_session_reservations r
		WHERE r.id=$1 AND r.org_id=$2
	`, reservationID, orgID).Scan(&entitlementID, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ActionResult{}, ErrNotFound
		}
		return ActionResult{}, err
	}
	if err := validateCaseEntitlement(ctx, tx, orgID, caseID, entitlementID); err != nil {
		return ActionResult{}, err
	}

	staleSecs := int(s.staleAfter.Seconds())
	if staleSecs <= 0 {
		staleSecs = 240
	}
	freshSecs := int(s.freshAfter.Seconds())
	if freshSecs <= 0 {
		freshSecs = 150
	}
	var released uuid.UUID
	err = tx.QueryRow(ctx, `
		UPDATE authorization_session_reservations r
		SET status='released', released_at=clock_timestamp(), release_reason='support_stale_slot'
		WHERE r.id=$1 AND r.org_id=$2 AND r.status IN ('pending','started')
		  AND (
		    (r.status='pending' AND r.expires_at<=clock_timestamp())
		    OR (
		      r.status='started'
		      AND r.last_seen_at < clock_timestamp() - make_interval(secs => $3)
		      AND NOT EXISTS (
		        SELECT 1 FROM radacct ra
		        WHERE ra.username=r.radius_username AND ra.acctstoptime IS NULL
		          AND COALESCE(ra.acctupdatetime, ra.acctstarttime) > clock_timestamp() - make_interval(secs => $4)
		          AND (r.acct_unique_id IS NULL OR ra.acctuniqueid=r.acct_unique_id)
		      )
		    )
		  )
		RETURNING r.id
	`, reservationID, orgID, staleSecs, freshSecs).Scan(&released)
	if errors.Is(err, pgx.ErrNoRows) {
		return ActionResult{}, ErrConflict
	}
	if err != nil {
		return ActionResult{}, err
	}

	result := ActionResult{Action: "release_reservation", EntitlementID: entitlementID, ReservationID: &released, Status: "released"}
	if err := recordEvent(ctx, tx, orgID, caseID, actor, "reservation.released", reason, map[string]any{
		"reservation_id": released, "entitlement_id": entitlementID, "before": status, "after": "released", "idempotency_key": key,
	}); err != nil {
		return ActionResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE support_actions SET result=$2::jsonb WHERE id=$1`, actionID, mustJSON(result)); err != nil {
		return ActionResult{}, err
	}
	return result, tx.Commit(ctx)
}

// TransferDevice moves a verified grant onto a new MAC using the existing
// takeover kick path. Credentials are not rotated or returned.
func (s *Service) TransferDevice(ctx context.Context, orgID, caseID, entitlementID, actor uuid.UUID, role auth.Role, newMAC, reason, key string) (ActionResult, error) {
	if !auth.CanWriteOrg(role) {
		return ActionResult{}, ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	key = strings.TrimSpace(key)
	mac := radiuswriter.NormalizeMAC(newMAC)
	if entitlementID == uuid.Nil || mac == "" || reason == "" || key == "" {
		return ActionResult{}, ErrInvalidInput
	}
	tx, actionID, replay, err := s.beginIdempotentAction(ctx, orgID, caseID, actor, "transfer_device", key)
	if err != nil {
		return ActionResult{}, err
	}
	defer tx.Rollback(ctx)
	if replay != nil {
		return *replay, nil
	}
	if err := validateCaseEntitlement(ctx, tx, orgID, caseID, entitlementID); err != nil {
		return ActionResult{}, err
	}

	var username, bound string
	var routerID *uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(NULLIF(sb.radius_username,''), e.radius_username, ''),
		       COALESCE(sb.mac_address::text, ''),
		       COALESCE(sb.nas_id, e.router_id)
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id=e.id
		WHERE e.id=$1 AND e.org_id=$2
		FOR UPDATE OF e
	`, entitlementID, orgID).Scan(&username, &bound, &routerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ActionResult{}, ErrNotFound
		}
		return ActionResult{}, err
	}
	oldMAC := radiuswriter.NormalizeMAC(bound)
	if oldMAC == mac {
		return ActionResult{}, ErrConflict
	}

	var oldSess, oldCalling string
	if username != "" {
		_ = tx.QueryRow(ctx, `
			SELECT acctsessionid, COALESCE(callingstationid,'')
			FROM radacct WHERE username=$1 AND acctstoptime IS NULL
			ORDER BY acctstarttime DESC LIMIT 1
		`, username).Scan(&oldSess, &oldCalling)
		if radiuswriter.NormalizeMAC(oldCalling) != "" {
			oldMAC = radiuswriter.NormalizeMAC(oldCalling)
		}
	}
	if err := agents.ClaimDevice(ctx, tx, entitlementID, mac, routerID, "takeover", oldMAC); err != nil {
		return ActionResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE session_bindings SET mac_address=$2::macaddr, updated_at=NOW() WHERE entitlement_id=$1`, entitlementID, mac); err != nil {
		return ActionResult{}, err
	}

	result := ActionResult{Action: "transfer_device", EntitlementID: entitlementID, Status: "queued", OldMAC: oldMAC, NewMAC: mac}
	if oldSess != "" && username != "" {
		payload := map[string]any{
			"entitlement_id":       entitlementID,
			"reason":               "takeover",
			"username":             username,
			"old_acct_session_id":  oldSess,
			"old_mac":              oldMAC,
			"new_mac":              mac,
			"preserve_entitlement": true,
		}
		var outboxID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO outbox (org_id,aggregate_type,aggregate_id,event_type,payload,next_attempt_at)
			VALUES ($1,'entitlement',$2,'coa_disconnect',$3::jsonb,NOW())
			RETURNING id
		`, orgID, entitlementID, mustJSON(payload)).Scan(&outboxID); err != nil {
			return ActionResult{}, err
		}
		result.OutboxID = &outboxID
		result.AcctUniqueID = oldSess
	} else {
		result.Status = "transferred"
	}
	if err := recordEvent(ctx, tx, orgID, caseID, actor, "device.transfer_queued", reason, map[string]any{
		"entitlement_id": entitlementID, "old_mac": oldMAC, "new_mac": mac,
		"outbox_id": result.OutboxID, "before": oldMAC, "after": mac, "idempotency_key": key,
	}); err != nil {
		return ActionResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE support_actions SET result=$2::jsonb WHERE id=$1`, actionID, mustJSON(result)); err != nil {
		return ActionResult{}, err
	}
	return result, tx.Commit(ctx)
}

// RetryDelivery re-sends already-authorized access instructions for the same
// entitlement and payment. It does not charge, issue a voucher, or rotate
// credentials. The SMS body never includes passwords, codes, or restore tokens.
func (s *Service) RetryDelivery(ctx context.Context, orgID, caseID, entitlementID, actor uuid.UUID, role auth.Role, reason, key string) (ActionResult, error) {
	if !auth.CanWriteOrg(role) {
		return ActionResult{}, ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	key = strings.TrimSpace(key)
	if entitlementID == uuid.Nil || reason == "" || key == "" {
		return ActionResult{}, ErrInvalidInput
	}
	tx, actionID, replay, err := s.beginIdempotentAction(ctx, orgID, caseID, actor, "retry_delivery", key)
	if err != nil {
		return ActionResult{}, err
	}
	defer tx.Rollback(ctx)
	if replay != nil {
		return *replay, nil
	}
	if err := validateCaseEntitlement(ctx, tx, orgID, caseID, entitlementID); err != nil {
		return ActionResult{}, err
	}

	var phone, slug *string
	var source, paymentStatus string
	var username *string
	var paymentID *uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT e.phone, e.source, e.payment_intent_id, e.radius_username, r.portal_slug,
		       COALESCE(pi.status, '')
		FROM entitlements e
		LEFT JOIN routers r ON r.id=e.router_id
		LEFT JOIN payment_intents pi ON pi.id=e.payment_intent_id
		WHERE e.id=$1 AND e.org_id=$2
	`, entitlementID, orgID).Scan(&phone, &source, &paymentID, &username, &slug, &paymentStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return ActionResult{}, ErrNotFound
	}
	if err != nil {
		return ActionResult{}, err
	}
	if source == "payment" && paymentStatus != "" && paymentStatus != "paid" && paymentStatus != "fulfilled" && paymentStatus != "fulfillment_pending" {
		return ActionResult{}, ErrConflict
	}
	var provisioned bool
	if username != nil && *username != "" {
		_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM radcheck WHERE username=$1 AND attribute='Cleartext-Password')`, *username).Scan(&provisioned)
	}
	if !provisioned {
		return ActionResult{}, ErrConflict
	}

	result := ActionResult{Action: "retry_delivery", EntitlementID: entitlementID, Status: "queued", DeliveryChannel: "none"}
	if phone != nil && strings.TrimSpace(*phone) != "" && s.portalBase != "" && slug != nil && *slug != "" {
		body := fmt.Sprintf("Syntropy: your paid access is still valid. Reconnect at %s/p/%s", s.portalBase, *slug)
		var outboxID uuid.UUID
		agg := entitlementID
		if paymentID != nil {
			agg = *paymentID
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO outbox (org_id,aggregate_type,aggregate_id,event_type,payload)
			VALUES ($1,'entitlement',$2,'send_sms',$3::jsonb)
			RETURNING id
		`, orgID, agg, mustJSON(map[string]string{
			"phone": strings.TrimSpace(*phone), "event_type": "delivery_retry", "body": body,
		})).Scan(&outboxID); err != nil {
			return ActionResult{}, err
		}
		result.OutboxID = &outboxID
		result.DeliveryChannel = "sms"
	} else {
		result.Status = "no_phone"
	}
	if err := recordEvent(ctx, tx, orgID, caseID, actor, "delivery.retry_queued", reason, map[string]any{
		"entitlement_id": entitlementID, "channel": result.DeliveryChannel, "status": result.Status,
		"outbox_id": result.OutboxID, "idempotency_key": key,
	}); err != nil {
		return ActionResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE support_actions SET result=$2::jsonb WHERE id=$1`, actionID, mustJSON(result)); err != nil {
		return ActionResult{}, err
	}
	return result, tx.Commit(ctx)
}
