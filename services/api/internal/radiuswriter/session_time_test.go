package radiuswriter

import (
	"testing"
	"time"
)

func TestRemainingSeconds(t *testing.T) {
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
	if got := RemainingSeconds(now.Add(time.Hour), now); got != 3600 {
		t.Fatalf("hour left: %d", got)
	}
	if got := RemainingSeconds(now.Add(500*time.Millisecond), now); got != 1 {
		t.Fatalf("subsecond still ahead: %d", got)
	}
	if got := RemainingSeconds(now, now); got != 0 {
		t.Fatalf("exact expiry: %d", got)
	}
	if got := RemainingSeconds(now.Add(-time.Second), now); got != 0 {
		t.Fatalf("past: %d", got)
	}
	if got := RemainingSeconds(time.Time{}, now); got != 0 {
		t.Fatalf("zero: %d", got)
	}
}
