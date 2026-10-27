# Syntropy Financial Accounting and Money Integrity Research

**Date:** 2026-10-09  
**Purpose:** Recommend accounting and engineering controls so every money movement has evidence, can be reconciled, and can be recovered after failures.  
**Scope:** Repository inspection plus current primary-source research. This is a design recommendation, not confirmation of production balances or deployed controls.  
**Providers in the repository:** Paystack, Monnify, and OPay; Flutterwave is not part of the inspected gateway contract.

## 1. Outcome and accounting boundary

The target should be **zero unexplained differences, no duplicate financial effects, and tested recovery of financial records**. Software cannot guarantee that a business never loses money: customer disputes, fraud, approved discounts, service costs, and external failures still require commercial decisions. Even perfectly balanced entries can describe the wrong transaction; independent reconciliation remains necessary.

The repository's [BYOK decision](../adr/0003-paystack-byok.md) places merchant accounts and settlement with each operator. Consequently, model each operator's money separately by organization, provider merchant account, environment, and currency. Syntropy's own subscription income belongs in separate books. Do not infer that operator collections are Syntropy revenue or that a stored wallet balance proves money exists at a bank.

The following distinction should become visible in the product:

| Measure | Meaning |
| --- | --- |
| Customer collections | External money received, before fees and refunds |
| Bank settlements | Money actually transferred into the operator's bank account |
| Customer/agent credits | Remaining obligations represented by stored balances |
| Deferred service revenue | Payment allocated to internet service still to be delivered |
| Earned service revenue | Consideration attributable to service already delivered |
| Fees, commissions, refunds, disputes | Separate economic events with their own evidence |

IFRS 15 ties revenue to transferring promised goods or services; paragraph 106 addresses advance consideration as a contract liability. Applying that principle, prepaid internet and stored credit should not automatically become earned revenue when cash arrives. The precise recognition schedule, voucher breakage, refundable wallet classification, taxes, and agent versus reseller treatment require the operator's accountant to approve a policy based on contracts and applicable reporting rules. This research does not assume a reporting jurisdiction. Sources: [IFRS 15 overview](https://www.ifrs.org/issued-standards/list-of-standards/ifrs-15-revenue-from-contracts-with-customers/), [IFRS 15 issued text, paragraph 106](https://www.ifrs.org/content/dam/ifrs/publications/pdf-standards/english/2022/issued/part-a/ifrs-15-revenue-from-contracts-with-customers.pdf?bypass=on). The issued-text link may require IFRS access; the paragraph was available in the official search extract.

## 2. Current implementation assessment

This is a source-level review of the working tree on **2026-10-09**, based on Git HEAD `110af27` plus existing uncommitted changes. It is not a production financial audit. No bank statements, provider account exports, live balances, deployed migration history, or backup restores were examined. Earlier research notes can describe an older state than the current code.

### Existing controls worth preserving

The design already specifies integer kobo, frozen purchase snapshots, transactional outbox jobs, and wallet locking in [ADR 0005](../adr/0005-money-kobo-outbox.md). Agent debits lock the wallet and commit the debit with voucher issuance; the database prevents negative balances. Customer renewals likewise lock the customer balance and commit the debit, entitlement, and outbox together. Signed payment webhooks are durably queued before acknowledgment, and workers verify with the provider before granting access. The worker can reclaim abandoned processing jobs. These are useful foundations, but do not establish complete accounting or settlement reconciliation. See [agent wallet operations](../../services/api/internal/agents/service.go#L200), [renewal transaction](../../services/api/internal/retention/retention.go#L149), [webhook queue](../../services/api/internal/payments/service.go#L792), and [worker claims](../../services/api/internal/outbox/worker.go#L310).

### Prioritized findings

**P0 means repair before relying on the financial totals or expanding payment volume. P1 means required for the target accounting system.** These are implementation risks and demonstrated code paths, not assertions that a particular customer has lost money.

| Priority | Finding and evidence | Required change |
|---|---|---|
| P0 | **Gateway-funded vouchers can be counted twice.** [ComputePnL](../../services/api/internal/reports/service.go#L141) adds all payments to redeemed vouchers with `reseller_id IS NULL`. [InsertPaidVoucher](../../services/api/internal/agents/service.go#L1163) creates gateway-funded vouchers without a reseller. Their later redemption therefore qualifies for the second sum; grouped reports repeat this logic. | Give every voucher explicit funding provenance. Count a receipt once, then recognize earned service revenue from its own journal postings. As immediate containment, exclude payment-funded vouchers from the legacy owner-voucher aggregate and show its remaining limitations. |
| P0 | **Refunds do not reverse reported money.** [RevokeByReference](../../services/api/internal/payments/service.go#L1144) changes intent/access status but creates no monetary refund entry. Reports still sum the positive payment. A partial refund, failed refund, dispute hold, and lost dispute cannot be represented accurately by one status. | Persist refund/dispute objects, amounts, provider IDs and lifecycle events. Post the appropriate liability, reversal, fee, or chargeback entries; retain the original receipt. Handle partial refunds and won disputes explicitly. |
| P0 | **Refunds of redeemed paid vouchers miss the access grant.** [Voucher redemption](../../services/api/internal/agents/service.go#L706) links the entitlement through `source='voucher'` and `source_id`, without `payment_intent_id`. [Refund revocation](../../services/api/internal/payments/service.go#L1189) voids only unused vouchers and selects entitlements by `payment_intent_id`. | Resolve payment → voucher → all redemption entitlements. Apply the refund/access policy to the linked grants, including multi-redemption vouchers. Reconcile the refunded amount separately from access revocation. |
| P0 | **A legacy transaction-ID collision can suppress a receipt while fulfillment continues.** [MarkPaid](../../services/api/internal/payments/service.go#L890) maps numeric IDs from every provider into the globally unique legacy `paystack_transaction_id`; [insertPaymentRow](../../services/api/internal/payments/service.go#L1109) uses `ON CONFLICT ... DO NOTHING` and does not check which row matched. Two providers returning the same numeric ID are enough to expose this path. | Use an explicit provider-account identity, environment, provider, and native transaction ID. On duplicate receipt, load it and verify that intent, tenant, currency and amount match before treating it as a replay. Require a validated receipt/journal link before fulfillment. Migrate away from synthetic legacy IDs. |
| P0 | **Verification drops essential identity fields.** [VerifyResult](../../services/api/internal/gateway/gateway.go#L40) and [MarkPaidInput](../../services/api/internal/payments/service.go#L871) lack currency, provider account, environment, and provider-paid time. Intent matching uses organization/reference without provider. [AcceptPaidAmount](../../services/api/internal/payments/helpers.go) permits overpayment, while reports count the entire receipt as revenue. | Bind the verification to the frozen intent and merchant-account configuration, enforce NGN and the expected environment, preserve provider timestamps, and allocate any overpayment to a customer liability or refund workflow. Record verified underpayments/unmatched receipts as exceptions with appropriate unallocated-funds accounting; do not discard the money or automatically deliver the full plan. |
| P0 | **Acknowledged payments can stop recovering automatically.** [The worker](../../services/api/internal/outbox/worker.go#L452) marks `ErrNotPaid` done; generic failures become dead on the fourth processing attempt, with ten-second delays. No scheduled provider-payment/settlement reconciler was found in the reviewed service/worker code. | Preserve pending/unknown states, retry transient failures with a provider-aware horizon, and run independent reconciliation sweeps. A dead letter needs an owner, alert and safe replay. Manual verification already exists but is not an unattended recovery control. |
| P1 | **The current P&L mixes cash collection with earned revenue.** [Reporting policy](../../services/api/internal/reports/service.go#L102) treats positive agent wallet top-ups as revenue, uses gross gateway receipts, and uses owner voucher redemption as a cash proxy. [Special vouchers](../../services/api/internal/agents/voucher_ops.go#L111) also retain package face value without recording collection. Customer wallet renewal entries are absent from the reporting queries. | Separate collections, cash settled, stored-credit liabilities, deferred revenue, earned revenue, fees and expenses. Distinguish paid, complimentary, promotional, agent-funded and gateway-funded vouchers. Model reseller commissions/contracts explicitly. Do not infer cash collection from redemption or face value. |
| P1 | **Manual float can be created without funding evidence.** [Top-up API](../../services/api/internal/agents/handler.go#L169) accepts amount/key; [service](../../services/api/internal/agents/service.go#L200) permits an owner/admin to credit it. There is no receipt/bank reference, funding classification, or second approval in that operation. [Expense creation/voiding](../../services/api/internal/reports/service.go#L39) has no idempotency input, attached evidence, accounting reversal, or transactional audit write. | Capture cash/bank/provider receipt evidence or explicitly approved non-cash funding. Separate preparation and approval of sensitive adjustments/refunds; record actor, reason and supporting documents. Make expense creation idempotent; void by a linked reversal and preserve historical reports. |
| P1 | **Idempotency does not bind request meaning consistently.** Agent top-up replay returns an old balance without checking amount/operation; voucher replay does not compare the original request. [Customer WalletTopUp](../../services/api/internal/retention/retention.go#L328) generates a key when absent and looks up only organization/key, while its table key is globally unique. No caller of that customer top-up method was found. | Require durable keys on money commands and enforce `(organization, operation, key)` plus a canonical request fingerprint. Same key/same request returns the original result; same key/different request returns conflict. Fix the customer path before exposing it. |
| P1 | **Financial history is mutable at database level.** [Migration 000029](../../services/api/migrations/000029_app_permissions_all_tables.up.sql) broadly grants table updates/deletes. [Migration 000047](../../services/api/migrations/000047_audit_integrity.up.sql) concerns audit logs, not the wallet/payment/expense ledgers. Financial tables also have destructive tenant/customer cascade relationships in [000002](../../services/api/migrations/000002_phase1_commerce.up.sql), [000004](../../services/api/migrations/000004_phase3_agents.up.sql), and [000032](../../services/api/migrations/000032_customer_wallet.up.sql). | Make posted journals immutable, use a narrowly privileged posting path, and remove destructive deletion paths for retained financial records. Separate personal-data erasure from financial retention. An audit hash chain does not enforce balanced accounting or independently prove that all receipts were captured. |
| P1 | **Timing and money precision need consistent boundaries.** Payment rows use processing-time `NOW()` ([insertPaymentRow](../../services/api/internal/payments/service.go#L1109)); P&L uses database-local date casts, while grouped reports optionally apply Lagos time. [RenewalPriceKobo](../../services/api/internal/retention/price.go) reads money through JSON `float64`, losing the integer guarantee for sufficiently large values. | Store provider occurrence, receipt, posting and settlement times separately; use one configured accounting timezone/period policy. Decode money into typed integers or exact decimal strings, bound values and additions, and keep percentage/rounding policy deterministic. |
| P1 | **The shipped backup path is not a verified no-loss recovery control.** [VPS bootstrap](../../deploy/vps/remote-bootstrap.sh#L265) schedules a daily same-server dump with manual off-server copying. [backup.sh](../../deploy/compose/backup.sh) pipes `pg_dump` into gzip under `/bin/sh`; gzip can succeed even when the dump fails. Actual production backup arrangements may differ. | Check each backup stage, publish artifacts only after validation, keep encrypted off-host backups/WAL with independent access, alert on gaps, and perform restore drills. Define recovery-point/recovery-time objectives explicitly and assess synchronous replication if zero loss of acknowledged commits under a defined host-failure scenario is required. |

For the first finding, a **₦1,000 gateway voucher** creates a ₦1,000 payment and a ₦1,000 voucher. Once redeemed, the current aggregate can show **₦2,000**. This is a reporting error independent of whether the provider actually paid the operator. Likewise, preserving a ₦1,000 payment after a refund is correct historical evidence; continuing to treat it as unreversed revenue is the reporting problem.

### The trace that every financial operation should expose

```mermaid
flowchart LR
    E[Signed event or evidenced cash receipt] --> P[Verified payment or approved funding]
    P --> J[Balanced immutable journal]
    P --> O[Order and allocation]
    O --> V[Voucher or wallet movement]
    V --> A[Entitlement and service evidence]
    O --> A
    P --> S[Provider settlement]
    S --> B[Bank statement match]
    J --> R[Reports and reconciliation exceptions]
    A --> R
    B --> R
```

Use one business operation ID across receipt, allocation, journal, outbox, voucher/renewal, entitlement, audit event, refund/dispute, and reconciliation case. Retain their native IDs too. Multi-redemption vouchers need a redemption history, not only a last-redemption pointer. RADIUS data can support the proof of service; receipt of a network accounting packet is not itself receipt of money or an automatic universal revenue-recognition rule.

## 3. Recommended accounting core

Build one posting service backed by PostgreSQL, used by every financial path. Existing payment, voucher, entitlement, and wallet objects remain operational records; each economic change links to a posted journal entry. Double-entry account types provide a useful model; immutable transfers corrected by additional entries are an established financial-system implementation pattern. Sources: [TigerBeetle financial accounting](https://docs.tigerbeetle.com/coding/financial-accounting/), [correcting immutable transfers](https://docs.tigerbeetle.com/coding/recipes/correcting-transfers/). This is a recommendation to apply the model, not to introduce another database.

Suggested minimum records:

- **Accounts:** organization, currency, account type, owner/customer/agent/provider dimension, and normal debit/credit direction.
- **Journal header:** immutable ID, business event type and ID, idempotency key, effective time, recorded time, actor/service identity, evidence ID, original entry for reversals, and posting-rule version.
- **Journal lines:** account, debit or credit direction, positive integer minor units, and source allocation. Posted debits must equal posted credits within each organization and currency.
- **Evidence and workflow records:** provider event inbox, verification observations, receipts, bank/settlement imports, approvals, reconciliations, and outbox jobs linked to the journal.

Posting rules should enforce:

1. A posted journal and its lines cannot be edited or deleted through application roles. Corrections append linked reversal/adjustment entries with a reason. Mutable workflow status belongs outside immutable posted money records.
2. Money uses existing `int64` kobo/SQL `BIGINT`, with checked bounds. Parse decimal provider amounts exactly; do not pass through binary floats. Specify rounding for percentage fees and apportionment. PostgreSQL documents floating-point types as inexact and `numeric` as suitable where exact decimal arithmetic is needed. [PostgreSQL numeric types](https://www.postgresql.org/docs/16/datatype-numeric.html).
3. The database enforces tenant/account/currency relationships, unique economic event keys, and balanced posting. A row `CHECK` cannot enforce the sum across journal lines: use a controlled posting function and carefully designed deferred constraints/triggers, tested under concurrency. Restrict direct writes. [PostgreSQL constraints](https://www.postgresql.org/docs/16/ddl-constraints.html).
4. A spend locks the affected balance/account rows in consistent order, checks available funds, inserts journal lines, updates any balance projection, and creates downstream jobs in one transaction. Alternatively use serializable transactions with whole-transaction retry. [PostgreSQL transaction isolation](https://www.postgresql.org/docs/16/transaction-iso.html).
5. Wallet balances are rebuildable projections of postings. Reservations reduce available funds; only successful captures become final debits. A retry cannot increase spending power or consume the same funding twice.

Illustrative postings below assume an operator sells its own prepaid service. Values are naira for readability, stored as kobo. Fee timing and liability classification must follow the approved accounting policy.

| Economic event | Debit | Credit |
| --- | --- | --- |
| Customer tops up ₦10,000 through a gateway | Provider clearing/receivable ₦10,000 | Customer credit liability ₦10,000 |
| Customer buys ₦3,000 prepaid internet using that balance | Customer credit liability ₦3,000 | Deferred service revenue ₦3,000 |
| Corresponding ₦3,000 service is delivered | Deferred service revenue ₦3,000 | Earned internet revenue ₦3,000 |
| Provider settles ₦9,850, retaining ₦150 fee | Bank ₦9,850; processing fee expense ₦150 | Provider clearing ₦10,000 |
| Verified agent cash prefunding of ₦5,000 | Bank/cash ₦5,000 | Agent prepaid liability ₦5,000 |
| Agent spends ₦1,000 prefunding to sell service | Agent prepaid liability ₦1,000 | Deferred service revenue ₦1,000 |

Redeeming an already funded voucher is not another cash receipt. Complimentary vouchers do not generate cash at face value. Agent commissions, wholesale discounts, tax, partial refunds, and chargebacks need explicit posting rules rather than deductions hidden in an aggregate revenue query. If agent credit is deliberately granted before funding, record an approved receivable/credit exposure instead of inventing a bank receipt.

## 4. Provider evidence and duplicate prevention

| Provider | Verified documentation | Syntropy requirement |
| --- | --- | --- |
| Paystack | Raw-body HMAC-SHA512 using the secret key; verification data includes status, reference, amount, currency, and test/live domain. Webhook retries can continue for 72 hours. [Webhooks](https://paystack.com/docs/payments/webhooks/), [verification](https://paystack.com/docs/payments/verify-payments/). | Validate with the intended operator's credential. Bind successful evidence to the intended provider, merchant account, environment, reference, amount, and currency before posting or fulfillment. |
| Monnify | Verification distinguishes `amountPaid`, `totalPayable`, and `settlementAmount`; partial, excess, and reversed payments require separate handling. [Verification](https://developers.monnify.com/docs/collections/manage-payments/verify-transactions). | Compare actual payment with the immutable order amount; keep customer-paid fees and net settlement distinct. Underpayment cannot silently buy full service; overpayment remains allocated credit/refund liability. |
| OPay | Callback signatures use HMAC-SHA3-512 with its specified payload format; the provider also recommends checking payment status. [Callback signature](https://documentation.opaycheckout.com/callback-signature), [callbacks](https://documentation.opaycheckout.com/payment-notifications-callbacks). | Use the correct signing format and exact amount-unit conversion for this Cashier integration. Keep API-request signing and callback signing separate; add provider contract fixtures. |

**Monnify documentation ambiguity:** its current webhook page says HMAC-SHA512 in the security reminder but also describes `SHA-512(secret + body)` later. It states production carries a signature while sandbox notifications do not. Confirm the contracted API behavior with authentic fixtures/provider support; do not accept unsigned production events or accept arbitrary signature variants to bypass the ambiguity. [Monnify webhooks](https://developers.monnify.com/docs/webhooks).

Recommended processing contract:

1. Authenticate the provider event, save the accepted evidence durably in a deduplicated inbox, then acknowledge it promptly. If durable acceptance fails, return a retryable failure. Never acknowledge and retain the event only in process memory.
2. Normalize evidence without discarding provider, environment, merchant scope, transaction ID, currency, gross amount, or actual status. Browser redirects are hints to verify, not financial evidence.
3. In one database transaction, claim the economic event, post its journal, update operational state, and insert fulfillment/notification outbox work. Replays return the original result; the same idempotency key with different economic fields is an error.
4. Deduplicate payment effects by provider merchant account + environment + provider transaction ID, and operation effects by immutable business event. Event delivery identity is separate: refund/dispute events for the same payment must still be recorded. A database conflict must establish that the original event belongs to this same payment before declaring success.
5. Keep an ambiguous timeout pending until verified. Retry outbox work with backoff, alerts, and recoverable failed-job records; workers also need idempotent consumers. The outbox addresses the database/message dual-write failure but does not guarantee that remote operations run once. [AWS transactional outbox](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html).

Refunds require their own records, partial amounts, and lifecycle. Paystack's current refund documentation distinguishes pending, processing, failed, and processed, and the notification example uses `data.transaction_reference`; API response shapes also differ. Use event-specific fixtures instead of reusing the charge-success decoder. [Paystack refunds](https://paystack.com/docs/payments/refunds/). Dispute evidence and deadlines need an assigned operator and alerts. [Paystack dispute handling](https://paystack.com/docs/payments/manage-disputes/).

## 5. Reconciliation and operational controls

Daily reconciliation should compare **internal journal → provider transactions and settlement batches → actual bank statement** for each operator/account/currency. Monnify explicitly documents transaction and settlement reconciliation, pagination, and non-success statuses. Paystack exposes both settlement lists and the transactions in each settlement. Sources: [Monnify reconciliation](https://developers.monnify.com/docs/collections/manage-payments/reconciliation), [Paystack settlements](https://paystack.com/docs/api/settlement/).

Recommended controls:

- Re-query unresolved payments frequently; separately import provider activity with overlapping date windows and durable pagination cursors. A process that examines only local pending payments cannot discover provider payments absent from the database.
- Explain gross receipts less fees, refunds, chargebacks, reserves, and other documented adjustments through the settlement batch. Match that net amount to bank evidence. Record timing differences explicitly; never manufacture an adjustment just to make a report balance.
- Give every mismatch an amount, currency, source references, owner, age, status, and resolution journal if required. Track missing local/provider records, mismatched amounts/statuses, unmatched bank deposits, duplicate receipts, stale pending payments, and unfulfilled paid service.
- Recompute wallet projections from the journal and compare agent/customer subledger totals with control accounts. Reconcile service sold, paid, issued, redeemed, delivered, refunded, and complimentary using explicit funding links.
- Require evidence for manual top-ups and cash collections: collector, receipt, funding method, bank/cash account, timestamp, and independent approval above agreed limits. Approval cannot replace evidence of actual cash.
- Close accounting periods after reconciliation; backdated corrections retain both original effective dates and actual recording times, with explicit approval and an auditable reopening policy.

Expose these as separate product views: collections; settlement/bank reconciliation; customer and agent balances/statements; earned/deferred revenue; refunds/disputes; and unresolved exceptions. Each figure should drill down to a journal entry and source evidence.

## 6. Traceability, access, and recoverability

The financial drill-down should connect order/payment intent → provider observation → journal → wallet/voucher → entitlement/service delivery → refund/dispute → settlement/bank evidence. Preserve actor, approval, amount, currency, reason, correlation ID, effective time, recorded time, and rule version. Keep sanitized operational logs separate from access-controlled financial evidence; avoid logging credentials or full payment instrument data. OWASP distinguishes audit/transaction trails from security logging, recommends appropriate event context, restricted access, and protection against tampering. [OWASP logging](https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html).

Recommended authority boundaries are collector, finance approver, accountant/reconciler, and auditor. Apply tenant scope and server-side permission checks to every money operation; require additional approval for funding adjustments, refunds, credits, and period reopening according to limits. Approval must bind the displayed amount, destination, and purpose, and be invalidated if those details change. [OWASP transaction authorization](https://cheatsheetseries.owasp.org/cheatsheets/Transaction_Authorization_Cheat_Sheet.html). Separate app, migration, and backup roles; export financial evidence to independently protected storage so an application compromise cannot rewrite every copy.

PostgreSQL point-in-time recovery needs base backups plus an unbroken WAL archive. Asynchronous replication can lose acknowledged transactions after catastrophic primary failure; a replica alone is not a zero-data-loss claim. Sources: [PostgreSQL PITR](https://www.postgresql.org/docs/16/continuous-archiving.html), [replication guarantees](https://www.postgresql.org/docs/16/warm-standby.html).

Choose explicit recovery point/time objectives, protected off-site backups, monitored WAL continuity, and regular restore drills. If acknowledged money must survive a specified single-node failure, assess synchronous replication against that failure model and its availability tradeoffs. After recovery, replay provider evidence idempotently and reconcile before reopening affected spending/refund paths. Retain financial records and minimize personal data according to the operator's documented legal/accounting requirements; do not invent a universal retention duration.

## 7. Implementation sequence and acceptance criteria

These are proposed changes, not changes made by this research task.

### 1. Contain the current correctness gaps

Repair the P0 paths above, preserve ambiguous checkout attempts instead of deleting them after provider timeouts ([current deletion paths](../../services/api/internal/payments/service.go#L396)), and check provider-reference persistence errors. A timeout must retain a recoverable local reference because the provider may have accepted the request. Add `initialization_unknown`/verification recovery rather than creating an unrelated second attempt.

Temporarily label legacy reports as operational estimates and distinguish gross collections from accounting profit. Build a read-only exception inventory: duplicate-counted paid vouchers, refunded receipts still counted in totals, fulfilled intents without payment rows, acknowledged-but-unfulfilled receipts, wallet/balance mismatches, and orphan provider transactions. Quantify from real exports before correcting history. Do not convert “the code permits this” into an invented loss amount.

**Gate:** provider-specific fixtures and database integration tests reproduce then close the double count, collision, refund-link, and pending-verification paths. Every identified inconsistency has evidence and an owner.

### 2. Introduce one accounting module inside the Go API

Start in the existing PostgreSQL 16 database and Go service. Introduce tenant-scoped accounts, journal headers/lines, source-event records, allocations, and reconciliation cases. A single posting boundary accepts a business event and writes balanced postings, balance projections, mandatory financial audit evidence, and outbox commands in one database transaction. Existing payment/wallet/voucher operations call it; they do not each invent separate accounting rules. External provider calls stay outside that transaction and are retried through durable state.

Enforce at the database boundary: at least two lines; exact debit/credit equality per entity/currency; valid tenant/account relationships; stable source-event uniqueness; positive integer line amounts; immutable posted entries; append-only corrections linked to originals. A row-level check alone cannot validate the sum across all journal lines. Use a controlled posting function or transaction-level constraint mechanism and test direct attempts to bypass it. Allow only the posting path to mutate cached balances; reconstruct them from journals during reconciliation.

Every posting carries organization, currency, business event, source object, request/correlation ID, actor or system identity, effective date, recorded timestamp, policy version and reversal linkage when applicable. Separate editable drafts, reconciliation annotations and PII from posted financial facts. Keep merchant-account identity stable across key rotation, with test/live segregation. Review existing blanket default grants during migration.

**Gate:** a journal cannot be unbalanced, cross-tenant, posted twice, silently changed, or committed separately from its money movement. An unexplained missing source event is detectable by independent reconciliation, even when the trial balance balances.

### 3. Add independent reconciliation and operational ownership

Use separate comparisons for **business events ↔ journal**, **provider transactions ↔ recorded receipts**, **provider settlement items ↔ clearing accounts**, **bank statement credits ↔ settlements**, and **funded orders ↔ delivered service or unresolved compensation/refund**. These comparisons answer different questions; a successful payment webhook is not proof of bank settlement.

Proposed starting cadence: frequent pending-payment recovery, continuous wallet/journal invariant checks, and daily settlement/bank reconciliation after each provider's cutoff. Tune polling and look-back windows to provider limits and late settlement behavior. Imports need batch IDs, raw-file hashes, pagination/cursor evidence, duplicate detection, correction versions and completeness totals. If bank access is unavailable, support controlled statement imports and show “unreconciled” until evidence arrives.

Exceptions need type, money at risk, age, source links, assigned owner, due time, resolution evidence and approval. Start with alerts for any ledger imbalance, duplicate financial effect, balance drift, aged paid-but-unfulfilled order, dead financial job, unreconciled settlement beyond its expected date, missing import run, or failed backup. Alert thresholds and owners are operating choices to approve before rollout, not purported industry mandates.

**Gate:** an omitted webhook, temporary provider outage, delayed bank settlement and duplicate statement import are all detected and recoverable without duplicate money or access effects.

### 4. Complete financial operations and close reporting

Provide transaction timelines with journal/receipt/service evidence; agent/customer statements with opening balance and every movement; gross collection, fees, net settlement and outstanding clearing reports; prepaid/deferred liability reports; and ledger-derived trial balance/P&L. Use reproducible report cutoffs and one accounting timezone. Show complimentary access and compensation separately. Add evidence-backed cash collection and till reconciliation for offline sales, commission accrual/payment where contracts require it, refund approvals, period close/reopen controls and versioned exports. Tax treatment, capital expenditure versus expense, reseller principal/agent treatment, credit expiry/breakage, and service-recognition policy require the operator's accounting policy; do not hard-code a guessed rate or treatment.

Run backups, integrity checks and restore exercises as monitored controls. Recovery must restore encryption keys/configuration as well as the database, then reconcile provider/bank activity through the outage before resuming unattended posting. Provider history cannot reconstruct an unrecorded offline cash receipt.

**Gate:** an operator can explain any displayed balance back to original evidence and reproduce a closed period without later status edits rewriting it invisibly.

### 5. Migrate with a verified opening position

Choose a cutover date and collect provider, bank, cash, wallet and unredeemed-voucher evidence. Import legacy facts with deterministic source keys and recorded provenance. Do not manufacture bank receipts from historic manual wallet top-ups. If historical funding is unprovable, flag it and use a reviewed migration/suspense treatment; never bury it as earned revenue.

Backfill and new-event posting must share deduplication rules so their overlap is safe. Run the new ledger in shadow mode, reconcile its opening balances and daily movements, then switch reports and balance authority after exceptions are resolved or explicitly accepted. Preserve originals and signed-off opening reports. After cutover, fix mistakes with linked correcting entries; a rollback must not erase new financial history.

### Minimum acceptance suite

| Scenario | Required observable outcome |
|---|---|
| Webhook repeated 100 times; simultaneous webhook and manual verify | One receipt, one financial effect, and one applicable fulfillment; attempts remain inspectable. |
| Same idempotency key with changed amount, customer, package or operation | Conflict; no additional movement. |
| Two concurrent debits against insufficient combined funds | At most the affordable debit succeeds; cache and journal agree. |
| Same provider-native ID in two providers, accounts, tenants or environments | Correct isolation; no missing receipt or unintended cross-match. |
| Wrong currency/environment/reference; valid partial or excess payment | No incorrect fulfillment; real received money retained and classified for allocation/refund. |
| Full/partial refund; duplicate refund; dispute opened then won/lost | Exact lifecycle postings, capped cumulative refund, correct service policy, no overwritten original receipt. |
| Paid voucher redemption; complimentary voucher; agent-funded voucher | No duplicated cash/revenue and explicit funding provenance. |
| Refund after voucher redemption | Financial correction and policy-appropriate handling of all related grants. |
| Crash before commit, after commit before ACK, and after external side effect | Safe retry; no partial journal or repeated financial effect. |
| Provider initialization timeout or pending verification; missed webhook | Durable unknown/pending state, reconciliation recovery and evidence of resolution. |
| Fee deducted later; split/late settlement; repeated bank import | Correct gross/fee/net allocation and an explainable clearing balance. |
| Lagos midnight, delayed processing, period close and correction | Stable attribution of event, posting and settlement dates. |
| Tamper attempt, tenant deletion, offline restore and event replay | Posted evidence retained, bypass denied/detected, recovered balances reconciled. |

### Verification performed for this research

Existing tests passed for eight packages:

```text
go test ./internal/payments ./internal/paystack ./internal/monnify ./internal/opay \
        ./internal/agents ./internal/retention ./internal/reports ./internal/outbox
```

The existing [report test](../../services/api/internal/reports/service_test.go) checks manually supplied arithmetic, not the SQL joins or the paid-voucher lifecycle. No new tests, live provider calls, database fault-injection tests, production reconciliation, or restore drills were performed. Test success therefore does not contradict the source-level gaps above. This research changes documentation only.

## 8. Decisions to settle before implementation

1. What precisely is being sold: time, data allowance, or availability, and when is the service obligation satisfied?
2. Are agents prepaid resellers, commissioned collectors, or credit customers? Who owns collected cash before remittance?
3. Are wallet credits refundable, transferable, expiring, or restricted to service? How are excess and partial payments handled?
4. Which taxes, fee bearers, discounts, breakage, refunds, and dispute policies apply to each operator?
5. What merchant-account reports/bank statements are available for automated reconciliation, and who owns exceptions and period close?
6. What financial recovery and exception-resolution targets can operations demonstrably meet?

These choices refine posting policies. They do not prevent immediate fixes for duplicate reporting, missing verification fields, unsafe retry outcomes, absent evidence links, and financial operations that cannot be reconciled.
