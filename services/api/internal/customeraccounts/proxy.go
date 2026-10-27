package customeraccounts

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// WithTrustedProxies opts into forwarding headers only for explicitly named
// reverse proxies. Empty is safe by default: rate-limit the socket peer.
func (h *Handler) WithTrustedProxies(csv string) (*Handler, error) {
	for _, value := range strings.Split(csv, ",") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		p, err := netip.ParsePrefix(value)
		if err != nil {
			return nil, fmt.Errorf("invalid customer trusted-proxy CIDR")
		}
		h.trustedProxies = append(h.trustedProxies, p)
	}
	return h, nil
}
func (h *Handler) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	trusted := func(ip netip.Addr) bool {
		for _, p := range h.trustedProxies {
			if p.Contains(ip) {
				return true
			}
		}
		return false
	}
	if !trusted(peer) {
		return peer.String()
	}
	chain := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(chain) - 1; i >= 0; i-- {
		ip, err := netip.ParseAddr(strings.TrimSpace(chain[i]))
		if err != nil {
			return peer.String()
		}
		if !trusted(ip) {
			return ip.String()
		}
	}
	return peer.String()
}
