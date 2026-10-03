package radiuswriter

import "strings"

// FUPRate is the Mikrotik-Rate-Limit for this usage.
// Once used reaches a positive threshold and a FUP rate is set, that rate replaces the plan rate.
func FUPRate(planRate, fupRate string, used int64, threshold *int64) string {
	plan := NormalizeMikrotikRate(planRate)
	if threshold == nil || *threshold <= 0 || used < *threshold {
		return plan
	}
	if strings.TrimSpace(fupRate) == "" {
		return plan
	}
	return NormalizeMikrotikRate(fupRate)
}
