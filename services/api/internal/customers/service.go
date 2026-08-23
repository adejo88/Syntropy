package customers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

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
	ErrBlocked      = errors.New("customer is blocked")
)

// Customer is a person record keyed by phone.
type Customer struct {
	ID                 uuid.UUID `json:"id"`
	OrgID              uuid.UUID `json:"org_id"`
	Phone              string    `json:"phone"`
	Name               *string   `json:"name,omitempty"`
	Email              *string   `json:"email,omitempty"`
	Notes              *string   `json:"notes,omitempty"`
	Status             string    `json:"status"`
	ConsentMarketing   bool      `json:"consent_marketing"`
	CreatedFrom        string    `json:"created_from"`
	ActiveEntitlements int       `json:"active_entitlements,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// Service manages customers.
type Service struct{ pool *pgxpool.Pool }

// NewService constructs customers Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// NormalizePhone returns NG 0XXXXXXXXXX or "".
func NormalizePhone(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	d := b.String()
	var out string
	switch {
	case len(d) == 11 && d[0] == '0':
		out = d
	case len(d) == 13 && strings.HasPrefix(d, "234"):
		out = "0" + d[3:]
	case len(d) == 10 && d[0] != '0':
		out = "0" + d
	default:
		return ""
	}
	if len(out) != 11 {
		return ""
	}
	return out
}

// FindOrCreate attaches a phone to a customer row. Empty phone is a no-op.
func (s *Service) FindOrCreate(ctx context.Context, orgID uuid.UUID, phone, from string) (Customer, error) {
	p := NormalizePhone(phone)
	if p == "" {
		return Customer{}, ErrInvalidInput
	}
	if from == "" {
		from = "admin"
	}
	var c Customer
	err := s.pool.QueryRow(ctx, `
		INSERT INTO customers (org_id, phone, created_from)
		VALUES ($1,$2,$3)
		ON CONFLICT (org_id, phone) DO UPDATE SET updated_at = NOW()
		RETURNING id, org_id, phone, name, email, notes, status, consent_marketing, created_from, created_at, updated_at
	`, orgID, p, from).Scan(
		&c.ID, &c.OrgID, &c.Phone, &c.Name, &c.Email, &c.Notes, &c.Status,
		&c.ConsentMarketing, &c.CreatedFrom, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return Customer{}, err
	}
	if c.Status == "blocked" {
		return c, ErrBlocked
	}
	return c, nil
}

// IsBlocked reports whether this phone is blocked in the org.
func (s *Service) IsBlocked(ctx context.Context, orgID uuid.UUID, phone string) (bool, error) {
	p := NormalizePhone(phone)
	if p == "" {
		return false, nil
	}
	var status string
	err := s.pool.QueryRow(ctx, `
		SELECT status FROM customers WHERE org_id=$1 AND phone=$2
	`, orgID, p).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return status == "blocked", nil
}

// List returns org customers newest first.
func (s *Service) List(ctx context.Context, orgID uuid.UUID, q string, limit int) ([]Customer, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	sql := `
		SELECT c.id, c.org_id, c.phone, c.name, c.email, c.notes, c.status, c.consent_marketing,
		       c.created_from, c.created_at, c.updated_at,
		       (SELECT COUNT(*) FROM entitlements e WHERE e.customer_id = c.id AND e.status IN ('active','grace'))
		FROM customers c
		WHERE c.org_id = $1 AND c.phone NOT LIKE 'erased:%'`
	args := []any{orgID}
	n := 2
	if strings.TrimSpace(q) != "" {
		sql += fmt.Sprintf(` AND (c.phone ILIKE $%d OR COALESCE(c.name,'') ILIKE $%d)`, n, n)
		args = append(args, "%"+strings.TrimSpace(q)+"%")
		n++
	}
	sql += fmt.Sprintf(` ORDER BY c.updated_at DESC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Customer
	for rows.Next() {
		var c Customer
		if err := rows.Scan(
			&c.ID, &c.OrgID, &c.Phone, &c.Name, &c.Email, &c.Notes, &c.Status,
			&c.ConsentMarketing, &c.CreatedFrom, &c.CreatedAt, &c.UpdatedAt, &c.ActiveEntitlements,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Get loads one customer.
func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (Customer, error) {
	var c Customer
	err := s.pool.QueryRow(ctx, `
		SELECT id, org_id, phone, name, email, notes, status, consent_marketing, created_from, created_at, updated_at
		FROM customers WHERE id=$1 AND org_id=$2
	`, id, orgID).Scan(
		&c.ID, &c.OrgID, &c.Phone, &c.Name, &c.Email, &c.Notes, &c.Status,
		&c.ConsentMarketing, &c.CreatedFrom, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Customer{}, ErrNotFound
	}
	return c, err
}

// Patch updates staff-editable fields.
func (s *Service) Patch(ctx context.Context, orgID, id uuid.UUID, role auth.Role, name, email, notes, status *string, consent *bool) (Customer, error) {
	if !auth.CanWriteOrg(role) {
		return Customer{}, ErrForbidden
	}
	c, err := s.Get(ctx, orgID, id)
	if err != nil {
		return Customer{}, err
	}
	if name != nil {
		v := strings.TrimSpace(*name)
		c.Name = &v
	}
	if email != nil {
		v := strings.TrimSpace(strings.ToLower(*email))
		c.Email = &v
	}
	if notes != nil {
		v := strings.TrimSpace(*notes)
		c.Notes = &v
	}
	if status != nil {
		st := strings.TrimSpace(*status)
		if st != "active" && st != "blocked" {
			return Customer{}, ErrInvalidInput
		}
		c.Status = st
	}
	if consent != nil {
		c.ConsentMarketing = *consent
	}
	err = s.pool.QueryRow(ctx, `
		UPDATE customers SET name=$3, email=$4, notes=$5, status=$6, consent_marketing=$7, updated_at=NOW()
		WHERE id=$1 AND org_id=$2
		RETURNING id, org_id, phone, name, email, notes, status, consent_marketing, created_from, created_at, updated_at
	`, id, orgID, c.Name, c.Email, c.Notes, c.Status, c.ConsentMarketing).Scan(
		&c.ID, &c.OrgID, &c.Phone, &c.Name, &c.Email, &c.Notes, &c.Status,
		&c.ConsentMarketing, &c.CreatedFrom, &c.CreatedAt, &c.UpdatedAt,
	)
	return c, err
}

// Create inserts a staff-created customer (does not grant access).
func (s *Service) Create(ctx context.Context, orgID uuid.UUID, role auth.Role, phone, name string) (Customer, error) {
	if !auth.CanWriteOrg(role) {
		return Customer{}, ErrForbidden
	}
	c, err := s.FindOrCreate(ctx, orgID, phone, "admin")
	if err != nil && !errors.Is(err, ErrBlocked) {
		return Customer{}, err
	}
	if name != "" {
		n := strings.TrimSpace(name)
		patched, err := s.Patch(ctx, orgID, c.ID, role, &n, nil, nil, nil, nil)
		if err != nil {
			return c, err
		}
		return patched, nil
	}
	return c, err
}

// AttachEntitlement sets entitlements.customer_id when the column exists.
func (s *Service) AttachEntitlement(ctx context.Context, orgID, entitlementID, customerID uuid.UUID) {
	_, _ = s.pool.Exec(ctx, `
		UPDATE entitlements SET customer_id = $3, updated_at = NOW()
		WHERE id = $1 AND org_id = $2
	`, entitlementID, orgID, customerID)
}

// Export returns a JSON document of PII + access history.
func (s *Service) Export(ctx context.Context, orgID, id uuid.UUID, role auth.Role) ([]byte, error) {
	if !auth.CanWriteOrg(role) {
		return nil, ErrForbidden
	}
	c, err := s.Get(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, status, service_type, source, starts_at, expires_at, bytes_used
		FROM entitlements WHERE org_id=$1 AND (customer_id=$2 OR phone=$3)
		ORDER BY created_at DESC LIMIT 200
	`, orgID, id, c.Phone)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type ent struct {
		ID          uuid.UUID `json:"id"`
		Status      string    `json:"status"`
		ServiceType string    `json:"service_type"`
		Source      string    `json:"source"`
		StartsAt    time.Time `json:"starts_at"`
		ExpiresAt   time.Time `json:"expires_at"`
		BytesUsed   int64     `json:"bytes_used"`
	}
	var ents []ent
	for rows.Next() {
		var e ent
		if err := rows.Scan(&e.ID, &e.Status, &e.ServiceType, &e.Source, &e.StartsAt, &e.ExpiresAt, &e.BytesUsed); err != nil {
			return nil, err
		}
		ents = append(ents, e)
	}
	return json.Marshal(map[string]any{
		"customer":     c,
		"entitlements": ents,
		"exported_at":  time.Now().UTC(),
	})
}

// Erase strips PII for NDPR. Financial rows stay without phone.
func (s *Service) Erase(ctx context.Context, orgID, id uuid.UUID, role auth.Role) error {
	if !auth.CanWriteOrg(role) {
		return ErrForbidden
	}
	c, err := s.Get(ctx, orgID, id)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE entitlements SET phone = NULL, updated_at = NOW()
		WHERE org_id = $1 AND (customer_id = $2 OR phone = $3)
	`, orgID, id, c.Phone)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE payment_intents SET phone = NULL
		WHERE org_id = $1 AND phone = $2
	`, orgID, c.Phone)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE customers SET
			phone = 'erased:' || id::text,
			name = NULL, email = NULL, notes = NULL,
			status = 'blocked', updated_at = NOW()
		WHERE id = $1 AND org_id = $2
	`, id, orgID)
	return err
}
