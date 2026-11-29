# Canonical data model and entity relationships

| Field | Value |
|---|---|
| Date | 29 November 2026 |
| Status | Logical model for the revised specification. Not the physical schema in production. |
| Source | `WISP_Billing_SaaS_Master_System_Specification_Go_Revised.md` §§4–8, §12, §21, §27–28 |
| Current physical schema | `docs/design/2026-08-03-syntropy-data-model.md` |
| Product language | `docs/domain/2026-08-03-syntropy-domain-model.md` |

This document is the target shape of the data: which entities exist, what each one owns, and how they relate. It follows the revised specification. It does not replace the August physical schema, and it does not authorize a migration by itself.

Names here are the specification's names. Where the running database already has a table, the physical name is noted once in the mapping at the end. New work uses these names. A column that already exists as `org_id` is the tenant identifier until a reviewed rename.

## 1. Modeling rules

These rules apply to every entity below.

**One writer for each fact.** PostgreSQL holds tenant membership, commercial records, desired entitlements, package versions, financial entries, and desired network configuration. Authentication credentials and authentication sessions stay in the identity provider when Authula is adopted. Payment-provider payloads are evidence. RouterOS and RADIUS are observed network state. A cache, report, or usage aggregate can be rebuilt and is never the only copy of a business decision.

**Tenant boundary.** Every tenant-owned row has a non-null `tenant_id`. A relationship between two tenant-owned rows uses a composite foreign key `(tenant_id, id) → (tenant_id, id)`. A valid UUID from another tenant does not satisfy the key. Platform-owned rows (plan catalog, permission catalog, platform invoices) have no tenant owner, or they name the tenant as the platform's customer through an ordinary foreign key that is not a tenant-scope key.

**Identifiers.** Surrogate primary key is a UUID. Human-facing numbers (invoice number, subscriber number, voucher code, package code, NAS identity) are unique inside the tenant, or platform-wide when the specification says so (tenant slug). Uniqueness is a constraint, not an application check.

**Money.** Amounts are `bigint` minor units. Currency is an ISO code. The exponent is stored on the ledger and on the price that produced the amount. NGN uses exponent 2, so ₦1 is 100. No float column holds money. A ledger transaction stores the sum of its debit lines equal to the sum of its credit lines, in one currency.

**Time.** Instants are `timestamptz` in UTC. A calendar rule stores the IANA timezone that was in force for that calculation. "Monthly" is either a calendar month or a fixed elapsed duration, and the package version says which.

**Status.** A status is a closed set. It changes only through a command that checks the previous state. Generic update of a status column is not part of the model. Derived labels such as invoice overdue and payment fully allocated are computed from dates, allocations, refunds, reversals, and chargebacks.

**History.** Sold package terms, issued invoice lines, and posted ledger lines are immutable. A change inserts a new version, credit note, or reversing transaction. Financial and network history is not removed by `ON DELETE CASCADE`. Parents of that history are archived or tombstoned.

**Three different "states" of a service.** Commercial state lives on the service subscription. Access decision lives on the entitlement. Router outcome lives on the provisioning operation. A paid service with a failed router write remains paid. A session row is evidence that a NAS saw a connection. It does not prove an invoice or an entitlement.

**Optimistic concurrency.** Aggregates that accept concurrent commands carry an integer `version`: tenant, membership, service subscription, invoice draft, voucher, and payment attempt.

**High volume.** Accounting records, health snapshots, heartbeats, notification attempts, and routine job payloads are time-series. They are candidates for partitioning by time. They do not sit in the same write path as the ledger. Posted financial rows are not dropped on a partition schedule.

## 2. Context map

The model is one PostgreSQL database with separate aggregates. A line is a stored identifier, not a shared mutable table.

```text
Identity ──────────── Tenant
   │                    │
   │                    ├── Catalog
   │                    ├── Network inventory
   │                    ├── Subscribers and services
   │                    ├── Vouchers and agents
   │                    └── Subscriber ledger
   │
   └── subject id only, on the link row

Platform catalog ──── Platform subscription ──── Platform ledger
                              │
                              └── bills the Tenant

Network inventory ─── desired state ──► provisioning operation
Observed sessions and accounting ─── attributed to a service, or quarantined

Subscriber ledger ─── allocates a payment to an invoice
Service entitlement ─── cites the payment, voucher, or credit that funded it
```

Identity does not store a tenant role. The platform ledger and the subscriber ledger do not share invoice sequences or account rows.

## 3. Identity and tenancy

A person has one identity. Membership is the only staff relationship to a tenant. There is no second staff-user table.

```mermaid
erDiagram
  IDENTITY ||--o{ PLATFORM_USER_ROLE : "assigned"
  IDENTITY ||--o{ TENANT_MEMBERSHIP : "joins"
  TENANT ||--o{ TENANT_MEMBERSHIP : "has"
  TENANT ||--o{ ROLE : "may define"
  ROLE ||--o{ ROLE_PERMISSION : "grants"
  PERMISSION ||--o{ ROLE_PERMISSION : "catalog"
  TENANT_MEMBERSHIP ||--o{ ROLE_ASSIGNMENT : "holds"
  ROLE ||--o{ ROLE_ASSIGNMENT : "applied as"
  ROLE_ASSIGNMENT ||--o{ LOCATION_SCOPE : "restricted by"
  LOCATION ||--o{ LOCATION_SCOPE : "limits"
  IDENTITY ||--o{ SUPPORT_ACCESS_GRANT : "acts as"
  TENANT ||--o{ SUPPORT_ACCESS_GRANT : "opened on"
  TENANT ||--|| BUSINESS_PROFILE : "described by"
  TENANT ||--o{ TENANT_DOMAIN : "publishes"
  REGISTRATION ||--o| TENANT_PROVISIONING_RUN : "starts"
  TENANT_PROVISIONING_RUN ||--o| TENANT : "creates"
```

| Entity | Key | Attributes that define it | Constraints |
|---|---|---|---|
| Identity | `id` | Provider name, immutable provider subject, display name, status | Unique `(provider, subject)`. No password, TOTP secret, or refresh token. |
| PlatformUserRole | `id` | `identity_id`, role code, valid from/until | Platform roles are not tenant roles. A tenant user cannot insert this row. |
| Registration | `id` | Normalized email, verification state, terms version and accepted-at, source, expiry | Pending registration does not create an active membership. |
| Tenant | `id` | Legal and display name, normalized slug, country, region, default currency, IANA timezone, operational status, retention state | Slug unique platform-wide, case-insensitive, reserved words rejected. Status is `provisioning`, `active`, `restricted`, `suspended`, `deletion_pending`, or `deleted`. |
| BusinessProfile | `tenant_id` | Registered business facts collected at onboarding | One row per tenant. Estimates of subscribers and equipment are profile data, not verification evidence. |
| TenantDomain | `(tenant_id, hostname)` | Hostname, purpose, verification state | Hostname unique platform-wide. |
| TenantMembership | `id` | `tenant_id`, `identity_id`, status, invited/joined/revoked instants | Unique `(tenant_id, identity_id)`. Status is `invited`, `active`, `suspended`, `revoked`, or `expired`. The tenant leaves `provisioning` only while at least one active owner assignment exists. |
| Permission | `code` | Stable `module:action` code | Application-owned catalog. Tenants do not invent codes. |
| Role | `id` | `tenant_id` nullable, name, template flag | Null `tenant_id` is a platform template. A non-null `tenant_id` is a custom role, which the specification places after the initial release. |
| RolePermission | `(role_id, permission_code)` | Grant | A template cannot grant a permission above the catalog. |
| RoleAssignment | `id` | `membership_id`, `role_id`, valid from/until | The role's tenant is null or equal to the membership's tenant. Owner is a role assignment, not a flag on the user. |
| LocationScope | `(role_assignment_id, location_id)` | Allowed location | `location.tenant_id` equals the membership's tenant. Empty scope means tenant-wide only when the role says so. |
| SupportAccessGrant | `id` | Actor identity, tenant, purpose, scope, expiry, approver, status | Status is `requested`, `approved`, `denied`, `active`, `expired`, or `revoked`. It is not a membership. |
| TenantProvisioningRun | `id` | Registration id, idempotency key, step, attempt count, error class | Unique idempotency key. Retry does not insert a second tenant. |

Operational status and SaaS subscription status are different columns on different aggregates. A tenant can be operationally `active` while the platform subscription is `past_due`.

## 4. Platform plans and the subscription that bills the tenant

The platform sells a plan to the tenant. That commercial relationship is not a subscriber service subscription.

```mermaid
erDiagram
  PLAN ||--o{ PLAN_VERSION : "versions"
  PLAN_VERSION ||--o{ PLAN_PRICE : "priced"
  PLAN_VERSION ||--o{ PLAN_LIMIT : "limits"
  TENANT ||--o| TENANT_SUBSCRIPTION : "subscribes"
  PLAN_VERSION ||--o{ TENANT_SUBSCRIPTION : "sold as"
  TENANT_SUBSCRIPTION ||--o{ TENANT_ENTITLEMENT : "effective"
  TENANT_SUBSCRIPTION ||--o{ PLATFORM_INVOICE : "billed by"
```

| Entity | Key | Attributes that define it | Constraints |
|---|---|---|---|
| Plan | `id` | Code, name, public or private, retired at | Code unique. |
| PlanVersion | `id` | `plan_id`, effective from, feature set, trial and grace rules | Immutable once a subscription or invoice references it. |
| PlanPrice | `id` | `plan_version_id`, period (`month` or `year`), amount minor, currency, tax category | One current price per period. Amounts are configuration, not schema constants. |
| PlanLimit | `(plan_version_id, resource)` | Included quantity, hard limit, soft limit, overage behavior | Resource is `subscribers`, `locations`, `routers`, or `staff`. |
| TenantSubscription | `id` | `tenant_id`, `plan_version_id`, status, period start/end, cancel at period end | One open subscription per tenant. Status follows §6.3: `pending`, `trialing`, `active`, `past_due`, `grace_period`, `suspended`, `expired`, `cancelled`. |
| TenantEntitlement | `id` | Subscription id, merged limits and features, inputs version, effective from/until | Rebuildable from plan version, contract, add-ons, and unexpired overrides. The stored row is the last evaluation, with the input versions that produced it. |
| PlatformInvoice | `id` | Tenant as customer, sequence number, status, currency | Sequence is the platform sequence, not the tenant's subscriber-invoice sequence. Issued rows are immutable. |

Subscriber invoices in section 8 use the same invoice shape and a different sequence and ledger.

## 5. Catalog

A package is a stable product. A version is the terms that were sold. A later edit inserts a version. It does not update the version already referenced by a service, voucher batch, or invoice line.

```mermaid
erDiagram
  TENANT ||--o{ SERVICE_PACKAGE : "sells"
  SERVICE_PACKAGE ||--o{ PACKAGE_VERSION : "versions"
  PACKAGE_VERSION ||--o{ PACKAGE_PRICE : "priced"
  PACKAGE_VERSION ||--o{ PACKAGE_AVAILABILITY : "offered at"
  LOCATION ||--o{ PACKAGE_AVAILABILITY : "scopes"
  ROUTER ||--o{ PACKAGE_AVAILABILITY : "scopes"
```

| Entity | Key | Attributes that define it | Constraints |
|---|---|---|---|
| ServicePackage | `id` | `tenant_id`, code, current publication | Unique `(tenant_id, code)`. |
| PackageVersion | `id` | Package id, version number, service type, time model, activation trigger, pre-activation validity, expiry rule, rates, optional quota in bytes, device limit, concurrent-session limit, RouterOS profile mapping | Unique `(package_id, version_number)`. Time model is exactly one of `elapsed`, `calendar`, `fixed_window`, `billing_cycle`. Quota null means unlimited. No zero or negative sentinel. Sold versions are not deleted. |
| PackagePrice | `id` | Version id, amount minor, currency, tax category, effective from/until | The version's currency matches the tenant currency in the initial release. |
| PackageAvailability | `id` | Version id, optional location, router, SSID, channel, customer category, sales channel | Evaluated at sale and again at redemption. Removing a row does not revoke a service already sold. |

Service type in the initial release is hotspot. PPPoE is a later value on the same entity, not a second product table.

## 6. Subscribers and service subscriptions

A subscriber is the tenant's customer record. A login identity is linked only after verification. Expiry is not a subscriber status.

```mermaid
erDiagram
  TENANT ||--o{ SUBSCRIBER : "serves"
  SUBSCRIBER ||--o{ SUBSCRIBER_CONTACT : "reaches"
  SUBSCRIBER ||--o{ SERVICE_ADDRESS : "located at"
  SUBSCRIBER ||--o{ SUBSCRIBER_NOTE : "noted"
  IDENTITY ||--o{ SUBSCRIBER_IDENTITY_LINK : "logs in as"
  SUBSCRIBER ||--o{ SUBSCRIBER_IDENTITY_LINK : "linked"
  SUBSCRIBER ||--o{ SERVICE_SUBSCRIPTION : "buys"
  PACKAGE_VERSION ||--o{ SERVICE_SUBSCRIPTION : "sold under"
  SERVICE_SUBSCRIPTION ||--o{ SERVICE_ENTITLEMENT : "permits"
  SERVICE_ENTITLEMENT ||--o{ NETWORK_BINDING : "bound as"
  SERVICE_SUBSCRIPTION ||--o{ SERVICE_PERIOD : "renewed by"
```

| Entity | Key | Attributes that define it | Constraints |
|---|---|---|---|
| Subscriber | `id` | `tenant_id`, customer number, display name, status | Unique `(tenant_id, customer_number)`. Status is `prospect`, `active`, `inactive`, `suspended`, or `archived`. |
| SubscriberContact | `id` | Subscriber id, channel, address, verified at, consent | Unique verified email or phone is per tenant, not platform-wide. The same phone may exist in two tenants. |
| ServiceAddress | `id` | Subscriber id, location text, effective from/until | History is retained. The current address is the open-ended row. |
| SubscriberNote | `id` | Author membership, body classification, created at | Sensitive notes are a classification, not a second table. |
| SubscriberIdentityLink | `id` | `tenant_id`, subscriber id, identity id, verification method, status | One active link per subscriber. Email equality does not create the link. |
| ServiceSubscription | `id` | `tenant_id`, subscriber id, `package_version_id`, commercial status, billing type, billing anchor, current period, cancellation reason, version | Status is `pending_activation`, `active`, `grace_period`, `suspended`, `expired`, or `cancelled`. `cancelled` has no outgoing transition. Renewal inserts a service period. It does not rewrite the sold version. |
| ServicePeriod | `id` | Subscription id, starts at, ends at, source (payment, voucher, credit, adjustment), source id | The chain of periods is the renewal history. |
| ServiceEntitlement | `id` | Subscription id, decision (`pending`, `permitted`, `denied`, `quota_exhausted`, `time_expired`, `revoked`), validity window, consumed seconds, consumed bytes, policy version | At most one row per subscription in a non-terminal decision. Decision is not the provisioning state. |
| EntitlementOverride | `id` | Entitlement id, decision, reason, actor, expires at | Time-bounded. The evaluation service merges it. It is not a silent edit of the package version. |
| NetworkBinding | `id` | Entitlement id, router id, NAS id, access method, username, desired profile, desired version | Unique `(tenant_id, username)` for the RADIUS username. Hotspot and later PPPoE are values of access method. |
| Device | `id` | Optional subscriber and binding, MAC or CPE identity | Optional in the initial release. Replacement of a device does not retarget another subscriber's sessions. |

Suspending a subscriber does not by itself change service rows. A bulk command or a recorded tenant policy does that, and each service transition is its own row change.

## 7. Network inventory, desired state, and observed state

One router aggregate. The NAS row is the RADIUS projection of that router, not a second device record. One session aggregate. RADIUS fields extend it. They do not form a parallel session table.

```mermaid
erDiagram
  TENANT ||--o{ LOCATION : "operates"
  LOCATION ||--o{ ROUTER : "houses"
  ROUTER ||--o| NAS_DEVICE : "projected as"
  ROUTER ||--o{ ROUTER_CONNECTION : "reached by"
  ROUTER ||--o{ ROUTER_CREDENTIAL_REF : "authenticated by"
  ROUTER ||--o{ ROUTER_PROFILE : "maps"
  NETWORK_CONNECTOR ||--o{ CONNECTOR_CERTIFICATE : "enrolled with"
  TENANT ||--o{ NETWORK_CONNECTOR : "owns"
  ROUTER ||--o{ NETWORK_CONNECTOR : "uses"
  ROUTER ||--o{ ROUTER_DESIRED_STATE : "declares"
  ROUTER ||--o{ ROUTER_OBSERVED_STATE : "reports"
  NETWORK_BINDING ||--o{ PROVISIONING_OPERATION : "applied by"
  ROUTER ||--o{ PROVISIONING_OPERATION : "targets"
  NETWORK_BINDING ||--o{ NETWORK_SESSION : "attributed"
  NETWORK_SESSION ||--o{ ACCOUNTING_RECORD : "measured by"
  ROUTER ||--o{ HEALTH_SNAPSHOT : "observed"
  ROUTER ||--o{ RECONCILIATION_FINDING : "drifts"
```

| Entity | Key | Attributes that define it | Constraints |
|---|---|---|---|
| Location | `id` | `tenant_id`, name, address, timezone override | Unique `(tenant_id, name)` among non-archived rows. |
| Router | `id` | `tenant_id`, `location_id`, name, hardware identity | The canonical device. |
| NASDevice | `router_id` | NAS identifier, RADIUS secret reference | One projection per router. NAS identifier unique platform-wide. Secret material is a credential reference, not a second copy in the session table. |
| NetworkConnector | `id` | `tenant_id`, optional router id, installation id, status | The outbound path that executes commands. |
| ConnectorCertificate | `id` | Connector id, fingerprint, not-before, not-after, revoked at | History of rotation. One non-revoked certificate per connector. |
| RouterConnection | `id` | Router id, method, non-secret endpoint data | The approved method. Secrets are not in this row. |
| RouterCredentialReference | `id` | Router id, key id, purpose | Points at envelope-encrypted material. The plaintext is not a column. |
| RouterProfile | `id` | Router id, name, rate-limit mapping | The profile a package version names. |
| RouterDesiredState | `id` | Router id, monotonic version, declarative document, created from business version | Version increases. Older versions remain for audit. |
| RouterObservedState | `id` | Router id, observed at, method, freshness, document | The latest row is "current" by `observed_at`. Older rows are history. Health is `online`, `degraded`, `offline`, or `unknown`, and it always has `last_observed_at`. |
| ProvisioningOperation | `id` | Binding or router, idempotency key, command, status, attempts | Unique `(tenant_id, idempotency_key)`. Status is `pending`, `applying`, `applied`, `retry_scheduled`, `degraded`, `unknown`, `reconciling`, `failed`, or `cancelled`. A timeout after dispatch becomes `unknown`. `cancelled` is allowed only before dispatch. |
| NetworkSession | `id` | Tenant id nullable until attributed, router id, binding id nullable, NAS session id, started/stopped, MAC, assigned IP | Unique `(nas_device_id, nas_session_id)`. `tenant_id` null means quarantined. Attribution is written only when the binding is reliable. |
| AccountingRecord | `id` | Session id nullable, router id, kind (`start`, `interim`, `stop`), counters, received at | Observation. Not a ledger entry. Raw RADIUS retention is a partition policy. |
| UsageAggregate | `id` | Tenant, optional service, period, bytes, seconds, source version | Rebuildable from accounting records. |
| HealthSnapshot | `id` | Router or connector, observed at, payload | Time-series. Not desired state. |
| ReconciliationFinding | `id` | Router or session, kind, opened at, resolved at | Kind covers drift, unknown, stale session, and conflict. Resolution does not delete the finding. |

## 8. Vouchers and agents

A voucher is four facts, stored as separate columns and references. One status word is not enough, because a voucher can be sold and unredeemed, or redeemed while provisioning is still pending.

```mermaid
erDiagram
  TENANT ||--o{ AGENT_PROFILE : "employs"
  PACKAGE_VERSION ||--o{ VOUCHER_BATCH : "printed from"
  AGENT_PROFILE ||--o{ VOUCHER_BATCH : "owns"
  VOUCHER_BATCH ||--|{ VOUCHER : "contains"
  VOUCHER ||--o| VOUCHER_SECRET : "verified by"
  VOUCHER ||--o{ VOUCHER_ALLOCATION : "assigned"
  AGENT_PROFILE ||--o{ VOUCHER_ALLOCATION : "holds"
  VOUCHER ||--o| VOUCHER_SALE : "sold as"
  COMMISSION_RULE ||--o{ VOUCHER_SALE : "snapshotted"
  VOUCHER ||--o{ VOUCHER_REDEMPTION : "redeemed by"
  VOUCHER_REDEMPTION ||--o| SERVICE_SUBSCRIPTION : "creates"
  AGENT_PROFILE ||--o{ AGENT_LEDGER_ENTRY : "books"
  AGENT_SETTLEMENT ||--o{ AGENT_LEDGER_ENTRY : "closes"
```

| Entity | Key | Attributes that define it | Constraints |
|---|---|---|---|
| AgentProfile | `id` | `tenant_id`, identity or phone reference, status | Agent PIN material stays in the agent credential store named by a reference. It is not an identity-provider password. |
| CommissionRule | `id` | `tenant_id`, rate, effective from/until | The sale copies the rule id and the rate. A later rule edit does not change the sale. |
| VoucherBatch | `id` | `tenant_id`, `package_version_id`, count, owner, generation parameters | Count equals the number of voucher rows. |
| Voucher | `id` | Batch id, code verifier lookup, inventory status, redemption status, uses remaining | Unique code lookup per tenant. Inventory is `generated`, `available`, `allocated`, `sold`, `revoked`, or `expired`. Redemption is `unredeemed` or `redeemed`, plus `uses_remaining` for a reusable product. Revoke does not delete a sale or a service. |
| VoucherSecret | `voucher_id` | Verifier or encrypted secret, authentication mode | One row. The clear code is not stored after generation. |
| VoucherAllocation | `id` | Voucher id, agent id, location id, allocated at, returned at | The open allocation is the one with `returned_at` null. |
| VoucherSale | `id` | Voucher id, agent id, amount minor, currency, sold at, commission snapshot | One sale per voucher in the initial model. Reversal is a financial row, not a delete. |
| VoucherRedemption | `id` | Voucher id, redeemed at, resulting service id | Single-use: at most one. Reusable: at most the sold uses. The insert of the redemption and the service is one transaction. |
| AgentLedgerEntry | `id` | Agent id, amount minor signed, kind (`receivable`, `commission`, `settlement`, `adjustment`), source id | Subledger. It does not post the subscriber revenue ledger by itself. |
| AgentSettlement | `id` | Agent id, entries included, settled at | An entry is in at most one settlement. |

## 9. Subscriber billing and payments

An invoice asks for money. A payment attempt is one try. A payment is confirmed funds. An allocation applies those funds. These are different rows so a failed attempt cannot erase a later provider success, and a paid service cannot be displayed as unpaid because provisioning failed.

Platform invoices use this same shape in a separate table family (`platform_invoices` and so on) with the platform sequence and the platform ledger. The diagram shows the subscriber side.

```mermaid
erDiagram
  SUBSCRIBER ||--o{ INVOICE : "owes"
  SERVICE_SUBSCRIPTION ||--o{ INVOICE : "billed for"
  INVOICE ||--|{ INVOICE_LINE : "itemizes"
  PACKAGE_VERSION ||--o{ INVOICE_LINE : "snapshotted"
  INVOICE ||--o{ CREDIT_NOTE : "corrected by"
  INVOICE ||--o{ PAYMENT_ALLOCATION : "settled by"
  PAYMENT_ATTEMPT ||--o| PAYMENT : "confirms"
  PAYMENT_ATTEMPT ||--o{ PAYMENT_PROVIDER_EVENT : "evidenced by"
  INBOX_MESSAGE ||--o| PAYMENT_PROVIDER_EVENT : "deduped by"
  PAYMENT ||--|{ PAYMENT_ALLOCATION : "applied"
  PAYMENT ||--o{ REFUND : "returned"
  PAYMENT ||--o{ PAYMENT_REVERSAL : "reversed"
  PAYMENT ||--o{ CHARGEBACK : "disputed"
  SUBSCRIBER ||--o| SERVICE_CREDIT_ACCOUNT : "holds"
  SERVICE_CREDIT_ACCOUNT ||--o{ PAYMENT_ALLOCATION : "funded by"
```

| Entity | Key | Attributes that define it | Constraints |
|---|---|---|---|
| Invoice | `id` | `tenant_id`, subscriber id, number, status, currency, issued at, due at | Unique `(tenant_id, number)`. Status is `draft`, `issued`, `partially_paid`, `paid`, `cancelled`, `credited`, or `void`. Issued lines no longer change. `cancelled` is draft-only. Overdue is `issued` or `partially_paid` with `due_at` in the past, not a stored status that an editor can set. |
| InvoiceLine | `id` | Invoice id, description snapshot, quantity, unit amount minor, tax, package version id, service period | Inserted with the invoice. No update after issue. |
| CreditNote | `id` | Invoice id, amount minor, reason, issued at | Does not edit the invoice lines. |
| PaymentAttempt | `id` | `tenant_id`, amount minor, currency, provider, provider reference, status | Unique `(tenant_id, provider, provider_reference)`. Status is `initiated`, `pending`, `succeeded`, `failed`, `cancelled`, or `expired`. A later verified success may move an expired attempt to `succeeded` under the payment rules. Failure does not delete provider events. |
| PaymentProviderEvent | `id` | Attempt id, inbox message id, normalized type, received at | Evidence. The payment row is the internal confirmation. |
| Payment | `id` | Attempt id, amount minor confirmed, currency, confirmed at | One payment per succeeded attempt. Refunded amount is a sum of refund rows, not a rewritten payment amount. |
| PaymentAllocation | `id` | Payment id, target type, target id, amount minor | Target is an invoice or a service-credit funding. Sum of allocations cannot exceed confirmed funds minus refunds, reversals, and lost chargebacks. |
| Refund | `id` | Payment id, amount minor, reason, status | A voluntary return. Distinct from a reversal. |
| PaymentReversal | `id` | Payment id, amount minor, provider reference | Provider or operator reversal. |
| Chargeback | `id` | Payment id, status, opened at, closed at | Workflow. The ledger posts the outcome. The chargeback row is not itself a ledger line. |
| ServiceCreditAccount | `(tenant_id, subscriber_id)` | Balance minor, currency | Optional. Balance equals the posted credit ledger, and the account is a projection of that ledger. |

Invoice numbers come from `document_sequences (tenant_id, series)`, with series `subscriber_invoice` and, on the platform side, a platform-level series. The specification does not require gapless numbers. A void records the gap.

## 10. Ledger

Two ledgers share this shape and do not share rows.

| Ledger | Owner of the accounts | What it records |
|---|---|---|
| `platform` | The platform | SaaS invoices, SaaS payments, SaaS refunds |
| `subscriber` | One tenant | That tenant's subscriber invoices, payments, credits, and agent settlement postings that affect tenant revenue |

```mermaid
erDiagram
  LEDGER_ACCOUNT ||--o{ LEDGER_ENTRY : "receives"
  LEDGER_TRANSACTION ||--|{ LEDGER_ENTRY : "balances"
  LEDGER_TRANSACTION ||--o{ RECONCILIATION_ITEM : "matched"
  RECONCILIATION_RUN ||--|{ RECONCILIATION_ITEM : "finds"
  SETTLEMENT ||--o{ RECONCILIATION_ITEM : "pays out"
```

| Entity | Key | Attributes that define it | Constraints |
|---|---|---|---|
| LedgerAccount | `id` | Scope (`platform` or `subscriber`), `tenant_id` nullable, code, kind (`asset`, `liability`, `income`, `expense`, `equity`) | Unique `(scope, tenant_id, code)`. Platform accounts have null `tenant_id`. Subscriber accounts have a tenant. |
| LedgerTransaction | `id` | Scope, tenant id nullable, source type, source id, posted at, currency | Posted once. The source is the payment, refund, invoice issue, or settlement. |
| LedgerEntry | `id` | Transaction id, account id, direction (`debit` or `credit`), amount minor | Amount is non-negative. Per transaction, sum of debits equals sum of credits. Entries are not updated. A correction is a new transaction. |
| ReconciliationRun | `id` | Provider or bank, period, started at, finished at | One run does not delete an earlier run. |
| ReconciliationItem | `id` | Run id, classification (`match`, `mismatch`, `duplicate`, `missing`, `unresolved`), payment or settlement id | Unresolved items remain queryable. |
| Settlement | `id` | Provider, provider payout reference, amount minor, fee minor, settled at | Unique provider payout reference. Fees are their own ledger lines. |

Agent ledger entries in section 7 are a subledger. When a settlement affects tenant cash or revenue, a subscriber-ledger transaction cites the settlement. The agent row is not reused as that journal line.

## 11. Shared operational records

```mermaid
erDiagram
  TENANT ||--o{ OUTBOX_MESSAGE : "emits"
  TENANT ||--o{ INBOX_MESSAGE : "receives"
  OUTBOX_MESSAGE ||--o{ JOB_EXECUTION : "attempted"
  TENANT ||--o{ NOTIFICATION : "sends"
  SUBSCRIBER ||--o{ SUBSCRIBER_SUPPORT_TICKET : "opens"
  TENANT ||--o{ TENANT_SUPPORT_TICKET : "opens"
  TENANT ||--o{ AUDIT_EVENT : "records"
  TENANT ||--o{ EXPORT_JOB : "requests"
  EXPORT_JOB ||--o| STORED_OBJECT : "writes"
  TENANT ||--o{ IDEMPOTENCY_RECORD : "dedupes"
```

| Entity | Key | Attributes that define it | Constraints |
|---|---|---|---|
| OutboxMessage | `id` | `tenant_id`, aggregate type and id, event type, payload, available at, published at | Written in the same transaction as the business change. |
| InboxMessage | `id` | Provider, external id, payload hash, received at, processed at | Unique `(provider, external_id)`. |
| JobExecution | `id` | Outbox or schedule id, attempt, lease until, result, error | A new attempt is a new row. |
| Notification | `id` | Tenant, template, recipient reference, channel, delivery status | Delivery status is not business status. |
| SubscriberSupportTicket | `id` | Tenant, subscriber, status | Separate aggregate from tenant support. |
| TenantSupportTicket | `id` | Tenant, platform queue, status | Platform staff read this through a support grant, not through tenant membership. |
| AuditEvent | `id` | Actor, tenant nullable, action, outcome, target, at | Append-only. No update, no delete in application roles. |
| ExportJob | `id` | Actor, scope, status, expires at | The file is a stored object. The job is the authorization record. |
| StoredObject | `id` | Bucket key, classification, owner tenant, retention | Metadata only. Bytes live in object storage. |
| IdempotencyRecord | `(tenant_id, actor_id, operation, key)` | Payload hash, result, stored until | The same key with a different hash is a conflict, not a replay. |

## 12. Relationship rules that cross contexts

| From | To | Cardinality | Why the link is stored this way |
|---|---|---|---|
| ServiceSubscription | PackageVersion | many to one, required | The sold terms. The package's later version is a different row. |
| ServiceEntitlement | ServiceSubscription | many to one | History of decisions. One non-terminal decision at a time. |
| NetworkBinding | Router and NASDevice | many to one | Desired network identity of that entitlement. |
| ProvisioningOperation | NetworkBinding | many to one | Each attempt. Applied does not change the payment. |
| NetworkSession | NetworkBinding | many to one, optional | Null binding and null tenant means quarantined. |
| InvoiceLine | PackageVersion | many to one, optional | Snapshot also copied onto the line so a later read does not depend on a join alone. |
| PaymentAllocation | Invoice | many to one, optional | Absent when the allocation funds service credit. |
| ServicePeriod | Payment or VoucherRedemption | many to one, polymorphic source | The period cites the source type and source id. A check constraint limits the type. |
| VoucherRedemption | ServiceSubscription | many to one, optional | Null only while the redeem transaction has not committed. Readers never see that state. |
| Identity | TenantMembership | one to many | The identity provider subject is not a membership. |
| SubscriberIdentityLink | Identity and Subscriber | many to one each | The only path from a login to a subscriber. |
| PlatformInvoice | Tenant | many to one | The tenant is the customer. The row is platform-owned. |
| LedgerTransaction | Payment, Refund, Invoice, Settlement | many to one, by source type | The journal cites the business fact. The business fact does not embed debit and credit columns. |

Polymorphic source columns are used only where the specification already has a closed set of sources (service period, ledger transaction, entitlement funding). Everywhere else the foreign key names the parent table.

## 13. What this model refuses to store twice

| Fact | Stored on | Not stored again as |
|---|---|---|
| Staff membership | TenantMembership and RoleAssignment | A staff-user table or an Authula organization membership used as authority |
| Sold price and duration | PackageVersion plus the invoice line and service period snapshots | A mutable column on ServicePackage |
| Confirmed funds | Payment | A status on the service subscription |
| Access allowed | ServiceEntitlement | The provisioning status, or a RADIUS session |
| Router command outcome | ProvisioningOperation | The invoice |
| Observed connection | NetworkSession and AccountingRecord | A second RADIUS session aggregate |
| Accounting truth | LedgerEntry | An accounting-record counter or a report row |
| Voucher secret | VoucherSecret | The voucher code in clear text on Voucher |
| Router secret | RouterCredentialReference | A plaintext column on Router or NASDevice |

## 14. Integrity checklist

A review of a migration against this model checks:

1. Every tenant-owned table has `tenant_id` and the composite foreign keys in section 1.
2. Every money column is `bigint` minor units with a currency on the same row or on its parent.
3. Issued invoice lines, package versions already referenced, and ledger entries have no `UPDATE` in the application role.
4. Service commercial status, entitlement decision, and provisioning status are three columns on three tables.
5. Voucher inventory status and redemption status are two columns.
6. Session rows can be inserted with a null tenant and a null binding.
7. Platform invoice numbers and subscriber invoice numbers come from different sequences.
8. Identity rows have a provider subject and no credential secret.
9. High-volume observation tables are not foreign-keyed in a way that blocks a ledger write.
10. Deletes of tenants, subscribers, routers, and payments archive or tombstone. They do not cascade through ledger entries, audit events, or issued invoices.

## 15. How this sits on the current database

The August schema is the database the API migrates today. It already contains the hotspot path in fewer tables: `organizations`, `users`, `org_members`, `packages`, `payment_intents`, `payments`, `entitlements`, `vouchers`, `routers`, `sites`, and a journal. Those tables remain valid for the behavior they implement.

This logical model splits several of those tables because the specification requires the split:

| Today's table | Becomes, when a feature needs the distinction |
|---|---|
| `organizations` | Tenant, plus BusinessProfile and the operational status |
| `users` plus identity-provider subject | Identity, with credentials left in the provider |
| `org_members` | TenantMembership plus RoleAssignment |
| `packages` | ServicePackage, PackageVersion, PackagePrice |
| `payment_intents` | PaymentAttempt, and a Payment only after confirmation |
| `entitlements` | ServiceSubscription, ServiceEntitlement, NetworkBinding |
| `vouchers` | Voucher plus inventory and redemption columns, VoucherSale, VoucherRedemption |
| `routers` | Router, NASDevice as its projection, desired and observed state |
| RADIUS accounting tables | AccountingRecord observations, attributed onto NetworkSession |

No feature is required to create the empty tables in one migration. A change adopts the entity when it starts owning that fact, and it keeps the composite tenant key and the immutability rule from the first migration that introduces the table.
