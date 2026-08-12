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
| **Status** | **Phase 0–4 + hardening** (PR-01…30) · Docker Compose GA path |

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
  apps/web/              # Next.js — Gate + admin/agent + Pulse
  services/api/          # Syntropy Core (Go/Chi API + worker)
  services/hub-agent/    # Edge peers + CoA + host WG apply
  deploy/compose/        # Full stack: Caddy + web + api + radius + postgres
  deploy/vps/            # One-command Contabo/VPS deploy
  deploy/radius/         # FreeRADIUS image
  deploy/wireguard/      # Host-native WireGuard init
  docs/                  # SDLC + brand
  Makefile
```

## Quick start (recommended: Docker Compose)

```bash
cp deploy/compose/.env.example deploy/compose/.env
make compose-up    # Caddy + web + api + worker + postgres + radius + hub-agent

# http://localhost/           — app (Caddy → web)
# http://localhost/healthz    — API health (Caddy → api)
# http://127.0.0.1:8090       — hub-agent (loopback)
# UDP 1812/1813               — FreeRADIUS

make compose-smoke
make compose-logs
make compose-down
```

### Production VPS (domain + Let's Encrypt)

```bash
cp deploy/vps/env.example deploy/compose/.env
# set CADDY_SITE=syntropy.com.ng, CADDY_GLOBAL_OPTIONS=email …, secrets, WG public key
./deploy/vps/deploy.sh root@YOUR_VPS_IP
# App: https://syntropy.com.ng/
```

See [`deploy/vps/README.md`](./deploy/vps/README.md) and [`docs/ops/2026-08-07-contabo-vps-install.md`](./docs/ops/2026-08-07-contabo-vps-install.md).

### Local processes (API/web without full compose)

```bash
cp .env.example .env
make up          # Postgres only
make bootstrap
make hub && make api && make worker && make web
make demo && make demo1
```

| Make target | What it does |
| :--- | :--- |
| `make compose-up` | Full stack behind **Caddy** on **:80** (TLS when domain set) |
| `make compose-smoke` | Health checks via Caddy + hub-agent |
| `make up` | Postgres only on **localhost:5433** |
| `make hub` / `api` / `worker` / `web` | Local process dev loop |
| `make demo` / `demo1` | Phase demos against local API |
| `make ci` | Local CI subset |

**Portal URL (compose):** `http://localhost/p/{portal_slug}`  
**Get started:** `http://localhost/get-started`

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
