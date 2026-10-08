package radiuswriter

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNormalizeMikrotikRate(t *testing.T) {
	cases := map[string]string{
		"5M/2M":         "5M/2M",
		"5m/2m":         "5M/2M",
		"5/2":           "5M/2M",
		"512k/512k":     "512k/512k",
		"10":            "10M/10M",
		" 2Mbps/1Mbps ": "2M/1M",
		"":              "1M/1M",
	}
	for in, want := range cases {
		if got := NormalizeMikrotikRate(in); got != want {
			t.Errorf("NormalizeMikrotikRate(%q)=%q want %q", in, got, want)
		}
	}
}

func TestBuildAccessReplyAttrs(t *testing.T) {
	data := int64(2 * 1024 * 1024 * 1024)
	exp := time.Now().UTC().Add(30 * time.Minute)
	attrs := BuildAccessReplyAttrs(AccessPolicy{
		DurationSec: 3600, RateLimit: "5/2", DataBytes: &data,
		SharedUsers: 1, ExpiresAt: exp,
	})
	m := map[string]string{}
	for _, a := range attrs {
		m[a[0]] = a[1]
	}
	if m["Mikrotik-Rate-Limit"] != "5M/2M" {
		t.Fatalf("rate %q", m["Mikrotik-Rate-Limit"])
	}
	// Session-Timeout must be capped by expires_at (~30m), not full 3600.
	sec, _ := strconv.Atoi(m["Session-Timeout"])
	if sec < 1700 || sec > 1900 {
		t.Fatalf("session timeout should be ~1800s, got %d", sec)
	}
	if m["Mikrotik-Total-Limit"] != "2147483648" {
		t.Fatalf("total limit %q", m["Mikrotik-Total-Limit"])
	}
	if m["Mikrotik-Recv-Limit"] != "2147483648" || m["Mikrotik-Xmit-Limit"] != "2147483648" {
		t.Fatalf("recv/xmit %q/%q", m["Mikrotik-Recv-Limit"], m["Mikrotik-Xmit-Limit"])
	}
	if m["WISPr-Bandwidth-Max-Down"] == "" || m["WISPr-Bandwidth-Max-Up"] == "" {
		t.Fatal("expected WISPr bandwidth attrs")
	}
	if m["Acct-Interim-Interval"] != "60" {
		t.Fatal("interim should be 60s for enforcement")
	}
	if m["Mikrotik-Group"] != "syntropy-1dev" {
		t.Fatal("expected Mikrotik-Group syntropy-1dev for shared-users=1 profile")
	}
	if m["Idle-Timeout"] != "1800" {
		t.Fatalf("idle %q", m["Idle-Timeout"])
	}
	if _, ok := m["Simultaneous-Use"]; ok {
		t.Fatal("Simultaneous-Use belongs in radcheck, not radreply")
	}
}

func TestBuildAccessReplyAttrsExpiredDoesNotGrantMinute(t *testing.T) {
	exp := time.Now().UTC().Add(-time.Minute)
	attrs := BuildAccessReplyAttrs(AccessPolicy{
		DurationSec: 3600, RateLimit: "1M/1M", SharedUsers: 1, ExpiresAt: exp,
	})
	m := map[string]string{}
	for _, a := range attrs {
		m[a[0]] = a[1]
	}
	sec, _ := strconv.Atoi(m["Session-Timeout"])
	if sec > 5 {
		t.Fatalf("expired entitlement must not be floored to 60s, got %d", sec)
	}
}

func TestBuildAccessReplyAttrsGigawordsAndRecvXmit(t *testing.T) {
	data := int64(5 << 30) // 5 GiB
	attrs := BuildAccessReplyAttrs(AccessPolicy{
		DurationSec: 1800,
		RateLimit:   "5/10",
		DataBytes:   &data,
		SharedUsers: 1,
		ExpiresAt:   time.Now().UTC().Add(30 * time.Minute),
	})
	m := map[string]string{}
	for _, a := range attrs {
		m[a[0]] = a[1]
	}
	if m["Mikrotik-Rate-Limit"] != "5M/10M" {
		t.Fatalf("rate %q", m["Mikrotik-Rate-Limit"])
	}
	if m["Session-Timeout"] == "" {
		t.Fatal("Session-Timeout required for hotspot forwarding")
	}
	if m["Mikrotik-Total-Limit"] != "1073741824" { // 5GiB low 32 = 1GiB
		t.Fatalf("total lo %q", m["Mikrotik-Total-Limit"])
	}
	if m["Mikrotik-Total-Limit-Gigawords"] != "1" {
		t.Fatalf("total hi %q", m["Mikrotik-Total-Limit-Gigawords"])
	}
	if m["Mikrotik-Recv-Limit"] != m["Mikrotik-Total-Limit"] || m["Mikrotik-Xmit-Limit"] != m["Mikrotik-Total-Limit"] {
		t.Fatal("recv/xmit must equal combined cap, not a 50/50 split")
	}
	if m["Mikrotik-Recv-Limit-Gigawords"] != "1" || m["Mikrotik-Xmit-Limit-Gigawords"] != "1" {
		t.Fatal("recv/xmit gigawords")
	}
	for _, a := range attrs {
		if strings.HasPrefix(a[0], "Aruba-") {
			t.Fatalf("aruba attr leaked: %s", a[0])
		}
	}
}

func TestBuildAccessReplyAttrsOmitsZeroGigawords(t *testing.T) {
	data := int64(1024)
	attrs := BuildAccessReplyAttrs(AccessPolicy{
		DurationSec: 60, RateLimit: "1M/1M", DataBytes: &data,
		ExpiresAt: time.Now().UTC().Add(time.Minute),
	})
	for _, a := range attrs {
		if strings.Contains(a[0], "Gigawords") {
			t.Fatalf("unexpected %s=%s", a[0], a[1])
		}
	}
}

// RFC 2866 §5.5: Class is echoed by the NAS in every Start/Interim/Stop, so
// the entitlement id rides on each accounting packet. Emitted only when set —
// existing provisions without it must not regress.
func TestBuildAccessReplyAttrsClass(t *testing.T) {
	attrs := BuildAccessReplyAttrs(AccessPolicy{
		EntitlementID: "30081fb0-d5ee-46b6-8a0e-757ba9222883",
		DurationSec:   3600, RateLimit: "5M/5M", SharedUsers: 1,
	})
	m := map[string]string{}
	for _, a := range attrs {
		m[a[0]] = a[1]
	}
	if m["Class"] != "30081fb0-d5ee-46b6-8a0e-757ba9222883" {
		t.Fatalf("Class should carry the entitlement id verbatim, got %q", m["Class"])
	}

	noClass := BuildAccessReplyAttrs(AccessPolicy{
		DurationSec: 3600, RateLimit: "5M/5M", SharedUsers: 1,
	})
	for _, a := range noClass {
		if a[0] == "Class" {
			t.Fatal("Class must be omitted when EntitlementID is empty")
		}
	}
}

func TestBuildExpirationCheck(t *testing.T) {
	_, _, _, ok := BuildExpirationCheck(time.Time{})
	if ok {
		t.Fatal("zero time")
	}
	_, _, _, ok = BuildExpirationCheck(time.Now().UTC().Add(-time.Second))
	if ok {
		t.Fatal("already expired")
	}
	attr, op, val, ok := BuildExpirationCheck(time.Now().UTC().Add(time.Hour))
	if !ok || attr != "Expiration" || op != ":=" || val == "" {
		t.Fatalf("got %s %s %s %v", attr, op, val, ok)
	}
}
