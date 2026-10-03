# ADR 0002: Go API + Next.js split

| Field | Value |
| :--- | :--- |
| **Status** | Accepted |
| **Date** | 2026-08-03 |
| **Deciders** | Engineering / Architecture |
| **Related** | PRD §6; KD-HLD-1, KD-HLD-2; OQ-2, OQ-3 |

---

## Context

Syntropy requires multi-tenant isolation, Paystack secret handling, webhook verification, ledgers, RADIUS fulfillment, and fleet control. The UI needs a modern captive portal, admin dashboard, and agent console (including BLE print and PWA later).

A single full-stack framework owning both money rules and UI increases blast radius and blurs the system of record. Conversely, many microservices too early slow a small team.

---

## Decision

1. **Golang Web API (Chi, Go 1.22+)** is the **only service façade** and system of record for business mutations (KD-HLD-1).
2. **Next.js (App Router, TypeScript strict)** is the **only product UI surface** — captive portal, admin, agent (KD-HLD-2).
3. Next.js **must not** connect to PostgreSQL, FreeRADIUS, Paystack secret APIs, or routers.
4. One Next.js app with **route groups** (`/portal`, `/app`, …) rather than multiple deployables in Phase 1 (PRD OQ-2 default).
5. Auth Phase 1: **native Go JWT** Bearer for admin/members (PRD OQ-3; KD-HLD-17); portal uses opaque tokens as specified in HLD.
6. Workers share the Go module (`cmd/worker`); same domain packages, no second language for outbox consumers.

---

## Consequences

**Positive**

- Money, webhooks, and RBAC live in one reviewable backend.
- UI can iterate without risking double-entry or RADIUS writers.
- Clear PR ownership (`services/api` vs `apps/web`).
- Matches NFR security: no UI-only permission gates.

**Negative / tradeoffs**

- Two runtimes to deploy and observe.
- FE must wait on API contracts; OpenAPI becomes a Phase 1 deliverable.
- Some simple CRUD feels “heavier” than BFF-in-Next — accepted for isolation.

**Follow-ups**

- Publish OpenAPI for portal + admin routes used by web.
- CORS and auth headers documented in HLD interface catalog.

**Amendment (2026-09-30):** decision 2 still holds for Gate, the admin control center, and the agent desk. The operator phone app is a second client of the same Go API. See [ADR 0011](./0011-pulse-flutter-client.md).
