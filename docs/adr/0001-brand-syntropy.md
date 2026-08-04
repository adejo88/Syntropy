# ADR 0001: Brand locked as Syntropy (Salanium Technologies)

| Field | Value |
| :--- | :--- |
| **Status** | Accepted |
| **Date** | 2026-08-04 |
| **Deciders** | Product / Founders |
| **Related** | Brand research `docs/research/2026-08-03-brand-naming-jos-premium.md` (historical); KD-HLD-13; brand identity `docs/brand/syntropy-brand-identity.md` |
| **Supersedes** | Prior lock of product name as **JostiFi** (same ADR number; content rewritten 2026-08-04) |

---

## Context

The product is a multi-tenant WiFi & WISP network-commerce platform (Hotspot + PPPoE, RADIUS AAA, Paystack BYOK, MikroTik fleets, WireGuard CGNAT). Early docs used working titles **NairaFi** and **JostiFi**. Founders locked a new commercial and engineering brand:

- **Product:** Syntropy  
- **Parent company:** Salanium Technologies  
- Modular **Syntropy Suite** naming for infrastructure surfaces (Core, Edge, Gate, Radius, Ledger, Pulse)

Customer-facing identity, legal entity naming, domains, design system, and engineering hostnames must not drift independently.

---

## Decision

### 1. Legal / commercial names

| Layer | Name |
| :--- | :--- |
| **Parent company** | **Salanium Technologies** |
| **Product** | **Syntropy** |
| **Tagline (primary)** | Order in the network. |
| **Tagline (secondary)** | The unified engine for network commerce. |
| **One-liner** | Syntropy brings syntropy to fragmented networks—unifying edge hardware, RADIUS authentication, and payment gateways into a single, high-performance control plane. |

1. **NairaFi** and **JostiFi** are **retired** for all customer-facing use (UI, marketing, sales, support). Historical research may retain those names with an explicit “retired” note.
2. Engineering identifiers use `syntropy` (lowercase). Org/module paths prefer `salanium` / `github.com/salanium/syntropy`.

### 2. The Syntropy Suite (product ecosystem)

Logical products (may share deployables; not necessarily separate repos in Phase 0):

| Product | Role | Primary engineering map |
| :--- | :--- | :--- |
| **Syntropy Core** | Central Go API, PostgreSQL, KMS-secured control plane; orchestrates the suite | `services/api` (C-API + C-WRK) |
| **Syntropy Edge** | Lightweight agent/scripts on MikroTik (e.g. L009); WireGuard/Tailscale tunnels; telemetry to Core | `services/hub-agent`, router bootstrap (C-HUB / NAS side) |
| **Syntropy Gate** | Mobile-first captive portal (Next.js); packages + payments | Portal surface of `apps/web` → `gate.syntropy.io` |
| **Syntropy Radius** | Managed FreeRADIUS cluster; AAA + speed/data limits | `deploy/radius` + C-FR |
| **Syntropy Ledger** | Billing engine; Stripe/Paystack webhooks; reconcile with RADIUS accounting; financial truth | Billing/payments domain inside Core (IF-PAYSTACK-*, money outbox) |
| **Syntropy Pulse** | Real-time telemetry dashboard; router CPU, sessions, bandwidth, health | Admin telemetry UI in `apps/web` → `app.syntropy.io` (Pulse views); may later split host `pulse.syntropy.io` |

**Architecture mandate unchanged:** Go API remains system of record; Next.js is the only product UI and never talks to PostgreSQL, FreeRADIUS, payment secrets, or routers directly.

### 3. Hostnames (SaaS reference)

| Host | Suite / role |
| :--- | :--- |
| `api.syntropy.io` | **Core** — Go API + webhooks |
| `gate.syntropy.io` | **Gate** — captive portal |
| `app.syntropy.io` | Admin + agent + **Pulse** UI |
| `radius.syntropy.io` | **Radius** — Auth/Acct (UDP) |
| `hub.syntropy.io` | WireGuard hub endpoint (ops) |

Staging: `*.staging.syntropy.io`. Domain purchase/clearance is a legal follow-up; hostnames are the engineering reference until purchase.

### 4. Visual identity (design direction)

High-end infrastructure aesthetic (Vercel / Stripe / Datadog class):

| Token | Direction |
| :--- | :--- |
| **Void Black / Deep Space Blue** | Foundation, blank canvas |
| **Electric Cyan or Neon Mint** | Data flow, speed, active connections |
| **Stark Silver / White** | Precision, order, engineering exactness |
| **Logo concepts** | Converging Node (fragmented lines → one glowing point); Lattice (grid + central Core node) |
| **Type** | Monospace for code/data (JetBrains Mono / Fira Code); sharp sans for UI (Inter / Geist) |

Canonical tokens and usage: [`docs/brand/syntropy-brand-identity.md`](../brand/syntropy-brand-identity.md).

### 5. Rename stability (KD-HLD-13)

Interface IDs (`IF-*`), REST path shapes, and component IDs (`C-*`) are **stable** under this brand. A future marketing rename does not require path changes unless product explicitly versions them.

---

## Consequences

**Positive**

- Clear parent company vs product split (Salanium Technologies vs Syntropy).
- Suite names map cleanly to enterprise infrastructure surfaces and monorepo ownership.
- Hostnames and package IDs align (`syntropy`, `*.syntropy.io`).
- Visual direction is explicit before Phase 0 UI work.

**Negative / tradeoffs**

- “Syntropy” is abstract; requires consistent one-liner and suite education in sales/onboarding.
- Trademark / domain clearance remains separate legal work.
- Prior **JostiFi** / **NairaFi** strings in external notes should be cleaned as touched.
- Logical suite ≠ forced microservices in Phase 0; avoid premature service split.

**Follow-ups**

- Prefer `syntropy.io` (+ regional TLDs if needed) at purchase time.
- Apply design tokens when scaffolding `apps/web`.
- Keep Paystack BYOK as primary Nigerian PSP; Ledger language may say “payment gateways (e.g. Paystack, Stripe)” without changing ADR-0003.

---

## History

| Date | Change |
| :--- | :--- |
| 2026-08-03 | Originally locked product as **JostiFi** (Jos + Fi). |
| 2026-08-04 | Rebrand to **Syntropy** under **Salanium Technologies**; suite + visual identity. |
