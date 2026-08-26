# Robust captive portal: MikroTik NAS + Grandstream GWN7663ELR

**Date:** 2026-08-09  
**Bootstrap:** v8  
**Status:** Implemented

---

## 1. Architecture (best practice)

```text
                    ┌─────────────────────────────────────┐
                    │  Syntropy Cloud (VPS)                 │
                    │  Gate /p/{slug} · RADIUS · API        │
                    └──────────────▲──────────────────────┘
                                   │ public HTTP / UDP 1812
                                   │ WireGuard mgmt only
┌──────────────────────────────────┴──────────────────────┐
│  MikroTik (NAS / Hotspot Gateway)                         │
│  · WAN ether1                                             │
│  · bridge-syntropy-hs + Hotspot + DHCP + DNS              │
│  · login.html → Gate                                      │
│  · RADIUS client                                          │
└──────────┬───────────────┬───────────────┬────────────────┘
           │ ether2        │ ether3        │ ether4
           ▼               ▼               ▼
    ┌────────────┐  ┌────────────┐  ┌────────────┐
    │ GWN7663ELR │  │ GWN7663ELR │  │ GWN7663ELR │
    │ AP/bridge  │  │ AP/bridge  │  │ AP/bridge  │
    │ portal OFF │  │ portal OFF │  │ portal OFF │
    │ DHCP OFF   │  │ DHCP OFF   │  │ DHCP OFF   │
    └────────────┘  └────────────┘  └────────────┘
           ▲
           │ Wi‑Fi SSID (guest)
        Phone
```

**Rules:**

| Device | Role | Captive portal | DHCP |
| :--- | :--- | :--- | :--- |
| MikroTik | Gateway / NAS | **ON** (Hotspot) | **ON** (customer LAN) |
| Grandstream GWN7663ELR | L2 access point only | **OFF** | **OFF** |

If the AP runs its own captive portal or DHCP, clients never hit MikroTik Hotspot → **no Gate**.

---

## 2. Captive flow (phone OS)

1. Associate to guest SSID on GWN (or router fallback SSID).  
2. DHCP from MikroTik: `IP 10.10.0.x`, `GW 10.10.0.1`, `DNS 10.10.0.1`.  
3. OS probes (`captive.apple.com`, `connectivitycheck.gstatic.com`, …).  
4. Hotspot intercepts HTTP → `http://login.hotspot/login` (dns-name).  
5. `login.html` redirects to `http://{VPS}/p/{slug}?mac=…&link-login=…`.  
6. User pays or redeems voucher on Gate.  
7. Gate shows credentials + **Connect** → posts to MikroTik `/login?username=&password=` (http-pap).  
8. RADIUS accepts → internet.

---

## 3. What bootstrap v8 configures (verified in RSC)

| Item | Setting |
| :--- | :--- |
| Bridge | `bridge-syntropy-hs` |
| Ports | ether2–5 (AP uplinks); never WAN |
| Gateway | `10.10.0.1/24` (or custom) |
| DHCP | authoritative, pool, **dns-server=gateway**, domain=dns-name |
| Hotspot DNS | `/ip dns static` **dns-name → 10.10.0.1** |
| Profile | `login-by=http-pap,cookie,mac-cookie` |
| Server | `hs-syntropy` on bridge, idle-timeout 5m |
| login.html | HTTP splash → Gate (fetch + no-JS fallback) |
| connect.html | Same-origin PAP POST after pay/voucher |
| Walled garden | Gate IP/host, API, PSPs, HS self — not OS probes |
| RADIUS | public Auth/Acct; CoA on WG |
| Guest SSID | optional on-board open radio (fallback) |

---

## 4. Grandstream GWN7663ELR checklist

From GWN master / AP UI (or GDMS):

1. **Device mode:** Access Point (not router/gateway).  
2. **SSID:** e.g. `Syntropy-Guest` (open or WPA2-PSK — Hotspot still intercepts).  
3. **Captive Portal:** **Disabled** for that SSID.  
4. **VLAN:** untagged to MikroTik LAN (or tagged only if MikroTik bridge is VLAN-aware).  
5. **Uplink:** Ethernet to MikroTik **ether2** (or 3–5).  
6. **DHCP on AP:** Off.  
7. **Client isolation:** optional (anti-sharing still enforced via RADIUS shared-users).  

---

## 5. Operator verification (MikroTik)

```text
/ip address print where comment~"syntropy-hs"
/ip dhcp-server print
/ip dhcp-server network print
/ip dns static print where comment~"syntropy"
/ip hotspot print
/ip hotspot profile print
/ip hotspot walled-garden print
/interface bridge port print where comment~"syntropy-hs"
/ip hotspot host print
```

Expect:

- DHCP network `dns-server=10.10.0.1`  
- Static DNS `login.hotspot` → `10.10.0.1`  
- Hotspot interface = `bridge-syntropy-hs`  
- At least ether2 (AP) on that bridge  

Phone test: join GWN SSID → captive sheet → Gate.

---

## 6. Common mistakes

| Mistake | Result |
| :--- | :--- |
| GWN captive portal ON | Double portal / black hole |
| GWN DHCP ON | Wrong gateway / no HS |
| AP on WAN port | No path to bridge |
| Portal only HTTPS self-signed | CNA fails |
| Missing dns-name static | Login never resolves |
| login-by without http-pap | Gate “Connect” cannot auto-auth |

---

## 7. Re-apply

Re-generate **full bootstrap (rotate)** or Phase B network apply after deploying v8, then re-check the verification commands above.
