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
	// Guest open SSID for captive customers (default site portal / Syntropy-Guest)
	GuestSSID string
	// ROS API user for hub metrics pull (created on router during bootstrap)
	ROSAPIUser string
	ROSAPIPass string
}

// CanonicalWalledGarden is the production pre-auth allowlist (redesign §8.2 + CNA + PSPs).
// Hosts must be bare hostnames/FQDNs — never host:port (RouterOS dst-host rejects ports).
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
		{"captive.apple.com", "cna-apple"},
		{"www.apple.com", "cna-apple"},
		{"connectivitycheck.gstatic.com", "cna-android"},
		{"clients3.google.com", "cna-android"},
		{"www.msftconnecttest.com", "cna-windows"},
		{"detectportal.firefox.com", "cna-firefox"},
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
		"WAN DHCP client + static DNS (before WG endpoint resolve)",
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
	wgIP := strings.Split(wgLocal, "/")[0]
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
	// Service allow list: WG mgmt plane + local OOB (prevents lockout if tunnel fails)
	svcAllow := peerAllowed + "," + localMgmt
	hsNet, hsGWIP := splitCIDR(hsGW)

	portalFQDN := hostOnlyNoPort(p.PortalHost)
	apiFQDN := hostOnlyNoPort(p.APIHost)

	var b strings.Builder
	fmt.Fprintf(&b, "# =============================================================================\n")
	fmt.Fprintf(&b, "# Syntropy bootstrap v8.3 — RouterOS 7+ (captive portal + AP-ready)\n")
	b.WriteString("# v8.3: no free-internet forward (HS enforce); empty-chain no place-before; hotspot no comment; login flat\n")
	fmt.Fprintf(&b, "# mode=%s  nas-id=%s  portal=%s  api=%s\n", mode, p.NasIdentifier, p.PortalSlug, apiFQDN)
	fmt.Fprintf(&b, "# router=%s  generated-at=%s\n", p.RouterID, time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "# =============================================================================\n")
	b.WriteString("# SECURITY: This file contains secrets when first issued. Store offline.\n")
	b.WriteString("# Re-bootstrap with rotate=true regenerates WireGuard keys.\n")
	b.WriteString("# ZERO-TOUCH: WAN DHCP, DNS-before-WG, tunnel, hotspot DHCP/NAT, RADIUS, walled garden.\n")
	b.WriteString("# AAA: public Auth/Acct UDP (KD-HLD-14); CoA/DM inbound on WG only.\n")
	b.WriteString("# AFTER IMPORT:\n")
	b.WriteString("#   1) Attach customer LAN/WLAN to bridge " + bridge + " (if not already)\n")
	b.WriteString("#   2) Confirm WireGuard last-handshake in Syntropy Admin → Sites\n")
	if portalFQDN != "" && portalFQDN != "localhost" {
		b.WriteString("#   3) Open Gate: https://" + portalFQDN + "/p/" + p.PortalSlug + "\n")
	} else {
		b.WriteString("#   3) Set a public Gate FQDN (PortalHost) so walled-garden can allow the payment portal\n")
	}
	b.WriteString("# PORTS USED:\n")
	fmt.Fprintf(&b, "#   OUT UDP %s → %s (WireGuard hub)\n", wgPort, wgHost)
	b.WriteString("#   OUT UDP 1812/1813 → RADIUS (auth/acct, public by default)\n")
	b.WriteString("#   IN  UDP 3799 (RADIUS CoA/DM) on WG only\n")
	b.WriteString("#   IN  UDP 53 + TCP 80/443 on hotspot bridge (CNA DNS + captive HTTP)\n")
	b.WriteString("#   MGMT TCP 22/8291/8728 allowed from WG + local OOB only\n\n")

	// --- 0. WAN + DNS first (WG endpoint hostname needs resolvers before peer add) ---
	b.WriteString("# --- 0. WAN connectivity + DNS (before WireGuard) ---\n")
	fmt.Fprintf(&b, "# Assumes %s is the uplink. Adjust WANInterface if your board differs.\n", wan)
	b.WriteString(":do { /interface list add name=WAN comment=syntropy-wan } on-error={}\n")
	fmt.Fprintf(&b, ":do { /interface list member add list=WAN interface=%s comment=syntropy-wan } on-error={}\n", wan)
	// Static resolvers before WG peer (endpoint-address may be a hostname).
	// use-peer-dns=no so ISP DHCP cannot overwrite Cloudflare/Google resolvers.
	fmt.Fprintf(&b, "/ip dns set servers=%s,%s allow-remote-requests=yes\n", dns1, dns2)
	// Remove ANY DHCP client on WAN (factory default has no syntropy-wan comment)
	fmt.Fprintf(&b, "/ip dhcp-client remove [find interface=%s]\n", wan)
	fmt.Fprintf(&b, ":do { /ip dhcp-client add interface=%s disabled=no use-peer-dns=no use-peer-ntp=yes add-default-route=yes comment=syntropy-wan } on-error={}\n\n", wan)

	// --- 1. WireGuard (absolute paths; no menu context switch) ---
	hubPub := strings.TrimSpace(p.WGHubPublicKey)
	if hubPub == "" || hubPub == "LAB_HUB_PUBLIC_KEY" || hubPub == "HUB_PUBLIC_KEY_CONFIGURE_ME" {
		// Fail closed: refuse silent broken tunnel (operator must set SYNTROPY_WG_HUB_PUBLIC_KEY)
		hubPub = "INVALID_SET_SYNTROPY_WG_HUB_PUBLIC_KEY"
	}
	b.WriteString("# --- 1. WireGuard management tunnel ---\n")
	b.WriteString(":do { /interface wireguard remove [find name=wg-syntropy] } on-error={}\n")
	b.WriteString("/interface wireguard add listen-port=13231 mtu=1420 name=wg-syntropy comment=syntropy-mgmt\n")
	if p.IncludeSecrets && p.WGPrivateKey != "" {
		fmt.Fprintf(&b, "/interface wireguard set [find name=wg-syntropy] private-key=\"%s\"\n", p.WGPrivateKey)
	} else {
		// Without a private key the tunnel cannot complete — operator must re-bootstrap with rotate.
		b.WriteString("# CRITICAL: private-key omitted. Re-generate with Rotate keys (or until first Online).\n")
		b.WriteString("# This script will NOT establish WireGuard without a private-key line.\n")
	}
	b.WriteString("/ip address remove [find interface=wg-syntropy comment=syntropy-mgmt]\n")
	fmt.Fprintf(&b, "/ip address add address=%s interface=wg-syntropy comment=syntropy-mgmt\n", wgLocal)
	// Peer: allowed-address = hub/mgmt subnet (NOT the local router /32)
	b.WriteString("/interface wireguard peers remove [find interface=wg-syntropy comment=syntropy-hub]\n")
	fmt.Fprintf(&b, "/interface wireguard peers add allowed-address=%s endpoint-address=%s endpoint-port=%s interface=wg-syntropy \\\n",
		peerAllowed, wgHost, wgPort)
	fmt.Fprintf(&b, "    public-key=\"%s\" persistent-keepalive=%ds comment=syntropy-hub\n", hubPub, ka)
	b.WriteString("/ip route remove [find comment=syntropy-mgmt-route]\n")
	fmt.Fprintf(&b, ":do { /ip route add dst-address=%s gateway=wg-syntropy distance=1 comment=syntropy-mgmt-route } on-error={}\n\n", peerAllowed)

	// --- 2. Firewall: wipe then add in FORWARD order (no place-before) ---
	// place-before=0 fails with "no such item" when the chain is empty after wipe.
	// After a full remove, first-added = top of chain, so write desired top→bottom order.
	// Desired top→bottom: invalid → est → wg/coa/mgmt → hs captive/dns → drop-wan → forward → output.
	authPort := p.RadiusAuthPort
	if authPort == 0 {
		authPort = 1812
	}
	acctPort := p.RadiusAcctPort
	if acctPort == 0 {
		acctPort = 1813
	}
	b.WriteString("# --- 2. Firewall: baseline hardening (forward order after wipe; no place-before) ---\n")
	// Clean factory default filter + NAT so we do not stack duplicates under our chain
	b.WriteString(":do { /ip firewall filter remove [find comment=\"defconf\"] } on-error={}\n")
	b.WriteString(":do { /ip firewall nat remove [find comment=\"defconf\"] } on-error={}\n")
	b.WriteString("/ip firewall filter remove [find comment~\"syntropy-\"]\n")
	b.WriteString("/ip firewall nat remove [find comment~\"syntropy-\"]\n")
	// Forward order on empty chains (first add = position 0)
	b.WriteString("/ip firewall filter add chain=input action=drop connection-state=invalid comment=syntropy-drop-invalid\n")
	b.WriteString("/ip firewall filter add chain=forward action=drop connection-state=invalid comment=syntropy-fwd-drop-invalid\n")
	b.WriteString("/ip firewall filter add chain=input action=accept connection-state=established,related,untracked comment=syntropy-input-est\n")
	b.WriteString("/ip firewall filter add chain=forward action=accept connection-state=established,related,untracked comment=syntropy-fwd-est\n")
	b.WriteString("/ip firewall filter add chain=input action=accept protocol=udp dst-port=13231 comment=syntropy-wg-listen\n")
	b.WriteString("/ip firewall filter add chain=input action=accept protocol=udp dst-port=3799 in-interface=wg-syntropy comment=syntropy-coa-in\n")
	b.WriteString("/ip firewall filter add chain=input action=accept protocol=icmp in-interface=wg-syntropy comment=syntropy-icmp-wg\n")
	b.WriteString("/ip firewall filter add chain=input action=accept protocol=tcp dst-port=22,8291,8728,8729 in-interface=wg-syntropy comment=syntropy-mgmt-wg\n")
	fmt.Fprintf(&b, "/ip firewall filter add chain=input action=accept protocol=tcp dst-port=22,8291,8728,8729 src-address=%s comment=syntropy-mgmt-local\n", localMgmt)
	fmt.Fprintf(&b, "/ip firewall filter add chain=input action=accept protocol=tcp dst-port=80,443 in-interface=%s comment=syntropy-hs-captive\n", bridge)
	fmt.Fprintf(&b, "/ip firewall filter add chain=input action=accept protocol=udp dst-port=53 in-interface=%s comment=syntropy-hs-dns\n", bridge)
	b.WriteString("/ip firewall filter add chain=input action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-new\n")
	// CRITICAL — never "accept all forward from HS bridge" (classic free-internet bypass).
	// Allow only Hotspot-authenticated hosts; drop everything else from the captive bridge.
	// Unauthenticated clients only reach login + walled garden via Hotspot (not this accept).
	b.WriteString("/ip firewall filter add chain=forward action=accept hotspot=auth comment=syntropy-hs-auth\n")
	fmt.Fprintf(&b, "/ip firewall filter add chain=forward action=drop in-interface=%s comment=syntropy-hs-default-deny\n", bridge)
	fmt.Fprintf(&b, "/ip firewall filter add chain=output action=accept protocol=udp dst-port=%s comment=syntropy-wg-out\n", wgPort)
	fmt.Fprintf(&b, "/ip firewall filter add chain=output action=accept protocol=udp dst-port=%d,%d comment=syntropy-radius-out\n", authPort, acctPort)
	b.WriteString("/ip firewall filter add chain=output action=accept protocol=udp dst-port=53,123 comment=syntropy-dns-ntp-out\n")
	b.WriteString("/ip firewall filter add chain=output action=accept protocol=tcp dst-port=53,80,443 comment=syntropy-https-out\n")
	// NAT: first-added = top after wipe (masquerade for authorized + walled-garden exits)
	fmt.Fprintf(&b, "/ip firewall nat add chain=srcnat action=masquerade out-interface=%s comment=syntropy-nat\n", wan)
	fmt.Fprintf(&b, "/ip firewall nat add chain=srcnat action=masquerade out-interface=wg-syntropy comment=syntropy-nat-wg\n\n")

	// Service hardening — keep local OOB recovery paths (never full lockout)
	if p.DisableUnusedServices {
		b.WriteString("# --- 2b. Services: disable unused; restrict remote mgmt to WG + local OOB ---\n")
		b.WriteString("/ip service set telnet disabled=yes\n")
		b.WriteString("/ip service set ftp disabled=yes\n")
		// Keep www enabled on local only — needed for some recovery UIs; public blocked by firewall.
		b.WriteString("/ip service set www disabled=yes\n")
		b.WriteString("/ip service set www-ssl disabled=yes\n")
		b.WriteString("/ip service set api disabled=no\n")
		b.WriteString("/ip service set api-ssl disabled=yes\n")
		b.WriteString("/ip service set winbox disabled=no\n")
		b.WriteString("/ip service set ssh disabled=no\n")
		fmt.Fprintf(&b, "# Allow Winbox/SSH/API from WG subnet AND local OOB %s (lockout-safe)\n", localMgmt)
		fmt.Fprintf(&b, ":do { /ip service set winbox address=%s } on-error={}\n", svcAllow)
		fmt.Fprintf(&b, ":do { /ip service set ssh address=%s } on-error={}\n", svcAllow)
		fmt.Fprintf(&b, ":do { /ip service set api address=%s } on-error={}\n", svcAllow)
		// MAC-Winbox / neighbor discovery on LAN for recovery when IP is unknown (do NOT set none).
		b.WriteString(":do { /interface list add name=SYNTROPY-MGMT comment=syntropy-mgmt } on-error={}\n")
		b.WriteString(":do { /tool mac-server set allowed-interface-list=SYNTROPY-MGMT } on-error={}\n")
		b.WriteString(":do { /tool mac-server mac-winbox set allowed-interface-list=SYNTROPY-MGMT } on-error={}\n")
		b.WriteString(":do { /ip neighbor discovery-settings set discover-interface-list=SYNTROPY-MGMT } on-error={}\n\n")
	}

	// NTP (DNS already in section 0)
	b.WriteString("# --- 2c. NTP ---\n")
	b.WriteString("/system ntp client set enabled=yes\n")
	b.WriteString(":do { /system ntp client servers remove [find] } on-error={}\n")
	fmt.Fprintf(&b, ":do { /system ntp client servers add address=%s } on-error={}\n\n", ntp)

	if mode == BootstrapModeVPNOnly {
		fmt.Fprintf(&b, "/system identity set name=\"%s\"\n", p.NasIdentifier)
		b.WriteString("# VPN-only profile complete. Run mode=full for RADIUS/hotspot/DHCP/walled-garden.\n")
		return b.String()
	}

	// --- 3. RADIUS (KD-HLD-14: public Auth/Acct; do not force WG src-address by default) ---
	radiusHost := strings.TrimSpace(p.RadiusHost)
	if radiusHost == "" || strings.EqualFold(radiusHost, "radius") {
		radiusHost = "RADIUS_HOST_UNSET"
	}
	b.WriteString("# --- 3. RADIUS client + CoA ---\n")
	b.WriteString("/radius remove [find comment=syntropy]\n")
	// Org RADIUS secret is re-exportable; never leave REPLACE_OR_ROTATE when we have it.
	if strings.TrimSpace(p.RadiusSecret) != "" {
		fmt.Fprintf(&b, "/radius add address=%s secret=\"%s\" service=hotspot,login,ppp timeout=5s \\\n", radiusHost, p.RadiusSecret)
	} else {
		fmt.Fprintf(&b, "/radius add address=%s secret=\"REPLACE_SET_ORG_RADIUS_SECRET\" service=hotspot,login,ppp timeout=5s \\\n", radiusHost)
	}
	fmt.Fprintf(&b, "    authentication-port=%d accounting-port=%d comment=syntropy", authPort, acctPort)
	// Only when RADIUS is routed strictly via the WG tunnel (high-security / private FR)
	if p.RadiusOverWG {
		src := p.RadiusSrcAddress
		if src == "" {
			src = wgIP
		}
		if src != "" {
			fmt.Fprintf(&b, " src-address=%s", src)
		}
	}
	b.WriteString("\n")
	b.WriteString("/radius incoming set accept=yes port=3799\n\n")

	// =========================================================================
	// CAPTIVE PORTAL STACK (MikroTik NAS + L2 APs e.g. Grandstream GWN7663ELR)
	//
	// Topology (best practice):
	//   WAN (ether1) ── MikroTik ── bridge-syntropy-hs ── ether2+ ── GWN APs (bridge mode)
	//                              └── hotspot + DHCP + DNS
	//   Phone → AP SSID → L2 to MikroTik → Hotspot intercept → login.html → Gate → RADIUS
	//
	// APs must NOT run their own captive portal or DHCP.
	// =========================================================================

	dnsName := strings.TrimSpace(p.HotspotDNSName)
	if dnsName == "" {
		dnsName = "login.hotspot"
	}
	// Prefer public portal as HTTP host (CNA-safe). Normalize bare IP → http.
	portalHTTP := portalFQDN
	if portalHTTP != "" && portalHTTP != "localhost" {
		if net.ParseIP(portalHTTP) != nil {
			// already bare IP — Gate served over http
		}
	}

	// --- 4. Customer bridge + IP + DHCP (before hotspot so HS has a real L3 iface) ---
	b.WriteString("# --- 4. Hotspot bridge, gateway IP, DHCP (AP uplink ports) ---\n")
	b.WriteString("# Clean factory DHCP/hotspot that would steal the customer LAN\n")
	b.WriteString(":do { /ip hotspot remove [find] } on-error={}\n")
	b.WriteString("/ip hotspot remove [find name=hs-syntropy]\n")
	b.WriteString("/ip dhcp-server remove [find name=hs-dhcp]\n")
	b.WriteString(":do { /ip dhcp-server remove [find interface=bridge] } on-error={}\n")
	b.WriteString("/ip dhcp-server network remove [find comment=syntropy-hs]\n")
	b.WriteString("/ip pool remove [find name=hs-pool]\n")
	b.WriteString("/ip address remove [find comment=syntropy-hs-gateway]\n")
	fmt.Fprintf(&b, ":do { /interface bridge remove [find name=%s] } on-error={}\n", bridge)
	fmt.Fprintf(&b, "/interface bridge add name=%s comment=syntropy-hotspot\n", bridge)
	// LAN list for clarity / future rules
	b.WriteString(":do { /interface list add name=LAN comment=syntropy-lan } on-error={}\n")
	fmt.Fprintf(&b, ":do { /interface list member add list=LAN interface=%s comment=syntropy-lan } on-error={}\n", bridge)
	fmt.Fprintf(&b, "/ip address add address=%s interface=%s comment=syntropy-hs-gateway\n", hsGW, bridge)
	fmt.Fprintf(&b, "/ip pool add name=hs-pool ranges=%s\n", hsPool)
	// DHCP: gateway + DNS MUST be the hotspot address so CNA traffic hits the router
	fmt.Fprintf(&b, "/ip dhcp-server add name=hs-dhcp interface=%s address-pool=hs-pool disabled=no lease-time=1h \\\n", bridge)
	b.WriteString("    authoritative=yes comment=syntropy-hs\n")
	fmt.Fprintf(&b, "/ip dhcp-server network add address=%s gateway=%s dns-server=%s domain=%s comment=syntropy-hs\n",
		hsNet, hsGWIP, hsGWIP, dnsName)
	b.WriteString("\n")

	// --- 4b. AP / customer LAN ports on hotspot bridge (never WAN) ---
	// Grandstream GWN7663ELR (and similar): Ethernet uplink into ether2+ in bridge/AP mode.
	safePorts := filterBridgePorts(p.BridgePorts, wan)
	if len(safePorts) == 0 {
		for _, eth := range []string{"ether2", "ether3", "ether4", "ether5"} {
			if eth != wan {
				safePorts = append(safePorts, eth)
			}
		}
	}
	b.WriteString("# --- 4b. Bridge ports: customer LAN + AP uplinks (Grandstream etc.) ---\n")
	b.WriteString("# Plug GWN7663ELR (bridge/AP mode, captive portal OFF, DHCP OFF) into these ports.\n")
	b.WriteString("/interface bridge port remove [find comment=syntropy-hs-port]\n")
	for _, ifc := range safePorts {
		fmt.Fprintf(&b, ":do { /interface bridge port add bridge=%s interface=%s comment=syntropy-hs-port hw=yes } on-error={\n", bridge, ifc)
		fmt.Fprintf(&b, "  :do { /interface bridge port add bridge=%s interface=%s comment=syntropy-hs-port } on-error={}\n", bridge, ifc)
		b.WriteString("}\n")
	}
	b.WriteString("\n")

	// --- 4c. Hotspot DNS name → static A record (CRITICAL for CNA / login redirect) ---
	// Without this, clients cannot resolve dns-name and never open the login page cleanly.
	b.WriteString("# --- 4c. Hotspot DNS (dns-name → hotspot-address) ---\n")
	b.WriteString("/ip dns static remove [find comment=syntropy-hs-dns]\n")
	fmt.Fprintf(&b, "/ip dns static add name=%s address=%s comment=syntropy-hs-dns\n", dnsName, hsGWIP)
	// Also map common local login hostnames
	fmt.Fprintf(&b, ":do { /ip dns static add name=hotspot.local address=%s comment=syntropy-hs-dns } on-error={}\n", hsGWIP)
	// Ensure recursive DNS for walled-garden hosts (Gate, PSPs, CNA)
	fmt.Fprintf(&b, "/ip dns set allow-remote-requests=yes servers=%s,%s\n\n", dns1, dns2)

	// --- 5. Hotspot profile + server (THIS is what blocks free internet) ---
	// login-by:
	//   http-chap  — RADIUS vouchers (standard)
	//   http-pap   — external portal auto-login ?username=&password= (Gate link-login)
	//   cookie/mac-cookie — re-auth after prior successful login only (not open access)
	b.WriteString("# --- 5. Hotspot profile + server ---\n")
	b.WriteString("/ip hotspot profile remove [find name=syntropy-profile]\n")
	fmt.Fprintf(&b, "/ip hotspot profile add name=syntropy-profile use-radius=yes nas-port-type=wireless-802.11 \\\n")
	fmt.Fprintf(&b, "    radius-accounting=yes radius-interim-update=1m \\\n")
	fmt.Fprintf(&b, "    login-by=http-chap,http-pap,cookie,mac-cookie \\\n")
	fmt.Fprintf(&b, "    http-cookie-lifetime=1d html-directory=hotspot \\\n")
	fmt.Fprintf(&b, "    hotspot-address=%s dns-name=%s\n", hsGWIP, dnsName)
	b.WriteString(":do { /ip hotspot profile set [find name=syntropy-profile] open-status-page=http-login } on-error={}\n")
	// Soften default user profile so RADIUS Session-Timeout wins
	b.WriteString(":do { /ip hotspot user profile set [find name=default] session-timeout=0s idle-timeout=none shared-users=1 } on-error={}\n")
	// Remove any bypassed IP bindings / stale sessions that would grant free internet
	b.WriteString(":do { /ip hotspot ip-binding remove [find type=bypassed] } on-error={}\n")
	b.WriteString(":do { /ip hotspot cookie remove [find] } on-error={}\n")
	b.WriteString(":do { /ip hotspot active remove [find] } on-error={}\n")
	// /ip hotspot has no "comment" property on many ROS 7 builds ("bad parameter comment").
	fmt.Fprintf(&b, "/ip hotspot add name=hs-syntropy interface=%s profile=syntropy-profile disabled=no \\\n", bridge)
	b.WriteString("    address-pool=hs-pool idle-timeout=5m\n")
	WriteSingleDeviceEnforcement(&b, bridge)
	// Enforce: server must exist and be enabled (fail loud in log if not)
	b.WriteString(":if ([:len [/ip hotspot find name=hs-syntropy disabled=no]] = 0) do={\n")
	b.WriteString("  :log error \"SYNTROPY: hotspot hs-syntropy missing/disabled — clients will have NO captive portal\"\n")
	b.WriteString("}\n")
	// Ensure no leftover hosts stay authorized across re-bootstrap
	b.WriteString(":do { /ip hotspot host remove [find] } on-error={}\n\n")

	// External Gate URL notes
	if portalFQDN != "" && portalFQDN != "localhost" {
		fmt.Fprintf(&b, "# External Gate: http://%s/p/%s\n", portalFQDN, p.PortalSlug)
		fmt.Fprintf(&b, "# Local login URL clients hit first: http://%s/login  (dns-name=%s)\n\n", hsGWIP, dnsName)
	}

	// --- 5b. Install login.html (Gate redirect) — AFTER hotspot exists ---
	// CRITICAL: RouterOS evaluates $(name) inside double-quoted strings as script vars.
	// Nested on-error={...} multi-line blocks break terminal paste ("expected closing brace").
	// Use flat fetch + :if missing fallback. Dollar char via "\24" (hex $), not raw "$".
	// contents= concatenates $dol . "(mac)" so the Hotspot engine later sees $(mac).
	b.WriteString("# --- 5b. Captive login.html → Syntropy Gate ---\n")
	if portalFQDN != "" && portalFQDN != "localhost" && p.PortalSlug != "" {
		// Always HTTP for fetch + Gate (CNA-safe on bare IP)
		loginFetch := fmt.Sprintf("http://%s/hotspot/%s/login.html", portalFQDN, p.PortalSlug)
		gateURL := fmt.Sprintf("http://%s/p/%s", portalFQDN, p.PortalSlug)
		gateEsc := escapeRSC(gateURL)
		b.WriteString(":delay 1s\n")
		b.WriteString(":do { /ip hotspot reset-html hs-syntropy } on-error={}\n")
		b.WriteString(":delay 1s\n")
		// Prefer cloud-fetched template (HTML already has real $ vars; no script $ trap)
		fmt.Fprintf(&b, ":do { /tool fetch url=\"%s\" mode=http dst-path=hotspot/login.html check-certificate=no } on-error={}\n", loginFetch)
		// Flat fallback if fetch failed / file missing — no nested on-error
		b.WriteString(":if ([:len [/file find name=\"hotspot/login.html\"]] = 0) do={\n")
		b.WriteString("  :local dol \"\\24\"\n")
		fmt.Fprintf(&b, "  /file add name=\"hotspot/login.html\" contents=(\"<!DOCTYPE html><html><head><meta charset=utf-8><meta http-equiv=refresh content=\\\"0;url=%s?mac=\" . $dol . \"(mac)&ip=\" . $dol . \"(ip)&link-login=\" . $dol . \"(link-login-only)&chap-id=\" . $dol . \"(chap-id)&chap-challenge=\" . $dol . \"(chap-challenge)\\\"><script>location.replace('%s?mac='+encodeURIComponent('\" . $dol . \"(mac)')+'&ip='+encodeURIComponent('\" . $dol . \"(ip)')+'&link-login='+encodeURIComponent('\" . $dol . \"(link-login-only)'))</script></head><body style=\\\"font-family:system-ui;text-align:center;padding:2rem\\\"><p>Opening Wi-Fi login...</p><p><a href=\\\"%s?mac=\" . $dol . \"(mac)&ip=\" . $dol . \"(ip)&link-login=\" . $dol . \"(link-login-only)\\\">Continue</a></p></body></html>\")\n",
			gateEsc, gateEsc, gateEsc)
		b.WriteString("}\n")
		// Second fetch: wins over fallback when API is reachable (keeps branding in sync)
		fmt.Fprintf(&b, ":do { /tool fetch url=\"%s\" mode=http dst-path=hotspot/login.html check-certificate=no } on-error={}\n\n", loginFetch)
	} else {
		b.WriteString("# WARNING: PortalHost empty — set SYNTROPY_PUBLIC_PORTAL_BASE and re-bootstrap\n\n")
	}

	// --- 5c. Walled garden (MUST be reachable pre-auth) ---
	b.WriteString("# --- 5c. Walled garden (Gate, API, PSPs, CNA probes) ---\n")
	b.WriteString("/ip hotspot walled-garden remove [find comment~\"syntropy-\"]\n")
	b.WriteString("/ip hotspot walled-garden remove [find comment~\"paystack\"]\n")
	b.WriteString("/ip hotspot walled-garden remove [find comment~\"monnify\"]\n")
	b.WriteString("/ip hotspot walled-garden remove [find comment~\"opay\"]\n")
	b.WriteString("/ip hotspot walled-garden remove [find comment~\"cna-\"]\n")
	b.WriteString("/ip hotspot walled-garden remove [find comment~\"interswitch\"]\n")
	b.WriteString("/ip hotspot walled-garden remove [find comment~\"flutterwave\"]\n")
	b.WriteString("/ip hotspot walled-garden remove [find comment~\"remita\"]\n")
	b.WriteString(":do { /ip hotspot walled-garden ip remove [find comment~\"syntropy-\"] } on-error={}\n")
	// Always allow hotspot gateway itself (login page assets)
	fmt.Fprintf(&b, "/ip hotspot walled-garden ip add dst-address=%s comment=syntropy-hs-self\n", hsGWIP)
	if portalFQDN == "" || portalFQDN == "localhost" {
		b.WriteString("# WARNING: no public Gate host — unauthenticated clients cannot reach payment portal.\n")
	}
	for _, h := range CanonicalWalledGarden(p.PortalHost, p.APIHost) {
		writeWalledGardenEntry(&b, h.Host, h.Comment)
	}
	for i, extra := range p.ExtraWalledGarden {
		extra = hostOnlyNoPort(strings.TrimSpace(extra))
		if extra == "" || extra == "localhost" {
			continue
		}
		writeWalledGardenEntry(&b, extra, fmt.Sprintf("syntropy-extra-%d", i))
	}
	b.WriteString("\n")

	// --- 5d. Optional on-router guest radio (if no external AP yet) ---
	// With Grandstream APs, primary RF is on the AP; this is a fallback SSID on the MikroTik board.
	wifiIface := strings.TrimSpace(p.WifiIface)
	if wifiIface == "" {
		wifiIface = "wlan1"
	}
	guestSSID := strings.TrimSpace(p.GuestSSID)
	if guestSSID == "" {
		guestSSID = strings.TrimSpace(p.WifiSSID)
	}
	if guestSSID == "" {
		guestSSID = "Syntropy-Guest"
	}
	guestEsc := escapeRSC(guestSSID)
	b.WriteString("# --- 5d. Optional on-board open guest SSID (fallback if no external AP) ---\n")
	b.WriteString("# Prefer Grandstream GWN7663ELR: same SSID, bridge mode, portal OFF, cable to ether2+.\n")
	fmt.Fprintf(&b, "# Fallback SSID=%s (open) on router radio if present\n", guestEsc)
	b.WriteString(":do { /interface wireless security-profiles add name=syntropy-guest-open mode=none } on-error={}\n")
	fmt.Fprintf(&b, ":do { /interface wireless set [find default-name=%s] mode=ap-bridge ssid=\"%s\" security-profile=syntropy-guest-open disabled=no band=2ghz-b/g/n } on-error={}\n", wifiIface, guestEsc)
	fmt.Fprintf(&b, ":do { /interface wireless set [find name=%s] mode=ap-bridge ssid=\"%s\" security-profile=syntropy-guest-open disabled=no } on-error={}\n", wifiIface, guestEsc)
	fmt.Fprintf(&b, ":do { /interface bridge port add bridge=%s interface=%s comment=syntropy-hs-port } on-error={}\n", bridge, wifiIface)
	// wifi-qcom: MUST set open security explicitly (v7.13+ defaults to WPA2 if unset)
	b.WriteString(":do { /interface wifi security remove [find name=syntropy-open-sec] } on-error={}\n")
	b.WriteString(":do { /interface wifi security remove [find name=syntropy-guest-open] } on-error={}\n")
	b.WriteString(":do { /interface wifi configuration remove [find name=syntropy-guest-cfg] } on-error={}\n")
	b.WriteString(":do { /interface wifi security add name=syntropy-open-sec authentication-types=\"\" } on-error={}\n")
	fmt.Fprintf(&b, ":do { /interface wifi configuration add name=syntropy-guest-cfg ssid=\"%s\" security=syntropy-open-sec } on-error={}\n", guestEsc)
	b.WriteString(":do { /interface wifi set [find name~\"^wifi\"] configuration=syntropy-guest-cfg disabled=no } on-error={}\n")
	fmt.Fprintf(&b, ":do { /interface wifi set [find default-name=%s] configuration=syntropy-guest-cfg disabled=no } on-error={}\n", wifiIface)
	fmt.Fprintf(&b, ":do { /interface wifi set [find name=%s] configuration=syntropy-guest-cfg disabled=no } on-error={}\n", wifiIface)
	b.WriteString(":do { /interface bridge port add bridge=" + bridge + " interface=wifi1 comment=syntropy-hs-port } on-error={}\n")
	b.WriteString(":do { /interface bridge port add bridge=" + bridge + " interface=wifi2 comment=syntropy-hs-port } on-error={}\n\n")

	// --- 5e. Operator OOB management (separate from captive) ---
	mgmtPass := "Syntropy-" + sanitizeMgmtPass(p.NasIdentifier)
	if len(mgmtPass) < 12 {
		mgmtPass = "Syntropy-Mgmt1!"
	}
	passEsc := escapeRSC(mgmtPass)
	b.WriteString("# --- 5e. Management OOB (192.168.88.0/24) — not for customers ---\n")
	b.WriteString(":do { /interface bridge add name=bridge-syntropy-mgmt comment=syntropy-mgmt } on-error={}\n")
	b.WriteString("/ip address remove [find comment=syntropy-mgmt-oob]\n")
	b.WriteString("/ip address add address=192.168.88.1/24 interface=bridge-syntropy-mgmt comment=syntropy-mgmt-oob\n")
	b.WriteString(":do { /ip address add address=192.168.88.1/24 interface=bridge comment=syntropy-mgmt-oob-factory } on-error={}\n")
	b.WriteString("/ip pool remove [find name=mgmt-pool]\n")
	b.WriteString("/ip pool add name=mgmt-pool ranges=192.168.88.10-192.168.88.50\n")
	b.WriteString("/ip dhcp-server remove [find name=mgmt-dhcp]\n")
	b.WriteString("/ip dhcp-server network remove [find comment=syntropy-mgmt]\n")
	b.WriteString("/ip dhcp-server add name=mgmt-dhcp interface=bridge-syntropy-mgmt address-pool=mgmt-pool disabled=no lease-time=1h comment=syntropy-mgmt\n")
	b.WriteString("/ip dhcp-server network add address=192.168.88.0/24 gateway=192.168.88.1 dns-server=192.168.88.1,1.1.1.1 comment=syntropy-mgmt\n")
	fmt.Fprintf(&b, "# Optional: enable WPA2 mgmt SSID Syntropy-Mgmt / %s on a free radio if needed\n", passEsc)
	b.WriteString(":do { /interface list member add list=SYNTROPY-MGMT interface=bridge-syntropy-mgmt comment=syntropy-mgmt } on-error={}\n\n")

	// --- 5f. Metrics user + scheduler ---
	if strings.TrimSpace(p.ROSAPIUser) != "" && strings.TrimSpace(p.ROSAPIPass) != "" {
		u := escapeRSC(p.ROSAPIUser)
		pw := escapeRSC(p.ROSAPIPass)
		b.WriteString("# --- 5f. Edge API user (metrics over WG :8728) ---\n")
		fmt.Fprintf(&b, ":do { /user remove [find name=%s] } on-error={}\n", u)
		b.WriteString(":do { /user group add name=syntropy-edge policy=local,ssh,reboot,read,write,policy,test,winbox,password,api,!ftp } on-error={}\n")
		fmt.Fprintf(&b, "/user add name=%s password=\"%s\" group=syntropy-edge comment=syntropy-metrics\n", u, pw)
		b.WriteString("/ip service set api disabled=no\n\n")
	}
	if strings.TrimSpace(p.TelemetryURL) != "" {
		// CRITICAL: source= expects a STRING, not a { code block }. Multi-line blocks truncate
		// on some ROS v7 builds. Single-line with ; separators + \$ / \" escapes is bulletproof.
		telBase := escapeRSC(strings.TrimSpace(p.TelemetryURL))
		b.WriteString("# --- 5g. Push telemetry every 30s ---\n")
		b.WriteString(":do { /system script remove [find name=syntropy-telemetry] } on-error={}\n")
		// Emitted as: source=":local cpu ... ; :if (\$total > 0) ... ; :local base \"http://...\"; ..."
		fmt.Fprintf(&b, "/system script add name=syntropy-telemetry owner=admin policy=read,write,test,policy source=\":local cpu [/system resource get cpu-load]; :local free [/system resource get free-memory]; :local total [/system resource get total-memory]; :local mem 0; :if (\\$total > 0) do={ :set mem (100 - ((\\$free * 100) / \\$total)) }; :local base \\\"%s\\\"; :local url (\\$base . \\\"?cpu=\\\" . \\$cpu . \\\"&mem=\\\" . \\$mem); :do { /tool fetch url=\\$url mode=http check-certificate=no keep-result=no } on-error={}\"\n", telBase)
		b.WriteString(":do { /system scheduler remove [find name=syntropy-telemetry] } on-error={}\n")
		b.WriteString("/system scheduler add name=syntropy-telemetry interval=30s on-event=syntropy-telemetry start-time=startup comment=syntropy\n")
		b.WriteString(":do { /system script run syntropy-telemetry } on-error={}\n\n")
	}

	// --- 6. Identity ---
	b.WriteString("# --- 6. System identity = NAS-Identifier ---\n")
	fmt.Fprintf(&b, "/system identity set name=\"%s\"\n", p.NasIdentifier)
	fmt.Fprintf(&b, "# FreeRADIUS nas.shortname MUST equal: %s\n\n", p.NasIdentifier)

	b.WriteString("# =============================================================================\n")
	b.WriteString("# CAPTIVE PORTAL READY\n")
	b.WriteString("#\n")
	b.WriteString("# 1) Grandstream GWN7663ELR:\n")
	b.WriteString("#    - Mode: Access Point / Bridge (NOT router)\n")
	b.WriteString("#    - Captive Portal: DISABLED on the AP\n")
	b.WriteString("#    - DHCP: DISABLED on the AP\n")
	b.WriteString("#    - SSID: e.g. Syntropy-Guest (open or WPA2 — HS still intercepts HTTP)\n")
	b.WriteString("#    - Uplink Ethernet → MikroTik ether2 (or ether3–5)\n")
	b.WriteString("# 2) Phone joins that SSID → gets 10.10.0.x / DNS " + hsGWIP + "\n")
	b.WriteString("# 3) OS opens captive browser → http://" + dnsName + "/login → Gate\n")
	if portalFQDN != "" && portalFQDN != "localhost" {
		b.WriteString("# 4) Gate URL: http://" + portalFQDN + "/p/" + p.PortalSlug + "\n")
	}
	b.WriteString("# 5) Debug: /ip hotspot host print ; /ip dhcp-server lease print\n")
	b.WriteString("# Mgmt: Winbox via WG (" + peerAllowed + ") or 192.168.88.1 OOB\n")
	b.WriteString("# =============================================================================\n")
	return b.String()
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

func escapeRSC(s string) string {
	return strings.ReplaceAll(s, `"`, `\"`)
}
