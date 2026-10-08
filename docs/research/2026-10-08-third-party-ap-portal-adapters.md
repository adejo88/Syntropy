# Third-Party-Auth APs (Huawei et al.) — Reusing the Standards-Based Portal

- **Date:** 2026-10-08
- **Question:** The portal already implements the RFC client-side standards (8910 option 114, 8908 state API) and the de-facto redirect contract. Can the same Gate portal serve APs/ACs with **third-party (external) portal authentication** — Huawei first, then the wider enterprise-AP landscape — and what adapters does that require?
- **Companion docs:** `2026-10-08-captive-portal-standards-device-agnostic.md` (standards survey), `2026-08-09-captive-portal-end-to-end.md`, `2026-08-09-captive-portal-grandstream-ap.md` (prior AP art).

---

## 1. The Key Insight: the standards split in half

The IETF CAPPORT standards cover **only the client-facing half** of a captive portal:

- **RFC 8910** — how the *client* learns a portal exists (DHCP option 114 URI).
- **RFC 8908** — how the *client* queries portal state (`application/captive-portal+json`).

They deliberately say **nothing about the NAS-facing backhaul** — how the portal's "yes, let
this client in" reaches the enforcement device. That half is vendor-proprietary:

| NAS family | Auth backhaul from portal to NAS |
|---|---|
| MikroTik hotspot (current Syntropy NAS) | HTTP PAP POST to `/login` (router-hosted `connect.html`) |
| **Huawei AC / fit-AP** | **Huawei Portal protocol (CMCC v1/v2), UDP 2000, shared secret, CHAP/PAP** |
| Aruba Instant / Instant On | External captive portal: AP redirects; credentials POST to the AP's auth endpoint; **RADIUS** does the real check |
| Ruckus (Unleashed/Cloud/ZoneDirector) | **WISPr Hotspot**: splash carries WISPr XML `LoginURL`; smart-client or form POSTs to the controller; **RADIUS** authenticates |
| TP-Link Omada (controller) | External portal type; voucher/RADIUS; auth confirmed via **controller API** or External RADIUS Server mode |
| UniFi (UDM/UCK) | External portal requires **UniFi controller API calls** (`authorize-guest`) — no RADIUS path |
| FortiGate 8.0.1+ | Notably, ships native RFC 8908 API + option 114 support |

**RADIUS is the de-facto universal substrate of that NAS-facing half** — nearly every
enterprise third-party-portal mode ends with the AP/AC sending RADIUS PAP to a configured
server. Syntropy already runs that (FreeRADIUS + Postgres `radcheck`/`radreply`/`radacct`).

Consequence: the Gate portal, voucher flows, and the RFC 8908 endpoint are **already
NAS-agnostic by construction** (the state API resolves sessions from `radacct` — MAC/IP —
regardless of which device enforced the captive). What needs adapting per vendor is only the
**auth backhaul + redirect-param parsing + provisioning template**.

## 2. Huawei Third-Party Portal — how it actually works

### 2.1 The two integration flavors

1. **Portal-protocol server (native, CMCC v1/v2 lineage).** The AC listens on **UDP 2000**
   (default, configurable). On login, the portal server performs the challenge handshake:
   `REQ_CHALLENGE → ACK_CHALLENGE` (obtains CHAP challenge), then
   `REQ_AUTH → ACK_AUTH` with username/password — the password/Authenticator is computed with
   the **shared secret** configured on both sides (CHAP: MD5 over challenge+secret; PAP also
   supported). The AC then admits the user (and, in the common deployment, RADIUS-authenticates
   upstream). Third-party portals (IronWifi, Purple, Antamedia) implement exactly this
   handshake under Huawei's *AAA → External Portal Server* configuration.
2. **HTTP interoperation ("External Portal Interoperation Protocol: HTTP").** Newer
   CloudCampus releases allow the AC to call an HTTP(S) endpoint on the portal server to
   validate/notify — easier to integrate from a web backend, still Huawei-proprietary.

### 2.2 Redirect into the portal

The AC pushes unauthenticated clients to a configured URL with **configurable keyword
parameters** (Huawei config wizard exposes the mapping): user IP (`wlanuserip`), user MAC
(`umac`/`wlanusermac`), AC name (`wlanacname`), AC IP (`wlanacip`), SSID, and the original
`redirect-url`. This is the Huawei analogue of MikroTik's `?mac=&dst=$(link-orig-esc)` — the
identity + original-URL contract, different spelling.

### 2.3 The equivalents of Syntropy's MikroTik pieces

| MikroTik concept (current Syntropy) | Huawei AC equivalent |
|---|---|
| hotspot `walled-garden` (dst-host allowlist) | `portal free-rule` (pre-auth destination IP/host exemptions: portal, DNS, DHCP) |
| DHCP option 114 in generated `.rsc` | AC's DHCP server config (custom option 114 pointing at Syntropy's RFC 8908 endpoint) — per-deployment, not auto-generated |
| `connect.html` PAP POST → `/login` | Portal-v2 UDP handshake from the Syntropy API toward the AC (adapter to build) |
| `alogin.html` → `$(link-redirect)` probe pass-through | AC-side success redirect (configurable `redirect-ac-url`/success URL) — the AC owns the Layer-1 dismissal, not the portal |
| bootstrap `.rsc` via RouterOS API | AC config template / push (CLI or web) — needs its own provisioning artifact |
| CoA/Disconnect over WG to RouterOS | RFC 5176 CoA/DM to the AC via FreeRADIUS (AC is the RADIUS client) |

Note Huawei has **no published RFC 8908 client support** — but that doesn't matter: if the
AC's DHCP server injects option 114, capable clients (Windows) query Syntropy's
`/v1/captive/{slug}` directly, and it answers from `radacct` as today.

## 3. What Reuses As-Is vs. What Needs an Adapter

**Reusable unchanged (the Gate core):**
- Portal pages `/p/{slug}` (voucher redeem, buy, intent), branding, telemetry.
- Voucher/payment/redeem APIs and `session_bindings` / entitlements.
- FreeRADIUS + Postgres AAA (add each AP/AC as a `nas` row with its own `nasidentifier`).
- **RFC 8908 endpoint** — session resolution by MAC/IP works for any RADIUS-accounting NAS.
- WISPr XML block (served actively since 2026-10-08) — this is precisely the hook that
  Ruckus/Omada-class WISPr hotspots consume.

**Per-family adapter surface (new):**

1. **Redirect parsing** — normalize each vendor's identity params to the portal's existing
   `?mac=&ip=` contract: MikroTik `mac/ip/dst` (done), Huawei `wlanusermac/wlanuserip/
   wlanacname/redirect-url`, Aruba `mac/ip/apname/...`, Omada `clientMac/clientIp/apMac/ssidName`.
2. **Credential submit target** — MikroTik: router `connect.html` (current `ActivationCard`
   flow). RADIUS-fronted APs (Aruba/Omada/Ruckus): POST to the AP/controller's auth endpoint or
   let WISPr smart-client POST handle it. Huawei Portal-v2: no browser step at all — the API
   performs the UDP handshake server-side on redeem.
3. **Provisioning artifact** — MikroTik: generated `.rsc` (exists). Huawei/Aruba/Omada: a
   config template + checklist (equivalents are documented per vendor; generation is a
   later, smaller feature than the auth adapter).
4. **Post-login UX** — on third-party NASes the portal must NOT run the MikroTik
   `ActivationCard` connect step (it would `window.location` to a `10.10.0.1` that doesn't
   exist on that LAN). The page needs a NAS-mode switch: query-param sniff (`wlanacname`,
   `clientMac`, AP-style params) or an explicit slug→NAS-type registry, defaulting to
   "show success + let the NAS close the window".

## 4. Recommended Integration Order

| Priority | Family | Why | Work |
|---|---|---|---|
| 1 | **RADIUS-fronted APs: Aruba Instant/Instant On, TP-Link Omada, Ruckus WISPr** | FreeRADIUS already exists; portal stays browser-only; WISPr XML (pending P3) unlocks Ruckus/Omada smart clients; dismissals stay vendor-owned | Redirect-param parser + submit-target table + NAS-mode switch in Gate; `nas` rows; config checklists |
| 2 | **Huawei AC (Portal v2, UDP 2000)** | Large installed base (the explicit ask); well-documented protocol; single secret per AC | Go UDP service in the API (challenge/auth handshake, per-NAS shared secret in `routers`/`nas`), redeem → `REQ_AUTH`; CoA via FreeRADIUS; AC config template |
| 3 | **UniFi** | Popular but controller-API-based (cloud creds, no RADIUS) | `authorize-guest` API adapter; treat as separate project |
| — | **FortiGate** | Already natively RFC 8910/8908 — interops with the existing endpoint without adapter work | none beyond docs |

## 5. Gotchas Found in the Literature

- **Huawei Portal protocol versioning**: v1 (CMCC) vs v2 differ in attribute layout; the AC
  firmware dictates which — the adapter must negotiate/configure per AC model. Only
  Portal-protocol external auth supports the HTTP(S) portal proxy feature; plain HTTP redirect
  integrations are simpler but HTTP-only.
- **Identity pinning**: Huawei's handshake authorizes by client IP inside the AC; Syntropy's
  `session_bindings` are MAC-keyed. The AC redirect supplies both (`wlanuserip` +
  `wlanusermac`), so the adapter must record the IP↔MAC pair at login for later state lookup.
- **Accounting is the glue**: the RFC 8908 `captive:false` answer requires `radacct` rows —
  every third-party deployment must configure accounting (not just auth) on the AP toward
  FreeRADIUS, with distinct `nasidentifier` per device.
- **HTTPS on the portal**: enterprise ACs can redirect to HTTPS splash pages fine, but the
  pre-auth free-rules must then allow TCP 443 to the portal; Syntropy's Gate is HTTPS-first
  (domains already have certs), so free-rules per deployment must include both.
- **Dismissal remains the Layer-1 contract**: on every third-party NAS the *enforcement
  device* owns the post-auth redirect. The portal's job is to finish fast and not trap the
  mini-browser — i.e., on non-MikroTik NASes render the success card and let the AC bounce.

## 6. Sources

- [Huawei — Configuring Portal Authentication (Portal protocol server), UDP 2000](https://support.huawei.com)
- [Huawei — Example for Configuring External Portal Authentication (redirect-url / umac / wlanuserip keywords)](https://support.huawei.com)
- [Huawei — Portal Profile (WLAN AC and Fit AP)](https://support.huawei.com)
- [Huawei — Understanding Portal Authentication / free-rule (S7700)](https://support.huawei.cn)
- [IronWifi — Huawei WLAN Controller (AC) external portal setup](https://help.ironwifi.com)
- [Purple — Huawei WLAN Controller integration](https://support.purple.ai)
- [Aruba (HPE) — Configuring External Captive Portal for a Guest Network](https://arubanetworking.hpe.com)
- [Purple — Captive portal for Ruckus Cloud (WISPr Hotspot)](https://www.purple.ai/en-us/guides/captive-portal-ruckus-guide)
- [Art of WiFi — External vs built-in UniFi captive portal comparison](https://artofwifi.net/blog/external-vs-built-in-unifi-captive-portal-comparison)
- [Fortinet 8.0.1 — RFC 8908 Captive Portal API support](https://docs.fortinet.com/document/fortigate/8.0.0/new-features/934626/captive-portal-api-support-8-0-1)
- [RFC 8910 / RFC 8908](https://www.rfc-editor.org/info/rfc8910/)
