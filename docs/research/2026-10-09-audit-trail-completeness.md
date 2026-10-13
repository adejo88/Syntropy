# Audit Trail Completeness — Current State, Gap Inventory, and Target Design

- **Date:** 2026-10-09
- **Question:** The audit trail is incomplete. The owner wants it to capture **every action in the system** — including failed voucher redemption attempts — with actor, time, and resource. What does it capture today, what is missing, what do the standards require, and what design closes the gap?
- **Companion docs:** `docs/design/2026-08-03-syntropy-data-model.md` (intended `audit_logs` schema), `docs/design/2026-08-03-syntropy-security-design.md` (retention 2y, "tamper-evident append-only preferred"), `docs/research/2026-10-08-radius-aaa-accounting.md` (radacct/radpostauth), `docs/adr/0005-money-kobo-outbox.md`.

---

## 0. Headline finding

Syntropy has a single org-scoped `audit_logs` table with **23 distinct action strings written today, almost exclusively on the success path of admin-side operations**. Against the goal of "every action, actor, time, resource":

1. **Failed voucher redemption attempts — the owner's explicit ask — write nothing.** Every failure branch of `RedeemVoucher` (invalid code, already used, expired, wrong router, MAC-bound to another device, throttled, bad input) returns 4xx with no audit row, and the rate-limit counters are in-memory only (`services/api/internal/agents/redeem_limit.go:31-32`), so they vanish on restart. There is currently nothing to examine when a customer disputes "the code didn't work."
2. **The `ip` column has never been written by any code path** — the schema supports it, the read path selects it, the admin UI renders "Not recorded" for every row. No request ID, user-agent, or outcome column exists either.
3. **Whole domains are unaudited**: authentication (login success/failure, refresh, logout, org switch), the entire payments pipeline (webhooks, refunds/disputes, intents, manual verify, auto-renewal debits, customer wallet top-ups), voucher **issuance** (batches of up to 500 codes + agent wallet debit leave no record), and most destructive admin operations (router delete, voucher void, customer erase, device revoke, package delete).
4. **The admin UI claims immutability the database does not enforce**: no hash chain, no append-only grants, and `audit_logs.org_id` is `ON DELETE CASCADE` (`000001_phase0_core.up.sql:64`) — deleting an org destroys its entire audit history.

The good news: the foundations are right (org-scoped table, actor-type taxonomy incl. `device`, one failure-audit precedent in `router.enroll.rejected`, and `radpostauth` already records every RADIUS accept/reject). This is an expansion and hardening exercise, not a rebuild.

---

## 1. Current state

### 1.1 Storage model — `audit_logs`

Created in `services/api/migrations/000001_phase0_core.up.sql:62-78`; actor types widened to include `device` in `000043_audit_actor_device.up.sql:5-8` (for router enrollment); agent FK added in `000004_phase3_agents.up.sql:23-33`.

| Column | State |
|---|---|
| `org_id` | NOT NULL, FK **CASCADE** — org deletion wipes the trail |
| `actor_user_id` | populated on most admin actions |
| `actor_agent_id` | FK exists, **never populated by any writer** |
| `actor_type` | `user` / `agent` / `system` / `device` — but `device` has no actor column (router UUID sits in `entity_id`/metadata) |
| `action` | free-form text, no controlled vocabulary |
| `entity_type`, `entity_id` | used inconsistently |
| `metadata` | JSONB; masked MAC + router_slug on `voucher.redeem` only |
| `ip` | **exists, never written** |
| `created_at` | timestamptz |

**Missing entirely**: outcome (success/failure/denied + reason), request/correlation ID, user-agent, before/after values. The API mints a request ID per request (`internal/platform/middleware/requestid.go`, logged in `accesslog.go:20`) but never persists it — audit rows cannot be correlated to access logs.

**Retention**: no code ever deletes from `audit_logs` (no purge, no rollover — grows forever), except the org-cascade. Separately, the 6-hourly privacy sweep nulls `radacct.callingstationid` and `session_bindings.mac_address` older than 90 days (`internal/privacy/retention.go:13-46`), which degrades device-attribution evidence for disputes while audit rows only ever held the OUI-masked MAC.

### 1.2 Write path

**There is no audit helper, middleware, or outbox fan-in.** Every service hand-writes `INSERT INTO audit_logs` inline, with three inconsistent styles:

- **Inside the business transaction** (audit failure aborts the op, or error swallowed with `_, _ =`): org.create, member.invite, entitlement.\*, session.kick, router.enroll, router.network_config.apply, router.bootstrap.
- **Outside the transaction** (audit row can diverge from the audited change): org.update, all three credential updates, activation_code.mint/void/redeem, router.enroll.rejected, platform_admin.setup, privacy.erase.
- **Best-effort via SAVEPOINT** (`auditRedeem`, `internal/agents/service.go:742-766`): an audit failure silently drops the row so guest redemption never fails.

One comment/code contradiction: `agents/service.go:248-251` says wallet.topup audit is "best-effort … do not fail money path" but the code returns the error and fails the transaction.

### 1.3 What is audited today — all 23 actions

org.create, org.update, member.invite, privacy.erase (actor lost — see §2.1 #8), paystack_credentials.update, comms_credentials.update, payment_provider.update, wallet.topup, voucher.redeem (success first + subsequent consumes only), activation_code.mint/void/redeem (success only), entitlement.extend/revoke/regenerate_credentials/manual_grant/compensate, session.kick, router.bootstrap, router.network_config.apply, router.enroll, router.enroll.rejected (the only failure-path audit in the system), platform_admin.setup.

### 1.4 Read path

- API: `GET /v1/orgs/me/audit-logs` (`internal/audit/handler.go:24-92`). **`limit` only** (default 50, cap 200) — no date range, action/actor/entity filters, or cursor pagination; anything older than the newest 200 rows is unreachable through the product. Any org member (owner/admin/cashier/viewer) can read everything — the cashier role check at `handler.go:31-33` is dead code.
- Admin UI: `apps/web/src/app/(admin)/admin/audit/page.tsx` — filters are client-side over the fetched window only; claims "Immutable record… append-only and cannot be edited" (`page.tsx:481`) which the DB does not enforce.

### 1.5 Adjacent trails (not `audit_logs`)

- `radpostauth` — every RADIUS Access-Accept/Reject with username/reply/date (`deploy/radius/raddb/mods-available/sql:58-70`; passwords blanked by `000036`). Good brute-force trail, but only surfaced as a 24-hour aggregate counter (`internal/radiusops/service.go:212-223`).
- `radacct` — RADIUS accounting start/interim/stop; reconciled by `internal/acctsync` from the outbox worker.
- Financial ledgers (`wallet_ledger`, `payment_intents`, `payments`) — money trail per ADR-0005, but no actor attribution and not shown in the audit UI.
- Outbox (`internal/outbox/worker.go`) — the event queue driving provision/CoA/SMS/fulfilment; **the worker itself writes no audit rows**, so all system side effects are invisible.

---

## 2. Gap inventory

### 2.1 Ranked gaps

1. **Failed voucher redemptions invisible** — all failure branches of `RedeemVoucher`/`resumeRedeemed` unaudited (`agents/service.go:592-594, 617-619, 921, 938-949, 963`; error mapping at `agents/handler.go:414-431`); throttled attempts (429) unaudited with in-memory-only counters; silent resume paths commit without any audit row even on success.
2. **Source attribution missing** — `ip` never written; no request-ID/user-agent/outcome columns; request IDs not persisted.
3. **No outcome model, no failure auditing anywhere** — failed login, failed webhook HMAC, failed payment verification, denied entitlement ops: none recorded (sole exception: `router.enroll.rejected`).
4. **Commerce domain unaudited** — `internal/payments` contains zero audit writes: webhook paid events, refunds/disputes (`RevokeByReference`, `payments/service.go:1143-1200`), intent create/confirm, manual verify, wallet auto-renewal debits (`retention/retention.go:101-261`), customer wallet top-ups (`retention.go:298-343`); plus expenses (`internal/reports`) and customer export/erase (`customers/service.go:289-322`).
5. **Destructive admin ops unaudited** — DeleteRouter (`fleet/service.go:1232`), PatchRouter incl. disable (`setup.go:175`), VoidVoucher (`voucher_ops.go:157`), VoidExpense, customer Erase, device Revoke (`devices.go:228`), package delete, payment-provider enable/disable patch (`main.go:459`).
6. **Auth entirely unaudited** — member login success/failure, agent (cashier) phone+PIN login, token refresh/rotation, logout, org switch (`internal/auth/service.go`, `agents/service.go:152-196`). No password-change surface exists at all.
7. **Voucher issuance unaudited** — `issueBatch` (up to 500 codes + agent wallet debit, `agents/service.go:277-438`) and `IssueSpecial` (operator-chosen codes, `voucher_ops.go:54-154`) write nothing; `InsertPaidVoucher` (webhook fulfilment) writes nothing. Inventory can appear with no record of who created it.
8. **Actor-model gaps** — `actor_agent_id` never populated; no `actor_device_id` column (000043 only widened the CHECK); `privacy.erase` writes `actor_type='user'` with NULL actor despite `c.UserID` being available at the call site; platform actions bucketed into an admin's org because `org_id` is NOT NULL.
9. **Integrity/retention risks** — org CASCADE deletion destroys the trail; no tamper-evidence (no hash chain, no append-only REVOKEs — `000029_app_permissions_all_tables` grants the app broad DML); UI claims immutability it doesn't have; 90-day MAC scrub weakens dispute evidence; no archival/rollover.
10. **Read side** — limit≤200 with no filters makes history unreachable; all-member visibility incl. credential/privacy events; sensitive reads unaudited (voucher code reveal, customer export, audit-log reads themselves — "who saw the plaintext code" is unanswerable).
11. **Write reliability** — in-tx vs out-of-tx inconsistency; `auditRedeem` can silently drop rows; no async/outbox path for audit; background actors (outbox worker, retention/acctsync/privacy/fleet sweeps, hub-agent WireGuard/CoA mutations) write nothing.

### 2.2 Action-surface matrix (condensed)

| Surface | Audited | Not audited |
|---|---|---|
| **Portal (public)** | redeem success only | redeem all failures + throttles, intent create/confirm/recover, grace grant, restore + restore/rotate (rotates a live credential!), hotspot_login & PPPoE credential emission, package/payment-method reads |
| **Auth** | — | member login ± , agent login ±, refresh ±, logout, org switch |
| **Vouchers** | redeem success | batch issuance (≤500), special issuance, void, paid-voucher creation, code reveal (read) |
| **Payments** | — | webhooks (Paystack/Monnify/OPay/Telegram; incl. HMAC-failure), refunds/disputes, manual verify, auto-renew debits, customer top-ups |
| **Fleet/routers** | bootstrap, network-config.apply, enroll ± reject | router create/patch/delete, sites/branding/media, devices register/revoke, access points + bypass, telemetry, hardening script, reboot script |
| **Plans/customers** | — | package CRUD, customer CRUD/export/erase, expenses create/void |
| **Entitlements/sessions** | grant/revoke/extend/regenerate/compensate, kick | grace expiry sweep, hard-stop CoA sweep, acctsync force-closes |
| **Org/team/credentials** | create, update, invite, 3 credential PUTs | payment-provider enable toggle, org switch |
| **Platform/system** | activation mint/void/redeem(success), platform_admin.setup | activation validate probe + redeem failures, outbox worker + dead-letters, retention sweeps, privacy MAC-nulling, hub-agent mutations |

---

## 3. What the standards require

The goal "every action, actor, time, resource" maps directly onto external requirements. Summary (full citations in §6):

- **PCI DSS v4 Req 10** (applies to the payment flow): log events **individually**; capture **all invalid logical access attempts** (10.2.1.4 — the failed-redemption/failed-login mandate), **all actions by administrative users** (10.2.1.2), and per-event **success or failure indication**, user, timestamp, source, affected resource (10.2.2); protect logs from modification, back up to hard-to-modify media (10.3); **retain ≥12 months, 3 months hot** (10.5.1); sync clocks to UTC via designated time servers (10.6); **detect and alert on failure of the audit-logging mechanism itself** (10.7.2).
- **NIST SP 800-53 AU family**: AU-2 define the logged event set; AU-3 record content = type, time, place, source, **outcome**, identity of involved subjects/objects; AU-8 UTC timestamps; AU-9 protect audit info/tools; AU-10 non-repudiation (signatures); AU-11 retention sufficient for investigations.
- **ISO/IEC 27001:2022**: 8.15 produce/store/protect/analyse logs of "activities, exceptions, faults"; 8.16 monitoring for anomalies; 8.17 clock synchronization.
- **OWASP ASVS L2** (the level this product should hold): 7.1.3 log successful **and failed** authentication, access-control failures, input-validation failures; 7.2.1/7.2.2 all authorization decisions incl. every failed decision; 7.1.4 enough detail to reconstruct a timeline; 7.3.4 UTC-only; 7.1.1 **never log credentials** — voucher codes must be masked or HMAC'd, not stored plaintext.
- **SOC 2 CC7.2** — auditors expect evidence of failed/unauthorized access attempts and configuration-change detection.
- **Nigeria NDPA 2023** (primary market): s.39 security measures; s.40 notify NDPC **within 72 hours** of a breach — impossible to investigate or notify on that clock without complete logs; annual compliance-audit returns (DPCO, due 31 March) consume the same evidence. GDPR Art. 5(2)/30/32 impose the same accountability if EU data subjects ever appear.
- **RFC 2866**: RADIUS accounting (Start/Interim/Stop) is already the session trail; auth Accept/Reject is *not* accounting traffic and must be logged by the RADIUS server — which `radpostauth` already does. The gap is surfacing it, not capturing it.

**Implementation guidance the standards imply** (general practice, traced in §6): the **rollback trap** — a failed attempt audited inside the business transaction is silently deleted by the rollback, yet failures are exactly what must survive; write security rejections on a **separate connection/transaction** committed independently, and committed state changes via the **transactional outbox** already present in this codebase. Append-only enforcement (REVOKE UPDATE/DELETE, triggers) + **hash chaining** gives tamper-*evidence* (detection, not prevention) and should pair with a separate storage principal. Sensitive values (voucher codes, tokens, passwords, PAN-equivalents) never logged raw — mask or HMAC.

---

## 4. Target design

### 4.1 Event record (schema evolution)

Add columns (new migration, backfill not needed — history stays as-is):

```sql
ALTER TABLE audit_logs
    ADD COLUMN outcome       TEXT NOT NULL DEFAULT 'success'
        CHECK (outcome IN ('success', 'failure', 'denied')),
    ADD COLUMN reason        TEXT,            -- machine-readable failure reason (VOUCHER_NOT_FOUND, ...)
    ADD COLUMN request_id    TEXT,            -- correlate with access logs
    ADD COLUMN user_agent    TEXT,
    ADD COLUMN actor_device_id UUID,          -- real device/router actor FK (finish what 000043 started)
    ADD COLUMN prev_hash     TEXT,
    ADD COLUMN row_hash      TEXT;            -- tamper-evidence chain
-- stop the org cascade from destroying history:
-- drop the ON DELETE CASCADE, decide retention policy explicitly.
```

`ip` already exists — start populating it (from `RealIP` middleware context, which every request already carries).

### 4.2 Controlled event catalog

Define a `domain.verb` vocabulary (the 23 existing strings already follow it) and an enumerated catalog so coverage is reviewable. Minimum set to close the ranked gaps:

- **Vouchers**: `voucher.batch_issue`, `voucher.special_issue`, `voucher.void`, `voucher.redeem` (+ `outcome`, `reason` on every failure: `invalid_code`, `already_used`, `expired`, `wrong_router`, `mac_mismatch`, `throttled`, `bad_input`), `voucher.paid_create` (webhook fulfilment), `voucher.code_reveal` (sensitive read).
- **Auth**: `auth.login` ±, `auth.agent_login` ±, `auth.refresh` ±, `auth.logout`, `auth.org_switch`.
- **Payments**: `payment.webhook` (event type + signature-verification outcome incl. failures), `payment.intent.create/confirm`, `payment.refund`, `payment.dispute`, `payment.manual_verify`, `wallet.auto_renew` (debit), `wallet.customer_topup`.
- **Fleet**: `router.create/patch/delete`, `site.create/branding/media`, `device.register/revoke`, `access_point.*`, `telemetry.ingest` (sampled), `router.credentials_emit` (hotspot/PPPoE).
- **Plans/customers**: `package.create/patch/delete`, `customer.create/patch/export/erase`, `expense.create/void`.
- **System**: `outbox.dead_letter`, `sweep.grace_expired`, `sweep.entitlement_hard_stop`, `sweep.acct_close_stale`, `privacy.mac_scrub`, `compensation.*` (exists), `audit.mechanism_failure` (per PCI 10.7.2 — alert when audit writes fail).
- **Sensitive reads** (decide scope): audit-log reads themselves, customer export, code reveal.

Masking rule per ASVS 7.1.1: voucher codes in metadata as last-4 + HMAC-SHA256(code, server-key) — deterministic HMAC lets you correlate repeated attempts on the same code without storing the secret.

### 4.3 Capture architecture

1. **One audit package** (`internal/auditlog`) with `Record(ctx, Event{...})` — replaces the 23 hand-rolled INSERTs; pulls request ID, IP, user-agent, actor from the request context that middleware already populates.
2. **Two write paths, explicitly chosen**:
   - **Failures/denials** (redeem reject, login fail, HMAC fail, authz deny): written on a **separate connection, independent transaction**, so business rollback can never delete the evidence. This is the fix for the rollback trap.
   - **Committed state changes**: audit row written **in the same transaction** as the change (or via the existing outbox) so success can't go unrecorded.
3. **Middleware baseline**: keep request-ID/access-log middleware; add audit emission at the middleware layer only for cross-cutting events (authn failures, 401/403s) — domain outcomes still need service-layer calls because middleware can't know *why* a redeem failed.
4. **Alerting on audit failure** (PCI 10.7.2): failed audit writes surface as slog ERROR + a counter + (ideally) notification, never a bare `_, _ =`.

### 4.4 Integrity & retention

- `REVOKE UPDATE, DELETE ON audit_logs` from the app role; append-only triggers as defense in depth (the app role today has broad DML via `000029`).
- Hash chain `row_hash = sha256(prev_hash || canonical_row)`; periodic verification job; document that this is tamper-evidence, not prevention.
- Remove/replace the `org_id ON DELETE CASCADE` — org teardown should detach/archive the trail, not destroy it.
- Retention: adopt PCI floor (≥12 months, 3 hot) as the product minimum even where PCI doesn't strictly apply; archival/rollover to cheap storage after the hot window. Reconcile the 90-day MAC scrub with dispute needs (keep the HMAC of the MAC, as with codes).
- Keep `radpostauth`/`radacct` as authoritative RADIUS trails; expose reject detail (not just the 24h counter) in the audit surface, correlated by `Acct-Session-Id`/username.

### 4.5 Read side

- API: cursor pagination + filters (date range, action, actor, entity, outcome); the current `limit≤200` makes history unreachable.
- RBAC: restrict to owner/admin (+ platform admin); the viewer/cashier full-access path is a finding in itself.
- Surface failures as first-class (outcome filter is the fraud/brute-force investigation tool the owner is asking for).

---

## 5. Remediation plan (phased)

> **Implementation status — P0 shipped 2026-10-09** (same day as this note):
> migration `000046_audit_outcome_source` (outcome/reason/request_id/user_agent columns, `org_id` made nullable for platform-scope events, org+outcome index); new `internal/auditlog` package (in-tx `Record` + detached `RecordStandalone` for failures, ctx-carried IP/UA/request-ID via new `middleware.Source`); all voucher redeem failure paths + throttle denials + silent resume paths audited (`voucher.redeem` with reason codes, masked code hint, device actor); voucher issuance audited (`voucher.batch_issue` in-tx, `voucher.special_issue`, `voucher.void`, `voucher.paid_create`); auth audited (`auth.login` ± incl. throttle, `auth.agent_login` ± incl. PIN-lock, `auth.refresh` failures, `auth.logout`, `auth.org_switch` ± incl. cross-tenant denial); audit read API gained `outcome`/`action` filters and returns the new columns; admin UI gained an outcome filter, outcome badges with reasons, and request-ID/user-agent in the detail sheet; OpenAPI spec updated. Claims-context key moved from middleware into `auth` (kills an import cycle). P1–P3 below remain open.
>
> **Implementation status — P1 shipped 2026-10-09**: webhooks (`payment.webhook` incl. `WEBHOOK_SIGNATURE_INVALID` / `WEBHOOK_TOKEN_UNKNOWN` denials and enqueue/revoke failures, `comms.telegram_webhook`); refunds/disputes (`payment.refund`/`payment.dispute` in-tx with `RevokeByReference`, reference-not-found failures); `payment.manual_verify` ± (actor-attributed); `wallet.auto_renew` in-tx with the debit + `WALLET_INSUFFICIENT` failures; `wallet.customer_topup` in-tx; fleet `router.create/patch/delete` (force-cascade recorded; delete keeps name/slug as the only surviving record), `device.register` (now also populates `devices.created_by_user_id`, previously hardcoded NULL) and `device.revoke` in-tx; `customer.export` (PII-read) and `customer.erase` (NDPR); `package.create/patch/delete`; `payment_provider.update` enable/disable toggle. UI action families/icons/tones extended for all new actions. P2–P3 remain open.
>
> **Implementation status — P2+P3 shipped 2026-10-09** (migration `000047_audit_integrity`, validated end-to-end against a real Postgres 16: chain build/backfill, tamper + deletion detection, append-only gate, non-prefix archival, post-archive chaining):
> - **Tamper evidence**: `audit_logs` carries `prev_hash`/`row_hash` (SHA-256 over a canonical payload shared by trigger/backfill/verifier) and a monotonic `seq` that defines chain order (immune to `created_at` ties). A BEFORE INSERT trigger appends under an advisory lock, chaining from the global tail across live ∪ archive. `audit_chain_verify()` walks the whole chain; the outbox worker runs it every 6h and records `audit.chain_verify` (platform-scope; `AUDIT_CHAIN_BROKEN` on failure + ERROR log) — the verification row doubles as PCI-style proof the control operates.
> - **Append-only**: BEFORE UPDATE/DELETE trigger blocks mutation unless `audit.allow_mutation=on` is set transaction-locally; UPDATE also revoked from `syntropy_app` at the GRANT level (DELETE kept for archival, gated by the trigger). Org FK switched to ON DELETE SET NULL — deleting an org now detaches its audit history instead of destroying it.
> - **Retention/archival**: daily `ArchiveCold` moves rows older than 90 days into trigger-free, FK-free `audit_logs_archive` (PCI 10.5.1's 3-months-hot floor; archive keeps the rest queryable, chain intact across the union).
> - **Actor fixes**: `actor_device_id` FK added and populated by enrollment (enroll.go migrated to `auditlog`); `privacy.erase` now records the acting member; `platform_admin.setup` writes platform-scope (org NULL) instead of bucketing into an admin's org.
> - **Read side**: owner/admin RBAC (cashier/viewer get 403 — PCI 10.2.1.3 need-to-know), cursor pagination (`next_cursor`), `from`/`to`/`actor_user_id` filters joining the P0 `outcome`/`action` filters. `voucher.code_reveal` audits the admin print-batch endpoint that decrypts unused codes.
> - **System actors**: `outbox.dead_letter` (bulk 25-attempt sweep + per-event retry exhaustion + malformed payloads), `sweep.entitlement_hard_stop`, `sweep.grace_expired`.
> - **Alerting**: `metrics.AuditWriteFails` counter incremented on any audit INSERT failure (PCI 10.7.2).
> - **Evidence vs privacy**: the 90-day identifier scrub now stores `hmac(mac, server-key)` in `radacct.callingstationid_hmac` before nulling the address (key in `audit_evidence_keys`, generated on demand); NDPR erasure clears the HMAC too. Deliberately not done: hub-agent DB auditing (that service has no database access — its actions are commanded and now audited at the outbox layer) and telemetry-ingest rows (pure volume, no security decision — OWASP noise guidance).

- **P0 — the owner's ask + attribution**: audit package with outcome/reason/request_id/ip/user_agent; instrument all `RedeemVoucher` + resume failure paths (separate-tx writes); voucher issuance (batch/special/void/paid-create); auth login ± / refresh / logout; populate `ip`. Admin UI: outcome column + failure filter.
- **P1 — money & destructive ops**: payments (webhooks incl. HMAC failure, refunds/disputes, manual verify, auto-renew, customer top-up); router create/patch/delete; customer export/erase; device revoke; package delete; payment-provider toggle.
- **P2 — integrity & plumbing**: hash chain + REVOKEs + cascade removal; actor fixes (`actor_agent_id`, `actor_device_id`, privacy.erase actor, platform-org bucketing); read API filters + cursor + RBAC; sensitive-read auditing.
- **P3 — system actors & hygiene**: outbox worker/dead-letters, sweeps, hub-agent mutations, telemetry sampling; audit-mechanism-failure alerting; retention/archival policy; reconcile MAC scrub with evidence needs.

---

## 6. Sources

**Codebase** (primary, verified 2026-10-09): `services/api/migrations/000001_phase0_core.up.sql:62-78`, `000004_phase3_agents.up.sql:23-33`, `000043_audit_actor_device.up.sql`, `000036_aaa_radpostauth_purge_password.up.sql`; `internal/agents/service.go` (redeem paths 571-985, `auditRedeem` 742-766, `issueBatch` 277-438, `maskMAC` 770-779), `agents/handler.go:414-431`, `agents/redeem_limit.go:31-60`; `internal/audit/handler.go:24-92`; `internal/auth/service.go`; `internal/payments/service.go:809-1200`; `internal/retention/retention.go:101-343`; `internal/privacy/retention.go:13-70`; `internal/outbox/worker.go:135-330`; `internal/fleet/*` (service.go:1232,1329,1761; setup.go:175,547; enroll.go:417-551; devices.go:59,228; access_points.go); `internal/credentials/service.go:89-503`; `internal/orgs/service.go:145-286`; `internal/entitlements/service.go`; `internal/compensation/service.go:397`; `internal/customers/service.go:289-322`; `internal/packages`, `internal/reports` (no audit refs); `cmd/api/main.go:211-548` (routes); `deploy/radius/raddb/mods-available/sql:58-70`; `apps/web/src/app/(admin)/admin/audit/page.tsx:182-528`; design intent `docs/design/2026-08-03-syntropy-data-model.md:189-207`, `docs/design/2026-08-03-syntropy-security-design.md:76,416`.

**Standards** (external, from the standards research run):
- PCI DSS v4.0.1 Req 10 — [PCI SSC library](https://www.pcisecuritystandards.org/document_library/), [v4.0.1 text](https://www.middlebury.edu/sites/default/files/2025-01/PCI-DSS-v4_0_1.pdf), [defined-approach reproduction](https://learn.microsoft.com/en-us/entra/standards/pci-requirement-10)
- NIST SP 800-53 Rev 5 AU family — [AU controls](https://csf.tools/reference/nist-sp-800-53/r5/au/), [official OSCAL PDF](https://csrc.nist.gov/CSRC/media/Projects/risk-management/800-53%20Downloads/800-53r5/SP_800-53_v5_1-derived-OSCAL.pdf); NIST SP 800-92 — [CSRC](https://csrc.nist.gov/pubs/sp/800/92/final)
- ISO/IEC 27001:2022 A.8.15/8.16/8.17 — control wording per ISO/IEC 27002:2022 as reproduced by [Advisera](https://advisera.com/iso27001/technological-controls), [ISMS.online](https://www.isms.online/iso-27001/annex-a-2022/8-15-logging-2022)
- OWASP — [Logging Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html), [ASVS 7.1/7.2](https://github.com/OWASP/ASVS/blob/master/4.0/en/0x15-V7-Error-Logging.md), [Authentication CS](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html)
- SOC 2 CC7.2 — TSC wording as reproduced by [ISMS.online](https://www.isms.online/soc-2/controls/system-operations-cc7-2-explained)
- Nigeria NDPA 2023 — [Act PDF](https://placng.org/i/wp-content/uploads/2023/06/Nigeria-Data-Protection-Act-2023.pdf) (s.39/40 numbers per concordant secondary sources; verify against the Act before compliance filings); GDPR [Art. 5](https://gdpr-info.eu/art-5-gdpr)/[30](https://gdpr-info.eu/art-30-gdpr)/[32](https://gdpr-info.eu/art-32-gdpr)
- RADIUS — [RFC 2866](https://www.rfc-editor.org/rfc/rfc2866)
- Patterns — [transactional outbox](https://microservices.io/patterns/data/transactional-outbox.html), [tamper-evident audit log in Postgres (AWS)](https://builder.aws.com/post/3FLru7foFsKbzAKBj3dmj8FU6R8_p/building-a-tamper-evident-audit-log-in-postgres), [pgAudit](https://www.pgaudit.org/)
