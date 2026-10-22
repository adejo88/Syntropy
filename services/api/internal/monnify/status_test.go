package monnify

import "testing"

func TestIsPaidStatus(t *testing.T) {
	for s, want := range map[string]bool{"PAID": true, "paid": true, "OVERPAID": true, " overpaid ": true,
		"PARTIALLY_PAID": false, "PENDING": false, "EXPIRED": false, "": false} {
		if got := IsPaidStatus(s); got != want {
			t.Errorf("IsPaidStatus(%q)=%v want %v", s, got, want)
		}
	}
}
