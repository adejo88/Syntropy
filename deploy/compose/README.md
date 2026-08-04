# Syntropy Docker Compose

Runs the full lab stack:

| Service | Container | Image | Host ports |
| :--- | :--- | :--- | :--- |
| **postgres** | `syntropy-postgres` | postgres:16-alpine | 5433→5432 |
| **api** | `syntropy-core` | syntropy-core | 8080 |
| **worker** | `syntropy-worker` | syntropy-core (same image) | — |
| **hub-agent** | `syntropy-edge` | syntropy-edge | 8090 |
| **web** | `syntropy-web` | syntropy-web | 3000 |
| **radius** | `syntropy-radius` | syntropy-radius | 1812/1813 UDP |

Network: `syntropy-net` · Volume: `syntropy-pg`

## Quick start

```bash
# from repo root
cp deploy/compose/.env.example deploy/compose/.env

docker compose -f deploy/compose/docker-compose.yml --env-file deploy/compose/.env up -d --build

# health
curl -s http://localhost:8080/healthz
curl -s http://localhost:8090/healthz
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:3000

# logs
docker compose -f deploy/compose/docker-compose.yml logs -f api worker web radius

# tear down (keep volume)
docker compose -f deploy/compose/docker-compose.yml down

# tear down + wipe DB
docker compose -f deploy/compose/docker-compose.yml down -v
```

## Lab admin login

On first API start (when `SYNTROPY_SEED_ADMIN_EMAIL` + `SYNTROPY_SEED_ADMIN_PASSWORD` are set), Core seeds an org owner with a **bcrypt** password hash. Defaults:

| Field | Default |
| :--- | :--- |
| Email | `admin@lab.syntropy.io` |
| Password | `ChangeMe-Lab-Admin-1!` |
| Org | `Lab WISP` |

Open **http://localhost:3000/admin** and sign in. Seed is **idempotent** (skips if the email already exists). Leave seed env vars empty to disable.

## FreeRADIUS (Syntropy Radius)

Always started with the stack (hostname `radius`). Config lives under `deploy/radius/`. SQL dialect points at the same Postgres as Core. See `deploy/radius/README.md`.

## Best practices used

- Multi-stage Go/Node builds, non-root users
- Shared `syntropy-core` image for api + worker (`command` override)
- Named containers (`syntropy-*`) + stable hostnames
- `depends_on` + healthchecks (Postgres healthy before migrate/API; API healthy before radius)
- Secrets via env file (never commit real `.env`)
- Named network + volume
- Seed admin only when env set; bcrypt; not in SQL migrations

## Makefile

```bash
make compose-up
make compose-down
make compose-logs
```
