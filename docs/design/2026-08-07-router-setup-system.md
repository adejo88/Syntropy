# Router Setup System — Comprehensive Product & Technical Design

| Field | Value |
| :--- | :--- |
| **Status** | Implemented (Phase A/B wizard + APIs deployed 2026-08-07) |
| **Date** | 2026-08-07 |
| **Audience** | Product, frontend, API, network engineering |
| **Sources** | `routersetup/` reference UI captures; Syntropy fleet bootstrap (`services/api/internal/fleet/`); ADR 0007; domain model |
| **Goal** | Define the best end-to-end MikroTik onboarding system: guided UX, connection wait gate, complete secure `.rsc` generation, and post-online service configuration |

---

## 1. Executive summary

Router setup is the highest-friction moment for a hotspot / WISP operator. The operator must:

1. Register a router in the cloud control plane.
2. Install a configuration on a physical MikroTik that often sits behind CGNAT.
3. Wait until management reachability is proven.
4. Configure customer-facing services (bridge ports, DHCP, DNS, Hotspot, PPPoE, WiFi, firewall, anti-sharing).
5. Verify that clients can buy access and get online.

**Best system principle:** *Split “bring the router under management” from “shape the customer network,” but never leave the operator without a live progress gate and plain-language guidance.*

This document:

- Reverse-engineers the reference multi-step **Router Setup** UX (from `routersetup/` screenshots).
- Maps that flow against **what Syntropy already implements**.
- Specifies the **target product experience** (wizard + wait-for-online + guided copy).
- Specifies the **complete MikroTik configuration model** (ports, DNS, LAN, bridge, DHCP, Hotspot, PPPoE, security).
- Defines APIs, state machines, failure modes, and acceptance criteria for building the system.

---

## 2. Reference UI analysis (`routersetup/`)

The captures describe a mature competitor-style wizard (dark admin UI, step rail, post-config toast). Related screens (plans, vouchers, sales) show the *business* surface that depends on a correctly configured NAS.

### 2.1 Image inventory and role

| File | UI surface | What it teaches |
| :--- | :--- | :--- |
| `routersetup.png` | **Step 1 — Details** | Identity & portal domain before any script |
| `routersetup1.png` | **Step 3 — Hotspot & PPPoE** (empty ports) | Services toggles + bridge port picker before detect |
| `routesetupportsdetected.png` | **Step 3** after detect | Live interface inventory from the router |
| `routersetupports.png` | **Step 3** filled | Port selection + optional WiFi SSID + Apply |
| `routersetapply.png` | Apply confirmation modal | Remote push of bridge/IP pool/DHCP/services |
| `routersetupcompleted.png` | Routers list + success toast | Online/offline, VPN IP, full config summary |
| `Screenshot 2026-08-07…` | Step 3 partial | Same services panel; default/stub ports |
| `voucher*.png`, `voucherlist.png` | Plans / packages | Downstream dependency: rate-limit, sessions, vouchers |
| `salereport.png` | Sales | Business proof that setup worked end-to-end |

### 2.2 Wizard structure (reference)

```
┌──────────────┐    ┌─────────────────┐    ┌────────────────────┐
│ 1. Details   │ →  │ 2. Provisioning │ →  │ 3. Hotspot & PPPoE │
│ Identity     │    │ Run script      │    │ Services + ports   │
│ Portal DNS   │    │ Wait online     │    │ Apply to MikroTik  │
└──────────────┘    └─────────────────┘    └────────────────────┘
```

#### Step 1 — Details (enter router information)

| Field | Required | Purpose |
| :--- | :---: | :--- |
| Business / Router Name | Yes | Human label in fleet list |
| Location | No | Site/geo context |
| Hotspot DNS / Portal Domain | Yes | Becomes MikroTik hotspot `dns-name` and portal hostname (e.g. `myhotspot` → `myhotspot.wifi`) |
| Description | No | Operator notes |

**UX notes**

- Step rail labels explain each phase (“saved automatically when you continue”).
- **Next** advances; **Save changes** / **Cancel** support edit without completing setup.
- Copy under portal domain teaches the operator that the value maps to MikroTik hotspot DNS.

#### Step 2 — Provisioning (implied; not fully captured as a still)

Inferred from step labels and completion flow:

- Generate / display a RouterOS script for the MikroTik terminal (or zero-touch fetch).
- Operator pastes and runs it on the device.
- **UI must wait until the router establishes connection** (VPN / management tunnel) before unlocking service configuration.
- This is the critical “do not race ahead” gate.

#### Step 3 — Hotspot & PPPoE (configure network services)

| Section | Controls | Behavior |
| :--- | :--- | :--- |
| **Services** | Hotspot (captive portal), PPPoE Server | Dual-service enablement |
| **Hotspot settings** | Anti-Sharing Protection; Use Custom Subnet | Anti-sharing = firewall mangle so one voucher = one device; default client subnet e.g. `10.54.0.0/16` |
| **Bridge ports** | Checkboxes per interface; Detect Ports from Router | WAN (e.g. ether1) locked/excluded; LAN/WiFi attachable to bridge |
| **WiFi** | “This router has a WiFi interface”; SSID | Open (no-password) captive network on `wlan1` when enabled |
| **Actions** | Apply Configuration to Router; Back; Save changes | Apply = remote push after confirmation |

**Port detection**

1. User clicks **Detect Ports from Router**.
2. Toast: “Ports detected — Found N interfaces. Refresh the page to see them.”
3. UI lists real `etherN` / `wlanN` from the live device (requires online tunnel + RouterOS API or telemetry agent).

**Apply confirmation**

> **Apply to MikroTik?**  
> This will push the bridge, IP pool, DHCP, and selected services to the router. Ensure the router is online.  
> [Cancel] [Apply Now]

**Success toast (completion)** — exhaustive ops feedback:

- Services: pppoe, hotspot
- NTP configured
- Bridge created; bridge ports listed
- IP pool created; IP address assigned to bridge
- DHCP server configured
- PPPoE server configured
- Hotspot server configured
- Firewall rules added
- Anti-sharing protection enabled
- WireGuard health check scheduled
- Session limit removed from default user profile

#### Fleet list after setup

| Column | Meaning |
| :--- | :--- |
| Name | Business name |
| Location | Optional |
| Portal Domain | Hotspot / Gate hostname |
| VPN IP | Tunnel address (e.g. `10.10.0.37`) |
| Active | Entity enabled |
| Status | `online` / `offline` (handshake-based) |
| Last seen | Telemetry timestamp |
| Actions | Setup, Winbox, overflow menu |

### 2.3 Adjacent product surfaces (context, not setup steps)

**Plans / packages** drive RADIUS attributes after the router is live:

- Price, duration (`1d`, `5m`, `15m`), speed (`6M/6M`), data limit
- Max concurrent sessions (anti-sharing complement)
- Profile activation: *On First Authentication*
- Availability: Active, Voucher purchase, Direct payment, Agent wholesale
- Router restriction, time scheduling, auto-refresh / cooldown

**Sales report** validates monetization path: Mobile Money vs Cash/Voucher, per-router attribution.

### 2.4 Collective process understanding (reference)

```text
Register identity ──► Generate & run bootstrap script ──► WAIT until online
        │                                                      │
        │                                                      ▼
        │                                            Detect physical ports
        │                                                      │
        │                                            Choose services + subnet
        │                                            Attach ports to bridge
        │                                            Optional WiFi SSID
        │                                                      │
        │                                            Confirm → Push config
        │                                                      │
        └──────────────────────────────────────────── Success toast + list online
                                                              │
                                                              ▼
                                                     Packages / vouchers / sales
```

**Operator mental model**

1. “Name my business and portal domain.”
2. “Paste this on the router so it can call home.”
3. “Don’t continue until green online.”
4. “Pick which cables/radios are customer LAN.”
5. “Apply — I should see exactly what the router got.”

---

## 3. Syntropy today — what already exists

Syntropy is not starting from zero. The **control-plane bootstrap** path is already strong; the **guided post-online service applicator** is the main product gap versus the reference.

### 3.1 Implemented capabilities

| Capability | Location | Notes |
| :--- | :--- | :--- |
| Create site + router | `CreateRouterSheet`, `POST /v1/routers` | Name, portal slug, enforcement mode (`radius` \| `socket`), hotspot login base URL |
| Bootstrap wizard | `RouterBootstrapDialog` | Steps: Profile → Zero-touch & script → Deploy |
| `.rsc` generation | `fleet.RenderRSC` (bootstrap v5) | WAN DHCP, DNS, WireGuard, firewall, NTP, RADIUS, hotspot bridge, DHCP, walled garden |
| Zero-touch fetch | `GET /v1/bootstrap/{token}/rsc` | Unguessable token, ~72h expiry, max downloads, revoke on regen |
| Wait for tunnel | Deploy step polls `fetchRouterStatuses` every 8s | `RouterStatusBadge` online/offline |
| Modes | `full` \| `vpn_only` | Full = AAA + hotspot path; VPN-only = mgmt tunnel first |
| Secrets once | WG private key + RADIUS secret | Re-export omits secrets unless `rotate=true` |
| ADR 0007 | WireGuard reverse tunnel | Mgmt plane only; CoA over WG; no user traffic hairpin |

### 3.2 What the current Full `.rsc` already configures

| Layer | Default / behavior |
| :--- | :--- |
| WAN | `ether1` DHCP client; interface list `WAN` |
| DNS | Static `1.1.1.1,8.8.8.8`; `allow-remote-requests=yes`; set **before** WG peer resolve |
| WireGuard | `wg-syntropy`, listen `13231`, hub peer, keepalive 25s, route to mgmt subnet |
| Firewall | Invalid drop, est/rel accept, WG/CoA/mgmt accepts, HS captive 80/443 + DNS 53, drop new from WAN list, forward HS→WAN, NAT masquerade |
| Services harden | Disable telnet/ftp/www; Winbox/SSH/API only from WG mgmt + local OOB `192.168.88.0/24`; no MAC Winbox / neighbor discovery |
| NTP | Client enabled; default `ng.pool.ntp.org` |
| RADIUS | Auth/Acct public path (hybrid AAA); CoA incoming `3799` |
| Hotspot profile | Dedicated `syntropy-profile` (never mutates `default`); `use-radius=yes` |
| Bridge | `bridge-syntropy-hs` + gateway `10.10.0.1/24` |
| DHCP | Pool `10.10.0.10-10.10.0.250`, server on bridge, DNS = gateway (CNA-friendly) |
| Hotspot server | `hs-syntropy` on bridge |
| Walled garden | Gate, API, Paystack/Monnify/OPay, CNA probes |
| Identity | System identity = NAS-Identifier |

### 3.3 Gaps vs reference / “best system” goal

| Gap | Impact | Priority |
| :--- | :--- | :--- |
| Bootstrap script does **not** auto-attach bridge ports (comments only) | Operator must manually add ether/wlan | P0 |
| No **remote Apply** of bridge/DHCP/PPPoE/WiFi after online | Second hop requires Winbox or re-bootstrap | P0 |
| No **Detect Ports from Router** in product UI | Guesswork on hardware layout | P0 |
| Wait-for-online exists but is easy to dismiss (**Done** without online) | Incomplete setups | P0 |
| PPPoE server not in bootstrap path | Dual-service incomplete | P0 |
| Anti-sharing mangle not generated in setup | Voucher sharing leakage | P1 |
| Portal domain / hotspot `dns-name` not first-class in Details step | Weaker captive UX | P1 |
| WiFi open SSID not generated | Indoor AP-on-router sites need extra steps | P1 |
| WAN interface hard-coded `ether1` | Wrong on some boards | P0 |
| Default HS net `10.10.0.0/24` vs reference large `10.54.0.0/16` | Policy choice; document + allow custom | P2 |
| Guided prose is sparse compared to reference tooltips | Field techs get stuck | P0 |
| Success toast does not list applied objects | Weak ops confidence | P1 |

### 3.4 Correct architectural split (Syntropy)

```text
Phase A — Control plane join (offline-safe zero-touch)
  Script runs on router with WAN+DNS only
  → WireGuard up → status online in Admin

Phase B — Data plane shape (requires online + RouterOS API over WG)
  Detect interfaces → operator selects ports/services
  → Apply payload → idempotent remote config
  → Structured success report
```

**Why split?**  
A complete first script that moves all ports, renumbers LAN, and starts Hotspot can **lock the operator out** or break the only uplink if assumptions are wrong. Best practice:

- **Phase A** is safe, idempotent, lockout-aware (local OOB retained).
- **Phase B** runs only after handshake is proven and can use live interface inventory.

Operators who want “one paste, fully done” get an **optional “Complete site kit”** mode (see §6.4) with explicit WAN/LAN confirmation *before* generation.

---

## 4. Target product experience

### 4.1 Goals

1. **Guided** — every step explains *what*, *why*, and *what success looks like*.
2. **Gated** — service apply is blocked until tunnel (and optionally API reachability) is healthy.
3. **Complete** — after apply, ports, DNS, LAN, bridge, DHCP, Hotspot/PPPoE, firewall, NTP, and security baselines are production-grade.
4. **Safe** — WAN exclusion, local OOB, idempotent scripts, secrets once, audit trail.
5. **Observable** — online status, apply job status, structured “what changed” report.

### 4.2 Wizard: three steps (aligned with reference + Syntropy strengths)

#### Step 1 — Details (identity)

| Field | Validation | Guidance copy (UI) |
| :--- | :--- | :--- |
| Router name | 2–80 chars | Display name in Admin → Sites. Example: *Ikeja Gate R1*. |
| Site | Required | Physical location group for P&L and support. |
| Portal slug | `^[a-z0-9-]+$` unique | Public path: `/p/{slug}`. Clients land here after captive redirect. |
| Hotspot DNS name | Hostname label or FQDN | Used as MikroTik hotspot `dns-name` and optional local portal host (e.g. `login.site.local` or `gate.example.com`). |
| Location label | Optional free text | Shown on fleet list; not used in routing. |
| Description | Optional | Internal notes. |
| Enforcement mode | `radius` (default) \| `socket` | RADIUS for multi-user sites; Socket for micro sites. |
| WAN interface (advanced) | Default `ether1` | Interface that faces the internet. Wrong choice breaks zero-touch. |
| Setup profile | `full` \| `vpn_only` | Full recommended for new installs. |

**On Continue:** persist router row (create or update). Do **not** require script yet.

#### Step 2 — Provisioning (script + wait for connection)

**Purpose:** Join the router to Syntropy management plane.

**UI blocks**

1. **Before generate**
   - Requirements checklist (RouterOS 7+, internet+DNS, approximate clock, physical access or existing Winbox).
   - Profile summary (mode, WAN, NAS-Identifier preview).

2. **After generate**
   - Zero-touch one-liner (primary).
   - Full `.rsc` download / copy (fallback).
   - Ports this script opens/uses (operator firewall awareness).
   - Security warnings (treat URL like password; secrets once).

3. **Connection wait gate (mandatory)**
   - Live status: `pending` → `handshake_seen` → `online` (and optional `api_ready`).
   - Poll ≤ 5–8s.
   - Clear states:
     - *Waiting for script import…*
     - *Tunnel established — management online*
     - *Still offline after N minutes — troubleshooting*
   - **Next (Hotspot & PPPoE)** disabled until `online` (override only with explicit “Configure offline later” + warning).
   - Do not auto-close the wizard when tunnel comes up; celebrate with green state and enable Next.

**Operator guidance panel (always visible)**

```text
What you do now
1. On the MikroTik, open New Terminal (Winbox or SSH).
2. Paste the zero-touch command and press Enter.
3. Wait until import finishes without errors.
4. Stay on this page — status turns Online when the tunnel works.

How Syntropy helps
• We store the script and give the router a one-time download link.
• We watch WireGuard handshakes so you know when setup worked.
• We keep a local management fallback so a bad tunnel does not lock you out.

If it stays Offline
• Confirm WAN has an IP: /ip dhcp-client print
• Confirm DNS works: /ping 1.1.1.1
• Confirm UDP to the hub is not blocked
• Re-copy the command before the link expires (~72h)
```

#### Step 3 — Network services (Hotspot & PPPoE)

Unlocked only when online (default).

| Section | Controls | Guidance |
| :--- | :--- | :--- |
| Services | Hotspot, PPPoE | Enable what this site sells. Both allowed. |
| Hotspot settings | Anti-sharing on/off; custom subnet | Anti-sharing = one voucher ≈ one device (mangle + session policy). Default subnet recommended unless multi-router L2 conflicts. |
| Bridge ports | Multi-select; Detect | **Never** add WAN to bridge. ether1 (or chosen WAN) disabled in UI. |
| WiFi | Has radio; SSID | Open SSID for captive portal; security is voucher/RADIUS not WPA. |
| PPPoE extras (if on) | Service name; local address | For fixed wireless / CPE. |
| Advanced | DNS servers for clients; lease time; pool size | Defaults from best practices. |

**Detect Ports**

- Calls API over WG (RouterOS API or hub-agent proxy).
- Returns interfaces with type, running, default-name, comment, whether already bridge member.
- Toast + list update (no full page reload required).

**Apply**

1. Confirmation modal listing intended mutations.
2. Async job: `router_config_jobs` with progress events.
3. Success report mirroring reference toast (structured checklist).
4. Persist desired config snapshot on router row for drift detection later.

### 4.3 Fleet list UX

| Element | Spec |
| :--- | :--- |
| Status badge | online / offline / pending_bootstrap / apply_failed |
| VPN IP | From `wg_allowed_ip` |
| Portal domain | slug + public host |
| Setup CTA | Resume wizard at last incomplete step |
| Winbox | Deep link or copy WG IP + note “via tunnel / OOB only” |
| Last seen | `last_handshake_at` |

### 4.4 Microcopy standards

- Prefer **imperative + outcome**: “Paste this in New Terminal. When Online appears, continue.”
- Always pair **danger** with **recovery**: “Do not put your internet port on the bridge — you may lose uplink. WAN is ether1.”
- Use **MikroTik vocabulary** operators know: bridge, ether, wlan, Winbox, New Terminal, import.

---

## 5. End-to-end process (target)

```text
┌──────────────────────────────────────────────────────────────────────────┐
│ OWNER ADMIN                                                              │
│  Create/Edit Details → Generate bootstrap → Show guidance + wait online  │
│       → Detect ports → Select services → Confirm → Apply → Success       │
└───────────────┬──────────────────────────────┬───────────────────────────┘
                │                              │
                │ POST bootstrap               │ POST apply (after online)
                ▼                              ▼
┌───────────────────────────┐    ┌─────────────────────────────────────────┐
│ API: keys, NAS, artifact  │    │ API: config job → hub-agent / ROS API   │
│ Render Phase-A .rsc       │    │ Idempotent Phase-B mutations            │
│ Zero-touch URL            │    │ Result report + audit                   │
└─────────────┬─────────────┘    └──────────────────▲──────────────────────┘
              │ fetch+import                        │
              ▼                                     │
┌───────────────────────────┐    handshake          │
│ MikroTik RouterOS 7+      │───────────────────────┘
│ Phase A: WAN,DNS,WG,FW…   │
│ Phase B: bridge ports,    │
│   DHCP, HS, PPPoE, WiFi   │
└───────────────────────────┘
```

### 5.1 State machine — router setup

```text
draft
  └─ details_saved
       └─ bootstrap_issued
            └─ bootstrap_downloaded   (optional signal)
                 └─ tunnel_pending
                      └─ online                 ◄── wait gate
                           ├─ services_draft
                           └─ services_applied
                                └─ verified_client_path  (optional health)

Any state can enter setup_failed / apply_failed with retry.
rotate_keys returns to bootstrap_issued.
```

### 5.2 Success criteria (definition of done)

A router is **fully set up** when:

1. WireGuard handshake fresh (online).
2. Desired bridge has correct LAN/WLAN members; WAN excluded.
3. Gateway IP + DHCP pool active on customer bridge.
4. DNS path works for captive network assessment (CNA).
5. Hotspot and/or PPPoE servers match service toggles.
6. RADIUS (or socket mode) path authenticates a test entitlement.
7. Walled garden allows Gate + payment providers.
8. Mgmt services not exposed on WAN.
9. Owner sees structured apply report and green status in list.

---

## 6. Technical design — configuration model

### 6.1 Design principles (MikroTik best practice)

1. **Idempotent scripts** — remove-by-comment then add; `:do { … } on-error={}`.
2. **Dedicated objects** — never mutate `default` hotspot profile or default user profile blindly; use `syntropy-*` names.
3. **WAN safety** — interface list `WAN`; drop new input from WAN; never bridge WAN.
4. **Lockout safety** — Winbox/SSH/API allowed from WG mgmt subnet **and** local OOB (`192.168.88.0/24` or configurable).
5. **DNS before VPN** — static resolvers before WireGuard endpoint hostname resolve.
6. **Hybrid AAA** — public RADIUS Auth/Acct; CoA/DM only on WG (KD-HLD-14 / ADR 0007).
7. **Mgmt ≠ data plane** — user internet does not hairpin through Syntropy cloud.
8. **Secrets once** — private keys and RADIUS secrets delivered once; rotate regenerates.
9. **Walled garden hostnames only** — no `host:port` in `dst-host`.
10. **CNA-aware** — allow DNS + TCP 80/443 on the HS bridge; do **not** walled-garden OS probe hosts (that hides the splash).

### 6.2 Phase A — Bootstrap script modules (always)

Ordered sections (matches `RenderRSC` v5+ evolution):

| # | Module | Required outputs |
| :---: | :--- | :--- |
| 0 | WAN + DNS | WAN list member; DHCP client on WAN; DNS servers set |
| 1 | WireGuard | Interface, address, peer, mgmt route |
| 2 | Firewall + NAT | Filter/NAT syntropy block moved to top |
| 2b | Service harden | Disable unused; restrict API/Winbox/SSH |
| 2c | NTP | Client servers |
| 3 | RADIUS + CoA | Client + `incoming accept` |
| 4 | Hotspot profile | `syntropy-profile` with radius |
| 5 | Bridge skeleton | Bridge + gateway IP + pool + DHCP (ports optional) |
| 6 | Hotspot server | Bound to bridge |
| 7 | Identity | NAS-Identifier |
| 8 | Walled garden | Gate, API, PSPs, CNA |

**Phase A bridge ports policy**

| Mode | Behavior |
| :--- | :--- |
| **Safe default (recommended)** | Create bridge + DHCP/HS **without** attaching ports. Comments show examples. Phase B attaches after detect. |
| **Complete site kit** | Operator declared WAN + LAN ports in Step 1; Phase A attaches LAN ports only. |

### 6.3 Phase B — Online apply payload

JSON conceptual model:

```json
{
  "router_id": "uuid",
  "services": { "hotspot": true, "pppoe": true },
  "hotspot": {
    "anti_sharing": true,
    "dns_name": "myhotspot.wifi",
    "gateway_cidr": "10.10.0.1/24",
    "pool_ranges": "10.10.0.10-10.10.0.250",
    "lease_time": "1h",
    "dns_servers": ["10.10.0.1"]
  },
  "bridge": {
    "name": "bridge-syntropy-hs",
    "ports": ["ether2", "ether3", "ether4", "wlan1"]
  },
  "wifi": {
    "enabled": true,
    "interface": "wlan1",
    "ssid": "Site Free WiFi",
    "security": "none"
  },
  "pppoe": {
    "enabled": true,
    "service_name": "syntropy",
    "interface": "bridge-syntropy-hs",
    "local_address": "10.10.0.1",
    "remote_pool": "pppoe-pool"
  },
  "security": {
    "anti_sharing_mangle": true,
    "drop_wan_mgmt": true
  }
}
```

#### Phase B RouterOS mutations (idempotent)

1. **Bridge ports** — for each selected port: remove existing bridge membership conflicts; add to `bridge-syntropy-hs`.
2. **Addressing** — ensure single syntropy gateway comment on bridge; update if custom subnet.
3. **IP pool + DHCP server + network** — recreate `hs-pool` / `hs-dhcp` with selected ranges; gateway + dns-server = bridge IP.
4. **Hotspot** — ensure server on bridge; set profile `dns-name`; html-directory; use-radius.
5. **PPPoE** — `/interface pppoe-server server` on bridge or dedicated interface; RADIUS auth; profile with rate-limit from packages later.
6. **WiFi** — set SSID; security none; ensure wlan in bridge.
7. **Anti-sharing** — mangle/account rules (reference: “one voucher = one device”) + package max sessions via RADIUS `Mikrotik-Xmit-Limit` / shared-users attributes where applicable.
8. **Firewall delta** — only if subnet/ports changed.
9. **NTP health** — ensure still enabled.
10. **Default profile hygiene** — remove restrictive session-timeout from default only if documented; prefer dedicated profiles.

### 6.4 Optional “Complete site kit” single-script mode

For skilled operators who know their port map **before** first power-on:

1. Step 1 collects WAN + LAN port list.
2. Generated Phase A script includes bridge port adds for LAN only.
3. Still wait for online before declaring success.
4. Step 3 becomes “verify & adjust” rather than first apply.

**Guardrails**

- Require at least one LAN port if Hotspot enabled.
- Hard-block WAN in LAN multi-select.
- Dry-run summary before generate.

### 6.5 Recommended defaults (security & ops)

| Setting | Recommended default | Rationale |
| :--- | :--- | :--- |
| WAN | `ether1` (overridable) | Common MikroTik layout |
| HS gateway | `10.10.0.1/24` | Matches existing Syntropy portal defaults |
| HS pool | `.10–.250` | Room for static/reserved |
| Client DNS | Router gateway | CNA + walled garden control |
| Public DNS on router | `1.1.1.1`, `8.8.8.8` | Reliable resolve for WG endpoint |
| NTP | Regional pool (`ng.pool.ntp.org` or org TZ pool) | Auth/cert/time |
| WG keepalive | 25s | CGNAT friendliness |
| Lease time | 1h | Hotspot churn |
| Mgmt OOB | `192.168.88.0/24` | Factory default recovery path |
| Services on WAN | No Winbox/API/SSH | Hardening |
| Hotspot login | http-chap, http-pap, cookie, mac-cookie | UX + RADIUS |
| Interim accounting | 2m | Balance load vs accuracy |
| Anti-sharing | On for voucher-heavy sites | Revenue protection |

### 6.6 Large subnet option (`10.54.0.0/16`)

Reference UI defaults to a large private range. Syntropy may offer:

| Profile | CIDR | When |
| :--- | :--- | :--- |
| **Standard** | `10.10.0.0/24` | Single router cafes, small shops |
| **Campus** | `10.54.0.0/16` (or per-router slice) | High concurrent devices |
| **Custom** | Operator CIDR | Avoid collisions with existing L3 |

Implementation: `HSGatewayCIDR` + `HSPoolRanges` already exist on `BootstrapParams` — surface them in UI.

### 6.7 PPPoE plane

When PPPoE enabled:

- Server on customer-facing interface/bridge.
- FreeRADIUS `service_type=pppoe` packages map to Framed attributes.
- Credentials reveal path already exists (`/v1/portal/pppoe/credentials/{id}`).
- Keep Hotspot and PPPoE RADIUS services both enabled on `/radius` entry (`hotspot,login` → extend to `ppp` as needed).

### 6.8 Anti-sharing technical notes

Layers (combine, do not rely on one):

1. **Package max concurrent sessions** (RADIUS / user profile shared-users).
2. **Firewall mangle** marking first MAC per username; drop extras (reference “firewall mangle rules”).
3. **Hotspot cookie / mac-cookie** policy for sticky device binding where product requires.

Document exact mangle chains in LLD when implementing Phase B; keep comments `syntropy-antishare-*` for idempotent remove.

---

## 7. API & backend design

### 7.1 Existing endpoints (retain)

| Method | Path | Role |
| :--- | :--- | :--- |
| `POST` | `/v1/routers` | Create |
| `GET` | `/v1/routers` / `/{id}` | List/get |
| `POST` | `/v1/routers/{id}/bootstrap` | Generate Phase A + zero-touch |
| `GET` | `/v1/bootstrap/{token}/rsc` | Public script download |
| Status batch | existing router status API | Online polling |

### 7.2 New / extended endpoints

| Method | Path | Purpose |
| :--- | :--- | :--- |
| `PATCH` | `/v1/routers/{id}` | Update details (name, dns-name, location, WAN if) |
| `GET` | `/v1/routers/{id}/interfaces` | Live interface inventory (online only) |
| `POST` | `/v1/routers/{id}/network-config` | Phase B apply (async job) |
| `GET` | `/v1/routers/{id}/network-config/jobs/{jobId}` | Job status + report |
| `GET` | `/v1/routers/{id}/setup-state` | Wizard resume: step, online, last apply |

### 7.3 Bootstrap request extensions

```json
{
  "mode": "full",
  "rotate": false,
  "radius_over_wg": false,
  "wan_interface": "ether1",
  "hotspot_dns_name": "myhotspot.wifi",
  "hs_gateway_cidr": "10.10.0.1/24",
  "hs_pool_ranges": "10.10.0.10-10.10.0.250",
  "bridge_ports": ["ether2", "wlan1"],
  "complete_site_kit": false
}
```

Pass through to `BootstrapParams` (already partially supported).

### 7.4 Apply job model

```text
router_config_jobs
  id, org_id, router_id, requested_by
  payload jsonb
  status: queued | running | succeeded | failed
  result_report jsonb   -- list of applied actions
  error_message
  created_at, finished_at
```

Execution path:

1. API validates router online + role.
2. Enqueue job.
3. Hub-agent (or API worker with WG reachability) opens RouterOS API.
4. Applies mutations transactionally where possible; continues with per-step result.
5. Writes audit `router.network_config.apply`.
6. Updates `routers.setup_state = services_applied`.

### 7.5 Interface detection

RouterOS API queries:

- `/interface/print`
- `/interface/bridge/port/print`
- `/interface/ethernet/print` (optional detail)

Map to UI DTO:

```json
{
  "items": [
    {
      "name": "ether1",
      "type": "ether",
      "running": true,
      "is_wan_candidate": true,
      "bridge": null,
      "disabled": false
    },
    {
      "name": "ether2",
      "type": "ether",
      "running": true,
      "is_wan_candidate": false,
      "bridge": null,
      "disabled": false
    }
  ]
}
```

### 7.6 Security

| Control | Spec |
| :--- | :--- |
| Bootstrap URL | 192-bit path token; HTTPS; max downloads; expiry; revoke on rotate |
| Secrets | Once in response/script; never re-log full private key |
| Apply API | Owner/admin JWT; org isolation; online check |
| RouterOS API | Only via WG; not public internet |
| Audit | bootstrap, download count, apply jobs, rotate |
| Rate limit | Bootstrap generate + public download |

---

## 8. Frontend design specification

### 8.1 Route / entry points

- Admin → Sites → Router row → **Setup** (resume wizard).
- After create router → auto-open wizard at Step 1 or 2.
- Deep link: `/admin/sites?router={id}&setup=1`.

### 8.2 Component structure (suggested)

```text
RouterSetupWizard
  ├── SetupStepRail
  ├── StepDetailsForm
  ├── StepProvisioning
  │     ├── ZeroTouchPanel
  │     ├── ScriptViewer
  │     ├── ConnectionWaitGate   ◄── hard gate
  │     └── OperatorHelpCard
  ├── StepNetworkServices
  │     ├── ServiceToggles
  │     ├── HotspotSettings
  │     ├── BridgePortPicker
  │     ├── WifiSettings
  │     ├── DetectPortsButton
  │     └── ApplyConfigBar
  ├── ApplyConfirmDialog
  └── ApplyResultToast
```

### 8.3 ConnectionWaitGate behavior

| Condition | UI |
| :--- | :--- |
| No bootstrap yet | “Generate script first” |
| Bootstrap issued, offline | Spinner + elapsed time + help |
| Online | Green check; enable Next |
| Online + API fail | Online but “detect ports unavailable” warning |
| Offline > 10 min | Expand troubleshooting accordion |

**Hard rule:** `StepNetworkServices` route guard requires `status.online === true` unless `allow_offline_config` flag.

### 8.4 Accessibility & resilience

- All critical actions keyboard reachable.
- Copy buttons with toast confirmation.
- Polling pauses when tab hidden; resumes on focus.
- Persist wizard draft in router record server-side (not only localStorage).

---

## 9. Operator playbook (documentation ship with product)

### 9.1 Happy path (field tech)

1. Mount router; connect WAN to ether1; power on.
2. Factory defaults or known admin password; open Winbox via MAC or `192.168.88.1`.
3. In Syntropy Admin: create site → add router → open Setup.
4. Fill Details → Continue.
5. Generate Full setup → copy zero-touch command.
6. RouterOS New Terminal → paste → Enter → wait for import.
7. Stay on Provisioning until **Online**.
8. Detect Ports → select LAN/WLAN (not WAN) → enable Hotspot (± PPPoE) → set SSID if radio → Apply.
9. Connect a phone to customer SSID/LAN → captive portal → test package purchase.
10. Confirm router green on list; create packages if missing.

### 9.2 Failure matrix

| Symptom | Likely cause | Fix |
| :--- | :--- | :--- |
| Status stays offline | Script not imported / WG blocked / DNS fail | Verify DHCP on WAN, ping hub, re-fetch script |
| Import error | Old RouterOS / syntax | Upgrade to ROS 7+ |
| Online but no portals | Walled garden missing public FQDN | Set public portal base; re-apply garden |
| Clients no IP | Ports not on bridge / DHCP off | Detect ports; re-apply |
| Captive “No Internet” | DNS blocked | Ensure UDP/53 accept on HS bridge |
| Locked out of Winbox | Service address too tight without OOB | Use MAC Winbox if available; ensure OOB subnet rule present before harden |
| Double NAT issues | Wrong WAN interface | Set correct WAN; regenerate |

---

## 10. Relationship to packages, vouchers, sales

Setup does not create commercial packages, but the system is incomplete without them:

| After network setup | Owner action |
| :--- | :--- |
| Packages | Duration, rate-limit, data, concurrent sessions, voucher/payment flags |
| Agents | Wallet top-up for cash channel |
| Branding | Portal theme for slug |
| Payments | BYOK gateway keys |
| Verification | Sales report shows first live transactions |

Wizard completion CTA: **“Next: create your first plan”** → packages UI.

---

## 11. Implementation plan (phased)

### Phase 0 — Document & align (this doc)

- [x] Capture reference UX and Syntropy baseline
- [ ] Product sign-off on hard wait-gate vs soft warning
- [ ] Choose default HS subnet profile (standard vs campus)

### Phase 1 — UX gate & guidance (frontend-heavy)

1. Elevate bootstrap Deploy step into full **Provisioning** step with mandatory wait.
2. Add persistent operator help cards and troubleshooting.
3. Resume wizard via `setup_state`.
4. Success cannot skip to “configured” without online (or explicit override).

### Phase 2 — Bootstrap completeness (API / RSC)

1. Surface WAN interface, HS CIDR/pool, hotspot dns-name in bootstrap API.
2. Optional `bridge_ports` + complete site kit mode.
3. Extend RADIUS service flags for PPPoE when dual-service full kit.
4. Tests in `rsc_test.go` for every new module.

### Phase 3 — Live inventory + Apply (backend + hub-agent)

1. `GET interfaces` over WG.
2. `POST network-config` job runner.
3. Apply report schema matching success toast.
4. Anti-sharing mangle module.
5. WiFi SSID module.
6. PPPoE server module.

### Phase 4 — Polish

1. Drift detection (desired vs actual).
2. Re-apply / repair button.
3. Multi-WAN / VLAN advanced packs.
4. Telemetry on apply success rate.

### Suggested PR breakdown

| PR | Scope |
| :--- | :--- |
| PR-RS-1 | Setup state + hard ConnectionWaitGate UI |
| PR-RS-2 | Bootstrap param extensions + RSC tests |
| PR-RS-3 | Interfaces API via hub-agent |
| PR-RS-4 | Network-config apply jobs + report |
| PR-RS-5 | Anti-share + WiFi + PPPoE modules |
| PR-RS-6 | Wizard Step 3 UI + confirm modal |

---

## 12. Acceptance tests

### 12.1 Automated

- RSC contains DNS before WG peer.
- RSC never uses `place-before=0` only patterns that break rule order (prefer move block).
- RSC never mutates default hotspot profile.
- WAN not present in bridge port add list for safe mode.
- Secrets omitted on second bootstrap without rotate.
- Zero-touch token expires / max downloads enforced.
- Apply job rejects offline router.
- Interface DTO marks WAN candidate.

### 12.2 Lab manual

1. CCR/hAP behind simulated CGNAT → online within 2 minutes of import.
2. Detect shows all ether/wlan.
3. Apply with ether2–5 + wlan1 → phone gets DHCP in pool → Gate opens.
4. Payment walled garden allows checkout domains.
5. Winbox reachable via WG IP; not from random WAN scan.
6. Anti-sharing: second device with same voucher blocked or session limited.
7. Rotate keys → old peer dead → new online.

---

## 13. Open decisions

| ID | Question | Recommendation |
| :--- | :--- | :--- |
| OD-1 | Hard-block Step 3 until online? | **Yes** (default); allow advanced override |
| OD-2 | Default client subnet /24 vs /16 | **/**24 standard; campus toggle |
| OD-3 | Open WiFi without WPA? | **Yes** for captive hotspot; document risk |
| OD-4 | Phase B via hub-agent vs direct API from worker | **hub-agent** (already CoA path) |
| OD-5 | Include PPPoE in Phase A full script? | **No** — Phase B after ports known |
| OD-6 | Auto-refresh page after detect? | **No** — client state update (improve on reference) |

---

## 14. Appendix A — Mapping reference toast → Syntropy modules

| Reference success line | Syntropy owner |
| :--- | :--- |
| Services: pppoe, hotspot | Phase B services |
| NTP configured | Phase A §2c |
| Bridge created / ports added | Phase A bridge + Phase B ports |
| IP pool / address on bridge | Phase A §5 / Phase B subnet |
| DHCP server | Phase A §5 / Phase B |
| PPPoE server | Phase B |
| Hotspot server | Phase A §6 / Phase B dns-name |
| Firewall rules | Phase A §2 |
| Anti-sharing | Phase B security |
| WireGuard health check | Hub-agent handshake monitor |
| Session limit default profile | Phase B profile hygiene |

---

## 15. Appendix B — Script section checklist (generator contract)

Human-readable `sections[]` returned to UI must stay aligned with real RSC:

**Full mode**

1. WAN DHCP client + static DNS (before WG endpoint resolve)
2. WireGuard reverse tunnel (mgmt plane)
3. Tunnel IP + hub peer (allowed-address=mgmt subnet)
4. Firewall: syntropy rules then move to top
5. NTP
6. RADIUS client + CoA incoming
7. Hotspot profile `syntropy-profile`
8. Hotspot bridge + gateway IP + DHCP pool/server
9. Optional bridge ports (complete kit only)
10. Hotspot server activation
11. Walled garden
12. Harden services (WG + local OOB)

**Apply report sections**

1. Bridge ports synchronized  
2. Addressing & pool  
3. DHCP  
4. Hotspot / PPPoE / WiFi  
5. Anti-sharing  
6. Verification probes (optional ping/DNS)

---

## 16. Appendix C — Copy deck (ready for UI)

**Step 1 title:** Router details  
**Step 1 help:** “We save this when you continue. The portal slug becomes your customer Wi‑Fi login page.”

**Step 2 title:** Connect the router  
**Step 2 help:** “Run one command on the MikroTik. This page waits until Syntropy sees a secure management tunnel.”

**Wait banner (pending):** “Waiting for connection… Keep this tab open after you paste the command.”

**Wait banner (online):** “Router online. You can configure Hotspot, PPPoE, and ports next.”

**Step 3 title:** Hotspot & network services  
**Step 3 help:** “Choose which Ethernet/Wi‑Fi ports face customers. Never select your internet (WAN) port.”

**Detect help:** “Reads live interfaces from the router over the management tunnel.”

**Apply modal:** “This pushes bridge membership, IP pool, DHCP, and selected services to the router. The router must be online.”

**Success:** “Router configured. Customers on the selected ports should receive DHCP and see the captive portal.”

---

## 17. Summary recommendation

Build the **best system** as a **two-phase, three-step guided wizard**:

1. **Details** — identity and portal DNS with clear guidance.  
2. **Provisioning** — complete secure Phase-A `.rsc` (WAN, DNS, WG, firewall, RADIUS, bridge skeleton, DHCP, Hotspot profile, walled garden, hardening) + **hard wait until online**.  
3. **Hotspot & PPPoE** — detect ports, select LAN/WiFi, services, anti-sharing, subnet; **Apply** over WG with structured report.

Syntropy already owns Phase A and tunnel wait scaffolding. Closing the gap means **productizing the wait gate**, **completing script parameters (ports/DNS/LAN)**, and **shipping Phase B remote apply** with MikroTik security best practices.

This document is the blueprint for that system.

---

## Document history

| Date | Change |
| :--- | :--- |
| 2026-08-07 | Initial comprehensive design from `routersetup/` analysis + fleet bootstrap code review |
