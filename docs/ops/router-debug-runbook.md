# Router CLI debug runbook — Syntropy hotspot (RouterOS 7)

**Status:** Verified against RouterOS 7 syntax (RB-17, 2026-10-04). This is the
single source for the CLI commands the bootstrap footer references — the footer
(`rsc.go`, bootstrap v10.1) links here. Every command below is safe to paste into
New Terminal; none changes state.

**Connecting:** Winbox/SSH/API are allowed from the WireGuard mgmt subnet and the
local OOB `192.168.88.0/24` only. Over the tunnel, the router's address is its
`wg_allowed_ip` (visible in Admin → Sites).

---

## 1. Tunnel (the first thing to check on a "site is down" report)

```
/interface wireguard peers print
```

`last-handshake` under 3 minutes = the router is Online. `rx`/`tx` growing = traffic
flowing. A stale handshake means the router lost WAN or the hub is unreachable:

```
/ip address print where interface=ether1        # WAN got a lease?
/ip dhcp-client print                           # status=bound?
/ip route print where comment~"syntropy"        # mgmt route via wg-syntropy
/ping <hub-tunnel-ip>                           # e.g. 10.66.0.1 (subnet base + .1)
```

## 2. Hotspot sessions and hosts

```
/ip hotspot active print                        # authenticated sessions (user, MAC, IP, uptime)
/ip hotspot active print detail                 # + rate limits, session timeout
/ip hotspot host print                          # every learned device, incl. unauthenticated
/ip hotspot user print                          # local users (should be none — AAA is RADIUS)
```

A device that "can't log in": find it in `host print` (no entry = L2 problem —
check the AP uplink is a bridge member, §5). In `active print` but no internet =
firewall/NAT — check §6.

## 3. AAA (RADIUS)

```
/radius print                                   # the syntropy-radius client (org secret, ports)
/radius monitor [find comment="syntropy-radius"]
```

**Never use `/radius monitor 0`** — index 0 is whichever client sorts first and
silently watches the wrong server on boards with more than one entry (RB-17).
`monitor` shows round-trip time and counters; a stuck `status` with zero replies
means the hub is not answering 1812/1813 (check hub firewall, org secret).

CoA/Disconnect listener (must show `accept=yes`, port 3799):

```
/radius incoming print
```

## 4. Logs

```
/log print where message~"SYNTROPY"             # bootstrap + push history
/log print follow where message~"SYNTROPY"      # live tail during an import
/log print follow topics~"radius"               # RADIUS timeouts/retries
```

Routers with `SYNTROPY_SYSLOG_ENABLE` ship info/warning/error to the hub over the
tunnel (`/system logging print` shows the `syntropy-syslog` action); local logs
remain even when the sink is down.

## 5. Bridge / AP wiring (the multi-AP roaming rule)

```
/interface bridge port print where bridge=bridge-syntropy-hs
```

Every AP uplink and the on-board radio must appear here, and every AP must be in
**pure bridge mode (no DHCP/NAT)** broadcasting **one identical SSID**. A device
whose MAC changes between two APs is a per-SSID private-address or a NATing AP —
both are deployment faults, not voucher faults (2026-09-26 audit §5.6).

Rogue-DHCP check (bootstrap installs the drop rule; verify it is not disabled):

```
/ip firewall filter print where comment~"syntropy-drop-rogue-dhcp"
```

## 6. Firewall, NAT, files

```
/ip firewall filter print where comment~"syntropy"   # rule set + order
/ip firewall filter print where disabled=yes          # anything we shipped disabled
/ip firewall nat print where comment~"syntropy"       # masquerade on WAN + wg
/ip firewall connection print where dst-address~"10.66.0"   # tunnel-bound flows
/file print where name~"hotspot"                      # captive portal templates
```

The input chain must end with `syntropy-input-final-drop`, and WAN bogon drops
(`syntropy-drop-wan-bogon`, `syntropy-drop-wan-fwd-bogon`) must sit **before** the
established/related accepts.

## 7. Telemetry and maintenance

```
/system script print where name~"syntropy"      # syntropy-telemetry, syntropy-hotspot-html
/system script run syntropy-telemetry           # force one beacon, then check the API
/system scheduler print where comment~"syntropy"
/system resource print                          # version, board, uptime
/system routerboard print                       # current-firmware (upgrade advisories)
```

A router whose version is behind the fleet is a lifecycle item (RB-13): backup
first (`/export compact file=pre-upgrade`), then upgrade in a maintenance window,
then confirm the WG handshake returns within 3 minutes.

## 8. Recovery

- **Tunnel down, local access works:** connect to the OOB mgmt bridge (a port on
  `bridge-syntropy-mgmt`, DHCP pool 192.168.88.10-50) — Winbox/SSH to 192.168.88.1.
- **Locked out entirely:** physical reset (5 s hold → default config), then
  re-run the zero-touch command from Admin → Sites. The router's WG key stays
  valid server-side; use Rotate if you suspect compromise.
- **Factory `admin` disabled by the hardening push:** log in as the named
  `synops-*` credential recorded at bootstrap (delivered once — this is why).
  If lost, use the reset path above.

## 9. Captive portal auto-close (template verification)

The auto-dismiss contract lives in the router-hosted `alogin.html`: after
Access-Accept it must navigate the captive window to `$(link-redirect)` — the
device's own probe URL (`captive.apple.com/hotspot-detect.html` on Apple,
`generate_204` on Android) — which is the only signal each OS uses to close the
window itself. If guests report "portal stays open after voucher", check the
served and on-router template first:

```
# From the ops side: the API must serve the unconditional redirect
curl -s https://api.syntropy.com.ng/hotspot/<slug>/alogin.html | grep -c "window.location.replace(target)"

# On the router: force a template refresh (normally every 6h via scheduler)
/system script run syntropy-hotspot-html
/file print where name~"hotspot"          # timestamps must be fresh
```

On-router sanity: `/file print detail where name="hotspot/alogin.html"` then
compare against the API URL above — a stale file (old `isApple` branch, a
`google.com` target) means the guest's phone parks on the "Tap Done" page
instead of the CNA closing itself. Acceptance on a bench phone: redeem a
voucher, and the captive window must close by itself within ~10 s, zero taps.
Rollback lever is the API deployment only — the NAS keeps no template history.
