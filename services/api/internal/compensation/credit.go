package compensation

import "time"

// OverlapSec is the paid time that fell inside [outageStart, asOf].
// A plan that ended before the outage, or that starts after asOf, overlaps nothing.
// The detection wait is already inside that window because outageStart is the
// last heartbeat, so callers must not add a second flat buffer.
func OverlapSec(outageStart, asOf, paidStart, paidEnd time.Time) int64 {
	if !asOf.After(outageStart) || !paidEnd.After(paidStart) {
		return 0
	}
	start := outageStart
	if paidStart.After(start) {
		start = paidStart
	}
	end := asOf
	if paidEnd.Before(end) {
		end = paidEnd
	}
	if !end.After(start) {
		return 0
	}
	return int64(end.Sub(start) / time.Second)
}

// RestoredExpiry places the lost overlap where the customer can still use it.
// While the original paid end is still ahead of asOf, the expiry moves out by
// lostSec. Once the blackout has run past that paid end, the expiry is asOf
// plus the lost overlap, so the credit is not consumed by the rest of the outage.
func RestoredExpiry(paidEnd, asOf time.Time, lostSec int64) time.Time {
	if lostSec < 0 {
		lostSec = 0
	}
	base := paidEnd
	if asOf.After(base) {
		base = asOf
	}
	return base.Add(time.Duration(lostSec) * time.Second)
}

// entitlementRestore is one sweep for one entitlement.
// paidEnd is the expiry before any credit for this outage. currentExpiry is
// the live expires_at. already is the overlap already recorded.
// The returned lost value never shrinks. apply is false when the move is
// under a minute and the outage is still open, except when the paid window
// is already over: that remainder will not grow, so it is paid immediately.
func entitlementRestore(paidStart, paidEnd, currentExpiry, outageStart, asOf time.Time, already int64, resolving bool) (target time.Time, lost int64, apply bool) {
	lost = OverlapSec(outageStart, asOf, paidStart, paidEnd)
	if lost < already {
		lost = already
	}
	target = RestoredExpiry(paidEnd, asOf, lost)
	if lost <= 0 || !target.After(currentExpiry) {
		return target, lost, false
	}
	gap := int64(target.Sub(currentExpiry) / time.Second)
	if gap >= MinExtendSec || (resolving && gap > 0) {
		return target, lost, true
	}
	if !paidEnd.After(asOf) && lost > already {
		return target, lost, true
	}
	return target, lost, false
}

// creditSettled reports that this entitlement's overlap will not grow on a
// later sweep. That is true at recovery, and while the outage is still open
// once asOf has passed the original paid end.
func creditSettled(paidEnd, asOf time.Time, resolving bool) bool {
	return resolving || !paidEnd.After(asOf)
}
