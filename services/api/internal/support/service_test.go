package support

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestClassifyOutboxOutcome(t *testing.T) {
	cases := []struct{ status, last, want string }{
		{"done", "Disconnect-ACK", "acked"},
		{"done", "session already closed", "acked"},
		{"done", "kicked by api", "acked"},
		{"done", "Disconnect-NAK", "nak"},
		{"dead", "max_retries_exceeded: private", "max_retries_exceeded"},
		{"dead", "password=secret", "operation_failed"},
	}
	for _, tc := range cases {
		if got := classifyOutboxOutcome(tc.status, tc.last); got != tc.want {
			t.Fatalf("classifyOutboxOutcome(%q,%q)=%q want %q", tc.status, tc.last, got, tc.want)
		}
	}
}

func TestOutboxFailureClassDoesNotExposeRawError(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"", ""},
		{"target session already closed", ""},
		{"COA_TIMEOUT secret=do-not-expose", "timeout"},
		{"Disconnect-NAK", "nak"},
		{"fcm_unconfigured", "unavailable"},
		{"max_retries_exceeded: private details", "max_retries_exceeded"},
		{"password=do-not-expose", "operation_failed"},
	} {
		if got := outboxFailureClass(tc.raw); got != tc.want {
			t.Fatalf("outboxFailureClass(%q)=%q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestCustomerStatementOmitsSecretsAndSeparatesClocks(t *testing.T) {
	ent := uuid.New()
	start := time.Date(2026, 12, 4, 8, 34, 28, 0, time.UTC)
	stop := start.Add(19 * time.Minute)
	limit := int64(104857600)
	got := buildCustomerStatement(Timeline{
		Case: Case{ID: ent, Complaint: "Usage is wrong"},
		Voucher: map[string]any{
			"code_hint": "ABCD-****",
			"status":    "redeemed",
		},
		Entitlements: []EntitlementEvidence{{
			ID: ent, Status: "active", ExpiresAt: stop.Add(time.Hour),
			BytesUsed: 104857727, BytesLimit: &limit,
		}},
		Sessions: []SessionEvidence{{
			AcctUniqueID: "late-final", StartTime: &start, StopTime: &stop, UpdateTime: &stop,
			InputOctets: 7281989, OutputOctets: 97575738,
		}},
		Events: []CaseEvent{{EventType: "credit.applied"}},
	})
	if got.CaseID != ent.String() || got.VoucherHint != "ABCD-****" || !got.RedeemByEnforced || got.PlanStatus != "active" {
		t.Fatalf("statement=%+v", got)
	}
	if got.TotalBytes != 104857727 || !got.SessionEndConfirmed || got.Adjustments != 1 {
		t.Fatalf("usage statement=%+v", got)
	}
	if got.AccessExpiresAt == nil || got.VoucherHint == "UNUSEDCODE1" {
		t.Fatal("must not expose a full voucher code")
	}
}

func TestRecommendComplaintActions(t *testing.T) {
	ent := uuid.New()
	grant := Timeline{Entitlements: []EntitlementEvidence{{ID: ent, Status: "active"}}}
	unused := Timeline{Voucher: map[string]any{"status": "unused"}}
	paid := Timeline{
		Entitlements: []EntitlementEvidence{{ID: ent, Status: "pending_fulfillment"}},
		Payments:     []PaymentEvidence{{Status: "paid", AmountKobo: 10000}},
	}
	stale := Timeline{
		Entitlements: []EntitlementEvidence{{ID: ent, Status: "active"}},
		Reservations: []ReservationEvidence{{Status: "started"}},
		Sessions:     []SessionEvidence{{AcctUniqueID: "open"}},
	}
	cases := []struct {
		complaint string
		timeline  Timeline
		want      string
	}{
		{"Voucher is not working", unused, "replace_voucher"},
		{"Voucher already used", grant, "transfer_device"},
		{"Expired before first use", unused, "replace_voucher"},
		{"Expired earlier than expected", grant, "credit"},
		{"Paid but no voucher", paid, "retry_delivery"},
		{"New phone does not work", grant, "transfer_device"},
		{"Phone was reset", grant, "transfer_device"},
		{"Private or random MAC changed", grant, "transfer_device"},
		{"Repeated disconnections", stale, "disconnect"},
		{"Connected to Wi-Fi, no internet", grant, "case.note"},
		{"Portal active, cannot browse", grant, "case.note"},
		{"Idle/offline while browsing", grant, "case.note"},
		{"Usage is wrong", grant, "credit"},
		{"Old active session blocks login", stale, "release_reservation"},
		{"Maximum devices reached", stale, "disconnect"},
		{"Redeemed at wrong site", unused, "replace_voucher"},
		{"Redeemed the wrong voucher", unused, "replace_voucher"},
		{"Refund, replacement, data or time credit", paid, "refund_request"},
	}
	for _, tc := range cases {
		got := recommend(tc.complaint, tc.timeline)
		found := false
		for _, item := range got {
			if item.Action == tc.want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%q recommended %+v, want %s", tc.complaint, got, tc.want)
		}
	}
}
