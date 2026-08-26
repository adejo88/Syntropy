# System Architecture & Interface Specification (HLD) — Syntropy

| Field | Value |
| :--- | :--- |
| **Document type** | High-Level Design / System Architecture & Interface Specification (HLD / SAIS) |
| **Product** | Syntropy (technical product ID) |
| **Version** | `1.2.0` |
| **Status** | Draft (revised post design re-review) |
| **Date** | 2026-08-03 |
| **Author** | Engineering / Systems Architecture |
| **SDLC position** | Next after approved PRD; engineering authority for **component boundaries and interface contracts** |
| **Primary requirements** | `docs/prd/2026-08-03-syntropy-prd.md` (v1.0.0) |
| **Engineering depth** | `2026-08-01-syntropy-system-redesign.md` (v4.1.0) — schema, RADIUS maps, saga clocks |
| **Domain research** | `docs/research/2026-08-03-syntropy-domain-research.md` |
| **Brand note** | **Product = Syntropy**; **company = Salanium Technologies** (ADR-0001, 2026-08-04). Suite: Core, Edge, Gate, Radius, Ledger, Pulse. Retired: NairaFi, JostiFi. Interface IDs and path shapes are stable under this brand. |

**Audience:** Senior engineers implementing Go API, Next.js UI, FreeRADIUS, WireGuard hub, and MikroTik provisioning. This document is implementable without re-reading the full redesign dump for *who talks to whom*. Schema column-level DDL remains in the redesign doc (with HLD-flagged follow-ups); this HLD owns **protocols, payloads, ownership, timeouts, and failure modes**.

**Revision note (v1.2.0):** Shared Hotspot credential handoff for paid / grace / voucher / restore; FreeRADIUS catch-all + per-org secret client recipe; webhook REST catalog; admin credential re-issue; entitlement status alignment; PR phase header fix. Builds on v1.1.0 hybrid AAA and CJ-1 login freezes.

---

## 1. Overview

Syntropy is a multi-tenant Nigerian WiFi & WISP broadband monetization platform. Operators sell Hotspot (WiFi) and PPPoE (broadband) access, collect NGN via **tenant-owned Paystack keys (BYOK)**, and enforce sessions on **MikroTik** NAS devices through a centralized control plane.

This HLD defines the **runtime component catalog**, **deployment topology**, and a full **interface catalog** for every edge between:

- Next.js web app (portal / admin / agent)
- Go Web API (system of record)
- PostgreSQL 16 (app domain + FreeRADIUS SQL)
- FreeRADIUS (Auth 1812 / Acct 1813; CoA·DM via hub)
- MikroTik RouterOS (Hotspot + PPPoE + RADIUS client + optional API)
- WireGuard hub (CGNAT reverse tunnels + CoA egress)
- Paystack, Termii, WhatsApp, Telegram
- Background workers (outbox, grace/expiry, accounting sync, tunnel health)

**Architectural mandate (from PRD):** The **Golang Web API is the only service façade**. Next.js never talks to PostgreSQL, FreeRADIUS, Paystack secrets, or routers. Money is **int64 kobo**. Side effects after money events use a **transactional outbox**.

### 1.1 Normative network placement (freeze)

| Traffic | Path | Public edge? |
| :--- | :--- | :--- |
| RADIUS **Access** (UDP 1812) | NAS → FreeRADIUS | **Yes** — SaaS exposes UDP 1812 |
| RADIUS **Accounting** (UDP 1813) | NAS → FreeRADIUS | **Yes** — SaaS exposes UDP 1813 |
| RADIUS **CoA/DM** (UDP 1700) | Hub-agent → NAS over WG | **No** — never requires public NAS inbound |
| RouterOS API (TCP 8728/8729) | Hub/API path → NAS over WG | **No** |
| WireGuard (UDP 51820) | NAS → hub | **Yes** — hub public UDP only |
| HTTPS API/webhooks | Internet → `api.*` | **Yes** |

Rationale: CGNAT NAS can **initiate** Auth/Acct to a well-known cloud endpoint. Cloud cannot open connections to NAS public IP; CoA and RouterOS API therefore ride the **WG reverse tunnel**.

---

## 2. Background & Motivation

### 2.1 Current state / pain points

Nigerian WISPs stitch voucher books, fragile User Manager setups, unreconciled bank transfers, and CGNAT-blocked management into brittle ops. Pain points that drive this design:

| Pain | Architectural response |
| :--- | :--- |
| Payment does not auto-provision | Paystack webhook → saga → RADIUS SQL + CoA-over-WG |
| CGNAT blocks inbound management / CoA | WireGuard reverse tunnels; CoA from hub-agent |
| MAC randomization breaks sessions | Entitlement UUID identity; MAC is binding only; restore token |
| Bank transfer delay (NIBSS) | Three-clock grace model; rate-limited temporary access |
| Agent overdraft / fraud | Atomic wallet debit + append-only wallet ledger |
| Dual product (café WiFi + home PPPoE) | One org, two service planes, shared ledger |

### 2.2 Why a dedicated HLD

The PRD states *what* must work and *which component owns* capability. The redesign states *schema and attribute maps*. Engineers still need a single place that answers:

1. Exact transport, auth, and payload for each peer edge  
2. Who initiates, who owns protocol versioning, what fails open vs closed  
3. Sequence of messages for CJ-1…CJ-5 and grace→CoA upgrade  
4. Ordered PR plan to land interfaces without circular dependencies  

That is this document.

---

## 3. Goals & Non-Goals

### 3.1 Goals (this HLD)

| ID | Goal |
| :--- | :--- |
| HLD-G1 | Catalog every runtime component with **must / must-not** boundaries |
| HLD-G2 | Specify every interface edge with transport, auth, contract, timeout, failure mode, ownership |
| HLD-G3 | Sequence critical journeys (CJ-1…CJ-5 + CoA upgrade) at message level |
| HLD-G4 | Compare R1 RADIUS vs S1 Socket at **interface** level |
| HLD-G5 | Produce implementable REST path groups, RADIUS attribute examples, CoA triggers, Hotspot login handoff |
| HLD-G6 | Trace PRD FR-* / NFR-* → interface IDs; ordered PR plan for foundation |

### 3.2 Non-goals (this document)

| Non-goal | Owner document / phase |
| :--- | :--- |
| Full OpenAPI YAML for every field | Phase 1 engineering deliverable; this HLD defines groups + envelopes |
| Final column-level DDL migrations | Redesign §9 is authority; HLD flags follow-up columns |
| SaaS pricing of Syntropy itself | PRD OQ-1 |
| Field ticketing, TR-069 ACS, non-MikroTik NAS | PRD non-goals |
| Detailed RouterOS CLI runbook for every board | Ops runbook; bootstrap contract is Appendix A |

---

## 4. Component Catalog

| Component | Runtime | Responsibility | Must not |
| :--- | :--- | :--- | :--- |
| **C-WEB** Next.js web app | Node/edge or Node server | Captive portal UI, admin, agent console; Paystack **public** checkout UX; Hotspot login form POST; BLE ESC/POS print; charts/forms | Hold Paystack secrets; write RADIUS; verify webhooks; connect to PostgreSQL; call RouterOS |
| **C-API** Go Web API | Go 1.22+ binary (Chi) | AuthN/AuthZ, multi-tenancy, all mutations, Paystack secret API, webhook verify, saga, ledgers, RADIUS SQL writer enqueue, KMS, WG peer desired state, health | Embed product UI; accept unauthenticated money mutations; send CoA from public API process |
| **C-WRK** Workers | Same codebase / separate process | Outbox dispatch (provision, upgrade, revoke, SMS, WA, TG, coa_disconnect); grace/expiry sweeper; **IF-WRK-ACCT** radacct sync; tunnel health poll | Accept public unauthenticated traffic; mutate money without ledger |
| **C-PG** PostgreSQL 16 | DB (+ PgBouncer SaaS) | App domain, outbox, ledgers, FreeRADIUS SQL tables | Store **app** secrets in plaintext (Paystack/comms/API pass use envelope). **Exception:** FreeRADIUS `nas.secret` is operational plaintext written only by fleet/radiuswriter — see §9.3.6 |
| **C-FR** FreeRADIUS | freeradius + SQL module | Access-Request/Accept/Reject; Accounting into `radacct`; does **not** originate CoA in Phase 1 (hub-agent does) | Own business pricing logic; listen for CoA from random internet sources |
| **C-HUB** WireGuard hub + hub-agent | Cloud VM/container | WG reverse tunnel endpoint; peer keys/IPs; **CoA/DM egress** to NAS over WG; handshake listing | Terminate or route end-user internet traffic |
| **C-NAS** MikroTik RouterOS | Edge device | Hotspot + PPPoE; RADIUS client (to public FR); incoming RADIUS for CoA from hub; optional API user; WG client; local Session-Timeout | Be system of record for payments |
| **C-PAY** Paystack | External | Checkout, charge, bank transfer/VA, webhooks | N/A |
| **C-SMS** Termii | External | DND transactional SMS | N/A |
| **C-WA** WhatsApp Business API | External | Receipts, expiry warnings | N/A |
| **C-TG** Telegram Bot API | External | Owner alerts + bot commands | N/A |
| **C-KMS** KMS / Vault interface | Cloud KMS or self-host | Wrap/unwrap DEKs | Persist business entities |

### 4.1 Logical packages inside C-API / C-WRK

| Package (logical) | Process | Owns |
| :--- | :--- | :--- |
| `auth` | C-API | Member login/refresh; agent auth; JWT issue |
| `orgs` | C-API | Org profile, members, RBAC, grace_policy, audit write |
| `credentials` | C-API | Paystack + comms secrets (encrypt/decrypt via KMS) |
| `fleet` | C-API | Sites, routers, bootstrap `.rsc`, WG peer desired state, `nas` dual-store write |
| `packages` | C-API | Package CRUD |
| `portal` | C-API | Public portal package list, intents, redeem, restore, **hotspot_login credential reveal** |
| `payments` | C-API | PaymentIntent, Paystack init, status, **manual verify** |
| `webhooks` | C-API | Paystack ingress, HMAC verify, idempotent payment insert, refund/dispute mapping |
| `entitlements` | C-API + C-WRK | Entitlement lifecycle, session bindings, restore token hash |
| `radiuswriter` | **C-WRK** (primary) | Upsert `radcheck`/`radreply`; materialize `nas` rows |
| `coa` | **C-WRK** client only | Builds CoA/DM payload; calls hub-agent IF-API-WG CoA endpoint — **not** invoked on request path of C-API |
| `agents` | C-API | Agent CRUD, wallet top-up/debit, vouchers, print payloads |
| `comms` | C-WRK (+ C-API config) | Termii / WA / TG send + notification_logs |
| `reports` | C-API | Revenue, expenses, P&L |
| `audit` | C-API | Append-only admin audit log query |
| `outbox` | C-API enqueue; C-WRK claim | Async side effects |
| `acctsync` | C-WRK | IF-WRK-ACCT: radacct → `bytes_used` / session_bindings |
| `health` | C-API | `/healthz`, `/readyz` |

---

## 5. Context Diagram

Canonical in-repo diagram uses a standard flowchart (renders without Mermaid C4 plugin):

```mermaid
flowchart TB
  endUser[End User Chidi]
  owner[WISP Owner Usman]
  agent[Agent Funke]
  sysadmin[Sysadmin Tunde]

  syntropy[Syntropy Platform<br/>Go API + Next.js + PG + FR + WG hub]

  paystack[Paystack BYOK]
  termii[Termii DND SMS]
  wa[WhatsApp]
  tg[Telegram]
  mikrotik[MikroTik NAS Fleet]

  endUser --> syntropy
  owner --> syntropy
  agent --> syntropy
  sysadmin --> syntropy
  syntropy <--> paystack
  syntropy --> termii
  syntropy --> wa
  syntropy <--> tg
  mikrotik -->|RADIUS Auth/Acct UDP public| syntropy
  mikrotik -->|WG reverse tunnel| syntropy
  syntropy -->|CoA/DM over WG| mikrotik
  endUser -->|WiFi / PPPoE data plane| mikrotik
```

### 5.1 Simplified box context

```
                    ┌──────────────┐     ┌──────────────┐
                    │  End User    │     │ Owner/Agent  │
                    └──────┬───────┘     └──────┬───────┘
                           │ HTTPS              │ HTTPS
                           ▼                    ▼
                    ┌─────────────────────────────────┐
                    │     Next.js (C-WEB)             │
                    └────────────────┬────────────────┘
                                     │ IF-WEB-API
                                     ▼
                    ┌─────────────────────────────────┐
                    │     Go Web API + Workers        │
                    └───┬─────┬─────┬─────┬─────┬─────┘
                        │     │     │     │     │
                        ▼     │     │     │     ▼
                   PostgreSQL │     │     │  Paystack / Termii / WA / TG
                   (app+rad)  │     │     │
                              │     │     │
                   FreeRADIUS │     │  WireGuard hub + hub-agent
                   :1812/1813 │     │  (peers + CoA egress)
                        ▲     │     │         │
                        │     │     │         │ CoA UDP/1700 over WG
           Auth/Acct UDP│     │     │         ▼
                    ┌───┴─────┴─────┴─────────────────┐
                    │         MikroTik NAS            │
                    └─────────────────────────────────┘
```

---

## 6. Container / Deployment View (SaaS topology)

### 6.1 Hostnames & public edge services

| Host / endpoint | Component | Public? | Notes |
| :--- | :--- | :--- | :--- |
| `api.syntropy.io` | **Core** C-API (+ webhooks / **Ledger**) | HTTPS | REST + Paystack callbacks |
| `gate.syntropy.io` | **Gate** C-WEB portal | HTTPS | Must be in walled garden |
| `app.syntropy.io` | C-WEB admin + agent + **Pulse** | HTTPS | Operator dashboard |
| `radius.syntropy.io` (or edge IP) | **Radius** C-FR | **UDP 1812, 1813** | NAS Auth/Acct target in bootstrap |
| WG hub host | C-HUB | **UDP 51820** | Reverse tunnels; **not** user data |
| Internal only | C-PG, C-WRK, hub-agent admin, C-KMS client | No | Hub-agent mTLS from API network only |

Self-host may collapse HTTP hosts behind one reverse proxy; **API boundary remains**. RADIUS UDP and WG UDP still need explicit host/port config.

### 6.2 SaaS edge ports (normative allowlist)

| Port | Proto | Service | Source |
| :--- | :--- | :--- | :--- |
| 443 | TCP | API + web + webhooks | Internet |
| 1812 | UDP | FreeRADIUS Access | Internet (NAS fleets); optional later: ISP IP allowlists |
| 1813 | UDP | FreeRADIUS Accounting | Internet (NAS fleets) |
| 51820 | UDP | WireGuard hub | Internet (NAS fleets) |
| **Not public** | — | PG 5432, hub-agent HTTP, RouterOS 8728, CoA 1700 to NAS | Private / WG only |

### 6.3 SaaS container topology

```mermaid
flowchart TB
  subgraph PublicEdge["Public edge"]
    LB[HTTPS LB]
    FRUDP[FreeRADIUS UDP 1812/1813]
    WGUDP[WireGuard UDP 51820]
  end

  subgraph AppTier["Application tier"]
    WEB[Next.js C-WEB]
    API[Go API C-API]
    WRK[Workers C-WRK]
  end

  subgraph DataTier["Data tier"]
    PGB[PgBouncer]
    PG[(PostgreSQL 16)]
    FR[FreeRADIUS process]
  end

  subgraph EdgeNet["Edge networking"]
    HUB[WG hub + hub-agent<br/>peers + CoA egress]
  end

  subgraph External["External"]
    PS[Paystack]
    TM[Termii]
    WA[WhatsApp]
    TG[Telegram]
    KMS[Cloud KMS]
  end

  NAS[MikroTik fleet CGNAT]

  LB --> WEB
  LB --> API
  WEB -->|IF-WEB-API| API
  API --> PGB --> PG
  WRK --> PGB
  FRUDP --> FR
  FR --> PG
  API --> HUB
  WRK -->|IF-WRK-COA via IF-API-WG| HUB
  WRK -->|IF-WRK-ACCT| PG
  API --> PS
  WRK --> TM
  WRK --> WA
  WRK --> TG
  API --> KMS
  PS -->|IF-PAYSTACK-WH| API
  NAS -->|Auth/Acct UDP| FRUDP
  NAS -->|WG reverse| WGUDP --> HUB
  HUB -->|CoA/DM UDP 1700 over WG| NAS
```

### 6.4 Network planes

| Plane | Traffic | Path |
| :--- | :--- | :--- |
| **User data plane** | Customer internet | User ↔ MikroTik ↔ ISP uplink (**not** via Syntropy cloud) |
| **AAA Auth/Acct plane** | RADIUS 1812/1813 | NAS → **public** FreeRADIUS → SQL |
| **AAA CoA plane** | RADIUS 1700 | C-WRK → hub-agent → **WG** → NAS incoming RADIUS |
| **Management plane** | RouterOS API (S1), peer status | C-API/C-WRK → hub-agent → WG → NAS |
| **Control plane** | REST, webhooks, SMS | Internet ↔ Go API / Next.js |

### 6.5 Capacity targets (design assumptions)

| Dimension | Phase 1–2 target | Notes |
| :--- | :--- | :--- |
| API availability | 99.5% monthly | PRD |
| Webhook ACK p95 | ≤ 500 ms | ACK before heavy work |
| Payment → usable Hotspot access p95 | ≤ 10 s | Includes provision + portal login handoff |
| Concurrent sessions (large site) | ≥ 1k design | RADIUS path; capacity test Phase 2 exit criteria |
| Portal package list p95 | ≤ 1.5 s | Short-TTL cache per router slug |
| WG keepalive | 25 s | PersistentKeepalive |
| Tunnel stale alert | &lt; 2 min after loss | `last_handshake_at` monitor |
| Acct sync lag | p95 ≤ 90 s | IF-WRK-ACCT poll 30s |
| RPO / RTO (SaaS) | ≤ 24 h / ≤ 4 h | Backups encrypted |

**FreeRADIUS multi-tenancy (shared platform):** One FreeRADIUS + SQL for all SaaS orgs. Isolation is by **globally unique** `radius_username` (`e_<uuid>` / PPPoE namespaced), unique `nas_identifier` per router, and per-NAS secrets. Noisy-neighbor Auth QPS is a platform capacity concern — Phase 2 exit: lab test ≥1k concurrent sessions on a large-site profile without auth p95 &gt; 200ms at FR.

---

## 7. Proposed Design — Control Flows at a Glance

### 7.1 Money → access control flow (RADIUS mode)

```mermaid
sequenceDiagram
  participant U as Browser
  participant WEB as Next.js
  participant API as Go API
  participant PG as PostgreSQL
  participant OB as Outbox worker
  participant FR as FreeRADIUS
  participant NAS as MikroTik
  participant HUB as Hub-agent

  U->>WEB: Select package / pay
  WEB->>API: POST /v1/portal/intents
  API->>PG: INSERT intent + snapshot
  API-->>WEB: intent + Paystack public params
  Note over API,PG: Paystack charge.success
  API->>PG: Verify HMAC; payment; outbox(provision)
  API-->>API: 2xx ACK webhook
  OB->>PG: Claim outbox provision
  OB->>PG: UPSERT radcheck/radreply; entitlement active
  WEB->>API: GET intent status
  API-->>WEB: fulfilled + hotspot_login once
  WEB->>NAS: POST /login username/password
  NAS->>FR: Access-Request User-Name=e_uuid
  FR->>PG: SQL auth
  FR-->>NAS: Access-Accept + attrs
  Note over OB,HUB: Later upgrade/revoke uses CoA via hub
```

### 7.2 Trust boundaries (summary)

| Boundary | Inside | Outside | Controls |
| :--- | :--- | :--- | :--- |
| **TB-1 Public web** | C-WEB, C-API public routes | Internet browsers | TLS, CORS, rate limits, Bearer JWT |
| **TB-2 Webhook** | C-API webhook handlers | Paystack | Path token + HMAC-SHA512 tenant secret |
| **TB-3 Data** | C-PG | App/workers only | Network isolation; no Next.js DB |
| **TB-4 AAA Auth/Acct** | C-FR public UDP | NAS fleets | Shared secret + NAS-Identifier matching |
| **TB-5 AAA CoA** | Hub-agent → NAS over WG | — | WG keys; NAS accept CoA from hub WG IP only |
| **TB-6 Mgmt tunnel** | C-HUB ↔ C-NAS | WireGuard keys | Peer-per-router; allowed IPs |
| **TB-7 Secrets** | C-KMS + ciphertext; FR `nas.secret` operational | Operators (masked UI) | Envelope for app secrets; ACL on FR tables |

---

## 8. Interface Catalog

### 8.1 Master interface table

| Interface ID | Producer → Consumer | Transport | Dir | Authn/Authz | Ownership |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **IF-WEB-API** | Next.js → Go API | HTTPS REST JSON | Uni (req/resp) | Bearer JWT (admin/agent); portal public+rate limit | C-API |
| **IF-API-PG** | Go API / workers → PostgreSQL | SQL / PgBouncer | Bi | DB roles | C-API migrations |
| **IF-API-RADIUS-SQL** | Workers → FR tables in PG | SQL | Uni write + read acct | DB role | C-WRK `radiuswriter` |
| **IF-NAS-RADIUS** | MikroTik → FreeRADIUS | RADIUS UDP **1812/1813 public** | Bi (req/resp) | Shared secret; **NAS-Identifier** primary match | C-FR config; C-API fleet secrets |
| **IF-WRK-COA** | C-WRK → hub-agent → NAS | HTTPS to hub-agent; RADIUS CoA **UDP 1700 over WG** | Uni | mTLS to hub-agent; NAS secret on CoA packet | C-WRK + C-HUB |
| **IF-API-ROSAPI** | C-WRK → MikroTik | RouterOS API TCP over WG | Uni | API user/pass | C-WRK socket adapter |
| **IF-WG-NAS** | MikroTik → WireGuard hub | WireGuard UDP | Bi tunnel | WG keypair | C-HUB + fleet |
| **IF-API-WG** | C-API/C-WRK → hub-agent | HTTPS mTLS | Uni | mTLS | C-API fleet + C-WRK coa |
| **IF-PAYSTACK-API** | Go API → Paystack | HTTPS REST | Uni | Bearer tenant secret | C-API payments |
| **IF-PAYSTACK-WH** | Paystack → Go API | HTTPS POST | Uni | Path token + HMAC-SHA512 | C-API webhooks |
| **IF-API-TERMII** | Workers → Termii | HTTPS REST | Uni | API key | C-WRK comms |
| **IF-API-WA** | Workers → WhatsApp | HTTPS REST | Uni | Token | C-WRK comms |
| **IF-API-TG** | Workers ↔ Telegram | HTTPS REST + **webhook inbound** | Bi | Bot token; chat_id org bind | C-WRK + C-API webhook |
| **IF-API-KMS** | Go API → KMS | HTTPS / SDK | Uni | Cloud IAM / Vault | C-API credentials |
| **IF-WRK-OUTBOX** | Workers ↔ outbox table | SQL claim | Bi | DB | C-WRK |
| **IF-WRK-ACCT** | Workers → radacct / session_bindings | SQL | Uni | DB | C-WRK `acctsync` |
| **IF-BROWSER-HS** | Browser ↔ MikroTik Hotspot | HTTP login form / redirect | Bi | PAP username/password to NAS | Bootstrap + portal |
| **IF-BROWSER-PORTAL** | Browser → Next.js portal | HTTPS | Uni | Public + rate limits | C-WEB |

---

## 9. Interface Deep Specifications

### 9.1 IF-WEB-API — Next.js ↔ Go API

| Field | Spec |
| :--- | :--- |
| **Interface ID** | `IF-WEB-API` |
| **Producer / Consumer** | Next.js initiates; Go API responds |
| **Transport** | HTTPS, JSON REST, prefix `/v1` |
| **Direction** | Request/response |
| **Authn/Authz** | See §9.1.1 |
| **Timeout / retry** | Client default 15s; mutations: no auto-retry without Idempotency-Key; reads: 1 retry on network error |
| **Failure modes** | API down → portal retry; admin offline banner; no local money logic |
| **Ownership** | Go API versioning |

#### 9.1.1 Auth contexts (normative freeze)

| Context | Host surface | Auth | Org context |
| :--- | :--- | :--- | :--- |
| **Portal (Gate)** | `gate.*` | Public rate-limited GETs; after intent, optional opaque `portal_session` token in response body (not cross-site cookie) | Resolved from `routerSlug` → router → org **server-side** |
| **Admin member** | `app.*` → `api.*` | **Bearer JWT in `Authorization` header** (access token in memory / sessionStorage; refresh token httpOnly on `api.syntropy.io` optional later). **Phase 1 freezes header Bearer** to avoid cross-origin cookie CSRF complexity | JWT claim `org_id` + server ownership checks |
| **Agent** | `app.*` → `api.*` | Bearer agent JWT | `org_id` + `agent_id` |
| **Webhook** | `api.*` | IF-PAYSTACK-WH | Path token → org |

**JWT claims (member):**

```json
{
  "sub": "user-uuid",
  "org_id": "org-uuid",
  "role": "owner|admin|cashier|viewer",
  "typ": "member",
  "exp": 1735689600
}
```

**CSRF:** Not applicable for pure Bearer-from-SPA (no cookie session on API). If a future revision moves to cookie-on-`api` auth, require `SameSite=None; Secure` + double-submit `X-CSRF-Token` — **out of Phase 1**.

#### 9.1.2 Common headers

| Header | Required | Purpose |
| :--- | :--- | :--- |
| `Authorization: Bearer <jwt>` | Admin/agent | Auth |
| `Idempotency-Key: <uuid/string>` | Money-mutating POSTs | Dedupe |
| `X-Request-Id` | Optional client; always returned | Correlation |
| `Content-Type: application/json` | Bodies | — |

#### 9.1.3 Error envelope

```json
{
  "error": {
    "code": "INSUFFICIENT_WALLET_BALANCE",
    "message": "Agent wallet balance is insufficient for this voucher batch",
    "details": { "required_kobo": 50000, "balance_kobo": 12000 }
  }
}
```

| HTTP | Usage |
| :--- | :--- |
| 400 | Validation |
| 401 | Unauthenticated |
| 403 | Authenticated but forbidden |
| 404 | Not found (or not in org — prefer 404) |
| 409 | Conflict / idempotency replay with different body |
| 422 | Semantic business rule |
| 429 | Rate limit |
| 500 | Unexpected |
| 503 | Dependency unavailable |

#### 9.1.4 Default rate limits (NFR-SEC-04) — overridable via `grace_policy` / org policy

| Limit key | Default | Scope |
| :--- | :--- | :--- |
| `portal.intent_create_per_ip_per_min` | **10** | Client IP |
| `portal.intent_create_per_mac_per_hour` | **20** | MAC if present |
| `portal.grace_grants_per_mac_per_hour` | **3** | MAC |
| `portal.grace_grants_per_ip_per_hour` | **5** | IP |
| `portal.grace_grants_per_phone_per_day` | **10** | E.164 phone |
| `portal.redeem_attempts_per_ip_per_min` | **10** | IP |
| `portal.restore_attempts_per_ip_per_min` | **10** | IP |
| `auth.login_per_ip_per_min` | **20** | IP |

**`grace_policy` JSON schema (org):**

```json
{
  "enabled": true,
  "max_duration_sec": 300,
  "grace_grants_per_mac_per_hour": 3,
  "grace_grants_per_ip_per_hour": 5,
  "grace_grants_per_phone_per_day": 10,
  "payment_intent_ttl_sec": 3600,
  "late_fulfill_days": 7
}
```

#### 9.1.5 REST resource groups

**Auth**

| Method | Path | Auth | Notes |
| :--- | :--- | :--- | :--- |
| POST | `/v1/auth/login` | Public | email/password → access JWT (+ optional refresh) |
| POST | `/v1/auth/refresh` | Refresh | Rotate |
| POST | `/v1/auth/logout` | Member | Invalidate |
| POST | `/v1/auth/agent/login` | Public | phone/PIN |

**Orgs / members / audit / credentials**

| Method | Path | Auth | Notes |
| :--- | :--- | :--- | :--- |
| GET/PATCH | `/v1/orgs/me` | Member | Profile, `grace_policy` |
| CRUD | `/v1/orgs/me/members` | owner/admin | RBAC |
| GET | `/v1/orgs/me/audit-logs` | owner/admin | FR-AUTH-05; filter by actor, action, time |
| PUT | `/v1/orgs/me/paystack` | owner/admin | `{ public_key, secret }` — secret never re-displayed |
| PUT | `/v1/orgs/me/comms` | owner/admin | Termii/WA/TG secrets |

**Fleet**

| Method | Path | Auth | Notes |
| :--- | :--- | :--- | :--- |
| CRUD | `/v1/sites`, `/v1/routers` | Member by role | `enforcement_mode: radius\|socket`; auto `nas_identifier` |
| POST | `/v1/routers/{id}/bootstrap` | admin+ | Returns `.rsc` + **one-time** secrets (Appendix A) |
| GET | `/v1/routers/{id}/status` | Member | `last_handshake_at`, online |

**Packages**

| Method | Path | Auth |
| :--- | :--- | :--- |
| CRUD | `/v1/packages` | Member by role |

**Portal (public + rate-limited)**

| Method | Path | Body / response highlights |
| :--- | :--- | :--- |
| GET | `/v1/portal/{routerSlug}/packages` | Active packages for router/site |
| POST | `/v1/portal/intents` | See §9.1.6 channel-specific responses |
| GET | `/v1/portal/intents/{id}` | Status poll; may embed `hotspot_login` once when provision ready (`grace_active` or `fulfilled`) — see §9.1.7 |
| POST | `/v1/portal/intents/{id}/grace` | Rate-limited grace grant; response includes `entitlement_id` + provision status; credentials via §9.1.7 handoff |
| POST | `/v1/portal/redeem` | `{ code, router_slug, mac? }` → `entitlement_id` + provision status; credentials via §9.1.7 handoff |
| GET | `/v1/portal/entitlements/{id}/hotspot_login` | **Canonical** once-only Hotspot PAP credentials (§9.1.7) for any source path |
| POST | `/v1/portal/restore` | `{ restore_token }` or `{ phone, otp }` → re-bind; may re-issue password + return `hotspot_login` once |
| GET | `/v1/portal/pppoe/credentials/{entitlement_id}` | Reveal PPPoE user/pass once after paid (tokenized) |

**Webhooks (ingress on `api.*`)**

| Method | Path | Auth | Notes |
| :--- | :--- | :--- | :--- |
| POST | `/v1/webhooks/paystack/{pathToken}` | pathToken + HMAC-SHA512 (IF-PAYSTACK-WH) | Paystack events |
| POST | `/v1/webhooks/telegram/{pathToken}` | pathToken; command chat_id must match org bind (IF-API-TG) | Bot commands Phase 2 |

**Payments admin / support**

| Method | Path | Auth | Notes |
| :--- | :--- | :--- | :--- |
| POST | `/v1/payments/intents/{id}/verify` | admin+ | FR-PAY-09: server-side Paystack verify API; idempotent fulfill if success |
| POST | `/v1/entitlements/{id}/revoke` | admin+ | Manual revoke + outbox DM |
| POST | `/v1/entitlements/{id}/extend` | admin+ | Extend expires_at + RADIUS upgrade |
| POST | `/v1/entitlements/{id}/regenerate-credentials` | admin+ | P1: rotate Hotspot/PPPoE password in radcheck; clear `credentials_delivered_at`; optional DM; **audit log** |

**Agents / wallets / vouchers**

| Method | Path | Notes |
| :--- | :--- | :--- |
| CRUD | `/v1/agents` | owner/admin create/list/update/disable |
| POST | `/v1/agents/{id}/wallet/topups` | Owner/admin credit; Idempotency-Key |
| POST | `/v1/agents/me/vouchers/batches` | Atomic debit; codes once + print payload |
| GET | `/v1/agents/me/vouchers` | List hints |
| POST | `/v1/vouchers/{id}/void` | Admin |

**Expenses / reports**

| Method | Path | Notes |
| :--- | :--- | :--- |
| POST | `/v1/expenses` | FR-FIN-02 create: category, title, amount_kobo, expense_date |
| GET/PATCH/DELETE | `/v1/expenses`, `/v1/expenses/{id}` | List/update/void |
| GET | `/v1/reports/revenue`, `/v1/reports/expenses`, `/v1/reports/pnl` | Aggregates |

**System:** `GET /healthz`, `GET /readyz`

#### 9.1.6 PaymentIntent create — channel-specific contracts

**Request (common):**

```json
{
  "package_id": "uuid",
  "router_slug": "estate-gate",
  "channel_preference": "card|ussd|bank_transfer|any",
  "phone": "23480...",
  "email": "user@example.com",
  "mac_address": "AA:BB:CC:DD:EE:FF",
  "client_ip": "10.10.0.5"
}
```

**Response — card/USSD (`channel_preference` card|ussd|any that opens Popup):**

```json
{
  "intent_id": "uuid",
  "status": "created",
  "amount_kobo": 50000,
  "currency": "NGN",
  "paystack_reference": "nf_...",
  "paystack": {
    "public_key": "pk_live_...",
    "email": "user@example.com",
    "amount_kobo": 50000,
    "reference": "nf_...",
    "channels": ["card", "ussd"]
  },
  "payment_intent_expires_at": "2026-08-03T13:00:00Z",
  "grace": { "eligible": false }
}
```

**Next.js Paystack.js mapping (normative):** API field `paystack.amount_kobo` → Paystack Popup/Inline field **`amount`** (kobo). Do not send `amount_kobo` to Paystack client SDK.

**Response — bank transfer (normative CJ-2 path):**

Server calls Paystack **Transaction Initialize** with `channels: ["bank_transfer"]` (and/or charge authorization for dedicated VA when org enables it). On success, persist VA fields from Paystack response.

```json
{
  "intent_id": "uuid",
  "status": "awaiting_customer_payment",
  "amount_kobo": 50000,
  "currency": "NGN",
  "paystack_reference": "nf_...",
  "channel": "bank_transfer",
  "bank_transfer": {
    "va_account_number": "1234567890",
    "va_bank": "Wema Bank",
    "va_account_name": "PAYSTACK/…",
    "va_expires_at": "2026-08-03T13:00:00Z",
    "display_amount_naira": "500.00"
  },
  "payment_intent_expires_at": "2026-08-03T13:00:00Z",
  "grace": {
    "eligible": true,
    "max_duration_sec": 300
  }
}
```

| Field | Rule |
| :--- | :--- |
| `va_expires_at` | From Paystack if present; else clamp to `payment_intent_expires_at` |
| `payment_intent_expires_at` | Default `now + grace_policy.payment_intent_ttl_sec` (3600) |
| VA provision fail | Intent may stay `created` with error code `PAYSTACK_VA_UNAVAILABLE`; no grace until VA or alternate channel works |
| Dedicated NUBAN API | Optional org flag Phase 2; same response shape |

#### 9.1.7 Shared Hotspot credential handoff + status enums (wire)

##### A. Normative rule (all Hotspot access paths)

**Whenever Hotspot RADIUS provision completes** (radcheck/radreply written and entitlement is `grace` or `active`), the portal must obtain PAP credentials via the **same** `hotspot_login` object and once-only rules — regardless of source:

| Source path | Trigger APIs | When credentials become available |
| :--- | :--- | :--- |
| **Paid (CJ-1)** | Intent poll after provision | Intent `status=fulfilled` |
| **Grace (CJ-2)** | `POST .../grace` + intent poll and/or entitlement handoff GET | Intent `status=grace_active` **and** entitlement provisioned |
| **Voucher redeem (CJ-3)** | `POST /v1/portal/redeem` + entitlement handoff GET | Redeem returns `provision_status=ready` or client polls handoff |
| **Restore** | `POST /v1/portal/restore` | After re-bind; re-issue password if policy requires new PAP secret |
| **Admin re-issue** | `POST /v1/entitlements/{id}/regenerate-credentials` | New password; `credentials_delivered_at` cleared for one portal reveal |

**Canonical credential delivery endpoint (preferred for all paths):**

```
GET /v1/portal/entitlements/{entitlement_id}/hotspot_login
```

| Response | Condition |
| :--- | :--- |
| `200` + full `hotspot_login` (incl. password) | Entitlement `grace` or `active`; RADIUS provision done; `credentials_delivered_at` IS NULL |
| `200` + `hotspot_login` without password, `hotspot_login_revealed: true` | Already delivered once |
| `409` `PROVISION_PENDING` | Outbox not yet written RADIUS |
| `404` | Unknown / wrong org scope / revoked |
| `422` | Service type not hotspot |

**Embed shortcuts (optional, same once-only flag):**

- `GET /v1/portal/intents/{id}` may embed `hotspot_login` when `grace_active` or `fulfilled` and not yet revealed.  
- `POST /v1/portal/intents/{id}/grace` returns `{ entitlement_id, intent_status, provision_status }` — if worker runs inline in same request only when lab flag set; **production default is async outbox** → client uses entitlement GET or intent poll.  
- `POST /v1/portal/redeem` returns:

```json
{
  "entitlement_id": "uuid",
  "service_type": "hotspot",
  "provision_status": "pending|ready",
  "hotspot_login": null
}
```

When `provision_status=ready` (sync lab) or after poll, client calls canonical GET for password once.

**`hotspot_login` object (identical on every path):**

```json
{
  "username": "e_550e8400-e29b-41d4-a716-446655440000",
  "password": "<one-time-reveal>",
  "login_url": "http://10.10.0.1/login",
  "login_method": "http_pap_form",
  "dst": "http://gate.syntropy.io/connected"
}
```

**Once-only rules:**

1. Password generated at provision (or regenerate); stored in `radcheck` Cleartext-Password only (prefer no app plaintext column).  
2. Plaintext password returned **at most once** per generation; set `entitlements.credentials_delivered_at` on first successful reveal.  
3. Subsequent reads omit password (`hotspot_login_revealed: true`).  
4. `login_url` from router `hotspot_login_base_url`.  
5. PPPoE uses `/v1/portal/pppoe/credentials/{id}` instead — same once-only semantics.  
6. Restore / admin regenerate: new password generation clears `credentials_delivered_at` so portal can reveal once again; optional DM so old session drops.

##### B. Intent status enum (`GET /v1/portal/intents/{id}`)

| Status | Meaning | Portal UX |
| :--- | :--- | :--- |
| `created` | Intent stored | Continue checkout |
| `checkout_opened` | Client opened Paystack | Waiting |
| `awaiting_customer_payment` | Waiting charge | Show VA or pay UI |
| `grace_active` | Grace entitlement provisioned (or pending→ready) | Limited-time CTA + **Hotspot login handoff** (§9.1.7 A) |
| `paid` | Payment recorded; fulfill not started | “Confirming…” |
| `fulfillment_pending` | Outbox claimed / in progress | “Connecting…” |
| `fulfilled` | Paid entitlement RADIUS written | **Hotspot login handoff** |
| `grace_expired` | Grace ended unpaid | Re-auth blocked; intent may still be open |
| `payment_rejected` | Bank/reject path | Error |
| `expired` | Intent TTL passed unpaid | Start new intent |
| `refunded` | Refund processed; access revoked path | Offline |
| `disputed` | Chargeback/dispute; revoke path | Offline |

##### C. Entitlement status enum (app + wire)

Align redesign `active|expired|revoked|grace` and add explicit provision intermediate:

| Status | Meaning |
| :--- | :--- |
| `pending_fulfillment` | Row created; RADIUS not yet written (webhook/grace/redeem skeleton) — **HLD migration follow-up** |
| `grace` | Temporary access; short Session-Timeout |
| `active` | Full paid/voucher access |
| `expired` | Past `expires_at` |
| `revoked` | Admin/refund/dispute/data-cap |

Do **not** overload redesign values: skeleton is always `pending_fulfillment` until worker success → `grace` or `active`. Intent `fulfillment_pending` is independent of entitlement status.

#### 9.1.8 CORS

- Allow origins: `https://gate.syntropy.io`, `https://app.syntropy.io` (+ staging)
- Methods: GET, POST, PUT, PATCH, DELETE, OPTIONS  
- Headers: Authorization, Content-Type, Idempotency-Key, X-Request-Id  
- Credentials: false for Phase 1 Bearer-from-SPA (or true only if refresh cookie on api domain with explicit CSRF plan)

---

### 9.2 IF-API-PG — Go API ↔ PostgreSQL (app schema)

| Field | Spec |
| :--- | :--- |
| **Interface ID** | `IF-API-PG` |
| **Authn/Authz** | DB user `syntropy_app` (DML); migrations via `syntropy_migrate`; **no Next.js credentials** |
| **Data contract** | Redesign §9 + HLD follow-up columns (§13) |
| **Timeout** | Statement 5–15s; short txs; retry deadlock only |
| **Ownership** | C-API migrations |

**Invariants:**

1. Money columns `BIGINT` kobo only.  
2. `wallet_balance_kobo >= 0` + atomic `UPDATE … WHERE balance >= amount`.  
3. Uniques: paystack refs/ids, `(org_id, code_hash)`, wallet/outbox idempotency keys.  
4. App secrets: ciphertext + wrapped DEK only.  
5. `package_snapshot` immutable after intent insert.  
6. Wallet accounting language: **append-only wallet ledger + atomic balance check** (not full dual-sided GL). Expense ledger is single-sided operational spend.  

---

### 9.3 IF-API-RADIUS-SQL — Go API/Workers ↔ FreeRADIUS SQL

| Field | Spec |
| :--- | :--- |
| **Interface ID** | `IF-API-RADIUS-SQL` |
| **Writer** | C-WRK `radiuswriter` (provision/upgrade/revoke); C-API fleet may write `nas` on bootstrap |
| **Reader** | FreeRADIUS SQL module (auth/reply); C-WRK IF-WRK-ACCT reads `radacct` |
| **Failure** | Write fail → outbox retry; user offline until provision; late_fulfill 7d |

#### 9.3.1 Tables

| Table | Purpose | Writer |
| :--- | :--- | :--- |
| `nas` | NAS inventory (shortname, **nasname**, secret, type) | fleet/radiuswriter on bootstrap/rotate |
| `radcheck` | Credentials / Simultaneous-Use | radiuswriter |
| `radreply` | Session-Timeout, rates, limits | radiuswriter |
| `radusergroup` | Optional | radiuswriter |
| `radacct` | Accounting | **FreeRADIUS only** |

#### 9.3.2 Username convention (Phase 1 freeze)

| Service | `radius_username` / User-Name | Password |
| :--- | :--- | :--- |
| **Hotspot** | `e_<entitlement_uuid>` (lowercase UUID) | Random 16+ bytes, alphabet safe for form POST; Cleartext-Password |
| **PPPoE** | `pppoe_username` namespaced e.g. `{org_slug}_{n}` | Random; Cleartext-Password or CHAP policy later |

`radius_username` is **globally unique** across the shared FreeRADIUS (UUID guarantees for Hotspot).

MAC is **not** User-Name in Phase 1. MAC is stored on `session_bindings.mac_address` and optionally checked via unlang/SQL as soft bind (reject if bound to different active entitlement — P1 enhancement).

#### 9.3.3 Hotspot radreply map

| Package field | RADIUS attribute | Example |
| :--- | :--- | :--- |
| remaining duration | `Session-Timeout` | `1800` |
| rate_limit | `Mikrotik-Rate-Limit` | `2M/5M` or full burst string |
| data_bytes | `Mikrotik-Recv-Limit` / `Mikrotik-Xmit-Limit` | `1073741824` |
| interim | `Acct-Interim-Interval` | `120` |
| shared_users | `Simultaneous-Use` (radcheck) | `1` |

Grace: short Session-Timeout ≤ grace remaining; app status `grace`.

#### 9.3.4 PPPoE map

| Field | Attribute |
| :--- | :--- |
| service | `Service-Type = Framed-User` |
| protocol | `Framed-Protocol = PPP` |
| static IP | `Framed-IP-Address` |
| dynamic | `Framed-Pool` |
| duration/rate | `Session-Timeout`, `Mikrotik-Rate-Limit` |

#### 9.3.5 session_bindings — CoA identity (DDL follow-up)

Redesign `session_bindings` is extended (migration follow-up):

| Column | Source | Purpose |
| :--- | :--- | :--- |
| `entitlement_id` | PK | — |
| `radius_username` | provision | CoA User-Name |
| `mac_address` | portal / Acct | Calling-Station-Id |
| `framed_ip` | Acct | Optional |
| `nas_id` | router UUID | App router ref |
| `nas_identifier` | Access/Acct | Match NAS |
| `nas_ip_address` | Acct NAS-IP-Address | Diagnostics (CGNAT may be shared — **not** sole CoA target) |
| `acct_session_id` | Accounting-Start/Interim | **Primary CoA session key when present** |
| `wg_coa_target_ip` | router.wg_allowed_ip | Hub CoA destination IP |
| `updated_at` | — | — |

#### 9.3.6 RADIUS secret dual-store (normative)

Under CGNAT public Auth/Acct, **packet-auth secret is org-scoped** (§9.4.1.1), not unique-per-router for IP matching.

| Store | Content | Access |
| :--- | :--- | :--- |
| **App SoR** org (or denormalized router) `radius_secret_ciphertext` (+ DEK wrap) | Envelope-encrypted **org** RADIUS client secret | C-API decrypt for bootstrap / FR materialize |
| **Operational** FreeRADIUS catch-all client secret or `nas.secret` inventory | **Plaintext** usable by FR | Written **only** by fleet on bootstrap/rotate; restricted DB role |

**Policy:**

1. Generate org RADIUS secret (32+ bytes) at org create or first router.  
2. Encrypt into app SoR; all org routers’ bootstrap emit the **same** client secret.  
3. FreeRADIUS catch-all (or per-tenant virtual server) configured with that secret; SQL `nas` may still list shortnames for inventory.  
4. Rotation: generate new → update app + FR + re-bootstrap all org routers.  
5. **Residual risk:** plaintext operational secret in FR config/SQL → disk encryption, restricted roles, rotation runbook.

#### 9.3.7 Multi-tenant isolation notes

- Shared FR SQL; usernames globally unique.  
- `nas` shortname / nasname = `nas_identifier` (not public IP).  
- Cross-tenant: secrets never shared; no org_id column in stock FR tables — isolation is identifier hygiene + secret entropy.

---

### 9.4 IF-NAS-RADIUS — MikroTik ↔ FreeRADIUS (Auth/Acct)

| Field | Spec |
| :--- | :--- |
| **Interface ID** | `IF-NAS-RADIUS` |
| **Auth/Acct** | NAS → `radius.syntropy.io` UDP **1812 / 1813** (public) |
| **CoA/DM** | **Not** this direction; see IF-WRK-COA |
| **Authn** | Shared secret; **client match primarily by NAS-Identifier** |
| **Timeout** | RouterOS Auth timeout ~3s × retries; Interim 120s |
| **Failure** | FR down → new auths fail (closed); existing sessions until Session-Timeout |

#### 9.4.1 CGNAT NAS identity (normative)

| Rule | Spec |
| :--- | :--- |
| `nas_identifier` | Required unique per router: `nf-` + first 12 hex chars of router UUID (or full UUID). Stored on `routers.nas_identifier` |
| Bootstrap | RouterOS `/system identity set name=<nas_identifier>` so Access-Request/Acct carry `NAS-Identifier` (`/radius` has no `nas-id` property) |
| Limitation | IP-only FreeRADIUS client matching is **unsupported** for SaaS multi-router CGNAT |

#### 9.4.1.1 FreeRADIUS client-match recipe (normative Phase 1 SaaS)

Standard FreeRADIUS client lookup is **source-IP → secret**. Under CGNAT many routers share one public egress IP, so **per-router packet-auth secrets cannot be selected by source IP**.

**Normative pattern:**

1. **Catch-all UDP client** (static `clients.conf` or equivalent):

```text
client syntropy_cgnat_all {
    ipaddr = 0.0.0.0/0
    proto = udp
    secret = <ORG_OR_PLATFORM_PACKET_SECRET>
    shortname = syntropy-cgnat
    nas_type = other
    # Prefer require_message_authenticator = yes once all ROS builds support it
    limit {
        max_connections = 64
        idle_timeout = 30
    }
}
```

IPv6: mirror with `ipv6addr = ::/0` if dual-stack.

2. **Packet-auth secret scope = per Organization** (all routers in the org share one RADIUS client secret for public Auth/Acct). Bootstrap emits that **org secret** into every router `.rsc`. App stores envelope-encrypted org secret (or denormalized identical ciphertext on each router row). FreeRADIUS catch-all uses the secret for the virtual server that serves that deployment; multi-org SaaS options:
   - **Recommended Phase 1:** one FreeRADIUS site with **platform edge secret** shared by all SaaS NAS **only if** labeled temporary / lab — **forbidden for multi-tenant production**.  
   - **Production SaaS:** per-org secret with either (a) separate FreeRADIUS virtual server / listen port per large tenant, or (b) **RADIUS Auth/Acct over WireGuard** so source IP = unique `wg_allowed_ip` and classic SQL `nas` rows work with per-router secrets, or (c) single catch-all + **identical platform secret** with isolation enforced solely by globally unique usernames + NAS-Identifier ACL (document residual blast radius; prefer (b) for high-security orgs).  
   - **Default freeze for first multi-org pilot:** org-scoped secret + **one catch-all per FreeRADIUS instance dedicated to that self-host / single-tenant**; multi-tenant cloud uses **Auth/Acct still public** with **per-org secret only when source networks are partitionable**, else **WG-sourced Auth** (unique inner IP) while keeping CoA-over-WG.

3. **Practical Phase-1 lab + single-tenant SaaS (implement now):**
   - Catch-all `0.0.0.0/0` with the org’s RADIUS secret.  
   - Every Access-Request **must** include `NAS-Identifier`.  
   - FreeRADIUS `authorize` unlang/SQL: lookup `NAS-Identifier` against app inventory (or `nas` shortname table); **reject unknown** identifiers when `require_known_nas_id=true` (default true in staging/prod).  
   - SQL `nas` table remains inventory / shortname documentation; **not** relied on for IP→secret under CGNAT.

4. **Forbidden in production:** one global shared secret across all tenants without documented isolation controls. Lab flag `LAB_SINGLE_RADIUS_SECRET=1` allowed for single-router benches only.

5. **Optional hard mode (HLD-OQ-7):** Auth/Acct only via WG so FreeRADIUS sees unique `wg_allowed_ip` → classic per-router `nas.secret` IP match restored.

#### 9.4.2 Access-Request (Hotspot) after portal login

| Attribute | Value |
| :--- | :--- |
| `User-Name` | `e_<entitlement_uuid>` (from portal form) |
| `User-Password` | password from hotspot_login |
| `NAS-Identifier` | router `nas_identifier` |
| `Calling-Station-Id` | Client MAC |
| `NAS-IP-Address` | Often CGNAT public — **informational only** |

#### 9.4.3 Access-Accept

Attributes from §9.3.3. NAS enforces Session-Timeout locally (offline resilience).

#### 9.4.4 Accounting

| Event | Acct-Status-Type | App action (IF-WRK-ACCT) |
| :--- | :--- | :--- |
| Start | `Start` | Upsert `acct_session_id`, MAC, nas_identifier, framed_ip |
| Interim | `Interim-Update` | Update `bytes_used`; refresh acct_session_id if needed |
| Stop | `Stop` | Final bytes; clear active session fields if policy |

---

### 9.5 IF-WRK-COA — CoA/DM via hub-agent (topology freeze)

| Field | Spec |
| :--- | :--- |
| **Interface ID** | `IF-WRK-COA` |
| **Producer** | C-WRK outbox handlers `upgrade`, `revoke`, `coa_disconnect` |
| **Path** | C-WRK → **hub-agent** `POST /internal/v1/coa` (mTLS) → hub-agent sends RADIUS CoA/DM UDP to `wg_coa_target_ip:1700` over WG interface |
| **Not used** | FreeRADIUS as CoA originator in Phase 1; public radclient from API VPC without WG route |
| **Auth** | mTLS to hub-agent; CoA packet authenticated with NAS shared secret |
| **Timeout** | Hub-agent 3s UDP; worker retries via outbox |
| **Failure** | RADIUS SQL already updated; session may lag until re-auth; retry CoA; alert if dead |
| **Ownership** | C-WRK builds attrs; C-HUB sends packet |

**Normative CoA attributes (from session_bindings):**

| Priority | Attributes |
| :--- | :--- |
| Required | `User-Name` = radius_username; `NAS-Identifier` if supported by stack |
| Strongly preferred | `Acct-Session-Id` when non-null |
| Common | `Calling-Station-Id` (MAC) |
| Destination | UDP to router `wg_allowed_ip` port 1700 (not public NAS-IP) |

| App event | Packet | Attr changes |
| :--- | :--- | :--- |
| Grace → paid | CoA-Request | New Session-Timeout, Mikrotik-Rate-Limit, byte limits |
| Revoke / refund / dispute / expiry | Disconnect-Request | User-Name + Acct-Session-Id + MAC |
| Data exhaustion | DM | Same |

**NAS prerequisite:** `/radius incoming` enabled; accept from hub WG address; firewall filter on input.

**Package ownership:** `coa` client library lives in shared module; **only C-WRK** invokes it. C-API only enqueues outbox events.

---

### 9.6 IF-API-ROSAPI — Socket mode (S1, live for config management)

| Field | Spec |
| :--- | :--- |
| **When** | `enforcement_mode=socket`; Phase 4; **config management push is live** (network-config + one-off actions) |
| **Transport** | TCP 8728/8729 **only over WG** to `wg_allowed_ip` |
| **Idempotency** | RouterOS object `name` = `radius_username` / entitlement id; provision is upsert (set if exists) |
| **Kick active** | `/ip/hotspot/active/remove` where user=name; PPPoE `/ppp/active remove` |
| **Error taxonomy** | `WG_DOWN`, `ROS_AUTH`, `ROS_TIMEOUT`, `ROS_NOSUCH` → outbox retry or dead |
| **Ownership** | C-WRK socket adapter |

**Parity table (package → RouterOS):**

| Package field | R1 RADIUS | S1 RouterOS property |
| :--- | :--- | :--- |
| duration remaining | Session-Timeout (sec) | `limit-uptime` (HH:MM:SS or seconds per ROS version — normalize to seconds in adapter) |
| rate_limit | Mikrotik-Rate-Limit | `rate-limit` on user/profile |
| data_bytes | Recv/Xmit-Limit | `limit-bytes-total` / profile |
| shared_users | Simultaneous-Use | profile shared-users |
| revoke | DM + delete rad* | disable/remove user + kick active |

#### 9.6.1 Config management over WG — typed structured ops (normative)

Router configuration (settings + one-off actions) executes directly on the NAS
via typed structured operations sent C-API/C-WRK → hub-agent
(`POST /internal/v1/ros/exec`) → RouterOS API (TCP 8728 over WG). Paste-in
`.rsc` / zero-touch is the offline fallback and the first-install bootstrap path.

**Op schema** (defined once in `fleet.ConfigOp`, mirrored as JSON as `ros.Op`
in hub-agent):

```json
{ "menu": "/interface/bridge", "action": "add", "match": {}, "params": {"name": "bridge-syntropy-hs"} }
```

Actions: `remove_where` (`?match` query words), `add`, `set` (find-by-match
then set via `.id`; empty match = global set), `reboot`. Wire request:
`{peer_ip, user, password, ops: [...]}` → `{results: [{index, menu, action, ok, error, note}]}`.
Sequential execution, **stop on first failure** — partial applies are reported
honestly. Limits: max 200 ops, 256 KiB body, 8 s per-op timeout. A `set` whose
match matches nothing is reported `ok` with a note (converges like the RSC
`:do {...} on-error={}` wrapper).

**Allow-list (hub-agent, deny by default):** `/ip/pool`, `/ip/address`,
`/ip/dhcp-server/network`, `/ip/dhcp-server/option`, `/ip/dhcp-server`,
`/ip/hotspot` (+profile/user-profile/walled-garden/ip),
`/ip/firewall/{filter,nat,address-list,mangle}`, `/ip/dns/static`,
`/interface/bridge` (+port), `/interface/wireless` (+security-profiles),
`/interface/wifi` (+security-profiles/security/configuration),
`/interface/list` (+member), `/interface/pppoe-server/server`, `/ppp/profile`,
`/ppp/pppoe-server`, `/system/scheduler`, `/system/graphing/resource`,
`/system/ntp/client`, `/system/identity`, `/system/reboot`. Everything else —
especially `/user`, `/file`, `/system/script`, `/tool` — rejected with
`MENU_FORBIDDEN`. (Deviations from the original list: `/ip/address`,
`/system/identity`, `/interface/pppoe-server/server` and the wifi
security/configuration menus were added because the op builders require them;
`reboot` policy was added to the restricted API group for the reboot op.)

**Failure semantics:** online router + failed push → config job `failed` with
the failing op index/menu/error surfaced in UI and per-op results appended to
`result_report`; the ops-derived fallback RSC + zero-touch command are always
persisted so the operator can converge manually. Router offline (or
`allow_offline_config`) or missing ROS credentials → job
`pending_zero_touch` (zero-touch command shown). There is no silent-success
path: job status is `succeeded` only when every op returned ok.

**One-offs:** metrics/tether/reboot accept `?apply=true` (or POST
`{"apply":true}`) to push ops live; response keeps `{rsc, guidance}` and adds
`{applied, attempted, reason?, report}` — backward compatible. User/group
provisioning stays bootstrap/zero-touch only (`/user` is deny-by-default); the
bootstrap creates the restricted `syntropy-edge` API group
(`policy=read,write,api,test,reboot,!local,!telnet,!ssh,!ftp,!password,!web`)
instead of full admin. Known divergences vs zero-touch scripts: IPv6 tether
rules and firewall rule reordering (`move`) are not expressible as ops and
remain bootstrap-scoped.

---

### 9.7 IF-WG-NAS — MikroTik ↔ WireGuard hub

| Field | Spec |
| :--- | :--- |
| **Transport** | WireGuard UDP; hub `:51820` |
| **Direction** | NAS initiates; reverse tunnel |
| **Keepalive** | `PersistentKeepalive = 25` |
| **Carries** | Management (API); CoA to NAS; **not** user internet |
| **AllowedIPs** | Router: hub services subnet; Hub peer: router `wg_allowed_ip/32` only |
| **MTU** | 1280–1420 guidance in runbook |

---

### 9.8 IF-API-WG — Hub-agent control API

| Field | Spec |
| :--- | :--- |
| **Transport** | HTTPS mTLS (API/worker network → hub-agent) |
| **Ownership** | C-HUB implements; C-API/C-WRK clients |

```
PUT    /internal/v1/peers
  { "public_key", "allowed_ips": ["10.66.0.12/32"] }
DELETE /internal/v1/peers/{public_key}
GET    /internal/v1/peers
  → [{ "public_key", "last_handshake_at", "transfer_rx", "transfer_tx", "endpoint" }]

POST   /internal/v1/coa
  {
    "target_ip": "10.66.0.12",
    "target_port": 1700,
    "secret": "<nas shared secret>",
    "packet_type": "coa|disconnect",
    "attributes": { "User-Name": "e_...", "Acct-Session-Id": "...", "Session-Timeout": "3600", ... }
  }
  → { "ok": true, "code": "ack|nak|timeout", "raw": "..." }
```

Secret in CoA request is decrypted by worker in memory for the call; not logged.

---

### 9.9 IF-PAYSTACK-API — Go API → Paystack

| Field | Spec |
| :--- | :--- |
| **Base** | `https://api.paystack.co` |
| **Auth** | `Authorization: Bearer sk_…` tenant secret |
| **Timeout** | 10s |

| Operation | Endpoint | Used for |
| :--- | :--- | :--- |
| Initialize transaction | `POST /transaction/initialize` | Card/USSD/bank_transfer intents |
| Verify transaction | `GET /transaction/verify/:reference` | FR-PAY-09 manual verify; optional webhook re-check |
| (Optional P2) Dedicated VA | Paystack dedicated NUBAN APIs | Stable per-customer accounts |

Amounts always integer kobo.

---

### 9.10 IF-PAYSTACK-WH — Paystack → Go API

| Field | Spec |
| :--- | :--- |
| **Path** | `POST /v1/webhooks/paystack/{pathToken}` |
| **Auth** | pathToken + `x-paystack-signature` HMAC-SHA512(body, tenant_secret) |
| **ACK** | p95 ≤ 500 ms; heavy work via outbox |

#### 9.10.1 Success algorithm (normative)

```
1. Load credential by pathToken; missing → 404
2. HMAC-SHA512 verify raw body (constant-time); fail → 401
3. Parse event
4. Dispatch per event matrix §9.10.2
5. Return 200 (or 500 only if commit failed after valid sig — Paystack retry)
```

**On `charge.success` TX:**

```
BEGIN
  INSERT payment ON CONFLICT DO NOTHING
  IF inserted:
    intent → paid → fulfillment_pending
    IF existing grace entitlement for intent → outbox(upgrade)
    ELSE → outbox(provision)  -- entitlement row created in same TX as pending/active skeleton
  COMMIT
```

Entitlement **skeleton** in webhook TX: insert entitlement with **`status=pending_fulfillment`** (normative; see §9.1.7 C / §13). Intent moves `paid` → `fulfillment_pending`. Worker writes RADIUS, then sets entitlement `active` (or leaves `grace` if upgrading from grace via separate upgrade path), then intent `fulfilled`. Do not use redesign-only values for the skeleton row.

#### 9.10.2 Event → action matrix (includes FR-PAY-10 P1)

| Paystack event / condition | Intent / payment state | Side effects |
| :--- | :--- | :--- |
| `charge.success` | paid → fulfill path | outbox `provision` or `upgrade` |
| `charge.failed` / transfer rejected signals | `payment_rejected` if unpaid | outbox `revoke` if grace active |
| Refund success (event or verify) | `refunded` | outbox `revoke` + `coa_disconnect`; no automatic re-credit of agent wallets (manual) |
| `charge.dispute.create` / lost dispute | `disputed` | outbox `revoke` + `coa_disconnect`; admin alert Telegram |
| Unknown / ignored | — | 200 log only |

Idempotency: unique payment ids; revoke handlers must be safe if entitlement already revoked.

**Phase note:** Full dispute UX is P1; **HLD requires** webhook matrix and outbox hooks in implementation — silent no-op is non-compliant.

---

### 9.11 IF-API-TERMII — Termii SMS

| Field | Spec |
| :--- | :--- |
| **Base URL** | `https://api.ng.termii.com` (or current Termii API host from docs) |
| **Channel** | **`dnd`** for receipts/OTP/restore — never `generic` for payments |
| **Phone** | Normalized `234…` |

**Minimal send body (illustrative):**

```json
{
  "to": "2348012345678",
  "from": "<sender_id>",
  "sms": "Syntropy: Payment received. Restore: https://gate.syntropy.io/r/...",
  "type": "plain",
  "channel": "dnd",
  "api_key": "<decrypted>"
}
```

**Normative:** Store `notification_logs.provider_ref` from Termii message id when present; on retry, prefer provider dedupe; accept rare duplicate SMS rather than block fulfill (NFR-REL-05).

---

### 9.12 IF-API-WA / IF-API-TG

#### WhatsApp

| Field | Spec |
| :--- | :--- |
| **Transport** | Termii WA channel **or** Meta Cloud API (`graph.facebook.com`) — org config; default Termii-where-possible |
| **Message types** | Prefer **template** messages for receipts/expiry outside 24h session window; session messages only inside customer care window |
| **Idempotency** | Store `provider_ref`; outbox event id as client reference when API allows |

#### Telegram (inbound freeze)

| Field | Spec |
| :--- | :--- |
| **Inbound mode** | **Webhook** `POST /v1/webhooks/telegram/{pathToken}` on C-API (Phase 2) — not long-poll for SaaS |
| **Authz** | Org binds `telegram_chat_id` (and optional user ids) in `comms_credentials`; commands only accepted from bound chat_id |
| **Commands** | `/sales`, `/users`, `/routers` → C-API read models; replies via Bot API |
| **Outbound** | Sales pings, tunnel stale alerts |

---

### 9.13 IF-API-KMS — Envelope encryption

Generate DEK → encrypt plaintext → wrap DEK with CMK → store ciphertext + dek_wrapped + kms_key_id + key_version. Decrypt in memory; zeroize. Used for Paystack secret, RADIUS secret (app copy), RouterOS API pass, comms tokens. KMS down → 503 on ops needing decrypt.

---

### 9.14 IF-WRK-OUTBOX

| Event type | Handler |
| :--- | :--- |
| `provision` | RADIUS/socket create; entitlement active; optional SMS |
| `upgrade` | RADIUS attr update + CoA |
| `revoke` | RADIUS delete/reject + DM |
| `coa_disconnect` | DM only |
| `send_sms` / `send_whatsapp` / `send_telegram` | Comms |

Claim: `FOR UPDATE SKIP LOCKED`; states `pending|processing|done|dead`.

---

### 9.15 IF-WRK-ACCT — Accounting sync

| Field | Spec |
| :--- | :--- |
| **Interface ID** | `IF-WRK-ACCT` |
| **Producer** | C-WRK `acctsync` poll loop |
| **Source** | `radacct` (+ optional accounting live table) |
| **Cadence** | Default **30s** poll; watermark on `radacct.acctuniqueid` / `acctstarttime` |
| **Writes** | `session_bindings.acct_session_id`, MAC, nas fields; `entitlements.bytes_used` |
| **Threshold** | If `bytes_used >= bytes_limit` → outbox `revoke` (idempotent) |
| **Failure** | Lag metrics; do not block Auth path |
| **Ownership** | C-WRK |

---

### 9.16 IF-BROWSER-HS / IF-BROWSER-PORTAL — Captive + Hotspot login (Phase 1 freeze)

#### Network join

1. User associates SSID.  
2. Hotspot intercepts HTTP → redirect to portal (`gate.syntropy.io`) with MikroTik vars when configured (`mac`, `ip`, `link-login`, `link-orig`, router identity).  
3. Walled garden allows portal, API, Paystack, rails, OS captive hosts (Appendix A).

#### Shared post-access provision step (normative Phase 1)

Applies after **any** successful Hotspot provision (paid, grace, voucher, restore re-issue) — not only `charge.success`:

```mermaid
sequenceDiagram
  participant WEB as Next.js Portal
  participant API as Go API
  participant NAS as MikroTik Hotspot
  participant FR as FreeRADIUS

  Note over WEB,API: entitlement_id from paid poll / grace / redeem / restore
  WEB->>API: GET /v1/portal/entitlements/{id}/hotspot_login
  API-->>WEB: hotspot_login once (or revealed without password)
  WEB->>NAS: HTTP POST login_url<br/>username=e_uuid&password=...&dst=...
  NAS->>FR: Access-Request
  FR-->>NAS: Access-Accept
  NAS-->>WEB: Redirect dst / open access
  WEB->>WEB: Show Connected + restore instructions
```

**MikroTik login form contract (HTTP PAP):**

| Field | Value |
| :--- | :--- |
| Method | `POST` (or GET if ROS login page requires — prefer POST) |
| Action | `hotspot_login.login_url` e.g. `http://<gateway>/login` |
| `username` | `e_<uuid>` |
| `password` | one-time revealed secret |
| `dst` | optional success URL on portal |
| `popup` | false |

Bootstrap configures Hotspot to use RADIUS for login (not local-only users).

**Phase 2 optional:** MAC-auth / cookie login after bind — not required for CJ-1/2/3 acceptance.

**Failure modes:**

| Failure | Behavior |
| :--- | :--- |
| provision ready but login POST fails | Show manual username/password + copy; retry button |
| credentials already revealed | User uses restore or admin `POST .../regenerate-credentials` |
| `PROVISION_PENDING` | Poll entitlement handoff / intent status with backoff |
| FR reject | Portal error; worker logs; support verify |

---

### 9.17 IF-BROWSER-CAPPORT — RFC 8910 discovery + RFC 8908 state document

Native OS captive-portal detection support, **additive** to §9.16: the legacy
`dns-name` static record + replaced `login.html` hijack stays untouched for clients
without RFC 8910 support; modern clients skip the CNA hijack entirely.

#### Discovery

Bootstrap emits DHCPv4 **Option 114** (RFC 8910 §4.1) per hotspot network:

```
/ip dhcp-server option add name=syn-capport code=114 value="'https://<portalFQDN>/v1/captive/<portalSlug>'" comment=syntropy-capport
/ip dhcp-server network set [find comment=syntropy-hs] dhcp-option-114=syn-capport
```

Scheme follows the Gate URL rule (`https` for domains, `http` for bare IPs);
generation is skipped when PortalHost is empty/`localhost`. DHCPv6 Option 103 is the
IPv6 equivalent — not generated (no DHCPv6 server on the hotspot bridge today).
Reachability pre-auth is already guaranteed: the walled garden allows the Gate/API FQDN.

#### State endpoint — `GET /v1/captive/{routerSlug}`

Served as `application/captive-portal+json` (exact RFC 8908 media type). The API runs
behind NAT on a VPS and cannot see client IPs, so device identity is **explicit** via
`?mac=` (RouterOS dash or colon form, normalized to Postgres `macaddr`).

| Condition | Response |
| :--- | :--- |
| No `mac`, or MAC unknown / expired / revoked / quota-exhausted | `captive: true`, `user-portal-url` (Gate `/p/{slug}`), `can-extend-session` = org has active purchasable packages; remaining fields omitted |
| MAC bound to entitlement with status `active\|grace`, unexpired, quota available | `captive: false`, `can-extend-session: true`, `seconds-remaining` = `expires_at - now`, `bytes-remaining` = `bytes_limit - bytes_used` (omitted when `bytes_limit IS NULL`) |

Standards compliance: `Cache-Control: no-store`; strong `ETag` (sha256 over the body,
which includes entitlement id + expires_at + bytes_used) honored against
`If-None-Match` → `304 Not Modified` (RFC 8908 §3.3); unknown slug → `404`
`PORTAL_NOT_FOUND`; malformed MAC → `400 PORTAL_INVALID_REQUEST` (raw input never
echoed); rate-limited like other public portal routes. The document never contains
entitlement UUIDs, phone numbers, or credentials. The Gate portal reads the same
endpoint when loaded with a `?mac=` param to render the "time/data remaining"
seamless-return banner (display only; buy/redeem flows are never gated on it).

---

### 9.18 IF-WRK-INTEGRITY — Ghost session remediation + outage compensation (worker)

Billing-integrity sweeps in the outbox worker loop (§9.14 runner):

#### Ghost session remediation (hourly)

Orphaned `radacct` rows — the NAS crashed/rebooted without sending a Stop packet —
hold Simultaneous-Use slots and distort quota views. Two layers:

| Layer | Cadence | Threshold | acctstoptime |
| :--- | :--- | :--- | :--- |
| `acctsync.CloseStale` fast path | every 15s sweep | no interim for 4 min | `NOW()` |
| `acctsync.PurgeGhosts` backstop | hourly | last activity > 1 h ago | **last activity** (`acctupdatetime`) |

The hourly backstop is the compliance job: it sets
`acctstoptime = COALESCE(acctupdatetime, acctstarttime)` (the spec's `last_update`)
so billed session duration never inflates past real usage — catching rows that
slipped through during worker downtime or DB restores.

#### Allowance re-injection (router outage compensation)

Heartbeat = `GREATEST(routers.last_handshake_at, routers.telemetry_at)`.

1. A router silent for more than **30 minutes** opens a `router_outages` row with
   `started_at` = last heartbeat (one open outage per router; disabled routers exempt).
2. While the outage is open, each worker minute injects uncompensated elapsed time
   into **all active voucher entitlements** of that router (`source='voucher'`,
   `status='active'`), plus a one-time **15-minute buffer** on the first payment —
   cumulative total ≈ full outage duration + buffer.
3. On heartbeat recovery the outage closes; any final tail ≥ 60s is paid once.
4. Extension reuses the admin-extend RADIUS mechanics: `expires_at` bump,
   `radreply Session-Timeout`, `radcheck Expiration`, and an outbox `upgrade`
   CoA so live sessions get the new limit immediately. Audit rows are written as
   actor_type `system`, action `voucher.compensate`.

Decision math lives in `compensation.PlanCompensation` (pure, unit-tested);
SQL application in `internal/compensation/service.go`. Expired-during-outage
reactivation is deliberately out of scope until an operator requests it.

---

## 10. Sequence Diagrams — Critical Journeys

### 10.1 CJ-1 — Instant hotspot pay (card / USSD)

```mermaid
sequenceDiagram
  autonumber
  participant U as Chidi Browser
  participant NAS as MikroTik
  participant WEB as Next.js Portal
  participant API as Go API
  participant PS as Paystack
  participant PG as PostgreSQL
  participant WRK as Worker
  participant FR as FreeRADIUS

  U->>NAS: Associate SSID
  NAS->>U: Redirect → gate.syntropy.io?router=slug&mac=...
  U->>WEB: Open portal
  WEB->>API: GET /v1/portal/{slug}/packages
  API-->>WEB: Packages
  U->>WEB: Select package
  WEB->>API: POST /v1/portal/intents
  API->>PG: INSERT intent + snapshot
  API->>PS: POST /transaction/initialize
  API-->>WEB: public_key, reference, amount_kobo
  WEB->>U: Paystack Popup amount=amount_kobo
  U->>PS: Pay card/USSD
  PS->>API: charge.success webhook
  API->>API: HMAC verify
  API->>PG: payment + outbox provision
  API-->>PS: 200
  WRK->>PG: radcheck/radreply; entitlement active; intent fulfilled
  WEB->>API: GET intent (poll) → fulfilled + entitlement_id
  WEB->>API: GET /v1/portal/entitlements/{id}/hotspot_login
  API-->>WEB: hotspot_login once
  WEB->>NAS: POST /login username password
  NAS->>FR: Access-Request User-Name=e_uuid
  FR-->>NAS: Access-Accept
  NAS-->>U: Online
  WRK->>WRK: optional send_sms outbox
```

### 10.2 CJ-2 — Bank transfer with three clocks

```mermaid
sequenceDiagram
  participant U as Browser
  participant WEB as Next.js
  participant API as Go API
  participant PG as PostgreSQL
  participant WRK as Worker
  participant HUB as Hub-agent
  participant NAS as MikroTik
  participant PS as Paystack

  U->>WEB: Bank transfer
  WEB->>API: POST /v1/portal/intents channel_preference=bank_transfer
  API->>PS: initialize channels bank_transfer
  API->>PG: intent + VA fields + clocks
  API-->>WEB: bank_transfer.va_*
  WEB->>API: POST .../grace
  API->>PG: entitlement pending_fulfillment; outbox provision; intent grace_active path
  API-->>WEB: entitlement_id + provision_status=pending
  WRK->>PG: RADIUS short timeout; entitlement status=grace
  WEB->>API: GET /v1/portal/entitlements/{id}/hotspot_login
  API-->>WEB: hotspot_login once
  WEB->>NAS: POST /login username password
  alt Webhook during grace
    PS->>API: charge.success
    API->>PG: paid; outbox upgrade
    WRK->>PG: full radreply; entitlement active
    WRK->>HUB: POST /internal/v1/coa
    HUB->>NAS: CoA-Request over WG
  else Grace ends unpaid
    WRK->>PG: grace_expired; outbox revoke
    WRK->>HUB: Disconnect-Request
  else Paid after grace
    PS->>API: charge.success
    API->>PG: outbox provision full
    WEB->>API: GET hotspot_login (or already online via CoA)
    WEB->>NAS: login if needed
  end
```

**Clocks:** grace 5m · intent 1h · late fulfill 7d (`grace_policy`). Credential handoff: §9.1.7 A (shared).

### 10.3 CJ-3 — Agent voucher

```mermaid
sequenceDiagram
  participant F as Funke
  participant WEB as Next.js
  participant API as Go API
  participant PG as PostgreSQL
  participant WRK as Worker
  participant NAS as MikroTik
  participant U as Buyer Browser

  F->>WEB: Issue batch
  WEB->>API: POST /v1/agents/me/vouchers/batches Idempotency-Key
  API->>PG: BEGIN atomic balance check + ledger append + vouchers
  API-->>WEB: codes once + print payload
  U->>WEB: Enter voucher code
  WEB->>API: POST /v1/portal/redeem
  API->>PG: redeem once; entitlement pending_fulfillment; outbox provision
  API-->>WEB: entitlement_id + provision_status=pending
  WRK->>PG: radcheck/radreply; entitlement active
  WEB->>API: GET /v1/portal/entitlements/{id}/hotspot_login
  API-->>WEB: hotspot_login once
  WEB->>NAS: POST /login username password
  NAS-->>U: Online
```

### 10.4 CJ-4 — Router onboard CGNAT

```mermaid
sequenceDiagram
  participant T as Tunde
  participant API as Go API
  participant PG as PostgreSQL
  participant HUB as Hub-agent
  participant NAS as MikroTik
  participant FR as FreeRADIUS

  T->>API: Create site/router
  API->>PG: router + nas_identifier + secrets encrypted
  T->>API: POST bootstrap
  API->>HUB: PUT peer
  API->>PG: materialize nas.secret plaintext for FR
  API-->>T: .rsc + one-time WG private + RADIUS secret
  T->>NAS: Import .rsc
  NAS->>HUB: WG handshake keepalive 25s
  NAS->>FR: Test Access-Request (public UDP)
  HUB-->>API: handshake poll → last_handshake_at
```

### 10.5 Grace upgrade via CoA

```mermaid
sequenceDiagram
  participant WRK as Worker
  participant PG as PostgreSQL
  participant HUB as Hub-agent
  participant NAS as MikroTik

  WRK->>PG: Claim upgrade; update radreply
  WRK->>PG: Load session_bindings acct_session_id
  WRK->>HUB: POST /internal/v1/coa target=wg_ip
  HUB->>NAS: CoA-Request over WG
  NAS-->>HUB: CoA-ACK
```

### 10.6 CJ-5 — Owner monitoring

```mermaid
sequenceDiagram
  participant U as Usman
  participant WEB as Admin UI
  participant API as Go API
  participant PG as PostgreSQL
  participant WRK as Worker
  participant TG as Telegram

  U->>WEB: Open P&L
  WEB->>API: GET /v1/reports/pnl?from&to
  API->>PG: SUM payments - expenses
  API-->>WEB: Report
  U->>WEB: POST /v1/expenses
  WEB->>API: Create expense
  Note over WRK,TG: Tunnel health
  WRK->>HUB: GET peers handshakes
  WRK->>PG: last_handshake_at stale > threshold
  WRK->>TG: sendMessage chat_id bound to org
  U->>TG: /sales
  TG->>API: webhook telegram pathToken
  API->>TG: reply sales summary
```

---

## 11. Enforcement Modes — R1 vs S1

| Dimension | **R1 RADIUS** (default) | **S1 Socket** (micro) |
| :--- | :--- | :--- |
| Auth path | NAS → public FR :1812 | Local ROS user DB |
| Fulfillment | radcheck/radreply | ROS API over WG |
| Mid-session | CoA via hub-agent | set/kick via API |
| Scale | Multi-router, PPPoE | &lt;50 concurrent |
| Flag | `enforcement_mode=radius` | `socket` |

Note: the §9.6.1 config-management push (typed ops over WG) changes only the
*config management* channel. This table is unaffected — AAA stays RADIUS in
both modes (`enforcement_mode` semantics unchanged).

---

## 12. Trust Boundaries & Security per Interface

| Interface | Threat | Severity | Mitigation |
| :--- | :--- | :--- | :--- |
| IF-WEB-API | Token theft / XSS | High | Short-lived Bearer; refresh discipline; CSP on web |
| IF-WEB-API | Portal spam | Medium | §9.1.4 rate limits |
| IF-PAYSTACK-WH | Forged webhooks | Critical | Path token + HMAC tenant secret |
| IF-PAYSTACK-API | Secret leak | Critical | KMS; never to Next.js |
| IF-NAS-RADIUS | Spoofed NAS | High | Strong secrets; NAS-Identifier; rate at FR |
| IF-WRK-COA | CoA injection | High | Only hub-agent on WG; NAS accept list |
| IF-API-ROSAPI | Public API exposure | Critical | WG-only |
| IF-API-RADIUS-SQL nas.secret | DB dump | High | Restrict role; disk encryption; rotation |
| Vouchers | Guessing | High | Entropy + hash + lock |

RBAC only in Go middleware (NFR-SEC-05).

---

## 13. Data Model Changes

DDL authority remains redesign §9. **HLD-required migration follow-ups:**

1. `session_bindings`: `acct_session_id`, `nas_identifier`, `nas_ip_address`, `wg_coa_target_ip`  
2. `entitlements.status` allowed values: **`pending_fulfillment`**, `grace`, `active`, `expired`, `revoked` (extends redesign list)  
3. `entitlements`: `credentials_delivered_at`; password only in radcheck (no app plaintext column preferred)  
4. `routers`: enforce non-null unique `nas_identifier`; `hotspot_login_base_url`  
5. Org-level (or denormalized) RADIUS **packet-auth** secret for CGNAT catch-all client (§9.4.1.1)  
6. `audit_logs` table (actor, action, entity, meta, created_at) — include `regenerate_credentials`  
7. Intent status includes refunded/disputed transitions  

### 13.1 Ownership of data

| Data class | Writer | Readers |
| :--- | :--- | :--- |
| App domain | C-API | C-API, C-WRK |
| radcheck/radreply/nas | C-WRK / fleet | FreeRADIUS |
| radacct | FreeRADIUS | C-WRK acctsync |
| Outbox | C-API enqueue; C-WRK claim | — |

---

## 14. API / Interface Changes (implementer freeze points)

| Layer | Freeze |
| :--- | :--- |
| REST | Error envelope; `/v1`; portal + admin + webhooks §9.1.5; shared handoff §9.1.7 |
| Money | int64 kobo; Idempotency-Key; Paystack `amount` mapping |
| AAA | Public 1812/1813; CoA via hub; NAS-Identifier; catch-all FR client; Hotspot handoff all sources |
| Outbox | event types including revoke/coa |
| Modes | radius \| socket |

---

## 15. Alternatives Considered

### Alt-A — Next.js BFF owns secrets  
**Rejected** — PRD façade mandate.

### Alt-B — RADIUS Auth/Acct only over WG (no public 1812)  
| Pros | Cons |
| :--- | :--- |
| Smaller public attack surface | Every Auth depends on WG uptime; bootstrap complexity; FR must be on hub network |
| **Rejected for Phase 1 default** | Hybrid (public Auth/Acct + CoA-over-WG) preferred for CGNAT reliability of *new logins* even when management flaps. May revisit as hard mode for high-security orgs. |

### Alt-C — User Manager only  
**Rejected** — weak multi-tenant SaaS.

### Alt-D — Synchronous webhook fulfillment  
**Rejected** — breaks ACK SLO.

### Alt-E — Platform Paystack aggregation  
**Rejected** — BYOK only.

### Alt-F — Cookie session on API for admin Phase 1  
**Deferred** — Bearer header freezes CSRF surface; cookies optional later.

---

## 16. Observability

| Signal | What | Alert |
| :--- | :--- | :--- |
| Logs | `request_id`, `org_id`, `intent_id`, `router_id`, `nas_identifier` | Error rate |
| Metrics | webhook_ack_ms, provision_latency_ms, **login_handoff_success**, outbox_lag, coa_ack_total, acct_sync_lag, wg_peers_online, radius_accept_total | lag&gt;60s; handshake stale&gt;2m; coa nak rate |
| Health | `/healthz`, `/readyz` (PG) | LB |

---

## 17. Rollout Plan

| Stage | Scope | Flags |
| :--- | :--- | :--- |
| Lab | FR public UDP + one MikroTik + WG CoA | — |
| Staging | Paystack test; Termii test | — |
| Pilot | RADIUS only | socket off |
| GA | Agents, PPPoE, socket, WA, disputes | per-org flags |

Rollback: previous API binary; RADIUS attr fix + DM; webhook disable switch.

---

## 18. Risks

| Risk | Severity | Mitigation |
| :--- | :--- | :--- |
| Public RADIUS UDP abuse | High | Strong secrets; FR rate limits; monitoring; optional IP allowlists later |
| CoA without acct_session_id | Medium | Prefer User-Name+MAC; improve via IF-WRK-ACCT |
| Walled garden miss | High | Appendix A checklist + tests |
| FR nas.secret dump | High | Dual-store policy + rotation |
| Phase 0 overload | Medium | Re-bucketed PR plan §PR Plan |

---

## 19. Open Questions

| # | Question | Default |
| :--- | :--- | :--- |
| HLD-OQ-1 | ~~Hub control mechanism~~ | **Frozen:** hub-agent HTTP mTLS |
| HLD-OQ-2 | ~~Hotspot login mode~~ | **Frozen Phase 1:** entitlement username/password HTTP PAP form; MAC-auth optional later |
| HLD-OQ-3 | ~~CoA sender~~ | **Frozen:** hub-agent CoA egress; worker invokes via IF-API-WG |
| HLD-OQ-4 | ~~Cookie cross-origin~~ | **Frozen Phase 1:** Bearer JWT for admin; portal opaque body token |
| HLD-OQ-5 | WhatsApp Termii vs Meta | Termii where possible |
| HLD-OQ-6 | Single Next.js app | One app, route groups |
| HLD-OQ-7 | Future RADIUS-over-WG-only hard mode? | Not Phase 1; reassess post pilot |

---

## 20. Traceability Matrix — PRD → Interfaces

| PRD ID | Interfaces |
| :--- | :--- |
| FR-AUTH-01…05 | IF-WEB-API, IF-API-PG (audit_logs) |
| FR-FLT-01…05 | IF-WEB-API, IF-API-PG, IF-API-WG, IF-WG-NAS |
| FR-PKG-01…03 | IF-WEB-API, IF-API-PG |
| FR-PAY-01…10 | IF-WEB-API, IF-PAYSTACK-API, IF-PAYSTACK-WH, IF-API-PG, IF-WRK-OUTBOX |
| FR-ENT-01…07 | IF-API-RADIUS-SQL, IF-NAS-RADIUS, IF-WRK-COA, IF-WRK-ACCT, IF-BROWSER-HS |
| FR-AGT-01…07 | IF-WEB-API, IF-API-PG |
| FR-COM-01…04 | IF-API-TERMII, IF-API-WA, IF-API-TG, IF-WRK-OUTBOX |
| FR-FIN-01…03 | IF-WEB-API, IF-API-PG |
| FR-UI-01…06 | IF-WEB-API, IF-BROWSER-PORTAL |
| FR-NET-01…05 | IF-BROWSER-HS, IF-NAS-RADIUS, IF-API-RADIUS-SQL, IF-API-ROSAPI |
| NFR-SEC-01…08 | IF-API-KMS, IF-PAYSTACK-WH, IF-WEB-API |
| NFR-REL-01…05 | IF-WRK-OUTBOX, IF-PAYSTACK-WH |

---

## 21. References

1. `docs/prd/2026-08-03-syntropy-prd.md`  
2. `2026-08-01-syntropy-system-redesign.md`  
3. `docs/research/2026-08-03-syntropy-domain-research.md`  
4. Paystack webhooks / initialize / verify  
5. FreeRADIUS CoA docs  
6. WireGuard PersistentKeepalive  
7. Termii Messaging API (DND)  

---

## Appendix A — Bootstrap artifact checklist

`POST /v1/routers/{id}/bootstrap` returns JSON:

```json
{
  "rsc": "/.... full script ....",
  "secrets_one_time": {
    "wg_private_key": "...",
    "radius_secret": "...",
    "api_user": "syntropy",
    "api_password": "..."
  },
  "public": {
    "wg_public_key": "...",
    "wg_address": "10.66.0.12/32",
    "nas_identifier": "nf-550e8400e29b",
    "radius_primary": "radius.syntropy.io:1812",
    "radius_acct": "radius.syntropy.io:1813",
    "hotspot_login_base_url": "http://10.10.0.1/login"
  }
}
```

**`.rsc` must include blocks:**

1. WireGuard interface + peer (hub endpoint, keepalive 25, AllowedIPs)  
2. RADIUS client: address `radius.syntropy.io`, secret, auth/acct ports; **system identity = NAS-Identifier** (RouterOS `/radius` has no `nas-id`)  
3. `/radius incoming` enabled; accept from hub WG IP  
4. Hotspot profile: RADIUS login; walled-garden domains (gate, api, paystack/PSPs — not OS captive probes)  
5. HTTP splash (`login.html`) + same-origin PAP (`connect.html`) + redirect to Gate with identity query params  
6. Optional: API user for socket mode  
7. Firewall: allow WG; allow RADIUS outbound; allow CoA from hub WG; block public 8728  
8. DHCP Option 114 captive-portal API URL (RFC 8910) when PortalHost is public; legacy login.html hijack retained for non-RFC 8910 clients  

**One-time display rules:** `secrets_one_time` shown once; API sets `bootstrap_secrets_delivered_at`; re-bootstrap rotates secrets.

**Stored encrypted:** radius secret, api password, WG private key **not** re-stored after delivery (only public key retained) — private key only on NAS after import.

**Bootstrap stays zero-touch:** first-install (and re-bootstrap with key
rotation) always uses the paste-in/fetch `.rsc` path — chicken-and-egg: no WG
tunnel exists before bootstrap, so the §9.6.1 op push cannot be used.
Re-bootstrap over WG is out of scope.

---

## Key Decisions

| ID | Decision | Rationale | Revisit when |
| :--- | :--- | :--- | :--- |
| **KD-HLD-1** | Go API sole façade | Money + multi-tenant isolation | **Release checklist gate — never Phase 0–4** |
| **KD-HLD-2** | Next.js UI only | Blast radius | **Release checklist gate** |
| **KD-HLD-3** | Interface IDs are contract names | PR/test vocabulary | Additive only |
| **KD-HLD-4** | R1 default; S1 opt-in | Scale vs micro | After Phase 4 |
| **KD-HLD-5** | Webhook ACK + outbox | Paystack at-least-once | Never |
| **KD-HLD-6** | CoA via **hub-agent over WG** | CGNAT cannot accept public CoA | If all NAS get public IPs (rare) |
| **KD-HLD-7** | WG management plane only | Security | Never |
| **KD-HLD-8** | Hub-agent for peers **and CoA** | Single tunnel control plane | — |
| **KD-HLD-9** | Per-org Paystack path + HMAC | BYOK | Never |
| **KD-HLD-10** | int64 kobo + snapshots | Zero leakage | Never |
| **KD-HLD-11** | Entitlement UUID identity | MAC randomization | Never |
| **KD-HLD-12** | FR SQL written by workers/fleet only | No dual writers from UI | Never |
| **KD-HLD-13** | Brand rename orthogonal to contracts | Stability | Marketing only |
| **KD-HLD-14** | **Hybrid AAA:** public Auth/Acct UDP; CoA-over-WG | CGNAT login reliability + reverse CoA | High-security RADIUS-over-WG mode |
| **KD-HLD-15** | **Hotspot Phase 1 login:** `e_<uuid>` + password via portal→NAS HTTP form; **shared handoff** for paid/grace/voucher/restore via `GET .../hotspot_login` | Implementable ≤10s path; one FE contract | MAC-auth Phase 2 |
| **KD-HLD-19** | FR CGNAT client = catch-all + org-scoped packet secret + required NAS-Identifier | Source-IP client map fails under CGNAT | WG Auth hard mode |
| **KD-HLD-16** | **NAS-Identifier** primary client match | Shared CGNAT egress IPs | — |
| **KD-HLD-17** | Admin auth Phase 1 = **Bearer JWT** | Avoid cross-site cookie CSRF | Cookie+CSRF later |
| **KD-HLD-18** | Wallet = append-only ledger + atomic balance | Accurate terminology | Full GL if finance requires |

---

## PR Plan

Re-bucketed for realistic Phase 0 density. Each PR lands tests for its boundary.

### Phase 0 — Week 1 foundations (PR-01…05)

#### PR-01 — Monorepo skeleton & CI
| Field | Content |
| :--- | :--- |
| **Title** | `chore: monorepo layout api+web+deploy skeletons` |
| **Components** | `services/api`, `apps/web`, CI |
| **Deps** | None |

#### PR-02 — Core schema IF-API-PG
| Field | Content |
| :--- | :--- |
| **Title** | `feat(db): organizations sites routers credentials outbox audit schema` |
| **Deps** | PR-01 |
| **Description** | Includes `nas_identifier`, outbox, audit_logs stub |

#### PR-03 — KMS envelope IF-API-KMS
| Field | Content |
| :--- | :--- |
| **Title** | `feat(security): envelope encrypt decrypt` |
| **Deps** | PR-02 |

#### PR-04 — Auth JWT + RBAC (Bearer)
| Field | Content |
| :--- | :--- |
| **Title** | `feat(auth): member login JWT bearer roles middleware` |
| **Deps** | PR-02 |

#### PR-05 — Org credentials APIs
| Field | Content |
| :--- | :--- |
| **Title** | `feat(orgs): paystack and comms credential APIs` |
| **Deps** | PR-03, PR-04 |

### Phase 0.5 / Early Phase 1 — Fleet & AAA lab (PR-06…09)

#### PR-06 — WireGuard hub-agent + IF-API-WG (peers + CoA endpoint stub)
| Field | Content |
| :--- | :--- |
| **Title** | `feat(fleet): hub-agent peers handshakes and coa endpoint` |
| **Deps** | PR-02 |

#### PR-07 — Router CRUD + bootstrap Appendix A
| Field | Content |
| :--- | :--- |
| **Title** | `feat(fleet): router CRUD bootstrap rsc nas dual-store` |
| **Deps** | PR-05, PR-06 |
| **Description** | Materialize `nas.secret`; unique nas_identifier |

#### PR-08 — FreeRADIUS public UDP + SQL schema
| Field | Content |
| :--- | :--- |
| **Title** | `feat(radius): freeradius 1812/1813 sql nas identifier matching` |
| **Deps** | PR-02, PR-07 |

#### PR-09 — Packages + portal list
| Field | Content |
| :--- | :--- |
| **Title** | `feat(portal): packages CRUD and public list rate limits` |
| **Deps** | PR-04, PR-07 |

### Phase 1 — Pay & RADIUS fulfill (PR-10…14)

#### PR-10 — PaymentIntent + Paystack initialize (card + bank VA fields)
| Field | Content |
| :--- | :--- |
| **Title** | `feat(payments): intents paystack initialize card and bank_transfer VA` |
| **Deps** | PR-05, PR-09 |

#### PR-11 — Webhook + outbox + event matrix success path
| Field | Content |
| :--- | :--- |
| **Title** | `feat(webhooks): paystack HMAC idempotent payment outbox` |
| **Deps** | PR-10 |

#### PR-12 — Provision worker RADIUS + hotspot credentials
| Field | Content |
| :--- | :--- |
| **Title** | `feat(workers): provision e_uuid radcheck radreply session_bindings` |
| **Deps** | PR-08, PR-11 |

#### PR-13 — Portal checkout + status enum + Hotspot login handoff UI
| Field | Content |
| :--- | :--- |
| **Title** | `feat(web): portal checkout poll and mikrotik login post` |
| **Deps** | PR-10, PR-12 |

#### PR-14 — IF-WRK-ACCT accounting sync
| Field | Content |
| :--- | :--- |
| **Title** | `feat(workers): radacct sync acct_session_id bytes_used` |
| **Deps** | PR-12 |

### Phase 2 — Grace, CoA, comms, restore (PR-15…20)

#### PR-15 — Grace clocks + sweeper
| Field | Content |
| :--- | :--- |
| **Title** | `feat(payments): bank transfer grace three clocks` |
| **Deps** | PR-12 |

#### PR-16 — CoA upgrade/disconnect via hub-agent
| Field | Content |
| :--- | :--- |
| **Title** | `feat(radius): coa disconnect grace upgrade via hub-agent` |
| **Deps** | PR-06, PR-14, PR-15 |

#### PR-17 — Termii DND SMS
| Field | Content |
| :--- | :--- |
| **Title** | `feat(comms): termii dnd sms outbox` |
| **Deps** | PR-11 |

#### PR-18 — WhatsApp receipts/expiry (FR-COM-02)
| Field | Content |
| :--- | :--- |
| **Title** | `feat(comms): whatsapp template receipts and expiry` |
| **Deps** | PR-17 |

#### PR-19 — Restore token + optional OTP
| Field | Content |
| :--- | :--- |
| **Title** | `feat(entitlements): restore token rebind` |
| **Deps** | PR-12, PR-17 |

#### PR-20 — Telegram alerts + inbound webhook commands (CJ-5)
| Field | Content |
| :--- | :--- |
| **Title** | `feat(comms): telegram tunnel alerts and command webhook` |
| **Deps** | PR-06, PR-17 |

### Phase 2/P1 support paths (PR-21…22)

#### PR-21 — Manual Paystack verify (FR-PAY-09)
| Field | Content |
| :--- | :--- |
| **Title** | `feat(payments): admin verify paystack reference` |
| **Deps** | PR-11 |

#### PR-22 — Refund/dispute webhook revoke path (FR-PAY-10)
| Field | Content |
| :--- | :--- |
| **Title** | `feat(webhooks): refund dispute revoke coa matrix` |
| **Deps** | PR-16 |

#### PR-23 — Audit log query API (FR-AUTH-05)
| Field | Content |
| :--- | :--- |
| **Title** | `feat(audit): admin audit log list` |
| **Deps** | PR-04 |

### Phase 3 — Agents & P&L (PR-24…26)

#### PR-24 — Agent CRUD + wallet + vouchers
| Field | Content |
| :--- | :--- |
| **Title** | `feat(agents): crud atomic wallet voucher batch redeem` |
| **Deps** | PR-12 |

#### PR-25 — Agent print BLE/PDF
| Field | Content |
| :--- | :--- |
| **Title** | `feat(web): agent thermal ble and pdf grid` |
| **Deps** | PR-24 |

#### PR-26 — Expenses CRUD + reports (CJ-5)
| Field | Content |
| :--- | :--- |
| **Title** | `feat(reports): expenses crud revenue pnl` |
| **Deps** | PR-11, PR-04 |

### Phase 4 — PPPoE & socket (PR-27…28)

#### PR-27 — PPPoE attributes + portal credentials
| Field | Content |
| :--- | :--- |
| **Title** | `feat(pppoe): framed attrs and credential reveal` |
| **Deps** | PR-12 |

#### PR-28 — Socket mode IF-API-ROSAPI parity
| Field | Content |
| :--- | :--- |
| **Title** | `feat(socket): routeros api provision over wg` |
| **Deps** | PR-07, PR-12 |

### Hardening (PR-29…30)

#### PR-29 — OpenAPI + contract tests
| Field | Content |
| :--- | :--- |
| **Title** | `docs(api): openapi v1 contract tests` |
| **Deps** | PR-13, PR-24 |

#### PR-30 — Self-host compose smoke
| Field | Content |
| :--- | :--- |
| **Title** | `chore(deploy): self-host compose api web pg radius wg hub-agent` |
| **Deps** | PR-04, PR-08, PR-12, PR-13, PR-06 |
| **Description** | Full path smoke: login UI optional; API+FR+WG minimum |

**Phase mapping:** Phase 0 = PR-01…05; Phase 0.5/1 lab = PR-06…14; Phase 2 = PR-15…23; Phase 3 = PR-24…26; Phase 4 = PR-27…28; GA hardening = PR-29…30.

---

## Document history

| Version | Date | Notes |
| :--- | :--- | :--- |
| 1.0.0 | 2026-08-03 | Initial HLD / SAIS after PRD v1.0.0 |
| 1.1.0 | 2026-08-03 | Design review revision: hybrid AAA, Hotspot login, CoA topology, dual-store secrets, acct bindings, VA contract, refund matrix, REST/PR gaps, rate limits, Bearer auth freeze |
| 1.2.0 | 2026-08-03 | Re-review: shared hotspot_login for grace/voucher/restore; FR catch-all client recipe; TG+Paystack webhooks in REST catalog; regenerate-credentials; entitlement pending_fulfillment; PR-24…26 header |

---

*End of System Architecture & Interface Specification (HLD) — Syntropy v1.2.0*
