package compensation

import (
	"testing"
	"time"
)

func TestOverlapPaysRemainingTimeInsideTheOutage(t *testing.T) {
	// Bought 2h at 12:00, NAS down at 12:30 for 2h. 90 minutes were still paid.
	purchase := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	paidEnd := purchase.Add(2 * time.Hour)
	outageStart := purchase.Add(30 * time.Minute)
	recovery := outageStart.Add(2 * time.Hour)

	lost := OverlapSec(outageStart, recovery, purchase, paidEnd)
	if lost != 90*60 {
		t.Fatalf("lost = %d, want 5400", lost)
	}
	got := RestoredExpiry(paidEnd, recovery, lost)
	want := recovery.Add(90 * time.Minute)
	if !got.Equal(want) {
		t.Fatalf("restored expiry = %s, want %s", got, want)
	}
}

func TestOverlapDoesNotAddAFlatBuffer(t *testing.T) {
	start := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	// 5h still left, outage is 30 minutes. Credit is 30 minutes, not 45.
	lost := OverlapSec(start, start.Add(30*time.Minute), start.Add(-time.Hour), start.Add(5*time.Hour))
	if lost != 30*60 {
		t.Fatalf("lost = %d, want 1800", lost)
	}
}

func TestOverlapCapsAtThePaidWindow(t *testing.T) {
	purchase := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	paidEnd := purchase.Add(2 * time.Hour)
	outageStart := purchase.Add(30 * time.Minute)
	afterTwoHours := outageStart.Add(2 * time.Hour)
	afterFiveHours := outageStart.Add(5 * time.Hour)

	short := OverlapSec(outageStart, afterTwoHours, purchase, paidEnd)
	long := OverlapSec(outageStart, afterFiveHours, purchase, paidEnd)
	if short != 90*60 || long != short {
		t.Fatalf("cap failed: 2h outage %d, 5h outage %d", short, long)
	}
	// The balance stays 90 minutes ahead of the sweep while the NAS is still down.
	expiry := RestoredExpiry(paidEnd, afterFiveHours, long)
	if !expiry.Equal(afterFiveHours.Add(90 * time.Minute)) {
		t.Fatalf("sliding expiry = %s", expiry)
	}
}

func TestOverlapKeepsUnusedTimeWhenTheOutageIsShorter(t *testing.T) {
	purchase := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	paidEnd := purchase.Add(2 * time.Hour)
	outageStart := purchase.Add(30 * time.Minute)
	asOf := outageStart.Add(30 * time.Minute)

	lost := OverlapSec(outageStart, asOf, purchase, paidEnd)
	if lost != 30*60 {
		t.Fatalf("lost = %d, want 1800", lost)
	}
	got := RestoredExpiry(paidEnd, asOf, lost)
	// Original end 14:00 plus 30 minutes. At 13:00 the customer still has 90 minutes.
	if !got.Equal(paidEnd.Add(30 * time.Minute)) {
		t.Fatalf("expiry = %s", got)
	}
}

func TestOverlapStartsAtPurchaseDuringTheOutage(t *testing.T) {
	outageStart := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	purchase := outageStart.Add(time.Hour)
	paidEnd := purchase.Add(2 * time.Hour)
	recovery := outageStart.Add(2 * time.Hour)

	lost := OverlapSec(outageStart, recovery, purchase, paidEnd)
	if lost != 60*60 {
		t.Fatalf("lost = %d, want 3600 (only the hour after purchase)", lost)
	}
}

func TestOverlapIgnoresAPlanThatAlreadyEnded(t *testing.T) {
	outageStart := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	lost := OverlapSec(outageStart, outageStart.Add(time.Hour), outageStart.Add(-2*time.Hour), outageStart)
	if lost != 0 {
		t.Fatalf("lost = %d, want 0", lost)
	}
}

func TestEntitlementRestoreSkipsSubMinuteWhileThePlanIsStillOpen(t *testing.T) {
	purchase := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	paidEnd := purchase.Add(2 * time.Hour)
	outageStart := purchase.Add(30 * time.Minute)
	current := paidEnd.Add(30 * time.Minute) // previous sweep already restored 30 minutes
	asOf := outageStart.Add(30*time.Minute + 20*time.Second)

	_, _, apply := entitlementRestore(purchase, paidEnd, current, outageStart, asOf, 30*60, false)
	if apply {
		t.Fatal("a 20s step during an open outage must wait for the next sweep")
	}
}

func TestEntitlementRestorePaysAShortRemainderOnceThePlanHasEnded(t *testing.T) {
	purchase := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	paidEnd := purchase.Add(31 * time.Minute) // 60 seconds left when the NAS died
	outageStart := purchase.Add(30 * time.Minute)
	detected := outageStart.Add(31 * time.Minute)

	target, lost, apply := entitlementRestore(purchase, paidEnd, paidEnd, outageStart, detected, 0, false)
	if !apply || lost != 60 {
		t.Fatalf("apply=%v lost=%d, want the 60s remainder", apply, lost)
	}
	if !target.Equal(detected.Add(time.Minute)) {
		t.Fatalf("target = %s", target)
	}
}

func TestEntitlementRestorePaysTheRecoveryTail(t *testing.T) {
	purchase := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	paidEnd := purchase.Add(5 * time.Hour)
	outageStart := purchase
	current := paidEnd.Add(30 * time.Minute)
	recovery := outageStart.Add(30*time.Minute + 20*time.Second)

	target, lost, apply := entitlementRestore(purchase, paidEnd, current, outageStart, recovery, 30*60, true)
	if !apply {
		t.Fatal("recovery must pay a sub-minute tail")
	}
	if lost != int64((30*time.Minute+20*time.Second)/time.Second) {
		t.Fatalf("lost = %d", lost)
	}
	if !target.Equal(paidEnd.Add(time.Duration(lost) * time.Second)) {
		t.Fatalf("target = %s", target)
	}
}
