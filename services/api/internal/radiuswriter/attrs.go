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

// AccessPolicy is the MikroTik Access-Accept surface for a provisioned entitlement.
type AccessPolicy struct {
	// EntitlementID, when set, is emitted as the RADIUS Class attribute:
	// RFC 2866 §5.5 has the NAS echo it unchanged in every Start/Interim/Stop,
	// so each radacct row is self-describing without the username convention.
	EntitlementID string
	DurationSec   int
	RateLimit     string
	DataBytes     *int64
	SharedUsers   int
	ExpiresAt     time.Time
}

// BuildAccessReplyAttrs builds radreply rows for Hotspot/PPPoE Access-Accept.
// MikroTik Hotspot forwards only after Access-Accept includes Mikrotik-Rate-Limit
// and Session-Timeout. Byte caps use 32-bit limit + Gigawords to avoid 4 GiB wrap.
func BuildAccessReplyAttrs(p AccessPolicy) [][2]string {
	durationSec := p.DurationSec
	if durationSec <= 0 {
		durationSec = 3600
	}
	// Cap session timeout by absolute entitlement expiry (never re-grant past expiry).
	if !p.ExpiresAt.IsZero() {
		remain := RemainingSeconds(p.ExpiresAt, time.Now())
		if remain < 1 {
			remain = 1
		}
		if remain < durationSec {
			durationSec = remain
		}
	}
	rate := NormalizeMikrotikRate(p.RateLimit)
	sharedUsers := p.SharedUsers
	if sharedUsers < 1 {
		sharedUsers = 1
	}

	replies := [][2]string{
		{"Session-Timeout", strconv.Itoa(durationSec)},
		{"Idle-Timeout", "1800"},
		// RB-15: 60 s interim is intentional — acctsync.CloseStale (4-minute
		// ghost sweep) and the FreeRADIUS simul_count_query (90-second live
		// window) both depend on it. The hotspot profile matches (1m).
		{"Acct-Interim-Interval", "60"},
		{"Mikrotik-Rate-Limit", rate},
		{"Port-Limit", strconv.Itoa(sharedUsers)},
	}
	// Class echo (RFC 2866 §5.5) — see AccessPolicy.EntitlementID.
	if p.EntitlementID != "" {
		replies = append(replies, [2]string{"Class", p.EntitlementID})
	}
	// HP-15: name an existing per-tier profile (created by bootstrap v10) so the
	// router-side shared-users limit survives even when RADIUS is unreachable.
	if sharedUsers >= 1 && sharedUsers <= 10 {
		replies = append(replies, [2]string{"Mikrotik-Group", fmt.Sprintf("syntropy-%ddev", sharedUsers)})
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

	if p.DataBytes != nil && *p.DataBytes > 0 {
		n := *p.DataBytes
		replies = appendByteLimit(replies, "Mikrotik-Total-Limit", n)
		replies = appendByteLimit(replies, "Mikrotik-Recv-Limit", n)
		replies = appendByteLimit(replies, "Mikrotik-Xmit-Limit", n)
	}

	return replies
}

func appendByteLimit(dst [][2]string, name string, n int64) [][2]string {
	lo, hi := SplitOctetsGigawords(n)
	dst = append(dst, [2]string{name, strconv.FormatUint(uint64(lo), 10)})
	if hi > 0 {
		dst = append(dst, [2]string{name + "-Gigawords", strconv.FormatUint(uint64(hi), 10)})
	}
	return dst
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
