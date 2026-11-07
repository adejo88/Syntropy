package platformbilling

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

var (
	// ErrSubscriptionSuspended blocks selling and new network objects.
	ErrSubscriptionSuspended = errors.New("subscription suspended")
	// ErrSubscriptionPastDue blocks new sites and routers. Selling continues.
	ErrSubscriptionPastDue = errors.New("subscription past due")
	// ErrPlanLimit is a site or router cap on a Paystack plan.
	ErrPlanLimit = errors.New("plan limit")
)

// Gate applies the company's Syntropy subscription to one action: sell, site, or router.
// A missing row and operator billing allow the action.
func Gate(ctx context.Context, pool *pgxpool.Pool, orgID uuid.UUID, action string) error {
	if pool == nil || orgID == uuid.Nil {
		return nil
	}
	var result string
	if err := pool.QueryRow(ctx, `SELECT syntropy_subscription_gate($1, $2)`, orgID, action).Scan(&result); err != nil {
		return err
	}
	return gateError(result)
}

func gateError(result string) error {
	switch result {
	case "", "ok":
		return nil
	case "suspended":
		return ErrSubscriptionSuspended
	case "past_due":
		return ErrSubscriptionPastDue
	case "cap_sites", "cap_routers":
		return ErrPlanLimit
	default:
		return fmt.Errorf("subscription gate: %s", result)
	}
}

// WriteHTTP writes a client error for a gate failure. Other errors return false.
func WriteHTTP(w http.ResponseWriter, err error, guest bool) bool {
	switch {
	case errors.Is(err, ErrSubscriptionSuspended):
		if guest {
			httpx.WriteError(w, http.StatusPaymentRequired, "SUBSCRIPTION_SUSPENDED", "Purchases are paused for this network.")
		} else {
			httpx.WriteError(w, http.StatusPaymentRequired, "SUBSCRIPTION_SUSPENDED", "Your Syntropy subscription is suspended. The owner can renew it in Settings → Billing.")
		}
		return true
	case errors.Is(err, ErrSubscriptionPastDue):
		httpx.WriteError(w, http.StatusConflict, "SUBSCRIPTION_PAST_DUE", "This subscription is past due. Selling can continue. New sites and routers wait until the invoice is paid in Settings → Billing.")
		return true
	case errors.Is(err, ErrPlanLimit):
		httpx.WriteError(w, http.StatusConflict, "PLAN_LIMIT", "This plan has no room for another site or router. The owner can switch plans in Settings → Billing.")
		return true
	default:
		return false
	}
}
