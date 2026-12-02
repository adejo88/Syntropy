package agents

import (
	"context"
	"testing"
)

// A restore token is proof of ownership, so a phone that comes back with a
// new (randomized) MAC keeps its grant; the session its old MAC left open
// is kicked through the takeover path, and the move is recorded.
func TestDeviceRestoredKicksOldMACSession(t *testing.T) {
	ctx := context.Background()
	kick := &fakeKicker{}
	f, first := takeoverSetup(t, 1, kick, true)
	f.svc.DeviceRestored(ctx, first.EntitlementID, tkNew)
	if len(kick.payloads) != 1 || kick.payloads[0]["reason"] != "takeover" ||
		kick.payloads[0]["old_mac"] != tkOld || kick.payloads[0]["new_mac"] != tkNew {
		t.Fatalf("restore must kick the old MAC's session: %+v", kick.payloads)
	}
	var cur, reason string
	_ = f.pool.QueryRow(ctx, `SELECT mac::text FROM entitlement_devices WHERE entitlement_id=$1 AND released_at IS NULL`, first.EntitlementID).Scan(&cur)
	_ = f.pool.QueryRow(ctx, `SELECT released_reason FROM entitlement_devices WHERE entitlement_id=$1 AND released_at IS NOT NULL`, first.EntitlementID).Scan(&reason)
	if cur != "aa:aa:aa:aa:ad:02" || reason != "restore" {
		t.Fatalf("device history: current=%s released=%s", cur, reason)
	}
	// Same MAC again: nothing to kick.
	f.svc.DeviceRestored(ctx, first.EntitlementID, tkNew)
	if len(kick.payloads) != 1 {
		t.Fatal("same phone restoring must not kick")
	}
}

func TestDeviceRestoredWithoutTakeoverOnlyRecords(t *testing.T) {
	ctx := context.Background()
	kick := &fakeKicker{}
	f, first := takeoverSetup(t, 1, kick, false)
	f.svc.DeviceRestored(ctx, first.EntitlementID, tkNew)
	if len(kick.payloads) != 0 {
		t.Fatal("feature flag off: no kick")
	}
	var cur string
	_ = f.pool.QueryRow(ctx, `SELECT mac::text FROM entitlement_devices WHERE entitlement_id=$1 AND released_at IS NULL`, first.EntitlementID).Scan(&cur)
	if cur != "aa:aa:aa:aa:ad:02" {
		t.Fatalf("device still recorded: %q", cur)
	}
}
