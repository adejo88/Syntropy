# Captive portal end-to-end — how it must work (MikroTik + Syntropy)

**Date:** 2026-08-09  
**Status:** Operational research + implemented RSC fixes

---

## 1. What “captive portal” means for phones

When a phone joins Wi‑Fi, the OS probes the network for open internet:

| OS | Probe examples |
| :--- | :--- |
| Android | `connectivitycheck.gstatic.com`, `clients3.google.com` |
| iOS | `captive.apple.com` |
| Windows | `www.msftconnecttest.com` |
| Firefox | `detectportal.firefox.com` |

If the probe **does not** get the expected “success” body (because the router intercepts HTTP), the OS opens a **mini-browser** (Captive Network Assistant) to the login page.

**That mini-browser must load our Gate** (`http://HOST/p/{slug}`), not a blank page or a TLS error.

---

## 2. Correct packet / control path

```text
Phone associates Wi‑Fi (OPEN guest SSID on HOTSPOT bridge)
        │
        ▼
DHCP from hotspot bridge  →  IP 10.10.0.x , gateway 10.10.0.1 , DNS 10.10.0.1
        │
        ▼
DNS for probe host → resolved (or forced) via router
        │
        ▼
HTTP GET to probe host → MikroTik Hotspot intercepts (unauthenticated)
        │
        ▼
Router serves  hotspot/login.html  (our file)
        │
        ▼
login.html meta-refresh + JS → http://{portal}/p/{slug}?mac=…&ip=…&link-login=…
        │
        ▼
Phone shows Syntropy Gate (buy plan / voucher)
        │
        ▼
Payment or voucher → RADIUS credentials → login to Hotspot → internet
```

Every box must be true. If any is false, “nothing happens” when the user connects.

---

## 3. Failure modes we hit in production

| # | Failure | Symptom | Fix |
| :--- | :--- | :--- | :--- |
| 1 | Client on **management** SSID / LAN | No hotspot intercept | Join **open guest SSID** on hotspot bridge only |
| 2 | Hotspot bridge **has no ports** | No clients on HS | Attach ether2–5 + guest wifi to `bridge-syntropy-hs` |
| 3 | Hotspot server missing / disabled | **Free internet** (DHCP+NAT only) | `/ip hotspot` `hs-syntropy` on bridge; v8.3+ no `comment=` on add |
| 4 | Firewall `accept all forward` from HS bridge | **Free internet even with HS** | v8.3: `hotspot=auth` accept + default deny |
| 5 | FreeRADIUS `nas.nasname` = NAS-Identifier | Shared secret incorrect / AAA drop | `nasname=0.0.0.0/0`, secret=org secret |
| 6 | Lab `clients.conf` `0.0.0.0/0` secret `testing123` | Steals all NAS packets | Remove; SQL clients only |
| 7 | `login.html` missing / stock MikroTik | Wrong page | Fetch Gate redirect HTML in bootstrap |
| 8 | Portal only **HTTPS self-signed** | CNA aborts | Use **HTTP** for Gate on bare IP |
| 9 | Walled garden missing Gate/PSP hosts | Pay page can’t load | Canonical walled garden in RSC |
| 10 | DNS not router | Probes bypass HS | DHCP `dns-server=10.10.0.1` |
| 11 | WAN interface wrong | No uplink / broken NAT | Set WAN in Details before bootstrap |

---

## 4. Syntropy implementation (current)

### Bootstrap (Phase A)

1. Hotspot profile `syntropy-profile` with `dns-name`, `html-directory=hotspot`, RADIUS  
2. Bridge `bridge-syntropy-hs` + DHCP + pool  
3. Customer ports ether2–5 + **open guest WiFi** on that bridge  
4. `login.html` redirect to Gate with MikroTik `$(mac)` / `$(ip)` vars  
5. Walled garden: Gate host, API, PSPs, CNA hosts  
6. Firewall: accept DNS 53 + TCP 80/443 on hotspot bridge for unauthenticated CNA  

### Gate (web)

- Public path: `/p/{slug}`  
- Real packages + voucher redeem  
- Payment plugins: any enabled gateway (not Paystack-only)  

### RADIUS after pay

- Intent fulfilled → provision → `radcheck` user/pass  
- Client authenticates via Hotspot login (http-chap)  

---

## 5. Operator checklist (field)

1. Re-import **latest** bootstrap (or Phase B network apply) so guest SSID + HS ports exist.  
2. On phone: join SSID **`Syntropy-Guest`** (open), **not** management.  
3. Wait for captive sheet, or open `http://10.10.0.1` / `http://login.hotspot`.  
4. Confirm Gate loads over **HTTP** (no browser TLS warning for the CNA).  
5. Buy plan or redeem voucher → use credentials if still on MikroTik login.  
6. Verify `/ip hotspot active print` shows the session after auth.  

---

## 6. Debug commands on MikroTik

```text
/ip hotspot print
/ip hotspot host print
/interface bridge port print where bridge=bridge-syntropy-hs
/ip dhcp-server network print
/ip hotspot walled-garden print
/file print where name~"login"
/ping 1.1.1.1
```

If `host print` shows clients but no redirect: check `login.html` and walled garden.  
If no hosts: wrong SSID / bridge ports.

---

## 7. Why “research” points to this design

- **CGNAT / no public IP on edge** is fine — captive is local HTTP intercept, Gate is cloud HTTP.  
- **External portal** (Syntropy Gate) is industry standard for payment hotspots; MikroTik only needs solid login.html + walled garden.  
- **Open guest SSID** is required for zero-friction CNA; management WPA2 must stay separate.  
- **HTTP not HTTPS** for the first CNA hit on bare-IP deployments (phones reject self-signed).  
