# Syntropy Core (`services/api`)

Go control plane: HTTP API, migrations, KMS envelope encryption, and workers.

## Stack

- Go 1.27.4 · Chi · pgx · golang-migrate · Authula (Ed25519/JWKS) · local AES-GCM KMS
- Authula is the only staff identity provider by default. The local provider is
  retained for explicit migration/rollback and isolated agent/support credentials.
- Before local Go commands on a fresh checkout, materialize the pinned Authula
  source with `sh scripts/prepare-authula.sh internal/identity/authula/v1.51.0-session-and-outage.patch`.

## Commands

```bash
# from repo root (env from Makefile defaults or .env)
make api
make test-api
make build-api
```

## Phase 0 routes

| Method | Path | Auth |
| :--- | :--- | :--- |
| GET | `/healthz` | public |
| GET | `/readyz` | public |
| POST | `/v1/onboarding/organizations` | public **only when `SYNTROPY_ALLOW_SIGNUP=1`** — otherwise unmounted, 404 (ADR 0013) |
| GET | `/v1/onboarding/signup-state` | public (single boolean) |
| POST | `/v1/auth/login` | public |
| POST | `/v1/auth/refresh` | public |
| POST | `/v1/auth/logout` | Bearer |
| GET/PATCH | `/v1/orgs/me` | Bearer |
| GET/POST | `/v1/orgs/me/members` | Bearer |
| GET/PUT | `/v1/orgs/me/paystack` | Bearer (owner/admin) |
| GET/PUT | `/v1/orgs/me/comms` | Bearer (owner/admin) |

Migrations run automatically on API start (`SYNTROPY_DATABASE_MIGRATE_URL`).
