package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUserDisabled       = errors.New("user disabled")
	ErrMemberInactive     = errors.New("member inactive")
	ErrInvalidRefresh     = errors.New("invalid refresh token")
	// ErrOrgNotActive is organizations.status other than active. Callers keep
	// today's client response; ORG_NOT_ACTIVE is the audit reason only.
	ErrOrgNotActive = errors.New("organization not active")
	// ErrMFARequired means Authula asked for a TOTP code and none was sent.
	ErrMFARequired = errors.New("mfa code required")
	// ErrMFAInvalid means the authenticator code was wrong or could not be checked.
	ErrMFAInvalid = errors.New("mfa code invalid")
)

// Service handles member authentication against Postgres.
type Service struct {
	pool   *pgxpool.Pool
	tokens *TokenService
	mfa    kms.Provider
}

// WithMFA keeps the process constructor. Staff TOTP is not stored on this service.
func (s *Service) WithMFA(p kms.Provider) *Service {
	s.mfa = p
	return s
}

// NewService constructs an auth Service.
func NewService(pool *pgxpool.Pool, tokens *TokenService) *Service {
	return &Service{pool: pool, tokens: tokens}
}

// Tokens exposes the token service.
func (s *Service) Tokens() *TokenService { return s.tokens }

// RecordAudit writes an audit event outside any transaction. Handlers use it
// for attempts whose evidence must survive independently of the login itself
// (failed logins, throttle denials) — other packages reach it via the org
// switcher, which holds this service.
func (s *Service) RecordAudit(ctx context.Context, e auditlog.Event) {
	auditlog.RecordStandalone(ctx, s.pool, e)
}

// MemberInfo is returned after login.
type MemberInfo struct {
	UserID uuid.UUID `json:"user_id"`
	OrgID  uuid.UUID `json:"org_id"`
	Role   Role      `json:"role"`
	Email  string    `json:"email"`
	// IsPlatformAdmin matches the plat claim on this access token. It is true
	// only when the token was minted for the admin origin. The users column
	// can still be true on a syntropy.com.ng login; that login stays plat=false.
	IsPlatformAdmin bool `json:"is_platform_admin"`
}

// TokenPair is access + refresh response payload fields.
type TokenPair struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
	Member       MemberInfo
}

// OrgMembership is a user↔org membership for the multi-org switcher.
type OrgMembership struct {
	OrgID   uuid.UUID `json:"org_id"`
	OrgName string    `json:"org_name"`
	Role    Role      `json:"role"`
	Status  string    `json:"status"`
}

// ListMemberships returns active org memberships for a user.
func (s *Service) ListMemberships(ctx context.Context, userID uuid.UUID) ([]OrgMembership, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT org_id, org_name, role, status FROM syntropy_list_memberships($1)
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OrgMembership
	for rows.Next() {
		var m OrgMembership
		if err := rows.Scan(&m.OrgID, &m.OrgName, &m.Role, &m.Status); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MemberRole is the live role in one organization. It does not mint a token.
func (s *Service) MemberRole(ctx context.Context, userID, targetOrgID uuid.UUID) (Role, error) {
	if s == nil || s.pool == nil {
		return "", fmt.Errorf("auth service not configured")
	}
	var role Role
	var orgStatus string
	err := s.pool.QueryRow(ctx, `
		SELECT role, org_status FROM syntropy_switch_member($1, $2)
	`, userID, targetOrgID).Scan(&role, &orgStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrMemberInactive
	}
	if err != nil {
		return "", err
	}
	if orgStatus != "active" {
		return "", ErrOrgNotActive
	}
	return role, nil
}

// Membership loads the login organization for a user Authula has already authenticated.
func (s *Service) Membership(ctx context.Context, userID uuid.UUID, allowPlat bool) (MemberInfo, error) {
	var email, status string
	err := s.pool.QueryRow(ctx, `SELECT email, status FROM users WHERE id = $1`, userID).Scan(&email, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MemberInfo{}, ErrInvalidCredentials
		}
		return MemberInfo{}, err
	}
	if status != "active" {
		return MemberInfo{}, ErrUserDisabled
	}
	return s.membershipOf(ctx, userID, email, allowPlat)
}

// RecordLogin stamps last_login_at. A database error is ignored.
func (s *Service) RecordLogin(ctx context.Context, userID uuid.UUID) {
	if s == nil || s.pool == nil || userID == uuid.Nil {
		return
	}
	_, _ = s.pool.Exec(ctx, `UPDATE users SET last_login_at = now() WHERE id = $1`, userID)
}

func (s *Service) membershipOf(ctx context.Context, userID uuid.UUID, email string, allowPlat bool) (MemberInfo, error) {
	var (
		orgID   *uuid.UUID
		role    *string
		outcome string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT org_id, role, outcome FROM syntropy_login_membership($1)
	`, userID).Scan(&orgID, &role, &outcome)
	if err != nil {
		return MemberInfo{}, err
	}
	switch outcome {
	case "ok":
		if orgID == nil || role == nil {
			return MemberInfo{}, ErrMemberInactive
		}
		var flag bool
		if err := s.pool.QueryRow(ctx, `SELECT is_platform_admin FROM users WHERE id = $1`, userID).Scan(&flag); err != nil {
			return MemberInfo{}, err
		}
		return MemberInfo{
			UserID:          userID,
			OrgID:           *orgID,
			Role:            Role(*role),
			Email:           email,
			IsPlatformAdmin: allowPlat && flag,
		}, nil
	case "org_not_active":
		return MemberInfo{}, ErrOrgNotActive
	default:
		return MemberInfo{}, ErrMemberInactive
	}
}

// HashPassword hashes a password with bcrypt. Staff passwords are not stored
// with this hash. Customer and agent credentials may still use it.
func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(b), nil
}
