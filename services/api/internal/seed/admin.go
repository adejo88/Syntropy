// Package seed provides lab/dev bootstrap helpers (never production secrets).
package seed

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/orgs"
)

// AdminConfig is env-driven lab admin bootstrap.
// Only runs when Email and Password are both non-empty.
type AdminConfig struct {
	Email       string
	Password    string
	OrgName     string
	DisplayName string
}

// Admin ensures an org owner exists for local login.
// Idempotent: if the email already exists, membership is ensured and password is left unchanged.
func Admin(ctx context.Context, pool *pgxpool.Pool, provider kms.Provider, cfg AdminConfig) error {
	email := strings.TrimSpace(strings.ToLower(cfg.Email))
	pass := cfg.Password
	if email == "" || pass == "" {
		return nil
	}
	if len(pass) < 10 {
		return fmt.Errorf("seed admin password must be at least 10 characters")
	}

	orgName := strings.TrimSpace(cfg.OrgName)
	if orgName == "" {
		orgName = "Lab WISP"
	}
	display := strings.TrimSpace(cfg.DisplayName)
	if display == "" {
		display = "Lab Admin"
	}

	var userID uuid.UUID
	err := pool.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&userID)
	if err == nil {
		// User exists: ensure an active membership in an active org. This runs
		// at startup with no org context, so org_members is hidden by RLS;
		// use the same SECURITY DEFINER lookup the login path uses.
		outcome, err := loginMembershipOutcome(ctx, pool, userID)
		if err != nil {
			return fmt.Errorf("seed check membership: %w", err)
		}
		switch outcome {
		case "ok":
		case "org_not_active":
			return fmt.Errorf("seed admin user %s exists but its org is not active", email)
		default:
			return fmt.Errorf("seed admin user %s exists but has no active org membership", email)
		}
		slog.Info("seed admin already present", "email", email, "user_id", userID)
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("seed lookup user: %w", err)
	}

	orgSvc := orgs.NewService(pool, provider)
	org, err := orgSvc.Create(ctx, orgs.CreateOrgRequest{
		Name:          orgName,
		OwnerEmail:    email,
		OwnerPassword: pass,
		OwnerName:     display,
	})
	if err != nil {
		if errors.Is(err, orgs.ErrConflict) {
			slog.Info("seed admin race: already created", "email", email)
			return nil
		}
		return fmt.Errorf("seed create org/owner: %w", err)
	}

	slog.Info("seed admin created",
		"email", email,
		"org_id", org.ID,
		"org_name", org.Name,
	)
	return nil
}

// loginMembershipOutcome returns "ok", "org_not_active" or "none" from
// syntropy_login_membership (migration 000058), which is RLS-safe.
func loginMembershipOutcome(ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID) (string, error) {
	var outcome string
	err := pool.QueryRow(ctx, `SELECT outcome FROM syntropy_login_membership($1)`, userID).Scan(&outcome)
	return outcome, err
}
