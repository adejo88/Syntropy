package reports

import "testing"
import "time"

func TestLagosCivilDate(t *testing.T) {
	still := time.Date(2026, 10, 3, 22, 30, 0, 0, time.UTC)
	next := time.Date(2026, 10, 3, 23, 30, 0, 0, time.UTC)
	if got := LagosCivilDate(still); got != "2026-10-03" {
		t.Fatalf("still: %s", got)
	}
	if got := LagosCivilDate(next); got != "2026-10-04" {
		t.Fatalf("next: %s", got)
	}
}

func TestApplyLagosDatesKeepsQualifiedColumnsValid(t *testing.T) {
	in := "p.paid_at::date >= $2 AND paid_at::date >= $2 AND v.redeemed_at::date >= $2 AND created_at::date >= $2"
	got := ApplyLagosDates(in)
	want := "(p.paid_at AT TIME ZONE 'Africa/Lagos')::date >= $2 AND (paid_at AT TIME ZONE 'Africa/Lagos')::date >= $2 AND (v.redeemed_at AT TIME ZONE 'Africa/Lagos')::date >= $2 AND (created_at AT TIME ZONE 'Africa/Lagos')::date >= $2"
	if got != want {
		t.Fatalf("got %s", got)
	}
}
