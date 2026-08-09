# Syntropy Docker Compose (single VPS)

## Services

| Service | Role | Public |
| :--- | :--- | :--- |
| **caddy** | TLS reverse proxy → web + api | **80 / 443** |
| **web** | Next.js | internal |
| **api** / **worker** | Go core | internal |
| **postgres** | DB | `127.0.0.1:5433` optional |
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

In `.env`:

```bash
CADDY_SITE=app.example.com
CADDY_GLOBAL_OPTIONS="email ops@example.com"
SYNTROPY_PUBLIC_HOST=app.example.com
SYNTROPY_PUBLIC_API_BASE=https://app.example.com
SYNTROPY_PUBLIC_PORTAL_BASE=https://app.example.com
SYNTROPY_PUBLIC_APP_BASE=https://app.example.com
SYNTROPY_CORS_ORIGINS=https://app.example.com
```

Point DNS A record at the VPS, open **80/443 TCP**, **1812/1813 UDP**, **51820 UDP**, then:

```bash
./deploy/vps/deploy.sh root@VPS_IP
```

## Env templates

| File | Use |
| :--- | :--- |
| [`.env.example`](./.env.example) | Canonical (local defaults + comments) |
| [`../vps/env.example`](../vps/env.example) | Production domain sketch |

## Org signup

Creates DB inventory only — **does not** start Docker. Platform must already be up.
