# Captive Portal Standards Research — the Device-Agnostic Contract

- **Date:** 2026-10-08
- **Scope:** In-depth survey of the standards lineage behind captive portals (WISPr → RFC 7710/8910/8908), what is actually device-agnostic today, and a conformance analysis of Syntropy's implementation against it.
- **Companion docs:** `2026-08-09-captive-portal-end-to-end.md` (flow mechanics), `../audits/2026-10-07-captive-auto-close-apple-cna-remediation-plan.md` (the Apple auto-close RCA/fix this validates).

---

## 1. Executive Answer

Yes — there is a general, device-agnostic way captive portals are implemented, and it is two-layered:

**Layer 1 — the de-facto legacy standard (works on every device today).** The captive
detection probe → splash redirect → credential POST → **redirect the client back to its own
original URL** pattern. No JavaScript API, no UA sniffing, no per-vendor code: the NAS always
knows what URL the client asked for (`$(link-orig)` in MikroTik terms), and after RADIUS
Accept it bounces the client's captive mini-browser back to exactly that URL. The OS then
reads its *own* success token off that URL (Apple: `Success` body; Android: HTTP 204;
Windows: `Microsoft Connect Test`) and dismisses the captive window itself. This is what
MikroTik's stock hotspot templates, UniFi's guest portal, Meraki, and every mainstream
controller do. Syntropy now implements this correctly as of commit `a476bca`.

**Layer 2 — the formal IETF standard (CAPPORT).** [RFC 8910](https://www.rfc-editor.org/info/rfc8910/)
announces a portal API URI via DHCPv4 option 114 / DHCPv6 option 103 / IPv6 RA option 37,
and [RFC 8908](https://www.rfc-editor.org) defines the JSON state API behind it
(`application/captive-portal+json`, fields `captive`, `user-portal-url`, `seconds-remaining`,
`bytes-remaining`, `can-extend-session`). Client adoption is real but partial (Windows honors
option 114; Android 11+ partially; **Apple still relies on HTTP probes**, no option-114 client
as of 2026; systemd-networkd lacks it). So CAPPORT complements Layer 1 — it cannot replace it.

**WISPr 1.0** (the older "Wireless ISP Roaming" XML, `<WISPAccessGatewayParam>`) sits between
the two: a smart-client convention where the splash carries LoginURL XML so capable clients can
auto-POST credentials. Modern OSes mostly ignore it, but it is cheap, harmless to browsers, and
the MikroTik default splash serves it actively. Syntropy currently ships it commented out — the
main remaining conformance gap.

## 2. How Each OS Actually Detects and Dismisses

Every OS runs the same state machine with different tokens. The network is "captive" until the
probe returns the expected response.

| OS | Detection probe | Expects when open | "Online" signal (what closes the window) |
|---|---|---|---|
| iOS / iPadOS / macOS (CNA) | `http://captive.apple.com/hotspot-detect.html` | redirect / different body | That same URL returns `200` with body exactly `Success` |
| iOS legacy probe | `http://www.apple.com/library/test/success.html` | — | same idea |
| Android (NetworkMonitor + CaptivePortalLogin) | `http://connectivitycheck.gstatic.com/generate_204` (older: `clients3.google.com`, Huawei variants) | redirect / non-204 | A `204 No Content` from the probe URL |
| Windows 10/11 (NCSI) | `http://www.msftconnecttest.com/connecttest.txt` | redirect / other body | Body `Microsoft Connect Test`; DNS probe `dns.msftncsi.com → 131.107.255.255` as fallback |
| ChromeOS | `http://connectivitycheck.gstatic.com/generate_204` / `www.gstatic.com/generate_204` | non-204 | 204 |
| Linux (NetworkManager) | `http://connectivity-check.ubuntu.com/` etc. | non-204 | 204 (portal handling is distro-dependent, usually manual) |

The two consequences that drive everything else:

1. **Detection is interception.** The NAS must intercept *all* port-80 HTTP (and DNS) from
   unauthenticated clients and 302 the probe to the splash. You never need probe hosts in the
   walled garden — interception is how guests arrive at the portal.
2. **Dismissal is the same URL returning the same token.** The OS does not run the splash's
   JavaScript; there is no `window.close()` contract in the CNA. The only deterministic,
   cross-OS dismissal is: after auth succeeds, send the captive mini-browser to the URL the
   device itself probed. Each OS then validates its own token. Redirecting Apple to
   `generate_204` (a 204 with empty body) renders a dead blank page in the CNA — that was the
   `6dff520` regression; redirecting *everyone* to their own `$(link-redirect)` is correct.

## 3. The De-Facto Standard State Machine (MikroTik Reference Flow)

```
Client                          NAS (MikroTik hotspot)                 Gate / portal
  │  GET http://captive.apple.com/…  │                                     │
  ├──────────────────────────────────▶ 302 → http://10.10.0.1/login.html    │
  │◀──────────────────────────────────┤     ?link-orig=<probe URL>          │
  │  GET login.html                   │                                     │
  ├──────────────────────────────────▶ WISPr XML + 302/meta to splash      │
  │◀──────────────────────────────────┼─────────────────────────────────────▶
  │        GET /p/{slug}?mac&ip&dst=$(link-orig-esc)                       │
  │                              voucher redeem / payment (HTTPS, walled)  │
  │  GET http://10.10.0.1/connect.html?user&pass&dst=<probe>               │
  ├──────────────────────────────────▶ same-origin PAP POST /login         │
  │                                   RADIUS Access-Request ──▶ Accept     │
  │◀── alogin.html ── meta/JS → $(link-redirect) = <probe URL>             │
  │  GET http://captive.apple.com/hotspot-detect.html  (now passes through)│
  │◀── 200 "Success" ──▶ OS closes captive window; full internet access    │
```

Properties that make it device-agnostic:

- **`dst`/`link-orig` is the contract.** The NAS remembers the intercepted URL and every hop
  must carry it forward. Dropping it (or substituting an arbitrary destination like
  `google.com`) removes the OS's only success signal — the window then stays open on an
  arbitrary page. This is exactly the class of bug fixed on 2026-10-07.
- **Auth is a plain same-origin POST** (PAP via `http-pap`, or CHAP for the classic flow) to
  the NAS servlet — no XHR, works in the most primitive mini-browsers.
- **Post-auth page is a redirect, not a destination.** `alogin.html` should barely render; the
  `<noscript>` meta-refresh fallback covers JS-less clients.
- **Vendors converge on it**: UniFi's "success redirect", Meraki's bounce-back, MikroTik's
  stock `alogin.html` (`<meta http-equiv="refresh" content="0; url=$(link-redirect)">`).

### WISPr 1.0 (the legacy smart-client layer)

The splash additionally embeds:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<WISPAccessGatewayParam xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
  <Redirect>
    <AccessProcedure>1.0</AccessProcedure>
    <AccessLocation>…</AccessLocation>
    <LocationName>$(identity)</LocationName>
    <LoginURL>$(link-login-only)</LoginURL>
    <MessageType>100</MessageType>
    <ResponseCode>0</ResponseCode>
  </Redirect>
</WISPAccessGatewayParam>
```

`MessageType 100` = login redirect; a WISPr-capable client (Windows Mobile Broadband stacks,
some hotel-facing apps, older laptops) POSTs credentials straight to `LoginURL` without human
interaction. Browsers ignore the block. Apple's early iOS honored WISPr auto-login; modern iOS
progressively dropped dependence on it (the CNA is now purely probe-driven), so WISPr is a
compatibility garnish, not the mechanism. MikroTik's stock `login.html` serves it **actively**;
it costs nothing and widens the device net.

## 4. The Formal Standards (CAPPORT)

### RFC 8910 — Captive-Portal Identification (DHCPv4 option 114, DHCPv6 option 103, IPv6 RA opt 37)

The network tells the client, at address assignment, "there is a portal, and here is the API
URI." Requirements that matter operationally:

- The URI must be reachable **pre-authentication** → the API host must be in the walled garden
  (derived per deployment from `SYNTROPY_PUBLIC_PORTAL_BASE` / `SYNTROPY_PUBLIC_API_BASE`;
  the live production deployment uses `syntropy.com.ng` + `api.syntropy.com.ng`).
- The URI should be HTTPS (browsers and the API contract assume TLS). Bootstrap falls back to
  plain HTTP only for raw-IP hosts (`rsc.go` `writeCapportOption`).
- Supersedes RFC 7710 (same option number, tightened wording).

### RFC 8908 — Captive Portal API

`GET` the option-114 URI → JSON document with the **exact** media type
`application/captive-portal+json`:

```json
{
  "captive": true,
  "user-portal-url": "https://portal/p/<slug>",
  "can-extend-session": true
}
```

Authenticated clients get `captive: false` plus `seconds-remaining` / `bytes-remaining`;
`Cache-Control: no-store` and `ETag`/`If-None-Match` revalidation are part of the contract
(§3.3). It can also carry `venue-info-url` and a `can-extend-session` flow for extensions.

**Client support reality (2026):** Windows honors option 114 alongside NCSI; Android 11+
has partial API usage but still leans on `generate_204`; **Apple devices do not act on
option 114 — CNA remains probe-driven**; systemd-networkd has an open gap. Conclusion:
RFC 8910/8908 is the right *server-side* posture (cheap, formal, future-proof) but the
Layer-1 redirect flow remains the only universal client mechanism.

## 5. Syntropy Conformance Analysis (post-`a476bca`)

| Contract point | Standard | Syntropy status |
|---|---|---|
| Intercept all HTTP/DNS pre-auth | universal | ✅ MikroTik hotspot + firewall bootstrap |
| Splash redirect carries original URL | de-facto (`link-orig`/`dst`) | ✅ `login.html` → Gate `?dst=$(link-orig-esc)` |
| dst preserved through portal | — | ✅ `decodeDestination` (probe URLs kept; portal/NAS paths dropped) |
| Same-origin PAP auth from splash | WISPr-era flow | ✅ router-hosted `connect.html` → `/login` |
| Post-auth redirect to device's own probe | de-facto dismissal contract | ✅ fixed `a476bca`: unconditional `$(link-redirect)`, servlet/portal guards, static fallback |
| WISPr XML on splash | WISPr 1.0 | ✅ served as active markup inside a `<div hidden>` wrapper (`HotspotLoginHTML`, 2026-10-08); golden test asserts the block survives comment-stripping |
| Option 114 announcement | RFC 8910 | ✅ v10.2 bootstrap installs the API URI **per DHCP lease** via the hs-dhcp lease-script (`?mac=<client-mac>`); live hosts from `SYNTROPY_PUBLIC_PORTAL_BASE` — production: `https://syntropy.com.ng/v1/captive/<slug>`. The older **per-network** option 114 is emitted *nowhere* and actively cleared on upgrade |
| API URI walled-garden reachability | RFC 8910 prerequisite | ✅ `CanonicalWalledGarden` allowlists the live hosts `syntropy.com.ng` + `api.syntropy.com.ng` (comment labels "syntropy-gate"/"syntropy-api" are static names, not hosts) |
| RFC 8908 state document | RFC 8908 | ✅ `internal/portal/captive.go`: exact media type `application/captive-portal+json`, correct field names, MAC/IP session resolution, `no-store` + strong ETag revalidation, `user-portal-url`, `can-extend-session`, rate-limited |
| DHCPv6 option 103 / RA opt 37 | RFC 8910 | ⚠️ not emitted — acceptable: hotspot bridge is IPv4-only by design (IPv6 forward is dropped) |
| Never substitute arbitrary post-auth destination | — | ✅ `DEFAULT_HOTSPOT_DESTINATION` (google.com) removed; empty-dst → NAS `$(link-orig)` fallback |

### Why per-network option 114 is wrong behind NAT (root cause #2, fixed v10.2)

RFC 8908 clients (Android 13+ NetworkMonitor; the AOSP probe UA `X11; Linux x86_64 …
Chrome/60` in edge logs) fetch the option-114 URI **bare** — no client identity — and the API
is expected to attribute the request by source IP. Every Syntropy hotspot masquerades guests
to the WAN IP, so attribution is impossible: the endpoint answered `captive:true` to an
already-authenticated device, and because Android trusts the API's `captive` field **over**
its own `generate_204` probe, the successful voucher login was vetoed and the captive window
never closed (bench-proven 2026-10-08: open `radacct` session for `FA:D3:F0:AC:4C:AE` at
`10.10.0.250` while the endpoint kept answering `captive:true`; API requests arrive only as
the router's WAN IP). The v10.2 bootstrap therefore installs the URI per lease
(`?mac=AA:BB:CC:DD:EE:FF`) via the DHCP lease-script and clears any per-network option;
`TestRenderRSCCapportIsPerLeaseNotPerNetwork` pins the contract. Devices on leases granted
before the upgrade fall back to probe validation until the lease rebinds.

### Follow-ups

1. ~~**P3 — Serve the WISPr block actively**~~ **Done 2026-10-08.** The block is now served as
   active markup inside a `<div hidden>` wrapper (not merely uncommented: a naive uncomment
   would render stray XML text in browsers, and comments were already byte-scannable — the
   gap was proper XML/HTML-*parsing* smart clients, which skip comments).
   `TestHotspotLoginHTMLWISPrServedOutsideComment` asserts the block survives comment-stripping.
2. ~~**P3 — Provisioning invariant test**~~ **Done 2026-10-08.**
   `TestRenderRSCCapportHostIsWalledGardened` renders bootstraps for the fixture hosts, the
   production host shape (`syntropy.com.ng` / `api.syntropy.com.ng`), and a host:port
   PortalHost, asserting the option-114 URL host and the API host both appear among the
   generated walled-garden `dst-host` entries.
3. **P4 — Document-only (open)**: keep the Layer-1 contract (intercept → splash → POST →
   redirect-to-`link-redirect`) as the platform's stated compatibility standard in onboarding
   docs, so future template edits don't reintroduce UA-gated or substituted destinations.

### Naming note: `*.syntropy.io` vs the live `syntropy.com.ng`

The `api.syntropy.io` / `gate.syntropy.io` / `radius.syntropy.io` / `hub.syntropy.io` names
seen in the repo are **placeholders, never runtime values** — they appear only in
`openapi-v1.yaml` documentation examples and the golden test fixtures
(`internal/fleet/testdata/golden/*.rsc`). All generated router configuration derives its hosts
from deployment config (`SYNTROPY_PUBLIC_PORTAL_BASE`, `SYNTROPY_PUBLIC_API_BASE`,
`SYNTROPY_PUBLIC_HOST`), verified live in the api container on 2026-10-08:

- `SYNTROPY_PUBLIC_PORTAL_BASE=https://syntropy.com.ng` → option 114
  `https://syntropy.com.ng/v1/captive/<slug>`, template fetch `syntropy.com.ng/hotspot/…`
  (Next.js rewrites `/hotspot/:path*` to the API), walled garden `syntropy.com.ng`
- `SYNTROPY_PUBLIC_API_BASE=https://api.syntropy.com.ng` → walled garden `api.syntropy.com.ng`

## 6. Sources

- [RFC 8910 — Captive-Portal Identification in DHCP and Router Advertisements](https://www.rfc-editor.org/info/rfc8910/)
- [RFC 8908 — Captive Portal API](https://www.rfc-editor.org)
- [SANS ISC — Captive Portal Detection (probe URLs per OS)](https://isc.sans.edu)
- [Microsoft Learn — Captive Portal Detection and User Experience in Windows (NCSI)](https://learn.microsoft.com)
- [SecureW2 — What Is Apple Captive Network Assistant? (Success-body dismissal)](https://securew2.com)
- [textslashplain — Captive Portals / Windows NCSI internals](https://textslashplain.com)
- [Cisco — building an RFC 8910/8908-compliant splash page](https://blogs.cisco.com/security/govware-captive-portal-splash-page)
- [MikroTik forum — RFC 8910 captive portal / option 114 client behavior](https://forum.mikrotik.com/t/rfc8910-captive-portal/155377)
- [MyPlace Connect — RFC 8910 for guest Wi-Fi](https://myplace.app/rfc-8910-captive-portal/)
- [Purple.ai — Captive Portal Detection: OS Probes, RFC 8908 & Testing](https://www.purple.ai)
- [systemd issue #25517 — networkd lacks RFC 8910 support](https://github.com/systemd/systemd/issues/25517)
- [HPE Airheads — CNA window close behavior discussions](https://airheads.hpe.com)
