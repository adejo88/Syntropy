package platformbilling

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/paystack"
)

var (
	ErrForbidden     = errors.New("forbidden")
	ErrBillingClosed = errors.New("billing closed")
	ErrNotFound      = errors.New("not found")
	ErrSamePlan      = errors.New("already on plan")
	ErrNotCancelable = errors.New("not cancelable")
	ErrInvalidInput  = errors.New("invalid input")
	ErrCheckout      = errors.New("checkout failed")
)

// Config is Syntropy's own Paystack account, never a tenant key.
type OwnerConfig struct {
	Open        bool
	Secret      string
	AppBase     string
	PastDueDays int
}

// Service serves the company billing page and Paystack checkout.
type OwnerService struct {
	pool *pgxpool.Pool
	pay  *paystack.Client
	cfg  OwnerConfig
}

func NewOwner(pool *pgxpool.Pool, pay *paystack.Client, cfg OwnerConfig) *OwnerService {
	if cfg.PastDueDays <= 0 {
		cfg.PastDueDays = 7
	}
	return &OwnerService{pool: pool, pay: pay, cfg: cfg}
}

// Plan is one monthly catalog row.
type Plan struct {
	ID         uuid.UUID `json:"id"`
	Code       string    `json:"code"`
	Interval   string    `json:"interval"`
	AmountKobo *int64    `json:"amount_kobo"`
	Currency   string    `json:"currency"`
	MaxSites   int       `json:"max_sites"`
	MaxRouters int       `json:"max_routers"`
}

// Subscription is the company's Syntropy fee, not a guest voucher.
type Subscription struct {
	Status            string     `json:"status"`
	BillingSource     string     `json:"billing_source"`
	Plan              *Plan      `json:"plan"`
	TrialEndsAt       *time.Time `json:"trial_ends_at"`
	PastDueUntil      *time.Time `json:"past_due_until"`
	CurrentPeriodEnd  *time.Time `json:"current_period_end"`
	CancelAtPeriodEnd bool       `json:"cancel_at_period_end"`
}

// Invoice is one Syntropy charge.
type Invoice struct {
	ID         uuid.UUID  `json:"id"`
	AmountKobo int64      `json:"amount_kobo"`
	Status     string     `json:"status"`
	PaidAt     *time.Time `json:"paid_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// PendingCheckout is an open Paystack session for this company.
type PendingCheckout struct {
	PlanCode  string    `json:"plan_code"`
	CreatedAt time.Time `json:"created_at"`
}

// View is the Billing page.
type View struct {
	BillingOpen     bool             `json:"billing_open"`
	CanManage       bool             `json:"can_manage"`
	Subscription    Subscription     `json:"subscription"`
	Usage           Usage            `json:"usage"`
	Plans           []Plan           `json:"plans"`
	Invoices        []Invoice        `json:"invoices"`
	PendingCheckout *PendingCheckout `json:"pending_checkout"`
}

// Usage counts sites and routers against the plan cap.
type Usage struct {
	Sites   int `json:"sites"`
	Routers int `json:"routers"`
}

// CheckoutResult is a hosted Paystack page. The browser never receives the secret.
type CheckoutResult struct {
	AuthorizationURL string `json:"authorization_url"`
	Reference        string `json:"reference"`
}

func (s *OwnerService) billingOpen() bool {
	if s == nil || !s.cfg.Open || s.pay == nil {
		return false
	}
	return s.pay.Mock() || strings.TrimSpace(s.cfg.Secret) != ""
}

func canManage(role auth.Role, plat bool) bool {
	return !plat && role == auth.RoleOwner
}

// Get loads the billing page for the caller's company.
func (s *OwnerService) Get(ctx context.Context, orgID uuid.UUID, role auth.Role, plat bool) (View, error) {
	view := View{
		BillingOpen: s.billingOpen(),
		CanManage:   canManage(role, plat),
		Subscription: Subscription{
			Status:        "active",
			BillingSource: "operator",
		},
		Plans:    []Plan{},
		Invoices: []Invoice{},
	}
	if s == nil || s.pool == nil || orgID == uuid.Nil {
		return view, nil
	}
	s.finishReplacements(ctx, orgID)
	var planID *uuid.UUID
	var code, interval, currency *string
	var amount *int64
	var maxSites, maxRouters *int
	err := s.pool.QueryRow(ctx, `
		SELECT s.status, s.billing_source, s.trial_ends_at, s.past_due_until,
		       s.current_period_end, s.cancel_at_period_end,
		       pl.id, pl.code, pl.interval, pl.amount_kobo, pl.currency, pl.max_sites, pl.max_routers
		FROM org_subscriptions s
		LEFT JOIN platform_plans pl ON pl.id = s.plan_id
		WHERE s.org_id = $1
	`, orgID).Scan(
		&view.Subscription.Status, &view.Subscription.BillingSource,
		&view.Subscription.TrialEndsAt, &view.Subscription.PastDueUntil,
		&view.Subscription.CurrentPeriodEnd, &view.Subscription.CancelAtPeriodEnd,
		&planID, &code, &interval, &amount, &currency, &maxSites, &maxRouters,
	)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return View{}, err
	}
	if planID != nil && code != nil && maxSites != nil && maxRouters != nil {
		view.Subscription.Plan = &Plan{
			ID: *planID, Code: *code, Interval: deref(interval, "monthly"),
			AmountKobo: amount, Currency: deref(currency, "NGN"),
			MaxSites: *maxSites, MaxRouters: *maxRouters,
		}
	}
	// Older operator rows were seeded without plan_id. Still show the
	// matching catalog plan (unpriced is fine) so the page has a name
	// and limits. Never invent a price.
	if view.Subscription.Plan == nil && view.Subscription.BillingSource != "" {
		var p Plan
		ferr := s.pool.QueryRow(ctx, `
			SELECT id, code, interval, amount_kobo, currency, max_sites, max_routers
			FROM platform_plans
			WHERE code = $1 AND active
			LIMIT 1
		`, view.Subscription.BillingSource).Scan(
			&p.ID, &p.Code, &p.Interval, &p.AmountKobo, &p.Currency, &p.MaxSites, &p.MaxRouters,
		)
		if ferr == nil {
			view.Subscription.Plan = &p
		} else if !errors.Is(ferr, pgx.ErrNoRows) {
			return View{}, ferr
		}
	}
	if err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*)::int FROM sites WHERE org_id = $1),
			(SELECT count(*)::int FROM routers WHERE org_id = $1)
	`, orgID).Scan(&view.Usage.Sites, &view.Usage.Routers); err != nil {
		return View{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, code, interval, amount_kobo, currency, max_sites, max_routers
		FROM platform_plans
		WHERE active AND interval = 'monthly' AND amount_kobo IS NOT NULL
		ORDER BY amount_kobo, code
	`)
	if err != nil {
		return View{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Plan
		if err := rows.Scan(&p.ID, &p.Code, &p.Interval, &p.AmountKobo, &p.Currency, &p.MaxSites, &p.MaxRouters); err != nil {
			return View{}, err
		}
		view.Plans = append(view.Plans, p)
	}
	if err := rows.Err(); err != nil {
		return View{}, err
	}
	inv, err := s.pool.Query(ctx, `
		SELECT id, amount_kobo, status, paid_at, created_at
		FROM platform_invoices
		WHERE org_id = $1
		ORDER BY created_at DESC
		LIMIT 24
	`, orgID)
	if err != nil {
		return View{}, err
	}
	defer inv.Close()
	for inv.Next() {
		var item Invoice
		if err := inv.Scan(&item.ID, &item.AmountKobo, &item.Status, &item.PaidAt, &item.CreatedAt); err != nil {
			return View{}, err
		}
		view.Invoices = append(view.Invoices, item)
	}
	if err := inv.Err(); err != nil {
		return View{}, err
	}
	var pending PendingCheckout
	err = s.pool.QueryRow(ctx, `
		SELECT pl.code, c.created_at
		FROM platform_checkouts c
		JOIN platform_plans pl ON pl.id = c.plan_id
		WHERE c.org_id = $1 AND c.status = 'pending' AND c.created_at > now() - interval '24 hours'
		ORDER BY c.created_at DESC
		LIMIT 1
	`, orgID).Scan(&pending.PlanCode, &pending.CreatedAt)
	if err == nil {
		view.PendingCheckout = &pending
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return View{}, err
	}
	return view, nil
}

// Checkout starts a hosted Paystack subscription for one catalog plan.
func (s *OwnerService) Checkout(ctx context.Context, orgID uuid.UUID, role auth.Role, plat bool, email, planCode string) (CheckoutResult, error) {
	if !canManage(role, plat) {
		return CheckoutResult{}, ErrForbidden
	}
	if !s.billingOpen() {
		return CheckoutResult{}, ErrBillingClosed
	}
	email = strings.ToLower(strings.TrimSpace(email))
	planCode = strings.TrimSpace(planCode)
	if !strings.Contains(email, "@") || planCode == "" {
		return CheckoutResult{}, ErrInvalidInput
	}
	var plan Plan
	var paystackCode *string
	err := s.pool.QueryRow(ctx, `
		SELECT id, code, interval, amount_kobo, currency, max_sites, max_routers, paystack_plan_code
		FROM platform_plans
		WHERE code = $1 AND active AND interval = 'monthly' AND amount_kobo IS NOT NULL
	`, planCode).Scan(&plan.ID, &plan.Code, &plan.Interval, &plan.AmountKobo, &plan.Currency, &plan.MaxSites, &plan.MaxRouters, &paystackCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return CheckoutResult{}, ErrNotFound
	}
	if err != nil {
		return CheckoutResult{}, err
	}
	if plan.AmountKobo == nil || *plan.AmountKobo <= 0 {
		return CheckoutResult{}, ErrNotFound
	}
	amount := *plan.AmountKobo
	var source, status string
	var currentPlan *uuid.UUID
	var subCode, emailToken *string
	var cancelAt bool
	err = s.pool.QueryRow(ctx, `
		SELECT billing_source, status, plan_id, paystack_subscription_code, paystack_email_token, cancel_at_period_end
		FROM org_subscriptions WHERE org_id = $1
	`, orgID).Scan(&source, &status, &currentPlan, &subCode, &emailToken, &cancelAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return CheckoutResult{}, err
	}
	same := currentPlan != nil && *currentPlan == plan.ID && source == "paystack" && (status == "active" || status == "trialing") && !cancelAt
	if same {
		return CheckoutResult{}, ErrSamePlan
	}
	var reused CheckoutResult
	err = s.pool.QueryRow(ctx, `
		SELECT authorization_url, reference
		FROM platform_checkouts
		WHERE org_id = $1 AND plan_id = $2 AND status = 'pending'
		  AND authorization_url <> '' AND created_at > now() - interval '20 minutes'
		ORDER BY created_at DESC
		LIMIT 1
	`, orgID, plan.ID).Scan(&reused.AuthorizationURL, &reused.Reference)
	if err == nil {
		return reused, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return CheckoutResult{}, err
	}
	code := ""
	if paystackCode != nil {
		code = *paystackCode
	}
	if code == "" {
		created, err := s.pay.CreatePlan(ctx, s.cfg.Secret, planDisplay(plan.Code), "monthly", amount)
		if err != nil {
			return CheckoutResult{}, fmt.Errorf("%w: %s", ErrCheckout, err.Error())
		}
		if err := s.pool.QueryRow(ctx, `SELECT syntropy_platform_bind_plan_code($1, $2)`, plan.ID, created).Scan(&code); err != nil {
			return CheckoutResult{}, err
		}
	}
	reference := paystack.NewReference()
	init, err := s.pay.Initialize(ctx, s.cfg.Secret, paystack.InitRequest{
		Email: email, Amount: amount, Reference: reference, Plan: code,
		Callback:    callbackURL(s.cfg.AppBase),
		Description: "Syntropy " + planDisplay(plan.Code),
		Metadata: map[string]any{
			"org_id":    orgID.String(),
			"plan_code": plan.Code,
			"purpose":   "platform_subscription",
		},
	})
	if err != nil {
		return CheckoutResult{}, fmt.Errorf("%w: %s", ErrCheckout, err.Error())
	}
	if _, err := s.pool.Exec(ctx, `
		UPDATE platform_checkouts SET status = 'expired'
		WHERE org_id = $1 AND status = 'pending'
	`, orgID); err != nil {
		return CheckoutResult{}, err
	}
	var replacesCode, replacesToken *string
	if source == "paystack" && subCode != nil && *subCode != "" && emailToken != nil && *emailToken != "" {
		replacesCode = subCode
		replacesToken = emailToken
	}
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO platform_checkouts (
			org_id, plan_id, reference, amount_kobo, status, authorization_url,
			replaces_subscription_code, replaces_email_token
		) VALUES ($1, $2, $3, $4, 'pending', $5, $6, $7)
	`, orgID, plan.ID, init.Reference, amount, init.AuthorizationURL, replacesCode, replacesToken); err != nil {
		return CheckoutResult{}, err
	}
	return CheckoutResult{AuthorizationURL: init.AuthorizationURL, Reference: init.Reference}, nil
}

// Cancel tells Paystack not to renew. Access stays until the period ends.
func (s *OwnerService) Cancel(ctx context.Context, orgID uuid.UUID, role auth.Role, plat bool) error {
	if !canManage(role, plat) {
		return ErrForbidden
	}
	if !s.billingOpen() {
		return ErrBillingClosed
	}
	var source, status, subCode, emailToken string
	var cancelAt bool
	err := s.pool.QueryRow(ctx, `
		SELECT billing_source, status, COALESCE(paystack_subscription_code, ''),
		       COALESCE(paystack_email_token, ''), cancel_at_period_end
		FROM org_subscriptions WHERE org_id = $1
	`, orgID).Scan(&source, &status, &subCode, &emailToken, &cancelAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotCancelable
	}
	if err != nil {
		return err
	}
	if cancelAt {
		return nil
	}
	if source != "paystack" || subCode == "" || emailToken == "" || status == "suspended" {
		return ErrNotCancelable
	}
	if err := s.pay.DisableSubscription(ctx, s.cfg.Secret, subCode, emailToken); err != nil {
		return fmt.Errorf("%w: %s", ErrCheckout, err.Error())
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE org_subscriptions
		SET cancel_at_period_end = true, updated_at = now()
		WHERE org_id = $1 AND billing_source = 'paystack'
	`, orgID)
	return err
}

func (s *OwnerService) finishReplacements(ctx context.Context, orgID uuid.UUID) {
	if !s.billingOpen() {
		return
	}
	rows, err := s.pool.Query(ctx, `
		SELECT replaces_subscription_code, replaces_email_token
		FROM platform_checkouts
		WHERE org_id = $1 AND status = 'paid' AND replace_finished_at IS NULL
		  AND COALESCE(replaces_subscription_code, '') <> ''
		  AND COALESCE(replaces_email_token, '') <> ''
		ORDER BY created_at DESC
		LIMIT 3
	`, orgID)
	if err != nil {
		return
	}
	defer rows.Close()
	type pair struct{ code, token string }
	var pending []pair
	for rows.Next() {
		var item pair
		if err := rows.Scan(&item.code, &item.token); err != nil {
			return
		}
		pending = append(pending, item)
	}
	for _, item := range pending {
		s.stopReplaced(ctx, orgID, item.code, item.token)
	}
}

func (s *OwnerService) stopReplaced(ctx context.Context, orgID uuid.UUID, code, token string) {
	if code == "" || token == "" || s.pay == nil {
		return
	}
	if err := s.pay.DisableSubscription(ctx, s.cfg.Secret, code, token); err != nil {
		slog.Error("platform billing: stop previous subscription", "org_id", orgID.String(), "error", err)
		return
	}
	if _, err := s.pool.Exec(ctx, `SELECT syntropy_platform_mark_replaced($1, $2)`, orgID, code); err != nil {
		slog.Error("platform billing: mark replaced", "org_id", orgID.String(), "error", err)
	}
}

func callbackURL(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = "http://localhost:3000"
	}
	return base + "/admin/settings?tab=billing&checkout=return"
}

func planDisplay(code string) string {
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
		name := strings.TrimSuffix(code, "-monthly")
		if name == "" {
			return "Syntropy"
		}
		return strings.ToUpper(name[:1]) + name[1:]
	}
}

func deref(value *string, fallback string) string {
	if value == nil || *value == "" {
		return fallback
	}
	return *value
}
