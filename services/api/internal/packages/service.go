package packages

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrForbidden    = errors.New("forbidden")
	ErrInvalidInput = errors.New("invalid input")
)

const MinPriceKobo int64 = 5000

// Package is a sellable access product.
type Package struct {
	ID          uuid.UUID `json:"id"`
	OrgID       uuid.UUID `json:"org_id"`
	Name        string    `json:"name"`
	ServiceType string    `json:"service_type"`
	PriceKobo   int64     `json:"price_kobo"`
	DurationSec int       `json:"duration_sec"`
	DataBytes   *int64    `json:"data_bytes"`
	RateLimit   string    `json:"rate_limit"`
	SharedUsers int       `json:"shared_users"`
	FramedPool  *string   `json:"framed_pool,omitempty"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Service manages packages.
type Service struct{ pool *pgxpool.Pool }

// NewService constructs packages Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// WriteInput for create/patch.
type WriteInput struct {
	Name        string
	ServiceType string
	PriceKobo   int64
	DurationSec int
	DataBytes   *int64
	RateLimit   string
	SharedUsers int
	FramedPool  *string
	Active      *bool
}

// ValidateWrite checks price/duration rules.
func ValidateWrite(in WriteInput) error {
	if in.Name == "" || in.RateLimit == "" {
		return ErrInvalidInput
	}
	if in.ServiceType == "" {
		in.ServiceType = "hotspot"
	}
	if in.ServiceType != "hotspot" && in.ServiceType != "pppoe" {
		return ErrInvalidInput
	}
	if in.PriceKobo < MinPriceKobo {
		return ErrInvalidInput
	}
	if in.DurationSec <= 0 {
		return ErrInvalidInput
	}
	if in.SharedUsers < 1 {
		return ErrInvalidInput
	}
	return nil
}

// Create inserts a package.
func (s *Service) Create(ctx context.Context, orgID uuid.UUID, role auth.Role, in WriteInput) (Package, error) {
	if !auth.CanWriteOrg(role) {
		return Package{}, ErrForbidden
	}
	if in.ServiceType == "" {
		in.ServiceType = "hotspot"
	}
	if in.SharedUsers == 0 {
		in.SharedUsers = 1
	}
	if err := ValidateWrite(in); err != nil {
		return Package{}, err
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	var p Package
	err := s.pool.QueryRow(ctx, `
		INSERT INTO packages (org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, framed_pool, active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		RETURNING id, org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, framed_pool, active, created_at, updated_at
	`, orgID, in.Name, in.ServiceType, in.PriceKobo, in.DurationSec, in.DataBytes, in.RateLimit, in.SharedUsers, in.FramedPool, active).
		Scan(&p.ID, &p.OrgID, &p.Name, &p.ServiceType, &p.PriceKobo, &p.DurationSec, &p.DataBytes, &p.RateLimit, &p.SharedUsers, &p.FramedPool, &p.Active, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "unique") {
			return Package{}, ErrConflict
		}
		return Package{}, err
	}
	return p, nil
}

// List lists packages for org.
func (s *Service) List(ctx context.Context, orgID uuid.UUID, activeOnly bool, serviceType string) ([]Package, error) {
	q := `SELECT id, org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, framed_pool, active, created_at, updated_at
	      FROM packages WHERE org_id = $1`
	args := []any{orgID}
	if activeOnly {
		q += ` AND active = true`
	}
	if serviceType != "" {
		args = append(args, serviceType)
		q += ` AND service_type = $` + itoa(len(args))
	}
	q += ` ORDER BY price_kobo`
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Package
	for rows.Next() {
		var p Package
		if err := rows.Scan(&p.ID, &p.OrgID, &p.Name, &p.ServiceType, &p.PriceKobo, &p.DurationSec, &p.DataBytes, &p.RateLimit, &p.SharedUsers, &p.FramedPool, &p.Active, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Get loads one package.
func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (Package, error) {
	var p Package
	err := s.pool.QueryRow(ctx, `
		SELECT id, org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, framed_pool, active, created_at, updated_at
		FROM packages WHERE id = $1 AND org_id = $2
	`, id, orgID).Scan(&p.ID, &p.OrgID, &p.Name, &p.ServiceType, &p.PriceKobo, &p.DurationSec, &p.DataBytes, &p.RateLimit, &p.SharedUsers, &p.FramedPool, &p.Active, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Package{}, ErrNotFound
	}
	return p, err
}

// SoftDelete deactivates package.
func (s *Service) SoftDelete(ctx context.Context, orgID, id uuid.UUID, role auth.Role) error {
	if !auth.CanWriteOrg(role) {
		return ErrForbidden
	}
	tag, err := s.pool.Exec(ctx, `UPDATE packages SET active = false, updated_at = NOW() WHERE id = $1 AND org_id = $2`, id, orgID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListActiveForOrg portal helper.
func (s *Service) ListActiveForOrg(ctx context.Context, orgID uuid.UUID) ([]Package, error) {
	return s.List(ctx, orgID, true, "")
}

func itoa(n int) string {
	const digits = "0123456789"
	if n < 10 {
		return string(digits[n])
	}
	return itoa(n/10) + string(digits[n%10])
}
