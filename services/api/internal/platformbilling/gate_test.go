package platformbilling

import (
	"errors"
	"testing"
)

func TestGateError(t *testing.T) {
	if err := gateError("ok"); err != nil {
		t.Fatal(err)
	}
	if err := gateError(""); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(gateError("suspended"), ErrSubscriptionSuspended) {
		t.Fatal("suspended")
	}
	if !errors.Is(gateError("past_due"), ErrSubscriptionPastDue) {
		t.Fatal("past_due")
	}
	if !errors.Is(gateError("cap_sites"), ErrPlanLimit) || !errors.Is(gateError("cap_routers"), ErrPlanLimit) {
		t.Fatal("cap")
	}
	if err := gateError("nope"); err == nil || errors.Is(err, ErrSubscriptionSuspended) {
		t.Fatal("unknown must fail closed")
	}
}
