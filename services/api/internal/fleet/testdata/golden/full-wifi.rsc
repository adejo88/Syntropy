# =============================================================================
# Syntropy bootstrap v10.2 - RouterOS 7+ (full Profile)
# Full Captive Hotspot Mode: WireGuard + RADIUS AAA + MikroTik Hotspot + Walled Garden
# mode=full  identity=syn-abc123  api=api.syntropy.io
# router=550e8400-e29b-41d4-a716-446655440000  generated-at=NORMALIZED
# =============================================================================
# SECURITY: This file contains secrets when first issued. Store offline.
# Re-bootstrap with rotate=true regenerates WireGuard keys.
# ZERO-TOUCH: WAN DHCP, DNS-before-WG, tunnel, Hotspot/RADIUS, Walled Garden.
# AFTER IMPORT:
#   1) Customer LAN/AP uplinks: ether2, ether3, ether4, ether5, ether6, ether7, ether8, sfp1 attach to bridge bridge-syntropy-hs automatically
#   2) Confirm WireGuard last-handshake in Syntropy Admin → Sites
# PORTS USED:
#   OUT UDP 51820 → hub.syntropy.io (WireGuard hub)
#   OUT UDP 1812/1813 → radius.syntropy.io (FreeRADIUS)
#   IN  UDP 3799 (RADIUS CoA/DM) on WG only
#   IN  UDP 53 / 67 on Hotspot bridge (DNS + DHCP)
#   MGMT TCP 22/8291/8728 allowed from WG + local OOB only
# Terminal output: one clean SYNTROPY: line per step. The import below runs
# with verbose=no so executed commands are NOT echoed over it - re-import
# with verbose=yes only to debug a failure. The device log keeps SYNTROPY
# milestones, warnings and errors:
#   /log print where message~"SYNTROPY"

:put "SYNTROPY: Starting Syntropy bootstrap - configuring router..."
:log info "SYNTROPY: Starting Syntropy bootstrap - configuring router..."
# --- Safety: RouterOS 7 required; config snapshot taken before any change ---
:if ([:pick [/system resource get version] 0 1] != "7") do={
  :put "SYNTROPY: requires RouterOS 7.x - aborting, nothing was changed. (see log for the found version)"
  :log error ("SYNTROPY: bootstrap requires RouterOS 7.x, found " . [/system resource get version] . " - aborted")
  :error "SYNTROPY: requires RouterOS 7.x"
}
:do { /export compact file=pre-syntropy } on-error={ :log warning "SYNTROPY: pre-change export failed (flash full?) - continuing without a snapshot" }
:global synMgmtPortOK
:set synMgmtPortOK false

# --- 0. WAN connectivity + DNS (clean router; before WireGuard) ---
# Assumes ether1 is the uplink. Adjust WANInterface if your board differs.
:put "SYNTROPY: [1/10] Configuring WAN interface (ether1) and DNS servers (1.1.1.1, 8.8.8.8)"
:do { /interface list add name=WAN comment=syntropy-wan } on-error={}
:do { /interface list member add list=WAN interface=ether1 comment=syntropy-wan } on-error={}
:do { /interface list add name=LAN comment=syntropy-lan } on-error={}
:do { /interface list add name=MGMT comment=syntropy-mgmt-list } on-error={}
:put "SYNTROPY: WAN+DNS: enable ether1, static resolvers, DHCP client"
:do { /interface set [find name=ether1] disabled=no } on-error={}
/ip dns set servers=1.1.1.1,8.8.8.8 allow-remote-requests=yes
:do { /ip dhcp-client remove [find interface=ether1] } on-error={}
:do { /ip dhcp-client add interface=ether1 disabled=no use-peer-dns=no use-peer-ntp=yes add-default-route=yes comment=syntropy-wan } on-error={}
:put "SYNTROPY: waiting WAN DHCP on ether1"
:global synWanBound
:set synWanBound false
:global synWanI
:set synWanI 0
:while ($synWanI < 40) do={
  :if ([:len [/ip dhcp-client find where interface=ether1 status=bound]] > 0) do={
    :set synWanBound true
    :set synWanI 40
  } else={
    :delay 1s
    :set synWanI ($synWanI + 1)
  }
}
:if ($synWanBound) do={
  :put "SYNTROPY: WAN DHCP bound on ether1"
} else={
  :put "SYNTROPY: WAN DHCP not bound on ether1 after 40s - continuing"
  :log warning "SYNTROPY: WAN DHCP not bound on ether1 after 40s"
}
:global synDnsHost; :set synDnsHost "hub.syntropy.io"
:global synDnsOK
:set synDnsOK false
:global synDnsI
:set synDnsI 0
:while ($synDnsI < 15) do={
  :do {
    :resolve $synDnsHost
    :set synDnsOK true
    :set synDnsI 15
  } on-error={
    :delay 1s
    :set synDnsI ($synDnsI + 1)
  }
}
:if ($synDnsOK) do={
  :put ("SYNTROPY: DNS ready (" . $synDnsHost . ")")
} else={
  :put ("SYNTROPY: DNS resolve failed for " . $synDnsHost . " - continuing")
  :log warning ("SYNTROPY: DNS resolve failed for " . $synDnsHost)
}

:put "SYNTROPY: [2/10] Configuring WireGuard management tunnel (wg-syntropy)"
# --- 1. WireGuard management tunnel ---
:do { /interface wireguard remove [find name=wg-syntropy] } on-error={}
/interface wireguard add listen-port=13231 mtu=1420 name=wg-syntropy comment=syntropy-mgmt
/interface wireguard set [find name=wg-syntropy] private-key="PRIV"
:do { /ip address remove [find interface=wg-syntropy comment=syntropy-mgmt] } on-error={}
/ip address add address=10.66.0.5/32 interface=wg-syntropy comment=syntropy-mgmt
:do { /interface wireguard peers remove [find interface=wg-syntropy comment=syntropy-hub] } on-error={}
/interface wireguard peers add allowed-address=10.66.0.0/24 endpoint-address=hub.syntropy.io endpoint-port=51820 interface=wg-syntropy \
    public-key="HUBPUB" persistent-keepalive=25s comment=syntropy-hub
:do { /ip route remove [find comment=syntropy-mgmt-route] } on-error={}
:do { /ip route add dst-address=10.66.0.0/24 gateway=wg-syntropy distance=1 comment=syntropy-mgmt-route } on-error={}

:put "SYNTROPY: [3/10] Setting up Hotspot bridge (bridge-syntropy-hs), gateway IP (10.10.0.1/24), and DHCP pool"
# --- 2. Hotspot bridge, gateway IP, DHCP (AP uplink ports) ---
# Clean factory DHCP/hotspot that would steal the customer LAN.
# RB-11: removals are scoped to Syntropy-owned entries - config the script
# did not create is logged and left in place, never destroyed.
:do { /ip hotspot remove [find where name="hs-syntropy" or comment~"syntropy"] } on-error={}
:if ([:len [/ip hotspot find where name!="hs-syntropy"]] > 0) do={ :log warning "SYNTROPY: pre-existing hotspot server(s) left in place - review /ip hotspot print" }
:do { /ip dhcp-server remove [find name=hs-dhcp] } on-error={}
:if ([:len [/ip dhcp-server find where name!="hs-dhcp"]] > 0) do={ :log warning "SYNTROPY: pre-existing DHCP server(s) left in place - review /ip dhcp-server print" }
:do { /ip dhcp-server network remove [find comment=syntropy-lan] } on-error={}
:do { /ip dhcp-server network remove [find comment=syntropy-hs] } on-error={}
:do { /ip pool remove [find name=hs-pool] } on-error={}
:if ([:len [/interface bridge find name=bridge-syntropy-hs]] = 0) do={ /interface bridge add name=bridge-syntropy-hs arp=enabled comment=syntropy-hotspot } else={ /interface bridge set [find name=bridge-syntropy-hs] arp=enabled comment=syntropy-hotspot disabled=no }
:do { /interface vlan add name=vlan-syntropy-hs interface=bridge-syntropy-hs vlan-id=100 arp=proxy-arp comment=syntropy-hs-vlan } on-error={}
:do { /interface vlan set [find name=vlan-syntropy-hs] interface=bridge-syntropy-hs vlan-id=100 arp=proxy-arp } on-error={}
:do { /interface vlan add name=vlan-syntropy-ap interface=bridge-syntropy-hs vlan-id=88 arp=reply-only comment=syntropy-ap-vlan } on-error={}
:do { /interface vlan set [find name=vlan-syntropy-ap] interface=bridge-syntropy-hs vlan-id=88 arp=reply-only } on-error={}
:do { /interface list member remove [find comment=syntropy-lan] } on-error={}
:do { /interface list member add list=LAN interface=vlan-syntropy-hs comment=syntropy-lan } on-error={}
:do { /interface list member add list=LAN interface=vlan-syntropy-ap comment=syntropy-lan } on-error={}
:do { /system scheduler remove [find name=syntropy-vlan-rollback] } on-error={}
/system scheduler add name=syntropy-vlan-rollback interval=90s start-time=startup on-event=":log error \"SYNTROPY: VLAN rollback - restoring flat hotspot\"; :do { /interface bridge set [find name=bridge-syntropy-hs] vlan-filtering=no } on-error={}; :do { /ip address remove [find comment=syntropy-hs-gateway] } on-error={}; :do { /ip address add address=10.10.0.1/24 interface=bridge-syntropy-hs comment=syntropy-hs-gateway } on-error={}; :do { /ip dhcp-server set [find name=hs-dhcp] interface=bridge-syntropy-hs } on-error={}; :do { /ip hotspot set [find name=hs-syntropy] interface=bridge-syntropy-hs } on-error={}; /system scheduler remove [find name=syntropy-vlan-rollback]" comment=syntropy-vlan-rollback
:do { /ip address remove [find comment=syntropy-hs-gateway] } on-error={}
/ip address add address=10.10.0.1/24 interface=vlan-syntropy-hs comment=syntropy-hs-gateway
/ip pool add name=hs-pool ranges=10.10.0.10-10.10.0.250
/ip dhcp-server add name=hs-dhcp interface=vlan-syntropy-hs address-pool=hs-pool disabled=no lease-time=1h \
    authoritative=yes comment=syntropy-hs
/ip dhcp-server network add address=10.10.0.0/24 gateway=10.10.0.1 dns-server=10.10.0.1 comment=syntropy-hs
:do { /ip address remove [find comment=syntropy-ap-gateway] } on-error={}
/ip address add address=10.88.0.1/24 interface=vlan-syntropy-ap comment=syntropy-ap-gateway
:do { /ip dhcp-server remove [find name=ap-dhcp] } on-error={}
:do { /ip dhcp-server network remove [find comment=syntropy-ap] } on-error={}
/ip dhcp-server add name=ap-dhcp interface=vlan-syntropy-ap address-pool=static-only disabled=no lease-time=1d \
    authoritative=yes add-arp=yes comment=syntropy-ap
/ip dhcp-server network add address=10.88.0.0/24 gateway=10.88.0.1 dns-server=10.88.0.1 comment=syntropy-ap

# --- 2a. DHCP Option 114 - RFC 8910 Captive Portal API URL (per DHCP lease) ---
:do { /ip dhcp-server network set [find comment=syntropy-hs] dhcp-option-set="" } on-error={}
:do { [:parse "/ip dhcp-server network set [find comment=syntropy-hs] dhcp-option-114=\"\""] } on-error={}
:do { /ip dhcp-server option sets remove [find name=syn-capport-set] } on-error={}
:do { /ip dhcp-server option remove [find comment=syntropy-capport] } on-error={}
/ip dhcp-server set [find name=hs-dhcp] lease-script=":local capURL \"https://gate.syntropy.io/v1/captive/lab-gate\"; :local macName \$leaseActMAC; :while ([:typeof [:find \$macName \":\"]] != \"nil\") do={ :local p [:find \$macName \":\"]; :set macName ([:pick \$macName 0 \$p] . \"-\" . [:pick \$macName (\$p + 1) [:len \$macName]]) }; :local optName (\"syn-cap-\" . \$macName); :if (\$leaseBound = \"1\") do={ :do { /ip dhcp-server option remove [find name=\$optName] } on-error={}; :do { /ip dhcp-server option add name=\$optName code=114 value=(\"'\" . \$capURL . \"?mac=\" . \$leaseActMAC . \"'\") } on-error={ :log warning \"SYNTROPY: capport lease option add failed\" }; :do { /ip dhcp-server lease make-static [find where address=\$leaseActIP and server=\$leaseServerName] } on-error={}; :do { /ip dhcp-server lease set [find where address=\$leaseActIP and server=\$leaseServerName] dhcp-option=\$optName comment=syntropy-capport } on-error={ :log warning \"SYNTROPY: capport lease option attach failed\" } } else={ :do { /ip dhcp-server option remove [find name=\$optName] } on-error={}; :do { /ip dhcp-server lease remove [find where address=\$leaseActIP and server=\$leaseServerName and comment=syntropy-capport] } on-error={} }"

# Static DNS record for Hotspot login DNS name
:do { /ip dns static remove [find name=login.hotspot] } on-error={}
/ip dns static add name=login.hotspot address=10.10.0.1 comment=syntropy-hotspot-dns

:put "SYNTROPY: [4/10] Attaching customer LAN & AP uplink ports to Hotspot bridge"
# --- 2b. Bridge ports: customer LAN + AP uplinks (Grandstream etc.) ---
:do { /interface bridge port remove [find comment=syntropy-lan-port] } on-error={}
:do { /interface bridge port remove [find comment=syntropy-hs-port] } on-error={}
:do { /interface bridge port remove [find comment=syntropy-ap-port] } on-error={}
:do { /interface bridge port add bridge=bridge-syntropy-hs interface=ether2 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port hw=yes } on-error={
  :do { /interface bridge port add bridge=bridge-syntropy-hs interface=ether2 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port } on-error={}
}
:do { /interface bridge port add bridge=bridge-syntropy-hs interface=ether3 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port hw=yes } on-error={
  :do { /interface bridge port add bridge=bridge-syntropy-hs interface=ether3 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port } on-error={}
}
:do { /interface bridge port add bridge=bridge-syntropy-hs interface=ether4 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port hw=yes } on-error={
  :do { /interface bridge port add bridge=bridge-syntropy-hs interface=ether4 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port } on-error={}
}
:do { /interface bridge port add bridge=bridge-syntropy-hs interface=ether5 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port hw=yes } on-error={
  :do { /interface bridge port add bridge=bridge-syntropy-hs interface=ether5 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port } on-error={}
}
:do { /interface bridge port add bridge=bridge-syntropy-hs interface=ether6 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port hw=yes } on-error={
  :do { /interface bridge port add bridge=bridge-syntropy-hs interface=ether6 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port } on-error={}
}
:do { /interface bridge port add bridge=bridge-syntropy-hs interface=ether7 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port hw=yes } on-error={
  :do { /interface bridge port add bridge=bridge-syntropy-hs interface=ether7 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port } on-error={}
}
:do { /interface bridge port add bridge=bridge-syntropy-hs interface=ether8 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port hw=yes } on-error={
  :do { /interface bridge port add bridge=bridge-syntropy-hs interface=ether8 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port } on-error={}
}
:do { /interface bridge port add bridge=bridge-syntropy-hs interface=sfp1 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port hw=yes } on-error={
  :do { /interface bridge port add bridge=bridge-syntropy-hs interface=sfp1 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port } on-error={}
}

# Guest VLAN 100 is untagged on customer ports. VLAN 88 is tagged on AP uplinks.
:do { /interface bridge vlan remove [find comment=syntropy-vlan-100] } on-error={}
/interface bridge vlan add bridge=bridge-syntropy-hs vlan-ids=100 tagged=bridge-syntropy-hs untagged=ether2,ether3,ether4,ether5,ether6,ether7,ether8,sfp1 comment=syntropy-vlan-100
:do { /interface bridge vlan remove [find comment=syntropy-vlan-88] } on-error={}
/interface bridge vlan add bridge=bridge-syntropy-hs vlan-ids=88 tagged=bridge-syntropy-hs comment=syntropy-vlan-88

:put "SYNTROPY: Configuring management OOB (192.168.88.0/24)"
# --- 2c. Management OOB (192.168.88.0/24) - not for customers ---
:do { /interface bridge add name=bridge-syntropy-mgmt comment=syntropy-mgmt } on-error={}
:do { /ip address remove [find comment=syntropy-mgmt-oob] } on-error={}
:global synOOBClash false
:global synOOBClash; :foreach a in=[/ip address find where interface!=bridge-syntropy-mgmt] do={ :local ad [/ip address get $a address]; :local ip [:toip [:pick $ad 0 [:find $ad "/"]]]; :if (($ip in 192.168.88.0/24) || ([/ip address get $a network] = 192.168.88.0)) do={ :set synOOBClash true } }
:global synOOBClash; :foreach c in=[/ip dhcp-client find] do={ :do { :local gw [:toip [/ip dhcp-client get $c gateway]]; :if ([:typeof $gw] = "ip" && ($gw in 192.168.88.0/24)) do={ :set synOOBClash true } } on-error={} }
:global synOOBClash; :if ($synOOBClash) do={ :log warning "SYNTROPY: WAN overlaps 192.168.88.0/24 - management OOB address skipped (use the WG tunnel)" } else={ /ip address add address=192.168.88.1/24 interface=bridge-syntropy-mgmt comment=syntropy-mgmt-oob }
# RB-05: the OOB subnet exists on bridge-syntropy-mgmt only. Duplicating it
# on the factory bridge put the same /24 on two L3 interfaces (ARP-flux);
# OOB access = attach a port to the mgmt bridge, or use the WG tunnel.
:do { /ip pool remove [find name=mgmt-pool] } on-error={}
/ip pool add name=mgmt-pool ranges=192.168.88.10-192.168.88.50
:do { /ip dhcp-server remove [find name=mgmt-dhcp] } on-error={}
:do { /ip dhcp-server network remove [find comment=syntropy-mgmt] } on-error={}
/ip dhcp-server add name=mgmt-dhcp interface=bridge-syntropy-mgmt address-pool=mgmt-pool disabled=no lease-time=1h conflict-detection=no comment=syntropy-mgmt
/ip dhcp-server network add address=192.168.88.0/24 gateway=192.168.88.1 dns-server=192.168.88.1,1.1.1.1 comment=syntropy-mgmt
# Mgmt bridge has no member ports (no OOB port reserved) - access via the
# WG tunnel, or attach a port: /interface bridge port add bridge=bridge-syntropy-mgmt interface=<port>

:put "SYNTROPY: [5/10] Configuring FreeRADIUS AAA client & incoming CoA on UDP 3799"
# --- 3. FreeRADIUS client & incoming CoA ---
# BlastRADIUS note: RouterOS >= 7.15 supports "Require Message Auth" on the
# RADIUS client - enable it (and server-side require_message_authenticator=yes)
# once no pre-7.15 device remains on the platform. See docs/research/2026-10-08-radius-aaa-accounting.md
:do { /radius remove [find comment~"syntropy"] } on-error={}
/radius add service=hotspot,ppp address="radius.syntropy.io" secret="secret" authentication-port=1812 accounting-port=1813 timeout=3s src-address=10.66.0.5 comment=syntropy-radius
/radius incoming set accept=yes port=3799

:put "SYNTROPY: [6/10] Configuring MikroTik Hotspot server with RADIUS authentication"
# --- 4. Hotspot profile + server ---
:do { /ip hotspot profile remove [find name=syntropy-profile] } on-error={}
/ip hotspot profile add name=syntropy-profile use-radius=yes nas-port-type=wireless-802.11 \
    radius-accounting=yes radius-interim-update=received \
    login-by=http-pap,mac,cookie,mac-cookie \
    http-cookie-lifetime=1d html-directory=hotspot \
    hotspot-address=10.10.0.1 dns-name=login.hotspot
:do { /ip hotspot remove [find name=hs-syntropy] } on-error={}
/ip hotspot add name=hs-syntropy interface=vlan-syntropy-hs profile=syntropy-profile address-pool=hs-pool disabled=no idle-timeout=5m keepalive-timeout=none

# --- Single device (block tethering / hotspot sharing) ---
# Personal Hotspot NATs behind one MAC. RADIUS cannot see the extra device.
# TTL=1 toward clients + drop decremented TTL from the LAN.
# Disabled by default (safe default) — enable via hotspot.anti_sharing.
:do { /ip firewall mangle remove [find where !dynamic and comment~"syntropy-tether-"] } on-error={}
:do { /ip firewall filter remove [find where !dynamic and comment~"syntropy-tether-"] } on-error={}
:do { /ip firewall filter remove [find where !dynamic and comment~"syntropy-antishare-"] } on-error={}
:do { /ip firewall mangle remove [find where !dynamic and comment~"syntropy-antishare-"] } on-error={}
:do { /ip firewall mangle add chain=postrouting out-interface=vlan-syntropy-hs action=change-ttl new-ttl=set:1 passthrough=yes disabled=yes comment=syntropy-tether-ttl1 } on-error={}
:do { /ip firewall mangle add chain=forward in-interface=vlan-syntropy-hs action=mark-packet new-packet-mark=syntropy-tether passthrough=no ttl=equal:63 disabled=yes comment=syntropy-tether-ttl63 } on-error={}
:do { /ip firewall mangle add chain=forward in-interface=vlan-syntropy-hs action=mark-packet new-packet-mark=syntropy-tether passthrough=no ttl=equal:127 disabled=yes comment=syntropy-tether-ttl127 } on-error={}
:do { /ip firewall mangle add chain=forward in-interface=vlan-syntropy-hs action=mark-packet new-packet-mark=syntropy-tether passthrough=no ttl=equal:254 disabled=yes comment=syntropy-tether-ttl254 } on-error={}
:do { /ip firewall filter add chain=forward action=drop packet-mark=syntropy-tether disabled=yes comment=syntropy-tether-drop } on-error={}
:do { /ip firewall filter move [find comment=syntropy-tether-drop] 0 } on-error={}
:do { [:parse "/ipv6 firewall mangle remove [find comment~\"syntropy-tether-\"]"] } on-error={}
:do { [:parse "/ipv6 firewall filter remove [find comment~\"syntropy-tether-\"]"] } on-error={}
:do { /ip hotspot user profile add name=syntropy-1dev shared-users=1 transparent-proxy=no keepalive-timeout=none status-autorefresh=none } on-error={}
:do { /ip hotspot user profile set [find name=syntropy-1dev] shared-users=1 keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile set [find name=default] shared-users=1 } on-error={}
:do { /ip hotspot set [find name=hs-syntropy] addresses-per-mac=1 } on-error={}
:do { /ip hotspot user profile add name=syntropy-1dev shared-users=1 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile set [find name=syntropy-1dev] shared-users=1 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile add name=syntropy-2dev shared-users=2 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile set [find name=syntropy-2dev] shared-users=2 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile add name=syntropy-3dev shared-users=3 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile set [find name=syntropy-3dev] shared-users=3 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile add name=syntropy-4dev shared-users=4 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile set [find name=syntropy-4dev] shared-users=4 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile add name=syntropy-5dev shared-users=5 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile set [find name=syntropy-5dev] shared-users=5 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile add name=syntropy-6dev shared-users=6 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile set [find name=syntropy-6dev] shared-users=6 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile add name=syntropy-7dev shared-users=7 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile set [find name=syntropy-7dev] shared-users=7 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile add name=syntropy-8dev shared-users=8 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile set [find name=syntropy-8dev] shared-users=8 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile add name=syntropy-9dev shared-users=9 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile set [find name=syntropy-9dev] shared-users=9 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile add name=syntropy-10dev shared-users=10 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:do { /ip hotspot user profile set [find name=syntropy-10dev] shared-users=10 transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=31d } on-error={}
:put "SYNTROPY: Fetching captive portal HTML templates"
# --- Hotspot HTML Directory fetch from Gate ---
:do { /tool fetch url="https://gate.syntropy.io/hotspot/lab-gate/login.html" mode=https dst-path="hotspot/login.html" check-certificate=no } on-error={ :log warning "SYNTROPY: failed to fetch login.html" }
:do { /tool fetch url="https://gate.syntropy.io/hotspot/lab-gate/connect.html" mode=https dst-path="hotspot/connect.html" check-certificate=no } on-error={ :log warning "SYNTROPY: failed to fetch connect.html" }
:do { /tool fetch url="https://gate.syntropy.io/hotspot/lab-gate/alogin.html" mode=https dst-path="hotspot/alogin.html" check-certificate=no } on-error={ :log warning "SYNTROPY: failed to fetch alogin.html" }
:do { /tool fetch url="https://gate.syntropy.io/hotspot/lab-gate/error.html" mode=https dst-path="hotspot/error.html" check-certificate=no } on-error={ :log warning "SYNTROPY: failed to fetch error.html" }
:do { /system script remove [find name=syntropy-hotspot-html] } on-error={}
/system script add name=syntropy-hotspot-html owner=admin policy=read,write,test,ftp source="/tool fetch url=\"https://gate.syntropy.io/hotspot/lab-gate/login.html\" mode=https dst-path=\"hotspot/login.html\" check-certificate=no; /tool fetch url=\"https://gate.syntropy.io/hotspot/lab-gate/connect.html\" mode=https dst-path=\"hotspot/connect.html\" check-certificate=no; /tool fetch url=\"https://gate.syntropy.io/hotspot/lab-gate/alogin.html\" mode=https dst-path=\"hotspot/alogin.html\" check-certificate=no; /tool fetch url=\"https://gate.syntropy.io/hotspot/lab-gate/error.html\" mode=https dst-path=\"hotspot/error.html\" check-certificate=no"
:do { /system scheduler remove [find name=syntropy-hotspot-html] } on-error={}
/system scheduler add name=syntropy-hotspot-html interval=6h on-event=syntropy-hotspot-html start-time=startup comment=syntropy

:put "SYNTROPY: [7/10] Configuring Walled Garden allowlist for Gate portal & payment providers"
# --- 6. Walled Garden allowlist (Gate, API, Payment Providers) ---
:do { /ip hotspot walled-garden remove [find comment~"syntropy"] } on-error={}
:do { /ip hotspot walled-garden remove [find comment~"paystack"] } on-error={}
:do { /ip hotspot walled-garden remove [find comment~"monnify"] } on-error={}
:do { /ip hotspot walled-garden remove [find comment~"opay"] } on-error={}
:do { /ip hotspot walled-garden ip remove [find comment~"syntropy"] } on-error={}
:do { /ip hotspot walled-garden ip remove [find comment~"paystack"] } on-error={}
:do { /ip hotspot walled-garden ip remove [find comment~"monnify"] } on-error={}
:do { /ip hotspot walled-garden ip remove [find comment~"opay"] } on-error={}
:do { /ip hotspot walled-garden ip remove [find comment~"extra-allow"] } on-error={}
/ip hotspot walled-garden add dst-host="gate.syntropy.io" comment="syntropy-gate"
:do { /ip hotspot walled-garden ip add dst-host="gate.syntropy.io" protocol=tcp dst-port=443 action=accept comment="syntropy-gate" } on-error={ :log warning "SYNTROPY: https allow failed for gate.syntropy.io" }
/ip hotspot walled-garden add dst-host="api.syntropy.io" comment="syntropy-api"
:do { /ip hotspot walled-garden ip add dst-host="api.syntropy.io" protocol=tcp dst-port=443 action=accept comment="syntropy-api" } on-error={ :log warning "SYNTROPY: https allow failed for api.syntropy.io" }
/ip hotspot walled-garden add dst-host="paystack.com" comment="paystack"
:do { /ip hotspot walled-garden ip add dst-host="paystack.com" protocol=tcp dst-port=443 action=accept comment="paystack" } on-error={ :log warning "SYNTROPY: https allow failed for paystack.com" }
/ip hotspot walled-garden add dst-host="*.paystack.com" comment="paystack"
/ip hotspot walled-garden add dst-host="*.paystack.co" comment="paystack"
/ip hotspot walled-garden add dst-host="checkout.paystack.com" comment="paystack"
:do { /ip hotspot walled-garden ip add dst-host="checkout.paystack.com" protocol=tcp dst-port=443 action=accept comment="paystack" } on-error={ :log warning "SYNTROPY: https allow failed for checkout.paystack.com" }
/ip hotspot walled-garden add dst-host="api.paystack.co" comment="paystack"
:do { /ip hotspot walled-garden ip add dst-host="api.paystack.co" protocol=tcp dst-port=443 action=accept comment="paystack" } on-error={ :log warning "SYNTROPY: https allow failed for api.paystack.co" }
/ip hotspot walled-garden add dst-host="js.paystack.co" comment="paystack"
:do { /ip hotspot walled-garden ip add dst-host="js.paystack.co" protocol=tcp dst-port=443 action=accept comment="paystack" } on-error={ :log warning "SYNTROPY: https allow failed for js.paystack.co" }
/ip hotspot walled-garden add dst-host="*.monnify.com" comment="monnify"
/ip hotspot walled-garden add dst-host="sandbox.monnify.com" comment="monnify"
:do { /ip hotspot walled-garden ip add dst-host="sandbox.monnify.com" protocol=tcp dst-port=443 action=accept comment="monnify" } on-error={ :log warning "SYNTROPY: https allow failed for sandbox.monnify.com" }
/ip hotspot walled-garden add dst-host="api.monnify.com" comment="monnify"
:do { /ip hotspot walled-garden ip add dst-host="api.monnify.com" protocol=tcp dst-port=443 action=accept comment="monnify" } on-error={ :log warning "SYNTROPY: https allow failed for api.monnify.com" }
/ip hotspot walled-garden add dst-host="*.opaycheckout.com" comment="opay"
/ip hotspot walled-garden add dst-host="cashier.opaycheckout.com" comment="opay"
:do { /ip hotspot walled-garden ip add dst-host="cashier.opaycheckout.com" protocol=tcp dst-port=443 action=accept comment="opay" } on-error={ :log warning "SYNTROPY: https allow failed for cashier.opaycheckout.com" }
/ip hotspot walled-garden add dst-host="*.interswitchng.com" comment="interswitch"
/ip hotspot walled-garden add dst-host="*.flutterwave.com" comment="flutterwave"
/ip hotspot walled-garden add dst-host="*.remita.net" comment="remita"

:put "SYNTROPY: [8/10] Applying firewall filter rules and NAT masquerade"
# --- Fail-safe: armed rollback timer (EN-11) ---
# If the import dies mid-firewall this strips the syntropy filter set 90s
# later so the board stays reachable; a completed import disarms it.
:do { /system scheduler remove [find name=syntropy-rollback] } on-error={}
:global synRolledBack false
/system scheduler add name=syntropy-rollback interval=90s start-time=startup on-event=":log error \"SYNTROPY: ROLLBACK fired - stripping syntropy firewall rules\"; :global synRolledBack; :set synRolledBack true; :do { /ip firewall filter remove [find where !dynamic and comment=\"syntropy-input-final-drop\"] } on-error={}; :do { /ip firewall filter remove [find where !dynamic and comment~\"syntropy-\"] } on-error={}; /system scheduler remove [find name=syntropy-rollback]" comment=syntropy-rollback

# --- Firewall: baseline hardening (wipe defconf + syntropy, rebuild fail-safe) ---
# Order matters: management accepts first, restrictions next, terminal drop LAST.
# Every rule is individually error-caught: an import can no longer abort with
# half a firewall applied (2026-10-05 field incident).
:do { /ip firewall filter remove [find comment="defconf"] } on-error={}
:do { /ip firewall nat remove [find comment="defconf"] } on-error={}
:do { /ip firewall filter remove [find where !dynamic and comment~"syntropy-"] } on-error={}
:do { /ip firewall nat remove [find where !dynamic and comment~"syntropy-"] } on-error={}
:do { /interface list add name=MGMT comment=syntropy-mgmt-list } on-error={}
:do { /interface list member add list=MGMT interface=wg-syntropy comment=syntropy-mgmt-list } on-error={}
:do { /interface list member add list=MGMT interface=bridge-syntropy-mgmt comment=syntropy-mgmt-list } on-error={}
:do { /ip firewall address-list remove [find list=syntropy-bogons] } on-error={}
:do { /ip firewall address-list add list=syntropy-bogons address=10.0.0.0/8 comment=syntropy-bogons } on-error={ :log error "SYNTROPY: bogon address-list add failed" }
:do { /ip firewall address-list add list=syntropy-bogons address=172.16.0.0/12 comment=syntropy-bogons } on-error={ :log error "SYNTROPY: bogon address-list add failed" }
:do { /ip firewall address-list add list=syntropy-bogons address=192.168.0.0/16 comment=syntropy-bogons } on-error={ :log error "SYNTROPY: bogon address-list add failed" }
:do { /ip firewall address-list add list=syntropy-bogons address=127.0.0.0/8 comment=syntropy-bogons } on-error={ :log error "SYNTROPY: bogon address-list add failed" }
:do { /ip firewall address-list add list=syntropy-bogons address=169.254.0.0/16 comment=syntropy-bogons } on-error={ :log error "SYNTROPY: bogon address-list add failed" }
:do { /ip firewall address-list add list=syntropy-bogons address=224.0.0.0/4 comment=syntropy-bogons } on-error={ :log error "SYNTROPY: bogon address-list add failed" }
:do { /ip firewall address-list add list=syntropy-bogons address=240.0.0.0/4 comment=syntropy-bogons } on-error={ :log error "SYNTROPY: bogon address-list add failed" }
:do { /ip firewall filter add chain=input action=accept connection-state=established,related,untracked comment=syntropy-input-est } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept connection-state=established,related,untracked comment=syntropy-input-est" }
:do { /ip firewall filter add chain=forward action=accept connection-state=established,related,untracked comment=syntropy-fwd-est } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=accept connection-state=established,related,untracked comment=syntropy-fwd-est" }
:do { /ip firewall filter add chain=input action=accept protocol=udp dst-port=13231 in-interface-list=!LAN comment=syntropy-wg-listen } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=udp dst-port=13231 in-interface-list=!LAN comment=syntropy-wg-listen" }
:do { /ip firewall filter add chain=input action=accept protocol=udp dst-port=3799 in-interface=wg-syntropy comment=syntropy-coa-in } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=udp dst-port=3799 in-interface=wg-syntropy comment=syntropy-coa-in" }
:do { /ip firewall filter add chain=input action=accept protocol=icmp in-interface=wg-syntropy comment=syntropy-icmp-wg } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=icmp in-interface=wg-syntropy comment=syntropy-icmp-wg" }
:do { /ip firewall filter add chain=input action=accept protocol=tcp dst-port=22,8291,8728,8729 in-interface=wg-syntropy comment=syntropy-mgmt-wg } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=tcp dst-port=22,8291,8728,8729 in-interface=wg-syntropy comment=syntropy-mgmt-wg" }
:do { /ip firewall filter add chain=input action=accept protocol=tcp dst-port=22,8291,8728,8729 src-address=192.168.88.0/24 comment=syntropy-mgmt-local } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=tcp dst-port=22,8291,8728,8729 src-address=192.168.88.0/24 comment=syntropy-mgmt-local" }
:do { /ip firewall filter add chain=input action=accept protocol=udp dst-port=53 in-interface=vlan-syntropy-hs comment=syntropy-lan-dns-udp } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=udp dst-port=53 in-interface=vlan-syntropy-hs comment=syntropy-lan-dns-udp" }
:do { /ip firewall filter add chain=input action=accept protocol=tcp dst-port=53 in-interface=vlan-syntropy-hs comment=syntropy-lan-dns-tcp } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=tcp dst-port=53 in-interface=vlan-syntropy-hs comment=syntropy-lan-dns-tcp" }
:do { /ip firewall filter add chain=input action=accept protocol=udp dst-port=67 in-interface=vlan-syntropy-hs comment=syntropy-lan-dhcp } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=udp dst-port=67 in-interface=vlan-syntropy-hs comment=syntropy-lan-dhcp" }
:do { /ip firewall filter add chain=input action=accept protocol=icmp in-interface=vlan-syntropy-hs comment=syntropy-lan-icmp } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=icmp in-interface=vlan-syntropy-hs comment=syntropy-lan-icmp" }
:do { /ip firewall filter add chain=input action=accept protocol=udp dst-port=67 in-interface=vlan-syntropy-ap src-address=10.88.0.0/24 comment=syntropy-ap-dhcp } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=udp dst-port=67 in-interface=vlan-syntropy-ap src-address=10.88.0.0/24 comment=syntropy-ap-dhcp" }
:do { /ip firewall filter add chain=input action=accept protocol=udp dst-port=53 in-interface=vlan-syntropy-ap src-address=10.88.0.0/24 comment=syntropy-ap-dns-udp } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=udp dst-port=53 in-interface=vlan-syntropy-ap src-address=10.88.0.0/24 comment=syntropy-ap-dns-udp" }
:do { /ip firewall filter add chain=input action=accept protocol=tcp dst-port=53 in-interface=vlan-syntropy-ap src-address=10.88.0.0/24 comment=syntropy-ap-dns-tcp } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=tcp dst-port=53 in-interface=vlan-syntropy-ap src-address=10.88.0.0/24 comment=syntropy-ap-dns-tcp" }
:do { /ip firewall filter add chain=input action=accept protocol=icmp in-interface=vlan-syntropy-ap src-address=10.88.0.0/24 comment=syntropy-ap-icmp } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=icmp in-interface=vlan-syntropy-ap src-address=10.88.0.0/24 comment=syntropy-ap-icmp" }
# OOB mgmt bridge keeps DHCP/DNS/ICMP so the 192.168.88.x fallback stays usable
:do { /ip firewall filter add chain=input action=accept protocol=udp dst-port=67 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dhcp } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=udp dst-port=67 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dhcp" }
:do { /ip firewall filter add chain=input action=accept protocol=udp dst-port=53 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dns-udp } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=udp dst-port=53 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dns-udp" }
:do { /ip firewall filter add chain=input action=accept protocol=tcp dst-port=53 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dns-tcp } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=tcp dst-port=53 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dns-tcp" }
:do { /ip firewall filter add chain=input action=accept protocol=icmp in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-icmp } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=icmp in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-icmp" }
:do { /ip firewall filter add chain=input action=drop in-interface-list=WAN src-address-list=syntropy-bogons comment=syntropy-drop-wan-bogon } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=drop in-interface-list=WAN src-address-list=syntropy-bogons comment=syntropy-drop-wan-bogon" }
:do { /ip firewall filter add chain=forward action=drop in-interface-list=WAN src-address-list=syntropy-bogons comment=syntropy-drop-wan-fwd-bogon } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop in-interface-list=WAN src-address-list=syntropy-bogons comment=syntropy-drop-wan-fwd-bogon" }
:do { /ip firewall filter add chain=input action=drop connection-state=invalid comment=syntropy-drop-invalid } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=drop connection-state=invalid comment=syntropy-drop-invalid" }
:do { /ip firewall filter add chain=forward action=drop connection-state=invalid comment=syntropy-fwd-drop-invalid } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop connection-state=invalid comment=syntropy-fwd-drop-invalid" }
:do { /ip firewall filter add chain=input action=reject reject-with=tcp-reset protocol=tcp dst-port=853 in-interface=vlan-syntropy-hs comment=syntropy-reject-dot } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=reject reject-with=tcp-reset protocol=tcp dst-port=853 in-interface=vlan-syntropy-hs comment=syntropy-reject-dot" }
:do { /ip firewall filter add chain=forward action=reject reject-with=tcp-reset protocol=tcp dst-port=853 in-interface=vlan-syntropy-hs comment=syntropy-reject-dot-fwd } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=reject reject-with=tcp-reset protocol=tcp dst-port=853 in-interface=vlan-syntropy-hs comment=syntropy-reject-dot-fwd" }
:do { /ip firewall filter add chain=input action=drop protocol=udp dst-port=853 in-interface=vlan-syntropy-hs comment=syntropy-block-doq } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=drop protocol=udp dst-port=853 in-interface=vlan-syntropy-hs comment=syntropy-block-doq" }
:do { /ip firewall filter add chain=forward action=drop protocol=udp dst-port=853 in-interface=vlan-syntropy-hs comment=syntropy-block-doq-fwd } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop protocol=udp dst-port=853 in-interface=vlan-syntropy-hs comment=syntropy-block-doq-fwd" }
:do { /ip firewall filter add chain=forward action=drop protocol=tcp dst-port=25 in-interface=vlan-syntropy-hs out-interface-list=WAN comment=syntropy-block-smtp } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop protocol=tcp dst-port=25 in-interface=vlan-syntropy-hs out-interface-list=WAN comment=syntropy-block-smtp" }
:do { /ip firewall filter add chain=forward action=drop protocol=tcp dst-port=443 in-interface=vlan-syntropy-hs tls-host=cloudflare-dns.com comment=syntropy-block-doh } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop protocol=tcp dst-port=443 in-interface=vlan-syntropy-hs tls-host=cloudflare-dns.com comment=syntropy-block-doh" }
:do { /ip firewall filter add chain=forward action=drop protocol=tcp dst-port=443 in-interface=vlan-syntropy-hs tls-host=dns.google comment=syntropy-block-doh } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop protocol=tcp dst-port=443 in-interface=vlan-syntropy-hs tls-host=dns.google comment=syntropy-block-doh" }
:do { /ip firewall filter add chain=forward action=drop protocol=tcp dst-port=443 in-interface=vlan-syntropy-hs tls-host=dns.quad9.net comment=syntropy-block-doh } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop protocol=tcp dst-port=443 in-interface=vlan-syntropy-hs tls-host=dns.quad9.net comment=syntropy-block-doh" }
:do { /ip firewall filter add chain=forward action=drop protocol=tcp dst-port=443 in-interface=vlan-syntropy-hs tls-host=dns.adguard.com comment=syntropy-block-doh } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop protocol=tcp dst-port=443 in-interface=vlan-syntropy-hs tls-host=dns.adguard.com comment=syntropy-block-doh" }
:do { /ip firewall filter add chain=forward action=drop protocol=tcp dst-port=443 in-interface=vlan-syntropy-hs tls-host=use-application-dns.net comment=syntropy-block-doh } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop protocol=tcp dst-port=443 in-interface=vlan-syntropy-hs tls-host=use-application-dns.net comment=syntropy-block-doh" }
:do { /ip firewall filter add chain=input action=drop protocol=udp src-port=67 in-interface=vlan-syntropy-hs comment=syntropy-drop-rogue-dhcp } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=drop protocol=udp src-port=67 in-interface=vlan-syntropy-hs comment=syntropy-drop-rogue-dhcp" }
:do { /ip firewall filter add chain=forward action=drop in-interface=vlan-syntropy-hs dst-address=10.88.0.0/24 comment=syntropy-drop-guest-ap } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop in-interface=vlan-syntropy-hs dst-address=10.88.0.0/24 comment=syntropy-drop-guest-ap" }
:do { /ip firewall filter add chain=forward action=drop in-interface=vlan-syntropy-ap dst-address=10.10.0.0/24 comment=syntropy-drop-ap-guest } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop in-interface=vlan-syntropy-ap dst-address=10.10.0.0/24 comment=syntropy-drop-ap-guest" }
:do { /ip firewall filter add chain=forward action=accept in-interface=vlan-syntropy-ap out-interface-list=WAN comment=syntropy-ap-wan } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=accept in-interface=vlan-syntropy-ap out-interface-list=WAN comment=syntropy-ap-wan" }
:do { /ip firewall filter add chain=input action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-new } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-new" }
:do { /ip firewall filter add chain=forward action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-fwd-new } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-fwd-new" }
:do { /ip firewall filter add chain=input action=accept protocol=tcp dst-port=80,443,64872-64875 in-interface=vlan-syntropy-hs comment=syntropy-hotspot-local } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=accept protocol=tcp dst-port=80,443,64872-64875 in-interface=vlan-syntropy-hs comment=syntropy-hotspot-local" }
# Terminal input drop: everything not accepted above is refused (guests cannot reach SSH/Winbox/API)
:global synRolledBack; :if ($synRolledBack = true) do={ :log error "SYNTROPY: rollback already fired - terminal input drop NOT added" } else={ :if ([:len [/ip firewall filter find where !dynamic and chain=input and action=accept and comment="syntropy-input-est"]] > 0 && [:len [/ip firewall filter find where !dynamic and chain=input and action=accept and comment="syntropy-wg-listen"]] > 0 && [:len [/ip firewall filter find where !dynamic and chain=input and action=accept and comment="syntropy-mgmt-wg"]] > 0 && [:len [/ip firewall filter find where !dynamic and chain=input and action=accept and comment="syntropy-mgmt-local"]] > 0) do={ :do { /ip firewall filter add chain=input action=drop comment=syntropy-input-final-drop } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=drop comment=syntropy-input-final-drop" } } else={ :log error "SYNTROPY: management accepts missing - terminal input drop NOT added" } }
:do { /ip firewall filter add chain=forward action=drop in-interface=vlan-syntropy-hs out-interface=wg-syntropy comment=syntropy-fwd-block-guest-wg } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop in-interface=vlan-syntropy-hs out-interface=wg-syntropy comment=syntropy-fwd-block-guest-wg" }

:do { /ip firewall nat add chain=srcnat action=masquerade out-interface=ether1 comment=syntropy-nat } on-error={ :log error "SYNTROPY: firewall rule failed: /ip firewall nat add chain=srcnat action=masquerade out-interface=ether1 comment=syntropy-nat" }
:do { /ip firewall nat add chain=srcnat action=masquerade out-interface=wg-syntropy comment=syntropy-nat-wg } on-error={ :log error "SYNTROPY: firewall rule failed: /ip firewall nat add chain=srcnat action=masquerade out-interface=wg-syntropy comment=syntropy-nat-wg" }

# --- Services: disable unused; lock side-channel management planes ---
/ip service set telnet disabled=yes
/ip service set ftp disabled=yes
/ip service set www disabled=yes
/ip service set www-ssl disabled=yes
/ip service set api disabled=no
/ip service set api-ssl disabled=yes
/ip service set winbox disabled=no
/ip service set ssh disabled=no
:do { /ip ssh set strong-crypto=yes } on-error={}
:do { /tool mac-server set allowed-interface-list=MGMT } on-error={ :log error "SYNTROPY: mac-server MGMT scoping failed" }
:do { /tool mac-server mac-winbox set allowed-interface-list=MGMT } on-error={ :log error "SYNTROPY: mac-winbox MGMT scoping failed" }
:do { /tool mac-server ping set enabled=no } on-error={}
:do { /ip neighbor discovery-settings set discover-interface-list=MGMT } on-error={ :log error "SYNTROPY: discovery MGMT scoping failed" }
:do { /tool bandwidth-server set enabled=no } on-error={}
:do { /ip cloud set ddns-enabled=auto update-time=no } on-error={}
:do { [:parse "/ipv6 firewall filter remove [find where !dynamic and comment~\"syntropy-v6-\"]"] } on-error={}
:do { /ipv6 firewall filter add chain=input action=accept connection-state=established,related,untracked comment=syntropy-v6-est } on-error={}
:do { /ipv6 firewall filter add chain=input action=accept protocol=icmpv6 comment=syntropy-v6-icmp } on-error={}
:do { /ipv6 firewall filter add chain=input action=accept src-address=fe80::/10 comment=syntropy-v6-ll-mgmt } on-error={}
:do { /ipv6 firewall filter add chain=input action=drop comment=syntropy-v6-input-drop } on-error={}
:do { /ipv6 firewall filter add chain=forward action=drop comment=syntropy-v6-fwd-drop } on-error={}
:do { /tool romon set enabled=no } on-error={}
:do { /ip proxy set enabled=no } on-error={}
:do { /ip socks set enabled=no } on-error={}
:do { /ip upnp set enabled=no } on-error={}
:do { /ip firewall service-port disable sip } on-error={}
:do { /ip settings set tcp-syncookies=yes } on-error={}

# --- NTP Client ---
/system ntp client set enabled=yes
:do { /system ntp client servers remove [find where comment~"syntropy"] } on-error={}
:do { /system ntp client servers add address=ng.pool.ntp.org comment=syntropy-ntp } on-error={}

# --- On-board open Wi-Fi. One radio only: the requested name, then wifi1/wlan1. ---
:global synRadio ""
:if ([:len $synRadio] = 0 && [:len [/interface find name="wlan1"]] > 0) do={ :global synRadio; :set synRadio "wlan1" }
:if ([:len $synRadio] = 0 && [:len [/interface find name="wifi1"]] > 0) do={ :global synRadio; :set synRadio "wifi1" }
:if ([:len $synRadio] = 0 && [:len [/interface find name="wifi2"]] > 0) do={ :global synRadio; :set synRadio "wifi2" }
:if ([:len $synRadio] = 0 && [:len [/interface find name="wlan2"]] > 0) do={ :global synRadio; :set synRadio "wlan2" }
:if ([:len $synRadio] = 0) do={ :log warning "SYNTROPY: no onboard radio (wifi1/wlan1) - Wi-Fi not started" } else={
  :global synRadio
  :do { [:parse "/interface wifi security remove [find name=syntropy-guest-open]"] } on-error={}
  :do { [:parse "/interface wifi configuration remove [find name=syntropy-guest-cfg]"] } on-error={}
  :do { [:parse "/interface wifi security add name=syntropy-guest-open authentication-types=\"\" disable-pmkid=no"] } on-error={ :log error "SYNTROPY: wifi security profile add failed" }
  :do { [:parse "/interface wifi configuration add name=syntropy-guest-cfg ssid=\"Syntropy WIFI\" country=\"Nigeria\" security=syntropy-guest-open mode=ap channel.band=2ghz-ax channel.width=20mhz channel.frequency=2437"] } on-error={}
  :if ([:len [/interface wifi configuration find name=syntropy-guest-cfg]] = 0) do={
    :do { [:parse "/interface wifi configuration add name=syntropy-guest-cfg ssid=\"Syntropy WIFI\" country=\"Nigeria\" security=syntropy-guest-open mode=ap"] } on-error={ :log error "SYNTROPY: wifi configuration add failed" }
  }
  :if ([:len [/interface wifi find name=$synRadio]] > 0) do={
    :do { /interface wifi set [find name=$synRadio] disabled=yes } on-error={}
    :do { /interface wifi set [find name=$synRadio] configuration=syntropy-guest-cfg disabled=no comment=syntropy-guest-ap } on-error={ :log error "SYNTROPY: wifi radio configure failed" }
    :do { /interface bridge port add bridge=bridge-syntropy-hs interface=$synRadio pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port } on-error={ :log error "SYNTROPY: wifi bridge port add failed" }
    :do { /interface bridge vlan set [find comment=syntropy-vlan-100] untagged=([/interface bridge vlan get [find comment=syntropy-vlan-100] untagged],$synRadio) } on-error={ :log error "SYNTROPY: guest VLAN radio member failed" }
  } else={
    :do { [:parse "/interface wireless security-profiles remove [find name=syntropy-guest-open]"] } on-error={}
    :do { [:parse "/interface wireless security-profiles add name=syntropy-guest-open mode=none"] } on-error={}
    :do { [:parse "/interface wireless set [find default-name=$synRadio] mode=ap-bridge ssid=\"Syntropy WIFI\" security-profile=syntropy-guest-open country=\"Nigeria\" disabled=no band=2ghz-b/g/n"] } on-error={}
    :do { [:parse "/interface wireless set [find name=$synRadio] mode=ap-bridge ssid=\"Syntropy WIFI\" security-profile=syntropy-guest-open disabled=no"] } on-error={}
    :do { /interface bridge port add bridge=bridge-syntropy-hs interface=$synRadio pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port } on-error={ :log error "SYNTROPY: wifi bridge port add failed" }
    :do { /interface bridge vlan set [find comment=syntropy-vlan-100] untagged=([/interface bridge vlan get [find comment=syntropy-vlan-100] untagged],$synRadio) } on-error={ :log error "SYNTROPY: guest VLAN radio member failed" }
  }
  :put ("SYNTROPY: Wi-Fi " . $synRadio . " is up on the hotspot")
}

:put "SYNTROPY: Edge API user for metrics/config push"
# --- 11. Edge API user (config push + metrics over WG :8728) ---
:do { /user remove [find name=syntropy-edge] } on-error={}
:do { /user group add name=syntropy-edge policy=read,write,api,test,reboot,!local,!telnet,!ssh,!ftp,!password,!web } on-error={}
:do { /user add name=syntropy-edge password="pass123456" group=syntropy-edge comment=syntropy-metrics } on-error={
  :do { /user set [find name=syntropy-edge] password="pass123456" } on-error={}
}

# --- 12. Push telemetry every 60s (POST JSON; EN-10) ---
:do { /system script remove [find name=syntropy-telemetry] } on-error={}
/system script add name=syntropy-telemetry owner=admin policy=read,write,test,ftp source=":local cpu [/system resource get cpu-load]; :local free [/system resource get free-memory]; :local total [/system resource get total-memory]; :local mem 0; :if (\$total > 0) do={ :set mem (100 - ((\$free * 100) / \$total)) }; :local freeh [/system resource get free-hdd-space]; :local totalh [/system resource get total-hdd-space]; :local disk 0; :if (\$totalh > 0) do={ :set disk (100 - ((\$freeh * 100) / \$totalh)) }; :local ver [/system resource get version]; :local sp [:find \$ver \" \"]; :if ([:typeof \$sp] != \"nil\") do={ :set ver [:pick \$ver 0 \$sp] }; :local board [/system resource get board-name]; :local fw \"\"; :do { :set fw [/system routerboard get current-firmware] } on-error={}; :local payload (\"{\\\"cpu_load_pct\\\":\" . \$cpu . \",\\\"memory_used_pct\\\":\" . \$mem . \",\\\"disk_used_pct\\\":\" . \$disk . \",\\\"os_version\\\":\\\"\" . \$ver . \"\\\",\\\"board_name\\\":\\\"\" . \$board . \"\\\",\\\"firmware\\\":\\\"\" . \$fw . \"\\\"}\"); :do { /tool fetch url=\"http://gate.syntropy.io/v1/edge/telemetry/tokentest\" http-method=post http-data=\$payload http-header-field=\"Content-Type: application/json\" keep-result=no } on-error={}"
:do { /system scheduler remove [find name=syntropy-telemetry] } on-error={}
/system scheduler add name=syntropy-telemetry interval=60s on-event=syntropy-telemetry start-time=startup comment=syntropy
:do { /system script run syntropy-telemetry } on-error={}

:put "SYNTROPY: [10/10] Setting system identity (syn-abc123) & finalizing"
# --- 13. System identity = NAS-Identifier ---
/system identity set name="syn-abc123"
# FreeRADIUS nas.shortname MUST equal: syn-abc123

# Enable VLAN filtering last. The rollback armed with the address move
# restores the flat bridge if this import dies before the disarm.
/interface bridge set [find name=bridge-syntropy-hs] vlan-filtering=yes
:do { /system scheduler remove [find name=syntropy-vlan-rollback] } on-error={}
:put "SYNTROPY: VLAN filtering on - management VLAN 88, guest VLAN 100"

# --- 15. Import complete - disarm the rollback timer ---
:do { /system scheduler remove [find name=syntropy-rollback] } on-error={}
:put "SYNTROPY: rollback timer disarmed - import complete"

:put "SYNTROPY: bootstrap complete - Syntropy Captive Portal is fully configured and ready!"
:log info "SYNTROPY: bootstrap complete - Syntropy Captive Portal is fully configured and ready!"
# =============================================================================
# HOTSPOT CAPTIVE PORTAL READY
#
# 1) Access Points / customer LAN:
#    - AP mode: bridge. AP DHCP server and NAT off.
#    - AP management VLAN 88 (DHCP client). Guest SSID untagged (VLAN 100).
#    - The router reserves 10.88.0.10-10.88.0.250 on vlan-syntropy-ap for those APs.
#    - AP/customer uplinks plug into: ether2, ether3, ether4, ether5, ether6, ether7, ether8, sfp1 (members of hotspot bridge bridge-syntropy-hs)
#    - On-board radio (wlan1) broadcasts "Syntropy WIFI" and joins bridge-syntropy-hs
#    - No OOB port reserved: manage via the WG tunnel or attach a mgmt port
# 2) Devices join Wi-Fi → get 10.10.0.0/24 / DNS 10.10.0.1 → redirected to Gate captive portal
# 3) Debug (see docs/ops/router-debug-runbook.md):
#    /interface wireguard peers print            <- tunnel: last-handshake, rx/tx
#    /ip route print where comment~"syntropy"    <- mgmt route via tunnel
#    /ip hotspot active print ; /ip hotspot host print
#    /radius monitor [find comment="syntropy-radius"]   <- NOT index 0 (RB-17)
#    /log print follow where message~"SYNTROPY"
# Mgmt: Winbox via WG (10.66.0.0/24) or 192.168.88.1 OOB
# =============================================================================
