package platformbilling

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestParsePaystackCharge(t *testing.T) {
	org := uuid.MustParse("506a3ec4-2337-492c-9897-8a0d213bace8")
	body := []byte(`{
		"event": "charge.success",
		"data": {
			"id": 99,
			"amount": 7500000,
			"reference": "syn_abc",
			"paid_at": "2026-11-07T12:00:00Z",
			"customer": {"customer_code": "CUS_1"},
			"metadata": {"org_id": "506a3ec4-2337-492c-9897-8a0d213bace8", "plan_code": "growth-monthly"}
		}
	}`)
	ev, err := parsePaystackEvent(body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Name != "charge.success" || ev.Reference != "syn_abc" || ev.Customer != "CUS_1" || ev.Invoice != "99" {
		t.Fatalf("%+v", ev)
	}
	if ev.OrgID == nil || *ev.OrgID != org {
		t.Fatalf("org %+v", ev.OrgID)
	}
	if ev.Amount == nil || *ev.Amount != 7500000 {
		t.Fatalf("amount %+v", ev.Amount)
	}
	if ev.EventAt == nil || !ev.EventAt.Equal(time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("paid_at %+v", ev.EventAt)
	}
}

func TestParseSubscriptionCreate(t *testing.T) {
	body := []byte(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_1",
			"email_token": "tok_1",
			"next_payment_date": "2026-12-07T12:00:00Z",
			"customer": {"customer_code": "CUS_9"}
		}
	}`)
	ev, err := parsePaystackEvent(body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Subscription != "SUB_1" || ev.EmailToken != "tok_1" || ev.Customer != "CUS_9" || ev.PeriodEnd == nil {
		t.Fatalf("%+v", ev)
	}
}

func TestParseRejectsEmptyEvent(t *testing.T) {
	if _, err := parsePaystackEvent([]byte(`{"data":{}}`)); err == nil {
		t.Fatal("expected error")
	}
}

func TestPlanDisplay(t *testing.T) {
	if planDisplay("growth-monthly") != "Growth" || planDisplay("starter-monthly") != "Starter" {
		t.Fatal(planDisplay("growth-monthly"))
	}
	if callbackURL("https://syntropy.com.ng/") != "https://syntropy.com.ng/admin/settings?tab=billing&checkout=return" {
		t.Fatal(callbackURL("https://syntropy.com.ng/"))
	}
}
