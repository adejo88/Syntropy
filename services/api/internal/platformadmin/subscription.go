package platformadmin

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Subscription is one org_subscriptions row plus the plan amount.
// Paystack customer, subscription, and plan codes are not loaded.
type Subscription struct {
	Status        string     `json:"status"`
	BillingSource string     `json:"billing_source"`
	TrialEndsAt   *time.Time `json:"trial_ends_at"`
	PastDueUntil  *time.Time `json:"past_due_until"`
	AmountKobo    *int64     `json:"amount_kobo"`
}

// Plan is the monthly platform plan. It has no Paystack plan code.
type Plan struct {
	ID         uuid.UUID `json:"id"`
	Code       string    `json:"code"`
	Interval   string    `json:"interval"`
	AmountKobo *int64    `json:"amount_kobo"`
	Currency   string    `json:"currency"`
	MaxSites   int       `json:"max_sites"`
	MaxRouters int       `json:"max_routers"`
	Active     bool      `json:"active"`
}

// Subscription returns one organization's platform subscription.
func (s *Service) Subscription(ctx context.Context, orgID uuid.UUID) (Subscription, error) {
	var sub Subscription
	err := s.pool.QueryRow(ctx, `
		SELECT status, billing_source, trial_ends_at, past_due_until, amount_kobo
		FROM platform_read_org_subscription($1)
	`, orgID).Scan(&sub.Status, &sub.BillingSource, &sub.TrialEndsAt, &sub.PastDueUntil, &sub.AmountKobo)
	if errors.Is(err, pgx.ErrNoRows) {
		return Subscription{}, ErrNoSubscription
	}
	if err != nil {
		return Subscription{}, mapDBErr(err)
	}
	return sub, nil
}

// ListPlans returns the active monthly plan. It does not create one.
func (s *Service) ListPlans(ctx context.Context) ([]Plan, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, code, plan_interval, amount_kobo, currency, max_sites, max_routers, active
		FROM platform_list_plans()
	`)
	if err != nil {
		return nil, mapDBErr(err)
	}
	defer rows.Close()
	out := []Plan{}
	for rows.Next() {
		var p Plan
		if err := rows.Scan(&p.ID, &p.Code, &p.Interval, &p.AmountKobo, &p.Currency, &p.MaxSites, &p.MaxRouters, &p.Active); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
