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
