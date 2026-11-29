package platformbilling

import (
	"errors"
	"fmt"
)

var (
	// ErrSubscriptionSuspended blocks selling and new network objects.
	ErrSubscriptionSuspended = errors.New("subscription suspended")
	// ErrSubscriptionPastDue blocks new sites and routers. Selling continues.
	ErrSubscriptionPastDue = errors.New("subscription past due")
	// ErrPlanLimit is a site or router cap on a Paystack plan.
	ErrPlanLimit = errors.New("plan limit")
)

// gateError maps syntropy_subscription_gate results. Allow is the production gate.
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
