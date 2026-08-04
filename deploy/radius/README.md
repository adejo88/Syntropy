# Syntropy Radius (FreeRADIUS)

Lab FreeRADIUS with SQL against the shared Syntropy Postgres database.

## Service names

| Compose service | Container name | Image |
| :--- | :--- | :--- |
| `radius` | `syntropy-radius` | `syntropy-radius:local` |

Hostname on the compose network: **`radius`** (matches `SYNTROPY_RADIUS_HOST=radius`).

## Ports

| Port | Protocol | Role |
| :--- | :--- | :--- |
| 1812 | UDP | Authentication |
| 1813 | UDP | Accounting |

## Schema

Application migrations create FreeRADIUS tables in the same DB:

- `nas`, `radcheck`, `radreply`, `radusergroup`, `radacct`, …

Core workers write `e_<uuid>` rows into `radcheck` (Cleartext-Password).

## Lab secret

`clients.conf` uses **`testing123`** for the compose catch-all client. Production must use dual-store org secrets + SQL `nas` only — never a world-open client.

## Run

```bash
# full stack (radius is always-on in compose)
docker compose -f deploy/compose/docker-compose.yml --env-file deploy/compose/.env up -d --build

# radius logs
docker logs -f syntropy-radius
```

## Env (radius container)

| Variable | Default |
| :--- | :--- |
| `SYNTROPY_RADIUS_DB_HOST` | `postgres` |
| `SYNTROPY_RADIUS_DB_PORT` | `5432` |
| `SYNTROPY_RADIUS_DB_NAME` | `syntropy` |
| `SYNTROPY_RADIUS_DB_USER` | `syntropy_app` |
| `SYNTROPY_RADIUS_DB_PASSWORD` | `syntropy_app_dev` |

Do not commit live secrets.
