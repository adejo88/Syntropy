package fleet

import (
	"fmt"
	"strings"
)

// BootstrapParams drives MikroTik .rsc generation (HLD Appendix A subset).
type BootstrapParams struct {
	NasIdentifier       string
	PortalSlug          string
	RadiusHost          string
	RadiusSecret        string
	WGPrivateKey        string
	WGPublicKey         string
	WGEndpoint          string
	WGAllowedIP         string
	WGHubPublicKey      string
	HotspotLoginBase    string
	PortalHost          string
	APIPublicBase       string
	PersistentKeepalive int
}

// RenderRSC builds a RouterOS script for lab import.
func RenderRSC(p BootstrapParams) string {
	ka := p.PersistentKeepalive
	if ka == 0 {
		ka = 25
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Syntropy bootstrap — nas-id %s portal %s\n", p.NasIdentifier, p.PortalSlug)
	fmt.Fprintf(&b, "# Keepalive %ds — Order in the network.\n", ka)
	b.WriteString("/interface wireguard\n")
	b.WriteString("add listen-port=13231 mtu=1420 name=wg-syntropy\n")
	fmt.Fprintf(&b, "/interface wireguard peers\n")
	fmt.Fprintf(&b, "add allowed-address=%s endpoint-address=%s endpoint-port=%s interface=wg-syntropy \\\n",
		p.WGAllowedIP, hostOnly(p.WGEndpoint), portOnly(p.WGEndpoint, "51820"))
	fmt.Fprintf(&b, "    public-key=\"%s\" persistent-keepalive=%ds comment=\"syntropy-hub\"\n", p.WGHubPublicKey, ka)
	// Note: private key is applied separately by operator or via set:
	fmt.Fprintf(&b, "/interface wireguard set [find name=wg-syntropy] private-key=\"%s\"\n", p.WGPrivateKey)
	b.WriteString("/radius\n")
	fmt.Fprintf(&b, "add address=%s secret=\"%s\" service=hotspot timeout=3s \\\n", p.RadiusHost, p.RadiusSecret)
	fmt.Fprintf(&b, "    authentication-port=1812 accounting-port=1813 comment=\"syntropy\"\n")
	b.WriteString("/ip hotspot profile\n")
	fmt.Fprintf(&b, "set [find default] use-radius=yes nas-port-type=wireless-802.11 radius-accounting=yes \\\n")
	fmt.Fprintf(&b, "    radius-interim-update=2m\n")
	// NAS-Identifier
	fmt.Fprintf(&b, "/system identity set name=\"%s\"\n", p.NasIdentifier)
	fmt.Fprintf(&b, "# Ensure RADIUS NAS-Identifier = %s (set in hotspot server profile / radius incoming)\n", p.NasIdentifier)
	if p.HotspotLoginBase != "" {
		fmt.Fprintf(&b, "# hotspot login base: %s\n", p.HotspotLoginBase)
	}
	if p.PortalHost != "" {
		fmt.Fprintf(&b, "# walled garden: allow %s and Paystack\n", p.PortalHost)
		fmt.Fprintf(&b, "/ip hotspot walled-garden\n")
		fmt.Fprintf(&b, "add dst-host=%s comment=syntropy-gate\n", p.PortalHost)
		fmt.Fprintf(&b, "add dst-host=*.paystack.com comment=paystack\n")
	}
	return b.String()
}

func hostOnly(endpoint string) string {
	if i := strings.LastIndex(endpoint, ":"); i > 0 {
		return endpoint[:i]
	}
	return endpoint
}

func portOnly(endpoint, def string) string {
	if i := strings.LastIndex(endpoint, ":"); i > 0 && i < len(endpoint)-1 {
		return endpoint[i+1:]
	}
	return def
}
