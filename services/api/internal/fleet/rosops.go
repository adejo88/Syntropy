package fleet

import (
	"fmt"
	"sort"
	"strings"
)

// ConfigOp is a typed structured RouterOS operation. Single definition here;
// mirrored as JSON to hub-agent (ros.Op — keep the two in sync).
// No arbitrary script execution: hub-agent enforces a deny-by-default menu
// allow-list and rejects everything else with MENU_FORBIDDEN.
type ConfigOp struct {
	Menu   string            `json:"menu"`   // allow-list key, e.g. "/interface/bridge"
	Action string            `json:"action"` // remove_where | add | set | reboot
	Match  map[string]string `json:"match,omitempty"`
	Params map[string]string `json:"params,omitempty"`
	// Optional ops mirror the zero-touch `:do {...} on-error={}` semantics:
	// a router-side trap is reported as a note and does not fail the batch
	// (used for hardware-dependent ops like wifi1/wifi2 bridge ports).
	Optional bool `json:"optional,omitempty"`
}

// Op actions (mirrored in hub-agent ros package).
const (
	OpActionRemoveWhere = "remove_where"
	OpActionAdd         = "add"
	OpActionSet         = "set"
	OpActionReboot      = "reboot"
	// OpActionDisableFactoryAdmin is a guarded special action, not a menu op:
	// hub-agent executes exactly `/user set [find name=admin] disabled=yes` and
	// refuses every other /user op (RB-08). Keep the string in sync with
	// services/hub-agent/internal/ros.
	OpActionDisableFactoryAdmin = "disable_factory_admin"
	// OpActionDisconnectSession is the CoA-fallback guarded action: removes the
	// hotspot active session for Params["user"] via the ROS API channel when
	// RADIUS CoA gets no ACK (device-verified 2026-10-05). Params["session_id"]
	// restricts the removal to one accounting session.
	OpActionDisconnectSession = "disconnect_session"
	// OpActionEnsureCoASource mirrors ros.OpEnsureCoASource. It is the only
	// push that may write /radius, and only to register the hub tunnel address.
	OpActionEnsureCoASource    = "ensure_coa_source"
	OpActionProbeCapabilities  = "probe_capabilities"
	OpActionRepairEdgePolicy   = "repair_edge_policy"
	OpActionEnsureHotspotHTML  = "ensure_hotspot_html"
	OpActionVerifyHotspotReady = "verify_hotspot_ready"
	OpActionInspectHotspot     = "inspect_hotspot"
	// OpActionEnsureNamedAdmin creates or updates synops-<id> in group full.
	// It is the only /user write besides disabling the factory admin.
	OpActionEnsureNamedAdmin = "ensure_named_admin"
)

func rmWhere(menu string, match map[string]string) ConfigOp {
	return ConfigOp{Menu: menu, Action: OpActionRemoveWhere, Match: match}
}

func addOp(menu string, params map[string]string) ConfigOp {
	return ConfigOp{Menu: menu, Action: OpActionAdd, Params: params}
}

func setOp(menu string, match, params map[string]string) ConfigOp {
	return ConfigOp{Menu: menu, Action: OpActionSet, Match: match, Params: params}
}

// CoASourceOps makes RouterOS answer CoA from the hub tunnel address.
// Hotspot auth stays on the public RADIUS server. service=login is unused by
// the hotspot profile, so this entry is only the CoA source match RouterOS
// requires: incoming packets are accepted from addresses listed in /radius.
func CoASourceOps(hubIP, secret string) []ConfigOp {
	hubIP = strings.TrimSpace(hubIP)
	secret = strings.TrimSpace(secret)
	if hubIP == "" || secret == "" {
		return nil
	}
	return []ConfigOp{
		setOp("/radius/incoming", nil, map[string]string{"accept": "yes", "port": "3799"}),
		// Drop any previous syntropy-coa-in. A plain add lands after
		// syntropy-input-final-drop and the packet never reaches RADIUS.
		// The hub places the replacement before that drop.
		rmWhere("/ip/firewall/filter", map[string]string{"comment": "syntropy-coa-in"}),
		{
			Menu:   "/radius",
			Action: OpActionEnsureCoASource,
			Params: map[string]string{"address": hubIP, "secret": secret},
		},
	}
}

// opsToRSC renders ops as an idempotent RouterOS script so zero-touch fallback
// stays derived from the exact same source of truth as the push.
func opsToRSC(ops []ConfigOp) string {
	var b strings.Builder
	for _, op := range ops {
		line := renderOpLine(op)
		if scriptOnError(op) {
			fmt.Fprintf(&b, ":do { %s } on-error={}\n", line)
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// scriptOnError keeps a pasted retry from aborting on "already exists"
// for bridge, VLAN, and bridge-port creates. Those adds are not optional
// on the live push: a real failure, such as a missing parent interface,
// must stop the batch. Hardware ops stay optional and keep the wrapper.
func scriptOnError(op ConfigOp) bool {
	if op.Action == OpActionReboot {
		return false
	}
	if op.Optional {
		return true
	}
	if op.Action != OpActionAdd {
		return false
	}
	switch op.Menu {
	case "/interface/bridge", "/interface/vlan", "/interface/bridge/port":
		return true
	default:
		return false
	}
}

func renderOpLine(op ConfigOp) string {
	cmd := menuCmd(op.Menu)
	switch op.Action {
	case OpActionRemoveWhere:
		return fmt.Sprintf("%s remove [find %s]", cmd, findExpr(op.Match))
	case OpActionAdd:
		return fmt.Sprintf("%s add %s", cmd, paramExpr(op.Params))
	case OpActionSet:
		if len(op.Match) > 0 {
			return fmt.Sprintf("%s set [find %s] %s", cmd, findExpr(op.Match), paramExpr(op.Params))
		}
		return fmt.Sprintf("%s set %s", cmd, paramExpr(op.Params))
	case OpActionReboot:
		return "/system reboot"
	case OpActionDisableFactoryAdmin:
		return "/user set [find name=admin] disabled=yes"
	case OpActionEnsureNamedAdmin:
		// The password stays on the tunnel push. A pasted script must not carry it.
		return "# named router admin is installed over the management tunnel"
	}
	return ""
}

// menuCmd converts API menu path /a/b/c → command path "a b c" (prefixed slash).
func menuCmd(menu string) string {
	return "/" + strings.ReplaceAll(strings.Trim(menu, "/"), "/", " ")
}

func findExpr(m map[string]string) string {
	keys := sortedKeys(m)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+quoteRSCVal(m[k]))
	}
	return strings.Join(parts, " ")
}

func paramExpr(m map[string]string) string {
	keys := sortedKeys(m)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+quoteRSCVal(m[k]))
	}
	return strings.Join(parts, " ")
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		if k == "name" { // identity key stays first for readable scripts
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if _, ok := m["name"]; ok {
		return append([]string{"name"}, keys...)
	}
	return keys
}

func quoteRSCVal(v string) string {
	if v == "" {
		return `""`
	}
	if strings.ContainsAny(v, " \"\\$") {
		return `"` + escapeRSC(v) + `"`
	}
	return v
}

// RebootOps is the one-off reboot push (safe over WG: the tunnel re-establishes
// post-reboot with keepalive 25s).
func RebootOps() []ConfigOp {
	return []ConfigOp{{Menu: "/system/reboot", Action: OpActionReboot}}
}

// TetherEnableOps mirrors TetherEnableRSC: block Personal Hotspot sharing
// without recreating the hotspot or kicking current sessions.
func TetherEnableOps() []ConfigOp {
	return singleDeviceOps(GuestVLANName)
}

// singleDeviceOps mirrors WriteSingleDeviceEnforcement as typed ops.
// IPv4 + hotspot-profile enforcement only: structured ops have no move/parse
// actions, so rule reordering and IPv6 [:parse] blocks stay bootstrap-only.
func singleDeviceOps(bridge string) []ConfigOp {
	if bridge == "" {
		bridge = GuestVLANName
	}
	mangle := "/ip/firewall/mangle"
	filter := "/ip/firewall/filter"
	mark := func(ttl string) map[string]string {
		return map[string]string{
			"chain":           "forward",
			"in-interface":    bridge,
			"action":          "mark-packet",
			"new-packet-mark": "syntropy-tether",
			"passthrough":     "no",
			"ttl":             "equal:" + ttl,
			"comment":         "syntropy-tether-ttl" + ttl,
		}
	}
	ops := []ConfigOp{
		rmWhere(mangle, map[string]string{"comment": "syntropy-tether-ttl1"}),
		addOp(mangle, map[string]string{
			"chain": "postrouting", "out-interface": bridge, "action": "change-ttl",
			"new-ttl": "set:1", "passthrough": "yes", "comment": "syntropy-tether-ttl1",
		}),
		rmWhere(mangle, map[string]string{"comment": "syntropy-tether-ttl63"}),
		addOp(mangle, mark("63")),
		rmWhere(mangle, map[string]string{"comment": "syntropy-tether-ttl127"}),
		addOp(mangle, mark("127")),
		rmWhere(mangle, map[string]string{"comment": "syntropy-tether-ttl254"}),
		addOp(mangle, mark("254")),
		rmWhere(filter, map[string]string{"comment": "syntropy-tether-drop"}),
		addOp(filter, map[string]string{
			"chain": "forward", "action": "drop", "packet-mark": "syntropy-tether",
			"comment": "syntropy-tether-drop",
		}),
		rmWhere("/ip/hotspot/user/profile", map[string]string{"name": "syntropy-1dev"}),
		addOp("/ip/hotspot/user/profile", map[string]string{
			"name": "syntropy-1dev", "shared-users": "1", "transparent-proxy": "no",
			"keepalive-timeout": "none", "idle-timeout": "none", "status-autorefresh": "none",
			"add-mac-cookie": "yes", "mac-cookie-timeout": MacCookieTimeout,
		}),
		setOp("/ip/hotspot/user/profile", map[string]string{"name": "default"}, map[string]string{"shared-users": "unlimited"}),
		setOp("/ip/hotspot", map[string]string{"name": "hs-syntropy"}, map[string]string{"addresses-per-mac": "1"}),
	}
	return ops
}

// HardeningPackOps closes audit findings F2/F3 on already-deployed routers
// (HP-05): OOB mgmt accepts, terminal input drop, guest→WG forward block, and
// the side-channel hardening extras. All additive; safe to push repeatedly
// (add ops on comment-matched rules dedupe via remove-then-add? No — these are
// pure adds, so PushRouterOps callers should treat duplicates as acceptable;
// the pack first removes any prior syntropy- harden rules to stay idempotent).
func HardeningPackOps() []ConfigOp {
	filter := "/ip/firewall/filter"
	// State and tunnel management accepts first (input_chain.go); the
	// terminal drop is appended after the rest of the pack below.
	ops := append([]ConfigOp{}, inputMgmtAcceptOps()...)
	ops = append(ops, []ConfigOp{
		// Idempotency: drop anything a previous pack run added.
		rmWhere(filter, map[string]string{"comment": "syntropy-mgmt-dhcp"}),
		rmWhere(filter, map[string]string{"comment": "syntropy-mgmt-dns-udp"}),
		rmWhere(filter, map[string]string{"comment": "syntropy-mgmt-dns-tcp"}),
		rmWhere(filter, map[string]string{"comment": "syntropy-mgmt-icmp"}),
		rmWhere(filter, map[string]string{"comment": "syntropy-input-final-drop"}),
		rmWhere(filter, map[string]string{"comment": "syntropy-fwd-block-guest-wg"}),
		// OOB mgmt bridge keeps DHCP/DNS/ICMP under the final input drop.
		addOp(filter, map[string]string{
			"chain": "input", "action": "accept", "protocol": "udp", "dst-port": "67",
			"in-interface": "bridge-syntropy-mgmt", "comment": "syntropy-mgmt-dhcp",
		}),
		addOp(filter, map[string]string{
			"chain": "input", "action": "accept", "protocol": "udp", "dst-port": "53",
			"in-interface": "bridge-syntropy-mgmt", "comment": "syntropy-mgmt-dns-udp",
		}),
		addOp(filter, map[string]string{
			"chain": "input", "action": "accept", "protocol": "tcp", "dst-port": "53",
			"in-interface": "bridge-syntropy-mgmt", "comment": "syntropy-mgmt-dns-tcp",
		}),
		addOp(filter, map[string]string{
			"chain": "input", "action": "accept", "protocol": "icmp",
			"in-interface": "bridge-syntropy-mgmt", "comment": "syntropy-mgmt-icmp",
		}),
		// Guests must not reach the WG management plane. Keep the flat-bridge
		// rule for routers that have not been cut over, and add the guest VLAN
		// rule for routers that have. A missing interface is optional below.
		addOp(filter, map[string]string{
			"chain": "forward", "action": "drop", "in-interface": "bridge-syntropy-hs",
			"out-interface": "wg-syntropy", "comment": "syntropy-fwd-block-guest-wg",
		}),
		addOp(filter, map[string]string{
			"chain": "forward", "action": "drop", "in-interface": GuestVLANName,
			"out-interface": "wg-syntropy", "comment": "syntropy-fwd-block-guest-wg",
		}),
		// Side-channel hardening extras (HP-13).
		setOp("/ip/ssh", nil, map[string]string{"strong-crypto": "yes"}),
		setOp("/tool/mac-server", nil, map[string]string{"allowed-interface-list": "none"}),
		setOp("/tool/mac-server/mac-winbox", nil, map[string]string{"allowed-interface-list": "none"}),
		setOp("/tool/mac-server/ping", nil, map[string]string{"enabled": "no"}),
		setOp("/ip/neighbor/discovery-settings", nil, map[string]string{"discover-interface-list": "none"}),
		setOp("/tool/bandwidth-server", nil, map[string]string{"enabled": "no"}),
		// ROS 7.24: ddns-enabled accepts only yes|auto (no is gone).
		setOp("/ip/cloud", nil, map[string]string{"ddns-enabled": "auto", "update-time": "no"}),
	}...)
	ops = append(ops, terminalInputDropOp())
	// Bridge-scoped ops are Optional (RB-06): a vpn_only board has neither
	// bridge, and a failed op must degrade to a note, not fail the whole batch.
	for i := range ops {
		if ops[i].Params["in-interface"] == "bridge-syntropy-mgmt" ||
			ops[i].Params["in-interface"] == "bridge-syntropy-hs" ||
			ops[i].Params["in-interface"] == GuestVLANName ||
			ops[i].Params["in-interface"] == APVLANName {
			ops[i].Optional = true
		}
	}
	return ops
}

// HardeningPackParams carries the environment values HardeningPackFull needs.
// They come from the router's own tunnel assignment plus the fixed bootstrap
// OOB CIDR — never from operator free-text.
type HardeningPackParams struct {
	MgmtSubnet  string // hub mgmt subnet for service available-from= (e.g. 10.66.0.0/24)
	OOBMgmtCIDR string // bootstrap OOB fallback (192.168.88.0/24)
	HubAddress  string // hub tunnel IP; non-empty re-pins the CoA accept (RB-03)
}

// dohBlockHosts mirrors the bootstrap tls-host list (rsc.go). Exact hostnames:
// these are the resolution endpoints DoH-using browsers actually contact.
var dohBlockHosts = []string{"cloudflare-dns.com", "dns.google", "dns.quad9.net", "dns.adguard.com", "use-application-dns.net"}

// HardeningPackFull is the complete second-phase pack (RB-06/07/08/09): the
// base F2/F3 remediation plus the MikroTik checklist remainder (romon/proxy/
// socks/upnp/syncookies), guest hygiene (SMTP/25, DoH, rogue-DHCP), service
// source restriction, and — only when the named admin credential exists — the
// factory-admin disable. Idempotent: every op converges on repeat pushes.
func HardeningPackFull(p HardeningPackParams) []ConfigOp {
	base := HardeningPackOps()
	ops := make([]ConfigOp, 0, len(base)+32)
	for _, op := range base {
		if isTerminalInputDrop(op) {
			continue // re-added as the last op below
		}
		ops = append(ops, op)
	}
	if p.OOBMgmtCIDR == "" {
		p.OOBMgmtCIDR = "192.168.88.0/24"
	}
	filter := "/ip/firewall/filter"
	mgmtSrc := p.MgmtSubnet + "," + p.OOBMgmtCIDR
	ops = append(ops,
		// MT-06 remainder: side-channel planes + SYN-flood protection.
		setOp("/tool/romon", nil, map[string]string{"enabled": "no"}),
		setOp("/ip/proxy", nil, map[string]string{"enabled": "no"}),
		setOp("/ip/socks", nil, map[string]string{"enabled": "no"}),
		setOp("/ip/upnp", nil, map[string]string{"enabled": "no"}),
		setOp("/ip/settings", nil, map[string]string{"tcp-syncookies": "yes"}),
		// MT-06: service source restriction. Pack-only by design — bootstrap
		// must not risk lockout; pushed over the established tunnel (or applied
		// from a local console) it is lockout-safe by construction.
		// ROS 7.24 renamed address= to available-from= (device-verified).
		setOp("/ip/service", map[string]string{"name": "winbox"}, map[string]string{"available-from": mgmtSrc}),
		setOp("/ip/service", map[string]string{"name": "ssh"}, map[string]string{"available-from": mgmtSrc}),
		setOp("/ip/service", map[string]string{"name": "api"}, map[string]string{"available-from": p.MgmtSubnet}),
	)
	if p.HubAddress != "" {
		// RB-03: re-pin the CoA accept to the hub's tunnel address.
		ops = append(ops,
			rmWhere(filter, map[string]string{"comment": "syntropy-coa-in"}),
			addOp(filter, map[string]string{
				"chain": "input", "action": "accept", "protocol": "udp", "dst-port": "3799",
				"in-interface": "wg-syntropy", "src-address": p.HubAddress, "comment": "syntropy-coa-in",
			}),
		)
	}
	// RB-09 guest hygiene. Scoped to the hotspot bridge, which exists only on
	// full-profile boards — the ops are Optional so a vpn_only board degrades
	// them to notes instead of failing the batch.
	for _, op := range []ConfigOp{
		addOp(filter, map[string]string{
			"chain": "forward", "action": "drop", "protocol": "tcp", "dst-port": "25",
			"in-interface": "bridge-syntropy-hs", "out-interface-list": "WAN", "comment": "syntropy-block-smtp",
		}),
		addOp(filter, map[string]string{
			"chain": "forward", "action": "drop", "protocol": "tcp", "dst-port": "25",
			"in-interface": GuestVLANName, "out-interface-list": "WAN", "comment": "syntropy-block-smtp",
		}),
		addOp(filter, map[string]string{
			"chain": "input", "action": "drop", "protocol": "udp", "src-port": "67",
			"in-interface": "bridge-syntropy-hs", "comment": "syntropy-drop-rogue-dhcp",
		}),
		addOp(filter, map[string]string{
			"chain": "input", "action": "drop", "protocol": "udp", "src-port": "67",
			"in-interface": GuestVLANName, "comment": "syntropy-drop-rogue-dhcp",
		}),
	} {
		op.Optional = true
		ops = append(ops, op)
	}
	for _, doh := range dohBlockHosts {
		op := addOp(filter, map[string]string{
			"chain": "forward", "action": "drop", "protocol": "tcp", "dst-port": "443",
			"in-interface": "bridge-syntropy-hs", "tls-host": doh, "comment": "syntropy-block-doh",
		})
		op.Optional = true
		ops = append(ops, op)
		vlanOp := addOp(filter, map[string]string{
			"chain": "forward", "action": "drop", "protocol": "tcp", "dst-port": "443",
			"in-interface": GuestVLANName, "tls-host": doh, "comment": "syntropy-block-doh",
		})
		vlanOp.Optional = true
		ops = append(ops, vlanOp)
	}
	// NOTE: the guarded factory-admin disable is NOT part of this batch —
	// /user set disabled needs the `password` policy, which the syntropy-edge
	// push user deliberately lacks (device-verified 2026-10-04). It travels as
	// its own batch authenticated as the named admin (PushGuardedAdminDisable).
	// Terminal input drop last: every input accept above stays ahead of it.
	return append(ops, terminalInputDropOp())
}

// guestPlaneFirewallOps retargets guest firewall rules onto the guest VLAN
// and adds the access-point isolation rules. The terminal input drop is
// removed here and re-added by the caller as the last op of the plan.
func guestPlaneFirewallOps(guestNet string) []ConfigOp {
	if guestNet == "" {
		guestNet = "10.10.0.0/24"
	}
	filter := "/ip/firewall/filter"
	comments := []string{
		"syntropy-lan-dns-udp", "syntropy-lan-dns-tcp", "syntropy-lan-dhcp", "syntropy-lan-icmp",
		"syntropy-ap-dhcp", "syntropy-ap-dns-udp", "syntropy-ap-dns-tcp", "syntropy-ap-icmp",
		"syntropy-reject-dot", "syntropy-reject-dot-fwd", "syntropy-block-doq", "syntropy-block-doq-fwd",
		"syntropy-block-smtp", "syntropy-block-doh", "syntropy-drop-rogue-dhcp",
		"syntropy-drop-guest-ap", "syntropy-drop-ap-guest", "syntropy-ap-wan",
		"syntropy-hotspot-local", "syntropy-input-final-drop", "syntropy-fwd-block-guest-wg",
	}
	var ops []ConfigOp
	for _, comment := range comments {
		ops = append(ops, rmWhere(filter, map[string]string{"comment": comment}))
	}
	accept := func(params map[string]string) {
		ops = append(ops, addOp(filter, params))
	}
	accept(map[string]string{"chain": "input", "action": "accept", "protocol": "udp", "dst-port": "53", "in-interface": GuestVLANName, "comment": "syntropy-lan-dns-udp"})
	accept(map[string]string{"chain": "input", "action": "accept", "protocol": "tcp", "dst-port": "53", "in-interface": GuestVLANName, "comment": "syntropy-lan-dns-tcp"})
	accept(map[string]string{"chain": "input", "action": "accept", "protocol": "udp", "dst-port": "67", "in-interface": GuestVLANName, "comment": "syntropy-lan-dhcp"})
	accept(map[string]string{"chain": "input", "action": "accept", "protocol": "icmp", "in-interface": GuestVLANName, "comment": "syntropy-lan-icmp"})
	accept(map[string]string{"chain": "input", "action": "accept", "protocol": "udp", "dst-port": "67", "in-interface": APVLANName, "src-address": APSubnet, "comment": "syntropy-ap-dhcp"})
	accept(map[string]string{"chain": "input", "action": "accept", "protocol": "udp", "dst-port": "53", "in-interface": APVLANName, "src-address": APSubnet, "comment": "syntropy-ap-dns-udp"})
	accept(map[string]string{"chain": "input", "action": "accept", "protocol": "tcp", "dst-port": "53", "in-interface": APVLANName, "src-address": APSubnet, "comment": "syntropy-ap-dns-tcp"})
	accept(map[string]string{"chain": "input", "action": "accept", "protocol": "icmp", "in-interface": APVLANName, "src-address": APSubnet, "comment": "syntropy-ap-icmp"})
	accept(map[string]string{"chain": "input", "action": "accept", "protocol": "tcp", "dst-port": "80,443,64872-64875", "in-interface": GuestVLANName, "comment": "syntropy-hotspot-local"})
	accept(map[string]string{"chain": "forward", "action": "accept", "in-interface": APVLANName, "out-interface-list": "WAN", "comment": "syntropy-ap-wan"})
	drop := func(params map[string]string) {
		ops = append(ops, addOp(filter, params))
	}
	drop(map[string]string{"chain": "input", "action": "reject", "reject-with": "tcp-reset", "protocol": "tcp", "dst-port": "853", "in-interface": GuestVLANName, "comment": "syntropy-reject-dot"})
	drop(map[string]string{"chain": "forward", "action": "reject", "reject-with": "tcp-reset", "protocol": "tcp", "dst-port": "853", "in-interface": GuestVLANName, "comment": "syntropy-reject-dot-fwd"})
	drop(map[string]string{"chain": "input", "action": "drop", "protocol": "udp", "dst-port": "853", "in-interface": GuestVLANName, "comment": "syntropy-block-doq"})
	drop(map[string]string{"chain": "forward", "action": "drop", "protocol": "udp", "dst-port": "853", "in-interface": GuestVLANName, "comment": "syntropy-block-doq-fwd"})
	drop(map[string]string{"chain": "forward", "action": "drop", "protocol": "tcp", "dst-port": "25", "in-interface": GuestVLANName, "out-interface-list": "WAN", "comment": "syntropy-block-smtp"})
	for _, doh := range dohBlockHosts {
		drop(map[string]string{"chain": "forward", "action": "drop", "protocol": "tcp", "dst-port": "443", "in-interface": GuestVLANName, "tls-host": doh, "comment": "syntropy-block-doh"})
	}
	drop(map[string]string{"chain": "input", "action": "drop", "protocol": "udp", "src-port": "67", "in-interface": GuestVLANName, "comment": "syntropy-drop-rogue-dhcp"})
	drop(map[string]string{"chain": "forward", "action": "drop", "in-interface": GuestVLANName, "dst-address": APSubnet, "comment": "syntropy-drop-guest-ap"})
	drop(map[string]string{"chain": "forward", "action": "drop", "in-interface": APVLANName, "dst-address": guestNet, "comment": "syntropy-drop-ap-guest"})
	// The terminal input drop is NOT added here: the plan appends it last,
	// after inputMgmtAcceptOps (see input_chain.go).
	drop(map[string]string{"chain": "forward", "action": "drop", "in-interface": GuestVLANName, "out-interface": "wg-syntropy", "comment": "syntropy-fwd-block-guest-wg"})
	return ops
}
