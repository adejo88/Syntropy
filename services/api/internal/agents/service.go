package agents

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/customeraccess"
	"github.com/salanium/syntropy/services/api/internal/customeraccounts"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/platformbilling"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
	"github.com/salanium/syntropy/services/api/internal/voucherhash"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrConflict          = errors.New("conflict")
	ErrForbidden         = errors.New("forbidden")
	ErrInvalidInput      = errors.New("invalid input")
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrVoucherUsed       = errors.New("voucher already used")
	ErrSessionExpired    = errors.New("session expired")
	ErrAuth              = errors.New("invalid agent credentials")
	ErrPackageNotFound   = errors.New("package not found")
	ErrPackageInactive   = errors.New("package unpublished")
	ErrRateLimited       = errors.New("rate limited")
	// ErrDeviceLocked: a real code whose every grant belongs to another phone.
	// Not a guessing failure, so it never feeds the brute-force counters.
	ErrDeviceLocked = errors.New("voucher bound to another device")
	// ErrWrongSite: a real code redeemed at a hotspot its grant was not bought on.
	ErrWrongSite = errors.New("voucher belongs to another location")
	// ErrRedeemByPassed: unused code whose vouchers.redeem_by shelf life has elapsed.
	// Existing grants keep entitlements.expires_at.
	ErrRedeemByPassed = errors.New("voucher shelf life has passed")
)

// restoreIssuer issues a one-time restore token for an active entitlement.
type restoreIssuer interface {
	IssueToken(ctx context.Context, entitlementID uuid.UUID) (string, error)
}

// Service manages agents, wallets, and vouchers.
type Service struct {
	pool            *pgxpool.Pool
	tokens          *auth.TokenService
	kms             kms.Provider
	codes           *voucherhash.Hasher
	provision       *radiuswriter.Provisioner
	restore         restoreIssuer
	platformBilling bool
	takeover        bool
	kicker          takeoverKicker
	freshAfter      time.Duration
}

// NewService constructs agents Service.
func NewService(pool *pgxpool.Pool, tokens *auth.TokenService) *Service {
	return &Service{pool: pool, tokens: tokens}
}

// WithKMS enables encrypting unused voucher codes for reprint.
func (s *Service) WithKMS(p kms.Provider) *Service {
	s.kms = p
	return s
}

// WithProvisioner fulfills RADIUS users during redeem instead of waiting on outbox.
func (s *Service) WithProvisioner(p *radiuswriter.Provisioner) *Service {
	s.provision = p
	return s
}

// WithCodeHasher enables per-org keyed voucher digests (AAA-04 / D4). Issuance
// fails without it rather than quietly writing the old bare-sha256 form.
func (s *Service) WithCodeHasher(h *voucherhash.Hasher) *Service {
	s.codes = h
	return s
}

// WithPlatformBilling turns on the voucher-redeem gate. Off by default.
func (s *Service) WithPlatformBilling(on bool) *Service {
	s.platformBilling = on
	return s
}

// WithRestore attaches restore-token issuance for portal auto-retry after a CNA bounce.
func (s *Service) WithRestore(r restoreIssuer) *Service {
	s.restore = r
	return s
}

// hashCode is the digest stored in vouchers.code_hash for a new voucher.
func (s *Service) hashCode(orgID uuid.UUID, normCode string) ([]byte, error) {
	if s.codes == nil {
		return nil, errors.New("agents: voucher code hasher not configured")
	}
	return s.codes.CodeHash(orgID, normCode)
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
	if name == "" || phone == "" || len(pin) < 6 {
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
	var orgArg any
	if orgID != nil {
		orgArg = *orgID
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id, name, phone, pin_hash, wallet_balance_kobo, commission_rate, status, created_at
		FROM syntropy_agent_by_phone($1, $2)
	`, phone, orgArg)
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

type FundingEvidence struct{ Method, Reference string }

// WalletTopUp records evidenced cash/bank funding and the prepaid liability together.
func (s *Service) WalletTopUp(ctx context.Context, orgID, agentID, byUser uuid.UUID, role auth.Role, amountKobo int64, idem string, evidence FundingEvidence) (int64, error) {
	if !auth.CanWriteOrg(role) {
		return 0, ErrForbidden
	}
	if amountKobo <= 0 || amountKobo > 9_000_000_000_000 || len(idem) < 8 || len(idem) > 200 ||
		(evidence.Method != "bank" && evidence.Method != "cash") || len(strings.TrimSpace(evidence.Reference)) < 3 || len(evidence.Reference) > 1000 {
		return 0, ErrInvalidInput
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	// The agent lock serializes both first attempts and retries, before lookup.
	var bal int64
	err = tx.QueryRow(ctx, `SELECT wallet_balance_kobo FROM agents WHERE id=$1 AND org_id=$2 FOR UPDATE`, agentID, orgID).Scan(&bal)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	var existing int64
	var same bool
	err = tx.QueryRow(ctx, `SELECT balance_after_kobo,entry_type='topup' AND amount_kobo=$4 AND funding_method=$5 AND evidence_reference=$6 FROM wallet_ledger WHERE org_id=$1 AND agent_id=$2 AND idempotency_key=$3`, orgID, agentID, idem, amountKobo, evidence.Method, evidence.Reference).Scan(&existing, &same)
	if err == nil {
		if !same {
			return 0, ErrConflict
		}
		return existing, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	if bal > 9_000_000_000_000-amountKobo {
		return 0, ErrInvalidInput
	}
	bal += amountKobo
	if _, err = tx.Exec(ctx, `UPDATE agents SET wallet_balance_kobo=$2,updated_at=now() WHERE id=$1`, agentID, bal); err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO wallet_ledger(org_id,agent_id,entry_type,amount_kobo,balance_after_kobo,idempotency_key,created_by_user_id,funding_method,evidence_reference) VALUES($1,$2,'topup',$3,$4,$5,$6,$7,$8)`, orgID, agentID, amountKobo, bal, idem, byUser, evidence.Method, evidence.Reference); err != nil {
		return 0, err
	}
	if err = auditlog.Record(ctx, tx, auditlog.Event{OrgID: &orgID, ActorUserID: &byUser, Action: "wallet.topup", EntityType: "agent", EntityID: &agentID, Metadata: map[string]any{"amount_kobo": amountKobo, "funding_method": evidence.Method, "evidence_reference": evidence.Reference}}); err != nil {
		return 0, err
	}
	return bal, tx.Commit(ctx)
}

// VoucherIssued is a one-time code returned at batch create.
type VoucherIssued struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	CodeHint  string    `json:"code_hint"`
	PriceKobo int64     `json:"price_kobo"`
}

// IssueBatch creates vouchers and debits agent wallet atomically.
func (s *Service) IssueBatch(ctx context.Context, orgID, agentID, packageID uuid.UUID, qty int, unitPrice int64, byUser *uuid.UUID, idem string, format CodeFormat, maxRedemptions int) (batchID uuid.UUID, codes []VoucherIssued, err error) {
	return s.issueBatch(ctx, orgID, &agentID, packageID, qty, unitPrice, byUser, idem, true, format, maxRedemptions)
}

// IssueOrgBatch creates vouchers for the org (owner/manager) without agent wallet debit.
func (s *Service) IssueOrgBatch(ctx context.Context, orgID, packageID uuid.UUID, qty int, unitPrice int64, byUser *uuid.UUID, idem string, format CodeFormat, maxRedemptions int) (batchID uuid.UUID, codes []VoucherIssued, err error) {
	return s.issueBatch(ctx, orgID, nil, packageID, qty, unitPrice, byUser, idem, false, format, maxRedemptions)
}

func (s *Service) issueBatch(ctx context.Context, orgID uuid.UUID, agentID *uuid.UUID, packageID uuid.UUID, qty int, unitPrice int64, byUser *uuid.UUID, idem string, debitAgent bool, format CodeFormat, maxRedemptions int) (batchID uuid.UUID, codes []VoucherIssued, err error) {
	if qty < 1 || qty > 500 || unitPrice < 0 {
		return uuid.Nil, nil, ErrInvalidInput
	}
	if maxRedemptions < 1 {
		maxRedemptions = 1
	}
	if maxRedemptions > 10000 {
		return uuid.Nil, nil, fmt.Errorf("%w: max_redemptions too large", ErrInvalidInput)
	}
	if debitAgent && (agentID == nil || *agentID == uuid.Nil) {
		return uuid.Nil, nil, ErrInvalidInput
	}
	if debitAgent && strings.TrimSpace(idem) == "" {
		return uuid.Nil, nil, ErrInvalidInput
	}
	if idem == "" {
		idem = uuid.NewString()
	}
	if s.platformBilling {
		if err := platformbilling.Allow(ctx, s.pool, orgID, platformbilling.ActSell); err != nil {
			return uuid.Nil, nil, err
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, nil, err
	}
	defer tx.Rollback(ctx)

	// package snapshot — org issue may use unpublished plans; agents may not.
	var snap json.RawMessage
	var name string
	var pkgPrice int64
	var pkgActive bool
	err = tx.QueryRow(ctx, `
		SELECT name, price_kobo, active, jsonb_build_object(
			'id', id, 'name', name, 'service_type', service_type,
			'price_kobo', price_kobo, 'list_price_kobo', price_kobo, 'duration_sec', duration_sec,
			'data_bytes', data_bytes, 'rate_limit', rate_limit, 'shared_users', shared_users,
			'fup_rate_limit', fup_rate_limit, 'fup_threshold_bytes', fup_threshold_bytes
		) FROM packages WHERE id=$1 AND org_id=$2
	`, packageID, orgID).Scan(&name, &pkgPrice, &pkgActive, &snap)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, nil, ErrPackageNotFound
	}
	if err != nil {
		return uuid.Nil, nil, err
	}
	if debitAgent && !pkgActive {
		return uuid.Nil, nil, ErrPackageInactive
	}
	total, err := DebitTotal(pkgPrice, unitPrice, qty)
	if err != nil {
		return uuid.Nil, nil, err
	}
	unitPrice = pkgPrice

	batchID = uuid.New()
	if debitAgent && agentID != nil {
		if _, err = tx.Exec(ctx, `SELECT id FROM agents WHERE org_id=$1 AND id=$2 FOR UPDATE`, orgID, *agentID); err != nil {
			return uuid.Nil, nil, err
		}
		var existingBatch uuid.UUID
		err = tx.QueryRow(ctx, `
			SELECT (metadata->>'batch_id')::uuid FROM wallet_ledger
			WHERE org_id=$1 AND agent_id=$2 AND idempotency_key=$3
		`, orgID, *agentID, idem).Scan(&existingBatch)
		if err == nil && existingBatch != uuid.Nil {
			var same bool
			if err = tx.QueryRow(ctx, `SELECT package_id=$2 AND quantity=$3 AND unit_price_kobo=$4 FROM voucher_batches WHERE id=$1`, existingBatch, packageID, qty, unitPrice).Scan(&same); err != nil {
				return uuid.Nil, nil, err
			}
			if !same {
				return uuid.Nil, nil, ErrConflict
			}
			if err := tx.Commit(ctx); err != nil {
				return uuid.Nil, nil, err
			}
			return s.replayBatch(ctx, orgID, existingBatch)
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, nil, err
		}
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
			VALUES ($1,$2,'voucher_issue',$3,$4,$5,jsonb_build_object('qty',$6::int,'package_id',$7::text,'batch_id',$9::text),$8)
		`, orgID, *agentID, -total, newBal, idem, qty, packageID.String(), byUser, batchID.String())
		if err != nil {
			if strings.Contains(err.Error(), "unique") {
				return uuid.Nil, nil, ErrConflict
			}
			return uuid.Nil, nil, err
		}
	}

	format = NormalizeCodeFormat(format)
	formatJSON, _ := json.Marshal(format)
	_, err = tx.Exec(ctx, `INSERT INTO voucher_batches(id,org_id,agent_id,package_id,quantity,unit_price_kobo,total_debit_kobo,package_snapshot,code_format) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb)`, batchID, orgID, agentID, packageID, qty, unitPrice, total, snap, formatJSON)
	if err != nil {
		return uuid.Nil, nil, err
	}

	codes = make([]VoucherIssued, 0, qty)
	for i := 0; i < qty; i++ {
		code, err := format.Generate()
		if err != nil {
			return uuid.Nil, nil, err
		}
		norm := radiuswriter.NormalizeVoucherCode(code)
		grouped := radiuswriter.GroupVoucherCode(norm)
		sum, err := s.hashCode(orgID, norm)
		if err != nil {
			return uuid.Nil, nil, err
		}
		hint := CodeHint(grouped)
		var id uuid.UUID
		var env kms.Envelope
		if s.kms != nil {
			env, err = s.kms.Encrypt([]byte(code), kms.AAD(orgID, kms.PurposeVoucher))
			if err != nil {
				return uuid.Nil, nil, err
			}
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO vouchers (
				org_id, code_hash, code_hash_keyed, code_hint, package_snapshot, price_kobo, reseller_id, batch_id, expires_at, redeem_by,
				code_ciphertext, code_dek_wrapped, code_kms_key_id, code_key_version, max_redemptions
			)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8, NOW() + interval '90 days', NOW() + interval '90 days', $9,$10,$11,$12,$13)
			RETURNING id
		`, orgID, sum, true, hint, snap, unitPrice, agentID, batchID,
			nullBytes(env.Ciphertext), nullBytes(env.DEKWrapped), nullStr(env.KeyID), nullInt(env.KeyVersion),
			maxRedemptions,
		).Scan(&id)
		if err != nil {
			// Pre-migration fallback
			err = tx.QueryRow(ctx, `
				INSERT INTO vouchers (org_id, code_hash, code_hint, package_snapshot, price_kobo, reseller_id, batch_id, expires_at, max_redemptions)
				VALUES ($1,$2,$3,$4,$5,$6,$7, NOW() + interval '90 days', $8)
				RETURNING id
			`, orgID, sum, hint, snap, unitPrice, agentID, batchID, maxRedemptions).Scan(&id)
			if err != nil {
				return uuid.Nil, nil, err
			}
		}
		codes = append(codes, VoucherIssued{ID: id, Code: code, CodeHint: hint, PriceKobo: unitPrice})
	}
	// Same transaction as the batch: either the vouchers and their audit row
	// exist together, or neither does. Inventory appearing with no record of
	// who created it is exactly what this row exists to prevent.
	issueEvent := auditlog.Event{
		OrgID:       &orgID,
		ActorUserID: byUser,
		Action:      "voucher.batch_issue",
		EntityType:  "voucher_batch",
		EntityID:    &batchID,
		Metadata: map[string]any{
			"quantity":         qty,
			"package_id":       packageID,
			"package_name":     name,
			"unit_price_kobo":  unitPrice,
			"total_debit_kobo": total,
			"debit_agent":      debitAgent,
			"max_redemptions":  maxRedemptions,
		},
	}
	if agentID != nil {
		issueEvent.Metadata["agent_id"] = *agentID
		if byUser == nil {
			// Agent-token issuance: the agent is the actor.
			issueEvent.ActorType = auditlog.ActorAgent
			issueEvent.ActorAgentID = agentID
		}
	}
	if err := auditlog.Record(ctx, tx, issueEvent); err != nil {
		return uuid.Nil, nil, fmt.Errorf("audit batch_issue: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, nil, err
	}
	return batchID, codes, nil
}

func (s *Service) replayBatch(ctx context.Context, orgID, batchID uuid.UUID) (uuid.UUID, []VoucherIssued, error) {
	items, err := s.ListBatchVouchers(ctx, orgID, batchID)
	if err != nil {
		return uuid.Nil, nil, err
	}
	codes := make([]VoucherIssued, 0, len(items))
	for _, it := range items {
		var row VoucherIssued
		if id, ok := it["id"].(uuid.UUID); ok {
			row.ID = id
		}
		if h, ok := it["code_hint"].(string); ok {
			row.CodeHint = h
		}
		if c, ok := it["code"].(string); ok {
			row.Code = c
		}
		switch p := it["price_kobo"].(type) {
		case int64:
			row.PriceKobo = p
		case int:
			row.PriceKobo = int64(p)
		}
		codes = append(codes, row)
	}
	return batchID, codes, nil
}

// VoucherListItem is an org-scoped voucher row for admin inventory.
type VoucherListItem struct {
	ID             uuid.UUID       `json:"id"`
	CodeHint       string          `json:"code_hint"`
	Status         string          `json:"status"`
	PriceKobo      int64           `json:"price_kobo"`
	PackageName    string          `json:"package_name"`
	DurationSec    int             `json:"duration_sec,omitempty"`
	RateLimit      string          `json:"rate_limit,omitempty"`
	SharedUsers    int             `json:"shared_users,omitempty"`
	MaxRedemptions int             `json:"max_redemptions"`
	BatchID        *uuid.UUID      `json:"batch_id,omitempty"`
	ExpiresAt      *time.Time      `json:"expires_at,omitempty"`
	RedeemBy       *time.Time      `json:"redeem_by,omitempty"`
	RedeemedAt     *time.Time      `json:"redeemed_at,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	Reprintable    bool            `json:"reprintable"`
	Snapshot       json.RawMessage `json:"package_snapshot,omitempty"`
}

// ListVouchers returns org vouchers newest-first.
func (s *Service) ListVouchers(ctx context.Context, orgID uuid.UUID, status string, limit int) ([]VoucherListItem, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := `
		SELECT id, COALESCE(code_hint,''), status, price_kobo, package_snapshot,
		       batch_id, expires_at, redeem_by, redeemed_at, created_at,
		       (code_ciphertext IS NOT NULL AND octet_length(code_ciphertext) > 0),
		       COALESCE(max_redemptions,1)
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
			&it.BatchID, &it.ExpiresAt, &it.RedeemBy, &it.RedeemedAt, &it.CreatedAt, &it.Reprintable, &it.MaxRedemptions); err != nil {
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
		if su, ok := m["shared_users"].(float64); ok && su >= 1 {
			it.SharedUsers = int(su)
		} else {
			it.SharedUsers = 1
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// RedeemResult is a redeemed voucher plus RADIUS login when provisioned.
type RedeemResult struct {
	EntitlementID uuid.UUID
	Username      string
	Password      string
	Ready         bool // true only after ProcessProvision committed radcheck/radreply
	Restored      bool
	RestoreToken  string
}

// RedeemHTTPStatus is the portal JSON status. Auto-login must not fire until Ready.
func RedeemHTTPStatus(res RedeemResult) string {
	if res.Ready {
		return "active"
	}
	return "pending_fulfillment"
}

// RedeemResponse is the public portal JSON for POST /v1/portal/redeem.
func RedeemResponse(res RedeemResult) map[string]any {
	out := map[string]any{
		"entitlement_id": res.EntitlementID,
		"status":         RedeemHTTPStatus(res),
		"username":       res.Username,
		"password":       res.Password,
		"ready":          res.Ready,
		"restored":       res.Restored,
	}
	if res.RestoreToken != "" {
		out["restore_token"] = res.RestoreToken
	}
	return out
}

// RedeemVoucher marks voucher used and creates entitlement + provision outbox.
func (s *Service) RedeemVoucher(ctx context.Context, code, routerSlug, mac string) (RedeemResult, error) {
	var out RedeemResult
	code = radiuswriter.NormalizeVoucherCode(code)
	if code == "" || routerSlug == "" {
		s.auditRedeemAttempt(ctx, nil, auditlog.OutcomeFailure, "VOUCHER_INVALID_INPUT", code, routerSlug, mac, nil)
		return out, ErrInvalidInput
	}
	grouped := radiuswriter.GroupVoucherCode(code)
	// AAA-03: the code is not the password, so out.Password stays empty here. It
	// is filled from radcheck once provisioning has written the real secret.

	// D4: the digest is keyed by org, so the org has to be known before the code
	// can be hashed. The slug lookup is the definer: a strict match, including a
	// non-active org, so ORG_NOT_ACTIVE stays distinct from ROUTER_NOT_FOUND.
	var routerID, siteID, orgID uuid.UUID
	var orgStatus string
	err := s.pool.QueryRow(ctx, `
		SELECT id, site_id, org_id, org_status
		FROM syntropy_resolve_router_slug($1, false, false)
	`, routerSlug).Scan(&routerID, &siteID, &orgID, &orgStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		s.auditRedeemAttempt(ctx, nil, auditlog.OutcomeFailure, "ROUTER_NOT_FOUND", code, routerSlug, mac, nil)
		return out, ErrNotFound
	}
	if err != nil {
		return out, err
	}
	if orgStatus != "active" {
		ctx = auth.WithResolvedOrg(ctx, orgID)
		s.auditRedeemAttempt(ctx, &orgID, auditlog.OutcomeDenied, "ORG_NOT_ACTIVE", code, routerSlug, mac, nil)
		return out, ErrNotFound
	}
	ctx = auth.WithResolvedOrg(ctx, orgID)
	if s.platformBilling {
		if err := platformbilling.Allow(ctx, s.pool, orgID, platformbilling.ActSell); err != nil {
			s.auditRedeemAttempt(ctx, &orgID, auditlog.OutcomeDenied, "SUBSCRIPTION_BLOCKED", code, routerSlug, mac, nil)
			return out, err
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	// 600 per 10 minutes per org, on top of the code backoff and IP failure
	// limiter checked in the handler. The org is the router's, not a body field.
	if !ratelimit.AllowRedeemOrg(orgID) {
		return out, ErrRateLimited
	}

	owner, err := customeraccess.Owner(ctx, orgID)
	if err != nil {
		return out, err
	}
	keyed, err := s.hashCode(orgID, code)
	if err != nil {
		return out, err
	}

	var (
		vID       uuid.UUID
		status    string
		snap      json.RawMessage
		price     int64
		keyedHash bool
		redeemBy  *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT id, status, package_snapshot, price_kobo, code_hash_keyed, redeem_by
		FROM vouchers
		WHERE org_id = $1 AND code_hash IN ($2, $3)
		FOR UPDATE
	`, orgID, keyed, voucherhash.LegacyHash(code)).Scan(&vID, &status, &snap, &price, &keyedHash, &redeemBy)
	if errors.Is(err, pgx.ErrNoRows) {
		s.auditRedeemAttempt(ctx, &orgID, auditlog.OutcomeFailure, "VOUCHER_NOT_FOUND", code, routerSlug, mac, nil)
		return out, ErrNotFound
	}
	if err != nil {
		return out, err
	}
	if !keyedHash {
		// Matched on the bare sha256, so this row predates D4. The plaintext is in
		// hand exactly once per code, and this row holds a live entitlement, so
		// rewrite it now rather than leaving it crackable in the next table dump.
		// Rows that can never be seen again (spent, no KMS ciphertext) are the
		// worker's BackfillKeyedHashes to handle.
		if _, err := tx.Exec(ctx, `
			UPDATE vouchers SET code_hash = $2, code_hash_keyed = true WHERE id = $1
		`, vID, keyed); err != nil {
			return out, err
		}
	}
	if status != "unused" {
		return s.resumeRedeemed(ctx, tx, vID, orgID, grouped, routerSlug, mac)
	}

	if resumed, ok, err := s.resumeMatchingGrant(ctx, tx, vID, orgID, routerID, grouped, mac, routerSlug); err != nil {
		return out, err
	} else if ok {
		return resumed, nil
	}
	if redeemBy != nil && !redeemBy.After(time.Now().UTC()) {
		s.auditRedeemAttempt(ctx, &orgID, auditlog.OutcomeDenied, "VOUCHER_REDEEM_BY", code, routerSlug, mac, &vID)
		return out, ErrRedeemByPassed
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
	if m == nil {
		m = map[string]any{}
	}
	m["voucher_code"] = grouped
	m["price_kobo"] = price // HP-23: renewal sweep prices from the snapshot
	if encoded, e := json.Marshal(m); e == nil {
		snap = encoded
	}
	owner, err = customeraccounts.PurchaseOwner(ctx, tx, orgID)
	if err != nil {
		return out, err
	}
	out.EntitlementID = uuid.New()
	login := radiuswriter.LoginUsername(svcType, "", grouped, out.EntitlementID)
	out.Username = login
	err = tx.QueryRow(ctx, `
		INSERT INTO entitlements (
			id, org_id, router_id, site_id, service_type, source, source_id, package_snapshot,
			starts_at, expires_at, bytes_limit, status, radius_username, customer_account_id
		) VALUES ($1,$2,$3,$4,$5,'voucher',$6,$7,$8,$9,$10,'pending_fulfillment',$11,$12)
		RETURNING id
	`, out.EntitlementID, orgID, routerID, siteID, svcType, vID, snap, now, exp, bytesLimit, login, owner).Scan(&out.EntitlementID)
	if err != nil {
		return out, err
	}
	_, err = tx.Exec(ctx, `
		UPDATE vouchers SET
			redemptions_used = COALESCE(redemptions_used,0) + 1,
			status = CASE
				WHEN COALESCE(redemptions_used,0) + 1 >= COALESCE(max_redemptions,1) THEN 'redeemed'
				ELSE 'unused'
			END,
			redeemed_entitlement_id=$2, redeemed_at=NOW(),
			code_ciphertext = CASE
				WHEN COALESCE(redemptions_used,0) + 1 >= COALESCE(max_redemptions,1) THEN NULL
				ELSE code_ciphertext
			END,
			code_dek_wrapped = CASE
				WHEN COALESCE(redemptions_used,0) + 1 >= COALESCE(max_redemptions,1) THEN NULL
				ELSE code_dek_wrapped
			END
		WHERE id=$1
	`, vID, out.EntitlementID)
	if err != nil {
		_, err = tx.Exec(ctx, `
			UPDATE vouchers SET status='redeemed', redeemed_entitlement_id=$2, redeemed_at=NOW() WHERE id=$1
		`, vID, out.EntitlementID)
	}
	if err != nil {
		return out, err
	}
	payload, _ := json.Marshal(map[string]string{"entitlement_id": out.EntitlementID.String()})
	var outboxID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
		VALUES ($1,'entitlement',$2,'provision',$3)
		RETURNING id
	`, orgID, out.EntitlementID, payload).Scan(&outboxID)
	if err != nil {
		return out, err
	}
	if err = customeraccounts.RecordAction(ctx, tx, "voucher_redeem", "entitlement", out.EntitlementID); err != nil {
		return out, err
	}
	auditRedeem(ctx, tx, orgID, vID, out.EntitlementID, routerSlug, mac, nil)
	if err := tx.Commit(ctx); err != nil {
		return out, err
	}
	if s.provision != nil && outboxID != uuid.Nil {
		if err := s.provision.ProcessProvision(ctx, outboxID, orgID, out.EntitlementID); err != nil {
			// Worker retries the pending/failed outbox row. Portal must poll — do not claim Ready.
			return out, nil
		}
		out.Ready = true
		out.Password = s.hotspotPassword(ctx, out.Username)
		s.bindSessionMAC(ctx, out.EntitlementID, mac)
		out.RestoreToken = s.issueRestore(ctx, out.EntitlementID)
		return out, nil
	}
	return out, nil
}

// auditRedeem records a voucher.redeem audit row inside the redeem
// transaction on its own savepoint. Best effort by construction: a guest
// redemption has no console actor, and losing the log line must never fail
// the redeem, so any error rolls back only the savepoint and redemption
// proceeds unaudited. extra merges into the metadata (resume paths mark
// themselves with resumed=true).
func auditRedeem(ctx context.Context, tx pgx.Tx, orgID, voucherID, entitlementID uuid.UUID, routerSlug, mac string, extra map[string]any) {
	auditTx, err := tx.Begin(ctx)
	if err != nil {
		return
	}
	var used int
	_ = auditTx.QueryRow(ctx, `
		SELECT COALESCE(redemptions_used, 0) FROM vouchers WHERE id = $1
	`, voucherID).Scan(&used)
	meta := map[string]any{
		"router_slug":    routerSlug,
		"mac_address":    maskMAC(mac),
		"entitlement_id": entitlementID,
	}
	if used > 0 {
		meta["redemptions_used"] = used
	}
	for k, v := range extra {
		meta[k] = v
	}
	err = auditlog.Record(ctx, auditTx, auditlog.Event{
		OrgID:      &orgID,
		ActorType:  auditlog.ActorDevice,
		Action:     "voucher.redeem",
		EntityType: "voucher",
		EntityID:   &voucherID,
		Metadata:   meta,
	})
	if err == nil {
		err = auditTx.Commit(ctx) // RELEASE SAVEPOINT
	}
	if err != nil {
		_ = auditTx.Rollback(ctx) // ROLLBACK TO SAVEPOINT
	}
}

// auditRedeemAttempt records a failed or denied voucher.redeem attempt
// outside any transaction, so the evidence survives the rolled-back redeem
// (PCI DSS 10.2.1.4). orgID is nil when the attempt never resolved to an org
// — bad input or an unknown router slug — leaving a platform-scope row.
func (s *Service) auditRedeemAttempt(ctx context.Context, orgID *uuid.UUID, outcome, reason, rawCode, routerSlug, mac string, voucherID *uuid.UUID) {
	grouped := radiuswriter.GroupVoucherCode(radiuswriter.NormalizeVoucherCode(rawCode))
	auditlog.RecordStandalone(ctx, s.pool, auditlog.Event{
		OrgID:      orgID,
		ActorType:  auditlog.ActorDevice,
		Action:     "voucher.redeem",
		EntityType: "voucher",
		EntityID:   voucherID,
		Outcome:    outcome,
		Reason:     reason,
		Metadata: map[string]any{
			"code_hint":   CodeHint(grouped),
			"router_slug": routerSlug,
			"mac_address": maskMAC(mac),
		},
	})
}

// recordAudit writes an audit event outside any transaction for handlers in
// this package (throttle denials, agent logins).
func (s *Service) recordAudit(ctx context.Context, e auditlog.Event) {
	auditlog.RecordStandalone(ctx, s.pool, e)
}

// maskMAC keeps the OUI prefix for support correlation; the full address
// already lives in session_bindings and radacct.
func maskMAC(mac string) string {
	mac = strings.TrimSpace(mac)
	if mac == "" {
		return ""
	}
	if len(mac) <= 8 {
		return mac
	}
	return mac[:8] + ":xx:xx:xx"
}

// resumeMatchingGrant returns an existing grant for this voucher on any router
// of this router's site (site-scoped roaming) when the same device is reconnecting, without consuming another redemption.
func (s *Service) resumeMatchingGrant(ctx context.Context, tx pgx.Tx, voucherID, orgID, routerID uuid.UUID, grouped, mac, routerSlug string) (RedeemResult, bool, error) {
	rows, err := tx.Query(ctx, `
		SELECT e.id, e.status, e.expires_at, e.bytes_used, e.bytes_limit,
		       COALESCE(sb.mac_address::text, ''), COALESCE(sb.radius_username, '')
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		WHERE e.source = 'voucher' AND e.source_id = $1 AND e.org_id = $3
		  AND e.router_id IN (`+siteRoutersSQL("$2", "$3")+`)
		  AND e.status IN ('active', 'grace', 'pending_fulfillment')
	`, voucherID, routerID, orgID)
	if err != nil {
		return RedeemResult{}, false, err
	}
	type loaded struct {
		id       uuid.UUID
		username string
	}
	var grants []VoucherGrant
	byID := map[uuid.UUID]loaded{}
	for rows.Next() {
		var (
			id       uuid.UUID
			status   string
			expires  time.Time
			used     int64
			limit    *int64
			macRaw   string
			username string
		)
		if err := rows.Scan(&id, &status, &expires, &used, &limit, &macRaw, &username); err != nil {
			rows.Close()
			return RedeemResult{}, false, err
		}
		valid := SessionStillValid(ResumeSnapshot{
			Status: status, Source: "voucher", ExpiresAt: expires,
			BytesUsed: used, BytesLimit: limit,
		}, time.Now().UTC())
		grants = append(grants, VoucherGrant{
			ID: id, MAC: macRaw, Valid: valid, Pending: status == "pending_fulfillment",
		})
		byID[id] = loaded{id: id, username: username}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return RedeemResult{}, false, err
	}
	rows.Close()

	id, ok := PickVoucherResume(grants, mac)
	if !ok {
		return RedeemResult{}, false, nil
	}
	if err := customeraccess.Check(ctx, tx, "entitlement", id); err != nil {
		return RedeemResult{}, false, err
	}
	hit := byID[id]
	out := RedeemResult{EntitlementID: id, Restored: true}
	if hit.username != "" {
		out.Username = hit.username
	} else {
		out.Username = radiuswriter.LoginUsername("hotspot", "", grouped, id)
	}
	// AAA-03: hand back the secret provisioning stored, not the code that bought
	// the session. A resume with no radcheck row is not Ready and reveals nothing.
	var storedPw string
	_ = tx.QueryRow(ctx, `
		SELECT value FROM radcheck WHERE username = $1 AND attribute = 'Cleartext-Password' LIMIT 1
	`, out.Username).Scan(&storedPw)
	out.Password = storedPw
	out.Ready = storedPw != ""
	auditRedeem(ctx, tx, orgID, voucherID, id, routerSlug, mac, map[string]any{"resumed": true})
	if err := tx.Commit(ctx); err != nil {
		return RedeemResult{}, false, err
	}
	if out.Ready {
		s.bindSessionMAC(ctx, out.EntitlementID, mac)
		// The captive mini-browser keeps no storage, so a phone that came
		// back by code needs a fresh token for its next drop.
		out.RestoreToken = s.issueRestore(ctx, out.EntitlementID)
	}
	return out, true, nil
}

// hotspotPassword reads the AAA secret provisioning wrote for this username.
// AAA-03: redeem responses carry this value, never the voucher code. Empty
// means "not provisioned yet", which callers already treat as not Ready.
func (s *Service) hotspotPassword(ctx context.Context, username string) string {
	if s.pool == nil || username == "" {
		return ""
	}
	var pw string
	if err := s.pool.QueryRow(ctx, `
		SELECT value FROM radcheck WHERE username = $1 AND attribute = 'Cleartext-Password' LIMIT 1
	`, username).Scan(&pw); err != nil {
		return ""
	}
	return pw
}

func (s *Service) bindSessionMAC(ctx context.Context, entitlementID uuid.UUID, rawMAC string) {
	mac := radiuswriter.NormalizeMAC(rawMAC)
	if mac == "" || s.pool == nil {
		return
	}
	_, _ = s.pool.Exec(ctx, `
		UPDATE session_bindings SET mac_address = $2::macaddr, updated_at = NOW()
		WHERE entitlement_id = $1
	`, entitlementID, mac)
	// Best effort, like the binding: entitlement_devices is the device history.
	if err := claimDevice(ctx, s.pool, entitlementID, mac, nil, "restore", ""); err != nil {
		slog.Warn("entitlement device record", "entitlement_id", entitlementID, "error", err, "component", "agents")
	}
}

func (s *Service) issueRestore(ctx context.Context, entitlementID uuid.UUID) string {
	if s.restore == nil {
		return ""
	}
	tok, err := s.restore.IssueToken(ctx, entitlementID)
	if err != nil {
		return ""
	}
	return tok
}

func (s *Service) resumeRedeemed(ctx context.Context, tx pgx.Tx, voucherID, orgID uuid.UUID, grouped, routerSlug, mac string) (RedeemResult, error) {
	var out RedeemResult
	out.Restored = true

	var (
		entID     uuid.UUID
		status    string
		source    string
		expires   time.Time
		used      int64
		limit     *int64
		entRouter *uuid.UUID
		entSite   *uuid.UUID
		username  *string
		boundMAC  *string
	)
	pick, err := pickRedeemedGrant(ctx, tx, voucherID, orgID, mac)
	if err == nil {
		err = tx.QueryRow(ctx, `
			SELECT e.id, e.status, e.source, e.expires_at, e.bytes_used, e.bytes_limit, e.router_id,
			       er.site_id, sb.radius_username, sb.mac_address::text
			FROM entitlements e
			LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
			LEFT JOIN routers er ON er.id = e.router_id AND er.org_id = e.org_id
			WHERE e.id = $1 AND e.org_id = $2
			FOR UPDATE OF e
		`, pick, orgID).Scan(&entID, &status, &source, &expires, &used, &limit, &entRouter, &entSite, &username, &boundMAC)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		s.auditRedeemAttempt(ctx, &orgID, auditlog.OutcomeFailure, "VOUCHER_ALREADY_USED", grouped, routerSlug, mac, &voucherID)
		return out, ErrVoucherUsed
	}
	if err != nil {
		return out, err
	}

	if err := customeraccess.Check(ctx, tx, "entitlement", entID); err != nil {
		return out, err
	}
	var routerID, rOrg, rSite uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id, org_id, site_id FROM routers WHERE portal_slug = $1 AND status <> 'disabled'
	`, routerSlug).Scan(&routerID, &rOrg, &rSite)
	if errors.Is(err, pgx.ErrNoRows) {
		s.auditRedeemAttempt(ctx, &orgID, auditlog.OutcomeFailure, "ROUTER_NOT_FOUND", grouped, routerSlug, mac, &voucherID)
		return out, ErrNotFound
	}
	if err != nil {
		return out, err
	}
	if rOrg != orgID {
		s.auditRedeemAttempt(ctx, &orgID, auditlog.OutcomeDenied, "VOUCHER_WRONG_ROUTER", grouped, routerSlug, mac, &voucherID)
		return out, ErrForbidden
	}
	// Site-scoped roaming: any router of the grant's site may resume it.
	if entRouter == nil || entSite == nil || *entSite != rSite {
		s.auditRedeemAttempt(ctx, &orgID, auditlog.OutcomeDenied, "VOUCHER_WRONG_SITE", grouped, routerSlug, mac, &voucherID)
		return out, ErrWrongSite
	}

	snap := ResumeSnapshot{
		Status: status, Source: source, ExpiresAt: expires,
		BytesUsed: used, BytesLimit: limit, RouterID: routerID.String(),
	}
	if !SessionStillValid(snap, time.Now().UTC()) {
		s.auditRedeemAttempt(ctx, &orgID, auditlog.OutcomeFailure, "VOUCHER_SESSION_EXPIRED", grouped, routerSlug, mac, &voucherID)
		return out, ErrSessionExpired
	}

	// AAA-03: this path used to re-bind whichever MAC presented the ticket, so a
	// photographed or discarded spent code handed the remaining session to anyone.
	// resumeMatchingGrant already refused that via PickVoucherResume; this is the
	// same rule for the single-grant case. A request that carries no MAC neither
	// claims nor loses the session -- recovery for a changed device is the restore
	// flow, not presenting someone else's ticket.
	var bound string
	if boundMAC != nil {
		bound = *boundMAC
	}
	if !MACBindingAllowsResume(bound, mac) {
		// Another phone holds this grant: move it when the org allows
		// takeover, otherwise ErrDeviceLocked.
		return s.takeoverGrant(ctx, tx, voucherID, orgID, routerID, grouped, routerSlug, mac)
	}

	out.EntitlementID = entID
	if username != nil && *username != "" {
		out.Username = *username
	} else {
		out.Username = radiuswriter.LoginUsername("hotspot", "", grouped, entID)
	}
	var storedPw string
	_ = tx.QueryRow(ctx, `
		SELECT value FROM radcheck WHERE username = $1 AND attribute = 'Cleartext-Password' LIMIT 1
	`, out.Username).Scan(&storedPw)
	out.Password = storedPw
	out.Ready = storedPw != ""
	auditRedeem(ctx, tx, orgID, voucherID, entID, routerSlug, mac, map[string]any{"resumed": true})
	if err := tx.Commit(ctx); err != nil {
		return out, err
	}
	if out.Ready {
		s.bindSessionMAC(ctx, out.EntitlementID, mac)
		out.RestoreToken = s.issueRestore(ctx, out.EntitlementID)
	}
	return out, nil
}

// pickRedeemedGrant chooses which grant of a fully redeemed code this phone is
// resuming. Every redemption is its own entitlement (source_id = voucher), and
// vouchers.redeemed_entitlement_id only remembers the last one, so joining on it
// refused every earlier phone. The phone's own grant wins; otherwise the latest
// grant is returned so the caller's expiry, router and MAC checks decide the
// refusal exactly as before.
func pickRedeemedGrant(ctx context.Context, tx pgx.Tx, voucherID, orgID uuid.UUID, mac string) (uuid.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT e.id, e.status, e.source, e.expires_at, e.bytes_used, e.bytes_limit,
		       COALESCE(sb.mac_address::text, '')
		FROM vouchers v
		JOIN entitlements e ON e.org_id = v.org_id
		     AND ((e.source = 'voucher' AND e.source_id = v.id) OR e.id = v.redeemed_entitlement_id)
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		WHERE v.id = $1 AND v.org_id = $2
		ORDER BY (e.id = v.redeemed_entitlement_id) DESC, e.starts_at DESC
	`, voucherID, orgID)
	if err != nil {
		return uuid.Nil, err
	}
	defer rows.Close()
	now := time.Now().UTC()
	var (
		grants []VoucherGrant
		latest uuid.UUID
	)
	for rows.Next() {
		var (
			id      uuid.UUID
			status  string
			source  string
			expires time.Time
			used    int64
			limit   *int64
			macRaw  string
		)
		if err := rows.Scan(&id, &status, &source, &expires, &used, &limit, &macRaw); err != nil {
			return uuid.Nil, err
		}
		if latest == uuid.Nil {
			latest = id
		}
		grants = append(grants, VoucherGrant{
			ID:  id,
			MAC: macRaw,
			Valid: SessionStillValid(ResumeSnapshot{
				Status: status, Source: source, ExpiresAt: expires, BytesUsed: used, BytesLimit: limit,
			}, now),
			Pending: status == "pending_fulfillment",
		})
	}
	if err := rows.Err(); err != nil {
		return uuid.Nil, err
	}
	if latest == uuid.Nil {
		return uuid.Nil, pgx.ErrNoRows
	}
	if radiuswriter.NormalizeMAC(mac) != "" {
		if id, ok := PickVoucherResume(grants, mac); ok {
			return id, nil
		}
	}
	return latest, nil
}

// PrintPayload returns codes for a batch (hints only if codes already revealed once — we store only hash; print uses in-memory from create).
// For later reprints we only return hints.
func (s *Service) ListBatchVouchers(ctx context.Context, orgID, batchID uuid.UUID) ([]map[string]any, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, code_hint, price_kobo, status,
		       code_ciphertext, code_dek_wrapped, code_kms_key_id, code_key_version,
		       package_snapshot
		FROM vouchers
		WHERE org_id=$1 AND batch_id=$2 ORDER BY created_at
	`, orgID, batchID)
	if err != nil {
		rows, err = s.pool.Query(ctx, `
			SELECT id, code_hint, price_kobo, status FROM vouchers
			WHERE org_id=$1 AND batch_id=$2 ORDER BY created_at
		`, orgID, batchID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var fallback []map[string]any
		for rows.Next() {
			var id uuid.UUID
			var hint, status string
			var price int64
			if err := rows.Scan(&id, &hint, &price, &status); err != nil {
				return nil, err
			}
			fallback = append(fallback, map[string]any{
				"id": id, "code_hint": hint, "price_kobo": price, "status": status,
			})
		}
		return fallback, rows.Err()
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id uuid.UUID
		var hint, status string
		var price int64
		var ct, dek []byte
		var keyID *string
		var ver *int
		var snap json.RawMessage
		if err := rows.Scan(&id, &hint, &price, &status, &ct, &dek, &keyID, &ver, &snap); err != nil {
			return nil, err
		}
		row := map[string]any{
			"id": id, "code_hint": hint, "price_kobo": price, "status": status,
		}
		if n := snapshotName(snap); n != "" {
			row["package_name"] = n
		}
		if status == "unused" && s.kms != nil && len(ct) > 0 {
			plain, err := s.kms.Decrypt(kms.Envelope{
				Ciphertext: ct, DEKWrapped: dek,
				KeyID: derefStr(keyID), KeyVersion: derefInt(ver),
			}, kms.AAD(orgID, kms.PurposeVoucher))
			if err == nil {
				row["code"] = string(plain)
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// InsertPaidVoucher creates one unused voucher inside an existing payment transaction.
func (s *Service) InsertPaidVoucher(ctx context.Context, tx pgx.Tx, orgID, packageID uuid.UUID, snap json.RawMessage, price int64) (VoucherIssued, uuid.UUID, error) {
	var batchID uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO voucher_batches (org_id, package_id, quantity, unit_price_kobo, total_debit_kobo, package_snapshot)
		VALUES ($1,$2,1,$3,$3,$4) RETURNING id
	`, orgID, packageID, price, snap).Scan(&batchID)
	if err != nil {
		return VoucherIssued{}, uuid.Nil, err
	}
	code, err := randomCode(10)
	if err != nil {
		return VoucherIssued{}, uuid.Nil, err
	}
	norm := radiuswriter.NormalizeVoucherCode(code)
	grouped := radiuswriter.GroupVoucherCode(norm)
	sum, err := s.hashCode(orgID, norm)
	if err != nil {
		return VoucherIssued{}, uuid.Nil, err
	}
	hint := CodeHint(grouped)
	var env kms.Envelope
	if s.kms != nil {
		env, err = s.kms.Encrypt([]byte(grouped), kms.AAD(orgID, kms.PurposeVoucher))
		if err != nil {
			return VoucherIssued{}, uuid.Nil, err
		}
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO vouchers (
			org_id, code_hash, code_hash_keyed, code_hint, package_snapshot, price_kobo, batch_id, expires_at, redeem_by,
			code_ciphertext, code_dek_wrapped, code_kms_key_id, code_key_version
		) VALUES ($1,$2,$3,$4,$5,$6,$7, NOW() + interval '90 days', NOW() + interval '90 days', $8,$9,$10,$11)
		RETURNING id
	`, orgID, sum, true, hint, snap, price, batchID,
		nullBytes(env.Ciphertext), nullBytes(env.DEKWrapped), nullStr(env.KeyID), nullInt(env.KeyVersion),
	).Scan(&id)
	if err != nil {
		return VoucherIssued{}, uuid.Nil, err
	}
	// Inside the caller's payment transaction: the paid voucher and its audit
	// row commit together, so fulfilment can never mint inventory unrecorded.
	if err := auditlog.Record(ctx, tx, auditlog.Event{
		OrgID:      &orgID,
		ActorType:  auditlog.ActorSystem,
		Action:     "voucher.paid_create",
		EntityType: "voucher",
		EntityID:   &id,
		Metadata: map[string]any{
			"package_id": packageID,
			"price_kobo": price,
			"batch_id":   batchID,
			"code_hint":  hint,
		},
	}); err != nil {
		return VoucherIssued{}, uuid.Nil, err
	}
	return VoucherIssued{ID: id, Code: grouped, CodeHint: hint, PriceKobo: price}, batchID, nil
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

// RevealUnusedCode returns the plaintext code if still unused and encrypted.
func (s *Service) RevealUnusedCode(ctx context.Context, orgID, voucherID uuid.UUID) (hint, code string, err error) {
	var status string
	var ct, dek []byte
	var keyID *string
	var ver *int
	err = s.pool.QueryRow(ctx, `
		SELECT COALESCE(code_hint,''), status, code_ciphertext, code_dek_wrapped, code_kms_key_id, code_key_version
		FROM vouchers WHERE id=$1 AND org_id=$2
	`, voucherID, orgID).Scan(&hint, &status, &ct, &dek, &keyID, &ver)
	if err != nil {
		return "", "", err
	}
	if status != "unused" || s.kms == nil || len(ct) == 0 {
		return hint, "", nil
	}
	plain, err := s.kms.Decrypt(kms.Envelope{
		Ciphertext: ct, DEKWrapped: dek, KeyID: derefStr(keyID), KeyVersion: derefInt(ver),
	}, kms.AAD(orgID, kms.PurposeVoucher))
	if err != nil {
		return hint, "", nil
	}
	return hint, string(plain), nil
}

// LegacyHashCode is the pre-D4 bare hex digest of a normalised code. It exists
// so tests and the fallback reader agree on exactly what unmigrated rows hold;
// nothing writes it any more.
func LegacyHashCode(code string) string {
	return hex.EncodeToString(voucherhash.LegacyHash(radiuswriter.NormalizeVoucherCode(code)))
}

func nullBytes(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefInt(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

func snapshotName(snap json.RawMessage) string {
	var m map[string]any
	_ = json.Unmarshal(snap, &m)
	if n, ok := m["name"].(string); ok {
		return n
	}
	return ""
}
