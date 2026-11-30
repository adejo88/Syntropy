package agents

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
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
	// Behind Caddy, RemoteAddr is the proxy, so the ClientIP middleware must
	// resolve the forwarded client or every customer shares one bucket; a
	// client that is not a trusted proxy cannot pick its own key.
	trusted, err := middleware.ParseTrustedProxies("10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	keyFor := func(remote, xff string) string {
		var got string
		h := middleware.ClientIP(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = redeemIPKey(r) }))
		r := httptest.NewRequest("POST", "/v1/portal/redeem", nil)
		r.RemoteAddr = remote
		r.Header.Set("X-Forwarded-For", xff)
		h.ServeHTTP(httptest.NewRecorder(), r)
		return got
	}
	if got := keyFor("10.0.0.9:5555", "198.51.100.7, 10.0.0.9"); got != "ip:198.51.100.7" {
		t.Fatalf("via proxy key = %s", got)
	}
	if got := keyFor("203.0.113.50:5555", "198.51.100.7"); got != "ip:203.0.113.50" {
		t.Fatalf("spoofed key = %s", got)
	}
}
