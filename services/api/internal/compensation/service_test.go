package compensation

import (
	"testing"
	"time"
)

var base = time.Date(2026, 8, 22, 12, 0, 0, 0, time.UTC)

func TestPlanCompensationFirstDetectionPaysElapsedPlusBuffer(t *testing.T) {
	// Outage opened at 12:00 (last heartbeat); sweep at 12:31 (31 min lost).
	now := base.Add(31 * time.Minute)
	res := PlanCompensation(Plan{
		StartedAt:         base,
		LastCompensatedAt: base, // never compensated
		CompensatedSec:    0,
	}, now)
	if !res.Apply {
		t.Fatal("first detection must apply")
	}
	if !res.Buffered {
		t.Fatal("first payment of an outage must include the buffer")
	}
	want := int64(31*60 + BufferSec) // elapsed + 15 min buffer
	if res.ExtendSec != want {
		t.Fatalf("ExtendSec = %d, want %d (elapsed + buffer)", res.ExtendSec, want)
	}
	if res.Resolve {
		t.Fatal("outage still ongoing — must not resolve")
	}
}

func TestPlanCompensationFirstDetectionWithDetectionTimestampAnchorPaysFullElapsedPlusBuffer(t *testing.T) {
	// Outage started at 12:00, detected at 12:30 (DB defaulted last_compensated_at = 12:30).
	// Sweep runs at 12:30:05. The user must STILL receive the full 30m outage + buffer!
	now := base.Add(30*time.Minute + 5*time.Second)
	res := PlanCompensation(Plan{
		StartedAt:         base,
		LastCompensatedAt: base.Add(30 * time.Minute), // anchored to detection
		CompensatedSec:    0,
	}, now)
	if !res.Apply || !res.Buffered {
		t.Fatal("first sweep must apply and include buffer")
	}
	want := int64(30*60 + 5 + BufferSec) // 30m05s + 15m buffer
	if res.ExtendSec != want {
		t.Fatalf("ExtendSec = %d, want %d", res.ExtendSec, want)
	}
}

func TestPlanCompensationOngoingSweepPaysOnlyUncompensatedTime(t *testing.T) {
	// Compensated up to 12:31; sweep at 13:01 → only 30 more minutes.
	now := base.Add(61 * time.Minute)
	res := PlanCompensation(Plan{
		StartedAt:         base,
		LastCompensatedAt: base.Add(31 * time.Minute),
		CompensatedSec:    31*60 + BufferSec, // buffer already granted
	}, now)
	if !res.Apply || res.Buffered {
		t.Fatalf("ongoing sweep must pay plain delta without new buffer: %+v", res)
	}
	if res.Resolve {
		t.Fatal("still down — must not resolve")
	}
	if res.ExtendSec != 30*60 {
		t.Fatalf("ExtendSec = %d, want %d", res.ExtendSec, 30*60)
	}
}

func TestPlanCompensationRecoveryPaysTailAndResolves(t *testing.T) {
	now := base.Add(62 * time.Minute)
	res := PlanCompensation(Plan{
		StartedAt:         base,
		LastCompensatedAt: base.Add(60 * time.Minute), // last top-up at 13:00
		CompensatedSec:    4000,
		Recovered:         true,
	}, now)
	if !res.Apply || !res.Resolve {
		t.Fatalf("recovery with meaningful tail must apply and resolve: %+v", res)
	}
	if res.Buffered {
		t.Fatal("recovery must not re-grant the buffer")
	}
	if res.ExtendSec != 2*60 {
		t.Fatalf("tail = %d, want 120", res.ExtendSec)
	}
}

func TestPlanCompensationRecoveryBeforeAnyPaymentGrantsFullOutagePlusBuffer(t *testing.T) {
	// Router died >30 min, recovered, then worker saw it — customers still lost the outage.
	now := base.Add(35 * time.Minute)
	res := PlanCompensation(Plan{
		StartedAt:         base,
		LastCompensatedAt: base,
		CompensatedSec:    0,
		Recovered:         true,
	}, now)
	if !res.Apply || !res.Resolve {
		t.Fatalf("unpaid recovered outage must compensate once: %+v", res)
	}
	want := int64(35*60 + BufferSec)
	if res.ExtendSec != want {
		t.Fatalf("ExtendSec = %d, want %d", res.ExtendSec, want)
	}
}

func TestPlanCompensationTinyRecoveryTailSkipsExtensionButResolves(t *testing.T) {
	now := base.Add(30*time.Minute + 90*time.Second)
	res := PlanCompensation(Plan{
		StartedAt:         base,
		LastCompensatedAt: now.Add(-45 * time.Second), // 45s tail < floor
		CompensatedSec:    BufferSec + 1800,
		Recovered:         true,
	}, now)
	if res.Apply {
		t.Fatal("sub-minute tail should not churn RADIUS rows")
	}
	if !res.Resolve {
		t.Fatal("recovery must still resolve the outage")
	}
}

func TestPlanCompensationNeverNegativeDue(t *testing.T) {
	// Clock skew guard: last_compensated_at slightly in the future.
	now := base.Add(time.Minute)
	res := PlanCompensation(Plan{
		StartedAt:         base,
		LastCompensatedAt: now.Add(2 * time.Minute),
		CompensatedSec:    5000,
	}, now)
	if res.Apply && res.ExtendSec < 0 {
		t.Fatalf("negative extension leaked through: %+v", res)
	}
}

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
	if BufferSec != 900 {
		t.Fatal("buffer must be 15 minutes per spec")
	}
}
