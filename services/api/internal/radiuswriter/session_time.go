package radiuswriter

import "time"

// RemainingSeconds is the Session-Timeout to send at this moment.
// It is at least 1 while expiresAt is still ahead, and 0 once that time has passed.
func RemainingSeconds(expiresAt, now time.Time) int {
	if expiresAt.IsZero() || !expiresAt.After(now) {
		return 0
	}
	sec := int(expiresAt.Sub(now).Seconds())
	if sec < 1 {
		return 1
	}
	return sec
}
