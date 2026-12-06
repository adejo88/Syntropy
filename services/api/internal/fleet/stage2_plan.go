package fleet

import (
	"fmt"
	"net"
	"strings"
)

// Stage2Step is one idempotent, verified push over the management tunnel.
type Stage2Step struct {
	ID   string     `json:"id"`
	Name string     `json:"name"`
	Beta bool       `json:"beta,omitempty"`
	Ops  []ConfigOp `json:"-"`
}

// Stage2PlanMeta is returned to the wizard preview (ops omitted — they
// can contain RADIUS secrets).
type Stage2PlanMeta struct {
	Steps    []Stage2StepMeta `json:"steps"`
	Warnings []string         `json:"warnings,omitempty"`
}

// Stage2StepMeta is the secret-free description of a plan step.
type Stage2StepMeta struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Beta    bool   `json:"beta,omitempty"`
	OpCount int    `json:"op_count"`
}

// CoAIncomingPort is the UDP port this fleet's CoA sender uses first
// (services/api outbox and hub-agent default to 3799). Official RouterOS
// /radius incoming defaults to 1700; we pin 3799 so it matches the sender.
const CoAIncomingPort = "3799"

// Stage2Plan builds the additive stage-2 sequence from the operator's
// desired-state spec. Customer Ethernet is only claimed when the operator
// named ports or opted into complete_site_kit — we never auto-enslave
// ether3–8. Factory 192.168.88.1 and admin/MAC-Winbox are left alone until
// the last, handshake-gated steps.
//
// Device sharing and plan speeds are NOT configured here; they come from
// the voucher/plan via RADIUS (Mikrotik-Rate-Limit, Simultaneous-Use).
func Stage2Plan(spec Stage2Spec, tunnelIP, hubAddr, radiusHost string, radiusAuth, radiusAcct int, radiusSecret, edgeUser, macAuth, adminUser string) []Stage2Step {
	spec.Normalize()
	// PPPoE and IPoE are not tested on hardware yet. Validation blocks them
	// (service_not_available); the plan also ignores them so no PPPoE or IPoE
	// ops, ports, firewall rows, or RADIUS services are emitted for them.
	services := make([]Stage2Service, len(spec.Services))
	copy(services, spec.Services)
	for i := range services {
		if services[i].Mode == ServiceModePPPoE || services[i].Mode == ServiceModeIPoE {
			services[i].Enabled = false
		}
	}
	spec.Services = services
	wan := sanitizeWANIface(spec.WANInterface)
	if wan == "" {
		wan = "ether1"
	}

	var steps []Stage2Step

	if id := strings.TrimSpace(spec.Identity); id != "" {
		steps = append(steps, Stage2Step{ID: "identity", Name: "Set RouterOS identity", Ops: []ConfigOp{
			setOp("/system/identity", nil, map[string]string{"name": id}),
		}})
	}

	tz := strings.TrimSpace(spec.Timezone)
	if tz == "" {
		tz = DefaultTimezone
	}
	ntpOps := []ConfigOp{
		setOp("/system/clock", nil, map[string]string{"time-zone-name": tz}),
		setOp("/system/ntp/client", nil, map[string]string{"enabled": "yes"}),
	}
	for _, srv := range splitComma(spec.NTPServers) {
		if srv == "" {
			continue
		}
		ntpOps = append(ntpOps,
			rmWhere("/system/ntp/client/servers", map[string]string{"address": srv}),
			addOp("/system/ntp/client/servers", map[string]string{"address": srv}),
		)
	}
	steps = append(steps, Stage2Step{ID: "ntp", Name: "Timezone and NTP", Ops: ntpOps})

	if wanSteps := planWAN(spec, wan); len(wanSteps.Ops) > 0 {
		steps = append(steps, wanSteps)
	}

	// Collect every customer port (all enabled services) and detach from
	// the factory bridge first (C2).
	ports := customerPorts(spec, wan)
	if len(ports) > 0 {
		var ops []ConfigOp
		for _, p := range ports {
			ops = append(ops, rmWhere("/interface/bridge/port", map[string]string{"interface": p}))
		}
		steps = append(steps, Stage2Step{ID: "unbridge_ports", Name: "Detach customer ports from the factory bridge", Ops: ops})
	}

	enabled := spec.EnabledServices()
	hasHS := false
	for _, svc := range enabled {
		if svc.Mode == ServiceModeHotspot {
			hasHS = true
			steps = append(steps, planHotspotPlane(svc, wan))
		}
	}

	if rad := planRADIUS(spec, hasHS, false, false, tunnelIP, hubAddr, radiusHost, radiusAuth, radiusAcct, radiusSecret); len(rad.Ops) > 0 {
		steps = append(steps, rad)
	}

	if hasHS {
		if hs := spec.FirstService(ServiceModeHotspot); hs != nil {
			steps = append(steps, planHotspotServer(*hs, macAuth, spec.PortalHost, spec.PortalSlug, spec.APIHost))
		}
	}

	if spec.Wifi != nil && spec.Wifi.Enabled && strings.TrimSpace(spec.Wifi.Iface) != "" {
		steps = append(steps, planWifi(*spec.Wifi))
	}

	steps = append(steps, planFirewall(spec, wan, hubAddr))

	steps = append(steps, Stage2Step{ID: "services", Name: "Disable telnet, ftp, and www", Ops: []ConfigOp{
		setOp("/ip/service", map[string]string{"name": "telnet"}, map[string]string{"disabled": "yes"}),
		setOp("/ip/service", map[string]string{"name": "ftp"}, map[string]string{"disabled": "yes"}),
		setOp("/ip/service", map[string]string{"name": "www"}, map[string]string{"disabled": "yes"}),
		setOp("/ip/ssh", nil, map[string]string{"strong-crypto": "yes"}),
	}})

	// After a verified tunnel (this plan only runs when Connected), scope
	// MAC-Winbox / discovery to the MGMT list that already includes the WG
	// interface. Factory admin is NOT disabled here (C4 / H1).
	steps = append(steps, Stage2Step{ID: "mgmt_scope", Name: "Scope MAC-Winbox and discovery to MGMT (tunnel proven)", Ops: []ConfigOp{
		addOp("/interface/list", map[string]string{"name": "MGMT", "comment": "syntropy-mgmt-list"}),
		// Remove-then-add: a re-apply otherwise traps on the duplicate member.
		rmWhere("/interface/list/member", map[string]string{"comment": "syntropy-mgmt-wg"}),
		addOp("/interface/list/member", map[string]string{"list": "MGMT", "interface": "wg-syntropy", "comment": "syntropy-mgmt-wg"}),
		setOp("/tool/mac-server", nil, map[string]string{"allowed-interface-list": "MGMT"}),
		setOp("/tool/mac-server/mac-winbox", nil, map[string]string{"allowed-interface-list": "MGMT"}),
		setOp("/ip/neighbor/discovery-settings", nil, map[string]string{"discover-interface-list": "MGMT"}),
	}})

	_ = edgeUser
	if user, pass := strings.TrimSpace(spec.AdminUser), spec.AdminPass; user != "" && pass != "" {
		steps = append(steps, Stage2Step{
			ID:   "router_admin",
			Name: "Install named router admin",
			Ops: []ConfigOp{{
				Menu:   "/user",
				Action: OpActionEnsureNamedAdmin,
				Params: map[string]string{"name": user, "password": pass},
			}},
		})
	}
	_ = adminUser
	return steps
}

// PlanMeta returns a secret-free step list for the wizard preview.
func PlanMeta(steps []Stage2Step) Stage2PlanMeta {
	meta := Stage2PlanMeta{Steps: make([]Stage2StepMeta, 0, len(steps))}
	for _, s := range steps {
		meta.Steps = append(meta.Steps, Stage2StepMeta{ID: s.ID, Name: s.Name, Beta: s.Beta, OpCount: len(s.Ops)})
	}
	return meta
}

func customerPorts(spec Stage2Spec, wan string) []string {
	var ports []string
	seen := map[string]bool{}
	add := func(list []string) {
		for _, p := range list {
			p = strings.TrimSpace(p)
			if p == "" || p == wan || seen[p] || !bridgeableCustomerPort(p) {
				continue
			}
			if reason, ok := isLockedIface(p, LockedInterfaceNames(spec)); ok {
				_ = reason
				continue
			}
			seen[p] = true
			ports = append(ports, p)
		}
	}
	for _, svc := range spec.EnabledServices() {
		add(svc.Interfaces)
	}
	if len(ports) == 0 {
		add(filterBridgePorts(spec.BridgePorts, wan))
	}
	if spec.MgmtPort != "" {
		ports = filterBridgePorts(ports, spec.MgmtPort)
	}
	return ports
}

func serviceIface(svc Stage2Service) string {
	if svc.VLANID > 0 {
		if svc.BridgeName != "" {
			return svc.BridgeName + "-vlan"
		}
		return defaultBridgeForMode(svc.Mode) + "-vlan"
	}
	if svc.BridgeName != "" {
		return svc.BridgeName
	}
	return defaultBridgeForMode(svc.Mode)
}

func planCustomerPlane(svc Stage2Service, comment string) (iface string, ops []ConfigOp) {
	bridge := svc.BridgeName
	if bridge == "" {
		bridge = defaultBridgeForMode(svc.Mode)
	}
	ops = []ConfigOp{
		addOp("/interface/bridge", map[string]string{"name": bridge, "comment": comment}),
	}
	for _, p := range svc.Interfaces {
		p = strings.TrimSpace(p)
		if !bridgeableCustomerPort(p) {
			continue
		}
		ops = append(ops, addOp("/interface/bridge/port", map[string]string{"bridge": bridge, "interface": p, "comment": comment + "-port"}))
	}
	iface = bridge
	if svc.VLANID > 0 {
		vname := bridge + "-vlan"
		ops = append(ops,
			addOp("/interface/vlan", map[string]string{"name": vname, "interface": bridge, "vlan-id": fmt.Sprint(svc.VLANID), "comment": comment + "-vlan"}),
		)
		iface = vname
	}
	gw := strings.TrimSpace(svc.GatewayCIDR)
	pool := strings.TrimSpace(svc.PoolRanges)
	if gw != "" {
		ops = append(ops,
			rmWhere("/ip/address", map[string]string{"comment": comment + "-gw"}),
			addOp("/ip/address", map[string]string{"address": gw, "interface": iface, "comment": comment + "-gw"}),
		)
	}
	if pool != "" {
		ops = append(ops,
			rmWhere("/ip/pool", map[string]string{"name": comment + "-pool"}),
			addOp("/ip/pool", map[string]string{"name": comment + "-pool", "ranges": pool}),
		)
	}
	return iface, ops
}

func planHotspotPlane(svc Stage2Service, wan string) Stage2Step {
	_ = wan
	hsGW := svc.GatewayCIDR
	if hsGW == "" {
		hsGW = "10.20.0.1/24"
	}
	hsPool := svc.PoolRanges
	if hsPool == "" {
		hsPool = "10.20.0.10-10.20.0.250"
	}
	svc.GatewayCIDR, svc.PoolRanges = hsGW, hsPool
	if svc.BridgeName == "" {
		svc.BridgeName = GuestHotspotBridge
	}
	iface, ops := planCustomerPlane(svc, "syntropy-hs")
	hsNet, hsGWIP := splitCIDR(hsGW)
	ops = append(ops,
		rmWhere("/ip/dhcp-server", map[string]string{"name": "syntropy-hs"}),
		rmWhere("/ip/dhcp-server/network", map[string]string{"comment": "syntropy-hs"}),
		addOp("/ip/dhcp-server/network", map[string]string{"address": hsNet, "gateway": hsGWIP, "dns-server": hsGWIP, "domain": svc.DNSName, "comment": "syntropy-hs"}),
		addOp("/ip/dhcp-server", map[string]string{"name": "syntropy-hs", "interface": iface, "address-pool": "syntropy-hs-pool", "comment": "syntropy-hs"}),
	)
	_ = iface
	return Stage2Step{ID: "guest_plane", Name: "Hotspot guest bridge, gateway, and DHCP", Ops: ops}
}

func planPPPoEPlane(svc Stage2Service) Stage2Step {
	if svc.BridgeName == "" {
		svc.BridgeName = GuestPPPoEBridge
	}
	if svc.GatewayCIDR == "" {
		svc.GatewayCIDR = "10.21.0.1/24"
	}
	if svc.PoolRanges == "" {
		svc.PoolRanges = "10.21.0.10-10.21.0.250"
	}
	_, ops := planCustomerPlane(svc, "syntropy-pppoe")
	return Stage2Step{ID: "pppoe_plane", Name: "PPPoE server bridge and address pool (beta)", Beta: true, Ops: ops}
}

func planIPoEPlane(svc Stage2Service) Stage2Step {
	if svc.BridgeName == "" {
		svc.BridgeName = GuestIPoEBridge
	}
	if svc.GatewayCIDR == "" {
		svc.GatewayCIDR = "10.22.0.1/24"
	}
	if svc.PoolRanges == "" {
		svc.PoolRanges = "10.22.0.10-10.22.0.250"
	}
	iface, ops := planCustomerPlane(svc, "syntropy-ipoe")
	hsNet, hsGWIP := splitCIDR(svc.GatewayCIDR)
	ops = append(ops,
		addOp("/ip/dhcp-server/network", map[string]string{"address": hsNet, "gateway": hsGWIP, "dns-server": hsGWIP, "comment": "syntropy-ipoe"}),
	)
	_ = iface
	return Stage2Step{ID: "ipoe_plane", Name: "IPoE customer bridge, gateway, and pool (beta)", Beta: true, Ops: ops}
}

func planRADIUS(spec Stage2Spec, hasHS, hasPPP, hasIPOE bool, tunnelIP, hubAddr, radiusHost string, radiusAuth, radiusAcct int, radiusSecret string) Stage2Step {
	var services []string
	if hasHS {
		services = append(services, "hotspot")
	}
	if hasPPP {
		services = append(services, "ppp")
	}
	if hasIPOE {
		services = append(services, "dhcp")
	}
	if len(services) == 0 {
		// No enabled service needs RADIUS: emit nothing.
		return Stage2Step{ID: "radius", Name: "RADIUS client and incoming CoA on UDP " + CoAIncomingPort}
	}
	radiusOps := []ConfigOp{
		rmWhere("/radius", map[string]string{"comment": "syntropy-radius"}),
		addOp("/radius", map[string]string{
			"service": strings.Join(services, ","), "address": radiusHost, "secret": radiusSecret,
			"authentication-port": fmt.Sprintf("%d", radiusAuth),
			"accounting-port":     fmt.Sprintf("%d", radiusAcct),
			"timeout":             "3s", "comment": "syntropy-radius",
		}),
		setOp("/radius/incoming", nil, map[string]string{"accept": "yes", "port": CoAIncomingPort}),
	}
	if tunnelIP != "" && radiusHost != "" {
		radiusOps[1].Params["src-address"] = strings.Split(tunnelIP, "/")[0]
	}
	if hubAddr != "" && radiusSecret != "" {
		radiusOps = append(radiusOps, CoASourceOps(hubAddr, radiusSecret)...)
	}
	_ = spec
	return Stage2Step{ID: "radius", Name: "RADIUS client and incoming CoA on UDP " + CoAIncomingPort, Ops: radiusOps}
}

// canonicalWalledGardenOps is the pre-auth allowlist from the single Connect
// script: portal, API, and payment hosts. Exact names also get a tcp/443
// bypass, because the HTTP walled garden does not cover TLS. Wildcards stay
// on the HTTP list. Captive-probe names are not included.
func canonicalWalledGardenOps(portalHost, apiHost string) []ConfigOp {
	removed := map[string]bool{}
	ops := []ConfigOp{
		rmWhere("/ip/hotspot/walled-garden", map[string]string{"comment": "syntropy-portal"}),
		rmWhere("/ip/hotspot/walled-garden/ip", map[string]string{"comment": "syntropy-portal"}),
	}
	for _, entry := range CanonicalWalledGarden(portalHost, apiHost) {
		ops = append(ops, walledHostOps(entry.Host, entry.Comment, removed)...)
	}
	return ops
}

func walledHostOps(host, comment string, removed map[string]bool) []ConfigOp {
	host = strings.TrimSpace(host)
	if host == "" || host == "localhost" {
		return nil
	}
	var ops []ConfigOp
	if comment != "" && !removed[comment] {
		removed[comment] = true
		ops = append(ops,
			rmWhere("/ip/hotspot/walled-garden", map[string]string{"comment": comment}),
			rmWhere("/ip/hotspot/walled-garden/ip", map[string]string{"comment": comment}),
		)
	}
	if net.ParseIP(host) != nil {
		return append(ops, addOp("/ip/hotspot/walled-garden/ip", map[string]string{
			"dst-address": host, "comment": comment,
		}))
	}
	ops = append(ops, addOp("/ip/hotspot/walled-garden", map[string]string{
		"dst-host": host, "comment": comment, "action": "allow",
	}))
	if strings.Contains(host, "*") {
		return ops
	}
	return append(ops, addOp("/ip/hotspot/walled-garden/ip", map[string]string{
		"dst-host": host, "protocol": "tcp", "dst-port": "443", "action": "accept", "comment": comment,
	}))
}

func planHotspotServer(svc Stage2Service, macAuth, portalHost, portalSlug, apiHost string) Stage2Step {
	hsGW := svc.GatewayCIDR
	if hsGW == "" {
		hsGW = "10.20.0.1/24"
	}
	_, hsGWIP := splitCIDR(hsGW)
	dnsName := strings.TrimSpace(svc.DNSName)
	if dnsName == "" {
		dnsName = DefaultHotspotDNSName
	}
	iface := serviceIface(svc)
	// mac-cookie re-logs a returning phone in without the portal; the cookie
	// is dropped on logout, Disconnect and Session-Timeout, not on idle.
	loginBy := "http-pap,cookie,mac-cookie"
	if macAuth != "" {
		loginBy = "http-pap,mac,cookie,mac-cookie"
	}
	if svc.HTTPS && strings.TrimSpace(svc.Certificate) != "" {
		loginBy = "https," + loginBy
	}
	profile := map[string]string{
		"name": "syntropy-profile", "use-radius": "yes", "nas-port-type": "wireless-802.11",
		"radius-accounting": "yes", "radius-interim-update": RadiusInterim,
		"login-by": loginBy, "http-cookie-lifetime": "1d", "html-directory": "hotspot",
		"html-directory-override": HotspotHTMLDirectory,
		"hotspot-address":         hsGWIP, "dns-name": dnsName,
	}
	if svc.HTTPS && strings.TrimSpace(svc.Certificate) != "" {
		profile["ssl-certificate"] = strings.TrimSpace(svc.Certificate)
	}
	hsOps := []ConfigOp{
		// shared-users is set high so RADIUS Simultaneous-Use from the
		// voucher is authoritative (factory default is 1).
		setOp("/ip/hotspot/user/profile", map[string]string{"name": "default"}, map[string]string{"shared-users": HotspotProfileSharedUsers}),
		// Server first: RouterOS refuses to remove a profile still in use,
		// so a re-apply stopped at the profile remove.
		rmWhere("/ip/hotspot", map[string]string{"name": "hs-syntropy"}),
		rmWhere("/ip/hotspot/profile", map[string]string{"name": "syntropy-profile"}),
	}
	// dns-name on the profile creates a dynamic /ip/dns/static row, and
	// RouterOS will not remove a dynamic object. Write our static record
	// while the profile is gone, matching the Connect script order.
	if dnsName != "" {
		hsOps = append(hsOps,
			rmWhere("/ip/dns/static", map[string]string{"name": dnsName}),
			addOp("/ip/dns/static", map[string]string{"name": dnsName, "address": hsGWIP, "comment": "syntropy-hotspot-dns"}),
		)
	}
	hsOps = append(hsOps,
		addOp("/ip/hotspot/profile", profile),
		// idle-timeout only reaps hosts that never logged in; keepalive none
		// keeps a locked phone (no ping replies) from being logged out.
		addOp("/ip/hotspot", map[string]string{"name": "hs-syntropy", "interface": iface, "address-pool": "syntropy-hs-pool", "profile": "syntropy-profile", "idle-timeout": "5m", "keepalive-timeout": "none", "disabled": "no"}),
		setOp("/ip/hotspot", map[string]string{"name": "hs-syntropy"}, map[string]string{"disabled": "no"}),
	)
	hsOps = append(hsOps, deviceTierProfileOps()...)
	if macAuth != "" {
		hsOps = append(hsOps, setOp("/ip/hotspot/profile", map[string]string{"name": "syntropy-profile"}, map[string]string{"mac-auth-password": macAuth}))
	}
	hsOps = append(hsOps, setOp("/ip/dns", nil, map[string]string{"allow-remote-requests": "yes"}))
	base := ""
	if strings.TrimSpace(portalHost) != "" {
		base = NormalizePortalBase(portalHost)
	}
	if base != "" && strings.TrimSpace(portalSlug) != "" {
		hsOps = append(hsOps, ConfigOp{
			Menu:   "/ip/hotspot",
			Action: OpActionEnsureHotspotHTML,
			Params: map[string]string{"base_url": base, "slug": strings.TrimSpace(portalSlug)},
		})
	}
	hsOps = append(hsOps, hotspotWalledGardenOps(portalHost, apiHost, svc.WalledGarden)...)
	return Stage2Step{ID: "hotspot", Name: "Hotspot profile and server", Ops: hsOps}
}

// hotspotWalledGardenOps is the pre-auth allowlist: the Connect script's
// portal, API, and payment hosts, plus any operator extras. A ready router
// can receive this batch alone, without rebuilding the hotspot server.
func hotspotWalledGardenOps(portalHost, apiHost string, extras []string) []ConfigOp {
	ops := canonicalWalledGardenOps(portalHost, apiHost)
	for i, extra := range extras {
		extra = strings.TrimSpace(extra)
		if extra == "" {
			continue
		}
		// syntropy-walled-<n>; syntropy-wg-<n> rows from earlier applies are
		// removed too (that prefix reads like the WireGuard interface).
		tag := fmt.Sprintf("syntropy-walled-%d", i+1)
		ops = append(ops, rmWhere("/ip/hotspot/walled-garden", map[string]string{"comment": fmt.Sprintf("syntropy-wg-%d", i+1)}))
		ops = append(ops, walledHostOps(extra, tag, map[string]bool{})...)
	}
	return ops
}

func planPPPoEServer(svc Stage2Service) Stage2Step {
	iface := serviceIface(svc)
	local := strings.TrimSpace(svc.LocalAddress)
	if local == "" {
		local = gatewayHost(svc.GatewayCIDR)
	}
	name := strings.TrimSpace(svc.ServiceName)
	if name == "" {
		name = "syntropy"
	}
	// No rate-limit and only-one=no on the profile — voucher/plan RADIUS
	// attributes (Mikrotik-Rate-Limit, Simultaneous-Use) are authoritative.
	ops := []ConfigOp{
		rmWhere("/ppp/profile", map[string]string{"name": "syntropy-pppoe"}),
		addOp("/ppp/profile", map[string]string{
			"name": "syntropy-pppoe", "local-address": local,
			"remote-address": "syntropy-pppoe-pool", "use-radius": "yes",
			"use-encryption": "default", "only-one": "no",
			"change-tcp-mss": "yes", "comment": "syntropy-pppoe",
		}),
		rmWhere("/interface/pppoe-server/server", map[string]string{"comment": "syntropy-pppoe"}),
		addOp("/interface/pppoe-server/server", map[string]string{
			"service-name": name, "interface": iface,
			"default-profile":      "syntropy-pppoe",
			"authentication":       "mschap2,mschap1,chap,pap",
			"one-session-per-host": "no",
			"comment":              "syntropy-pppoe",
		}),
	}
	return Stage2Step{ID: "pppoe_server", Name: "PPPoE server (RADIUS, beta)", Beta: true, Ops: ops}
}

func planIPoEServer(svc Stage2Service) Stage2Step {
	iface := serviceIface(svc)
	// use-radius=yes so IPoE/MAC-auth and rate limits come from RADIUS.
	ops := []ConfigOp{
		rmWhere("/ip/dhcp-server", map[string]string{"name": "syntropy-ipoe"}),
		addOp("/ip/dhcp-server", map[string]string{
			"name": "syntropy-ipoe", "interface": iface,
			"address-pool": "syntropy-ipoe-pool",
			"use-radius":   "yes",
			"lease-time":   "1h",
			"comment":      "syntropy-ipoe",
		}),
	}
	return Stage2Step{ID: "ipoe_server", Name: "IPoE RADIUS-authorised DHCP (beta)", Beta: true, Ops: ops}
}

func planWifi(w Stage2Wifi) Stage2Step {
	ssid := strings.TrimSpace(w.SSID)
	if ssid == "" {
		ssid = DefaultGuestSSID
	}
	iface := strings.TrimSpace(w.Iface)
	country := strings.TrimSpace(w.Country)
	if country == "" {
		country = "Nigeria"
	}
	// The legacy wireless menu is not on an L009. Those ops are optional so a
	// missing menu is a note. The wifi package (mode=ap, not ap-bridge) is
	// what ax boards actually apply. Setting ssid directly on /interface/wifi
	// is an unknown parameter there.
	opt := func(op ConfigOp) ConfigOp {
		op.Optional = true
		return op
	}
	return Stage2Step{ID: "wifi", Name: "Wireless SSID", Ops: []ConfigOp{
		opt(rmWhere("/interface/wireless/security-profiles", map[string]string{"name": "syntropy-guest-open"})),
		opt(addOp("/interface/wireless/security-profiles", map[string]string{"name": "syntropy-guest-open", "mode": "none"})),
		opt(setOp("/interface/wireless", map[string]string{"default-name": iface}, map[string]string{
			"mode": "ap-bridge", "ssid": ssid, "security-profile": "syntropy-guest-open",
			"country": country, "disabled": "no", "band": "2ghz-b/g/n",
		})),
		opt(setOp("/interface/wireless", map[string]string{"name": iface}, map[string]string{
			"mode": "ap-bridge", "ssid": ssid, "security-profile": "syntropy-guest-open", "disabled": "no",
		})),
		rmWhere("/interface/wifi/security", map[string]string{"name": "syntropy-guest-open"}),
		addOp("/interface/wifi/security", map[string]string{"name": "syntropy-guest-open", "authentication-types": ""}),
		rmWhere("/interface/wifi/configuration", map[string]string{"name": "syntropy-guest-cfg"}),
		addOp("/interface/wifi/configuration", map[string]string{
			"name": "syntropy-guest-cfg", "ssid": ssid, "country": country,
			"security": "syntropy-guest-open", "mode": "ap",
		}),
		setOp("/interface/wifi", map[string]string{"name": iface}, map[string]string{
			"configuration": "syntropy-guest-cfg", "disabled": "no", "comment": "syntropy-guest-ap",
		}),
	}}
}

func planWAN(spec Stage2Spec, wan string) Stage2Step {
	var ops []ConfigOp
	switch spec.WANType {
	case WANTypeStatic:
		ops = []ConfigOp{
			setOp("/ip/dhcp-client", map[string]string{"interface": wan}, map[string]string{"disabled": "yes"}),
			rmWhere("/ip/address", map[string]string{"comment": "syntropy-wan"}),
			addOp("/ip/address", map[string]string{"address": spec.WANAddress, "interface": wan, "comment": "syntropy-wan"}),
		}
		if gw := strings.TrimSpace(spec.WANGateway); gw != "" {
			ops = append(ops,
				rmWhere("/ip/route", map[string]string{"comment": "syntropy-wan-default"}),
				addOp("/ip/route", map[string]string{"dst-address": "0.0.0.0/0", "gateway": gw, "comment": "syntropy-wan-default"}),
			)
		}
		// /ip dns is not overwritten: the Connect script already set servers
		// only when none were present.
		return Stage2Step{ID: "wan", Name: "WAN static address", Ops: ops}
	case WANTypePPPoE:
		ops = []ConfigOp{
			setOp("/ip/dhcp-client", map[string]string{"interface": wan}, map[string]string{"disabled": "yes"}),
			rmWhere("/interface/pppoe-client", map[string]string{"comment": "syntropy-wan-pppoe"}),
			addOp("/interface/pppoe-client", map[string]string{
				"name": "pppoe-wan", "interface": wan,
				"user": spec.WANPPPoEUser, "password": spec.WANPPPoEPass,
				"add-default-route": "yes", "use-peer-dns": "yes",
				"comment": "syntropy-wan-pppoe",
			}),
		}
		return Stage2Step{ID: "wan", Name: "WAN PPPoE client", Ops: ops}
	default:
		// DHCP is already brought up in the paste / Connect script. No-op here
		// unless we need to re-enable a disabled client.
		return Stage2Step{ID: "wan", Name: "WAN DHCP (already configured by the Connect script)", Ops: nil}
	}
}

func planFirewall(spec Stage2Spec, wan, hubAddr string) Stage2Step {
	// Every row is removed by its comment before it is added, so a re-apply
	// replaces it instead of stacking duplicates.
	var fw []ConfigOp
	replace := func(menu string, params map[string]string) {
		fw = append(fw, rmWhere(menu, map[string]string{"comment": params["comment"]}), addOp(menu, params))
	}
	replace("/ip/firewall/nat", map[string]string{"chain": "srcnat", "action": "masquerade", "out-interface": wan, "comment": "syntropy-nat"})
	replace("/ip/firewall/filter", map[string]string{"chain": "forward", "action": "accept", "connection-state": "established,related,untracked", "comment": "syntropy-fwd-est"})
	for _, svc := range spec.EnabledServices() {
		iface := serviceIface(svc)
		replace("/ip/firewall/filter", map[string]string{"chain": "forward", "action": "accept", "in-interface": iface, "comment": "syntropy-fwd-" + svc.Mode})
	}
	// CoA input placement is handled by CoASourceOps in the RADIUS step, which
	// uses the hub's guarded ensure_coa_source action to place the accept
	// before any terminal input drop.
	_ = hubAddr
	return Stage2Step{ID: "firewall", Name: "Additive NAT and filter rules (defconf kept; no FastTrack change)", Ops: fw}
}

func splitComma(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// deviceTierProfileOps creates syntropy-1dev..10dev, the profiles the RADIUS
// Mikrotik-Group reply names (radiuswriter/attrs.go). A missing group fails
// the login, so every tier exists; RADIUS Port-Limit and timeouts stay
// authoritative.
func deviceTierProfileOps() []ConfigOp {
	ops := make([]ConfigOp, 0, 20)
	for n := 1; n <= 10; n++ {
		name := fmt.Sprintf("syntropy-%ddev", n)
		params := map[string]string{
			"shared-users":      fmt.Sprintf("%d", n),
			"keepalive-timeout": "none", "idle-timeout": "none", "status-autorefresh": "none",
			"transparent-proxy": "no", "add-mac-cookie": "yes", "mac-cookie-timeout": MacCookieTimeout,
		}
		// Add when missing, then set: removing a profile would log out the
		// sessions that use it on a re-apply.
		add := addOp("/ip/hotspot/user/profile", map[string]string{"name": name})
		add.Optional = true
		ops = append(ops, add, setOp("/ip/hotspot/user/profile", map[string]string{"name": name}, params))
	}
	return ops
}
