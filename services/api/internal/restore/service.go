package restore

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/acctsync"
	"github.com/salanium/syntropy/services/api/internal/customeraccess"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
	ErrExpired      = errors.New("expired")
)

// Service issues and redeems restore tokens.
type Service struct {
	pool *pgxpool.Pool
}

// NewService constructs restore Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// IssueToken creates a restore token for an active entitlement (returns raw once).
func (s *Service) IssueToken(ctx context.Context, entitlementID uuid.UUID) (raw string, err error) {
	if err := customeraccess.Check(ctx, s.pool, "entitlement", entitlementID); err != nil {
		return "", err
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(raw))
	tag, err := s.pool.Exec(ctx, `
		UPDATE entitlements SET restore_token_hash = $2, updated_at = NOW()
		WHERE id = $1 AND status = 'active'
	`, entitlementID, sum[:])
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", ErrNotFound
	}
	return raw, nil
}

// Redeem rebinds MAC and returns entitlement id if token valid and not expired.
func (s *Service) Redeem(ctx context.Context, rawToken, mac string) (entitlementID uuid.UUID, err error) {
	if rawToken == "" {
		return uuid.Nil, ErrInvalidInput
	}
	sum := sha256.Sum256([]byte(rawToken))
	var expires time.Time
	var status string
	err = s.pool.QueryRow(ctx, `
		SELECT id, expires_at, status FROM entitlements
		WHERE restore_token_hash = $1
	`, sum[:]).Scan(&entitlementID, &expires, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	if err := customeraccess.Check(ctx, s.pool, "entitlement", entitlementID); err != nil {
		return uuid.Nil, err
	}
	if status != "active" && status != "grace" {
		return uuid.Nil, ErrExpired
	}
	if time.Now().UTC().After(expires) {
		return uuid.Nil, ErrExpired
	}
	if mac != "" {
		_, _ = s.pool.Exec(ctx, `
			UPDATE session_bindings SET mac_address = NULLIF($2,'')::macaddr, updated_at = NOW()
			WHERE entitlement_id = $1
		`, entitlementID, mac)
	}
	return entitlementID, nil
}

// Session is a restored hotspot grant plus radcheck password.
type Session struct {
	EntitlementID uuid.UUID
	Status        string
	Source        string
	ServiceType   string
	Username      string
	Password      string
}

// LoadSession reads RADIUS login for a valid entitlement (caller already proved the restore token).
func (s *Service) LoadSession(ctx context.Context, entitlementID uuid.UUID) (Session, error) {
	var out Session
	if err := customeraccess.Check(ctx, s.pool, "entitlement", entitlementID); err != nil {
		return out, err
	}
	out.EntitlementID = entitlementID
	var expires time.Time
	var used int64
	var limit *int64
	err := s.pool.QueryRow(ctx, `
		SELECT e.status, e.source, e.service_type, e.expires_at, e.bytes_used, e.bytes_limit,
		       COALESCE(sb.radius_username, '')
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		WHERE e.id = $1
	`, entitlementID).Scan(&out.Status, &out.Source, &out.ServiceType, &expires, &used, &limit, &out.Username)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrNotFound
	}
	if err != nil {
		return out, err
	}
	if out.Status != "active" && out.Status != "grace" {
		return out, ErrExpired
	}
	if time.Now().UTC().After(expires) {
		return out, ErrExpired
	}
	if limit != nil && *limit > 0 && used >= *limit {
		return out, ErrExpired
	}
	if out.Username == "" {
		return out, ErrNotFound
	}
	_ = s.pool.QueryRow(ctx, `
		SELECT value FROM radcheck WHERE username = $1 AND attribute = 'Cleartext-Password' LIMIT 1
	`, out.Username).Scan(&out.Password)
	return out, nil
}

var ErrWrongSource = errors.New("not a payment hotspot")

// RotatePaymentPassword replaces Cleartext-Password for a payment hotspot session.
func (s *Service) RotatePaymentPassword(ctx context.Context, entitlementID uuid.UUID) (Session, error) {
	sess, err := s.LoadSession(ctx, entitlementID)
	if err != nil {
		return sess, err
	}
	if sess.Source != "payment" || sess.ServiceType == "pppoe" {
		return sess, ErrWrongSource
	}
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return sess, err
	}
	pass := base64.RawURLEncoding.EncodeToString(b)
	if len(pass) > 16 {
		pass = pass[:16]
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE radcheck SET value = $2 WHERE username = $1 AND attribute = 'Cleartext-Password'
	`, sess.Username, pass)
	if err != nil {
		return sess, err
	}
	_, _ = acctsync.CloseUsername(ctx, s.pool, sess.Username)
	_, _ = s.pool.Exec(ctx, `UPDATE entitlements SET credentials_delivered_at = NOW(), updated_at = NOW() WHERE id = $1`, entitlementID)
	sess.Password = pass
	return sess, nil
}
