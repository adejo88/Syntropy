package fleet

import (
	"strconv"
	"strings"
)

// FormatPeerIP builds a /32 AllowedIP from a /24 base ("10.0.0") and host octet.
func FormatPeerIP(subnetBase string, octet int) string {
	base := strings.TrimSpace(subnetBase)
	if base == "" {
		base = "10.0.0"
	}
	return base + "." + strconv.Itoa(octet) + "/32"
}

// ValidPeerOctet is a usable host on a /24 (hub is .1; .0/.255 reserved).
func ValidPeerOctet(n int) bool {
	return n >= 2 && n <= 254
}

// NextPeerOctet increments a host octet, wrapping 254 → 2.
func NextPeerOctet(current int) (int, bool) {
	if !ValidPeerOctet(current) && current != 254 {
		if current < 2 {
			return 2, true
		}
	}
	n := current + 1
	if n > 254 {
		return 2, true
	}
	return n, ValidPeerOctet(n)
}

// ShouldUsePlatformRADIUS reports whether a platform secret meets the RFC 2865
// 16-octet floor. It is not a NAS tier and must not choose the secret a new
// script embeds.
func ShouldUsePlatformRADIUS(secret string) bool {
	return len(strings.TrimSpace(secret)) >= 16
}
