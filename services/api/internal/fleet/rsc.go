package fleet

import (
	"fmt"
	"net"
	"strings"
	"time"
)

// BootstrapMode selects RSC profile.
type BootstrapMode string

const (
	BootstrapModeFull    BootstrapMode = "full"
	BootstrapModeVPNOnly BootstrapMode = "vpn_only"
	DefaultGuestSSID                   = "Syntropy WIFI"
	// DefaultHotspotDNSName is the hotspot profile dns-name written when the
	// operator leaves it empty; a static A record maps it to the gateway IP.
	DefaultHotspotDNSName = "login.hotspot"
	// wanDHCPWaitSeconds is how long a clean board waits for ether1 (or WAN) to bind.
	wanDHCPWaitSeconds = 40
	// dnsWaitSeconds is how long we retry :resolve before fetch/WG hostname steps.
	dnsWaitSeconds = 15
)

// BootstrapParams drives MikroTik .rsc generation (HLD Appendix A + zero-touch redesign).
type BootstrapParams struct {
	NasIdentifier    string
	PortalSlug       string
	RouterID         string
	Mode             BootstrapMode
	RadiusHost       string
	RadiusSecret     string
	RadiusAuthPort   int    // default 1812
	RadiusAcctPort   int    // default 1813
	RadiusSrcAddress string // WG client IP without mask; used only when RadiusOverWG
	// RadiusOverWG binds RADIUS client src-address to the tunnel IP.
	// Default false (KD-HLD-14 hybrid AAA: public Auth/Acct, CoA over WG).
	// Set true only when FreeRADIUS is reachable strictly via the WG mgmt plane.
	RadiusOverWG        bool
	WGPrivateKey        string
	WGPublicKey         string
	WGEndpoint          string
	WGAllowedIP         string // local tunnel address, e.g. 10.66.0.5/32
	WGPeerAllowed       string // traffic routed via tunnel, e.g. 10.66.0.0/16 (NOT the local /32)
	WGHubPublicKey      string
	HotspotLoginBase    string
	PortalHost          string
	APIHost             string
	PersistentKeepalive int
	BridgeName          string
	// Zero-touch network defaults (overridable)
	WANInterface      string // default ether1
	HSGatewayCIDR     string // default 10.10.0.1/24 on hotspot bridge
	HSPoolRanges      string // default 10.10.0.10-10.10.0.250
	LocalMgmtCIDR     string // fallback for Winbox/SSH if WG is down (default 192.168.88.0/24)
	ExtraWalledGarden []string
	// IncludeSecrets: emit WireGuard private key (once). RADIUS secret is always
	// emitted when RadiusSecret is non-empty (org-scoped, safe to re-export).
	IncludeSecrets bool
	// Security / ops
	DisableUnusedServices bool
	NTPPrimary            string
	DNSPrimary            string
	DNSSecondary          string
	// Optional Phase-A complete-site-kit (attach known LAN ports at bootstrap)
	HotspotDNSName string   // MikroTik hotspot profile dns-name
	BridgePorts    []string // customer-facing ports (never WAN)
	// WiFi open SSID when wlan is among bridge ports or WifiEnabled
	WifiEnabled bool
	WifiSSID    string
	WifiIface   string // default wlan1
	// Edge telemetry URL (full URL router POSTs every 30s) e.g. http://host/v1/edge/telemetry/{token}
	TelemetryURL string
	// Guest open SSID for captive customers (default DefaultGuestSSID)
	GuestSSID string
	// ROS API user for hub metrics pull (created on router during bootstrap)
	ROSAPIUser string
	ROSAPIPass string
}

// CanonicalWalledGarden is the production pre-auth allowlist (Gate + API + PSPs).
// Hosts must be bare hostnames/FQDNs — never host:port (RouterOS dst-host rejects ports).
//
// OS captive-probe hosts (captive.apple.com, connectivitycheck.*,
// www.msftconnecttest.com, …) are intentionally omitted. Allowing them lets
// the phone think it already has internet, so the CNA never opens — that is
// why old and new devices "don't see the portal". HTTP intercept of those
// probes is the discovery mechanism.
func CanonicalWalledGarden(portalHost, apiHost string) []struct{ Host, Comment string } {
	hosts := []struct{ Host, Comment string }{
		{hostOnlyNoPort(portalHost), "syntropy-gate"},
		{hostOnlyNoPort(apiHost), "syntropy-api"},
		{"paystack.com", "paystack"},
		{"*.paystack.com", "paystack"},
		{"*.paystack.co", "paystack"},
		{"checkout.paystack.com", "paystack"},
		{"api.paystack.co", "paystack"},
		{"js.paystack.co", "paystack"},
		{"*.monnify.com", "monnify"},
		{"sandbox.monnify.com", "monnify"},
		{"api.monnify.com", "monnify"},
		{"*.opaycheckout.com", "opay"},
		{"cashier.opaycheckout.com", "opay"},
		{"*.interswitchng.com", "interswitch"},
		{"*.flutterwave.com", "flutterwave"},
		{"*.remita.net", "remita"},
	}
	out := make([]struct{ Host, Comment string }, 0, len(hosts))
	seen := map[string]bool{}
	for _, h := range hosts {
		h.Host = strings.TrimSpace(h.Host)
		if h.Host == "" || h.Host == "localhost" || seen[h.Host] {
			continue
		}
		seen[h.Host] = true
		out = append(out, h)
	}
	return out
}

// ScriptSections describes human-readable modules for the UI.
func ScriptSections(mode BootstrapMode) []string {
	base := []string{
		"WAN DHCP client + static DNS + wait-for-lease (clean-router ready)",
		"WireGuard reverse tunnel (mgmt plane)",
		"Tunnel IP + hub peer (allowed-address=mgmt subnet)",
		"Firewall: syntropy rules then move to top (ordering-safe)",
		"NTP (idempotent)",
	}
	if mode == BootstrapModeVPNOnly {
		return append(base, "System identity (NAS-Identifier)")
	}
	return append(base,
		"RADIUS client (public auth/acct; optional WG src-address)",
		"RADIUS incoming CoA (3799 on WG)",
		"Hotspot profile syntropy-profile (use-radius)",
		"Hotspot bridge + gateway IP + DHCP pool/server",
		"DHCP Option 114 captive-portal API URL (RFC 8910)",
		"Optional LAN bridge ports (complete site kit)",
		"Optional open WiFi SSID for captive portal",
		"Hotspot server activation on bridge",
		"Walled garden (Gate portal FQDN, API, payments, CNA)",
		"Harden services (WG + local OOB fallback)",
		"System identity = NAS-Identifier",
	)
}

// RenderRSC builds an idempotent RouterOS script for zero-touch import.
func RenderRSC(p BootstrapParams) string {
	ka := p.PersistentKeepalive
	if ka == 0 {
		ka = 25
	}
	mode := p.Mode
	if mode == "" {
		mode = BootstrapModeFull
	}
	bridge := p.BridgeName
	if bridge == "" {
		bridge = "bridge-syntropy-hs"
	}
	wan := p.WANInterface
	if wan == "" {
		wan = "ether1"
	}
	hsGW := p.HSGatewayCIDR
	if hsGW == "" {
		hsGW = "10.10.0.1/24"
	}
	hsPool := p.HSPoolRanges
	if hsPool == "" {
		hsPool = "10.10.0.10-10.10.0.250"
	}
	localMgmt := p.LocalMgmtCIDR
	if localMgmt == "" {
		localMgmt = "192.168.88.0/24"
	}
	// Local tunnel address (this router)
	wgLocal := p.WGAllowedIP
	if wgLocal == "" {
		wgLocal = "10.66.0.2/32"
	}
	// Peer allowed-address must be the mgmt/hub subnet, NOT the local /32
	peerAllowed := p.WGPeerAllowed
	if peerAllowed == "" {
		peerAllowed = deriveMgmtSubnet(wgLocal)
	}
	wgPort := portOnly(p.WGEndpoint, "51820")
	wgHost := hostOnly(p.WGEndpoint)
	ntp := p.NTPPrimary
	if ntp == "" {
		ntp = "ng.pool.ntp.org"
	}
	dns1 := p.DNSPrimary
	if dns1 == "" {
		dns1 = "1.1.1.1"
	}
	dns2 := p.DNSSecondary
	if dns2 == "" {
		dns2 = "8.8.8.8"
	}
	if !p.DisableUnusedServices {
		p.DisableUnusedServices = true
	}
	hsNet, hsGWIP := splitCIDR(hsGW)
	_ = hsGWIP
	apiFQDN := hostOnlyNoPort(p.APIHost)
	portalFQDN := hostOnlyNoPort(p.PortalHost)
	dnsName := strings.TrimSpace(p.HotspotDNSName)
	if dnsName == "" {
		dnsName = DefaultHotspotDNSName
	}

	safePorts := filterBridgePorts(p.BridgePorts, wan)
	if len(safePorts) == 0 {
		for _, ifc := range []string{
			"ether2", "ether3", "ether4", "ether5", "ether6", "ether7", "ether8", "ether9", "ether10",
			"sfp1", "wlan1", "wlan2", "wifi1", "wifi2",
		} {
			if ifc != wan {
				safePorts = append(safePorts, ifc)
			}
		}
	}
	mgmtPass := "Syntropy-" + sanitizeMgmtPass(p.NasIdentifier)
	if len(mgmtPass) < 12 {
		mgmtPass = "Syntropy-Mgmt1!"
	}
	passEsc := escapeRSC(mgmtPass)

	authPort := p.RadiusAuthPort
	if authPort == 0 {
		authPort = 1812
	}
	acctPort := p.RadiusAcctPort
	if acctPort == 0 {
		acctPort = 1813
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# =============================================================================\n")
	fmt.Fprintf(&b, "# Syntropy bootstrap v9.0 — RouterOS 7+ (%s Profile)\n", mode)
	if mode == BootstrapModeVPNOnly {
		b.WriteString("# VPN-Only Mode: WireGuard reverse management tunnel only\n")
	} else {
		b.WriteString("# Full Captive Hotspot Mode: WireGuard + RADIUS AAA + MikroTik Hotspot + Walled Garden\n")
	}
	fmt.Fprintf(&b, "# mode=%s  identity=%s  api=%s\n", mode, p.NasIdentifier, apiFQDN)
	fmt.Fprintf(&b, "# router=%s  generated-at=%s\n", p.RouterID, time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "# =============================================================================\n")
	b.WriteString("# SECURITY: This file contains secrets when first issued. Store offline.\n")
	b.WriteString("# Re-bootstrap with rotate=true regenerates WireGuard keys.\n")
	b.WriteString("# ZERO-TOUCH: WAN DHCP, DNS-before-WG, tunnel, Hotspot/RADIUS, Walled Garden.\n")
	b.WriteString("# AFTER IMPORT:\n")
	fmt.Fprintf(&b, "#   1) Attach customer LAN/WLAN to bridge %s (if not already)\n", bridge)
	b.WriteString("#   2) Confirm WireGuard last-handshake in Syntropy Admin → Sites\n")
	b.WriteString("# PORTS USED:\n")
	fmt.Fprintf(&b, "#   OUT UDP %s → %s (WireGuard hub)\n", wgPort, wgHost)
	fmt.Fprintf(&b, "#   OUT UDP %d/%d → %s (FreeRADIUS)\n", authPort, acctPort, p.RadiusHost)
	b.WriteString("#   IN  UDP 3799 (RADIUS CoA/DM) on WG only\n")
	b.WriteString("#   IN  UDP 53 / 67 on Hotspot bridge (DNS + DHCP)\n")
	b.WriteString("#   MGMT TCP 22/8291/8728 allowed from WG + local OOB only\n")
	b.WriteString("# Progress: :put to this terminal and :log info tagged SYNTROPY (filter: /log print where message~\"SYNTROPY\")\n\n")

	writeProgress(&b, "Starting Syntropy bootstrap — configuring router...")

	// --- 0. WAN + DNS first (clean board has no lease/resolvers; WG endpoint may be a hostname) ---
	b.WriteString("# --- 0. WAN connectivity + DNS (clean router; before WireGuard) ---\n")
	fmt.Fprintf(&b, "# Assumes %s is the uplink. Adjust WANInterface if your board differs.\n", wan)
	writeProgress(&b, "[1/10] Configuring WAN interface ("+wan+") and DNS servers ("+dns1+", "+dns2+")")
	b.WriteString(":do { /interface list add name=WAN comment=syntropy-wan } on-error={}\n")
	fmt.Fprintf(&b, ":do { /interface list member add list=WAN interface=%s comment=syntropy-wan } on-error={}\n", wan)
	b.WriteString(":do { /interface list add name=LAN comment=syntropy-lan } on-error={}\n")
	b.WriteString(":do { /interface list add name=SYNTROPY-MGMT comment=syntropy-mgmt } on-error={}\n")
	resolveHost := wgHost
	if net.ParseIP(wgHost) != nil {
		resolveHost = "one.one.one.one"
	}
	writeCleanRouterWANAndDNS(&b, wan, dns1, dns2, resolveHost)

	// --- 1. WireGuard (absolute paths; no menu context switch) ---
	hubPub := strings.TrimSpace(p.WGHubPublicKey)
	if hubPub == "" || hubPub == "LAB_HUB_PUBLIC_KEY" || hubPub == "HUB_PUBLIC_KEY_CONFIGURE_ME" {
		hubPub = "INVALID_SET_SYNTROPY_WG_HUB_PUBLIC_KEY"
	}
	writeProgress(&b, "[2/10] Configuring WireGuard management tunnel (wg-syntropy)")
	b.WriteString("# --- 1. WireGuard management tunnel ---\n")
	b.WriteString(":do { /interface wireguard remove [find name=wg-syntropy] } on-error={}\n")
	b.WriteString("/interface wireguard add listen-port=13231 mtu=1420 name=wg-syntropy comment=syntropy-mgmt\n")
	if p.IncludeSecrets && p.WGPrivateKey != "" {
		fmt.Fprintf(&b, "/interface wireguard set [find name=wg-syntropy] private-key=\"%s\"\n", p.WGPrivateKey)
	} else {
		b.WriteString("# CRITICAL: private-key omitted. Re-generate with Rotate keys (or until first Online).\n")
		b.WriteString("# This script will NOT establish WireGuard without a private-key line.\n")
	}
	b.WriteString(":do { /ip address remove [find interface=wg-syntropy comment=syntropy-mgmt] } on-error={}\n")
	fmt.Fprintf(&b, "/ip address add address=%s interface=wg-syntropy comment=syntropy-mgmt\n", wgLocal)
	b.WriteString(":do { /interface wireguard peers remove [find interface=wg-syntropy comment=syntropy-hub] } on-error={}\n")
	fmt.Fprintf(&b, "/interface wireguard peers add allowed-address=%s endpoint-address=%s endpoint-port=%s interface=wg-syntropy \\\n",
		peerAllowed, wgHost, wgPort)
	fmt.Fprintf(&b, "    public-key=\"%s\" persistent-keepalive=%ds comment=syntropy-hub\n", hubPub, ka)
	b.WriteString(":do { /ip route remove [find comment=syntropy-mgmt-route] } on-error={}\n")
	fmt.Fprintf(&b, ":do { /ip route add dst-address=%s gateway=wg-syntropy distance=1 comment=syntropy-mgmt-route } on-error={}\n\n", peerAllowed)

	if mode == BootstrapModeVPNOnly {
		fmt.Fprintf(&b, "/system identity set name=\"%s\"\n", p.NasIdentifier)
		writeProgress(&b, "VPN-only profile complete — confirm WireGuard last-handshake in Admin")
		b.WriteString("# VPN-only profile complete.\n")
		return b.String()
	}

	// --- 2. Customer Hotspot bridge + Gateway IP + DHCP ---
	writeProgress(&b, "[3/10] Setting up Hotspot bridge ("+bridge+"), gateway IP ("+hsGW+"), and DHCP pool")
	b.WriteString("# --- 2. Hotspot bridge, gateway IP, DHCP (AP uplink ports) ---\n")
	b.WriteString("# Clean factory DHCP/hotspot that would steal the customer LAN\n")
	b.WriteString(":do { /ip hotspot remove [find] } on-error={}\n")
	b.WriteString(":do { /ip hotspot remove [find name=hs-syntropy] } on-error={}\n")
	b.WriteString(":do { /ip dhcp-server remove [find name=hs-dhcp] } on-error={}\n")
	b.WriteString(":do { /ip dhcp-server remove [find interface=bridge] } on-error={}\n")
	b.WriteString(":do { /ip dhcp-server network remove [find comment=syntropy-lan] } on-error={}\n")
	b.WriteString(":do { /ip dhcp-server network remove [find comment=syntropy-hs] } on-error={}\n")
	b.WriteString(":do { /ip pool remove [find name=hs-pool] } on-error={}\n")
	b.WriteString(":do { /ip address remove [find comment=syntropy-hs-gateway] } on-error={}\n")
	fmt.Fprintf(&b, ":do { /interface bridge remove [find name=%s] } on-error={}\n", bridge)
	fmt.Fprintf(&b, "/interface bridge add name=%s comment=syntropy-hotspot\n", bridge)
	fmt.Fprintf(&b, ":do { /interface list member add list=LAN interface=%s comment=syntropy-lan } on-error={}\n", bridge)
	b.WriteString(":do { /ip address remove [find comment=syntropy-hs-gateway] } on-error={}\n")
	fmt.Fprintf(&b, "/ip address add address=%s interface=%s comment=syntropy-hs-gateway\n", hsGW, bridge)
	fmt.Fprintf(&b, "/ip pool add name=hs-pool ranges=%s\n", hsPool)
	fmt.Fprintf(&b, "/ip dhcp-server add name=hs-dhcp interface=%s address-pool=hs-pool disabled=no lease-time=1h \\\n", bridge)
	b.WriteString("    authoritative=yes comment=syntropy-hs\n")
	fmt.Fprintf(&b, "/ip dhcp-server network add address=%s gateway=%s dns-server=%s comment=syntropy-hs\n\n",
		hsNet, hsGWIP, hsGWIP)

	// RFC 8910 Option 114
	writeCapportOption(&b, portalFQDN, p.PortalSlug)

	// Static DNS record for Hotspot login DNS name
	if dnsName != "" {
		b.WriteString("# Static DNS record for Hotspot login DNS name\n")
		fmt.Fprintf(&b, ":do { /ip dns static remove [find name=%s] } on-error={}\n", escapeRSC(dnsName))
		fmt.Fprintf(&b, "/ip dns static add name=%s address=%s comment=syntropy-hotspot-dns\n\n", escapeRSC(dnsName), hsGWIP)
	}

	// AP / customer LAN ports on bridge (never WAN)
	writeProgress(&b, "[4/10] Attaching customer LAN & AP uplink ports to Hotspot bridge")
	b.WriteString("# --- 2b. Bridge ports: customer LAN + AP uplinks (Grandstream etc.) ---\n")
	b.WriteString(":do { /interface bridge port remove [find comment=syntropy-lan-port] } on-error={}\n")
	b.WriteString(":do { /interface bridge port remove [find comment=syntropy-hs-port] } on-error={}\n")
	for _, ifc := range safePorts {
		fmt.Fprintf(&b, ":do { /interface bridge port add bridge=%s interface=%s comment=syntropy-hs-port hw=yes } on-error={\n", bridge, ifc)
		fmt.Fprintf(&b, "  :do { /interface bridge port add bridge=%s interface=%s comment=syntropy-hs-port } on-error={}\n", bridge, ifc)
		b.WriteString("}\n")
	}
	b.WriteString("\n")

	// Management OOB (192.168.88.0/24)
	writeProgress(&b, "Configuring management OOB (192.168.88.0/24)")
	b.WriteString("# --- 2c. Management OOB (192.168.88.0/24) — not for customers ---\n")
	b.WriteString(":do { /interface bridge add name=bridge-syntropy-mgmt comment=syntropy-mgmt } on-error={}\n")
	b.WriteString(":do { /ip address remove [find comment=syntropy-mgmt-oob] } on-error={}\n")
	b.WriteString("/ip address add address=192.168.88.1/24 interface=bridge-syntropy-mgmt comment=syntropy-mgmt-oob\n")
	b.WriteString(":do { /ip address add address=192.168.88.1/24 interface=bridge comment=syntropy-mgmt-oob-factory } on-error={}\n")
	b.WriteString(":do { /ip pool remove [find name=mgmt-pool] } on-error={}\n")
	b.WriteString("/ip pool add name=mgmt-pool ranges=192.168.88.10-192.168.88.50\n")
	b.WriteString(":do { /ip dhcp-server remove [find name=mgmt-dhcp] } on-error={}\n")
	b.WriteString(":do { /ip dhcp-server network remove [find comment=syntropy-mgmt] } on-error={}\n")
	b.WriteString("/ip dhcp-server add name=mgmt-dhcp interface=bridge-syntropy-mgmt address-pool=mgmt-pool disabled=no lease-time=1h comment=syntropy-mgmt\n")
	b.WriteString("/ip dhcp-server network add address=192.168.88.0/24 gateway=192.168.88.1 dns-server=192.168.88.1,1.1.1.1 comment=syntropy-mgmt\n")
	fmt.Fprintf(&b, "# Optional: enable WPA2 mgmt SSID Syntropy-Mgmt / %s on a free radio if needed\n", passEsc)
	b.WriteString(":do { /interface list member add list=SYNTROPY-MGMT interface=bridge-syntropy-mgmt comment=syntropy-mgmt } on-error={}\n")
	fmt.Fprintf(&b, ":do { /interface list member add list=SYNTROPY-MGMT interface=%s comment=syntropy-mgmt } on-error={}\n\n", bridge)

	// --- 3. FreeRADIUS client & incoming CoA ---
	writeProgress(&b, "[5/10] Configuring FreeRADIUS AAA client & incoming CoA on UDP 3799")
	b.WriteString("# --- 3. FreeRADIUS client & incoming CoA ---\n")
	b.WriteString(":do { /radius remove [find comment~\"syntropy\"] } on-error={}\n")
	radSrc := ""
	if p.RadiusOverWG && strings.TrimSpace(p.RadiusSrcAddress) != "" {
		radSrc = fmt.Sprintf(" src-address=%s", strings.TrimSpace(p.RadiusSrcAddress))
	}
	fmt.Fprintf(&b, "/radius add service=hotspot,ppp address=%s secret=\"%s\" authentication-port=%d accounting-port=%d timeout=3s%s comment=syntropy-radius\n",
		p.RadiusHost, escapeRSC(p.RadiusSecret), authPort, acctPort, radSrc)
	b.WriteString("/radius incoming set accept=yes port=3799\n\n")

	// --- 4. Hotspot profile + server ---
	writeProgress(&b, "[6/10] Configuring MikroTik Hotspot server with RADIUS authentication")
	b.WriteString("# --- 4. Hotspot profile + server ---\n")
	b.WriteString(":do { /ip hotspot profile remove [find name=syntropy-profile] } on-error={}\n")
	fmt.Fprintf(&b, "/ip hotspot profile add name=syntropy-profile use-radius=yes nas-port-type=wireless-802.11 \\\n")
	fmt.Fprintf(&b, "    radius-accounting=yes radius-interim-update=2m \\\n")
	fmt.Fprintf(&b, "    login-by=http-pap,cookie,mac-cookie \\\n")
	fmt.Fprintf(&b, "    http-cookie-lifetime=1d html-directory=hotspot \\\n")
	fmt.Fprintf(&b, "    hotspot-address=%s dns-name=%s\n", hsGWIP, escapeRSC(dnsName))
	b.WriteString(":do { /ip hotspot remove [find name=hs-syntropy] } on-error={}\n")
	fmt.Fprintf(&b, "/ip hotspot add name=hs-syntropy interface=%s profile=syntropy-profile address-pool=hs-pool disabled=no idle-timeout=5m\n", bridge)
	WriteSingleDeviceEnforcement(&b, bridge)

	// --- 5. Fetch Captive Portal HTML Templates ---
	writeHotspotHTMLFetch(&b, portalFQDN, p.PortalSlug)

	// --- 6. Walled Garden allowlist ---
	writeProgress(&b, "[7/10] Configuring Walled Garden allowlist for Gate portal & payment providers")
	b.WriteString("# --- 6. Walled Garden allowlist (Gate, API, Payment Providers) ---\n")
	b.WriteString(":do { /ip hotspot walled-garden remove [find comment~\"syntropy\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden remove [find comment~\"paystack\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden remove [find comment~\"monnify\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden remove [find comment~\"opay\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden ip remove [find comment~\"syntropy\"] } on-error={}\n")
	for _, entry := range CanonicalWalledGarden(p.PortalHost, p.APIHost) {
		writeWalledGardenEntry(&b, entry.Host, entry.Comment)
	}
	for _, extra := range p.ExtraWalledGarden {
		writeWalledGardenEntry(&b, extra, "extra-allow")
	}
	b.WriteString("\n")

	// --- 7. Firewall filter rules & NAT ---
	writeProgress(&b, "[8/10] Applying firewall filter rules and NAT masquerade")
	b.WriteString("# --- 7. Firewall: baseline hardening (forward order after wipe; no place-before) ---\n")
	b.WriteString(":do { /ip firewall filter remove [find comment=\"defconf\"] } on-error={}\n")
	b.WriteString(":do { /ip firewall nat remove [find comment=\"defconf\"] } on-error={}\n")
	b.WriteString(":do { /ip firewall filter remove [find where !dynamic and comment~\"syntropy-\"] } on-error={}\n")
	b.WriteString(":do { /ip firewall nat remove [find where !dynamic and comment~\"syntropy-\"] } on-error={}\n")
	b.WriteString("/ip firewall filter add chain=input action=drop connection-state=invalid comment=syntropy-drop-invalid\n")
	b.WriteString("/ip firewall filter add chain=forward action=drop connection-state=invalid comment=syntropy-fwd-drop-invalid\n")
	b.WriteString("/ip firewall filter add chain=input action=accept connection-state=established,related,untracked comment=syntropy-input-est\n")
	b.WriteString("/ip firewall filter add chain=forward action=accept connection-state=established,related,untracked comment=syntropy-fwd-est\n")
	b.WriteString("/ip firewall filter add chain=input action=accept protocol=udp dst-port=13231 comment=syntropy-wg-listen\n")
	b.WriteString("/ip firewall filter add chain=input action=accept protocol=udp dst-port=3799 in-interface=wg-syntropy comment=syntropy-coa-in\n")
	b.WriteString("/ip firewall filter add chain=input action=accept protocol=icmp in-interface=wg-syntropy comment=syntropy-icmp-wg\n")
	b.WriteString("/ip firewall filter add chain=input action=accept protocol=tcp dst-port=22,8291,8728,8729 in-interface=wg-syntropy comment=syntropy-mgmt-wg\n")
	fmt.Fprintf(&b, "/ip firewall filter add chain=input action=accept protocol=tcp dst-port=22,8291,8728,8729 src-address=%s comment=syntropy-mgmt-local\n", localMgmt)
	fmt.Fprintf(&b, "/ip firewall filter add chain=input action=accept protocol=udp dst-port=53 in-interface=%s comment=syntropy-lan-dns-udp\n", bridge)
	fmt.Fprintf(&b, "/ip firewall filter add chain=input action=accept protocol=tcp dst-port=53 in-interface=%s comment=syntropy-lan-dns-tcp\n", bridge)
	fmt.Fprintf(&b, "/ip firewall filter add chain=input action=accept protocol=udp dst-port=67 in-interface=%s comment=syntropy-lan-dhcp\n", bridge)
	fmt.Fprintf(&b, "/ip firewall filter add chain=input action=accept protocol=icmp in-interface=%s comment=syntropy-lan-icmp\n", bridge)
	b.WriteString("/ip firewall filter add chain=input action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-new\n")
	fmt.Fprintf(&b, "/ip firewall filter add chain=forward action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-fwd-new\n")
	fmt.Fprintf(&b, "/ip firewall filter add chain=output action=accept protocol=udp dst-port=%s comment=syntropy-wg-out\n", wgPort)
	fmt.Fprintf(&b, "/ip firewall filter add chain=output action=accept protocol=udp dst-port=%d,%d comment=syntropy-radius-out\n", authPort, acctPort)
	b.WriteString("/ip firewall filter add chain=output action=accept protocol=udp dst-port=53,123 comment=syntropy-dns-ntp-out\n")
	b.WriteString("/ip firewall filter add chain=output action=accept protocol=tcp dst-port=53,80,443 comment=syntropy-https-out\n")
	fmt.Fprintf(&b, "/ip firewall nat add chain=srcnat action=masquerade out-interface=%s comment=syntropy-nat\n", wan)
	fmt.Fprintf(&b, "/ip firewall nat add chain=srcnat action=masquerade out-interface=wg-syntropy comment=syntropy-nat-wg\n\n")

	// --- 8. Service Hardening ---
	if p.DisableUnusedServices {
		writeProgress(&b, "[9/10] Hardening router management services (SSH/Winbox/API)")
		b.WriteString("# --- 8. Services: disable unused; keep Ethernet management alive ---\n")
		b.WriteString("/ip service set telnet disabled=yes\n")
		b.WriteString("/ip service set ftp disabled=yes\n")
		b.WriteString("/ip service set www disabled=yes\n")
		b.WriteString("/ip service set www-ssl disabled=yes\n")
		b.WriteString("/ip service set api disabled=no\n")
		b.WriteString("/ip service set api-ssl disabled=yes\n")
		b.WriteString("/ip service set winbox disabled=no\n")
		b.WriteString("/ip service set ssh disabled=no\n")
		b.WriteString(":do { /interface list member add list=SYNTROPY-MGMT interface=bridge comment=syntropy-mgmt } on-error={}\n")
		for _, eth := range []string{"ether2", "ether3", "ether4", "ether5", "ether6", "ether7", "ether8", "ether9", "ether10", "sfp1"} {
			if eth == wan {
				continue
			}
			fmt.Fprintf(&b, ":do { /interface list member add list=SYNTROPY-MGMT interface=%s comment=syntropy-mgmt } on-error={}\n", eth)
		}
		b.WriteString("\n")
	}

	// --- 9. NTP Client ---
	writeProgress(&b, "Configuring NTP time client ("+ntp+")")
	b.WriteString("# --- 9. NTP Client ---\n")
	b.WriteString("/system ntp client set enabled=yes\n")
	b.WriteString(":do { /system ntp client servers remove [find] } on-error={}\n")
	fmt.Fprintf(&b, ":do { /system ntp client servers add address=%s } on-error={}\n\n", ntp)

	// --- 10. Optional on-router Wi-Fi radio ---
	wifiIface := strings.TrimSpace(p.WifiIface)
	if wifiIface == "" {
		wifiIface = "wlan1"
	}
	guestSSID := strings.TrimSpace(p.GuestSSID)
	if guestSSID == "" {
		guestSSID = strings.TrimSpace(p.WifiSSID)
	}
	if guestSSID == "" {
		guestSSID = DefaultGuestSSID
	}
	guestEsc := escapeRSC(guestSSID)
	b.WriteString("# --- 10. Optional on-board open Wi-Fi radio SSID ---\n")
	fmt.Fprintf(&b, "# Fallback SSID=%s (open) on router radio if present\n", guestEsc)
	b.WriteString(":do { [:parse \"/interface wireless security-profiles add name=syntropy-guest-open mode=none\"] } on-error={}\n")
	fmt.Fprintf(&b, ":do { [:parse \"/interface wireless set [find default-name=%s] mode=ap-bridge ssid=\\\"%s\\\" security-profile=syntropy-guest-open disabled=no band=2ghz-b/g/n\"] } on-error={}\n", wifiIface, guestEsc)
	fmt.Fprintf(&b, ":do { [:parse \"/interface wireless set [find name=%s] mode=ap-bridge ssid=\\\"%s\\\" security-profile=syntropy-guest-open disabled=no\"] } on-error={}\n", wifiIface, guestEsc)
	fmt.Fprintf(&b, ":do { /interface bridge port add bridge=%s interface=%s comment=syntropy-hs-port } on-error={}\n", bridge, wifiIface)
	b.WriteString(":do { [:parse \"/interface wifi security remove [find name=syntropy-open-sec]\"] } on-error={}\n")
	b.WriteString(":do { [:parse \"/interface wifi security remove [find name=syntropy-guest-open]\"] } on-error={}\n")
	b.WriteString(":do { [:parse \"/interface wifi configuration remove [find name=syntropy-guest-cfg]\"] } on-error={}\n")
	b.WriteString(":do { [:parse \"/interface wifi security add name=syntropy-open-sec authentication-types=\\\"\\\"\"] } on-error={}\n")
	fmt.Fprintf(&b, ":do { [:parse \"/interface wifi configuration add name=syntropy-guest-cfg ssid=\\\"%s\\\" security=syntropy-open-sec\"] } on-error={}\n", guestEsc)
	b.WriteString(":do { [:parse \"/interface wifi set [find name~\\\"^wifi\\\"] configuration=syntropy-guest-cfg disabled=no\"] } on-error={}\n")
	fmt.Fprintf(&b, ":do { [:parse \"/interface wifi set [find default-name=%s] configuration=syntropy-guest-cfg disabled=no\"] } on-error={}\n", wifiIface)
	fmt.Fprintf(&b, ":do { [:parse \"/interface wifi set [find name=%s] configuration=syntropy-guest-cfg disabled=no\"] } on-error={}\n", wifiIface)
	fmt.Fprintf(&b, ":do { /interface bridge port add bridge=%s interface=wifi1 comment=syntropy-hs-port } on-error={}\n", bridge)
	fmt.Fprintf(&b, ":do { /interface bridge port add bridge=%s interface=wifi2 comment=syntropy-hs-port } on-error={}\n\n", bridge)

	// --- 11. Edge API user ---
	if strings.TrimSpace(p.ROSAPIUser) != "" && strings.TrimSpace(p.ROSAPIPass) != "" {
		u := escapeRSC(p.ROSAPIUser)
		pw := escapeRSC(p.ROSAPIPass)
		writeProgress(&b, "Edge API user for metrics/config push")
		b.WriteString("# --- 11. Edge API user (config push + metrics over WG :8728) ---\n")
		fmt.Fprintf(&b, ":do { /user remove [find name=%s] } on-error={}\n", u)
		b.WriteString(":do { /user group add name=syntropy-edge policy=read,write,api,test,reboot,!local,!telnet,!ssh,!ftp,!password,!web } on-error={}\n")
		fmt.Fprintf(&b, ":do { /user add name=%s password=\"%s\" group=syntropy-edge comment=syntropy-metrics } on-error={\n", u, pw)
		fmt.Fprintf(&b, "  :do { /user set [find name=%s] password=\"%s\" } on-error={}\n", u, pw)
		b.WriteString("}\n")
		b.WriteString("/ip service set api disabled=no\n\n")
	}

	// --- 12. Telemetry scheduler ---
	if strings.TrimSpace(p.TelemetryURL) != "" {
		telBase := escapeRSC(strings.TrimSpace(p.TelemetryURL))
		b.WriteString("# --- 12. Push telemetry every 30s ---\n")
		b.WriteString(":do { /system script remove [find name=syntropy-telemetry] } on-error={}\n")
		fmt.Fprintf(&b, "/system script add name=syntropy-telemetry owner=admin policy=read,write,test,policy source=\":local cpu [/system resource get cpu-load]; :local free [/system resource get free-memory]; :local total [/system resource get total-memory]; :local mem 0; :if (\\$total > 0) do={ :set mem (100 - ((\\$free * 100) / \\$total)) }; :local base \\\"%s\\\"; :local url (\\$base . \\\"?cpu=\\\" . \\$cpu . \\\"&mem=\\\" . \\$mem); :do { /tool fetch url=\\$url mode=http check-certificate=no keep-result=no } on-error={}\"\n", telBase)
		b.WriteString(":do { /system scheduler remove [find name=syntropy-telemetry] } on-error={}\n")
		b.WriteString("/system scheduler add name=syntropy-telemetry interval=30s on-event=syntropy-telemetry start-time=startup comment=syntropy\n")
		b.WriteString(":do { /system script run syntropy-telemetry } on-error={}\n\n")
	}

	// --- 13. Identity ---
	writeProgress(&b, "[10/10] Setting system identity ("+p.NasIdentifier+") & finalizing")
	b.WriteString("# --- 13. System identity = NAS-Identifier ---\n")
	fmt.Fprintf(&b, "/system identity set name=\"%s\"\n", p.NasIdentifier)
	fmt.Fprintf(&b, "# FreeRADIUS nas.shortname MUST equal: %s\n\n", p.NasIdentifier)

	writeProgress(&b, "bootstrap complete — Syntropy Captive Portal is fully configured and ready!")
	b.WriteString("# =============================================================================\n")
	b.WriteString("# HOTSPOT CAPTIVE PORTAL READY\n")
	b.WriteString("#\n")
	b.WriteString("# 1) Access Points / Wi-Fi:\n")
	b.WriteString("#    - Mode: Access Point / Bridge (NOT router)\n")
	b.WriteString("#    - Captive Portal: DISABLED on external APs (handled on this MikroTik)\n")
	b.WriteString("#    - DHCP: DISABLED on external APs\n")
	b.WriteString("#    - Uplink Ethernet → MikroTik ether2 (or ether3–10)\n")
	fmt.Fprintf(&b, "# 2) Devices join Wi-Fi → get %s / DNS %s → redirected to Gate captive portal\n", hsNet, hsGWIP)
	b.WriteString("# 3) Debug: /ip hotspot active print ; /ip hotspot host print ; /radius monitor 0\n")
	fmt.Fprintf(&b, "# Mgmt: Winbox via WG (%s) or 192.168.88.1 OOB\n", peerAllowed)
	b.WriteString("# =============================================================================\n")
	return b.String()
}

// writeCapportOption emits DHCPv4 Option 114 (RFC 8910 §4.1) advertising the
// per-router RFC 8908 Captive Portal API URL to clients before they associate.
func writeCapportOption(b *strings.Builder, portalFQDN, portalSlug string) {
	if portalFQDN == "" || portalFQDN == "localhost" || strings.TrimSpace(portalSlug) == "" {
		b.WriteString("# RFC 8910 Capport skipped (no public PortalHost) — clearing prior Option 114\n")
		b.WriteString(":do { /ip dhcp-server option remove [find comment=syntropy-capport] } on-error={}\n")
		b.WriteString(":do { /ip dhcp-server network set [find comment=syntropy-hs] dhcp-option-114=\"\" } on-error={}\n")
		return
	}
	scheme := "https"
	if net.ParseIP(portalFQDN) != nil {
		scheme = "http"
	}
	capURL := fmt.Sprintf("%s://%s/v1/captive/%s", scheme, portalFQDN, portalSlug)
	b.WriteString("# --- 2a. DHCP Option 114 — RFC 8910 Captive Portal API URL ---\n")
	fmt.Fprintf(b, ":do { /ip dhcp-server option remove [find comment=syntropy-capport] } on-error={}\n")
	fmt.Fprintf(b, "/ip dhcp-server option add name=syn-capport code=114 value=\"'%s'\" comment=syntropy-capport\n", capURL)
	fmt.Fprintf(b, ":do { /ip dhcp-server network set [find comment=syntropy-hs] dhcp-option-114=syn-capport } on-error={}\n\n")
}

// writeHotspotHTMLFetch emits commands to fetch portal templates from the Gate
func writeHotspotHTMLFetch(b *strings.Builder, portalFQDN, portalSlug string) {
	if portalFQDN == "" || portalFQDN == "localhost" || strings.TrimSpace(portalSlug) == "" {
		return
	}
	scheme := "https"
	extra := " check-certificate=no"
	if net.ParseIP(portalFQDN) != nil {
		scheme = "http"
		extra = ""
	}
	writeProgress(b, "Fetching captive portal HTML templates")
	b.WriteString("# --- Hotspot HTML Directory fetch from Gate ---\n")
	for _, file := range []string{"login.html", "connect.html", "alogin.html", "error.html"} {
		fetchURL := fmt.Sprintf("%s://%s/hotspot/%s/%s", scheme, portalFQDN, portalSlug, file)
		fmt.Fprintf(b, ":do { /tool fetch url=\"%s\" mode=%s dst-path=\"hotspot/%s\"%s } on-error={ :log warning \"SYNTROPY: failed to fetch %s\" }\n",
			fetchURL, scheme, file, extra, file)
	}
	b.WriteString("\n")
}

// deriveMgmtSubnet turns a local WG address like 10.0.0.5/32 into the hub subnet.
// Prefer /24 of the third octet group for 10.x.y.z (matches Contabo 10.0.0.0/24 hubs).
func deriveMgmtSubnet(localCIDR string) string {
	ipStr := strings.Split(localCIDR, "/")[0]
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return "10.0.0.0/24"
	}
	v4 := ip.To4()
	if v4 == nil {
		return "10.0.0.0/24"
	}
	// 10.0.0.x → 10.0.0.0/24 (typical single-VPS hub); other 10.a.b.c → 10.a.b.0/24
	return fmt.Sprintf("%d.%d.%d.0/24", v4[0], v4[1], v4[2])
}

func splitCIDR(cidr string) (network, hostIP string) {
	hostIP = strings.Split(cidr, "/")[0]
	_, ipnet, err := net.ParseCIDR(cidr)
	if err != nil {
		// assume /24 of host
		parts := strings.Split(hostIP, ".")
		if len(parts) == 4 {
			return parts[0] + "." + parts[1] + "." + parts[2] + ".0/24", hostIP
		}
		return "10.10.0.0/24", hostIP
	}
	return ipnet.String(), hostIP
}

func hostOnly(endpoint string) string {
	if i := strings.LastIndex(endpoint, ":"); i > 0 {
		if strings.Count(endpoint, ":") == 1 {
			return endpoint[:i]
		}
	}
	return endpoint
}

func portOnly(endpoint, def string) string {
	if i := strings.LastIndex(endpoint, ":"); i > 0 && i < len(endpoint)-1 && strings.Count(endpoint, ":") == 1 {
		return endpoint[i+1:]
	}
	return def
}

// sanitizeMgmtPass builds a WPA2-safe password fragment from nas id.
func sanitizeMgmtPass(nas string) string {
	var b strings.Builder
	for _, r := range nas {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if len(s) > 16 {
		s = s[len(s)-16:]
	}
	if s == "" {
		return "ChangeMe1"
	}
	return s
}

// writeWalledGardenEntry emits hostname (dst-host) or IP (walled-garden ip) allow rules.
func writeWalledGardenEntry(b *strings.Builder, host, comment string) {
	host = strings.TrimSpace(host)
	if host == "" || host == "localhost" {
		return
	}
	if ip := net.ParseIP(host); ip != nil {
		// IP-based entry — required when Gate is reached by raw address (not Host header)
		fmt.Fprintf(b, "/ip hotspot walled-garden ip add dst-address=%s comment=%s\n", host, comment)
		return
	}
	fmt.Fprintf(b, "/ip hotspot walled-garden add dst-host=%s comment=%s\n", host, comment)
}

// hostOnlyNoPort strips scheme, path, and :port from a host/URL for walled-garden dst-host.
func hostOnlyNoPort(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	if i := strings.IndexAny(s, "/?"); i >= 0 {
		s = s[:i]
	}
	// host:port → host (IPv6 skipped — lab uses hostnames)
	if i := strings.LastIndex(s, ":"); i > 0 && strings.Count(s, ":") == 1 {
		s = s[:i]
	}
	return s
}

// filterBridgePorts drops empty names and the WAN interface (never bridge uplink).
func filterBridgePorts(ports []string, wan string) []string {
	wan = strings.TrimSpace(wan)
	if wan == "" {
		wan = "ether1"
	}
	seen := map[string]bool{}
	var out []string
	for _, p := range ports {
		p = strings.TrimSpace(p)
		if p == "" || p == wan || seen[p] {
			continue
		}
		// Basic RouterOS interface name safety
		if strings.ContainsAny(p, " \t\n\";\\") {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// escapeRSC makes a value safe inside a double-quoted RouterOS string:
// backslash (escape char), dollar (variable expansion) and the quote itself.
func escapeRSC(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return strings.ReplaceAll(s, `$`, `\$`)
}

func sanitizeWANIface(wan string) string {
	wan = strings.TrimSpace(wan)
	if wan == "" || strings.ContainsAny(wan, " \t\n\";\\") {
		return "ether1"
	}
	return wan
}

// writeProgress prints to the operator's New Terminal (:put) and the system
// log (:log info) with a stable SYNTROPY: prefix so they can filter:
//
//	/log print where message~"SYNTROPY"
func writeProgress(b *strings.Builder, msg string) {
	m := escapeRSC(msg)
	fmt.Fprintf(b, ":put \"SYNTROPY: %s\"\n", m)
	fmt.Fprintf(b, ":log info \"SYNTROPY: %s\"\n", m)
}

func writeWarn(b *strings.Builder, msg string) {
	m := escapeRSC(msg)
	fmt.Fprintf(b, ":put \"SYNTROPY: %s\"\n", m)
	fmt.Fprintf(b, ":log warning \"SYNTROPY: %s\"\n", m)
}

func writeError(b *strings.Builder, msg string) {
	m := escapeRSC(msg)
	fmt.Fprintf(b, ":put \"SYNTROPY: %s\"\n", m)
	fmt.Fprintf(b, ":log error \"SYNTROPY: %s\"\n", m)
}

// writeCleanRouterWANAndDNS is the preamble a factory / no-defaults board
// needs before /tool fetch or a WireGuard hostname endpoint can work:
// enable WAN, static DNS (not ISP peer-dns), DHCP client, wait for bound,
// then :resolve.
func writeCleanRouterWANAndDNS(b *strings.Builder, wan, dns1, dns2, resolveHost string) {
	wan = sanitizeWANIface(wan)
	if dns1 == "" {
		dns1 = "1.1.1.1"
	}
	if dns2 == "" {
		dns2 = "8.8.8.8"
	}
	if resolveHost == "" || net.ParseIP(resolveHost) != nil {
		resolveHost = "one.one.one.one"
	}
	writeProgress(b, "WAN+DNS: enable "+wan+", static resolvers, DHCP client")
	fmt.Fprintf(b, ":do { /interface set [find name=%s] disabled=no } on-error={}\n", wan)
	fmt.Fprintf(b, "/ip dns set servers=%s,%s allow-remote-requests=yes\n", dns1, dns2)
	fmt.Fprintf(b, ":do { /ip dhcp-client remove [find interface=%s] } on-error={}\n", wan)
	fmt.Fprintf(b, ":do { /ip dhcp-client add interface=%s disabled=no use-peer-dns=no use-peer-ntp=yes add-default-route=yes comment=syntropy-wan } on-error={}\n", wan)
	writeProgress(b, "waiting WAN DHCP on "+wan)
	b.WriteString(":global synWanBound\n")
	b.WriteString(":set synWanBound false\n")
	b.WriteString(":global synWanI\n")
	b.WriteString(":set synWanI 0\n")
	fmt.Fprintf(b, ":while ($synWanI < %d) do={\n", wanDHCPWaitSeconds)
	fmt.Fprintf(b, "  :if ([:len [/ip dhcp-client find where interface=%s status=bound]] > 0) do={\n", wan)
	b.WriteString("    :set synWanBound true\n")
	fmt.Fprintf(b, "    :set synWanI %d\n", wanDHCPWaitSeconds)
	b.WriteString("  } else={\n")
	b.WriteString("    :delay 1s\n")
	b.WriteString("    :set synWanI ($synWanI + 1)\n")
	b.WriteString("  }\n")
	b.WriteString("}\n")
	b.WriteString(":if ($synWanBound) do={\n")
	fmt.Fprintf(b, "  :put \"SYNTROPY: WAN DHCP bound on %s\"\n", wan)
	fmt.Fprintf(b, "  :log info \"SYNTROPY: WAN DHCP bound on %s\"\n", wan)
	b.WriteString("} else={\n")
	fmt.Fprintf(b, "  :put \"SYNTROPY: WAN DHCP not bound on %s after %ds — continuing\"\n", wan, wanDHCPWaitSeconds)
	fmt.Fprintf(b, "  :log warning \"SYNTROPY: WAN DHCP not bound on %s after %ds\"\n", wan, wanDHCPWaitSeconds)
	b.WriteString("}\n")
	fmt.Fprintf(b, ":global synDnsHost; :set synDnsHost \"%s\"\n", escapeRSC(resolveHost))
	b.WriteString(":global synDnsOK\n")
	b.WriteString(":set synDnsOK false\n")
	b.WriteString(":global synDnsI\n")
	b.WriteString(":set synDnsI 0\n")
	fmt.Fprintf(b, ":while ($synDnsI < %d) do={\n", dnsWaitSeconds)
	b.WriteString("  :do {\n")
	b.WriteString("    :resolve $synDnsHost\n")
	b.WriteString("    :set synDnsOK true\n")
	fmt.Fprintf(b, "    :set synDnsI %d\n", dnsWaitSeconds)
	b.WriteString("  } on-error={\n")
	b.WriteString("    :delay 1s\n")
	b.WriteString("    :set synDnsI ($synDnsI + 1)\n")
	b.WriteString("  }\n")
	b.WriteString("}\n")
	b.WriteString(":if ($synDnsOK) do={\n")
	b.WriteString("  :put (\"SYNTROPY: DNS ready (\" . $synDnsHost . \")\")\n")
	b.WriteString("  :log info (\"SYNTROPY: DNS ready (\" . $synDnsHost . \")\")\n")
	b.WriteString("} else={\n")
	b.WriteString("  :put (\"SYNTROPY: DNS resolve failed for \" . $synDnsHost . \" — continuing\")\n")
	b.WriteString("  :log warning (\"SYNTROPY: DNS resolve failed for \" . $synDnsHost)\n")
	b.WriteString("}\n\n")
}

func fetchMode(https bool) (mode, extra string) {
	if https {
		return "https", " check-certificate=no"
	}
	return "http", ""
}

// FetchImportCommand is the paste-once New Terminal command for a clean
// router: enables WAN & DNS, starts DHCP client, fetches the .rsc, and imports it.
func FetchImportCommand(downloadURL, dstFile, wan string, https bool) string {
	if dstFile == "" {
		dstFile = "syntropy-bootstrap.rsc"
	}
	wan = sanitizeWANIface(wan)
	mode, extra := fetchMode(https)
	return fmt.Sprintf(
		`:do { /interface set [find name=%s] disabled=no } on-error={}; /ip dns set servers=1.1.1.1,8.8.8.8 allow-remote-requests=yes; :do { /ip dhcp-client remove [find interface=%s] } on-error={}; :do { /ip dhcp-client add interface=%s disabled=no use-peer-dns=no add-default-route=yes comment=syntropy-wan } on-error={}; :delay 3s; :do { /tool fetch url="%s" mode=%s dst-path=%s%s } on-error={ :put "SYNTROPY: Download failed — check internet uplink and DNS" }; :delay 2s; /import file-name=%s verbose=yes`,
		wan, wan, wan, downloadURL, mode, dstFile, extra, dstFile,
	)
}

// FetchOnlyCommand downloads the .rsc after the same clean-router WAN/DNS setup,
// without importing it (preview on the device).
func FetchOnlyCommand(downloadURL, dstFile, wan string, https bool) string {
	if dstFile == "" {
		dstFile = "syntropy-bootstrap.rsc"
	}
	wan = sanitizeWANIface(wan)
	mode, extra := fetchMode(https)
	return fmt.Sprintf(
		`:do { /interface set [find name=%s] disabled=no } on-error={}; /ip dns set servers=1.1.1.1,8.8.8.8 allow-remote-requests=yes; :do { /ip dhcp-client remove [find interface=%s] } on-error={}; :do { /ip dhcp-client add interface=%s disabled=no use-peer-dns=no add-default-route=yes comment=syntropy-wan } on-error={}; :delay 3s; :do { /tool fetch url="%s" mode=%s dst-path=%s%s } on-error={ :put "SYNTROPY: Download failed — check internet uplink and DNS" }; :delay 2s; :put "Downloaded %s — run: /import file-name=%s verbose=yes"`,
		wan, wan, wan, downloadURL, mode, dstFile, extra, dstFile, dstFile,
	)
}

