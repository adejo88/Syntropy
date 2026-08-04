# Syntropy API Contract

| Field | Value |
| :--- | :--- |
| **Product** | Syntropy (Salanium Technologies) |
| **Suite surface** | **Core** API (Ledger domain inside Core) |
| **OpenAPI** | [`openapi-v1.yaml`](./openapi-v1.yaml) |
| **Version** | `1.0.0` |
| **Base URL (prod)** | `https://api.syntropy.io` |
| **Related hosts** | Gate `https://gate.syntropy.io` · Admin/Pulse `https://app.syntropy.io` · Radius `radius.syntropy.io` |
| **Brand** | [`../brand/syntropy-brand-identity.md`](../brand/syntropy-brand-identity.md) |

---

## Interactive docs (Scalar)

Syntropy Core serves **Scalar** API Reference at runtime:

| URL | Content |
| :--- | :--- |
| `http://localhost:8080/docs` | Scalar UI (dark theme) |
| `http://localhost:8080/openapi.yaml` | OpenAPI 3.1 YAML (embedded) |

The YAML embedded in the API binary is `services/api/openapi/openapi-v1.yaml` (copy of this folder’s source). Keep them in sync when the contract changes.

---

## What this is

The OpenAPI 3.1 document is the **HTTP contract** between:

- **Next.js** (**Gate** `gate.*` / **Pulse**+admin `app.*`) → **Core** Go API (`api.*`)
- **Paystack / Telegram** webhooks → **Go API**

It implements HLD §9.1.5 resource groups, domain enums (PaymentIntent, Entitlement, etc.), and money-as-kobo rules. Schema authority for persistence is [`docs/design/2026-08-03-syntropy-data-model.md`](../design/2026-08-03-syntropy-data-model.md); product language is [`docs/domain/2026-08-03-syntropy-domain-model.md`](../domain/2026-08-03-syntropy-domain-model.md).

**Do not invent alternate paths or error shapes in clients.** Extend OpenAPI first, then implement.

---

## Phase coverage

| Phase | Coverage in YAML |
| :--- | :--- |
| **0–2 (MVP)** | Full paths + request/response schemas + examples: auth, orgs, members, audit, credentials, sites, routers, bootstrap, packages, portal, webhooks, payments verify, entitlements, health |
| **3** | Agents, wallets, vouchers, expenses, reports — marked `x-syntropy-phase: 3` |
| **4** | PPPoE credential reveal (and related) — marked `x-syntropy-phase: 4` |

Scaffold Phase 3–4 handlers against stubs; do not treat stub completeness as production-ready without domain tests.

---

## Auth

| Surface | Mechanism |
| :--- | :--- |
| Admin / agent | `Authorization: Bearer <jwt>` |
| Portal | Public + rate limits; org from `router_slug` |
| Paystack webhook | Path token + `x-paystack-signature` (HMAC-SHA512) |
| Telegram webhook | Path token + bound `chat_id` (Phase 2) |

Member JWT claims: `sub`, `org_id`, `role`, `typ=member`, `exp`.  
Agent JWT claims: `sub` (agent id), `org_id`, `typ=agent`, `exp`.

---

## Headers

| Header | When |
| :--- | :--- |
| `Authorization: Bearer …` | Member/agent routes |
| `Idempotency-Key` | **Required** on money mutations: wallet top-up, voucher batch; recommended on portal intent create |
| `Content-Type: application/json` | Bodies |
| `X-Request-Id` | Optional client correlation; always echo on response when present |

---

## Money

- All amounts are **int64 kobo** (`*_kobo` fields).
- Currency Phase 1: **NGN** only.
- Paystack Popup: map API `paystack.amount_kobo` → Paystack client field **`amount`** (kobo). Never send `amount_kobo` to the Paystack JS SDK.

---

## Error envelope

```json
{
  "error": {
    "code": "INSUFFICIENT_WALLET_BALANCE",
    "message": "Agent wallet balance is insufficient for this voucher batch",
    "details": { "required_kobo": 50000, "balance_kobo": 12000 }
  }
}
```

HTTP: 400 validation · 401 unauth · 403 forbidden · 404 not found · 409 conflict · 422 business rule · 429 rate limit · 500/503 server.

Notable portal codes: `PROVISION_PENDING` (409 on hotspot_login), `RATE_LIMITED`, `PAYSTACK_VA_UNAVAILABLE`.

---

## Hotspot login handoff (normative)

After provision (paid / grace / voucher / restore):

1. Prefer `GET /v1/portal/entitlements/{id}/hotspot_login`
2. Password returned **at most once** per generation
3. Next.js POSTs form to MikroTik `login_url` (`username`, `password`, `dst`)

Intent poll may embed `hotspot_login` when `grace_active` or `fulfilled` if not yet revealed.

---

## How to use the OpenAPI

### View / lint

```bash
# Swagger UI (any OpenAPI viewer)
npx @redocly/cli preview-docs docs/api/openapi-v1.yaml

# Lint
npx @redocly/cli lint docs/api/openapi-v1.yaml
```

### Code generation (optional)

Not required for Phase 0–1. If used:

| Target | Tool (example) | Output |
| :--- | :--- | :--- |
| Go server stubs | `oapi-codegen` | Chi handler interfaces under `services/api/internal/api` |
| TypeScript client | `openapi-typescript` + fetch wrapper | `apps/web/src/lib/api/generated` |

**Rules if codegen is adopted:**

1. Generate from this YAML only; no hand-edited generated files in PR without regen.
2. Server remains source of truth for business rules; generated types are DTOs.
3. Pin tool versions in CI.

Example (illustrative):

```bash
# Go types + chi server interface
oapi-codegen -generate types,chi-server,spec \
  -package api \
  -o services/api/internal/api/gen.go \
  docs/api/openapi-v1.yaml

# TS types for Next.js
npx openapi-typescript docs/api/openapi-v1.yaml -o apps/web/src/lib/api/schema.d.ts
```

### Contract tests (Phase PR-29)

Planned engineering gate (HLD PR plan alignment):

| Check | Intent |
| :--- | :--- |
| Schema validation | Request bodies fail closed against OpenAPI |
| Snapshot examples | Key examples (intent card, bank transfer, hotspot_login once) stay green |
| Error envelope | All 4xx/5xx use `ErrorEnvelope` |
| No secret leakage | Paystack secret never appears in any documented response schema |
| Idempotency | Replay tests for top-up / voucher batch |

Implement with Go `httptest` + `getkin/kin-openapi` (or equivalent) against running API or handler suite. Mark PR-29 as required before Phase 2 exit if portal + webhook paths change.

---

## CORS (Phase 1)

Allow origins: `https://gate.syntropy.io`, `https://app.syntropy.io` (+ staging).  
Headers: `Authorization`, `Content-Type`, `Idempotency-Key`, `X-Request-Id`.  
Credentials: false for Bearer-from-SPA.

---

## Change control

1. Edit `openapi-v1.yaml` in the same PR as Go handler changes.
2. Bump `info.version` on breaking changes (path removal, required field adds on existing ops).
3. Additive fields and new optional query params are non-breaking.
4. Domain/state machine changes require domain model + data model updates first when storage is affected.

---

## Related docs

| Doc | Role |
| :--- | :--- |
| [`openapi-v1.yaml`](./openapi-v1.yaml) | This contract |
| [`../prd/2026-08-03-syntropy-prd.md`](../prd/2026-08-03-syntropy-prd.md) | FR catalog |
| [`../design/2026-08-03-syntropy-hld-interface-spec.md`](../design/2026-08-03-syntropy-hld-interface-spec.md) | IF-WEB-API deep spec |
| [`../domain/2026-08-03-syntropy-domain-model.md`](../domain/2026-08-03-syntropy-domain-model.md) | Ubiquitous language |
| [`../design/2026-08-03-syntropy-data-model.md`](../design/2026-08-03-syntropy-data-model.md) | DDL |

---

*Syntropy API docs — keep the contract boring and exact.*
