package radiuswriter

// SplitOctetsGigawords splits a 64-bit byte count into RFC 2869
// Acct-*-Gigawords (high 32) + 32-bit octets (low 32).
func SplitOctetsGigawords(bytes int64) (lo uint32, hi uint32) {
	if bytes <= 0 {
		return 0, 0
	}
	u := uint64(bytes)
	return uint32(u), uint32(u >> 32)
}
