package platformadmin

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type RevenueAnalytics struct {
	TotalMRRKobo          int64                   `json:"total_mrr_kobo"`
	ProjectedARRKobo      int64                   `json:"projected_arr_kobo"`
	ActiveSubscriptions   int                     `json:"active_subscriptions"`
	TrialingSubscriptions int                     `json:"trialing_subscriptions"`
	PastDueSubscriptions  int                     `json:"past_due_subscriptions"`
	OperatorCompedCount   int                     `json:"operator_comped_count"`
	TotalOrganizations    int                     `json:"total_organizations"`
	ARPUKobo              int64                   `json:"arpu_kobo"`
	PlanBreakdown         []PlanSubscriberStats   `json:"plan_breakdown"`
	MonthlyTrend          []MonthlyRevenuePoint   `json:"monthly_trend"`
	RecentActivity        []RecentBillingActivity `json:"recent_activity"`
}

type PlanSubscriberStats struct {
	PlanID     uuid.UUID `json:"plan_id"`
	Code       string    `json:"code"`
	Interval   string    `json:"interval"`
	AmountKobo *int64    `json:"amount_kobo"`
	Currency   string    `json:"currency"`
	// SubscriberCount is every live subscription on the plan (active,
	// trialing, past_due, any billing source). PayingCount and TotalMRRKobo
	// are active Paystack-billed subscriptions only.
	SubscriberCount int   `json:"subscriber_count"`
	PayingCount     int   `json:"paying_count"`
	TotalMRRKobo    int64 `json:"total_mrr_kobo"`
	MaxSites        int   `json:"max_sites"`
	MaxRouters      int   `json:"max_routers"`
}

type MonthlyRevenuePoint struct {
	MonthName    string `json:"month_name"`
	RevenueKobo  int64  `json:"revenue_kobo"`
	PayingCount  int    `json:"paying_count"`
	TotalTenants int    `json:"total_tenants"`
}

type RecentBillingActivity struct {
	OrgID         uuid.UUID `json:"org_id"`
	OrgName       string    `json:"org_name"`
	PlanCode      string    `json:"plan_code"`
	Status        string    `json:"status"`
	BillingSource string    `json:"billing_source"`
	AmountKobo    int64     `json:"amount_kobo"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Plan struct {
	ID       uuid.UUID `json:"id"`
	Code     string    `json:"code"`
	Interval string    `json:"interval"`
	// AmountKobo is nil for an unbilled plan (the operator plan).
	AmountKobo *int64    `json:"amount_kobo"`
	Currency   string    `json:"currency"`
	MaxSites   int       `json:"max_sites"`
	MaxRouters int       `json:"max_routers"`
	Active     bool      `json:"active"`
	CreatedAt  time.Time `json:"created_at"`
}

type SubscriptionDetail struct {
	OrgID             uuid.UUID  `json:"org_id"`
	OrgName           string     `json:"org_name"`
	PlanID            *uuid.UUID `json:"plan_id,omitempty"`
	PlanCode          string     `json:"plan_code,omitempty"`
	AmountKobo        int64      `json:"amount_kobo"`
	Currency          string     `json:"currency"`
	Status            string     `json:"status"`
	BillingSource     string     `json:"billing_source"`
	TrialEndsAt       *time.Time `json:"trial_ends_at,omitempty"`
	PastDueUntil      *time.Time `json:"past_due_until,omitempty"`
	CurrentPeriodEnd  *time.Time `json:"current_period_end,omitempty"`
	CancelAtPeriodEnd bool       `json:"cancel_at_period_end"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// monthlyKobo normalises a plan price to one month. Only 'monthly' exists
// today (000061 CHECK); the CASE keeps MRR right if a yearly plan is added.
const monthlyKobo = `CASE p.interval WHEN 'yearly' THEN p.amount_kobo / 12 ELSE p.amount_kobo END`

// payingSub is an active subscription Syntropy actually bills: Paystack
// source with a priced plan. Trials, past-due, suspended, pending, cancelled
// and operator-billed (comped / billing-off) orgs are not revenue.
const payingSub = `s.status = 'active' AND s.billing_source = 'paystack' AND p.amount_kobo IS NOT NULL`

// GetRevenueAnalytics computes MRR, ARR and subscriber counts for platform owners.
func (s *Service) GetRevenueAnalytics(ctx context.Context) (*RevenueAnalytics, error) {
	out := &RevenueAnalytics{
		PlanBreakdown:  make([]PlanSubscriberStats, 0),
		MonthlyTrend:   make([]MonthlyRevenuePoint, 0),
		RecentActivity: make([]RecentBillingActivity, 0),
	}

	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM platform_list_directory() WHERE status <> 'deleted'`).Scan(&out.TotalOrganizations); err != nil {
		return nil, err
	}

	var totalMRR int64
	err := s.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(`+monthlyKobo+`) FILTER (WHERE `+payingSub+`), 0)::bigint,
			COUNT(*) FILTER (WHERE `+payingSub+`)::int,
			COUNT(*) FILTER (WHERE s.status = 'trialing')::int,
			COUNT(*) FILTER (WHERE s.status = 'past_due')::int,
			COUNT(*) FILTER (WHERE s.billing_source = 'operator' AND s.status = 'active')::int
		FROM org_subscriptions s
		JOIN platform_list_directory() o ON o.id = s.org_id AND o.status <> 'deleted'
		LEFT JOIN platform_plans p ON p.id = s.plan_id
	`).Scan(&totalMRR, &out.ActiveSubscriptions, &out.TrialingSubscriptions, &out.PastDueSubscriptions, &out.OperatorCompedCount)
	if err != nil {
		return nil, err
	}
	out.TotalMRRKobo = totalMRR
	out.ProjectedARRKobo = totalMRR * 12
	if out.ActiveSubscriptions > 0 {
		out.ARPUKobo = totalMRR / int64(out.ActiveSubscriptions)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT
			p.id, p.code, p.interval, p.amount_kobo, p.currency, p.max_sites, p.max_routers,
			COUNT(s.org_id) FILTER (WHERE s.status IN ('active', 'trialing', 'past_due'))::int,
			COUNT(s.org_id) FILTER (WHERE `+payingSub+`)::int,
			COALESCE(SUM(`+monthlyKobo+`) FILTER (WHERE `+payingSub+`), 0)::bigint
		FROM platform_plans p
		LEFT JOIN (org_subscriptions s
			JOIN platform_list_directory() o ON o.id = s.org_id AND o.status <> 'deleted')
			ON s.plan_id = p.id
		GROUP BY p.id, p.code, p.interval, p.amount_kobo, p.currency, p.max_sites, p.max_routers
		ORDER BY p.amount_kobo ASC NULLS FIRST, p.code
	`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var ps PlanSubscriberStats
		if err := rows.Scan(
			&ps.PlanID, &ps.Code, &ps.Interval, &ps.AmountKobo, &ps.Currency,
			&ps.MaxSites, &ps.MaxRouters, &ps.SubscriberCount, &ps.PayingCount, &ps.TotalMRRKobo,
		); err != nil {
			rows.Close()
			return nil, err
		}
		out.PlanBreakdown = append(out.PlanBreakdown, ps)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Collected revenue per month from settled Paystack invoices (last six
	// months, oldest first). Real numbers only; months with nothing are 0.
	trend, err := s.pool.Query(ctx, `
		WITH months AS (
			SELECT generate_series(date_trunc('month', now()) - interval '5 months', date_trunc('month', now()), interval '1 month') AS m
		)
		SELECT to_char(m.m, 'Mon YYYY'),
			COALESCE(SUM(i.amount_kobo) FILTER (WHERE i.status = 'success'), 0)::bigint,
			COUNT(DISTINCT i.org_id) FILTER (WHERE i.status = 'success')::int
		FROM months m
		LEFT JOIN platform_invoices i ON date_trunc('month', COALESCE(i.paid_at, i.created_at)) = m.m
		GROUP BY m.m
		ORDER BY m.m
	`)
	if err != nil {
		return nil, err
	}
	for trend.Next() {
		var pt MonthlyRevenuePoint
		if err := trend.Scan(&pt.MonthName, &pt.RevenueKobo, &pt.PayingCount); err != nil {
			trend.Close()
			return nil, err
		}
		pt.TotalTenants = out.TotalOrganizations
		out.MonthlyTrend = append(out.MonthlyTrend, pt)
	}
	trend.Close()
	if err := trend.Err(); err != nil {
		return nil, err
	}

	actRows, err := s.pool.Query(ctx, `
		SELECT
			o.id, o.name, COALESCE(p.code, 'none'), s.status, s.billing_source, COALESCE(p.amount_kobo, 0)::bigint, s.updated_at
		FROM org_subscriptions s
		JOIN platform_list_directory() o ON o.id = s.org_id
		LEFT JOIN platform_plans p ON p.id = s.plan_id
		ORDER BY s.updated_at DESC
		LIMIT 10
	`)
	if err != nil {
		return nil, err
	}
	defer actRows.Close()
	for actRows.Next() {
		var act RecentBillingActivity
		if err := actRows.Scan(
			&act.OrgID, &act.OrgName, &act.PlanCode, &act.Status,
			&act.BillingSource, &act.AmountKobo, &act.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out.RecentActivity = append(out.RecentActivity, act)
	}
	return out, actRows.Err()
}

const planCols = `id, code, interval, amount_kobo, currency, max_sites, max_routers, active, created_at`

func scanPlan(row pgx.Row, p *Plan) error {
	return row.Scan(&p.ID, &p.Code, &p.Interval, &p.AmountKobo, &p.Currency,
		&p.MaxSites, &p.MaxRouters, &p.Active, &p.CreatedAt)
}

// ListPlans returns all platform plans, unbilled first, then by price.
func (s *Service) ListPlans(ctx context.Context) ([]Plan, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+planCols+` FROM platform_plans ORDER BY amount_kobo ASC NULLS FIRST, code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Plan, 0)
	for rows.Next() {
		var p Plan
		if err := scanPlan(rows, &p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CreatePlanInput defines new plan attributes. AmountKobo nil is an unbilled
// plan. Interval and currency are fixed (monthly, NGN) by the schema.
type CreatePlanInput struct {
	Code       string `json:"code"`
	Interval   string `json:"interval"`
	AmountKobo *int64 `json:"amount_kobo"`
	Currency   string `json:"currency"`
	MaxSites   int    `json:"max_sites"`
	MaxRouters int    `json:"max_routers"`
	Active     *bool  `json:"active"`
}

var planCodeRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,47}$`)

const maxPlanAmountKobo = 10_000_000_000

func validAmount(a *int64) bool { return a == nil || (*a > 0 && *a <= maxPlanAmountKobo) }

// CreatePlan validates and stores a plan through syntropy_platform_create_plan,
// which writes the platform.plan_create audit row in the same transaction.
func (s *Service) CreatePlan(ctx context.Context, actor uuid.UUID, input CreatePlanInput) (*Plan, error) {
	code := strings.TrimSpace(strings.ToLower(input.Code))
	if !planCodeRE.MatchString(code) || !validAmount(input.AmountKobo) ||
		input.MaxSites < 1 || input.MaxSites > 10000 || input.MaxRouters < 1 || input.MaxRouters > 100000 ||
		(input.Interval != "" && input.Interval != "monthly") || (input.Currency != "" && input.Currency != "NGN") {
		return nil, ErrInvalidInput
	}
	var p Plan
	err := scanPlan(s.pool.QueryRow(ctx, `SELECT `+planCols+` FROM syntropy_platform_create_plan($1, $2, $3, $4, $5, $6)`,
		actor, code, input.AmountKobo, input.MaxSites, input.MaxRouters, input.Active), &p)
	if err != nil {
		return nil, mapPlanErr(err)
	}
	return &p, nil
}

// UpdatePlanInput defines editable plan attributes; nil keeps the value.
type UpdatePlanInput struct {
	AmountKobo *int64 `json:"amount_kobo"`
	MaxSites   *int   `json:"max_sites"`
	MaxRouters *int   `json:"max_routers"`
	Active     *bool  `json:"active"`
}

// UpdatePlan changes caps or active status. A price change on a plan that has
// subscribers (or a Paystack plan code) is refused with ErrPlanInUse.
func (s *Service) UpdatePlan(ctx context.Context, actor uuid.UUID, planID uuid.UUID, input UpdatePlanInput) (*Plan, error) {
	if !validAmount(input.AmountKobo) ||
		(input.MaxSites != nil && (*input.MaxSites < 1 || *input.MaxSites > 10000)) ||
		(input.MaxRouters != nil && (*input.MaxRouters < 1 || *input.MaxRouters > 100000)) {
		return nil, ErrInvalidInput
	}
	var p Plan
	err := scanPlan(s.pool.QueryRow(ctx, `SELECT `+planCols+` FROM syntropy_platform_update_plan($1, $2, $3, $4, $5, $6)`,
		actor, planID, input.AmountKobo, input.MaxSites, input.MaxRouters, input.Active), &p)
	if err != nil {
		return nil, mapPlanErr(err)
	}
	return &p, nil
}

// DeletePlan removes a plan nobody uses. The operator plan cannot be removed.
func (s *Service) DeletePlan(ctx context.Context, actor uuid.UUID, planID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `SELECT syntropy_platform_delete_plan($1, $2)`, actor, planID)
	return mapPlanErr(err)
}

func mapPlanErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505":
			return ErrDuplicateCode
		case pgErr.Code == "22023":
			return ErrInvalidInput
		case pgErr.Code == "P0002":
			return ErrNotFound
		case pgErr.Code == "P0001" && strings.Contains(pgErr.Message, "plan in use"):
			return ErrPlanInUse
		case pgErr.Code == "P0001" && strings.Contains(pgErr.Message, "plan protected"):
			return ErrPlanProtected
		case pgErr.Code == "42501":
			return ErrForbidden
		}
	}
	return err
}

// GetSubscription returns subscription telemetry for one organization.
func (s *Service) GetSubscription(ctx context.Context, orgID uuid.UUID) (*SubscriptionDetail, error) {
	var (
		sub    SubscriptionDetail
		planID *uuid.UUID
	)

	err := s.pool.QueryRow(ctx, `
		SELECT 
			o.id, o.name, s.plan_id, COALESCE(p.code, 'none'), COALESCE(p.amount_kobo, 0)::bigint, 
			COALESCE(p.currency, 'NGN'), s.status, s.billing_source, s.trial_ends_at, s.past_due_until,
			s.current_period_end, s.cancel_at_period_end, s.created_at, s.updated_at
		FROM platform_list_directory() o
		JOIN org_subscriptions s ON s.org_id = o.id
		LEFT JOIN platform_plans p ON p.id = s.plan_id
		WHERE o.id = $1
	`, orgID).Scan(
		&sub.OrgID, &sub.OrgName, &planID, &sub.PlanCode, &sub.AmountKobo,
		&sub.Currency, &sub.Status, &sub.BillingSource, &sub.TrialEndsAt, &sub.PastDueUntil,
		&sub.CurrentPeriodEnd, &sub.CancelAtPeriodEnd, &sub.CreatedAt, &sub.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sub.PlanID = planID
	return &sub, nil
}
