package httpx

import (
	"net"
	"net/http"
	"strings"
)

// ClientIP is the address to key abuse counters on. middleware.ClientIP has
// already resolved RemoteAddr from X-Forwarded-For, trusting only the hops in
// SYNTROPY_TRUSTED_PROXY_CIDRS, so this never reads a client-settable header.
func ClientIP(r *http.Request) string {
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return strings.Trim(host, "[]")
}
