# Syntropy Docker Compose (single VPS)

## Services

| Service | Role | Public |
| :--- | :--- | :--- |
| **caddy** | TLS reverse proxy → web + api | **80 / 443** |
| **web** | Next.js | internal |
| **api** / **worker** | Go core | internal |
| **postgres** | DB | `127.0.0.1:5433` optional |
| **pgbouncer** | API/worker pool (`--profile ha`) | internal |
| **radius** | FreeRADIUS UDP | **1812 / 1813** |
| **hub-agent** | WG peers / CoA (host network) | `127.0.0.1:8090` |

WireGuard is **host-native** (not a container). hub-agent uses `network_mode: host` so `wg set` applies peers on the host interface.

## Quick start (local)

```bash
cp deploy/compose/.env.example deploy/compose/.env
# defaults: CADDY_SITE=:80 + auto_https off (plain HTTP)
docker compose -f deploy/compose/docker-compose.yml --env-file deploy/compose/.env up -d --build
# or: make compose-up
# App: http://localhost/
make compose-smoke
```

## Production (domain + Let's Encrypt)

Caddy Automatic HTTPS issues a public certificate when `CADDY_SITE` is a hostname
and DNS A records already point at the VPS. Do not use self-signed IP certs in production.

In `.env` (see `deploy/vps/env.example`):

```bash
CADDY_SITE=syntropy.com.ng
CADDY_WWW_SITE=www.syntropy.com.ng
CADDY_CANONICAL_HOST=syntropy.com.ng
CADDY_IP_FALLBACK=169.58.144.247
CADDY_GLOBAL_OPTIONS=email ops@syntropy.com.ng
SYNTROPY_PUBLIC_HOST=syntropy.com.ng
SYNTROPY_PUBLIC_API_BASE=https://syntropy.com.ng
SYNTROPY_PUBLIC_PORTAL_BASE=https://syntropy.com.ng
SYNTROPY_PUBLIC_APP_BASE=https://syntropy.com.ng
SYNTROPY_CORS_ORIGINS=https://syntropy.com.ng,https://www.syntropy.com.ng
```

Point `syntropy.com.ng` and `www.syntropy.com.ng` A records at the VPS. Open **80/443 TCP**, **443/1812/1813/51820 UDP**. HTTP on the raw IP stays up as a captive-portal fallback. Then:

```bash
./deploy/vps/deploy.sh root@VPS_IP
```

## Env templates

| File | Use |
| :--- | :--- |
| [`.env.example`](./.env.example) | Canonical (local defaults + comments) |
| [`../vps/env.example`](../vps/env.example) | Production domain sketch |

## Postgres HA

Default compose is **one primary**. Do not run multi-master. See [ADR 0009](../../docs/adr/0009-postgres-ha-not-multimaster.md).

```bash
# optional PgBouncer for API/worker (FreeRADIUS still talks to postgres:5432)
docker compose -f deploy/compose/docker-compose.yml --profile ha up -d
```

Point `SYNTROPY_DATABASE_URL` at `pgbouncer:6432` when that profile is on. Overlay `docker-compose.ha.yml` is a replica sketch only — production failover is managed Postgres or Patroni.

During a primary outage, MikroTik runs a **10-minute constrained trial** (ADR 0010), not unrestricted bypass.

## Org signup

Creates DB inventory only — **does not** start Docker. Platform must already be up.


## Isolated two-host local stack (`syntropy-local2`)

Use this when you want a fresh local stack that matches the SaaS console
layout: the tenant site on `http://app.localhost` and the platform console on
`http://admin.localhost`, both served by the same Next.js app behind Caddy.
Ports bind to `127.0.0.1` only. Secrets go in `~/.syntropy-audit/local2/.env`
(mode 600), not in the repo.

```bash
# after the env file and WireGuard keys have been generated
make compose-saas-local-up
# Tenant  http://app.localhost
# Admin   http://admin.localhost
# stop (keeps volumes): make compose-saas-local-down
```

`docker-compose.local.yml` remains the LAN bench (hot-reload, `192.168.88.2`).
Do not point this stack at production, and do not use `-v` on down if you
want to keep the database.
