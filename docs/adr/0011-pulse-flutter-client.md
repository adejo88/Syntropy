# ADR 0011: Pulse admin mobile is a Flutter client of the Go API

| Field | Value |
| :--- | :--- |
| **Status** | Accepted |
| **Date** | 2026-09-30 |
| **Deciders** | Product / Engineering |
| **Amends** | [ADR 0002](./0002-go-api-nextjs-split.md) decision 2, for this client only |
| **Requirements** | [Pulse mobile PRD](../prd/2026-09-30-admin-mobile-prd.md) v1.1.0 |

---

## Context

ADR 0002 made Next.js the only product UI so money, RADIUS, and secrets would stay in the Go API. That split still holds. Operators also need a phone that wakes them when a site goes quiet and can kick or extend access. A WebView of the admin desk is the wrong layout and would put the refresh token back in a browser. The team will build that client in Flutter.

---

## Decision

1. **Syntropy Pulse** ships as a Flutter stable app at `apps/pulse` (package `syntropy_pulse`), one codebase for iOS and Android.
2. It is a client of the Go API only. It does not connect to PostgreSQL, FreeRADIUS, Paystack, or RouterOS.
3. Structure is feature-first: presentation, application, domain, data. Domain types do not import Flutter.
4. State and dependency injection use `flutter_riverpod` with `riverpod_generator`. Routing uses `go_router`. HTTP uses one `Dio` client. DTOs use `freezed` and `json_serializable`. The refresh token uses `flutter_secure_storage`.
5. Lint is `very_good_analysis`. `staging` and `production` flavors compile the API origin in. There is no code-push runtime.
6. Gate, the web admin, and the agent desk remain the Next.js app from ADR 0002.

---

## Consequences

**Positive**

- Phone UI, biometrics, and push sit on a real mobile toolkit.
- Business rules stay testable without a widget binding.
- Core remains the system of record. The phone cannot grow a second ledger.

**Negative / tradeoffs**

- A third runtime (Go, Node, Flutter) to build and release.
- Brand tokens are reimplemented as a Flutter `ThemeExtension`. They are not imported from `apps/web`.
- Hand-written data sources for the first release. Repository interfaces stay stable if a generated client replaces them later.
