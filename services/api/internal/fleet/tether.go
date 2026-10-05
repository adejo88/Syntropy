package fleet

import (
	"fmt"
	"strings"
)

// WriteSingleDeviceEnforcement emits RouterOS rules so one paid login is one
// physical radio. Simultaneous-Use / shared-users=1 only block a second RADIUS
// login. Phone Personal Hotspot NATs extra devices behind the same MAC, so
// RADIUS never sees a second session.
//
// enable=false (the safe default) ships every rule disabled — the TTL match
// breaks legitimate traffic behind external APs and extenders. When the org's
// desired_network_config sets hotspot.anti_sharing, the rules are installed
// enabled.
//
// Defense in depth:
//  1. Set TTL/hop-limit = 1 on packets toward clients. The phone can use the
//     internet (it is the destination). If it NATs to a second hop, that hop
//     receives TTL 0 and drops — even when the phone increments outbound TTL
//     to hide tethering.
//  2. Drop packets FROM the hotspot whose TTL is already decremented
//     (63 / 127 / <64). Catches Android/iOS (64−1) and Windows (128−1)
//     when the phone does not rewrite inbound TTL.
//  3. Hotspot profile shared-users=1 + addresses-per-mac=1 (second radio /
//     second DHCP lease on the same MAC).
func WriteSingleDeviceEnforcement(b *strings.Builder, hotspotBridge string, enable bool) {
	if hotspotBridge == "" {
		hotspotBridge = "bridge-syntropy-hs"
	}
	disabled := " disabled=yes"
	if enable {
		disabled = ""
	}
	b.WriteString("\n# --- Single device (block tethering / hotspot sharing) ---\n")
	b.WriteString("# Personal Hotspot NATs behind one MAC. RADIUS cannot see the extra device.\n")
	b.WriteString("# TTL=1 toward clients + drop decremented TTL from the LAN.\n")
	if !enable {
		b.WriteString("# Disabled by default (safe default) — enable via hotspot.anti_sharing.\n")
	}
	b.WriteString(":do { /ip firewall mangle remove [find where !dynamic and comment~\"syntropy-tether-\"] } on-error={}\n")
	b.WriteString(":do { /ip firewall filter remove [find where !dynamic and comment~\"syntropy-tether-\"] } on-error={}\n")
	b.WriteString(":do { /ip firewall filter remove [find where !dynamic and comment~\"syntropy-antishare-\"] } on-error={}\n")
	b.WriteString(":do { /ip firewall mangle remove [find where !dynamic and comment~\"syntropy-antishare-\"] } on-error={}\n")

	// The packet-mark drop is enabled whenever the mark rules are (they feed it).
	fmt.Fprintf(b, ":do { /ip firewall mangle add chain=postrouting out-interface=%s action=change-ttl new-ttl=set:1 passthrough=yes%s comment=syntropy-tether-ttl1 } on-error={}\n", hotspotBridge, disabled)
	fmt.Fprintf(b, ":do { /ip firewall mangle add chain=forward in-interface=%s action=mark-packet new-packet-mark=syntropy-tether passthrough=no ttl=equal:63%s comment=syntropy-tether-ttl63 } on-error={}\n", hotspotBridge, disabled)
	fmt.Fprintf(b, ":do { /ip firewall mangle add chain=forward in-interface=%s action=mark-packet new-packet-mark=syntropy-tether passthrough=no ttl=equal:127%s comment=syntropy-tether-ttl127 } on-error={}\n", hotspotBridge, disabled)
	fmt.Fprintf(b, ":do { /ip firewall mangle add chain=forward in-interface=%s action=mark-packet new-packet-mark=syntropy-tether passthrough=no ttl=equal:254%s comment=syntropy-tether-ttl254 } on-error={}\n", hotspotBridge, disabled)
	fmt.Fprintf(b, ":do { /ip firewall filter add chain=forward action=drop packet-mark=syntropy-tether%s comment=syntropy-tether-drop } on-error={}\n", disabled)
	b.WriteString(":do { /ip firewall filter move [find comment=syntropy-tether-drop] 0 } on-error={}\n")

	b.WriteString(":do { [:parse \"/ipv6 firewall mangle remove [find comment~\\\"syntropy-tether-\\\"]\"] } on-error={}\n")
	b.WriteString(":do { [:parse \"/ipv6 firewall filter remove [find comment~\\\"syntropy-tether-\\\"]\"] } on-error={}\n")
	fmt.Fprintf(b, ":do { [:parse \"/ipv6 firewall mangle add chain=postrouting out-interface=%s action=change-hop-limit new-hop-limit=set:1 passthrough=yes%s comment=syntropy-tether6-hl1\"] } on-error={}\n", hotspotBridge, disabled)
	fmt.Fprintf(b, ":do { [:parse \"/ipv6 firewall mangle add chain=forward in-interface=%s action=mark-packet new-packet-mark=syntropy-tether6 passthrough=no hop-limit=equal:63%s comment=syntropy-tether6-hl63\"] } on-error={}\n", hotspotBridge, disabled)
	fmt.Fprintf(b, ":do { [:parse \"/ipv6 firewall filter add chain=forward action=drop packet-mark=syntropy-tether6%s comment=syntropy-tether6-drop\"] } on-error={}\n", disabled)

	// HP-15 / MT-04: radiuswriter sends Mikrotik-Group=syntropy-1dev for the
	// default tier (shared_users < 1 ⇒ 1). Before MT-04 a bare `set` was the only
	// 1dev statement, and a set is a silent no-op on a fresh board — the named
	// group never existed while `default` stayed at shared-users=unlimited.
	// add converges a fresh board, set re-tunes an already-provisioned one.
	b.WriteString(":do { /ip hotspot user profile add name=syntropy-1dev shared-users=1 transparent-proxy=no keepalive-timeout=none status-autorefresh=none } on-error={}\n")
	b.WriteString(":do { /ip hotspot user profile set [find name=syntropy-1dev] shared-users=1 keepalive-timeout=none status-autorefresh=none } on-error={}\n")
	b.WriteString(":do { /ip hotspot user profile set [find name=default] shared-users=unlimited } on-error={}\n")
	b.WriteString(":do { /ip hotspot set [find name=hs-syntropy] addresses-per-mac=1 } on-error={}\n")
}
