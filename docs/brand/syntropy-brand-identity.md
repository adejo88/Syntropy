# Syntropy Brand Identity

| Field | Value |
| :--- | :--- |
| **Product** | Syntropy |
| **Parent company** | Salanium Technologies |
| **Status** | Canonical brand reference |
| **Date** | 2026-08-04 |
| **Authority** | [ADR-0001](../adr/0001-brand-syntropy.md) |

---

## 1. Brand identity

| Element | Copy |
| :--- | :--- |
| **Product name** | Syntropy |
| **Parent company** | Salanium Technologies |
| **Tagline (primary)** | Order in the network. |
| **Tagline (secondary)** | The unified engine for network commerce. |
| **One-liner** | Syntropy brings syntropy to fragmented networks—unifying edge hardware, RADIUS authentication, and payment gateways into a single, high-performance control plane. |

**Voice:** Precise, infrastructure-grade, calm confidence. Prefer short technical sentences over hype. Avoid consumer “Fi” slang and retired names (**JostiFi**, **NairaFi**).

**Audience:** WISP / WiFi operators, network engineers, and finance operators who need a control plane—not a consumer app brand.

---

## 2. The Syntropy Suite

| Product | Description |
| :--- | :--- |
| **Syntropy Core** | The central Go API, PostgreSQL database, and KMS-secured control plane. The brain that orchestrates everything. |
| **Syntropy Edge** | Lightweight agent/scripts on MikroTik routers (e.g. L009). Manages WireGuard/Tailscale tunnels and pushes telemetry to Core. |
| **Syntropy Gate** | Mobile-first captive portal (React/Next.js) where end users select packages and pay. |
| **Syntropy Radius** | Managed FreeRADIUS cluster. AAA (Authentication, Authorization, Accounting) and enforcement of speed/data limits. |
| **Syntropy Ledger** | Billing engine. Ingests Stripe/Paystack webhooks, reconciles with RADIUS accounting, and holds financial truth (money as integer kobo for NGN). |
| **Syntropy Pulse** | Real-time telemetry dashboard: router CPU, active sessions, bandwidth flow, and network health. |

### 2.1 Suite ↔ engineering map (Phase 0)

| Suite product | Deployable / path | HLD components (approx.) |
| :--- | :--- | :--- |
| Core | `services/api` | C-API, C-WRK, C-PG |
| Edge | `services/hub-agent`, router scripts | C-HUB, NAS side of IF-WG-NAS |
| Gate | `apps/web` portal routes | C-WEB (portal), IF-BROWSER-HS / PORTAL |
| Radius | `deploy/radius` + FreeRADIUS fleet | C-FR |
| Ledger | Domain modules in Core | IF-PAYSTACK-*, outbox, entitlements money path |
| Pulse | `apps/web` admin telemetry | C-WEB (admin) |

Do **not** split into six production services until an ADR says so. Suite names are product and ownership language first.

---

## 3. Visual identity & design direction

Positioning: high-end Silicon Valley infrastructure (think Vercel, Stripe, Datadog)—abstract science made operational.

### 3.1 Color palette

| Token | Role | Guidance |
| :--- | :--- | :--- |
| **Void Black** | Foundation, chrome, deep UI | Near-black base; avoid pure `#000` for large fields if accessibility suffers |
| **Deep Space Blue** | Secondary foundation, panels | Cool navy/indigo under void |
| **Electric Cyan** | Primary accent — flow, active links, focus | Use for CTAs, status “live”, charts of throughput |
| **Neon Mint** | Alternate accent — success, healthy paths | Prefer for positive health; do not clash cyan+mint in one control |
| **Stark Silver / White** | Text, precision lines, borders | High-contrast type on void; silver hairlines for grids |

**Meaning**

- Void / deep space = infrastructure and blank canvas  
- Cyan / mint = data flow, speed, active connections  
- Silver / white = order and engineering exactness  

### 3.2 Logo concepts

1. **The Converging Node** — Abstract “S” of fragmented lines converging into one solid, glowing point (integration of edge, auth, and payments into a single control plane).  
2. **The Lattice** — Clean geometric grid with one central node highlighted (Core controlling Edge).

Logo assets: TBD. Until then use wordmark **Syntropy** in Geist/Inter bold with a single cyan node glyph if needed.

### 3.3 Typography

| Use | Family (examples) |
| :--- | :--- |
| Headings / UI | Inter, Geist, or equivalent sharp modern sans |
| Code / data / IDs | JetBrains Mono, Fira Code, or ui-monospace stack |

---

## 4. Hostnames & identifiers

| Host | Role |
| :--- | :--- |
| `api.syntropy.io` | Core API + webhooks |
| `gate.syntropy.io` | Gate (captive portal) |
| `app.syntropy.io` | Admin, agent, Pulse |
| `radius.syntropy.io` | Radius AAA |
| `hub.syntropy.io` | WireGuard hub |

| Surface | Convention |
| :--- | :--- |
| Go module | `github.com/salanium/syntropy/...` |
| npm scope | `@syntropy/*` |
| Images | `syntropy-core`, `syntropy-web`, `syntropy-worker`, `syntropy-edge` |
| Env prefix | `SYNTROPY_*`, `NEXT_PUBLIC_SYNTROPY_*` |
| OpenAPI extension | `x-syntropy-phase` |

---

## 5. Retired names

| Name | Status |
| :--- | :--- |
| **NairaFi** | Retired — do not use in UI/marketing |
| **JostiFi** / **Jostifi** | Retired — replaced by Syntropy 2026-08-04 |

Historical research docs may mention retired names for provenance only.

---

## 6. Boilerplate snippets

**Footer / about**

> Syntropy by Salanium Technologies — Order in the network.

**Elevator (one breath)**

> Syntropy is the unified control plane for network commerce: edge hardware, RADIUS, and payments—ordered into one high-performance system.

**Stack blurb**

> Core (Go + Postgres + KMS) · Edge (MikroTik agents) · Gate (captive portal) · Radius (AAA) · Ledger (billing truth) · Pulse (telemetry)
