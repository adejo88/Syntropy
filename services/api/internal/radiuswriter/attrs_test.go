package radiuswriter

import (
	"strconv"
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
	attrs := BuildAccessReplyAttrs(3600, "5/2", &data, 1, exp)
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
	attrs := BuildAccessReplyAttrs(3600, "1M/1M", nil, 1, exp)
	m := map[string]string{}
	for _, a := range attrs {
		m[a[0]] = a[1]
	}
	sec, _ := strconv.Atoi(m["Session-Timeout"])
	if sec > 5 {
		t.Fatalf("expired entitlement must not be floored to 60s, got %d", sec)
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
