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
