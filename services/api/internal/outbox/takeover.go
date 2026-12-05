package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

// CoAReasonTakeover moves a voucher grant to a new phone. It keeps radcheck and
// the entitlement: only the old phone's session is ended, so the new phone can
// log in with the same credentials. Explicit admin session kicks use the same
// preservation rule through preserve_entitlement.
const CoAReasonTakeover = "takeover"

// takeoverStaleAfter matches the FreeRADIUS simultaneous-use window: a row
// with no interim for this long is a ghost the router already dropped.
const takeoverStaleAfter = 150 * time.Second

// TakeoverPayload is the coa_disconnect payload for reason=takeover.
type TakeoverPayload struct {
	EntitlementID    string `json:"entitlement_id"`
	Reason           string `json:"reason"`
	Username         string `json:"username"`
	OldAcctSessionID string `json:"old_acct_session_id,omitempty"`
	OldMAC           string `json:"old_mac,omitempty"`
	NewMAC           string `json:"new_mac,omitempty"`
}

type coaSender interface {
	SendCoA(ctx context.Context, req fleet.CoARequest) (fleet.CoAResponse, error)
}

type sessionRemover interface {
	HotspotDisconnectFallback(ctx context.Context, orgID, routerID uuid.UUID, username string) (fleet.PushOutcome, error)
}

// TakeoverKicker ends the old phone's session after a voucher takeover. The
// API calls it synchronously (short timeout) before returning credentials;
// the worker retries it from the outbox through the same code.
type TakeoverKicker struct {
	pool       *pgxpool.Pool
	coa        coaSender
	ros        sessionRemover
	secret     func(ctx context.Context, host string) string
	staleAfter time.Duration
}

// TakeoverKicker builds the kicker on this runner's CoA and router-API planes.
func (r *Runner) TakeoverKicker() *TakeoverKicker {
	stale := r.acctFreshAfter
	if stale <= 0 {
		stale = takeoverStaleAfter
	}
	k := &TakeoverKicker{pool: r.pool, secret: r.secretForNAS, staleAfter: stale}
	if r.hub != nil {
		k.coa = r.hub
	}
	if r.fleet != nil {
		k.ros = r.fleet
	}
	return k
}

// KickTakeover is the API-facing entry point (agents.takeoverKicker).
func (k *TakeoverKicker) KickTakeover(ctx context.Context, orgID uuid.UUID, payload json.RawMessage) error {
	return k.Kick(ctx, orgID, payload)
}

func isTakeoverPayload(payload json.RawMessage) bool {
	var p struct {
		Reason string `json:"reason"`
	}
	return len(payload) > 0 && json.Unmarshal(payload, &p) == nil && p.Reason == CoAReasonTakeover
}

type takeoverSession struct {
	id      int64
	session string
	nasIP   string
	mac     string
	updated time.Time
}

// Kick ends the old phone's open session on the NAS that holds it. Returns
// nil when nothing of the old phone is open any more. It never touches
// radcheck, radreply or the entitlement, and never a session of the new MAC.
func (k *TakeoverKicker) Kick(ctx context.Context, orgID uuid.UUID, payload json.RawMessage) error {
	var p TakeoverPayload
	if err := json.Unmarshal(payload, &p); err != nil || p.Username == "" {
		return fmt.Errorf("takeover payload: %w", errors.Join(err, errors.New("username required")))
	}
	oldMAC, newMAC := radiuswriter.NormalizeMAC(p.OldMAC), radiuswriter.NormalizeMAC(p.NewMAC)
	rows, err := k.pool.Query(ctx, `
		SELECT radacctid, acctsessionid, host(nasipaddress), COALESCE(callingstationid, ''),
		       COALESCE(acctupdatetime, acctstarttime, NOW())
		FROM radacct WHERE username = $1 AND acctstoptime IS NULL
		ORDER BY acctstarttime DESC
	`, p.Username)
	if err != nil {
		return err
	}
	var old *takeoverSession
	newOnline := false
	for rows.Next() {
		var s takeoverSession
		if err := rows.Scan(&s.id, &s.session, &s.nasIP, &s.mac, &s.updated); err != nil {
			rows.Close()
			return err
		}
		mac := radiuswriter.NormalizeMAC(s.mac)
		isNew := newMAC != "" && mac == newMAC
		if isNew {
			newOnline = true
			continue
		}
		matches := (p.OldAcctSessionID != "" && s.session == p.OldAcctSessionID) ||
			(p.OldAcctSessionID == "" && oldMAC != "" && mac == oldMAC)
		if matches && old == nil {
			cp := s
			old = &cp
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if old == nil {
		return nil
	}

	// radacct has no NAS-Identifier column; the NAS address is the router's
	// tunnel IP, which is also where CoA goes.
	var routerID uuid.UUID
	var nasID string
	_ = k.pool.QueryRow(ctx, `
		SELECT id, COALESCE(nas_identifier, '') FROM routers
		WHERE host(wg_allowed_ip) = $1 AND org_id = $2
	`, old.nasIP, orgID).Scan(&routerID, &nasID)
	target := strings.TrimSpace(old.nasIP)
	if routerID == uuid.Nil {
		target = "" // never send CoA to an address that is not this org's router
	}

	kicked, how := false, ""
	if k.coa != nil && target != "" {
		secret := ""
		if k.secret != nil {
			secret = k.secret(ctx, target)
		}
		resp, err := k.coa.SendCoA(ctx, fleet.CoARequest{
			TargetIP: target, NasIdentifier: nasID, AcctSessionID: old.session,
			Username: p.Username, Action: "disconnect", Secret: secret, Port: 3799,
		})
		kicked, how = err == nil && resp.Accepted, "coa"
	}
	// The router-API remove is by username. It is safe only while the new
	// phone has no session of its own, or it would kick the new phone too.
	if !kicked && !newOnline && k.ros != nil && routerID != uuid.Nil {
		out, err := k.ros.HotspotDisconnectFallback(ctx, orgID, routerID, p.Username)
		kicked, how = err == nil && out.Applied, "router_api"
	}
	window := k.staleAfter
	if window <= 0 {
		window = takeoverStaleAfter
	}
	stale := time.Since(old.updated) > window
	if kicked || stale {
		if _, err := k.pool.Exec(ctx, `
			UPDATE radacct SET acctstoptime = NOW(), acctterminatecause = 'Admin-Reset'
			WHERE radacctid = $1 AND acctstoptime IS NULL
		`, old.id); err != nil {
			return err
		}
	}
	slog.Info("voucher takeover kick", "entitlement_id", p.EntitlementID, "kicked", kicked, "via", how,
		"stale", stale, "new_online", newOnline, "component", "takeover")
	if kicked || stale {
		return nil
	}
	return errors.New("takeover: old session still open")
}
