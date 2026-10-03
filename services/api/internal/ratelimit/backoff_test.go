package ratelimit

import (
	"testing"
	"time"
)

// fakeClock lets a test walk the schedule without sleeping.
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func newTestBackoff(threshold, maxAttempts int) (*FailureBackoff, *fakeClock) {
	f := NewFailureBackoff(threshold, maxAttempts, 30*time.Second, time.Hour, 100)
	c := &fakeClock{t: time.Unix(1700000000, 0)}
	f.now = c.now
	return f, c
}

func (c *fakeClock) add(d time.Duration) { c.t = c.t.Add(d) }

func TestBackoffSilentUntilThreshold(t *testing.T) {
	f, _ := newTestBackoff(10, 100)
	for i := 0; i < 9; i++ {
		f.Record("code:A")
	}
	if f.Locked("code:A") {
		t.Fatal("9 failures must not lock at threshold 10")
	}
	f.Record("code:A")
	if !f.Locked("code:A") {
		t.Fatal("the 10th consecutive failure must lock")
	}
	if got := f.RetryAfter("code:A"); got != 30*time.Second {
		t.Fatalf("first lockout should be base 30s, got %s", got)
	}
}

func TestBackoffGrowsThenCaps(t *testing.T) {
	f, clk := newTestBackoff(10, 100)
	for i := 0; i < 10; i++ {
		f.Record("code:A")
	}
	want := 30 * time.Second
	for i := 0; i < 30; i++ {
		if !f.Locked("code:A") {
			t.Fatalf("round %d: expected locked", i)
		}
		if got := f.RetryAfter("code:A"); got != want {
			t.Fatalf("round %d: expected %s, got %s", i, want, got)
		}
		clk.add(want)
		f.Record("code:A")
		if want *= 2; want > time.Hour {
			want = time.Hour
		}
	}
}

func TestBackoffResetsOnSuccess(t *testing.T) {
	f, _ := newTestBackoff(3, 100)
	f.Record("code:A")
	f.Record("code:A")
	f.Reset("code:A")
	f.Record("code:A")
	f.Record("code:A")
	if f.Locked("code:A") {
		t.Fatal("success must restart the streak: 2 failures after a reset cannot lock at 3")
	}
	f.Record("code:A")
	if !f.Locked("code:A") {
		t.Fatal("third failure after the reset must lock")
	}
}

// NIST SP 800-63B §5.2.2 allows at most 100 consecutive failed attempts on one
// authenticator. Past the ceiling the key must stay locked rather than free.
func TestBackoffHonoursAttemptCeiling(t *testing.T) {
	f, clk := newTestBackoff(10, 100)
	for i := 0; i < 100; i++ {
		clk.add(f.RetryAfter("code:A"))
		f.Record("code:A")
	}
	if !f.Locked("code:A") {
		t.Fatal("still locked at the ceiling")
	}
	clk.add(time.Hour)
	if f.Locked("code:A") {
		t.Fatal("window must expire so the count is observable")
	}
	f.Record("code:A")
	if got := f.RetryAfter("code:A"); got != time.Hour {
		t.Fatalf("ceiling must keep the maximum lockout, got %s", got)
	}
}

func TestBackoffIsPerKey(t *testing.T) {
	f, _ := newTestBackoff(2, 100)
	f.Record("code:A")
	f.Record("code:A")
	if f.Locked("code:B") {
		t.Fatal("another authenticator must not inherit the lockout")
	}
}

// Keys are attacker-influenceable (any string in the code field), so an
// unbounded map is a memory-exhaustion bug.
func TestBackoffBoundsKeyMemory(t *testing.T) {
	f := NewFailureBackoff(1, 100, 30*time.Second, time.Hour, 50)
	for i := 0; i < 500; i++ {
		f.Record(time.Now().Add(time.Duration(i) * time.Second).String())
	}
	if n := len(f.states); n > 50 {
		t.Fatalf("states grew to %d over a maxKeys of 50", n)
	}
}

func TestNilBackoffIsInert(t *testing.T) {
	var f *FailureBackoff
	f.Record("x")
	f.Reset("x")
	if f.Locked("x") || f.RetryAfter("x") != 0 {
		t.Fatal("nil limiter must allow everything")
	}
}
