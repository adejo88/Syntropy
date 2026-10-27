# Customer accounts and data plans — implementation plan

- **Date:** 2026-10-09
- **Status:** R1 code implemented, with physical-device validation and production activation pending. R2 and R3 remain unimplemented; work-package acceptance criteria below are requirements, not a record that every gate has passed.
- **Inputs:** [Account research and updated scope](../research/2026-10-08-self-service-customer-accounts-data-plans.md), [design audit](../research/2026-10-09-self-service-customer-accounts-audit.md), [current accounting implementation](2026-10-09-accounting-and-reporting.md).
- **Baseline:** Plan originally based on `110af27`, including existing uncommitted accounting/audit changes through migration 000049. R1 added migrations 000050 and 000051. Recheck the current tree, migration numbering and interfaces before continuing; do not overwrite concurrent work.
- **Product decision:** Customers register from the captive portal using **phone number and password**. No email is required for account creation. Email verification, SMS/WhatsApp/voice OTP, and automated email/SMS password reset are deferred. Existing transactional messaging is a separate feature, not an account-registration dependency.
- **Outcome:** A customer can keep an account across purchases, view their own plans, buy again, redeem vouchers and reconnect to an eligible active plan. Account login remains available when internet access has expired.

> Implementation: the [R1 release notes and rollout runbook](2026-10-09-customer-accounts-release.md) record delivered behavior, validation, interface adjustments and the remaining R2/R3 work. R1 still requires the physical captive-device canary before production activation.

> Deferred work: the [R2/R3 implementation handoff](2026-10-09-customer-accounts-deferred-wallet-renewals.md) provides the current blockers, code entry points and gates for CA-11–18. Account credentials do not enable wallet access, legacy-balance migration or automatic renewal.

## 1. Delivery scope and sequence

| Release | Included | Exit condition |
|---|---|---|
| **R1 — customer accounts** | Signup/login/logout, support-assisted recovery, account-owned direct purchases and voucher redemption, safe claiming of new guest purchases, plan history/usage, reconnect, session management and privacy operations | The complete phone/password journey passes tenant, capability, payment and captive-device checks; no email/SMS provider is needed. |
| **R2 — wallet and paid changes** | Account-owned wallet funding/spending, explicit time extensions and byte add-ons, reliable live delivery, statements and financial reconciliation | One receipt has one correct financial allocation; concurrent spending and delivery failures are recoverable. |
| **R3 — selected automatic renewal** | Opt-in renewal of a chosen service from wallet funds, then optional Paystack reusable authorization charging | One charge per scheduled period, no overlapping validity or renewal chains, cancellation and unknown-charge recovery work. |
| **Later, separately scoped** | Contact verification/OTP, automatic contact-based reset, voucher-to-money conversion, pooled account quotas, family accounts, roaming, consumer MAC auth, Passpoint/OpenRoaming | Explicit product and enforcement contracts before implementation. |

R1 is independently scoped and does not require wallet funding or automatic renewal. Neither may be enabled as a side effect of adding account credentials. R2/R3 have implementation work below, but remain unimplemented and unavailable until their own acceptance gates pass. No delivery dates are inferred from this plan.

## 2. Architecture and decisions

### 2.1 Preserve the established boundaries

[ADR-0006](../adr/0006-entitlement-identity.md) keeps the entitlement as the access identity; [ADR-0012](../adr/0012-voucher-code-not-aaa-secret.md) keeps vouchers separate from random AAA secrets; [ADR-0014](../adr/0014-hotspot-pap-open-wifi-posture.md) bounds the accepted PAP risk. [ADR-0013](../adr/0013-tenant-provisioning-posture.md) continues to close operator self-signup. [ADR-0005](../adr/0005-money-kobo-outbox.md) and the accounting implementation govern money and delivery.

```mermaid
flowchart LR
    A[Customer account] -->|owns| O[Order / payment intent]
    O -->|verified fulfillment| E[Entitlement]
    A -->|authorized reconnect| E
    E --> R[Per-entitlement RADIUS identity]
    C[Phone-keyed CRM record] -. association only .-> E
```

The Go API remains the only service boundary. Next.js uses its existing same-origin `/v1` proxy; it never reads the database, retrieves `radcheck` itself or charges a provider directly. Keep operator JWT/agent PIN authentication unchanged. Do not replace `e_<uuid>` with a phone or account ID, and never send a customer password, session cookie or recovery secret to the router's HTTP PAP endpoint.

### 2.2 Decide ownership independently of phone

The normalized phone is an **unverified, organization-scoped login identifier**. Successful registration establishes control of that account's password, not ownership of the phone or every record containing it. Enforce uniqueness on `(org_id, phone_normalized)`; never overwrite an existing account during duplicate registration. Use the existing Nigerian canonical form `0XXXXXXXXXX`, with strict ASCII digit validation and consistent handling of `+234` input. Share one normalization contract across account routes; do not treat `CITEXT` as phone normalization.

`customer_accounts.id` is the authorization identity. Existing `customers.id` remains a CRM identity. Registration may leave its CRM association null when only a phone match is available; it must not attach existing history, change CRM details, unblock a record or expose `customers.balance_kobo`. Any later association is tenant-checked and does not itself grant resource ownership. Historical accounts are not created by migration.

The same phone may have independent accounts in different organizations. For R1, one browser cookie represents one active customer account/organization; visiting another organization requires its own login. A wrong-organization or invalid cookie must produce an explicit login/context error, not silently turn an authenticated purchase into a guest purchase. The router slug is resolved server-side and is never authorization proof.

### 2.3 Choose precise plan behavior

| Operation | Contract |
|---|---|
| Buy / buy again, R1 | Create a new order and entitlement with immutable price/package snapshot. Preserve the current fulfillment-time validity behavior and display the actual start/expiry; do not promise first-traffic activation or automatic stacking. |
| Redeem voucher, R1 | Consume the voucher under its existing eligibility rules and create an account-owned grant atomically. A voucher's purchaser and its eventual redeemer may be different people; buying a gift voucher does not grant ownership of the recipient's access. |
| Reconnect, R1 | Choose one owned, active, unexpired, unexhausted hotspot entitlement allowed on this NAS; authenticate using its existing machine secret. |
| Time extension, R2 | Add a priced duration to an active grant's expiry; preserve consumed bytes, existing funding history and already earned revenue. Reject terminal/expired grants; offer a new purchase instead. |
| Byte add-on, R2 | Add a priced allowance to an active grant without resetting consumed bytes or extending time. Initially preserve existing FUP consumption; any FUP reset requires an explicit new policy. |
| Automatic renewal, R3 | Renew the selected service once per period, with a new grant that cannot become usable before the old period ends. |

Several independently purchased plans may coexist. R1 lists them independently and lets the customer choose; no account-wide pooling, implicit priority switching or promise that their device allowances combine. A plan at one router is not automatically a roaming plan. Customer-wide usage totals are display projections; quota enforcement remains per entitlement.

## 3. Module and schema changes

### 3.1 Module responsibilities

| Module | Responsibility / interface boundary |
|---|---|
| New `services/api/internal/customeraccounts` | Customer password/session lifecycle, tenant-scoped principal, resource ownership checks, recovery/closure operations. Keep SQL, security decisions and HTTP adapters in focused files. |
| Existing `internal/customers` | Staff-facing CRM only; no authority to infer account ownership from phone. |
| Existing `internal/portal` | Thin account/purchase/reconnect handlers resolving the hotspot and invoking domain services. Do not grow `handler.go` into the account implementation. |
| Existing `internal/payments` and `internal/agents` | Persist the authenticated owner within intent creation/redemption and copy ownership during fulfillment in the same transaction. Distinguish order purchaser from voucher recipient. |
| Existing `internal/restore` / `internal/radiuswriter` | Reuse valid-entitlement and credential-loading logic behind an explicit authorization boundary; maintain machine-secret storage and worker-owned AAA writes. |
| Existing `internal/accounting`; new account wallet service in R2 | One journal/posting authority. Account wallet operations compose receipt, journal, balance projection, grant and outbox work in the caller's transaction. |
| Existing outbox/acctsync and hub-agent CoA | Apply access changes, classify delivery outcomes and reconcile enforcement. |
| New `apps/web/src/lib/customer-account.ts` and portal account components | Typed API contracts, account UI and session state. Reuse existing portal/activation components; do not append a second auth framework to the global admin client. |

Introduce only transaction-aware interfaces required by these flows. Account ownership must be derived from a trusted principal, not a body field. Helpers that already start/commit their own transaction cannot be naively nested into a money operation.

### 3.2 R1 schema

Use new sequential migrations after the current maximum; do not reserve numbers now or edit already-applied migrations.

| Change | Required fields / constraints |
|---|---|
| `customer_accounts` | UUID, org ID, canonical phone, Argon2id encoded hash, active/blocked/closure-pending/closed status, credential/session version, created/updated/password-changed timestamps; unique org+phone and unique org+ID. Optional CRM reference uses a composite tenant FK. No verified flag is set without proof. |
| `customer_account_sessions` | Hash of a cryptographically random opaque token; account/org FK; creation, last activity, idle/absolute expiry, revocation and last-password-authentication timestamps; safe device label. Expiry is server-enforced. Index active sessions and cleanup dates. |
| Ownership columns | Nullable `customer_account_id` on payment intents and entitlements, composite `(org_id, customer_account_id)` FKs and account/date/ID indexes. Preserve existing guest nulls and CRM links. Paid-voucher order ownership does not automatically propagate to a recipient's redeemed grant. |
| Guest claim capabilities | Random token hash, org/intent, purpose, issued/expiry/consumed times, issuance provenance, claiming account and idempotency reference. New checkout issuance only; bounded lifetime, one successful owner. |
| Support recovery records | Account/org, staff actor, restricted evidence reference, reason, approval state, expiry, token hash/consumption and outcome. Separate account-reset authority from grant restore authority. |
| Audit attribution | Add a customer actor type and nullable customer-account reference to the shared audit schema/writer; existing `actor_user_id` must not contain a customer UUID. Update type constraints, integrity serialization and admin rendering. |

Enforce parent/child tenant equality and direct-purchase/grace intent-to-grant ownership consistency at the database boundary as well as in Go. A voucher-derived grant belongs to the redeemer and is deliberately exempt from equality with the gift purchaser. A direct-purchase claim transaction updates the intent and any existing grant under locks; concurrent fulfillment observes the same locked owner. Use explicit constraints or a narrowly scoped consistency trigger where cross-row equality cannot be expressed by a FK. Preserve immutable financial references when accounts are closed; no cascading deletion of paid evidence.

### 3.3 Legacy wallet isolation

Do not expose or fund `customers.balance_kobo` by attaching a password to a matching phone. R2 introduces an account-owned wallet projection keyed by account, organization, currency and environment, plus append-only operational movements linked to the **existing** journal. This separates authenticated ownership from the legacy phone-grouped wallet without creating a second accounting system. Reuse `finance_post` and customer-prepaid control accounts; use stable wallet/account subledger references in postings and reports.

Legacy customer balances remain in their existing ledger and outside customer self-service until ownership and funding provenance are reviewed. Any migration is an explicit, balanced transfer with a durable source key, never a new cash receipt or copying a cached balance. Mark a migrated legacy wallet as unavailable for old debits and retire its old auto-renew eligibility in the same cutover. Reconciliation must include both legacy and new subledgers during coexistence without counting the transfer twice.

## 4. Authentication and authorization contract

### 4.1 Passwords and sessions

Use Argon2id with an encoded algorithm/version/parameter/salt record. Start no lower than 19 MiB, two iterations and parallelism one; benchmark on the API host, bound hashing concurrency and rehash on successful login when parameters change. Do not modify the existing operator bcrypt scheme as part of this feature. [OWASP password storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)

For this password-only account, use a minimum of 15 characters and support at least 64; select a 128-character maximum with a bounded UTF-8 request size. Permit spaces, paste and password managers, screen common/compromised passwords, avoid composition rules and routine forced expiry. Document Unicode normalization consistently. These follow NIST as an engineering benchmark, not a claim of certification. [NIST password requirements](https://pages.nist.gov/800-63-4/sp800-63b.html#passwordver)

Use an opaque 256-bit session token; store only its hash. Production cookie: `__Host-syntropy_customer`, `Secure`, `HttpOnly`, `SameSite=Lax`, `Path=/`, no Domain. Clear it with matching attributes. Keep it out of localStorage and URLs. Rotate after login and security changes; revoke server-side on logout, password recovery/change, block and closure. Use a separate customer context type that operator middleware cannot accept. [OWASP session guidance](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html)

**Proposed product defaults:** seven-day idle timeout, thirty-day absolute lifetime, five concurrent browser sessions, and password re-entry for password change, export preparation, closure and future payment-method changes. A successful reauthentication grants a five-minute sensitive-action window; password change still checks the current password directly. Support recovery uses its restricted reset token instead of the forgotten password. These convenience settings are tunable product choices, not OWASP-mandated durations. Persistent-session renewal cannot extend the absolute lifetime without password authentication. Throttle activity timestamp writes. A database/session-service failure rejects private operations; it does not fall back to anonymous ownership.

Use the existing same-origin proxy for R1. Before credentialed cross-origin use, add exact allowed origins and tests; current API CORS sets `AllowCredentials: false`. Protect authenticated mutations with a session-bound CSRF token and Origin checks. Protect login/register against login CSRF using a same-origin pre-auth challenge; require the expected content type and custom header. SameSite alone is insufficient. Do not apply browser CSRF checks to independently signed provider webhooks. [OWASP CSRF guidance](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)

### 4.2 Throttling and phone handling

Use `portal_rate_counters` with atomic database increments shared across API instances. Enforce per-org/account-identifier and trusted client-IP budgets before expensive password work, with a bounded process-level hashing queue. Protect registration, login, support-reset completion, guest claiming and reconnect separately. Use keyed digests for phone counter keys rather than logging raw numbers. Parse forwarded IPs only from configured trusted proxies.

Starting limits for canary: five failed logins per account per fifteen minutes, temporary increasing delays rather than permanent lockout, and a larger shared-IP budget suitable for a venue. Set independent registration/claim limits and cleanup. Tune from observed traffic; thresholds are configuration, not database constraints. Unknown account and wrong-password responses share the same safe error and comparable verification work. Duplicate registration never resets credentials or reveals profile/history.

### 4.3 Recovery and legacy capability policy

Support-assisted recovery is the initial fallback. Require independent evidence recorded by an authorized org owner/admin; a phone string, MAC address, visible transaction reference, public session stats, or spent voucher is not sufficient. Where evidence is absent or conflicting, deny the reset and explain the support path; do not invent security questions or claim that every account is recoverable without proof. Staff never choose or view the new password. After review, staff can issue a short-lived, single-use restricted reset token for customer entry in the portal; completion sets the password, consumes the token, revokes sessions and records the outcome. No email/SMS is required or sent by this workflow.

Existing restore tokens are access capabilities, **not account recovery or historical ownership proof**. `RecoverRouter` can issue one after phone-only matching, and token records currently do not retain trusted issuance provenance. Do not backfill that provenance. R1 self-service claiming is limited to a new, dedicated capability returned to the initiating guest checkout, never to phone-recovery callers. Historical bulk claims remain support-reviewed or deferred.

Before an account can own a grant, all routes that can disclose or rotate its secret must enforce the ownership policy: phone recovery, handoff reveal, voucher-code proof, voucher resume, restore/rebind, restore rotation, and PPPoE credential reveal where applicable. For owned grants, require an authenticated matching customer; legacy tokens/codes must not bypass this. After an account checkout returns in another browser, the customer logs in again before reconnecting. Guest claim capabilities only authorize the claim operation while the grant is unowned. Account ownership does not make a grant immune to operator revocation.

## 5. Proposed API and UI

Let `P = /v1/portal/{routerSlug}/account`. Every private route resolves slug→org and checks that org against the session. This removes the ambiguity of a tenantless `/portal/me`.

| API | Authorization and result |
|---|---|
| `GET P/auth-context` | Small no-store pre-auth/CSRF context; no account lookup or personal data. |
| `POST P/register`, `POST P/login` | Phone/password; pre-auth protection, shared limits; set customer cookie and return safe account summary. Registration creates no entitlement. |
| `POST P/logout`, `POST P/logout-all` | Session + CSRF; revoke current/all sessions. Idempotent logout works even when already expired. |
| `POST P/reauth` | Session + current password + CSRF; establish the bounded sensitive-action window without expanding account permissions. |
| `GET P/me` | Account summary, supported actions and contact-unverified state. No CRM notes, hashes, AAA secrets or legacy wallet. |
| `GET P/entitlements?cursor=…&limit=…` | Owned grants only; name, status, validity, bytes used/remaining, usage timestamp, device allowance and eligible hotspot. Bounded cursor pagination. |
| `POST P/entitlements/{id}/connect` | Session + CSRF + ownership/NAS/quota/status checks; return the bounded machine-credential handoff for the existing activation UI. `Cache-Control: no-store`; no credential in query parameters. |
| `POST P/claims` | Session + CSRF + dedicated new-checkout claim token + idempotency; atomically claim an eligible, unowned paid order and grant. Same owner replay returns the same result; another owner conflicts. |
| `GET P/sessions`, `DELETE P/sessions/{id}` | Own browser sessions; revoke without exposing tokens. Network sessions are a separate resource. |
| `POST P/password` | Current password + new password + CSRF; revoke other sessions and rotate the current session. |
| `POST P/recovery/complete` | Restricted support-reset token + new password, pre-auth protection and attempt limits; no login cookie alone can issue a reset. |
| `POST P/exports`, `GET P/exports/{id}`, `POST P/closure` | Own identity + CSRF on mutations and recent reauthentication for export preparation/closure; bounded export job with authorized retrieval; closure reports unresolved active service/funding rather than deleting financial evidence. |
| Existing create-intent/redeem routes | Guest or authenticated customer; trusted optional principal stamped server-side. Invalid supplied sessions are not silently downgraded. CSRF when cookie-authenticated. |
| Org-admin recovery/block routes | Existing operator JWT plus explicit role and recent operator authentication; tenant checks, evidence/reason and audit. Customer principal never accepted. |

Later-release routes are separately feature-gated: `GET P/wallet` and `GET P/wallet/movements` return the account/environment-scoped balance and statement; `POST P/wallet/topups` creates a provider order; `POST P/wallet/purchases` spends against a server-priced plan; `POST P/entitlements/{id}/changes` buys a versioned time/data change. R3 adds schedule create/update/cancel and payment-method enrollment/revocation endpoints. All monetary mutations require session, CSRF and `Idempotency-Key`; schedule/payment-method changes require recent reauthentication. No endpoint accepts a caller-selected owner, trusted balance or final price.

Define the exact DTOs/error codes in both OpenAPI copies before implementation: invalid credentials, login required, tenant mismatch, rate limited with retry delay, claim conflict, provisioning pending, grant expired/exhausted, wrong hotspot, and recovery/closure action required. Avoid detailed account-existence errors. Money and claim requests bind idempotency to operation, org, owner and canonical economic payload.

**UI flow:** `/p/[slug]` offers **Create account**, **Log in**, and existing guest purchase/voucher actions. Account creation asks for phone, password and confirmation; it has no verification screen. Use `autocomplete="username"`, new/current password autocomplete, a show-password control and paste support. Returning customers see **My plans**, **Buy a plan**, **Redeem voucher**, sessions, password change and support. Show the correct organization and hotspot throughout.

Use existing portal chrome, design tokens and activation components. Add focused account pages/components under the existing portal route group. Preserve the hotspot context through navigation using validated router context; never trust a query-string destination for credential posting. No network access from signup alone. A plan can show expired while the account remains logged in. Show stale usage honestly and offer a full-browser link without transporting the account cookie in the URL. Test keyboard/focus/error announcements and 320–360px layouts. Read the installed Next.js documentation required by `apps/web/AGENTS.md` before writing UI code.

## 6. Work packages and acceptance

Each item is a reviewable change or small PR series. IDs are sequencing units, not a requirement for one giant commit. Keep deployment flags off until the full relevant release gate is satisfied.

### CA-01 — Contracts, state model and ADR — R1 foundation

**Depends on:** none. **Targets:** domain model, security design, data model, a new ADR using the next free number, both OpenAPI files.

Record the customer principal/CRM separation, unverified-phone policy, resource ownership, cookie lifecycle, support recovery, claim provenance, operator separation and R1 plan semantics. Define account/session/claim transitions and audit/error contracts. Resolve the original memo's hash-only reconnect suggestion in favor of existing recoverable per-entitlement secrets. Document that browser-session revocation and network-grant revocation are distinct operations.

**Acceptance:** Every R1 endpoint has an auth requirement, tenant source, ownership rule and error contract; no OTP/email dependency, account-to-operator authority, phone-based ownership backfill or reopened terminal entitlement.

### CA-02 — Additive account, session and ownership migrations

**Depends on:** CA-01. **Targets:** API migrations, database privilege synchronization, `internal/customeraccounts` repositories, audit schema/writer.

Add §3.2 tables/constraints/indexes. Leave legacy rows unowned. Add the customer audit actor without spoofing member IDs or weakening existing integrity controls. Implement transactional account creation and uniqueness conflict handling. Keep admin and customer hash/session storage separate. Validate app-role grants against the repository's startup grant synchronization.

**Acceptance:** Migrations succeed from clean and existing fixtures; cross-tenant FKs fail; duplicate signup creates at most one account; guest rows and existing financial history remain intact; direct constraint-bypass attempts are rejected. No requirement to run destructive down migrations after real accounts exist.

### CA-03 — Password authentication, session middleware and shared limits

**Depends on:** CA-02. **Targets:** new account service/middleware, API routing/config, `portal_rate_counters` cleanup, audit/metrics.

Implement §4 password/session/CSRF rules and register/login/logout/sessions/password endpoints. Make time injectable for expiry tests; bound Argon2 resource use and decoding of stored hash parameters. Mount customer APIs independently of operator self-signup. Resolve browser and API origins explicitly. Allow local development without changing production cookie policy.

**Acceptance:** Correct/wrong/unknown/blocked accounts; tenant switching; fixation, logout/reset replay, idle/absolute deadlines, CSRF, forged forwarded IP, distributed rate-limit races and database outage all have integration/contract coverage. No provider credentials are needed to register or log in.

### CA-04 — Close weaker credential and purchase read paths

**Depends on:** CA-02/03. **Targets:** `portal/handler.go`, `payments/service.go`, `restore/service.go`, voucher resume helpers, credential routes currently inline in `cmd/api/main.go`, public stats/intent reads.

Centralize account-owned resource authorization before any secret read, token issuance, rebind or password rotation. Keep the legacy guest behavior separate and explicitly tested; account ownership must never be cleared to recover old behavior. Account-owned order details require the matching session; provider callbacks continue to use provider evidence, not browser auth. Public CAPPORT/status responses retain their narrow existing network purpose and must not expand into a customer directory.

Invalidate or reject pre-claim restore/handoff capabilities on claim. Re-check ownership at use time so already-issued legacy tokens cannot bypass the new guard. Preserve the RADIUS secret unless security recovery explicitly requires a coordinated rotation; ordinary account claiming must not break a paid active session.

**Acceptance:** Exercise every public route listed in §4.3 against owned/unowned grants, with missing session, wrong owner, old restore token, known phone, code, MAC and guessed UUID. Owned secrets are never returned or rotated through a weaker path. Guest checkout/redemption/restore still works.

### CA-05 — Account-owned checkout and atomic fulfillment

**Depends on:** CA-03/04. **Targets:** payment intent request/service, `MarkPaid`, grace-to-paid upgrade, provider verification/replay, OpenAPI and account API client.

Persist trusted account ownership at intent creation. Include it in idempotency comparisons so another customer cannot retrieve/reuse an intent by repeating its key. Copy the persisted owner into the grant in the same transaction as paid fulfillment/outbox, including grace conversion and delayed provider success. Do not rely on the current best-effort post-commit CRM attachment.

Keep browser auth out of webhook fulfillment: an expired session, logout or disabled registration flag cannot lose an already-paid order. A blocked/closed account's delayed payment is recorded and routed to a defined fulfillment/refund exception; it must not silently activate service or discard money. Retain verified receipt currency, merchant/environment and reference checks.

**Acceptance:** Concurrent webhook/manual confirmation, owner-changing replay, different customer using the same key, logout before webhook, grace conversion and commit crashes yield one correctly owned result with the original accounting allocation.

### CA-06 — Owned voucher redemption and safe guest claims

**Depends on:** CA-04/05. **Targets:** `internal/agents` redemption transaction, new claim service/table, guest checkout response, account claim UI/API.

Stamp the redeeming account while consuming voucher inventory and creating the grant. Preserve voucher scope, expiry, max-redemptions and same-grant replay rules. Replaying a spent voucher must not transfer an owned grant. Keep gifted voucher purchaser data private from the recipient and vice versa.

Issue a dedicated high-entropy claim capability to new guest checkouts only, hashed at rest, returned once and retained briefly by the initiating browser. Start with a 24-hour maximum or the order's shorter recovery window. It must never be minted through phone recovery or accepted as a password-reset credential. Claim only a fully paid eligible order; transactionally consume proof and set intent/grant ownership. Concurrent claim and fulfillment take a consistent lock order. For a voucher-purchase order, claiming its receipt does not claim a recipient's redeemed access.

**Acceptance:** Two accounts racing for one guest order result in one owner; same-owner retries are safe; expired/legacy restore proof fails; phone match does not attach history; a gifted voucher remains redeemable under its intended rules without disclosing the purchaser's account.

### CA-07 — Plan projection and authorized reconnect

**Depends on:** CA-04/05/06. **Targets:** account queries, usage projection, `restore` credential loader, portal activation contracts.

List grants by explicit owner with bounded stable cursor pagination. Read folded usage once; do not add raw live octets to `bytes_used` again. Return last-accounting/update time, eligible router/site, device allowance and reconnect eligibility. Scope every query by org and account. Reconnect rechecks current status, start/expiry, quota, NAS and service type at request time and returns no-store bounded machine credentials through the existing validated handoff.

R1 does not bypass shared-user enforcement or promise a new device can join when all slots are occupied. Browser session management is separate from disconnecting Wi-Fi devices. Continue per-entitlement machine-secret recovery beyond the old 15-minute initial reveal window only after customer authorization; do not broaden the anonymous reveal helper.

**Acceptance:** More than 200 historical grants paginate correctly; no-active-plan login works; wrong NAS, expiry/quota races, stale accounting, shared-user cap, missing provisioning and reconnect after the initial reveal window have observable correct outcomes. A revoked grant cannot be restored by a valid account cookie.

### CA-08 — Captive portal account UI

**Depends on:** CA-03/05/06/07. **Targets:** portal route group, focused `components/portal/account/*`, customer account API client and existing checkout/redeem/activation components.

Implement §5 using the current design system and installed Next.js guidance. Keep credentials only in form memory until submission and bounded handoff state. Preserve guest routes and captured NAS context. Clear private UI caches on logout/account switch; handle expired sessions without repeating a payment. Password manager, slow-network, disabled-provider and browser-switch states are first-class fixtures. Do not couple the account header to SMS/Termii configuration.

**Acceptance:** Keyboard and mobile checks pass; no verification screen; phone/password signup → buy/redeem → connect and returning login → choose plan → reconnect work. A payment completed in another browser appears after login without charging again.

### CA-09 — Support recovery, account blocking, export and closure

**Depends on:** CA-03/04/07. **Targets:** account support service/handlers, admin customer/account detail UI, shared audit log and privacy worker.

Implement evidence-backed support recovery and one-time reset completion. Restrict staff role and tenant; require a reason/evidence reference and recent operator authentication. Invalid evidence does not trigger reset. Block immediately revokes customer browser sessions and denies new purchases/reconnect; define a separate audited revoke-access operation when existing network service must also stop. Preserve customer/operator actor distinction.

Export all owned pages/resources or an auditable bounded job, excluding other customers' CRM data. Closure must revoke sessions, cancel future scheduled charges and minimize identifiers. Before final closure, resolve active grants, pending orders and wallet disposition; return actionable support state instead of silently destroying value. Preserve financial tombstones/source IDs and documented retention. Make cleanup resumable with explicit progress so partial failure does not restore authentication or charging.

**Acceptance:** Staff cross-tenant/role violations fail; reset token is single-use and cannot grant normal access; passwords never reach staff/logs; reset invalidates old sessions; export exceeds 200 records; interrupted closure resumes safely and late payments remain inspectable.

### CA-10 — R1 integration, device validation and canary

**Depends on:** CA-01…09. **Targets:** integration fixtures, CI, portal end-to-end tests, runbook and feature controls.

Implement the R1 gate in §8. Use API-level controls for customer registration and account rollout by organization, not only hidden UI. Initially enable one test org/venue, inspect denial/claim/checkout outcomes, then widen by evidence. Login for existing customers and paid-order recovery must not depend on the new-registration switch. Verify no deployment requires a messaging credential.

**Acceptance:** Guest regressions absent, all ownership tests pass against migrated PostgreSQL, physical captive-device checks are recorded, and a rollback drill preserves account-owned paid service without restoring phone-only access to it.

### CA-11 — Account wallet and journal contracts — R2 foundation

**Depends on:** R1 gate. **Targets:** wallet projection/movement migrations, `internal/accounting`, receipt posting rules currently in migration 000049, reports and reconciliation.

Implement §3.3 and add immutable intent purpose `wallet_topup` with shape constraints: package/router requirements apply to service sales, not a wallet-only credit. Select the org/provider from trusted account context, currency NGN, integer kobo and minimum charge 5000 kobo (₦50) unless product explicitly changes it. Keep live/test balances separate. Plan the new purpose across DTOs, schema, receipt allocation, refunds and pending-payment recovery.

**Acceptance:** Provider receipt → customer prepaid liability, with no simultaneous ordinary service allocation or unverified-funding top-up. Direct SQL/service attempts cannot create unbalanced, cross-tenant or duplicate postings; existing direct-sale and agent-wallet reporting stays correct.

### CA-12 — Wallet funding, spending and exceptions

**Depends on:** CA-11. **Targets:** transaction-aware wallet service, payment fulfillment, account wallet API/UI, audit and reconciliation.

Verified funding commits receipt allocation, wallet movement/projection and audit together. Spending commits guarded debit, journal transfer to deferred service, immutable order/grant and provision outbox together. Stable idempotency keys compare the entire economic payload. Provider verification precedes credit; the existing orphaned `retention.WalletTopUp` is not the new funding boundary.

Track source receipt allocations through spending so refunds/disputes can locate remaining credit and affected service. Preserve current partial/excess-payment handling; do not credit ambiguous receipts. Already-spent refunds require a recorded exception and service/financial disposition, never an unrecorded negative wallet or rewritten receipt. Notifications are retriable side effects and cannot decide whether value exists. Paystack explicitly recommends checking prior value delivery for wallet-like fulfillment. [Paystack verification](https://paystack.com/docs/payments/verify-payments/)

**Acceptance:** Replayed webhook, concurrent debit, crash before/after commit, test/live separation, refund after spend and verified-but-uncredited exceptions reconcile to one receipt and one applicable credit/spend.

### CA-13 — Reliable enforcement delivery

**Depends on:** CA-11; can land independently of wallet UI. **Targets:** `services/hub-agent/internal/coa/handler.go`, API fleet CoA DTO/client, outbox worker, acctsync and delivery status.

Carry numeric RADIUS Error-Cause through hub-agent and API. Validate response identifier, length, expected response type and authenticator before trusting ACK/NAK. Replace `upgradeNAKDone(any CoA-NAK)` with explicit classification: confirmed missing-session 503 permits next-login convergence; unsupported/prohibited changes require a deliberate fallback/failure policy; resource/transport errors retry with bounds. Missing hub/target cannot be reported as an applied live change. RFC 5176 distinguishes these cases. [RFC 5176 §3.5](https://www.rfc-editor.org/rfc/rfc5176.html#section-3.5)

Enumerate the intended live sessions for shared plans and record outcome per target using current NAS/accounting identity. Persist desired policy and recompute remaining time on retry so stale queued timeouts cannot extend access past absolute expiry. Permit disconnect/re-auth fallback only under a defined policy. Distinguish entitlement policy saved, delivery pending, applied, and failed/needs reconnect. Prevent an old queued quota-expiry event from cancelling a newly purchased add-on by checking policy version/current exhaustion under lock before applying it.

**Acceptance:** Protocol fixtures reject forged/mismatched replies; 503 differs from other NAKs; unavailable transport is not success; two-device updates, delayed events and retries after quota changes converge without exceeding paid limits. Bench-test the deployed RouterOS version before live-update promises.

### CA-14 — Priced extensions and byte add-ons

**Depends on:** CA-12/13. **Targets:** explicit service-change operation, grants/accounting recognition schedules, worker AAA updates and account UI.

Implement the separate contracts from §2.3 with immutable change snapshots and funding allocation. Do not call the admin `Extend` method with a fabricated operator role. In one transaction lock account wallet/grant, validate current eligibility, spend once, update desired expiry/allowance, preserve historical consideration/usage and enqueue a versioned update. Recognition must allocate new consideration prospectively, not change already earned entries. Workers apply AAA writes; no request-path UI writes to `radcheck`.

**Acceptance:** Extension/expiry races have one defined result; byte additions preserve usage and FUP policy; paid changes on exhausted/expired grants are rejected without debit; CoA failure remains visible and recoverable; successful replay never adds time/bytes twice.

### CA-15 — Wallet statements and R2 canary

**Depends on:** CA-11…14. **Targets:** account wallet/statement UI, finance reports, reconciliation worker and operator runbook.

Provide opening/closing balance and each immutable movement with source receipt/order and status. Reconcile wallet projections against movements and the existing journal control accounts, and provider receipts against allocated funding. Keep voucher-to-money conversion off: funded single-use, complimentary and multi-use vouchers need different valuation/refund rules and are not interchangeable credit.

**Acceptance:** Zero unexplained projection/journal drift in fixtures and canary, source drill-down for every movement, safe legacy/new-wallet coexistence and recorded recovery of a failed provision after debit. Roll back new spending/funding creation without abandoning received money.

### CA-16 — Renewal schedule and safe wallet renewal — R3

**Depends on:** R2 gate. **Targets:** explicit recurring-service/attempt tables, renewal service/worker, renewal settings UI and accounting delivery.

Replace account-wide `auto_renew` behavior for new accounts with an opt-in schedule selecting service, plan, NAS, funding policy and next due time. Use a unique `(schedule_id, period_start)` economic attempt; duplicate worker claims cannot create a successor chain. Preparing early does not start paid validity early. Provision at/after the due boundary or add enforceable not-before authorization before preprovisioning future grants.

Use an explicit successor state and activation boundary. Do not shorten the old grant or start a new grant at `NOW()` merely because expiry is within an hour. Recheck account status, cancellation, plan availability and pricing under the operation lock. Price increases pause automatic renewal pending acceptance; no guessed evergreen price consent. If activation is late, give the defined full new duration from successful activation and move the next due date accordingly; account for failed delivery and avoid billing skipped periods blindly. Coordinate manual extension with the renewal attempt.

**Acceptance:** Fake-clock 15/30/60-minute and day plans, repeated sweeps, worker crash/race, cancellation before commit, blocked account, plan-price change, offline activation and manual extension produce at most one charge per actual scheduled period, no paid overlap and no early access.

### CA-17 — Optional Paystack recurring funding

**Depends on:** CA-16 proven with wallet funds. **Targets:** payment-method record/KMS storage, provider adapter, durable renewal attempts and customer enrollment/cancellation UI.

Store the full reusable authorization context and the original provider authorization email, scoped to merchant/organization/environment; keep it separate from the optional customer profile contact. Require `reusable=true`, explicit enrollment and a documented plan/price/funding order. Reusable authorization charging and Paystack's subscription product are distinct integrations; choose custom schedule-based charging here rather than mixing event models. Protect charge-capable values, never expose them to the browser or logs. Provider-required checkout email, if any, is not account email verification. [Paystack recurring charges](https://paystack.com/docs/payments/recurring-charges/)

Default to wallet-first, then explicitly opted-in Paystack charging when wallet funds are insufficient. Persist one reference before provider calls. A timeout remains pending/unknown until that reference is reconciled; do not then spend a late wallet top-up or start another card charge. Cancellation prevents new attempts but late success still needs recorded allocation/refund handling. No SMS dunning requirement; show failures and required action in the account portal.

**Acceptance:** Nonreusable authorization, profile-email change, key/account rotation, delayed provider success, cancellation race and unknown timeout do not cause a second debit or wrong-merchant charge. Customer can disable future charging and see unresolved attempts.

### CA-18 — R3 rollout and operational handover

**Depends on:** CA-16/17 as enabled. **Targets:** renewal metrics, reconciliation exceptions, recovery drills and runbook.

Enable wallet renewal first for selected test services, then a small customer canary; card charging has a separate off-by-default gate. Provide operators a pending/failed renewal queue with references, customer-safe status and a documented recovery action. No unresolved unknown charge may be manually retried as a fresh attempt. Keep legacy renewal workers from touching migrated accounts.

**Acceptance:** Renewal-period invariants, pending-charge recovery, opt-out and restore/reconciliation drills pass. Disabling new renewals leaves existing paid grants, pending receipts and reconciliation workers intact.

## 7. Dependency map and audit coverage

```text
CA-01 → CA-02 → CA-03 → CA-04 → CA-05 → CA-06 → CA-07 → CA-08
                         └───────────────────────→ CA-09
CA-01…09 → CA-10 [R1 gate]
CA-10 → CA-11 → CA-12 ─┐
           └→ CA-13 ──┴→ CA-14 → CA-15 [R2 gate]
CA-15 → CA-16 → CA-17 (optional card funding) → CA-18 [R3 gate]
```

The explicit dependencies in each work package control; UI work can start against stable contracts/fixtures, but releases wait for backend/security acceptance.

| Audit finding | Closure work |
|---|---|
| Phone recovery / historical ownership | CA-01, 02, 04, 05, 06, 09 |
| Sliding-cookie/session gaps | CA-03, 08, 09 |
| Login throttling; OTP scope | CA-03, 10; OTP deliberately deferred |
| CoA-NAK and multi-device delivery | CA-13, 14 |
| Hash-only storage vs reconnect | CA-01, 04, 07 |
| Wallet receipt/credit allocation | CA-11, 12, 15 |
| Early renewal / short-plan chains | CA-16, 18 |
| Undefined buy/extend/top-up semantics | CA-01, 07, 14, 16 |
| Captive verification dependency | Removed from scope; CA-08/10 prove phone/password journey |
| Recurring authorization / unknown charge | CA-17, 18 |
| Privacy/export/closure gaps | CA-02, 09, 15, 18 |

## 8. Validation and release gates

Tests must exercise behavior at real transaction and HTTP boundaries. Unit mocks alone cannot establish tenant isolation, wallet atomicity or database constraint behavior. Use a disposable migrated PostgreSQL database; never point destructive fixtures at development/customer data. The existing finance suite skips without `FINANCE_TEST_DATABASE_URL` and requires a database ending in `_test`; CI must set that explicitly and fail a required integration job if fixtures are skipped.

| Gate | Required evidence |
|---|---|
| R1 security | Cross-account/org IDOR; every legacy capability bypass; signup collisions; recovery evidence and single-use reset; CSRF; cookie lifetime/revocation; trusted proxy/rate-limit races; operator/customer principal separation. |
| R1 commerce | Authenticated/guest intent creation, idempotency owner conflicts, grace upgrade, voucher gift/redeem behavior, duplicate webhook, concurrent claim/fulfillment, logout/closure before late receipt. |
| R1 experience | Signup → purchase/redeem → connect; later login → history/reconnect; account login with expired access; no email/SMS configured; no mobile data; failed payment/provisioning; no plaintext account secret in PAP. |
| R2 money | Concurrent affordable/unaffordable spends, duplicate receipts, crash windows, live/test separation, refund after spending, exact source allocation and wallet/journal reconciliation. |
| R2 enforcement | ACK/NAK Error-Cause, forged response, no hub, stale session, two devices, expired grants, stale queued disconnect after add-on, byte counter/FUP preservation and retry convergence. |
| R3 recurring | Short-plan repeated sweeps, one attempt per period, activation timing, unknown charge, late success, cancellation, blocked account and price-change policy. |
| Privacy/operations | Export beyond 200 grants; closure interrupted/retried; secret redaction in access/audit logs; backup restore with ownership/session/ledger consistency; pending jobs recover without duplicate value. |

Add meaningful Go unit/handler/database integration tests alongside the changed packages. Run targeted tests during each work package, then the normal Go suites/race checks for new concurrent account/money paths at release gates. If CoA changes, include hub-agent tests. Add web helper tests to `package.json`'s explicit test list; merely creating a `*.test.ts` file will not make the current script run it.

Expected commands after the implementation exists:

```sh
# From services/api, with required disposable integration fixtures configured:
go test ./...
go test -race ./internal/customeraccounts ./internal/payments ./internal/agents

# From services/hub-agent for CA-13:
go test ./...

# From apps/web:
npm run test
npm run typecheck
npm run lint
npm run build
```

Add R2 wallet/renewal packages to the race/integration job when introduced. Validate both OpenAPI files with a real parser/linter and require them to agree; the current CI grep smoke test is insufficient to verify security schemes and request/response contracts. R1 validation results and limitations are recorded in the release runbook; no R2/R3 implementation test results are claimed.

**Physical-device gate:** record OS/browser/RouterOS versions for iOS captive assistant plus Safari, Android captive assistant plus Chrome, and a desktop browser. Exercise same-origin cookies, CNA closure, bank-app browser switch, MAC change, no-mobile-data signup and quota expiry. After connectivity opens, a new browser may need login again; do not promise shared cookies. R2 additionally needs live CoA and shared-device tests on the deployed RouterOS estate.

## 9. Rollout, rollback and observability

Deploy additive schema first, then compatible backend/workers, then UI. Use server-enforced per-org capabilities for registration, account purchase/claim, wallet funding/spending, paid changes, wallet renewal and card charging. Default new money/renewal capabilities off. A registration toggle cannot gate webhook receipt, fulfillment, refunds, or reconciliation of an existing order.

Backfill only structural data that is provably safe; never assign accounts by phone. Inventory pre-existing grants/wallets without editing ownership. Any legacy ownership or balance migration needs explicit evidence, deterministic source keys, dry-run counts and reconciliation. Keep stable IDs/tombstones so account erasure does not destroy grant or financial attribution.

Rollback disables creation of new affected operations and, where needed, revokes compromised account sessions. Preserve database schema/data and continue completing or compensating already-accepted payments. Do not revert to a backend that ignores account ownership, remove the legacy credential guards, erase posted journals or re-enable old renewal for migrated wallets. Keep a version compatibility matrix and a recoverable support path for customers already holding paid plans.

Track authentication success/failure/throttles, revoked-session reuse, authorization denials, claim conflicts, account checkout→active latency, paid-but-unfulfilled grants, outbox age/dead jobs, CoA target outcomes, wallet reconciliation drift, renewal attempts per period and unknown-charge age. Use bounded labels; raw phone/account IDs do not belong in metric labels, and passwords/cookies/claim/reset/authorization tokens never belong in logs. Record customer actors and request IDs in restricted audit evidence.

Before each canary, assign an operator to its exception queue and alert channel. Treat any cross-tenant disclosure, duplicate economic effect, unexplained ledger drift or uncontrolled renewal chain as a stop condition for new affected operations. Observe at least a complete representative purchase/expiry cycle for R1 and short/long renewal cycles for R3; elapsed time alone is not an acceptance signal.

## 10. Completion checklist

- [ ] CA-01 contracts/ADR and both OpenAPI copies reflect phone/password signup and deferred contact verification.
- [ ] R1 account ownership is explicit and all weaker access paths honor it.
- [ ] Accounts, checkout, voucher redemption, history and reconnect work without email/SMS credentials.
- [ ] R1 tests, physical-device evidence, support/closure runbook and safe rollback pass before customer enablement.
- [ ] R2 uses the existing journal with correct account-wallet ownership and allocation; no phone-based legacy credit exposure.
- [ ] Paid plan changes have explicit time/data/FUP rules and verified delivery outcomes.
- [ ] R3 proves one charge per selected service period, correct activation timing and cancellation/unknown-payment recovery.
- [ ] Remaining verification, voucher-conversion and roaming ideas stay separately scoped; nothing implicitly enables them.

R1 code is implemented; finish the remaining **CA-10** release evidence before activation. Resume deferred implementation at **CA-11** after the R1 gate, using the linked R2/R3 handoff. R2/R3 remain separately gated.
