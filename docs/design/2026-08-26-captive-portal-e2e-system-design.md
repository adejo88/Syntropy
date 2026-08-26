# Captive Portal End-to-End — System Design Engineering Document

| Field | Value |
| :--- | :--- |
| **Product** | Syntropy (Salanium Technologies) |
| **Document** | Captive portal E2E — as-is, finish line, gaps, PR plan |
| **Author** | Engineering / Systems Architecture |
| **Date** | 2026-08-26 |
| **Status** | Draft |
| **Kind** | System design (not a greenfield redesign) |
| **Canonical path** | `docs/design/2026-08-26-captive-portal-e2e-system-design.md` |
| **Supersedes (implementation decisions)** | Scattered captive notes in research/audits/HLD for *how the last mile ships*. Those docs remain cited prior art. |
| **Does not supersede** | ADR-0004 / 0005 / 0006 (normative). Money, identity, and hybrid AAA are unchanged. |

**Audience.** Senior engineers who already know this repo. This document is the operational and implementation authority for finishing the captive portal: what the working tree actually does today, what “done” means on a real phone, what is still missing, and the merge order.

**Normative constraints (do not violate).**

1. Go Core API is the only service façade. Next.js never talks to Postgres, FreeRADIUS, Paystack secrets, or routers.
2. Money is `int64` kobo. Side effects after money events use transactional outbox (ADR-0005).
3. Hybrid AAA (ADR-0004): public UDP 1812/1813 Auth/Acct; CoA/DM over WireGuard via hub-agent; CGNAT catch-all NAS.
4. Open guest SSID on the hotspot bridge. Management SSID stays WPA2 and separate.
5. HTTP splash on the NAS (`login.html`) — do not rely on JS-only CNA; do not walled-garden OS captive-probe hosts.
6. Post-pay login is PAP via router-hosted `connect.html` same-origin POST (not HTTPS Gate mixed-content POST to HTTP `/login`; not CHAP with a pre-checkout challenge).
7. Entitlement UUID is identity; MAC is a binding, not the user (ADR-0006).

---

## Overview

Syntropy sells timed, rate-limited, optionally data-capped Wi-Fi on MikroTik Hotspot. The phone never talks RADIUS; the NAS does. The cloud never opens inbound ports to the NAS; the NAS initiates Auth/Acct to public UDP 1812/1813 and a WireGuard reverse tunnel for CoA/DM and RouterOS API.

The product path is:

**associate open SSID → DHCP + DNS on the hotspot bridge → OS captive probe intercepted → HTTP `login.html` on the NAS → Gate `/p/{slug}` → pay or voucher → RADIUS `Cleartext-Password` written → top-level navigation to NAS `connect.html` → same-origin PAP POST → Access-Accept → `alogin.html` → probe success URL → `/ip hotspot active`.**

This is **not** greenfield. HEAD (`c2afce5`) already implements Gate, payments, outbox provision, RFC 8908 handler code, and a **v8.4** `.rsc` that installs Hotspot. Production still failed after successful payment (audit 2026-08-24): stale CHAP (RC-1), mixed-content POST (RC-2), and `/radius add … nas-id=` aborting fresh imports (RC-3).

The uncommitted working tree (2026-08-26) contains two opposing changesets in one dirty tree:

| Stream | Intent | Status |
| :--- | :--- | :--- |
| **Last-mile PAP stack** | Force PAP, router-hosted `connect.html`, drop CHAP, persist intent MAC, RADIUS catch-all, `EnsurePlatformNAS` | **Correct and required.** Largely implemented in Gate + `fleet/hotspot_login.go` + `radiuswriter` + `deploy/radius`. |
| **Phase-A Open Gateway** | `RenderRSC` **v9.0** deletes Hotspot, RADIUS client, walled garden, and HTML fetch; `main.go` unregisters `/hotspot/{slug}/login.html` and `/v1/captive/{routerSlug}` | **Product-illegal default.** Shipping it gives customers free internet and makes Gate/RADIUS unreachable from a CNA. |

**Proposed solution.** Treat v8.5/v8.6 HTTP splash + same-origin PAP as the finish line. Land the last-mile PAP/RADIUS work first, **without** the Open Gateway `.rsc`. Then restore Phase-A captive bootstrap (v8.6) using v9.0’s WAN/WG hygiene, wire the HTML and RFC 8908 HTTP routes, complete Phase-B (walled garden + RADIUS + HTML fetch + DHCP Option 114), and close observability/field-test gaps. Open Gateway, if ever wanted, is an explicit opt-in mode — not the default `full` bootstrap.

---

## Background & Motivation

### Why this exists

Nigerian edge routers sit behind CGNAT (5G, Starlink, some fiber). Phones use Captive Network Assistant (CNA) mini-browsers that abort on self-signed HTTPS, block mixed-content POSTs, and treat walled-garden probe hosts as “already online.” Money handling (Paystack/Monnify/OPay webhooks → entitlement → `radcheck`) was verified healthy. Users still saw “session restored” / “Connecting your phone…” with **no internet**, because the last mile never produced an Access-Accept.

### Current state in one sentence

**Billing works; last-mile PAP is coded in the working tree; Phase-A bootstrap in that same tree currently uninstalls the captive portal.**

### Pain points (production, 2026-08-24)

| ID | Symptom | Layer |
| :--- | :--- | :--- |
| RC-1 | Paid/voucher → Access-Reject forever | Gate CHAP-hashed a stale `$(chap-id)`/`$(chap-challenge)` captured *before* checkout |
| RC-2 | Silent no-POST | HTTPS Gate → HTTP NAS `/login` mixed content |
| RC-3 | Fresh router never gets Hotspot | `/radius add … nas-id=` is not a RouterOS parameter; unguarded error aborts import |
| RC-4a | CoA no-op on fresh VPS | SQL `nas` empty; `read_clients=no` |
| RC-4b | Idle kick despite remaining time | `keepalive-timeout=2m` (HEAD; working tree sets `none`) |
| RC-4c | Splash never appears | OS probe hosts in walled garden (HEAD `CanonicalWalledGarden`) |
| RC-4d | All auth dropped | `require_message_authenticator=yes` vs RouterOS PAP |

---

## Goals & Non-Goals

### Goals

1. A real Android and iOS phone, joining **Syntropy WIFI** (open guest SSID), sees the HTTP splash, reaches Gate, pays or redeems, and gets internet (`/ip hotspot active` shows the MAC) without oral history.
2. Operator onboarding is a repeatable Phase A `.rsc` (captive) + Phase B network apply, not a Winbox folklore checklist.
3. Last mile is PAP-only, same-origin, no mixed content, no stale CHAP.
4. Hybrid AAA stays: public Auth/Acct, CoA/DM over WG, NAS-Identifier tenant isolation, CGNAT catch-all.
5. RFC 8908 state document is served in production (`GET /v1/captive/{slug}`) and DHCP Option 114 is emitted when PortalHost is public.
6. Failure modes RC-1…RC-4 and research table 1–14 have an explicit **fixed / in-flight / remaining** status.
7. Tests cover Go + TS units, PAP contract, RADIUS SQL/clients, and a written golden-path phone matrix.

### Non-Goals (even when “done”)

- MAC-auth-only login (ADR-0006: not Phase 1).
- Auth/Acct only over WireGuard (HLD-OQ-7).
- WPA3-Enterprise / 802.1X NAC.
- Putting OS probe hosts in the walled garden “to help CNA.”
- HTTPS splash on bare-IP / self-signed deployments.
- Next.js talking to Postgres, FreeRADIUS, or RouterOS.
- Replacing MikroTik Hotspot with an in-cloud packet filter.
- **Open Gateway as the default product path.** Free internet via DHCP+NAT is not Syntropy Gate. If a lab/debug profile is needed, it is a named `BootstrapMode` (not `full`).
- Grandstream (or any AP) running its own portal or DHCP.
- PPPoE last-mile polish (Phase 4); PPPoE reveal exists but is out of this DoD.
- Multi-PSP hosted-checkout UX redesign; any enabled gateway already works if walled-garden hosts are present.

---

## Current State (as-is)

Scope: git **HEAD** `c2afce5` plus the **uncommitted working tree** as of 2026-08-26 (`git diff --stat HEAD` ≈ 51 files, +1232/−1162, plus untracked RADIUS test scripts, `docs/audits/`, `docs/ops/2026-08-24-fresh-vps-captive.md`).

### Architecture that already exists

```mermaid
flowchart LR
  subgraph Phone
    CNA[CNA / browser]
  end
  subgraph NAS["MikroTik NAS (CGNAT)"]
    HS[Hotspot hs-syntropy]
    WG[wg-syntropy]
  end
  subgraph VPS["Syntropy VPS"]
    Caddy[Caddy :80/:443]
    Web["Next.js Gate"]
    API["Go Core API :8080"]
    PG[(Postgres)]
    FR[FreeRADIUS :1812/:1813]
    Hub[hub-agent :8090 host net]
  end
  subgraph PSP["Paystack / Monnify / OPay"]
    CK[Hosted checkout]
  end
  CNA -->|open SSID + HTTP| HS
  HS -->|login.html redirect| Caddy
  Caddy --> Web
  Web -->|same-origin /v1| API
  API --> PG
  Web -->|checkout| CK
  CK -->|webhook| API
  API -->|outbox provision| PG
  HS -->|UDP 1812/1813| FR
  FR --> PG
  WG -->|keepalive 25s| Hub
  API -->|CoA/DM| Hub
  Hub -->|UDP 3799 over WG| HS
```

**Façade rule (honored).** Gate (`apps/web`) calls Core HTTP only (`apps/web/src/lib/api.ts`). Secrets, RADIUS SQL, and RouterOS live behind `services/api` + `services/hub-agent` + `deploy/radius`.

### HEAD (committed) — bootstrap v8.4, last mile broken

`services/api/internal/fleet/rsc.go` at HEAD emits **“Syntropy bootstrap v8.4 — captive portal + AP-ready”**.

| Piece | HEAD behavior | Defect |
| :--- | :--- | :--- |
| RADIUS client | `/radius add … nas-id="<slug>"` | **RC-3.** RouterOS has no `nas-id` param. Unguarded → import abort before Hotspot/walled garden/HTML |
| Identity | `/system identity set name=<nas_id>` at end of script | Never reached if RC-3 aborts |
| `login-by` | `http-pap,http-chap,cookie,mac-cookie` | CHAP path enabled; Gate hashed with stale challenge (**RC-1**) |
| Walled garden | `CanonicalWalledGarden` includes `captive.apple.com`, `connectivitycheck.*`, `www.msftconnecttest.com`, … | **RC-4c.** CNA never opens |
| `login.html` | Fetch + JS/meta fallback; **chap-id / chap-challenge in query** | Feeds RC-1 |
| `connect.html` | Absent | Mixed-content POST from Gate (**RC-2**) |
| DHCP DNS | `dns-server=<gateway>` (`10.10.0.1`) | Correct |
| Forward filter | `hotspot=auth` accept (`syntropy-hs-auth`) | Correct |
| Input 80/443 | `syntropy-hs-captive` on HS bridge | Correct |
| Probe-friendly input | DNS 53 + DHCP 67 | Correct |

HEAD HTTP routes (`services/api/cmd/api/main.go`):

```text
GET  /hotspot/{slug}/login.html          → fleet.ServeHotspotLogin
GET  /v1/captive/{routerSlug}            → portal.CaptiveHandler.State
GET  /v1/portal/{slug}/packages
GET  /v1/portal/{slug}/payment-methods
POST /v1/portal/intents
GET  /v1/portal/intents/{id}
POST /v1/portal/intents/{id}/confirm
POST /v1/portal/intents/{id}/grace
POST /v1/portal/restore[ /rotate]
POST /v1/portal/redeem
GET  /v1/portal/entitlements/{id}/hotspot_login
GET  /v1/bootstrap/{token}/rsc
GET  /v1/network-config/{token}/rsc
```

Caddy already reverse-proxies `/hotspot/*` to the API (`deploy/compose/Caddyfile`).

### Working tree — last-mile PAP (keep)

These changes fix RC-1/RC-2 and parts of RC-4. They must land.

**Gate**

- `apps/web/src/lib/hotspot-login.ts` `buildHotspotLogin()` **always PAP plaintext**. CHAP fields are ignored even if present. Comment in source: CHAP-hashing against `Cleartext-Password` → Access-Reject.
- `buildHotspotConnectHref()` navigates to `http://{nas}/connect.html?username=&password=&dst=`.
- `allowedHotspotLogin()`: RFC1918 + `login.hotspot` / `hotspot.local` + explicit router dns-name. **Not** `*.wifi` (public gTLD).
- `decodeDestination()`: unwraps `$(link-orig-esc)`, drops Gate origin, drops NAS servlet paths (`/login`, `/status`, `/connect.html`, …), defaults dst to `CNA_SUCCESS_URL` = `http://connectivitycheck.gstatic.com/generate_204`.
- `apps/web/src/components/portal/credentials-card.tsx` `submitHotspotLogin()` is top-level `location.replace(connect.html)` — not a cross-origin POST.
- Auto-connect: 3 s countdown, `sessionStorage` once-per-path guard; manual Connect clears the guard (Bug #6).
- Intent poll window increased 120 s → **300 s** (`intent/[intentId]/page.tsx`) so slow webhooks don’t strand the spinner as quickly.
- Voucher path waits for `ready=true` before auto-connect (`page.tsx` `onVoucherSuccess`).

**NAS HTML generator (cloud, fetched onto router)**

`services/api/internal/fleet/hotspot_login.go`:

| File | Function | Role |
| :--- | :--- | :--- |
| `login.html` | `HotspotLoginHTML` | HTTP splash: 1 s meta-refresh, no-JS Continue, WISPr XML comment, JS `location.replace`. **No chap vars.** Query: `mac`, `ip`, `username`, `link-login`, `link-orig`, `identity`, `server-name`, `dst`. |
| `connect.html` | `HotspotConnectHTML` | Same-origin POST to `$(link-login-only)` with PAP fields from query. Visible error if username/password missing (Bug #2). |
| `alogin.html` | `HotspotALoginHTML` | After Accept; **no `popup=`**; 3 s then CNA success URL; filters Gate `/p/` and NAS servlets (Bug #4). |
| `error.html` | `HotspotErrorHTML` | Access-Reject; **no** meta-refresh to Gate (that looped “session restored”). |

`HotspotHTMLFiles = login.html, connect.html, alogin.html, error.html`. `ServeHotspotFile` implements `GET /hotspot/{slug}/{file}` with `Cache-Control: no-store`. **Not registered in working-tree `main.go`.**

**RADIUS provisioner**

`services/api/internal/radiuswriter/provision.go` `ProcessProvision`:

- Username: `LoginUsername` → `e_<uuid-without-dashes>` (hotspot) / `p_<uuid>` (PPPoE). Phone/voucher are **not** the AAA key (`username.go`).
- `radcheck`: `Cleartext-Password :=`, `Simultaneous-Use :=`, `Expiration` (if `BuildExpirationCheck` ok), `NAS-Identifier == routers.nas_identifier`.
- `radreply`: `BuildAccessReplyAttrs` → `Session-Timeout`, `Idle-Timeout=1800`, `Acct-Interim-Interval=60`, `Mikrotik-Rate-Limit`, `Port-Limit`, optional `Mikrotik-Group=syntropy-1dev`, WISPr bandwidth, byte limits + Gigawords.
- Bug #7: if entitlement already `active` but `Cleartext-Password` missing, **re-provision** (do not short-circuit).
- `session_bindings`: now `COALESCE`s `mac_address` from `payment_intents` (working tree). Voucher path still calls `agents.bindSessionMAC` after sync provision.
- Once-only reveal: `RevealCredentials` reads radcheck, stamps `entitlements.credentials_delivered_at`.

**Payments**

- `CreateIntent` **persists** `mac_address` and `client_ip` (`payments/service.go` INSERT). Audit’s “column never populated” is **fixed in the working tree**.
- `MarkPaid` snapshots package (kobo, duration, rate, data) → entitlement `pending_fulfillment` → outbox `provision` payload includes `mac_address`.
- `IntentReturnURL` carries `mac`, `ip`, `link-login`, safe `dst` through PSP checkout (`helpers.go`).
- `GetIntent` still does **not** embed `hotspot_login`; Gate polls `GET …/hotspot_login` with `X-Handoff-Token`.

**RADIUS deploy (working tree)**

| Item | As-is |
| :--- | :--- |
| Image | `freeradius/freeradius-server:3.2.8` pinned (`deploy/radius/Dockerfile`) |
| Clients | `clients.conf` catch-all `0.0.0.0/0` `syntropy-cgnat`; secret `@RADIUS_SECRET@` from `SYNTROPY_RADIUS_SECRET`; **`require_message_authenticator = no`** (RC-4d) |
| SQL | `read_clients = no` (avoid duplicate catch-all vs BlastRADIUS flags) |
| Entrypoint | Fail-loud: inject `-sql` and `-expiration` into `authorize{}`; `session { sql }` for Simultaneous-Use; refuse start if missing |
| Healthcheck | `healthcheck.sh` — process must be alive |
| Tests | `make test-radius` → `clients.conf.test.sh`, `patch-sql-queries.test.sh`, pin grep |
| API boot | `fleet.EnsurePlatformNAS` upserts SQL `nas` `0.0.0.0/0` / `syntropy-cgnat` (exit 1 on error if secret set) |

**Phase B (still captive-capable)**

`network_config.go` `networkConfigPlan` when `services.hotspot`:

- Profile `syntropy-profile`: `login-by=http-pap,cookie,mac-cookie` (CHAP removed), `html-directory=hotspot`, `dns-name`, RADIUS accounting 2 m interim.
- DHCP `dns-server=<gateway>`.
- Anti-sharing → `singleDeviceOps` / `WriteSingleDeviceEnforcement` (`keepalive-timeout=none` on `syntropy-1dev`).
- **Does not** emit RADIUS client, walled garden, HTML `/tool fetch`, or DHCP Option 114.

Admin UX: `router-bootstrap-dialog.tsx` (Details → Provisioning → Network) and `network-panel.tsx` still default **Hotspot on**, guest SSID `Syntropy WIFI`.

**Control plane already healthy (audit §2)**

Webhook ACK → outbox `verify_and_fulfill` → `FulfillPaidHint` → `MarkPaid` → entitlement + `provision`. Voucher `RedeemVoucher` can run `ProcessProvision` inline and set `ready=true`. Expiry sweep + `coa_disconnect` over hub-agent UDP 3799. `acctsync` backfills MAC from `radacct.callingstationid` after first login.

### Working tree — Open Gateway v9.0 (do not ship as `full`)

`RenderRSC` header:

```text
# Syntropy bootstrap v9.0 — RouterOS 7+ (Open Gateway Mode)
# Open Gateway: direct internet via DHCP + NAT masquerade (captive portal removed)
```

What v9.0 **does**:

- WAN DHCP + DNS-before-WG (good hygiene, keep).
- WireGuard mgmt tunnel, identity, NTP, service hardening (keep).
- LAN bridge + DHCP with **public DNS** `1.1.1.1,8.8.8.8` (not gateway — CNA probes bypass Hotspot even if Hotspot were added later).
- Forward accept `in-interface=bridge out-interface=WAN` (`syntropy-fwd-lan-wan`) — **free internet**.
- Section 5: **remove** hotspot server, profiles, walled garden, `hotspot/` files, radius-watch.
- **No** `/radius add`, **no** Hotspot profile/server, **no** `login.html` fetch, **no** Option 114.
- `rsc_test.go` **asserts** Hotspot must not be installed.

`main.go` working-tree diff **removes**:

```go
captiveH := portal.NewCaptiveHandler(...)
r.Get("/hotspot/{slug}/login.html", fleet.ServeHotspotLogin(...))
r.Get("/captive/{routerSlug}", captiveH.State)
```

`CanonicalWalledGarden` in the working tree **correctly omits probe hosts**, but `RenderRSC` no longer calls it. Helpers `writeWalledGardenEntry` remain dead code.

`portal.CaptiveHandler` and `ServeHotspotFile` (4 files) exist with unit tests and are **unwired**. Gate `fetchCaptiveState` → `/v1/captive/{slug}` will 404; the portal page treats that as best-effort (`page.tsx` catch). Caddy `/hotspot/*` proxies to an unregistered API path.

### Bootstrap version map

| Version | Where | Captive? |
| :--- | :--- | :--- |
| v8.4 | git HEAD `RenderRSC` | Yes, but RC-1/2/3/4c |
| v8.5 | Research + audit (intended last-mile: PAP + `connect.html`, no probe WG) | Specified; **not** a single landed tag |
| v9.0 | Working tree `RenderRSC` | **No** (Open Gateway) |
| **v8.6** | **This document’s finish-line bootstrap** | Yes: v8.4 captive + v8.5 PAP/HTML + v9.0 WAN/WG hygiene + RC-3/4c fixes |

### Uncommitted vs HEAD (captive-relevant)

Keep (last mile / RADIUS / money path):

- `apps/web/src/lib/hotspot-login.ts` + tests, `credentials-card.tsx`, portal pages
- `fleet/hotspot_login.go` + tests, `network_config.go` PAP `login-by`, `rosops.go` keepalive none, `tether.go`
- `radiuswriter/provision.go` (MAC bind, re-provision if radcheck missing), `pap_contract_test.go`
- `payments/service.go` + `helpers.go` (intent MAC)
- `portal/captive.go` (ByIP fallback for Option 114 without `?mac=`)
- `cmd/api/main.go` **only** the `EnsurePlatformNAS` boot (not the route deletions)
- `deploy/radius/**`, compose env required keys, `fleet/service.go` NAS seed, `nas_test.go`

Revert or split out of the first merge:

- `fleet/rsc.go` v9.0 Open Gateway + tests that forbid Hotspot
- `main.go` deletion of `/hotspot/...` and `/v1/captive/...`

### Quantitative as-is SLOs (already targeted elsewhere)

| Metric | Target | Code |
| :--- | :--- | :--- |
| Webhook ACK | p95 ≤ 500 ms | ADR-0005; handler enqueues outbox |
| Payment → entitlement `active` | p95 ≤ 10 s | ADR-0005 / ADR-0006 |
| Portal package/intent RL | 60 req/min/IP | `portal.Handler.rl` |
| Reveal RL | 20 req/min/IP | `main.go` `revealRL` |
| Intent UI poll | 2 s, stop at 300 s | `intent/[intentId]/page.tsx` |
| RADIUS interim | 60 s (reply) / 1–2 m (profile) | `attrs.go`, `network_config.go` |
| WG keepalive | 25 s | `RenderRSC` default |
| HS pool (default) | `10.10.0.10–10.10.0.250` (~240 leases) | `BootstrapParams` / Phase B |

---

## Finish Line (Definition of Done)

“Finished” means a senior engineer can execute the checklists below on a **new VPS + re-imported router** and get internet on a phone that has never seen the SSID. This is the acceptance bar. Hoped-for behavior that is not in code is listed under **Gap analysis**, not here.

Finish-line bootstrap identifier: **v8.6 — HTTP splash + same-origin PAP** (not v9.0).

### Functional DoD

- [ ] Operator registers a router, downloads/fetches **v8.6** `.rsc` (`GET /v1/bootstrap/{token}/rsc`), imports on RouterOS 7+.
- [ ] After import: `/system identity` equals `routers.nas_identifier`; `/radius print` has a **valid** client (no `nas-id=`, no `invalid` flag); `/ip hotspot` `hs-syntropy` enabled on `bridge-syntropy-hs`; guest SSID **Syntropy WIFI** (or configured) is **open** on the HS bridge; management remains WPA2/OOB `192.168.88.0/24`.
- [ ] `login.html`, `connect.html`, `alogin.html`, `error.html` exist under `hotspot/` (fetch from `https://<portal>/hotspot/<slug>/…` or inline fallback).
- [ ] Walled garden contains Gate + API + PSPs only. **`/ip hotspot walled-garden print` does not list** `captive.apple.com` / `connectivitycheck.*` / `www.msftconnecttest.com` / `detectportal.firefox.com`.
- [ ] DHCP for HS: gateway `10.10.0.1` (or custom), **`dns-server=<gateway>`**, not public resolvers.
- [ ] Forward filter: unauthenticated HS clients cannot reach WAN except walled garden; `hotspot=auth` (or equivalent) required for forwarding.
- [ ] Phone joins **guest** SSID (not management). CNA opens **router splash** (even with JS disabled). Continue / auto-advance loads Gate `/p/{slug}?mac=&ip=&link-login=&dst=`.
- [ ] Gate lists real packages and enabled PSP methods. Voucher redeem works.
- [ ] After pay or unused voucher: credentials reveal (`hotspot_login` username `e_*`, password), 3 s auto-navigate to `http://{dns-name|login.hotspot}/connect.html`, PAP POST, Access-Accept.
- [ ] Phone leaves CNA / can browse. Router `/ip hotspot active print` shows the MAC. VPS `radpostauth` Access-Accept; `radacct` session **> 1 s**.
- [ ] Returning device with restore token or still-valid MAC binding can reconnect without paying twice (until expiry/quota).
- [ ] Expiry / data-cap: sweep + CoA/DM over WG drops the session; re-login Access-Reject (`Expiration` still in radcheck for time expiry).

### Technical DoD

- [ ] `RenderRSC` banner `Syntropy bootstrap v8.6`; tests **require** hotspot profile, PAP-only `login-by`, identity, RADIUS **without** `nas-id=`, CanonicalWalledGarden **without** probe hosts, HTML fetch of four files, DHCP DNS = gateway, `hotspot=auth` forward, Option 114 when PortalHost is public.
- [ ] `main.go` registers `ServeHotspotFile` for all four HTML names **and** `GET /v1/captive/{routerSlug}`.
- [ ] `buildHotspotLogin` never emits `chap-id` / hashed password. Tests in `hotspot-login.test.ts` stay green.
- [ ] `pap_contract_test.go`: username is entitlement-keyed; Access-Accept has Session-Timeout + Mikrotik-Rate-Limit; MAC normalize for bind.
- [ ] `EnsurePlatformNAS` at API boot; `clients.conf` catch-all; `require_message_authenticator=no` until RouterOS Message-Authenticator is verified in the field matrix.
- [ ] FreeRADIUS entrypoint fail-loud on missing `sql`/`expiration` in authorize; `make test-radius` in CI.
- [ ] `payment_intents.mac_address` populated; `ProcessProvision` writes `session_bindings.mac_address`; RFC 8908 returns `captive:false` after provision **before** first login when MAC was known at checkout.
- [ ] `GET …/hotspot_login`: 409 `PROVISION_PENDING` when radcheck not ready (not a silent 404); once-only password; handoff token or voucher proof.
- [ ] Phase B apply installs RADIUS client + walled garden + HTML fetch + Option 114 if Phase A was vpn-only or an older router is being upgraded — **or** documents that v8.6 Phase A is mandatory and Phase B only shapes ports/SSID.
- [ ] Unit tests: `go test ./...` (api + hub-agent), `node --test` hotspot-login + captive URL helpers, `make test-radius`.

### Operational DoD

- [ ] Fresh VPS: `./deploy/vps/deploy.sh`; Contabo (or equivalent) firewall **TCP 80/443, UDP 443/1812/1813/51820**; **not** public 8090.
- [ ] DNS A `syntropy.com.ng` + `www` → VPS. `SYNTROPY_RADIUS_SECRET` matches `clients.conf` and org provision secret. Changing the secret requires every NAS re-bootstrap.
- [ ] `docker ps`: `syntropy/core`, `syntropy/web`, `syntropy/edge`, `syntropy/radius:production`. Log: `API healthy`, `Ready to process requests`. `ss -ulnp | grep 1812`.
- [ ] SQL: `nas` has `0.0.0.0/0` / `syntropy-cgnat`; `radcheck` has `Cleartext-Password` for `e_*` after a test grant.
- [ ] Router re-import **v8.6** (`rotate` only if WG keys must change). `/tool fetch` the four HTML files if fetch-during-import was skipped.
- [ ] `keepalive-timeout=none` on `syntropy-1dev`.
- [ ] Run **Golden path** (below) on at least one Android CNA and one iOS CNA.

### Explicit non-finish

Out of scope even when the boxes above are green:

- Socket-mode (S1) as a full product path (opt-in micro sites; after Phase 4).
- MAC-auth-only, WPA3-Enterprise, Auth/Acct-over-WG-only.
- Removing PAP-in-query-params on `connect.html` (tracked as P2; not blocking DoD).
- SMS/WhatsApp receipt delivery in offline comms mock environments.
- PPPoE customer self-install UX.
- Open Gateway default.
- Perfect CNA sheet close on every OEM Android skin (we target generate_204 + `/status` fallback).

### Golden path (acceptance test)

This is the **single field procedure** that means done. Source: `docs/ops/2026-08-24-fresh-vps-captive.md`, tightened.

**Prep**

1. VPS deployed; RADIUS ready; `SYNTROPY_RADIUS_SECRET` stable.
2. Router imported **v8.6**; identity, RADIUS, hotspot, walled garden, four HTML files verified.
3. Guest SSID **Syntropy WIFI**. WAN ping `1.1.1.1` from router succeeds.
4. Unused voucher **or** a 10-minute test plan (short expiry so leftover grants don’t confuse reruns).

**Phone (forget the SSID first)**

1. Join **Syntropy WIFI** (open). Do **not** join management.
2. CNA / splash shows **Get Internet Access** (router HTTP page, not an infinite Gate spinner, not a blank CNA).
3. Continue → Gate `/p/{slug}` with `mac` + `link-login` in the query.
4. Redeem unused voucher **or** buy the 10-minute plan (new payment; do not reuse an expired grant).
5. Phone **leaves Gate** for `http://{dns-name}/connect.html` (or `http://login.hotspot/connect.html`).
6. Session starts. CNA dismisses or generate_204 succeeds.
7. Browse a non-walled-garden site.

**Evidence**

| Check | Command / query |
| :--- | :--- |
| Active host | `/ip hotspot active print` — MAC present |
| Accept | VPS: `SELECT username, reply FROM radpostauth ORDER BY id DESC LIMIT 5;` → `Access-Accept` |
| Accounting | `SELECT username, acctsessiontime FROM radacct WHERE acctstoptime IS NULL;` session **> 1 s** |
| Binding | `SELECT mac_address, radius_username FROM session_bindings;` MAC set |
| Entitlement | `SELECT status FROM entitlements WHERE radius_username = 'e_…';` → `active` |

**Negative checks**

- Management SSID: no splash (expected).
- `walled-garden print`: no probe hosts.
- Repeat login after expiry: Reject; Gate offers buy/redeem again.

---

## Gap analysis

Severity: **P0** blocks golden path. **P1** blocks ops/observability or a major journey. **P2** polish.

| ID | Gap vs finish line | Severity | Owner | As-is |
| :--- | :--- | :--- | :--- | :--- |
| G-01 | Phase-A `RenderRSC` v9.0 **removes** Hotspot/RADIUS/walled garden/HTML | **P0** | `fleet/rsc.go` | Working tree; tests encode the wrong product |
| G-02 | `main.go` unregisters `/hotspot/{slug}/login.html` and `/v1/captive/{slug}` | **P0** | `cmd/api/main.go` | Handlers exist, unwired; Caddy still proxies `/hotspot/*` |
| G-03 | `ServeHotspotFile` not mounted for `connect.html`/`alogin.html`/`error.html` | **P0** | `main.go` | Function supports 4 files; HEAD only served `login.html` |
| G-04 | HEAD v8.4 still has RC-1/2/3/4c if last-mile is not merged | **P0** | Gate + rsc | Must land PAP stack **and** v8.6 rsc together in sequence |
| G-05 | Phase B does not install RADIUS client, walled garden, or HTML files | **P0** (upgrade path) | `network_config.go` | Applying Phase B after v9.0 still cannot auth |
| G-06 | DHCP DNS on v9.0 Phase A is public resolvers | **P0** | `rsc.go` | Even a later Hotspot add would miss intercept if DNS bypasses NAS |
| G-07 | Forward `syntropy-fwd-lan-wan` = free internet | **P0** | `rsc.go` | Must restore `hotspot=auth` + default deny |
| G-08 | RFC 8908 not reachable in production WT | **P1** | `main.go` | Handler + tests exist; Gate banner silently fails |
| G-09 | DHCP Option 114 not emitted | **P1** | `rsc.go` / Phase B | HLD §9.17; skip when PortalHost empty/localhost |
| G-10 | `GET hotspot_login` returns 404 instead of 409 `PROVISION_PENDING` | **P1** | `main.go` reveal | Gate retries 15×/1.2 s on voucher; paid poll 300 s |
| G-11 | `GetIntent` does not embed `hotspot_login` | **P2** | `payments/service.go` | Alternate poll works; HLD shortcut missing |
| G-12 | Reveal JSON omits `login_url` / `login_method` / `dst` | **P2** | reveal handler | Gate uses captive `link-login` + `hotspotLoginFallback` |
| G-13 | RFC 8908 `captive:true` until MAC bound | **P1** | provision + captive | Payment path MAC persist is in WT; still depends on G-08 + bind |
| G-14 | No alert on `outbox.status='dead'` or `fulfillment_pending > 10 min` | **P1** | worker / metrics | Audit P1 |
| G-15 | No dashboard of `radpostauth` Reject reasons by NAS-Identifier | **P1** | ops | RC-1 would have paged in minutes |
| G-16 | Intent UI: after 300 s still no “we’ll SMS your voucher” fallback | **P1** | Gate intent page | Spinner → `pollingStopped`; copy incomplete |
| G-17 | Credentials in `connect.html` query string | **P2** | `hotspot-login.ts` + HTML | Acceptable for DoD; prefer POST body later |
| G-18 | `require_message_authenticator` policy vs firmware matrix | **P2** | `clients.conf` + ops | Currently `no` (correct for field RouterOS PAP) |
| G-19 | Redeem JSON returns password without once-only stamp | **P2** | `agents.RedeemResponse` | Voucher *is* the password; paid path is once-only |
| G-20 | No automated PAP `radtest` smoke in CI | **P1** | Makefile / compose | Audit P0 recommendation |
| G-21 | Phase B `radius-interim-update=2m` vs attrs 60 s | **P2** | `network_config.go` | Align to 1 m |
| G-22 | Open Gateway tests will fight v8.6 restoration | **P0** | `rsc_test.go` | Invert assertions in the restore PR |
| G-23 | `CanonicalWalledGarden` unused in WT RenderRSC | **P0** | `rsc.go` | Function is already probe-host-free — wire it back |
| G-24 | Emergency RADIUS-down trial window (`syn-radius-watch`) dropped in v9.0 | **P2** | `rsc.go` | Optional in v8.6; document if omitted |
| G-25 | Working tree is one mixed diff — merging as-is ships G-01 | **P0** | git split | First PR must not include Open Gateway |

---

## Module map

Small seams. Cite existing types; do not invent parallel APIs.

```mermaid
flowchart TB
  subgraph Gate["apps/web"]
    P["p/[slug]/page.tsx"]
    I["intent/[intentId]/page.tsx"]
    CC["CredentialsCard"]
    HL["hotspot-login.ts"]
    APIJS["lib/api.ts"]
  end
  subgraph Core["services/api"]
    PH["portal.Handler"]
    CH["portal.CaptiveHandler"]
    PS["payments.Service"]
    AG["agents.Service RedeemVoucher"]
    RP["radiuswriter.Provisioner"]
    FL["fleet.Service"]
    RSC["fleet.RenderRSC v8.6"]
    HTML["fleet.HotspotHTML"]
    NC["fleet.networkConfigPlan"]
    OB["outbox.Runner"]
  end
  subgraph Edge
    NAS["MikroTik Hotspot"]
    FR["FreeRADIUS SQL"]
    HUB["hub-agent CoA"]
  end
  P --> APIJS
  I --> APIJS
  CC --> HL
  APIJS --> PH
  APIJS --> CH
  PH --> PS
  PH --> AG
  PS --> RP
  AG --> RP
  RP --> FR
  FL --> RSC
  FL --> HTML
  FL --> NC
  HTML --> NAS
  RSC --> NAS
  NC --> NAS
  NAS --> FR
  OB --> RP
  OB --> HUB
  HUB --> NAS
```

### Seams and types

| Seam | Package | Types / funcs | Contract |
| :--- | :--- | :--- | :--- |
| Portal packages | `portal.Handler.ListPackages` | returns `hotspot_dns_name`, `hotspot_login_base_url`, `hotspot_login_hosts` | Gate allowlists NAS hosts |
| Intent create | `payments.CreateIntentRequest` | `MacAddress`, `ClientIP`, `LinkLogin`, `Dst`, `Fulfillment` | Persist MAC; sanitize `link_login` via `AllowedHotspotLogin` |
| Intent poll | `payments.IntentView` | `HotspotLogin *HotspotLogin` **currently unused on GET** | Finish line: embed once when fulfilled |
| Reveal | `radiuswriter.RevealCredentials` → `RevealResult` | `Username`, `Password`, `Already` | `GET /v1/portal/entitlements/{id}/hotspot_login` + `X-Handoff-Token` or `X-Proof-Code` |
| NAS handoff builder | `buildHotspotConnectHref` | query username/password/dst | Only after `allowedHotspotLogin` |
| HTML directory | `fleet.HotspotHTML(portalBase, slug, file)` | four files | Served by API; fetched by `.rsc` |
| Bootstrap | `fleet.BootstrapParams` / `RenderRSC` | `NasIdentifier`, `PortalHost`, `RadiusSecret`, … | v8.6 captive |
| Phase B | `NetworkConfigRequest` | `Services.Hotspot`, `WiFi.SSID` | Ports/SSID; must not fight Phase A RADIUS |
| RFC 8908 | `portal.CaptiveHandler` | `CaptiveSession`, `PGSessions.ByMAC`/`ByIP` | `application/captive-portal+json` |
| Provision | `ProcessProvision` | outbox `event_type=provision` | Idempotent radcheck/radreply/bindings |
| CoA | `outbox.handleCoA` | hub `SendCoA` port **3799** | Disconnect/upgrade; secret from env or SQL nas |
| Redeem | `agents.RedeemResult` | `Ready`, `Username`, `Password` | Auto-login **only if Ready** |
| Restore | `portal.Handler.Restore` | hashed token | Re-bind MAC; may return PAP |

### Portal HTTP (finish line — do not invent)

Keep paths from OpenAPI / `main.go`. Restore the two missing ones.

| Method | Path | Notes |
| :--- | :--- | :--- |
| GET | `/hotspot/{slug}/{file}` | `login.html` \| `connect.html` \| `alogin.html` \| `error.html` |
| GET | `/v1/captive/{routerSlug}` | RFC 8908; `?mac=` optional, ByIP fallback |
| GET | `/v1/portal/{routerSlug}/packages` | |
| GET | `/v1/portal/{routerSlug}/payment-methods` | |
| POST | `/v1/portal/intents` | |
| GET | `/v1/portal/intents/{intentId}` | |
| POST | `/v1/portal/intents/{intentId}/confirm` | |
| POST | `/v1/portal/intents/{intentId}/grace` | |
| POST | `/v1/portal/restore` | |
| POST | `/v1/portal/redeem` | |
| GET | `/v1/portal/entitlements/{id}/hotspot_login` | once-only PAP |

HLD `hotspot_login` object (target; today only username/password are returned):

```json
{
  "username": "e_aaaaaaabbbbccccddddeeeeeeeeeeeee",
  "password": "<one-time-reveal>",
  "login_url": "http://10.10.0.1/login",
  "login_method": "http_pap_form",
  "dst": "http://connectivitycheck.gstatic.com/generate_204"
}
```

**Note:** `LoginUsername` **strips UUID hyphens**. Do not document HLD’s hyphenated example as on-the-wire.

### Data model (relevant columns)

Already in `docs/design/2026-08-03-syntropy-data-model.md` / live migrations:

- `routers.nas_identifier` UNIQUE, `portal_slug`, `hotspot_login_base_url`, `hotspot_dns_name`
- `payment_intents.mac_address`, `client_ip`, `handoff_token_hash`, `fulfillment`
- `entitlements.id` (identity), `radius_username`, `status`, `credentials_delivered_at`, `expires_at`, `bytes_limit`, `bytes_used`
- `session_bindings(entitlement_id, nas_identifier, radius_username, wg_coa_target_ip, mac_address)`
- FreeRADIUS: `radcheck`, `radreply`, `radacct`, `radpostauth`, `nas`

**Migration:** none required for v8.6 if WT payment MAC INSERT already matches schema. Confirm `macaddr` column exists in the running DB (it does in current migrations). No backfill required for DoD; old intents without MAC wait for acctsync.

---

## Proposed Design

### Packet path (normative)

```text
Phone associates Wi-Fi (OPEN guest SSID on HOTSPOT bridge)
        │
        ▼
DHCP from hotspot bridge  →  IP 10.10.0.x , gateway 10.10.0.1 , DNS 10.10.0.1
        │
        ▼
DNS for probe host → resolved via router (not public DNS)
        │
        ▼
HTTP GET to probe host → MikroTik Hotspot intercepts (unauthenticated)
        │
        ▼
Router serves hotspot/login.html  (HTTP splash, WISPr, no-JS Continue)
        │
        ▼
login.html meta-refresh + JS → Gate /p/{slug}?mac=&ip=&link-login=&dst=
        │
        ▼
Gate: packages / voucher / PSP (walled garden)
        │
        ▼
Payment webhook or redeem → outbox provision → radcheck Cleartext-Password
        │
        ▼
Gate navigates to http://{nas}/connect.html?username=&password=&dst=
        │
        ▼
connect.html same-origin POST PAP to $(link-login-only) → Access-Request
        │
        ▼
Access-Accept (Session-Timeout, Mikrotik-Rate-Limit, caps)
        │
        ▼
alogin.html → generate_204 or dst → CNA success → /ip hotspot active
```

Every box is a testable assertion. If any is false, “nothing happens” when the user connects.

### Operator onboarding (Phase A / B)

```mermaid
sequenceDiagram
  participant Op as Operator
  participant Admin as Pulse admin
  participant API as Core API
  participant NAS as MikroTik
  participant Hub as hub-agent
  Op->>Admin: Details (name, slug, dns-name, WAN)
  Admin->>API: PATCH router + issue bootstrap
  API-->>Admin: fetch URL + paste-one-liner
  Op->>NAS: /tool fetch + /import v8.6 .rsc
  NAS->>NAS: WAN DHCP, DNS, WG, RADIUS, HS, garden, HTML
  NAS->>Hub: WireGuard handshake
  Admin->>API: wait setup-state online
  Op->>Admin: Phase B ports + SSID + Apply
  Admin->>API: POST /v1/routers/{id}/network-config
  API->>Hub: RouterOS API ops over WG
  Hub->>NAS: bridge ports, wifi, anti-share
```

**Phase A (v8.6 `RenderRSC`) must emit:**

1. WAN DHCP on `ether1` (or configured), DNS **before** WG peer add, wait `status=bound`.
2. `wg-syntropy`, hub peer `persistent-keepalive=25s`, mgmt route.
3. Firewall: drop invalid; est/rel accept; WG/CoA 3799 in; mgmt 22/8291/8728 from WG + `192.168.88.0/24`; **HS input UDP/TCP 53, UDP 67, TCP 80/443**; WAN new drop; **forward `hotspot=auth` + deny unauth HS→WAN**; NAT masquerade. **No** `syntropy-fwd-lan-wan` accept-all.
4. `/system identity set name=<nas_identifier>` **early enough that a later error cannot skip it**, still idempotent at end.
5. `/radius add address=<SYNTROPY_RADIUS_HOST> secret=… service=hotspot,login,ppp timeout=5s authentication-port=1812 accounting-port=1813` wrapped in `:do { } on-error={ :log error … }`. **Never `nas-id=`**. Optional `src-address` only if `RadiusOverWG`.
6. `/radius incoming set accept=yes port=3799`.
7. Hotspot DNS static: `dns-name` + `login.hotspot` + `hotspot.local` → gateway.
8. Profile `syntropy-profile`: `use-radius=yes`, `login-by=http-pap,cookie,mac-cookie` (**no http-chap**), `html-directory=hotspot`, `hotspot-address`, `dns-name`, accounting on.
9. Server `hs-syntropy` on `bridge-syntropy-hs`, pool `hs-pool`, `idle-timeout=5m`. No `comment=` on `/ip hotspot add` (ROS 7 “bad parameter”).
10. DHCP network: `dns-server=<gateway>`, domain=dns-name.
11. DHCP Option 114 when PortalHost is a public URL: `'https://<host>/v1/captive/<slug>'` (http for bare IP).
12. Bridge ports ether2–5 (never WAN) + open guest SSID.
13. Walled garden = `CanonicalWalledGarden` (Gate, API, PSPs) + HS self IP. **No probe hosts.**
14. `/tool fetch` four HTML files from `https://<portal>/hotspot/<slug>/<file>` `check-certificate=no`; inline no-JS fallback for `login.html` **without chap vars**.
15. `syntropy-1dev` `keepalive-timeout=none`.
16. Keep v9.0 hygiene: Ethernet mgmt members, DNS-before-WG, `on-error={}` around non-fatal steps.

**Phase B** (`network_config.go` + admin dialog): port picker, optional custom subnet, anti-sharing, SSID. Must **not** delete RADIUS/garden/HTML. If Hotspot is enabled on a router that lost it (Open Gateway accident), Phase B or a “repair captive” action must re-add RADIUS + garden + fetch HTML — otherwise G-05 remains.

**APs (Grandstream GWN7663ELR et al.):** bridge/AP mode, portal **OFF**, DHCP **OFF**, uplink to ether2–5. Documented in `docs/research/2026-08-09-captive-portal-grandstream-ap.md`.

### Gate + money + provision

Unchanged saga (ADR-0005):

1. `POST /v1/portal/intents` freezes package snapshot (kobo, duration, rate, data).
2. PSP hosted checkout; return URL is Gate intent page with mac/link-login/dst.
3. Webhook HMAC → outbox `verify_and_fulfill` → `MarkPaid` (amount invariant) → entitlement `pending_fulfillment` + outbox `provision`.
4. Worker `ProcessProvision` writes RADIUS SQL, `session_bindings`, `entitlements.status=active`.
5. Gate `confirmIntent` / poll → `GET hotspot_login` once → `CredentialsCard` → `connect.html`.

Voucher: `POST /v1/portal/redeem` → sync `ProcessProvision` when provisioner attached → `ready=true` → same card.

Grace: `POST …/grace` rate-limited per MAC/IP/phone; short Session-Timeout; revoked on paid fulfill (`MarkPaid` CoA disconnects grace ents).

### Last mile PAP (finish-line behavior = working-tree Gate/HTML)

Do **not** POST from `https://gate` to `http://nas/login`.

```text
buildHotspotConnectHref → http://login.hotspot/connect.html?username=e_…&password=…&dst=http://connectivitycheck.gstatic.com/generate_204
connect.html onload synConnect() → POST $(link-login-only) username/password/dst
```

FreeRADIUS authorize must see `sql` **before** modules that need `Cleartext-Password` (entrypoint already injects `-sql` then `-expiration` so final order is sql → expiration). PAP User-Password compared to `Cleartext-Password`. `NAS-Identifier` check item matches `/system identity`.

### Mid-session

| Event | Mechanism |
| :--- | :--- |
| Accounting | NAS interim 1–2 m; `radacct`; `acctsync.Sync` |
| Data-cap | `acctsync.QuotaExhausted` → outbox disconnect; wipe radcheck (re-login must fail) |
| Time expiry | `Expiration` check item + `Session-Timeout` on NAS; worker sweep `coa_disconnect` reason `time_expired`; **keep radcheck** so Expiration still rejects |
| Upgrade/revoke | CoA/DM UDP 3799 from hub-agent to NAS WG IP |
| Idle | `keepalive-timeout=none` on `syntropy-1dev`; do not drop idle hosts while Session-Timeout remains |
| Ghosts | `acctsync.PurgeGhosts` hourly; `CloseStale` ~4 m |

### RFC 8908 / 8910

- Discovery: DHCPv4 Option 114 → `GET /v1/captive/{slug}` (walled garden already allows Gate/API host).
- Media type **exactly** `application/captive-portal+json` (`CaptiveMediaType`).
- `Cache-Control: no-store`; SHA-256 ETag; 304 on `If-None-Match`.
- Identity: `?mac=` normalized (`normalizeMAC`). Option 114 probes without mac: `ByIP` via `radacct.framedipaddress` (already coded).
- `captive:false` only when binding exists, status `active|grace`, unexpired, quota remaining.
- Gate uses the document as a **banner only** — never to block buy/redeem (`page.tsx` comment).

---

## End-to-end sequence diagrams

### (a) CNA splash

```mermaid
sequenceDiagram
  participant P as Phone OS
  participant N as MikroTik Hotspot
  participant G as Gate (Next.js)
  participant A as Core API
  P->>N: Associate open SSID
  N->>P: DHCP 10.10.0.x gw+dns 10.10.0.1
  P->>N: HTTP GET captive.apple.com / generate_204
  Note over N: Probe hosts NOT in walled garden
  N-->>P: HTTP login.html (WISPr + no-JS Continue)
  P->>G: GET /p/{slug}?mac&ip&link-login&dst
  G->>A: GET /v1/portal/{slug}/packages
  A-->>G: items + hotspot_login_hosts
  G->>A: GET /v1/captive/{slug}?mac=
  A-->>G: captive true|false (banner)
```

### (b) Paid plan

```mermaid
sequenceDiagram
  participant P as Phone
  participant G as Gate
  participant A as Core API
  participant W as Outbox worker
  participant FR as FreeRADIUS
  participant N as NAS
  participant PSP as PSP
  P->>G: Buy package (phone 11 digits)
  G->>A: POST /v1/portal/intents (mac, link_login, dst)
  A-->>G: checkout_url + handoff_token
  G->>PSP: Hosted checkout (minutes)
  PSP->>A: webhook → outbox verify_and_fulfill
  W->>A: MarkPaid + provision
  W->>FR: radcheck Cleartext-Password, radreply, session_bindings.mac
  G->>A: GET intent + GET hotspot_login (X-Handoff-Token)
  A-->>G: username e_* + password once
  G->>N: GET /connect.html?username&password&dst
  N->>FR: Access-Request PAP
  FR-->>N: Access-Accept Session-Timeout Rate-Limit
  N-->>P: alogin.html → generate_204
```

### (c) Voucher

```mermaid
sequenceDiagram
  participant P as Phone
  participant G as Gate
  participant A as Core API
  participant FR as FreeRADIUS
  participant N as NAS
  P->>G: Enter voucher
  G->>A: POST /v1/portal/redeem {code, slug, mac}
  A->>A: RedeemVoucher + ProcessProvision (inline)
  A->>FR: radcheck password = grouped voucher code
  A->>A: bindSessionMAC
  A-->>G: ready=true username password
  G->>N: connect.html PAP POST
  N->>FR: Access-Request
  FR-->>N: Access-Accept
```

If `ProcessProvision` fails, `ready=false`; Gate polls `hotspot_login` with `X-Proof-Code` up to ~18 s, then shows retry copy.

### (d) Restore / returning device

```mermaid
sequenceDiagram
  participant P as Phone
  participant G as Gate
  participant A as Core API
  participant N as NAS
  participant FR as FreeRADIUS
  P->>G: /p/{slug}?mac= (new randomized MAC)
  G->>G: readRestoreToken(slug)
  G->>A: POST /v1/portal/restore {token, mac}
  A->>A: Redeem hashed token, bind MAC
  A-->>G: hotspot_login username/password
  G->>N: connect.html PAP
  N->>FR: Access-Request (same e_* user)
  FR-->>N: Accept if unexpired and quota left
  Note over G,A: RFC 8908 captive:false if MAC already bound (cookie/mac-cookie may skip splash)
```

### (e) Expiry / CoA

```mermaid
sequenceDiagram
  participant W as Worker
  participant PG as Postgres
  participant H as hub-agent
  participant N as NAS
  participant FR as FreeRADIUS
  W->>PG: sweepExpiredEntitlements (active/grace AND expires_at <= now)
  W->>PG: status=expired; outbox coa_disconnect reason=time_expired
  W->>H: SendCoA target=WG IP port=3799 username=e_* 
  H->>N: Disconnect-Request over WG
  N-->>H: ACK
  N->>P: session drop
  Note over FR: radcheck Expiration kept (time_expired); wipe only on revoke/data_exhaust
  P->>N: Re-login PAP
  N->>FR: Access-Request
  FR-->>N: Access-Reject
```

Data-cap path is the same with `reason=data_exhausted` and radcheck **deleted** before DM.

---

## API / Interface Changes

No new public resources. Finish line **restores and completes** existing contracts.

| Change | Before (WT 2026-08-26) | After |
| :--- | :--- | :--- |
| `GET /hotspot/{slug}/{file}` | Unregistered (HEAD: login.html only) | Four files via `ServeHotspotFile` |
| `GET /v1/captive/{slug}` | Unregistered in WT | `CaptiveHandler.State` |
| Reveal 409 | 404 `ENT_NOT_FOUND` while pending | `PROVISION_PENDING` when entitlement exists but radcheck missing |
| Reveal body | `{username,password}` | Add optional `login_url`, `login_method=http_pap_form` (non-breaking) |
| `GET intent` embed | entitlement_id only | Optional `hotspot_login` once (HLD §9.1.7) — may be a follow-up PR |
| Bootstrap banner | v9.0 Open Gateway | v8.6 captive |
| OpenAPI | Captive + hotspot files already described in HLD | Keep YAML in sync in the same PR as `main.go` |

Chi registration sketch (finish line):

```go
r.Get("/hotspot/{slug}/{file}", fleet.ServeHotspotFile(cfg.PublicPortalBase))
// backward compatible:
r.Get("/hotspot/{slug}/login.html", fleet.ServeHotspotLogin(cfg.PublicPortalBase))

captiveH := portal.NewCaptiveHandler(fleetSvc, pkgSvc, portal.NewPGSessions(pool), cfg.PublicPortalBase)
r.Get("/captive/{routerSlug}", captiveH.State) // mounted under /v1
```

`NormalizePortalBase`: raw IP → `http://` so CNA can load Gate on bare-IP labs.

---

## Data Model Changes

**No schema change required for DoD** if current migrations already have:

- `payment_intents.mac_address macaddr`
- `session_bindings.mac_address macaddr`

Working-tree `CreateIntent` and `ProcessProvision` already use them. Finish-line behavior:

1. Checkout persists MAC.
2. Provision copies MAC onto `session_bindings` (`COALESCE` so acctsync/voucher bind cannot clobber with null).
3. RFC 8908 `ByMAC` can return `captive:false` immediately after pay.

Optional later: persist `link_login` / `dst` on the intent (today they live only in the PSP return URL). Not required.

---

## Alternatives Considered

### A1. Keep CHAP with a post-checkout challenge refresh

Refresh `$(chap-id)` by reloading NAS `login.html` after PSP return, then hash.

- **Pros:** Stock MikroTik examples use CHAP; password not on the wire in the clear inside the hotspot network.
- **Cons:** CNA may not reload login.html; challenge still races; FreeRADIUS SQL is `Cleartext-Password` + PAP; mixed content remains if POST originates on Gate. **Rejected.** Production RC-1 is this class of bug.

### A2. HTTPS Gate POST / fetch to HTTP `/login` with a “mixed content” workaround

Top-level GET navigation to `http://nas/login?username=&password=` (HEAD partial workaround).

- **Pros:** No extra NAS file.
- **Cons:** CNA popup/`popup=` path; credentials in NAS logs; still mixed if implemented as XHR; `alogin` `window.open` blocked. Working tree already moved to `connect.html`. **Rejected as primary.** Query-string PAP on **NAS origin** is the accepted compromise.

### A3. Ship Open Gateway v9.0 as default; captive later

- **Pros:** Simpler bootstrap; useful as a connectivity lab profile.
- **Cons:** Zero revenue, no Gate, contradicts PRD FR-NET-01 / FR-UI-05 / ADR-0004. **Rejected as default.** May exist later as `BootstrapModeOpenInternet` behind an explicit admin flag.

### A4. MAC-auth-only after first login (no PAP reconnect)

- **Pros:** Seamless return.
- **Cons:** Randomized MAC; ADR-0006 forbids MAC as identity. Cookie/mac-cookie may assist **same** MAC; restore token is the real path. **Not Phase 1 primary.**

### A5. Cloud-side HTTP intercept (no MikroTik Hotspot)

- **Pros:** Uniform HTML.
- **Cons:** Requires in-path cloud or GRE; CGNAT; out of Phase 1. **Rejected.**

**Chosen:** HTTP splash on NAS + same-origin PAP `connect.html` + entitlement username + public RADIUS Auth/Acct + WG CoA.

---

## Key Decisions

| ID | Decision | Rationale |
| :--- | :--- | :--- |
| KD-CP-1 | Hybrid AAA: public 1812/1813, CoA 3799 over WG | ADR-0004; CGNAT NAS cannot accept inbound CoA |
| KD-CP-2 | Catch-all `0.0.0.0/0` client + `NAS-Identifier ==` check item | Shared CGNAT egress; isolation is identity, not source IP |
| KD-CP-3 | `read_clients = no`; packet path is `clients.conf` | SQL nas empty at FreeRADIUS start; duplicate catch-all fights BlastRADIUS flags |
| KD-CP-4 | Entitlement UUID username `e_<compact-uuid>` | ADR-0006; survives MAC randomization |
| KD-CP-5 | Money int64 kobo + outbox provision | ADR-0005; webhook at-least-once |
| KD-CP-6 | HTTP splash; never JS-only; WISPr comment + `<a href>` + delayed meta-refresh | Old CNAs / feature phones |
| KD-CP-7 | **Do not** walled-garden OS probe hosts | Discovery *is* intercept of those probes |
| KD-CP-8 | PAP-only `login-by=http-pap,cookie,mac-cookie` | Pairs with `Cleartext-Password`; kills RC-1 |
| KD-CP-9 | Post-pay handoff = top-level nav to NAS `connect.html`, same-origin POST | Kills RC-2 mixed content |
| KD-CP-10 | No `nas-id=` on `/radius add`; set `/system identity` | Kills RC-3; identity is the NAS-Identifier |
| KD-CP-11 | Open guest SSID; management WPA2/OOB separate | CNA requires open (or HS-interceptable) guest LAN |
| KD-CP-12 | DHCP DNS = hotspot gateway | Probes must hit the NAS, not 8.8.8.8 |
| KD-CP-13 | `keepalive-timeout=none` on `syntropy-1dev` | Idle ≠ expired |
| KD-CP-14 | `require_message_authenticator = no` until field firmware proven | RC-4d; PAP still authenticates |
| KD-CP-15 | Once-only password reveal (`credentials_delivered_at`) | XSS/log leakage bounded |
| KD-CP-16 | **v8.6 captive is the default `full` bootstrap; v9.0 Open Gateway is not** | Product is paid Hotspot, not DHCP+NAT |
| KD-CP-17 | Split the working tree: last-mile PAP first, Open Gateway never in that PR | Merging as-is ships free internet |
| KD-CP-18 | Credentials in `connect.html` query are accepted for DoD | HTTP LAN; short-lived entitlement secret; P2 to POST-body |
| KD-CP-19 | RFC 8908 additive; login.html remains the compatibility path | HLD §9.17 |
| KD-CP-20 | APs are L2 only (portal/DHCP off) | Otherwise clients never hit MikroTik HS |
| KD-CP-21 | Default dst after Accept = Android `generate_204`, not Gate | CNA must see success, not walled garden |
| KD-CP-22 | `popup=` omitted on login POST | CNA blocks `window.open` and bounces to Gate |
| KD-CP-23 | Go API is the only façade | Next.js must not grow RADIUS or RouterOS clients |

---

## Security & Privacy Considerations

| Threat | Severity | Mitigation |
| :--- | :--- | :--- |
| PAP over HTTP on guest LAN (sniff password) | Medium | Guest is already an open SSID; password is a random 16-char (pay) or voucher code; Session-Timeout bounds abuse; NAS-Identifier binds user to one router |
| Credentials in `connect.html` query (history, Referer, `/tool sniffer`) | Medium | Same as PAP; do not log query strings in Gate (Gate never sees them); P2: POST from Gate-built auto-form **on NAS origin** without query |
| Mixed-content credential theft / silent fail | High (was RC-2) | Do not POST from HTTPS Gate to HTTP NAS |
| Stale CHAP as “encryption” | High (was RC-1) | Do not CHAP-hash against Cleartext-Password |
| Open redirect via `?link-login=` / `?dst=` | High | `allowedHotspotLogin` + `decodeDestination`; extra hosts only the router’s dns-name |
| `*.wifi` wildcard allowlist | High | `.wifi` is a public gTLD — never wildcard |
| Stolen `e_*` password used on another org NAS | Medium | `NAS-Identifier ==` check item |
| RADIUS secret mismatch / `testing123` | Critical | Entrypoint substitutes `SYNTROPY_RADIUS_SECRET`; tests forbid `testing123` |
| BlastRADIUS / missing Message-Authenticator | Medium | Document firmware floor; currently `require_message_authenticator=no` so field PAP works |
| Probe-host walled garden | High (UX = “no portal”) | Canonical list omits them |
| Reveal replay | Medium | Once-only + hashed handoff; rate limit 20/min |
| Webhook replay double grant | High | Idempotent `MarkPaid` / payment unique tx id |
| CoA from internet | High | UDP 3799 only on WG interface; hub-agent not public |
| hub-agent :8090 exposure | High | Host firewall; token; `INSECURE_LAB=0` |
| XSS steal of revealed password | High | CSP on Gate; once-only; immediate navigation to NAS |
| NDPA / phone | Medium | 11-digit NG phone on intent; restore hashed; portal rate limits |
| Operator `.rsc` secrets | High | `IncludeSecrets` once; rotate regenerates WG keys; RADIUS secret re-exportable (org-scoped) |

**PAP on HTTP LAN** is an explicit accepted risk for Phase 1 Hotspot. Do not “fix” it by re-enabling CHAP.

---

## Observability

### Logs

| Source | What to grep |
| :--- | :--- |
| `syntropy-radius` | `Ready to process`, `unknown client`, `Errors reading`, Access-Accept/Reject |
| `syntropy-core` | `component=api` provision errors; `EnsurePlatformNAS` boot |
| Worker | `entitlement expiry sweep`, `coa send`, `outbox claim` |
| Router | `/log print where message~"SYNTROPY"`; RADIUS debug during one login |

### Metrics / alerts (finish line P1)

| Signal | Alert |
| :--- | :--- |
| `outbox.status='dead'` count > 0 | page on-call |
| Intents `fulfillment_pending` age > 10 min | ticket |
| `radpostauth` Reject ratio by `NAS-Identifier` | page if > 20% over 5 min with volume |
| FreeRADIUS container unhealthy | page |
| WG handshake stale | existing fleet status |

HEAD/WT do **not** yet page these (G-14, G-15).

### Field debug (copy-paste)

Router:

```text
/system identity print
/radius print detail
/ip hotspot print
/ip hotspot profile print
/ip hotspot host print
/ip hotspot active print
/ip hotspot walled-garden print
/interface bridge port print where bridge=bridge-syntropy-hs
/ip dhcp-server network print
/file print where name~"hotspot"
/ping 1.1.1.1
/log print follow
```

VPS:

```bash
docker ps --format 'table {{.Names}}\t{{.Status}}\t{{.Image}}'
docker logs syntropy-radius 2>&1 | grep -E 'Ready to process|unknown client|Errors reading'
ss -ulnp | grep 1812
```

SQL:

```sql
SELECT nasname, shortname FROM nas;
SELECT status, count(*) FROM entitlements GROUP BY 1;
SELECT username, attribute FROM radcheck WHERE attribute = 'Cleartext-Password' LIMIT 5;
SELECT username, reply FROM radpostauth ORDER BY id DESC LIMIT 10;
```

---

## Rollout Plan

1. **Do not deploy the mixed working tree as-is.** That enables Open Gateway on next bootstrap.
2. **PR sequence below**; each PR mergeable and reversible.
3. **Staging VPS** with a lab hAP: golden path Android + iOS.
4. **Production:** deploy API/web/radius images first (PAP + NAS seed + clients.conf) **before** telling operators to re-import `.rsc`. Old routers still have Hotspot; new PAP HTML can be `/tool fetch`ed even before full re-import.
5. **Router wave:** re-import v8.6 (`rotate=false` unless keys must change). Fetch four HTML files. Set `keepalive-timeout=none`. Confirm `login-by` has no `http-chap`. Remove leftover `cna-*` walled-garden rows.
6. **Feature flags:** none required for PAP (behavior is the only correct last mile). Optional: `BootstrapMode` open-internet lab flag default **off**.
7. **Rollback:**
   - App: previous `:production` images.
   - RADIUS secret: **do not rotate** during rollback.
   - Router: keep v8.6 HTML even if API rolls back, as long as PAP is accepted; rolling back to CHAP Gate without CHAP `login-by` is safe (PAP still works). Rolling back Gate to CHAP **with** PAP profile re-breaks RC-1 — don’t.
8. **Kill switch:** none for splash. To pause paid access, disable packages / PSPs in admin — do not “open the garden.”

---

## Failure modes (research + audit) — current-code status

Status key: **fixed-in-WT** (code present, may be uncommitted), **HEAD-broken**, **remaining**, **regressed-in-WT**.

| # | Failure | Symptom | Status |
| :--- | :--- | :--- | :--- |
| 1 | Client on management SSID | No intercept | Remaining (ops): join guest SSID; document in golden path |
| 2 | HS bridge has no ports | No hosts | Phase A attaches ether2–5; Phase B picker; remaining if operator unchecks all |
| 3 | Hotspot missing/disabled | Free internet | **HEAD** installs HS; **WT v9.0 removes it (regressed)** |
| 4 | Forward accept-all from HS | Free internet with HS | **HEAD** `hotspot=auth`; **WT v9.0 `fwd-lan-wan` (regressed)** |
| 5 | `nas.nasname` = NAS-Identifier | Secret mismatch | **fixed-in-WT** catch-all + NAS-Identifier check item |
| 6 | Lab `testing123` catch-all | Steals packets | **fixed-in-WT** `@RADIUS_SECRET@`; tests |
| 7 | Stock/missing `login.html` | Wrong page | HTML generator exists; **unwired fetch in WT** |
| 8 | HTTPS self-signed Gate | CNA abort | `NormalizePortalBase` HTTP for raw IP |
| 9 | Garden missing Gate/PSP | Pay broken | Canonical list exists; **not applied in WT RenderRSC** |
| 10 | DNS not router | Probe bypass | **HEAD ok; WT v9.0 public DNS (regressed)** |
| 11 | WAN iface wrong | No uplink | Details step WAN field |
| 12 | Probe hosts in garden | No splash | **HEAD broken; WT CanonicalWalledGarden fixed but unused** |
| 13 | HTTPS→HTTP `/login` POST | Silent fail | **fixed-in-WT** `connect.html` nav |
| 14 | JS-only redirect | Blank CNA | **fixed-in-WT** `HotspotLoginHTML` no-JS + meta |
| RC-1 | Stale CHAP | Reject after pay | **fixed-in-WT** PAP-only |
| RC-2 | Mixed content | No POST | **fixed-in-WT** |
| RC-3 | `nas-id=` abort | Fresh import dead | **partial:** v9.0 removed RADIUS add entirely (overfix). v8.6 must add RADIUS **without** `nas-id=` |
| RC-4a | Empty SQL nas | CoA no-op | **fixed-in-WT** `EnsurePlatformNAS` |
| RC-4b | keepalive 2 m | Idle kick | **fixed-in-WT** `none` |
| RC-4c | Probe garden | No CNA | see #12 |
| RC-4d | Message-Authenticator yes | All drops | **fixed-in-WT** `= no` |
| Design | MAC unbound until login | RFC 8908 captive | **partial WT** persist intent MAC; route unwired |

---

## Test strategy

| Layer | Where | Must prove |
| :--- | :--- | :--- |
| TS unit | `apps/web/src/lib/hotspot-login.test.ts` | allowlist, PAP-only, connect href, dst sanitization, CNA default |
| TS unit | `apps/web/src/lib/captive.test.ts` | RFC 8908 URL shape |
| Go unit | `fleet/hotspot_login_test.go` | HTML branding, WISPr, no chap, four files, 404 on evil.html |
| Go unit | `fleet/rsc_test.go` | **v8.6** contains hotspot, PAP, identity, no `nas-id=`, no probe hosts, DNS=gateway, no `fwd-lan-wan` |
| Go unit | `fleet/nas_test.go` | catch-all constants; empty secret noop |
| Go unit | `radiuswriter/pap_contract_test.go` | `e_` username, Session-Timeout + rate, MAC bind |
| Go unit | `portal/captive_test.go` | media type, ETag 304, mac normalize, ByIP |
| Go unit | `payments/helpers_test.go` | AllowedHotspotLogin, return URL dst |
| RADIUS | `make test-radius` | clients.conf, sql `read_clients=no`, image pin, query patch |
| Contract | **add** `radtest` against compose (G-20) | voucher seed → redeem → Access-Accept |
| Field | Golden path | Android CNA + iOS CNA + (optional) feature phone no-JS |

Phone matrix (acceptance):

| Device | Expect |
| :--- | :--- |
| Android CNA | Splash → Gate → connect.html → generate_204 closes sheet |
| iOS CNA | Splash → Gate → connect.html → hotspot-detect or generate_204 |
| Android Chrome (outside CNA) | Opening `http://10.10.0.1` shows splash if unauth |
| JS disabled | Continue `<a href>` still reaches Gate |

---

## Open Questions

| ID | Question | Default if unanswered |
| :--- | :--- | :--- |
| OQ-1 | Keep RADIUS-down emergency 10 m trial (`syn-radius-watch`) in v8.6? | **Omit** on v8.6 (fail closed: no free window). Revisit if field RADIUS blips are common. |
| OQ-2 | Minimum RouterOS version for Message-Authenticator? | Stay `require_message_authenticator=no`; document “7.10+ recommended” |
| OQ-3 | Open Gateway as named lab mode? | Not in DoD. Only if product asks, `mode=open_gateway` explicit. |
| OQ-4 | Embed `hotspot_login` on `GET intent` in the same PR as reveal 409? | Split: 409 in P0/P1; embed is P2 |
| OQ-5 | POST-body credentials to `connect.html` vs query string | P2 after golden path is green |
| OQ-6 | Should Phase B be able to **repair** a v9.0 router without full re-bootstrap? | **Yes** if any production NAS imported WT v9.0; otherwise v8.6 re-import is enough |

---

## References

| Doc | Role |
| :--- | :--- |
| `docs/research/2026-08-09-captive-portal-end-to-end.md` | v8.5 packet path + failure table |
| `docs/research/2026-08-09-captive-portal-grandstream-ap.md` | AP L2-only |
| `docs/audits/2026-08-24-no-internet-after-payment-audit.md` | RC-1…RC-4 |
| `docs/ops/2026-08-24-fresh-vps-captive.md` | Field last mile |
| `docs/design/2026-08-07-router-setup-system.md` | Phase A/B wizard |
| `docs/design/2026-08-03-syntropy-hld-interface-spec.md` | IF-portal, IF-BROWSER-CAPPORT, hotspot_login |
| `docs/design/lld/2026-08-03-syntropy-lld-critical-modules.md` | Module 7 reveal algorithm |
| `docs/design/2026-08-03-syntropy-data-model.md` | Schema |
| `docs/adr/0004-radius-first-hybrid-aaa.md` | Hybrid AAA |
| `docs/adr/0005-money-kobo-outbox.md` | Kobo + outbox |
| `docs/adr/0006-entitlement-identity.md` | `e_*` identity |
| `docs/prd/2026-08-03-syntropy-prd.md` | CJ-1… captive journeys |
| `docs/domain/2026-08-03-syntropy-domain-model.md` | HotspotLogin language |
| `docs/api/README.md` | Portal codes, reveal |
| `docs/2026-08-01-syntropy-system-redesign.md` | Walled garden, grace clocks |
| RFC 8908 / RFC 8910 | Captive portal API + DHCP Option 114 |

**Code anchors (working tree):**

- Gate: `apps/web/src/lib/hotspot-login.ts`, `credentials-card.tsx`, `app/(portal)/p/[slug]/page.tsx`, `intent/[intentId]/page.tsx`
- HTML: `services/api/internal/fleet/hotspot_login.go`
- Bootstrap: `services/api/internal/fleet/rsc.go` (v9.0 — **not** finish line)
- Phase B: `network_config.go`, `rosops.go`, `tether.go`, `setup.go`
- Portal: `internal/portal/handler.go`, `captive.go`
- AAA write: `internal/radiuswriter/provision.go`, `username.go`, `attrs.go`
- Money: `internal/payments/service.go`, `helpers.go`
- Redeem: `internal/agents/service.go` `RedeemVoucher`
- Worker: `internal/outbox/worker.go`
- Routes: `services/api/cmd/api/main.go`
- RADIUS: `deploy/radius/*`
- Admin: `router-bootstrap-dialog.tsx`, `network-panel.tsx`

---

## Risks

| Risk | Severity | Mitigation |
| :--- | :--- | :--- |
| Merge WT as one commit → production Open Gateway | **Critical** | PR-CP-1 split (KD-CP-17) |
| Operators import v8.4 after PAP Gate ships | High | Fetch new HTML without full re-import; still need `login-by` without chap and no probe garden — prefer v8.6 re-import |
| `SYNTROPY_RADIUS_SECRET` drift vs NAS | Critical | Ops doc; never rotate casually |
| CNA OEM variance (Xiaomi/Huawei) | Medium | generate_204 dst + no-JS splash; field matrix |
| Option 114 without garden | Low | Same host as Gate already garden-listed |
| Phase B overwriting v8.6 RADIUS | High | Phase B must be additive; regression test |
| Once-only reveal + CNA reload | Medium | Restore token + voucher proof path; sessionStorage auto-login guard |

---

## PR Plan

Incremental, independently reviewable. Accounts for the **large mixed working tree**: first land last-mile fixes **without** Open Gateway; then restore v8.6 captive bootstrap; then wire routes; then Phase B completeness; then observability and smoke.

### PR-CP-1 — Land in-flight last-mile PAP + RADIUS infra (no Open Gateway)

- **Title:** `fix(captive): PAP connect.html last mile + RADIUS catch-all (no bootstrap behavior change)`
- **Files/components:** `apps/web/src/lib/hotspot-login.ts`, `hotspot-login.test.ts`, `credentials-card.tsx`, portal pages; `fleet/hotspot_login.go` + tests; `network_config.go` PAP `login-by`; `rosops.go` / `tether.go` keepalive none; `radiuswriter/provision.go` (MAC, re-provision); `pap_contract_test.go`; `payments/service.go` + `helpers.go`; `portal/captive.go` ByIP; `fleet/service.go` `EnsurePlatformNAS`; `nas_test.go`; `cmd/api/main.go` **only EnsurePlatformNAS**; `deploy/radius/**`; compose env required keys; Makefile `test-radius`; **exclude** `rsc.go` / `rsc_test.go` Open Gateway and **exclude** deletion of captive HTTP routes
- **Depends on:** none
- **Description:** Fixes RC-1/RC-2/RC-4a/b/d in application and RADIUS containers. HEAD v8.4 `.rsc` remains until PR-CP-2, so production routers keep Hotspot. Gate will navigate to `connect.html` — operators can `/tool fetch` that file before PR-CP-2. Do **not** ship `RenderRSC` v9.0 here.

### PR-CP-2 — Restore Phase-A captive bootstrap v8.6

- **Title:** `fix(fleet): bootstrap v8.6 HTTP splash + PAP (revert Open Gateway default)`
- **Files:** `services/api/internal/fleet/rsc.go`, `rsc_test.go`; keep v9.0 WAN/DNS-before-WG/identity/on-error hygiene; restore RADIUS add **without** `nas-id=`; hotspot profile PAP-only; DHCP DNS=gateway; `hotspot=auth` forward; `CanonicalWalledGarden` (no probes); four-file fetch; Option 114; `WriteSingleDeviceEnforcement`
- **Depends on:** PR-CP-1 (HTML generator exists)
- **Description:** Inverts WT tests that forbid Hotspot. Default `full` mode is paid captive again. Optional: leave Open Gateway as a non-default constant unused.

### PR-CP-3 — Wire HTML directory + RFC 8908 routes

- **Title:** `fix(api): register /hotspot/{slug}/{file} and /v1/captive/{slug}`
- **Files:** `services/api/cmd/api/main.go`; OpenAPI if paths missing; Caddy already has `/hotspot/*`
- **Depends on:** PR-CP-1 (handlers); PR-CP-2 can parallel but fetch URLs 404 until this lands
- **Description:** Restore HEAD routes; extend to `connect.html`/`alogin.html`/`error.html`. Re-instantiate `NewCaptiveHandler`. Gate banner starts working.

### PR-CP-4 — Phase-B additive captive repair

- **Title:** `fix(fleet): Phase B installs RADIUS, walled garden, HTML fetch, Option 114`
- **Files:** `network_config.go`, `network_config_test.go`, `rosops.go`, `rosops_test.go`; admin copy in `router-bootstrap-dialog.tsx` / `network-panel.tsx` if needed
- **Depends on:** PR-CP-2, PR-CP-3
- **Description:** A router that applied v9.0 or vpn-only can regain captive without folklore. Must not wipe WG. Align interim-update with attrs (1 m).

### PR-CP-5 — Reveal 409 + RFC 8908 MAC-immediate

- **Title:** `fix(portal): PROVISION_PENDING 409 and post-pay captive:false`
- **Files:** `cmd/api/main.go` reveal; `radiuswriter/provision.go` (already binds MAC — verify); `portal/captive.go` tests; `agents` redeem bind; Gate voucher poll error mapping
- **Depends on:** PR-CP-1, PR-CP-3
- **Description:** Close G-10/G-13. After paid provision with known MAC, RFC 8908 returns `captive:false` before first PAP (CNA-friendly). Missing radcheck → 409 not 404.

### PR-CP-6 — Intent poll UX + embed shortcut

- **Title:** `fix(gate): 300s poll fallback copy; optional intent hotspot_login embed`
- **Files:** `intent/[intentId]/page.tsx`; `payments/service.go` `GetIntent`; OpenAPI examples
- **Depends on:** PR-CP-5
- **Description:** When poll stops, show voucher/SMS fallback instead of eternal spinner (audit P1). Optional HLD embed to save a round trip.

### PR-CP-7 — Observability

- **Title:** `feat(ops): radpostauth reject board + outbox dead/fulfillment lag alerts`
- **Files:** `internal/health` or Pulse admin widgets; worker metrics; docs/ops
- **Depends on:** PR-CP-1
- **Description:** Page `outbox` dead; surface Reject reasons by NAS-Identifier. RC-1 class bugs must not be silent.

### PR-CP-8 — CI PAP smoke

- **Title:** `test(radius): compose radtest Access-Accept after redeem`
- **Files:** Makefile, `deploy/compose`, a small `services/api` integration test or script
- **Depends on:** PR-CP-1, PR-CP-5
- **Description:** Seed unused voucher → `POST /v1/portal/redeem` → `radcheck` row → `radtest` PAP → Access-Accept. Audit P0 #2.

### PR-CP-9 — Field docs + golden path (this design already; keep in-repo ops)

- **Title:** `docs(ops): v8.6 re-import checklist and phone matrix`
- **Files:** `docs/ops/2026-08-24-fresh-vps-captive.md` (retarget v8.6); pointer from README; this design as canonical
- **Depends on:** PR-CP-2
- **Description:** Operators re-import v8.6, fetch four HTML files, run golden path. Do not tell them to import v9.0.

### PR-CP-10 — P2 security polish (post-DoD)

- **Title:** `feat(captive): connect.html POST body credentials; Message-Authenticator firmware policy`
- **Files:** `hotspot-login.ts`, `HotspotConnectHTML`, `clients.conf`, ops firmware note
- **Depends on:** golden path green (PR-CP-2…8)
- **Description:** Remove passwords from query strings; document RouterOS version vs `require_message_authenticator`. Not required to declare the finish line met.

**Suggested merge order:** CP-1 → CP-3 (can overlap after CP-1 HTML exists) → CP-2 → CP-4 → CP-5 → CP-6 → CP-8 → CP-7 / CP-9 in parallel → CP-10 last.

**PR count:** 10 ordered PRs (8 to functional/technical/operational DoD; 2 docs/P2).

---

*End of document. Implementation decisions in this file supersede conflicting prose in research notes; ADRs 0004–0006 remain normative.*
