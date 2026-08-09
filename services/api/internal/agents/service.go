package agents

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrConflict          = errors.New("conflict")
	ErrForbidden         = errors.New("forbidden")
	ErrInvalidInput      = errors.New("invalid input")
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrVoucherUsed       = errors.New("voucher already used")
	ErrAuth              = errors.New("invalid agent credentials")
)

// Service manages agents, wallets, and vouchers.
type Service struct {
	pool   *pgxpool.Pool
	tokens *auth.TokenService
}

// NewService constructs agents Service.
func NewService(pool *pgxpool.Pool, tokens *auth.TokenService) *Service {
	return &Service{pool: pool, tokens: tokens}
}

// Agent is org reseller identity.
type Agent struct {
	ID                uuid.UUID `json:"id"`
	OrgID             uuid.UUID `json:"org_id"`
	Name              string    `json:"name"`
	Phone             string    `json:"phone"`
	WalletBalanceKobo int64     `json:"wallet_balance_kobo"`
	CommissionRate    float64   `json:"commission_rate"`
	Status            string    `json:"status"`
	CreatedAt         time.Time `json:"created_at"`
}

// CreateAgent creates agent with PIN.
func (s *Service) CreateAgent(ctx context.Context, orgID uuid.UUID, role auth.Role, name, phone, pin string) (Agent, error) {
	if !auth.CanWriteOrg(role) {
		return Agent{}, ErrForbidden
	}
	if name == "" || phone == "" || len(pin) < 4 {
		return Agent{}, ErrInvalidInput
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.DefaultCost)
	if err != nil {
		return Agent{}, err
	}
	var a Agent
	err = s.pool.QueryRow(ctx, `
		INSERT INTO agents (org_id, name, phone, pin_hash)
		VALUES ($1,$2,$3,$4)
		RETURNING id, org_id, name, phone, wallet_balance_kobo, commission_rate, status, created_at
	`, orgID, name, phone, string(hash)).Scan(
		&a.ID, &a.OrgID, &a.Name, &a.Phone, &a.WalletBalanceKobo, &a.CommissionRate, &a.Status, &a.CreatedAt,
	)
	if err != nil {
		if strings.Contains(err.Error(), "unique") {
			return Agent{}, ErrConflict
		}
		return Agent{}, err
	}
	return a, nil
}

// ListAgents lists org agents.
func (s *Service) ListAgents(ctx context.Context, orgID uuid.UUID) ([]Agent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id, name, phone, wallet_balance_kobo, commission_rate, status, created_at
		FROM agents WHERE org_id = $1 ORDER BY name
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Agent
	for rows.Next() {
		var a Agent
		if err := rows.Scan(&a.ID, &a.OrgID, &a.Name, &a.Phone, &a.WalletBalanceKobo, &a.CommissionRate, &a.Status, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// LoginAgent authenticates phone+PIN and returns JWT (typ=agent).
func (s *Service) LoginAgent(ctx context.Context, phone, pin string, orgID *uuid.UUID) (access string, expiresIn int, agent Agent, err error) {
	q := `
		SELECT id, org_id, name, phone, pin_hash, wallet_balance_kobo, commission_rate, status, created_at
		FROM agents WHERE phone = $1 AND status = 'active'`
	args := []any{phone}
	if orgID != nil {
		q += ` AND org_id = $2`
		args = append(args, *orgID)
	}
	q += ` LIMIT 2`
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return "", 0, Agent{}, err
	}
	defer rows.Close()
	var matches []struct {
		Agent
		PinHash string
	}
	for rows.Next() {
		var m struct {
			Agent
			PinHash string
		}
		if err := rows.Scan(&m.ID, &m.OrgID, &m.Name, &m.Phone, &m.PinHash, &m.WalletBalanceKobo, &m.CommissionRate, &m.Status, &m.CreatedAt); err != nil {
			return "", 0, Agent{}, err
		}
		matches = append(matches, m)
	}
	if len(matches) == 0 {
		return "", 0, Agent{}, ErrAuth
	}
	if len(matches) > 1 && orgID == nil {
		return "", 0, Agent{}, fmt.Errorf("%w: org_id required (ambiguous phone)", ErrInvalidInput)
	}
	m := matches[0]
	if err := bcrypt.CompareHashAndPassword([]byte(m.PinHash), []byte(pin)); err != nil {
		return "", 0, Agent{}, ErrAuth
	}
	access, exp2, err := s.tokens.IssueAccessTyped(m.ID, m.OrgID, auth.Role("agent"), m.Phone, "agent")
	if err != nil {
		return "", 0, Agent{}, err
	}
	return access, int(time.Until(exp2).Seconds()), m.Agent, nil
}

// WalletTopUp credits wallet.
func (s *Service) WalletTopUp(ctx context.Context, orgID, agentID, byUser uuid.UUID, role auth.Role, amountKobo int64, idem string) (int64, error) {
	if !auth.CanWriteOrg(role) {
		return 0, ErrForbidden
	}
	if amountKobo <= 0 || idem == "" {
		return 0, ErrInvalidInput
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var existing int64
	err = tx.QueryRow(ctx, `
		SELECT balance_after_kobo FROM wallet_ledger
		WHERE org_id=$1 AND agent_id=$2 AND idempotency_key=$3
	`, orgID, agentID, idem).Scan(&existing)
	if err == nil {
		return existing, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}

	var bal int64
	err = tx.QueryRow(ctx, `SELECT wallet_balance_kobo FROM agents WHERE id=$1 AND org_id=$2 FOR UPDATE`, agentID, orgID).Scan(&bal)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	newBal := bal + amountKobo
	_, err = tx.Exec(ctx, `UPDATE agents SET wallet_balance_kobo=$2, updated_at=NOW() WHERE id=$1`, agentID, newBal)
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO wallet_ledger (org_id, agent_id, entry_type, amount_kobo, balance_after_kobo, idempotency_key, created_by_user_id)
		VALUES ($1,$2,'topup',$3,$4,$5,$6)
	`, orgID, agentID, amountKobo, newBal, idem, byUser)
	if err != nil {
		return 0, fmt.Errorf("wallet_ledger: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1,$2,'user','wallet.topup','agent',$3,jsonb_build_object('amount_kobo',$4::bigint))
	`, orgID, byUser, agentID, amountKobo); err != nil {
		// audit is best-effort: rollback audit failure would abort tx — do not fail money path
		// re-open is hard; so commit money first without audit if needed.
		// Prefer: skip audit on error by using SAVEPOINT
		return 0, fmt.Errorf("audit_logs: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	return newBal, nil
}

// VoucherIssued is a one-time code returned at batch create.
type VoucherIssued struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	CodeHint  string    `json:"code_hint"`
	PriceKobo int64     `json:"price_kobo"`
}

// IssueBatch creates vouchers and debits agent wallet atomically.
func (s *Service) IssueBatch(ctx context.Context, orgID, agentID, packageID uuid.UUID, qty int, unitPrice int64, byUser *uuid.UUID, idem string) (batchID uuid.UUID, codes []VoucherIssued, err error) {
	return s.issueBatch(ctx, orgID, &agentID, packageID, qty, unitPrice, byUser, idem, true)
}

// IssueOrgBatch creates vouchers for the org (owner/manager) without agent wallet debit.
func (s *Service) IssueOrgBatch(ctx context.Context, orgID, packageID uuid.UUID, qty int, unitPrice int64, byUser *uuid.UUID, idem string) (batchID uuid.UUID, codes []VoucherIssued, err error) {
	return s.issueBatch(ctx, orgID, nil, packageID, qty, unitPrice, byUser, idem, false)
}

func (s *Service) issueBatch(ctx context.Context, orgID uuid.UUID, agentID *uuid.UUID, packageID uuid.UUID, qty int, unitPrice int64, byUser *uuid.UUID, idem string, debitAgent bool) (batchID uuid.UUID, codes []VoucherIssued, err error) {
	if qty < 1 || qty > 500 || unitPrice < 0 {
		return uuid.Nil, nil, ErrInvalidInput
	}
	if debitAgent && (agentID == nil || *agentID == uuid.Nil) {
		return uuid.Nil, nil, ErrInvalidInput
	}
	if idem == "" {
		idem = uuid.NewString()
	}
	total := unitPrice * int64(qty)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, nil, err
	}
	defer tx.Rollback(ctx)

	// package snapshot
	var snap json.RawMessage
	var name string
	var pkgPrice int64
	err = tx.QueryRow(ctx, `
		SELECT name, price_kobo, jsonb_build_object(
			'id', id, 'name', name, 'service_type', service_type,
			'price_kobo', price_kobo, 'duration_sec', duration_sec,
			'data_bytes', data_bytes, 'rate_limit', rate_limit, 'shared_users', shared_users
		) FROM packages WHERE id=$1 AND org_id=$2 AND active=true
	`, packageID, orgID).Scan(&name, &pkgPrice, &snap)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, nil, err
	}
	if unitPrice == 0 {
		unitPrice = pkgPrice
		total = unitPrice * int64(qty)
	}

	if debitAgent && agentID != nil {
		var bal int64
		err = tx.QueryRow(ctx, `SELECT wallet_balance_kobo FROM agents WHERE id=$1 AND org_id=$2 AND status='active' FOR UPDATE`, *agentID, orgID).Scan(&bal)
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, nil, ErrNotFound
		}
		if err != nil {
			return uuid.Nil, nil, err
		}
		if bal < total {
			return uuid.Nil, nil, ErrInsufficientFunds
		}
		newBal := bal - total
		_, err = tx.Exec(ctx, `UPDATE agents SET wallet_balance_kobo=$2, updated_at=NOW() WHERE id=$1`, *agentID, newBal)
		if err != nil {
			return uuid.Nil, nil, err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO wallet_ledger (org_id, agent_id, entry_type, amount_kobo, balance_after_kobo, idempotency_key, metadata, created_by_user_id)
			VALUES ($1,$2,'voucher_issue',$3,$4,$5,jsonb_build_object('qty',$6::int,'package_id',$7::text),$8)
		`, orgID, *agentID, -total, newBal, idem, qty, packageID.String(), byUser)
		if err != nil {
			if strings.Contains(err.Error(), "unique") {
				return uuid.Nil, nil, ErrConflict
			}
			return uuid.Nil, nil, err
		}
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO voucher_batches (org_id, agent_id, package_id, quantity, unit_price_kobo, total_debit_kobo, package_snapshot)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id
	`, orgID, agentID, packageID, qty, unitPrice, total, snap).Scan(&batchID)
	if err != nil {
		return uuid.Nil, nil, err
	}

	codes = make([]VoucherIssued, 0, qty)
	for i := 0; i < qty; i++ {
		code, err := randomCode(10)
		if err != nil {
			return uuid.Nil, nil, err
		}
		sum := sha256.Sum256([]byte(strings.ToUpper(code)))
		hint := code[:3] + "****" + code[len(code)-2:]
		var id uuid.UUID
		err = tx.QueryRow(ctx, `
			INSERT INTO vouchers (org_id, code_hash, code_hint, package_snapshot, price_kobo, reseller_id, batch_id, expires_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7, NOW() + interval '90 days')
			RETURNING id
		`, orgID, sum[:], hint, snap, unitPrice, agentID, batchID).Scan(&id)
		if err != nil {
			return uuid.Nil, nil, err
		}
		codes = append(codes, VoucherIssued{ID: id, Code: code, CodeHint: hint, PriceKobo: unitPrice})
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, nil, err
	}
	return batchID, codes, nil
}

// VoucherListItem is an org-scoped voucher row for admin inventory.
type VoucherListItem struct {
	ID           uuid.UUID       `json:"id"`
	CodeHint     string          `json:"code_hint"`
	Status       string          `json:"status"`
	PriceKobo    int64           `json:"price_kobo"`
	PackageName  string          `json:"package_name"`
	DurationSec  int             `json:"duration_sec,omitempty"`
	RateLimit    string          `json:"rate_limit,omitempty"`
	BatchID      *uuid.UUID      `json:"batch_id,omitempty"`
	ExpiresAt    *time.Time      `json:"expires_at,omitempty"`
	RedeemedAt   *time.Time      `json:"redeemed_at,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	Snapshot     json.RawMessage `json:"package_snapshot,omitempty"`
}

// ListVouchers returns org vouchers newest-first.
func (s *Service) ListVouchers(ctx context.Context, orgID uuid.UUID, status string, limit int) ([]VoucherListItem, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := `
		SELECT id, COALESCE(code_hint,''), status, price_kobo, package_snapshot,
		       batch_id, expires_at, redeemed_at, created_at
		FROM vouchers WHERE org_id = $1`
	args := []any{orgID}
	if status != "" {
		q += ` AND status = $2`
		args = append(args, status)
		q += ` ORDER BY created_at DESC LIMIT $3`
		args = append(args, limit)
	} else {
		q += ` ORDER BY created_at DESC LIMIT $2`
		args = append(args, limit)
	}
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VoucherListItem
	for rows.Next() {
		var it VoucherListItem
		if err := rows.Scan(&it.ID, &it.CodeHint, &it.Status, &it.PriceKobo, &it.Snapshot,
			&it.BatchID, &it.ExpiresAt, &it.RedeemedAt, &it.CreatedAt); err != nil {
			return nil, err
		}
		var m map[string]any
		_ = json.Unmarshal(it.Snapshot, &m)
		if n, ok := m["name"].(string); ok {
			it.PackageName = n
		}
		if d, ok := m["duration_sec"].(float64); ok {
			it.DurationSec = int(d)
		}
		if r, ok := m["rate_limit"].(string); ok {
			it.RateLimit = r
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// RedeemVoucher marks voucher used and creates entitlement + provision outbox.
func (s *Service) RedeemVoucher(ctx context.Context, code, routerSlug string) (entitlementID uuid.UUID, err error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" || routerSlug == "" {
		return uuid.Nil, ErrInvalidInput
	}
	sum := sha256.Sum256([]byte(code))

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)

	var (
		vID    uuid.UUID
		orgID  uuid.UUID
		status string
		snap   json.RawMessage
		price  int64
	)
	err = tx.QueryRow(ctx, `
		SELECT id, org_id, status, package_snapshot, price_kobo
		FROM vouchers WHERE code_hash = $1
		FOR UPDATE
	`, sum[:]).Scan(&vID, &orgID, &status, &snap, &price)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	if status != "unused" {
		return uuid.Nil, ErrVoucherUsed
	}

	var routerID, siteID, rOrg uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id, site_id, org_id FROM routers WHERE portal_slug = $1 AND status <> 'disabled'
	`, routerSlug).Scan(&routerID, &siteID, &rOrg)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	if rOrg != orgID {
		return uuid.Nil, ErrForbidden
	}

	var m map[string]any
	_ = json.Unmarshal(snap, &m)
	duration := 3600
	if d, ok := m["duration_sec"].(float64); ok {
		duration = int(d)
	}
	now := time.Now().UTC()
	exp := now.Add(time.Duration(duration) * time.Second)
	svcType := "hotspot"
	if st, ok := m["service_type"].(string); ok && st != "" {
		svcType = st
	}

	var bytesLimit *int64
	if db, ok := m["data_bytes"].(float64); ok && db > 0 {
		v := int64(db)
		bytesLimit = &v
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO entitlements (
			org_id, router_id, site_id, service_type, source, source_id, package_snapshot,
			starts_at, expires_at, bytes_limit, status
		) VALUES ($1,$2,$3,$4,'voucher',$5,$6,$7,$8,$9,'pending_fulfillment')
		RETURNING id
	`, orgID, routerID, siteID, svcType, vID, snap, now, exp, bytesLimit).Scan(&entitlementID)
	if err != nil {
		return uuid.Nil, err
	}
	_, err = tx.Exec(ctx, `
		UPDATE vouchers SET status='redeemed', redeemed_entitlement_id=$2, redeemed_at=NOW() WHERE id=$1
	`, vID, entitlementID)
	if err != nil {
		return uuid.Nil, err
	}
	payload, _ := json.Marshal(map[string]string{"entitlement_id": entitlementID.String()})
	_, err = tx.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
		VALUES ($1,'entitlement',$2,'provision',$3)
	`, orgID, entitlementID, payload)
	if err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return entitlementID, nil
}

// PrintPayload returns codes for a batch (hints only if codes already revealed once — we store only hash; print uses in-memory from create).
// For later reprints we only return hints.
func (s *Service) ListBatchVouchers(ctx context.Context, orgID, batchID uuid.UUID) ([]map[string]any, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, code_hint, price_kobo, status FROM vouchers
		WHERE org_id=$1 AND batch_id=$2 ORDER BY created_at
	`, orgID, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id uuid.UUID
		var hint, status string
		var price int64
		if err := rows.Scan(&id, &hint, &price, &status); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "code_hint": hint, "price_kobo": price, "status": status,
		})
	}
	return out, rows.Err()
}

func randomCode(n int) (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b), nil
}

// HashCode for tests.
func HashCode(code string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(code)))
	return hex.EncodeToString(sum[:])
}
