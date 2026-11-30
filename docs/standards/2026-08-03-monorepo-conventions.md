# Syntropy Monorepo Conventions

| Field | Value |
| :--- | :--- |
| **Document** | Monorepo Conventions |
| **Product** | Syntropy |
| **Version** | `1.0.0` |
| **Date** | 2026-08-03 |
| **Status** | Normative for Phase 0+ |
| **Related** | PRD Appendix C · HLD PR-01 |

---

## 1. Goals

- One repo for product surface (web) + system of record (Go API/workers) + deploy assets + docs.
- Clear ownership boundaries matching HLD components (C-WEB, C-API, C-WRK, C-FR, C-HUB) and the **Syntropy Suite** (Core, Edge, Gate, Radius, Ledger, Pulse).
- Safe defaults for secrets, CI, and branching before Phase 0 coding.

---

## 2. Directory layout

```
/
  apps/
    web/                    # Next.js — organization app and portal
    admin/                  # Vite — system console, not the organization app
  services/
    api/                    # Syntropy Core: Go Web API + workers + Ledger domain
    hub-agent/              # Syntropy Edge control-plane side (prefer services/)
  deploy/
    compose/                # Self-host / local stack
    radius/                 # Syntropy Radius (FreeRADIUS templates)
    wireguard/              # Hub peer templates / ops
  docs/
    brand/                  # Brand identity (canonical commercial language)
    prd/
    design/
    design/lld/
    research/
    standards/
    adr/
    api/
    domain/
    implementation/
    ops/
    test/
  .github/                  # or equivalent CI
    workflows/
  .env.example              # Root or per-service examples only
  README.md
  LICENSE                   # when chosen
```

### 2.1 Layout rules

| Path | Suite / owns |
| :--- | :--- |
| `apps/web` | **Gate** + admin + agent desk (KD-HLD-2). Pulse the phone client is `apps/pulse` (ADR 0011). |
| `apps/admin` | System console (`@syntropy/admin`) on `admin.syntropy.com.ng`. |
| `apps/pulse` | **Pulse** Flutter client (`syntropy_pulse`). Calls Core `/v1` only. |
| `services/api` | **Core** + **Ledger** domain: REST, webhooks, outbox, workers |
| `services/hub-agent` | **Edge** hub: WG peer ops + CoA egress (may start in `deploy/` stub) |
| `deploy/radius` | **Radius** config-as-files |
| `deploy/*` | Infra-as-files; no business logic |
| `docs/*` | Product/engineering authority; dated filenames where noted |
| Root | Workspace README, global ignore, CI entry, tool versions |

`apps/web` is the organization app and the portal. Owners, staff, and agents stay on `syntropy.com.ng`, including `/admin` and `/agent`, and guests stay on `/p/[slug]`. `apps/admin` is the system console for a Syntropy system administrator. It is not an organization home, and it does not replace those Next.js routes.

Do **not** put application source under `docs/`. Do **not** put secrets under `deploy/` checked into git.  
Do **not** split suite names into separate production services until an ADR requires it.

---

## 3. Package / module naming

| Surface | Convention |
| :--- | :--- |
| Go module | `github.com/salanium/syntropy/services/api` — **one module** for Core API+workers |
| Go packages | short, lower-case, no underscores; domain nouns (`payments`, `entitlements`) |
| Next.js package name | `@syntropy/web` in `package.json` |
| npm scripts | `dev`, `build`, `lint`, `typecheck`, `test` |
| Docker images | `syntropy-core`, `syntropy-web`, `syntropy-worker`, `syntropy-edge` |
| Hostnames (SaaS ref) | `api.syntropy.io` (Core), `gate.syntropy.io` (Gate), `app.syntropy.io` (admin/Pulse), `radius.syntropy.io` (Radius), `hub.syntropy.io` |

Brand: **Syntropy** (Salanium Technologies) in user-facing copy. Code identifiers use `syntropy`. Retired: **NairaFi**, **JostiFi** (see [ADR 0001](../adr/0001-brand-syntropy.md) and [brand identity](../brand/syntropy-brand-identity.md)).
---

## 4. Branch strategy

**Model: trunk-based with short-lived PRs onto `main`.**

| Rule | Detail |
| :--- | :--- |
| Default branch | `main` (protected) |
| Feature work | `feat/<short-topic>`, `fix/<short-topic>`, `chore/<short-topic>` |
| Lifetime | Prefer &lt; 3 days; rebase or merge main often |
| Direct push to `main` | Disallowed except emergency hotfix with post-hoc PR |
| Releases | Tags `vMAJOR.MINOR.PATCH` when shipping; Phase 0 may stay untagged |

Long-lived `develop` is **not** required. Use feature flags if incomplete work must land early.

---

## 5. Commit message style

**Conventional Commits** (aligned with HLD PR titles):

```
<type>(<scope>): <imperative summary>

[optional body]
```

| Type | Use |
| :--- | :--- |
| `feat` | User-visible or API capability |
| `fix` | Bug fix |
| `chore` | Tooling, layout, non-prod |
| `docs` | Documentation only |
| `test` | Tests only |
| `refactor` | No behavior change |
| `perf` | Performance |
| `ci` | CI config |

**Scopes (examples):** `api`, `web`, `db`, `auth`, `payments`, `webhooks`, `fleet`, `radius`, `outbox`, `agents`, `deploy`, `docs`.

Examples:

```
feat(payments): create payment intent with package snapshot
feat(webhooks): paystack HMAC idempotent payment outbox
chore: monorepo layout api+web+deploy skeletons
docs(adr): record paystack BYOK decision
```

- Summary ≤ ~72 chars; imperative mood.
- Reference PRD/HLD IDs in body when useful: `FR-PAY-04`, `KD-HLD-5`, `IF-PAYSTACK-WH`.

---

## 6. Pull requests

- One logical change per PR; follow HLD PR plan buckets when possible (PR-01…).
- Description: **what / why / test plan**.
- Money, webhook, RADIUS, or wallet PRs require tests (see coding standards).
- UI PRs: screenshots or short clip for portal/admin when UX changes.
- At least one review before merge to `main` (self-merge only if solo founder mode is explicitly declared).

---

## 7. CI required checks

CI must block merge to `main` unless green (or waived with documented exception):

| Check | Target |
| :--- | :--- |
| Go `fmt` / `vet` / `staticcheck` (or golangci-lint) | `services/api` |
| Go unit tests | `services/api` |
| Next.js `lint` + `typecheck` | `apps/web` |
| Next.js unit tests (when present) | `apps/web` |
| Migration dry-run or schema lint (when present) | `services/api/migrations` |
| Secret scan (gitleaks or platform equivalent) | Whole repo |
| Build API + web images or binaries | Smoke compile |

Optional later: integration job with Postgres service container; RADIUS lab nightly.

**Local pre-push (recommended):** same lint/test subset as CI.

---

## 8. Environment files

| File | Committed? | Purpose |
| :--- | :--- | :--- |
| `.env.example` | **Yes** | Placeholder keys, no real secrets |
| `.env` / `.env.local` | **No** | Local developer secrets |
| CI secrets | Platform vault | Paystack test, Termii, DB URLs |
| Production secrets | Cloud secret manager / KMS | Never in repo |

### 8.1 `.env.example` rules

- Document every variable the stack needs to boot.
- Use obvious fakes: `sk_test_xxx`, `pk_test_xxx`.
- Split by service if crowded: `services/api/.env.example`, `apps/web/.env.example`.
- Public Next vars: `NEXT_PUBLIC_*` only for non-secret config (API base URL, public Paystack key is **per-org from API**, not a platform secret).

---

## 9. Dependency management

| Area | Tool |
| :--- | :--- |
| Go | `go.mod` / `go.sum` committed; pin major versions thoughtfully |
| Node | `package-lock.json` or `pnpm-lock.yaml` committed; pick **one** package manager |
| FreeRADIUS / OS packages | Document versions in `deploy/radius` README |

Upgrade security-critical deps (TLS, JWT, crypto, pgx) promptly.

---

## 10. Code ownership (lightweight)

| Path | Primary owners |
| :--- | :--- |
| `services/api` | Backend / Tech Lead |
| `apps/web` | Frontend Lead |
| `deploy/radius`, AAA docs | Network / AAA Lead |
| `deploy/wireguard`, hub-agent | Network + Backend |
| `docs/prd`, product ADRs | Product Owner |
| `docs/design`, interface ADRs | Systems Architecture |

---

## 11. Documentation placement

| Kind | Location |
| :--- | :--- |
| ADRs | `docs/adr/NNNN-title.md` |
| Standards | `docs/standards/` |
| PRD / HLD | `docs/prd/`, `docs/design/` |
| Implementation checklists | `docs/implementation/` |
| Runbooks | `docs/ops/` |

Dated filenames for major baselines: `YYYY-MM-DD-topic.md`. ADRs use sequential numbers.

---

## 12. Do / Don't

| Do | Don't |
| :--- | :--- |
| Keep UI in `apps/web` only | Call Postgres from Next.js |
| Put money logic in Go | Duplicate pricing in the browser as authority |
| Commit `.env.example` | Commit `.env` or key material |
| Short PRs onto `main` | Long-lived diverging branches without reason |
| Reference KD-HLD / FR IDs | Invent parallel architectures without ADR |

---

*Syntropy Engineering — Monorepo Conventions v1.0.0*
