package fleet

import (
	"fmt"
	"net"
	"strings"
)

// Stage2ValidateInput is the inventory and reserved networks validation uses.
type Stage2ValidateInput struct {
	Inventory       []RouterInterface
	UsedCIDRs       []string // other routers in the org + this tunnel (excluding this spec)
	TunnelCIDR      string
	ProvisionStatus string
	HasApplied      bool
	Applied         Stage2Spec
	// ConfirmWANChange is the operator's explicit OK for a WAN interface or
	// type change against the applied spec (apply only; preview leaves it false).
	ConfirmWANChange bool
}

// ValidateStage2Spec checks operator choices. It never mutates spec besides
// relying on a normalized copy. Blocking problems are severity=error
// (including an unconfirmed WAN change and enabled PPPoE/IPoE); FastTrack
// and syslog notes are warnings.
func ValidateStage2Spec(spec Stage2Spec, in Stage2ValidateInput) []Stage2Issue {
	spec.Normalize()
	var issues []Stage2Issue
	add := func(field, code, sev, msg string) {
		issues = append(issues, Stage2Issue{Field: field, Code: code, Severity: sev, Message: msg})
	}

	if spec.Identity != "" && !identityOK(spec.Identity) {
		add("identity", "identity_invalid", "error", "Router identity must be 2–64 characters of A–Z, a–z, 0–9, dot, underscore or hyphen")
	}

	if spec.WANInterface == "" || !ifaceRe.MatchString(spec.WANInterface) {
		add("wan_interface", "wan_required", "error", "WAN interface is required")
	} else if !inInventory(spec.WANInterface, in.Inventory) && !spec.AllowUnlistedInterfaces {
		add("wan_interface", "wan_unknown", "error", "WAN interface "+spec.WANInterface+" is not in the enrolled inventory")
	}

	switch spec.WANType {
	case WANTypeDHCP:
	case WANTypeStatic:
		if parseMaybeCIDR(spec.WANAddress) == nil {
			add("wan_address", "wan_address_invalid", "error", "Static WAN requires an address in CIDR form (for example 192.0.2.10/24)")
		}
		if net.ParseIP(strings.TrimSpace(spec.WANGateway)) == nil {
			add("wan_gateway", "wan_gateway_invalid", "error", "Static WAN requires a gateway IP")
		}
	case WANTypePPPoE:
		if strings.TrimSpace(spec.WANPPPoEUser) == "" {
			add("wan_pppoe_user", "wan_pppoe_user_required", "error", "PPPoE WAN requires a username")
		}
		if strings.TrimSpace(spec.WANPPPoEPass) == "" && !spec.WANPPPoESet {
			add("wan_pppoe_password", "wan_pppoe_password_required", "error", "PPPoE WAN requires a password")
		}
	default:
		add("wan_type", "wan_type_invalid", "error", "WAN type must be dhcp, static, or pppoe_client")
	}

	if spec.MgmtPort != "" && !ifaceRe.MatchString(spec.MgmtPort) {
		add("mgmt_port", "mgmt_port_invalid", "error", "Management port name is not a valid interface")
	}

	if in.HasApplied && (strings.TrimSpace(in.Applied.WANInterface) != "" || strings.TrimSpace(in.Applied.WANType) != "") {
		ap := in.Applied
		ap.Normalize()
		if (spec.WANType != ap.WANType || spec.WANInterface != ap.WANInterface) && !in.ConfirmWANChange {
			add("wan_type", "wan_change_unconfirmed", "error",
				"Changing the WAN interface or WAN type can drop the management tunnel. Confirm this change to apply it.")
		}
	}

	if spec.SyslogEnabled {
		add("syslog_enabled", "syslog_not_applied", "warning", "Remote syslog is not applied yet.")
	}

	locked := LockedInterfaceNames(spec)
	invSet := inventoryNameSet(in.Inventory)
	enabled := spec.EnabledServices()
	if len(enabled) == 0 {
		add("services", "service_required", "error", "Enable the hotspot")
	}

	seenIfaces := map[string]string{}
	var localCIDRs []string
	extraReserved := append([]*net.IPNet{}, reservedCustomerBlocks...)
	if n := parseMaybeCIDR(in.TunnelCIDR); n != nil {
		extraReserved = append(extraReserved, n)
	}

	for i, svc := range spec.Services {
		prefix := fmt.Sprintf("services[%d]", i)
		if !svc.Enabled {
			continue
		}
		switch svc.Mode {
		case ServiceModeHotspot:
		case ServiceModePPPoE, ServiceModeIPoE:
			add(prefix+".mode", "service_not_available", "error", "PPPoE and IPoE are not available on this router yet. Use hotspot.")
			continue
		default:
			add(prefix+".mode", "mode_invalid", "error", "Unknown service mode "+svc.Mode)
			continue
		}
		if svc.VLANID != 0 && (svc.VLANID < 2 || svc.VLANID > 4094) {
			add(prefix+".vlan_id", "vlan_invalid", "error", "VLAN ID must be empty or between 2 and 4094")
		}
		if len(svc.Interfaces) == 0 && !svc.CompleteSiteKit {
			add(prefix+".interfaces", "ports_required", "error",
				fmt.Sprintf("%s needs at least one customer interface, or enable “complete site kit”", svc.Mode))
		}
		for _, name := range svc.Interfaces {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			if !ifaceRe.MatchString(name) {
				add(prefix+".interfaces", "iface_invalid", "error", "Invalid interface name "+name)
				continue
			}
			if reason, ok := isLockedIface(name, locked); ok {
				add(prefix+".interfaces", "iface_locked", "error",
					name+" cannot be a customer port ("+reason+")")
			}
			if !inInventory(name, in.Inventory) && !spec.AllowUnlistedInterfaces {
				add(prefix+".interfaces", "iface_unknown", "error",
					name+" is not in the enrolled inventory")
			}
			if other, ok := seenIfaces[strings.ToLower(name)]; ok {
				add(prefix+".interfaces", "iface_shared", "error",
					name+" is already used by the "+other+" service")
			} else {
				seenIfaces[strings.ToLower(name)] = svc.Mode
			}
			_ = invSet
		}

		if parseMaybeCIDR(svc.GatewayCIDR) == nil {
			add(prefix+".gateway_cidr", "cidr_invalid", "error",
				fmt.Sprintf("%s gateway must be a CIDR (for example 10.20.0.1/24)", svc.Mode))
		} else {
			if cidrOverlapsReserved(svc.GatewayCIDR, extraReserved) {
				add(prefix+".gateway_cidr", "cidr_reserved", "error",
					svc.GatewayCIDR+" overlaps a reserved network (factory LAN 192.168.88.0/24, the management tunnel, CGNAT 100.64.0.0/10, or a link-local/loopback range)")
			}
			if cidrOverlapsAny(svc.GatewayCIDR, in.UsedCIDRs) {
				add(prefix+".gateway_cidr", "cidr_org_overlap", "error",
					svc.GatewayCIDR+" overlaps another router in this organization or the management tunnel")
			}
			if cidrOverlapsAny(svc.GatewayCIDR, localCIDRs) {
				add(prefix+".gateway_cidr", "cidr_service_overlap", "error",
					svc.GatewayCIDR+" overlaps another service on this router")
			}
			if svc.PoolRanges != "" && !poolInCIDR(svc.PoolRanges, svc.GatewayCIDR) {
				add(prefix+".pool_ranges", "pool_outside_cidr", "error",
					"Address pool "+svc.PoolRanges+" is not inside "+svc.GatewayCIDR)
			}
			if svc.PoolRanges == "" {
				add(prefix+".pool_ranges", "pool_required", "error", "Address pool is required")
			}
			localCIDRs = append(localCIDRs, svc.GatewayCIDR)
		}

		if svc.Mode == ServiceModeHotspot {
			dns := strings.TrimSpace(svc.DNSName)
			if dns == "" {
				add(prefix+".dns_name", "dns_required", "error", "Hotspot DNS name is required")
			}
			for _, host := range svc.WalledGarden {
				if probe, ok := captiveProbeHost(host); ok {
					add(prefix+".walled_garden", "walled_garden_probe", "error",
						host+" covers "+probe+", the address phones check to detect a login page. Allowing it stops the login page from opening.")
				}
			}
			if svc.HTTPS && strings.TrimSpace(svc.Certificate) == "" {
				add(prefix+".https", "https_needs_cert", "error",
					"HTTPS login requires a certificate already on the board (do not use a self-signed default — it breaks captive-portal detection)")
			}
		}
		if svc.Mode == ServiceModePPPoE && strings.TrimSpace(svc.ServiceName) == "" {
			add(prefix+".service_name", "pppoe_service_name", "error", "PPPoE service name is required")
		}
	}

	if spec.Wifi != nil && spec.Wifi.Enabled {
		if strings.TrimSpace(spec.Wifi.SSID) == "" {
			add("wifi.ssid", "ssid_required", "error", "Wi-Fi SSID is required when wireless is enabled")
		}
		if spec.Wifi.Iface != "" {
			if reason, ok := isLockedIface(spec.Wifi.Iface, locked); ok {
				add("wifi.iface", "iface_locked", "error", spec.Wifi.Iface+" cannot be the Wi-Fi radio ("+reason+")")
			}
		}
	}

	// FastTrack note — not an error; defconf is left alone (additive firewall).
	add("firewall", "fasttrack", "warning",
		"No PCQ or queue safety net is installed. Plan speeds come from the voucher via RADIUS (Mikrotik-Rate-Limit). Simple queues do not limit FastTracked traffic — if plan speeds are not enforced after Ready, review the factory fasttrack-connection rule and exclude RADIUS-queued connections. Configuration apply does not add or remove FastTrack rules.")

	return issues
}

func HasBlockingIssues(issues []Stage2Issue) bool {
	for _, iss := range issues {
		if iss.Severity == "error" {
			return true
		}
	}
	return false
}

func BlockingError(issues []Stage2Issue) error {
	if !HasBlockingIssues(issues) {
		return nil
	}
	return &SpecValidationError{Issues: issues}
}

func inInventory(name string, items []RouterInterface) bool {
	if len(items) == 0 {
		// No inventory yet: the wizard should not have opened. Treat as unknown.
		return false
	}
	want := strings.ToLower(strings.TrimSpace(name))
	for _, it := range items {
		if strings.ToLower(it.Name) == want {
			return true
		}
	}
	return false
}

func inventoryNameSet(items []RouterInterface) map[string]RouterInterface {
	out := make(map[string]RouterInterface, len(items))
	for _, it := range items {
		out[strings.ToLower(it.Name)] = it
	}
	return out
}

// ApplyCompleteSiteKit fills empty service interface lists with leftover
// Ethernet ports (not WAN, not mgmt, not already claimed, not wg).
func ApplyCompleteSiteKit(spec *Stage2Spec, inventory []RouterInterface) {
	if spec == nil {
		return
	}
	spec.Normalize()
	locked := LockedInterfaceNames(*spec)
	claimed := map[string]bool{}
	for _, svc := range spec.Services {
		for _, n := range svc.Interfaces {
			claimed[strings.ToLower(strings.TrimSpace(n))] = true
		}
	}
	leftover := func() []string {
		var ports []string
		for _, it := range inventory {
			n := strings.TrimSpace(it.Name)
			if n == "" || it.Disabled {
				continue
			}
			low := strings.ToLower(n)
			if _, ok := isLockedIface(n, locked); ok {
				continue
			}
			if claimed[low] {
				continue
			}
			if isWirelessIface(it) {
				continue
			}
			t := strings.ToLower(it.Type)
			if strings.Contains(t, "bridge") || strings.Contains(t, "vlan") || strings.Contains(t, "wg") {
				continue
			}
			// Copper / SFP physical ports only.
			if strings.HasPrefix(low, "ether") || strings.HasPrefix(low, "sfp") || t == "ether" || t == "ethernet" {
				ports = append(ports, n)
				claimed[low] = true
			}
		}
		return ports
	}
	for i := range spec.Services {
		if !spec.Services[i].Enabled || !spec.Services[i].CompleteSiteKit {
			continue
		}
		if len(spec.Services[i].Interfaces) > 0 {
			continue
		}
		spec.Services[i].Interfaces = leftover()
	}
	spec.Normalize()
}

// captiveProbeHosts are the OS captive-portal probes. Opening any of them in
// the walled garden makes the phone think it is online, so the login page
// never pops up.
var captiveProbeHosts = []string{
	"captive.apple.com", "www.apple.com", "www.appleiphonecell.com", "www.itools.info",
	"www.ibook.info", "www.airport.us", "www.thinkdifferent.us",
	"connectivitycheck.gstatic.com", "connectivitycheck.android.com", "clients3.google.com",
	"www.google.com", "www.gstatic.com",
	"www.msftconnecttest.com", "www.msftncsi.com", "ipv6.msftconnecttest.com",
	"detectportal.firefox.com", "nmcheck.gnome.org", "network-test.debian.org",
}

// captiveProbeHost reports the probe a walled-garden dst-host would allow.
// A plain host matches exactly; "*.example.com" or "*example.com" matches
// its subdomains, as RouterOS dst-host wildcards do.
func captiveProbeHost(entry string) (string, bool) {
	h := strings.ToLower(strings.TrimSpace(entry))
	h = strings.TrimSuffix(h, ".")
	if h == "" {
		return "", false
	}
	wild := strings.HasPrefix(h, "*")
	suffix := strings.TrimPrefix(strings.TrimPrefix(h, "*"), ".")
	for _, p := range captiveProbeHosts {
		if p == h {
			return p, true
		}
		if wild && suffix != "" && (p == suffix || strings.HasSuffix(p, "."+suffix)) {
			return p, true
		}
	}
	return "", false
}
