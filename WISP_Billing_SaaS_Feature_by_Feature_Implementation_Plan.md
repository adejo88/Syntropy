# Syntropy Feature-by-Feature Implementation Plan

> **Target specification:** `WISP_Billing_SaaS_Master_System_Specification_Go_Revised.md`  
> **Planning date:** 29 November 2026  
> **Delivery rule:** complete and verify one vertical feature before starting the next  
> **Initial target:** Initial Commercial Release (ICR), specification Sections 2.3, 36, 37, and 38  
> **Repository assessment:** static inspection of current code, migrations, tests, deployment, and documentation; no test, build, migration, payment, router, or production operation was executed for this plan

## 1. Executive summary

Syntropy is not a greenfield project. It already contains a Go/Chi API and worker, PostgreSQL with 79 migrations, RLS, JWT/TOTP authentication, WireGuard enrollment, structured RouterOS operations, FreeRADIUS, three payment adapters, voucher and wallet flows, an immutable double-entry subledger, customer accounts, platform administration, a large Next.js application, a Flutter operations client, and CI.

The ICR gap is primarily **conformance, evidence, and lifecycle completeness**, not basic feature presence:

- Local RouterOS socket provisioning is still a lab stub (`services/api/internal/socket/adapter.go:19-51`), while ICR requires a real local hotspot mode.
- The current public FreeRADIUS wildcard client and published UDP ports conflict with the target transport/NAS policy (`deploy/radius/raddb/clients.conf:20-33`, `deploy/compose/docker-compose.yml:324-342`).
- Onboarding creates an active organization directly and finishes synchronously; it lacks verified registration and a durable provisioning saga (`services/api/internal/onboard/service.go:166-245`).
- The current model combines commercial service, access entitlement, network binding, and credential state in `entitlements`; subscriber invoices, allocations, and first-class provisioning observations are absent.
- Existing payment and ledger primitives are strong and should be retained. They include provider verification, durable webhook evidence, idempotent payment creation, outbox provisioning, and balanced immutable journals (`services/api/internal/payments/service.go:876-949`, `services/api/migrations/000048_accounting_journal.up.sql`, `services/api/migrations/000049_accounting_commerce.up.sql`).
- Tenant isolation exists, but session-level GUCs, a broadly privileged `BYPASSRLS` worker, non-FORCE policies, and incomplete composite invariants do not meet the target defense profile (`services/api/internal/platform/db/db.go:13-68`, `services/api/migrations/000058_rls.up.sql`, `deploy/compose/pg-sync-roles.sh:45-100`).
- Current capabilities exceed ICR scope: Monnify/OPay, RADIUS/PPPoE, customer/agent wallets, data quotas, and advanced AP features. They must be feature-gated, not deleted or represented as ICR-complete.
- UI coverage is broad, but pages are not proof of compliance. For example, plan caps have backend enforcement but a known count-then-insert race (`services/api/internal/platformbilling/gate.go:85-108`); the plan UI also describes caps as display-only (`apps/web/src/app/(platform)/platform/plans/page.tsx:57-69`).

The recommended path is therefore **hardening and vertical completion**, preserving the current Go/Next.js/PostgreSQL/WireGuard implementation. Do not introduce Authula, Ent, sqlc, Atlas, Asynq, or a new frontend stack merely because they are candidates in the specification. Their POCs remain separate decisions.

## 2. Assessment method and status meanings

Evidence came from current source files, route registration, migrations, tests, deployment files, and SDLC documents. No claim in this plan means “production verified.”

- **Implemented:** substantive implementation and tests exist, but production behavior was not executed during this assessment.
- **Partial:** useful implementation exists but misses target semantics, security, lifecycle, or verification.
- **Missing:** no first-class implementation was found for the target capability.
- **Uncertain:** implementation exists, but only device/provider execution can determine whether it works.

The working tree already contains modified and untracked project files. Implementation must integrate that work without resets, checkouts, cleanups, or unsolicited rewrites. This plan creates no changes outside `WISP_Billing_SaaS_Feature_by_Feature_Implementation_Plan.md`.

## 3. Current-capability inventory

| Area | Status | Evidence and gap |
|---|---|---|
| Go application architecture | Implemented baseline | Go/Chi/pgx API and worker are wired in `services/api/cmd/api/main.go` and `services/api/cmd/worker/main.go`. Keep them. `services/api/README.md:3` still describes workers as stubs and needs updating as features land. |
| Web and mobile clients | Partial | Next.js has operator, platform, portal, voucher, finance, and settings applications under `apps/web/src/app` and `apps/web/src/components`. Flutter exists under `apps/pulse/lib`. ICR needs explicit state/scope correctness, not more screens. |
| CI and tests | Partial | `.github/workflows/ci.yml` runs Go, hub-agent, web, compose, and RADIUS checks. Many integration tests exist. No current run was performed here; browser E2E, full failure matrix, PITR, and target load evidence are missing. |
| Identity and MFA | Partial | JWT refresh rotation, live-user/platform-role checks, and TOTP exist (`services/api/internal/auth/service.go`, `services/api/internal/auth/totp.go`). Only owner/admin/cashier/viewer tenant roles exist (`services/api/internal/auth/roles.go`). Privileged MFA and step-up are not uniformly enforced. Authula is not adopted. |
| Registration/provisioning | Partial | `services/api/internal/onboard/service.go:166-245` creates the organization and synchronously completes DB/network-profile setup. Activation-code and console-created tenant paths exist. Mandatory email verification, terms evidence, and a durable retryable saga are missing. |
| Tenant authorization | Partial | JWT org resolution and RLS exist. Four roles are insufficient for the target permission/location matrix; support grants, sensitive-action permissions, and scoped jobs need completion. |
| PostgreSQL RLS and roles | Partial/high risk | `services/api/internal/platform/db/db.go` sets and clears GUCs per pooled acquisition. `services/api/migrations/000058_rls.up.sql` enables but does not FORCE RLS and exempts AAA tables. `syntropy_worker` is BYPASSRLS with broad grants. Composite tenant relationships and constrained worker policies are incomplete. |
| SaaS plans/subscription | Partial | Monthly plans, trial/past-due/suspension, owner checkout, console lifecycle, and site/router caps exist (`services/api/migrations/000061_platform_subscription.up.sql`, `services/api/internal/platformbilling`). Plans are not versioned, grace/cancel states are incomplete, invoices are provider records rather than immutable billed documents, and cap checks race. |
| Router enrollment and WireGuard | Partial/strong base | Single-use enrollment, router-generated keys, per-router peers, and reconciliation exist (`services/api/internal/fleet/enroll.go`). Reuse WireGuard as the approved private-management transport instead of building a second connector unnecessarily. |
| RouterOS command plane | Partial | Hub-agent has deny-by-default structured operations and real TCP RouterOS protocol code (`services/hub-agent/internal/ros/exec.go`, `services/hub-agent/internal/ros/api.go`). It currently uses TCP 8728 inside the tunnel; API-SSL is optional only if the approved transport is not WireGuard. |
| Local hotspot provisioning | Missing production path | `services/api/internal/socket/adapter.go` is explicitly a lab adapter that returns success without RouterOS. `radiuswriter.ProcessProvision` still writes RADIUS tables and marks fulfillment active. A real local operation, observed-state check, and Unknown/reconcile path are required. |
| RADIUS transport | Non-conformant for target launch | `deploy/radius/raddb/clients.conf:26-33` allows `0.0.0.0/0`; compose publishes UDP 1812/1813. Message-Authenticator is enabled, but the target prohibits wildcard/public unprotected AAA. Existing RADIUS must be isolated and later gated. |
| Package catalog | Partial | `services/api/internal/packages/service.go` supports mutable hotspot/PPPoE packages with elapsed seconds, rates, quotas, FUP, and promos. Payment/voucher snapshots preserve sold terms. First-class versions, time models, activation triggers, renewal/stacking, and refund service policies are missing. |
| Subscriber/service model | Partial | `services/api/internal/customers/service.go` provides phone-centric CRM; `services/api/internal/entitlements/service.go` combines access/commercial/network state. Service subscriptions, independent entitlements, bindings, provisioning operations, and desired/observed versions are not first-class. |
| Vouchers | Partial/strong base | Batches use CSPRNG formats, keyed org hashes, encrypted reprint material, row locking, and idempotent redemption (`services/api/internal/agents/service.go`, `services/api/internal/voucherhash`). Inventory/sale/redemption dimensions, dedicated sales evidence, controlled exports, and pre-activation semantics need expansion. |
| Online payments | Partial/strong base | Durable signed webhook evidence and outbox verification exist (`services/api/internal/payments/service.go:876-949`). `MarkPaid` validates merchant/environment/amount and atomically creates payment/entitlement/outbox (`:974-1217`). Three providers are wired, but ICR requires one; late-state and invoice-allocation behavior need alignment. |
| Manual payments/invoices | Missing canonical model | Payment receipts and finance journals exist, but subscriber draft/issued invoices, lines, credit notes, allocation constraints, and invoice UI are not first-class. `platform_invoices` is SaaS-specific and must not be reused as subscriber billing. |
| Financial ledger | Implemented base/partial scope | `000048` and `000049` provide balanced immutable journals, source triggers, deferred recognition, refunds, settlements, and bank matches. Current constraints are NGN/Africa-Lagos-centric. Invoice allocations and explicit refund-service decisions remain missing. |
| Reconciliation | Partial/strong base | `services/api/internal/accounting/reconciliation.go` detects paid-unfulfilled, underpayment, overpayment, missing receipts, unsettled receipts, drift, and stale recognition. Needs durable assignment/resolution and provider-specific daily runs. |
| RADIUS accounting | Partial | Outbound limit Gigawords are implemented (`services/api/internal/radiuswriter/gigawords.go`). `services/api/internal/acctsync/sync.go` folds only octets, lacks full out-of-order/reset/Event-Timestamp semantics, and closes stale rows without the target uncertainty model. Disable quota sales until its gate passes. |
| Customer/captive portal | Partial | Customer accounts, plans, orders, sessions, restore, and privacy UI exist (`apps/web/src/components/portal/customer-account.tsx`). It still exposes one entitlement status rather than independent paid/entitlement/provisioning/observed states. Full support-ticket UX is not required for ICR. |
| Notifications | Partial | Termii/comms and platform email runners exist (`services/api/internal/comms`, `services/api/internal/platformmail`). There is no single deduplicated notification domain for trial, service, activation, and reconciliation templates. Trial email can be added during the first relevant feature. |
| Platform administration | Partial/strong base | Organization lifecycle, plans, health, revenue, users, activation codes, MFA, exports, and audit exist under `services/api/internal/platformadmin` and `apps/web/src/app/(platform)`. Support grants and least-privilege scopes need alignment. |
| Reports and exports | Partial | Finance journal/P&L/revenue/export and platform reports exist. Metric definitions, async tenant exports, location scoping, freshness labels, and complete tenant data portability need work. |
| Observability | Partial | `/readyz` checks DB/outbox and `/metrics` exposes basic counters (`services/api/internal/health/handler.go`). `services/api/internal/metrics/metrics.go:25` explicitly says no exporter yet for retention. Full SLO instrumentation, alert ownership, and centralized alert routing are missing. |
| Backup and recovery | Partial/high risk | `deploy/compose/backup.sh` validates pg_dump/gzip and supports off-host upload. It is not PITR, object/KMS recovery, or a restore test. The accounting rollout doc itself notes this at `docs/implementation/2026-10-09-accounting-and-reporting.md:71-77`. |
| Operations documentation | Partial | `docs/ops/2026-08-03-syntropy-runbook-skeleton.md` contains useful procedures but remains a `[FILL]` skeleton and documents the public-RADIUS model. Update it incrementally with each feature. |
| API contracts | Partial | OpenAPI files exist under `docs/api` and `services/api/openapi`. CI checks only basic structure. Current handler/model changes need contract parity and negative/concurrency tests. |

## 4. Delivery policies

### 4.1 Scope and architecture decisions

1. The revised specification is authoritative. Existing ADRs and docs that describe public RADIUS, wallet renewal, or multi-provider ICR are historical until updated.
2. Approve the existing **WireGuard private-management path** as the Section 11.2 direct-connection exception. Do not build a parallel mTLS connector unless a POC proves it necessary. Keep TCP 8728 reachable only inside WireGuard; use API-SSL with certificate validation for any non-WireGuard exception.
3. ICR uses **local RouterOS hotspot provisioning**. Existing RADIUS/PPPoE remains code-complete only as a legacy/preview path until its post-ICR gate. No production launch may depend on `socket.Adapter` returning a simulated success.
4. ICR enables Paystack only. Monnify, OPay, customer/agent wallets, reusable vouchers, postpaid renewal, PPPoE, and data-quota sales are behind explicit compatibility flags and excluded from the ICR profile.
5. Existing uncommitted changes are integrated, never discarded. Do not rewrite historical migrations. Start new migrations at `000080` and keep financial migrations forward-only where required.

### 4.2 Feature workflow

For each feature, in strict order:

1. Confirm the current dirty-tree state and identify overlapping work.
2. Write/adjust requirement-linked tests before changing behavior where practical.
3. Deliver database, backend, UI, worker, operations, and docs required for that vertical slice.
4. Run targeted tests, then the project-standard checks affected by the feature: `go test ./...` and `go vet ./...` in both Go modules; `npm test`, `npm run lint`, `npx tsc --noEmit`, and `npm run build` in `apps/web`; RADIUS scripts and compose smoke when network/deployment behavior changes; Flutter tests only when shared client behavior changes.
5. Run real RouterOS or provider sandbox verification when the feature touches those boundaries. Mocks alone cannot complete them.
6. Update OpenAPI, runbooks, compatibility matrix, and stale module docs. Update `AGENTS.md` if documented behavior changes.
7. Deploy behind the relevant flag, reconcile, observe, and mark the feature complete before selecting another.

### 4.3 Data and compatibility policy

- Use expand/contract migrations, composite tenant foreign keys for new relationships, deterministic period/event identities, and bounded backfills.
- Preserve legacy read models while new canonical projections are backfilled. Do not dual-write indefinitely: each feature names its cutover and later legacy-removal step.
- Keep `SYNTROPY_ICR_PROFILE` and capability flags defaulting to legacy behavior during development. Enable ICR only after its dependencies pass, preventing an untested flag flip from breaking existing tenants.
- Money remains integer kobo in ICR. New financial effects use `finance_post` and the existing immutable journal, never direct journal inserts or editable balances.
- No arbitrary RouterOS script endpoint. Reuse typed allowlisted operations, idempotency keys, outbox, read-after-write, and safe replay.
- New tests use disposable databases and synthetic provider/device fixtures. No live production secret or production data copy is allowed.

### 4.4 Definition of done for every feature

A feature is done only when its acceptance criteria pass; affected standard checks are green; tenant/security and failure tests are included; API and operational docs match behavior; metrics and audit evidence exist; rollout and roll-forward steps are proven; no unresolved critical/high finding remains; and the feature is verified in its target environment. Calendar estimates are intentionally excluded.

## 5. Master feature sequence

| Order | Feature | Release group | Depends on | Why it comes next |
|---:|---|---|---|---|
| 01 | ICR scope guardrails and baseline | R0 — safety | None | Stops out-of-scope claims and establishes a truthful baseline |
| 02 | Tenant isolation and DB trust hardening | R0 — safety | F01 | Every later aggregate relies on safe tenant/runtime boundaries |
| 03 | Verified registration and durable provisioning | R1 — foundation | F02 | Creates tenants through the target verified saga |
| 04 | Staff permissions, MFA, and location scopes | R1 — foundation | F03 | Secures all subsequent operator actions |
| 05 | Versioned SaaS plans, trial, and lifecycle | R1 — foundation | F04 | Supplies effective commercial entitlements and reminders |
| 06 | Secure router transport and exposure lockdown | R1 — network safety | F05 | Makes the management path safe before real provisioning |
| 07 | Canonical subscriber/service/binding model | R2 — domain | F06 | Defines the model that packages, provisioning, and billing share |
| 08 | Real local RouterOS provisioning and reconciliation | R2 — network | F07 | Replaces simulated ICR activation with observed device effects |
| 09 | Versioned packages and time semantics | R2 — catalog | F08 | Binds sold terms to a working provisioning model |
| 10 | Voucher sale, inventory, and redemption lifecycle | R2 — hotspot | F09 | Completes the first prepaid hotspot product |
| 11 | Subscriber invoices, manual payments, and allocations | R2 — finance | F10 | Establishes financial demand/evidence around voucher/service sales |
| 12 | Paystack-only online confirmation and activation status | R3 — commerce | F11 | Connects hosted payment to invoices and asynchronous activation |
| 13 | Renewal, suspension, and reactivation workflows | R3 — commerce | F12 | Completes paid service lifecycle beyond initial activation |
| 14 | Subscriber/captive portal status and self-service | R3 — experience | F13 | Exposes truthful service/payment/provisioning state |
| 15 | Unified notifications and deterministic reminders | R3 — operations | F14 | Delivers customer/tenant events without duplicates |
| 16 | Daily reconciliation and refund-service decisions | R3 — finance closure | F15 | Closes external money/service divergence safely |
| 17 | Scoped dashboards and asynchronous exports | R3 — operations | F16 | Reports reconciled definitions without bypassing scope |
| 18 | Privacy, retention, and compliance evidence | R3 — governance | F17 | Makes data use, rights, retention, and legal approvals operational |
| 19 | SLO observability, PITR, and operational readiness | R3 — readiness | F18 | Makes failures measurable and recoverable |
| 20 | ICR end-to-end launch verification | R3 — launch gate | F19 | Proves the whole release, not individual stubs |

**Critical path:** F01 → F02 → F03 → F04 → F05 → F06 → F07 → F08 → F09 → F10 → F11 → F12 → F13 → F14 → F15 → F16 → F17 → F18 → F19 → F20. The plan is intentionally sequential even where independent teams could parallelize work.

## 6. Feature implementation briefs

### F01 — ICR scope guardrails and verified baseline

- **Priority/objective/spec:** P0. Establish the exact ICR profile and prevent legacy preview features from being represented as compliant. Spec §§2.3–2.5, 36–38, 40.
- **Dependencies/current state:** No dependency. Three providers and PPPoE are wired in `services/api/cmd/api/main.go:216-233`; wallets exist in migrations `000004`, `000032`; socket mode is a stub; no unified ICR flag exists in `services/api/internal/platform/config/config.go`.
- **Scope/non-goals:** Add `SYNTROPY_ICR_PROFILE`, per-capability flags, a machine-readable capability endpoint for internal diagnostics, and a current baseline report. Do not delete legacy code, run production migrations, adopt Authula/Ent/Asynq, or enable the ICR profile yet.
- **Required changes/files:** `services/api/internal/platform/config/config.go`, `services/api/cmd/api/main.go`, `services/api/cmd/worker/main.go`, route gating in `payments`, `entitlements`, `agents`, `fleet`, `packages`, and settings UI under `apps/web/src/components/admin/settings`. Add a small `internal/capability` package rather than scattering constants.
- **Reuse/replacement:** Reuse existing configuration and `platformbilling.Allow`. Preserve all legacy adapters and screens behind `preview/*` or legacy mode. Record the WireGuard exception and candidate-stack decisions in a new ADR; do not change the revised specification.
- **Migration/rollout:** No schema change is required for global flags. Legacy remains default. ICR profile initially rejects PPPoE, non-Paystack providers, wallet mutations, reusable vouchers, and finite data-quota creation while preserving reads. If tenant-specific pilots later require overrides, add `org_capability_overrides` through a separate reviewed migration.
- **Ordered tasks:** (1) Run and record current standard checks without changing unrelated failures. (2) Write flag/default/mount tests. (3) Implement central capability resolution. (4) Gate new writes and UI claims while retaining legacy reads. (5) Record current capability/gap baseline and ADR. (6) Verify both legacy and ICR profiles in compose.
- **Tests/acceptance:** Unit tests prove ICR defaults and unsafe production combinations. Route tests prove out-of-scope writes receive a stable `CAPABILITY_DISABLED`, not silent success. Web tests prove no ICR navigation/claim offers disabled features. Compose checks prove the app starts in both modes. Baseline test failures are documented rather than hidden.
- **Definition of done:** Reviewers can determine exactly which features are enabled per environment; legacy behavior is unchanged by default; ICR cannot sell PPPoE, use non-Paystack checkout, mutate wallets, or create finite-quota products; OpenAPI/config/runbook/ADR are updated and all affected checks pass.

### F02 — Tenant isolation and database trust hardening

- **Priority/objective/spec:** P0. Enforce tenant-safe runtime access and financial relationships before new aggregates. Spec §§21, 28, 38.1.
- **Dependencies/current state:** F01. Current pool sets session GUCs with `set_config(..., false)` in `services/api/internal/platform/db/db.go:39-68`; RLS is not FORCE in `000058`; worker is BYPASSRLS with broad grants in `deploy/compose/pg-sync-roles.sh`.
- **Scope/non-goals:** Introduce transaction-local tenant scope, constrained per-purpose worker access, FORCE policies where compatible, and composite invariants. Do not attempt to remove SECURITY DEFINER functions or move FreeRADIUS blindly onto tenant RLS.
- **Required changes/files:** `internal/platform/db`, request/job tenant context in `auth` and `outbox`, new migration `000080_tenant_integrity`, `deploy/compose/pg-sync-roles.sh`, RADIUS role SQL, and tenant-isolation tests in `migrations`, `payments`, `customeraccounts`, `fleet`, and `orgs`.
- **Reuse/replacement:** Retain server-resolved org functions and `RejectWorkerDatabaseURL`. Replace ambient session trust with a `WithTenantTx` helper; separate API, migration, worker, platform-support, and RADIUS roles. Worker commands still operate cross-tenant only through explicit tenant job rows.
- **Migration/rollout:** Expand with constraint validation/backfill reports before `VALIDATE CONSTRAINT`/FORCE changes. Begin with new canonical tables, then legacy high-risk relations. Rehearse restored production-like data and staged role rollout; do not flip FORCE on unexamined AAA tables.
- **Ordered tasks:** (1) Build a cross-tenant attack matrix. (2) Implement transaction-scoped context and leak tests. (3) Inventory invalid cross-org references and remediate evidence. (4) Add composite keys/constraints and narrowed grants. (5) Enable compatible FORCE policies. (6) Verify jobs, exports, webhooks, support, and RADIUS separately.
- **Tests/acceptance:** Cross-tenant reads/writes/joins/exports fail under pool reuse and parallel load; worker jobs execute only their carried tenant; platform support requires explicit grant; FreeRADIUS cannot read arbitrary business data; invalid legacy relationships are reported, not silently reassigned.
- **Definition of done:** The attack matrix passes against real PostgreSQL, grants survive restart, no API role is owner/BYPASSRLS, background scope is explicit, and migration/rollback/roll-forward evidence and updated security docs are merged.

### F03 — Verified registration and durable tenant provisioning

- **Priority/objective/spec:** P0. Add mandatory email verification, terms evidence, and a retryable tenant saga. Spec §§6.2, 7, 22, 38.1.
- **Dependencies/current state:** F02. `onboard.CreateOrganization` currently creates active owner/org then runs `finishWorkspace` synchronously. `platformmail` and console invite/setup tokens already exist.
- **Scope/non-goals:** Add pending registration, email challenge, terms versions, durable saga states, slug allocation, orphan queue, and resumable UI. Keep activation-code and console-created flows. Phone verification remains risk-based.
- **Required changes/files:** `internal/onboard`, `internal/auth`, `internal/orgs`, `internal/platformmail`, `services/api/migrations/000081_registration_saga`, `apps/web/src/app/get-started/page.tsx`, `apps/web/src/app/onboarding/provisioning/page.tsx`, new verification pages/components, and `deploy/vps` onboarding checks.
- **Reuse/replacement:** Reuse Resend queue and one-time-token patterns from `platformadmin/lifecycle.go`. Split current create into pending identity/registration → verified → tenant/defaults/owner/trial/portal steps. Do not create active membership before required verification.
- **Migration/rollout:** Add registration/saga/token/terms tables and unique normalized slugs. Existing active orgs are marked legacy-verified, never forced through new registration. Backfill provisioning runs from current organizations without generating new trials.
- **Ordered tasks:** (1) Define saga/token expiry/replay tests. (2) Add schema and pending APIs. (3) Implement email verification and terms evidence. (4) Move workspace steps to idempotent worker saga. (5) Add UI resume/retry/recovery. (6) Reconcile orphan identities and test console/activation paths.
- **Tests/acceptance:** Duplicate/replayed registration and worker retries create exactly one org/owner/trial/slug; unverified users cannot log in; email link is single-use and expires; each step resumes after crash; orphan queue is visible; console-created invite and activation-code onboarding still work.
- **Definition of done:** A new operator verifies email, accepts versioned terms, receives exactly one active workspace after induced failures, and can resume onboarding. No duplicate email/notification or active unverified membership exists; runbook and API docs pass review.

### F04 — Staff permissions, privileged MFA, and location scopes

- **Priority/objective/spec:** P0. Replace broad write checks with granular permissions and enforce privileged authentication. Spec §§3, 21, 29, 38.1–38.2.
- **Dependencies/current state:** F03. `auth/roles.go` has four roles and `CanWriteOrg` grants owner/admin broad writes. TOTP exists, but sensitive routes do not uniformly require MFA/step-up.
- **Scope/non-goals:** Introduce permission catalog, system role templates, scoped role assignments, mandatory MFA policies, and action-bound step-up. Ship fixed ICR roles, not a custom-role editor.
- **Required changes/files:** `internal/auth`, `internal/authorization` (new), `internal/platform/middleware`, handlers in `fleet`, `payments`, `agents`, `customers`, `reports`, `orgs`, new `000082_staff_policy`, team/settings UI, and customer/support scope checks.
- **Reuse/replacement:** Retain existing role strings during migration and TOTP implementation. Map owner/admin/cashier/viewer to explicit permissions; remove broad `CanWriteOrg` checks feature by feature, preserving a compatibility wrapper until all routes migrate.
- **Migration/rollout:** Backfill role assignments and location scopes from memberships. Owners/admins must enroll MFA before privilege elevation; existing sessions receive a grace deadline then require reauthentication. No emergency lockout without owner recovery path.
- **Ordered tasks:** (1) Build route/action permission matrix. (2) Add policy entities/middleware. (3) Backfill roles/scopes. (4) Enforce MFA and step-up on secrets, refunds, roles, connectors, exports, and router writes. (5) Apply scope to queries/jobs/exports. (6) Migrate team UI.
- **Tests/acceptance:** Every protected route has a permission test; viewer/cashier cannot perform admin writes; scoped staff cannot access another location through lists/direct IDs/reports/jobs; role grant cannot exceed grantor; revoked users and stale jobs fail; step-up expires and is action-bound.
- **Definition of done:** Fixed ICR roles work end to end, privileged MFA is mandatory, all sensitive actions have policy evidence, existing users have a safe migration/recovery path, and no route still relies solely on menu hiding or `CanWriteOrg`.

### F05 — Versioned SaaS plans, trial, and management-plane lifecycle

- **Priority/objective/spec:** P0. Provide deterministic commercial entitlements, versioned plans, trial reminders, and non-destructive suspension. Spec §§6.2–6.3, 8, 22, 38.1.
- **Dependencies/current state:** F04. `platform_plans` is mutable and monthly/NGN-only; subscriptions have pending/trialing/active/past_due/suspended. `platformbilling.Allow` enforces caps but admits a count/insert race.
- **Scope/non-goals:** Add plan versions/effective dates, fixed ICR prices/limits, entitlement merge, grace/cancel semantics, deterministic invoices, trial reminders, and management-plane-only restriction. Subscriber-count pricing is post-ICR.
- **Required changes/files:** `internal/platformbilling`, `internal/platformadmin`, `internal/platformmail`, `services/api/migrations/000083_saas_commercials`, platform plan/subscription UI, owner billing UI, worker scheduler, and cap enforcement in site/router/staff/subscriber creation.
- **Reuse/replacement:** Reuse Paystack owner checkout, plan console, and subscription sweep. Keep `org_subscriptions` as a compatibility view where practical. Replace fallback-to-global-plan behavior with explicit subscription plan-version snapshots.
- **Migration/rollout:** Backfill current plans as v1 and subscriptions to their current version; preserve operator-comped tenants. Use deterministic `(org, period_start, period_end, invoice_type)` identities and advisory/constraint-safe quota enforcement.
- **Ordered tasks:** (1) Add versions/entitlements/invoice periods. (2) Implement merge and cap-safe writes. (3) Expand lifecycle/grace/cancel states. (4) Add trial reminders. (5) Update plan/owner UI. (6) Test checkout, restriction, reactivation, and concurrent limits.
- **Tests/acceptance:** Plan edits never alter issued invoices; trial starts once and reminders dedupe; concurrent creates cannot exceed caps; failed payment follows past-due/grace/restriction; owner can still pay/export; existing paid subscribers are not mass-disconnected; reactivation reconciles management access only.
- **Definition of done:** Fixed SaaS plan selection, trial, billing, caps, and lifecycle are reproducible under concurrency and worker replay. UI no longer describes enforced caps as display-only, and subscription runbooks/OpenAPI match actual behavior.

### F06 — Secure router transport and public exposure lockdown

- **Priority/objective/spec:** P0. Establish the approved private-management transport and eliminate unprotected public AAA/API dependencies. Spec §§10–11, 18.3–18.6, 29.
- **Dependencies/current state:** F05. WireGuard enrollment is substantive, but FreeRADIUS uses a public wildcard and UDP ports are published. Hub-agent RouterOS client uses TCP 8728; `HardeningPackFull` restricts API to management sources.
- **Scope/non-goals:** Approve WireGuard exception, restrict RouterOS API to the tunnel, create compatibility matrix/firewall checks, and migrate AAA behind tunnel/local proxy. Do not build a second connector or abruptly break existing RADIUS tenants.
- **Required changes/files:** `deploy/radius/raddb/clients.conf`, `deploy/compose/docker-compose*.yml`, `deploy/openship`, `deploy/vps/preflight-multitenant.sh`, `deploy/vps/deploy.sh`, `services/hub-agent/internal/ros`, `services/api/internal/fleet/{rsc,enroll,rosops}.go`, and `docs/ops` runbooks.
- **Reuse/replacement:** Reuse single-use enrollment, per-router WG keys, dynamic tunnel clients, and API source restrictions. Remove the wildcard client only after NAS tunnel migration; disable public 1812/1813 by default and expose them only through an explicit reviewed legacy profile.
- **Migration/rollout:** Inventory every NAS and its transport, stage per-router WG connectivity, validate auth/accounting, then close public exposure. Add API-SSL/certificate verification only for approved non-WG direct cases. Keep a dated emergency rollback with equal security, not public fallback.
- **Ordered tasks:** (1) Publish supported RouterOS/transport matrix. (2) Generate and test tunnel-only configs. (3) Migrate NAS auth/accounting/CoA. (4) Remove wildcard/public defaults. (5) Add deployment preflight failure for public API/AAA. (6) Verify two tenants cannot share NAS identity/secret.
- **Tests/acceptance:** External scans cannot reach RouterOS API or public AAA; wrong/unknown NAS is rejected; enrollment/rotation/revocation works; Message-Authenticator remains enforced; real RouterOS auth/accounting/CoA succeeds through WireGuard; no silent downgrade occurs.
- **Definition of done:** Every production router has an approved transport and compatibility record, public wildcard is gone, deployment fails insecure defaults, and migration evidence proves existing sessions/new auth/accounting behavior without a mass outage.

### F07 — Canonical subscriber, service, entitlement, and binding model

- **Priority/objective/spec:** P0. Separate CRM, commercial service, access decision, network binding, and provisioning observation while preserving current entitlements as a compatibility projection. Spec §§4–7, 13, 28.
- **Dependencies/current state:** F06. `customers` is phone-centric and `entitlements` currently stores package snapshot, service status, expiry, usage, router/site, payment, and RADIUS identity. Outbox carries operations but not a first-class observed-state model.
- **Scope/non-goals:** Add `service_subscriptions`, `service_entitlements`, `network_bindings`, `provisioning_operations`, desired/observed versions, and customer profile/address extensions. Do not rewrite all legacy reads in one migration or drop `entitlements`.
- **Required changes/files:** new `internal/services` and `internal/provisioning`; `internal/customers`, `entitlements`, `payments`, `agents`, `radiuswriter`, `outbox`; migration `000084_service_model`; admin entitlement/service views and OpenAPI schemas.
- **Reuse/replacement:** Treat each current entitlement as a service+entitlement+binding during backfill and retain its ID for links. `provisioning_operations` references existing outbox IDs. Commercial status no longer implies applied RouterOS state.
- **Migration/rollout:** Backfill in deterministic batches with counts/orphan reports; dual-write through a service facade, verify parity, switch reads, and leave legacy tables read-only for a later removal ADR. Cross-tenant/orphan rows quarantine rather than receiving guessed ownership.
- **Ordered tasks:** (1) Publish state/entity invariants. (2) Add schema/composite FKs. (3) Implement facade/backfill. (4) Route current payment/voucher/admin grants through facade. (5) Add independent state projections. (6) Cut over readers after parity.
- **Tests/acceptance:** One subscriber can own several services; service, entitlement, provisioning, and observed session states vary independently; all relationships reject cross-tenant IDs; replaying backfill is idempotent; every current entitlement maps exactly once or appears in quarantine.
- **Definition of done:** New writes use the canonical facade, old reads remain compatible during migration, API exposes commercial/provisioning/observed states separately, and no subsequent feature needs to infer provisioning from `entitlements.status`.

### F08 — Real local RouterOS provisioning and reconciliation

- **Priority/objective/spec:** P0. Replace simulated socket success with safe, observed local hotspot create/update/disable/disconnect operations. Spec §§6.6, 11, 13, 19, 38.3.
- **Dependencies/current state:** F07. `services/api/internal/socket/adapter.go` is a lab stub. Hub-agent already implements real structured ops, read-before-write helpers, and result reporting in `services/hub-agent/internal/ros`.
- **Scope/non-goals:** Implement hotspot-user/profile operations over approved WireGuard, durable operation state, read-after-write, drift detection, safe replay, and honest activation-pending/degraded UI. Do not implement RADIUS/PPPoE or arbitrary scripts.
- **Required changes/files:** `internal/socket`, `internal/radiuswriter` (split local provisioner from RADIUS writer), `internal/provisioning`, `internal/fleet`, `internal/outbox`, `services/hub-agent/internal/ros`, admin/service status components, and RouterOS simulator/fixtures.
- **Reuse/replacement:** Reuse `fleet.ConfigOp`/hub `ros.Op`, per-router credentials, and outbox claiming. Add `/ip/hotspot/user` guarded operations and observed-state reads. Stop deleting/reinserting all `radcheck` rows for socket-only services; store local recoverable credentials only as KMS envelopes.
- **Migration/rollout:** Lab-only simulator first, then one real router per supported version. Existing socket entitlements become `Unknown` until observed reconciliation—never retroactively `Applied`. Legacy radcheck-based socket services remain read-only evidence until migrated.
- **Ordered tasks:** (1) Add typed user/profile/read operations and tests. (2) Implement live socket adapter through hub client. (3) Persist desired version and result/Unknown state. (4) Add reconcile/replay/backoff. (5) Move socket credentials to KMS envelopes. (6) Run real-device activation, timeout, duplicate, drift, and offline recovery tests.
- **Tests/acceptance:** RouterOS receives exactly one intended user/profile; duplicate delivery is harmless; post-dispatch timeout becomes Unknown and reads before retry; router offline leaves payment intact and activation pending; external edits create drift; unrelated config is unchanged; no plaintext credential appears in logs/radcheck for socket services.
- **Definition of done:** End-to-end local hotspot activation succeeds on real supported RouterOS, every state is truthful, recovery works after induced failure, and ICR profile can disable RADIUS without breaking local activation.

### F09 — Versioned packages and deterministic time semantics

- **Priority/objective/spec:** P0. Create immutable sellable package versions with explicit activation, validity, renewal, and availability semantics. Spec §§5.3, 12, 38.4.
- **Dependencies/current state:** F08. Current packages are mutable with `duration_sec` and snapshots; there is no formal version/time model. Minimum price is hardcoded at 5000 kobo and types include PPPoE.
- **Scope/non-goals:** Add stable package + immutable versions, elapsed/calendar/fixed-window/billing-aligned models, activation triggers, pre-activation validity, renewal/stacking rules, and availability. ICR enables elapsed hotspot packages only; calendar validation exists for later use.
- **Required changes/files:** `internal/packages`, `internal/services`, `internal/payments`, `internal/agents`, migration `000085_package_versions`, package forms in `apps/web/src/components/admin/create-*` and `edit-*`, portal package cards, and shared duration validators.
- **Reuse/replacement:** Keep current package JSON as a compatibility snapshot generated from a version. Existing `package_snapshot` evidence remains immutable. Retire packages from new sales rather than deleting sold versions.
- **Migration/rollout:** Backfill each current package as v1 and map current snapshots to that version where exact; ambiguous historical snapshots remain legacy evidence. New sales require `package_version_id`; old IDs work through the compatibility facade.
- **Ordered tasks:** (1) Add version schema/time policy validation. (2) Backfill/map packages. (3) Update sale/version resolution. (4) Implement activation/expiry calculator with injected clocks/zones. (5) Update admin/portal forms and labels. (6) Gate finite quota and non-hotspot versions in ICR.
- **Tests/acceptance:** Editing creates a version and never changes sold terms; 30 days differs from calendar month; first-authentication/purchase/redemption triggers are deterministic; early renewal/stacking rules match UI; month-end/leap/DST tests pass; availability is rechecked at redemption.
- **Definition of done:** Operators can create/version/publish/retire an elapsed hotspot package and buyers receive identical terms across payment, voucher, and renewal paths. No finite-quota or PPPoE version can be sold in ICR.

### F10 — Voucher sale, inventory, and atomic redemption lifecycle

- **Priority/objective/spec:** P0. Complete voucher inventory, sale, redemption, and secure distribution as independent dimensions. Spec §§6.7, 13.5, 14, 38.4.
- **Dependencies/current state:** F09. Existing batches have keyed hashes, encrypted reprints, 90-day hardcoded expiry, and locked redemption. `vouchers.status` mixes dimensions; sales are inferred from agent wallet or payment rather than a dedicated sale aggregate.
- **Scope/non-goals:** Add `voucher_sales`, `voucher_redemptions`, allocation/status histories, batch sale/pre-activation rules, controlled export, and ICR single-use redemption. Advanced agent settlement and reusable codes remain disabled.
- **Required changes/files:** `internal/agents`, new `internal/vouchers` facade if needed to reduce the existing large service, migration `000086_voucher_lifecycle`, voucher admin/print components, portal redemption, finance source triggers, and export worker/storage.
- **Reuse/replacement:** Reuse CSPRNG `CodeFormat`, org-keyed hasher, KMS reprint envelope, idempotent `RedeemVoucher`, and print UI. Preserve existing unused/redeemed/void values in compatibility views while mapping to inventory/redemption dimensions.
- **Migration/rollout:** Backfill current vouchers/redemptions from `redeemed_entitlement_id` and existing payment/agent evidence without inventing a sale. Secret export is permission/step-up gated, short-lived, audited, and excluded from normal exports.
- **Ordered tasks:** (1) Add lifecycle/sale/redemption schema and invariants. (2) Backfill evidence and configure validity. (3) Separate sale from redemption writes. (4) Enforce single-use concurrency/idempotent replay. (5) Add secure export and inventory UI. (6) Verify service/provisioning pending states.
- **Tests/acceptance:** Concurrent redemption creates one service; sold-unredeemed and redeemed-provisioning-pending are valid; expiry/revocation rules hold; same idempotent request returns the original result while a different request is rejected; sale is not recognized as redemption/revenue; export requires step-up and expires.
- **Definition of done:** An operator can generate, sell, print, track, and redeem a single-use voucher with independent inventory/financial/service evidence and no duplicate activation. Legacy evidence remains traceable and unreconciled sales are explicitly marked unknown.

### F11 — Subscriber invoices, manual payments, and allocation ledger

- **Priority/objective/spec:** P0. Add prepaid subscriber draft/issued invoices, immutable lines, manual payment evidence, receipts, and safe allocations. Spec §§15–16, 28.4, 38.5.
- **Dependencies/current state:** F10. Existing `payments`, `finance_post`, and `finance_journals` are strong, but there is no subscriber invoice/line/allocation aggregate. `platform_invoices` is SaaS-only and cannot be reused.
- **Scope/non-goals:** Add subscriber invoices/lines/credit-note foundation, tenant numbering, manual cash/bank/POS payments, allocations, over/underpayment, receipts, and finance UI. Postpaid schedules, late fees, proration, and general journal HTTP writes are excluded.
- **Required changes/files:** new `internal/invoices`, `internal/payments/{service,receipts,admin,adjustments}`, `internal/accounting`, migration `000087_subscriber_invoices`, `apps/web/src/app/(admin)/admin` invoice/payment pages and settings/finance components, and portal receipt views.
- **Reuse/replacement:** Reuse integer-kobo parsing, evidence rules, balanced posting, provider clearing/unallocated/deferred accounts, and reconciliation exceptions. Link payment allocations to the existing receipt ID and post balanced AR/allocation/deferred entries through `finance_post`.
- **Migration/rollout:** New tables/functions only; do not rewrite old receipts. Issue opening invoices only for new sales. Legacy paid intents remain collection evidence and appear in migration review, not as newly issued historical invoices. Add unique invoice numbers and allocation constraints transactionally.
- **Ordered tasks:** (1) Define invoice/allocation accounting map. (2) Add immutable invoice/payment allocation schema. (3) Implement issue/manual receipt/allocation commands. (4) Integrate voucher sale and service entitlement. (5) Add operator and portal documents. (6) Stress concurrent allocations and numbering.
- **Tests/acceptance:** Drafts are editable but issued lines are immutable; invoice numbers cannot race; manual payment requires evidence; underpayment is partial, overpayment is unallocated; no over-allocation under concurrency; receipt references confirmed funds; trial balance remains balanced.
- **Definition of done:** Staff can issue an invoice, record a manual payment, allocate exact value, and produce a receipt while the portal shows correct outstanding/paid status. No direct balance/journal edit exists and migration leaves historical evidence unchanged.

### F12 — Paystack-only online confirmation and asynchronous activation

- **Priority/objective/spec:** P0. Complete hosted Paystack payment from initiation through verified allocation and activation-pending recovery. Spec §§16, 20, 27, 38.5.
- **Dependencies/current state:** F11. `EnqueuePaidHint`, provider verification, merchant/environment checks, and `MarkPaid` already persist evidence and provision. Current code supports other providers and does not allocate a canonical invoice.
- **Scope/non-goals:** Restrict ICR checkout to Paystack, integrate `PaymentAttempt`/inbox processing with F11 invoices, normalize late/out-of-order behavior, and expose paid/activation-pending status. Do not build a new gateway abstraction or enable Monnify/OPay.
- **Required changes/files:** `internal/payments`, `internal/webhooks`, `internal/credentials`, `internal/outbox`, `internal/invoices`, `apps/web/src/components/portal` payment/status components, `apps/web/src/components/admin/settings/payments-panel.tsx`, and Paystack sandbox fixtures.
- **Reuse/replacement:** Keep HMAC path tokens, durable `webhook_events`, provider verify, `payments_one_receipt_per_intent`, native merchant identity, and recovery sweeps. Add canonical attempt/status mapping and allocation to the same transaction as payment/entitlement/outbox.
- **Migration/rollout:** Map current `payment_intents` to attempts without changing IDs. Backfill inbox links to existing webhook evidence. Disable non-Paystack initialization through F01 flags; retain old provider reads/reconciliation. Exercise duplicate and late sandbox events before enabling checkout.
- **Ordered tasks:** (1) Add attempt/inbox state mapping and invoice purpose. (2) Integrate verified payment allocation. (3) Normalize late success/failure evidence and terminal precedence. (4) Add activation-pending projections/recovery. (5) Gate provider UI/API. (6) Run signed fixture and Paystack test-account E2E.
- **Tests/acceptance:** Redirect alone cannot activate; wrong merchant/amount/currency/reference fails; duplicates/concurrent/out-of-order events create one payment/allocation/entitlement/receipt; late verified success follows policy; router offline yields paid/activation-pending; ACK meets SLO.
- **Definition of done:** A subscriber can pay through hosted Paystack and receive exactly one receipt and service activation outcome, with safe recovery after every induced callback/database/router failure. Non-Paystack writes are unavailable in ICR and historical records remain readable.

### F13 — Renewal, suspension, and reactivation workflows

- **Priority/objective/spec:** P0. Complete the prepaid service lifecycle using deterministic package rules and independent provisioning state. Spec §§6.5–6.6, 12.4–12.5, 13, 38.4.
- **Dependencies/current state:** F12. `entitlements.Extend` currently adds arbitrary seconds and directly changes RADIUS replies; `retention` supports wallet auto-renewal outside ICR. There is no canonical early-renewal/stacking/suspension workflow.
- **Scope/non-goals:** Implement same-service early/expired renewal, queued or append behavior, operator suspension/reactivation, reason-coded entitlement override, and reconciliation. No wallet auto-renew, proration, or postpaid dunning.
- **Required changes/files:** `internal/services`, `internal/entitlements`, `internal/retention`, `internal/provisioning`, `internal/payments`, migration `000088_service_lifecycle`, admin service actions, and portal renewal flow.
- **Reuse/replacement:** Reuse the existing extend/outbox/audit mechanics but calculate from the package version and canonical service. Map legacy extends as explicit service adjustments. Preserve current grace as a separately reviewed legacy feature, not an undocumented renewal state.
- **Migration/rollout:** Add `service_renewals`, `service_adjustments`, and override expiry/reason. Backfill current active/expired statuses into canonical states. Renewals create a new invoice/payment purpose and validity change only after confirmed funds or approved manual adjustment.
- **Ordered tasks:** (1) Implement renewal calculator. (2) Add renewal/adjustment records. (3) Build suspension/reactivation commands. (4) Connect payment/provisioning and UI. (5) Disable wallet auto-renew in ICR. (6) Verify clock/offline/refund interactions.
- **Tests/acceptance:** Unexpired renewal starts from the correct later instant; expired renewal starts at activation; paid service never becomes unpaid on router failure; reactivation recomputes eligibility rather than restoring stale expiry; override requires reason/expiry/MFA; no duplicate renewal on callback replay.
- **Definition of done:** A subscriber can renew before/after expiry and staff can suspend/reactivate with truthful commercial/provisioning states and correct RouterOS results. ICR contains no hidden wallet debit or arbitrary-second extension.

### F14 — Subscriber/captive portal status and self-service

- **Priority/objective/spec:** P0. Expose payment, entitlement, provisioning, and observed session as distinct states and complete ICR self-service. Spec §§20, 30, 38.3–38.5.
- **Dependencies/current state:** F13. `customeraccounts` provides accounts/orders/sessions/recovery and the UI shows plans and purchase history. It currently derives “active” from entitlement status and exposes credentials through legacy radcheck paths.
- **Scope/non-goals:** Add paid/payment-pending, entitlement permitted/denied, provisioning pending/degraded/applied, and observed-online projections; invoice/receipt/history, renewal/redemption, recovery, support contact, and safe credential reveal. Full ticket management, custom domains, and PPPoE UI are excluded.
- **Required changes/files:** `internal/customeraccounts`, `internal/portal`, `internal/services`, `apps/web/src/components/portal/{customer-account,activation-card,resume-session,voucher-result}.tsx`, account/order/privacy components, and captive return validation in `internal/fleet`/`internal/payments`.
- **Reuse/replacement:** Reuse guest claims, customer sessions, recovery, captive templates, privacy controls, and payment polling. Replace status inference and socket-radcheck dependency with canonical projections/KMS-controlled reveal.
- **Migration/rollout:** Add read-only projection endpoints before switching UI; keep old portal routes as aliases. Return URLs use existing allowlists and exclude tokens from query strings/analytics. Roll out per portal slug after compatibility checks.
- **Ordered tasks:** (1) Define portal status mapping. (2) Add scoped projection APIs. (3) Update plan/order/provisioning UI. (4) Add invoice/receipt/renewal views. (5) Secure credential reveal and return URLs. (6) Test captive, guest claim, recovery, and low-bandwidth UX.
- **Tests/acceptance:** Paid router-offline shows paid/activation-pending, not failed payment or online; another account cannot read orders/sessions/invoices; stale observed data is labelled; reveal requires valid owner/handoff and is audited; original destination and walled-garden tests pass.
- **Definition of done:** A subscriber can register/claim, buy, renew, redeem, view documents/status/history, recover access, and contact support with no misleading state. Browser E2E and real captive-device verification pass without exposing secrets in URLs/logs.

### F15 — Unified notifications and deterministic reminders

- **Priority/objective/spec:** P0. Deliver deduplicated transactional notifications for trial, payment, activation, service, and reconciliation events. Spec §§8.5, 22, 27, 38.1/38.5.
- **Dependencies/current state:** F14. `comms` supports tenant channels and `platformmail` supports owner invite/reset. F05 added only trial-specific reminders. Other notifications are inserted in several payment paths with inconsistent templates.
- **Scope/non-goals:** Introduce canonical notification/template/delivery records, outbox-driven rendering, deterministic dedupe keys, locale/timezone, preferences, and delivery state. ICR enables in-app/email and existing SMS only when configured/tested. Marketing automation and WhatsApp/push expansion are excluded.
- **Required changes/files:** new `internal/notifications`, `internal/comms`, `internal/platformmail`, payment/service/provisioning/reconciliation emitters, migration `000089_notifications`, tenant notification settings/templates UI, and worker health metrics.
- **Reuse/replacement:** Reuse Resend and Termii providers, existing outbox, and platform email clearing of one-time links. Move payment SMS built inline in `payments.MarkPaid` to template references without secrets or full voucher codes.
- **Migration/rollout:** Backfill only required suppression/dedupe evidence, not old message bodies. Install default template versions and tenant local send windows. Shadow-render first, compare recipients, then enable one event class at a time.
- **Ordered tasks:** (1) Add notification/template/delivery schema. (2) Implement outbox renderer/provider adapters. (3) Migrate trial/payment/activation events. (4) Add reconciliation/security alerts and preferences. (5) Build settings UI and metrics. (6) Test retries/provider failures/locales.
- **Tests/acceptance:** Same business event cannot produce duplicate messages on worker replay; provider acceptance is not labelled delivered; changed expiry supersedes stale reminders; templates escape content and omit secrets; failed provider does not roll back payment/entitlement; local send windows and dedupe work across DST.
- **Definition of done:** Required ICR notices are timely, localized, deduplicated, observable, and recoverable. Existing one-time links remain protected and no sensitive credentials appear in ordinary notifications.

### F16 — Daily reconciliation and explicit refund-service decisions

- **Priority/objective/spec:** P0. Reconcile provider, invoice/allocation, ledger, settlement, and service effects daily; separate financial reversal from access revocation. Spec §§16.6–16.10, 38.5.
- **Dependencies/current state:** F15. Current exceptions are computed and finance triggers create refund journals. Full refunds automatically revoke entitlements in `000049`, contrary to the target’s independent service decision.
- **Scope/non-goals:** Add scheduled reconciliation runs/items with owner/severity/resolution, daily provider checks, invoice/allocation checks, and explicit refund/reversal/chargeback service policy. Keep manual statement evidence; automatic bank feeds are out of scope.
- **Required changes/files:** `internal/accounting/{reconciliation,settlements,service}`, `internal/payments/adjustments`, `internal/services`, migration `000090_reconciliation_workflow`, `apps/web/src/components/admin/finance/reconciliation.tsx`, finance exception pages, and worker scheduler/alerts.
- **Reuse/replacement:** Reuse existing exception SQL, native provider evidence, settlement/bank match, and refund cap/posting. Move entitlement revocation out of the finance trigger into an authorized service-policy command with reason and policy version.
- **Migration/rollout:** Backfill unresolved existing exceptions into the first run without changing balances. Existing full-refund revocations remain historical evidence; new events require separate service decision. Never use UI dismissal to hide unresolved drift.
- **Ordered tasks:** (1) Add run/item/resolution schema. (2) Implement scheduled provider/allocation/settlement checks. (3) Decouple refund finance from service action. (4) Add exception assignment/resolution UI and alerts. (5) Backfill/reconcile opening state. (6) Test duplicate/partial/late/chargeback cases.
- **Tests/acceptance:** Seeded missing/mismatched/duplicate provider records are detected; each item has evidence/owner/resolution; refund/reversal/chargeback remain distinct; consumed service is considered before suspension; repeated callbacks do not duplicate journals or disconnects; daily unresolved items alert.
- **Definition of done:** Finance can reconcile a day from provider through bank/service evidence and resolve discrepancies without direct SQL. Refund money and service access change only through their own auditable policies, with no automatic full-refund network side effect hidden in SQL.

### F17 — Scoped dashboards and asynchronous exports

- **Priority/objective/spec:** P0. Provide truthful, permission-scoped operational reports and tenant data portability without unbounded synchronous work. Spec §§24–25, 30, 32, 35.
- **Dependencies/current state:** F16. Finance and platform reports are substantial; finance export is bounded and formula-safe. Location scopes and complete async export manifests/object lifecycle are missing.
- **Scope/non-goals:** Define metric catalog/freshness, implement tenant/platform dashboards, async subscriber/finance/audit exports with scoped manifest and short-lived downloads, and data portability. Scheduled reports and warehouse integration are excluded.
- **Required changes/files:** `internal/reports`, `internal/accounting`, new `internal/exports`, `internal/platformadmin`, migration `000091_reporting_exports`, object-storage configuration/worker, dashboard components under `apps/web/src/components/admin` and `components/platform`, and export UI.
- **Reuse/replacement:** Reuse journal reports, revenue breakdown, audit views, platform revenue, and CSV formula neutralization. Define collections separately from recognized revenue and active subscriber separately from active service/online session.
- **Migration/rollout:** Introduce S3-compatible protected object storage or an equivalent encrypted private store. Generate exports asynchronously with actor/scope/filter snapshots and expiry. Validate row counts and authorization at creation and download; delete expired objects.
- **Ordered tasks:** (1) Publish metric definitions. (2) Add scoped dashboard queries/freshness. (3) Implement export jobs/storage/manifests. (4) Add tenant portability bundle. (5) Update dashboards/download UI. (6) Load-test large-tenant exports and scope attacks.
- **Tests/acceptance:** Location-restricted users receive only authorized rows in UI and export; collections differ from revenue; stale network metrics show observation time; large exports do not exhaust API memory; downloads expire and are audited; formula injection and cross-tenant IDs fail.
- **Definition of done:** Operator and platform dashboards use documented definitions and reconciled data, and a tenant can export its eligible business data securely. Export content, row counts, scope, retention, and audit evidence are reproducible.

### F18 — Privacy, retention, and compliance evidence

- **Priority/objective/spec:** P0. Turn privacy and jurisdiction requirements into enforceable data lifecycle and approval evidence. Spec §§28.5, 29, 34, 39–40.
- **Dependencies/current state:** F17. Existing privacy code scrubs MACs and deletes stopped radacct after 90 days and provides customer erase/export. These are useful controls but not a complete controller/processor, legal-hold, retention, breach, or approval framework.
- **Scope/non-goals:** Add data-class inventory, retention rules/jobs/partition maintenance, legal holds, DSAR workflow evidence, subprocessor register, breach runbook, and Section 40 approval register. Do not claim NCC, tax, wallet, or statutory accounting compliance.
- **Required changes/files:** `internal/privacy`, `internal/retention`, `internal/customers`, `internal/orgpurge`, migration `000092_privacy_retention`, partition/index maintenance, `docs/ops` privacy/breach runbooks, `docs/adr`, and tenant/platform privacy request UI.
- **Reuse/replacement:** Reuse HMAC pseudonymization, batch deletes, customer erase/export, audit chain, and soft-delete purge. Preserve financial evidence under Finance/Legal schedules instead of erasing indiscriminately.
- **Migration/rollout:** Approve data-class schedules before destructive jobs. Add legal holds first, dry-run retention counts, then enable per class/partition. Existing 90-day behavior remains until its approved migration window; all deletes are observable and reversible where legally possible through backup.
- **Ordered tasks:** (1) Complete data-flow/controller inventory. (2) Add retention/legal-hold configuration. (3) Implement partition/retention dry runs and execution. (4) Add rights-request and breach evidence workflows. (5) Record enabled-feature legal/finance approvals. (6) Exercise deletion, hold, restore, and breach tabletop.
- **Tests/acceptance:** Legal hold blocks deletion; financial records survive unauthorized purge; rights export does not leak other tenants; retention does not delete open sessions; partitions/jobs are monitored; breach runbook supports NDPA 72-hour assessment where applicable; no unsupported compliance claim is published.
- **Definition of done:** Every enabled data class has purpose, owner, retention, deletion, and approval evidence. Privacy rights and incident processes are tested, high-volume retention is bounded, and Legal/Privacy/Finance sign off enabled rules.

### F19 — SLO observability, PITR, and operational readiness

- **Priority/objective/spec:** P0. Prove performance, alert response, and recovery against explicit targets before launch. Spec §§31–33, 38.8, 39.
- **Dependencies/current state:** F18. Basic health/outbox metrics and pg_dump exist. No PITR, full SLO dashboard, restore drill, or complete on-call runbook is present.
- **Scope/non-goals:** Instrument Section 32 SLOs, implement alerts/runbooks, configure base backup+WAL/PITR and protected object/KMS recovery, execute restore/chaos/load tests, and finish on-call procedures. Do not claim HA from one Compose host.
- **Required changes/files:** `internal/metrics`, `internal/health`, worker/payment/provisioning timers, `deploy/compose/backup.sh`, new PITR/restore scripts and deployment config, `.github/workflows/ci.yml`, `docs/ops` runbooks, and load-test fixtures under `scripts` or the project’s established test locations.
- **Reuse/replacement:** Reuse `/readyz`, outbox lag, heartbeat tables, existing backup upload command, audit chain checks, and compose smoke. Keep metrics free of raw subscriber/session/voucher identifiers.
- **Migration/rollout:** Establish encrypted off-host base backups and WAL archive with separate credentials. Restore to isolated infrastructure and verify tenant/ledger/object/key invariants before measuring RPO/RTO. Do not test destructive failover on production.
- **Ordered tasks:** (1) Add SLO measurements/dashboards. (2) Wire critical alerts to named owners/runbooks. (3) Configure PITR/off-host object/key backups. (4) Execute isolated restore and replay. (5) Run Section 32 load/chaos envelope. (6) Complete deployment/incident/provider/connector exercises.
- **Tests/acceptance:** Section 32 latency targets pass with large-tenant data; callback backlog and activation lag alert; restore meets 15-minute RPO/4-hour RTO; ledger/tenant/object/key checks pass; queue loss recovers outbox safely; every critical alert has a tested runbook.
- **Definition of done:** Operations has dated load, failure, and restore evidence, working alerts and on-call ownership, and a deployment that honestly matches its availability claim. No unresolved backup, recovery, or severe capacity defect remains.

### F20 — ICR end-to-end launch verification

- **Priority/objective/spec:** P0 launch gate. Prove the complete ICR profile against specification Section 38, not merely individual feature tests.
- **Dependencies/current state:** F01–F19. Existing CI provides a strong base but does not constitute the target acceptance evidence.
- **Scope/non-goals:** Execute the applicable 69-scenario acceptance matrix, real RouterOS and Paystack test flows, tenant isolation, concurrency, browser/captive E2E, recovery, security review, and documentation/approval sign-off. Optional data-quota and RADIUS/PPPoE gates remain excluded.
- **Required changes/files:** `.github/workflows/ci.yml`, targeted test packages identified in F01–F19, new release-evidence checklist under `docs/implementation`, deployment smoke/preflight, and final runbook/ADR updates. No new product behavior should be needed unless a gate fails.
- **Reuse/replacement:** Reuse all existing test infrastructure and the revised specification’s checklist. Track failures as feature-specific regressions, return to that feature, and rerun the entire affected gate rather than documenting a waiver by default.
- **Migration/rollout:** Enable `SYNTROPY_ICR_PROFILE` for staging pilot tenants first, reconcile paid services/providers/routers, observe the SLOs, then approve production rollout. Legacy tenants require an explicit migration decision; do not silently flip them.
- **Ordered tasks:** (1) Map every applicable Section 38 check to evidence. (2) Run clean-environment migrations and full standard checks. (3) Run real-device/provider/failure matrix. (4) Complete penetration/isolation/load/restore review. (5) Close launch approvals and documentation. (6) Pilot, observe, and make the go/no-go decision.
- **Tests/acceptance:** Every ICR criterion has passing dated evidence or a formally approved exception with owner/blast radius; no critical/high issue remains; ICR never calls the socket lab stub; real payment-to-local-RouterOS activation works; rollback/roll-forward and support paths are proven.
- **Definition of done:** Product, Engineering, Network Operations, Security, Finance, Privacy/Legal, and Operations approve the same evidence bundle. ICR is commercially usable with no hidden dependency on deferred providers, wallets, RADIUS, PPPoE, or quota functionality.

## 7. Minimal launch-critical path

If management wants the smallest responsible commercial release, do not remove security, financial, or recovery gates. Reduce surface area instead:

- one fixed SaaS plan plus trial;
- one tenant owner/admin plus minimum cashier/viewer roles and required location scopes;
- one RouterOS version profile and one local hotspot mode over WireGuard;
- elapsed-time/rate-limited packages only—no data quota, calendar billing, grace, or online-time packages;
- single-use vouchers and direct package sales;
- Paystack hosted checkout plus manual cash payment;
- invoices/receipts and the existing immutable subledger;
- subscriber purchase/redemption/status/history and operator service actions;
- essential notifications, reconciliation, exports, SLOs, PITR, and runbooks.

F01–F20 already follow this path. Do not add advanced agent accounting, custom branding domains, extra plans/providers, recurring subscriber billing, Flutter changes, AP management, or migration tools unless a launch customer proves they are necessary.

## 8. First-feature ticket-ready brief: F01 ICR scope guardrails

This section is the immediate implementation starting point and requires no further product discovery beyond the approvals listed below.

### 8.1 Exact outcome

A reviewer can run the application in legacy mode with unchanged behavior and in `SYNTROPY_ICR_PROFILE=1` mode where deferred capabilities are hidden and their new writes are rejected. The team has a reproducible baseline of current tests and a capability matrix mapping every ICR feature to later F02–F20 work.

### 8.2 Files to change first

1. `services/api/internal/platform/config/config.go` — parse/validate ICR and per-capability flags; reject unsafe production combinations.
2. `services/api/internal/capability/` — new small resolver exposing `LocalHotspot`, `Paystack`, `RadiusPreview`, `PppoePreview`, `WalletPreview`, `AdditionalProvidersPreview`, `DataQuotaPreview`, and `AgentSettlementPreview` decisions. Keep names behavior-oriented and use one source of truth.
3. `services/api/cmd/api/main.go` and `cmd/worker/main.go` — construct one resolver and inject it into services/runner.
4. `services/api/internal/payments/service.go`, `packages/service.go`, `agents/service.go`, `entitlements/service.go`, and `fleet` write paths — reject disabled new writes with `CAPABILITY_DISABLED`; do not hide existing reads.
5. `services/api/internal/platformbilling/gate.go` — reuse the same commercial/capability decision boundary where relevant rather than introducing a second feature-flag system.
6. `apps/web/src/components/admin/settings/payments-panel.tsx`, package/voucher/entitlement screens, and `apps/web/src/lib/api.ts` — consume an authenticated capability endpoint and hide/disabled-state deferred controls without altering legacy defaults.
7. `services/api/openapi/openapi-v1.yaml` and `docs/api/openapi-v1.yaml` — document the capability endpoint/error.
8. `docs/adr/` — record the WireGuard exception, current-stack retention, and deferred-capability policy. Update `services/api/README.md` worker description only if touched by the feature.

### 8.3 Ordered development tickets

1. **Baseline:** Capture `git status --short`; run existing Go, hub-agent, web, RADIUS, and compose checks in a clean worktree or without changing user files. Record pass/fail evidence and do not repair unrelated failures in F01.
2. **Resolver tests:** Add table tests for default legacy, valid ICR, production-forbidden preview combinations, and read-vs-write behavior.
3. **Resolver/config:** Implement central capability resolution and authenticated diagnostics containing no secret values.
4. **Backend gates:** Gate provider initialization, package type/quota creation, wallet mutation, reusable voucher creation, PPPoE writes, and socket/RADIUS preview paths as defined.
5. **Frontend gates:** Add typed capability client and hide or mark deferred controls while preserving legacy behavior and historical records.
6. **Contracts/docs:** Update both OpenAPI mirrors, config examples, ADR, and the F02–F20 capability matrix.
7. **Verification:** Run targeted tests, all affected standard checks, and compose smoke in both profiles. Confirm no current user modification was reverted.

### 8.4 Required test cases

- Legacy mode initializes the same three-provider registry and permits current behavior.
- ICR permits only Paystack initialization; Monnify/OPay return `CAPABILITY_DISABLED` before credentials or provider network calls.
- ICR rejects new PPPoE packages, finite `data_bytes`, reusable vouchers, wallet top-up/auto-renew, and agent settlement writes while allowing historical reads.
- ICR never calls `socket.Adapter` for a production claim; a startup assertion or route check makes the lab-only nature explicit until F08.
- Disabled UI controls cannot be invoked by manually calling the endpoint.
- Capability response contains booleans only—no JWT, KMS, merchant, router, or webhook data.
- Existing `AGENTS.md` guidance is followed for Next.js 16 documentation before editing web code.

### 8.5 F01 acceptance and handoff

F01 is complete when both profiles pass compose smoke, all new tests pass, existing tests are either green or documented as pre-existing failures, no out-of-scope write succeeds in ICR, and reviewers approve the ADR. F02 may then begin. F01 must not enable ICR for production tenants.

## 9. Post-ICR roadmap epics

These are **roadmap epics, not approved implementation-ready features**. Decompose them with the same evidence/dependency/acceptance template only after ICR or during a separately approved program. Existing code lowers implementation effort but does not waive any gate.

| Epic | Current base | Required scope and release gate |
|---|---|---|
| P01 — Accounting correctness and optional data quotas | `acctsync`, outbound Gigawords, usage tests | Add raw accounting event identity, Event/Receive timestamps, input+output Gigawords, out-of-order/reset/reboot/duplicate handling, uncertainty/reconciliation, shared quota tolerance, and partition/load tests. Enable finite quotas only after every Section 38.6 check passes on real NAS. |
| P02 — Secure RADIUS/PPPoE release | FreeRADIUS, radcheck/reply/acct, CoA, PPPoE attributes and UI | F06 transport is only the prerequisite. Add constrained NAS registry, no wildcard, two failure-domain RADIUS instances, low-latency policy reads, primary/secondary failover, CoA security, Section 38.7 tests, and independent SLO/DR evidence. |
| P03 — Recurring/postpaid subscriber billing | Prepaid invoices, service periods, finance recognition | Add deterministic recurring schedules, calendar anchors, proration, dunning, credit notes, late fees only after legal approval, aging, missed-run backfill, and no-duplicate-invoice concurrency tests. |
| P04 — Additional payment providers | Existing Monnify/OPay adapters and generic gateway registry | Re-enable one provider at a time after sandbox contract verification, merchant/amount/webhook/adjustment/settlement tests, reconciliation, and approval. Add Flutterwave only through the same evidence path. |
| P05 — Closed service credits and advanced agents | Customer/agent wallets, ledgers, agent vouchers | Keep value closed, tenant-scoped, non-transferable, and funded by immutable evidence. Obtain Finance/Legal approval, then add commission snapshots, cash receivables, settlement uniqueness, chargeback/consumed-credit policy, and migration of legacy balances. |
| P06 — Enterprise tenant administration | Basic roles, locations, branding, customer import/export, platform console | Add delegated custom roles, advanced scope administration, dry-run bulk import with opening-balance controls, custom domains/certificate lifecycle, scheduled reports, and scoped external API keys. |
| P07 — IPAM, DHCP, IPv6, and fixed-wireless operations | Devices, AP records, RouterOS network configuration, telemetry | Add prefix/pool/reservation/conflict model, DHCP leases/Option 82, DHCPv6-PD, CPE inventory, wireless-link health, installation history, and optional legally approved CGNAT correlation. |
| P08 — Enterprise scale and high availability | Compose deployment, HA profile, health/telemetry | Multi-failure-domain topology, measured partitions/retention, dedicated enterprise isolation where needed, load-tested managed PostgreSQL/Redis/object storage, and contractual SLA only after sustained evidence. |

## 10. Assumptions, unresolved decisions, and sequence-changing risks

| Topic | Working assumption | Required decision/impact |
|---|---|---|
| ICR enforcement | Local RouterOS hotspot is the target; existing RADIUS is preview until P02 | Product/Network approval. Choosing RADIUS-first ICR instead would require pulling P02 before F12 and rejecting the current socket stub as a launch path. |
| Management connector | Existing per-router WireGuard is the approved Section 11.2 exception | Security/Operations approval and ADR. Requiring mTLS instead adds a connector epic before F08. |
| Current stack | Keep Chi, pgx, golang-migrate, JWT/TOTP, Next.js, and existing outbox | Authula/Ent/sqlc/Atlas/Asynq require separate POCs; adoption would change several feature file plans. |
| Existing previews | Monnify/OPay/wallets/PPPoE/data quotas remain readable but not ICR writes | Product approval and customer communication if any preview is already commercially used. |
| ICR currency/timezone | NGN and Africa/Lagos are the initial commercial defaults | Additional tenant currencies/zones require Finance/Product approval and broader schema/test work; do not imply multi-currency settlement. |
| Pricing | One fixed simple plan initially; existing other plans remain legacy | Product/Finance chooses the versioned plan and migration for existing subscriptions. |
| Legacy paid services | Never silently flip to ICR or mark unobserved socket services applied | Network Operations must pilot/reconcile per router; a failed migration keeps legacy mode. |
| Refund policy | Financial reversal does not automatically disconnect consumed service | Product/Finance/Legal approves the per-package service policy before F16. |
| Phone verification | Email mandatory; phone risk-based | Product/Security may make phone mandatory, changing F03 and recovery flows. |
| Privacy/retention | Existing 90-day values are operational proposals, not legal conclusions | Legal/Privacy/Finance approval is required before F18 destructive retention changes. |
| Current uncommitted work | It may implement part of a planned feature and must be reviewed before that feature starts | A feature owner rebases/integrates carefully; no reset or duplicate replacement. |
| Production availability | Current Compose is not inherently HA | Operations must either deploy topology matching SLOs or approve a lower honestly documented pilot target. |

### Risks that can change the sequence

- **F02 finds invalid cross-tenant relationships:** stop feature delivery and complete evidence-specific remediation before enabling new writes.
- **F06 cannot migrate all NAS devices securely:** retain an isolated legacy deployment, do not reopen public wildcard access, and move affected tenants through a separately reviewed migration.
- **F08 real RouterOS behavior differs by version:** narrow the compatibility matrix rather than adding untested fallback behavior.
- **F11 accounting mapping is not approved:** pause online activation changes in F12 until Finance signs off; do not invent journal entries.
- **Current preview capabilities are already revenue-producing:** create an explicit migration/legacy-support decision instead of merely disabling writes.
- **Legal requires stored-value/payment licensing review:** keep wallets and platform-held funds disabled; this does not block ordinary tenant-owned Paystack sales.

## 11. Plan completeness check

- Every F01–F20 brief includes objective, specification references, dependencies, current evidence, scope/non-goals, concrete files, reuse/replacement, migration/rollout, ordered tasks, tests/acceptance, and definition of done.
- The sequence addresses domain/lifecycle, tenant isolation, onboarding, authorization, SaaS plans, secure connectivity, local provisioning, package semantics, vouchers, invoices/ledger, Paystack, portal, notifications, reconciliation, reporting, privacy, observability, PITR, and launch acceptance.
- Deferred providers, agents/credits, RADIUS/PPPoE, recurring billing, enterprise administration, DHCP/IPAM/IPv6/fixed-wireless, and HA are separated from ICR and assigned post-ICR epics.
- The first feature is immediately actionable and does not require a big-bang rewrite or additional architecture selection.

**End of implementation plan.**
