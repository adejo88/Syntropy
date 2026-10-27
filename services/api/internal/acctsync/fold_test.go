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
