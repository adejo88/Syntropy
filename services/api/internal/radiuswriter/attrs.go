package radiuswriter

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// NormalizeMikrotikRate converts operator-facing rates into Mikrotik-Rate-Limit form.
// Accepts: "5M/2M", "5m/2m", "512k/512k", "5/2" (treated as Mbps), "5Mbps/2Mbps".
// Returns download/upload as MikroTik expects: rx(download)/tx(upload).
func NormalizeMikrotikRate(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "1M/1M"
	}
	// Already single token without slash → apply both directions
	if !strings.Contains(raw, "/") {
		one := normalizeOneRate(raw)
		return one + "/" + one
	}
	parts := strings.SplitN(raw, "/", 2)
	down := normalizeOneRate(parts[0])
	up := normalizeOneRate(parts[1])
	return down + "/" + up
}

func normalizeOneRate(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.TrimSuffix(s, "bps")
	s = strings.TrimSuffix(s, "bit")
	s = strings.TrimSuffix(s, "s")
	if s == "" {
		return "1M"
	}
	// bare number → Mbps (operator form)
	if isAllDigitsOrDecimal(s) {
		return strings.TrimSuffix(s, ".0") + "M"
	}
	// 5mbps / 5mb
	if strings.HasSuffix(s, "mbps") {
		return strings.TrimSuffix(s, "mbps") + "M"
	}
	if strings.HasSuffix(s, "mb") {
		return strings.TrimSuffix(s, "mb") + "M"
	}
	if strings.HasSuffix(s, "m") {
		return strings.TrimSuffix(s, "m") + "M"
	}
	if strings.HasSuffix(s, "kbps") {
		return strings.TrimSuffix(s, "kbps") + "k"
	}
	if strings.HasSuffix(s, "kb") {
		return strings.TrimSuffix(s, "kb") + "k"
	}
	if strings.HasSuffix(s, "k") {
		return s
	}
	if strings.HasSuffix(s, "g") || strings.HasSuffix(s, "gb") || strings.HasSuffix(s, "gbps") {
		s = strings.TrimSuffix(s, "ps")
		s = strings.TrimSuffix(s, "b")
		s = strings.TrimSuffix(s, "g")
		return s + "G"
	}
	return s
}

func isAllDigitsOrDecimal(s string) bool {
	dot := 0
	for _, r := range s {
		if r == '.' {
			dot++
			if dot > 1 {
				return false
			}
			continue
		}
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

// RateToWISPrBits parses a Mikrotik-style single rate into bits/s for WISPr attributes.
func RateToWISPrBits(one string) int64 {
	one = strings.TrimSpace(strings.ToLower(one))
	mult := int64(1)
	switch {
	case strings.HasSuffix(one, "g"):
		mult = 1_000_000_000
		one = strings.TrimSuffix(one, "g")
	case strings.HasSuffix(one, "m"):
		mult = 1_000_000
		one = strings.TrimSuffix(one, "m")
	case strings.HasSuffix(one, "k"):
		mult = 1_000
		one = strings.TrimSuffix(one, "k")
	}
	f, err := strconv.ParseFloat(one, 64)
	if err != nil || f <= 0 {
		return 0
	}
	return int64(f * float64(mult))
}

// BuildAccessReplyAttrs builds radreply rows for Hotspot/PPPoE Access-Accept.
// Best practice for MikroTik:
//   - Session-Timeout (seconds remaining)
//   - Mikrotik-Rate-Limit (download/upload)
//   - WISPr-Bandwidth-Max-* as portable fallback (bits/s)
//   - Mikrotik-Total-Limit for data cap (bytes)
//   - Acct-Interim-Interval so Core can enforce + UI stays live
func BuildAccessReplyAttrs(durationSec int, rateLimit string, dataBytes *int64, sharedUsers int, expiresAt time.Time) [][2]string {
	if durationSec <= 0 {
		durationSec = 3600
	}
	// Cap session timeout by absolute entitlement expiry (never re-grant past expiry).
	if !expiresAt.IsZero() {
		remain := int(time.Until(expiresAt).Seconds())
		if remain < 60 {
			remain = 60
		}
		if remain < durationSec {
			durationSec = remain
		}
	}
	rate := NormalizeMikrotikRate(rateLimit)
	if sharedUsers < 1 {
		sharedUsers = 1
	}

	replies := [][2]string{
		{"Session-Timeout", strconv.Itoa(durationSec)},
		{"Idle-Timeout", "600"},
		{"Acct-Interim-Interval", "60"},
		{"Mikrotik-Rate-Limit", rate},
	}

	// WISPr bandwidth (bits per second) — many NAS honor these when vendor attr fails
	parts := strings.SplitN(rate, "/", 2)
	downBits := RateToWISPrBits(parts[0])
	upBits := downBits
	if len(parts) > 1 {
		upBits = RateToWISPrBits(parts[1])
	}
	if downBits > 0 {
		replies = append(replies, [2]string{"WISPr-Bandwidth-Max-Down", strconv.FormatInt(downBits, 10)})
	}
	if upBits > 0 {
		replies = append(replies, [2]string{"WISPr-Bandwidth-Max-Up", strconv.FormatInt(upBits, 10)})
	}

	if dataBytes != nil && *dataBytes > 0 {
		// MikroTik total volume (bytes). Also set recv/xmit if huge total.
		replies = append(replies, [2]string{"Mikrotik-Total-Limit", fmt.Sprintf("%d", *dataBytes)})
	}

	// FreeRADIUS simultaneous-use reads radcheck; still emit for NAS that honor it.
	replies = append(replies, [2]string{"Simultaneous-Use", strconv.Itoa(sharedUsers)})

	return replies
}

// BuildExpirationCheck returns radcheck Expiration so FreeRADIUS rejects after wall-clock end.
// Format accepted by rlm_expiration: "Jan 02 2006 15:04:05"
func BuildExpirationCheck(expiresAt time.Time) (attr, op, value string, ok bool) {
	if expiresAt.IsZero() || expiresAt.Before(time.Now().UTC()) {
		return "", "", "", false
	}
	// FreeRADIUS Expiration: "Mon DD YYYY HH:MM:SS" in local server time (UTC here).
	return "Expiration", ":=", expiresAt.UTC().Format("Jan 02 2006 15:04:05"), true
}
