# WISP Billing SaaS Master System Specification — Go

> **Document status:** Authoritative product and architecture baseline  
> **Revision date:** 29 November 2026  
> **Initial commercial scope:** Multi-tenant MikroTik hotspot billing  
> **Later scope:** PPPoE, hosted RADIUS, fixed-wireless operations, and broader ISP management  
> **Architecture:** Go modular monolith, PostgreSQL, transaction-scoped tenant isolation, asynchronous network workers, and separately deployable network services  
> **Dependency status:** Authula, Ent/Atlas, sqlc interoperability, Chi, and Redis/Asynq remain subject to the proofs of concept defined in this document

## Table of contents

1. [Purpose and normative language](#1-purpose-and-normative-language)
2. [Product vision and scope](#2-product-vision-and-scope)
3. [Applications, actors, and access boundaries](#3-applications-actors-and-access-boundaries)
4. [Terminology and domain boundaries](#4-terminology-and-domain-boundaries)
5. [Canonical domain model](#5-canonical-domain-model)
6. [Lifecycle and state machines](#6-lifecycle-and-state-machines)
7. [Registration, tenant onboarding, and provisioning](#7-registration-tenant-onboarding-and-provisioning)
8. [SaaS plans, entitlements, and platform billing](#8-saas-plans-entitlements-and-platform-billing)
9. [Tenant configuration, branding, and domains](#9-tenant-configuration-branding-and-domains)
10. [Locations and network inventory](#10-locations-and-network-inventory)
11. [Secure connectivity and network command execution](#11-secure-connectivity-and-network-command-execution)
12. [Service catalog and package semantics](#12-service-catalog-and-package-semantics)
13. [Subscriber and service management](#13-subscriber-and-service-management)
14. [Hotspot vouchers and sales agents](#14-hotspot-vouchers-and-sales-agents)
15. [Subscriber billing and invoicing](#15-subscriber-billing-and-invoicing)
16. [Payments, ledger integrity, and reconciliation](#16-payments-ledger-integrity-and-reconciliation)
17. [Wallets and service credits](#17-wallets-and-service-credits)
18. [RADIUS, PPPoE, and DHCP-managed services](#18-radius-pppoe-and-dhcp-managed-services)
19. [Sessions, usage accounting, and quota enforcement](#19-sessions-usage-accounting-and-quota-enforcement)
20. [Subscriber and captive portals](#20-subscriber-and-captive-portals)
21. [Identity, staff, and authorization](#21-identity-staff-and-authorization)
22. [Notifications and communications](#22-notifications-and-communications)
23. [Support operations](#23-support-operations)
24. [Reporting and analytics](#24-reporting-and-analytics)
25. [SaaS platform administration](#25-saas-platform-administration)
26. [Technical architecture](#26-technical-architecture)
27. [Transactions, events, jobs, and consistency](#27-transactions-events-jobs-and-consistency)
28. [Database and tenant-isolation design](#28-database-and-tenant-isolation-design)
29. [Security, privacy, and compliance](#29-security-privacy-and-compliance)
30. [APIs, integrations, files, and custom domains](#30-apis-integrations-files-and-custom-domains)
31. [Monitoring, telemetry, and alerting](#31-monitoring-telemetry-and-alerting)
32. [Performance, capacity, and scalability](#32-performance-capacity-and-scalability)
33. [Availability, backup, and disaster recovery](#33-availability-backup-and-disaster-recovery)
34. [Audit trail and system history](#34-audit-trail-and-system-history)
35. [Additional non-functional requirements](#35-additional-non-functional-requirements)
36. [Delivery roadmap](#36-delivery-roadmap)
37. [Initial commercial release definition](#37-initial-commercial-release-definition)
38. [Acceptance criteria and verification matrix](#38-acceptance-criteria-and-verification-matrix)
39. [Operational procedures](#39-operational-procedures)
40. [Assumptions and approval register](#40-assumptions-and-approval-register)
41. [Reference baselines](#41-reference-baselines)

---

## 1. Purpose and normative language

This document is the authoritative system specification for the WISP Billing SaaS platform. It defines product boundaries, domain rules, architecture, security controls, failure behavior, delivery scope, and acceptance requirements. Subsequent product requirements documents, database schemas, API contracts, architecture designs, implementation plans, and test plans MUST remain consistent with this document or record an approved architecture/product decision that changes it.

The key words have the following meanings:

- **MUST / MUST NOT:** mandatory for the applicable release; deviation requires an approved decision.
- **SHOULD / SHOULD NOT:** required unless a documented, reviewed reason justifies an alternative.
- **MAY:** optional or configurable behavior.
- **Initial release or ICR:** the first commercially usable release defined in Sections 36–38.
- **Post-ICR:** a later roadmap capability; it MUST NOT be represented as available in the initial release.

Where a rule is marked **Approval required**, engineering MUST implement the stated conservative default unless Product, Operations, Security, Finance, or Legal approves another rule as indicated in Section 40.

## 2. Product vision and scope

### 2.1 Vision

The platform is a multi-tenant, cloud-hosted management and billing SaaS for WiFi operators, wireless internet service providers, and related internet businesses. It enables an operator to create an isolated workspace, connect supported network equipment securely, sell internet access, collect and reconcile payments, manage subscribers and staff, and operate its business without routine intervention by the SaaS provider.

The long-term platform supports operators ranging from a single-router hotspot business to a multi-location provider with thousands of subscribers, PPPoE services, centralized RADIUS, fixed-wireless infrastructure, and multiple payment channels.

### 2.2 Platform capabilities

The complete product roadmap includes:

- SaaS tenant registration, onboarding, plans, entitlements, subscriptions, and billing;
- tenant business profiles, branding, custom domains, staff, roles, and location scopes;
- subscriber CRM, service addresses, internet services, and service history;
- versioned internet packages, prices, promotions, taxes, and availability rules;
- MikroTik hotspot accounts, vouchers, voucher inventory, sales, and redemption;
- manual and online payments, invoices, receipts, reconciliation, refunds, and adjustments;
- optional tenant-scoped prepaid service credits;
- secure router management, desired-state synchronization, and network monitoring;
- PPPoE, hosted RADIUS, CoA/Disconnect, accounting, and shared quota enforcement;
- subscriber, captive-portal, operator, and platform-administration experiences;
- notifications, support, reports, exports, audit history, and data portability;
- post-ICR fixed-wireless inventory, IPAM, IPv6, DHCP, AP integrations, and field operations.

### 2.3 Initial commercial release boundary

The ICR is deliberately limited to:

1. one supported hotspot operating mode on a documented MikroTik RouterOS compatibility matrix;
2. secure outbound connector-based router management, with tightly controlled direct API access only as an explicitly approved alternative;
3. versioned time-based hotspot packages, with data quotas only if the complete accounting and enforcement acceptance tests in Sections 19 and 38 pass;
4. subscriber management, hotspot services, voucher inventory, voucher sale, redemption, suspension, and reactivation;
5. draft and issued invoices, receipts, manual payments, and one hosted online-payment provider;
6. one payment currency per tenant and one settlement currency per merchant account;
7. tenant onboarding, basic staff roles, audit, trial entitlement, and simple SaaS plan administration;
8. essential notifications, operational monitoring, backups, restore procedures, and failure recovery.

The ICR MUST NOT claim to provide full WISP operations, universal AP management, hosted RADIUS, PPPoE, postpaid usage billing, multi-currency settlement, unrestricted reseller hierarchies, or a general-purpose accounting/ERP system.

### 2.4 Post-ICR scope

Post-ICR releases add capabilities in dependency order:

- additional payment providers and expanded tenant self-service merchant onboarding;
- recurring subscriber billing, proration, dunning, and controlled service credits;
- PPPoE and hosted RADIUS, followed by DHCP-managed and fixed-wireless services;
- advanced location scopes, custom tenant roles, bulk migration, and custom domains;
- CPE inventory, IPAM, IPv6, DHCPv6-PD, wireless-link monitoring, and optional field-service workflows;
- additional AP vendors, scheduled reports, external APIs, and enterprise contracts.

A feature listed in the long-term model does not authorize its premature exposure in an earlier UI or API.

### 2.5 Product exclusions

Unless separately approved and specified, the platform does not:

- execute arbitrary tenant-supplied RouterOS scripts or operating-system commands;
- store card numbers, card security codes, or unregulated payment credentials;
- provide unrestricted anonymous internet access during an authentication outage;
- guarantee universal compatibility with every router, AP, payment provider, or fiscal jurisdiction;
- replace the operator's legal, tax, telecom, safeguarding, or accounting responsibilities;
- act as an open-loop money transmitter or transferable stored-value service.

## 3. Applications, actors, and access boundaries

### 3.1 Applications

The product comprises three logical application experiences over shared application services:

1. **SaaS Platform Administration** — platform tenants, commercial plans, subscriptions, support, infrastructure health, security events, and platform audit.
2. **WISP Operator Portal** — tenant staff managing network, subscribers, products, vouchers, payments, reports, and settings.
3. **Subscriber Portal** — subscriber self-service, package purchase, voucher redemption, payment, usage, service status, and support.

The applications MAY be separate frontends or separately routed areas of a common frontend. This is a UX/deployment decision, not authorization isolation. All authorization MUST be enforced by backend services.

### 3.2 Platform roles

| Role | Responsibility | Default tenant-data access |
|---|---|---|
| Platform Super Administrator | Platform governance and privileged configuration | No routine subscriber access; break-glass only |
| Platform Operations | Tenant provisioning, connectors, infrastructure, and recovery | Operational metadata; scoped support access when approved |
| SaaS Billing Administrator | Platform plans, SaaS invoices, payments, and reconciliation | Tenant commercial records only |
| Customer Success | Onboarding and adoption assistance | Non-sensitive onboarding and usage summaries |
| Platform Support Agent | Tickets and authorized diagnostics | Explicit, time-limited, scoped grant |
| Platform Auditor | Read-only platform and tenant audit/financial evidence | Read-only according to audit scope |

Platform roles MUST NOT be assignable by tenant users. Cross-tenant access MUST use platform permissions and scoped policies rather than an implicit superuser query path.

### 3.3 Tenant roles

| Role | Default responsibility |
|---|---|
| Tenant Owner | Ownership, subscription, security, staff, and data export |
| Tenant Administrator | Delegated tenant administration within owner-defined limits |
| Network Administrator | Approved routers, profiles, synchronization, and sessions |
| Billing Officer | Invoices, payments, reconciliation, and financial reports |
| Cashier | Record eligible manual payments and issue receipts; no refund approval by default |
| Sales Officer | Subscriber registration, package sale, and voucher sale |
| Support Agent | Subscriber support and non-destructive diagnostics |
| Location Manager | Permitted operations at assigned locations |
| Voucher Agent | Assigned voucher inventory and sales; no batch generation by default |
| Read-only User | Authorized reports and records without mutation |

Custom roles are post-ICR unless required by an approved enterprise release. Role templates MUST NOT grant authority beyond the granting user's role-management ceiling.

### 3.4 Subscribers

A subscriber MAY register or be registered by staff and, subject to tenant policy and verification, MAY:

- view service, invoice, receipt, payment, and usage information;
- purchase eligible packages and pay invoices;
- redeem vouchers and renew services;
- view activation, suspension, and provisioning status;
- manage permitted credentials and devices;
- receive notifications and submit support requests;
- exercise applicable privacy and data-portability rights.

A subscriber MUST NOT access another subscriber's records merely by knowing an identifier, username, voucher code, phone number, or public tenant slug.

### 3.5 Access scopes

Authorization decisions MUST consider:

- actor identity and authentication strength;
- platform or tenant membership;
- tenant and membership status;
- permission and role-assignment validity;
- location, router, subscriber, or support scope;
- resource ownership and current state;
- action risk and required step-up authentication;
- tenant entitlement and approved support/break-glass grants.

Menu visibility is never an authorization control.

## 4. Terminology and domain boundaries

| Term | Authoritative meaning |
|---|---|
| Tenant | An isolated ISP/operator workspace and commercial SaaS customer |
| Platform user | Identity with a platform-level role; not implicitly a tenant member |
| Tenant member | Identity holding a membership and one or more tenant roles |
| Subscriber | A customer of a tenant; not the same as a login identity |
| Service subscription | Commercial relationship between a subscriber and an internet product |
| Service entitlement | Computed permission to access a network under stated time, quota, and policy limits |
| Network binding | Association of an entitlement/service with router/NAS identities and configuration |
| Provisioning operation | Durable attempt to make observed network state match desired state |
| Network session | Observed authenticated connection; not proof of a valid invoice or entitlement |
| Package | Versioned commercial and network-access definition sold by a tenant |
| Voucher | Redeemable credential and inventory item; not itself an active session |
| Payment attempt | One attempt to obtain funds through a provider or manual workflow |
| Payment | Confirmed funds received, independent of how they are allocated |
| Allocation | Application of payment value to an invoice or eligible purpose |
| Service credit | Tenant-scoped ledger value usable only under configured service rules |
| NAS | Network access server, normally a RouterOS router in the initial architecture |
| Desired state | Versioned network configuration derived from authoritative business state |
| Observed state | Configuration and session data actually read from network equipment |
| Outbox | Durable database record guaranteeing eventual publication of a committed event/job |
| Inbox | Durable record of an external event used for idempotent processing |
| Minor unit | Smallest currency unit, such as kobo for NGN, interpreted using currency exponent |

### 4.1 Source-of-truth rules

- PostgreSQL is authoritative for tenant membership, commercial records, desired entitlements, package versions, financial entries, and desired network configuration.
- Authula, if adopted, is authoritative for authentication credentials and authentication sessions; it is not automatically authoritative for WISP business authorization.
- The payment provider is evidence of provider-side transaction state. The platform's verified and reconciled payment record is authoritative for internal accounting.
- RouterOS/RADIUS is authoritative for observed sessions and observed device configuration.
- Accounting records are observations, not automatically immutable financial truth. Corrections and reconciliations MUST remain traceable.
- No UI cache, Redis value, search projection, or analytics aggregate MAY be the sole source of a business-critical decision.

### 4.2 Commercial versus network state

Payment success, service eligibility, and router provisioning are related but distinct. The platform MUST represent and display them separately. A paid service whose router is unavailable MUST NOT be represented as an unpaid service or a failed payment.

## 5. Canonical domain model

### 5.1 Aggregate boundaries

The principal business hierarchy is:

```text
Tenant
├── Members, Roles, Permissions, LocationScopes
├── BusinessProfile, Branding, Domains, Settings
├── Locations
├── Routers / NASDevices / Connectors
├── PackageVersions and Prices
├── Subscribers
│   └── ServiceSubscriptions
│       ├── ServiceEntitlements
│       │   └── NetworkBindings
│       │       └── ProvisioningOperations
│       ├── Invoices and BillingSchedules
│       └── Sessions and UsageObservations
├── VoucherBatches, Vouchers, Sales, Redemptions
├── PaymentAttempts, ProviderEvents, Payments, Allocations
├── LedgerAccounts and LedgerEntries
├── SupportTickets
└── AuditEvents
```

A network session is linked to the subscriber and service where attribution is reliable. Unknown or ambiguous sessions MUST be quarantined for reconciliation rather than assigned across tenants by guesswork.

### 5.2 Core identity and tenant entities

| Entity | Ownership and purpose |
|---|---|
| Identity | Authentication identity reference; no tenant-owned password duplication |
| PlatformUserRole | Platform-role assignment and validity window |
| Tenant | Workspace lifecycle, ownership, region, currency, and retention state |
| TenantMembership | Joins identity to tenant; status and revocation |
| Role | Platform-owned template or tenant-owned custom role |
| Permission | Application-defined permission catalog entry |
| RoleAssignment | Assigns a role to a membership with optional scope |
| LocationScope | Explicit location restriction attached to a role assignment |
| SupportAccessGrant | Time-limited, scoped platform support access |
| TenantEntitlement | Effective SaaS features and limits derived from plan/contract |
| TenantProvisioningRun | Durable onboarding/provisioning saga and attempt history |

`TenantMembership` is the only canonical staff-membership entity. There is no independent `StaffUser` source of truth.

### 5.3 Subscriber and product entities

| Entity | Purpose |
|---|---|
| Subscriber | Tenant-owned CRM record |
| SubscriberIdentityLink | Verified link between a login identity and subscriber |
| SubscriberContact | Phone, email, preferred channel, verification and consent metadata |
| ServiceAddress | Service location and address history |
| SubscriberNote | Authorized operational notes with sensitivity classification |
| ServicePackage | Stable product identity and current publication status |
| PackageVersion | Immutable commercial/network terms effective for sale |
| PackagePrice | Versioned amount, currency, tax category, and effective dates |
| PackageAvailability | Location, router, SSID, channel, and customer-category rules |
| ServiceSubscription | Commercial subscription to a package version |
| ServiceEntitlement | Current access decision inputs, validity, counters, and policy version |
| NetworkBinding | Router/NAS, hotspot/PPPoE identity, profile, IP/MAC, and desired version |
| Device | Optional subscriber CPE/MAC/device binding; fixed-wireless detail post-ICR |

A service MUST retain the package version under which it was sold. Editing a package creates a new version and MUST NOT rewrite previously sold terms.

### 5.4 Network entities

| Entity | Purpose |
|---|---|
| Location | Business/network site |
| Router | Canonical physical or logical RouterOS device |
| NASDevice | RADIUS-facing projection/configuration of a router or other NAS |
| NetworkConnector | Canonical outbound connector installation and tenant binding |
| ConnectorCertificate | Enrollment, certificate fingerprint, rotation, and revocation |
| RouterConnection | Approved connectivity method and non-secret configuration |
| RouterCredentialReference | Reference to encrypted least-privilege credentials |
| RouterProfile | Validated rate-limit/queue/profile mapping |
| RouterDesiredState | Versioned declarative configuration projection |
| RouterObservedState | Last verified configuration and observation time |
| ProvisioningOperation | Durable command/workflow and idempotency identity |
| NetworkSession | Canonical observed session across hotspot/PPPoE |
| AccountingRecord | Raw/normalized start, interim, stop, and NAS lifecycle observations |
| UsageAggregate | Derived tenant/service/session usage over a period |
| HealthSnapshot | Time-bounded router/AP/connector observation |
| ReconciliationFinding | Drift, unknown state, stale session, or conflict requiring handling |

There MUST NOT be parallel canonical `Router`, `NetworkConnector`, `Session`, or `RADIUSSession` tables with overlapping ownership. RADIUS-specific fields MAY be extensions of canonical entities.

### 5.5 Voucher and agent entities

| Entity | Purpose |
|---|---|
| VoucherBatch | Generation parameters, package version, count, owner, and policy |
| Voucher | Unique credential reference, inventory state, and redemption state |
| VoucherSecret | Protected secret material or verifier, according to authentication mode |
| VoucherAllocation | Assignment of inventory to an agent/location |
| VoucherSale | Sale terms and agent/customer attribution |
| VoucherRedemption | Atomic redemption evidence and resulting service |
| AgentProfile | Sales-agent identity and status |
| AgentLedgerEntry | Cash receivable, settlement, adjustment, and commission subledger |
| AgentSettlement | Traceable settlement of eligible agent ledger entries |
| CommissionRule | Effective-dated commission terms snapshotted at sale |

### 5.6 Financial entities

| Entity | Purpose |
|---|---|
| Invoice | Draft or immutable issued commercial demand |
| InvoiceLine | Snapshotted product, period, quantity, price, tax, and discount |
| CreditNote | Traceable credit/correction against an issued invoice |
| PaymentAttempt | One manual/provider attempt and its state history |
| PaymentProviderEvent | Provider-specific normalized payment evidence linked to the canonical inbox record |
| Payment | Confirmed funds and allocation/refund summary |
| PaymentAllocation | Application of payment to invoice or permitted purpose |
| Refund | Voluntary return of confirmed funds |
| PaymentReversal | Provider/manual reversal distinct from a voluntary refund |
| Chargeback | Disputed/reversed payment workflow where supported |
| LedgerAccount | Tenant-scoped account for double-entry subledger |
| LedgerTransaction | Balanced atomic financial event with source reference |
| LedgerEntry | Debit/credit line in integer minor units |
| ReconciliationRun | Provider/bank/internal comparison execution |
| ReconciliationItem | Match, mismatch, duplicate, missing, or unresolved evidence |
| Settlement | Provider settlement/payout and associated fee evidence |
| ServiceCreditAccount | Optional tenant/subscriber-scoped prepaid credit account |

SaaS platform billing and subscriber billing MUST use separate ledgers, invoice sequences, permissions, and reports even when they reuse common financial primitives.

### 5.7 Shared operational entities

| Entity | Purpose |
|---|---|
| OutboxMessage | Committed asynchronous work/event awaiting publication |
| InboxMessage | External callback/event deduplication and processing |
| JobExecution | Attempt, lease, result, error, and replay metadata |
| Notification | Template-rendered communication and delivery state |
| SubscriberSupportTicket | Tenant-to-subscriber support |
| TenantSupportTicket | Tenant-to-platform support |
| AuditEvent | Append-only privileged/business/security history |
| ExportJob | Authorized asynchronous export and expiration |
| StoredObject | Object-storage metadata, classification, and ownership |
| IdempotencyRecord | Actor/tenant/operation key, payload hash, and result |

Support tickets for subscribers and tenants MAY share implementation primitives but MUST remain separate aggregates and authorization boundaries.

## 6. Lifecycle and state machines

### 6.1 General state rules

- State transitions MUST be explicit commands with authorization, preconditions, atomic persistence, and audit events.
- Status fields MUST NOT be independently editable through generic CRUD endpoints.
- Derived states such as invoice overdue or payment fully allocated MUST be computed or updated through controlled financial operations.
- Every state machine MUST define permitted transitions, terminal states, reversal/correction behavior, and worker replay behavior.
- Timestamps MUST be stored as UTC instants. Calendar state uses the configured IANA timezone and retains the applicable zone/rules where necessary.

### 6.2 Tenant operational lifecycle

Tenant operational status is independent of its SaaS subscription status:

```text
Provisioning → Active → Restricted → Suspended → Active
      │           │          │            │
      └───────────┴──────────┴────────────┴──→ DeletionPending → Deleted
```

- **Provisioning:** workspace saga incomplete; ordinary network operations disabled.
- **Active:** normal operation subject to entitlements.
- **Restricted:** read-only or limited management due to commercial/security controls.
- **Suspended:** privileged management and new provisioning disabled under policy.
- **DeletionPending:** retention/deletion workflow running; no ordinary access.
- **Deleted:** approved logical deletion/anonymization completed; tombstone and legally retained evidence remain.

A tenant MUST have at least one active owner before leaving provisioning. Owner removal, membership revocation, and deletion MUST preserve this invariant or initiate an approved ownership-transfer workflow.

### 6.3 SaaS subscription lifecycle

```text
Pending → Trialing → Active ↔ PastDue → GracePeriod → Suspended
   │         │         │          │          │           │
   │         └─────────┴──────────┴──────────┴───────────┴→ Expired
   └──────────────────────────────────────────────────────→ Cancelled
Active → Cancelled
```

`PastDue` and `GracePeriod` MAY coexist commercially as flags internally, but the public state model MUST have one deterministic precedence. Payment success activates or renews only the intended subscription period. Cancellation prevents future renewal and MUST NOT delete data immediately.

The default tenant-suspension network policy is **management-plane suspension**:

- existing paid subscriber services continue under their existing entitlement;
- new sales, renewals, credential changes, and network provisioning stop after the configured enforcement point;
- no mass disconnect is triggered merely because the tenant's SaaS payment failed;
- emergency security suspension MAY deny network changes and revoke platform connectors without changing subscriber access;
- deliberate subscriber-network shutdown requires a separate approved operation with warning and audit.

### 6.4 Subscriber lifecycle

```text
Prospect → Active ↔ Inactive
Active ↔ Suspended
Prospect/Active/Inactive/Suspended → Archived
Archived → Active only through authorized restoration
```

Subscriber `Expired` is not a CRM status. Expiry belongs to a service or entitlement. Suspending a subscriber suspends related services only when the operator chooses an explicit bulk action or an approved tenant policy requires it.

### 6.5 Service subscription lifecycle

```text
PendingActivation → Active ↔ GracePeriod
Active ↔ Suspended
Active/GracePeriod/Suspended → Expired
PendingActivation/Active/GracePeriod/Suspended → Cancelled
Expired → Active through renewal/reactivation under policy
Cancelled → no transition; create a new service unless an approved reversal applies
```

Each service stores its commercial state, billing type, current package version, billing anchor, current period, cancellation reason, and version. The commercial state alone MUST NOT be used as proof that RouterOS configuration was applied.

### 6.6 Entitlement and provisioning states

Entitlement evaluation produces one of:

```text
Pending | Permitted | Denied | QuotaExhausted | TimeExpired | Revoked
```

The evaluation inputs include service state, paid/credit terms, validity window, consumed time/data, concurrent-session policy, tenant safety policy, and manual override. Overrides MUST be scoped, reason-coded, time-limited where appropriate, and audited.

Provisioning state is independent:

```text
Pending → Applying → Applied
   │          ├→ RetryScheduled → Applying
   │          ├→ Degraded       → Applying
   │          ├→ Unknown        → Reconciling → Applied/Degraded/Failed
   │          └→ Failed
   └──────────→ Cancelled only if not dispatched
```

A timeout after dispatch produces `Unknown`, not automatic `Failed`. The worker MUST read/reconcile network state before retrying a potentially non-idempotent operation.

### 6.7 Voucher dimensions

A voucher has independent dimensions rather than one overloaded status:

- **Inventory:** `Generated`, `Available`, `Allocated`, `Sold`, `Revoked`, `Expired`.
- **Redemption:** `Unredeemed`, `Redeemed`; reusable products additionally track permitted uses separately.
- **Service:** reference to zero or more created services/sessions according to product policy.
- **Financial:** reference to a sale and any reversal/credit; never inferred from redemption.

A sold voucher MAY be unredeemed. A redeemed voucher MAY have a provisioning-pending service. Revoking an already redeemed voucher MUST NOT silently delete the service or financial sale; the operator MUST choose a separate service revocation/refund action.

### 6.8 Invoice and payment states

Invoice states:

```text
Draft → Issued → PartiallyPaid → Paid
Issued/PartiallyPaid → Overdue according to due date
Draft → Cancelled
Issued/PartiallyPaid/Overdue → Credited or Void only under jurisdiction-approved rules
```

Payment-attempt states:

```text
Initiated → Pending → Succeeded | Failed | Cancelled | Expired
```

Payment financial summaries are derived from confirmed funds, allocations, refunds, reversals, and chargebacks. The diagram shows ordinary attempt transitions. A verified late provider success MAY transition an eligible attempt—including an expired attempt—to `Succeeded` only under the exceptional rules in Section 16.6. A recorded failure, cancellation, or expiry MUST NOT erase subsequent provider evidence.

### 6.9 Connector and router health

Connectivity health (`Online`, `Degraded`, `Offline`, `Unknown`) is observational and MUST include `last_observed_at`, method, and freshness threshold. Router management reachability does not prove WAN health or subscriber service quality.

## 7. Registration, tenant onboarding, and provisioning

### 7.1 Registration data

Registration collects:

- full name, business name, email, phone, country, and state/region;
- password or supported external identity flow;
- business type, approximate subscribers, existing equipment, and optional referral;
- accepted terms/privacy document versions, acceptance timestamp, and evidence metadata.

Data collection MUST follow minimization. Equipment and subscriber estimates are onboarding aids, not identity-verification evidence.

### 7.2 Registration sequence

The canonical sequence is:

1. create a pending registration and identity challenge;
2. verify email; verify phone when required by risk, tenant policy, or enabled OTP features;
3. record terms/privacy acceptance;
4. create or link the authentication identity in a pending/unverified state;
5. start tenant provisioning;
6. activate membership only after required verification and provisioning succeed;
7. start the trial at the defined entitlement timestamp;
8. redirect to onboarding with resumable progress.

This reconciles identity creation with verification: an identity record MAY exist before verification, but it MUST NOT gain ordinary tenant access until required verification is complete. Email verification is mandatory in ICR. Mandatory phone verification for every registration is **Approval required**; the default is risk-based phone verification because SMS delivery cannot be allowed to orphan otherwise valid registrations without recovery support.

### 7.3 Provisioning saga

Tenant provisioning is a durable, idempotent saga:

```text
PendingRegistration
  → IdentityReady
  → TenantCreated
  → DefaultsCreated
  → OwnerAssigned
  → TrialEntitlementCreated
  → PortalInitialized
  → Active
  ↘ FailedRetryable / FailedManualReview
```

The run creates:

- tenant ID and unique normalized slug;
- business profile, default location, regional settings, and invoice/receipt sequences;
- owner membership and system role templates;
- default billing, network-safety, notification, retention, and portal settings;
- trial subscription and entitlements;
- onboarding progress and initial audit records.

Each step uses stable idempotency keys. Retry MUST NOT duplicate tenants, memberships, roles, subscriptions, sequences, or notifications. Cross-system identity failures are reconciled by the saga; no assumption of a distributed transaction is permitted. Orphaned identities/workspaces MUST appear in an operations queue.

### 7.4 Slug and numbering rules

- Slugs are normalized, case-insensitively unique within the platform, and reserved-word protected.
- Public slugs are not authorization credentials.
- Number sequences are tenant-scoped and use database-safe allocation under concurrency.
- Financial-number uniqueness is enforced by constraint. Legal gaplessness is jurisdiction-specific and MUST NOT be assumed; approved cancellation/void evidence explains gaps where required.

### 7.5 Trial and onboarding

Default trial terms are:

- 14 consecutive 24-hour periods from the recorded UTC trial start, unless a plan explicitly defines a tenant-local calendar trial;
- no card required;
- core ICR functionality within stated subscriber/router/staff limits;
- configurable reminders at 7, 3, and 1 day before expiry, at expiry, and during grace;
- one trial per verified business by default, subject to abuse controls and authorized extension.

Trial extension changes the entitlement expiry through an audited command; it MUST NOT rewrite historical subscription events. Onboarding tracks registration, verification, business profile, secure router connection, first package, payment configuration, first voucher, first activated subscriber, and paid SaaS conversion.

## 8. SaaS plans, entitlements, and platform billing

### 8.1 Plan model

A SaaS plan is versioned and effective-dated. It contains:

- code, name, public/private status, and retirement date;
- monthly/annual prices, currency, tax category, and minimum fee;
- included subscribers, locations, routers, and staff;
- hard limits, soft limits, and overage behavior;
- feature flags and add-ons;
- trial, discount, proration, grace, and billing-cycle rules;
- enterprise-contract overrides with effective dates.

Existing subscriptions retain their plan version until an explicit migration or effective-dated change. Editing a plan MUST NOT recalculate issued invoices retroactively.

Illustrative commercial tiers MAY be offered as Starter, Growth, Business, and Enterprise, but prices and limits are configuration rather than schema constants. No NGN or USD amount in this specification is a mandatory commercial default.

### 8.2 Entitlement evaluation

Effective tenant entitlement is the deterministic merge of:

1. active plan version;
2. enterprise contract;
3. purchased add-ons;
4. approved trial or promotional override;
5. temporary support adjustment with expiry.

Merge precedence and conflict behavior MUST be defined in the entitlement service. Enforcement occurs at the backend action boundary and in relevant jobs. Frontend hiding is supplemental.

Limit rules MUST define:

- whether existing resources are grandfathered after downgrade;
- whether new resources are blocked when already over limit;
- treatment of in-flight provisioning and payment operations;
- soft-warning thresholds and notification recipients;
- behavior for deleted/archived resources and historical sessions.

Default downgrade behavior is to preserve existing resources but block creation beyond the new limit until usage returns below it. Unsafe automatic deletion or router removal is prohibited.

### 8.3 Platform billing models

The platform MAY support:

- fixed monthly or annual subscriptions;
- subscriber-based and graduated/tiered pricing;
- included subscribers and overage charges;
- minimum fees and custom enterprise contracts;
- trials, promotions, add-ons, credits, and configurable proration.

Every calculation uses versioned pricing and integer minor units/fixed-point rates. It records inputs, pricing version, rounding, and resulting lines so the invoice can be reproduced.

### 8.4 Billable subscriber rule

The default billable unit is a distinct non-archived tenant subscriber meeting the selected measurement rule, regardless of how many services that subscriber has. The default status inclusion is:

- active subscriber: included;
- trial subscriber: included only if plan configuration says so;
- suspended/inactive/archived: excluded from end-of-period count, subject to the measurement method.

To prevent temporary status manipulation, monthly billing MUST NOT rely on an unexplained single mutable snapshot. Supported methods are:

- daily peak;
- daily average using documented rounding;
- end-of-period snapshot with an auditable daily status history.

The default for usage-based platform billing is **daily peak** unless the commercial contract states otherwise. Daily measurements are immutable after invoice issuance except through a documented credit/rebill workflow.

### 8.5 SaaS invoice and payment lifecycle

The scheduler:

1. selects due subscriptions using tenant-local billing anchors and UTC execution timestamps;
2. calculates usage from immutable measurements;
3. creates one deterministic invoice per subscription, period, and invoice type;
4. applies versioned discounts, taxes, credits, and rounding;
5. issues the invoice and attempts eligible automatic payment;
6. records attempts and applies only verified payments;
7. applies dunning/grace restrictions according to policy;
8. sends deduplicated notifications;
9. schedules reconciliation and failed-payment tasks.

The uniqueness key includes tenant, subscription, period start, period end, and invoice type. Worker overlap MUST NOT create duplicate invoices.

### 8.6 Suspension, reactivation, cancellation, and retention

- Failed SaaS payment changes commercial state; it does not alter subscriber financial records.
- The owner retains subscription, payment, export, and legally required access during restriction where safe.
- Reactivation verifies payment and entitlement, then reconciles management-plane permissions without assuming all router configuration is current.
- Cancellation stops future renewal but retains data according to the published retention schedule.
- Tenant deletion requires owner/platform authorization, a waiting period where configured, export opportunity, dependency checks, and an auditable deletion/anonymization report.
- Financial, security, and legally retained records are handled under their specific schedules rather than indiscriminately erased.

---

## 9. Tenant configuration, branding, and domains

### 9.1 Business profile

Each tenant owns:

- business, trading, and legal names;
- logo, contact details, address, country, state/region, city, and website;
- default ISO currency, IANA timezone, locale, and phone format;
- optional tax registration and jurisdiction-specific invoice metadata;
- support contacts, terms, invoice/receipt numbering, and document footer;
- billing, grace, suspension, retention, and notification preferences.

Changes that affect issued documents or active services apply prospectively unless an approved correction explicitly states otherwise. Issued invoices retain their historical business/tax snapshots.

### 9.2 Branding

A tenant MAY customize:

- logo, colors, portal title, login/captive-portal content, and support footer;
- voucher, invoice, and receipt layouts from approved templates;
- email/SMS templates using an allowlisted variable catalog;
- SMS sender ID where the provider and jurisdiction support it;
- portal domains and approved tenant-controlled links.

Templates MUST be rendered with contextual escaping. Raw arbitrary HTML, JavaScript, template functions, and server-side filesystem/network access are prohibited. Uploaded logos and documents follow Section 30 file controls.

### 9.3 Domains

Custom domains are post-ICR unless deliberately included in an enterprise release. The implementation MUST support:

- domain ownership verification before activation;
- automated certificate issuance, renewal, and revocation;
- canonical host-to-tenant mapping independent of client-supplied tenant IDs;
- Host-header validation and protection against cache/cookie cross-tenant leakage;
- secure redirect behavior and captive-portal return URL allowlisting;
- domain removal, takeover prevention, and certificate monitoring.

A domain selects a tenant experience; it does not prove membership or subscriber identity.

## 10. Locations and network inventory

### 10.1 Locations

A location contains:

- name, code, address, optional GPS coordinates, and IANA timezone;
- description, status, assigned managers, routers, APs, and service addresses;
- package availability and operational notification routing;
- creation/archival history.

Archiving a location with active services requires an explicit migration or blocking decision. Location deletion MUST NOT orphan historical financial or network evidence.

### 10.2 Routers

The initial supported router family is MikroTik RouterOS. Each router record contains:

- tenant, location, display name, stable internal ID, and RouterOS identity;
- model, serial/board identity where available, RouterOS version, and compatibility status;
- management address visible only to authorized roles;
- connectivity method, connector association, credential reference, and API port;
- desired/observed configuration versions and last reconciliation result;
- last successful connection, synchronization, observed uptime, CPU, and memory;
- operational health, maintenance state, and connection error classification.

Management addresses, secrets, detailed router logs, and configuration snapshots are sensitive network data with separate permissions from ordinary subscriber CRM access.

### 10.3 RouterOS compatibility

The platform maintains a tested compatibility matrix containing:

- supported RouterOS major/minor ranges;
- API/API-SSL behavior and required router services;
- hotspot profile and user-manager/local-user mode;
- rate-limit, address-list, queue, IP-binding, and RADIUS capabilities used;
- certificate/RadSec support where applicable;
- known defects, migration procedures, and unsupported features.

Onboarding MUST block or clearly warn on an untested version according to policy. Automatic router OS upgrades are not an ICR capability.

### 10.4 Access points and fixed-wireless inventory

The core ICR does not promise AP management. AP records MAY be informational network associations, with basic monitoring only where a separately accepted integration exists. Universal configuration of MikroTik, Grandstream, TP-Link, Ubiquiti, or other APs is not promised.

Post-ICR fixed-wireless inventory MAY include:

- CPE serial/MAC, manufacturer, model, firmware, ownership, and subscriber assignment;
- associated AP/radio, SSID, VLAN, frequency/channel, and installation history;
- RSSI, SNR, link quality/CCQ, throughput, and last observed values;
- towers, links, topology, and maintenance records.

A vendor appears on the supported list only after capability-specific integration and acceptance tests.

### 10.5 IPAM, DHCP, and IPv6

Post-ICR IPAM MUST model:

- IPv4/IPv6 prefixes, addresses, pools, allocations, reservations, and conflicts;
- VLANs, service associations, NAS/location ownership, and history;
- static-IP assignment uniqueness within the applicable routing domain;
- DHCP reservations/leases and MAC/device binding for DHCP-managed services;
- IPv6 delegated prefixes and DHCPv6-PD lifecycles;
- optional CGNAT/public-IP/port-range correlation with synchronized timestamps and restricted retention.

Until these rules and tests exist, assigning an arbitrary static IP text field MUST NOT be represented as complete IPAM.

## 11. Secure connectivity and network command execution

### 11.1 Connectivity decision

The default ICR connectivity method is an outbound secure connector installed in the operator's network. Direct API connectivity is an exception requiring Security and Operations approval.

The connector:

1. enrolls using a short-lived, single-use enrollment code;
2. receives a unique identity bound to exactly one tenant;
3. establishes an outbound mutually authenticated TLS connection;
4. authenticates every command envelope and validates tenant, router, operation, and expiry;
5. maintains heartbeat/version/capability metadata;
6. supports certificate rotation, revocation, upgrade, and safe re-enrollment;
7. buffers only explicitly approved non-secret operational metadata during short outages.

Connector private keys MUST be generated/stored on the connector where practical and MUST NOT be included in ordinary backups, logs, support tickets, or browser responses.

### 11.2 Direct RouterOS API exception

Where approved, direct connectivity MUST use one of:

- a private WireGuard or equivalently protected management tunnel; or
- RouterOS API-SSL with a validated certificate, modern TLS settings, source allowlisting, and restricted management interfaces.

Unencrypted public API access, anonymous Diffie-Hellman API-SSL, broad `0.0.0.0/0` management exposure, and full-admin API users are prohibited. RouterOS API credentials MUST be least-privilege, unique per platform integration, encrypted, rotatable, and never returned after initial secure setup.

A manual configuration mode MAY provide validated setup instructions and later record reconciliation evidence. It MUST be clearly labelled as non-automated: it does not claim live health, guaranteed provisioning, or automatic activation, and generated instructions cannot contain arbitrary platform-executed scripts.

### 11.3 Command allowlist

Users request business operations, not arbitrary CLI. Approved ICR operation templates include:

- test connection and read capabilities;
- read router health, selected configuration, hotspot users, active sessions, and allowlisted sanitized logs where supported;
- create/update/disable/enable a hotspot identity;
- apply an approved hotspot profile/rate-limit mapping;
- disconnect an identified session;
- synchronize/reconcile a declared configuration projection;
- verify managed configuration and detect drift.

Each template defines allowed parameters, validation, required permission, RouterOS version support, idempotency behavior, timeout, retry classification, and expected observed state. Arbitrary scripts, shell commands, file reads, package changes, and unrestricted configuration paths are forbidden.

### 11.4 Durable command workflow

```mermaid
flowchart TD
    A[Authorized business request] --> B[Validate tenant, scope, entitlement, parameters]
    B --> C[Persist desired state, operation, idempotency key, and outbox]
    C --> D[Commit PostgreSQL transaction]
    D --> E[Outbox dispatcher publishes work]
    E --> F[Connector/network worker leases operation]
    F --> G[Validate envelope and execute approved template]
    G --> H[Read observed state where required]
    H --> I[Persist result, observed version, and audit]
    I --> J[Update service/provisioning projection and notify]
```

Creating the operation and outbox message is atomic. Queue publication is not part of the business transaction. Workers assume at-least-once delivery and use database uniqueness/leases to prevent unsafe duplicate effects.

### 11.5 Idempotency and retry

- A business operation has a tenant-scoped idempotency key and payload hash.
- Reusing a key with a different payload is rejected.
- Retriable errors use bounded exponential backoff with jitter and a dead-letter/manual-review terminal path.
- Authentication, authorization, invalid-parameter, unsupported-version, and permanent conflict errors are not blindly retried.
- Timeouts after dispatch produce `Unknown`; workers reconcile before retry.
- Per-router serialization is used where concurrent commands could conflict.
- Rate limits apply per tenant, actor, router, and operation class.
- Replay requires authorization, reason, and audit; it creates a new attempt linked to the original operation.

### 11.6 Desired-state synchronization and reconciliation

Every managed binding contains a desired configuration version. Reconciliation:

1. reads approved observed state;
2. compares it using canonical normalization rather than raw CLI text alone;
3. classifies missing, extra, changed, conflicting, and unknown items;
4. applies only platform-managed changes according to policy;
5. records drift and unresolved external changes;
6. updates provisioning status independently of commercial status.

The platform MUST NOT overwrite unrelated router configuration. Platform-owned records use stable internal markers/comments where supported. Out-of-band changes to managed records trigger drift; default behavior is controlled reapplication after validation, while unexpected ownership conflicts require manual review.

### 11.7 Partial failure examples

| Event | Required behavior |
|---|---|
| Payment committed; router offline | Payment remains successful; service shows paid/activation pending; retry safely |
| Router change applied; response lost | State becomes Unknown; read/reconcile before another mutation |
| Entitlement expired; disconnect fails | Access is denied in desired state; record Degraded and retry/alert; do not alter payment history |
| Operator edited managed user externally | Record drift, validate ownership, reapply or escalate under policy |
| Connector revoked while jobs queued | Stop dispatch, preserve operations, require re-enrollment/replay authorization |
| SaaS tenant suspended | Apply management-plane restriction; do not mass-disconnect existing paid services |

## 12. Service catalog and package semantics

### 12.1 Package structure

A stable `ServicePackage` has one or more immutable `PackageVersion` records. A version defines:

- name/code, service type, description, publication state, and effective sale window;
- price, ISO currency, tax category, discount eligibility, and sales channels;
- time model, activation trigger, pre-activation validity, and expiry rule;
- download/upload rates, optional burst/fair-use policy, and RouterOS profile mapping;
- optional data quota, accounting tolerance, top-up/rollover rules, and reset behavior;
- device and concurrent-session limits;
- renewal, stacking, plan-change, suspension, and refund-related service policy;
- location/router/SSID/channel/customer-category availability.

Package codes are unique within a tenant. Deleting a sold package version is prohibited; it is retired from new sales.

### 12.2 Time models

A package version MUST select exactly one primary time model:

1. **Elapsed duration:** a fixed number of seconds/minutes/hours/days from the activation instant.
2. **Calendar duration:** a number of tenant-local days/months from a calendar anchor.
3. **Fixed window:** explicit start and end instants, such as a promotional event.
4. **Billing-cycle aligned:** expires at the current service billing-period boundary.

“Monthly” MUST be labelled as either one calendar month or a fixed 30-day duration. The examples `1 hour`, `24 hours`, `7 days`, and `30 days` are elapsed durations unless explicitly configured otherwise.

Calendar calculations define end-of-month behavior. The default recurring anchor rule for a missing target day is the last day of the target month, with the original anchor restored where possible. Leap years, daylight-saving transitions, and timezone changes MUST be covered by tests even though some tenants use fixed-offset zones.

### 12.3 Activation and pre-activation validity

Supported activation triggers are:

- payment confirmation;
- voucher redemption;
- first successful network authentication;
- manual activation;
- scheduled activation;
- first login to the portal only for explicitly non-network promotional products.

The trigger creates the service and computes `starts_at` according to package policy. Pre-activation validity determines how long an unredeemed/unactivated purchase remains eligible. Access duration and pre-activation validity are separate fields.

Default voucher behavior is:

- sale records inventory/financial state but does not start access;
- redemption atomically creates the service and entitlement;
- access starts at first successful network authentication if the package says so;
- the voucher's pre-activation expiry does not shorten an already activated access window.

Default direct portal-purchase behavior starts elapsed access at payment confirmation unless the package explicitly offers first-authentication activation. Activation-pending network failure does not move payment to failed; any paid-time compensation policy is explicit and audited.

### 12.4 Continuous versus online time

ICR uses **continuous elapsed time** by default: expiry does not pause when the subscriber disconnects. Cumulative online-time packages are post-ICR and require accounting-based consumption, stale-session, concurrent-session, and late-accounting rules.

Pause/resume is prohibited unless the package explicitly supports it. Support agents cannot silently extend time; extensions are audited service adjustments with reason codes.

### 12.5 Renewal, stacking, and package change

Default same-service renewal behavior is:

- if unexpired, append the new duration/quota according to the package version from the later of current expiry and renewal activation;
- if expired, start a new validity window at renewal activation;
- preserve a renewal history linking each payment/invoice to the resulting validity change.

Alternative modes—immediate replacement, queued package, separate parallel service, or non-stackable purchase—MUST be explicitly selected and shown before payment. Default package change occurs at the next service boundary. Immediate change with credit/proration is post-ICR unless the full calculation and refund/credit rules are implemented.

### 12.6 Quotas and fair use

A data quota is defined in bytes internally and displayed using documented units. The package MUST state whether quota is:

- shared across all service sessions or per device;
- total upload+download, download only, or another explicit measure;
- reset periodically, topped up, rolled over, or permanently consumed;
- enforced by disconnect, throttling, or a different profile on exhaustion.

Because interim accounting is delayed, the package defines an enforcement tolerance and the portal states that usage is approximate. Unlimited is represented by absence of a quota limit, not a magic zero or negative byte count.

Data-quota packages are excluded from ICR unless the complete accounting tests pass. Rate limits alone do not require usage billing.

### 12.7 Sessions and devices

The default ICR hotspot concurrent-session limit is one per service unless the package says otherwise. Device limits and concurrent authenticated sessions are separate limits. MAC/device binding is optional and MUST handle legitimate device replacement without exposing one subscriber's sessions to another.

### 12.8 Availability and publication

Availability rules are evaluated at purchase and again at redemption/activation. A package MAY be restricted by location, router, SSID, customer category, voucher-only sale, portal-only sale, or staff channel. Removing future availability does not revoke existing valid services.

## 13. Subscriber and service management

### 13.1 Registration channels

Subscribers MAY be created through:

- authorized tenant staff;
- self-service portal registration;
- voucher redemption or hotspot signup;
- a scoped external API in a later release;
- validated bulk import in a later release.

Duplicate detection uses tenant-configurable normalized phone, email, customer number, and service username. Detection suggests or blocks according to configured strength; it MUST NOT reveal whether another subscriber owns a phone/email during unauthenticated flows.

### 13.2 Subscriber record

The subscriber record includes:

- internal ID and tenant-specific customer number;
- full/display name and individual/business/organization type;
- contacts, service addresses, assigned location, tags, and permitted notes;
- CRM status, registration source/date, verification state, and consent metadata;
- linked identities, services, invoices, payments, vouchers, sessions, tickets, and audit history.

Phone/email uniqueness is not globally assumed. Verified identity linking and duplicate rules are tenant-scoped and risk-aware.

### 13.3 Service operations

Authorized staff MAY:

- create/edit subscriber details and addresses;
- assign eligible package versions and create services;
- renew, suspend, reactivate, cancel, or adjust a service under policy;
- change future packages and credentials through controlled workflows;
- view payment, provisioning, session, usage, and audit history;
- disconnect a specific session and reconcile a specific binding;
- create invoices, record eligible payments, and issue receipts;
- export only data within their permission and location scope.

Each mutation records the actor, reason where sensitive, affected service, before/after commercial state, and linked provisioning operations.

### 13.4 Suspension and reactivation

Suspension computes denied entitlement and desired network state. It is commercially complete when recorded, even if network application is degraded. The UI MUST show both states. Reactivation:

1. validates commercial eligibility and outstanding conditions;
2. computes a fresh entitlement rather than blindly restoring an old expiry;
3. creates desired state and provisioning work;
4. reconciles active sessions and router objects;
5. reports applied/degraded status.

Manual network overrides expire and cannot silently bypass unpaid or revoked commercial state without an authorized entitlement override.

### 13.5 Credential management

Hotspot and PPPoE credentials are generated with a cryptographically secure random generator where system-generated. User-selected passwords follow the identity/security policy. Storage depends on authentication protocol:

- use one-way verifiers where the protocol supports them;
- where PAP/RouterOS synchronization requires recoverable material, encrypt with managed envelope encryption and tightly restrict decryption to the provisioning path;
- never place plaintext credentials in audit, application, queue, support, or browser logs;
- credential reveal/export requires separate permission, step-up authentication, reason, and audit.

### 13.6 Bulk import

Post-ICR CSV/Excel import MUST provide upload validation, template selection, column mapping, dry-run validation, duplicate preview, explicit confirmation, idempotent execution, row-level errors, and a reconciliation report.

Imports run asynchronously with tenant/location authorization revalidated at execution. Formula injection is escaped in generated CSV/Excel. Opening balances require a separate approved financial migration that creates traceable ledger entries rather than editable balance fields.

## 14. Hotspot vouchers and sales agents

### 14.1 Batch generation

A voucher batch defines:

- name, immutable package version, location/router scope, and quantity;
- code/username format, prefix, length, and username/password/PIN/QR mode;
- pre-activation validity and optional batch sale expiry;
- selling price/cost, owner, sales channel, and remarks;
- generated count, failure count, and secure export status.

Codes and passwords MUST use a CSPRNG with sufficient entropy for the allowed redemption rate and code exposure. Random-length configuration alone is insufficient. Uniqueness is enforced within the tenant and authentication scope by database constraints; collisions are regenerated safely.

Batch quantity, export size, and generation frequency are limited to prevent resource abuse. Generation is transactional/idempotent per batch item and resumable after worker failure.

### 14.2 Secret storage and distribution

Wherever possible, only a verifier plus a deterministic protected lookup reference is stored. If printable/recoverable voucher material or RouterOS provisioning requires the original secret, it uses envelope encryption and one-time/controlled reveal.

Vouchers MAY be printed, exported to PDF/CSV, displayed as QR, sent by verified SMS/email, sold through a portal/agent, or exposed through a scoped later API. Secret exports:

- require dedicated permission and step-up authentication;
- are asynchronous for large batches and stored encrypted with short-lived signed downloads;
- record actor, batch, purpose, time, and download outcome;
- expire according to policy and are excluded from ordinary tenant exports/backups where feasible.

### 14.3 Sale and redemption

A sale and redemption are separate transactions. The standard flow is:

```mermaid
flowchart TD
    A[Generate available voucher] --> B[Allocate or sell]
    B --> C[Record confirmed sale/payment]
    C --> D[Redeem voucher atomically]
    D --> E[Create service and entitlement]
    E --> F[Provision network binding]
    F --> G[First authentication or configured start]
    G --> H[Active observed session]
```

The redemption transaction locks or conditionally updates the voucher, validates tenant/package/location/expiry/revocation/use count, creates one service/redemption record, and emits outbox work. A uniqueness constraint prevents two successful redemptions of a single-use voucher.

Unauthenticated redemption is rate-limited by code fingerprint, IP, tenant/portal, and device risk signals without leaking whether an arbitrary guessed code exists.

### 14.4 Expiry, revocation, refund, and reuse

- Expired unredeemed vouchers cannot activate new service.
- Revocation blocks future redemption and authentication derived from that voucher under policy.
- A sold-voucher refund creates financial evidence and an inventory/service action; it does not delete the original sale.
- Redeeming an already redeemed voucher returns the original safe result only for the same idempotent request; otherwise it is rejected.
- Reusable vouchers require explicit allowed uses, concurrent-session policy, and per-use history. They are not an ICR default.

### 14.5 Inventory reporting

Inventory reports derive generated, available, allocated, sold, redeemed, expired, revoked, and remaining counts from canonical records. Sales value, cost, commission, and profit are separately dated financial measures; redemption counts are not revenue counts.

### 14.6 Sales agents

The agent module is optional and post-ICR for advanced settlement. When enabled it supports:

- agent profile, location, status, inventory allocations, and sales;
- effective-dated commission rules snapshotted onto each sale;
- agent cash receivable and commission subledgers;
- daily statements, outstanding balance, settlement, and reversal;
- performance reports that distinguish sale, payment, redemption, and settlement.

Settlement selects eligible immutable ledger items atomically and cannot settle the same item twice. Commission reversal after refund/chargeback follows explicit rules. Basic owner-operated voucher sales in ICR do not require the full agent module.

## 15. Subscriber billing and invoicing

### 15.1 Billing models

The domain supports prepaid and postpaid models, but ICR commercially enables only prepaid hotspot sales, manual/online payment, and simple invoices/receipts.

- **Prepaid:** confirmed funds or eligible credit precede commercial activation, except an approved offline/manual workflow.
- **Postpaid:** service is delivered before periodic invoicing and requires recurring schedules, credit policy, dunning, grace, proration, and aging. This is post-ICR.

### 15.2 Invoice content

An invoice includes:

- tenant/subscriber and historical billing/tax identity snapshots;
- tenant-unique invoice number, issue date, due date, and billing period;
- lines with service/package version, description, quantity, unit price, and currency;
- discounts, taxes, rounding, totals, allocations, credit notes, and outstanding amount;
- status, source, correlation, and immutable issued timestamp.

All monetary values use integer minor units and the currency exponent. Rates and intermediate tax/proration calculations use exact fixed-point arithmetic with a documented rounding mode. Allocation residuals are assigned deterministically and sum exactly to the invoice total.

### 15.3 Draft and issued invoices

Only drafts MAY be edited or cancelled through ordinary editing. Issuance:

1. validates complete lines, currency, numbering, and tax inputs;
2. assigns the invoice number transactionally;
3. snapshots all commercial terms;
4. makes content immutable;
5. emits the outbox notification/reporting event.

Issued-invoice correction uses a credit note, approved void workflow, or replacement document according to jurisdiction. No generic `Invoice.Update` endpoint MAY modify issued totals, lines, subscriber, issue date, or allocations.

`Overdue` is derived from issued outstanding balance and due instant. `Paid` means outstanding equals zero after valid allocations/credits, not merely that a payment attempt succeeded.

### 15.4 Payments and allocations

A payment MAY be allocated to one or more eligible invoices in the same tenant, subscriber, and currency unless an approved cross-subscriber business-account rule exists. Constraints include:

- total active allocations cannot exceed confirmed unallocated payment value;
- allocations cannot exceed invoice outstanding value unless an overpayment/credit workflow is explicit;
- concurrent allocations use row locking/conditional updates and database constraints;
- reversal removes financial availability through new entries rather than deleting allocation history.

Overpayment remains unallocated or becomes traceable service credit under policy. Underpayment produces partial payment. Manual cash and provider payments use the same allocation invariants.

### 15.5 Recurring billing and proration — post-ICR

Recurring schedules define billing anchor, cycle, generation lead time, due rule, payment method, grace, suspension, late fee, and notification policy. The scheduler handles missed runs by deterministic period identity rather than generating one invoice per missed execution.

Proration defines included days/seconds, timezone, rounding, credits for unused service, tax treatment, and package-change timing. Late fees require jurisdiction/tenant approval and immutable calculation evidence.

### 15.6 Receipts and credit notes

A receipt references confirmed payment and allocations; it is not generated for an initiated/pending attempt. Receipt numbering is tenant-scoped and auditable. Reprints retain original evidence and MAY add a copy indicator.

Credit notes reference issued invoices and reason codes. They create balanced financial entries and cannot be silently reused as cash refunds.

## 16. Payments, ledger integrity, and reconciliation

### 16.1 Commercial model

The preferred model is tenant-owned merchant accounts so subscriber funds settle directly to the operator. Platform-managed merchant collection is disabled by default and requires separate Product, Finance, Security, and Legal approval covering KYC/AML, settlement, payouts, chargebacks, safeguarding, tax, refunds, and licensing.

The ICR integrates exactly one hosted payment provider through a provider abstraction. Paystack is the default candidate, subject to implementation POC; Flutterwave and Monnify are later adapters. Provider abstraction MUST NOT erase provider-specific webhook, verification, refund, or settlement semantics.

Provider-supported channels MAY include cards, bank transfer, and USSD where available and tested. Manual channels MAY include cash, recorded bank payment, and POS evidence. Voucher redemption and service credit are allocation/access mechanisms, not evidence of new external funds. Every enabled channel uses the same confirmation, ledger, allocation, and reconciliation invariants.

### 16.2 Hosted payment security

- Card capture uses provider-hosted checkout or an approved compliant integration.
- The platform never stores card PAN, CVV, or sensitive authentication data.
- Merchant credentials/webhook secrets are encrypted and scoped to the owning tenant.
- Return/redirect URLs are not proof of payment.
- Amount, currency, merchant, tenant, reference, and expected purpose are validated independently.
- PCI scope and the provider/tenant responsibilities are documented for the selected integration.

### 16.3 Payment initiation

Initiation creates a `PaymentAttempt`, immutable expected amount/currency/purpose, tenant/merchant binding, unique provider reference, expiry, and idempotency record. Multiple attempts MAY exist for an invoice, but only confirmed value is counted.

References are platform-generated, non-guessable, and unique within the merchant/provider scope. Reusing a successful reference for another invoice or subscriber is prohibited.

### 16.4 Webhook inbox and verification

```mermaid
flowchart TD
    A[Provider callback] --> B[Validate transport and signature]
    B --> C[Persist raw/normalized event with unique deduplication identity]
    C --> D[Acknowledge after durable inbox commit]
    D --> E[Asynchronously verify provider transaction where required]
    E --> F[Validate merchant, tenant, reference, amount, currency, purpose]
    F --> G[Atomic payment and entitlement transaction]
    G --> H[Outbox: provisioning, receipt, notification, reconciliation]
```

Invalid signatures are rejected and security-logged without sensitive payload leakage. Valid duplicate events return a safe acknowledgement after durable deduplication. If the provider requires rapid acknowledgement, the endpoint persists the verified event before doing provider API calls or financial processing.

Payload retention is minimized and access-controlled. The inbox records provider event ID where available; otherwise a documented composite/event hash is used without assuming that payload hash alone distinguishes all legitimate events.

### 16.5 Atomic confirmation transaction

For a verified successful payment, one PostgreSQL transaction MUST:

1. lock/validate the attempt and expected purpose;
2. ensure the event has not already been applied;
3. transition the attempt according to state precedence;
4. create the confirmed payment once;
5. create balanced ledger entries;
6. allocate funds according to deterministic purpose/rules;
7. update invoice outstanding state;
8. create/renew the service entitlement or credit account where eligible;
9. persist outbox messages for network activation, receipt, notification, and reconciliation;
10. mark the inbox event applied.

Network calls, email/SMS, PDF generation, and provider settlement calls MUST NOT occur inside this transaction.

### 16.6 Event ordering and late callbacks

- Processing is idempotent for duplicate, concurrent, and out-of-order delivery.
- Failure after success does not erase confirmed funds; it is stored as conflicting/late evidence for review.
- A late success after customer timeout or attempt expiry MAY be accepted only after provider verification and purpose validation; otherwise it enters an unmatched/manual-review workflow.
- Refund/reversal events are matched to the original payment and cannot make aggregate refunded/reversed value exceed confirmed value without a documented provider adjustment.
- Manual intervention never edits away provider history.

### 16.7 Double-entry subledger

Every confirmed financial event creates a balanced `LedgerTransaction`:

- debit and credit sums are equal for each currency;
- every entry has account, amount, currency, source type/ID, tenant, and effective/recorded timestamps;
- entries are immutable and corrections use reversing entries;
- accounts are tenant-scoped, with platform SaaS accounts separate;
- cached balances are derived/materialized and can be rebuilt from entries.

Finance approves the account mapping for provider clearing, cash, unallocated customer funds, accounts receivable, deferred/recognized revenue treatment, tax liability, fees, service-credit liability, agent payable, refunds, and chargebacks. This subledger supports integrity and reconciliation; it does not claim to replace statutory accounting.

### 16.8 Manual payments

Cash, bank, POS, and other manual payments record amount, currency, method, external/reference evidence, received time, collector, subscriber, note, and attachments where permitted. Tenant policy MAY require a second approver above thresholds.

A cashier cannot approve their own high-risk adjustment/refund by default. Duplicate bank/reference detection and daily cash reconciliation are required. Editing a confirmed manual payment uses reversal and replacement, not deletion.

### 16.9 Refunds, reversals, and chargebacks

- A refund references the original payment, amount, reason, approver, provider/manual execution state, and ledger transaction.
- Reversal corrects a prior financial event; chargeback handles disputed/provider-forced reversal.
- Service suspension after a refund/chargeback is a separate policy-driven command. It MUST consider consumed access, goods/services already delivered, and tenant policy rather than silently changing both domains.
- Repeated callbacks cannot duplicate refunds, ledger entries, service denial, or notifications.

### 16.10 Reconciliation

Reconciliation covers three distinct questions:

1. **Transaction reconciliation:** platform attempts/payments versus provider transactions.
2. **Allocation reconciliation:** payments, invoices, credits, refunds, and ledger balance.
3. **Settlement reconciliation:** provider gross payments, fees, refunds, chargebacks, reserves, and bank payout.

Runs detect duplicates, missing platform records, missing provider records, amount/currency/merchant mismatch, unexpected success/failure, unsettled items, and stale unmatched events. Items have owner, severity, evidence, resolution state, and audit. Daily automated reconciliation is required for enabled online providers; unresolved financial discrepancies alert authorized tenant/platform roles.

### 16.11 Financial concurrency and invariants

Database constraints and transactional logic MUST enforce:

- one application of an external financial event;
- one confirmed payment per verified provider transaction/reference purpose;
- balanced ledger transactions;
- no over-allocation or over-refund under concurrency;
- one single-use voucher redemption;
- one deterministic invoice per service/subscription period/type;
- immutable issued invoice lines and posted entries;
- rebuildable balances and reproducible invoice calculations.

## 17. Wallets and service credits

### 17.1 Scope and default

Wallets are disabled in ICR. The preferred later feature is a **closed, tenant-scoped service-credit account**, not a general stored-value wallet. Credit is usable only for eligible services from the same tenant, is non-transferable by default, and has no peer-to-peer cash-out function.

Platform-held transferable balances, cross-tenant value, or cash redemption require explicit Legal/Finance approval and may materially change licensing, safeguarding, AML/KYC, tax, and consumer-protection obligations.

### 17.2 Credit operations

When enabled, permitted operations are:

- confirmed deposit or issued promotional/service credit;
- debit for eligible package/invoice payment;
- refund to the original funding source or credit under policy;
- reversing adjustment and expiry where legally permitted;
- balance/history inquiry.

Transfers are disabled by default. Every operation creates balanced immutable entries and a source reference. Balance mutations require serializable/locked account logic and idempotency.

### 17.3 Credit rules

The tenant configuration states:

- eligible products and maximum credit-funded purchase;
- funding source, expiry, refundability, and promotional-cash precedence;
- treatment during refunds, chargebacks, subscriber archival, and tenant termination;
- negative-balance prohibition and reconciliation process.

A displayed balance is a cached projection of ledger entries. Direct balance updates are forbidden. Chargebacks against credit already consumed create a reviewed debt/service action under approved policy, not an untraceable negative number.

---

## 18. RADIUS, PPPoE, and DHCP-managed services

### 18.1 Release boundary

Hosted RADIUS and PPPoE are post-ICR. ICR uses the selected local RouterOS hotspot mode and MUST NOT expose an unfinished hosted-RADIUS path. The domain and security rules in this section are mandatory before the RADIUS/PPPoE release.

RADIUS provides authentication, authorization, and accounting for supported NAS devices. It is a latency-sensitive network service, not merely another background module in the business API.

### 18.2 RADIUS service architecture

The RADIUS deployment includes:

- at least two supported FreeRADIUS instances in separate failure domains for the production hosted service;
- a low-latency, indexed authorization/policy read path;
- durable accounting ingestion with backpressure;
- NAS registry, tenant binding, secret/certificate management, and source policy;
- protected CoA/Disconnect processing;
- health, capacity, packet, database, and staleness monitoring;
- tested NAS primary/secondary-server configuration and failover behavior.

Redis, the ordinary network-command queue, PDF generation, notification providers, and nonessential reporting queries MUST NOT be on the Access-Request critical path. Required policy data is precomputed/indexed so authentication does not wait for billing workflows.

### 18.3 NAS and tenant resolution

Each NAS has a unique platform ID, tenant binding, approved source/certificate identity, shared-secret reference where applicable, capabilities, and status. Access policy resolves tenant from authenticated NAS identity plus normalized service username/realm.

- Unknown, disabled, mismatched, or cross-tenant NAS requests are rejected and security-logged.
- Wildcard NAS clients and a single shared secret across unrelated tenants are prohibited.
- Usernames are unique within the defined tenant/NAS authentication scope, not assumed globally unique.
- NAS identifier alone is insufficient if it is not authenticated and uniquely provisioned.
- Dynamic authorization requests validate NAS, tenant, service/session, and current desired state.

### 18.4 Transport and protocol security

- Prefer RadSec with certificate-based mutual authentication where the complete NAS path supports it.
- Otherwise carry RADIUS/UDP through WireGuard/private connectivity, commonly to a local RADIUS proxy; do not send PAP/CHAP/MS-CHAP RADIUS/UDP directly over the public internet.
- Use unique high-entropy NAS shared secrets, encrypted storage, rotation, and restricted source networks.
- Run supported patched FreeRADIUS and NAS firmware, enforce applicable `Message-Authenticator` and Proxy-State protections, and test BlastRADIUS mitigations.
- Secure CoA/Disconnect using the same protected connectivity and explicit source/NAS authorization.
- Do not silently downgrade from RadSec/private transport to public RADIUS/UDP.

The selected authentication method determines credential storage. Recoverable passwords required by PAP or RouterOS synchronization are encrypted and accessible only to the minimal AAA/provisioning component.

### 18.5 Authorization and reply policy

For each eligible authentication, the policy engine computes:

- tenant/service/binding and current entitlement;
- remaining elapsed/online time and data where applicable;
- concurrent-session decision across active NAS sessions;
- rate-limit/profile and optional IP/pool/VLAN assignment;
- rejection reason code safe for logs and operators.

Supported reply/configuration attributes MAY include `Mikrotik-Rate-Limit`, `Session-Timeout`, `Idle-Timeout`, `Framed-IP-Address`, `Framed-Pool`, `Calling-Station-Id`, and `NAS-Identifier` according to NAS capability. `Session-Timeout` is computed from remaining entitlement, not copied blindly from package duration.

`Simultaneous-Use` is treated as FreeRADIUS control/check policy, not as a generic standard reply attribute. Vendor-specific attributes are generated only from validated templates.

### 18.6 Availability and failure behavior

RADIUS has its own SLO and incident priority. During a control-plane/database degradation:

- existing sessions follow NAS behavior and previously issued session limits;
- new authentication is denied if eligibility cannot be safely evaluated;
- there is no automatic fail-open or universal emergency password;
- accounting is buffered by supported NAS/proxy/server paths without blocking authentication indefinitely;
- stale read models are never silently treated as current beyond their approved freshness bound;
- recovery replays accounting and reconciles sessions/entitlements.

Optional on-premises failover RADIUS is a separately tested enterprise feature. Any emergency local accounts are operator-owned, audited, time-limited, and disabled during normal service; they are not created implicitly.

### 18.7 PPPoE services

A PPPoE network binding includes:

- subscriber/service, username, protected credential, NAS/router, and package version;
- profile/rate limits, optional burst/idle/session timeout, and concurrent-session limit;
- static IP/pool/IPv6 assignment only through validated IPAM rules when IPAM is enabled;
- MAC/device binding where supported;
- desired/observed state and provisioning history.

PPPoE operations include create, rotate credential, change future profile, suspend, reactivate, disconnect, renew, expire, and reconcile. Profiles are validated templates and cannot inject arbitrary RouterOS configuration.

### 18.8 DHCP-managed services

DHCP-managed service is post-ICR and requires:

- device/MAC identity and replacement workflow;
- reservation/lease and IPAM association;
- relay/Option 82 or equivalent identification where supported;
- entitlement-to-reservation/address-list policy;
- conflict detection and observed-state reconciliation.

A DHCP lease alone is not authentication or proof of payment.

## 19. Sessions, usage accounting, and quota enforcement

### 19.1 Canonical session model

A canonical network session contains:

- tenant, NAS/router, subscriber/service/binding where confidently attributed;
- authenticated username, accounting session ID, multi-session/unique-session identifiers where available;
- framed IP, MAC/calling station, NAS port/identifier, and start/stop instants;
- observed status, termination cause, last accounting instant, and data freshness;
- input/output octets and packets, normalized totals, and correction state;
- raw-accounting references and reconciliation flags.

Usernames alone MUST NOT identify sessions. Attribution that lacks an authenticated NAS/tenant mapping is quarantined.

### 19.2 Accounting event handling

The ingestion path handles `Start`, `Interim-Update`, `Stop`, `Accounting-On`, and `Accounting-Off` plus supported failure events. Each record stores event time, receive time, NAS identity, delay metadata, and normalized payload.

Deduplication uses a documented NAS/event/session identity and payload semantics. Reprocessing an identical record is harmless; legitimate repeated interim records with updated counters are not discarded as duplicates.

Out-of-order records update the canonical session only when their event sequence/counters/timestamps indicate they are newer. A late stop is retained even if an interim was processed earlier. Delayed records use `Acct-Delay-Time`/`Event-Timestamp` semantics where available without replacing server receipt time.

### 19.3 Counter normalization

For each direction, cumulative bytes are interpreted using the octet counter and corresponding Gigawords counter, conceptually:

```text
total_bytes = gigawords × 2^32 + octets
```

The implementation MUST handle:

- 32-bit wrap and Gigawords changes;
- counter reset/reboot and new session identity;
- duplicate interim values;
- regressions that indicate reset, corruption, or out-of-order delivery;
- missing stop and final-counter estimates without fabricating exact usage.

Usage deltas are calculated from valid consecutive observations. Negative deltas are not silently added as usage. Ambiguous records enter reconciliation with a reason code.

### 19.4 Stale and missing sessions

A session becomes stale when no fresh observation arrives within a configured multiple of the NAS interim interval. Reconciliation reads NAS active sessions where possible and:

- marks stopped sessions not observed locally;
- retains missing-stop evidence and estimated/unknown final usage;
- handles Accounting-On/Off by marking affected NAS sessions uncertain;
- avoids immediately closing sessions merely because one worker restarted;
- emits alerts for persistent NAS/accounting divergence.

### 19.5 Shared time and data consumption

When several sessions share one entitlement:

- the entitlement has one canonical consumption account;
- interim deltas are serialized or applied through concurrency-safe delta operations;
- concurrent-session policy is checked at authentication and reconciled afterward;
- the policy defines whether already-connected excess sessions are disconnected;
- enforcement includes the configured interim/accounting tolerance.

A quota-exhaustion decision is idempotent and creates desired network changes once. Late accounting can move an entitlement to exhausted earlier than the next scheduled job; scheduled and event-driven paths use the same invariant.

### 19.6 Remaining time

Elapsed-time entitlement uses authoritative `starts_at` and `expires_at`, independent of accounting. RADIUS `Session-Timeout` uses the remaining seconds, bounded to the NAS/session policy. Reauthentication/CoA behavior on extension, suspension, and quota change is explicit and idempotent.

Online-time packages consume validated session deltas and define overlap handling so simultaneous sessions cannot unintentionally multiply or avoid time consumption. They remain post-ICR.

### 19.7 Usage classification

Accounting is observational and approximate. Usage-based financial charging is disabled until:

- counter/session tests pass;
- corrections and late-record policy are approved;
- invoice lines identify usage source, period, aggregation version, and rounding;
- rebilling/credit rules exist for corrected usage.

ICR dashboards MAY show local-router observed usage but MUST label freshness and MUST NOT treat it as settled financial usage.

## 20. Subscriber and captive portals

### 20.1 Subscriber features

Subject to release scope, subscribers can:

- register, verify, authenticate, recover access, and manage sessions;
- view services, current commercial/provisioning state, expiry, and approximate usage;
- view eligible packages, purchase/renew, pay invoices, and receive receipts;
- redeem vouchers and view activation-pending progress;
- view payment and session history;
- change permitted credentials and manage allowed devices;
- view notifications and create support tickets;
- request export/deletion or other privacy actions under tenant/platform workflow.

The portal distinguishes `Paid`, `Entitlement active`, `Provisioning pending/degraded`, and `Observed online` instead of showing one misleading “active” label.

### 20.2 Authentication

Supported methods MAY include username/password, verified phone plus OTP, voucher authentication, QR-assisted redemption, and captive-portal login. OTP and QR codes are short-lived, single-purpose, rate-limited, and bound to the intended tenant/action where applicable.

Authentication tokens MUST NOT appear in voucher QR URLs, return URLs, analytics, or logs. Portal sessions use secure cookies or carefully scoped bearer storage, CSRF protection where cookie-based, and revocation on sensitive credential changes.

### 20.3 Captive portal

The captive portal supports tenant branding, login, registration, voucher redemption, package selection, hosted payment, terms acceptance, and network-specific return.

- The original destination is sanitized; only approved HTTP/HTTPS destinations are allowed.
- Redirect targets cannot contain credentials or arbitrary internal/link-local addresses.
- Walled-garden rules include only required application/payment/TLS domains and are tested per RouterOS version.
- Payment completion returns to a status page that waits for verified payment, not redirect parameters.
- Captive detection and HTTPS limitations are documented; the portal does not attempt unsafe interception.
- Terms capture document version and acceptance evidence.

### 20.4 Portal abuse controls

Rate limits apply to login, OTP, registration, voucher guesses, payment initiation, exports, and support attachments. Controls include generic anti-enumeration responses, bot/abuse detection where justified, session/device revocation, and tenant-level quotas without enabling one tenant to exhaust shared capacity.

## 21. Identity, staff, and authorization

### 21.1 Authula adoption boundary

Authula is the candidate identity/authentication service, subject to a POC covering:

- supported Go integration and token/session validation;
- password hashing, MFA, recovery, OTP, session/device revocation, and rate limiting;
- organization/membership and tenant-role capabilities;
- revocation propagation and offline validation behavior;
- security maintenance, upgrade policy, vulnerability response, backup/export, and migration/exit path;
- tenant-safe administrative APIs and webhook/event reliability;
- load, failure, and compatibility with transaction-scoped application authorization.

Until adoption is approved, the application depends on an internal identity interface and keeps WISP authorization in its own domain. A global Authula role never grants tenant access by itself. If Authula cannot safely hold tenant membership/custom roles, PostgreSQL owns them and links to immutable Authula identity IDs.

### 21.2 MFA and authentication strength

MFA is mandatory for:

- all platform privileged users;
- tenant owners and administrators;
- network administrators;
- billing officers and other users able to approve refunds/adjustments or export secrets.

Other tenant users and subscribers MAY have risk-based or tenant-required MFA. Recovery is protected against social engineering and does not silently bypass MFA.

Step-up authentication is required for credential/voucher-secret reveal, high-risk exports, role/owner changes, connector enrollment/revocation, refund/adjustment approval, and sensitive router actions. Step-up freshness and action binding are validated server-side.

### 21.3 Staff lifecycle

Tenant staff management supports invitation, verification, role/location assignment, suspension, revocation, MFA reset through controlled recovery, login/session review, and audit. Invitation tokens are single-use and expiring.

Disabling a membership revokes active sessions within the documented revocation SLO and blocks queued user-initiated actions when revalidated. Jobs created before revocation carry actor/membership context and MUST NOT automatically retain authority indefinitely.

### 21.4 Permission model

Permissions use stable module/action identifiers, for example:

```text
subscribers:view
subscribers:create
subscribers:edit
services:suspend
services:override-entitlement
billing:invoices:issue
billing:payments:record
billing:refunds:approve
vouchers:generate
vouchers:sell
vouchers:secrets:export
network:routers:configure
network:connectors:enroll
network:sessions:disconnect
reports:view
reports:export
tenant:settings:manage
tenant:members:manage
tenant:roles:assign
tenant:subscription:manage
```

Sensitive read/export permissions are separate from ordinary view permissions. Permissions are versioned application code/configuration, not tenant-editable arbitrary strings.

### 21.5 Location and object scope

Location restrictions apply to direct reads, list queries, joins, reports, exports, background jobs, support views, and mutations. Object scope is derived from authoritative resource relationships, not client-provided location IDs alone.

If a resource spans locations, policy defines whether any-overlap, all-locations, or explicit unscoped permission is required. Financial tenant-wide reports require tenant-wide financial scope even when the user manages one location.

### 21.6 Platform support and break glass

Support access requires a distinct grant with tenant, actor, scope, purpose, expiry, and optional tenant approval. It is revocable and fully audited. Read-only support does not imply command/refund/export permission.

Break glass is for exceptional platform recovery, uses separate strongly protected credentials/approval, generates high-severity alerts, and is reviewed after use. No shared everyday superadmin session is permitted.

## 22. Notifications and communications

### 22.1 Channels and release dependency

Channels include in-app and email in ICR, with SMS/WhatsApp/push enabled only after provider, template, consent, and cost controls pass POC. The notification worker is an ICR dependency because trial reminders, payment receipts, security events, and activation failures require it.

### 22.2 Events

Subscriber events include registration, service activation/pending, payment receipt, invoice issue/due/overdue, service expiry, suspension/restoration, voucher purchase/redemption, credential change, and ticket updates.

Tenant events include router/connector offline/degraded, provisioning drift, payment-provider failures, reconciliation discrepancies, SaaS renewal/trial expiry, failed SaaS payment, entitlement limits, security alerts, export completion, and backup/operational notices where relevant.

### 22.3 Delivery consistency

Notifications are created from committed outbox events and contain a deterministic deduplication key. Provider retries cannot send avoidable duplicates. Delivery state includes pending, provider-submitted, delivered where supported, failed, suppressed, and expired; “delivered” is not inferred from API acceptance alone.

Templates use approved variables, locale/timezone, and escaped rendering. Sensitive credentials are not sent in ordinary notifications. Unsubscribe/preferences distinguish mandatory security/transactional notices from marketing according to applicable law.

### 22.4 Reminder scheduling

Trial reminders are scheduled from the trial timestamp and deduplicated per trial/event/channel. Invoice/expiry reminders use the tenant's configured local send window while scheduling in UTC. Changes to expiry invalidate or supersede stale reminders.

## 23. Support operations

### 23.1 Subscriber support tickets

A subscriber ticket contains number, tenant/subscriber, subject, description, category, priority, status, assigned staff, location/service references, attachments, timestamps, and resolution history.

```text
Open → InProgress ↔ WaitingForCustomer → Resolved → Closed
Resolved → InProgress on documented reopen
```

Attachments follow malware/content controls and inherit ticket authorization. Customer replies and staff changes are audited. SLA timers, if enabled, define business hours, pause conditions, and escalation.

### 23.2 Tenant-to-platform support

Tenant tickets cover router/connector integration, billing, network setup, account problems, migration, subscription, and feature requests. Platform support sees only the tenant and metadata allowed by role/grant.

Diagnostics should prefer sanitized observed state and correlation IDs. Router secrets, voucher secrets, OTPs, full payment credentials, and unrelated subscriber PII MUST NOT be requested or attached.

### 23.3 Authorized assistance

Support-originated actions use the same business commands and authorization as tenant actions, plus a valid support grant. Impersonation displays the actual platform actor and effective tenant subject. Support cannot silently grant itself broader scope through the tenant UI.

## 24. Reporting and analytics

### 24.1 Metric definitions

Every report has an owner, source, timezone, freshness, filters, and definition. At minimum:

- **Active subscriber:** subscriber CRM status active; not equivalent to active paid service.
- **Active service:** service commercial state active/grace as defined by the report, with entitlement shown separately.
- **Online session:** observed session within the freshness threshold.
- **Collections:** confirmed cash/provider payments by receipt/effective date, excluding pending attempts.
- **Outstanding:** issued invoice total minus valid allocations/credits.
- **Voucher sales:** confirmed sale value; not redemption or revenue recognition.
- **Churn:** subscribers/services/tenants according to separately named definitions and cohort windows.
- **MRR:** normalized recurring SaaS value excluding one-time/usage items unless explicitly labelled.
- **Revenue:** accounting-recognized value under Finance-approved mapping; not a synonym for collections.

### 24.2 Tenant dashboards

Dashboards show active/suspended subscribers and services, new subscribers, online hotspot users, voucher inventory/sales, collections, outstanding invoices, payment success/attempt rates, router/connector health, provisioning backlog, activation-pending services, and reconciliation exceptions.

All figures are tenant/location scoped. Each observed metric includes last-updated time. Stale network data cannot be presented as live.

### 24.3 Financial reports

Reports include collections, invoice aging, outstanding balances, payment method/provider, allocations, refunds/reversals/chargebacks, discounts, taxes, provider fees/settlement, service-credit balances when enabled, agent sales/commission when enabled, and reconciliation exceptions.

Profitability reports identify cost assumptions and are not statutory profit statements unless Finance configures complete accounting inputs.

### 24.4 Subscriber and network reports

Subscriber reports cover growth, cohorts, status, expiring services, churn, location/package analysis, and support history. Network reports cover current/history sessions, approximate data usage, router availability, authentication/provisioning failures, disconnects, drift, RADIUS health when enabled, and accounting freshness.

### 24.5 Exports

CSV/Excel/PDF and scheduled reports enforce the same scope as interactive reports. Large exports run asynchronously with a manifest containing actor, tenant, filters, row count, created/expiry time, and classification. CSV formula injection is mitigated, downloads are short-lived and audited, and expired objects are deleted.

## 25. SaaS platform administration

### 25.1 Platform dashboard

The platform dashboard displays tenant counts/status, active/trial/past-due subscriptions, MRR/churn using defined metrics, onboarding conversion, subscriber usage totals where privacy-approved, provisioning failures, payment/provider health, connector/RADIUS health, queue backlog, security events, and backup/recovery status.

Illustrative/demo values are explicitly labelled and never mixed with production metrics.

### 25.2 Tenant administration

Authorized platform users MAY:

- search/view tenants and commercial/operational health;
- manually create or reprovision tenants through the same saga;
- view onboarding, entitlements, subscriptions, invoices, and usage;
- extend trials, migrate plans, apply approved discounts/credits, and suspend/reactivate;
- initiate scoped support access and manage deletion/retention requests;
- view connector/router operational metadata without implicit credential access;
- inspect audit/security/provisioning history within role scope.

Commercial changes use effective dates and reason codes. Platform administrators cannot edit tenant issued invoices or network state directly outside approved business commands.

### 25.3 Plan and billing administration

Platform billing administration manages versioned plans, features, limits, add-ons, contracts, taxes, trials, SaaS invoices/payments/credits/refunds, reconciliation, and reports. The SaaS ledger is independent of tenant subscriber ledgers.

### 25.4 Customer success and operations

Customer success sees milestone progress and non-sensitive adoption signals. Operations sees failed provisioning, orphaned resources, connector versions, stale jobs, capacity, and recovery queues. Separation of duties prevents Customer Success from approving its own financial adjustments or elevated support access.

## 26. Technical architecture

### 26.1 Decision baseline

| Area | Decision | Status |
|---|---|---|
| Backend | Go | Selected |
| Application shape | Modular monolith with separate network/AAA/worker processes | Selected |
| Identity | Authula behind application identity interface | Candidate; POC required |
| Authorization | Application-owned tenant/scoped policy; Authula primitives where proven | Direction selected |
| Database | PostgreSQL | Selected |
| Data access | Ent for schema/ordinary entities; sqlc for explicit complex SQL | POC required for transaction interoperability |
| Driver | pgx | Selected |
| Migrations | Ent/Atlas versioned expand/contract workflow | POC required |
| HTTP | `net/http`, Chi recommended | POC/implementation decision |
| Jobs | Go workers; Redis + Asynq recommended | POC required |
| API | Versioned REST with OpenAPI | Selected |
| Network | RouterOS connector/workers; FreeRADIUS post-ICR | Direction selected |
| Deployment | Docker on Ubuntu, Nginx, object storage, centralized telemetry | Selected baseline |
| Frontend | Responsive web applications | Framework open |

The stack is a baseline, not a claim of production validation. No dependency is adopted without security/maintenance review and an exit/migration path for critical services.

### 26.2 Logical architecture

```mermaid
flowchart TD
    A[Platform Admin] --> B[Management Web]
    C[WISP Operator] --> B
    D[Subscriber] --> E[Customer/Captive Web]
    B --> F[Go Application API]
    E --> F
    F --> G[Identity and Authorization]
    F --> H[Tenant and CRM]
    F --> I[Product and Service Entitlement]
    F --> J[Billing Payments and Ledger]
    F --> K[Voucher Management]
    F --> L[Network Desired State]
    F --> M[Reporting and Audit]
    G --> N[(PostgreSQL)]
    H --> N
    I --> N
    J --> N
    K --> N
    L --> N
    M --> N
    J --> O[Hosted Payment Provider]
    F --> P[(Transactional Outbox)]
    P --> Q[Background Workers]
    Q --> R[Notification Providers]
    Q --> S[Network Dispatcher]
    S --> T[Secure Connector]
    T --> U[RouterOS]
    L --> V[RADIUS Policy - Post-ICR]
    U --> V
    V --> N
```

RADIUS traffic is not proxied through ordinary web requests. The data-access pattern used by FreeRADIUS is separately optimized and security-reviewed.

### 26.3 Module ownership

```text
Platform
├── TenantProvisioning
├── PlansAndEntitlements
├── SaaSBilling
├── PlatformAdministration
└── PlatformAudit
Tenant
├── MembershipAndAuthorization
├── BusinessProfileAndBranding
├── Locations
└── Settings
Product
├── PackagesAndVersions
├── PricingAndPromotions
└── Availability
CRM
├── SubscribersAndContacts
├── ServiceAddresses
└── ServiceSubscriptions
Network
├── RoutersAndConnectors
├── DesiredStateAndProvisioning
├── SessionsAndAccounting
├── Monitoring
└── RadiusAndPppoe (post-ICR)
Vouchers
├── BatchesAndSecrets
├── SalesAndRedemption
└── Agents (post-ICR advanced)
Billing
├── InvoicesAndCreditNotes
├── PaymentAttemptsAndEvents
├── PaymentsAndAllocations
├── LedgerAndReconciliation
└── ServiceCredits (post-ICR)
Shared
├── Notifications
├── Support
├── ReportingAndExports
├── Audit
├── Files
└── Integrations
```

Modules expose application services/events and own invariants. A module MUST NOT bypass another module's service to mutate its financial or lifecycle tables. Shared kernel code is limited to stable primitives, not a dumping ground for business rules.

### 26.4 Proposed repository layout

```text
wisp-saas/
├── cmd/
│   ├── api/
│   ├── worker/
│   ├── network-worker/
│   └── connector-server/
├── internal/
│   ├── platform/
│   ├── tenants/
│   ├── identity/
│   ├── authorization/
│   ├── subscribers/
│   ├── services/
│   ├── packages/
│   ├── vouchers/
│   ├── billing/
│   ├── payments/
│   ├── ledger/
│   ├── network/
│   ├── radius/
│   ├── notifications/
│   ├── support/
│   ├── reporting/
│   ├── audit/
│   └── shared/
├── ent/
├── sql/
├── migrations/
├── api/
├── configs/
├── deployments/
└── docs/
```

Package layout follows business capabilities, not one package per table. A separate RADIUS deployment uses supported FreeRADIUS configuration and only the Go integration components actually needed; no artificial Go RADIUS server is implied.

### 26.5 Ent and sqlc rules

- Ent is the default for schema-defined ordinary CRUD/relationships.
- sqlc is used for ledger operations, reconciliation, reporting, usage aggregation, accounting ingestion, and performance-sensitive/bulk SQL.
- A business write has one owning module and transaction boundary.
- Ent and sqlc participating in one operation MUST share the same `pgx.Tx`/transaction context through a proven adapter.
- ORM hooks are not the sole authorization, financial-invariant, or audit mechanism.
- Generated code is deterministic and never manually edited.
- Database constraints enforce invariants even if application checks fail.

### 26.6 Required technical POCs

Before commitment for the applicable release, prove:

1. Authula security, membership/role mapping, revocation, MFA, recovery, and exit path.
2. Ent/sqlc/pgx shared transactions and migration compatibility.
3. Atlas expand/contract generation, review, deployment, rollback/roll-forward, and generated-code CI.
4. RLS under pgx pooling, background jobs, platform support, bulk queries, and FreeRADIUS access.
5. Asynq/Redis at-least-once behavior, recovery, durability, dead letters, and outbox dispatch.
6. Connector mTLS enrollment/rotation/revocation and RouterOS command/idempotency behavior on supported versions.
7. Selected hosted-payment signature, verification, refund, replay, and reconciliation behavior.
8. FreeRADIUS policy/accounting load and failover, required only before the RADIUS/PPPoE release.

## 27. Transactions, events, jobs, and consistency

### 27.1 Transaction principles

- Financial and entitlement effects use PostgreSQL transactions with explicit isolation/locking selected from concurrency tests.
- External network, email, SMS, object-generation, and provider calls occur outside database transactions.
- Each business command defines its idempotency scope, payload hash, result, and maximum safe replay window.
- Optimistic version checks prevent lost updates on ordinary aggregates; row locks/conditional updates protect contested financial and redemption operations.
- Serializable isolation is used where simpler locking cannot prove an invariant, with bounded retry for serialization failures.

### 27.2 Outbox

An outbox record is inserted in the same transaction as its source change. A dispatcher leases unpublished records, publishes, and records completion. Publishing MAY repeat; consumers deduplicate using message identity.

Outbox retention, ordering, partition/key selection, poison-message handling, and replay are documented. Per-router or per-aggregate ordering is used only where required; global ordering is not assumed.

A database commit followed by process crash MUST still result in eventual dispatch. A queue message without its source commit MUST NOT be treated as authoritative.

### 27.3 Inbox

External webhooks/events are persisted with tenant/provider identity where verified, deduplication key, receive time, processing state, attempts, and safe payload reference. Consumers mark application only in the same transaction as resulting business effects.

### 27.4 Job execution

Jobs carry tenant, actor/initiator where relevant, correlation/causation, entitlement snapshot/reference, creation time, and schema version. Privileged jobs revalidate membership/tenant/policy at execution.

Workers use leases with heartbeat and stale-lease recovery. They assume at-least-once execution and produce idempotent effects. Retries are bounded and classified; poison jobs enter dead letter/manual review with safe replay.

### 27.5 Schedulers

Schedulers use deterministic period keys and database uniqueness, not memory locks alone. Multiple scheduler replicas MAY run safely. Missed periods are backfilled according to policy without duplicate invoices, reminders, expirations, or charges.

Long jobs batch by tenant and aggregate to avoid one large transaction. One tenant's failure is isolated and does not block all others.

### 27.6 Read models and caches

Cache and reporting projections are rebuildable and include source version/freshness. Authorization changes and entitlement reads that require strict correctness do not rely on stale caches beyond approved bounds. Cache invalidation is not the sole revocation mechanism.

## 28. Database and tenant-isolation design

### 28.1 Tenancy model

The initial deployment uses shared PostgreSQL database/schema with tenant IDs, application authorization, and PostgreSQL RLS defense in depth. Dedicated database/schema deployments MAY be offered later for enterprise isolation but are not silently mixed without migration/runbook support.

Every tenant-owned row has non-null `tenant_id`. Tenant ownership of globally internal entities is explicit, and cross-tenant relationships are prohibited by construction.

### 28.2 Request and job tenant context

Every authenticated request resolves identity and authorized membership before tenant business processing. URL/subdomain/header tenant selection is only a request to select a tenant.

Context contains tenant ID, user/identity ID, membership ID, effective permissions/scopes, request/correlation ID, authentication strength, and support-grant ID where applicable. Background jobs carry equivalent explicit context and validate it at execution.

### 28.3 RLS connection discipline

Within each tenant-scoped transaction:

1. begin on a non-owner, non-`BYPASSRLS` runtime role;
2. set validated tenant/actor context using transaction-local settings;
3. execute all tenant reads/writes on that same transaction/connection;
4. commit/rollback, returning a connection with no trusted tenant context.

`SET LOCAL` or equivalent transaction-scoped settings are preferred. `FORCE ROW LEVEL SECURITY` is enabled where table-owner access could otherwise bypass policy. Migration/owner roles are separate and never used by the API.

Platform cross-tenant operations use separate narrowly scoped roles/services and policies, not an application flag casually disabling RLS. FreeRADIUS roles receive only required NAS/policy/accounting access and are separately tested for tenant binding.

### 28.4 Relationship and uniqueness constraints

- Use composite unique keys such as `(tenant_id, id)` and composite foreign keys for tenant-owned relationships where needed.
- Scope uniqueness to tenant and relevant domain: invoice number, customer number, package code, service username, voucher code, NAS identity, and provider reference.
- Enforce non-negative monetary/usage values, valid currency exponents, valid periods, and balanced ledgers using constraints plus transactional checks.
- Prevent cross-tenant invoice/payment/service/location/router references even if both object IDs are valid.
- Use foreign-key deletion rules that preserve financial/network history; archives are preferred over cascade deletion.

### 28.5 High-volume data

Accounting records, health snapshots, heartbeats, notifications, audit events, and job history have explicit volume/retention policies. PostgreSQL time partitioning is used where measurements justify it, with tenant/time indexes aligned to query patterns and partition maintenance automated.

The initial retention configuration below is an operational proposal, not a legal conclusion:

| Data class | Proposed online detailed retention | Derived/archived treatment |
|---|---:|---|
| Connector heartbeats | 7 days | Daily availability aggregates for 13 months |
| Router/AP health snapshots | 30 days | Hourly/daily aggregates for 13 months |
| Raw RADIUS accounting | 90 days when RADIUS enabled | Daily/monthly usage aggregates for 24 months |
| Local-router session detail | 90 days | Subscriber-visible summary under tenant policy |
| Notification delivery detail | 90 days | Suppression/security evidence as required |
| Routine job/outbox/inbox payload | 30–90 days | Longer only for unresolved/financial evidence |
| Security and privileged audit | 24 months | Legal/security policy MAY require longer |
| Posted financial records | Finance/Legal-approved schedule | No automatic partition deletion before approval |

Privacy/Legal approves final schedules per jurisdiction and data flow. Partition deletion MUST respect legal holds and tenant deletion requirements. High-volume binary/payload content moves to protected object storage when appropriate.

### 28.6 Migration strategy

Migrations use expand/contract:

1. add backward-compatible schema;
2. deploy code that can operate with old/new shape;
3. backfill in bounded observable batches;
4. validate counts/invariants;
5. switch reads/writes;
6. remove old shape in a later release.

Destructive changes are not combined with irreversible data rewrites in one unattended deployment. Financial migrations include reconciliation before/after. Restore compatibility and roll-forward plans are tested in staging.

---

## 29. Security, privacy, and compliance

### 29.1 Security baseline

The application uses OWASP ASVS Level 2 as its initial verification baseline, together with the OWASP API Security Top 10 for external interfaces. High-risk network, payment, identity, and multi-tenancy controls receive targeted threat models and independent review before production.

The security program includes secure design review, dependency/container scanning, secret scanning, static analysis, migration review, integration tests, production hardening, vulnerability intake, and pre-launch penetration testing. Findings affecting tenant isolation, authentication, financial integrity, or network command execution are release blockers.

### 29.2 Encryption and secrets

- External connections use modern TLS; internal sensitive service connections use authenticated encryption appropriate to deployment.
- Router, NAS, merchant, connector-enrollment, API, and service-credit secrets use managed envelope encryption.
- Keys and data have separate access paths. Rotation, revocation, versioning, backup/recovery, and emergency access are documented.
- Secrets are never written to application, audit, queue, analytics, error, support, or access logs.
- API responses do not return stored router/NAS/merchant secrets. Private connector keys remain on the connector.
- Production secrets are injected through approved secret management, not committed configuration or images.

### 29.3 Application and API security

Controls include:

- server-side authorization on every protected action and object;
- strict schema/parameter validation and output encoding;
- CSRF protection for cookie-authenticated mutations and deliberate CORS policy;
- secure cookie attributes, session rotation, and revocation;
- endpoint/tenant/actor rate limits and anti-enumeration responses;
- SSRF protections for URLs, imports, router configuration, webhooks, and custom domains;
- safe file parsing and sandboxing where required;
- security headers, content restrictions, and provider-checkout script governance;
- scoped API keys and webhook signatures with rotation.

Administrative network access is restricted by policy. Nginx/WAF controls supplement rather than replace application security.

### 29.4 Security monitoring and response

Security events include repeated authentication/OTP/voucher failures, impossible or anomalous access, membership/role changes, MFA recovery, connector enrollment/revocation, support/break-glass access, secret export, financial adjustment, suspicious webhooks, and cross-tenant authorization denial patterns.

The incident-response plan defines severity, on-call, containment, evidence preservation, tenant/provider communication, regulatory assessment, recovery, and post-incident review. Credential/connector compromise has a tested revocation runbook.

Target remediation service levels are: actively exploited/critical exposure immediate containment and prioritized fix; other critical findings within 7 days; high findings within 30 days, with documented risk acceptance for exceptions.

### 29.5 Privacy roles and data inventory

For each data flow, the platform documents the applicable controller, joint-controller where relevant, processor, subprocessor, and tenant responsibilities. The usual starting model is:

- platform is controller for its own tenant-account, security, and SaaS-billing data;
- tenant is controller for its subscriber business data and platform acts as processor/service provider under contract;
- actual roles require Legal approval and MAY differ by feature/jurisdiction.

The data inventory covers identity/contact data, service addresses, support content, IP/MAC/session/accounting data, router telemetry, payment metadata, audit records, and exports. Each class records purpose, lawful basis/contractual basis, source, recipients, location, retention, and deletion method.

### 29.6 Data-subject and tenant rights

Workflows support access, correction, export, deletion/anonymization, objection/restriction, and consent withdrawal where applicable. Identity and authority are verified before disclosure. Tenant and platform responsibilities are routed rather than leaking requests across tenants.

Deletion distinguishes operational CRM data from financial, security, fraud, tax, and legal-hold records. Retained data is restricted and no longer used for ordinary product analytics. Marketing consent is separate from transactional service communication.

### 29.7 Nigerian and multi-jurisdiction requirements

Where the Nigeria Data Protection Act applies, the platform supports applicable NDPC obligations, including assessment and notification of qualifying personal-data breaches within the legally required period, including the Act's 72-hour controller-notification requirement where the breach is likely to risk rights and freedoms.

No feature in this document is, by itself, a legal determination. Before launch and expansion, Legal must approve:

- telecom/ISP/NCC responsibilities applicable to the platform and each operator;
- privacy registration/representative/DPO and cross-border-transfer requirements;
- tax invoice, fiscalization, retention, and consumer-protection rules;
- payment, stored-value, remittance, KYC/AML, settlement, and safeguarding obligations;
- lawful-request, session/NAT-log, and retention obligations where applicable.

The compliance register is country/feature specific. A Nigerian example configuration MUST NOT be treated as valid for every tenant.

### 29.8 Payment compliance

Hosted checkout is the default. The selected provider integration is assessed for applicable PCI DSS responsibilities and SAQ eligibility; outsourcing card processing does not eliminate all merchant responsibilities. Card data is not accepted through ordinary forms, logs, tickets, or APIs.

Platform-managed funds and transferable wallets remain disabled until their regulatory/operating model is separately approved.

### 29.9 Sensitive network logs

IP/MAC/session and optional NAT-correlation records are restricted operational data. Access is purpose-limited, audited, retained only under approved schedules, and excluded from routine analytics/support exports. CGNAT correlation is an optional post-ICR capability requiring precise time synchronization, port-range/session linkage, capacity planning, and legal review.

## 30. APIs, integrations, files, and custom domains

### 30.1 API contract

APIs are versioned REST interfaces documented with OpenAPI. Contracts define:

- authentication, tenant selection, authorization scope, and error semantics;
- resource/state representations, including commercial and provisioning states separately;
- pagination, filtering, sorting, limits, and stable field names;
- idempotency-key behavior and payload-hash conflict response;
- correlation IDs, rate-limit metadata, and safe problem details;
- compatibility, deprecation, and migration policy.

Generic CRUD endpoints MUST NOT bypass lifecycle commands. Error responses do not expose another tenant's existence or sensitive router/provider details.

### 30.2 External API access

External tenant API access is post-ICR. API credentials are hashed, scoped, tenant-bound, rotatable, optionally expiring, and visible only at creation. Permissions, IP restrictions where practical, quotas, replay-safe idempotency, revocation, and audit are mandatory.

Inbound integration endpoints use independent credentials rather than sharing browser sessions. Outbound integrations use allowlisted destinations, bounded redirects, DNS/IP revalidation against SSRF, timeouts, and secret-safe logging.

### 30.3 Payment and provider callbacks

Callback paths follow Section 16. Signature verification uses the correct tenant/merchant secret without allowing an attacker to select arbitrary credentials. Raw bodies needed for signature verification are handled exactly. Provider retries, IP changes, and out-of-order delivery are supported without weakening cryptographic verification.

### 30.4 File upload and storage

Uploads enforce extension/MIME/content consistency, size/count limits, authorization, tenant ownership, malware scanning where risk requires it, and safe parser behavior. SVG/HTML and other active content are sanitized or served as non-executable downloads from an isolated domain.

Objects are not public by default. Metadata contains tenant, classification, checksum, retention, creator, and scan state. Downloads use short-lived scoped authorization/signed URLs and audit sensitive access. Tenant exports and voucher-secret files have shorter retention and stronger controls than ordinary logos.

### 30.5 Import/export safety

Spreadsheet exports escape formula-like cells. Archive extraction prevents path traversal and decompression bombs. Large files stream without loading entire content into API memory. Object deletion follows retention/legal hold and does not remove financial evidence accidentally.

### 30.6 Custom-domain implementation

Domain onboarding verifies control using an approved DNS/HTTP challenge, issues certificates automatically, monitors renewal, and prevents an unverified domain from being attached to another tenant. Host mappings are cached with safe invalidation and strict canonicalization.

Cookies are scoped to the appropriate application host and never shared broadly across unrelated tenant custom domains. Captive return URLs and payment callbacks use explicit allowlists.

## 31. Monitoring, telemetry, and alerting

### 31.1 Observability

The platform collects structured logs, metrics, traces where useful, and health signals across API, workers, PostgreSQL, Redis/queue, object storage, connectors, RouterOS, payment providers, notifications, backups, and RADIUS when enabled.

Telemetry carries correlation/causation, tenant hash/internal ID where approved, operation, result, duration, and safe error class. Secrets and unnecessary PII are excluded. Logs are centralized, access-controlled, time-synchronized, and retained by class.

### 31.2 Business and network health

Monitor:

- API availability, p95/p99 latency, errors, saturation, and dependency health;
- queue depth/age, lease expiry, retries, dead letters, and outbox/inbox lag;
- payment attempts, webhook failures, unmatched transactions, ledger imbalance checks, and reconciliation age;
- provisioning backlog, unknown/degraded operations, drift, activation-pending age, and connector versions;
- router management/WAN signals, CPU/memory, uptime, packet loss/latency where measured, and observation freshness;
- RADIUS auth latency/rejections, accounting lag, stale sessions, NAS failover, and policy-data freshness;
- notification provider errors, trial/billing scheduler lag, backup success, restore-test age, and certificate expiry.

A router's management API being reachable is not labelled as proof of subscriber WAN quality. Each metric names its measurement method.

### 31.3 Alert quality

Alerts have severity, tenant/platform owner, threshold, duration, freshness, runbook, and escalation. Offline/flapping alerts use hysteresis and deduplication. Maintenance windows suppress expected noise without hiding later failures.

Critical alerts include cross-tenant isolation failure, ledger imbalance, confirmed payment without durable entitlement, prolonged activation backlog, connector compromise/revocation anomaly, widespread RADIUS failure, backup failure, and restore-test failure.

### 31.4 Telemetry scaling

Collection uses bounded queues, sampling/aggregation where safe, and backpressure. Telemetry loss MUST NOT drop financial records or block RADIUS authentication. High-cardinality labels such as raw subscriber ID, session ID, or voucher code are not placed in metrics.

Partition/retention jobs monitor lag and storage growth. Capacity alerts are based on projected exhaustion time, not only a fixed near-full threshold.

## 32. Performance, capacity, and scalability

### 32.1 SLO status

The values below are engineering SLO targets for release verification, not contractual customer SLAs until commercially approved. Measurements exclude customer-invalid requests from availability errors but include platform dependency failures. Scheduled maintenance treatment MUST be stated in the eventual customer SLA.

### 32.2 Initial performance targets

| Operation | Target under the approved ICR load envelope |
|---|---|
| Interactive management reads | p95 ≤ 750 ms; p99 ≤ 2 s |
| Ordinary management writes | p95 ≤ 1 s; p99 ≤ 2.5 s, excluding asynchronous completion |
| Voucher redemption to durable entitlement | p95 ≤ 1.5 s; p99 ≤ 3 s |
| Payment webhook durable verified inbox acknowledgement | p95 ≤ 2 s when provider verification is asynchronous |
| Online router activation after committed entitlement | p95 ≤ 60 s; p99 ≤ 5 min |
| Trial/expiry scheduler detection lag | ≤ 5 min |
| Ordinary notification handoff after committed event | p95 ≤ 5 min while provider is healthy |
| Common dashboards | p95 ≤ 2 s with documented data freshness |

Exports, large imports, provider-hosted interactions, router commands while offline, and third-party delivery have separate asynchronous SLOs and visible progress.

### 32.3 ICR load-test envelope

The minimum initial engineering envelope, to be confirmed before launch, is:

- 100 active tenants and 100,000 subscriber CRM records;
- 10,000 observed active hotspot sessions and at least 24 months of representative invoice/payment history;
- 100 concurrent operator users plus representative subscriber traffic;
- sustained payment callback load of 20 events/second for 15 minutes with duplicates/out-of-order events;
- voucher batch generation/export at the configured maximum without starving redemption/payment traffic;
- expected session polling volume based on supported router count and freshness target.

This is a test baseline, not an advertised hard capacity. Production limits are set from measured results and tenant plan entitlements.

### 32.4 RADIUS capacity envelope

Before enabling hosted RADIUS, the load plan MUST derive:

```text
accounting_events_per_second ≈ active_sessions ÷ interim_interval_seconds
```

The calculation includes start/stop bursts, NAS retries, duplicated packets, failover, and at least one failed worker/database node. The initial RADIUS release test includes at least 10,000 active sessions, 100 authentications/second sustained, a defined authentication burst, and the corresponding accounting rate for the configured interim interval for one hour.

RADIUS server-processing targets are p95 ≤ 300 ms and p99 ≤ 750 ms under that envelope, excluding external network transit. Production values are revised from NAS/provider requirements and measured results.

### 32.5 Scalability rules

- API and worker processes are stateless except for explicit leases/connections and scale horizontally.
- PostgreSQL reads/writes are bounded and indexed from actual query plans; no unbounded report runs on the primary request path.
- Per-tenant quotas prevent noisy-neighbor exhaustion.
- Large jobs batch, checkpoint, and resume.
- Hotspot sessions/accounting and health data use partitioning/retention from Section 28.
- Connection pools have per-service limits whose sum respects database capacity.
- Load tests include a large tenant, not only many small tenants.

## 33. Availability, backup, and disaster recovery

### 33.1 Availability targets

| Service | Monthly engineering target |
|---|---:|
| Management/subscriber application API | 99.9% |
| Production hosted RADIUS authentication when released | 99.95% |
| Accounting ingestion | 99.9%, with durable recovery and freshness SLO |
| Internal schedulers | Measured by completion lag rather than HTTP availability |

Third-party provider outages are tracked separately but do not excuse misleading status or loss of already received durable data. The platform degrades explicitly: manual operations continue where safe, online payment remains pending/unavailable, and network work queues without duplicate effects.

### 33.2 Failure-domain design

Production deploys redundant API/worker instances and removes single-process schedulers as points of duplication risk. PostgreSQL high availability, Redis persistence/replication, object-storage durability, and RADIUS failover are selected and tested according to their SLOs.

No high-availability claim is made for a single Docker Compose host. Compose MAY support development/small pilots, but commercial production topology MUST match its approved availability target.

### 33.3 Backup policy

Backups include PostgreSQL, critical object storage, encryption-key recovery material under separate controls, connector/RADIUS configuration, and required infrastructure configuration. Database backups support point-in-time recovery.

Default ICR recovery objectives are:

- **RPO:** no more than 15 minutes of committed database data;
- **RTO:** core management and payment-inbox service restored within 4 hours of declared disaster;
- RADIUS disaster recovery target and regional failover are approved separately before that release.

Backups are encrypted, access-restricted, retained in a separate failure domain/account where practical, monitored for completion/integrity, and covered by retention/legal-hold policy.

### 33.4 Restore verification

Before ICR launch and at least quarterly thereafter:

1. restore production-like data to an isolated environment;
2. verify ledger balance, row counts, tenant boundaries, object references, and key access;
3. replay a sample of outbox/inbox work without duplicate external effects;
4. measure actual RPO/RTO;
5. document gaps and remediate release-blocking issues.

A successful backup job without a restore test is not proof of recoverability. Tenant-level restore/export is handled carefully to avoid rolling back other tenants; point-in-time recovery plus selective reconciliation is documented.

### 33.5 Disaster recovery and rollback

Runbooks cover region/host loss, database restore, queue loss/rebuild, object loss, key compromise, provider outage, and bad deployment. Redis/queue loss does not erase committed outbox operations. Recovery replays safely and reconciles provider/router state before enabling all workers.

Application rollback is supported only when schema/data compatibility is proven; otherwise roll forward using the expand/contract plan.

## 34. Audit trail and system history

### 34.1 Audited actions

Audit coverage includes:

- tenant registration, provisioning, owner/membership/role/MFA/session changes;
- plan, entitlement, trial, subscription, support-grant, retention, and deletion changes;
- subscriber/service creation, modification, suspension, renewal, override, and credential action;
- package/version and voucher batch/allocation/sale/redemption/revocation/export actions;
- invoice issue/credit/void, payment, allocation, adjustment, refund/reversal/chargeback, and reconciliation resolution;
- connector enrollment/rotation/revocation, router command, drift/reconciliation, disconnect, and RADIUS policy changes;
- support access, impersonation, break-glass, sensitive reads, exports, downloads, and administrative changes.

Authentication/security audit is linked by correlation while avoiding sensitive token/payload content.

### 34.2 Event content

An audit event records:

- actual actor, effective subject, tenant/membership/support grant, and auth strength;
- action, entity type/ID, location/scope, timestamp, source IP/device/user agent where appropriate;
- reason, correlation/causation, request/job/operation ID, and outcome;
- approved before/after changes or a safe diff reference;
- previous event/integrity metadata where tamper evidence is implemented.

Passwords, OTPs, session/API tokens, private keys, full voucher secrets, router/NAS secrets, payment card data, and unnecessary sensitive free text are never recorded. Diffs redact secrets and minimize PII.

### 34.3 Integrity and access

Audit records are append-only to application roles and have separate restricted administration. Retention, legal hold, export, and deletion follow Section 28/29. High-assurance deployments SHOULD use signed/hash-chained batches or immutable object-lock evidence and periodic verification.

Audit read/export is itself audited. Platform and tenant trails are logically separate but correlate support actions across both without duplicating sensitive payloads.

## 35. Additional non-functional requirements

### 35.1 Time, locale, and currency

- UTC instants are used for storage and cross-system contracts; IANA zones drive local calendar rules.
- Currency uses ISO codes and exponent-aware integer minor units.
- Dates, numbers, phones, names, and currencies are localized; tenant locale does not alter stored financial meaning.
- Multi-currency settlement is not implied by displaying multiple package currencies. A single ledger transaction balances per currency.

### 35.2 Accessibility and responsive experience

Operator and subscriber web experiences target WCAG 2.2 AA, keyboard operation, readable focus/errors, responsive layouts, and usable low-bandwidth behavior. Voucher printing/PDF output remains legible and does not rely solely on color.

### 35.3 Reliability and data portability

Tenants can export their eligible business data in documented machine-readable formats plus human-readable invoices/receipts where applicable. Exports preserve tenant scope and referential metadata needed for migration. Secret/network exports require separate stronger permission.

### 35.4 Maintainability

- Modules have named owners, public application boundaries, and documented invariants.
- Critical domain rules live in application/domain services and database constraints, not only handlers or ORM hooks.
- API/schema/job payloads have versioning and compatibility rules.
- CI runs deterministic generation checks, unit/integration tests, security checks, migration tests, and concurrency/failure suites relevant to the change.
- Router/provider simulators are used for repeatable tests, supplemented by real RouterOS/provider staging verification.

### 35.5 Privacy-preserving environments

Development, testing, staging, and production are separate. Production data is not copied to lower environments without authorization and effective anonymization that preserves required test shapes. Live payment/router credentials are never used in ordinary developer environments.

## 36. Delivery roadmap

### 36.1 Phase 0 — technical and operational proofs

Complete before commercial build commitments:

- Authula, Ent/sqlc/pgx, Atlas, RLS, and Asynq/Redis POCs;
- connector threat model and RouterOS compatibility prototype;
- payment-provider sandbox/webhook/reconciliation POC;
- domain/schema review, financial account mapping, privacy register, and initial threat models;
- measurable load/backup/restore environment.

Exit: no unresolved critical unknown in identity, shared transactions, tenant isolation, secure router connectivity, or payment verification.

### 36.2 Phase 1 — ICR SaaS foundation

Deliver:

- registration, mandatory email verification, risk-based phone verification, and terms evidence;
- tenant provisioning saga, owner/membership, basic roles/scopes, MFA for privileged users;
- business profile, default location, simple versioned SaaS plans/trial/entitlements;
- essential in-app/email notifications and trial reminders;
- platform administration, audit, support-access grants, file controls, and data export baseline;
- outbox/inbox/job infrastructure, monitoring, backups, and restore tests.

Simple ICR SaaS billing supports fixed plans and manual/selected-provider payment. Subscriber-count overage pricing is post-ICR unless its complete tests are delivered.

### 36.3 Phase 2 — ICR secure hotspot core

Deliver:

- outbound mTLS connector and RouterOS compatibility matrix;
- router onboarding, health, command allowlist, desired/observed state, reconciliation, and audit;
- versioned elapsed-time packages, rate profiles, availability, subscribers, and hotspot services;
- secure voucher generation/inventory/printing/sale/redemption;
- manual payments, immutable issued invoices/receipts, double-entry subledger, suspension/reactivation, and basic reports;
- paid/activation-pending/degraded UX and recovery tools.

Advanced agent settlement, wallets, cumulative online time, and postpaid billing are excluded.

### 36.4 Phase 3 — ICR online payment and commercial gate

Deliver:

- one tenant-owned hosted-payment provider, webhook inbox, provider verification, and daily reconciliation;
- subscriber/captive portal, package purchase, renewal, voucher redemption, receipts, and visible asynchronous status;
- online activation recovery, refund/reversal controls according to scope, exports, alerts, and operational runbooks;
- end-to-end load, isolation, failure, security, backup/restore, and penetration-test gates.

Commercial launch requires every ICR criterion in Section 38. Data-quota packages remain disabled unless their optional gate passes.

### 36.5 Phase 4 — billing and channel expansion

Deliver as separately accepted increments:

- Flutterwave/Monnify or additional provider adapters;
- recurring subscriber billing, proration, dunning, and postpaid accounts;
- approved closed service credits, sales-agent ledgers/settlement, and advanced commissions;
- advanced custom roles and delegated location-scope administration, bulk migration, scheduled reports, custom domains, and scoped external APIs;
- additional RouterOS capabilities and tested AP monitoring.

### 36.6 Phase 5 — RADIUS and PPPoE

Deliver:

- protected hosted RADIUS transport, NAS registry, authorization, high availability, and failover;
- PPPoE accounts/profiles, CoA/Disconnect, accounting normalization, shared quotas, and session reconciliation;
- RADIUS-specific capacity/SLO/DR verification;
- online-time/data-charging policies only after accounting acceptance tests.

### 36.7 Phase 6 — broader WISP and enterprise operations

Deliver:

- CPE/fixed-wireless inventory, IPAM, IPv6/DHCPv6-PD, DHCP-managed services, and wireless-link monitoring;
- optional CGNAT correlation with legal/capacity approval;
- additional AP/controller integrations, topology, field-service workflows, and enterprise contracts;
- advanced analytics/warehouse exports only when justified by measured scale.

## 37. Initial commercial release definition

### 37.1 ICR feature list

The commercial ICR contains exactly the following product groups:

1. tenant registration, verification, provisioning, owner/staff access, and mandatory privileged MFA;
2. fixed/simple SaaS plan, 14-day trial, entitlement enforcement, subscription administration, and SaaS payment workflow;
3. business profile, basic branding, location, onboarding checklist, and essential notifications;
4. secure connector enrollment/rotation/revocation and supported RouterOS hotspot integration;
5. router status, health, selected active sessions, synchronization, drift, and audited allowlisted operations;
6. subscriber CRM and elapsed-time hotspot services with versioned packages/rate limits;
7. secure voucher batches, inventory, sale, print/QR, redemption, revocation, and basic voucher reports;
8. draft/issued invoices, immutable issued terms, manual payments, receipts, allocations, and ledger integrity;
9. one hosted online-payment provider with durable inbox, verification, reconciliation, and refund handling required by launch policy;
10. subscriber/captive portal, package purchase/renewal, redemption, payment/status/history, and support contact;
11. service suspension/reactivation, activation-pending recovery, session disconnect, and network reconciliation;
12. tenant/platform dashboards, scoped reports/exports, audit trails, monitoring, backup/restore, and runbooks.

### 37.2 Explicitly deferred

- hosted RADIUS, PPPoE, DHCP-managed and fixed-wireless service activation;
- universal AP configuration and advanced CPE/IPAM/IPv6 operations;
- cumulative online-time packages and postpaid/usage charging;
- transferable wallets, cross-tenant credit, and platform-held merchant settlement;
- advanced agent commission/settlement and complex reseller hierarchies;
- complex recurring proration, late fees, and multi-currency settlement;
- multiple online-payment providers in the same release;
- custom tenant roles beyond the shipped role/scoping set, unless required for basic location security;
- native mobile apps, AI optimization, ERP replacement, and predictive analytics.

### 37.3 Commercial readiness gates

Launch MUST be blocked until:

- all critical/high tenant-isolation, payment, connector, and authentication findings are closed or formally risk-accepted by authorized owners;
- payment-to-activation and router-failure tests pass end to end on real supported RouterOS;
- ledger/allocation/reconciliation invariants pass concurrency tests;
- restore objectives are demonstrated;
- runbooks/on-call/alerting are operational;
- Legal/Finance/Product approvals in Section 40 required for enabled features are recorded;
- user documentation accurately states supported RouterOS, payment, package, and provisioning behavior.

## 38. Acceptance criteria and verification matrix

### 38.1 Onboarding and tenant isolation

- [ ] A new operator can register, verify email, accept versioned terms, and receive exactly one active workspace after retries.
- [ ] Provisioning replay does not duplicate identity links, tenants, owners, roles, trials, sequences, or notifications.
- [ ] Required phone/risk verification and recovery behave according to approved policy.
- [ ] Trial entitlement starts once and reminders fire once per configured event/channel.
- [ ] Concurrent SaaS billing workers issue one deterministic invoice and verified SaaS payment renews only the intended period.
- [ ] Failed SaaS payment applies PastDue/grace/restriction policy while preserving owner payment/export access and existing paid subscriber service.
- [ ] SaaS reactivation after confirmed payment restores management access and reconciliation without duplicate invoices or mass network changes.
- [ ] Effective-dated plan changes never recalculate an already issued invoice.
- [ ] Tenant A cannot read/mutate Tenant B data through IDs, search, joins, exports, support, files, jobs, caches, or connection-pool reuse.
- [ ] Composite relationships reject cross-tenant subscriber/service/invoice/router/location references.
- [ ] Platform support access expires and is scoped, logged, revocable, and excluded from ordinary tenant membership.
- [ ] A revoked member loses access and cannot execute previously queued privileged work after revalidation.

### 38.2 Identity and authorization

- [ ] Privileged roles require MFA and sensitive actions require fresh step-up authentication.
- [ ] Role assignment cannot exceed the grantor's authority or create platform permissions.
- [ ] Location scope applies to lists, direct reads, reports, exports, and mutations.
- [ ] Session/device revocation meets the documented identity POC/SLO.
- [ ] Break-glass access generates alerts and post-use review evidence.

### 38.3 Connector and RouterOS

- [ ] Enrollment codes expire, are single-use, and bind the connector to the correct tenant.
- [ ] mTLS rejects unknown/revoked/wrong-tenant connectors; certificate rotation and recovery pass.
- [ ] RouterOS credentials are least-privilege, encrypted, rotatable, and absent from responses/logs.
- [ ] Unsupported commands/scripts and invalid parameters are rejected before network execution.
- [ ] Database commit followed by dispatcher crash still produces eventual command execution.
- [ ] Command duplication does not create duplicate hotspot users/profiles or unsafe mutations.
- [ ] A post-dispatch timeout becomes Unknown and reconciles before retry.
- [ ] Out-of-band edits produce drift and follow approved reapply/manual-review policy without overwriting unrelated configuration.
- [ ] Connector/router outages preserve desired state and show accurate freshness/degraded status.

### 38.4 Packages, vouchers, and service lifecycle

- [ ] Editing a package creates a version and does not change previously sold terms.
- [ ] Elapsed, calendar, fixed-window, first-authentication, and pre-activation expiry cases match their definitions.
- [ ] Month-end, leap-year, daylight-saving, 30-day-versus-calendar-month, and timezone tests pass.
- [ ] Early renewal, expired renewal, stacking, non-stackable purchase, and next-cycle change follow displayed rules.
- [ ] Continuous elapsed time does not pause on disconnect.
- [ ] Voucher codes have approved entropy/uniqueness and cannot be guessed at an unsafe rate.
- [ ] Concurrent redemption of one single-use voucher creates exactly one redemption/service/entitlement.
- [ ] Sold-unredeemed, redeemed-provisioning-pending, expired, revoked, refunded, and reused-idempotent-request states behave independently and correctly.
- [ ] Suspension/reactivation changes commercial and provisioning states independently and recovers after router outage.
- [ ] Tenant SaaS suspension does not mass-disconnect existing paid subscribers.

### 38.5 Payments and ledger

- [ ] Hosted redirect alone cannot activate service or mark payment successful.
- [ ] Invalid signatures, wrong merchant, wrong tenant/reference, wrong amount, and wrong currency are rejected/quarantined.
- [ ] Duplicate/concurrent/out-of-order callbacks create at most one confirmed payment, ledger transaction, allocation, entitlement change, and receipt.
- [ ] Provider verification happens before confirmed success; durable inbox acknowledgement meets its SLO.
- [ ] Late success after timeout/expiry follows provider verification and unmatched/purpose policy.
- [ ] Partial payment, overpayment, multiple attempts, multiple allocations, and residual rounding reconcile exactly.
- [ ] No concurrent workflow can over-allocate, over-refund, over-reverse, or create an unbalanced ledger transaction.
- [ ] Issued invoice lines and posted financial entries reject direct mutation.
- [ ] Refund, reversal, and chargeback are distinct and invoke service policy independently.
- [ ] Payment success with offline router produces paid/activation-pending, retries, alerts, and no duplicate charge/credit.
- [ ] Daily provider and settlement reconciliation detects seeded missing/mismatched/duplicate transactions.

### 38.6 Optional data-quota gate

These tests are mandatory before enabling data quotas, even if other ICR features launch:

- [ ] Duplicate interim events are idempotent while legitimate counter-advancing interims are retained.
- [ ] Out-of-order start/interim/stop and late stop produce correct canonical session history.
- [ ] Octet/Gigawords wrap, counter reset, NAS reboot, and negative/regression cases do not fabricate usage.
- [ ] Missing stop, Accounting-On/Off, and stale-session reconciliation preserve uncertainty accurately.
- [ ] Concurrent sessions consuming one shared quota cannot exceed the approved accounting tolerance without detection/reconciliation.
- [ ] Quota exhaustion, top-up, renewal, and reauthentication/CoA are idempotent.
- [ ] Displayed usage states freshness/tolerance and is not represented as exact financial usage unless separately approved.

### 38.7 RADIUS/PPPoE release gate

- [ ] Unknown/wrong-tenant NAS requests fail closed and are logged safely.
- [ ] Public unprotected RADIUS authentication is impossible in the tested deployment.
- [ ] Supported Message-Authenticator/BlastRADIUS controls and no-downgrade behavior are verified.
- [ ] Session-Timeout and rate/IP attributes reflect remaining entitlement and NAS capability.
- [ ] Database/Redis/notification failure does not cause automatic unrestricted access.
- [ ] Primary/secondary RADIUS failover meets authentication/accounting SLOs.
- [ ] CoA/Disconnect authenticates NAS/tenant/session and handles retry/NAK/timeout correctly.
- [ ] Capacity tests include interim accounting, retry storms, one failed node, and recovery backlog.

### 38.8 Performance, recovery, and operations

- [ ] The Section 32 ICR load envelope meets latency/error targets with a large-tenant dataset.
- [ ] Scheduler replicas and missed-run backfill create no duplicate invoices/reminders/expiry actions.
- [ ] Queue loss/rebuild recovers committed outbox work without duplicate financial/network effects.
- [ ] PostgreSQL PITR restore meets RPO/RTO and validates tenant, ledger, object, and key recovery.
- [ ] A large export cannot exhaust API memory or bypass location/tenant scope.
- [ ] Alerts have tested routing/runbooks and stale telemetry is visibly marked.
- [ ] Production restore, incident, connector-compromise, payment-provider-outage, and bad-deployment exercises have dated evidence.

## 39. Operational procedures

### 39.1 Required runbooks

The following runbooks exist before ICR launch:

- tenant provisioning retry, orphan cleanup, ownership recovery, suspension, export, and deletion;
- connector enrollment, upgrade, certificate rotation, revocation, compromise, and router credential rotation;
- provisioning unknown/degraded recovery, drift review, session disconnection, and mass-operation approval;
- payment inbox replay, unmatched transaction, duplicate/mismatch, refund/reversal/chargeback, and provider outage;
- ledger invariant check, reconciliation assignment, manual cash close, and financial migration;
- notification/provider failure, dead-letter replay, scheduler backfill, and queue recovery;
- backup failure, PITR restore, object/key recovery, disaster declaration, and service re-enablement;
- identity lockout/MFA recovery, support grant, break glass, security incident, and privacy request/breach assessment.

Every runbook identifies owner, prerequisites, blast radius, verification, rollback/recovery, communication, and audit evidence.

### 39.2 Deployment

Deployments run reviewed migrations, compatibility checks, smoke tests, financial/tenant invariant probes, and controlled worker/API rollout. Workers are paused or version-compatible during sensitive migrations. Automatic deployment success does not override active financial/reconciliation alerts.

### 39.3 Manual interventions

Manual repair uses audited administrative commands rather than direct SQL wherever possible. Exceptional SQL requires approved change evidence, transaction backup/restore planning, affected-row verification, and subsequent application/ledger reconciliation. Direct balance, posted-entry, issued-invoice, or tenant-ID edits are prohibited.

### 39.4 Routine reviews

- Daily: payment/reconciliation exceptions, activation backlog, dead letters, backup status, and security alerts.
- Weekly: drift, stale sessions, capacity projections, connector versions, failed jobs, and support/break-glass grants.
- Monthly: access/role review, retention jobs, SLO/error budget, provider fees/settlement, and restore-sample checks.
- Quarterly: full restore exercise, incident/failover exercise, dependency/security review, and compliance/retention review.

## 40. Assumptions and approval register

The following defaults make the specification implementable without pretending unresolved business/legal decisions are settled.

| Topic | Conservative/default decision | Required approval before change |
|---|---|---|
| ICR product | MikroTik hotspot billing only | Product |
| Router connectivity | Outbound mTLS connector; direct API exception only | Security + Operations |
| RouterOS versions | Only tested compatibility matrix | Network Operations |
| Identity | Authula candidate behind internal interface; application owns authorization | Security + Architecture |
| Phone verification | Email mandatory; phone risk-based initially | Product + Security |
| Subscriber merchant model | Tenant-owned merchant account | Finance + Legal |
| ICR payment provider | One hosted provider; Paystack candidate after POC | Product + Finance + Security |
| Platform-held subscriber funds | Disabled | Finance + Legal |
| Wallet/service credit | Disabled in ICR; later closed, tenant-scoped, non-transferable | Finance + Legal + Product |
| Currency | One tenant payment currency and one merchant settlement currency in ICR | Finance |
| SaaS pricing | Fixed simple plans in ICR; amounts configurable | Product + Finance |
| Usage-based SaaS count | Daily peak when enabled | Product + Finance |
| Voucher access | Continuous elapsed time; first-authentication activation when package states it | Product |
| Paid activation delay | Payment remains successful; compensation only by explicit adjustment | Product + Finance + Legal as needed |
| Refund service action | Separate policy-driven decision, not automatic deletion/suspension | Product + Finance + Legal |
| Data quota | Disabled until optional accounting gate passes | Product + Network Operations |
| RADIUS outage | No automatic fail-open | Security + Network Operations |
| Tenant SaaS suspension | Management-plane restriction, no automatic mass disconnect | Product + Operations + Legal |
| Retention numbers | Operational proposals only; jurisdiction schedule controls | Legal + Privacy + Finance |
| Tax/invoice treatment | Versioned configurable rules; no universal fiscal claim | Finance + Legal |
| Telecom/NCC/lawful retention | Country/operator-specific register; no assumed universal rule | Legal |
| SLOs | Engineering targets, not customer contractual SLAs | Product + Operations + Legal for SLA |
| ICR load envelope | Minimum test baseline, revised with measured production targets | Architecture + Operations |
| Frontend | Responsive web; framework selected independently | Architecture + Product |
| CGNAT correlation | Post-ICR and disabled by default | Legal + Security + Network Operations |

Approved changes MUST record decision owner, date, affected requirements, migration impact, and documentation updates.

## 41. Reference baselines

The following references inform implementation; applicable newer standards, vendor advisories, and jurisdictional guidance MUST be reviewed during implementation rather than treating this list as exhaustive.

- [RFC 2865 — RADIUS](https://www.rfc-editor.org/rfc/rfc2865.html)
- [RFC 2866 — RADIUS Accounting](https://www.rfc-editor.org/rfc/rfc2866.html)
- [RFC 2869 — RADIUS Extensions, including Gigawords counters](https://www.rfc-editor.org/rfc/rfc2869.html)
- [RFC 5176 — Dynamic Authorization Extensions to RADIUS](https://www.rfc-editor.org/rfc/rfc5176.html)
- [RFC 6614 — TLS Encryption for RADIUS](https://www.rfc-editor.org/rfc/rfc6614.html)
- [FreeRADIUS BlastRADIUS vulnerability and mitigation guidance](https://freeradius.org/vul_notifications/2024/07/09/blastradius.html)
- [MikroTik RouterOS API documentation](https://help.mikrotik.com/docs/spaces/ROS/pages/47579160/API)
- [MikroTik RouterOS services, including API-SSL](https://help.mikrotik.com/docs/spaces/ROS/pages/103841820/Services)
- [Nigeria Data Protection Act 2023](https://ndpc.gov.ng/wp-content/uploads/2024/03/Nigeria_Data_Protection_Act_2023.pdf)
- [PCI SSC guidance on outsourced payment processing](https://www.pcisecuritystandards.org/faqs/does-pci-dss-apply-to-merchants-who-outsource-all-payment-processing-operations-and-never-store-process-or-transmit-cardholder-data/)
- [OWASP Application Security Verification Standard](https://owasp.org/www-project-application-security-verification-standard/)
- [OWASP API Security Top 10](https://owasp.org/www-project-api-security/)

---

**End of master specification.**
