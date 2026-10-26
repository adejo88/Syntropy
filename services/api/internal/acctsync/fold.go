package acctsync

import "strconv"

// pushTimeoutSlack is longer than one accounting sync (30s). radreply is
// rewritten to the seconds still left on every pass, so the stored timeout is
// always a little higher than the new remainder. The NAS counts its own
// Session-Timeout down; CoA is only for a real shorten.
const pushTimeoutSlack = 60

// ShouldPushTimeout is true when the NAS was given a meaningfully longer
// session than the time still left. A single sync of drift does not push.
func ShouldPushTimeout(stored, remain int) (string, bool) {
	if remain < 1 || stored <= remain+pushTimeoutSlack {
		return "", false
	}
	return strconv.Itoa(remain), true
}

// FoldedUsage is the high-water data counter.
// bytesClosed is usage already taken from stopped sessions.
// newlyClosed is stopped usage not folded yet. openOctets is the live session.
// Folding newlyClosed again with zero does not increase the closed total.
func FoldedUsage(bytesClosed, newlyClosed, openOctets int64) (closed, used int64) {
	if newlyClosed < 0 {
		newlyClosed = 0
	}
	if openOctets < 0 {
		openOctets = 0
	}
	if bytesClosed < 0 {
		bytesClosed = 0
	}
	closed = bytesClosed + newlyClosed
	used = closed + openOctets
	return closed, used
}
