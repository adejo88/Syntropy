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
	"github.com/salanium/syntropy/services/api/internal/platformbilling"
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
	ID                  uuid.UUID  `json:"id"`
	OrgID               uuid.UUID  `json:"org_id"`
	Name                string     `json:"name"`
	ServiceType         string     `json:"service_type"`
	PriceKobo           int64      `json:"price_kobo"`
	DurationSec         int        `json:"duration_sec"`
	DataBytes           *int64     `json:"data_bytes"`
	RateLimit           string     `json:"rate_limit"`
	SharedUsers         int        `json:"shared_users"`
	FramedPool          *string    `json:"framed_pool,omitempty"`
	FUPRateLimit        *string    `json:"fup_rate_limit,omitempty"`
	FUPThresholdBytes   *int64     `json:"fup_threshold_bytes,omitempty"`
	PromoCode           *string    `json:"promo_code,omitempty"`
	PromoPercent        *int       `json:"promo_percent,omitempty"`
	PromoMaxRedemptions *int       `json:"promo_max_redemptions,omitempty"`
	PromoExpiresAt      *time.Time `json:"promo_expires_at,omitempty"`
	Active              bool       `json:"active"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// Service manages packages.
type Service struct {
	pool            *pgxpool.Pool
	platformBilling bool
}

// NewService constructs packages Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// WithPlatformBilling turns on the sell gate. Off by default.
func (s *Service) WithPlatformBilling(on bool) *Service {
	s.platformBilling = on
	return s
}

// WriteInput for create/patch.
type WriteInput struct {
	Name                string
	ServiceType         string
	PriceKobo           int64
	DurationSec         int
	DataBytes           *int64
	RateLimit           string
	SharedUsers         int
	FramedPool          *string
	FUPRateLimit        *string
	FUPThresholdBytes   *int64
	PromoCode           *string
	PromoPercent        *int
	PromoMaxRedemptions *int
	PromoExpiresAt      *time.Time
	Active              *bool
}

const packageSelectCols = `id, org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, framed_pool,
	fup_rate_limit, fup_threshold_bytes, promo_code, promo_percent, promo_max_redemptions, promo_expires_at,
	active, created_at, updated_at`

func scanPackage(row pgx.Row) (Package, error) {
	var p Package
	err := row.Scan(
		&p.ID, &p.OrgID, &p.Name, &p.ServiceType, &p.PriceKobo, &p.DurationSec, &p.DataBytes, &p.RateLimit, &p.SharedUsers, &p.FramedPool,
		&p.FUPRateLimit, &p.FUPThresholdBytes, &p.PromoCode, &p.PromoPercent, &p.PromoMaxRedemptions, &p.PromoExpiresAt,
		&p.Active, &p.CreatedAt, &p.UpdatedAt,
	)
	return p, err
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
	if in.PromoPercent != nil && (*in.PromoPercent < 1 || *in.PromoPercent > 100) {
		return ErrInvalidInput
	}
	return nil
}

// Create inserts a package.
func (s *Service) Create(ctx context.Context, orgID uuid.UUID, role auth.Role, in WriteInput) (Package, error) {
	if !auth.CanWriteOrg(role) {
		return Package{}, ErrForbidden
	}
	if s.platformBilling {
		if err := platformbilling.Allow(ctx, s.pool, orgID, platformbilling.ActSell); err != nil {
			return Package{}, err
		}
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
	var promoCode *string
	if in.PromoCode != nil {
		c := strings.TrimSpace(*in.PromoCode)
		if c != "" {
			promoCode = &c
		}
	}
	row := s.pool.QueryRow(ctx, `
		INSERT INTO packages (
			org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, framed_pool,
			fup_rate_limit, fup_threshold_bytes, promo_code, promo_percent, promo_max_redemptions, promo_expires_at, active
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
		RETURNING `+packageSelectCols+`
	`, orgID, in.Name, in.ServiceType, in.PriceKobo, in.DurationSec, in.DataBytes, in.RateLimit, in.SharedUsers, in.FramedPool,
		in.FUPRateLimit, in.FUPThresholdBytes, promoCode, in.PromoPercent, in.PromoMaxRedemptions, in.PromoExpiresAt, active)
	p, err := scanPackage(row)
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
	q := `SELECT ` + packageSelectCols + ` FROM packages WHERE org_id = $1`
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
		if err := rows.Scan(
			&p.ID, &p.OrgID, &p.Name, &p.ServiceType, &p.PriceKobo, &p.DurationSec, &p.DataBytes, &p.RateLimit, &p.SharedUsers, &p.FramedPool,
			&p.FUPRateLimit, &p.FUPThresholdBytes, &p.PromoCode, &p.PromoPercent, &p.PromoMaxRedemptions, &p.PromoExpiresAt,
			&p.Active, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Get loads one package.
func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (Package, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT `+packageSelectCols+` FROM packages WHERE id = $1 AND org_id = $2
	`, id, orgID)
	p, err := scanPackage(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Package{}, ErrNotFound
	}
	return p, err
}

// Patch updates a package.
func (s *Service) Patch(ctx context.Context, orgID, id uuid.UUID, role auth.Role, in WriteInput) (Package, error) {
	if !auth.CanWriteOrg(role) {
		return Package{}, ErrForbidden
	}
	cur, err := s.Get(ctx, orgID, id)
	if err != nil {
		return Package{}, err
	}
	// Merge with existing
	if in.Name == "" {
		in.Name = cur.Name
	}
	if in.ServiceType == "" {
		in.ServiceType = cur.ServiceType
	}
	if in.PriceKobo == 0 {
		in.PriceKobo = cur.PriceKobo
	}
	if in.DurationSec == 0 {
		in.DurationSec = cur.DurationSec
	}
	if in.RateLimit == "" {
		in.RateLimit = cur.RateLimit
	}
	if in.SharedUsers == 0 {
		in.SharedUsers = cur.SharedUsers
	}
	if in.DataBytes == nil {
		in.DataBytes = cur.DataBytes
	}
	if in.FramedPool == nil {
		in.FramedPool = cur.FramedPool
	}
	if in.FUPRateLimit == nil {
		in.FUPRateLimit = cur.FUPRateLimit
	}
	if in.FUPThresholdBytes == nil {
		in.FUPThresholdBytes = cur.FUPThresholdBytes
	}
	if in.PromoCode == nil {
		in.PromoCode = cur.PromoCode
	}
	if in.PromoPercent == nil {
		in.PromoPercent = cur.PromoPercent
	}
	if in.PromoMaxRedemptions == nil {
		in.PromoMaxRedemptions = cur.PromoMaxRedemptions
	}
	if in.PromoExpiresAt == nil {
		in.PromoExpiresAt = cur.PromoExpiresAt
	}
	active := cur.Active
	if in.Active != nil {
		active = *in.Active
	}
	if err := ValidateWrite(in); err != nil {
		return Package{}, err
	}
	row := s.pool.QueryRow(ctx, `
		UPDATE packages SET
			name = $3, service_type = $4, price_kobo = $5, duration_sec = $6, data_bytes = $7,
			rate_limit = $8, shared_users = $9, framed_pool = $10,
			fup_rate_limit = $11, fup_threshold_bytes = $12,
			promo_code = $13, promo_percent = $14, promo_max_redemptions = $15, promo_expires_at = $16,
			active = $17, updated_at = NOW()
		WHERE id = $1 AND org_id = $2
		RETURNING `+packageSelectCols+`
	`, id, orgID, in.Name, in.ServiceType, in.PriceKobo, in.DurationSec, in.DataBytes, in.RateLimit, in.SharedUsers, in.FramedPool,
		in.FUPRateLimit, in.FUPThresholdBytes, in.PromoCode, in.PromoPercent, in.PromoMaxRedemptions, in.PromoExpiresAt, active)
	p, err := scanPackage(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Package{}, ErrNotFound
	}
	if err != nil {
		if strings.Contains(err.Error(), "unique") {
			return Package{}, ErrConflict
		}
		return Package{}, err
	}
	return p, nil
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

// ListActiveForOrg returns active packages a guest on siteID can buy.
// site_id NULL is every site of the org. Another site's package is omitted.
func (s *Service) ListActiveForOrg(ctx context.Context, orgID, siteID uuid.UUID) ([]Package, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+packageSelectCols+` FROM packages
		WHERE org_id = $1 AND active = true AND (site_id IS NULL OR site_id = $2)
		ORDER BY price_kobo
	`, orgID, siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Package
	for rows.Next() {
		p, err := scanPackage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func itoa(n int) string {
	const digits = "0123456789"
	if n < 10 {
		return string(digits[n])
	}
	return itoa(n/10) + string(digits[n%10])
}
