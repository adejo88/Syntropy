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
	// AccessPointUplinks is filled from router_access_points before apply.
	// A client value is overwritten so the trunk list matches the database.
	AccessPointUplinks []string `json:"access_point_uplinks,omitempty"`
}

// ApplyReportItem is one line in the success toast / job report.
type ApplyReportItem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	OK      bool   `json:"ok"`
}

// NetworkConfigOps is the single source of truth for Phase-B configuration:
// the hub push (typed ops over WG) and the zero-touch fallback RSC (opsToRSC)
// both derive from it.
func NetworkConfigOps(p NetworkConfigRequest, nasID string) []ConfigOp {
	ops, _ := networkConfigPlan(p, nasID)
	return ops
}

// networkConfigPlan builds the ordered op list (removes → adds → sets, every
// op idempotent so retry-after-fix converges) plus the human report.
func networkConfigPlan(p NetworkConfigRequest, nasID string) ([]ConfigOp, []ApplyReportItem) {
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
	dnsForNet := dnsName
	if dnsForNet == "" {
		dnsForNet = DefaultHotspotDNSName
	}

	enableHS := p.Services.Hotspot
	enablePPPoE := p.Services.PPPoE || p.PPPoE.Enabled
	// Default hotspot on if neither explicitly set (backward-friendly)
	if !enableHS && !enablePPPoE {
		enableHS = true
	}

	var ops []ConfigOp
	report := []ApplyReportItem{{
		Code: "services",
		Message: "Services: " + strings.Join(func() []string {
			var parts []string
			if enableHS {
				parts = append(parts, "hotspot")
			}
			if enablePPPoE {
				parts = append(parts, "pppoe")
			}
			return parts
		}(), ", "),
		OK: true,
	}}

	// --- Bridge ---
	// Set, don't remove. Deleting the bridge orphans the gateway address,
	// DHCP server, and firewall rules on the old interface id. The add is
	// not optional: a real create failure must stop the batch before the
	// gateway is moved onto a missing interface. "already exists" is a
	// success in the hub, and the script wrapper still tolerates a retry.
	// proxy-arp lives on the guest VLAN interface, not the bridge.
	ops = append(ops,
		setOp("/interface/bridge", map[string]string{"name": bridge}, map[string]string{
			"arp": "enabled", "comment": "syntropy-hotspot", "disabled": "no",
		}),
		addOp("/interface/bridge", map[string]string{
			"name": bridge, "arp": "enabled", "comment": "syntropy-hotspot",
		}),
		addOp("/interface/vlan", map[string]string{
			"name": GuestVLANName, "interface": bridge, "vlan-id": fmt.Sprint(GuestVLANID),
			"arp": "proxy-arp", "comment": "syntropy-hs-vlan",
		}),
		setOp("/interface/vlan", map[string]string{"name": GuestVLANName}, map[string]string{
			"interface": bridge, "vlan-id": fmt.Sprint(GuestVLANID), "arp": "proxy-arp",
		}),
	)
	ops = append(ops, ensureManagementPlaneOps()...)
	report = append(report, ApplyReportItem{Code: "bridge", Message: "Bridge ensured (not recreated): " + bridge, OK: true})

	// --- Bridge ports (customer LAN/WLAN; never WAN) ---
	uplinkSet := map[string]bool{}
	for _, port := range distinctPorts(p.AccessPointUplinks) {
		uplinkSet[port] = true
	}
	if len(ports) == 0 {
		// Do not delete the ports the seed already installed. An empty
		// form used to rmWhere every syntropy-hs-port and then fail the
		// address add against a bridge the optional create had hidden.
		report = append(report, ApplyReportItem{Code: "ports", Message: "No bridge ports selected", OK: false})
	} else {
		ops = append(ops,
			rmWhere("/interface/bridge/port", map[string]string{"comment": "syntropy-hs-port"}),
			rmWhere("/interface/bridge/port", map[string]string{"comment": "syntropy-ap-port"}),
		)
		for _, ifc := range ports {
			frame := "admit-only-untagged-and-priority-tagged"
			comment := "syntropy-hs-port"
			if uplinkSet[ifc] {
				frame = "admit-all"
				comment = "syntropy-ap-port"
			}
			// A customer port often still sits on the factory bridge.
			// RouterOS refuses the add until that membership is gone.
			ops = append(ops,
				rmWhere("/interface/bridge/port", map[string]string{"interface": ifc}),
				addOp("/interface/bridge/port", map[string]string{
					"bridge": bridge, "interface": ifc, "pvid": fmt.Sprint(GuestVLANID),
					"frame-types": frame, "ingress-filtering": "yes", "comment": comment,
				}),
			)
		}
		report = append(report, ApplyReportItem{
			Code: "ports", Message: "Bridge ports added: " + strings.Join(ports, ", "), OK: true,
		})
	}

	// Arm the flat-bridge restore before the gateway leaves the bridge.
	// Disarm only after vlan-filtering=yes, which is the last successful op.
	ops = append(ops, armVLANRollbackOps(hsGW)...)
	ops = append(ops, lanMembershipOps()...)

	// --- Gateway IP, pool, DHCP ---
	ops = append(ops,
		rmWhere("/ip/address", map[string]string{"comment": "syntropy-hs-gateway"}),
		addOp("/ip/address", map[string]string{"address": hsGW, "interface": GuestVLANName, "comment": "syntropy-hs-gateway"}),
		rmWhere("/ip/pool", map[string]string{"name": "hs-pool"}),
		addOp("/ip/pool", map[string]string{"name": "hs-pool", "ranges": hsPool}),
		rmWhere("/ip/dhcp-server", map[string]string{"name": "hs-dhcp"}),
		rmWhere("/ip/dhcp-server/network", map[string]string{"comment": "syntropy-hs"}),
		addOp("/ip/dhcp-server", map[string]string{
			"name": "hs-dhcp", "interface": GuestVLANName, "address-pool": "hs-pool",
			"disabled": "no", "lease-time": lease, "authoritative": "yes", "comment": "syntropy-hs",
		}),
		addOp("/ip/dhcp-server/network", map[string]string{
			"address": hsNet, "gateway": hsGWIP, "dns-server": hsGWIP, "domain": dnsForNet, "comment": "syntropy-hs",
		}),
	)
	report = append(report,
		ApplyReportItem{Code: "ip_pool", Message: "IP pool created: " + hsPool, OK: true},
		ApplyReportItem{Code: "ip_address", Message: "IP address assigned to guest VLAN: " + hsGW, OK: true},
		ApplyReportItem{Code: "dhcp", Message: "DHCP server configured on " + GuestVLANName, OK: true},
	)

	// --- Hotspot DNS + profile + server (aligned with bootstrap v8) ---
	if enableHS {
		profileDNS := dnsName
		if profileDNS == "" {
			profileDNS = DefaultHotspotDNSName
		}
		ops = append(ops,
			rmWhere("/ip/dns/static", map[string]string{"comment": "syntropy-hs-dns"}),
			addOp("/ip/dns/static", map[string]string{"name": profileDNS, "address": hsGWIP, "comment": "syntropy-hs-dns"}),
			rmWhere("/ip/hotspot", map[string]string{"name": "hs-syntropy"}),
			rmWhere("/ip/hotspot/profile", map[string]string{"name": "syntropy-profile"}),
			addOp("/ip/hotspot/profile", map[string]string{
				"name": "syntropy-profile", "use-radius": "yes", "nas-port-type": "wireless-802.11",
				"radius-accounting": "yes", "radius-interim-update": RadiusInterim,
				"login-by": "http-pap,cookie,mac-cookie", "http-cookie-lifetime": "1d",
				"html-directory": "hotspot", "hotspot-address": hsGWIP, "dns-name": profileDNS,
			}),
			// No open-status-page here: it is a /ip/hotspot/user/profile
			// parameter, and RouterOS rejects it on the server profile.
			setOp("/ip/hotspot/user/profile", map[string]string{"name": "default"}, map[string]string{
				"session-timeout": "0s", "idle-timeout": "none", "shared-users": "unlimited",
			}),
			addOp("/ip/hotspot", map[string]string{
				"name": "hs-syntropy", "interface": GuestVLANName, "profile": "syntropy-profile",
				"disabled": "no", "address-pool": "hs-pool", "idle-timeout": "5m", "keepalive-timeout": "none",
			}),
		)
		if p.Hotspot.AntiSharing {
			ops = append(ops, singleDeviceOps(GuestVLANName)...)
		}
		report = append(report,
			ApplyReportItem{Code: "hotspot", Message: "Hotspot server configured (dns-name=" + profileDNS + ")", OK: true},
			ApplyReportItem{Code: "hotspot_dns", Message: "Static DNS " + profileDNS + " → " + hsGWIP, OK: true},
			ApplyReportItem{Code: "profile_hygiene", Message: "Session limit removed from default user profile", OK: true},
		)
		if enableHS && p.Hotspot.AntiSharing {
			report = append(report, ApplyReportItem{
				Code:    "single_device",
				Message: "Tethering/hotspot-share block + shared-users=1",
				OK:      true,
			})
		}
	}

	// --- PPPoE ---
	if enablePPPoE {
		svc := strings.TrimSpace(p.PPPoE.ServiceName)
		if svc == "" {
			svc = "syntropy"
		}
		ifc := strings.TrimSpace(p.PPPoE.Interface)
		if ifc == "" {
			ifc = bridge
		}
		ops = append(ops,
			rmWhere("/ip/pool", map[string]string{"name": "pppoe-pool"}),
			addOp("/ip/pool", map[string]string{"name": "pppoe-pool", "ranges": hsPool}),
			rmWhere("/interface/pppoe-server/server", map[string]string{"comment": "syntropy-pppoe"}),
			addOp("/interface/pppoe-server/server", map[string]string{
				"service-name": svc, "interface": ifc, "default-profile": "default",
				"authentication": "radius", "one-session-per-host": "yes",
				"max-mtu": "1480", "max-mru": "1480", "disabled": "no", "comment": "syntropy-pppoe",
			}),
		)
		report = append(report, ApplyReportItem{Code: "pppoe", Message: "PPPoE server configured on " + ifc, OK: true})
	}

	// --- WiFi ---
	if p.WiFi.Enabled || strings.TrimSpace(p.WiFi.SSID) != "" {
		wifiIface := strings.TrimSpace(p.WiFi.Interface)
		if wifiIface == "" {
			wifiIface = "wlan1"
		}
		ssid := strings.TrimSpace(p.WiFi.SSID)
		if ssid == "" {
			ssid = DefaultGuestSSID
		}
		// Hardware-dependent ops (radios may not exist on every board) are
		// Optional: a trap is reported as a note, never fails the batch —
		// matching the zero-touch on-error={} convergence.
		opt := func(op ConfigOp) ConfigOp { op.Optional = true; return op }
		// Device-verified (hAP ax2, ROS 7.x, 2026-10-06): the wifi package
		// requires mode=ap ("ap-bridge" is a legacy-wireless value and a hard
		// syntax error here), and the radio targeted is ONLY the named one
		// (RB-10) — the hardcoded wifi1/wifi2 sweep touched radios the caller
		// never asked for.
		wifiOps := []ConfigOp{
			rmWhere("/interface/wireless/security-profiles", map[string]string{"name": "syntropy-hs-open"}),
			addOp("/interface/wireless/security-profiles", map[string]string{"name": "syntropy-hs-open", "mode": "none"}),
			setOp("/interface/wireless", map[string]string{"default-name": wifiIface}, map[string]string{
				"mode": "ap-bridge", "ssid": ssid, "security-profile": "syntropy-hs-open",
				"disabled": "no", "band": "2ghz-b/g/n",
			}),
			setOp("/interface/wireless", map[string]string{"name": wifiIface}, map[string]string{
				"mode": "ap-bridge", "ssid": ssid, "security-profile": "syntropy-hs-open", "disabled": "no",
			}),
			rmWhere("/interface/wifi/security", map[string]string{"name": "syntropy-guest-open"}),
			addOp("/interface/wifi/security", map[string]string{"name": "syntropy-guest-open", "authentication-types": ""}),
			rmWhere("/interface/wifi/configuration", map[string]string{"name": "syntropy-guest-cfg"}),
			addOp("/interface/wifi/configuration", map[string]string{
				"name": "syntropy-guest-cfg", "ssid": ssid, "security": "syntropy-guest-open", "mode": "ap",
			}),
			setOp("/interface/wifi", map[string]string{"name": wifiIface}, map[string]string{"configuration": "syntropy-guest-cfg", "disabled": "no"}),
		}
		for i := range wifiOps {
			wifiOps[i] = opt(wifiOps[i])
		}
		ops = append(ops, wifiOps...)
		// The radio joins the bridge only when the operator selected it.
		// Guessing wlan1 here put a missing interface into the VLAN table,
		// and that add is not optional, so the whole apply failed. On the
		// L009 the radio is wifi1.
		report = append(report, ApplyReportItem{Code: "wifi", Message: "WiFi SSID configured: " + ssid, OK: true})
	}

	// --- NTP health (idempotent) ---
	ops = append(ops, setOp("/system/ntp/client", nil, map[string]string{"enabled": "yes"}))
	report = append(report, ApplyReportItem{Code: "ntp", Message: "NTP configured", OK: true})

	// --- RADIUS incoming (CoA / Disconnect on UDP 3799) ---
	ops = append(ops, setOp("/radius/incoming", nil, map[string]string{
		"accept": "yes",
		"port":   "3799",
	}))
	report = append(report, ApplyReportItem{Code: "radius_incoming", Message: "RADIUS CoA listener enabled on port 3799", OK: true})

	// --- Identity ---
	if nasID != "" {
		ops = append(ops, setOp("/system/identity", nil, map[string]string{"name": nasID}))
	}

	// WireGuard health is cloud-side; note in report
	report = append(report, ApplyReportItem{Code: "wg_health", Message: "WireGuard health check scheduled (cloud)", OK: true})

	vlanPorts := append([]string{}, ports...)
	vlanPorts = append(vlanPorts, p.AccessPointUplinks...)
	ops = append(ops, bridgeVLANOps(vlanPorts, p.AccessPointUplinks)...)
	if enableHS {
		// State + tunnel management accepts before any guest rule, and the
		// terminal input drop only as the very last op (input_chain.go).
		ops = append(ops, inputMgmtAcceptOps()...)
		ops = append(ops, guestPlaneFirewallOps(hsNet)...)
	}
	// Filtering is the last mutating op. A failure earlier leaves the bridge
	// flat and the rollback scheduler armed. Disarm runs only after filtering
	// is accepted, because the hub stops the batch on the first failure.
	ops = append(ops, setOp("/interface/bridge", map[string]string{"name": bridge}, map[string]string{
		"vlan-filtering": "yes",
	}))
	ops = append(ops, disarmVLANRollbackOps()...)
	if enableHS {
		ops = append(ops, terminalInputDropOp())
	}

	return ops, report
}

// RenderNetworkConfigRSC builds an idempotent Phase-B RouterOS script.
// Derived from NetworkConfigOps via opsToRSC so push and fallback cannot drift.
func RenderNetworkConfigRSC(p NetworkConfigRequest, nasID string) (rsc string, report []ApplyReportItem) {
	wan := strings.TrimSpace(p.WANInterface)
	if wan == "" {
		wan = "ether1"
	}
	bridge := strings.TrimSpace(p.Bridge.Name)
	if bridge == "" {
		bridge = "bridge-syntropy-hs"
	}
	enableHS := p.Services.Hotspot
	enablePPPoE := p.Services.PPPoE || p.PPPoE.Enabled
	if !enableHS && !enablePPPoE {
		enableHS = true
	}

	ops, report := networkConfigPlan(p, nasID)

	var b strings.Builder
	fmt.Fprintf(&b, "# =============================================================================\n")
	fmt.Fprintf(&b, "# Syntropy Phase-B network config — RouterOS 7+\n")
	fmt.Fprintf(&b, "# identity=%s  generated-at=%s\n", nasID, time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "# bridge=%s  wan=%s  hotspot=%v  pppoe=%v\n", bridge, wan, enableHS, enablePPPoE)
	fmt.Fprintf(&b, "# =============================================================================\n\n")

	b.WriteString(opsToRSC(ops))

	b.WriteString("\n# =============================================================================\n")
	b.WriteString("# Phase-B complete. Clients on bridge ports should receive DHCP and hit Gate.\n")
	b.WriteString("# =============================================================================\n")
	return b.String(), report
}

// DefaultInterfaceInventory returns a comprehensive MikroTik port template when live detect is unavailable.
func DefaultInterfaceInventory(wan string) []RouterInterface {
	if wan == "" {
		wan = "ether1"
	}
	names := []string{
		"ether1", "ether2", "ether3", "ether4", "ether5",
		"ether6", "ether7", "ether8", "ether9", "ether10",
		"sfp1", "wlan1", "wlan2", "wifi1", "wifi2",
	}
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
	n := strings.ToLower(name)
	if strings.HasPrefix(n, "wlan") || strings.HasPrefix(n, "wifi") {
		return "wlan"
	}
	if strings.HasPrefix(n, "ether") || strings.HasPrefix(n, "sfp") || strings.HasPrefix(n, "qsfp") || strings.HasPrefix(n, "combo") {
		return "ether"
	}
	if strings.HasPrefix(n, "bridge") {
		return "bridge"
	}
	if strings.HasPrefix(n, "wg") || strings.HasPrefix(n, "wireguard") {
		return "wireguard"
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
