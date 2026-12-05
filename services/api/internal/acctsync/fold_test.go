package acctsync

import "testing"

func TestFoldedUsageKeepsClosedSessions(t *testing.T) {
	// A session that ended yesterday is newlyClosed. It must still count tomorrow.
	closed, used := FoldedUsage(0, 2_000_000_000, 0)
	if closed != 2_000_000_000 || used != 2_000_000_000 {
		t.Fatalf("closed=%d used=%d", closed, used)
	}
	// The next sync folds nothing new. The closed total stays, and the open session is added.
	closed, used = FoldedUsage(closed, 0, 500_000_000)
	if closed != 2_000_000_000 || used != 2_500_000_000 {
		t.Fatalf("after reopen closed=%d used=%d", closed, used)
	}
}

func TestFoldedUsageDoesNotDoubleCount(t *testing.T) {
	closed, used := FoldedUsage(100, 40, 10)
	if closed != 140 || used != 150 {
		t.Fatalf("closed=%d used=%d", closed, used)
	}
	closed, used = FoldedUsage(closed, 0, 10)
	if closed != 140 || used != 150 {
		t.Fatalf("second fold closed=%d used=%d", closed, used)
	}
}

func TestShouldPushTimeout(t *testing.T) {
	if s, ok := ShouldPushTimeout(3600, 60); !ok || s != "60" {
		t.Fatalf("overstay: %q %v", s, ok)
	}
	if _, ok := ShouldPushTimeout(60, 60); ok {
		t.Fatal("already equal")
	}
	if _, ok := ShouldPushTimeout(120, 60); ok {
		t.Fatal("one sync of drift must not enqueue another CoA")
	}
	if _, ok := ShouldPushTimeout(30, 60); ok {
		t.Fatal("stored shorter than remaining")
	}
	if _, ok := ShouldPushTimeout(3600, 0); ok {
		t.Fatal("expired is the expiry sweeper")
	}
}

func TestFoldedUsageIgnoresNegative(t *testing.T) {
	closed, used := FoldedUsage(-5, -1, -2)
	if closed != 0 || used != 0 {
		t.Fatalf("closed=%d used=%d", closed, used)
	}
}

func TestFoldCheckpointAcceptsLateFinalCountersOnce(t *testing.T) {
	delta, next, regression := FoldCheckpoint(0, 104_857_727)
	if delta != 104_857_727 || next != 104_857_727 || regression {
		t.Fatalf("late final: delta=%d next=%d regression=%v", delta, next, regression)
	}
	delta, next, regression = FoldCheckpoint(next, 104_857_727)
	if delta != 0 || next != 104_857_727 || regression {
		t.Fatalf("duplicate final: delta=%d next=%d regression=%v", delta, next, regression)
	}
}

func TestCombinedOctetsFoldsGigawordsPast4GiB(t *testing.T) {
	if got := CombinedOctets(1, 1); got != (1<<32)+1 {
		t.Fatalf("4GiB+1 = %d", got)
	}
	if got := CombinedOctets(-3, -1); got != 0 {
		t.Fatalf("negatives = %d", got)
	}
	delta, next, regression := FoldCheckpoint(0, CombinedOctets(0, 1)+100)
	if regression || delta != (1<<32)+100 || next != delta {
		t.Fatalf("late >4GiB fold delta=%d next=%d regression=%v", delta, next, regression)
	}
}

func TestFoldCheckpointFlagsCounterRegressionWithoutSubtracting(t *testing.T) {
	delta, next, regression := FoldCheckpoint(100, 90)
	if delta != 0 || next != 100 || !regression {
		t.Fatalf("delta=%d next=%d regression=%v", delta, next, regression)
	}
}
