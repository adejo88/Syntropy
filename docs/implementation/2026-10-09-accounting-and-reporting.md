# Accounting controls and reporting implementation

Date: 2026-10-09. Research: [financial accounting and money integrity](../research/2026-10-09-financial-accounting-controls.md).

The approved policy is **straight-line recognition over the delivered service’s validity period**, using exact cumulative kobo arithmetic. This implementation is an operational accounting ledger for prepaid internet, with an income report, trial balance, source journal, reconciliation exceptions, settlement matching, and expense controls. It does not claim certification, tax compliance, a complete statutory general ledger, or guaranteed absence of financial loss.

## Financial rules now enforced

| Event | Debit | Credit | Timing / evidence |
|---|---|---|---|
| Verified gateway collection | Provider clearing | Deferred service; overpayment to unallocated receipts | Verified native transaction, merchant namespace, environment, NGN currency, reference, amount |
| Underpaid but verified collection | Provider clearing | Unallocated receipts | Preserved as money received; access is not granted |
| Evidenced agent top-up | Bank or cash | Agent prepaid liability | Owner/admin, receipt reference, stable idempotency key |
| Legacy / unsupported manual funding | Unverified funding | Prepaid liability | Explicit review item; never silently asserted to be bank cash |
| Agent voucher issuance | Agent prepaid liability | Deferred service | Atomic with wallet debit and voucher batch |
| Customer auto-renewal | Customer prepaid liability | Deferred service | Atomic with wallet debit and renewal grant |
| Service delivery | Deferred service | Service revenue | Starts when funded service becomes active; exact cumulative allocation over validity |
| Confirmed refund | Unallocated, then undelivered service, then sales returns | Provider clearing | Total refunds cannot exceed collection; no posting for pending refunds |
| Provider settlement | Settlement in transit and provider fees | Provider clearing | Selected receipts, matching account, statement evidence, gross = fee + net |
| Bank matching | Bank | Settlement in transit | Exact net amount, unique bank reference, statement evidence |
| Expense recording | Operating expense | Expense payable | Invoice evidence and stable idempotency key |
| Expense payment | Expense payable | Bank or cash | Evidence; total payments cannot exceed the expense |
| Expense reversal | Expense payable | Operating expense | Actor, reason, append-only correction; does not invent a bank refund |

Amounts remain integer kobo in PostgreSQL and Go. Web forms parse decimal naira without floating-point multiplication. The old P&L/revenue endpoints now read the journal. Top-ups and paid-voucher redemption no longer create additional revenue from the same cash collection.

Journals and lines cannot be edited or deleted. Database constraints require at least two lines and equal debits and credits. Source insertion and its journal happen in the same transaction; a posting failure rolls back the financial mutation. Idempotency keys bind economic payloads, and changed-payload retries conflict. Native provider IDs are scoped by organization, provider, merchant configuration and environment. Changes to public merchant configuration/environment start a new namespace; incompatible old orders remain review items.

The app role can read journals and call the posting function, but cannot directly insert journal lines or mutate financial history. Startup privilege synchronization preserves these restrictions. The database administrator/migration role remains a privileged trust boundary; independently protected backups are still necessary.

## Service delivery and refunds

- Only funded active grants create recognition schedules. Gateway-funded vouchers reference their existing payment; agent vouchers reference wallet-funded inventory. Free/unfunded owner-issued vouchers grant access without creating fictitious revenue.
- The worker recognizes service each minute, in bounded batches. Catch-up divides postings at Africa/Lagos midnight; all reporting uses inclusive Lagos calendar dates. Tests are excluded from financial reports.
- A validity extension preserves already earned amounts and allocates remaining consideration prospectively. Revocation stops the schedule; any remaining deferred amount requires financial disposition rather than silently becoming revenue.
- Refunds preserve receipts, create immutable reversals, reduce future recognition, and distinguish returned earned service. A full refund revokes both direct-payment and voucher-derived grants and enqueues disconnection. Partial refunds do not automatically cancel access.
- Signed webhook events are durable before acknowledgement. Paid notifications enqueue verification; recovery sweeps recent pending orders independently of webhook delivery. Checkout timeouts retain their order and reference for recovery.
- Recovery currently checks up to 30 recent orders per minute, with a five-minute revisit interval and a 30-day creation lookback. Outbox jobs retry up to 25 attempts with capped exponential delay. Errors, dead jobs, late recognition, and unresolved observations appear in reconciliation checks or worker logs.
- Positive provider verification amounts are retained even while payment is incomplete. Monnify `PARTIALLY_PAID` evidence appears in reconciliation and grants no access; it requires review and is not included in booked collections until a final receipt is accepted. See [Monnify verification](https://monnify-docs.playground.monnify.com/docs/collections/manage-payments/verify-transactions).
- Automatic refund posting currently requires normalized **processed Paystack refund evidence** with refund ID, original transaction reference, amount, currency and merchant context. Disputes, ambiguous Monnify/OPay adjustments, missing merchant context, and contradictory/incomplete evidence remain durable review items. A notification alone does not mean a chargeback was finally lost.

## Using the reports

Open **Finance & reporting** (`/admin/pnl`).

1. Select dates. Overview shows earned income, fees, operating result, collections, prepaid liabilities and reconciliation balances. Revenue can also be grouped by day, site, package or sales channel.
2. Select an account to inspect its journal entries, source IDs, effective/recorded timestamps, actor and evidence. Trial balance shows opening and closing balances with debit-positive signs.
3. Export the journal as CSV. Exports use one repeatable-read database snapshot, integer kobo amounts, and neutralize formula-like user text. Above 20,000 journals, narrow the range. Journal browsing uses cursor pagination.
4. In Reconciliation, select unsettled receipts for one merchant account and enter the provider statement’s reference, fees and date. Match the resulting net settlement against the bank statement. Matching records evidence; it does not move funds through a provider or bank API.
5. Record expenses, then record cash/bank payment evidence. Reversing a paid expense can create a debit payable position (money owed back by the supplier); it does not assert that the supplier returned cash.
6. Review exceptions across all dates. Receipt, settlement and expense lists show up to 500 items per date range; exceptions explicitly report truncation above 1,000. No UI dismissal hides a balance discrepancy.
7. An owner/admin may close a completed day after reconciliation. Recognition must catch up first. The close blocks subsequent posting into that period and is itself immutable.

A balanced trial balance proves arithmetic, **not** that every external receipt exists in the app. Compare provider/bank statements and physical cash records to the ledger. Settlement and bank evidence entry is manual; automatic provider settlement imports, bank feeds, dual-person approvals, tax allocation, formal balance sheet/cash-flow statements, credit notes, period reopening and general correction journals are not implemented here.

## Rollout and historical balances

Migrations **000048** and **000049** are forward-only. Their down migrations deliberately refuse to remove money history.

Before production rollout:

1. Take and restore-test a backup and preserve the KMS configuration. Rehearse against a restored database using the migration role and the restricted `syntropy_app` runtime role.
2. Review duplicate receipts per intent and provider identity, malformed legacy dates/amounts, and existing wallet drift. Migration fails on conflicting evidence; do not delete contradictory rows to make it pass. Resolve the evidence under an approved correction plan.
3. Schedule a maintenance window for the historical backfill. It posts old payments, wallet movements and expenses to the ledger transactionally. Legacy sources retain their IDs; undocumented funding is held in unverified accounts.
4. Existing active/expired grants do **not** get invented historical delivery schedules. Revenue reports remain provisional until an accountant reconciles the opening position against receipts, past service delivery and refund evidence. Review and apply any opening corrections through a controlled, balanced migration with source links. This release provides visibility, not an automatic assertion about historical earned income.
5. Deploy the API and worker together, then web and the updated mobile client (expense creation now requires evidence and an idempotency key). Confirm the recognition worker runs, pending payment verification progresses, and finance exceptions are reviewed. Validate one live receipt through grant, recognition, provider settlement and bank match using actual statements.
6. Watch refunds arriving after settlement, negative clearing, revoked contracts with undelivered liabilities, and merchant credential changes. Those require provider-specific review/corrections; do not force them into a mismatched settlement batch.

Late evidence for a closed period is retained and surfaced; it will not silently backdate into the locked period. An accountant must approve a current-period correction using a controlled journal migration. There is intentionally no arbitrary journal-writing HTTP endpoint.

## Recovery controls

The backup script now checks `pg_dump`, compression and gzip integrity separately, uses private temporary files, publishes only a completed archive, and skips retention on dump/upload failure. An optional executable `BACKUP_UPLOAD_COMMAND` receives the archive path as its only argument and must return nonzero on upload failure.

This local script is **not** continuous point-in-time recovery and gzip validation is **not** a restore test. Configure encrypted off-host backups, independent credentials, base backups plus continuous WAL archival, backup-age/failure monitoring, protected KMS recovery, and restore drills for the actual deployment. Choose a documented recovery point/time objective. Synchronous replication may be needed to meet an acknowledged-commit loss target under a defined host-failure scenario; no such production infrastructure was configured or verified by this change. See [PostgreSQL 16 PITR](https://www.postgresql.org/docs/16/continuous-archiving.html) and [replication guarantees](https://www.postgresql.org/docs/16/warm-standby.html).

After recovery, reconcile provider/bank activity through the outage, replay evidence idempotently, and resolve exceptions before resuming unattended financial posting. Provider history cannot reconstruct undocumented offline cash.

## Verification

Integration tests require an explicitly supplied, disposable database whose name ends in `_test`, with all migrations applied:

```sh
cd services/api
FINANCE_TEST_DATABASE_URL='postgres://USER:PASSWORD@HOST/finance_test?sslmode=disable' go test ./internal/accounting ./internal/platform/db -v
go test ./...
```

Tests exercise real PostgreSQL: balanced/immutable journals, changed-payload retries, concurrent wallet top-ups, underpayment holding, partial/full refunds, voucher revenue and access linkage, settlements, bank matching, expense payments/reversals, tenant isolation, test exclusion, period close, cursor browsing and startup privilege preservation. Unit tests cover Lagos dates, CSV formula neutralization and exact decimal parsing. `python3 deploy/compose/backup_test.py` verifies dump/upload failure behavior without connecting to any database.

Local verification completed on 2026-10-09:

- Full Go test suite passed with PostgreSQL 16 integration enabled, including migration of legacy data and startup with the restricted runtime role.
- Web type checking, targeted ESLint, 106 tests, and a production Next.js build passed. The build used an isolated copy to avoid interrupting the existing development server.
- Mobile analysis passed for the changed expense/client files; all 16 page tests passed, including exact decimal-naira expense conversion.
- All three backup failure/success tests passed. The OpenAPI mirrors match, parse, and have no unresolved local references.
- Browser verification created a disposable expense and inspected its balanced journal, actor and source linkage. The CSV endpoint returned both lines with exact integer kobo; unauthenticated access returned 401.

No production migrations, real payments, bank transfers, deployment changes or off-host recovery configuration were performed. Local test infrastructure and synthetic records were isolated from the existing app.

The research notes are the original pre-change assessment; this file describes the implementation and its rollout limits.
