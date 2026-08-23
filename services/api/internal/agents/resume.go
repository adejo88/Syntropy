package agents

import (
	"time"

	"github.com/salanium/syntropy/services/api/internal/acctsync"
)

// ResumeSnapshot is the entitlement row needed to decide voucher re-entry.
type ResumeSnapshot struct {
	Status     string
	Source     string
	ExpiresAt  time.Time
	BytesUsed  int64
	BytesLimit *int64
	RouterID   string
}

// SessionStillValid is true when a redeemed voucher may reconnect this grant.
func SessionStillValid(s ResumeSnapshot, now time.Time) bool {
	if s.Source != "voucher" {
		return false
	}
	if s.Status != "active" && s.Status != "grace" {
		return false
	}
	if !s.ExpiresAt.After(now) {
		return false
	}
	return !acctsync.QuotaExhausted(s.BytesUsed, s.BytesLimit)
}
