# Syntropy Coding Standards

| Field | Value |
| :--- | :--- |
| **Document** | Coding Standards |
| **Product** | Syntropy |
| **Version** | `1.0.0` |
| **Date** | 2026-08-03 |
| **Status** | Normative for Phase 0+ |
| **Authority** | PRD v1.0 · HLD v1.2 (KD-HLD-*) |

---

## 1. Principles

1. **Syntropy Core (Go API) is the only service façade** (KD-HLD-1). Next.js (**Gate** / admin / **Pulse**) never touches PostgreSQL, FreeRADIUS, payment secrets, or routers.
2. **Money is never float** — NGN amounts are `int64` kobo in **Ledger** paths (KD-HLD-10).
3. **Side effects after money use transactional outbox** (KD-HLD-5).
4. **Fail closed** on auth, webhooks, wallet debit, and entitlement revoke.
5. **No secrets in git** — env, KMS, or secret managers only.
6. **Brand:** user-facing copy says **Syntropy** (Salanium Technologies). Identifiers use `syntropy` / `SYNTROPY_*`. See [brand identity](../brand/syntropy-brand-identity.md).

---

## 2. Go API — Syntropy Core (`services/api`)

### 2.1 Stack

| Concern | Choice |
| :--- | :--- |
| Language | Go 1.22+ |
| HTTP router | [Chi](https://github.com/go-chi/chi) |
| DB driver | [pgx](https://github.com/jackc/pgx) / `pgxpool` (no ORM required for money paths) |
| Migrations | SQL files (e.g. `golang-migrate` or equivalent); numbered, forward-only preferred |
| Config | Env vars; 12-factor; never hardcode host secrets |
| Workers | Same module tree; separate process entry (`cmd/api`, `cmd/worker`) |

### 2.2 Package layout (idiomatic)

```
services/api/
  cmd/
    api/
    worker/
  internal/
    auth/
    orgs/
    credentials/
    fleet/
    packages/
    portal/
    payments/
    webhooks/
    entitlements/
    agents/
    reports/
    audit/
    outbox/
    radiuswriter/   # worker-owned writes to FR SQL
    coa/            # worker → hub-agent only
    comms/
    acctsync/
    health/
    platform/       # middleware, errors, logging, config, db
  migrations/
  go.mod
```

- Packages under `internal/` are not importable outside the module.
- Prefer **domain packages** over a single “handlers” bag; handlers stay thin.
- Cross-package rules live in `platform` (errors, middleware, logging).

### 2.3 HTTP conventions

- Base path: `/v1/...`
- JSON request/response; UTF-8.
- Admin auth Phase 1: **Bearer JWT** (KD-HLD-17). Portal: opaque session/body token as per HLD.
- Org context from JWT claim `org_id` + ownership checks — **never trust client-only org id**.
- Money-mutating POSTs require `Idempotency-Key` header.
- Health: `GET /healthz`, `GET /readyz`.

### 2.4 Error envelope

```json
{
  "error": {
    "code": "PAYMENT_INTENT_NOT_FOUND",
    "message": "Payment intent not found",
    "details": {}
  }
}
```

| Rule | Detail |
| :--- | :--- |
| `code` | Stable `SCREAMING_SNAKE` machine code; do not change casually |
| `message` | Safe for UI; no stack traces or secret material |
| HTTP status | Matches semantics (400 validation, 401/403 authz, 404, 409 conflict, 422 business rule, 429 rate limit, 500) |
| Logging | Full error + stack/cause in logs; client gets envelope only |

**Reserved code prefixes (examples):** `AUTH_`, `ORG_`, `PAY_`, `ENT_`, `WALLET_`, `RADIUS_`, `FLEET_`, `WEBHOOK_`, `RATE_`, `INTERNAL_`.

### 2.5 Money (mandatory)

- Type: `int64` (or named type `type Kobo int64` if preferred).
- JSON field names: `*_kobo` (e.g. `price_kobo`, `amount_kobo`, `balance_kobo`).
- Currency: NGN only for Phase 1–4.
- Package min price: **5000 kobo** (₦50) unless product changes.
- PaymentIntent stores **immutable package snapshot** at create time.
- Wallet: append-only ledger + atomic balance update (KD-HLD-18); balance ≥ 0 enforced in SQL + app.
- Never use `float64`/`decimal` for ledger paths without an explicit ADR.

### 2.6 Database & migrations

- PostgreSQL 16; app domain + FreeRADIUS SQL tables coexist (roles separate where possible).
- Migrations: sequential `NNNN_description.up.sql` (+ `.down.sql` only if team requires).
- All money and entitlement transitions that enqueue work: **same DB transaction as outbox insert**.
- FreeRADIUS `radcheck`/`radreply`/`nas`: written by **workers/fleet only** (KD-HLD-12), not request-path UI logic.
- Prefer explicit column lists; avoid `SELECT *` in production paths.

### 2.7 Logging (structured)

Use structured JSON logs. **Required fields** when in context:

| Field | When |
| :--- | :--- |
| `request_id` | Every HTTP request (generate or accept inbound) |
| `org_id` | After org resolved |
| `intent_id` | Payment intent flows |
| `entitlement_id` | Access/fulfillment flows |
| `router_id` / `site_id` | Fleet paths |
| `component` | `api` \| `worker` \| `hub-agent` |

- Levels: debug / info / warn / error.
- Never log Paystack secrets, RADIUS secrets, JWT raw tokens, voucher full codes, or KMS plaintext.
- Prefer `slog` (stdlib) or equivalent; one logger style across `cmd/api` and `cmd/worker`.

### 2.8 Testing (Go)

| Layer | Expectation |
| :--- | :--- |
| Unit | Ledger debit, state machines, HMAC verify helpers, kobo math, RBAC |
| Integration | pgx against test Postgres; migrations applied; Paystack webhook fixtures |
| Contract | Error codes + idempotency keys for money endpoints |
| Race | Concurrent wallet debit must not go negative |

- Table-driven tests preferred.
- External APIs: interfaces + fakes; real Paystack **test mode** in CI or nightly where secrets available.
- File naming: `*_test.go` next to code.

### 2.9 Concurrency & workers

- Outbox claim: `FOR UPDATE SKIP LOCKED` (or equivalent) with retry/backoff.
- CoA is **worker → hub-agent**, never on public API request path (KD-HLD-6, KD-HLD-8).
- Grace/expiry sweepers are idempotent and clock-aware.

---

## 3. Next.js (`apps/web`)

### 3.1 Stack

| Concern | Choice |
| :--- | :--- |
| Framework | Next.js **App Router** |
| Language | **TypeScript strict** (`strict: true`) |
| Styling | Team choice (Tailwind recommended); mobile-first portal |
| Data | Fetch Go API only; no direct DB |

### 3.2 Structure

- Single app, route groups (PRD OQ-2 default): e.g. `app/(portal)/`, `app/(admin)/`, `app/(agent)/`.
- Shared UI in `components/`; API client in `lib/api/`.
- Server Components for static/safe UI; client components for Paystack checkout UX, BLE print, polling.

### 3.3 Rules

- **Must not** store or call with Paystack **secret** key (public key + checkout UX only).
- **Must not** connect to PostgreSQL or FreeRADIUS.
- Type all API responses; prefer generated types from OpenAPI when available.
- No `any` without lint exception + comment.
- Captive portal: walled-garden friendly assets; works on low-end Android / slow 3G.

### 3.4 Testing (web)

- Unit: pure helpers, formatters (kobo → display ₦).
- Component: critical forms (package select, redeem).
- E2E (later phases): portal checkout happy path against staging API.

---

## 4. SQL style

- Keywords uppercase optional; **consistent** within files.
- Explicit `NOT NULL`, FKs, check constraints for money (`amount_kobo >= 0`, wallet balance).
- Unique constraints for: Paystack transaction id, payment reference, voucher code hash, `nas_identifier`.
- Index for tenant-scoped lists: `(org_id, created_at DESC)` patterns.
- Comments on non-obvious money/RADIUS invariants.

---

## 5. Secrets & security

| Rule | Detail |
| :--- | :--- |
| Repo | No `.env` with real secrets; **`.env.example` only** (placeholders) |
| At rest | Paystack secret, comms tokens, router API pass: KMS envelope (ciphertext + wrapped DEK) |
| Exception | FreeRADIUS `nas.secret` operational plaintext for FR — written only by fleet/radiuswriter |
| Webhooks | HMAC-SHA512 with **tenant** secret; path token; ACK fast |
| Vouchers | Codes hashed at rest; print hint only |
| Commits | Pre-commit / CI secret scan recommended |

---

## 6. Git hygiene (code-facing)

- Do not commit `node_modules/`, `bin/`, coverage, IDE private files, local compose overrides with secrets.
- Generated OpenAPI clients: either committed with generation script or CI-generated — document which.

---

## 7. Review checklist (money / AAA PRs)

- [ ] Amounts are `int64` kobo with snapshot on intent
- [ ] Idempotency on webhook + wallet + provision
- [ ] Outbox enqueued in same TX as state change
- [ ] No secret in logs or responses
- [ ] RBAC enforced in Go middleware (not UI-only)
- [ ] Tests cover double-delivery and concurrent debit where applicable

---

*Syntropy Engineering — Coding Standards v1.0.0*
