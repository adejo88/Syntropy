package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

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
)

// Service handles member authentication against Postgres.
type Service struct {
	pool   *pgxpool.Pool
	tokens *TokenService
	mfa    kms.Provider
}

// WithMFA sets the KMS provider that opens TOTP secrets. Without it a user
// with TOTP on cannot sign in (fail closed).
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

// IssueForMember issues access+refresh for a known membership (post-onboarding).
// Onboarding is not the admin origin, so plat stays false.
func (s *Service) IssueForMember(ctx context.Context, userID, orgID uuid.UUID, role Role, email string) (TokenPair, error) {
	return s.issuePair(ctx, userID, orgID, role, email, false)
}

// SwitchOrg re-issues tokens scoped to another org the user belongs to.
// The target organization must be active. A non-active org is ErrOrgNotActive,
// not a new client code.
func (s *Service) SwitchOrg(ctx context.Context, userID, targetOrgID uuid.UUID, email string) (TokenPair, error) {
	var role Role
	var orgStatus string
	err := s.pool.QueryRow(ctx, `
		SELECT role, org_status FROM syntropy_switch_member($1, $2)
	`, userID, targetOrgID).Scan(&role, &orgStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return TokenPair{}, ErrMemberInactive
	}
	if err != nil {
		return TokenPair{}, err
	}
	if orgStatus != "active" {
		return TokenPair{}, ErrOrgNotActive
	}
	return s.issuePair(ctx, userID, targetOrgID, role, email, false)
}

// Login authenticates email/password and returns tokens for the user's primary active membership.
// If multiple orgs, prefers the most recently joined; Phase 0 assumes single-org onboarding.
// allowPlat mints plat from users.is_platform_admin. Callers pass true only for
// the admin origin. A syntropy.com.ng login passes false.
func (s *Service) Login(ctx context.Context, email, password string, allowPlat bool) (TokenPair, error) {
	return s.LoginCode(ctx, email, password, "", allowPlat)
}

// LoginCode is Login with a TOTP code for accounts that have TOTP on (FR-50).
func (s *Service) LoginCode(ctx context.Context, email, password, totpCode string, allowPlat bool) (TokenPair, error) {
	var (
		userID       uuid.UUID
		passwordHash string
		status       string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT id, password_hash, status FROM users WHERE email = $1
	`, email).Scan(&userID, &passwordHash, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TokenPair{}, ErrInvalidCredentials
		}
		return TokenPair{}, err
	}
	if status != "active" {
		return TokenPair{}, ErrUserDisabled
	}
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)); err != nil {
		return TokenPair{}, ErrInvalidCredentials
	}
	st, err := LoadTOTP(ctx, s.pool, userID)
	if err != nil {
		return TokenPair{}, err
	}
	if st.Enabled {
		if strings.TrimSpace(totpCode) == "" {
			return TokenPair{}, ErrMFARequired
		}
		if err := CheckTOTP(ctx, s.pool, s.mfa, userID, st, totpCode, time.Now()); err != nil {
			return TokenPair{}, err
		}
	}

	var (
		orgID   *uuid.UUID
		role    *string
		outcome string
	)
	err = s.pool.QueryRow(ctx, `
		SELECT org_id, role, outcome FROM syntropy_login_membership($1)
	`, userID).Scan(&orgID, &role, &outcome)
	if err != nil {
		return TokenPair{}, err
	}
	switch outcome {
	case "ok":
		if orgID == nil || role == nil {
			return TokenPair{}, ErrMemberInactive
		}
		pair, err := s.issuePair(ctx, userID, *orgID, Role(*role), email, allowPlat)
		if err == nil {
			// FR-52: last sign-in for the console. Best effort.
			_, _ = s.pool.Exec(ctx, `UPDATE users SET last_login_at = now() WHERE id = $1`, userID)
		}
		return pair, err
	case "org_not_active":
		return TokenPair{}, ErrOrgNotActive
	default:
		return TokenPair{}, ErrMemberInactive
	}
}

func (s *Service) issuePair(ctx context.Context, userID, orgID uuid.UUID, role Role, email string, allowPlat bool) (TokenPair, error) {
	var flag bool
	if err := s.pool.QueryRow(ctx, `SELECT is_platform_admin FROM users WHERE id = $1`, userID).Scan(&flag); err != nil {
		return TokenPair{}, err
	}
	plat := allowPlat && flag
	access, exp, err := s.tokens.IssueAccessFull(userID, orgID, role, email, "member", plat)
	if err != nil {
		return TokenPair{}, err
	}
	raw, hash, err := NewRefreshToken()
	if err != nil {
		return TokenPair{}, err
	}
	expiresAt := time.Now().UTC().Add(s.tokens.RefreshTTL())
	_, err = s.pool.Exec(ctx, `
		INSERT INTO refresh_tokens (user_id, org_id, token_hash, expires_at)
		VALUES ($1, $2, $3, $4)
	`, userID, orgID, hash, expiresAt)
	if err != nil {
		return TokenPair{}, err
	}
	return TokenPair{
		AccessToken:  access,
		RefreshToken: raw,
		ExpiresIn:    int(time.Until(exp).Seconds()),
		Member: MemberInfo{
			UserID:          userID,
			OrgID:           orgID,
			Role:            role,
			Email:           email,
			IsPlatformAdmin: plat,
		},
	}, nil
}

// Refresh rotates refresh token and issues a new access token.
// allowPlat mints plat from users.is_platform_admin. JSON-body refresh passes
// false. Cookie refresh passes true only for the admin origin.
func (s *Service) Refresh(ctx context.Context, refreshRaw string, allowPlat bool) (TokenPair, error) {
	hash := HashRefreshToken(refreshRaw)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return TokenPair{}, err
	}
	defer tx.Rollback(ctx)

	var (
		id     uuid.UUID
		userID uuid.UUID
		orgID  uuid.UUID
		exp    time.Time
		rev    *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT id, user_id, org_id, expires_at, revoked_at
		FROM refresh_tokens WHERE token_hash = $1
		FOR UPDATE
	`, hash).Scan(&id, &userID, &orgID, &exp, &rev)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TokenPair{}, ErrInvalidRefresh
		}
		return TokenPair{}, err
	}
	if rev != nil || time.Now().UTC().After(exp) {
		return TokenPair{}, ErrInvalidRefresh
	}

	var (
		email     string
		role      Role
		status    string
		uStat     string
		plat      bool
		orgStatus string
	)
	err = tx.QueryRow(ctx, `
		SELECT email, user_status, is_platform_admin, role, member_status, org_status
		FROM syntropy_refresh_member($1, $2)
	`, userID, orgID).Scan(&email, &uStat, &plat, &role, &status, &orgStatus)
	if err != nil {
		return TokenPair{}, ErrInvalidRefresh
	}
	if uStat != "active" || status != "active" {
		return TokenPair{}, ErrInvalidRefresh
	}
	if orgStatus != "active" {
		return TokenPair{}, ErrOrgNotActive
	}

	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = NOW() WHERE id = $1`, id); err != nil {
		return TokenPair{}, err
	}

	mint := allowPlat && plat
	access, aexp, err := s.tokens.IssueAccessFull(userID, orgID, role, email, "member", mint)
	if err != nil {
		return TokenPair{}, err
	}
	newRaw, newHash, err := NewRefreshToken()
	if err != nil {
		return TokenPair{}, err
	}
	newExp := time.Now().UTC().Add(s.tokens.RefreshTTL())
	if _, err := tx.Exec(ctx, `
		INSERT INTO refresh_tokens (user_id, org_id, token_hash, expires_at)
		VALUES ($1, $2, $3, $4)
	`, userID, orgID, newHash, newExp); err != nil {
		return TokenPair{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return TokenPair{}, err
	}
	return TokenPair{
		AccessToken:  access,
		RefreshToken: newRaw,
		ExpiresIn:    int(time.Until(aexp).Seconds()),
		Member: MemberInfo{
			UserID:          userID,
			OrgID:           orgID,
			Role:            role,
			Email:           email,
			IsPlatformAdmin: mint,
		},
	}, nil
}

// Logout revokes a refresh token if provided; always succeeds for access-only logout.
func (s *Service) Logout(ctx context.Context, refreshRaw string) error {
	if refreshRaw == "" {
		return nil
	}
	hash := HashRefreshToken(refreshRaw)
	_, err := s.pool.Exec(ctx, `
		UPDATE refresh_tokens SET revoked_at = NOW()
		WHERE token_hash = $1 AND revoked_at IS NULL
	`, hash)
	return err
}

// HashPassword hashes a password with bcrypt.
func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(b), nil
}
