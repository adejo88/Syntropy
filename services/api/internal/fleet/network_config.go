package fleet

import (
	"fmt"
	"strings"
	"time"
)

// NetworkConfigRequest is Phase B apply payload (Hotspot & PPPoE step).
type NetworkConfigRequest struct {
	Services struct {
		Hotspot bool `json:"hotspot"`
		PPPoE   bool `json:"pppoe"`
	} `json:"services"`
	Hotspot struct {
		AntiSharing  bool   `json:"anti_sharing"`
		DNSName      string `json:"dns_name"`
		GatewayCIDR  string `json:"gateway_cidr"`
		PoolRanges   string `json:"pool_ranges"`
		LeaseTime    string `json:"lease_time"`
		CustomSubnet bool   `json:"custom_subnet"`
	} `json:"hotspot"`
	Bridge struct {
		Name  string   `json:"name"`
		Ports []string `json:"ports"`
	} `json:"bridge"`
	WiFi struct {
		Enabled   bool   `json:"enabled"`
		Interface string `json:"interface"`
		SSID      string `json:"ssid"`
	} `json:"wifi"`
	PPPoE struct {
		Enabled      bool   `json:"enabled"`
		ServiceName  string `json:"service_name"`
		Interface    string `json:"interface"`
		LocalAddress string `json:"local_address"`
	} `json:"pppoe"`
	WANInterface string `json:"wan_interface"`
}

// ApplyReportItem is one line in the success toast / job report.
type ApplyReportItem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	OK      bool   `json:"ok"`
}

// RenderNetworkConfigRSC builds an idempotent Phase-B RouterOS script.
func RenderNetworkConfigRSC(p NetworkConfigRequest, nasID string) (rsc string, report []ApplyReportItem) {
	wan := strings.TrimSpace(p.WANInterface)
	if wan == "" {
		wan = "ether1"
	}
	bridge := strings.TrimSpace(p.Bridge.Name)
	if bridge == "" {
		bridge = "bridge-syntropy-hs"
	}
	hsGW := strings.TrimSpace(p.Hotspot.GatewayCIDR)
	if hsGW == "" {
		if p.Hotspot.CustomSubnet {
			hsGW = "10.54.0.1/16"
		} else {
			hsGW = "10.10.0.1/24"
		}
	}
	hsPool := strings.TrimSpace(p.Hotspot.PoolRanges)
	if hsPool == "" {
		if p.Hotspot.CustomSubnet || strings.Contains(hsGW, "/16") {
			hsPool = "10.54.0.10-10.54.255.250"
		} else {
			hsPool = "10.10.0.10-10.10.0.250"
		}
	}
	lease := strings.TrimSpace(p.Hotspot.LeaseTime)
	if lease == "" {
		lease = "1h"
	}
	hsNet, hsGWIP := splitCIDR(hsGW)
	ports := filterBridgePorts(p.Bridge.Ports, wan)
	dnsName := strings.TrimSpace(p.Hotspot.DNSName)

	enableHS := p.Services.Hotspot
	enablePPPoE := p.Services.PPPoE || p.PPPoE.Enabled
	// Default hotspot on if neither explicitly set (backward-friendly)
	if !enableHS && !enablePPPoE {
		enableHS = true
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# =============================================================================\n")
	fmt.Fprintf(&b, "# Syntropy Phase-B network config — RouterOS 7+\n")
	fmt.Fprintf(&b, "# nas-id=%s  generated-at=%s\n", nasID, time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "# bridge=%s  wan=%s  hotspot=%v  pppoe=%v\n", bridge, wan, enableHS, enablePPPoE)
	fmt.Fprintf(&b, "# =============================================================================\n\n")

	// Bridge
	b.WriteString("# --- Bridge ---\n")
	fmt.Fprintf(&b, ":do { /interface bridge add name=%s comment=syntropy-hotspot } on-error={}\n", bridge)
	report = append(report, ApplyReportItem{Code: "bridge", Message: "Bridge created / ensured: " + bridge, OK: true})

	// Ports
	b.WriteString("# --- Bridge ports (customer LAN/WLAN; never WAN) ---\n")
	b.WriteString("/interface bridge port remove [find comment=syntropy-hs-port]\n")
	if len(ports) == 0 {
		b.WriteString("# WARNING: no ports selected — clients will not bridge until ports are added\n")
		report = append(report, ApplyReportItem{Code: "ports", Message: "No bridge ports selected", OK: false})
	} else {
		for _, ifc := range ports {
			fmt.Fprintf(&b, ":do { /interface bridge port add bridge=%s interface=%s comment=syntropy-hs-port } on-error={}\n", bridge, ifc)
		}
		report = append(report, ApplyReportItem{
			Code: "ports", Message: "Bridge ports added: " + strings.Join(ports, ", "), OK: true,
		})
	}

	// Addressing + DHCP
	b.WriteString("\n# --- Gateway IP, pool, DHCP ---\n")
	b.WriteString("/ip address remove [find comment=syntropy-hs-gateway]\n")
	fmt.Fprintf(&b, "/ip address add address=%s interface=%s comment=syntropy-hs-gateway\n", hsGW, bridge)
	b.WriteString("/ip pool remove [find name=hs-pool]\n")
	fmt.Fprintf(&b, "/ip pool add name=hs-pool ranges=%s\n", hsPool)
	b.WriteString("/ip dhcp-server remove [find name=hs-dhcp]\n")
	b.WriteString("/ip dhcp-server network remove [find comment=syntropy-hs]\n")
	fmt.Fprintf(&b, "/ip dhcp-server add name=hs-dhcp interface=%s address-pool=hs-pool disabled=no lease-time=%s authoritative=yes comment=syntropy-hs\n", bridge, lease)
	dnsForNet := strings.TrimSpace(p.Hotspot.DNSName)
	if dnsForNet == "" {
		dnsForNet = "login.hotspot"
	}
	fmt.Fprintf(&b, "/ip dhcp-server network add address=%s gateway=%s dns-server=%s domain=%s comment=syntropy-hs\n", hsNet, hsGWIP, hsGWIP, dnsForNet)
	report = append(report,
		ApplyReportItem{Code: "ip_pool", Message: "IP pool created: " + hsPool, OK: true},
		ApplyReportItem{Code: "ip_address", Message: "IP address assigned to bridge: " + hsGW, OK: true},
		ApplyReportItem{Code: "dhcp", Message: "DHCP server configured on " + bridge, OK: true},
	)

	// Hotspot DNS + profile + server (aligned with bootstrap v8)
	if enableHS {
		if dnsName == "" {
			dnsName = "login.hotspot"
		}
		b.WriteString("\n# --- Hotspot DNS (dns-name → gateway) ---\n")
		b.WriteString("/ip dns static remove [find comment=syntropy-hs-dns]\n")
		fmt.Fprintf(&b, "/ip dns static add name=%s address=%s comment=syntropy-hs-dns\n", dnsName, hsGWIP)
		b.WriteString("/ip dns set allow-remote-requests=yes\n")
		// Re-assert DHCP DNS = gateway
		b.WriteString("/ip dhcp-server network remove [find comment=syntropy-hs]\n")
		fmt.Fprintf(&b, "/ip dhcp-server network add address=%s gateway=%s dns-server=%s domain=%s comment=syntropy-hs\n",
			hsNet, hsGWIP, hsGWIP, dnsName)

		b.WriteString("\n# --- Hotspot profile + server ---\n")
		b.WriteString("/ip hotspot remove [find name=hs-syntropy]\n")
		b.WriteString("/ip hotspot profile remove [find name=syntropy-profile]\n")
		fmt.Fprintf(&b, "/ip hotspot profile add name=syntropy-profile use-radius=yes nas-port-type=wireless-802.11 radius-accounting=yes \\\n")
		fmt.Fprintf(&b, "    radius-interim-update=2m login-by=http-chap,http-pap,cookie,mac-cookie \\\n")
		fmt.Fprintf(&b, "    http-cookie-lifetime=1d html-directory=hotspot \\\n")
		fmt.Fprintf(&b, "    hotspot-address=%s dns-name=%s\n", hsGWIP, dnsName)
		b.WriteString(":do { /ip hotspot profile set [find name=syntropy-profile] open-status-page=http-login } on-error={}\n")
		// /ip hotspot has no "comment" on many ROS 7 builds
		fmt.Fprintf(&b, "/ip hotspot add name=hs-syntropy interface=%s profile=syntropy-profile disabled=no address-pool=hs-pool idle-timeout=5m\n", bridge)
		b.WriteString(":do { /ip hotspot user profile set [find name=default] session-timeout=0s idle-timeout=none shared-users=1 } on-error={}\n")
		fmt.Fprintf(&b, "/ip hotspot walled-garden ip remove [find comment=syntropy-hs-self]\n")
		fmt.Fprintf(&b, "/ip hotspot walled-garden ip add dst-address=%s comment=syntropy-hs-self\n", hsGWIP)
		report = append(report,
			ApplyReportItem{Code: "hotspot", Message: "Hotspot server configured (dns-name=" + dnsName + ")", OK: true},
			ApplyReportItem{Code: "hotspot_dns", Message: "Static DNS " + dnsName + " → " + hsGWIP, OK: true},
			ApplyReportItem{Code: "profile_hygiene", Message: "Session limit removed from default user profile", OK: true},
		)
	}

	// PPPoE
	if enablePPPoE {
		svc := strings.TrimSpace(p.PPPoE.ServiceName)
		if svc == "" {
			svc = "syntropy"
		}
		ifc := strings.TrimSpace(p.PPPoE.Interface)
		if ifc == "" {
			ifc = bridge
		}
		local := strings.TrimSpace(p.PPPoE.LocalAddress)
		if local == "" {
			local = hsGWIP
		}
		b.WriteString("\n# --- PPPoE server ---\n")
		b.WriteString("/interface pppoe-server server remove [find comment=syntropy-pppoe]\n")
		b.WriteString("/ip pool remove [find name=pppoe-pool]\n")
		// Small pool for PPPoE framed addresses adjacent to HS net when possible
		fmt.Fprintf(&b, "/ip pool add name=pppoe-pool ranges=%s\n", hsPool)
		fmt.Fprintf(&b, "/interface pppoe-server server add service-name=%s interface=%s default-profile=default authentication=radius \\\n", svc, ifc)
		fmt.Fprintf(&b, "    one-session-per-host=yes max-mtu=1480 max-mru=1480 disabled=no comment=syntropy-pppoe\n")
		// Ensure RADIUS service includes ppp
		b.WriteString(":do { /radius set [find comment=syntropy] service=hotspot,login,ppp } on-error={}\n")
		_ = local
		report = append(report, ApplyReportItem{Code: "pppoe", Message: "PPPoE server configured on " + ifc, OK: true})
	}

	// WiFi
	if p.WiFi.Enabled || strings.TrimSpace(p.WiFi.SSID) != "" {
		wifiIface := strings.TrimSpace(p.WiFi.Interface)
		if wifiIface == "" {
			wifiIface = "wlan1"
		}
		ssid := strings.TrimSpace(p.WiFi.SSID)
		if ssid == "" {
			ssid = "Syntropy Free WiFi"
		}
		b.WriteString("\n# --- Open WiFi (captive portal) ---\n")
		fmt.Fprintf(&b, ":do { /interface wireless set [find default-name=%s] mode=ap-bridge ssid=\"%s\" disabled=no band=2ghz-b/g/n } on-error={}\n", wifiIface, escapeRSC(ssid))
		fmt.Fprintf(&b, ":do { /interface wireless set [find name=%s] mode=ap-bridge ssid=\"%s\" disabled=no } on-error={}\n", wifiIface, escapeRSC(ssid))
		fmt.Fprintf(&b, ":do { /interface wireless security-profiles set [find default] mode=none } on-error={}\n")
		fmt.Fprintf(&b, ":do { /interface bridge port add bridge=%s interface=%s comment=syntropy-hs-port } on-error={}\n", bridge, wifiIface)
		report = append(report, ApplyReportItem{Code: "wifi", Message: "WiFi SSID configured: " + ssid, OK: true})
	}

	// Anti-sharing mangle (one voucher ≈ one device via connection-limit style mark)
	if p.Hotspot.AntiSharing && enableHS {
		b.WriteString("\n# --- Anti-sharing protection (mangle) ---\n")
		b.WriteString("/ip firewall mangle remove [find comment~\"syntropy-antishare-\"]\n")
		// Mark HTTP auth flows; limit concurrent hosts per hotspot user is primarily RADIUS shared-users.
		// Mangle supplements by dropping excessive new connections from hotspot clients when marked.
		fmt.Fprintf(&b, "/ip firewall mangle add chain=prerouting in-interface=%s action=mark-connection \\\n", bridge)
		b.WriteString("    new-connection-mark=syntropy-hs-conn passthrough=yes comment=syntropy-antishare-mark\n")
		fmt.Fprintf(&b, "/ip firewall filter add chain=forward in-interface=%s connection-mark=syntropy-hs-conn \\\n", bridge)
		b.WriteString("    connection-limit=40,32 action=drop comment=syntropy-antishare-limit\n")
		b.WriteString("/ip firewall filter move [find comment~\"syntropy-antishare-\"] 0\n")
		report = append(report, ApplyReportItem{Code: "anti_sharing", Message: "Anti-sharing protection enabled", OK: true})
	}

	// NTP health (idempotent)
	b.WriteString("\n# --- NTP ensure ---\n")
	b.WriteString("/system ntp client set enabled=yes\n")
	report = append(report, ApplyReportItem{Code: "ntp", Message: "NTP configured", OK: true})

	// Identity reminder
	if nasID != "" {
		fmt.Fprintf(&b, "\n/system identity set name=\"%s\"\n", nasID)
	}

	// WireGuard health is cloud-side; note in report
	report = append(report, ApplyReportItem{Code: "wg_health", Message: "WireGuard health check scheduled (cloud)", OK: true})

	svcParts := []string{}
	if enableHS {
		svcParts = append(svcParts, "hotspot")
	}
	if enablePPPoE {
		svcParts = append(svcParts, "pppoe")
	}
	report = append([]ApplyReportItem{{
		Code: "services", Message: "Services: " + strings.Join(svcParts, ", "), OK: true,
	}}, report...)

	b.WriteString("\n# =============================================================================\n")
	b.WriteString("# Phase-B complete. Clients on bridge ports should receive DHCP and hit Gate.\n")
	b.WriteString("# =============================================================================\n")
	return b.String(), report
}

// DefaultInterfaceInventory returns a sensible MikroTik port template when live detect is unavailable.
func DefaultInterfaceInventory(wan string) []RouterInterface {
	if wan == "" {
		wan = "ether1"
	}
	names := []string{"ether1", "ether2", "ether3", "ether4", "ether5", "wlan1"}
	var out []RouterInterface
	for _, n := range names {
		out = append(out, RouterInterface{
			Name:           n,
			Type:           ifaceType(n),
			Running:        true,
			IsWANCandidate: n == wan,
			Disabled:       false,
			Source:         "default_template",
		})
	}
	return out
}

func ifaceType(name string) string {
	if strings.HasPrefix(name, "wlan") || strings.HasPrefix(name, "wifi") {
		return "wlan"
	}
	if strings.HasPrefix(name, "ether") {
		return "ether"
	}
	if strings.HasPrefix(name, "bridge") {
		return "bridge"
	}
	return "other"
}

// RouterInterface is a live or templated board port.
type RouterInterface struct {
	Name           string  `json:"name"`
	Type           string  `json:"type"`
	Running        bool    `json:"running"`
	IsWANCandidate bool    `json:"is_wan_candidate"`
	Bridge         *string `json:"bridge,omitempty"`
	Disabled       bool    `json:"disabled"`
	Source         string  `json:"source"` // live | cached | default_template | hub
}
