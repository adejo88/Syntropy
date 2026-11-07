package platformbilling

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/paystack"
)

const planCode = "syntropy-monthly"

// Config is the platform Paystack account. The secret is never returned
// to a browser and is not a tenant credential.
type Config struct {
	Secret      string
	AmountKobo  int64
	PastDueDays int
	TrialDays   int
}

// Service is Syntropy's subscription book.
type Service struct {
	pool        *pgxpool.Pool
	ps          *paystack.Client
	secret      string
	amount      int64
	pastDueDays int
}

// New constructs the platform billing service. Trial days are stored for the
// clock the signup path will use later. This package does not start a trial.
// The sweep is the only writer that moves trialing to past_due.
func New(pool *pgxpool.Pool, ps *paystack.Client, cfg Config) *Service {
	if cfg.PastDueDays <= 0 {
		cfg.PastDueDays = 7
	}
	if cfg.TrialDays <= 0 {
		cfg.TrialDays = 14
	}
	// Trial length is the signup clock. This package does not start a trial;
	// the sweep is the only writer that moves trialing to past_due.
	_ = cfg.TrialDays
	if ps == nil {
		ps = paystack.NewClient(true)
	}
	return &Service{
		pool: pool, ps: ps, secret: strings.TrimSpace(cfg.Secret),
		amount: cfg.AmountKobo, pastDueDays: cfg.PastDueDays,
	}
}

type plan struct {
	ID         uuid.UUID
	Amount     int64
	Paystack   string
	MaxSites   int
	MaxRouters int
}

func (p plan) ready() bool {
	return p.ID != uuid.Nil && p.Amount > 0 && p.Paystack != ""
}

// Billing is GET /v1/platform/billing. No secret and no authorization code.
type Billing struct {
	Status        string     `json:"status"`
	TrialEndsAt   *time.Time `json:"trial_ends_at"`
	PastDueUntil  *time.Time `json:"past_due_until"`
	AmountKobo    *int64     `json:"amount_kobo"`
	Currency      string     `json:"currency"`
	MaxSites      int        `json:"max_sites"`
	MaxRouters    int        `json:"max_routers"`
	BillingSource string     `json:"billing_source"`
}

// Get returns the JWT org's subscription. A missing price fails closed.
func (s *Service) Get(ctx context.Context, orgID uuid.UUID) (Billing, error) {
	var b Billing
	var amount *int64
	err := s.pool.QueryRow(ctx, `
		SELECT s.status, s.trial_ends_at, s.past_due_until, s.billing_source,
		       COALESCE(
		           (SELECT amount_kobo FROM platform_plans WHERE id = s.plan_id),
		           (SELECT amount_kobo FROM platform_plans WHERE code = 'syntropy-monthly' AND active ORDER BY created_at LIMIT 1)
		       ),
		       COALESCE(
		           (SELECT max_sites FROM platform_plans WHERE id = s.plan_id),
		           (SELECT max_sites FROM platform_plans WHERE code = 'syntropy-monthly' AND active ORDER BY created_at LIMIT 1),
		           1
		       ),
		       COALESCE(
		           (SELECT max_routers FROM platform_plans WHERE id = s.plan_id),
		           (SELECT max_routers FROM platform_plans WHERE code = 'syntropy-monthly' AND active ORDER BY created_at LIMIT 1),
		           2
		       )
		FROM org_subscriptions s
		WHERE s.org_id = $1
	`, orgID).Scan(&b.Status, &b.TrialEndsAt, &b.PastDueUntil, &b.BillingSource, &amount, &b.MaxSites, &b.MaxRouters)
	if errors.Is(err, pgx.ErrNoRows) {
		return Billing{}, ErrSubscriptionRequired
	}
	if err != nil {
		return Billing{}, err
	}
	if amount == nil && s.amount > 0 {
		v := s.amount
		amount = &v
	}
	if amount == nil || *amount <= 0 {
		return Billing{}, ErrPlanNotConfigured
	}
	b.AmountKobo = amount
	b.Currency = "NGN"
	return b, nil
}

// Checkout starts a Paystack transaction for orgID. The caller has already
// ignored any client-supplied org id.
func (s *Service) Checkout(ctx context.Context, orgID, userID uuid.UUID) (string, error) {
	var orgStatus string
	err := s.pool.QueryRow(ctx, `SELECT status FROM organizations WHERE id = $1`, orgID).Scan(&orgStatus)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && orgStatus != "active") {
		return "", ErrOrgInactive
	}
	if err != nil {
		return "", err
	}
	var subStatus string
	err = s.pool.QueryRow(ctx, `SELECT status FROM org_subscriptions WHERE org_id = $1`, orgID).Scan(&subStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrSubscriptionRequired
	}
	if err != nil {
		return "", err
	}
	switch subStatus {
	case "trialing", "past_due", "suspended":
	default:
		return "", ErrCheckoutStatus
	}
	var email string
	if err := s.pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, userID).Scan(&email); err != nil {
		return "", err
	}
	email = strings.TrimSpace(email)
	if email == "" {
		return "", errors.New("owner email missing")
	}
	pl, err := s.ensurePlan(ctx)
	if err != nil {
		return "", err
	}
	if _, err := s.pool.Exec(ctx, `
		UPDATE org_subscriptions SET plan_id = $2, updated_at = now()
		WHERE org_id = $1 AND plan_id IS NULL
	`, orgID, pl.ID); err != nil {
		return "", err
	}
	ref := paystack.NewReference()
	res, err := s.ps.Initialize(ctx, s.secret, paystack.InitRequest{
		Email:     email,
		Amount:    pl.Amount,
		Reference: ref,
		Plan:      pl.Paystack,
		Metadata: map[string]any{
			"org_id": orgID.String(),
			"kind":   "platform_subscription",
		},
	})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(ref))
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO platform_invoices (org_id, provider, provider_reference, amount_kobo, status, raw_event_sha256)
		VALUES ($1, 'paystack', $2, $3, 'pending', $4)
		ON CONFLICT (provider, provider_reference) DO NOTHING
	`, orgID, ref, pl.Amount, sum[:]); err != nil {
		return "", err
	}
	return res.AuthorizationURL, nil
}

func (s *Service) ensurePlan(ctx context.Context) (plan, error) {
	current, err := s.loadPlan(ctx, nil)
	if err != nil {
		return plan{}, err
	}
	if current.ready() {
		return current, nil
	}
	if s.amount <= 0 || (!s.ps.Mock() && s.secret == "") {
		return plan{}, ErrPlanNotConfigured
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return plan{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(61061)`); err != nil {
		return plan{}, err
	}
	current, err = s.loadPlan(ctx, tx)
	if err != nil {
		return plan{}, err
	}
	if !current.ready() {
		code, err := s.ps.CreatePlan(ctx, s.secret, "Syntropy monthly", "monthly", s.amount)
		if err != nil {
			return plan{}, err
		}
		var amount *int64
		var payCode *string
		err = tx.QueryRow(ctx, `
			SELECT id, amount_kobo, paystack_plan_code, max_sites, max_routers
			FROM syntropy_platform_store_plan($1, $2)
		`, s.amount, code).Scan(&current.ID, &amount, &payCode, &current.MaxSites, &current.MaxRouters)
		if err != nil {
			return plan{}, err
		}
		if amount != nil {
			current.Amount = *amount
		}
		if payCode != nil {
			current.Paystack = *payCode
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return plan{}, err
	}
	if !current.ready() {
		return plan{}, ErrPlanNotConfigured
	}
	return current, nil
}

type planQuery interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Service) loadPlan(ctx context.Context, q planQuery) (plan, error) {
	if q == nil {
		q = s.pool
	}
	var (
		p       plan
		amount  *int64
		payCode *string
	)
	err := q.QueryRow(ctx, `
		SELECT id, amount_kobo, paystack_plan_code, max_sites, max_routers
		FROM platform_plans
		WHERE code = $1 AND active
		ORDER BY created_at
		LIMIT 1
	`, planCode).Scan(&p.ID, &amount, &payCode, &p.MaxSites, &p.MaxRouters)
	if errors.Is(err, pgx.ErrNoRows) {
		return plan{}, nil
	}
	if err != nil {
		return plan{}, err
	}
	if amount != nil {
		p.Amount = *amount
	}
	if payCode != nil {
		p.Paystack = *payCode
	}
	return p, nil
}

type incoming struct {
	Event string          `json:"event"`
	ID    json.RawMessage `json:"id"`
	Data  struct {
		Reference        string     `json:"reference"`
		Amount           *int64     `json:"amount"`
		Status           string     `json:"status"`
		PaidAt           *time.Time `json:"paid_at"`
		CreatedAt        *time.Time `json:"created_at"`
		SubscriptionCode string     `json:"subscription_code"`
		InvoiceCode      string     `json:"invoice_code"`
		NextPaymentDate  *time.Time `json:"next_payment_date"`
		Customer         struct {
			CustomerCode string `json:"customer_code"`
		} `json:"customer"`
		Subscription struct {
			SubscriptionCode string `json:"subscription_code"`
		} `json:"subscription"`
		Metadata map[string]any `json:"metadata"`
	} `json:"data"`
}

// ApplyWebhook verifies nothing itself. The handler has already checked HMAC.
// The raw body is hashed and not logged. authorization_code is not read.
func (s *Service) ApplyWebhook(ctx context.Context, body []byte) (string, error) {
	var ev incoming
	if err := json.Unmarshal(body, &ev); err != nil {
		ev.Event = "invalid"
	}
	key := eventKey(ev.ID, body)
	sum := sha256.Sum256(body)
	var orgID *uuid.UUID
	if raw, ok := ev.Data.Metadata["org_id"].(string); ok {
		if id, err := uuid.Parse(raw); err == nil {
			orgID = &id
		}
	}
	sub := ev.Data.SubscriptionCode
	if sub == "" {
		sub = ev.Data.Subscription.SubscriptionCode
	}
	ref := ev.Data.Reference
	when := ev.Data.PaidAt
	if when == nil {
		when = ev.Data.CreatedAt
	}
	var outcome string
	err := s.pool.QueryRow(ctx, `
		SELECT syntropy_platform_apply_webhook($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
	`, key, ev.Event, orgID, ev.Data.Amount, ref, ev.Data.InvoiceCode, ev.Data.Customer.CustomerCode,
		sub, ev.Data.NextPaymentDate, when, sum[:], s.pastDueDays, invoiceStatus(ev.Data.Status),
	).Scan(&outcome)
	return outcome, err
}

func eventKey(id json.RawMessage, body []byte) string {
	trimmed := strings.TrimSpace(string(id))
	if trimmed != "" && trimmed != "null" {
		return "paystack:" + strings.Trim(trimmed, `"`)
	}
	sum := sha256.Sum256(body)
	return "sha256:" + hexEncode(sum[:])
}

func hexEncode(b []byte) string {
	const hexdigits = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, c := range b {
		out[i*2] = hexdigits[c>>4]
		out[i*2+1] = hexdigits[c&0x0f]
	}
	return string(out)
}

func invoiceStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "success", "paid":
		return "success"
	case "failed", "abandoned":
		return "failed"
	case "refunded", "reversed":
		return "refunded"
	default:
		return "pending"
	}
}
