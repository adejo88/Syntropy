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

// opsToRSC renders ops as an idempotent RouterOS script so zero-touch fallback
// stays derived from the exact same source of truth as the push.
func opsToRSC(ops []ConfigOp) string {
	var b strings.Builder
	for _, op := range ops {
		line := renderOpLine(op)
		if op.Optional && op.Action != OpActionReboot {
			fmt.Fprintf(&b, ":do { %s } on-error={}\n", line)
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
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
	return singleDeviceOps("bridge-syntropy-hs")
}

// singleDeviceOps mirrors WriteSingleDeviceEnforcement as typed ops.
// IPv4 + hotspot-profile enforcement only: structured ops have no move/parse
// actions, so rule reordering and IPv6 [:parse] blocks stay bootstrap-only.
func singleDeviceOps(bridge string) []ConfigOp {
	if bridge == "" {
		bridge = "bridge-syntropy-hs"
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
		rmWhere("/ip/hotspot/user-profile", map[string]string{"name": "syntropy-1dev"}),
		addOp("/ip/hotspot/user-profile", map[string]string{
			"name": "syntropy-1dev", "shared-users": "1", "transparent-proxy": "no",
			"keepalive-timeout": "none", "status-autorefresh": "none",
		}),
		setOp("/ip/hotspot/user-profile", map[string]string{"name": "default"}, map[string]string{"shared-users": "unlimited"}),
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
	ops := []ConfigOp{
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
		// Terminal input drop — appended last, so it sits after every accept.
		addOp(filter, map[string]string{
			"chain": "input", "action": "drop", "comment": "syntropy-input-final-drop",
		}),
		// Guests on the hotspot bridge must not reach the WG mgmt plane.
		addOp(filter, map[string]string{
			"chain": "forward", "action": "drop", "in-interface": "bridge-syntropy-hs",
			"out-interface": "wg-syntropy", "comment": "syntropy-fwd-block-guest-wg",
		}),
		// Side-channel hardening extras (HP-13).
		setOp("/ip/ssh", nil, map[string]string{"strong-crypto": "yes"}),
		setOp("/tool/mac-server", nil, map[string]string{"allowed-interface-list": "none"}),
		setOp("/tool/mac-server/mac-winbox", nil, map[string]string{"allowed-interface-list": "none"}),
		setOp("/tool/mac-server/ping", nil, map[string]string{"enabled": "no"}),
		setOp("/ip/neighbor/discovery-settings", nil, map[string]string{"discover-interface-list": "none"}),
		setOp("/tool/bandwidth-server", nil, map[string]string{"enabled": "no"}),
		setOp("/ip/cloud", nil, map[string]string{"ddns-enabled": "no", "update-time": "no"}),
	}
	return ops
}
