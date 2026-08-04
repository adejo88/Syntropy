# Syntropy

**Order in the network.**  
*The unified engine for network commerce.*

A product of **[Salanium Technologies](./docs/brand/syntropy-brand-identity.md)**.

| | |
| :--- | :--- |
| **Product** | Syntropy |
| **Company** | Salanium Technologies |
| **One-liner** | Syntropy brings syntropy to fragmented networks—unifying edge hardware, RADIUS authentication, and payment gateways into a single, high-performance control plane. |
| **Stack** | Go (Chi) API · Next.js · PostgreSQL · FreeRADIUS · MikroTik · WireGuard · Paystack BYOK |
| **Docs** | [`docs/README.md`](./docs/README.md) — full SDLC documentation index |
| **Brand** | [`docs/brand/syntropy-brand-identity.md`](./docs/brand/syntropy-brand-identity.md) · [ADR-0001](./docs/adr/0001-brand-syntropy.md) |
| **Status** | **Phase 0 + 0.5/1 implemented** (PR-01…14) — fleet, portal pay, RADIUS provision |

## What it does

Syntropy lets WISP and WiFi operators:

- Sell **Hotspot** and **PPPoE** packages through **Syntropy Gate**
- Collect payments via tenant-owned **Paystack** keys (BYOK) through **Syntropy Ledger** — Syntropy never holds customer funds
- Enforce access on **MikroTik** via **Syntropy Radius** (RADIUS-first AAA; socket mode for micro sites)
- Manage multi-site fleets behind **CGNAT** with **Syntropy Edge** (WireGuard reverse tunnels)
- Operate the fleet from **Syntropy Core** and watch health in **Syntropy Pulse**
- Run **agent wallets**, vouchers, and basic **P&L** reporting

## The Syntropy Suite

| Product | Role |
| :--- | :--- |
| **Core** | Go API, PostgreSQL, KMS control plane — the brain |
| **Edge** | Router agents/scripts, tunnels, telemetry uplink |
| **Gate** | Mobile-first captive portal (packages + pay) |
| **Radius** | Managed FreeRADIUS AAA and limits |
| **Ledger** | Billing truth: webhooks ↔ RADIUS accounting |
| **Pulse** | Real-time sessions, bandwidth, and network health |

## Architecture (one sentence)

**Next.js** is the only UI (**Gate** / admin / **Pulse**); **Syntropy Core** (Go API) owns all business rules, money, RADIUS writes, and secrets.

## Documentation (start here)

1. [Documentation index (SDLC map)](./docs/README.md)  
2. [Brand identity](./docs/brand/syntropy-brand-identity.md)  
3. [PRD](./docs/prd/2026-08-03-syntropy-prd.md)  
4. [HLD / Interface Specification](./docs/design/2026-08-03-syntropy-hld-interface-spec.md)  
5. [Implementation plan (PR-01…30)](./docs/implementation/2026-08-03-syntropy-implementation-plan.md)  
6. [Readiness checklist](./docs/implementation/2026-08-03-readiness-checklist.md)  

## Monorepo layout

```
/
  apps/web/              # Next.js — Gate + admin/agent + Pulse (create-next-app)
  services/api/          # Syntropy Core (Go/Chi API + worker stub + Ledger domain)
  deploy/compose/        # local Postgres (port 5433)
  deploy/radius/         # Syntropy Radius templates (Phase 0.5+)
  deploy/wireguard/
  docs/                  # SDLC + brand
  Makefile               # bootstrap, test, demo
  scripts/phase0-demo.sh # org + encrypted credentials exit criteria
```

## Quick start (Phase 0)

```bash
# 1) Copy env and start Postgres
cp .env.example .env
make up

# 2) Install / build / unit tests
make bootstrap

# 3) Run Core API (migrations apply on boot)
make api
# optional second terminal:
make web

# 4) Run processes (separate terminals)
make hub      # Edge hub-agent :8090
make api      # Core :8080 (or set SYNTROPY_HTTP_ADDR)
make worker   # outbox provision + radacct sync
make web      # Gate portal :3000

# 5) Demos
make demo     # Phase 0
make demo1    # Phase 0.5/1 CJ-1 backend path
```

| Make target | What it does |
| :--- | :--- |
| `make up` | Docker Compose Postgres on **localhost:5433** |
| `make hub` | Syntropy Edge hub-agent (peers + CoA stub) |
| `make api` | Syntropy Core |
| `make worker` | Provision + accounting sync worker |
| `make web` | Next.js Gate / Pulse shell |
| `make demo` | Phase 0: org + encrypted Paystack |
| `make demo1` | Phase 1: bootstrap → intent → webhook → `e_*` login |
| `make ci` | Local CI subset |

**Portal URL (lab):** `http://localhost:3000/p/{portal_slug}`

**Scaffolding note:** `apps/web` was generated with `create-next-app` (not hand-written). Do the same for future apps.

## Hostnames (SaaS reference)

| Host | Role |
| :--- | :--- |
| `api.syntropy.io` | Core — Go API + webhooks |
| `gate.syntropy.io` | Gate — captive portal |
| `app.syntropy.io` | Admin + agent + Pulse |
| `radius.syntropy.io` | Radius — Auth/Acct |
| `hub.syntropy.io` | WireGuard hub |

## Visual direction

Void black / deep space blue · electric cyan or neon mint · stark silver/white.  
Typography: Inter/Geist + JetBrains Mono / Fira Code.  
See [brand identity](./docs/brand/syntropy-brand-identity.md).

## License / legal

TBD. Do not commit real Paystack, Termii, or router secrets.

---

*Syntropy by Salanium Technologies — Order in the network.*
