package httpx

import (
	"net"
	"net/http"
	"strings"
)

// ClientIP is the address to key abuse counters on. It prefers the reverse
// proxy's X-Forwarded-For / X-Real-IP because the api listener sits behind
// Caddy, where RemoteAddr would otherwise be Caddy's own address for every
// user. Both headers are client-settable when Caddy is bypassed, so this is
// best-effort identification, not authentication.
func ClientIP(r *http.Request) string {
	if xf := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xf != "" {
		if first := strings.TrimSpace(strings.Split(xf, ",")[0]); first != "" {
			return first
		}
	}
	if xr := strings.TrimSpace(r.Header.Get("X-Real-IP")); xr != "" {
		return xr
	}
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return strings.Trim(host, "[]")
}
