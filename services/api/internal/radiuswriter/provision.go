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

// Provisioner writes FreeRADIUS SQL rows for hotspot entitlements.
type Provisioner struct {
	pool *pgxpool.Pool
}

// NewProvisioner constructs a radiuswriter Provisioner.
func NewProvisioner(pool *pgxpool.Pool) *Provisioner {
	return &Provisioner{pool: pool}
}

// ProcessProvision claims and fulfills one outbox provision event.
func (p *Provisioner) ProcessProvision(ctx context.Context, outboxID, orgID, entitlementID uuid.UUID) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var (
		routerID uuid.UUID
		snap     json.RawMessage
		status   string
		intentID *uuid.UUID
		nasIdent string
		hotspot  *string
	)
	err = tx.QueryRow(ctx, `
		SELECT e.router_id, e.package_snapshot, e.status, e.payment_intent_id, r.nas_identifier, r.hotspot_login_base_url
		FROM entitlements e
		LEFT JOIN routers r ON r.id = e.router_id
		WHERE e.id = $1 AND e.org_id = $2
		FOR UPDATE OF e
	`, entitlementID, orgID).Scan(&routerID, &snap, &status, &intentID, &nasIdent, &hotspot)
	if err != nil {
		return err
	}
	if status == "active" {
		_, _ = tx.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW() WHERE id = $1`, outboxID)
		return tx.Commit(ctx)
	}

	username := "e_" + strings.ReplaceAll(entitlementID.String(), "-", "")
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

	// Clear previous rad rows
	_, _ = tx.Exec(ctx, `DELETE FROM radcheck WHERE username = $1`, username)
	_, _ = tx.Exec(ctx, `DELETE FROM radreply WHERE username = $1`, username)

	// Auth
	_, err = tx.Exec(ctx, `INSERT INTO radcheck (username, attribute, op, value) VALUES ($1,'Cleartext-Password',':=',$2)`, username, password)
	if err != nil {
		return err
	}
	// Authz replies
	replies := [][2]string{
		{"Session-Timeout", strconv.Itoa(duration)},
		{"Mikrotik-Rate-Limit", rate},
		{"Acct-Interim-Interval", "120"},
		{"Simultaneous-Use", strconv.Itoa(shared)},
	}
	if db, ok := m["data_bytes"].(float64); ok && db > 0 {
		// Mikrotik total limit in bytes (common pattern)
		replies = append(replies, [2]string{"Mikrotik-Total-Limit", fmt.Sprintf("%d", int64(db))})
	}
	for _, rv := range replies {
		if _, err := tx.Exec(ctx, `INSERT INTO radreply (username, attribute, op, value) VALUES ($1,$2,'=',$3)`, username, rv[0], rv[1]); err != nil {
			return err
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

// RevealHotspotLogin reads password from radcheck once and stamps credentials_delivered_at.
func (p *Provisioner) RevealHotspotLogin(ctx context.Context, entitlementID uuid.UUID) (username, password string, already bool, err error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return "", "", false, err
	}
	defer tx.Rollback(ctx)

	var delivered *time.Time
	err = tx.QueryRow(ctx, `
		SELECT radius_username, e.credentials_delivered_at
		FROM session_bindings sb
		JOIN entitlements e ON e.id = sb.entitlement_id
		WHERE sb.entitlement_id = $1
		FOR UPDATE OF e
	`, entitlementID).Scan(&username, &delivered)
	if err != nil {
		return "", "", false, err
	}
	if delivered != nil {
		return username, "", true, nil
	}
	err = tx.QueryRow(ctx, `
		SELECT value FROM radcheck WHERE username = $1 AND attribute = 'Cleartext-Password' LIMIT 1
	`, username).Scan(&password)
	if err != nil {
		return "", "", false, err
	}
	_, err = tx.Exec(ctx, `UPDATE entitlements SET credentials_delivered_at = NOW() WHERE id = $1`, entitlementID)
	if err != nil {
		return "", "", false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", "", false, err
	}
	return username, password, false, nil
}

func randomPassword(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b)[:n], nil
}
