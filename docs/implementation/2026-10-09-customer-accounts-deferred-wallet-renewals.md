# Customer accounts: deferred wallet and renewal implementation

- **Date:** 2026-10-09
- **Status:** R2 and R3 are unimplemented. This is a handoff for future work, not an activation runbook or evidence that these features exist.
- **Starting point:** R1 account code exists; physical captive-device validation and production activation remain pending. See the [R1 release runbook](2026-10-09-customer-accounts-release.md).
- **Scope authority:** [Implementation plan, CA-11 through CA-18](2026-10-09-self-service-customer-accounts-plan.md#ca-11--account-wallet-and-journal-contracts--r2-foundation), [ownership decision](../adr/0015-customer-account-ownership.md), and [accounting implementation](2026-10-09-accounting-and-reporting.md).

> Account credentials authorize access to explicitly owned resources. They do not enable a wallet, transfer a legacy balance, enroll a renewal schedule, or authorize a card charge. Implement and validate each capability before enabling it independently.

## 1. What remains to be built

| Release / work package | Missing capability | Completion evidence |
|---|---|---|
| R2 / CA-11 | Account wallet ownership, payment purpose and journal allocation | Tenant/currency/environment isolation; one verified receipt has one correct allocation. |
| R2 / CA-12 | Wallet funding and purchases from balance | Atomic credit/debit, receipt provenance, safe replay and recovery from crashes/refunds. |
| R2 / CA-13 | Validated multi-session Change of Authorization (CoA) | Authenticated protocol replies, per-session outcomes and measured convergence on deployed routers. |
| R2 / CA-14 | Paid time extensions and data add-ons | Server-priced changes preserve usage and earned revenue; payment and delivery states remain distinguishable. |
| R2 / CA-15 | Wallet statements, reconciliation and canary | Every movement is traceable; no unexplained balance/journal drift; recovery drills pass. |
| R3 / CA-16 | Explicit renewal schedules funded from wallet | One economic attempt per selected period, correct activation boundary and effective cancellation. |
| R3 / CA-17 | Optional reusable card charging | Explicit enrollment, protected provider authorization and reconciliation of unknown charge outcomes. |
| R3 / CA-18 | Renewal operations and staged rollout | Pending-attempt queue, opt-out, recovery and rollback demonstrated over short and long service periods. |

All rows are **not implemented**. Existing CRM wallet helpers, CoA transport, payment adapters and retention workers are dependencies to inspect; their presence does not satisfy these completion conditions. Ordinary R1 direct checkout is already implemented and is distinct from paying out of an account balance.

## 2. Boundaries to preserve

1. **Separate ownership:** `customer_accounts.id` is the customer authorization identity. `customers.id`, `customers.balance_kobo`, `customer_wallet_txns` and `customers.auto_renew` belong to the legacy CRM/retention model. A matching phone, CRM association or successful login grants no legacy money or history.
2. **One financial authority:** use the existing accounting journal and posting rules. A wallet balance is a projection of immutable movements linked to that journal, not a second independent ledger. Use integer kobo and explicit currency/environment.
3. **Explicit capabilities:** the current account settings implement only `registration_enabled` and `purchases_enabled`. Future wallet funding, wallet spending, paid changes, wallet renewal and card charging need separate server-enforced controls, defaulting off. These controls do not exist yet; R1's purchase setting is not a wallet/renewal switch.
4. **Explicit consent:** new account creation must not create a renewal schedule or reusable payment method. Wallet renewal and card charging require their own customer choices.
5. **Keep account signup unchanged:** captive portal phone/password registration requires no email or SMS. Contact verification, OTP and automatic contact-based recovery remain deferred. Any later provider-required billing email belongs to optional card enrollment, not signup or proof of account ownership.
6. **Preserve service identity:** the entitlement remains the network identity. Account credentials never become RADIUS/PAP credentials. Paid changes must not revive terminal/expired grants or reset consumed usage.
7. **Maintain existing obligations:** disabling a capability stops new operations. It must not abandon verified receipts, committed purchases, refunds, delivery retries or reconciliation.

## 3. Implementation entry points and known blockers

These are observations of the working tree on the date above. Recheck them before coding, including migration numbering and concurrent accounting changes. R1 added migrations 000050 and 000051; use new migrations after the then-current maximum rather than editing applied files.

| Area | Entry points | Work required before reuse |
|---|---|---|
| Legacy wallet and renewal | [`retention.go`](../../services/api/internal/retention/retention.go), `WalletTopUp`, `SweepRenewals` | These use CRM balances and per-entitlement renewal. Account-owned grants are excluded from the sweep. Keep that exclusion; do not route account wallet requests here. |
| Receipt accounting | [`000049_accounting_commerce.up.sql`](../../services/api/migrations/000049_accounting_commerce.up.sql), `finance_record_source`; [`accounting`](../../services/api/internal/accounting) | Ordinary receipts currently allocate to deferred service revenue; positive legacy wallet transactions allocate from `unverified_funding` to `customer_credit`. Add a wallet-funding purpose and correct source allocation in a new migration. |
| Payments | [`service.go`](../../services/api/internal/payments/service.go), [`receipts.go`](../../services/api/internal/payments/receipts.go), [`adjustments.go`](../../services/api/internal/payments/adjustments.go) | Current checkout assumes a service package/router. Extend intent shape, verification, fulfillment, exceptions and refunds for wallet-only funding without inventing a service sale. |
| CoA protocol | [`hub-agent handler`](../../services/hub-agent/internal/coa/handler.go), [`API client`](../../services/api/internal/fleet/coaclient.go) | Current response handling checks a minimum packet length and response code; it does not establish the required identifier/authenticator validation or return numeric Error-Cause. |
| Live delivery | [`outbox worker`](../../services/api/internal/outbox/worker.go), `handleCoA` / `upgradeNAKDone`; [`acctsync`](../../services/api/internal/acctsync) | Current live-session lookup selects the latest session with `LIMIT 1`; any upgrade CoA-NAK is treated as complete. Missing hub/target can also return success. Replace these assumptions before selling live changes. |
| Customer lifecycle | [`customeraccounts`](../../services/api/internal/customeraccounts), [`customeraccess`](../../services/api/internal/customeraccess) | Extend existing ownership checks, export, closure blockers and support procedures to cover wallets, pending charges and schedules. Preserve customer/operator separation. |
| Portal and contracts | [`customer-account.ts`](../../apps/web/src/lib/customer-account.ts), [`account component`](../../apps/web/src/components/portal/customer-account.tsx), both [documented](../api/openapi-v1.yaml) and [served](../../services/api/openapi/openapi-v1.yaml) OpenAPI copies | Add explicit balance, funding, delivery and renewal states only after backend contracts are stable. Do not infer availability from an account cookie. |

In particular, **do not call `retention.WalletTopUp` after an ordinary service-payment webhook**. The current posting rules would retain the service allocation and create an unrelated legacy credit funded through `unverified_funding`. Verified wallet funding needs its own allocation through the existing journal.

## 4. R2 implementation sequence

### CA-11: establish wallet and funding contracts

After the R1 gate, define an account wallet keyed by organization, account, currency and live/test environment, with tenant-safe references. Introduce append-only movements, stable source/idempotency keys and a rebuildable balance projection. Preserve merchant/provider identity on funding receipts and their allocations.

Add an immutable `wallet_topup` intent purpose. Package/router requirements apply to service sales, not pure wallet funding. Keep the existing NGN/integer-kobo contract and 5000-kobo minimum charge unless explicitly changed. The API derives ownership and organization from the authenticated account, and selects the configured provider server-side.

The planned financial flow is:

| Event | Required journal effect | Must not happen |
|---|---|---|
| Verified wallet funding | Provider clearing → customer prepaid liability, with a wallet/source reference | Simultaneous ordinary service allocation or an additional unverified legacy top-up. |
| Purchase from balance | Customer prepaid liability → deferred service revenue, linked to the purchase | Another cash receipt or immediate rewriting of already earned service revenue. |
| Service delivery | Existing recognition rules recognize the corresponding service obligation | A separate wallet-specific revenue ledger. |

Use the established accounting service for final posting contracts, including partial/excess receipts, refunds and disputes. Add source-allocation tests before wiring provider fulfillment.

### CA-12: implement atomic funding, spending and exceptions

- **Fund:** verify the receipt's organization, merchant/provider account, environment, currency, amount and reference. Commit receipt allocation, one wallet credit, balance projection and audit together. A callback or browser success page is not evidence of payment.
- **Spend:** lock/recheck the account and wallet, guard against insufficient funds, then commit the debit, immutable movement, journal posting, order/grant and provision outbox in one transaction. Do not nest helpers that commit independently.
- **Replay:** scope idempotency to the owner and operation and compare the entire economic request. Same request returns its recorded result; reuse for a different amount, currency, product or owner fails.
- **Recover:** retain receipt-to-credit-to-spend provenance. A duplicate webhook or crash cannot add value twice. Keep ambiguous/partial receipts in the established exception flow. A refund or chargeback after spending requires a recorded financial/service disposition; never silently create a negative balance or rewrite history.

Network/provider calls remain outside the database transaction. Persist the operation/reference before external effects and use durable workers and reconciliation to finish it.

### CA-13: make live enforcement trustworthy

Implement this before enabling CA-14, even if wallet UI is ready:

1. Validate response length, identifier, expected response type and authenticator; expose numeric RADIUS Error-Cause through hub-agent and Core.
2. Classify outcomes. A verified missing-session response (503) can mean the policy takes effect at next login; it is not proof of an applied live update. Other NAKs require an explicit retry, unsupported-change or fallback policy. Missing transport/target is not success. Follow the protocol references already recorded in CA-13 of the main plan.
3. Enumerate all intended live sessions using current NAS/accounting identity. Persist each target's outcome and handle sessions disappearing or changing during delivery; updating only the latest device is insufficient.
4. Persist the desired entitlement policy and its version. On retry, recompute remaining time from absolute expiry. Reject stale update/disconnect events after a newer policy change, including a quota-exhaustion event queued before a valid add-on.
5. Expose saved policy, pending delivery, applied delivery and failed/reconnect-required states separately. Define any disconnect/re-auth fallback and test it on the deployed RouterOS versions.

### CA-14: implement priced time/data changes

Use server-issued prices and immutable change snapshots. Check account ownership, router/service eligibility, grant status, current policy version and funding before committing. R2's initial policy rejects expired/terminal or exhausted grants without debit; a new purchase is the recovery path. Supporting exhausted-grant revival later needs a separate lifecycle decision.

- A time extension adds purchased duration to an eligible active grant's expiry without resetting byte usage.
- A data add-on adds purchased bytes without extending time or resetting consumed bytes/FUP consumption.
- The transaction spends once, records the change and accounting allocation, updates desired policy and enqueues versioned delivery. Already earned revenue and original purchase evidence remain immutable.
- The UI reports payment/desired-policy success separately from router delivery. A retry cannot buy or apply the same change twice. A failed delivery has a support/retry/compensation path.

Do not expose an unrestricted delta endpoint or invoke an operator-only extension method with a fabricated operator principal.

### CA-15: add statements, reconciliation and the R2 gate

Provide paginated statements with opening/closing balances, immutable movements, source references and exception states. Reconcile all of the following, scoped by organization, currency and environment:

- Balance projection against wallet movements and the journal's customer-credit control account.
- Verified provider receipts against their allocations, including verified-but-uncredited funding.
- Debited purchases/changes against grants, delivery jobs and compensation records.
- Legacy and account subledgers during coexistence, without double-counting any separately authorized transfer.

Assign an operator to the exception queue. Demonstrate duplicate receipt, concurrent spend, crash recovery, refund after spend, multi-session CoA, stale event and failed-provision recovery in migrated PostgreSQL tests and router canary evidence. Any unexplained drift or duplicate economic effect stops new affected operations.

## 5. R3 implementation sequence

### CA-16: explicit schedules, wallet funding first

Start only after the R2 gate. Introduce an opt-in schedule selecting the service/plan, NAS, funding policy, accepted price and next due period. Persist one economic attempt under a unique `(schedule_id, period_start)` key before funding or provisioning. Worker retries continue that attempt rather than create a new charge.

Do not adapt the legacy “renew each expiring entitlement” loop for accounts. It creates successors at `NOW()`; short plans can become eligible again within the same early-renewal window. New schedules must have an explicit successor and activation boundary:

- Preparing early must not make the successor usable before the existing paid period ends.
- Provision at the boundary, or implement enforceable not-before authorization before preprovisioning.
- Late activation must follow the plan's full-duration policy and move the next due date accordingly; do not blindly bill skipped periods.
- Recheck cancellation, account status, plan availability and accepted pricing under the operation lock. Price increases pause renewal pending acceptance.
- Coordinate manual extensions with the schedule/attempt so a due job cannot charge for an obsolete boundary.

Before rollout, specify insufficient-balance behavior, retry limits, any grace policy and how a failed activation is compensated. Account blocking and closure must prevent new scheduled charges; closure must also resolve balances and outstanding attempts while retaining financial attribution.

### CA-17: optional reusable card charging

Enable only after wallet-funded schedules are proven. The planned integration is custom schedule-based Paystack charging, separately opted into by the customer. Recheck current provider contracts and supported authorization types when implementing this phase.

Store the full reusable authorization context and original provider authorization email, with merchant/organization/environment identity and explicit consent. Protect charge-capable data with the existing KMS; do not store PAN/CVV or expose authorization tokens to browsers/logs. A fabricated phone-derived email must not stand in for the provider authorization identity. This does not introduce email verification or SMS into account registration.

Use wallet first, then a card only under the chosen funding policy. Define whether the card funds the full purchase or a shortfall and how its receipt is allocated before implementation. Persist one reference before requesting a charge. A timeout is **pending/unknown**, not a decline: reconcile that reference before any fallback wallet debit or another card charge. A later wallet top-up must not cause a second payment while the card result is unknown.

Cancellation stops new attempts. A late successful charge still needs recorded allocation or refund handling. Customers must be able to disable future charging and inspect unresolved attempts; use in-portal status without making SMS delivery a dependency.

### CA-18: operational handover and separate rollout

Enable wallet renewal for selected test services first. Card charging has an independent default-off gate and may remain deferred while wallet renewal ships. Provide an operator queue with attempt references, pending/unknown age, outcome, next reconciliation action and customer-safe status. Never manually retry an unknown charge as a fresh attempt.

Prove 15/30/60-minute and day-plan behavior with a controllable clock, repeated sweeps, worker races/crashes, manual extensions, late activation, price changes, blocked accounts, cancellation and delayed provider success. Require at most one economic effect per period, no early/overlapping paid access, and successful reconciliation/restore drills before widening the canary.

## 6. Legacy wallet migration is a separate decision

**Default: no migration and no customer-account exposure.** R2 does not require importing legacy balances. Keep existing ownership guards and the legacy worker's exclusion of account-owned grants.

If a later task explicitly introduces migration, require independently reviewed ownership and funding provenance, tenant validation, a dry run and reconciliation. Transfer value through balanced journal entries with a durable source key; do not copy `balance_kobo`, match by phone, or invent a new cash receipt. Atomically disable legacy debits/auto-renew for the transferred value so both systems cannot spend it. Preserve source history and reconcile both sides. Voucher-to-money conversion remains separately deferred.

## 7. Resume checklist and release evidence

1. Read this handoff, the R1 runbook, CA-11–18 in the main plan and the current accounting implementation. Recheck code/interfaces and migration numbering; preserve unrelated working-tree changes.
2. Complete the pending R1 device/rollout gate. Resume the money work at **CA-11**, then **CA-12 and CA-13 → CA-14 → CA-15**. Continue with **CA-16 → optional CA-17 → CA-18** only after the R2 gate.
3. Resolve the explicit product choices before their work package: add-on catalog/prices and fallback/refund policy; legacy migration scope (default none); renewal funding order, insufficient-funds/grace/retry behavior; card allocation and consent terms. These are not implicitly approved by possessing an account.
4. Extend API/schema contracts, both OpenAPI copies, customer UI, export/closure/support behavior and audit attribution together. Add a real OpenAPI validator; the current CI smoke check is not a full contract validation.
5. Add transaction/race tests using a disposable migrated PostgreSQL database. Configure both `CUSTOMER_ACCOUNTS_TEST_DATABASE_URL` and `FINANCE_TEST_DATABASE_URL` so existing integration suites do not skip. Follow the fixture preparation in [CI](../../.github/workflows/ci.yml); add new wallet/renewal suites explicitly. Run API tests/vet, hub-agent protocol tests, frontend tests/typecheck/lint/build and physical router/provider acceptance appropriate to the phase.
6. Record versions, results, exception ownership, capability settings and rollback procedure in a new phase release runbook. R1's automated/mocked UI results do not establish R2/R3 readiness; the existing repository-wide lint limitation is recorded in its runbook.

Rollback disables new affected funding/spend/change/renewal attempts while preserving receipt processing, reconciliation, refunds, valid paid service and ownership guards. Do not roll back to anonymous ownership behavior, erase posted journals or re-enable the legacy renewal loop for account grants.

No R2/R3 implementation, provider charge, wallet migration or activation is performed by this documentation change.
