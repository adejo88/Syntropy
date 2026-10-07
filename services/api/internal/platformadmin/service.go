// Package platformadmin seeds the deployment's platform admin and lets that
// admin pick a password through a one-time setup token.
//
// Why not a seed password in the environment: SYNTROPY_SEED_ADMIN_* puts a live
// credential in a dotenv file, deploy logs and shell history, and stays valid
// forever unless someone rotates it. The flow here instead creates the account
// with a discard bcrypt hash (login is impossible until setup completes) and
// logs a single-use setup URL exactly once, in the same class as the onboarding
// complete token: 256 bits of entropy, only the SHA-256 stored, 24h expiry,
// regenerated on the next startup only while the account is still unset.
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
	"github.com/salanium/syntropy/services/api/internal/auth"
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
	Email       string
	OrgName     string
	DisplayName string
	// PublicAppBase is the web origin the setup URL points at.
	PublicAppBase string
}

// TenantProvisioner is the full tenant-creation pipeline (org + owner + network
// profile + provision job). The seeder routes through it so the platform
// admin's workspace is identical to a self-serve one — in particular the
// org_network_profiles row router bootstrap requires.
type TenantProvisioner interface {
	CreateOrganization(ctx context.Context, req onboard.CreateRequest) (onboard.CreateResult, error)
}

// Seed ensures a platform admin exists for Email. Idempotent and safe on every
// startup:
//
//   - email empty                  -> no-op (feature off)
//   - user missing                 -> provision org + owner through the full onboarding pipeline, then issue a setup token
//   - user present, still unset-up -> (re)issue the setup token
//   - user present and set up      -> no-op (promotion to platform admin only)
//
// "Unset-up" is encoded as setup_token_hash being non-NULL; CompleteSetup
// clears it, so a fresh token is minted on every startup until the operator
// finishes. The only credential material in the environment is the email.
func Seed(ctx context.Context, pool *pgxpool.Pool, provisioner TenantProvisioner, cfg SeedConfig) error {
	email := strings.TrimSpace(strings.ToLower(cfg.Email))
	if email == "" {
		return nil
	}
	orgName := strings.TrimSpace(cfg.OrgName)
	if orgName == "" {
		orgName = "Platform"
	}
	display := strings.TrimSpace(cfg.DisplayName)
	if display == "" {
		display = "Platform Admin"
	}

	var (
		userID     uuid.UUID
		needsSetup bool
	)
	err := pool.QueryRow(ctx, `
		SELECT id, setup_token_hash IS NOT NULL FROM users WHERE email = $1
	`, email).Scan(&userID, &needsSetup)
	switch {
	case err == nil:
		// existing account; needsSetup already reflects the token column
	case errors.Is(err, pgx.ErrNoRows):
		// Provision through the same pipeline the web form uses so the org
		// carries a network profile and provision job, not just an owner. The
		// password is bcrypt-hashed inside and never disclosed — the account
		// has no usable login until setup completes.
		discard := make([]byte, 32)
		if _, err := rand.Read(discard); err != nil {
			return fmt.Errorf("platformadmin: discard secret: %w", err)
		}
		res, err := provisioner.CreateOrganization(ctx, onboard.CreateRequest{
			OwnerName: display,
			Email:     email,
			Password:  base64.RawURLEncoding.EncodeToString(discard),
			OrgName:   orgName,
		})
		if err != nil && !errors.Is(err, onboard.ErrConflict) {
			return fmt.Errorf("platformadmin: provision org/owner: %w", err)
		}
		// Re-read rather than assume: on a lost create race the winning
		// instance may already have minted a token (or the account may even be
		// set up), and forcing needsSetup here would mint a live setup token
		// for an account that already has a password.
		if err := pool.QueryRow(ctx, `SELECT id, setup_token_hash IS NOT NULL FROM users WHERE email = $1`, email).Scan(&userID, &needsSetup); err != nil {
			return fmt.Errorf("platformadmin: post-create lookup: %w", err)
		}
		if res.JobID != uuid.Nil {
			// The provision job runs synchronously; if the platform edge was
			// not ready yet (strict mode fails the inventory step), the setup
			// URL below still lets the operator in, and this link retries it.
			slog.Info("platform admin workspace provisioned",
				"org_id", res.OrgID,
				"job_id", res.JobID,
				"provisioning_url", strings.TrimRight(cfg.PublicAppBase, "/")+
					"/onboarding/provisioning?job="+res.JobID.String()+"&c="+res.CompleteToken,
			)
		}
	default:
		return fmt.Errorf("platformadmin: lookup user: %w", err)
	}

	if _, err := pool.Exec(ctx, `UPDATE users SET is_platform_admin = TRUE WHERE id = $1 AND NOT is_platform_admin`, userID); err != nil {
		return fmt.Errorf("platformadmin: set flag: %w", err)
	}
	if !needsSetup {
		return nil
	}

	raw, hash, err := newSetupToken()
	if err != nil {
		return fmt.Errorf("platformadmin: token: %w", err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE users SET setup_token_hash = $2, setup_token_expires_at = $3
		WHERE id = $1
	`, userID, hash, time.Now().UTC().Add(SetupTokenTTL)); err != nil {
		return fmt.Errorf("platformadmin: store token: %w", err)
	}

	base := strings.TrimRight(cfg.PublicAppBase, "/")
	slog.Warn("platform admin setup required",
		"email", email,
		"setup_url", base+"/setup-admin?t="+raw,
		"expires_at", time.Now().UTC().Add(SetupTokenTTL).Format(time.RFC3339),
		"hint", "open the setup_url once to choose the platform admin password; it is valid for 24h and re-issued on api restart if unused",
	)
	return nil
}

// CompleteSetup swaps the discard password for the operator's choice, consuming
// the one-time token. Single-use by construction: the UPDATE matches only a
// still-live token row and clears the hash in the same statement.
func CompleteSetup(ctx context.Context, pool *pgxpool.Pool, rawToken, password string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return ErrInvalidToken
	}
	if len(password) < MinPasswordLength {
		return ErrWeakPassword
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}

	var userID uuid.UUID
	err = pool.QueryRow(ctx, `
		UPDATE users SET password_hash = $2, setup_token_hash = NULL, setup_token_expires_at = NULL, updated_at = NOW()
		WHERE id = (
			SELECT id FROM users
			WHERE setup_token_hash = $1 AND setup_token_expires_at > NOW() AND status = 'active'
			FOR UPDATE
		)
		RETURNING id
	`, hashSetupToken(rawToken), hash).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidToken
	}
	if err != nil {
		return err
	}

	// org_id is NOT NULL on audit_logs; the platform admin's own back-office
	// org is the natural scope for platform actions.
	var orgID uuid.UUID
	_ = pool.QueryRow(ctx, `
		SELECT org_id FROM org_members WHERE user_id = $1 AND status = 'active'
		ORDER BY COALESCE(joined_at, created_at) DESC LIMIT 1
	`, userID).Scan(&orgID)

	_, _ = pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1, $2, 'user', 'platform_admin.setup', 'user', $2, '{"via":"setup_token"}'::jsonb)
	`, orgID, userID)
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
