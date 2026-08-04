# Local compose stack

## Services

| Service | Host port | Notes |
| :--- | :--- | :--- |
| Postgres 16 | **5433** → 5432 | Avoids conflict with a host Postgres on 5432 |

## Roles (initdb)

| Role | Password (dev only) | Purpose |
| :--- | :--- | :--- |
| `syntropy_migrate` | `syntropy_migrate_dev` | DDL / migrations |
| `syntropy_app` | `syntropy_app_dev` | Runtime DML |

## Commands

```bash
# from repo root
docker compose -f deploy/compose/docker-compose.yml up -d
docker compose -f deploy/compose/docker-compose.yml down
docker compose -f deploy/compose/docker-compose.yml down -v   # wipe data
```

Never use these passwords outside local lab.
