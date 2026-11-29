// Package platformadmin seeds the deployment's platform admin and lets that
// admin pick a password through a one-time setup token.
//
// Why not a seed password in the environment: SYNTROPY_SEED_ADMIN_* puts a live
// credential in a dotenv file, deploy logs and shell history, and stays valid
// forever unless someone rotates it. The flow here instead logs a single-use
// setup URL exactly once. The password is stored by Authula when the link is
// used. The token is 256 bits of entropy, only the SHA-256 is stored, it expires
// in 24h, and it is regenerated on the next startup only while unused.
package platformadmin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/identity"
	"github.com/salanium/syntropy/services/api/internal/onboard"
)

// SetupTokenTTL bounds how long a logged setup URL stays redeemable. A fresh
// one is minted on the next api startup if setup has not happened.
const SetupTokenTTL = 24 * time.Hour

// MinPasswordLength matches the rest of the member auth surface.
const MinPasswordLength = 10

var (
	// ErrInvalidToken covers wrong, expired and already-used setup tokens with
	// one answer so the endpoint is not an oracle for which case happened.
	ErrInvalidToken = errors.New("platformadmin: invalid setup token")
	ErrWeakPassword = errors.New("platformadmin: password too short")
)

// SeedConfig is the env-driven platform admin bootstrap.
type SeedConfig struct {
	Email string
	// ConsoleBase is the platform host origin the setup URL points at
	// (default auth.PrimaryAdminOrigin()).
	ConsoleBase string
}

// TenantProvisioner is the full tenant-creation pipeline (org + owner + network
// profile + provision job), used by console org creation (FR-42).
type TenantProvisioner interface {
	CreateOrganization(ctx context.Context, req onboard.CreateRequest) (onboard.CreateResult, error)
}

// ErrSeedUnknownEmail means SYNTROPY_PLATFORM_ADMIN_EMAIL has no account.
// FR-58: the seed never creates an org or user.
var ErrSeedUnknownEmail = errors.New("platformadmin: SYNTROPY_PLATFORM_ADMIN_EMAIL has no account; create the user first (the seed creates no org or user)")

// Seed promotes an existing account to platform admin and, while it has not
// set a password through the console, logs a one-time console setup URL
// (<admin host>/platform/setup?t=...). Idempotent:
//
//   - email empty                  -> no-op (feature off)
//   - user missing                 -> ErrSeedUnknownEmail; nothing is written
//   - user present, still unset-up -> (re)issue the setup token
//   - user present and set up      -> promotion only
//
// "Unset-up" is setup_token_hash being non-NULL; CompleteSetup clears it.
func Seed(ctx context.Context, pool *pgxpool.Pool, cfg SeedConfig) (string, error) {
	email := strings.TrimSpace(strings.ToLower(cfg.Email))
	if email == "" {
		return "", nil
	}
	var (
		userID     uuid.UUID
		needsSetup bool
	)
	err := pool.QueryRow(ctx, `
		SELECT id, setup_token_hash IS NOT NULL FROM users WHERE email = $1
	`, email).Scan(&userID, &needsSetup)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrSeedUnknownEmail
	}
	if err != nil {
		return "", fmt.Errorf("platformadmin: lookup user: %w", err)
	}
	tag, err := pool.Exec(ctx, `UPDATE users SET is_platform_admin = TRUE, platform_role = COALESCE(platform_role, 'superadmin'), updated_at = now() WHERE id = $1 AND NOT is_platform_admin`, userID)
	if err != nil {
		return "", fmt.Errorf("platformadmin: set flag: %w", err)
	}
	promoted := tag.RowsAffected() == 1
	if !needsSetup && !promoted {
		return "", nil
	}
	setupURL := ""
	if needsSetup {
		raw, hash, err := newSetupToken()
		if err != nil {
			return "", fmt.Errorf("platformadmin: token: %w", err)
		}
		if _, err := pool.Exec(ctx, `
			UPDATE users SET setup_token_hash = $2, setup_token_expires_at = $3 WHERE id = $1
		`, userID, hash, time.Now().UTC().Add(SetupTokenTTL)); err != nil {
			return "", fmt.Errorf("platformadmin: store token: %w", err)
		}
		base := strings.TrimRight(cfg.ConsoleBase, "/")
		if base == "" {
			base = strings.TrimRight(auth.PrimaryAdminOrigin(), "/")
		}
		setupURL = base + "/platform/setup?t=" + raw
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES (NULL, NULL, 'system', 'platform.admin_seed', 'user', $1, jsonb_build_object('promoted', $2::boolean, 'setup_link_issued', $3::boolean))
	`, userID, promoted, setupURL != ""); err != nil {
		return "", fmt.Errorf("platformadmin: audit seed: %w", err)
	}
	if setupURL != "" {
		slog.Warn("platform admin setup required",
			"email", email,
			"setup_url", setupURL,
			"expires_at", time.Now().UTC().Add(SetupTokenTTL).Format(time.RFC3339),
			"hint", "open the setup_url once to choose the password; valid 24h and re-issued on api restart if unused",
		)
	}
	return setupURL, nil
}

// StaffPassword stores a staff password in Authula and ends that user's sessions.
type StaffPassword interface {
	Replace(ctx context.Context, userID uuid.UUID, email, password string) error
}

// StaffSessions ends Authula sessions and the matching identity_sessions rows.
type StaffSessions interface {
	RevokeUser(ctx context.Context, userID uuid.UUID) error
}

// CompleteSetup consumes the one-time token and stores the plaintext password
// in Authula. The token clear commits only after Authula accepts the password,
// so a provider failure leaves the link usable.
func CompleteSetup(ctx context.Context, pool *pgxpool.Pool, rawToken, password string, sync StaffPassword) error {
	return completeSetup(ctx, pool, rawToken, password, sync)
}

func completeSetup(ctx context.Context, pool *pgxpool.Pool, rawToken, password string, sync StaffPassword) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return ErrInvalidToken
	}
	if len(password) < MinPasswordLength {
		return ErrWeakPassword
	}
	if pool == nil || sync == nil {
		return identity.ErrProviderUnavailable
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID uuid.UUID
	var email string
	err = tx.QueryRow(ctx, `
		UPDATE users SET setup_token_hash = NULL, setup_token_expires_at = NULL, updated_at = NOW()
		WHERE id = (
			SELECT id FROM users
			WHERE setup_token_hash = $1 AND setup_token_expires_at > NOW() AND status = 'active'
			FOR UPDATE
		)
		RETURNING id, email
	`, hashSetupToken(rawToken)).Scan(&userID, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidToken
	}
	if err != nil {
		return err
	}
	if err := sync.Replace(identity.WithDB(ctx, tx), userID, email, password); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// org_id is nullable since 000046: platform actions are platform-scope
	// (org NULL) rather than bucketed into whichever org the admin happens
	// to belong to.
	auditlog.RecordStandalone(ctx, pool, auditlog.Event{
		ActorUserID: &userID,
		Action:      "platform_admin.setup",
		EntityType:  "user",
		EntityID:    &userID,
		Metadata:    map[string]any{"via": "setup_token"},
	})
	return nil
}

func newSetupToken() (raw string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", nil, err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(raw))
	return raw, sum[:], nil
}

func hashSetupToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}
