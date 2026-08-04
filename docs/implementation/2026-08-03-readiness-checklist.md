# Syntropy Phase 0 Readiness Checklist (Go / No-Go)

| Field | Value |
| :--- | :--- |
| **Document** | Implementation readiness checklist |
| **Product** | Syntropy |
| **Version** | `1.0.0` |
| **Date** | 2026-08-03 |
| **Gate** | **Before Phase 0 coding** (PR-01 monorepo skeleton) |
| **Outcome** | GO only if all **Blockers** are checked or explicitly waived |

---

## How to use

1. Product Owner + Tech Lead walk this list in a single review.
2. Mark `[x]` when true; note owner/date in comments column if needed.
3. **Blockers** must be green for GO. **Deferred** items may remain open with frozen defaults.
4. File sign-off table at end; attach link to meeting notes if any.

---

## 1. Documents complete

| # | Document | Path | Status |
| :--- | :--- | :--- | :--- |
| D1 | Docs index (SDLC map) | [`docs/README.md`](../README.md) | [ ] Skimmed |
| D2 | PRD v1.0 | [`docs/prd/2026-08-03-syntropy-prd.md`](../prd/2026-08-03-syntropy-prd.md) | [ ] Reviewed |
| D3 | HLD / interface spec v1.2 | [`docs/design/2026-08-03-syntropy-hld-interface-spec.md`](../design/2026-08-03-syntropy-hld-interface-spec.md) | [ ] Reviewed |
| D4 | System redesign (RADIUS depth) | [`docs/2026-08-01-syntropy-system-redesign.md`](../2026-08-01-syntropy-system-redesign.md) | [ ] Available |
| D5 | Domain model | [`docs/domain/2026-08-03-syntropy-domain-model.md`](../domain/2026-08-03-syntropy-domain-model.md) | [ ] Reviewed |
| D6 | Data model (DDL) | [`docs/design/2026-08-03-syntropy-data-model.md`](../design/2026-08-03-syntropy-data-model.md) | [ ] Reviewed |
| D7 | LLD critical modules | [`docs/design/lld/2026-08-03-syntropy-lld-critical-modules.md`](../design/lld/2026-08-03-syntropy-lld-critical-modules.md) | [ ] Reviewed |
| D8 | Security design | [`docs/design/2026-08-03-syntropy-security-design.md`](../design/2026-08-03-syntropy-security-design.md) | [ ] Reviewed |
| D9 | OpenAPI v1 | [`docs/api/openapi-v1.yaml`](../api/openapi-v1.yaml) | [ ] Available |
| D10 | Test strategy | [`docs/test/2026-08-03-syntropy-test-strategy.md`](../test/2026-08-03-syntropy-test-strategy.md) | [ ] Accepted |
| D11 | Deployment | [`docs/ops/2026-08-03-syntropy-deployment.md`](../ops/2026-08-03-syntropy-deployment.md) | [ ] Skimmed |
| D12 | Runbooks | [`docs/ops/2026-08-03-syntropy-runbook-skeleton.md`](../ops/2026-08-03-syntropy-runbook-skeleton.md) | [ ] Available |
| D13 | Implementation plan (PR-01…30) | [`docs/implementation/2026-08-03-syntropy-implementation-plan.md`](./2026-08-03-syntropy-implementation-plan.md) | [ ] Accepted |
| D14 | Coding standards | [`docs/standards/2026-08-03-coding-standards.md`](../standards/2026-08-03-coding-standards.md) | [ ] Accepted |
| D15 | Monorepo conventions | [`docs/standards/2026-08-03-monorepo-conventions.md`](../standards/2026-08-03-monorepo-conventions.md) | [ ] Accepted |
| D16 | ADR index + 0001–0007 | [`docs/adr/`](../adr/) | [ ] Accepted |
| D17 | Brand research + decision lock | [`docs/research/2026-08-03-brand-naming-jos-premium.md`](../research/2026-08-03-brand-naming-jos-premium.md) | [ ] Decision locked |
| D18 | Domain research | [`docs/research/2026-08-03-syntropy-domain-research.md`](../research/2026-08-03-syntropy-domain-research.md) | [ ] Skimmed |
| D19 | This checklist | `docs/implementation/2026-08-03-readiness-checklist.md` | [ ] In use |

**Blocker:** D2, D3, D6, D9, D13, D14, D15, D16 reviewed by Tech Lead; D17 brand locked by Product.

---

## 2. Brand locked

| Check | Done |
| :--- | :--- |
| Product name is **Syntropy**; parent company **Salanium Technologies** | [ ] |
| Tagline / one-liner match [brand identity](../brand/syntropy-brand-identity.md) | [ ] |
| Suite language in use: Core, Edge, Gate, Radius, Ledger, Pulse | [ ] |
| Hostnames reference `*.syntropy.io` (Gate = `gate.syntropy.io`) | [ ] |
| **NairaFi** retired for customer-facing copy | [ ] |
| ADR 0001 accepted | [ ] |
| Engineering hostnames remain `*.syntropy.io` (no rename of interface paths) | [ ] |

**Blocker:** All brand checks above.

---

## 3. Architecture decisions frozen (ADRs / KD-HLD)

| Decision | ADR / KD | Frozen? |
| :--- | :--- | :--- |
| Go API sole façade; Next.js UI only | ADR 0002 · KD-HLD-1/2 | [ ] |
| Paystack BYOK; no fund aggregation | ADR 0003 · KD-HLD-9 | [ ] |
| Hybrid AAA: public Auth/Acct; CoA over WG | ADR 0004 · KD-HLD-14 | [ ] |
| int64 kobo + transactional outbox | ADR 0005 · KD-HLD-5/10 | [ ] |
| Entitlement UUID identity (not MAC) | ADR 0006 · KD-HLD-11 | [ ] |
| WireGuard mgmt plane + hub-agent CoA | ADR 0007 · KD-HLD-6/7/8 | [ ] |
| R1 RADIUS default; S1 socket opt-in | KD-HLD-4 | [ ] |
| Admin auth Phase 1 Bearer JWT | KD-HLD-17 | [ ] |

**Blocker:** No open challenge that would re-architecture Phase 0–1.

---

## 4. Open questions frozen or deferred

Defaults from PRD §17 / HLD open questions. Confirm each is either **decided** or **deferred with default**.

| ID | Topic | Disposition | Default if deferred | OK |
| :--- | :--- | :--- | :--- | :--- |
| OQ-1 | SaaS billing of Syntropy itself | Defer | Manual invoicing first | [ ] |
| OQ-2 | One Next.js app vs split | Frozen default | One app, route groups | [ ] |
| OQ-3 | Auth provider | Frozen default | Native Go JWT first | [ ] |
| OQ-4 | WhatsApp Termii vs Meta | Defer | Termii where possible | [ ] |
| OQ-5 | Soft vs hard delete orgs | Frozen default | Soft delete + purge job | [ ] |
| OQ-6 | Multi-router roaming in site | Defer P1 | Site-scoped optional | [ ] |
| HLD-OQ-1 | Hub control mechanism | Frozen | Hub-agent HTTP mTLS | [ ] |
| HLD-OQ-2 | Hotspot login mode Phase 1 | Frozen | `e_<uuid>` + password HTTP form | [ ] |
| HLD-OQ-3 | CoA sender | Frozen | Hub-agent over WG | [ ] |
| HLD-OQ-4 | Admin cookie vs Bearer | Frozen Phase 1 | Bearer JWT | [ ] |
| HLD-OQ-7 | RADIUS-over-WG-only hard mode | Defer | Not Phase 1 | [ ] |

**Blocker:** No Phase 0–1 work blocked by an undecided OQ without a default.

---

## 5. Lab hardware & accounts

| Resource | Purpose | Ready |
| :--- | :--- | :--- |
| **Paystack test** merchant account | Checkout + webhooks | [ ] |
| Paystack test **secret + public** keys | BYOK path | [ ] |
| Webhook tunnel or staging URL capability | Receive `charge.success` | [ ] |
| **Termii** account (DND transactional) | SMS receipts (Phase 2; create early) | [ ] |
| **MikroTik** lab router (RouterOS Hotspot-capable) | AAA + WG lab | [ ] |
| Second MikroTik or CHR (optional) | Multi-router / PPPoE later | [ ] |
| **VPS / cloud VM** (or local compose host) | API, Postgres, FreeRADIUS, WG hub | [ ] |
| Public UDP capable edge (or lab equivalent) | 1812/1813 + 51820 | [ ] |
| Domain + TLS plan (even staging) | `api` / `wifi` / `app` hostnames | [ ] |
| Telegram bot token (optional Phase 2) | Owner alerts | [ ] |

**Blocker for Phase 0 code start:** VPS or local compose path + git remote + developer machines.  
**Blocker for Phase 1 exit:** Paystack test + MikroTik + RADIUS UDP path.  
Mark which tier applies in sign-off notes.

---

## 6. Team access

| Access | Who needs it | Ready |
| :--- | :--- | :--- |
| Git repo (write) | All implementers | [ ] |
| CI system (GitHub Actions or equiv.) | Tech Lead | [ ] |
| Cloud/VPS project | Backend + Network | [ ] |
| Paystack dashboard (test) | Backend + Product | [ ] |
| Termii dashboard | Backend (comms) | [ ] |
| MikroTik lab (physical/VPN) | Network + Backend | [ ] |
| Secret store / password manager for team secrets | All | [ ] |
| Shared staging URLs doc (when live) | All | [ ] |

**Blocker:** Repo + CI path for PR-01; secret store for any shared keys.

---

## 7. Engineering baselines agreed

| Baseline | Reference | OK |
| :--- | :--- | :--- |
| Monorepo layout `apps/web`, `services/api`, `deploy/*` | Monorepo conventions | [ ] |
| Branch: `main` + PR; Conventional Commits | Monorepo conventions | [ ] |
| CI: lint/test Go + web, secret scan | Monorepo conventions §7 | [ ] |
| `.env.example` only in git | Coding standards §5 | [ ] |
| Money: int64 kobo only | ADR 0005 | [ ] |
| Logging: `request_id`, `org_id` (and intent when set) | Coding standards · NFR-OBS-01 | [ ] |
| Phase 0 PR plan known (PR-01…05) | HLD PR Plan | [ ] |

---

## 8. Explicit non-goals (scope freeze)

Confirm Phase 0–4 will **not** expand into:

| Non-goal | Confirmed |
| :--- | :--- |
| Payment aggregation / holding end-customer funds | [ ] |
| TR-069 ACS / full CPE suite | [ ] |
| Field ticketing / full CRM | [ ] |
| WPA3-Enterprise campus NAC | [ ] |
| Multi-currency / multi-country | [ ] |
| Native mobile apps (PWA later OK) | [ ] |
| Non-MikroTik NAS as first-class | [ ] |

---

## 9. Go / No-Go

| Result | Criteria |
| :--- | :--- |
| **GO** | All Blockers in §1–§4, §6 (repo/CI), §7 checked; lab §5 understood with owners; §9 sign-off filled |
| **NO-GO** | Any architecture or brand blocker open; PRD/HLD not reviewed; no repo/CI path |
| **GO WITH WAIVERS** | Named waivers below; date to resolve; does not include brand or KD-HLD-1/2/5/9/10/14 |

### Waivers (if any)

| Item | Reason | Owner | Resolve by |
| :--- | :--- | :--- | :--- |
| | | | |

### Decision

| Field | Value |
| :--- | :--- |
| **Decision** | GO / NO-GO / GO WITH WAIVERS |
| **Date** | |
| **Notes** | |

---

## 10. Sign-off

| Role | Name | Decision | Date | Signature |
| :--- | :--- | :--- | :--- | :--- |
| Product Owner | | | | |
| Tech Lead (Go API) | | | | |
| Frontend Lead (Next.js) | | | | |
| Network / AAA Lead | | | | |
| Security (if assigned) | | | | |

---

## 11. Immediate next step after GO

1. Land **PR-01**: monorepo layout `services/api` + `apps/web` + deploy skeletons + CI.  
2. Continue HLD Phase 0: PR-02 schema → PR-03 KMS → PR-04 JWT/RBAC → PR-05 credentials.  
3. Keep this checklist updated; open Phase 1 exit criteria from PRD §15 at end of Phase 0 demo.

---

*Syntropy — Phase 0 Readiness Checklist v1.0.0*
