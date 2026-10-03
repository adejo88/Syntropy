package entitlements

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrForbidden    = errors.New("forbidden")
	ErrInvalidInput = errors.New("invalid input")
	ErrConflict     = errors.New("conflict")
)

// Service manages org entitlements (list, extend, revoke, regenerate, manual grant).
type Service struct {
	pool *pgxpool.Pool
}

// NewService constructs entitlements Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Entitlement is the admin list row.
type Entitlement struct {
	ID                     uuid.UUID       `json:"id"`
	OrgID                  uuid.UUID       `json:"org_id"`
	RouterID               *uuid.UUID      `json:"router_id,omitempty"`
	SiteID                 *uuid.UUID      `json:"site_id,omitempty"`
	ServiceType            string          `json:"service_type"`
	Source                 string          `json:"source"`
	Status                 string          `json:"status"`
	PackageSnapshot        json.RawMessage `json:"package_snapshot"`
	PackageName            string          `json:"package_name,omitempty"`
	StartsAt               time.Time       `json:"starts_at"`
	ExpiresAt              time.Time       `json:"expires_at"`
	BytesLimit             *int64          `json:"bytes_limit,omitempty"`
	BytesUsed              int64           `json:"bytes_used"`
	Phone                  *string         `json:"phone,omitempty"`
	PPPoEUsername          *string         `json:"pppoe_username,omitempty"`
	RadiusUsername         *string         `json:"radius_username,omitempty"`
	DisplayName            string          `json:"display_name"`
	CredentialsDeliveredAt *time.Time      `json:"credentials_delivered_at,omitempty"`
	PaymentIntentID        *uuid.UUID      `json:"payment_intent_id,omitempty"`
	RouterName             *string         `json:"router_name,omitempty"`
	SiteName               *string         `json:"site_name,omitempty"`
	CreatedAt              time.Time       `json:"created_at"`
}

// ListFilter filters list query.
type ListFilter struct {
	Status string
	Phone  string
	Limit  int
}

// List returns entitlements for an org.
func (s *Service) List(ctx context.Context, orgID uuid.UUID, f ListFilter) ([]Entitlement, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 100
	}
	q := `
		SELECT e.id, e.org_id, e.router_id, e.site_id, e.service_type, e.source, e.status,
		       e.package_snapshot, e.starts_at, e.expires_at, e.bytes_limit, e.bytes_used,
		       e.phone, e.pppoe_username, sb.radius_username, e.credentials_delivered_at,
		       e.payment_intent_id, r.name, si.name, e.created_at
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		LEFT JOIN routers r ON r.id = e.router_id
		LEFT JOIN sites si ON si.id = COALESCE(e.site_id, r.site_id)
		WHERE e.org_id = $1`
	args := []any{orgID}
	n := 2
	if f.Status != "" {
		q += fmt.Sprintf(` AND e.status = $%d`, n)
		args = append(args, f.Status)
		n++
	}
	if strings.TrimSpace(f.Phone) != "" {
		q += fmt.Sprintf(` AND e.phone ILIKE $%d`, n)
		args = append(args, "%"+strings.TrimSpace(f.Phone)+"%")
		n++
	}
	q += fmt.Sprintf(` ORDER BY e.created_at DESC LIMIT $%d`, n)
	args = append(args, f.Limit)

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Entitlement
	for rows.Next() {
		var e Entitlement
		if err := rows.Scan(
			&e.ID, &e.OrgID, &e.RouterID, &e.SiteID, &e.ServiceType, &e.Source, &e.Status,
			&e.PackageSnapshot, &e.StartsAt, &e.ExpiresAt, &e.BytesLimit, &e.BytesUsed,
			&e.Phone, &e.PPPoEUsername, &e.RadiusUsername, &e.CredentialsDeliveredAt,
			&e.PaymentIntentID, &e.RouterName, &e.SiteName, &e.CreatedAt,
		); err != nil {
			return nil, err
		}
		e.PackageName = packageName(e.PackageSnapshot)
		e.DisplayName = displayName(e)
		out = append(out, e)
	}
	return out, rows.Err()
}

// Extend adds duration to expires_at and refreshes RADIUS Session-Timeout when possible.
func (s *Service) Extend(ctx context.Context, orgID, id, actor uuid.UUID, role auth.Role, extendSec int) (Entitlement, error) {
	if !auth.CanWriteOrg(role) {
		return Entitlement{}, ErrForbidden
	}
	if extendSec < 60 {
		return Entitlement{}, ErrInvalidInput
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Entitlement{}, err
	}
	defer tx.Rollback(ctx)

	var status string
	var expires time.Time
	var username *string
	err = tx.QueryRow(ctx, `
		SELECT e.status, e.expires_at, sb.radius_username
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		WHERE e.id = $1 AND e.org_id = $2
		FOR UPDATE OF e
	`, id, orgID).Scan(&status, &expires, &username)
	if errors.Is(err, pgx.ErrNoRows) {
		return Entitlement{}, ErrNotFound
	}
	if err != nil {
		return Entitlement{}, err
	}
	if status != "active" && status != "grace" {
		return Entitlement{}, ErrConflict
	}

	base := expires
	if base.Before(time.Now().UTC()) {
		base = time.Now().UTC()
	}
	newExp := base.Add(time.Duration(extendSec) * time.Second)
	_, err = tx.Exec(ctx, `
		UPDATE entitlements SET expires_at = $2, status = 'active', updated_at = NOW()
		WHERE id = $1
	`, id, newExp)
	if err != nil {
		return Entitlement{}, err
	}

	remain := radiuswriter.RemainingSeconds(newExp, time.Now().UTC())
	if remain < 1 {
		remain = 1
	}
	if username != nil && *username != "" {
		_, _ = tx.Exec(ctx, `DELETE FROM radreply WHERE username = $1 AND attribute = 'Session-Timeout'`, *username)
		_, _ = tx.Exec(ctx, `
			INSERT INTO radreply (username, attribute, op, value) VALUES ($1,'Session-Timeout','=',$2)
		`, *username, strconv.Itoa(remain))
		_, _ = tx.Exec(ctx, `DELETE FROM radcheck WHERE username = $1 AND attribute = 'Expiration'`, *username)
		if attr, op, val, ok := radiuswriter.BuildExpirationCheck(newExp); ok {
			_, _ = tx.Exec(ctx, `INSERT INTO radcheck (username, attribute, op, value) VALUES ($1,$2,$3,$4)`, *username, attr, op, val)
		}
		payload, _ := json.Marshal(map[string]string{
			"entitlement_id":  id.String(),
			"reason":          "extend",
			"session_timeout": strconv.Itoa(remain),
		})
		_, _ = tx.Exec(ctx, `
			INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
			VALUES ($1, 'entitlement', $2, 'upgrade', $3)
		`, orgID, id, payload)
	}

	meta, _ := json.Marshal(map[string]any{
		"extend_sec":     extendSec,
		"new_expires_at": newExp.UTC().Format(time.RFC3339),
	})
	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1,$2,'user','entitlement.extend','entitlement',$3,$4::jsonb)
	`, orgID, actor, id, string(meta))

	if err := tx.Commit(ctx); err != nil {
		return Entitlement{}, err
	}
	return s.listOne(ctx, orgID, id)
}

func (s *Service) listOne(ctx context.Context, orgID, id uuid.UUID) (Entitlement, error) {
	items, err := s.List(ctx, orgID, ListFilter{Limit: 200})
	if err != nil {
		return Entitlement{}, err
	}
	for _, e := range items {
		if e.ID == id {
			return e, nil
		}
	}
	// direct query
	var e Entitlement
	err = s.pool.QueryRow(ctx, `
		SELECT e.id, e.org_id, e.router_id, e.site_id, e.service_type, e.source, e.status,
		       e.package_snapshot, e.starts_at, e.expires_at, e.bytes_limit, e.bytes_used,
		       e.phone, e.pppoe_username, sb.radius_username, e.credentials_delivered_at,
		       e.payment_intent_id, r.name, si.name, e.created_at
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		LEFT JOIN routers r ON r.id = e.router_id
		LEFT JOIN sites si ON si.id = COALESCE(e.site_id, r.site_id)
		WHERE e.id = $1 AND e.org_id = $2
	`, id, orgID).Scan(
		&e.ID, &e.OrgID, &e.RouterID, &e.SiteID, &e.ServiceType, &e.Source, &e.Status,
		&e.PackageSnapshot, &e.StartsAt, &e.ExpiresAt, &e.BytesLimit, &e.BytesUsed,
		&e.Phone, &e.PPPoEUsername, &e.RadiusUsername, &e.CredentialsDeliveredAt,
		&e.PaymentIntentID, &e.RouterName, &e.SiteName, &e.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Entitlement{}, ErrNotFound
	}
	if err != nil {
		return Entitlement{}, err
	}
	e.PackageName = packageName(e.PackageSnapshot)
	e.DisplayName = displayName(e)
	return e, nil
}

// Revoke marks entitlement revoked and enqueues CoA disconnect.
func (s *Service) Revoke(ctx context.Context, orgID, id, actor uuid.UUID, role auth.Role, reason string) error {
	if !auth.CanWriteOrg(role) {
		return ErrForbidden
	}
	if reason == "" {
		reason = "admin_manual"
	}
	var status string
	err := s.pool.QueryRow(ctx, `
		SELECT status FROM entitlements WHERE id = $1 AND org_id = $2
	`, id, orgID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	payload, _ := json.Marshal(map[string]string{
		"entitlement_id": id.String(),
		"reason":         reason,
	})
	_, err = tx.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
		VALUES ($1, 'entitlement', $2, 'coa_disconnect', $3)
	`, orgID, id, payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE entitlements SET status = 'revoked', updated_at = NOW()
		WHERE id = $1 AND org_id = $2 AND status IN ('active','grace','pending_fulfillment')
	`, id, orgID)
	if err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1,$2,'user','entitlement.revoke','entitlement',$3,$4::jsonb)
	`, orgID, actor, id, string(payload))
	return tx.Commit(ctx)
}

// RegenerateCredentials rotates radcheck password and clears credentials_delivered_at.
func (s *Service) RegenerateCredentials(ctx context.Context, orgID, id, actor uuid.UUID, role auth.Role) error {
	if !auth.CanWriteOrg(role) {
		return ErrForbidden
	}
	var username *string
	var status string
	err := s.pool.QueryRow(ctx, `
		SELECT e.status, sb.radius_username
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		WHERE e.id = $1 AND e.org_id = $2
	`, id, orgID).Scan(&status, &username)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != "active" && status != "grace" {
		return ErrConflict
	}
	if username == nil || *username == "" {
		// re-enqueue provision
		payload, _ := json.Marshal(map[string]string{"entitlement_id": id.String()})
		_, err = s.pool.Exec(ctx, `
			INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
			VALUES ($1, 'entitlement', $2, 'provision', $3)
		`, orgID, id, payload)
		return err
	}

	pw, err := randomPassword(12)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, _ = tx.Exec(ctx, `DELETE FROM radcheck WHERE username = $1 AND attribute = 'Cleartext-Password'`, *username)
	_, err = tx.Exec(ctx, `
		INSERT INTO radcheck (username, attribute, op, value) VALUES ($1,'Cleartext-Password',':=',$2)
	`, *username, pw)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE entitlements SET credentials_delivered_at = NULL, updated_at = NOW() WHERE id = $1
	`, id)
	if err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1,$2,'user','entitlement.regenerate_credentials','entitlement',$3,'{}'::jsonb)
	`, orgID, actor, id)
	return tx.Commit(ctx)
}

// ManualGrant creates an admin entitlement + provision outbox.
func (s *Service) ManualGrant(ctx context.Context, orgID, actor uuid.UUID, role auth.Role, packageID uuid.UUID, routerID *uuid.UUID, phone string, durationSec int) (uuid.UUID, error) {
	if !auth.CanWriteOrg(role) {
		return uuid.Nil, ErrForbidden
	}
	var snap json.RawMessage
	var pkgDuration int
	var svcType string
	err := s.pool.QueryRow(ctx, `
		SELECT duration_sec, service_type, jsonb_build_object(
			'id', id, 'name', name, 'service_type', service_type,
			'price_kobo', price_kobo, 'list_price_kobo', price_kobo, 'duration_sec', duration_sec,
			'data_bytes', data_bytes, 'rate_limit', rate_limit, 'shared_users', shared_users,
			'fup_rate_limit', fup_rate_limit, 'fup_threshold_bytes', fup_threshold_bytes
		)
		FROM packages WHERE id = $1 AND org_id = $2 AND active = true
	`, packageID, orgID).Scan(&pkgDuration, &svcType, &snap)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	if durationSec <= 0 {
		durationSec = pkgDuration
	}
	if durationSec <= 0 {
		durationSec = 3600
	}
	now := time.Now().UTC()
	exp := now.Add(time.Duration(durationSec) * time.Second)

	var siteID *uuid.UUID
	var rid any
	if routerID != nil && *routerID != uuid.Nil {
		rid = *routerID
		var sid uuid.UUID
		_ = s.pool.QueryRow(ctx, `SELECT site_id FROM routers WHERE id = $1 AND org_id = $2`, *routerID, orgID).Scan(&sid)
		if sid != uuid.Nil {
			siteID = &sid
		}
	}

	var bytesLimit *int64
	var m map[string]any
	_ = json.Unmarshal(snap, &m)
	if db, ok := m["data_bytes"].(float64); ok && db > 0 {
		v := int64(db)
		bytesLimit = &v
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)

	var entID uuid.UUID
	var phonePtr *string
	if strings.TrimSpace(phone) != "" {
		p := strings.TrimSpace(phone)
		phonePtr = &p
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO entitlements (
			org_id, router_id, site_id, service_type, source, package_snapshot,
			starts_at, expires_at, bytes_limit, status, phone
		) VALUES ($1,$2,$3,$4,'admin',$5,$6,$7,$8,'pending_fulfillment',$9)
		RETURNING id
	`, orgID, rid, siteID, svcType, snap, now, exp, bytesLimit, phonePtr).Scan(&entID)
	if err != nil {
		return uuid.Nil, err
	}
	payload, _ := json.Marshal(map[string]string{"entitlement_id": entID.String()})
	_, err = tx.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
		VALUES ($1,'entitlement',$2,'provision',$3)
	`, orgID, entID, payload)
	if err != nil {
		return uuid.Nil, err
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1,$2,'user','entitlement.manual_grant','entitlement',$3,$4::jsonb)
	`, orgID, actor, entID, string(payload))
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return entID, nil
}

func packageName(snap json.RawMessage) string {
	var m map[string]any
	_ = json.Unmarshal(snap, &m)
	if n, ok := m["name"].(string); ok {
		return n
	}
	return ""
}

func displayName(e Entitlement) string {
	if e.Phone != nil && *e.Phone != "" {
		return *e.Phone
	}
	if e.PPPoEUsername != nil && *e.PPPoEUsername != "" {
		return *e.PPPoEUsername
	}
	if e.PackageName != "" {
		return e.PackageName + " · " + shortID(e.ID)
	}
	if e.RadiusUsername != nil && *e.RadiusUsername != "" {
		return friendlyUsername(*e.RadiusUsername)
	}
	return shortID(e.ID)
}

func shortID(id uuid.UUID) string {
	s := id.String()
	if len(s) >= 8 {
		return s[:8]
	}
	return s
}

func friendlyUsername(u string) string {
	// e_<uuid no dashes> → Guest-abcd1234
	if strings.HasPrefix(u, "e_") && len(u) > 10 {
		return "Guest-" + u[2:10]
	}
	if strings.HasPrefix(u, "p_") && len(u) > 10 {
		return "PPPoE-" + u[2:10]
	}
	return u
}

func randomPassword(n int) (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b), nil
}
