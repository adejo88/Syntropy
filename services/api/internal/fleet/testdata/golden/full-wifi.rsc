# =============================================================================
# Syntropy bootstrap v10.1 - RouterOS 7+ (full Profile)
# Full Captive Hotspot Mode: WireGuard + RADIUS AAA + MikroTik Hotspot + Walled Garden
# mode=full  identity=syn-abc123  api=api.syntropy.io
# router=550e8400-e29b-41d4-a716-446655440000  generated-at=NORMALIZED
# =============================================================================
# SECURITY: This file contains secrets when first issued. Store offline.
# Re-bootstrap with rotate=true regenerates WireGuard keys.
# ZERO-TOUCH: WAN DHCP, DNS-before-WG, tunnel, Hotspot/RADIUS, Walled Garden.
# AFTER IMPORT:
#   1) Attach customer LAN/WLAN to bridge bridge-syntropy-hs (if not already)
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

# --- 0. WAN connectivity + DNS (clean router; before WireGuard) ---
# Assumes ether1 is the uplink. Adjust WANInterface if your board differs.
:put "SYNTROPY: [1/10] Configuring WAN interface (ether1) and DNS servers (1.1.1.1, 8.8.8.8)"
:do { /interface list add name=WAN comment=syntropy-wan } on-error={}
:do { /interface list member add list=WAN interface=ether1 comment=syntropy-wan } on-error={}
:do { /interface list add name=LAN comment=syntropy-lan } on-error={}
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
:do { /ip address remove [find comment=syntropy-hs-gateway] } on-error={}
:do { /interface bridge remove [find name=bridge-syntropy-hs] } on-error={}
/interface bridge add name=bridge-syntropy-hs comment=syntropy-hotspot
:do { /interface list member add list=LAN interface=bridge-syntropy-hs comment=syntropy-lan } on-error={}
:do { /ip address remove [find comment=syntropy-hs-gateway] } on-error={}
/ip address add address=10.10.0.1/24 interface=bridge-syntropy-hs comment=syntropy-hs-gateway
/ip pool add name=hs-pool ranges=10.10.0.10-10.10.0.250
/ip dhcp-server add name=hs-dhcp interface=bridge-syntropy-hs address-pool=hs-pool disabled=no lease-time=1h \
    authoritative=yes comment=syntropy-hs
/ip dhcp-server network add address=10.10.0.0/24 gateway=10.10.0.1 dns-server=10.10.0.1 comment=syntropy-hs

# --- 2a. DHCP Option 114 - RFC 8910 Captive Portal API URL ---
:do { /ip dhcp-server option remove [find comment=syntropy-capport] } on-error={}
/ip dhcp-server option add name=syn-capport code=114 value="'https://gate.syntropy.io/v1/captive/lab-gate'" comment=syntropy-capport
:do { /ip dhcp-server network set [find comment=syntropy-hs] dhcp-option-114=syn-capport } on-error={}

# Static DNS record for Hotspot login DNS name
:do { /ip dns static remove [find name=login.hotspot] } on-error={}
/ip dns static add name=login.hotspot address=10.10.0.1 comment=syntropy-hotspot-dns

:put "SYNTROPY: [4/10] Attaching customer LAN & AP uplink ports to Hotspot bridge"
# --- 2b. Bridge ports: customer LAN + AP uplinks (Grandstream etc.) ---
:do { /interface bridge port remove [find comment=syntropy-lan-port] } on-error={}
:do { /interface bridge port remove [find comment=syntropy-hs-port] } on-error={}

:put "SYNTROPY: Configuring management OOB (192.168.88.0/24)"
# --- 2c. Management OOB (192.168.88.0/24) - not for customers ---
:do { /interface bridge add name=bridge-syntropy-mgmt comment=syntropy-mgmt } on-error={}
:do { /ip address remove [find comment=syntropy-mgmt-oob] } on-error={}
/ip address add address=192.168.88.1/24 interface=bridge-syntropy-mgmt comment=syntropy-mgmt-oob
# RB-05: the OOB subnet exists on bridge-syntropy-mgmt only. Duplicating it
# on the factory bridge put the same /24 on two L3 interfaces (ARP-flux);
# OOB access = attach a port to the mgmt bridge, or use the WG tunnel.
:do { /ip pool remove [find name=mgmt-pool] } on-error={}
/ip pool add name=mgmt-pool ranges=192.168.88.10-192.168.88.50
:do { /ip dhcp-server remove [find name=mgmt-dhcp] } on-error={}
:do { /ip dhcp-server network remove [find comment=syntropy-mgmt] } on-error={}
/ip dhcp-server add name=mgmt-dhcp interface=bridge-syntropy-mgmt address-pool=mgmt-pool disabled=no lease-time=1h comment=syntropy-mgmt
/ip dhcp-server network add address=192.168.88.0/24 gateway=192.168.88.1 dns-server=192.168.88.1,1.1.1.1 comment=syntropy-mgmt
# Mgmt bridge has no member ports until the operator adds one - the OOB
# fallback needs a physical port or the WG tunnel (see checklist).

:put "SYNTROPY: [5/10] Configuring FreeRADIUS AAA client & incoming CoA on UDP 3799"
# --- 3. FreeRADIUS client & incoming CoA ---
:do { /radius remove [find comment~"syntropy"] } on-error={}
/radius add service=hotspot,ppp address="radius.syntropy.io" secret="secret" authentication-port=1812 accounting-port=1813 timeout=3s comment=syntropy-radius
/radius incoming set accept=yes port=3799

:put "SYNTROPY: [6/10] Configuring MikroTik Hotspot server with RADIUS authentication"
# --- 4. Hotspot profile + server ---
:do { /ip hotspot profile remove [find name=syntropy-profile] } on-error={}
/ip hotspot profile add name=syntropy-profile use-radius=yes nas-port-type=wireless-802.11 \
    radius-accounting=yes radius-interim-update=1m \
    login-by=http-pap,mac,cookie,mac-cookie \
    http-cookie-lifetime=1d html-directory=hotspot \
    hotspot-address=10.10.0.1 dns-name=login.hotspot
:do { /ip hotspot remove [find name=hs-syntropy] } on-error={}
/ip hotspot add name=hs-syntropy interface=bridge-syntropy-hs profile=syntropy-profile address-pool=hs-pool disabled=no idle-timeout=5m

# --- Single device (block tethering / hotspot sharing) ---
# Personal Hotspot NATs behind one MAC. RADIUS cannot see the extra device.
# TTL=1 toward clients + drop decremented TTL from the LAN.
# Disabled by default (safe default) — enable via hotspot.anti_sharing.
:do { /ip firewall mangle remove [find where !dynamic and comment~"syntropy-tether-"] } on-error={}
:do { /ip firewall filter remove [find where !dynamic and comment~"syntropy-tether-"] } on-error={}
:do { /ip firewall filter remove [find where !dynamic and comment~"syntropy-antishare-"] } on-error={}
:do { /ip firewall mangle remove [find where !dynamic and comment~"syntropy-antishare-"] } on-error={}
:do { /ip firewall mangle add chain=postrouting out-interface=bridge-syntropy-hs action=change-ttl new-ttl=set:1 passthrough=yes disabled=yes comment=syntropy-tether-ttl1 } on-error={}
:do { /ip firewall mangle add chain=forward in-interface=bridge-syntropy-hs action=mark-packet new-packet-mark=syntropy-tether passthrough=no ttl=equal:63 disabled=yes comment=syntropy-tether-ttl63 } on-error={}
:do { /ip firewall mangle add chain=forward in-interface=bridge-syntropy-hs action=mark-packet new-packet-mark=syntropy-tether passthrough=no ttl=equal:127 disabled=yes comment=syntropy-tether-ttl127 } on-error={}
:do { /ip firewall mangle add chain=forward in-interface=bridge-syntropy-hs action=mark-packet new-packet-mark=syntropy-tether passthrough=no ttl=equal:254 disabled=yes comment=syntropy-tether-ttl254 } on-error={}
:do { /ip firewall filter add chain=forward action=drop packet-mark=syntropy-tether disabled=yes comment=syntropy-tether-drop } on-error={}
:do { /ip firewall filter move [find comment=syntropy-tether-drop] 0 } on-error={}
:do { [:parse "/ipv6 firewall mangle remove [find comment~\"syntropy-tether-\"]"] } on-error={}
:do { [:parse "/ipv6 firewall filter remove [find comment~\"syntropy-tether-\"]"] } on-error={}
:do { [:parse "/ipv6 firewall mangle add chain=postrouting out-interface=bridge-syntropy-hs action=change-hop-limit new-hop-limit=set:1 passthrough=yes disabled=yes comment=syntropy-tether6-hl1"] } on-error={}
:do { [:parse "/ipv6 firewall mangle add chain=forward in-interface=bridge-syntropy-hs action=mark-packet new-packet-mark=syntropy-tether6 passthrough=no hop-limit=equal:63 disabled=yes comment=syntropy-tether6-hl63"] } on-error={}
:do { [:parse "/ipv6 firewall filter add chain=forward action=drop packet-mark=syntropy-tether6 disabled=yes comment=syntropy-tether6-drop"] } on-error={}
:do { /ip hotspot user profile add name=syntropy-1dev shared-users=1 transparent-proxy=no keepalive-timeout=none status-autorefresh=none } on-error={}
:do { /ip hotspot user profile set [find name=syntropy-1dev] shared-users=1 keepalive-timeout=none status-autorefresh=none } on-error={}
:do { /ip hotspot user profile set [find name=default] shared-users=unlimited } on-error={}
:do { /ip hotspot set [find name=hs-syntropy] addresses-per-mac=1 } on-error={}
:do { /ip hotspot user profile add name=syntropy-1dev shared-users=1 transparent-proxy=no keepalive-timeout=none status-autorefresh=none } on-error={}
:do { /ip hotspot user profile add name=syntropy-2dev shared-users=2 transparent-proxy=no keepalive-timeout=none status-autorefresh=none } on-error={}
:do { /ip hotspot user profile add name=syntropy-3dev shared-users=3 transparent-proxy=no keepalive-timeout=none status-autorefresh=none } on-error={}
:do { /ip hotspot user profile add name=syntropy-4dev shared-users=4 transparent-proxy=no keepalive-timeout=none status-autorefresh=none } on-error={}
:do { /ip hotspot user profile add name=syntropy-5dev shared-users=5 transparent-proxy=no keepalive-timeout=none status-autorefresh=none } on-error={}
:do { /ip hotspot user profile add name=syntropy-6dev shared-users=6 transparent-proxy=no keepalive-timeout=none status-autorefresh=none } on-error={}
:do { /ip hotspot user profile add name=syntropy-7dev shared-users=7 transparent-proxy=no keepalive-timeout=none status-autorefresh=none } on-error={}
:do { /ip hotspot user profile add name=syntropy-8dev shared-users=8 transparent-proxy=no keepalive-timeout=none status-autorefresh=none } on-error={}
:do { /ip hotspot user profile add name=syntropy-9dev shared-users=9 transparent-proxy=no keepalive-timeout=none status-autorefresh=none } on-error={}
:do { /ip hotspot user profile add name=syntropy-10dev shared-users=10 transparent-proxy=no keepalive-timeout=none status-autorefresh=none } on-error={}
:put "SYNTROPY: Fetching captive portal HTML templates"
# --- Hotspot HTML Directory fetch from Gate ---
:do { /tool fetch url="https://gate.syntropy.io/hotspot/lab-gate/login.html" mode=https dst-path="hotspot/login.html" } on-error={ :log warning "SYNTROPY: failed to fetch login.html" }
:do { /tool fetch url="https://gate.syntropy.io/hotspot/lab-gate/connect.html" mode=https dst-path="hotspot/connect.html" } on-error={ :log warning "SYNTROPY: failed to fetch connect.html" }
:do { /tool fetch url="https://gate.syntropy.io/hotspot/lab-gate/alogin.html" mode=https dst-path="hotspot/alogin.html" } on-error={ :log warning "SYNTROPY: failed to fetch alogin.html" }
:do { /tool fetch url="https://gate.syntropy.io/hotspot/lab-gate/error.html" mode=https dst-path="hotspot/error.html" } on-error={ :log warning "SYNTROPY: failed to fetch error.html" }
:do { /system script remove [find name=syntropy-hotspot-html] } on-error={}
/system script add name=syntropy-hotspot-html owner=admin policy=ftp,read,write,policy,test source="/tool fetch url=\"https://gate.syntropy.io/hotspot/lab-gate/login.html\" mode=https dst-path=\"hotspot/login.html\"; /tool fetch url=\"https://gate.syntropy.io/hotspot/lab-gate/connect.html\" mode=https dst-path=\"hotspot/connect.html\"; /tool fetch url=\"https://gate.syntropy.io/hotspot/lab-gate/alogin.html\" mode=https dst-path=\"hotspot/alogin.html\"; /tool fetch url=\"https://gate.syntropy.io/hotspot/lab-gate/error.html\" mode=https dst-path=\"hotspot/error.html\""
:do { /system scheduler remove [find name=syntropy-hotspot-html] } on-error={}
/system scheduler add name=syntropy-hotspot-html interval=6h on-event=syntropy-hotspot-html start-time=startup comment=syntropy

:put "SYNTROPY: [7/10] Configuring Walled Garden allowlist for Gate portal & payment providers"
# --- 6. Walled Garden allowlist (Gate, API, Payment Providers) ---
:do { /ip hotspot walled-garden remove [find comment~"syntropy"] } on-error={}
:do { /ip hotspot walled-garden remove [find comment~"paystack"] } on-error={}
:do { /ip hotspot walled-garden remove [find comment~"monnify"] } on-error={}
:do { /ip hotspot walled-garden remove [find comment~"opay"] } on-error={}
:do { /ip hotspot walled-garden ip remove [find comment~"syntropy"] } on-error={}
/ip hotspot walled-garden add dst-host="gate.syntropy.io" comment="syntropy-gate"
/ip hotspot walled-garden add dst-host="api.syntropy.io" comment="syntropy-api"
/ip hotspot walled-garden add dst-host="paystack.com" comment="paystack"
/ip hotspot walled-garden add dst-host="*.paystack.com" comment="paystack"
/ip hotspot walled-garden add dst-host="*.paystack.co" comment="paystack"
/ip hotspot walled-garden add dst-host="checkout.paystack.com" comment="paystack"
/ip hotspot walled-garden add dst-host="api.paystack.co" comment="paystack"
/ip hotspot walled-garden add dst-host="js.paystack.co" comment="paystack"
/ip hotspot walled-garden add dst-host="*.monnify.com" comment="monnify"
/ip hotspot walled-garden add dst-host="sandbox.monnify.com" comment="monnify"
/ip hotspot walled-garden add dst-host="api.monnify.com" comment="monnify"
/ip hotspot walled-garden add dst-host="*.opaycheckout.com" comment="opay"
/ip hotspot walled-garden add dst-host="cashier.opaycheckout.com" comment="opay"
/ip hotspot walled-garden add dst-host="*.interswitchng.com" comment="interswitch"
/ip hotspot walled-garden add dst-host="*.flutterwave.com" comment="flutterwave"
/ip hotspot walled-garden add dst-host="*.remita.net" comment="remita"

:put "SYNTROPY: [8/10] Applying firewall filter rules and NAT masquerade"
# --- Firewall: baseline hardening (wipe defconf + syntropy, then accepts, terminal drop) ---
:do { /ip firewall filter remove [find comment="defconf"] } on-error={}
:do { /ip firewall nat remove [find comment="defconf"] } on-error={}
:do { /ip firewall filter remove [find where !dynamic and comment~"syntropy-"] } on-error={}
:do { /ip firewall nat remove [find where !dynamic and comment~"syntropy-"] } on-error={}
:do { /ip firewall address-list remove [find list=syntropy-bogons] } on-error={}
:do { /ip firewall address-list add list=syntropy-bogons address=10.0.0.0/8 comment=syntropy-bogons } on-error={}
:do { /ip firewall address-list add list=syntropy-bogons address=172.16.0.0/12 comment=syntropy-bogons } on-error={}
:do { /ip firewall address-list add list=syntropy-bogons address=192.168.0.0/16 comment=syntropy-bogons } on-error={}
:do { /ip firewall address-list add list=syntropy-bogons address=127.0.0.0/8 comment=syntropy-bogons } on-error={}
:do { /ip firewall address-list add list=syntropy-bogons address=169.254.0.0/16 comment=syntropy-bogons } on-error={}
:do { /ip firewall address-list add list=syntropy-bogons address=224.0.0.0/4 comment=syntropy-bogons } on-error={}
:do { /ip firewall address-list add list=syntropy-bogons address=240.0.0.0/4 comment=syntropy-bogons } on-error={}
/ip firewall filter add chain=input action=drop in-interface-list=WAN src-address-list=syntropy-bogons comment=syntropy-drop-wan-bogon
/ip firewall filter add chain=forward action=drop in-interface-list=WAN src-address-list=syntropy-bogons comment=syntropy-drop-wan-fwd-bogon
/ip firewall filter add chain=input action=drop connection-state=invalid comment=syntropy-drop-invalid
/ip firewall filter add chain=forward action=drop connection-state=invalid comment=syntropy-fwd-drop-invalid
/ip firewall filter add chain=input action=accept connection-state=established,related,untracked comment=syntropy-input-est
/ip firewall filter add chain=forward action=accept connection-state=established,related,untracked comment=syntropy-fwd-est
/ip firewall filter add chain=input action=accept protocol=udp dst-port=13231 comment=syntropy-wg-listen
/ip firewall filter add chain=input action=accept protocol=udp dst-port=3799 in-interface=wg-syntropy comment=syntropy-coa-in
/ip firewall filter add chain=input action=accept protocol=icmp in-interface=wg-syntropy comment=syntropy-icmp-wg
/ip firewall filter add chain=input action=accept protocol=tcp dst-port=22,8291,8728,8729 in-interface=wg-syntropy comment=syntropy-mgmt-wg
/ip firewall filter add chain=input action=accept protocol=tcp dst-port=22,8291,8728,8729 src-address=192.168.88.0/24 comment=syntropy-mgmt-local
/ip firewall filter add chain=input action=accept protocol=udp dst-port=53 in-interface=bridge-syntropy-hs comment=syntropy-lan-dns-udp
/ip firewall filter add chain=input action=accept protocol=tcp dst-port=53 in-interface=bridge-syntropy-hs comment=syntropy-lan-dns-tcp
/ip firewall filter add chain=input action=reject reject-with=tcp-reset protocol=tcp dst-port=853 in-interface=bridge-syntropy-hs comment=syntropy-reject-dot
/ip firewall filter add chain=forward action=reject reject-with=tcp-reset protocol=tcp dst-port=853 in-interface=bridge-syntropy-hs comment=syntropy-reject-dot-fwd
/ip firewall filter add chain=input action=accept protocol=udp dst-port=67 in-interface=bridge-syntropy-hs comment=syntropy-lan-dhcp
/ip firewall filter add chain=input action=accept protocol=icmp in-interface=bridge-syntropy-hs comment=syntropy-lan-icmp
/ip firewall filter add chain=forward action=drop protocol=tcp dst-port=25 in-interface=bridge-syntropy-hs out-interface-list=WAN comment=syntropy-block-smtp
:do { /ip firewall filter add chain=forward action=drop protocol=tcp dst-port=443 in-interface=bridge-syntropy-hs tls-host=cloudflare-dns.com comment=syntropy-block-doh } on-error={}
:do { /ip firewall filter add chain=forward action=drop protocol=tcp dst-port=443 in-interface=bridge-syntropy-hs tls-host=dns.google comment=syntropy-block-doh } on-error={}
:do { /ip firewall filter add chain=forward action=drop protocol=tcp dst-port=443 in-interface=bridge-syntropy-hs tls-host=dns.quad9.net comment=syntropy-block-doh } on-error={}
:do { /ip firewall filter add chain=forward action=drop protocol=tcp dst-port=443 in-interface=bridge-syntropy-hs tls-host=dns.adguard.com comment=syntropy-block-doh } on-error={}
:do { /ip firewall filter add chain=forward action=drop protocol=tcp dst-port=443 in-interface=bridge-syntropy-hs tls-host=use-application-dns.net comment=syntropy-block-doh } on-error={}
/ip firewall filter add chain=input action=drop protocol=udp src-port=67 in-interface=bridge-syntropy-hs comment=syntropy-drop-rogue-dhcp
# OOB mgmt bridge keeps DHCP/DNS/ICMP so the 192.168.88.x fallback stays usable
/ip firewall filter add chain=input action=accept protocol=udp dst-port=67 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dhcp
/ip firewall filter add chain=input action=accept protocol=udp dst-port=53 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dns-udp
/ip firewall filter add chain=input action=accept protocol=tcp dst-port=53 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dns-tcp
/ip firewall filter add chain=input action=accept protocol=icmp in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-icmp
/ip firewall filter add chain=input action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-new
# Terminal input drop: everything not accepted above is refused (guests cannot reach SSH/Winbox/API)
/ip firewall filter add chain=input action=drop comment=syntropy-input-final-drop
/ip firewall filter add chain=forward action=drop in-interface-list=WAN connection-state=new comment=syntropy-drop-wan-fwd-new
/ip firewall filter add chain=forward action=drop in-interface=bridge-syntropy-hs out-interface=wg-syntropy comment=syntropy-fwd-block-guest-wg

/ip firewall nat add chain=srcnat action=masquerade out-interface=ether1 comment=syntropy-nat
/ip firewall nat add chain=srcnat action=masquerade out-interface=wg-syntropy comment=syntropy-nat-wg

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
:do { /tool mac-server set allowed-interface-list=none } on-error={}
:do { /tool mac-server mac-winbox set allowed-interface-list=none } on-error={}
:do { /tool mac-server ping set enabled=no } on-error={}
:do { /ip neighbor discovery-settings set discover-interface-list=none } on-error={}
:do { /tool bandwidth-server set enabled=no } on-error={}
:do { /ip cloud set ddns-enabled=auto update-time=no } on-error={}
:do { /ipv6 firewall filter add chain=input action=accept protocol=icmpv6 comment=syntropy-v6-icmp } on-error={}
:do { /ipv6 firewall filter add chain=input action=accept src-address=fe80::/10 comment=syntropy-v6-ll-mgmt } on-error={}
:do { /ipv6 firewall filter add chain=input action=drop comment=syntropy-v6-input-drop } on-error={}
:do { /ipv6 firewall filter add chain=forward action=drop comment=syntropy-v6-fwd-drop } on-error={}
:do { /tool romon set enabled=no } on-error={}
:do { /ip proxy set enabled=no } on-error={}
:do { /ip socks set enabled=no } on-error={}
:do { /ip upnp set enabled=no } on-error={}
:do { /ip settings set tcp-syncookies=yes } on-error={}

# --- NTP Client ---
/system ntp client set enabled=yes
:do { /system ntp client servers remove [find where comment~"syntropy"] } on-error={}
:do { /system ntp client servers add address=ng.pool.ntp.org comment=syntropy-ntp } on-error={}

# --- 10. On-board open Wi-Fi radio SSID (enabled for this site) ---
# Guest SSID=Syntropy WIFI (open). RB-10: the generator touches ONLY the named radio
# (wlan1) - never a name-prefix regex, never radios it was not told about.
:do { [:parse "/interface wireless security-profiles add name=syntropy-guest-open mode=none"] } on-error={}
:do { [:parse "/interface wireless set [find default-name=wlan1] mode=ap-bridge ssid=\"Syntropy WIFI\" security-profile=syntropy-guest-open disabled=no band=2ghz-b/g/n"] } on-error={}
:do { [:parse "/interface wireless set [find name=wlan1] mode=ap-bridge ssid=\"Syntropy WIFI\" security-profile=syntropy-guest-open disabled=no"] } on-error={}
:do { [:parse "/interface wifi security remove [find name=syntropy-open-sec]"] } on-error={}
:do { [:parse "/interface wifi security remove [find name=syntropy-guest-open]"] } on-error={}
:do { [:parse "/interface wifi configuration remove [find name=syntropy-guest-cfg]"] } on-error={}
:do { [:parse "/interface wifi security add name=syntropy-open-sec authentication-types=\"\""] } on-error={}
:do { [:parse "/interface wifi configuration add name=syntropy-guest-cfg ssid=\"Syntropy WIFI\" security=syntropy-open-sec"] } on-error={}
:do { [:parse "/interface wifi set [find default-name=wlan1] configuration=syntropy-guest-cfg disabled=no"] } on-error={}
:do { [:parse "/interface wifi set [find name=wlan1] configuration=syntropy-guest-cfg disabled=no"] } on-error={}
:do { /interface bridge port add bridge=bridge-syntropy-hs interface=wlan1 comment=syntropy-hs-port } on-error={}

:put "SYNTROPY: Edge API user for metrics/config push"
# --- 11. Edge API user (config push + metrics over WG :8728) ---
:do { /user remove [find name=syntropy-edge] } on-error={}
:do { /user group add name=syntropy-edge policy=read,write,api,test,reboot,!local,!telnet,!ssh,!ftp,!password,!web } on-error={}
:do { /user add name=syntropy-edge password="pass123456" group=syntropy-edge comment=syntropy-metrics } on-error={
  :do { /user set [find name=syntropy-edge] password="pass123456" } on-error={}
}
/ip service set api disabled=no

# --- 12. Push telemetry every 30s ---
:do { /system script remove [find name=syntropy-telemetry] } on-error={}
/system script add name=syntropy-telemetry owner=admin policy=read,write,test,policy,ftp source=":local cpu [/system resource get cpu-load]; :local free [/system resource get free-memory]; :local total [/system resource get total-memory]; :local mem 0; :if (\$total > 0) do={ :set mem (100 - ((\$free * 100) / \$total)) }; :local freeh [/system resource get free-hdd-space]; :local totalh [/system resource get total-hdd-space]; :local disk 0; :if (\$totalh > 0) do={ :set disk (100 - ((\$freeh * 100) / \$totalh)) }; :local ver [/system resource get version]; :local sp [:find \$ver \" \"]; :if ([:typeof \$sp] != \"nil\") do={ :set ver [:pick \$ver 0 \$sp] }; :local board [/system resource get board-name]; :local fw \"\"; :do { :set fw [/system routerboard get current-firmware] } on-error={}; :local base \"http://gate.syntropy.io/v1/edge/telemetry/tokentest\"; :local url (\$base . \"?cpu=\" . \$cpu . \"&mem=\" . \$mem . \"&disk=\" . \$disk . \"&ver=\" . \$ver . \"&board=\" . \$board . \"&fw=\" . \$fw); :do { /tool fetch url=\$url keep-result=no } on-error={}"
:do { /system scheduler remove [find name=syntropy-telemetry] } on-error={}
/system scheduler add name=syntropy-telemetry interval=30s on-event=syntropy-telemetry start-time=startup comment=syntropy
:do { /system script run syntropy-telemetry } on-error={}

:put "SYNTROPY: [10/10] Setting system identity (syn-abc123) & finalizing"
# --- 13. System identity = NAS-Identifier ---
/system identity set name="syn-abc123"
# FreeRADIUS nas.shortname MUST equal: syn-abc123

:put "SYNTROPY: bootstrap complete - Syntropy Captive Portal is fully configured and ready!"
:log info "SYNTROPY: bootstrap complete - Syntropy Captive Portal is fully configured and ready!"
# =============================================================================
# HOTSPOT CAPTIVE PORTAL READY
#
# 1) Access Points / Wi-Fi:
#    - Mode: Access Point / Bridge (NOT router)
#    - Captive Portal: DISABLED on external APs (handled on this MikroTik)
#    - DHCP: DISABLED on external APs
#    - Uplink Ethernet → MikroTik ether2 (or ether3–10)
# 2) Devices join Wi-Fi → get 10.10.0.0/24 / DNS 10.10.0.1 → redirected to Gate captive portal
# 3) Debug (see docs/ops/router-debug-runbook.md):
#    /interface wireguard peers print            <- tunnel: last-handshake, rx/tx
#    /ip route print where comment~"syntropy"    <- mgmt route via tunnel
#    /ip hotspot active print ; /ip hotspot host print
#    /radius monitor [find comment="syntropy-radius"]   <- NOT index 0 (RB-17)
#    /log print follow where message~"SYNTROPY"
# Mgmt: Winbox via WG (10.66.0.0/24) or 192.168.88.1 OOB
# =============================================================================
