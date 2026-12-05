package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

var (
	// ErrTakeoverLimit: the code moved phones too often (60 s cooldown and the
	// org's hourly budget). Answered 429, never counted as guessing.
	ErrTakeoverLimit = errors.New("voucher takeover limit")
	// ErrAllDevicesBusy: every slot of a shared code has a phone online.
	ErrAllDevicesBusy = errors.New("all voucher devices online")
)

const (
	takeoverCooldown    = 60 * time.Second
	takeoverKickTimeout = 3 * time.Second
	// sessionLiveWindow matches the FreeRADIUS simultaneous-use window.
	sessionLiveWindow = "150 seconds"
)

func (s *Service) liveWindow() string {
	if s != nil && s.freshAfter > 0 {
		return fmt.Sprintf("%d seconds", int(s.freshAfter.Seconds()))
	}
	return sessionLiveWindow
}

// WithFreshAfter sets the live-session window used to decide whether a phone
// is still online during takeover.
func (s *Service) WithFreshAfter(d time.Duration) *Service {
	if d > 0 {
		s.freshAfter = d
	}
	return s
}

// ClaimDevice records a verified MAC as the current device of a grant.
func ClaimDevice(ctx context.Context, q execQuerier, entID uuid.UUID, mac string, routerID *uuid.UUID, reason, prevMAC string) error {
	return claimDevice(ctx, q, entID, mac, routerID, reason, prevMAC)
}

// takeoverKicker ends the old phone's session (outbox.TakeoverKicker).
type takeoverKicker interface {
	KickTakeover(ctx context.Context, orgID uuid.UUID, payload json.RawMessage) error
}

// WithTakeover turns on voucher takeover (SYNTROPY_VOUCHER_TAKEOVER): a new
// phone presenting a code bound to another phone moves the grant instead of
// being refused, and the old phone's session is kicked. Off by default.
func (s *Service) WithTakeover(enabled bool, k takeoverKicker) *Service {
	s.takeover = enabled
	s.kicker = k
	return s
}

type takeoverCandidate struct {
	id       uuid.UUID
	username string
	boundMAC string
	online   bool
	oldSess  string
	oldMAC   string
}

// takeoverGrant moves one of this voucher's live grants in routerID's site to mac.
// Called inside the redeem transaction (the voucher row is locked) after the
// MAC binding refused a plain resume.
func (s *Service) takeoverGrant(ctx context.Context, tx pgx.Tx, voucherID, orgID, routerID uuid.UUID, grouped, routerSlug, mac string) (RedeemResult, error) {
	var out RedeemResult
	deny := func(reason string, err error) (RedeemResult, error) {
		s.auditRedeemAttempt(ctx, &orgID, auditlog.OutcomeDenied, reason, grouped, routerSlug, mac, &voucherID)
		return out, err
	}
	newMAC := radiuswriter.NormalizeMAC(mac)
	if !s.takeover || newMAC == "" {
		return deny("VOUCHER_MAC_NOT_BOUND", ErrDeviceLocked)
	}
	var policy string
	var perHour int
	if err := tx.QueryRow(ctx, `
		SELECT voucher_device_policy, voucher_takeovers_per_hour FROM organizations WHERE id = $1
	`, orgID).Scan(&policy, &perHour); err != nil {
		return out, err
	}
	if policy != "takeover" {
		return deny("VOUCHER_MAC_NOT_BOUND", ErrDeviceLocked)
	}

	var lastAt *time.Time
	var lastHour int
	if err := tx.QueryRow(ctx, `
		SELECT max(d.released_at), count(*) FILTER (WHERE d.released_at > NOW() - interval '1 hour')
		FROM entitlement_devices d
		JOIN entitlements e ON e.id = d.entitlement_id
		WHERE e.source = 'voucher' AND e.source_id = $1 AND e.org_id = $2 AND d.released_reason = 'takeover'
	`, voucherID, orgID).Scan(&lastAt, &lastHour); err != nil {
		return out, err
	}
	if (lastAt != nil && time.Since(*lastAt) < takeoverCooldown) || lastHour >= perHour {
		return deny("VOUCHER_TAKEOVER_LIMIT", ErrTakeoverLimit)
	}

	cands, err := takeoverCandidates(ctx, tx, voucherID, orgID, routerID, s.liveWindow())
	if err != nil {
		return out, err
	}
	var pick *takeoverCandidate
	for i := range cands {
		if !cands[i].online {
			pick = &cands[i]
			break
		}
	}
	if pick == nil && len(cands) == 1 {
		pick = &cands[0] // the code's only phone: move it, kicking the old session
	}
	if pick == nil {
		if len(cands) == 0 {
			return deny("VOUCHER_MAC_NOT_BOUND", ErrDeviceLocked)
		}
		return deny("VOUCHER_ALL_DEVICES_ONLINE", ErrAllDevicesBusy)
	}

	if err := claimDevice(ctx, tx, pick.id, newMAC, &routerID, "takeover", pick.boundMAC); err != nil {
		return out, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE session_bindings SET mac_address = $2::macaddr, updated_at = NOW() WHERE entitlement_id = $1
	`, pick.id, newMAC); err != nil {
		return out, err
	}
	payload, _ := json.Marshal(map[string]string{
		"entitlement_id": pick.id.String(), "reason": "takeover", "username": pick.username,
		"old_acct_session_id": pick.oldSess, "old_mac": pick.oldMAC, "new_mac": newMAC,
	})
	var outboxID uuid.UUID
	if pick.oldSess != "" {
		// Delay the worker so the synchronous kick below normally wins.
		if err := tx.QueryRow(ctx, `
			INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload, next_attempt_at)
			VALUES ($1, 'entitlement', $2, 'coa_disconnect', $3, NOW() + interval '15 seconds')
			RETURNING id
		`, orgID, pick.id, payload).Scan(&outboxID); err != nil {
			return out, err
		}
	}

	out = RedeemResult{EntitlementID: pick.id, Username: pick.username, Restored: true}
	if out.Username == "" {
		out.Username = radiuswriter.LoginUsername("hotspot", "", grouped, pick.id)
	}
	_ = tx.QueryRow(ctx, `
		SELECT value FROM radcheck WHERE username = $1 AND attribute = 'Cleartext-Password' LIMIT 1
	`, out.Username).Scan(&out.Password)
	out.Ready = out.Password != ""
	auditRedeem(ctx, tx, orgID, voucherID, pick.id, routerSlug, mac, map[string]any{
		"resumed": true, "takeover": true, "previous_mac": maskMAC(pick.boundMAC), "kick": pick.oldSess != "",
	})
	if err := tx.Commit(ctx); err != nil {
		return RedeemResult{}, err
	}
	slog.Info("voucher takeover", "entitlement_id", pick.id, "kick", pick.oldSess != "", "component", "agents")

	if outboxID != uuid.Nil && s.kicker != nil {
		kctx, cancel := context.WithTimeout(ctx, takeoverKickTimeout)
		kerr := s.kicker.KickTakeover(kctx, orgID, payload)
		cancel()
		if kerr == nil {
			_, _ = s.pool.Exec(ctx, `
				UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'kicked by api'
				WHERE id = $1 AND status = 'pending'
			`, outboxID)
		} else {
			// Credentials still go back (D12); the worker retries the kick.
			slog.Warn("voucher takeover kick deferred to worker", "entitlement_id", pick.id, "error", kerr, "component", "agents")
		}
	}
	if out.Ready {
		s.bindSessionMAC(ctx, out.EntitlementID, mac)
		out.RestoreToken = s.issueRestore(ctx, out.EntitlementID)
	}
	return out, nil
}

// takeoverCandidates are this voucher's live grants in routerID's site, each with
// whether a phone is online on it now (an open session updated inside the
// simultaneous-use window).
func takeoverCandidates(ctx context.Context, tx pgx.Tx, voucherID, orgID, routerID uuid.UUID, liveWindow string) ([]takeoverCandidate, error) {
	if liveWindow == "" {
		liveWindow = sessionLiveWindow
	}
	rows, err := tx.Query(ctx, `
		SELECT e.id, e.status, e.source, e.expires_at, e.bytes_used, e.bytes_limit,
		       COALESCE(NULLIF(sb.radius_username, ''), e.radius_username, ''),
		       COALESCE(sb.mac_address::text, '')
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		WHERE e.source = 'voucher' AND e.source_id = $1 AND e.org_id = $2
		  AND e.router_id IN (`+siteRoutersSQL("$3", "$2")+`)
		ORDER BY e.starts_at ASC
		FOR UPDATE OF e
	`, voucherID, orgID, routerID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var out []takeoverCandidate
	for rows.Next() {
		var (
			c       takeoverCandidate
			status  string
			source  string
			expires time.Time
			used    int64
			limit   *int64
		)
		if err := rows.Scan(&c.id, &status, &source, &expires, &used, &limit, &c.username, &c.boundMAC); err != nil {
			rows.Close()
			return nil, err
		}
		if SessionStillValid(ResumeSnapshot{Status: status, Source: source, ExpiresAt: expires, BytesUsed: used, BytesLimit: limit}, now) {
			out = append(out, c)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].username == "" {
			continue
		}
		var sess, calling string
		var live bool
		err := tx.QueryRow(ctx, `
			SELECT acctsessionid, COALESCE(callingstationid, ''),
			       COALESCE(acctupdatetime, acctstarttime) > NOW() - $2::interval
			FROM radacct WHERE username = $1 AND acctstoptime IS NULL
			ORDER BY acctstarttime DESC LIMIT 1
		`, out[i].username, liveWindow).Scan(&sess, &calling, &live)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		out[i].online = live
		out[i].oldSess = sess
		out[i].oldMAC = radiuswriter.NormalizeMAC(calling)
		if out[i].oldMAC == "" {
			out[i].oldMAC = radiuswriter.NormalizeMAC(out[i].boundMAC)
		}
	}
	return out, nil
}

type execQuerier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// claimDevice makes mac the current device of a grant. A different current
// device is released with reason (takeover, restore) and points at its
// replacement. prevMAC records a binding that predates entitlement_devices.
func claimDevice(ctx context.Context, q execQuerier, entID uuid.UUID, mac string, routerID *uuid.UUID, reason, prevMAC string) error {
	mac = radiuswriter.NormalizeMAC(mac)
	if mac == "" {
		return nil
	}
	var curID uuid.UUID
	var curMAC string
	err := q.QueryRow(ctx, `
		SELECT id, mac::text FROM entitlement_devices
		WHERE entitlement_id = $1 AND released_at IS NULL FOR UPDATE
	`, entID).Scan(&curID, &curMAC)
	if errors.Is(err, pgx.ErrNoRows) {
		if prev := radiuswriter.NormalizeMAC(prevMAC); prev != "" && prev != mac {
			// Record the earlier phone so the takeover is in the history.
			if err := q.QueryRow(ctx, `
				INSERT INTO entitlement_devices (entitlement_id, mac, router_id)
				VALUES ($1, $2::macaddr, $3) RETURNING id, mac::text
			`, entID, prev, routerID).Scan(&curID, &curMAC); err != nil {
				return err
			}
			err = nil
		}
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if curID != uuid.Nil && radiuswriter.NormalizeMAC(curMAC) == mac {
		_, err := q.Exec(ctx, `
			UPDATE entitlement_devices SET last_seen_at = NOW(), router_id = COALESCE($2, router_id) WHERE id = $1
		`, curID, routerID)
		return err
	}
	if curID != uuid.Nil {
		if _, err := q.Exec(ctx, `
			UPDATE entitlement_devices SET released_at = NOW(), released_reason = $2 WHERE id = $1
		`, curID, reason); err != nil {
			return err
		}
	}
	var newID uuid.UUID
	if err := q.QueryRow(ctx, `
		INSERT INTO entitlement_devices (entitlement_id, mac, router_id) VALUES ($1, $2::macaddr, $3) RETURNING id
	`, entID, mac, routerID).Scan(&newID); err != nil {
		return err
	}
	if curID != uuid.Nil {
		_, err := q.Exec(ctx, `UPDATE entitlement_devices SET replaced_by = $2 WHERE id = $1`, curID, newID)
		return err
	}
	return nil
}

// DeviceRestored records that a restore token brought this grant to mac and,
// when takeover is on, kicks the session a different MAC still holds (same
// path as a takeover; the token is the proof of ownership, so no limits).
// Best effort: restore already answered the phone.
func (s *Service) DeviceRestored(ctx context.Context, entID uuid.UUID, mac string) {
	newMAC := radiuswriter.NormalizeMAC(mac)
	if newMAC == "" || s.pool == nil {
		return
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)
	var orgID uuid.UUID
	var username, bound string
	if err := tx.QueryRow(ctx, `
		SELECT e.org_id, COALESCE(NULLIF(sb.radius_username, ''), e.radius_username, ''), COALESCE(sb.mac_address::text, '')
		FROM entitlements e LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		WHERE e.id = $1 FOR UPDATE OF e
	`, entID).Scan(&orgID, &username, &bound); err != nil {
		return
	}
	var oldSess, oldCalling string
	if username != "" {
		rows, err := tx.Query(ctx, `
			SELECT acctsessionid, COALESCE(callingstationid, '') FROM radacct
			WHERE username = $1 AND acctstoptime IS NULL ORDER BY acctstarttime DESC
		`, username)
		if err != nil {
			return
		}
		for rows.Next() {
			var sess, calling string
			if rows.Scan(&sess, &calling) == nil && oldSess == "" &&
				radiuswriter.NormalizeMAC(calling) != "" && radiuswriter.NormalizeMAC(calling) != newMAC {
				oldSess, oldCalling = sess, radiuswriter.NormalizeMAC(calling)
			}
		}
		rows.Close()
	}
	prev := oldCalling
	if prev == "" {
		prev = bound
	}
	if err := claimDevice(ctx, tx, entID, newMAC, nil, "restore", prev); err != nil {
		slog.Warn("restore device record", "entitlement_id", entID, "error", err, "component", "agents")
		return
	}
	var outboxID uuid.UUID
	var payload json.RawMessage
	if s.takeover && oldSess != "" {
		// One kick per old session: a phone retrying restore must not queue more.
		var queued bool
		_ = tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM outbox WHERE aggregate_id = $1 AND event_type = 'coa_disconnect'
			  AND payload->>'reason' = 'takeover' AND payload->>'old_acct_session_id' = $2)
		`, entID, oldSess).Scan(&queued)
		if queued {
			oldSess = ""
		}
	}
	if s.takeover && oldSess != "" {
		payload, _ = json.Marshal(map[string]string{
			"entitlement_id": entID.String(), "reason": "takeover", "username": username,
			"old_acct_session_id": oldSess, "old_mac": oldCalling, "new_mac": newMAC,
		})
		if err := tx.QueryRow(ctx, `
			INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload, next_attempt_at)
			VALUES ($1, 'entitlement', $2, 'coa_disconnect', $3, NOW() + interval '15 seconds')
			RETURNING id
		`, orgID, entID, payload).Scan(&outboxID); err != nil {
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return
	}
	if outboxID == uuid.Nil || s.kicker == nil {
		return
	}
	slog.Info("restore moved device", "entitlement_id", entID, "kick", true, "component", "agents")
	kctx, cancel := context.WithTimeout(ctx, takeoverKickTimeout)
	defer cancel()
	if err := s.kicker.KickTakeover(kctx, orgID, payload); err == nil {
		_, _ = s.pool.Exec(ctx, `
			UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'kicked by api'
			WHERE id = $1 AND status = 'pending'
		`, outboxID)
	}
}

// siteRoutersSQL selects the ids of every router in the same org and site as
// the router bound to routerParam (site-scoped voucher roaming). Disabled
// routers stay in the set so a grant sold on one is still found; the portal
// itself refuses a disabled router before any of this runs.
func siteRoutersSQL(routerParam, orgParam string) string {
	return `SELECT sr.id FROM routers sr JOIN routers cur ON cur.site_id = sr.site_id AND cur.org_id = sr.org_id
		WHERE cur.id = ` + routerParam + ` AND sr.org_id = ` + orgParam
}
