# Product Requirements Document (PRD)

# Syntropy — The Unified Engine for Network Commerce

| Field | Value |
| :--- | :--- |
| **Document type** | Product Requirements Document (PRD) |
| **Product** | Syntropy |
| **Company** | Salanium Technologies |
| **Version** | `1.0.1` |
| **Status** | Draft for engineering kickoff |
| **Date** | 2026-08-04 |
| **Author** | Product / Engineering |
| **Supersedes (product scope)** | Prior informal PRDs; engineering detail remains in redesign authority where referenced |
| **Related design** | `docs/design/2026-08-03-syntropy-hld-interface-spec.md` (interfaces); `docs/2026-08-01-syntropy-system-redesign.md` (schema, RADIUS maps, saga clocks) |
| **Related research** | `docs/research/2026-08-03-syntropy-domain-research.md` |
| **Brand** | **Syntropy** by **Salanium Technologies** (ADR-0001); tagline *Order in the network.* · [Brand identity](../brand/syntropy-brand-identity.md) |
| **Primary market** | Nigeria — WISPs, estates, campuses, cybercafés, hotels, transport hubs |
| **Deployment modes** | (A) Multi-tenant Cloud SaaS · (B) Single-tenant Self-Host — operator tenant minting is closed by default on any public host and re-opened with `SYNTROPY_ALLOW_SIGNUP=1` ([ADR 0013](../adr/0013-tenant-provisioning-posture.md)); the customer portal is public in both |

---

## Document control

| Version | Date | Changes |
| :--- | :--- | :--- |
| 1.0.0 | 2026-08-03 | Initial standard PRD: SDLC structure, Go API + Next.js architecture, research-informed requirements |
| 1.0.1 | 2026-08-04 | Rebrand **Syntropy** / Salanium Technologies; suite language; hosts `*.syntropy.io` |
| 1.0.2 | 2026-09-30 | Native admin companion is specified separately: [Pulse mobile PRD](./2026-09-30-admin-mobile-prd.md). Gate and the agent desk stay on the web. |

**Reviewers (suggested):** Product Owner, Tech Lead (Go API), Frontend Lead (Next.js), Network/AAA Lead, Security.

**Approval gate:** PRD v1.0 approved before Phase 0 implementation begins.

---

## 1. Executive summary

**Syntropy** (Salanium Technologies) brings order to fragmented networks—unifying edge hardware, RADIUS authentication, and payment gateways into a single high-performance control plane.

It is a multi-tenant platform that lets WISP and WiFi operators **sell internet access**, **collect payment in NGN via tenant-owned Paystack keys (BYOK)**, and **enforce access on MikroTik networks** (Hotspot and PPPoE).

End users self-serve from **Syntropy Gate** (captive portal): pick a package, pay (card/USSD/bank transfer), and get online. Operators manage sites, routers, packages, agents, and P&L from the web dashboard, with fleet health in **Syntropy Pulse**. Cash agents sell vouchers against prepaid wallets and print thermal/PDF receipts.

### 1.1 The Syntropy Suite

| Product | Role |
| :--- | :--- |
| **Core** | Go API, PostgreSQL, KMS control plane |
| **Edge** | MikroTik agents, WireGuard/Tailscale tunnels, telemetry |
| **Gate** | Mobile-first captive portal |
| **Radius** | Managed FreeRADIUS AAA + limits |
| **Ledger** | Billing truth (Paystack/Stripe webhooks ↔ RADIUS accounting) |
| **Pulse** | Real-time sessions, bandwidth, network health |

**Architectural mandate (this PRD):**

- **All business capabilities** are exposed by **Syntropy Core** (Golang web API), including **Ledger** domain logic.
- The **Next.js web application** is the product UI for **Gate**, the admin control center, and the agent desk, and it consumes that API. The operator phone app is specified in the [Pulse mobile PRD](./2026-09-30-admin-mobile-prd.md) and is also only a client of this API.
- Network enforcement uses **Syntropy Radius** (FreeRADIUS, RADIUS-first) with optional RouterOS API socket mode for micro sites.
- **Syntropy Edge** routers behind **CGNAT** reach the cloud via **WireGuard reverse tunnels**.

Syntropy does **not** hold customer funds or act as a payment aggregator; settlement and KYC remain with each operator’s Paystack account.

---

## 2. Problem statement

### 2.1 Problem

Nigerian WISPs and hotspot operators typically stitch together:

- Manual voucher books or fragile MikroTik User Manager setups  
- Ad-hoc payment collection (POS agents, bank transfers without reconciliation)  
- No reliable auto-provision after Paystack success  
- Routers on CGNAT (5G/Starlink/fiber) that cannot accept inbound management  
- Separate tools for hotspot vs PPPoE broadband  

This causes **revenue leakage**, **slow time-to-access**, **agent fraud/overdraft**, and **ops blind spots**.

### 2.2 Opportunity

A single multi-tenant SaaS (and self-host option) that:

1. Turns payment into enforced network access within seconds (with controlled grace for bank transfer).  
2. Unifies Hotspot + PPPoE under one org, ledger, and fleet model.  
3. Gives agents safe prepaid wallets + printable vouchers.  
4. Works on real Nigerian last-mile constraints (CGNAT, Paystack, Termii DND SMS).

### 2.3 Product vision

> **Any Nigerian WISP can go live on Syntropy, plug in Paystack keys and MikroTik routers, and sell WiFi or broadband with automated AAA, zero monetary leakage, and multi-site visibility.**

---

## 3. Goals, success metrics, and non-goals

### 3.1 Product goals

| ID | Goal |
| :--- | :--- |
| G1 | Self-service Paystack checkout → network access in seconds for instant channels; controlled 5-minute grace for bank transfer. |
| G2 | Dual service plane: **Hotspot (WiFi)** and **PPPoE (broadband)** from one organization. |
| G3 | Robust reseller channel: prepaid agent wallets, batch vouchers, thermal BLE + A4 PDF. |
| G4 | Multi-site fleet management behind CGNAT via WireGuard reverse tunnels. |
| G5 | Zero monetary leakage: integer kobo, double-entry ledgers, idempotent webhooks, atomic wallet debit. |
| G6 | Multi-channel notifications: Termii DND SMS, WhatsApp, Telegram. |
| G7 | Session resilience: restore access across randomized MAC / browser loss. |
| G8 | Clean split: **Go API owns all services**. **Next.js** owns Gate, the admin control center, and the agent desk. Pulse on the phone is a second client of the same API. |

### 3.2 Success metrics (KPIs / SLIs)

| Metric | Target (Phase 1–2 production) | Measurement |
| :--- | :--- | :--- |
| Card/USSD: payment success → entitlement active | **p95 ≤ 10s** | Webhook received → RADIUS row + outbox done |
| Webhook HTTP ACK latency | **p95 ≤ 500ms** | Ingress → 2xx response |
| Grace bank-transfer path: free-bandwidth abuse rate | **&lt; 0.5%** of grace grants unpaid after intent expiry | Grace grants vs paid conversion |
| Double-grant / double-debit incidents | **0** per 10k payments | Ledger + entitlement audit |
| Agent wallet overdraft | **0** | Constraint + atomic debit tests |
| Captive portal package list load | **p95 ≤ 1.5s** (portal → Go API) | RUM / server metrics |
| WireGuard peer online visibility | Handshake stale alert **&lt; 2 min** after loss | `last_handshake_at` monitor |
| Platform availability (API) | **99.5%** monthly (SaaS) | Uptime probes |

### 3.3 Non-goals (Phase 1–4)

| Non-goal | Rationale |
| :--- | :--- |
| Payment aggregation / holding end-customer funds | BYOK only; reduces regulatory &amp; custody risk |
| Full TR-069 ACS / CPE management | Different product category |
| Field-worker ticketing / CRM suite | Defer; Telegram alerts sufficient early |
| WPA3-Enterprise 802.1X campus NAC | Future enterprise phase |
| Multi-currency / multi-country payments | NGN + Paystack first |
| Customer or agent native apps | Gate and the agent desk stay on responsive web. The operator phone app is [Pulse](./2026-09-30-admin-mobile-prd.md). |
| Non-MikroTik NAS as first-class (Cisco, etc.) | MikroTik-first market fit |

---

## 4. Personas and critical user journeys

### 4.1 Personas

| Persona | Role | Primary outcome |
| :--- | :--- | :--- |
| **Chidi** | End user (hotspot) | Pays NGN package → online quickly; can restore if MAC changes |
| **Ngozi** | Home PPPoE subscriber | Gets username/password after payment; stays online for plan duration |
| **Alhaji Usman** | WISP owner / org admin | Configures Paystack, packages, multi-site revenue &amp; expense P&amp;L, staff RBAC |
| **Funke** | POS / kiosk agent | Debits wallet → issues voucher → prints 58mm receipt or PDF grid |
| **Tunde** | Network sysadmin | Onboards routers via scripts, RADIUS AAA, WireGuard tunnels, rate limits |

### 4.2 Critical journeys (must work)

#### CJ-1 — Instant hotspot purchase (card / USSD)

1. Chidi joins SSID → captive portal (**Syntropy Gate**, `gate.*`) loads packages for that router/site.  
2. Selects package → Next.js calls Go API → PaymentIntent created (price snapshot in kobo).  
3. Paystack checkout opens (tenant public key).  
4. On `charge.success` webhook → Go API verifies HMAC with **tenant secret** → records payment → creates entitlement → writes RADIUS → optional CoA if already on grace.  
5. Portal polls status / receives push → shows “Connected” + restore instructions.

**Acceptance:** From verified payment to usable access ≤ 10s p95; no double entitlement for same `paystack_transaction_id`.

#### CJ-2 — Bank transfer with three clocks

1. Chidi chooses bank transfer → PaymentIntent + VA details.  
2. After intent exists, system may grant **grace access** (default 5 min) rate-limited.  
3. If NIBSS webhook arrives while grace active → upgrade to full paid entitlement.  
4. If grace ends before pay → revoke access; intent still open until expiry (1h default).  
5. Late fulfill window (7d after paid) allows ops retry if provision stuck.

**Acceptance:** Unpaid grace cannot exceed policy; paid after grace still fulfills within late window; no free permanent access.

#### CJ-3 — Agent voucher sale

1. Funke tops up wallet (owner credit) or has balance.  
2. Issues voucher batch for package; wallet debited **atomically** with ledger row.  
3. Prints BLE thermal receipt or downloads A4 PDF grid.  
4. Buyer redeems code on portal → entitlement or account top-up.

**Acceptance:** Concurrent debit cannot go negative; each code redeems once; print data never exposes full secret if hashed at rest.

#### CJ-4 — Router onboard (CGNAT)

1. Tunde creates site + router in admin UI.  
2. Downloads `.rsc` / WG peer config from Go API.  
3. Router establishes WG reverse tunnel; hub shows online.  
4. RADIUS (or socket mode) path verified with test auth.

**Acceptance:** Router `last_handshake_at` updates; test user gets correct Session-Timeout / rate limit.

#### CJ-5 — Owner monitoring

1. Usman sees revenue by site/package/channel.  
2. Logs expenses (bandwidth, diesel, tower rent).  
3. Receives Telegram alert on tunnel down / large sales.

**Acceptance:** P&amp;L report = sum payments − expenses for date range; alerts within 2 minutes of tunnel stale.

---

## 5. Scope

### 5.1 In scope (Phases 0–4)

- Multi-tenant **Organization** root: members, sites, routers, packages, agents, credentials  
- Paystack **BYOK** checkout + webhooks + payment/entitlement saga  
- Hotspot RADIUS fulfillment + PPPoE broadband plane  
- Grace bank-transfer policy (three clocks)  
- Agent wallets, vouchers (direct + top-up), BLE/PDF print support in UI  
- Comms: Termii DND SMS, WhatsApp, Telegram bot  
- WireGuard hub peer management + router status  
- Expense ledger + basic revenue reports  
- Next.js apps: captive portal, admin, agent console  
- Go API: all REST (and webhook) surfaces + background workers  
- Cloud SaaS + documented self-host path  

### 5.2 Out of scope

See §3.3. Additionally: white-label mobile SDKs, marketplace of third-party packages, automatic ISP license compliance filings.

---

## 6. System architecture

### 6.1 Architectural principle

> **The Golang web API is the system of record and the only service façade.**  
> **Next.js never talks to PostgreSQL, FreeRADIUS, Paystack secret APIs, or routers directly.**

```
┌──────────────────────────────────────────────────────────────────────────┐
│                         Clients (browsers / PWA)                          │
│  Captive Portal │ Admin Dashboard │ Agent Console  (all Next.js)         │
└─────────────────────────────┬────────────────────────────────────────────┘
                              │ HTTPS JSON REST (+ optional WebSocket)
                              │ Cookie/JWT auth · CORS · org context
┌─────────────────────────────▼────────────────────────────────────────────┐
│                     Syntropy Go Web API (Golang 1.22+)                    │
│  Framework: Chi · Modules (logical packages, one deployable API):        │
│  Auth · Orgs · Sites/Fleet · Packages · Portal · Payments · Webhooks     │
│  Entitlements · RADIUS Writer · Agents/Vouchers · Comms · Admin Reports  │
│  Secrets/KMS · WireGuard Peers · Health                                  │
│                                                                          │
│  Side processes (same codebase or workers):                              │
│  Outbox dispatcher · Grace/expiry sweeper · Comms sender · Tunnel health │
└───┬──────────┬──────────┬──────────┬──────────┬──────────────────────────┘
    │          │          │          │          │
    ▼          ▼          ▼          ▼          ▼
 PostgreSQL  FreeRADIUS  WireGuard  KMS/DEKs  External APIs
 16+PgBouncer SQL AAA     Hub        envelope  Paystack · Termii
                          │                    WhatsApp · Telegram
                          │ reverse WG + keepalive 25s
                          ▼
                   MikroTik NAS fleet
                   Hotspot · PPPoE · RADIUS · RouterOS API (socket mode)
```

### 6.2 Component responsibilities

| Component | Responsibility | Must not |
| :--- | :--- | :--- |
| **Next.js web app** | UI/UX, captive portal rendering, Paystack **public** checkout init UX, BLE print, charts, forms | Hold secrets; enforce money rules; write RADIUS; verify webhooks |
| **Go Web API** | AuthZ/AuthN, multi-tenancy, all mutations, Paystack secret calls, webhook verification, saga, ledgers, RADIUS SQL, CoA trigger, outbox, encryption | Embed product UI |
| **PostgreSQL** | App domain data, outbox, ledgers | Store plaintext Paystack secrets |
| **FreeRADIUS** | Auth/Acct for Hotspot &amp; PPPoE; CoA/DM origin | Own business pricing logic |
| **WireGuard hub** | Reachability to CGNAT routers | Terminate customer internet traffic (mgmt plane only) |
| **Workers** | Async provision, SMS, revoke, sweepers | Accept unauthenticated public traffic |

### 6.3 Deployment modes

| Mode | AAA | Fulfillment | Use case |
| :--- | :--- | :--- | :--- |
| **R1 RADIUS** (default) | FreeRADIUS + SQL | `radcheck`/`radreply` (+ CoA/DM) | Busy sites, multi-router, PPPoE |
| **S1 Socket** (micro) | RouterOS API over WG | Hotspot user / binding | Single low-end router &lt;50 concurrent |

### 6.4 Hostnames (SaaS reference)

| Host | Serves |
| :--- | :--- |
| `api.syntropy.io` | **Core** — Go Web API + Paystack webhooks (**Ledger**) |
| `gate.syntropy.io` | **Gate** — Next.js captive portal |
| `app.syntropy.io` | Next.js admin + agent + **Pulse** |
| `radius.syntropy.io` | **Radius** — FreeRADIUS Auth/Acct |

Self-host may collapse hosts behind one reverse proxy; **API boundary remains**.

### 6.5 API style

- REST JSON over HTTPS  
- Version prefix: `/v1/...`  
- Auth: Bearer JWT (members/agents) or portal session tokens; webhook routes use path token + signature  
- Idempotency-Key header on money-mutating POSTs  
- Problem+JSON or consistent error envelope: `{ "error": { "code", "message", "details?" } }`  
- Org context: JWT claim `org_id` + resource ownership checks (never trust client-only org id)

---

## 7. Functional requirements

Priority: **P0** = launch critical · **P1** = soon after · **P2** = later in roadmap.

### 7.1 Identity, tenancy, RBAC

| ID | Priority | Requirement |
| :--- | :--- | :--- |
| FR-AUTH-01 | P0 | Users authenticate via email/password (or magic link) against Go API; Next.js stores session/JWT securely (httpOnly cookie preferred). |
| FR-AUTH-02 | P0 | Tenancy root is **Organization**. All business entities belong to an org. |
| FR-AUTH-03 | P0 | Roles: `owner`, `admin`, `cashier`, `viewer` with least-privilege API enforcement. |
| FR-AUTH-04 | P0 | Agents authenticate separately (phone/PIN or invite link); scoped to agent wallet &amp; voucher APIs only. |
| FR-AUTH-05 | P1 | Audit log of admin actions (credential update, wallet top-up, entitlement revoke). |

### 7.2 Sites, routers, fleet

| ID | Priority | Requirement |
| :--- | :--- | :--- |
| FR-FLT-01 | P0 | CRUD sites and routers under org. |
| FR-FLT-02 | P0 | Each router has `enforcement_mode`: `radius` \| `socket`. |
| FR-FLT-03 | P0 | Go API generates WireGuard peer config + MikroTik `.rsc` bootstrap (walled garden domains, RADIUS client, WG). |
| FR-FLT-04 | P0 | Track router online status via WG handshake / heartbeat. |
| FR-FLT-05 | P1 | Alert owner (Telegram) when tunnel stale beyond threshold. |

### 7.3 Packages

| ID | Priority | Requirement |
| :--- | :--- | :--- |
| FR-PKG-01 | P0 | Packages: name, `service_type` hotspot\|pppoe, `price_kobo` (int64, min 5000), duration, optional data bytes, rate_limit string, shared_users, active flag. |
| FR-PKG-02 | P0 | Portal lists only active packages for the resolved router/site. |
| FR-PKG-03 | P0 | PaymentIntent stores **immutable package_snapshot** at creation. |

### 7.4 Portal &amp; payments

| ID | Priority | Requirement |
| :--- | :--- | :--- |
| FR-PAY-01 | P0 | Create PaymentIntent: org, router, package, amount snapshot, optional phone/email/MAC/IP, unique paystack_reference. |
| FR-PAY-02 | P0 | Initialize Paystack transaction using **tenant secret** server-side; return public checkout params to Next.js. |
| FR-PAY-03 | P0 | Per-org webhook endpoint with unique path token; verify `x-paystack-signature` HMAC-SHA512 with tenant secret. |
| FR-PAY-04 | P0 | On verified `charge.success`: idempotent payment row; transition intent → paid → fulfillment_pending → fulfilled. |
| FR-PAY-05 | P0 | All amounts int64 kobo; currency NGN. |
| FR-PAY-06 | P0 | Bank-transfer path implements three clocks: grace (5m), intent expiry (1h), late fulfill (7d) — configurable per org policy JSON. |
| FR-PAY-07 | P0 | Grace access only after PaymentIntent created; rate-limited per MAC/IP/phone. |
| FR-PAY-08 | P0 | Webhook handler ACKs quickly; heavy work via transactional outbox. |
| FR-PAY-09 | P1 | Manual verify endpoint (support) using Paystack verify API. |
| FR-PAY-10 | P1 | Handle rejected/expired/refunded/disputed states with revoke path where applicable. |

### 7.5 Entitlements &amp; AAA

| ID | Priority | Requirement |
| :--- | :--- | :--- |
| FR-ENT-01 | P0 | Entitlement is access identity (UUID); MAC is session binding only. |
| FR-ENT-02 | P0 | On fulfill: write RADIUS attributes (Session-Timeout remaining, Mikrotik-Rate-Limit, byte limits, interim 120s). |
| FR-ENT-03 | P0 | PPPoE: provision username/password + Framed-IP/Pool attributes per package. |
| FR-ENT-04 | P0 | CoA/DM on grace→paid upgrade and on revoke/expiry where NAS supports incoming RADIUS. |
| FR-ENT-05 | P0 | Restore token (hashed at rest); portal can re-bind session with token + optional phone OTP. |
| FR-ENT-06 | P0 | NAS absolute Session-Timeout ensures offline enforcement if tunnel drops. |
| FR-ENT-07 | P1 | Accounting updates `bytes_used`; auto-revoke on data exhaustion. |

### 7.6 Agents, vouchers, print

| ID | Priority | Requirement |
| :--- | :--- | :--- |
| FR-AGT-01 | P0 | Agent wallet balance ≥ 0 always (DB check + atomic debit). |
| FR-AGT-02 | P0 | Wallet ledger double-entry style rows with idempotency_key. |
| FR-AGT-03 | P0 | Batch voucher generation; codes stored hashed; hint for print. |
| FR-AGT-04 | P0 | Voucher redeem: create entitlement **or** top-up active account (org policy). |
| FR-AGT-05 | P0 | Next.js supports Web Bluetooth ESC/POS print payload from API print data. |
| FR-AGT-06 | P0 | A4 PDF voucher grid export (generated server-side or client from API data). |
| FR-AGT-07 | P1 | Commission rate display/reporting (optional auto-calc on issue). |

### 7.7 Comms

| ID | Priority | Requirement |
| :--- | :--- | :--- |
| FR-COM-01 | P0 | Termii DND SMS for receipts and restore links (international 234 format). |
| FR-COM-02 | P1 | WhatsApp receipt + expiry warnings (24h / 3h). |
| FR-COM-03 | P1 | Telegram bot: sales pings, tunnel alerts, basic commands (`/sales`, `/users`, `/routers`). |
| FR-COM-04 | P0 | Notification audit log (channel, recipient, event, status). |

### 7.8 Finance &amp; reporting

| ID | Priority | Requirement |
| :--- | :--- | :--- |
| FR-FIN-01 | P0 | Payment ledger completeness for all successful charges. |
| FR-FIN-02 | P1 | Expense ledger categories: bandwidth_transit, tower_rent, electricity_fuel, hardware, staff_salary, other. |
| FR-FIN-03 | P1 | Dashboard: revenue by site/package/channel/day; gross vs expenses. |

### 7.9 Admin UX (Next.js)

| ID | Priority | Requirement |
| :--- | :--- | :--- |
| FR-UI-01 | P0 | Org onboarding: create org, invite members, paste Paystack keys (secret never re-displayed plaintext). **Create-org entry point is posture-gated:** `/get-started` offers the form only when `SYNTROPY_ALLOW_SIGNUP=1`, otherwise ops mints the tenant with `provision-admin` ([ADR 0013](../adr/0013-tenant-provisioning-posture.md)). |
| FR-UI-02 | P0 | Package, site, router management screens. |
| FR-UI-03 | P0 | Live payment/entitlement lists with status filters. |
| FR-UI-04 | P0 | Agent management + wallet top-up (owner/admin). |
| FR-UI-05 | P0 | Captive portal mobile-first, walled-garden compatible assets. |
| FR-UI-06 | P1 | PWA installability for agents. |

### 7.10 Go API surface (capability catalog)

All of the following are **Go API** endpoints (illustrative resource groups; OpenAPI is engineering deliverable):

| Group | Examples |
| :--- | :--- |
| Auth | `POST /v1/auth/login`, `POST /v1/auth/refresh`, `POST /v1/auth/logout` |
| Orgs / members | `GET/PATCH /v1/orgs/me`, members CRUD |
| Credentials | `PUT /v1/orgs/me/paystack`, `PUT /v1/orgs/me/comms` |
| Sites / routers | CRUD + `POST /v1/routers/{id}/bootstrap` |
| Packages | CRUD |
| Portal | `GET /v1/portal/{routerSlug}/packages`, `POST /v1/portal/intents`, `GET /v1/portal/intents/{id}`, `POST /v1/portal/redeem`, `POST /v1/portal/restore` |
| Webhooks | `POST /v1/webhooks/paystack/{pathToken}` |
| Entitlements | list, revoke, extend (admin) |
| Agents / wallets / vouchers | top-up, issue batch, list, void |
| Reports | revenue, expenses, P&amp;L |
| Fleet health | router status, WG peers |
| System | `GET /healthz`, `GET /readyz` |

**Next.js** implements pages/forms that call these only.

---

## 8. Domain model (product view)

```
Organization
  ├── members[] (role)
  ├── paystack_credential (encrypted secret, public key, webhook token)
  ├── comms_config (Termii, WhatsApp, Telegram — encrypted secrets)
  ├── sites[] → routers[] (wg peer, nas secret, enforcement_mode)
  ├── packages[] (hotspot | pppoe)
  ├── agents[] → wallet_ledger[]
  ├── payment_intents[] → payments[]
  ├── entitlements[] → session_bindings
  ├── vouchers[]
  ├── expense_ledger[]
  ├── notification_logs[]
  └── outbox[]
```

**Key invariants**

1. Money fields are **int64 kobo** only.  
2. Secrets encrypted with KMS envelope (ciphertext + wrapped DEK).  
3. Payment references and Paystack transaction IDs unique.  
4. Wallet balance never negative.  
5. Package price/duration for a paid intent come from **snapshot**, not live package row.  
6. Entitlement status transitions are explicit; revoke is irreversible except new grant.

Canonical DDL: redesign doc §9 (may evolve via migrations; PRD owns product meaning).

---

## 9. Payment → access saga (product rules)

### 9.1 PaymentIntent states

```
created → checkout_opened → awaiting_customer_payment
  → grace_active (bank transfer optional path)
  → paid → fulfillment_pending → fulfilled
  → grace_expired | payment_rejected | expired | refunded | disputed
```

### 9.2 Three clocks

| Clock | Default | Purpose |
| :--- | :--- | :--- |
| `grace_access_until` | now + 5 min | Temporary access while waiting for bank webhook |
| `payment_intent_expires_at` | now + 1 h | Auto-expire unpaid intent / VA window |
| `late_fulfill_until` | paid_at + 7 d | Support retry for stuck provision |

### 9.3 Outbox event types (minimum)

`provision`, `upgrade`, `revoke`, `send_sms`, `send_whatsapp`, `send_telegram`, `coa_disconnect`

---

## 10. Network / AAA product requirements

| ID | Requirement |
| :--- | :--- |
| FR-NET-01 | Walled garden includes portal, API, Paystack, major Nigerian rails (see redesign §8.2). OS captive-probe hosts must **not** be walled-garden so HTTP intercept still opens the splash. |
| FR-NET-02 | Hotspot maps duration → Session-Timeout (remaining); rate → Mikrotik-Rate-Limit; data → Recv/Xmit limits. |
| FR-NET-03 | PPPoE maps Framed-Protocol/PPP, Service-Type, Framed-IP or pool. |
| FR-NET-04 | Acct-Interim-Interval default 120 seconds. |
| FR-NET-05 | Socket mode implements equivalent create/disable of hotspot users via RouterOS API over WG. |

---

## 11. Non-functional requirements

### 11.1 Security

| ID | Requirement |
| :--- | :--- |
| NFR-SEC-01 | TLS everywhere on public edges. |
| NFR-SEC-02 | Paystack secrets, router API passwords, RADIUS secrets, comms tokens: KMS envelope encryption at rest. |
| NFR-SEC-03 | Webhook signature verification mandatory before state change. |
| NFR-SEC-04 | Portal rate limits: intent creation, grace grants, redeem attempts. |
| NFR-SEC-05 | RBAC enforced in Go middleware; no “UI-only” permission gates. |
| NFR-SEC-06 | Voucher codes hashed (e.g. SHA-256/argon); one-time redeem under transaction lock. |
| NFR-SEC-07 | NDPR-aware: minimize PII; retention policy for MAC/phone/logs documented. |
| NFR-SEC-08 | Self-host secrets via env + local KMS/Vault-compatible interface. |

### 11.2 Reliability &amp; scale

| ID | Requirement |
| :--- | :--- |
| NFR-REL-01 | Transactional outbox for all side effects after money events. |
| NFR-REL-02 | Idempotent consumers (payment insert, provision). |
| NFR-REL-03 | Design for multi-router orgs; RADIUS path target ≥ 1k concurrent sessions per large site (capacity test Phase 2). |
| NFR-REL-04 | PgBouncer in SaaS; connection limits documented. |
| NFR-REL-05 | Graceful degradation: if SMS fails, payment/fulfill still succeeds; notification retried. |

### 11.3 Performance

See §3.2 SLIs. API list endpoints paginated; portal package list cacheable short TTL per router.

### 11.4 Observability

| ID | Requirement |
| :--- | :--- |
| NFR-OBS-01 | Structured logs with `request_id`, `org_id`, `intent_id`. |
| NFR-OBS-02 | Metrics: webhook count, provision latency, outbox lag, WG peers online. |
| NFR-OBS-03 | Tracing optional (OpenTelemetry) for payment saga path. |

### 11.5 Accessibility &amp; UX

Captive portal usable on low-end Android; large tap targets; works on slow 3G; English first (Hausa/Yoruba/Igbo copy later — P2).

---

## 12. Integrations

| System | Direction | Notes |
| :--- | :--- | :--- |
| **Paystack** | Outbound API + inbound webhooks | BYOK per org; amounts kobo |
| **Termii** | Outbound SMS | `channel=dnd` for transactional |
| **WhatsApp Business API** | Outbound | Receipts, expiry |
| **Telegram Bot API** | Outbound + inbound commands | Owner ops |
| **FreeRADIUS** | SQL write + CoA | Hotspot &amp; PPPoE |
| **MikroTik RouterOS** | API (socket mode), RADIUS client | WG tunnel |
| **KMS** | Envelope encrypt/decrypt | Cloud KMS or self-host Vault |

---

## 13. Data &amp; privacy

- Store only PII needed for access restore and receipts (phone, optional email, MAC).  
- Export/delete org data on owner request (SaaS) — P1 process.  
- No card PANs ever touch Syntropy (Paystack checkout).  
- Backup encrypted; RPO ≤ 24h, RTO ≤ 4h (SaaS targets) — refine in ops runbook.

---

## 14. Delivery roadmap (SDLC phases)

Aligned with redesign phases; PRD maps **requirements → releases**.

| Phase | Timebox | Deliverables | Exit criteria |
| :--- | :--- | :--- | :--- |
| **Phase 0 — Foundations** | Week 1 | Repo monorepo layout; Go API skeleton (Chi); Next.js apps shell; org/site/router schema; KMS encrypt; WG hub skeleton; CI lint/test | Org CRUD + encrypted credential store demo |
| **Phase 1 — Pay &amp; RADIUS** | Weeks 2–3 | PaymentIntent, Paystack BYOK webhook, entitlement, FreeRADIUS writer, portal packages + checkout UI | CJ-1 green on staging lab MikroTik |
| **Phase 2 — Grace &amp; comms** | Weeks 4–5 | Three-clock grace, revoke, Termii SMS, Telegram alerts, restore token | CJ-2 green; SMS receipt on paid |
| **Phase 3 — Agents &amp; P&amp;L** | Weeks 6–7 | Wallet ledger, vouchers, BLE/PDF UI, expense ledger, basic reports | CJ-3 green; no overdraft under load test |
| **Phase 4 — PPPoE &amp; socket** | Week 8 | PPPoE plane, IP pools, socket mode fallback | CJ-4 + PPPoE auth lab pass |

### 14.1 SDLC quality gates (every phase)

1. **Requirements** traced to tests (this PRD IDs).  
2. **Design** for money/RADIUS paths reviewed.  
3. **Implementation** behind feature flags if needed.  
4. **Unit tests** for ledger/idempotency/state machine.  
5. **Integration tests** against Paystack test mode + RADIUS lab.  
6. **Security check** secret handling + webhook verify.  
7. **Staging demo** of persona journey.  
8. **Release notes** + migration scripts.

---

## 15. Acceptance criteria (release readiness)

### MVP (end of Phase 2)

- [ ] Owner can create org, save Paystack keys, create site/router/package.  
- [ ] Captive portal shows packages and completes card payment → online access.  
- [ ] Bank transfer grace grants and upgrades/revokes correctly.  
- [ ] Webhook replay does not double-provision.  
- [ ] Restore flow works after MAC change.  
- [ ] Termii receipt SMS sent on success (or logged failure with retry).  
- [ ] Next.js never requires server-side Paystack secret.  
- [ ] Go API OpenAPI published for portal + admin used routes.

### GA (end of Phase 4)

- [ ] Agent voucher + wallet + print.  
- [ ] Expense + revenue report.  
- [ ] PPPoE subscribe/auth path.  
- [ ] Socket mode on micro router.  
- [ ] Tunnel down Telegram alert.  
- [ ] Self-host compose/docs smoke test.  
- [ ] Load test: 100 concurrent portal checkouts on staging.  
- [ ] Security review sign-off.

---

## 16. Risks and mitigations

| Risk | Impact | Mitigation |
| :--- | :--- | :--- |
| Delayed NIBSS webhooks | Free bandwidth / angry users | Three clocks; rate-limited grace; clear UI copy |
| MAC randomization | Lost sessions | Entitlement UUID + restore token + phone |
| Webhook at-least-once | Double access / double SMS | Idempotent keys; outbox dedupe |
| CGNAT tunnel flaps | Stuck provisions | Local Session-Timeout; queue provision retry; socket fallback |
| Agent fraud | Wallet drain | Atomic debit; role separation; audit log |
| Secret leak from DB dump | Account takeover | KMS envelope; key rotation procedure |
| Captive portal HTTPS/cert issues | Checkout fail | Document cert strategy; walled garden includes API/Paystack |
| Scope creep (ticketing, ACS) | Slip | Non-goals enforced in roadmap reviews |

---

## 17. Open questions

| # | Question | Owner | Default if unanswered |
| :--- | :--- | :--- | :--- |
| OQ-1 | SaaS billing model for Syntropy itself (per router vs %)? | Product | Defer; manual invoicing first |
| OQ-2 | Single Next.js app with route groups vs split apps? | Frontend | One app, route groups `/portal` `/app` |
| OQ-3 | Auth provider (native vs Clerk/Auth.js)? | Tech Lead | Native Go JWT first |
| OQ-4 | WhatsApp via Termii vs Meta Cloud API direct? | Eng | Termii where possible; Meta if needed |
| OQ-5 | Soft delete vs hard delete for orgs? | Product | Soft delete + purge job |
| OQ-6 | Multi-router entitlement roaming within site? | Network | Site-scoped optional P1 |

---

## 18. Dependencies

- Paystack merchant accounts per WISP (KYC).  
- Termii account (DND route enabled).  
- MikroTik RouterOS with Hotspot/PPPoE + RADIUS incoming.  
- Cloud VM for SaaS API, Postgres, FreeRADIUS, WG hub.  
- Domain + TLS certificates.  
- Lab hardware for AAA integration tests.

---

## 19. Glossary

| Term | Definition |
| :--- | :--- |
| **BYOK** | Bring Your Own Key — tenant stores their Paystack keys; Syntropy does not settle funds |
| **Entitlement** | Server-side right to access for a time/data/rate window |
| **Kobo** | NGN minor unit (100 kobo = ₦1); stored as int64 |
| **NAS** | Network Access Server (MikroTik) |
| **Outbox** | Transactional table of async events published after commit |
| **PPPoE** | Point-to-Point Protocol over Ethernet — broadband sessions |
| **RADIUS** | AAA protocol for auth/accounting; CoA/DM for mid-session change |
| **Grace** | Short temporary access while bank transfer is pending |

---

## 20. Appendices

### A. Mapping to redesign document

| Redesign section | PRD use |
| :--- | :--- |
| KD-1…KD-17 | Architecture constraints (§6, §11) |
| Personas | §4 |
| Schema DDL | Engineering implementation of §8 |
| RADIUS attribute table | FR-NET + Phase 1/4 |
| Three clocks | FR-PAY-06, §9 |
| Phases | §14 |

### B. Research summary (one-liners)

- Regional WISP platforms validate dual Hotspot/PPPoE + MikroTik + local payments.  
- Paystack: HMAC-SHA512 webhooks, kobo amounts, bank transfer needs webhook-centric design.  
- FreeRADIUS CoA/DM required for graceful upgrade/revoke.  
- WireGuard PersistentKeepalive 25s is standard for CGNAT reverse reachability.  
- Termii DND is correct channel for Nigerian transactional SMS.

### C. Suggested monorepo layout

```
/
  apps/
    web/                 # Next.js (portal + admin + agent)
  services/
    api/                 # Go Web API + workers
  deploy/
    compose/             # self-host
    radius/
    wireguard/
  docs/                  # Full SDLC set — see docs/README.md
    prd/
    design/
    api/
    domain/
    adr/
    implementation/
    ops/
    standards/
    test/
    research/
```

### D. Requirement ID index (quick)

`FR-AUTH-*` · `FR-FLT-*` · `FR-PKG-*` · `FR-PAY-*` · `FR-ENT-*` · `FR-AGT-*` · `FR-COM-*` · `FR-FIN-*` · `FR-UI-*` · `FR-NET-*` · `NFR-SEC-*` · `NFR-REL-*` · `NFR-OBS-*`

---

## 21. Approval

| Role | Name | Date | Signature |
| :--- | :--- | :--- | :--- |
| Product Owner | | | |
| Engineering Lead | | | |
| Security | | | |

---

*End of PRD v1.0.0 — Syntropy*
