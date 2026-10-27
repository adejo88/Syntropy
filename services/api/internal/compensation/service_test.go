package compensation

import (
	"testing"
	"time"
)

var base = time.Date(2026, 8, 22, 12, 0, 0, 0, time.UTC)

func TestShouldOpenGapAfterLongSilence(t *testing.T) {
	prev := base
	got, ok := ShouldOpenGap(GapObservation{
		PreviousHeartbeat: &prev,
		ObservedAt:        base.Add(45 * time.Minute),
	})
	if !ok || !got.Equal(prev) {
		t.Fatalf("45m silence must open from the last heartbeat: %v %v", got, ok)
	}
}

func TestShouldOpenGapOnShortReboot(t *testing.T) {
	prev := base
	old := int64(3600)
	fresh := int64(40)
	got, ok := ShouldOpenGap(GapObservation{
		PreviousHeartbeat: &prev,
		ObservedAt:        base.Add(8 * time.Minute),
		PreviousUptime:    &old,
		NewUptime:         &fresh,
	})
	if !ok || !got.Equal(prev) {
		t.Fatalf("8m power cut that rebooted the board must open: %v %v", got, ok)
	}
}

func TestShouldOpenGapIgnoresTunnelFlap(t *testing.T) {
	prev := base
	old := int64(3600)
	grew := int64(3700)
	if _, ok := ShouldOpenGap(GapObservation{
		PreviousHeartbeat: &prev,
		ObservedAt:        base.Add(8 * time.Minute),
		PreviousUptime:    &old,
		NewUptime:         &grew,
	}); ok {
		t.Fatal("uptime increased — this is a tunnel flap, not a power cut")
	}
	if _, ok := ShouldOpenGap(GapObservation{
		PreviousHeartbeat: &prev,
		ObservedAt:        base.Add(8 * time.Minute),
	}); ok {
		t.Fatal("short silence without a reboot must not open")
	}
}

func TestShouldOpenGapRejectsNoise(t *testing.T) {
	prev := base
	old := int64(30) // board was not up long enough to call this a reboot
	fresh := int64(1)
	if _, ok := ShouldOpenGap(GapObservation{
		PreviousHeartbeat: &prev,
		ObservedAt:        base.Add(8 * time.Minute),
		PreviousUptime:    &old,
		NewUptime:         &fresh,
	}); ok {
		t.Fatal("tiny previous uptime is not evidence of a power cut")
	}
	if _, ok := ShouldOpenGap(GapObservation{
		PreviousHeartbeat: &prev,
		ObservedAt:        base.Add(30 * time.Second),
	}); ok {
		t.Fatal("sub-minute gap must not open")
	}
	if _, ok := ShouldOpenGap(GapObservation{ObservedAt: base}); ok {
		t.Fatal("missing previous heartbeat must not open")
	}
}

func TestConstantsMatchSpec(t *testing.T) {
	if HeartbeatLossAfter != 30*time.Minute {
		t.Fatal("heartbeat loss threshold must be 30 minutes per spec")
	}
	if MinExtendSec != 60 {
		t.Fatal("open-outage credit steps below a minute must wait")
	}
}
