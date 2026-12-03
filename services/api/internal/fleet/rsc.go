package fleet

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// BootstrapMode selects RSC profile.
type BootstrapMode string

const (
	BootstrapModeFull    BootstrapMode = "full"
	BootstrapModeVPNOnly BootstrapMode = "vpn_only"
	DefaultGuestSSID                   = "Syntropy WiFi"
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
	RadiusSrcAddress string // WG client IP without mask; emitted when RadiusOverWG
	// RadiusOverWG binds RADIUS client src-address to the tunnel IP.
	// applyTierARadius sets it when the peer address exists.
	RadiusOverWG   bool
	WGPrivateKey   string
	WGPublicKey    string
	WGEndpoint     string
	WGAllowedIP    string // local tunnel address, e.g. 10.66.0.5/32
	WGPeerAllowed  string // traffic routed via tunnel, e.g. 10.66.0.0/16 (NOT the local /32)
	WGHubPublicKey string
	// WGHubAddress is the hub's tunnel IP (subnet base + ".1", the peerip.go
	// convention). When set, the CoA firewall accept is pinned to it (RB-03).
	WGHubAddress string
	// RB-08: named router admin credential, generated once and delivered in the
	// same script as the WG key. The factory `admin` account is NOT disabled
	// here - the auto-hardening push does that once the tunnel is Online.
	AdminUser string
	AdminPass string
	// SyslogHost is the hub-side syslog target (hub tunnel IP); empty keeps
	// logs local-only (RB-07, gated on SYNTROPY_SYSLOG_ENABLE because the sink
	// must exist on the VPS before routers point at it).
	SyslogHost          string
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
	// InsecureFetch keeps legacy check-certificate=no on /tool fetch. Lab only —
	// production validates via the imported Syntropy CA (EN-01): when
	// EdgeCACertURL is set the render imports that CA first and every FQDN
	// fetch runs check-certificate=yes; without it fetches stay explicit no
	// (RouterOS default) and the render says so loudly.
	InsecureFetch bool
	// EdgeCACertURL is the https URL of the Syntropy root CA served by the API
	// (GET /pki/syntropy-root.crt). Empty = no CA configured: fetches fall back
	// to explicit check-certificate=no with a SYNTROPY warning (EN-01).
	EdgeCACertURL string
	// AntiSharing enables the tether-blocking TTL rules (desired hotspot.anti_sharing).
	AntiSharing bool
	// MacAuthPassword enables hotspot MAC auth (login-by=mac) for registered
	// devices; empty keeps MAC auth off so every device goes through the portal.
	MacAuthPassword string
	NTPPrimary      string
	DNSPrimary      string
	DNSSecondary    string
	// Optional Phase-A complete-site-kit (attach known LAN ports at bootstrap)
	HotspotDNSName string   // MikroTik hotspot profile dns-name
	BridgePorts    []string // customer-facing ports (never WAN)
	// APUplinks are Ethernet ports that already have a registered access point.
	// They are hybrid trunks (guest untagged, management VLAN tagged).
	APUplinks []string
	// MgmtPort is the out-of-band management port attached to
	// bridge-syntropy-mgmt (192.168.88.0/24). Empty = no port attached; the
	// 2026-10-05 field incident showed a portless mgmt bridge strands the
	// operator the moment the tunnel mgmt path breaks, so the caller should
	// always reserve one port for OOB.
	MgmtPort string
	// WifiCountry is the regulatory country for the wifi radio (wifi package
	// `country=`; legacy wireless `country=`). Empty defaults to Nigeria —
	// this deployment's default org country.
	WifiCountry string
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
// Hosts must be bare hostnames/FQDNs - never host:port (RouterOS dst-host rejects ports).
//
// OS captive-probe hosts (captive.apple.com, connectivitycheck.*,
// www.msftconnecttest.com, …) are intentionally omitted. Allowing them lets
// the phone think it already has internet, so the CNA never opens - that is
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
		"Safety gate: RouterOS 7 check + pre-change config export",
		"WAN DHCP client + static DNS + wait-for-lease (clean-router ready)",
		"WireGuard reverse tunnel (mgmt plane)",
		"Tunnel IP + hub peer (allowed-address=mgmt subnet)",
		"Firewall: bogon drops, syntropy rules (ordering-safe append)",
		"Hardening: side-channel planes (romon/proxy/socks/upnp/syncookies)",
		"Guest hygiene: SMTP/25 drop, DoH tls-host block, rogue-DHCP drop",
		"NTP (idempotent)",
	}
	if mode == BootstrapModeVPNOnly {
		return append(base, "System identity (NAS-Identifier)")
	}
	if mode == BootstrapModeSeed {
		return []string{
			"Safety gate: RouterOS 7 check + pre-change config export",
			"WAN DHCP client + static DNS + wait-for-lease",
			"Trust anchor: Syntropy root CA import (EN-01, when configured)",
			"WireGuard interface (device-generated keypair — no key material shipped)",
			"Enroll: single-use token + public key → per-router config (EN-14/15)",
			"WireGuard finalize from enroll response (globals)",
			"Hotspot bridge + DHCP + RFC 8910 + walled garden + firewall + hardening",
			"Credentials from enroll response (RADIUS/edge/admin/mac-auth/syslog, guarded)",
			"Factory-admin posture (OOB-gated) + rollback disarm",
		}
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

// applyTierARadius points a new render at the hub tunnel address.
// RadiusOverWG defaults true when the peer address is set, so the hotspot
// row carries src-address and both /radius rows use the hub address when it
// is known. The caller supplies the org secret; this does not read a platform secret.
func applyTierARadius(p *BootstrapParams) {
	if p == nil {
		return
	}
	peer := strings.TrimSpace(p.RadiusSrcAddress)
	if peer == "" {
		peer = strings.TrimSpace(p.WGAllowedIP)
	}
	if i := strings.IndexByte(peer, '/'); i >= 0 {
		peer = peer[:i]
	}
	if peer == "" || net.ParseIP(peer) == nil {
		return
	}
	p.RadiusSrcAddress = peer
	p.RadiusOverWG = true
	hub := strings.TrimSpace(p.WGHubAddress)
	if i := strings.IndexByte(hub, '/'); i >= 0 {
		hub = hub[:i]
	}
	if ip := net.ParseIP(hub); ip != nil && ip.To4() != nil {
		p.RadiusHost = ip.To4().String()
		// The hub only DNATs the standard ports to FreeRADIUS.
		p.RadiusAuthPort = TunnelRadiusAuthPort
		p.RadiusAcctPort = TunnelRadiusAcctPort
	}
}

// Ports the hub's tunnel DNAT forwards to FreeRADIUS (SYNTROPY_TUNNEL_RADIUS).
const (
	TunnelRadiusAuthPort = 1812
	TunnelRadiusAcctPort = 1813
)

// RenderRSC builds an idempotent RouterOS script for zero-touch import.
func RenderRSC(p BootstrapParams) string {
	applyTierARadius(&p)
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
	// RB-03: the hub's tunnel IP (peerip.go reserves .1 for the hub). When the
	// caller supplies a valid address, the CoA firewall accept is pinned to it.
	hubAddr := strings.TrimSpace(p.WGHubAddress)
	if hubAddr != "" && !isV4AddrOrCIDR(hubAddr) {
		hubAddr = ""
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
	hsNet, hsGWIP := splitCIDR(hsGW)
	_ = hsGWIP
	apiFQDN := hostOnlyNoPort(p.APIHost)
	portalFQDN := hostOnlyNoPort(p.PortalHost)
	dnsName := strings.TrimSpace(p.HotspotDNSName)
	if dnsName == "" {
		dnsName = DefaultHotspotDNSName
	}

	// An explicit port list wins. With none, every ether except the WAN and the
	// OOB management port joins the hotspot so a cable shows the captive portal.
	safePorts := filterBridgePorts(p.BridgePorts, wan)
	mgmtPort := strings.TrimSpace(p.MgmtPort)
	if mgmtPort == wan || strings.ContainsAny(mgmtPort, " \t\n\";\\") {
		mgmtPort = ""
	}
	if len(safePorts) == 0 {
		safePorts = defaultCustomerPorts(wan, mgmtPort)
	}
	wifiCountry := strings.TrimSpace(p.WifiCountry)
	if wifiCountry == "" {
		wifiCountry = "Nigeria" // deployment default org country (NG)
	}
	// EN-01: fetches validate against the imported Syntropy CA only when the
	// caller configured one (EdgeCACertURL); otherwise fetches stay explicit
	// check-certificate=no and the render says so loudly.
	caTrusted := strings.TrimSpace(p.EdgeCACertURL) != ""
	// Hoisted so the Wi-Fi section and the install footer (EN-04) agree on the
	// radio name.
	wifiIface := strings.TrimSpace(p.WifiIface)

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
	fmt.Fprintf(&b, "# Syntropy bootstrap v10.2 - RouterOS 7+ (%s Profile)\n", mode)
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
	if len(safePorts) > 0 {
		fmt.Fprintf(&b, "#   1) Customer LAN/AP uplinks: %s attach to bridge %s automatically\n", strings.Join(safePorts, ", "), bridge)
	} else {
		fmt.Fprintf(&b, "#   1) Attach customer LAN/WLAN to bridge %s (no bridge ports were configured)\n", bridge)
	}
	b.WriteString("#   2) Confirm WireGuard last-handshake in Syntropy Admin → Sites\n")
	b.WriteString("# PORTS USED:\n")
	fmt.Fprintf(&b, "#   OUT UDP %s → %s (WireGuard hub)\n", wgPort, wgHost)
	fmt.Fprintf(&b, "#   OUT UDP %d/%d → %s (FreeRADIUS)\n", authPort, acctPort, p.RadiusHost)
	b.WriteString("#   IN  UDP 3799 (RADIUS CoA/DM) on WG only\n")
	b.WriteString("#   IN  UDP 53 / 67 on Hotspot bridge (DNS + DHCP)\n")
	b.WriteString("#   MGMT TCP 22/8291/8728 allowed from WG + local OOB only\n")
	b.WriteString("# Terminal output: one clean SYNTROPY: line per step. The import below runs\n")
	b.WriteString("# with verbose=no so executed commands are NOT echoed over it - re-import\n")
	b.WriteString("# with verbose=yes only to debug a failure. The device log keeps SYNTROPY\n")
	b.WriteString("# milestones, warnings and errors:\n")
	b.WriteString("#   /log print where message~\"SYNTROPY\"\n\n")

	writeMilestone(&b, "Starting Syntropy bootstrap - configuring router...")

	// --- Safety gate: runs before any change; aborts the import on unsupported RouterOS ---
	b.WriteString("# --- Safety: RouterOS 7 required; config snapshot taken before any change ---\n")
	// Device-verified (L009UiGS, ROS 7.24.4, 2026-10-04): under /import each
	// line runs as its own job, so a :local on one line is NOT visible to the
	// next - the old two-line gate saw an empty version and aborted every
	// import. Read the version inline; nothing crosses a line boundary.
	b.WriteString(":if ([:pick [/system resource get version] 0 1] != \"7\") do={\n")
	b.WriteString("  :put \"SYNTROPY: requires RouterOS 7.x - aborting, nothing was changed. (see log for the found version)\"\n")
	b.WriteString("  :log error (\"SYNTROPY: bootstrap requires RouterOS 7.x, found \" . [/system resource get version] . \" - aborted\")\n")
	b.WriteString("  :error \"SYNTROPY: requires RouterOS 7.x\"\n")
	b.WriteString("}\n")
	b.WriteString(":do { /export compact file=pre-syntropy } on-error={ :log warning \"SYNTROPY: pre-change export failed (flash full?) - continuing without a snapshot\" }\n")
	// EN-06: the OOB lifeline flag. Set true only if the mgmt-bridge port
	// attach succeeds (step 2c); the factory-admin posture block at the end of
	// the import refuses to disable `admin` unless this is true.
	b.WriteString(":global synMgmtPortOK\n")
	b.WriteString(":set synMgmtPortOK false\n\n")

	// --- 0. WAN + DNS first (clean board has no lease/resolvers; WG endpoint may be a hostname) ---
	b.WriteString("# --- 0. WAN connectivity + DNS (clean router; before WireGuard) ---\n")
	fmt.Fprintf(&b, "# Assumes %s is the uplink. Adjust WANInterface if your board differs.\n", wan)
	writeStep(&b, "[1/10] Configuring WAN interface ("+wan+") and DNS servers ("+dns1+", "+dns2+")")
	b.WriteString(":do { /interface list add name=WAN comment=syntropy-wan } on-error={}\n")
	fmt.Fprintf(&b, ":do { /interface list member add list=WAN interface=%s comment=syntropy-wan } on-error={}\n", wan)
	b.WriteString(":do { /interface list add name=LAN comment=syntropy-lan } on-error={}\n")
	// MGMT list exists from the start: the OOB port joins it in step 2c, the
	// tunnel joins it in the firewall step, and hardening scopes mac-server +
	// discovery to it.
	b.WriteString(":do { /interface list add name=MGMT comment=syntropy-mgmt-list } on-error={}\n")
	resolveHost := wgHost
	if net.ParseIP(wgHost) != nil {
		resolveHost = "one.one.one.one"
	}
	writeCleanRouterWANAndDNS(&b, wan, dns1, dns2, resolveHost)

	// --- 0b. Trust anchor (EN-01): import the Syntropy root CA before the first
	// validated fetch. The CA download itself is trust-on-first-use over TLS
	// with no local root yet; everything AFTER it validates against this CA.
	caURL := strings.TrimSpace(p.EdgeCACertURL)
	if caURL != "" {
		b.WriteString("# --- 0b. Trust anchor: import the Syntropy root CA (EN-01) ---\n")
		b.WriteString(":do { /tool fetch url=\"" + caURL + "\" mode=https check-certificate=no dst-path=\"syntropy-root.crt\" } on-error={ :log error \"SYNTROPY: CA download failed - HTTPS fetches stay unvalidated\" }\n")
		b.WriteString(":do { /certificate import file-name=syntropy-root.crt name=syntropy-ca passphrase=\"\" } on-error={ :log error \"SYNTROPY: CA import failed - HTTPS fetches stay unvalidated\" }\n")
		b.WriteString(":if ([:len [/certificate find where name=syntropy-ca]] = 0) do={ :log warning \"SYNTROPY: syntropy-ca absent after import - check /certificate print\" }\n\n")
	}

	// --- 1. WireGuard (absolute paths; no menu context switch) ---
	hubPub := strings.TrimSpace(p.WGHubPublicKey)
	if hubPub == "" || hubPub == "LAB_HUB_PUBLIC_KEY" || hubPub == "HUB_PUBLIC_KEY_CONFIGURE_ME" {
		hubPub = "INVALID_SET_SYNTROPY_WG_HUB_PUBLIC_KEY"
	}
	writeStep(&b, "[2/10] Configuring WireGuard management tunnel (wg-syntropy)")
	b.WriteString("# --- 1. WireGuard management tunnel ---\n")
	if p.IncludeSecrets && strings.TrimSpace(p.WGPrivateKey) != "" {
		b.WriteString(":do { /interface wireguard remove [find name=wg-syntropy] } on-error={}\n")
		b.WriteString("/interface wireguard add listen-port=13231 mtu=1420 name=wg-syntropy comment=syntropy-mgmt\n")
		fmt.Fprintf(&b, "/interface wireguard set [find name=wg-syntropy] private-key=\"%s\"\n", p.WGPrivateKey)
		b.WriteString(":do { /ip address remove [find interface=wg-syntropy comment=syntropy-mgmt] } on-error={}\n")
		fmt.Fprintf(&b, "/ip address add address=%s interface=wg-syntropy comment=syntropy-mgmt\n", wgLocal)
		b.WriteString(":do { /interface wireguard peers remove [find interface=wg-syntropy comment=syntropy-hub] } on-error={}\n")
		fmt.Fprintf(&b, "/interface wireguard peers add allowed-address=%s endpoint-address=%s endpoint-port=%s interface=wg-syntropy \\\n",
			peerAllowed, wgHost, wgPort)
		fmt.Fprintf(&b, "    public-key=\"%s\" persistent-keepalive=%ds comment=syntropy-hub\n", hubPub, ka)
		b.WriteString(":do { /ip route remove [find comment=syntropy-mgmt-route] } on-error={}\n")
		fmt.Fprintf(&b, ":do { /ip route add dst-address=%s gateway=wg-syntropy distance=1 comment=syntropy-mgmt-route } on-error={}\n\n", peerAllowed)
	} else {
		// EN-02 (audit SYN-01/02): a re-export for an already-managed router
		// must NOT touch the WG interface — re-adding it without the private
		// key (which is never stored) orphans the tunnel. The hub holds the
		// router's enrolled public key; only Rotate re-issues key material.
		b.WriteString("# WireGuard section skipped: this router already holds its keypair\n")
		b.WriteString("# (delivered on first bootstrap; the private key is never stored, so re-importing without it would orphan the tunnel).\n")
		b.WriteString("# Use Rotate keys to re-issue key material.\n\n")
	}

	if mode == BootstrapModeVPNOnly {
		// HP-07: the base hardening (firewall without hotspot-bridge rules - that
		// bridge does not exist in this profile - plus services and NTP) applies
		// to vpn_only boards too; a factory defconf firewall would block WG.
		writeBaseFirewall(&b, firewallArgs{wan: wan, localMgmt: localMgmt, wgPort: wgPort, hubAddr: hubAddr})
		writeServiceHardening(&b)
		writeNTPClient(&b, ntp)
		writeRouterAdmin(&b, p)
		writeRemoteSyslog(&b, p)
		fmt.Fprintf(&b, "/system identity set name=\"%s\"\n", escapeRSC(p.NasIdentifier))
		writeAdminPosture(&b, p, "") // vpn_only: no OOB port attach in this profile
		b.WriteString(":do { /system scheduler remove [find name=syntropy-rollback] } on-error={}\n")
		writeMilestone(&b, "VPN-only profile complete - confirm WireGuard last-handshake in Admin")
		b.WriteString("# VPN-only profile complete.\n")
		return b.String()
	}

	// --- 2. Customer Hotspot bridge + Gateway IP + DHCP ---
	writeStep(&b, "[3/10] Setting up Hotspot bridge ("+bridge+"), gateway IP ("+hsGW+"), and DHCP pool")
	writeHotspotBridgeAndDHCP(&b, bridge, hsGW, hsPool)

	// RFC 8910 option 114 (device-verified: keep the explicit port, like the
	// template fetch - the phone's CNA fetches this URL verbatim). Installed
	// per DHCP lease, not per network — behind the hotspot masquerade a bare
	// network-level URI cannot be attributed to a device and the RFC 8908
	// state endpoint would answer captive:true forever.
	capportHost := portalFQDN
	if strings.Count(p.PortalHost, ":") == 1 && hostOnlyNoPort(p.PortalHost) == portalFQDN {
		capportHost = p.PortalHost
	}
	writeCapportLease(&b, capportHost, p.PortalSlug)

	// Static DNS record for Hotspot login DNS name
	if dnsName != "" {
		b.WriteString("# Static DNS record for Hotspot login DNS name\n")
		fmt.Fprintf(&b, ":do { /ip dns static remove [find name=%s] } on-error={}\n", escapeRSC(dnsName))
		fmt.Fprintf(&b, "/ip dns static add name=%s address=%s comment=syntropy-hotspot-dns\n\n", escapeRSC(dnsName), hsGWIP)
	}

	// AP / customer LAN ports on bridge (never WAN)
	writeStep(&b, "[4/10] Attaching customer LAN & AP uplink ports to Hotspot bridge")
	b.WriteString("# --- 2b. Bridge ports: customer LAN + AP uplinks (Grandstream etc.) ---\n")
	writeCustomerBridgePorts(&b, safePorts, p.APUplinks)
	writeBridgeVLANTable(&b, safePorts, p.APUplinks)

	// Management OOB (192.168.88.0/24)
	writeStep(&b, "Configuring management OOB (192.168.88.0/24)")
	writeMgmtOOB(&b, mgmtPort)

	// --- 3. FreeRADIUS client & incoming CoA ---
	writeStep(&b, "[5/10] Configuring FreeRADIUS AAA client & incoming CoA on UDP 3799")
	b.WriteString("# --- 3. FreeRADIUS client & incoming CoA ---\n")
	// BlastRADIUS (CVE-2024-3596): until every NAS runs RouterOS >= 7.15 the
	// platform stays in the documented compat mode (server-side
	// require_message_authenticator=no, isolation via radcheck
	// NAS-Identifier). On 7.15+ set the RADIUS client's "Require Message
	// Auth" to yes and the matching flag server-side.
	b.WriteString("# BlastRADIUS note: RouterOS >= 7.15 supports \"Require Message Auth\" on the\n")
	b.WriteString("# RADIUS client - enable it (and server-side require_message_authenticator=yes)\n")
	b.WriteString("# once no pre-7.15 device remains on the platform. See docs/research/2026-10-08-radius-aaa-accounting.md\n")
	b.WriteString(":do { /radius remove [find comment~\"syntropy\"] } on-error={}\n")
	radSrc := ""
	if p.RadiusOverWG && strings.TrimSpace(p.RadiusSrcAddress) != "" {
		radSrc = fmt.Sprintf(" src-address=%s", strings.TrimSpace(p.RadiusSrcAddress))
	}
	fmt.Fprintf(&b, "/radius add service=hotspot,ppp address=\"%s\" secret=\"%s\" authentication-port=%d accounting-port=%d timeout=3s%s comment=syntropy-radius\n",
		escapeRSC(p.RadiusHost), escapeRSC(p.RadiusSecret), authPort, acctPort, radSrc)
	// RouterOS answers CoA only from an address listed in /radius. Auth stays on
	// RadiusHost. service=login is not used by the hotspot, so this entry does
	// not add a second authentication server.
	if hubAddr != "" && strings.TrimSpace(p.RadiusSecret) != "" {
		fmt.Fprintf(&b, "/radius add service=login address=\"%s\" secret=\"%s\" timeout=1s comment=syntropy-coa-source\n",
			escapeRSC(strings.Split(hubAddr, "/")[0]), escapeRSC(p.RadiusSecret))
	}
	b.WriteString("/radius incoming set accept=yes port=3799\n\n")

	// --- 4. Hotspot profile + server ---
	writeStep(&b, "[6/10] Configuring MikroTik Hotspot server with RADIUS authentication")
	b.WriteString("# --- 4. Hotspot profile + server ---\n")
	b.WriteString(":do { /ip hotspot profile remove [find name=syntropy-profile] } on-error={}\n")
	// PAP FIRST - device-verified (L009UiGS, 2026-10-05): with mac listed
	// first, RouterOS consumed every login (including credential-bearing
	// portal handoffs) as a MAC-auth attempt and the voucher login never
	// reached RADIUS. PAP first processes ?username=&password= logins; MAC
	// auth still runs for registered headless devices (HP-16).
	loginBy := "http-pap,mac,cookie,mac-cookie"
	macAuth := ""
	if strings.TrimSpace(p.MacAuthPassword) != "" {
		// HP-16: registered devices (POS/TV/CCTV) MAC-auth through RADIUS; every
		// other MAC is Access-Rejected and falls through to the portal flow.
		loginBy = "http-pap,mac,cookie,mac-cookie"
		macAuth = fmt.Sprintf(" \\\n    mac-auth-password=\"%s\"", escapeRSC(p.MacAuthPassword))
	}
	fmt.Fprintf(&b, "/ip hotspot profile add name=syntropy-profile use-radius=yes nas-port-type=wireless-802.11 \\\n")
	// RB-15: 60 s interim is intentional, not aggressive - acctsync.CloseStale
	// (4-minute ghost sweep) and the FreeRADIUS simul_count_query (90-second
	// live window) both depend on it. Profile matches the RADIUS attribute so
	// the two can never disagree.
	fmt.Fprintf(&b, "    radius-accounting=yes radius-interim-update=received \\\n")
	fmt.Fprintf(&b, "    login-by=%s \\\n", loginBy)
	fmt.Fprintf(&b, "    http-cookie-lifetime=1d html-directory=hotspot%s \\\n", macAuth)
	fmt.Fprintf(&b, "    hotspot-address=%s dns-name=%s\n", hsGWIP, escapeRSC(dnsName))
	b.WriteString(":do { /ip hotspot remove [find name=hs-syntropy] } on-error={}\n")
	fmt.Fprintf(&b, "/ip hotspot add name=hs-syntropy interface=%s profile=syntropy-profile address-pool=hs-pool disabled=no idle-timeout=5m keepalive-timeout=none\n", GuestVLANName)
	WriteSingleDeviceEnforcement(&b, GuestVLANName, p.AntiSharing)

	// HP-15: per-tier hotspot user profiles so the Mikrotik-Group reply always
	// names an existing profile - router-side shared-users limit survives even
	// when RADIUS is unreachable (defense in depth for N-user vouchers).
	// The set must match radiuswriter/attrs.go exactly: it emits
	// syntropy-<N>dev for every N in 1..10, so a sparse list (this once skipped
	// 1, 7 and 9 - MT-04) names profiles that do not exist. 1dev is created or
	// tuned by the single-device block above; re-adding it here is harmless.
	for n := 1; n <= 10; n++ {
		// add creates a missing tier; set tunes one an older bootstrap made.
		tier := fmt.Sprintf("shared-users=%d transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=%s", n, MacCookieTimeout)
		fmt.Fprintf(&b, ":do { /ip hotspot user profile add name=syntropy-%ddev %s } on-error={}\n", n, tier)
		fmt.Fprintf(&b, ":do { /ip hotspot user profile set [find name=syntropy-%ddev] %s } on-error={}\n", n, tier)
	}

	// --- 5. Fetch Captive Portal HTML Templates ---
	// Device-verified bench lesson (2026-10-05): the template fetch must keep
	// an explicit port (http://192.168.88.50:8088/...) - a stripped raw-IP
	// base fetches port 80 where nothing listens and the custom login page
	// silently never lands.
	htmlFetchHost := portalFQDN
	if strings.Count(p.PortalHost, ":") == 1 && hostOnlyNoPort(p.PortalHost) == portalFQDN {
		htmlFetchHost = p.PortalHost
	}
	writeHotspotHTMLFetch(&b, htmlFetchHost, p.PortalSlug, caTrusted && !p.InsecureFetch)

	// --- 6. Walled Garden allowlist ---
	writeStep(&b, "[7/10] Configuring Walled Garden allowlist for Gate portal & payment providers")
	b.WriteString("# --- 6. Walled Garden allowlist (Gate, API, Payment Providers) ---\n")
	b.WriteString(":do { /ip hotspot walled-garden remove [find comment~\"syntropy\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden remove [find comment~\"paystack\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden remove [find comment~\"monnify\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden remove [find comment~\"opay\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden ip remove [find comment~\"syntropy\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden ip remove [find comment~\"paystack\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden ip remove [find comment~\"monnify\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden ip remove [find comment~\"opay\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden ip remove [find comment~\"extra-allow\"] } on-error={}\n")
	for _, entry := range CanonicalWalledGarden(p.PortalHost, p.APIHost) {
		writeWalledGardenEntry(&b, entry.Host, entry.Comment)
	}
	for _, extra := range p.ExtraWalledGarden {
		writeWalledGardenEntry(&b, extra, "extra-allow")
	}
	b.WriteString("\n")

	// --- 7. Firewall filter rules & NAT ---
	writeStep(&b, "[8/10] Applying firewall filter rules and NAT masquerade")
	writeBaseFirewall(&b, firewallArgs{wan: wan, localMgmt: localMgmt, bridge: GuestVLANName, guestNet: hsNet, wgPort: wgPort, hubAddr: hubAddr, hotspotLayout: true})
	b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall nat add chain=srcnat action=masquerade out-interface=%s comment=syntropy-nat`, wan)))
	b.WriteString(fwAdd(`/ip firewall nat add chain=srcnat action=masquerade out-interface=wg-syntropy comment=syntropy-nat-wg`))
	b.WriteString("\n")

	// --- 8. Services hardening (always on) ---
	writeServiceHardening(&b)

	// --- 9. NTP Client ---
	writeNTPClient(&b, ntp)

	// --- 10. Optional on-router Wi-Fi radio ---
	if p.WifiEnabled {
		guestSSID := strings.TrimSpace(p.GuestSSID)
		if guestSSID == "" {
			guestSSID = strings.TrimSpace(p.WifiSSID)
		}
		if guestSSID == "" {
			guestSSID = DefaultGuestSSID
		}
		writeOnboardWifi(&b, bridge, wifiIface, guestSSID, wifiCountry)
	} else {
		b.WriteString("# --- 10. Wi-Fi radio left untouched (not enabled for this site) ---\n\n")
	}

	// --- 11. Edge API user ---
	if strings.TrimSpace(p.ROSAPIUser) != "" && strings.TrimSpace(p.ROSAPIPass) != "" {
		u := escapeRSC(p.ROSAPIUser)
		pw := escapeRSC(p.ROSAPIPass)
		writeStep(&b, "Edge API user for metrics/config push")
		b.WriteString("# --- 11. Edge API user (config push + metrics over WG :8728) ---\n")
		fmt.Fprintf(&b, ":do { /user remove [find name=%s] } on-error={}\n", u)
		b.WriteString(":do { /user group add name=syntropy-edge policy=read,write,api,test,reboot,!local,!telnet,!ssh,!ftp,!password,!web } on-error={}\n")
		fmt.Fprintf(&b, ":do { /user add name=%s password=\"%s\" group=syntropy-edge comment=syntropy-metrics } on-error={\n", u, pw)
		fmt.Fprintf(&b, "  :do { /user set [find name=%s] password=\"%s\" } on-error={}\n", u, pw)
		b.WriteString("}\n")
		// (api service enable lives in writeServiceHardening - no duplicate here)
		b.WriteString("\n")
	}

	// --- 11b. Named router admin (RB-08) ---
	writeRouterAdmin(&b, p)

	// --- 11c. Remote syslog over the management tunnel (RB-07) ---
	writeRemoteSyslog(&b, p)

	// --- 12. Telemetry scheduler (RB-01/02/13: one shared script body with
	// MetricsEnableRSC so the two emitters can never drift again) ---
	if strings.TrimSpace(p.TelemetryURL) != "" {
		telBase := strings.TrimSpace(p.TelemetryURL)
		certCheck := fetchCertCheck(telBase, p.InsecureFetch, caTrusted)
		b.WriteString("# --- 12. Push telemetry every 60s (POST JSON; EN-10) ---\n")
		b.WriteString(":do { /system script remove [find name=syntropy-telemetry] } on-error={}\n")
		fmt.Fprintf(&b, "/system script add name=syntropy-telemetry owner=admin policy=read,write,test,ftp source=\"%s\"\n", telemetryScriptSource(telBase, certCheck))
		b.WriteString(":do { /system scheduler remove [find name=syntropy-telemetry] } on-error={}\n")
		b.WriteString("/system scheduler add name=syntropy-telemetry interval=60s on-event=syntropy-telemetry start-time=startup comment=syntropy\n")
		b.WriteString(":do { /system script run syntropy-telemetry } on-error={}\n\n")
	}

	// --- 13. Identity ---
	writeStep(&b, "[10/10] Setting system identity ("+p.NasIdentifier+") & finalizing")
	b.WriteString("# --- 13. System identity = NAS-Identifier ---\n")
	fmt.Fprintf(&b, "/system identity set name=\"%s\"\n", escapeRSC(p.NasIdentifier))
	fmt.Fprintf(&b, "# FreeRADIUS nas.shortname MUST equal: %s\n\n", p.NasIdentifier)

	// --- 14. Factory admin posture (EN-06) ---
	writeAdminPosture(&b, p, mgmtPort)

	// --- 15. VLAN filtering, then disarm. Filtering is last so a half-import
	// still has the rollback armed by the address move.
	writeVLANFiltering(&b)
	b.WriteString("# --- 15. Import complete - disarm the rollback timer ---\n")
	b.WriteString(":do { /system scheduler remove [find name=syntropy-rollback] } on-error={}\n")
	b.WriteString(":put \"SYNTROPY: rollback timer disarmed - import complete\"\n\n")

	writeMilestone(&b, "bootstrap complete - Syntropy Captive Portal is fully configured and ready!")
	// EN-04: the install footer is generated from the SAME parameters as the
	// bridge-port section, so it can never contradict the script (audit
	// SYN-08: the old static text told installers to plug APs into ether2,
	// which is the OOB management port).
	b.WriteString("# =============================================================================\n")
	b.WriteString("# HOTSPOT CAPTIVE PORTAL READY\n")
	b.WriteString("#\n")
	b.WriteString("# 1) Access Points / customer LAN:\n")
	b.WriteString("#    - AP mode: bridge. AP DHCP server and NAT off.\n")
	b.WriteString("#    - AP management VLAN 88 (DHCP client). Guest SSID untagged (VLAN 100).\n")
	fmt.Fprintf(&b, "#    - The router reserves 10.88.0.10-10.88.0.250 on %s for those APs.\n", APVLANName)
	if len(safePorts) > 0 {
		fmt.Fprintf(&b, "#    - AP/customer uplinks plug into: %s (members of hotspot bridge %s)\n",
			strings.Join(safePorts, ", "), bridge)
	} else {
		fmt.Fprintf(&b, "#    - No hotspot bridge ports configured yet - attach uplinks with:\n")
		fmt.Fprintf(&b, "#      /interface bridge port add bridge=%s interface=<port> comment=syntropy-hs-port\n", bridge)
	}
	if p.WifiEnabled {
		radio := wifiIface
		if radio == "" {
			radio = "wifi1 or wlan1"
		}
		fmt.Fprintf(&b, "#    - On-board radio (%s) broadcasts \"%s\" and joins %s\n", radio, escapeRSC(guestSSIDForFooter(p)), bridge)
	}
	if mgmtPort != "" {
		fmt.Fprintf(&b, "#    - %s is OOB management (192.168.88.1) - NEVER a customer/AP port\n", mgmtPort)
	} else {
		b.WriteString("#    - No OOB port reserved: manage via the WG tunnel or attach a mgmt port\n")
	}
	fmt.Fprintf(&b, "# 2) Devices join Wi-Fi → get %s / DNS %s → redirected to Gate captive portal\n", hsNet, hsGWIP)
	b.WriteString("# 3) Debug (see docs/ops/router-debug-runbook.md):\n")
	b.WriteString("#    /interface wireguard peers print            <- tunnel: last-handshake, rx/tx\n")
	b.WriteString("#    /ip route print where comment~\"syntropy\"    <- mgmt route via tunnel\n")
	b.WriteString("#    /ip hotspot active print ; /ip hotspot host print\n")
	b.WriteString("#    /radius monitor [find comment=\"syntropy-radius\"]   <- NOT index 0 (RB-17)\n")
	b.WriteString("#    /log print follow where message~\"SYNTROPY\"\n")
	fmt.Fprintf(&b, "# Mgmt: Winbox via WG (%s) or 192.168.88.1 OOB\n", peerAllowed)
	b.WriteString("# =============================================================================\n")
	return b.String()
}

// guestSSIDForFooter resolves the SSID the footer prints (same defaults as the
// Wi-Fi section: GuestSSID → WifiSSID → DefaultGuestSSID).
func guestSSIDForFooter(p BootstrapParams) string {
	s := strings.TrimSpace(p.GuestSSID)
	if s == "" {
		s = strings.TrimSpace(p.WifiSSID)
	}
	if s == "" {
		s = DefaultGuestSSID
	}
	return s
}

// defaultCustomerPorts is every onboard Ethernet port except the WAN uplink
// and the out-of-band management port. Missing names on a smaller board are
// ignored at import time. sfp1 is included the same way.
func defaultCustomerPorts(wan, mgmt string) []string {
	skip := map[string]bool{}
	if w := strings.TrimSpace(wan); w != "" {
		skip[w] = true
	}
	if m := strings.TrimSpace(mgmt); m != "" {
		skip[m] = true
	}
	var out []string
	for i := 1; i <= 8; i++ {
		n := fmt.Sprintf("ether%d", i)
		if !skip[n] {
			out = append(out, n)
		}
	}
	if !skip["sfp1"] {
		out = append(out, "sfp1")
	}
	return out
}

// radioCandidates is the one onboard radio the bootstrap may configure.
// The requested name wins when it exists; ax boards (L009, hAP ax) call the
// radio wifi1, older boards call it wlan1. Only the first match is used.
func radioCandidates(requested string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] || strings.ContainsAny(s, " \t\n\";\\$") {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	add(requested)
	for _, s := range []string{"wifi1", "wlan1", "wifi2", "wlan2"} {
		add(s)
	}
	return out
}

// writeOnboardWifi brings up one open SSID and adds that radio to the hotspot
// bridge. A missing wlan1 used to skip the whole section, which left ax radios
// disabled and the hotspot with nothing to serve.
func writeOnboardWifi(b *strings.Builder, bridge, requested, ssid, country string) {
	ssid = escapeRSC(ssid)
	country = escapeRSC(country)
	names := radioCandidates(requested)
	b.WriteString("# --- On-board open Wi-Fi. One radio only: the requested name, then wifi1/wlan1. ---\n")
	b.WriteString(":global synRadio \"\"\n")
	for _, name := range names {
		esc := escapeRSC(name)
		fmt.Fprintf(b, ":if ([:len $synRadio] = 0 && [:len [/interface find name=\"%s\"]] > 0) do={ :global synRadio; :set synRadio \"%s\" }\n", esc, esc)
	}
	b.WriteString(":if ([:len $synRadio] = 0) do={ :log warning \"SYNTROPY: no onboard radio (wifi1/wlan1) - Wi-Fi not started\" } else={\n")
	b.WriteString("  :global synRadio\n")
	b.WriteString("  :do { [:parse \"/interface wifi security remove [find name=syntropy-guest-open]\"] } on-error={}\n")
	b.WriteString("  :do { [:parse \"/interface wifi configuration remove [find name=syntropy-guest-cfg]\"] } on-error={}\n")
	fmt.Fprintf(b, "  :do { [:parse \"/interface wifi security add name=syntropy-guest-open authentication-types=\\\"\\\" disable-pmkid=no\"] } on-error={ :log error \"SYNTROPY: wifi security profile add failed\" }\n")
	// mode=ap is required on the wifi package. channel.band=2ghz-ax is ax-only,
	// so a board that rejects it gets the minimal configuration instead.
	fmt.Fprintf(b, "  :do { [:parse \"/interface wifi configuration add name=syntropy-guest-cfg ssid=\\\"%s\\\" country=\\\"%s\\\" security=syntropy-guest-open mode=ap channel.band=2ghz-ax channel.width=20mhz channel.frequency=2437\"] } on-error={}\n", ssid, country)
	b.WriteString("  :if ([:len [/interface wifi configuration find name=syntropy-guest-cfg]] = 0) do={\n")
	fmt.Fprintf(b, "    :do { [:parse \"/interface wifi configuration add name=syntropy-guest-cfg ssid=\\\"%s\\\" country=\\\"%s\\\" security=syntropy-guest-open mode=ap\"] } on-error={ :log error \"SYNTROPY: wifi configuration add failed\" }\n", ssid, country)
	b.WriteString("  }\n")
	b.WriteString("  :if ([:len [/interface wifi find name=$synRadio]] > 0) do={\n")
	b.WriteString("    :do { /interface wifi set [find name=$synRadio] disabled=yes } on-error={}\n")
	b.WriteString("    :do { /interface wifi set [find name=$synRadio] configuration=syntropy-guest-cfg disabled=no comment=syntropy-guest-ap } on-error={ :log error \"SYNTROPY: wifi radio configure failed\" }\n")
	fmt.Fprintf(b, "    :do { /interface bridge port add bridge=%s interface=$synRadio pvid=%d frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port } on-error={ :log error \"SYNTROPY: wifi bridge port add failed\" }\n", bridge, GuestVLANID)
	b.WriteString("    :do { /interface bridge vlan set [find comment=syntropy-vlan-100] untagged=([/interface bridge vlan get [find comment=syntropy-vlan-100] untagged],$synRadio) } on-error={ :log error \"SYNTROPY: guest VLAN radio member failed\" }\n")
	b.WriteString("  } else={\n")
	b.WriteString("    :do { [:parse \"/interface wireless security-profiles remove [find name=syntropy-guest-open]\"] } on-error={}\n")
	b.WriteString("    :do { [:parse \"/interface wireless security-profiles add name=syntropy-guest-open mode=none\"] } on-error={}\n")
	// The legacy wireless menu is absent on wifi-package boards (e.g. L009 on
	// 7.21.x); a bare /interface wireless command there is a parse error that
	// aborts the whole import, so it must only ever appear inside :parse.
	fmt.Fprintf(b, "    :do { [:parse \"/interface wireless set [find default-name=$synRadio] mode=ap-bridge ssid=\\\"%s\\\" security-profile=syntropy-guest-open country=\\\"%s\\\" disabled=no band=2ghz-b/g/n\"] } on-error={}\n", ssid, country)
	fmt.Fprintf(b, "    :do { [:parse \"/interface wireless set [find name=$synRadio] mode=ap-bridge ssid=\\\"%s\\\" security-profile=syntropy-guest-open disabled=no\"] } on-error={}\n", ssid)
	fmt.Fprintf(b, "    :do { /interface bridge port add bridge=%s interface=$synRadio pvid=%d frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port } on-error={ :log error \"SYNTROPY: wifi bridge port add failed\" }\n", bridge, GuestVLANID)
	b.WriteString("    :do { /interface bridge vlan set [find comment=syntropy-vlan-100] untagged=([/interface bridge vlan get [find comment=syntropy-vlan-100] untagged],$synRadio) } on-error={ :log error \"SYNTROPY: guest VLAN radio member failed\" }\n")
	b.WriteString("  }\n")
	b.WriteString("  :put (\"SYNTROPY: Wi-Fi \" . $synRadio . \" is up on the hotspot\")\n")
	b.WriteString("}\n\n")
}

// writeHotspotBridgeAndDHCP is the shared hotspot bridge/gateway/DHCP section
// (bootstrap render and seed render must never drift on this RB-11-scoped
// cleanup + provisioning block).
func writeHotspotBridgeAndDHCP(b *strings.Builder, bridge, hsGW, hsPool string) {
	hsNet, hsGWIP := splitCIDR(hsGW)
	b.WriteString("# --- 2. Hotspot bridge, gateway IP, DHCP (AP uplink ports) ---\n")
	b.WriteString("# Clean factory DHCP/hotspot that would steal the customer LAN.\n")
	b.WriteString("# RB-11: removals are scoped to Syntropy-owned entries - config the script\n")
	b.WriteString("# did not create is logged and left in place, never destroyed.\n")
	b.WriteString(":do { /ip hotspot remove [find where name=\"hs-syntropy\" or comment~\"syntropy\"] } on-error={}\n")
	b.WriteString(":if ([:len [/ip hotspot find where name!=\"hs-syntropy\"]] > 0) do={ :log warning \"SYNTROPY: pre-existing hotspot server(s) left in place - review /ip hotspot print\" }\n")
	b.WriteString(":do { /ip dhcp-server remove [find name=hs-dhcp] } on-error={}\n")
	b.WriteString(":if ([:len [/ip dhcp-server find where name!=\"hs-dhcp\"]] > 0) do={ :log warning \"SYNTROPY: pre-existing DHCP server(s) left in place - review /ip dhcp-server print\" }\n")
	b.WriteString(":do { /ip dhcp-server network remove [find comment=syntropy-lan] } on-error={}\n")
	b.WriteString(":do { /ip dhcp-server network remove [find comment=syntropy-hs] } on-error={}\n")
	b.WriteString(":do { /ip pool remove [find name=hs-pool] } on-error={}\n")
	// Do not delete the bridge. RouterOS stores address, DHCP, and firewall
	// targets by interface id; removing the bridge leaves those rows on a
	// dead id (invalid gateway, no DHCP, hotspot invalid) while a new bridge
	// with the same name has no address. Create it once, then only retune it.
	// proxy-arp is the MikroTik captive-portal gateway mode.
	// The bridge is only the switch. proxy-arp belongs on the guest VLAN, which
	// is the hotspot interface. arp=enabled here avoids two proxy-arp gateways.
	fmt.Fprintf(b, ":if ([:len [/interface bridge find name=%s]] = 0) do={ /interface bridge add name=%s arp=enabled comment=syntropy-hotspot } else={ /interface bridge set [find name=%s] arp=enabled comment=syntropy-hotspot disabled=no }\n", bridge, bridge, bridge)
	fmt.Fprintf(b, ":do { /interface vlan add name=%s interface=%s vlan-id=%d arp=proxy-arp comment=syntropy-hs-vlan } on-error={}\n", GuestVLANName, bridge, GuestVLANID)
	fmt.Fprintf(b, ":do { /interface vlan set [find name=%s] interface=%s vlan-id=%d arp=proxy-arp } on-error={}\n", GuestVLANName, bridge, GuestVLANID)
	fmt.Fprintf(b, ":do { /interface vlan add name=%s interface=%s vlan-id=%d arp=reply-only comment=syntropy-ap-vlan } on-error={}\n", APVLANName, bridge, APVLANID)
	fmt.Fprintf(b, ":do { /interface vlan set [find name=%s] interface=%s vlan-id=%d arp=reply-only } on-error={}\n", APVLANName, bridge, APVLANID)
	b.WriteString(":do { /interface list member remove [find comment=syntropy-lan] } on-error={}\n")
	fmt.Fprintf(b, ":do { /interface list member add list=LAN interface=%s comment=syntropy-lan } on-error={}\n", GuestVLANName)
	fmt.Fprintf(b, ":do { /interface list member add list=LAN interface=%s comment=syntropy-lan } on-error={}\n", APVLANName)
	// Armed before the address leaves the bridge. writeVLANFiltering disarms
	// it after vlan-filtering=yes. A dead import restores the flat gateway.
	armVLANRollback(b, hsGW)
	b.WriteString(":do { /ip address remove [find comment=syntropy-hs-gateway] } on-error={}\n")
	fmt.Fprintf(b, "/ip address add address=%s interface=%s comment=syntropy-hs-gateway\n", hsGW, GuestVLANName)
	fmt.Fprintf(b, "/ip pool add name=hs-pool ranges=%s\n", hsPool)
	fmt.Fprintf(b, "/ip dhcp-server add name=hs-dhcp interface=%s address-pool=hs-pool disabled=no lease-time=1h \\\n", GuestVLANName)
	b.WriteString("    authoritative=yes comment=syntropy-hs\n")
	fmt.Fprintf(b, "/ip dhcp-server network add address=%s gateway=%s dns-server=%s comment=syntropy-hs\n",
		hsNet, hsGWIP, hsGWIP)
	b.WriteString(":do { /ip address remove [find comment=syntropy-ap-gateway] } on-error={}\n")
	fmt.Fprintf(b, "/ip address add address=%s interface=%s comment=syntropy-ap-gateway\n", APGatewayCIDR, APVLANName)
	b.WriteString(":do { /ip dhcp-server remove [find name=" + APDHCPServer + "] } on-error={}\n")
	b.WriteString(":do { /ip dhcp-server network remove [find comment=syntropy-ap] } on-error={}\n")
	fmt.Fprintf(b, "/ip dhcp-server add name=%s interface=%s address-pool=static-only disabled=no lease-time=1d \\\n", APDHCPServer, APVLANName)
	b.WriteString("    authoritative=yes add-arp=yes comment=syntropy-ap\n")
	fmt.Fprintf(b, "/ip dhcp-server network add address=%s gateway=%s dns-server=%s comment=syntropy-ap\n\n",
		APSubnet, APGatewayIP, APGatewayIP)
}

// vlanRollbackEvent restores the flat hotspot bridge when an import dies
// before VLAN filtering is enabled. The scheduler removes itself at the end.
func vlanRollbackEvent(hsGW string) string {
	return fmt.Sprintf(
		`:log error "SYNTROPY: VLAN rollback - restoring flat hotspot"; `+
			`:do { /interface bridge set [find name=%s] vlan-filtering=no } on-error={}; `+
			`:do { /ip address remove [find comment=syntropy-hs-gateway] } on-error={}; `+
			`:do { /ip address add address=%s interface=%s comment=syntropy-hs-gateway } on-error={}; `+
			`:do { /ip dhcp-server set [find name=hs-dhcp] interface=%s } on-error={}; `+
			`:do { /ip hotspot set [find name=hs-syntropy] interface=%s } on-error={}; `+
			`/system scheduler remove [find name=syntropy-vlan-rollback]`,
		HotspotBridge, hsGW, HotspotBridge, HotspotBridge, HotspotBridge)
}

// armVLANRollback starts the 90s timer that puts the guest gateway back on
// the flat bridge if the import dies before VLAN filtering is enabled.
func armVLANRollback(b *strings.Builder, hsGW string) {
	b.WriteString(":do { /system scheduler remove [find name=syntropy-vlan-rollback] } on-error={}\n")
	fmt.Fprintf(b, "/system scheduler add name=syntropy-vlan-rollback interval=90s start-time=startup on-event=\"%s\" comment=syntropy-vlan-rollback\n", escapeRSC(vlanRollbackEvent(hsGW)))
}

func armVLANRollbackOps(hsGW string) []ConfigOp {
	return []ConfigOp{
		rmWhere("/system/scheduler", map[string]string{"name": "syntropy-vlan-rollback"}),
		addOp("/system/scheduler", map[string]string{
			"name": "syntropy-vlan-rollback", "interval": "90s", "start-time": "startup",
			"on-event": vlanRollbackEvent(hsGW), "comment": "syntropy-vlan-rollback",
		}),
	}
}

func disarmVLANRollbackOps() []ConfigOp {
	return []ConfigOp{
		rmWhere("/system/scheduler", map[string]string{"name": "syntropy-vlan-rollback"}),
	}
}

// lanMembershipOps puts the guest and management VLANs on the LAN list so
// guest traffic is not treated as WAN. The bridge itself stays off that list.
func lanMembershipOps() []ConfigOp {
	return []ConfigOp{
		optionalAdd("/interface/list", map[string]string{"name": "LAN", "comment": "syntropy-lan"}),
		rmWhere("/interface/list/member", map[string]string{"comment": "syntropy-lan"}),
		optionalAdd("/interface/list/member", map[string]string{
			"list": "LAN", "interface": GuestVLANName, "comment": "syntropy-lan",
		}),
		optionalAdd("/interface/list/member", map[string]string{
			"list": "LAN", "interface": APVLANName, "comment": "syntropy-lan",
		}),
	}
}

// writeCustomerBridgePorts attaches customer ports. An access-point uplink
// admits tagged management frames. Every other port is an untagged guest access port.
func writeCustomerBridgePorts(b *strings.Builder, ports, uplinks []string) {
	up := map[string]bool{}
	for _, p := range distinctPorts(uplinks) {
		up[p] = true
	}
	b.WriteString(":do { /interface bridge port remove [find comment=syntropy-lan-port] } on-error={}\n")
	b.WriteString(":do { /interface bridge port remove [find comment=syntropy-hs-port] } on-error={}\n")
	b.WriteString(":do { /interface bridge port remove [find comment=syntropy-ap-port] } on-error={}\n")
	for _, ifc := range ports {
		frame := "admit-only-untagged-and-priority-tagged"
		comment := "syntropy-hs-port"
		if up[ifc] {
			frame = "admit-all"
			comment = "syntropy-ap-port"
		}
		fmt.Fprintf(b, ":do { /interface bridge port add bridge=%s interface=%s pvid=%d frame-types=%s ingress-filtering=yes comment=%s hw=yes } on-error={\n", HotspotBridge, ifc, GuestVLANID, frame, comment)
		fmt.Fprintf(b, "  :do { /interface bridge port add bridge=%s interface=%s pvid=%d frame-types=%s ingress-filtering=yes comment=%s } on-error={}\n", HotspotBridge, ifc, GuestVLANID, frame, comment)
		b.WriteString("}\n")
	}
	b.WriteString("\n")
}

// writeBridgeVLANTable installs the guest and management VLAN rows. Filtering
// stays off until writeVLANFiltering, which runs after the onboard radio joins.
func writeBridgeVLANTable(b *strings.Builder, ports, uplinks []string) {
	untagged := strings.Join(distinctPorts(ports), ",")
	tagged := append([]string{HotspotBridge}, distinctPorts(uplinks)...)
	b.WriteString("# Guest VLAN 100 is untagged on customer ports. VLAN 88 is tagged on AP uplinks.\n")
	b.WriteString(":do { /interface bridge vlan remove [find comment=syntropy-vlan-100] } on-error={}\n")
	if untagged != "" {
		fmt.Fprintf(b, "/interface bridge vlan add bridge=%s vlan-ids=%d tagged=%s untagged=%s comment=syntropy-vlan-100\n", HotspotBridge, GuestVLANID, HotspotBridge, untagged)
	} else {
		fmt.Fprintf(b, "/interface bridge vlan add bridge=%s vlan-ids=%d tagged=%s comment=syntropy-vlan-100\n", HotspotBridge, GuestVLANID, HotspotBridge)
	}
	b.WriteString(":do { /interface bridge vlan remove [find comment=syntropy-vlan-88] } on-error={}\n")
	fmt.Fprintf(b, "/interface bridge vlan add bridge=%s vlan-ids=%d tagged=%s comment=syntropy-vlan-88\n\n", HotspotBridge, APVLANID, strings.Join(tagged, ","))
}

// writeVLANFiltering turns on bridge VLAN filtering and disarms the rollback
// that would otherwise move the guest gateway back onto the flat bridge.
func writeVLANFiltering(b *strings.Builder) {
	b.WriteString("# Enable VLAN filtering last. The rollback armed with the address move\n")
	b.WriteString("# restores the flat bridge if this import dies before the disarm.\n")
	fmt.Fprintf(b, "/interface bridge set [find name=%s] vlan-filtering=yes\n", HotspotBridge)
	b.WriteString(":do { /system scheduler remove [find name=syntropy-vlan-rollback] } on-error={}\n")
	b.WriteString(":put \"SYNTROPY: VLAN filtering on - management VLAN 88, guest VLAN 100\"\n\n")
}

// writeMgmtOOB is the shared management-OOB section (RB-05). Attaching the
// reserved port sets the EN-06 `synMgmtPortOK` lifeline flag consumed by the
// factory-admin posture block at the end of both renders.
func writeMgmtOOB(b *strings.Builder, mgmtPort string) {
	b.WriteString("# --- 2c. Management OOB (192.168.88.0/24) - not for customers ---\n")
	b.WriteString(":do { /interface bridge add name=bridge-syntropy-mgmt comment=syntropy-mgmt } on-error={}\n")
	b.WriteString(":do { /ip address remove [find comment=syntropy-mgmt-oob] } on-error={}\n")
	// The OOB /24 is the RouterOS factory LAN, so an upstream router often hands
	// the WAN a 192.168.88.x lease with 192.168.88.1 as gateway. Claiming
	// 192.168.88.1 locally then kills the default route and the tunnel, so the
	// address is skipped when any non-mgmt address or DHCP gateway overlaps.
	b.WriteString(oobOverlapCheckRSC)
	b.WriteString(":global synOOBClash; :if ($synOOBClash) do={ :log warning \"SYNTROPY: WAN overlaps 192.168.88.0/24 - management OOB address skipped (use the WG tunnel)\" } else={ /ip address add address=192.168.88.1/24 interface=bridge-syntropy-mgmt comment=syntropy-mgmt-oob }\n")
	b.WriteString("# RB-05: the OOB subnet exists on bridge-syntropy-mgmt only. Duplicating it\n")
	b.WriteString("# on the factory bridge put the same /24 on two L3 interfaces (ARP-flux);\n")
	b.WriteString("# OOB access = attach a port to the mgmt bridge, or use the WG tunnel.\n")
	b.WriteString(":do { /ip pool remove [find name=mgmt-pool] } on-error={}\n")
	b.WriteString("/ip pool add name=mgmt-pool ranges=192.168.88.10-192.168.88.50\n")
	b.WriteString(":do { /ip dhcp-server remove [find name=mgmt-dhcp] } on-error={}\n")
	b.WriteString(":do { /ip dhcp-server network remove [find comment=syntropy-mgmt] } on-error={}\n")
	// conflict-detection stays off. The guest gateway uses proxy-arp, so its
	// bridge MAC answers ARP for this subnet and the server otherwise marks
	// every pool address as a conflict until the pool is empty.
	b.WriteString("/ip dhcp-server add name=mgmt-dhcp interface=bridge-syntropy-mgmt address-pool=mgmt-pool disabled=no lease-time=1h conflict-detection=no comment=syntropy-mgmt\n")
	b.WriteString("/ip dhcp-server network add address=192.168.88.0/24 gateway=192.168.88.1 dns-server=192.168.88.1,1.1.1.1 comment=syntropy-mgmt\n")
	if mgmtPort != "" {
		// RB-05 follow-up (2026-10-05 field incident): a portless mgmt bridge
		// stranded the operator once the tunnel broke. The reserved OOB port
		// is attached here and joins the MGMT list so MAC-Winbox and MNDP
		// discovery work on it. It is isolated: not the WAN, not bridged to
		// guests - it can only reach this router.
		fmt.Fprintf(b, "# OOB management port (%s): plug a laptop here for 192.168.88.1 Winbox access.\n", mgmtPort)
		fmt.Fprintf(b, ":do { /interface bridge port add bridge=bridge-syntropy-mgmt interface=%s comment=syntropy-mgmt-port } on-error={ :log error \"SYNTROPY: mgmt port %s attach failed (absent on this board?)\" }\n", mgmtPort, mgmtPort)
		fmt.Fprintf(b, ":do { /interface list member add list=MGMT interface=%s comment=syntropy-mgmt-list } on-error={}\n", mgmtPort)
		// EN-06: both attaches landed → the OOB lifeline exists, so the closing
		// posture block may disable the factory `admin`.
		b.WriteString(":set synMgmtPortOK true\n")
	} else {
		b.WriteString("# Mgmt bridge has no member ports (no OOB port reserved) - access via the\n")
		b.WriteString("# WG tunnel, or attach a port: /interface bridge port add bridge=bridge-syntropy-mgmt interface=<port>\n")
	}
	b.WriteString("\n")
}

// firewallArgs parameterizes writeBaseFirewall across profiles.
type firewallArgs struct {
	wan           string
	localMgmt     string
	bridge        string // guest L3 interface (vlan-syntropy-hs when hotspotLayout)
	guestNet      string // guest subnet, used to keep the AP VLAN from routing into it
	wgPort        string
	hubAddr       string // hub tunnel IP; non-empty pins the CoA accept (RB-03)
	hotspotLayout bool
}

// writeBaseFirewall emits the syntropy firewall: wipe defconf + prior syntropy
// rules, then rebuild in fail-safe order — management ACCEPTS first, service
// accepts next, restrictions and drops LAST (terminal input drop is the final
// line). Every add is individually wrapped so one bad rule can never abort an
// import mid-firewall: the worst case this section can produce is "too open,
// converges on re-push", never "locked out" (device-verified 2026-10-05 — the
// old unwrapped block hard-aborted between rules and stranded a field router).
//
// With hotspotLayout the hotspot-bridge rules (LAN DNS/DHCP/ICMP, DoT reject,
// guest→WG block) and OOB mgmt-bridge accepts are included; vpn_only boards
// omit them because those interfaces do not exist there. Both profiles get an
// MGMT interface list (tunnel + OOB bridge) that writeServiceHardening pins
// mac-server and neighbor discovery to.
func writeBaseFirewall(b *strings.Builder, a firewallArgs) {
	// EN-11 (audit SYN-14): per-rule error catching prevents half-imports, not
	// import-then-lockout. Arm a rollback timer BEFORE the firewall rebuild: if
	// the import dies mid-firewall, it strips the syntropy filter set 90s later
	// so the board is reachable again (the classic "reload in N" pattern). A
	// completed import disarms it at step 15 (full) / the vpn_only tail.
	b.WriteString("# --- Fail-safe: armed rollback timer (EN-11) ---\n")
	b.WriteString("# If the import dies mid-firewall this strips the syntropy filter set 90s\n")
	b.WriteString("# later so the board stays reachable; a completed import disarms it.\n")
	b.WriteString(":do { /system scheduler remove [find name=syntropy-rollback] } on-error={}\n")
	// synRolledBack tells the rest of a still-running import that the rollback
	// already fired, so the terminal drop is never re-added after the strip.
	b.WriteString(":global synRolledBack false\n")
	b.WriteString("/system scheduler add name=syntropy-rollback interval=90s start-time=startup on-event=\":log error \\\"SYNTROPY: ROLLBACK fired - stripping syntropy firewall rules\\\"; :global synRolledBack; :set synRolledBack true; :do { /ip firewall filter remove [find where !dynamic and comment=\\\"syntropy-input-final-drop\\\"] } on-error={}; :do { /ip firewall filter remove [find where !dynamic and comment~\\\"syntropy-\\\"] } on-error={}; /system scheduler remove [find name=syntropy-rollback]\" comment=syntropy-rollback\n\n")
	b.WriteString("# --- Firewall: baseline hardening (wipe defconf + syntropy, rebuild fail-safe) ---\n")
	b.WriteString("# Order matters: management accepts first, restrictions next, terminal drop LAST.\n")
	b.WriteString("# Every rule is individually error-caught: an import can no longer abort with\n")
	b.WriteString("# half a firewall applied (2026-10-05 field incident).\n")
	b.WriteString(":do { /ip firewall filter remove [find comment=\"defconf\"] } on-error={}\n")
	b.WriteString(":do { /ip firewall nat remove [find comment=\"defconf\"] } on-error={}\n")
	b.WriteString(":do { /ip firewall filter remove [find where !dynamic and comment~\"syntropy-\"] } on-error={}\n")
	b.WriteString(":do { /ip firewall nat remove [find where !dynamic and comment~\"syntropy-\"] } on-error={}\n")
	// MGMT interface list for mac-server / discovery scoping (see hardening).
	b.WriteString(":do { /interface list add name=MGMT comment=syntropy-mgmt-list } on-error={}\n")
	b.WriteString(":do { /interface list member add list=MGMT interface=wg-syntropy comment=syntropy-mgmt-list } on-error={}\n")
	if a.hotspotLayout {
		b.WriteString(":do { /interface list member add list=MGMT interface=bridge-syntropy-mgmt comment=syntropy-mgmt-list } on-error={}\n")
	}
	// RB-07: RFC1918/bogons are dropped on WAN. The address-list feeds the drop
	// rules; the DROP rules themselves come after all accepts so a partial
	// apply can never strand management. This deliberately trades the original
	// RB-07 rule order (bogon drops before established-accept): a spoofed WAN
	// packet cannot match an established conntrack entry without knowing a real
	// peer tuple, and the lockout the old ordering enabled was worse.
	b.WriteString(":do { /ip firewall address-list remove [find list=syntropy-bogons] } on-error={}\n")
	for _, bogon := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "127.0.0.0/8", "169.254.0.0/16", "224.0.0.0/4", "240.0.0.0/4"} {
		fmt.Fprintf(b, ":do { /ip firewall address-list add list=syntropy-bogons address=%s comment=syntropy-bogons } on-error={ :log error \"SYNTROPY: bogon address-list add failed\" }\n", bogon)
	}
	// (1) Management + state accepts — always first.
	b.WriteString(fwAdd(`/ip firewall filter add chain=input action=accept connection-state=established,related,untracked comment=syntropy-input-est`))
	b.WriteString(fwAdd(`/ip firewall filter add chain=forward action=accept connection-state=established,related,untracked comment=syntropy-fwd-est`))
	// EN-10: the WG listen accept no longer matches guest-facing interfaces —
	// WireGuard silently drops invalid handshakes, but there is no reason to
	// invite them from the customer bridge.
	b.WriteString(fwAdd(`/ip firewall filter add chain=input action=accept protocol=udp dst-port=13231 in-interface-list=!LAN comment=syntropy-wg-listen`))
	// RB-03: pin CoA to the hub's tunnel address when it is known - a peer
	// router that gets compromised must not be able to CoA this board.
	coaSrc := ""
	if a.hubAddr != "" {
		coaSrc = " src-address=" + a.hubAddr
	}
	b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=input action=accept protocol=udp dst-port=3799 in-interface=wg-syntropy%s comment=syntropy-coa-in`, coaSrc)))
	b.WriteString(fwAdd(`/ip firewall filter add chain=input action=accept protocol=icmp in-interface=wg-syntropy comment=syntropy-icmp-wg`))
	b.WriteString(fwAdd(`/ip firewall filter add chain=input action=accept protocol=tcp dst-port=22,8291,8728,8729 in-interface=wg-syntropy comment=syntropy-mgmt-wg`))
	b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=input action=accept protocol=tcp dst-port=22,8291,8728,8729 src-address=%s comment=syntropy-mgmt-local`, a.localMgmt)))
	if a.hotspotLayout {
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=input action=accept protocol=udp dst-port=53 in-interface=%s comment=syntropy-lan-dns-udp`, a.bridge)))
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=input action=accept protocol=tcp dst-port=53 in-interface=%s comment=syntropy-lan-dns-tcp`, a.bridge)))
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=input action=accept protocol=udp dst-port=67 in-interface=%s comment=syntropy-lan-dhcp`, a.bridge)))
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=input action=accept protocol=icmp in-interface=%s comment=syntropy-lan-icmp`, a.bridge)))
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=input action=accept protocol=udp dst-port=67 in-interface=%s src-address=%s comment=syntropy-ap-dhcp`, APVLANName, APSubnet)))
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=input action=accept protocol=udp dst-port=53 in-interface=%s src-address=%s comment=syntropy-ap-dns-udp`, APVLANName, APSubnet)))
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=input action=accept protocol=tcp dst-port=53 in-interface=%s src-address=%s comment=syntropy-ap-dns-tcp`, APVLANName, APSubnet)))
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=input action=accept protocol=icmp in-interface=%s src-address=%s comment=syntropy-ap-icmp`, APVLANName, APSubnet)))
		b.WriteString("# OOB mgmt bridge keeps DHCP/DNS/ICMP so the 192.168.88.x fallback stays usable\n")
		b.WriteString(fwAdd(`/ip firewall filter add chain=input action=accept protocol=udp dst-port=67 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dhcp`))
		b.WriteString(fwAdd(`/ip firewall filter add chain=input action=accept protocol=udp dst-port=53 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dns-udp`))
		b.WriteString(fwAdd(`/ip firewall filter add chain=input action=accept protocol=tcp dst-port=53 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dns-tcp`))
		b.WriteString(fwAdd(`/ip firewall filter add chain=input action=accept protocol=icmp in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-icmp`))
	}
	// (2) Restrictions and drops — always after every accept above.
	b.WriteString(fwAdd(`/ip firewall filter add chain=input action=drop in-interface-list=WAN src-address-list=syntropy-bogons comment=syntropy-drop-wan-bogon`))
	b.WriteString(fwAdd(`/ip firewall filter add chain=forward action=drop in-interface-list=WAN src-address-list=syntropy-bogons comment=syntropy-drop-wan-fwd-bogon`))
	b.WriteString(fwAdd(`/ip firewall filter add chain=input action=drop connection-state=invalid comment=syntropy-drop-invalid`))
	b.WriteString(fwAdd(`/ip firewall filter add chain=forward action=drop connection-state=invalid comment=syntropy-fwd-drop-invalid`))
	if a.hotspotLayout {
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=input action=reject reject-with=tcp-reset protocol=tcp dst-port=853 in-interface=%s comment=syntropy-reject-dot`, a.bridge)))
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=forward action=reject reject-with=tcp-reset protocol=tcp dst-port=853 in-interface=%s comment=syntropy-reject-dot-fwd`, a.bridge)))
		// EN-08 (audit C-M4): DNS-over-QUIC rides UDP 853 — the TCP reject above
		// never sees it, and Android Private DNS (AdGuard mode) uses DoQ.
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=input action=drop protocol=udp dst-port=853 in-interface=%s comment=syntropy-block-doq`, a.bridge)))
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=forward action=drop protocol=udp dst-port=853 in-interface=%s comment=syntropy-block-doq-fwd`, a.bridge)))
		// RB-09 (§2.2 operator practice): outbound SMTP/25 keeps the venue IP off
		// blocklists; DoH tls-host rules stop guests bypassing the walled garden
		// via DNS-over-HTTPS (DoT is already rejected above); the rogue-DHCP drop
		// only kills src-port=67 offers arriving FROM the bridge - the router's
		// own offers leave via output, so provisioning is unaffected.
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=forward action=drop protocol=tcp dst-port=25 in-interface=%s out-interface-list=WAN comment=syntropy-block-smtp`, a.bridge)))
		for _, doh := range []string{"cloudflare-dns.com", "dns.google", "dns.quad9.net", "dns.adguard.com", "use-application-dns.net"} {
			b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=forward action=drop protocol=tcp dst-port=443 in-interface=%s tls-host=%s comment=syntropy-block-doh`, a.bridge, doh)))
		}
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=input action=drop protocol=udp src-port=67 in-interface=%s comment=syntropy-drop-rogue-dhcp`, a.bridge)))
		guestNet := a.guestNet
		if guestNet == "" {
			guestNet = "10.10.0.0/24"
		}
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=forward action=drop in-interface=%s dst-address=%s comment=syntropy-drop-guest-ap`, a.bridge, APSubnet)))
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=forward action=drop in-interface=%s dst-address=%s comment=syntropy-drop-ap-guest`, APVLANName, guestNet)))
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=forward action=accept in-interface=%s out-interface-list=WAN comment=syntropy-ap-wan`, APVLANName)))
	}
	b.WriteString(fwAdd(`/ip firewall filter add chain=input action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-new`))
	b.WriteString(fwAdd(`/ip firewall filter add chain=forward action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-fwd-new`))
	if a.hotspotLayout {
		// The captive page is HTTP to the router. It must be accepted before the
		// terminal input drop or the portal never opens.
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=input action=accept protocol=tcp dst-port=80,443,64872-64875 in-interface=%s comment=syntropy-hotspot-local`, a.bridge)))
	}
	// (3) Terminal input drop — the LAST rule emitted. If an import dies before
	// this line for any reason, the board stays reachable (fail-open) instead
	// of locked out; the next push converges the rest.
	b.WriteString("# Terminal input drop: everything not accepted above is refused (guests cannot reach SSH/Winbox/API)\n")
	b.WriteString(finalInputDropRSC)
	if a.hotspotLayout {
		b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall filter add chain=forward action=drop in-interface=%s out-interface=wg-syntropy comment=syntropy-fwd-block-guest-wg`, a.bridge)))
	}
	b.WriteString("\n")
}

// fwAdd wraps one firewall add in on-error logging. A failed rule is reported
// in /log and skipped — the import continues, and rule ORDER (accepts before
// drops) guarantees the failure mode is degraded service, never a lockout.
func fwAdd(cmd string) string {
	return fmt.Sprintf(":do { %s } on-error={ :log error \"SYNTROPY: firewall rule failed: %s\" }\n",
		cmd, strings.ReplaceAll(strings.TrimPrefix(cmd, "/ip firewall filter add "), `"`, `\"`))
}

// writeServiceHardening disables unused/risky management surfaces. Always on.
func writeServiceHardening(b *strings.Builder) {
	b.WriteString("# --- Services: disable unused; lock side-channel management planes ---\n")
	b.WriteString("/ip service set telnet disabled=yes\n")
	b.WriteString("/ip service set ftp disabled=yes\n")
	b.WriteString("/ip service set www disabled=yes\n")
	b.WriteString("/ip service set www-ssl disabled=yes\n")
	b.WriteString("/ip service set api disabled=no\n")
	b.WriteString("/ip service set api-ssl disabled=yes\n")
	b.WriteString("/ip service set winbox disabled=no\n")
	b.WriteString("/ip service set ssh disabled=no\n")
	b.WriteString(":do { /ip ssh set strong-crypto=yes } on-error={}\n")
	// Side-channel management planes (MAC winbox, MNDP discovery) are scoped to
	// the MGMT interface list (WG tunnel + OOB bridge) — invisible to guests
	// and WAN, but the operator keeps a working path into the box when IP
	// layering breaks. Setting these to `none` field-verified as a lockout
	// amplifier (2026-10-05): a router in a half-applied state was invisible
	// in Winbox Neighbors even when L2-adjacent.
	b.WriteString(":do { /tool mac-server set allowed-interface-list=MGMT } on-error={ :log error \"SYNTROPY: mac-server MGMT scoping failed\" }\n")
	b.WriteString(":do { /tool mac-server mac-winbox set allowed-interface-list=MGMT } on-error={ :log error \"SYNTROPY: mac-winbox MGMT scoping failed\" }\n")
	b.WriteString(":do { /tool mac-server ping set enabled=no } on-error={}\n")
	b.WriteString(":do { /ip neighbor discovery-settings set discover-interface-list=MGMT } on-error={ :log error \"SYNTROPY: discovery MGMT scoping failed\" }\n")
	b.WriteString(":do { /tool bandwidth-server set enabled=no } on-error={}\n")
	// ROS 7.24 removed ddns-enabled=no (device-verified 2026-10-04: only
	// yes|auto accepted). auto = DDNS activates only with Back-to-Home VPN,
	// which is revoked; update-time off keeps us off MikroTik's NTP.
	b.WriteString(":do { /ip cloud set ddns-enabled=auto update-time=no } on-error={}\n")
	// F6 posture, device-adjusted (L009UiGS, ROS 7.24.4, 2026-10-04): disabling
	// IPv6 outright also kills IPv6 link-local management the instant the line
	// runs - it cut the operator's SSH mid-import on the bench. Firewall v6
	// instead: no client transit, no v6 internet, ICMPv6 + link-local
	// management stay alive.
	// EN-07 (audit SYN-09/C-M5): established/related accept goes FIRST so the
	// router's own v6 sessions (fetch/telemetry to an AAAA-enabled hub on a
	// v6-capable uplink) survive the blanket input drop; prior syntropy-v6-*
	// rules are removed scoped-ly first so re-bootstrap cannot stack dupes.
	b.WriteString(":do { [:parse \"/ipv6 firewall filter remove [find where !dynamic and comment~\\\"syntropy-v6-\\\"]\"] } on-error={}\n")
	b.WriteString(":do { /ipv6 firewall filter add chain=input action=accept connection-state=established,related,untracked comment=syntropy-v6-est } on-error={}\n")
	b.WriteString(":do { /ipv6 firewall filter add chain=input action=accept protocol=icmpv6 comment=syntropy-v6-icmp } on-error={}\n")
	b.WriteString(":do { /ipv6 firewall filter add chain=input action=accept src-address=fe80::/10 comment=syntropy-v6-ll-mgmt } on-error={}\n")
	b.WriteString(":do { /ipv6 firewall filter add chain=input action=drop comment=syntropy-v6-input-drop } on-error={}\n")
	b.WriteString(":do { /ipv6 firewall filter add chain=forward action=drop comment=syntropy-v6-fwd-drop } on-error={}\n")
	// RB-07: the remaining MikroTik checklist surfaces - RoMON (L2 remote mgmt),
	// the web proxy, SOCKS, UPnP, SYN-flood protection, and the SIP ALG
	// (EN-10: a classic source of broken VoIP behind hotspot NAT).
	b.WriteString(":do { /tool romon set enabled=no } on-error={}\n")
	b.WriteString(":do { /ip proxy set enabled=no } on-error={}\n")
	b.WriteString(":do { /ip socks set enabled=no } on-error={}\n")
	b.WriteString(":do { /ip upnp set enabled=no } on-error={}\n")
	b.WriteString(":do { /ip firewall service-port disable sip } on-error={}\n")
	b.WriteString(":do { /ip settings set tcp-syncookies=yes } on-error={}\n")
	b.WriteString("\n")
}

// writeNTPClient configures the RouterOS 7 NTP client idempotently. Removals
// are scoped to Syntropy-commented entries (RB-11): a site-specific internal
// NTP server an operator added must survive re-bootstrap.
func writeNTPClient(b *strings.Builder, ntp string) {
	b.WriteString("# --- NTP Client ---\n")
	b.WriteString("/system ntp client set enabled=yes\n")
	b.WriteString(":do { /system ntp client servers remove [find where comment~\"syntropy\"] } on-error={}\n")
	fmt.Fprintf(b, ":do { /system ntp client servers add address=%s comment=syntropy-ntp } on-error={}\n\n", ntp)
}

// writeRouterAdmin creates the named management credential (RB-08). The
// factory `admin` account is deliberately NOT touched here - disabling it can
// only happen from the auto-hardening push once the tunnel is proven Online
// and the named credential exists (see HardeningPackFull).
func writeRouterAdmin(b *strings.Builder, p BootstrapParams) {
	if strings.TrimSpace(p.AdminUser) == "" || strings.TrimSpace(p.AdminPass) == "" {
		return
	}
	u := escapeRSC(p.AdminUser)
	pw := escapeRSC(p.AdminPass)
	writeStep(b, "Creating named router admin ("+p.AdminUser+")")
	b.WriteString("# --- 11b. Named router admin - delivered ONCE, store offline ---\n")
	// group=full, NOT a reduced group: RouterOS refuses to disable the LAST
	// full-group user, so the named admin must itself be full for the guarded
	// factory-admin disable to ever succeed (device-verified 2026-10-04).
	// Device-verified (2026-10-05): RouterOS refuses to REMOVE the user the
	// import session is logged in as, so a bare re-add fatals the whole import
	// ("user with the same name already exists") - add-then-set fallback like
	// the edge user above.
	fmt.Fprintf(b, ":do { /user remove [find name=%s] } on-error={}\n", u)
	fmt.Fprintf(b, ":do { /user add name=%s password=\"%s\" group=full comment=syntropy-admin } on-error={ :do { /user set [find name=%s] password=\"%s\" group=full } }\n", u, pw, u, pw)
	b.WriteString("# The factory `admin` account is disabled at the END of this import when\n")
	b.WriteString("# the OOB lifeline attached (see the posture block); if OOB is missing it\n")
	b.WriteString("# stays enabled and the auto-hardening push (RB-06) disables it once the\n")
	b.WriteString("# WireGuard tunnel is Online.\n\n")
}

// writeAdminPosture closes the C-H2/EN-06 gap: on a factory-fresh board the
// blank-password `admin` account must not outlive the import when a safe
// alternative exists. The disable runs only when BOTH (a) the named admin
// exists and (b) the OOB mgmt port attached (synMgmtPortOK, set in step 2c) —
// if either is missing the account is left for the RB-06 auto-hardening push,
// which disables it over the proven tunnel. RB-plan rule 2.2 (lockout safety)
// holds: the script only cuts the default account after proving another local
// path in. Renders with no OOB port don't even emit the disable branch
// (double guard: generator-side and runtime-side). Disabling does not drop
// the active import session (device-verified 2026-10-04: removal of the
// session user is refused; disable keeps sessions).
func writeAdminPosture(b *strings.Builder, p BootstrapParams, mgmtPort string) {
	if strings.TrimSpace(p.AdminUser) == "" || strings.TrimSpace(p.AdminPass) == "" {
		return
	}
	b.WriteString("# --- Factory admin posture (EN-06) ---\n")
	if strings.TrimSpace(mgmtPort) == "" {
		// No OOB lifeline in this render: never emit the disable.
		b.WriteString("# No OOB mgmt port in this render - factory `admin` is left enabled;\n")
		b.WriteString("# the auto-hardening push (RB-06) disables it once the tunnel is Online.\n\n")
		return
	}
	u := escapeRSC(p.AdminUser)
	fmt.Fprintf(b, "# OOB lifeline: %s (192.168.88.1). Disable `admin` only when it attached\n", mgmtPort)
	b.WriteString("# AND the named admin exists; otherwise leave it for the RB-06 push.\n")
	b.WriteString(":if ($synMgmtPortOK && [:len [/user find name=" + u + "]] > 0) do={\n")
	b.WriteString("  :do { /user set [find name=\"admin\"] disabled=yes } on-error={ :log warning \"SYNTROPY: factory admin disable failed - leaving enabled for RB-06 push\" }\n")
	b.WriteString("  :put \"SYNTROPY: factory admin disabled (named admin + OOB confirmed)\"\n")
	b.WriteString("} else={\n")
	b.WriteString("  :log warning \"SYNTROPY: OOB port attach failed or named admin absent - factory admin left enabled for the auto-hardening push\"\n")
	b.WriteString("}\n\n")
}

// writeRemoteSyslog ships router logs off the board (RB-07). A hotspot router
// that is stolen or wiped must not take its logs with it. Target is the hub's
// tunnel address; the sink must exist on the VPS before routers point at it,
// which is why the emitter is config-gated (SYNTROPY_SYSLOG_ENABLE).
func writeRemoteSyslog(b *strings.Builder, p BootstrapParams) {
	if strings.TrimSpace(p.SyslogHost) == "" || strings.TrimSpace(p.WGAllowedIP) == "" {
		return
	}
	hub := escapeRSC(strings.TrimSpace(p.SyslogHost))
	src := escapeRSC(strings.Split(strings.TrimSpace(p.WGAllowedIP), "/")[0])
	b.WriteString("# --- 11c. Remote syslog over the WG management plane ---\n")
	b.WriteString(":do { /system logging remove [find action=syntropy-syslog] } on-error={}\n")
	b.WriteString(":do { /system logging action remove [find name=syntropy-syslog] } on-error={}\n")
	fmt.Fprintf(b, "/system logging action add name=syntropy-syslog target=remote remote=%s:514 src-address=%s\n", hub, src)
	b.WriteString("/system logging add topics=info,warning,error action=syntropy-syslog\n\n")
}

// telemetryScriptSource is the single body of the 30-second beacon script.
// RenderRSC and MetricsEnableRSC render the identical source (RB-01/02/13):
// same metrics (cpu, mem, disk), same RouterOS identity fields (ver, board,
// fw), same policy - which now includes ftp because /tool fetch requires it.
// certCheck is the /tool fetch cert suffix decided once by fetchCertCheck.
// telemetryScriptBody is the raw RouterOS beacon script - one shared body for
// the stored script (RB-01) and the pushed scheduler on-event. Device-verified
// (L009UiGS, 2026-10-04): hand-balanced \" escapes inside the source="…"
// literal broke the quoting mid-line and aborted the import; the body is now
// plain RouterOS, escaped exactly once by escapeRSC for the script-source
// context and used raw for on-event.
//
// EN-10: the beacon POSTs a small JSON document instead of a GET query string.
// Board names contain "+" (RB5009UG+S+) which URL-decoding turns into spaces;
// a JSON body is not percent-decoded, so identity fields arrive intact. The
// handler already accepts POST JSON (EdgeTelemetry → TelemetryInput).
func telemetryScriptBody(base, certCheck string) string {
	const tpl = `:local cpu [/system resource get cpu-load]; :local free [/system resource get free-memory]; :local total [/system resource get total-memory]; :local mem 0; :if ($total > 0) do={ :set mem (100 - (($free * 100) / $total)) }; :local freeh [/system resource get free-hdd-space]; :local totalh [/system resource get total-hdd-space]; :local disk 0; :if ($totalh > 0) do={ :set disk (100 - (($freeh * 100) / $totalh)) }; :local ver [/system resource get version]; :local sp [:find $ver " "]; :if ([:typeof $sp] != "nil") do={ :set ver [:pick $ver 0 $sp] }; :local board [/system resource get board-name]; :local fw ""; :do { :set fw [/system routerboard get current-firmware] } on-error={}; :local payload ("{\"cpu_load_pct\":" . $cpu . ",\"memory_used_pct\":" . $mem . ",\"disk_used_pct\":" . $disk . ",\"os_version\":\"" . $ver . "\",\"board_name\":\"" . $board . "\",\"firmware\":\"" . $fw . "\"}"); :do { /tool fetch url="@BASE@" http-method=post http-data=$payload http-header-field="Content-Type: application/json"@CERT@ keep-result=no } on-error={}`
	return strings.NewReplacer("@BASE@", base, "@CERT@", certCheck).Replace(tpl)
}

// telemetryScriptSource embeds the body in a script-source string literal.
func telemetryScriptSource(base, certCheck string) string {
	return escapeRSC(telemetryScriptBody(base, certCheck))
}

// telemetryOnEventSource is the raw twin for scheduler on-event values (a
// command, not a script source string), so both beacon identically (RB-01).
func telemetryOnEventSource(base, certCheck string) string {
	return telemetryScriptBody(base, certCheck)
}

// fetchCertCheck is the single decision point for /tool fetch certificate
// validation (HP-01 / RB-01 / EN-01). RouterOS ships NO root CA store, so
// "check-certificate=yes" only works after the render has imported the
// Syntropy CA (step 0b) — caTrusted is exactly that promise. Decisions:
//   - plain http (lab/raw-IP): no suffix — nothing to validate;
//   - https + lab host (localhost/raw-IP) or SYNTROPY_FETCH_INSECURE=1:
//     explicit check-certificate=no;
//   - https + public FQDN + CA configured: check-certificate=yes (fail closed);
//   - https + public FQDN + NO CA configured: explicit check-certificate=no —
//     an unqualified flag would still mean "no" (RouterOS default) while
//     pretending to be a decision; the render warns that SYNTROPY_EDGE_CA_CERT_FILE
//     must be configured for validation.
func fetchCertCheck(rawURL string, insecure, caTrusted bool) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" {
		return ""
	}
	host := hostOnlyNoPort(u.Host)
	if host == "" || host == "localhost" || net.ParseIP(host) != nil || insecure {
		return " check-certificate=no"
	}
	if caTrusted {
		return " check-certificate=yes"
	}
	return " check-certificate=no"
}

// rosScriptEscaper escapes a RouterOS script for embedding inside a quoted
// string (script-in-string): double quotes and $ variable sigils must be
// backslash-escaped or the outer command interpolates them. Same convention
// as the hand-escaped telemetry script.
var rosScriptEscaper = strings.NewReplacer(`"`, `\"`, `$`, `\$`)

// writeCapportLease emits the RFC 8910/8908 Captive Portal API plumbing for
// the hotspot DHCP server — per DHCP LEASE, not per network.
//
// A per-network option 114 cannot work behind the hotspot masquerade: every
// guest shares the WAN source IP, so a bare API poll can never be attributed
// to a device and the RFC 8908 endpoint answers `captive:true` forever.
// Android 13+ trusts that field over its own generate_204 probe, so the
// per-network option actively kept the captive window open after a successful
// voucher login (bench-proven 2026-10-08: open radacct session, API still
// captive:true, CaptivePortalLogin never dismissed). The API URI is therefore
// installed per lease by the hs-dhcp lease-script with the client MAC
// attached (?mac=AA:BB:CC:DD:EE:FF) so the state endpoint identifies the
// device and answers truthfully; released leases detach and remove their
// option. Any per-network option installed by an older bootstrap is cleared.
func writeCapportLease(b *strings.Builder, portalFQDN, portalSlug string) {
	b.WriteString("# --- 2a. DHCP Option 114 - RFC 8910 Captive Portal API URL (per DHCP lease) ---\n")
	// Clear the per-network option 114 older bootstraps attached to
	// syntropy-hs (an option set referenced by a network cannot be removed,
	// so the network ref goes first).
	b.WriteString(":do { /ip dhcp-server network set [find comment=syntropy-hs] dhcp-option-set=\"\" } on-error={}\n")
	b.WriteString(":do { [:parse \"/ip dhcp-server network set [find comment=syntropy-hs] dhcp-option-114=\\\"\\\"\"] } on-error={}\n")
	b.WriteString(":do { /ip dhcp-server option sets remove [find name=syn-capport-set] } on-error={}\n")
	b.WriteString(":do { /ip dhcp-server option remove [find comment=syntropy-capport] } on-error={}\n")
	if portalFQDN == "" || portalFQDN == "localhost" || strings.TrimSpace(portalSlug) == "" {
		// No public portal host: leave the per-network option cleared and
		// skip the lease script — clients fall back to their native probes,
		// which the alogin template satisfies after voucher login.
		b.WriteString("\n")
		return
	}
	scheme := "https"
	if net.ParseIP(hostOnlyNoPort(portalFQDN)) != nil {
		scheme = "http"
	}
	capURL := fmt.Sprintf("%s://%s/v1/captive/%s", scheme, portalFQDN, portalSlug)
	// Lease script: on bind, mint a lease-scoped option 114 with the client
	// MAC and attach it to the lease; on release, detach and remove it. The
	// MAC's colons become dashes for the option name.
	// RouterOS refuses dhcp-option on a dynamic lease ("can not change dynamic
	// lease"), which is why every bind logged "capport lease option attach
	// failed" and option 114 never reached the phone. make-static first.
	// comment=syntropy-capport marks only the leases this script froze, so
	// release can delete them without removing an operator static lease.
	leaseScript := `:local capURL "%%URL%%"; :local macName $leaseActMAC; :while ([:typeof [:find $macName ":"]] != "nil") do={ :local p [:find $macName ":"]; :set macName ([:pick $macName 0 $p] . "-" . [:pick $macName ($p + 1) [:len $macName]]) }; :local optName ("syn-cap-" . $macName); :if ($leaseBound = "1") do={ :do { /ip dhcp-server option remove [find name=$optName] } on-error={}; :do { /ip dhcp-server option add name=$optName code=114 value=("'" . $capURL . "?mac=" . $leaseActMAC . "'") } on-error={ :log warning "SYNTROPY: capport lease option add failed" }; :do { /ip dhcp-server lease make-static [find where address=$leaseActIP and server=$leaseServerName] } on-error={}; :do { /ip dhcp-server lease set [find where address=$leaseActIP and server=$leaseServerName] dhcp-option=$optName comment=syntropy-capport } on-error={ :log warning "SYNTROPY: capport lease option attach failed" } } else={ :do { /ip dhcp-server option remove [find name=$optName] } on-error={}; :do { /ip dhcp-server lease remove [find where address=$leaseActIP and server=$leaseServerName and comment=syntropy-capport] } on-error={} }`
	leaseScript = strings.ReplaceAll(leaseScript, "%%URL%%", capURL)
	fmt.Fprintf(b, "/ip dhcp-server set [find name=hs-dhcp] lease-script=\"%s\"\n", rosScriptEscaper.Replace(leaseScript))
	b.WriteString("\n")
}

// writeHotspotHTMLFetch emits commands to fetch portal templates from the Gate.
// validate (EN-01) means the render imported the Syntropy CA first, so the
// FQDN fetches run check-certificate=yes; otherwise they carry an explicit
// check-certificate=no (RouterOS default, but the intent is now visible).
// Raw-IP lab hosts switch to plain http with no suffix.
func writeHotspotHTMLFetch(b *strings.Builder, portalFQDN, portalSlug string, validate bool) {
	if portalFQDN == "" || portalFQDN == "localhost" || strings.TrimSpace(portalSlug) == "" {
		return
	}
	scheme := "https"
	extra := " check-certificate=no"
	if validate {
		extra = " check-certificate=yes"
	}
	if net.ParseIP(hostOnlyNoPort(portalFQDN)) != nil {
		scheme = "http"
		extra = ""
	}
	writeStep(b, "Fetching captive portal HTML templates")
	b.WriteString("# --- Hotspot HTML Directory fetch from Gate ---\n")
	var fetches []string
	for _, file := range []string{"login.html", "connect.html", "alogin.html", "error.html"} {
		fetchURL := fmt.Sprintf("%s://%s/hotspot/%s/%s", scheme, portalFQDN, portalSlug, file)
		fmt.Fprintf(b, ":do { /tool fetch url=\"%s\" mode=%s dst-path=\"hotspot/%s\"%s } on-error={ :log warning \"SYNTROPY: failed to fetch %s\" }\n",
			fetchURL, scheme, file, extra, file)
		fetches = append(fetches, fmt.Sprintf("/tool fetch url=\"%s\" mode=%s dst-path=\"hotspot/%s\"%s", fetchURL, scheme, file, extra))
	}
	// Routers already in the field only pick up connect.html / error.html
	// changes if something re-fetches them. Bootstrap installs that refresh.
	if len(fetches) > 0 {
		source := escapeRSC(strings.Join(fetches, "; "))
		b.WriteString(":do { /system script remove [find name=syntropy-hotspot-html] } on-error={}\n")
		fmt.Fprintf(b, "/system script add name=syntropy-hotspot-html owner=admin policy=read,write,test,ftp source=\"%s\"\n", source)
		b.WriteString(":do { /system scheduler remove [find name=syntropy-hotspot-html] } on-error={}\n")
		b.WriteString("/system scheduler add name=syntropy-hotspot-html interval=6h on-event=syntropy-hotspot-html start-time=startup comment=syntropy\n")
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

// writeWalledGardenEntry emits the pre-auth allow for one host.
//
// The HTTP walled garden matches a Host header and does not cover TLS.
// Unauthenticated TCP 443 is redirected to the local hotspot proxy, which
// has no certificate for the portal name. An exact hostname is also added
// on the IP walled garden with dst-host, so RouterOS resolves it and
// refreshes the bypass when the address changes. A wildcard has no single
// address and stays on the HTTP list only.
func writeWalledGardenEntry(b *strings.Builder, host, comment string) {
	host = strings.TrimSpace(host)
	if host == "" || host == "localhost" {
		return
	}
	if ip := net.ParseIP(host); ip != nil {
		// IP-based entry - required when Gate is reached by raw address (not Host header)
		fmt.Fprintf(b, "/ip hotspot walled-garden ip add dst-address=%s comment=\"%s\"\n", host, escapeRSC(comment))
		return
	}
	fmt.Fprintf(b, "/ip hotspot walled-garden add dst-host=\"%s\" comment=\"%s\"\n", escapeRSC(host), escapeRSC(comment))
	if strings.Contains(host, "*") {
		return
	}
	fmt.Fprintf(b, ":do { /ip hotspot walled-garden ip add dst-host=\"%s\" protocol=tcp dst-port=443 action=accept comment=\"%s\" } on-error={ :log warning \"SYNTROPY: https allow failed for %s\" }\n", escapeRSC(host), escapeRSC(comment), escapeRSC(host))
}

// hostOnlyNoPort strips scheme, path, and :port from a host/URL for walled-garden dst-host.
func hostOnlyNoPort(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	if i := strings.IndexAny(s, "/?"); i >= 0 {
		s = s[:i]
	}
	// host:port → host (IPv6 skipped - lab uses hostnames)
	if i := strings.LastIndex(s, ":"); i > 0 && strings.Count(s, ":") == 1 {
		s = s[:i]
	}
	return s
}

// bridgeableCustomerPort is an interface Configure may add to a customer bridge.
// Loopback, bridges, VLANs, and tunnels are not bridge ports. RouterOS rejects
// them with "input does not match any value of interface".
func bridgeableCustomerPort(name string) bool {
	p := strings.TrimSpace(name)
	if p == "" || strings.ContainsAny(p, " \t\n\";\\") {
		return false
	}
	low := strings.ToLower(p)
	switch {
	case low == "lo",
		strings.HasPrefix(low, "bridge"),
		strings.HasPrefix(low, "wg"),
		strings.HasPrefix(low, "vlan"),
		strings.HasPrefix(low, "gre"),
		strings.HasPrefix(low, "ovpn"):
		return false
	default:
		return true
	}
}

// filterBridgeablePorts drops names that cannot be customer bridge ports.
func filterBridgeablePorts(ports []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range ports {
		p = strings.TrimSpace(p)
		if !bridgeableCustomerPort(p) || seen[strings.ToLower(p)] {
			continue
		}
		seen[strings.ToLower(p)] = true
		out = append(out, p)
	}
	return out
}

// filterBridgePorts drops empty names, the WAN interface, and loopback/bridge/tunnel interfaces.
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
		if !bridgeableCustomerPort(p) {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// escapeRSC makes a value safe inside a double-quoted RouterOS string:
// backslash (escape char), dollar (variable expansion) and the quote itself.
// Newlines would break the one-command-per-line script structure - flatten them.
func escapeRSC(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, `$`, `\$`)
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.ReplaceAll(s, "\n", " ")
}

func sanitizeWANIface(wan string) string {
	wan = strings.TrimSpace(wan)
	if wan == "" || strings.ContainsAny(wan, " \t\n\";\\") {
		return "ether1"
	}
	return wan
}

// writeStep prints one progress line to the operator's New Terminal (:put).
// Import runs with verbose=no, so this :put is the visible progress - no
// command echo buries it. Steps are deliberately NOT logged: the device log
// (and the RB-07 syslog stream) carry milestones and failures, not chatter.
func writeStep(b *strings.Builder, msg string) {
	fmt.Fprintf(b, ":put \"SYNTROPY: %s\"\n", escapeRSC(msg))
}

// writeMilestone marks bootstrap start/finish in BOTH places: :put for the
// watching operator, :log info tagged SYNTROPY so the timeline survives the
// session and reaches the hub syslog:
//
//	/log print where message~"SYNTROPY"
func writeMilestone(b *strings.Builder, msg string) {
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
	writeStep(b, "WAN+DNS: enable "+wan+", static resolvers, DHCP client")
	fmt.Fprintf(b, ":do { /interface set [find name=%s] disabled=no } on-error={}\n", wan)
	fmt.Fprintf(b, "/ip dns set servers=%s,%s allow-remote-requests=yes\n", dns1, dns2)
	fmt.Fprintf(b, ":do { /ip dhcp-client remove [find interface=%s] } on-error={}\n", wan)
	fmt.Fprintf(b, ":do { /ip dhcp-client add interface=%s disabled=no use-peer-dns=no use-peer-ntp=yes add-default-route=yes comment=syntropy-wan } on-error={}\n", wan)
	writeStep(b, "waiting WAN DHCP on "+wan)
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
	b.WriteString("} else={\n")
	fmt.Fprintf(b, "  :put \"SYNTROPY: WAN DHCP not bound on %s after %ds - continuing\"\n", wan, wanDHCPWaitSeconds)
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
	b.WriteString("} else={\n")
	b.WriteString("  :put (\"SYNTROPY: DNS resolve failed for \" . $synDnsHost . \" - continuing\")\n")
	b.WriteString("  :log warning (\"SYNTROPY: DNS resolve failed for \" . $synDnsHost)\n")
	b.WriteString("}\n\n")
}

// fetchMode returns the /tool fetch mode + cert-check suffix. validate=false
// keeps the legacy check-certificate=no (lab only); production fails closed.
// hostnameRe is the allowlist for anything interpolated into the script as a
// DNS name or RouterOS identifier (audit §3-L2: validate at the API boundary).
var hostnameRe = regexp.MustCompile(`^(\*\.)?[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)+$`)

// hostnameOrLabelRe also admits a bare single label. The RADIUS server is
// routinely named that way (compose service "radius", LAN host "freeradius"),
// so requiring a dot there rejects a working deployment without adding any
// injection safety.
var hostnameOrLabelRe = regexp.MustCompile(`^(\*\.)?[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*$`)
var ifaceRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)
var nasRe = regexp.MustCompile(`^[A-Za-z0-9._-]{2,64}$`)
var poolRe = regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){3}-\d{1,3}(\.\d{1,3}){3}$`)

// ssidRe bounds the SSID. escapeRSC still quotes it, but a value that needs
// escaping inside the [:parse "…"] double layer is the wrong input, not
// something the second parse layer should be asked to survive - so the double
// quote and the backslash are excluded outright. Non-ASCII SSIDs are rejected
// too: RouterOS accepts them, but every one seen so far was a mis-paste.
var ssidRe = regexp.MustCompile(`^[\x20-\x21\x23-\x7E]{1,32}$`)

// secretRe bounds emitted secrets. base64url / hex secrets (what mac_auth.go
// and EnsureROSAPICredentials produce) always match; whitespace and control
// characters never do, so a corrupt value fails at validation instead of
// producing a script with a broken quoting context.
var secretRe = regexp.MustCompile(`^[\x21-\x7E]{1,128}$`)
var wgKeyRe = regexp.MustCompile(`^[A-Za-z0-9+/=]{43,44}$`)

// wgKeyOrPlaceholderRe bounds the HUB public key only. Lab deployments ship
// documented placeholders (LAB_HUB_PUBLIC_KEY, HUB_PUBLIC_KEY_CONFIGURE_ME)
// that RenderRSC warns about rather than failing, so the hub key gets a
// metacharacter ban instead of a strict base64 shape check.
var wgKeyOrPlaceholderRe = regexp.MustCompile(`^[A-Za-z0-9+/=_.:-]{8,64}$`)
var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// isV4AddrOrCIDR accepts a bare IPv4 or an IPv4 CIDR - the two shapes the WG
// and RADIUS src-address knobs are used in.
func isV4AddrOrCIDR(s string) bool {
	if ip, _, err := net.ParseCIDR(s); err == nil {
		return ip.To4() != nil
	}
	ip := net.ParseIP(s)
	return ip != nil && ip.To4() != nil
}

// ValidateBootstrapParams rejects values that could break or inject into the
// generated RouterOS script before any of it is rendered or persisted.
//
// Callers MUST pass the exact struct they are about to hand to RenderRSC: the
// original call site built a hand-picked subset, so fields added later
// (WifiIface, BridgeName) were rendered unvalidated even though a validator
// existed (audit MT-03).
func ValidateBootstrapParams(p BootstrapParams) error {
	if !nasRe.MatchString(strings.TrimSpace(p.NasIdentifier)) {
		return fmt.Errorf("%w: NasIdentifier must match [A-Za-z0-9._-]{2,64}", ErrInvalidInput)
	}
	for _, h := range []string{p.PortalHost, p.APIHost} {
		h = hostOnlyNoPort(h)
		if h == "" || h == "localhost" {
			continue // lab mode; the script downgrades capport/walled-garden accordingly
		}
		if net.ParseIP(h) == nil && !hostnameRe.MatchString(h) {
			return fmt.Errorf("%w: invalid host %q", ErrInvalidInput, h)
		}
	}
	if rh := hostOnly(p.RadiusHost); strings.TrimSpace(p.RadiusHost) != "" {
		if net.ParseIP(rh) == nil && !hostnameOrLabelRe.MatchString(rh) {
			return fmt.Errorf("%w: invalid RADIUS host %q", ErrInvalidInput, rh)
		}
	}
	if c := strings.TrimSpace(p.HSGatewayCIDR); c != "" {
		if _, _, err := net.ParseCIDR(c); err != nil {
			return fmt.Errorf("%w: HSGatewayCIDR %q is not a CIDR", ErrInvalidInput, c)
		}
	}
	if pr := strings.TrimSpace(p.HSPoolRanges); pr != "" && !poolRe.MatchString(pr) {
		return fmt.Errorf("%w: HSPoolRanges must look like a.b.c.d-e.f.g.h", ErrInvalidInput)
	}
	if d := strings.TrimSpace(p.HotspotDNSName); d != "" && !hostnameRe.MatchString(d) {
		return fmt.Errorf("%w: hotspot portal domain %q needs a dot, e.g. login.hotspot or <site>.wifi", ErrInvalidInput, d)
	}
	for _, port := range p.BridgePorts {
		if t := strings.TrimSpace(port); t != "" && !ifaceRe.MatchString(t) {
			return fmt.Errorf("%w: bridge port %q is not a valid interface name", ErrInvalidInput, t)
		}
	}
	for _, w := range p.ExtraWalledGarden {
		if t := strings.TrimSpace(w); t != "" && net.ParseIP(t) == nil && !hostnameRe.MatchString(t) {
			return fmt.Errorf("%w: walled-garden entry %q is not a hostname or IP", ErrInvalidInput, t)
		}
	}

	// Interface names: every one of these is interpolated into a command line
	// (some inside a [:parse "…"] double layer), so an unquoted quote ends the
	// argument and appends a command to a script that imports as admin.
	for _, ifc := range []struct{ name, val string }{
		{"BridgeName", p.BridgeName},
		{"WANInterface", p.WANInterface},
		{"WifiIface", p.WifiIface},
		{"ROSAPIUser", p.ROSAPIUser},
		{"AdminUser", p.AdminUser},
	} {
		if t := strings.TrimSpace(ifc.val); t != "" && !ifaceRe.MatchString(t) {
			return fmt.Errorf("%w: %s %q is not a valid RouterOS name", ErrInvalidInput, ifc.name, t)
		}
	}
	// RB-10: the one radio the generator may touch must never be the WAN port.
	if w := strings.TrimSpace(p.WifiIface); w != "" && w == strings.TrimSpace(p.WANInterface) {
		return fmt.Errorf("%w: WifiIface must not be the WAN interface", ErrInvalidInput)
	}
	// The OOB port is the operator's physical lifeline (2026-10-05 incident):
	// name-safe, never the WAN, never a customer hotspot port, never the wifi
	// radio being configured.
	if m := strings.TrimSpace(p.MgmtPort); m != "" {
		if !ifaceRe.MatchString(m) {
			return fmt.Errorf("%w: MgmtPort %q is not a valid interface name", ErrInvalidInput, m)
		}
		if m == strings.TrimSpace(p.WANInterface) {
			return fmt.Errorf("%w: MgmtPort must not be the WAN interface", ErrInvalidInput)
		}
		if m == strings.TrimSpace(p.WifiIface) {
			return fmt.Errorf("%w: MgmtPort must not be the WiFi interface", ErrInvalidInput)
		}
		for _, port := range p.BridgePorts {
			if m == strings.TrimSpace(port) {
				return fmt.Errorf("%w: MgmtPort %q is also a customer bridge port", ErrInvalidInput, m)
			}
		}
	}
	// SSIDs are emitted quoted but nested, so bound the charset instead of
	// trusting one round of escapeRSC to survive RouterOS's second parse.
	// WifiCountry rides the same nested-quote path ([:parse "…country=\"…\""]).
	for _, s := range []struct{ name, val string }{
		{"GuestSSID", p.GuestSSID},
		{"WifiSSID", p.WifiSSID},
		{"WifiCountry", p.WifiCountry},
	} {
		if t := strings.TrimSpace(s.val); t != "" && !ssidRe.MatchString(t) {
			return fmt.Errorf("%w: %s must be 1-32 printable characters (no quotes or backslashes)", ErrInvalidInput, s.name)
		}
	}
	// Resolvers are emitted raw into /ip dns set servers= and the NTP server
	// list, so they must be a host or an address - not a command fragment.
	for _, h := range []string{p.DNSPrimary, p.DNSSecondary, p.NTPPrimary} {
		if t := strings.TrimSpace(h); t != "" && net.ParseIP(t) == nil && !hostnameRe.MatchString(t) {
			return fmt.Errorf("%w: resolver %q is not a hostname or IP", ErrInvalidInput, t)
		}
	}
	for _, c := range []struct{ name, val string }{
		{"WGAllowedIP", p.WGAllowedIP},
		{"WGPeerAllowed", p.WGPeerAllowed},
		{"WGHubAddress", p.WGHubAddress},
		{"SyslogHost", p.SyslogHost},
		{"LocalMgmtCIDR", p.LocalMgmtCIDR},
		{"RadiusSrcAddress", p.RadiusSrcAddress},
	} {
		if t := strings.TrimSpace(c.val); t != "" && !isV4AddrOrCIDR(t) {
			return fmt.Errorf("%w: %s %q is not an IPv4 address or CIDR", ErrInvalidInput, c.name, t)
		}
	}
	if c := strings.TrimSpace(p.LocalMgmtCIDR); c != "" {
		if _, _, err := net.ParseCIDR(c); err != nil {
			return fmt.Errorf("%w: LocalMgmtCIDR %q must be a CIDR", ErrInvalidInput, c)
		}
	}
	if ep := strings.TrimSpace(p.WGEndpoint); ep != "" {
		host := hostOnly(ep)
		port := portOnly(ep, "")
		if net.ParseIP(host) == nil && !hostnameRe.MatchString(host) {
			return fmt.Errorf("%w: WG endpoint host %q is not a hostname or IP", ErrInvalidInput, host)
		}
		if port != "" {
			n, err := strconv.Atoi(port)
			if err != nil || n < 1 || n > 65535 {
				return fmt.Errorf("%w: WG endpoint port %q is out of range", ErrInvalidInput, port)
			}
		}
	}
	for _, u := range []struct{ name, val string }{
		{"TelemetryURL", p.TelemetryURL},
		{"EdgeCACertURL", p.EdgeCACertURL}, // EN-01: interpolated into a fetch command
	} {
		if t := strings.TrimSpace(u.val); t != "" {
			parsed, err := url.Parse(t)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
				return fmt.Errorf("%w: %s %q is not an http(s) URL", ErrInvalidInput, u.name, t)
			}
		}
	}
	// Secrets land inside double-quoted RouterOS strings. escapeRSC neutralises
	// the metacharacters, but a secret containing a space or a control character
	// has no legitimate origin and is rejected outright.
	for _, s := range []struct{ name, val string }{
		{"RadiusSecret", p.RadiusSecret},
		{"MacAuthPassword", p.MacAuthPassword},
		{"ROSAPIPass", p.ROSAPIPass},
		{"AdminPass", p.AdminPass},
	} {
		if s.val == "" {
			continue
		}
		if !secretRe.MatchString(s.val) {
			return fmt.Errorf("%w: %s must be 1-128 printable, non-space characters", ErrInvalidInput, s.name)
		}
	}
	for _, k := range []struct{ name, val string }{
		{"WGPrivateKey", p.WGPrivateKey},
		{"WGPublicKey", p.WGPublicKey},
	} {
		if t := strings.TrimSpace(k.val); t != "" && !wgKeyRe.MatchString(t) {
			return fmt.Errorf("%w: %s is not a base64 WireGuard key", ErrInvalidInput, k.name)
		}
	}
	if t := strings.TrimSpace(p.WGHubPublicKey); t != "" && !wgKeyOrPlaceholderRe.MatchString(t) {
		return fmt.Errorf("%w: WGHubPublicKey is not a WireGuard key or known placeholder", ErrInvalidInput)
	}
	if id := strings.TrimSpace(p.RouterID); id != "" && !uuidRe.MatchString(id) {
		return fmt.Errorf("%w: RouterID %q is not a UUID", ErrInvalidInput, id)
	}
	if slug := strings.TrimSpace(p.PortalSlug); slug != "" && !ifaceRe.MatchString(slug) {
		return fmt.Errorf("%w: PortalSlug %q is not a valid slug", ErrInvalidInput, slug)
	}
	return nil
}

// FetchImportCommand is the paste-once New Terminal command for a clean
// router: enables WAN & DNS, starts DHCP client, fetches the .rsc, and imports it.
func FetchImportCommand(downloadURL, dstFile, wan string, https bool) string {
	return fetchCommand(downloadURL, dstFile, wan, https, false)
}

// FetchOnlyCommand downloads the .rsc after the same clean-router WAN/DNS setup,
// without importing it (preview on the device).
func FetchOnlyCommand(downloadURL, dstFile, wan string, https bool) string {
	return fetchCommand(downloadURL, dstFile, wan, https, true)
}

// fetchCommand builds the paste-once terminal command. HP-01: HTTPS to a public
// FQDN validates the CA cert (fail closed); lab hosts (raw IP / localhost) keep
// the legacy check-certificate=no because they cannot present a public chain.
func fetchCommand(downloadURL, dstFile, wan string, https, fetchOnly bool) string {
	if dstFile == "" {
		dstFile = "syntropy-bootstrap.rsc"
	}
	wan = sanitizeWANIface(wan)
	mode, extra := "http", ""
	if https || strings.HasPrefix(downloadURL, "https://") {
		mode = "https"
		host := hostOnlyNoPort(downloadURL)
		if host == "" || host == "localhost" || net.ParseIP(host) != nil {
			extra = " check-certificate=no"
		}
	}
	// RB-18: import only when a file actually landed - a failed download must
	// end in the one honest error above, not a follow-up "could not read file".
	tail := fmt.Sprintf(`:if ([:len [/file find where name~"%s"]] > 0) do={ :delay 2s; /import file-name=%s verbose=no } else={ :put "SYNTROPY: no file downloaded - import skipped" }`, dstFile, dstFile)
	if fetchOnly {
		tail = fmt.Sprintf(`:if ([:len [/file find where name~"%s"]] > 0) do={ :put "Downloaded %s - run: /import file-name=%s verbose=no" } else={ :put "SYNTROPY: no file downloaded" }`, dstFile, dstFile, dstFile)
	}
	// Device-verified bench lessons (2026-10-04): a stale file from a previous
	// attempt must be removed or the guard imports it (attempt 6 imported the
	// OLD script after a failed fetch), and the fixed :delay raced the WAN
	// DHCP rebind - wait for status=bound before fetching (single-line loop:
	// one console job, so :local is safe here).
	//
	// 2026-12-02 (173 spare router): a bound WAN client is left alone - the
	// old remove+add tore down a working uplink and waited only 15s. A router
	// left with syntropy-input-final-drop but no established accept gets the
	// missing accept placed before the drop (Syntropy rules only; the drop
	// stays). NTP is enabled only when no server is set, because a wrong clock
	// fails HTTPS certificate checks. Each failure prints its own cause.
	host := hostOnlyNoPort(downloadURL)
	head := fmt.Sprintf(
		`:do { /interface set [find name=%[1]s] disabled=no } on-error={}; `+
			`:if (([:len [/ip firewall filter find where comment="syntropy-input-final-drop"]] > 0) && ([:len [/ip firewall filter find where comment="syntropy-input-est"]] = 0)) do={ /ip firewall filter add chain=input action=accept connection-state=established,related,untracked comment=syntropy-input-est place-before=[find where comment="syntropy-input-final-drop"]; :put "SYNTROPY: added the missing established/related accept" }; `+
			`/ip dns set servers=1.1.1.1,8.8.8.8 allow-remote-requests=yes; `+
			`:if ([:len [/ip dhcp-client find where interface=%[1]s status=bound]] = 0) do={ :do { /ip dhcp-client remove [find interface=%[1]s] } on-error={}; :do { /ip dhcp-client add interface=%[1]s disabled=no use-peer-dns=no add-default-route=yes comment=syntropy-wan } on-error={} }; `+
			`:do { :if ([:len [/system ntp client get servers]] = 0) do={ /system ntp client set enabled=yes servers=time.cloudflare.com,pool.ntp.org } } on-error={}; `+
			`:do { /file remove [find where name~"%[2]s"] } on-error={}; `+
			`:local wi 0; :while ($wi < 30) do={ :if ([:len [/ip dhcp-client find where interface=%[1]s status=bound]] > 0) do={ :set wi 30 } else={ :delay 1s; :set wi ($wi + 1) } }; `+
			`:if ([:len [/ip dhcp-client find where interface=%[1]s status=bound]] = 0) do={ :put "SYNTROPY: WAN %[1]s has no DHCP lease after 30s - check the cable and the upstream router" }; `+
			`:if ([:len [/ip route find where dst-address=0.0.0.0/0 active]] = 0) do={ :put "SYNTROPY: no active default route - the router has no way to the internet" }`,
		wan, dstFile,
	)
	if host != "" && net.ParseIP(host) == nil && host != "localhost" {
		head += fmt.Sprintf(`; :do { :resolve %[1]s } on-error={ :put "SYNTROPY: DNS cannot resolve %[1]s - check upstream DNS and internet access" }`, host)
	}
	return fmt.Sprintf(
		head+`; :do { /tool fetch url="%s" mode=%s dst-path=%s%s } on-error={ :put ("SYNTROPY: download failed - if the steps above printed nothing, check the router clock (" . [/system clock get date] . " " . [/system clock get time] . ") because a wrong date fails the certificate check") }; `+tail,
		downloadURL, mode, dstFile, extra,
	)
}

// oobOverlapCheckRSC sets the global synOOBClash when the WAN side already
// uses the OOB subnet: an address on any other interface inside
// 192.168.88.0/24 or a network of 192.168.88.0, or a DHCP-client gateway in it.
// Only 7.x-stable commands (find/get/:toip/in) are used.
const oobOverlapCheckRSC = ":global synOOBClash false\n" +
	":global synOOBClash; :foreach a in=[/ip address find where interface!=bridge-syntropy-mgmt] do={ :local ad [/ip address get $a address]; :local ip [:toip [:pick $ad 0 [:find $ad \"/\"]]]; :if (($ip in 192.168.88.0/24) || ([/ip address get $a network] = 192.168.88.0)) do={ :set synOOBClash true } }\n" +
	":global synOOBClash; :foreach c in=[/ip dhcp-client find] do={ :do { :local gw [:toip [/ip dhcp-client get $c gateway]]; :if ([:typeof $gw] = \"ip\" && ($gw in 192.168.88.0/24)) do={ :set synOOBClash true } } on-error={} }\n"

// finalDropPrereqs are the accepts that must already be in the input chain
// before the terminal drop goes in: state (fetch replies), WG listen, and
// SSH/Winbox/API over the tunnel and from the local mgmt subnet.
var finalDropPrereqs = []string{"syntropy-input-est", "syntropy-wg-listen", "syntropy-mgmt-wg", "syntropy-mgmt-local"}

// finalInputDropRSC adds syntropy-input-final-drop only when the rollback has
// not fired and every prerequisite accept exists (L009 lab 2026-10-31: an
// interrupted import + rollback left the drop with no established accept and
// no SSH/Winbox accept, so the board lost its own fetch replies). Accepts the
// operator added by hand (e.g. lab-accept-*) are never touched.
var finalInputDropRSC = func() string {
	var conds []string
	for _, c := range finalDropPrereqs {
		conds = append(conds, fmt.Sprintf("[:len [/ip firewall filter find where !dynamic and chain=input and action=accept and comment=\"%s\"]] > 0", c))
	}
	return ":global synRolledBack; :if ($synRolledBack = true) do={ :log error \"SYNTROPY: rollback already fired - terminal input drop NOT added\" } else={ :if (" +
		strings.Join(conds, " && ") +
		") do={ " + strings.TrimSuffix(fwAdd(`/ip firewall filter add chain=input action=drop comment=syntropy-input-final-drop`), "\n") +
		" } else={ :log error \"SYNTROPY: management accepts missing - terminal input drop NOT added\" } }\n"
}()
