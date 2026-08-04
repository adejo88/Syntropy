# Implementation Plan — Syntropy

| Field | Value |
| :--- | :--- |
| **Document type** | Implementation Plan (SDLC) |
| **Product** | Syntropy |
| **Version** | `1.0.0` |
| **Status** | Ready for coding kickoff |
| **Date** | 2026-08-03 |
| **Primary requirements** | `docs/prd/2026-08-03-syntropy-prd.md` (v1.0.0) |
| **Interfaces & PR plan** | `docs/design/2026-08-03-syntropy-hld-interface-spec.md` (v1.2.0) |
| **Test strategy** | `docs/test/2026-08-03-syntropy-test-strategy.md` |
| **Deployment** | `docs/ops/2026-08-03-syntropy-deployment.md` |
| **Stack** | Go Chi API, Next.js, PostgreSQL, FreeRADIUS, WireGuard, MikroTik, Paystack BYOK, Termii |

**Mandate:** Go API is the sole service façade. Next.js is UI only. Money is int64 kobo. Side effects after money events use transactional outbox.

---

## 1. Monorepo layout

From PRD Appendix C, expanded for HLD components:

```
/
  apps/
    web/                      # Next.js — portal + admin + agent (route groups)
  services/
    api/                      # Go 1.22+ Chi Web API + workers (same module)
      cmd/
        api/
        worker/
        hub-agent/            # optional split binary for C-HUB agent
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
        radiuswriter/         # worker-primary
        coa/                  # worker client to hub-agent
        agents/
        comms/
        reports/
        audit/
        outbox/
        acctsync/
        health/
        kms/
        config/
        httpapi/              # Chi router, middleware, envelopes
      migrations/
      openapi/                # generated/frozen in PR-29
  deploy/
    compose/                  # self-host (PR-30)
    radius/                   # FreeRADIUS config templates
    wireguard/                # hub templates
    k8s/                      # optional SaaS later
  docs/
    prd/
    design/
    test/
    ops/
    implementation/
    research/
    adr/
  2026-08-01-syntropy-system-redesign.md
  Makefile / Taskfile
  .github/workflows/          # CI
```

**Process split (runtime):**

| Binary / process | Packages |
| :--- | :--- |
| `api` | auth, orgs, credentials, fleet, packages, portal, payments, webhooks, entitlements (read/admin), agents, reports, audit, health, KMS client, outbox **enqueue** |
| `worker` | outbox claim, radiuswriter, coa, comms, acctsync, grace/expiry sweeper, tunnel health |
| `hub-agent` | IF-API-WG peers + CoA UDP egress |
| `web` | Next.js only |

Local may run `api` + worker in one process via `SYNTROPY_WORKER_ENABLED`.

---

## 2. Phase map overview

| Phase | Weeks | PRs | Exit (PRD) |
| :--- | :--- | :--- | :--- |
| **0 — Foundations** | 1 | PR-01…05 | Org CRUD + encrypted credential store demo |
| **0.5 / 1 lab** | 2–3 | PR-06…09 then 10–14 | CJ-1 green on staging lab MikroTik |
| **2 — Grace & comms** | 4–5 | PR-15…23 | CJ-2 green; SMS receipt on paid |
| **3 — Agents & P&L** | 6–7 | PR-24…26 | CJ-3 green; no overdraft under load |
| **4 — PPPoE & socket** | 8 | PR-27…28 | CJ-4 + PPPoE lab pass |
| **GA hardening** | end W8 / buffer | PR-29…30 | OpenAPI + self-host smoke; GA checklist |

**Phase mapping (HLD):** Phase 0 = PR-01…05; Phase 0.5/1 lab = PR-06…14; Phase 2 = PR-15…23; Phase 3 = PR-24…26; Phase 4 = PR-27…28; GA = PR-29…30.

---

## 3. Dependency graph

```mermaid
flowchart TB
  PR01[PR-01 Monorepo CI]
  PR02[PR-02 Core schema]
  PR03[PR-03 KMS envelope]
  PR04[PR-04 Auth JWT RBAC]
  PR05[PR-05 Org credentials]
  PR06[PR-06 Hub-agent WG CoA stub]
  PR07[PR-07 Router bootstrap]
  PR08[PR-08 FreeRADIUS SQL]
  PR09[PR-09 Packages portal list]
  PR10[PR-10 PaymentIntent Paystack init]
  PR11[PR-11 Webhook outbox]
  PR12[PR-12 Provision RADIUS]
  PR13[PR-13 Portal checkout UI]
  PR14[PR-14 Acct sync]
  PR15[PR-15 Grace clocks]
  PR16[PR-16 CoA upgrade]
  PR17[PR-17 Termii SMS]
  PR18[PR-18 WhatsApp]
  PR19[PR-19 Restore]
  PR20[PR-20 Telegram]
  PR21[PR-21 Manual verify]
  PR22[PR-22 Refund dispute]
  PR23[PR-23 Audit log]
  PR24[PR-24 Agents wallets vouchers]
  PR25[PR-25 Print BLE PDF]
  PR26[PR-26 Expenses reports]
  PR27[PR-27 PPPoE]
  PR28[PR-28 Socket mode]
  PR29[PR-29 OpenAPI contracts]
  PR30[PR-30 Self-host compose]

  PR01 --> PR02
  PR02 --> PR03
  PR02 --> PR04
  PR02 --> PR06
  PR03 --> PR05
  PR04 --> PR05
  PR05 --> PR07
  PR06 --> PR07
  PR02 --> PR08
  PR07 --> PR08
  PR04 --> PR09
  PR07 --> PR09
  PR05 --> PR10
  PR09 --> PR10
  PR10 --> PR11
  PR08 --> PR12
  PR11 --> PR12
  PR10 --> PR13
  PR12 --> PR13
  PR12 --> PR14
  PR12 --> PR15
  PR06 --> PR16
  PR14 --> PR16
  PR15 --> PR16
  PR11 --> PR17
  PR17 --> PR18
  PR12 --> PR19
  PR17 --> PR19
  PR06 --> PR20
  PR17 --> PR20
  PR11 --> PR21
  PR16 --> PR22
  PR04 --> PR23
  PR12 --> PR24
  PR24 --> PR25
  PR11 --> PR26
  PR04 --> PR26
  PR12 --> PR27
  PR07 --> PR28
  PR12 --> PR28
  PR13 --> PR29
  PR24 --> PR29
  PR04 --> PR30
  PR08 --> PR30
  PR12 --> PR30
  PR13 --> PR30
  PR06 --> PR30
```

**Critical path:** PR-01 → 02 → 04/05 → 09 → 10 → 11 → 12 → 13 (CJ-1). Grace/CoA branch from 12+15+16. Agents from 12 → 24.

---

## 4. PR catalog (PR-01…30)

Each PR lists **acceptance criteria**, **test requirements** (aligned with test strategy), and **deps**.

---

### Phase 0 — Week 1 foundations (PR-01…05)

#### PR-01 — Monorepo skeleton & CI

| Field | Content |
| :--- | :--- |
| **Title** | `chore: monorepo layout api+web+deploy skeletons` |
| **Components** | `services/api`, `apps/web`, `deploy/*`, CI |
| **Deps** | None |
| **Acceptance** | Repo builds empty API `/healthz` stub and Next.js shell; CI runs go test/lint + web lint/typecheck; directory layout matches §1 |
| **Tests** | CI pipeline green on empty suite; Makefile targets documented |
| **DoD** | New clone → `make bootstrap` (or equiv) succeeds |

#### PR-02 — Core schema IF-API-PG

| Field | Content |
| :--- | :--- |
| **Title** | `feat(db): organizations sites routers credentials outbox audit schema` |
| **Deps** | PR-01 |
| **Acceptance** | Migrations create orgs, members, sites, routers (`nas_identifier`), credentials stubs, outbox, audit_logs; money columns BIGINT; uniques for future payments/wallets reserved or present as stubs per redesign |
| **Tests** | Migrate up/down or up-only on clean PG; schema invariant unit checks |
| **DoD** | `syntropy_migrate` role applies; app DSN connects |

#### PR-03 — KMS envelope IF-API-KMS

| Field | Content |
| :--- | :--- |
| **Title** | `feat(security): envelope encrypt decrypt` |
| **Deps** | PR-02 |
| **Acceptance** | Encrypt/decrypt round-trip; ciphertext + wrapped DEK + key version stored; local provider for dev; no plaintext secrets in DB for covered fields |
| **Tests** | Unit: encrypt→decrypt; wrong key fails; zeroize docs/review |
| **DoD** | Demo encrypt string via internal API or CLI |

#### PR-04 — Auth JWT + RBAC (Bearer)

| Field | Content |
| :--- | :--- |
| **Title** | `feat(auth): member login JWT bearer roles middleware` |
| **Deps** | PR-02 |
| **Acceptance** | `POST /v1/auth/login|refresh|logout`; JWT claims `sub`, `org_id`, `role`, `typ=member`; middleware enforces owner/admin/cashier/viewer; 401/403 correct |
| **Tests** | Unit RBAC matrix; integration login against PG |
| **DoD** | Curl login → call protected org route |

#### PR-05 — Org credentials APIs

| Field | Content |
| :--- | :--- |
| **Title** | `feat(orgs): paystack and comms credential APIs` |
| **Deps** | PR-03, PR-04 |
| **Acceptance** | `PUT /v1/orgs/me/paystack`, `PUT /v1/orgs/me/comms`; secret never re-displayed; webhook pathToken issued; GET masks secrets |
| **Tests** | Integration: store/retrieve masked; ciphertext only in DB |
| **DoD** | Phase 0 exit: org CRUD + encrypted credential demo |

---

### Phase 0.5 / Early Phase 1 — Fleet & AAA lab (PR-06…09)

#### PR-06 — WireGuard hub-agent + IF-API-WG

| Field | Content |
| :--- | :--- |
| **Title** | `feat(fleet): hub-agent peers handshakes and coa endpoint` |
| **Deps** | PR-02 |
| **Acceptance** | `PUT/DELETE/GET /internal/v1/peers`; `POST /internal/v1/coa` stub returns timeout/ack structure; mTLS or lab insecure flag documented |
| **Tests** | Unit handlers; integration against mock WG if no root; lab optional |
| **DoD** | hub-agent binary runs; health OK |

#### PR-07 — Router CRUD + bootstrap Appendix A

| Field | Content |
| :--- | :--- |
| **Title** | `feat(fleet): router CRUD bootstrap rsc nas dual-store` |
| **Deps** | PR-05, PR-06 |
| **Acceptance** | Site/router CRUD; unique `nas_identifier`; bootstrap returns `.rsc` + one-time secrets; materialize FR `nas` / org RADIUS secret dual-store; peer desired state to hub-agent; secrets one-time display |
| **Tests** | Unit rsc content checks (WG keepalive 25, nas-id, radius host); integration bootstrap |
| **DoD** | Lab router can import `.rsc` (manual checklist) |

#### PR-08 — FreeRADIUS public UDP + SQL schema

| Field | Content |
| :--- | :--- |
| **Title** | `feat(radius): freeradius 1812/1813 sql nas identifier matching` |
| **Deps** | PR-02, PR-07 |
| **Acceptance** | FR + SQL module on PG; catch-all client recipe; require NAS-Identifier; deploy configs under `deploy/radius` |
| **Tests** | radtest reject unknown nas; accept provisioned user when rad* present (with PR-12 or seed) |
| **DoD** | Lab FR listens 1812/1813 |

#### PR-09 — Packages + portal list

| Field | Content |
| :--- | :--- |
| **Title** | `feat(portal): packages CRUD and public list rate limits` |
| **Deps** | PR-04, PR-07 |
| **Acceptance** | Package CRUD (hotspot/pppoe, price_kobo ≥ 5000, duration, rates); `GET /v1/portal/{routerSlug}/packages` active only; rate limits; p95 target design ≤ 1.5s |
| **Tests** | Integration list filter; unit price validation; rate limit unit |
| **DoD** | Portal can render package JSON |

---

### Phase 1 — Pay & RADIUS fulfill (PR-10…14)

#### PR-10 — PaymentIntent + Paystack initialize

| Field | Content |
| :--- | :--- |
| **Title** | `feat(payments): intents paystack initialize card and bank_transfer VA` |
| **Deps** | PR-05, PR-09 |
| **Acceptance** | `POST /v1/portal/intents` with package_snapshot immutable; Paystack initialize server-side with tenant secret; return public checkout params; bank VA fields in response when applicable; Idempotency-Key; int64 kobo NGN |
| **Tests** | Unit snapshot freeze; integration mock Paystack; idempotency 409 |
| **DoD** | Intent created; public_key + reference returned |

#### PR-11 — Webhook + outbox + success path

| Field | Content |
| :--- | :--- |
| **Title** | `feat(webhooks): paystack HMAC idempotent payment outbox` |
| **Deps** | PR-10 |
| **Acceptance** | `POST /v1/webhooks/paystack/{pathToken}`; HMAC-SHA512; ACK p95 ≤ 500ms design (no heavy work); charge.success → payment insert idempotent → intent paid → fulfillment_pending → outbox provision/upgrade; entitlement skeleton `pending_fulfillment` |
| **Tests** | TC-PAY-IDEM-*, TC-HMAC-*; concurrent webhook |
| **DoD** | Double webhook → single payment |

#### PR-12 — Provision worker RADIUS + hotspot credentials

| Field | Content |
| :--- | :--- |
| **Title** | `feat(workers): provision e_uuid radcheck radreply session_bindings` |
| **Deps** | PR-08, PR-11 |
| **Acceptance** | Worker claims outbox `provision`; writes radcheck/radreply map (Session-Timeout, Mikrotik-Rate-Limit, limits, interim 120); `e_<uuid>` username; session_bindings; entitlement `active`; intent `fulfilled` |
| **Tests** | TC-RAD-*; integration worker + PG FR tables; radtest Accept |
| **DoD** | CJ-1 backend path green without UI |

#### PR-13 — Portal checkout + status + Hotspot login UI

| Field | Content |
| :--- | :--- |
| **Title** | `feat(web): portal checkout poll and mikrotik login post` |
| **Deps** | PR-10, PR-12 |
| **Acceptance** | Next.js portal: packages, Paystack public checkout, poll intent status, shared `hotspot_login` handoff, POST to NAS login; Connected + restore instructions UI shell; mobile-first |
| **Tests** | FE unit helpers; E2E staging with test keys; no secret in browser bundle |
| **DoD** | **CJ-1 green** on lab MikroTik |

#### PR-14 — IF-WRK-ACCT accounting sync

| Field | Content |
| :--- | :--- |
| **Title** | `feat(workers): radacct sync acct_session_id bytes_used` |
| **Deps** | PR-12 |
| **Acceptance** | Poll radacct ~30s; update session_bindings + bytes_used; threshold → outbox revoke when data exhausted |
| **Tests** | Unit threshold; integration with seeded radacct |
| **DoD** | Metrics acct lag; CoA path has session id when available |

---

### Phase 2 — Grace, CoA, comms, restore (PR-15…20)

#### PR-15 — Grace clocks + sweeper

| Field | Content |
| :--- | :--- |
| **Title** | `feat(payments): bank transfer grace three clocks` |
| **Deps** | PR-12 |
| **Acceptance** | Clocks: grace 5m, intent 1h, late fulfill 7d; configurable `grace_policy`; grace only after intent; rate limits MAC/IP/phone; sweeper revoke on grace expiry |
| **Tests** | TC-GRC-* with injectable clock |
| **DoD** | Unpaid grace never permanent |

#### PR-16 — CoA upgrade/disconnect via hub-agent

| Field | Content |
| :--- | :--- |
| **Title** | `feat(radius): coa disconnect grace upgrade via hub-agent` |
| **Deps** | PR-06, PR-14, PR-15 |
| **Acceptance** | Outbox upgrade/revoke/coa_disconnect → hub-agent CoA/DM over WG; attrs from session_bindings; paid-during-grace upgrades not double provision |
| **Tests** | TC-COA-*; lab CoA ack |
| **DoD** | Mid-session upgrade visible on NAS |

#### PR-17 — Termii DND SMS

| Field | Content |
| :--- | :--- |
| **Title** | `feat(comms): termii dnd sms outbox` |
| **Deps** | PR-11 |
| **Acceptance** | Outbox `send_sms`; channel `dnd`; phone 234…; notification_logs; SMS fail does not fail fulfill |
| **Tests** | Mock Termii; log status; retry |
| **DoD** | Receipt SMS on paid (or logged failure) |

#### PR-18 — WhatsApp receipts/expiry (FR-COM-02)

| Field | Content |
| :--- | :--- |
| **Title** | `feat(comms): whatsapp template receipts and expiry` |
| **Deps** | PR-17 |
| **Acceptance** | Template receipts + expiry warnings (24h/3h); provider_ref; org config |
| **Tests** | Mock WA; outbox handler unit |
| **DoD** | Staging send smoke |

#### PR-19 — Restore token + optional OTP

| Field | Content |
| :--- | :--- |
| **Title** | `feat(entitlements): restore token rebind` |
| **Deps** | PR-12, PR-17 |
| **Acceptance** | Restore token hashed at rest; portal restore rebinds MAC; optional phone OTP; hotspot_login handoff; rate limits |
| **Tests** | TC-RST-* |
| **DoD** | MAC change → online again |

#### PR-20 — Telegram alerts + inbound commands (CJ-5)

| Field | Content |
| :--- | :--- |
| **Title** | `feat(comms): telegram tunnel alerts and command webhook` |
| **Deps** | PR-06, PR-17 |
| **Acceptance** | Tunnel stale alert &lt; 2 min; sales pings; `POST /v1/webhooks/telegram/{pathToken}`; commands `/sales` `/users` `/routers` bound chat_id only |
| **Tests** | Unit authz chat_id; integration alert trigger |
| **DoD** | Lab stop WG → Telegram alert |

---

### Phase 2 / P1 support (PR-21…23)

#### PR-21 — Manual Paystack verify (FR-PAY-09)

| Field | Content |
| :--- | :--- |
| **Title** | `feat(payments): admin verify paystack reference` |
| **Deps** | PR-11 |
| **Acceptance** | Admin endpoint verify via Paystack API; safe fulfill path if paid and missing local payment (idempotent) |
| **Tests** | Mock verify success/fail |
| **DoD** | Support can unstick paid intents |

#### PR-22 — Refund/dispute webhook revoke (FR-PAY-10)

| Field | Content |
| :--- | :--- |
| **Title** | `feat(webhooks): refund dispute revoke coa matrix` |
| **Deps** | PR-16 |
| **Acceptance** | Event matrix HLD §9.10.2: refunded/disputed → revoke + coa_disconnect; idempotent revoke |
| **Tests** | Fixture events; no double DM panic |
| **DoD** | Lab refund → session dead |

#### PR-23 — Audit log query (FR-AUTH-05)

| Field | Content |
| :--- | :--- |
| **Title** | `feat(audit): admin audit log list` |
| **Deps** | PR-04 |
| **Acceptance** | Append-only events for credential update, wallet top-up, entitlement revoke; list API RBAC |
| **Tests** | Integration write+list; viewer forbidden mutations already covered |
| **DoD** | Admin UI or API list usable |

**MVP exit (end Phase 2):** PRD §15 MVP checklist complete.

---

### Phase 3 — Agents & P&L (PR-24…26)

#### PR-24 — Agent CRUD + wallet + vouchers

| Field | Content |
| :--- | :--- |
| **Title** | `feat(agents): crud atomic wallet voucher batch redeem` |
| **Deps** | PR-12 |
| **Acceptance** | Agent auth; wallet ≥ 0 atomic debit; ledger + idempotency_key; batch vouchers hashed; redeem → entitlement or top-up; codes one-time under lock |
| **Tests** | TC-WLT-*; concurrent debit stress; redeem race |
| **DoD** | **CJ-3** backend green; 0 overdraft under load |

#### PR-25 — Agent print BLE/PDF

| Field | Content |
| :--- | :--- |
| **Title** | `feat(web): agent thermal ble and pdf grid` |
| **Deps** | PR-24 |
| **Acceptance** | API print payload; Next.js Web Bluetooth ESC/POS; A4 PDF grid; no full secret if hashed policy (hint only) |
| **Tests** | Unit payload shape; manual BLE on hardware; PDF snapshot smoke |
| **DoD** | Agent can print/download vouchers |

#### PR-26 — Expenses CRUD + reports (CJ-5)

| Field | Content |
| :--- | :--- |
| **Title** | `feat(reports): expenses crud revenue pnl` |
| **Deps** | PR-11, PR-04 |
| **Acceptance** | Expense categories FR-FIN-02; revenue by site/package/channel/day; P&L = payments − expenses kobo |
| **Tests** | Unit math; integration aggregates |
| **DoD** | Owner dashboard numbers match SQL check |

---

### Phase 4 — PPPoE & socket (PR-27…28)

#### PR-27 — PPPoE attributes + portal credentials

| Field | Content |
| :--- | :--- |
| **Title** | `feat(pppoe): framed attrs and credential reveal` |
| **Deps** | PR-12 |
| **Acceptance** | PPPoE package path; radreply Framed-Protocol/PPP, Service-Type, Framed-IP/Pool; portal/admin credential reveal for subscriber |
| **Tests** | TC attr map; lab PPPoE auth |
| **DoD** | PPPoE lab pass |

#### PR-28 — Socket mode IF-API-ROSAPI parity

| Field | Content |
| :--- | :--- |
| **Title** | `feat(socket): routeros api provision over wg` |
| **Deps** | PR-07, PR-12 |
| **Acceptance** | `enforcement_mode=socket`; provision/disable/kick via RouterOS API over WG; parity table duration/rate/data/shared; error taxonomy WG_DOWN/ROS_* |
| **Tests** | Adapter unit; lab micro router |
| **DoD** | Socket site fulfills without FR path |

---

### Hardening (PR-29…30)

#### PR-29 — OpenAPI + contract tests

| Field | Content |
| :--- | :--- |
| **Title** | `docs(api): openapi v1 contract tests` |
| **Deps** | PR-13, PR-24 |
| **Acceptance** | OpenAPI for portal + admin + agent used routes; CI contract tests; TS client typecheck optional |
| **Tests** | schemathesis or equivalent; breaking change fail |
| **DoD** | Published OpenAPI artifact |

#### PR-30 — Self-host compose smoke

| Field | Content |
| :--- | :--- |
| **Title** | `chore(deploy): self-host compose api web pg radius wg hub-agent` |
| **Deps** | PR-04, PR-08, PR-12, PR-13, PR-06 |
| **Acceptance** | Compose up smoke: healthz, migrate, FR, WG hub-agent minimum; docs for operator; ports allowlist |
| **Tests** | CI compose smoke job (WG may be stubbed) |
| **DoD** | GA self-host checkbox |

---

## 5. Team role suggestions

| Role | Focus | Primary PRs |
| :--- | :--- | :--- |
| **Tech Lead (Go)** | Architecture, money/outbox, reviews | All; owns KD-HLD-1 gate |
| **Backend engineer A** | Auth, orgs, credentials, packages | PR-04, 05, 09, 23 |
| **Backend engineer B** | Payments, webhooks, grace | PR-10, 11, 15, 21, 22 |
| **Backend engineer C** | Workers, RADIUS, CoA, acct | PR-12, 14, 16, 27, 28 |
| **Network / AAA** | FR configs, MikroTik lab, bootstrap | PR-07, 08, 06 lab, runbooks |
| **Frontend lead** | Next.js portal/admin/agent | PR-13, 25, UI shells throughout |
| **DevOps** | CI, staging, compose, observability | PR-01, 30, deploy docs |
| **QA** | Test strategy execution, CJ sign-off | Gates G0–G4; lab scripts |

**Suggested staffing:** 2–3 backend, 1 FE, 0.5 network, 0.5 DevOps for 8-week plan. Shrink by serializing Phase 3–4 if needed.

---

## 6. Definition of Ready (DoR)

A PR/story is **Ready** when:

1. Linked **FR/NFR IDs** and interface IDs (IF-*) from HLD.  
2. Acceptance criteria written (Given/When/Then or checklist).  
3. Schema/API changes noted; migration plan expand/contract if prod.  
4. Deps merged or explicitly co-owned.  
5. Test plan: unit + which integration/lab.  
6. No open product OQ blocking the behavior (or default from PRD OQ table accepted).  
7. Security: secret handling path identified.  
8. Feature flag named if partial rollout.

---

## 7. Definition of Done (DoD)

A PR is **Done** when:

1. Code on main via review (Tech Lead for money/RADIUS).  
2. Unit/integration tests green; CI phase gates satisfied.  
3. Migrations reviewed; no plaintext secrets.  
4. Observability: logs include request_id/org_id where relevant.  
5. OpenAPI/docs updated if surface changed (required after PR-29 freeze).  
6. Lab evidence attached for AAA/network PRs.  
7. Runbook updated if ops procedure changed.  
8. Feature flag default documented.  
9. No SEV known-issue without ticket.  
10. Test strategy DoD (§11 test strategy) met.

**Phase Done** additionally requires PRD exit criteria + staging persona demo.

---

## 8. Feature flags

| Flag | Default | Unlocks | Kill switch |
| :--- | :--- | :--- | :--- |
| `ff.grace_bank_transfer` | off until PR-15 stable | Grace path | Org policy `enabled: false` also works |
| `ff.coa_over_wg` | on when PR-16 ships | Mid-session CoA | Outbox no-ops CoA; RADIUS SQL still updates |
| `ff.whatsapp_comms` | off | PR-18 | SMS remains |
| `ff.telegram_ops` | off | PR-20 | Metrics-only alerts |
| `ff.agent_vouchers` | off until PR-24 | Agent plane | |
| `ff.pppoe` | off until PR-27 | PPPoE packages | |
| `ff.socket_mode` | off until PR-28 | `enforcement_mode=socket` | Force radius |
| `ff.portal_hotspot_login_auto` | on | Auto POST login | Manual creds UI |

Flags stored platform config or org settings; document in admin. Money path itself is never “half-enabled” without idempotency tests green.

---

## 9. Risk register (implementation)

| ID | Risk | Impact | Likelihood | Mitigation | Owner |
| :--- | :--- | :--- | :--- | :--- | :--- |
| R1 | Phase 0 overload | Slip Week 1 | M | Re-bucketed PR-01…05; no payments in W1 | Tech Lead |
| R2 | Webhook double-delivery | Double grant | H | Idempotent payment + outbox; TC-PAY-IDEM | Backend B |
| R3 | Wallet race overdraft | Fraud/loss | M | Atomic `UPDATE WHERE balance>=`; stress test | Backend A |
| R4 | CGNAT CoA fails | Stale sessions | H | Session-Timeout absolute; outbox retry CoA | AAA |
| R5 | Grace free bandwidth | Revenue leak | H | Rate limits + sweeper + SLI | Backend B |
| R6 | FR multi-tenant secret model | Auth break / blast radius | M | Follow HLD §9.4.1.1; no LAB secret in prod | AAA + TL |
| R7 | Captive walled garden miss | Checkout fail | H | Bootstrap domain list + lab checklist | AAA + FE |
| R8 | MAC randomization | Support load | H | Restore PR-19 before heavy pilot | Backend C |
| R9 | Paystack test ≠ live | Prod surprise | M | Staging live-test webhook week 3+ | QA |
| R10 | Scope creep (ticketing/ACS) | Slip | M | PRD non-goals; reject in review | PO |
| R11 | Migration locks on money tables | Outage | L | Expand/contract; off-peak | DevOps |
| R12 | Single hub SPOF | Mass tunnel down | M | Monitor; document restore hub key | DevOps |
| R13 | Next.js secret leak | Critical | L | Bundle audit CI; code owners | FE + Sec |
| R14 | Lab hardware delay | CJ-1 slip | M | CHR + radtest CI early PR-08/12 | AAA |

---

## 10. Week-by-week calendar (8 weeks)

Assumes team above; adjust for holidays.

| Week | Phase | Deliver | Exit check |
| :--- | :--- | :--- | :--- |
| **W1** | Phase 0 | PR-01…05 merge; local demo org + encrypted Paystack put | Credential demo recorded |
| **W2** | Phase 0.5–1 | PR-06…09; lab FR+WG up; PR-10 start | Bootstrap + packages on staging |
| **W3** | Phase 1 | PR-11…14; PR-13 UI; **CJ-1 lab** | Card pay → online p95 path measured |
| **W4** | Phase 2 | PR-15…17; grace unit green; SMS mock→real | Bank path staging |
| **W5** | Phase 2 | PR-18…23; CoA lab; restore; Telegram; **MVP sign-off** | PRD MVP checklist |
| **W6** | Phase 3 | PR-24 wallet/vouchers; stress 0 overdraft | CJ-3 backend |
| **W7** | Phase 3 | PR-25 print; PR-26 reports; agent E2E | Owner P&L demo |
| **W8** | Phase 4 + GA | PR-27…28 lab; PR-29 OpenAPI; PR-30 compose; load 100 checkouts; security review | GA checklist PRD §15 |

**Buffers:** If CJ-1 slips, cut PR-18/WhatsApp and agent print polish first; never cut idempotency/HMAC/RADIUS attrs.

---

## 11. Quality gates (every phase)

From PRD §14.1 — enforce in CI + review:

1. Requirements traced to tests  
2. Design review for money/RADIUS paths  
3. Implementation behind flags when needed  
4. Unit tests for ledger/idempotency/state machine  
5. Integration: Paystack test mode + RADIUS lab  
6. Security: secrets + webhook verify  
7. Staging persona demo  
8. Release notes + migrations  

---

## 12. Coding conventions (kickoff)

| Area | Convention |
| :--- | :--- |
| API | `/v1/...`; error envelope `{ error: { code, message, details? } }` |
| Auth | Bearer JWT Phase 1; org_id from claims only |
| Money | int64 kobo; no float |
| Idempotency | Header on money POSTs |
| Outbox | `FOR UPDATE SKIP LOCKED`; states pending\|processing\|done\|dead |
| RADIUS username | `e_<uuid>` hotspot; namespaced PPPoE |
| Go | internal packages per HLD logical modules |
| FE | Route groups `/portal`, `/app`; no server secrets |

---

## 13. Related documents

| Doc | Path |
| :--- | :--- |
| PRD | `docs/prd/2026-08-03-syntropy-prd.md` |
| HLD | `docs/design/2026-08-03-syntropy-hld-interface-spec.md` |
| Redesign (DDL/RADIUS maps) | `2026-08-01-syntropy-system-redesign.md` |
| Test strategy | `docs/test/2026-08-03-syntropy-test-strategy.md` |
| Deployment | `docs/ops/2026-08-03-syntropy-deployment.md` |
| Runbook | `docs/ops/2026-08-03-syntropy-runbook-skeleton.md` |

---

## 14. Kickoff checklist

- [ ] PRD v1.0 approved  
- [ ] HLD v1.2 reviewed by Tech Lead + AAA  
- [ ] Lab MikroTik + FR + WG hub reserved  
- [ ] Staging DNS `*.staging.syntropy.io` or equivalent  
- [ ] Paystack test accounts available  
- [ ] Termii DND test credentials  
- [ ] Repo created from PR-01  
- [ ] On-call / owners named for risks R2–R5  

---

## Document history

| Version | Date | Notes |
| :--- | :--- | :--- |
| 1.0.0 | 2026-08-03 | Initial implementation plan: monorepo, PR-01…30 expanded, 8-week calendar |

---

*End of Implementation Plan — Syntropy v1.0.0*
