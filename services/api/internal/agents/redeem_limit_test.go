package agents

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRedeemCodeKeyIgnoresSeparatorsAndCase(t *testing.T) {
	// "ABCDEFGHIJK" typed with grouping dashes and the same code lowercased from
	// a QR deep link are one authenticator; separate counters would multiply the
	// guessing budget.
	if redeemCodeKey("Ab-cd-ef-gh-ij-k") != redeemCodeKey("ABCDEFGHIJK") {
		t.Fatal("normalized codes must share a throttle key")
	}
	if redeemCodeKey("ABCDEFGHIJK") == redeemCodeKey("ZZZZZZZZZZZ") {
		t.Fatal("different codes must not share a key")
	}
}

func TestRedeemLocksAfterConsecutiveFailures(t *testing.T) {
	code := "AAA04LOCKTEST1"
	key := redeemCodeKey(code)
	t.Cleanup(func() { redeemSucceeded(key) })
	r := httptest.NewRequest("POST", "/v1/portal/redeem", nil)
	r.RemoteAddr = "203.0.113.11:4001"

	// The threshold is 10 consecutive failures, so the first nine cost no more
	// than a normal wrong-code answer and the next attempt is refused.
	for i := 0; i < 9; i++ {
		if blocked, _ := redeemBlocked(httptest.NewRecorder(), r, key); blocked {
			t.Fatalf("attempt %d blocked before the threshold", i+1)
		}
		redeemFailed(r, key)
	}
	if blocked, _ := redeemBlocked(httptest.NewRecorder(), r, key); blocked {
		t.Fatal("the attempt that only just reached the threshold must still run")
	}
	redeemFailed(r, key)
	rec := httptest.NewRecorder()
	if blocked, reason := redeemBlocked(rec, r, key); !blocked {
		t.Fatal("attempts after 10 consecutive failures must be throttled")
	} else if reason != "VOUCHER_THROTTLED_CODE" {
		t.Fatalf("throttle reason %q, want VOUCHER_THROTTLED_CODE", reason)
	}
	if rec.Code != 429 {
		t.Fatalf("status %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("429 without Retry-After leaves the portal guessing when to retry")
	}
	// AAA-04's whole point is that a throttled response is not an oracle.
	if strings.Contains(strings.ToLower(rec.Body.String()), strings.ToLower(code)) {
		t.Fatalf("response echoed the submitted code: %s", rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if e, _ := body["error"].(map[string]any); e["code"] != "REDEEM_THROTTLED" {
		t.Fatalf("error envelope: %s", rec.Body.String())
	}
}

func TestRedeemSuccessClearsTheStreak(t *testing.T) {
	key := redeemCodeKey("AAA04RESET1")
	t.Cleanup(func() { redeemSucceeded(key) })
	r := httptest.NewRequest("POST", "/v1/portal/redeem", nil)
	r.RemoteAddr = "203.0.113.12:4002"
	for i := 0; i < 20; i++ {
		redeemFailed(r, key)
	}
	redeemSucceeded(key)
	if blocked, _ := redeemBlocked(httptest.NewRecorder(), r, key); blocked {
		t.Fatal("a redeemed voucher must not stay locked")
	}
}

// The per-code lock survives an attacker changing address, which is the control
// NIST asks for; this one is the spray ceiling that does not.
func TestRedeemIPLimitsAcrossManyCodes(t *testing.T) {
	r := httptest.NewRequest("POST", "/v1/portal/redeem", nil)
	r.RemoteAddr = "203.0.113.13:4003"
	blocked := false
	for i := 0; i < 60; i++ {
		key := redeemCodeKey(fmt.Sprintf("AAA04SPRAY%03d", i))
		if hit, _ := redeemBlocked(httptest.NewRecorder(), r, key); hit {
			blocked = true
			break
		}
		redeemFailed(r, key)
	}
	if !blocked {
		t.Fatal("60 wrong codes from one client never hit the per-client ceiling")
	}
}

func TestRedeemIPCeilingReadsForwardedFor(t *testing.T) {
	// Behind Caddy, RemoteAddr is the proxy, so the key must come from the
	// forwarded header or every customer shares one bucket.
	r := httptest.NewRequest("POST", "/v1/portal/redeem", nil)
	r.RemoteAddr = "10.0.0.9:5555"
	r.Header.Set("X-Forwarded-For", "198.51.100.7, 10.0.0.9")
	if got := redeemIPKey(r); got != "ip:198.51.100.7" {
		t.Fatalf("ip key = %s", got)
	}
}
