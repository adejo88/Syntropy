package platformadmin

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

// protectedOrgID is the production organization. Suspend, delete, and export
// refuse it. Tests use a different organization and do not update this id.
var protectedOrgID = uuid.MustParse("506a3ec4-2337-492c-9897-8a0d213bace8")

var (
	ErrNotFound       = errors.New("platformadmin: not found")
	ErrExportNotFound = errors.New("platformadmin: export not found")
	ErrNameMismatch   = errors.New("platformadmin: name mismatch")
	ErrLiveOrg        = errors.New("platformadmin: live org protected")
	ErrConfirm        = errors.New("platformadmin: delete not confirmed")
	ErrUserNotFound   = errors.New("platformadmin: user not found")
	ErrUserNotActive  = errors.New("platformadmin: user not active")
	ErrNoMembership   = errors.New("platformadmin: no active membership")
	ErrLastAdmin      = errors.New("platformadmin: last platform admin")
	ErrNotAdmin       = errors.New("platformadmin: not a platform admin")
	ErrForbidden      = errors.New("platformadmin: platform admin required")
	ErrInvalidInput   = errors.New("platformadmin: invalid input")
	ErrDuplicateCode  = errors.New("platformadmin: plan code already exists")
	ErrPlanInUse      = errors.New("platformadmin: plan in use by subscriptions")
	ErrNoSubscription = errors.New("platformadmin: no subscription")
)

// Org is a comprehensive platform directory row.
type Org struct {
	ID                 uuid.UUID  `json:"id"`
	Name               string     `json:"name"`
	Status             string     `json:"status"`
	CreatedAt          time.Time  `json:"created_at"`
	SubscriptionStatus string     `json:"subscription_status"`
	BillingSource      string     `json:"billing_source"`
	TrialEndsAt        *time.Time `json:"trial_ends_at,omitempty"`
	CurrentPeriodEnd   *time.Time `json:"current_period_end,omitempty"`
	PlanID             *uuid.UUID `json:"plan_id,omitempty"`
	PlanCode           *string    `json:"plan_code,omitempty"`
	PlanName           *string    `json:"plan_name,omitempty"`
	AmountKobo         *int64     `json:"amount_kobo,omitempty"`
	Currency           *string    `json:"currency,omitempty"`
	MaxSites           *int       `json:"max_sites,omitempty"`
	MaxRouters         *int       `json:"max_routers,omitempty"`
	OwnerEmail         *string    `json:"owner_email,omitempty"`
	OwnerName          *string    `json:"owner_name,omitempty"`
	SitesCount         int        `json:"sites_count"`
	RoutersCount       int        `json:"routers_count"`
}

// Service is the platform directory, status, export, and admin-flag API.
type Service struct {
	pool   *pgxpool.Pool
	tokens *auth.TokenService
}

// NewService constructs the platform org service.
func NewService(pool *pgxpool.Pool, tokens *auth.TokenService) *Service {
	return &Service{pool: pool, tokens: tokens}
}

// List returns every organization when the platform GUC is on.
func (s *Service) List(ctx context.Context) ([]Org, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT 
			id, name, status, created_at, subscription_status, billing_source,
			trial_ends_at, current_period_end, plan_id, plan_code, amount_kobo, currency,
			max_sites, max_routers, owner_email, owner_name, sites_count, routers_count
		FROM platform_list_directory()
	`)
	if err != nil {
		return s.listFallback(ctx)
	}
	defer rows.Close()

	out := []Org{}
	for rows.Next() {
		var o Org
		if err := rows.Scan(
			&o.ID, &o.Name, &o.Status, &o.CreatedAt, &o.SubscriptionStatus, &o.BillingSource,
			&o.TrialEndsAt, &o.CurrentPeriodEnd, &o.PlanID, &o.PlanCode, &o.AmountKobo, &o.Currency,
			&o.MaxSites, &o.MaxRouters, &o.OwnerEmail, &o.OwnerName, &o.SitesCount, &o.RoutersCount,
		); err != nil {
			return nil, err
		}
		if o.PlanCode != nil && *o.PlanCode != "" {
			name := formatPlanName(*o.PlanCode)
			o.PlanName = &name
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Service) listFallback(ctx context.Context) ([]Org, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, status, created_at FROM platform_list_organizations()
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Org{}
	for rows.Next() {
		var o Org
		if err := rows.Scan(&o.ID, &o.Name, &o.Status, &o.CreatedAt); err != nil {
			return nil, err
		}
		o.SubscriptionStatus = "none"
		o.BillingSource = "operator"
		out = append(out, o)
	}
	return out, rows.Err()
}

// Get returns one organization, or ErrNotFound.
func (s *Service) Get(ctx context.Context, orgID uuid.UUID) (Org, error) {
	var o Org
	err := s.pool.QueryRow(ctx, `
		SELECT 
			id, name, status, created_at, subscription_status, billing_source,
			trial_ends_at, current_period_end, plan_id, plan_code, amount_kobo, currency,
			max_sites, max_routers, owner_email, owner_name, sites_count, routers_count
		FROM platform_list_directory() WHERE id = $1
	`, orgID).Scan(
		&o.ID, &o.Name, &o.Status, &o.CreatedAt, &o.SubscriptionStatus, &o.BillingSource,
		&o.TrialEndsAt, &o.CurrentPeriodEnd, &o.PlanID, &o.PlanCode, &o.AmountKobo, &o.Currency,
		&o.MaxSites, &o.MaxRouters, &o.OwnerEmail, &o.OwnerName, &o.SitesCount, &o.RoutersCount,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Org{}, ErrNotFound
		}
		ferr := s.pool.QueryRow(ctx, `
			SELECT id, name, status, created_at FROM platform_list_organizations() WHERE id = $1
		`, orgID).Scan(&o.ID, &o.Name, &o.Status, &o.CreatedAt)
		if ferr != nil {
			if errors.Is(ferr, pgx.ErrNoRows) {
				return Org{}, ErrNotFound
			}
			return Org{}, ferr
		}
		o.SubscriptionStatus = "none"
		o.BillingSource = "operator"
	}
	if o.PlanCode != nil && *o.PlanCode != "" {
		name := formatPlanName(*o.PlanCode)
		o.PlanName = &name
	}
	return o, nil
}

func formatPlanName(code string) string {
	switch code {
	case "starter-monthly":
		return "Starter"
	case "growth-monthly":
		return "Growth"
	case "scale-monthly":
		return "Scale"
	case "enterprise-monthly":
		return "Enterprise"
	default:
		name := strings.ReplaceAll(strings.TrimSuffix(code, "-monthly"), "-", " ")
		if name == "" {
			return "Plan"
		}
		return strings.ToUpper(name[:1]) + name[1:]
	}
}

// SetStatus confirms the organization name and calls the platform definer.
// status is suspended, active (restore), or deleted. Delete also requires
// confirm == "delete". The production org cannot be suspended or deleted.
func (s *Service) SetStatus(ctx context.Context, actor, orgID uuid.UUID, status, confirmName, confirm string) error {
	if status != "active" && orgID == protectedOrgID {
		return ErrLiveOrg
	}
	org, err := s.Get(ctx, orgID)
	if err != nil {
		return err
	}
	if org.Name != confirmName {
		return ErrNameMismatch
	}
	if status == "deleted" && confirm != "delete" {
		return ErrConfirm
	}
	_, err = s.pool.Exec(ctx, `SELECT syntropy_platform_set_org_status($1, $2, $3)`, orgID, status, actor)
	return mapDBErr(err)
}

// StartSupport audits entry and returns a 15-minute viewer token. No refresh.
func (s *Service) StartSupport(ctx context.Context, actor, orgID uuid.UUID, email string) (string, time.Time, error) {
	if _, err := s.Get(ctx, orgID); err != nil {
		return "", time.Time{}, err
	}
	if _, err := s.pool.Exec(ctx, `
		SELECT syntropy_platform_audit($1, $2, 'platform.support_enter', 'organization', $1, '{"ttl_sec":900}'::jsonb)
	`, orgID, actor); err != nil {
		return "", time.Time{}, mapDBErr(err)
	}
	token, exp, err := s.tokens.IssueSupportAccess(actor, orgID, email)
	if err != nil {
		return "", time.Time{}, err
	}
	return token, exp, nil
}

// EndSupport audits exit. The caller is the original platform token.
func (s *Service) EndSupport(ctx context.Context, actor, orgID uuid.UUID) error {
	if _, err := s.Get(ctx, orgID); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `
		SELECT syntropy_platform_audit($1, $2, 'platform.support_exit', 'organization', $1, '{}'::jsonb)
	`, orgID, actor)
	return mapDBErr(err)
}

// Export gzips the org document and stores it. The gzip is not returned.
func (s *Service) Export(ctx context.Context, actor, orgID uuid.UUID) (uuid.UUID, error) {
	if orgID == protectedOrgID {
		return uuid.Nil, ErrLiveOrg
	}
	var doc []byte
	if err := s.pool.QueryRow(ctx, `SELECT syntropy_platform_org_export_document($1)`, orgID).Scan(&doc); err != nil {
		return uuid.Nil, mapDBErr(err)
	}
	if len(doc) == 0 || string(doc) == "null" {
		return uuid.Nil, ErrNotFound
	}
	payload, err := gzipBytes(doc)
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	if err := s.pool.QueryRow(ctx, `SELECT syntropy_platform_store_org_export($1, $2, $3)`, orgID, actor, payload).Scan(&id); err != nil {
		return uuid.Nil, mapDBErr(err)
	}
	return id, nil
}

// ReadExport loads one payload. The row stays until ConsumeExport.
func (s *Service) ReadExport(ctx context.Context, orgID, exportID uuid.UUID) ([]byte, error) {
	var payload []byte
	err := s.pool.QueryRow(ctx, `
		SELECT payload FROM platform_org_exports WHERE id = $1 AND org_id = $2
	`, exportID, orgID).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrExportNotFound
	}
	if err != nil {
		return nil, mapDBErr(err)
	}
	if len(payload) == 0 {
		return nil, ErrNotFound
	}
	return payload, nil
}

// ConsumeExport audits the download and deletes the row.
func (s *Service) ConsumeExport(ctx context.Context, actor, orgID, exportID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `SELECT syntropy_platform_consume_org_export($1, $2, $3)`, orgID, exportID, actor)
	return mapDBErr(err)
}

// GrantAdmin sets is_platform_admin on an existing active member.
// It does not create a user or an organization.
func (s *Service) GrantAdmin(ctx context.Context, actor uuid.UUID, email string) (uuid.UUID, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" || !strings.Contains(email, "@") {
		return uuid.Nil, ErrInvalidInput
	}
	var userText *string
	var outcome string
	err := s.pool.QueryRow(ctx, `SELECT user_id::text, outcome FROM syntropy_platform_grant_admin($1, $2)`, actor, email).Scan(&userText, &outcome)
	if err != nil {
		return uuid.Nil, mapDBErr(err)
	}
	switch outcome {
	case "ok":
		if userText == nil {
			return uuid.Nil, ErrUserNotFound
		}
		id, err := uuid.Parse(*userText)
		if err != nil {
			return uuid.Nil, err
		}
		return id, nil
	case "not_found":
		return uuid.Nil, ErrUserNotFound
	case "not_active":
		return uuid.Nil, ErrUserNotActive
	case "no_membership":
		return uuid.Nil, ErrNoMembership
	default:
		return uuid.Nil, fmt.Errorf("platformadmin: grant %s", outcome)
	}
}

// RevokeAdmin clears is_platform_admin. The last flag cannot be cleared.
func (s *Service) RevokeAdmin(ctx context.Context, actor, userID uuid.UUID) error {
	var outcome string
	if err := s.pool.QueryRow(ctx, `SELECT syntropy_platform_revoke_admin($1, $2)`, actor, userID).Scan(&outcome); err != nil {
		return mapDBErr(err)
	}
	switch outcome {
	case "ok":
		return nil
	case "not_found":
		return ErrUserNotFound
	case "not_admin":
		return ErrNotAdmin
	case "last_admin":
		return ErrLastAdmin
	default:
		return fmt.Errorf("platformadmin: revoke %s", outcome)
	}
}

// SweepExpiredExports deletes export payloads older than 24 hours.
// syntropy_worker bypasses RLS. syntropy_app without the platform GUC deletes nothing.
func SweepExpiredExports(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	tag, err := pool.Exec(ctx, `
		DELETE FROM platform_org_exports WHERE created_at < now() - interval '24 hours'
	`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func gzipBytes(raw []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		_ = zw.Close()
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func mapDBErr(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "42501":
			return ErrForbidden
		case "P0002":
			return ErrNotFound
		case "P0001":
			if strings.Contains(pgErr.Message, "live org") {
				return ErrLiveOrg
			}
		}
	}
	return err
}
