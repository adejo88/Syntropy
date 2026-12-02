package radiuswriter

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/voucherhash"
)

// SocketProvisioner is optional RouterOS socket-mode provisioner.
type SocketProvisioner interface {
	ProvisionUser(ctx context.Context, targetIP, username, password, rate string, sessionTimeout int) error
}

// Provisioner writes FreeRADIUS SQL rows for hotspot/PPPoE entitlements.
type Provisioner struct {
	pool   *pgxpool.Pool
	socket SocketProvisioner
}

// NewProvisioner constructs a radiuswriter Provisioner.
func NewProvisioner(pool *pgxpool.Pool) *Provisioner {
	return &Provisioner{pool: pool}
}

// WithSocket attaches socket-mode adapter.
func (p *Provisioner) WithSocket(s SocketProvisioner) *Provisioner {
	p.socket = s
	return p
}

// provisionClosesIntent is false for the unpaid grace window. That grant
// stores the same payment_intent_id as the checkout. Closing the intent
// there makes the later payment record the money and skip the paid access.
// An empty source is the legacy scan that did not load the column; those
// rows are paid grants and still close the intent.
func provisionClosesIntent(source string) bool {
	return source != "grace"
}

// ProcessProvision claims and fulfills one outbox provision event.
func (p *Provisioner) ProcessProvision(ctx context.Context, outboxID, orgID, entitlementID uuid.UUID) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var (
		routerID   uuid.UUID
		snap       json.RawMessage
		status     string
		intentID   *uuid.UUID
		nasIdent   string
		hotspot    *string
		mode       string
		svcType    string
		wgIP       *string
		framedPool *string
		expiresAt  time.Time
		bytesLimit *int64
		phone      *string
		source     string
		presetUser *string
	)
	err = tx.QueryRow(ctx, `
		SELECT e.router_id, e.package_snapshot, e.status, e.payment_intent_id, e.service_type,
		       e.expires_at, e.bytes_limit, e.phone, e.source, e.radius_username,
		       r.nas_identifier, r.hotspot_login_base_url, r.enforcement_mode, r.wg_allowed_ip::text
		FROM entitlements e
		LEFT JOIN routers r ON r.id = e.router_id
		WHERE e.id = $1 AND e.org_id = $2
		FOR UPDATE OF e
	`, entitlementID, orgID).Scan(&routerID, &snap, &status, &intentID, &svcType, &expiresAt, &bytesLimit,
		&phone, &source, &presetUser, &nasIdent, &hotspot, &mode, &wgIP)
	if err != nil {
		err = tx.QueryRow(ctx, `
			SELECT e.router_id, e.package_snapshot, e.status, e.payment_intent_id, e.service_type,
			       e.expires_at, e.bytes_limit, e.phone, e.source,
			       r.nas_identifier, r.hotspot_login_base_url, r.enforcement_mode, r.wg_allowed_ip::text
			FROM entitlements e
			LEFT JOIN routers r ON r.id = e.router_id
			WHERE e.id = $1 AND e.org_id = $2
			FOR UPDATE OF e
		`, entitlementID, orgID).Scan(&routerID, &snap, &status, &intentID, &svcType, &expiresAt, &bytesLimit,
			&phone, &source, &nasIdent, &hotspot, &mode, &wgIP)
		if err != nil {
			return err
		}
	}
	if mode == "" {
		mode = "radius"
	}
	if svcType == "" {
		svcType = "hotspot"
	}
	if status == "active" {
		// Bug #7: verify radcheck credentials exist before short-circuiting.
		// If radcheck was wiped (e.g., by data-exhaust cleanup or router reboot),
		// an "active" entitlement with no RADIUS rows yields Access-Reject on login.
		checkUser := LoginUsername(svcType, "", "", entitlementID)
		if presetUser != nil {
			p := strings.TrimSpace(*presetUser)
			if strings.HasPrefix(p, "e_") || strings.HasPrefix(p, "p_") || strings.HasPrefix(p, "dev_") {
				checkUser = p
			}
		}
		var radcheckExists bool
		_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM radcheck WHERE username = $1 AND attribute = 'Cleartext-Password')`, checkUser).Scan(&radcheckExists)
		if radcheckExists {
			_, _ = tx.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW() WHERE id = $1`, outboxID)
			return tx.Commit(ctx)
		}
		// Fall through to full re-provision when radcheck is missing.
	}
	if status == "expired" || status == "revoked" {
		_, _ = tx.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = 'entitlement not provisionable' WHERE id = $1`, outboxID)
		return tx.Commit(ctx)
	}

	username := LoginUsername(svcType, "", "", entitlementID)
	if username == "" {
		return fmt.Errorf("entitlement %s missing identity", entitlementID)
	}
	// Keep a previously written e_/p_/dev_ name (idempotent reprovision).
	if presetUser != nil {
		p := strings.TrimSpace(*presetUser)
		if strings.HasPrefix(p, "e_") || strings.HasPrefix(p, "p_") || strings.HasPrefix(p, "dev_") {
			username = p
		}
	}
	if svcType == "pppoe" {
		_, _ = tx.Exec(ctx, `UPDATE entitlements SET pppoe_username = $2 WHERE id = $1`, entitlementID, username)
	}
	_, _ = tx.Exec(ctx, `UPDATE entitlements SET radius_username = $2 WHERE id = $1`, entitlementID, username)

	var password string
	// HP-17: registered devices authenticate by MAC — the shared per-router
	// MAC-auth password is stored in the entitlement snapshot at registration.
	if source == "device" {
		if pw, ok := snapshotDevicePassword(snap); ok {
			password = pw
		}
	}
	// AAA-03 (D3): the printed voucher code redeems a package; it is never the
	// AAA secret. A voucher entitlement gets the same random password as every
	// other source. Reuse what this username already has in radcheck so that a
	// re-provision (renewal, upgrade, radcheck wiped) cannot rotate credentials
	// the customer was already shown -- the code used to make that rotation
	// harmless by construction, and losing it means we have to be deliberate.
	if password == "" {
		var existing string
		_ = tx.QueryRow(ctx, `
			SELECT value FROM radcheck WHERE username = $1 AND attribute = 'Cleartext-Password' LIMIT 1
		`, username).Scan(&existing)
		password = existing
	}
	if password == "" {
		password, err = randomPassword(16)
		if err != nil {
			return err
		}
	}

	var m map[string]any
	_ = json.Unmarshal(snap, &m)
	duration := 3600
	if d, ok := m["duration_sec"].(float64); ok && d > 0 {
		duration = int(d)
	}
	rate := "1M/1M"
	if r, ok := m["rate_limit"].(string); ok && strings.TrimSpace(r) != "" {
		rate = r
	}
	shared := 1
	if s, ok := m["shared_users"].(float64); ok && s >= 1 {
		shared = int(s)
	}
	if fp, ok := m["framed_pool"].(string); ok && fp != "" {
		framedPool = &fp
	}
	// Prefer entitlement.bytes_limit; fall back to snapshot
	if bytesLimit == nil {
		if db, ok := m["data_bytes"].(float64); ok && db > 0 {
			v := int64(db)
			bytesLimit = &v
		}
	}

	// Always store Cleartext-Password for once-only portal/admin reveal (radius + socket).
	_, _ = tx.Exec(ctx, `DELETE FROM radcheck WHERE username = $1`, username)
	_, _ = tx.Exec(ctx, `DELETE FROM radreply WHERE username = $1`, username)
	_, err = tx.Exec(ctx, `INSERT INTO radcheck (username, attribute, op, value) VALUES ($1,'Cleartext-Password',':=',$2)`, username, password)
	if err != nil {
		return err
	}
	// Simultaneous-Use is enforced by FreeRADIUS when present in radcheck.
	_, _ = tx.Exec(ctx, `INSERT INTO radcheck (username, attribute, op, value) VALUES ($1,'Simultaneous-Use',':=',$2)`, username, strconv.Itoa(shared))
	// Absolute wall-clock end — prevents re-login after package time is exhausted.
	if attr, op, val, ok := BuildExpirationCheck(expiresAt); ok {
		_, _ = tx.Exec(ctx, `INSERT INTO radcheck (username, attribute, op, value) VALUES ($1,$2,$3,$4)`, username, attr, op, val)
	}
	// Bind the user to this NAS so a stolen password cannot auth on another org's router.
	// Voucher grants roam across every router of their site (same org, same
	// site); other sources stay pinned to the router they were sold on.
	if nasIdent != "" {
		op, value := "==", nasIdent
		if source == "voucher" {
			if o, v, ok := voucherNASCheck(ctx, tx, orgID, routerID, nasIdent); ok {
				op, value = o, v
			}
		}
		_, _ = tx.Exec(ctx, `INSERT INTO radcheck (username, attribute, op, value) VALUES ($1,'NAS-Identifier',$2,$3)`, username, op, value)
	}

	rateNorm := NormalizeMikrotikRate(rate)
	// Socket mode: provision via RouterOS API over WG; RADIUS path still writes radreply.
	if mode == "socket" && p.socket != nil {
		target := "10.66.0.2"
		if wgIP != nil && *wgIP != "" {
			target = strings.Split(*wgIP, "/")[0]
		}
		if err := p.socket.ProvisionUser(ctx, target, username, password, rateNorm, duration); err != nil {
			return fmt.Errorf("socket provision: %w", err)
		}
	}

	replies := BuildAccessReplyAttrs(AccessPolicy{
		EntitlementID: entitlementID.String(),
		DurationSec:   duration,
		RateLimit:     rateNorm,
		DataBytes:     bytesLimit,
		SharedUsers:   shared,
		ExpiresAt:     expiresAt,
	})
	if svcType == "pppoe" {
		replies = append(replies,
			[2]string{"Service-Type", "Framed-User"},
			[2]string{"Framed-Protocol", "PPP"},
		)
		if framedPool != nil && *framedPool != "" {
			replies = append(replies, [2]string{"Framed-Pool", *framedPool})
		}
	}
	for _, rv := range replies {
		if _, err := tx.Exec(ctx, `INSERT INTO radreply (username, attribute, op, value) VALUES ($1,$2,'=',$3)`, username, rv[0], rv[1]); err != nil {
			return err
		}
	}

	var nasID any
	if routerID != uuid.Nil {
		nasID = routerID
	}
	var coaIP any
	if wgIP != nil && *wgIP != "" {
		coaIP = strings.Split(*wgIP, "/")[0]
	}
	var mac any
	if intentID != nil {
		var macRaw *string
		_ = tx.QueryRow(ctx, `SELECT mac_address::text FROM payment_intents WHERE id = $1`, *intentID).Scan(&macRaw)
		if macRaw != nil {
			if n := NormalizeMAC(*macRaw); n != "" {
				mac = n
			}
		}
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO session_bindings (entitlement_id, nas_id, nas_identifier, radius_username, wg_coa_target_ip, mac_address, updated_at)
		VALUES ($1,$2,$3,$4,$5::inet,$6::macaddr,NOW())
		ON CONFLICT (entitlement_id) DO UPDATE SET
			radius_username = EXCLUDED.radius_username,
			nas_identifier = EXCLUDED.nas_identifier,
			nas_id = COALESCE(EXCLUDED.nas_id, session_bindings.nas_id),
			wg_coa_target_ip = COALESCE(EXCLUDED.wg_coa_target_ip, session_bindings.wg_coa_target_ip),
			mac_address = COALESCE(EXCLUDED.mac_address, session_bindings.mac_address),
			updated_at = NOW()
	`, entitlementID, nasID, nasIdent, username, coaIP, mac)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		UPDATE entitlements SET status = 'active', updated_at = NOW() WHERE id = $1
	`, entitlementID)
	if err != nil {
		return err
	}
	// Grace entitlements share the unpaid intent. Closing it here made the
	// later bank payment record the receipt and skip the paid grant.
	if intentID != nil && provisionClosesIntent(source) {
		_, err = tx.Exec(ctx, `
			UPDATE payment_intents SET status = 'fulfilled', updated_at = NOW() WHERE id = $1
		`, *intentID)
		if err != nil {
			return err
		}
	}

	// Store password only in radcheck (no app plaintext). Mark outbox done.
	_, err = tx.Exec(ctx, `
		UPDATE outbox SET status = 'done', processed_at = NOW(), last_error = NULL WHERE id = $1
	`, outboxID)
	if err != nil {
		return err
	}

	// Stash one-time reveal in a transient way: set credentials_delivered_at NULL still.
	// Portal hotspot_login endpoint can read radcheck (worker-owned table) once.
	_ = hotspot

	return tx.Commit(ctx)
}

// RevealResult is once-only access credentials (hotspot or PPPoE).
type RevealResult struct {
	Username    string
	Password    string
	Already     bool
	ServiceType string
	FramedPool  *string
	PPPoEUser   *string
}

// RevealHotspotLogin reads password from radcheck once and stamps credentials_delivered_at.
func (p *Provisioner) RevealHotspotLogin(ctx context.Context, entitlementID uuid.UUID) (username, password string, already bool, err error) {
	res, err := p.RevealCredentials(ctx, entitlementID)
	if err != nil {
		return "", "", false, err
	}
	return res.Username, res.Password, res.Already, nil
}

// RevealCredentials once-only reveal for hotspot (e_*) or PPPoE (p_*).
func (p *Provisioner) RevealCredentials(ctx context.Context, entitlementID uuid.UUID) (RevealResult, error) {
	var out RevealResult
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)

	var delivered *time.Time
	var pppoeUser *string
	var snap json.RawMessage
	err = tx.QueryRow(ctx, `
		SELECT sb.radius_username, e.credentials_delivered_at, e.service_type, e.pppoe_username, e.package_snapshot
		FROM session_bindings sb
		JOIN entitlements e ON e.id = sb.entitlement_id
		WHERE sb.entitlement_id = $1
		FOR UPDATE OF e
	`, entitlementID).Scan(&out.Username, &delivered, &out.ServiceType, &pppoeUser, &snap)
	if err != nil {
		return out, err
	}
	out.PPPoEUser = pppoeUser
	if out.ServiceType == "" {
		out.ServiceType = "hotspot"
	}
	var m map[string]any
	_ = json.Unmarshal(snap, &m)
	if fp, ok := m["framed_pool"].(string); ok && fp != "" {
		out.FramedPool = &fp
	}
	if delivered != nil && time.Since(*delivered) > 15*time.Minute {
		out.Already = true
		return out, tx.Commit(ctx)
	}
	err = tx.QueryRow(ctx, `
		SELECT value FROM radcheck WHERE username = $1 AND attribute = 'Cleartext-Password' LIMIT 1
	`, out.Username).Scan(&out.Password)
	if err != nil {
		return out, err
	}
	if delivered == nil {
		_, err = tx.Exec(ctx, `UPDATE entitlements SET credentials_delivered_at = NOW() WHERE id = $1`, entitlementID)
		if err != nil {
			return out, err
		}
	} else {
		out.Already = true
	}
	if err := tx.Commit(ctx); err != nil {
		return out, err
	}
	return out, nil
}

// VoucherProofOK is true when the submitted code hashes to the voucher that
// bought this entitlement. Every redemption of a shared code is its own grant,
// so match on source_id, not on the voucher's last redeemed_entitlement_id.
//
// codes is the per-org keyed hasher (AAA-04 / D4). Both digest forms are
// matched because rows issued before the migration still hold a bare sha256.
func VoucherProofOK(ctx context.Context, pool *pgxpool.Pool, codes *voucherhash.Hasher, entitlementID uuid.UUID, raw string) bool {
	code := NormalizeVoucherCode(raw)
	if code == "" || pool == nil {
		return false
	}
	var orgID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT org_id FROM entitlements WHERE id = $1`, entitlementID).Scan(&orgID); err != nil {
		return false
	}
	keyed := voucherhash.LegacyHash(code)
	if codes != nil {
		h, err := codes.CodeHash(orgID, code)
		if err != nil {
			return false
		}
		keyed = h
	}
	var n int
	err := pool.QueryRow(ctx, `
		SELECT 1 FROM vouchers v
		JOIN entitlements e ON e.org_id = v.org_id
		     AND ((e.source = 'voucher' AND e.source_id = v.id) OR e.id = v.redeemed_entitlement_id)
		WHERE e.id = $1 AND v.org_id = $2
		  AND v.code_hash IN ($3, $4)
		  AND e.status IN ('active','grace') AND e.expires_at > NOW()
		LIMIT 1
	`, entitlementID, orgID, keyed, voucherhash.LegacyHash(code)).Scan(&n)
	return err == nil && n == 1
}

// snapshotDevicePassword extracts the per-router MAC-auth password from a
// source='device' entitlement snapshot.
func snapshotDevicePassword(snap json.RawMessage) (string, bool) {
	var m map[string]any
	if json.Unmarshal(snap, &m) != nil {
		return "", false
	}
	raw, _ := m["mac_auth_password"].(string)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	return raw, true
}

func randomPassword(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b)[:n], nil
}
