# Test Strategy — Syntropy

| Field | Value |
| :--- | :--- |
| **Document type** | Test Strategy (SDLC) |
| **Product** | Syntropy |
| **Version** | `1.0.0` |
| **Status** | Draft for engineering kickoff |
| **Date** | 2026-08-03 |
| **Primary requirements** | `docs/prd/2026-08-03-syntropy-prd.md` (v1.0.0) |
| **Interfaces & PR plan** | `docs/design/2026-08-03-syntropy-hld-interface-spec.md` (v1.2.0) |
| **Stack** | Go Chi API, Next.js, PostgreSQL, FreeRADIUS, WireGuard, MikroTik, Paystack BYOK, Termii |

**Audience:** QA, backend, frontend, network/AAA, and DevOps. This document is the normative test plan for Phases 0–4 and GA hardening.

---

## 1. Goals

1. Prove **zero monetary leakage**: no double-debit, double-grant, or negative wallet.
2. Prove **payment → access** path meets SLIs (card/USSD p95 ≤ 10s; webhook ACK p95 ≤ 500ms).
3. Prove **three-clock grace** cannot become permanent free access.
4. Prove **RADIUS attributes**, CoA-over-WG, and restore flows against lab MikroTik.
5. Gate each phase exit with automated + lab tests before production pilot.

---

## 2. Test pyramid

```
                    ┌─────────────────┐
                    │   E2E / Persona │  few, slow, staging+lab
                    │   CJ-1…CJ-5     │
                    └────────┬────────┘
                             │
              ┌──────────────┼──────────────┐
              │              │              │
     ┌────────▼────────┐ ┌───▼────┐ ┌───────▼────────┐
     │ Lab AAA         │ │Contract│ │ Integration    │
     │ FreeRADIUS +    │ │OpenAPI │ │ PG + outbox +  │
     │ MikroTik + WG   │ │+ mocks │ │ Paystack test  │
     └────────┬────────┘ └───┬────┘ └───────┬────────┘
              │              │              │
              └──────────────┼──────────────┘
                             │
                    ┌────────▼────────┐
                    │ Unit (majority) │
                    │ Go domain/sm    │
                    │ FE pure helpers │
                    └─────────────────┘
```

| Layer | Owner | Where runs | Typical tools |
| :--- | :--- | :--- | :--- |
| **Unit** | Dev (same PR) | CI every PR | Go `testing`, table-driven; Jest/Vitest for Next.js pure logic |
| **Integration** | Dev + QA | CI (PG service container); nightly broader | `testcontainers` / compose PG; httptest; outbox workers in-process |
| **Contract** | Backend + FE | CI after OpenAPI freeze (PR-29); earlier stub contracts | `schemathesis` / openapi-diff; generated TS client typecheck |
| **E2E (product UI)** | FE + QA | Staging + optional CI browser | Playwright against `wifi`/`app` → API (Paystack test mode) |
| **Lab AAA** | Network/AAA + QA | Lab rack / dedicated CI runner with hardware or VM NAS | FreeRADIUS, MikroTik CHR or physical, WG hub-agent, radclient/radtest |

**Rule:** Money, ledger, idempotency, and state machines are **unit-first**. Network enforcement is **lab-first**. UI E2E does not assert RADIUS SQL.

---

## 3. FR / NFR → test type mapping

| Requirement family | Unit | Integration | Contract | E2E | Lab AAA |
| :--- | :---: | :---: | :---: | :---: | :---: |
| **FR-AUTH-*** | ✓ JWT claims, RBAC matrix | ✓ login/refresh against PG | ✓ auth paths | ✓ admin login | — |
| **FR-FLT-*** | ✓ nas_identifier format | ✓ bootstrap materialize | ✓ bootstrap response shape | ✓ router CRUD UI | ✓ WG handshake, bootstrap import |
| **FR-PKG-*** | ✓ price min 5000 kobo | ✓ snapshot immutability | ✓ package CRUD | ✓ portal package list | — |
| **FR-PAY-*** | ✓ intent SM, clocks, HMAC | ✓ webhook + outbox TX | ✓ intents/webhooks | ✓ checkout poll | — |
| **FR-ENT-*** | ✓ status transitions | ✓ provision worker → rad* | — | ✓ restore UX | ✓ Access-Accept attrs, CoA |
| **FR-AGT-*** | ✓ atomic debit, hash codes | ✓ concurrent wallet stress | ✓ agent APIs | ✓ issue + redeem | ✓ redeem → Access-Accept |
| **FR-COM-*** | ✓ phone 234 normalize | ✓ Termii mock; notif log | — | smoke optional | — |
| **FR-FIN-*** | ✓ P&L math kobo | ✓ report queries | ✓ report paths | ✓ dashboard charts | — |
| **FR-UI-*** | — | — | — | ✓ portal/admin/agent | captive walled-garden smoke |
| **FR-NET-*** | ✓ attr map pure funcs | — | — | — | ✓ full RADIUS/PPPoE/socket |
| **NFR-SEC-*** | ✓ HMAC fail, KMS mock | ✓ rate limits, envelope | — | — | secret not in logs |
| **NFR-REL-*** | ✓ outbox claim states | ✓ idempotent redelivery | — | — | FR down closed failure |
| **NFR-OBS-*** | — | ✓ metrics emit (smoke) | — | — | — |

---

## 4. Critical test cases (must never regress)

Each case maps to PRD acceptance and HLD invariants. Mark **blocker** for phase exit.

### 4.1 Payment idempotency (FR-PAY-04, NFR-REL-02) — **blocker**

| ID | Case | Steps | Expected |
| :--- | :--- | :--- | :--- |
| TC-PAY-IDEM-01 | Same `charge.success` webhook twice | POST webhook twice with same Paystack transaction id / reference | One payment row; one entitlement grant; second insert no-op; both ACK 200 |
| TC-PAY-IDEM-02 | Concurrent webhooks | Parallel POSTs same body | Single payment; single outbox `provision` (or one done + one skip) |
| TC-PAY-IDEM-03 | Idempotency-Key on intent create | Two POSTs same key same body | One intent; same response |
| TC-PAY-IDEM-04 | Idempotency-Key conflict | Same key different body | 409; no second intent |
| TC-PAY-IDEM-05 | Replay after fulfilled | Webhook again post-fulfill | 200; no second RADIUS user; no second SMS storm (outbox dedupe) |

### 4.2 Double-debit wallet (FR-AGT-01, FR-AGT-02) — **blocker**

| ID | Case | Steps | Expected |
| :--- | :--- | :--- | :--- |
| TC-WLT-01 | Concurrent issue | Balance = batch cost; N parallel issue requests | Exactly one success; others `INSUFFICIENT_WALLET_BALANCE`; balance ≥ 0 |
| TC-WLT-02 | Ledger completeness | Issue batch | Append-only ledger row + balance update same TX; idempotency_key unique |
| TC-WLT-03 | Double submit issue UI | Same Idempotency-Key twice | One debit only |
| TC-WLT-04 | Top-up then debit race | Parallel top-up and debit | No negative; serializable or atomic `UPDATE … WHERE balance >=` |

### 4.3 Grace clocks (FR-PAY-06, FR-PAY-07, CJ-2) — **blocker Phase 2**

| ID | Case | Steps | Expected |
| :--- | :--- | :--- | :--- |
| TC-GRC-01 | Grace after intent only | Create bank intent → grant grace | `grace_access_until` ≈ now+5m; RADIUS Session-Timeout ≤ remaining grace |
| TC-GRC-02 | Grace without intent | Attempt grace APIs without intent | Rejected |
| TC-GRC-03 | Rate limit MAC | >3 grace grants / MAC / hour | 429; no extra RADIUS grant |
| TC-GRC-04 | Grace expire unpaid | Advance clock past grace | Outbox `revoke`; Access rejected or DM; intent still open until 1h |
| TC-GRC-05 | Paid during grace | Webhook while grace active | `upgrade` not second provision; CoA new timeout/rate; status paid path |
| TC-GRC-06 | Paid after grace, within late | Grace ended; pay within 7d | Fulfill still works; no permanent free access |
| TC-GRC-07 | Intent expiry | Unpaid past 1h | Intent expired; no grace re-grant without new intent |
| TC-GRC-08 | Clock independence | Set org policy JSON overrides | Policy values applied; defaults 300/3600/7d |

### 4.4 RADIUS attributes (FR-ENT-02, FR-NET-02) — **blocker Phase 1**

| ID | Case | Steps | Expected |
| :--- | :--- | :--- | :--- |
| TC-RAD-01 | Hotspot provision map | Package 30m, 2M/5M, 1GB, shared 1 | `Session-Timeout`, `Mikrotik-Rate-Limit`, Recv/Xmit limits, `Acct-Interim-Interval=120`, `Simultaneous-Use` |
| TC-RAD-02 | Username convention | Provision | `User-Name` = `e_<uuid>` lowercase; Cleartext-Password set |
| TC-RAD-03 | Globally unique | Two orgs | No username collision |
| TC-RAD-04 | NAS-Identifier required | Auth without known nas_id | Reject when `require_known_nas_id=true` |
| TC-RAD-05 | Absolute timeout offline | FR down mid-session | Session ends by local Session-Timeout |

### 4.5 CoA (FR-ENT-04, IF-WRK-COA) — **blocker Phase 2**

| ID | Case | Steps | Expected |
| :--- | :--- | :--- | :--- |
| TC-COA-01 | Grace → paid CoA | Active grace session + pay | CoA-Request over WG to `wg_coa_target_ip:1700`; updated Session-Timeout |
| TC-COA-02 | Revoke DM | Admin revoke / expiry | Disconnect-Request; user offline |
| TC-COA-03 | CoA with Acct-Session-Id | After Accounting-Start | Prefer Acct-Session-Id in packet |
| TC-COA-04 | Tunnel down CoA fail | WG peer offline | Outbox retry; RADIUS SQL already updated; session lag until re-auth or timeout |
| TC-COA-05 | No public CoA | Attempt CoA from public net | Not used; only hub-agent path |

### 4.6 Webhook HMAC failure (FR-PAY-03, NFR-SEC-03) — **blocker**

| ID | Case | Steps | Expected |
| :--- | :--- | :--- | :--- |
| TC-HMAC-01 | Bad signature | Valid pathToken, wrong HMAC | 401; no payment; no outbox |
| TC-HMAC-02 | Wrong pathToken | Unknown token | 404; no cross-tenant |
| TC-HMAC-03 | Valid path, other org secret | HMAC with org B secret on org A path | 401 |
| TC-HMAC-04 | Body mutation | Flip one byte after sign | 401 |
| TC-HMAC-05 | Timing | Constant-time compare | Unit/property: no early exit leak (code review + test) |

### 4.7 Restore (FR-ENT-05, CJ-1 restore) — **blocker Phase 2**

| ID | Case | Steps | Expected |
| :--- | :--- | :--- | :--- |
| TC-RST-01 | Token rebind | Paid user; new MAC; restore token | New session_binding; hotspot_login handoff; Access-Accept |
| TC-RST-02 | Token hashed | Inspect DB | No plaintext restore token at rest |
| TC-RST-03 | OTP optional | Phone OTP path if enabled | Wrong OTP rejects; rate limited |
| TC-RST-04 | Expired entitlement | Restore after end | Reject; no new free access |
| TC-RST-05 | Reveal once | Double hotspot_login reveal policy | Per HLD: second reveal blocked or regenerate path |

---

## 5. Paystack test mode approach

### 5.1 Principles

- **Never** use live secret keys in CI or developer laptops for automated suites.
- Each test org uses **Paystack test** `pk_test_*` / `sk_test_*` stored via credential API (encrypted).
- Webhooks in CI: **do not depend on Paystack delivering to localhost**. Prefer:
  1. **Signed fixture replays** — capture/generate `charge.success` bodies; sign with test secret; POST to handler.
  2. **Manual verify** path (FR-PAY-09) against Paystack test API in integration jobs that have network egress.
  3. Staging only: real Paystack test webhooks to `api.staging.syntropy.io`.

### 5.2 Environments

| Env | Paystack | Webhook delivery |
| :--- | :--- | :--- |
| Unit | Mock Paystack client | N/A |
| CI integration | Fixture HMAC + optional live test initialize | Local signed POST |
| Lab / staging | Org test keys BYOK | Paystack dashboard URL → staging API |
| Production | Org live keys | Production webhook URL only |

### 5.3 Card / USSD vs bank transfer

| Channel | Automated approach |
| :--- | :--- |
| Card/USSD success | Fixture `charge.success` + initialize mock returning reference |
| Card failure | Fixture `charge.failed` |
| Bank transfer / VA | Fixture initialize with VA fields; separate webhook for success after grace clock tests |
| Refund/dispute | Fixture events for PR-22 matrix |

### 5.4 Safety

- Assert Next.js never receives or stores `sk_*`.
- CI secret scan on logs for `sk_live`, `sk_test` dumps (allowlisted vault only).
- Test orgs isolated; path tokens random per org.

---

## 6. FreeRADIUS + MikroTik lab requirements

### 6.1 Minimum lab topology

```
[Dev/CI runner]
    │ HTTPS
    ▼
[Go API + Workers] ──PG── [PostgreSQL 16 + FR SQL]
    │                         ▲
    │ mTLS                    │ SQL
    ▼                         │
[WG hub + hub-agent]    [FreeRADIUS :1812/:1813]
    │ WG 51820                ▲ Auth/Acct UDP
    ▼                         │
[MikroTik CHR or hardware] ───┘
    Hotspot (+ PPPoE Phase 4)
```

### 6.2 Hardware / VM checklist

| Item | Spec | Notes |
| :--- | :--- | :--- |
| MikroTik | CHR (lab license) or hAP/RB with Hotspot + RADIUS incoming | Prefer one physical for CGNAT realism |
| FreeRADIUS | 3.x + SQL module → same PG as app | Catch-all client recipe HLD §9.4.1.1 |
| WireGuard hub | Linux VM; UDP 51820; hub-agent | CoA egress over WG |
| Lab client | Phone or VM WiFi client | MAC randomization test for restore |
| Optional second NAS | Second router/org | Multi-tenant isolation |

### 6.3 Lab procedures (link to runbook)

- Router onboard checklist → `docs/ops/2026-08-03-syntropy-runbook-skeleton.md`
- RADIUS test auth procedure (radtest + Hotspot form)
- CoA: force grace→paid with active session; verify DM on revoke

### 6.4 Lab env flags

| Flag | Purpose |
| :--- | :--- |
| `LAB_SINGLE_RADIUS_SECRET=1` | Single-router bench only — **forbidden multi-tenant prod** |
| `require_known_nas_id=true` | Staging/prod default |
| Clock inject / sweeper interval short | Grace tests without waiting 5m |

### 6.5 Lab exit criteria by phase

| Phase | Lab must pass |
| :--- | :--- |
| Phase 1 | CJ-1: pay (fixture or test) → Access-Accept correct attrs; Hotspot online |
| Phase 2 | CJ-2 grace/upgrade/revoke + CoA; restore; tunnel stale metric |
| Phase 3 | Voucher redeem → Access-Accept |
| Phase 4 | PPPoE auth + socket mode provision/kick |
| GA | ≥1k concurrent session capacity profile (auth p95 ≤ 200ms at FR per HLD) |

---

## 7. CI gates per phase

Gates are **merge-blocking** unless noted. Phase N includes all prior gates.

### Phase 0 (PR-01…05)

| Gate | Requirement |
| :--- | :--- |
| G0-1 | `go test ./...` unit + lint (`golangci-lint`) green |
| G0-2 | Next.js lint + typecheck |
| G0-3 | Migrations apply clean on empty PG |
| G0-4 | KMS envelope round-trip unit tests |
| G0-5 | Auth RBAC unit matrix for roles |
| G0-6 | No secrets in repo (gitleaks / trufflehog) |

### Phase 1 (PR-06…14)

| Gate | Requirement |
| :--- | :--- |
| G1-1 | All Phase 0 gates |
| G1-2 | Integration: webhook HMAC + idempotent payment + outbox claim |
| G1-3 | Integration: provision worker writes radcheck/radreply |
| G1-4 | Unit: package snapshot immutable; kobo int64 only |
| G1-5 | Lab or CI FR container: Access-Accept for provisioned user (radtest) |
| G1-6 | Staging demo CJ-1 green (manual sign-off) |

### Phase 2 (PR-15…23)

| Gate | Requirement |
| :--- | :--- |
| G2-1 | All Phase 1 gates |
| G2-2 | Unit+integration: three clocks + rate limits TC-GRC-* |
| G2-3 | CoA path unit (payload) + lab CoA ack (or simulated hub-agent) |
| G2-4 | Termii client mock + notification_logs |
| G2-5 | Restore TC-RST-* |
| G2-6 | MVP acceptance checklist (PRD §15) signed |

### Phase 3 (PR-24…26)

| Gate | Requirement |
| :--- | :--- |
| G3-1 | Wallet concurrent stress: 0 overdrafts / 10k simulated debits |
| G3-2 | Voucher redeem once under lock |
| G3-3 | Report query integration (revenue − expenses) |
| G3-4 | Agent E2E issue + print data smoke (BLE optional manual) |

### Phase 4 + GA (PR-27…30)

| Gate | Requirement |
| :--- | :--- |
| G4-1 | PPPoE lab auth |
| G4-2 | Socket mode lab provision |
| G4-3 | OpenAPI contract tests |
| G4-4 | Self-host compose smoke |
| G4-5 | Load: 100 concurrent portal checkouts staging |
| G4-6 | Security review sign-off |

---

## 8. Performance targets (from PRD SLIs)

| Metric | Target | Test method |
| :--- | :--- | :--- |
| Card/USSD: payment success → entitlement active | **p95 ≤ 10s** | Staging: webhook receive → RADIUS row + outbox done; synthetic timer |
| Webhook HTTP ACK latency | **p95 ≤ 500ms** | Load POST signed webhooks; measure to 2xx (no heavy work inline) |
| Grace unpaid abuse rate | **&lt; 0.5%** of grace grants unpaid after intent expiry | Production metric + lab abuse simulation |
| Double-grant / double-debit | **0** per 10k payments | Chaos replay + wallet stress |
| Agent wallet overdraft | **0** | Concurrent debit tests |
| Captive portal package list | **p95 ≤ 1.5s** | RUM + API benchmark per router slug |
| WG handshake stale alert | **&lt; 2 min** after loss | Lab: stop peer; alert fire |
| API availability (SaaS) | **99.5%** monthly | Uptime probes (ops) |
| Acct sync lag | **p95 ≤ 90s** | IF-WRK-ACCT poll 30s; metric |
| FR auth under load (Phase 2 exit) | **p95 ≤ 200ms** at ≥1k concurrent large-site profile | Lab capacity |
| Hub-agent CoA UDP | **3s** timeout; retries via outbox | Unit + lab |

**Non-goals for Phase 1–2 perf tests:** full multi-region HA, 802.1X, non-MikroTik NAS.

---

## 9. Test data & isolation

- Per-test org UUID; never share wallet/payment fixtures across parallel tests without unique keys.
- Money always **int64 kobo** in fixtures (e.g. `50000` = ₦500).
- RADIUS usernames only via provision path (`e_<uuid>`).
- Clock: injectable `time.Now` in Go for grace/expiry unit tests; sweeper interval configurable.

---

## 10. Tooling recommendations

| Area | Recommendation |
| :--- | :--- |
| Go unit/integration | `testing`, `testify`, pgx + migrate, optional testcontainers |
| HTTP | Chi router with `httptest` / golden JSON |
| FE | Vitest/Jest unit; Playwright E2E |
| Contracts | OpenAPI 3 from Go (PR-29); spectral lint |
| Load | k6 or vegeta for webhook ACK + portal list |
| AAA | `radtest` / `radclient`; optional `eapol_test` N/A |
| Secrets in CI | GitHub Actions OIDC + short-lived; no live sk in logs |

---

## 11. Definition of Done for tests

A feature/PR is **test-complete** when:

1. **Traceability:** FR/NFR IDs listed in PR description with test file paths.
2. **Pyramid fit:** Domain rules covered by unit tests; external I/O by integration/mocks; no “only E2E” for money.
3. **Critical cases:** Any touch of payments, wallet, grace, RADIUS, CoA, HMAC, or restore updates the matching TC-* suite and keeps it green.
4. **Idempotency:** Money-mutating paths have concurrent or double-delivery tests.
5. **No secrets:** Tests use fixtures/mocks; CI scrubbed.
6. **Phase gate:** Required G* gates for the PR’s phase are green.
7. **Lab:** Network-facing PRs include lab evidence (log snippet / checklist) or automated radtest in CI.
8. **Flakes:** No known-flaky merge; quarantine with issue link max 48h.
9. **Perf:** Changes on webhook or provision path include timing assertion or benchmark note vs SLI.
10. **Docs:** Runbook steps updated if ops procedure changes.

---

## 12. Traceability to journeys

| Journey | Primary TCs | Phase exit |
| :--- | :--- | :--- |
| CJ-1 Instant hotspot | TC-PAY-*, TC-RAD-*, HMAC | Phase 1 |
| CJ-2 Bank grace | TC-GRC-*, TC-COA-01 | Phase 2 |
| CJ-3 Agent voucher | TC-WLT-*, redeem once | Phase 3 |
| CJ-4 Router onboard | Lab bootstrap + auth | Phase 1 lab / Phase 4 socket |
| CJ-5 Owner monitoring | Reports + Telegram alert timing | Phase 2–3 |

---

## 13. Related documents

| Doc | Path |
| :--- | :--- |
| PRD | `docs/prd/2026-08-03-syntropy-prd.md` |
| HLD | `docs/design/2026-08-03-syntropy-hld-interface-spec.md` |
| Deployment | `docs/ops/2026-08-03-syntropy-deployment.md` |
| Runbook | `docs/ops/2026-08-03-syntropy-runbook-skeleton.md` |
| Implementation plan | `docs/implementation/2026-08-03-syntropy-implementation-plan.md` |

---

## Document history

| Version | Date | Notes |
| :--- | :--- | :--- |
| 1.0.0 | 2026-08-03 | Initial test strategy from PRD v1.0 + HLD v1.2 |

---

*End of Test Strategy — Syntropy v1.0.0*
