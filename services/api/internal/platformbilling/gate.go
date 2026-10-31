package platformbilling

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// Action is one gated write. Enroll is an existing router. Site and router
// are new rows and count against the plan caps.
type Action string

const (
	ActEnroll    Action = "enroll"
	ActNewSite   Action = "site"
	ActNewRouter Action = "router"
	ActSell      Action = "sell"
)

var (
	ErrSubscriptionRequired = errors.New("subscription required")
	ErrSubscriptionBlocked  = errors.New("subscription blocked")
	ErrPlanCap              = errors.New("plan cap")
	ErrPlanNotConfigured    = errors.New("plan not configured")
	ErrCheckoutStatus       = errors.New("subscription cannot check out")
	ErrOrgInactive          = errors.New("organization is not active")
)

// Allow is the subscription gate. Caller must skip it when platform billing is off.
// Operator rows are always allowed. A missing row is not a free tenant.
func Allow(ctx context.Context, pool *pgxpool.Pool, orgID uuid.UUID, action Action) error {
	var (
		status, source         string
		trialOpen, pastDueOpen bool
		maxSites, maxRouters   int
	)
	err := pool.QueryRow(ctx, `
		SELECT s.status, s.billing_source,
		       COALESCE(s.trial_ends_at > now(), false),
		       COALESCE(s.past_due_until > now(), false),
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
	`, orgID).Scan(&status, &source, &trialOpen, &pastDueOpen, &maxSites, &maxRouters)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrSubscriptionRequired
	}
	if err != nil {
		return err
	}
	if source == "operator" {
		return nil
	}
	switch status {
	case "trialing":
		if !trialOpen {
			return ErrSubscriptionBlocked
		}
	case "active":
	case "past_due":
		if !pastDueOpen {
			return ErrSubscriptionBlocked
		}
		if action == ActNewSite || action == ActNewRouter {
			return ErrSubscriptionBlocked
		}
		return nil
	default:
		return ErrSubscriptionBlocked
	}
	if action != ActNewSite && action != ActNewRouter {
		return nil
	}
	// Count then insert can admit one extra row if two creates commit together.
	// A partial unique index is the upgrade once a plan is sold above one site.
	var n int
	if action == ActNewSite {
		err = pool.QueryRow(ctx, `SELECT count(*) FROM sites WHERE org_id = $1`, orgID).Scan(&n)
		if err != nil {
			return err
		}
		if n >= maxSites {
			return ErrPlanCap
		}
		return nil
	}
	err = pool.QueryRow(ctx, `SELECT count(*) FROM routers WHERE org_id = $1`, orgID).Scan(&n)
	if err != nil {
		return err
	}
	if n >= maxRouters {
		return ErrPlanCap
	}
	return nil
}

// WriteHTTP maps a gate error onto the stable client codes. False means the
// caller should keep its own mapping.
func WriteHTTP(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, ErrSubscriptionRequired):
		httpx.WriteError(w, http.StatusForbidden, "SUBSCRIPTION_REQUIRED", "Platform subscription required")
	case errors.Is(err, ErrPlanCap):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "PLAN_CAP", "Plan limit reached")
	case errors.Is(err, ErrSubscriptionBlocked), errors.Is(err, ErrCheckoutStatus):
		httpx.WriteError(w, http.StatusForbidden, "SUBSCRIPTION_BLOCKED", "Subscription does not allow this")
	case errors.Is(err, ErrPlanNotConfigured):
		httpx.WriteError(w, http.StatusServiceUnavailable, "PLAN_NOT_CONFIGURED", "Platform plan is not configured")
	default:
		return false
	}
	return true
}

// Backfill inserts active/operator rows for companies that have none.
// It does not change a row that already exists and it does not suspend.
func Backfill(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	var n int
	err := pool.QueryRow(ctx, `SELECT syntropy_platform_backfill_subscriptions()`).Scan(&n)
	return n, err
}

// Sweep moves an expired trial to past_due and an elapsed past_due to
// suspended. It is the only writer of trialing -> past_due. Operator rows
// are left alone. Each UPDATE matches the expected status, so a second pass
// does not move the row again.
func Sweep(ctx context.Context, pool *pgxpool.Pool, pastDueDays int) (int, error) {
	if pastDueDays <= 0 {
		pastDueDays = 7
	}
	var trials, dues int
	err := pool.QueryRow(ctx, `
		SELECT trial_to_past_due, past_due_to_suspended
		FROM syntropy_platform_sweep_subscriptions($1)
	`, pastDueDays).Scan(&trials, &dues)
	if err != nil {
		return 0, err
	}
	return trials + dues, nil
}
