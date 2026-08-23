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

## SQL pool (high-volume)

`mods-available/sql` uses:

```
start = 10
min = 10
max = 32
spare = 5
retry_delay = 2
connect_timeout = 3.0
idle_timeout = 60
```

`max=32` keeps the FR pool inside the shared Postgres connection budget (pgbouncer 40 + api/worker + superuser reserve under `max_connections=100`).

`simul_count_query` is enabled at container start so `Simultaneous-Use` in `radcheck` is enforced against open `radacct` rows (`acctstoptime IS NULL`). Accounting queries must fold `Acct-Input-Gigawords` / `Acct-Output-Gigawords` into 64-bit `acctinputoctets` / `acctoutputoctets` (stock FreeRADIUS 3.2 PostgreSQL queries do this; entrypoint warns if a future image drops them).

## Schema

Application migrations create FreeRADIUS tables in the same DB:

- `nas`, `radcheck`, `radreply`, `radusergroup`, `radacct`, …

Core workers write `e_<uuid>` rows into `radcheck` (Cleartext-Password).

## Clients / shared secret (critical)

| Source | Role |
| :--- | :--- |
| SQL `nas` table (`read_clients = yes`) | **Production** MikroTik clients |
| `clients.conf` localhost (platform secret) | Optional `radtest` from the container |

On router bootstrap, Core writes **one** catch-all client:

| Column | Value |
| :--- | :--- |
| `nasname` | **`0.0.0.0/0`** (match any source IP — required for CGNAT) |
| `shortname` | `syntropy-cgnat` |
| `secret` | `SYNTROPY_RADIUS_SECRET` (same string as MikroTik `/radius secret=`) |

Tenant isolation is **not** a second catch-all secret (RFC 2865 selects the secret by source IP; only one `0.0.0.0/0` can win). Isolation is `NAS-Identifier` as a radcheck item (`==` the router’s `syn-…` id).

**Never** put NAS-Identifier in `nasname` — FreeRADIUS matches **source IP**, not NAS-ID.  
**Never** ship a world-open `clients.conf` client with secret `testing123` — it steals all packets and drops MikroTik AAA with “Shared secret is incorrect”.

After changing `nas` rows, **restart FreeRADIUS** so SQL clients reload:

```bash
docker restart syntropy-radius
```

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
| `SYNTROPY_RADIUS_DB_PASSWORD` | (required; compose has no default) |

Do not commit live secrets.
