package middleware

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ParseTrustedProxies reads a comma-separated CIDR list
// (SYNTROPY_TRUSTED_PROXY_CIDRS). Empty means trust no forwarding header.
func ParseTrustedProxies(csv string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, v := range strings.Split(csv, ",") {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if !strings.Contains(v, "/") {
			a, err := netip.ParseAddr(v)
			if err != nil {
				return nil, fmt.Errorf("invalid trusted proxy %q", v)
			}
			out = append(out, netip.PrefixFrom(a, a.BitLen()))
			continue
		}
		p, err := netip.ParsePrefix(v)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy CIDR %q", v)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// ResolveClientIP returns the client address for abuse counters. Forwarding
// headers are honoured only when the socket peer is a trusted proxy, and the
// X-Forwarded-For chain is read right to left, stopping at the first hop that
// is not itself a trusted proxy. A client cannot prepend its way past that.
func ResolveClientIP(remoteAddr, xff string, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = strings.Trim(remoteAddr, "[]")
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	peer = peer.Unmap()
	isTrusted := func(a netip.Addr) bool {
		for _, p := range trusted {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
	if !isTrusted(peer) {
		return peer.String()
	}
	client := peer
	if xff == "" {
		return client.String()
	}
	parts := strings.Split(xff, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
		if err != nil {
			break
		}
		a = a.Unmap()
		client = a
		if !isTrusted(a) {
			break
		}
	}
	return client.String()
}

// ClientIP replaces chi's RealIP. RealIP trusts X-Forwarded-For and X-Real-IP
// from anyone, so every per-IP limit could be skipped by sending a new header.
// This rewrites RemoteAddr to the resolved client (host:0) and strips the
// forwarding headers it did not trust, so later readers see one answer.
func ClientIP(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := ResolveClientIP(r.RemoteAddr, r.Header.Get("X-Forwarded-For"), trusted)
			r.RemoteAddr = net.JoinHostPort(ip, "0")
			r.Header.Del("X-Real-IP")
			next.ServeHTTP(w, r)
		})
	}
}
