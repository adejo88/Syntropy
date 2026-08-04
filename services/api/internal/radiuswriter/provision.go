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
	)
	err = tx.QueryRow(ctx, `
		SELECT e.router_id, e.package_snapshot, e.status, e.payment_intent_id, e.service_type,
		       r.nas_identifier, r.hotspot_login_base_url, r.enforcement_mode, r.wg_allowed_ip::text
		FROM entitlements e
		LEFT JOIN routers r ON r.id = e.router_id
		WHERE e.id = $1 AND e.org_id = $2
		FOR UPDATE OF e
	`, entitlementID, orgID).Scan(&routerID, &snap, &status, &intentID, &svcType, &nasIdent, &hotspot, &mode, &wgIP)
	if err != nil {
		return err
	}
	if mode == "" {
		mode = "radius"
	}
	if svcType == "" {
		svcType = "hotspot"
	}
	if status == "active" {
		_, _ = tx.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW() WHERE id = $1`, outboxID)
		return tx.Commit(ctx)
	}

	username := "e_" + strings.ReplaceAll(entitlementID.String(), "-", "")
	if svcType == "pppoe" {
		username = "p_" + strings.ReplaceAll(entitlementID.String(), "-", "")
		_, _ = tx.Exec(ctx, `UPDATE entitlements SET pppoe_username = $2 WHERE id = $1`, entitlementID, username)
	}
	password, err := randomPassword(12)
	if err != nil {
		return err
	}

	var m map[string]any
	_ = json.Unmarshal(snap, &m)
	duration := 3600
	if d, ok := m["duration_sec"].(float64); ok {
		duration = int(d)
	}
	rate := "1M/1M"
	if r, ok := m["rate_limit"].(string); ok && r != "" {
		rate = r
	}
	shared := 1
	if s, ok := m["shared_users"].(float64); ok {
		shared = int(s)
	}
	if fp, ok := m["framed_pool"].(string); ok && fp != "" {
		framedPool = &fp
	}

	// Always store Cleartext-Password for once-only portal/admin reveal (radius + socket).
	_, _ = tx.Exec(ctx, `DELETE FROM radcheck WHERE username = $1`, username)
	_, _ = tx.Exec(ctx, `DELETE FROM radreply WHERE username = $1`, username)
	_, err = tx.Exec(ctx, `INSERT INTO radcheck (username, attribute, op, value) VALUES ($1,'Cleartext-Password',':=',$2)`, username, password)
	if err != nil {
		return err
	}

	// Socket mode: provision via RouterOS API over WG; RADIUS path still writes radreply.
	if mode == "socket" && p.socket != nil {
		target := "10.66.0.2"
		if wgIP != nil && *wgIP != "" {
			target = strings.Split(*wgIP, "/")[0]
		}
		if err := p.socket.ProvisionUser(ctx, target, username, password, rate, duration); err != nil {
			return fmt.Errorf("socket provision: %w", err)
		}
	} else {
		replies := [][2]string{
			{"Session-Timeout", strconv.Itoa(duration)},
			{"Acct-Interim-Interval", "120"},
			{"Simultaneous-Use", strconv.Itoa(shared)},
		}
		if svcType == "pppoe" {
			replies = append(replies,
				[2]string{"Service-Type", "Framed-User"},
				[2]string{"Framed-Protocol", "PPP"},
			)
			if framedPool != nil {
				replies = append(replies, [2]string{"Framed-Pool", *framedPool})
			}
			// PPPoE rate limit still useful on MikroTik
			if rate != "" {
				replies = append(replies, [2]string{"Mikrotik-Rate-Limit", rate})
			}
		} else {
			replies = append(replies, [2]string{"Mikrotik-Rate-Limit", rate})
		}
		if db, ok := m["data_bytes"].(float64); ok && db > 0 {
			replies = append(replies, [2]string{"Mikrotik-Total-Limit", fmt.Sprintf("%d", int64(db))})
		}
		for _, rv := range replies {
			if _, err := tx.Exec(ctx, `INSERT INTO radreply (username, attribute, op, value) VALUES ($1,$2,'=',$3)`, username, rv[0], rv[1]); err != nil {
				return err
			}
		}
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO session_bindings (entitlement_id, nas_id, nas_identifier, radius_username, updated_at)
		VALUES ($1,$2,$3,$4,NOW())
		ON CONFLICT (entitlement_id) DO UPDATE SET
			radius_username = EXCLUDED.radius_username,
			nas_identifier = EXCLUDED.nas_identifier,
			updated_at = NOW()
	`, entitlementID, routerID, nasIdent, username)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		UPDATE entitlements SET status = 'active', updated_at = NOW() WHERE id = $1
	`, entitlementID)
	if err != nil {
		return err
	}
	if intentID != nil {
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
	Username     string
	Password     string
	Already      bool
	ServiceType  string
	FramedPool   *string
	PPPoEUser    *string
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
	if delivered != nil {
		out.Already = true
		return out, tx.Commit(ctx)
	}
	err = tx.QueryRow(ctx, `
		SELECT value FROM radcheck WHERE username = $1 AND attribute = 'Cleartext-Password' LIMIT 1
	`, out.Username).Scan(&out.Password)
	if err != nil {
		return out, err
	}
	_, err = tx.Exec(ctx, `UPDATE entitlements SET credentials_delivered_at = NOW() WHERE id = $1`, entitlementID)
	if err != nil {
		return out, err
	}
	if err := tx.Commit(ctx); err != nil {
		return out, err
	}
	return out, nil
}

func randomPassword(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b)[:n], nil
}
