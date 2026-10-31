# =============================================================================
# Syntropy bootstrap v10.2 - RouterOS 7+ (vpn_only Profile)
# VPN-Only Mode: WireGuard reverse management tunnel only
# mode=vpn_only  identity=syn-abc123  api=api.syntropy.io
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
:do { /ip firewall filter add chain=input action=drop in-interface-list=WAN src-address-list=syntropy-bogons comment=syntropy-drop-wan-bogon } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=drop in-interface-list=WAN src-address-list=syntropy-bogons comment=syntropy-drop-wan-bogon" }
:do { /ip firewall filter add chain=forward action=drop in-interface-list=WAN src-address-list=syntropy-bogons comment=syntropy-drop-wan-fwd-bogon } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop in-interface-list=WAN src-address-list=syntropy-bogons comment=syntropy-drop-wan-fwd-bogon" }
:do { /ip firewall filter add chain=input action=drop connection-state=invalid comment=syntropy-drop-invalid } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=drop connection-state=invalid comment=syntropy-drop-invalid" }
:do { /ip firewall filter add chain=forward action=drop connection-state=invalid comment=syntropy-fwd-drop-invalid } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop connection-state=invalid comment=syntropy-fwd-drop-invalid" }
:do { /ip firewall filter add chain=input action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-new } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-new" }
:do { /ip firewall filter add chain=forward action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-fwd-new } on-error={ :log error "SYNTROPY: firewall rule failed: chain=forward action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-fwd-new" }
# Terminal input drop: everything not accepted above is refused (guests cannot reach SSH/Winbox/API)
:global synRolledBack; :if ($synRolledBack = true) do={ :log error "SYNTROPY: rollback already fired - terminal input drop NOT added" } else={ :if ([:len [/ip firewall filter find where !dynamic and chain=input and action=accept and comment="syntropy-input-est"]] > 0 && [:len [/ip firewall filter find where !dynamic and chain=input and action=accept and comment="syntropy-wg-listen"]] > 0 && [:len [/ip firewall filter find where !dynamic and chain=input and action=accept and comment="syntropy-mgmt-wg"]] > 0 && [:len [/ip firewall filter find where !dynamic and chain=input and action=accept and comment="syntropy-mgmt-local"]] > 0) do={ :do { /ip firewall filter add chain=input action=drop comment=syntropy-input-final-drop } on-error={ :log error "SYNTROPY: firewall rule failed: chain=input action=drop comment=syntropy-input-final-drop" } } else={ :log error "SYNTROPY: management accepts missing - terminal input drop NOT added" } }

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

/system identity set name="syn-abc123"
:do { /system scheduler remove [find name=syntropy-rollback] } on-error={}
:put "SYNTROPY: VPN-only profile complete - confirm WireGuard last-handshake in Admin"
:log info "SYNTROPY: VPN-only profile complete - confirm WireGuard last-handshake in Admin"
# VPN-only profile complete.
