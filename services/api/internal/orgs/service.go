package orgs

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/kms"
)

var (
	ErrConflict     = errors.New("conflict")
	ErrNotFound     = errors.New("not found")
	ErrForbidden    = errors.New("forbidden")
	ErrInvalidInput = errors.New("invalid input")
	ErrLastOwner    = errors.New("cannot remove last owner")
	// ErrNotActive is organizations.status other than active. It is an audit
	// reason at the auth boundary, not an HTTP code.
	ErrNotActive = errors.New("organization not active")
)

// Organization is the API org profile.
type Organization struct {
	ID          uuid.UUID       `json:"id"`
	Name        string          `json:"name"`
	Status      string          `json:"status"`
	GracePolicy json.RawMessage `json:"grace_policy"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// Member is an org membership row.
type Member struct {
	ID     uuid.UUID `json:"id"`
	UserID uuid.UUID `json:"user_id"`
	Email  string    `json:"email"`
	Role   auth.Role `json:"role"`
	Status string    `json:"status"`
}

// Service implements org + membership operations.
type staffPasswords interface {
	Replace(ctx context.Context, userID uuid.UUID, email, password string) error
}

type Service struct {
	pool      *pgxpool.Pool
	kms       kms.Provider
	passwords staffPasswords
}

// WithStaffPassword stores a new owner's password in Authula after the user row commits.
func (s *Service) WithStaffPassword(p staffPasswords) *Service {
	if s != nil {
		s.passwords = p
	}
	return s
}

// NewService constructs an orgs Service.
func NewService(pool *pgxpool.Pool, provider kms.Provider) *Service {
	return &Service{pool: pool, kms: provider}
}

// Pool returns the backing pool (privacy erasure).
func (s *Service) Pool() *pgxpool.Pool { return s.pool }

// RequireActive fails closed unless organizations.status is active.
// suspended and deleted both fail. A missing row is ErrNotFound.
func (s *Service) RequireActive(ctx context.Context, orgID uuid.UUID) error {
	var status string
	err := s.pool.QueryRow(ctx, `
		SELECT status FROM organizations WHERE id = $1
	`, orgID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != "active" {
		return ErrNotActive
	}
	return nil
}

// CreateOrgRequest is onboarding payload.
type CreateOrgRequest struct {
	Name          string
	OwnerEmail    string
	OwnerPassword string
	OwnerName     string
	PlanCode      string
}

// Create creates org + owner user + membership; generates encrypted org RADIUS secret.
func (s *Service) Create(ctx context.Context, req CreateOrgRequest) (Organization, error) {
	if req.Name == "" || req.OwnerEmail == "" || len(req.OwnerPassword) < 10 {
		return Organization{}, ErrInvalidInput
	}

	// Generate RADIUS secret for dual-store later; store envelope on org now.
	// Allocate org ID first so AAD can bind ciphertext to this org.
	orgID := uuid.New()
	radiusSecret := make([]byte, 32)
	if _, err := rand.Read(radiusSecret); err != nil {
		return Organization{}, err
	}
	env, err := s.kms.Encrypt(radiusSecret, kms.AAD(orgID, kms.PurposeRadiusSecret))
	if err != nil {
		return Organization{}, err
	}
	// zero plaintext
	for i := range radiusSecret {
		radiusSecret[i] = 0
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Organization{}, err
	}
	defer tx.Rollback(ctx)

	// Set syntropy.org_id in the transaction session so RLS allows inserting this org and its child rows
	if _, err := tx.Exec(ctx, `SELECT set_config('syntropy.org_id', $1, true)`, orgID.String()); err != nil {
		return Organization{}, err
	}

	var existing uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, req.OwnerEmail).Scan(&existing)
	if err == nil {
		return Organization{}, ErrConflict
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Organization{}, err
	}

	var userID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO users (email, display_name)
		VALUES ($1, $2)
		RETURNING id
	`, req.OwnerEmail, nullIfEmpty(req.OwnerName)).Scan(&userID)
	if err != nil {
		return Organization{}, err
	}

	var org Organization
	var inserted uuid.UUID
	err = tx.QueryRow(ctx, `SELECT syntropy_insert_organization($1, $2, $3)`, orgID, req.Name, userID).Scan(&inserted)
	if err != nil {
		return Organization{}, err
	}
	if _, err = tx.Exec(ctx, `SELECT set_config('syntropy.org_id', $1, true)`, inserted.String()); err != nil {
		return Organization{}, err
	}
	err = tx.QueryRow(ctx, `
		UPDATE organizations SET
			radius_secret_ciphertext = $2,
			radius_secret_dek_wrapped = $3,
			radius_secret_kms_key_id = $4,
			radius_secret_key_version = $5,
			updated_at = NOW()
		WHERE id = $1
		RETURNING id, name, status, grace_policy, created_at, updated_at
	`, inserted, env.Ciphertext, env.DEKWrapped, env.KeyID, env.KeyVersion).Scan(
		&org.ID, &org.Name, &org.Status, &org.GracePolicy, &org.CreatedAt, &org.UpdatedAt,
	)
	if err != nil {
		return Organization{}, err
	}
	// Same transaction as the company, after the tenant GUC is set: a company
	// created by the current tools is operator/active and is not blocked.
	if _, err = tx.Exec(ctx, `
		INSERT INTO org_subscriptions (org_id, status, billing_source)
		VALUES ($1, 'active', 'operator')
		ON CONFLICT (org_id) DO NOTHING
	`, inserted); err != nil {
		return Organization{}, err
	}

	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1, $2, 'user', 'org.create', 'organization', $1, '{}'::jsonb)
	`, org.ID, userID)

	// SaaS subscription: assign selected monthly plan or default to lowest active plan on 14-day free trial.
	var subPlanID *uuid.UUID
	reqPlan := strings.TrimSpace(req.PlanCode)
	if reqPlan != "" {
		_ = tx.QueryRow(ctx, `
			SELECT id FROM platform_plans
			WHERE code = $1 AND active AND interval = 'monthly' AND amount_kobo IS NOT NULL
			LIMIT 1
		`, reqPlan).Scan(&subPlanID)
	}
	if subPlanID == nil {
		_ = tx.QueryRow(ctx, `
			SELECT id FROM platform_plans
			WHERE active AND interval = 'monthly' AND amount_kobo IS NOT NULL
			ORDER BY amount_kobo ASC
			LIMIT 1
		`).Scan(&subPlanID)
	}

	if subPlanID != nil {
		_, _ = tx.Exec(ctx, `
			INSERT INTO org_subscriptions (org_id, plan_id, status, billing_source, trial_ends_at)
			VALUES ($1, $2, 'trialing', 'paystack', now() + interval '14 days')
			ON CONFLICT (org_id) DO NOTHING
		`, org.ID, *subPlanID)
	} else {
		_, _ = tx.Exec(ctx, `
			INSERT INTO org_subscriptions (org_id, status, billing_source)
			VALUES ($1, 'active', 'operator')
			ON CONFLICT (org_id) DO NOTHING
		`, org.ID)
	}

	if err := tx.Commit(ctx); err != nil {
		return Organization{}, err
	}
	if s.passwords != nil {
		if err := s.passwords.Replace(ctx, userID, req.OwnerEmail, req.OwnerPassword); err != nil {
			return Organization{}, err
		}
	}
	return org, nil
}

// Get returns org by id.
func (s *Service) Get(ctx context.Context, orgID uuid.UUID) (Organization, error) {
	var org Organization
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, status, grace_policy, created_at, updated_at
		FROM organizations WHERE id = $1 AND status <> 'deleted'
	`, orgID).Scan(&org.ID, &org.Name, &org.Status, &org.GracePolicy, &org.CreatedAt, &org.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Organization{}, ErrNotFound
	}
	return org, err
}

// PatchRequest for org profile.
type PatchRequest struct {
	Name        *string
	GracePolicy json.RawMessage
}

// Patch updates name and/or grace_policy.
func (s *Service) Patch(ctx context.Context, orgID, actor uuid.UUID, role auth.Role, req PatchRequest) (Organization, error) {
	if !auth.CanWriteOrg(role) {
		return Organization{}, ErrForbidden
	}
	org, err := s.Get(ctx, orgID)
	if err != nil {
		return Organization{}, err
	}
	name := org.Name
	if req.Name != nil && *req.Name != "" {
		name = *req.Name
	}
	gp := org.GracePolicy
	if len(req.GracePolicy) > 0 {
		if !json.Valid(req.GracePolicy) {
			return Organization{}, ErrInvalidInput
		}
		gp = req.GracePolicy
	}
	err = s.pool.QueryRow(ctx, `
		UPDATE organizations SET name = $2, grace_policy = $3, updated_at = NOW()
		WHERE id = $1
		RETURNING id, name, status, grace_policy, created_at, updated_at
	`, orgID, name, gp).Scan(&org.ID, &org.Name, &org.Status, &org.GracePolicy, &org.CreatedAt, &org.UpdatedAt)
	if err != nil {
		return Organization{}, err
	}
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id)
		VALUES ($1, $2, 'user', 'org.update', 'organization', $1)
	`, orgID, actor)
	return org, nil
}

// ListMembers lists org members.
func (s *Service) ListMembers(ctx context.Context, orgID uuid.UUID) ([]Member, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT m.id, m.user_id, u.email, m.role, m.status
		FROM org_members m
		JOIN users u ON u.id = m.user_id
		WHERE m.org_id = $1
		ORDER BY m.created_at
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.ID, &m.UserID, &m.Email, &m.Role, &m.Status); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// InviteMember adds a member (lab-friendly: optional password creates user).
func (s *Service) InviteMember(ctx context.Context, orgID, actor uuid.UUID, role auth.Role, email string, memberRole auth.Role, password string) (Member, error) {
	if !auth.CanManageMembers(role) {
		return Member{}, ErrForbidden
	}
	if email == "" {
		return Member{}, ErrInvalidInput
	}
	if _, ok := auth.ParseInviteRole(string(memberRole)); !ok {
		return Member{}, fmt.Errorf("%w: role must be admin, cashier, or viewer", ErrInvalidInput)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Member{}, err
	}
	defer tx.Rollback(ctx)

	var userID uuid.UUID
	created := false
	err = tx.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		if password == "" || len(password) < 10 {
			return Member{}, fmt.Errorf("%w: password required for new user (min 10)", ErrInvalidInput)
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO users (email) VALUES ($1) RETURNING id
		`, email).Scan(&userID); err != nil {
			return Member{}, err
		}
		created = true
	} else if err != nil {
		return Member{}, err
	}

	var m Member
	err = tx.QueryRow(ctx, `
		INSERT INTO org_members (org_id, user_id, role, status, joined_at)
		VALUES ($1, $2, $3, 'active', NOW())
		RETURNING id, user_id, role, status
	`, orgID, userID, memberRole).Scan(&m.ID, &m.UserID, &m.Role, &m.Status)
	if err != nil {
		if isUniqueViolation(err) {
			return Member{}, ErrConflict
		}
		return Member{}, err
	}
	m.Email = email
	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1, $2, 'user', 'member.invite', 'org_member', $3, jsonb_build_object('email', $4::text))
	`, orgID, actor, m.ID, email)
	if err := tx.Commit(ctx); err != nil {
		return Member{}, err
	}
	if created && s.passwords != nil {
		if err := s.passwords.Replace(ctx, userID, email, password); err != nil {
			return Member{}, err
		}
	}
	return m, nil
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func isUniqueViolation(err error) bool {
	// pgx/pgconn: SQLSTATE 23505
	return err != nil && (contains(err.Error(), "23505") || contains(err.Error(), "unique"))
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 ||
		(func() bool {
			for i := 0; i+len(sub) <= len(s); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
			return false
		})())
}
