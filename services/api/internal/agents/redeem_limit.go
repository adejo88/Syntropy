package agents

import (
	"net/http"
	"strconv"
	"time"

	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
)

// AAA-04: /v1/portal/redeem was unthrottled, and every code we print has less
// than 64 bits of entropy (50 bits for the default 10-character Crockford
// batch, 32 symbols), which makes rate limiting a SHALL under NIST SP 800-63B
// §5.1.2.1 rather than a nice-to-have.
//
// Two layers, because they answer different attacks:
//
//   - Per code: the §5.2.2 authenticator budget. 10 consecutive failures, then
//     30 s doubling to 1 h, hard ceiling 100 attempts. This is the control the
//     standard actually asks for, and it holds even when the attacker changes
//     source address. The cost is that a malicious person can lock a real
//     customer's voucher for up to an hour by failing against it on purpose;
//     NIST accepts that trade, and the first lockouts are 30 seconds.
//   - Per client: 30 failures per 10 minutes, which is what stops a cheap
//     dictionary spray. It keys on httpx.ClientIP, which the ClientIP
//     middleware resolves from X-Forwarded-For only when the hop is in
//     SYNTROPY_TRUSTED_PROXY_CIDRS, so a direct client cannot pick its key.
var (
	redeemCodeBackoff = ratelimit.NewFailureBackoff(10, 100, 30*time.Second, time.Hour, 20000)
	redeemIPFailures  = ratelimit.New(30, 10*time.Minute)
)

const redeemThrottledMsg = "Too many attempts with that code. Wait a minute and try again."

// redeemCodeKey normalises before keying: "ABCDEFGHJK" typed with grouping
// dashes and "abcdefghjk" from a QR deep link are the same authenticator and
// must share a counter.
func redeemCodeKey(raw string) string {
	return "code:" + radiuswriter.NormalizeVoucherCode(raw)
}

func redeemIPKey(r *http.Request) string {
	return "ip:" + httpx.ClientIP(r)
}

// redeemBlocked answers 429 and reports true when either layer is closed.
// Checked before the code is looked up so a throttled attacker costs no
// queries. The returned reason is the audit reason code for the denial.
func redeemBlocked(w http.ResponseWriter, r *http.Request, codeKey string) (blocked bool, reason string) {
	if d := redeemCodeBackoff.RetryAfter(codeKey); d > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(d.Round(time.Second).Seconds())))
		httpx.WriteError(w, http.StatusTooManyRequests, "REDEEM_THROTTLED", redeemThrottledMsg)
		return true, "VOUCHER_THROTTLED_CODE"
	}
	if redeemIPFailures.Locked(redeemIPKey(r)) {
		httpx.WriteError(w, http.StatusTooManyRequests, "REDEEM_THROTTLED", "Too many attempts from here. Wait a few minutes.")
		return true, "VOUCHER_THROTTLED_IP"
	}
	return false, ""
}

// redeemFailed counts an authentication failure. Only wrong/foreign codes are
// reported here; VOUCHER_USED, expired sessions and internal errors are not, so
// a customer retrying a spent ticket or an api outage cannot self-inflict a
// lockout.
func redeemFailed(r *http.Request, codeKey string) {
	redeemCodeBackoff.Record(codeKey)
	redeemIPFailures.Record(redeemIPKey(r))
}

// redeemSucceeded clears the per-code streak. Without this the counter only
// ever grows and a multi-use voucher redeems into a lockout.
func redeemSucceeded(codeKey string) {
	redeemCodeBackoff.Reset(codeKey)
}
