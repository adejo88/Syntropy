# Customer Self-Service Accounts & Data Plans — Design Audit

- **Date:** 2026-10-09
- **Scope update (2026-10-09):** The initial release uses captive-portal signup/login with phone and password. Email verification and SMS/other OTP are deferred by product decision. Phone ownership stays unverified; login throttling, session controls and purchase-ownership checks still apply. OTP-specific guidance below is retained only for a later release.
- **Implementation handoff:** [Customer accounts implementation plan](../implementation/2026-10-09-self-service-customer-accounts-plan.md) maps these findings to work packages and release gates.
- **Document audited:** `docs/research/2026-10-08-self-service-customer-accounts-data-plans.md` (all 258 lines).
- **Reference convention:** Proposal line numbers below refer to the original 258-line version reviewed before the contact-verification scope update; section names identify the corresponding content in the revised proposal.
- **Verdict:** Keep the portal-account direction, but revise the proposal before treating it as an implementation specification. Ownership, session security, wallet accounting, renewal timing, and access delivery have unresolved release conditions.
- **Baseline:** Working tree reviewed on 2026-10-09, based on HEAD `110af27`, including the existing uncommitted accounting changes and migrations 000048/000049. This is not a claim about what is deployed.
- **Scope:** Authentication, recovery, customer authorization, payment delivery, recurring charges, plan lifecycle, privacy, and RADIUS reconnect/CoA semantics. The full proposal was read; decision-critical claims were checked against local code and primary sources. Vendor feature tables were not exhaustively re-certified.
- **Priority:** P1 means resolve before enabling the affected feature; P2 means specify before its planned implementation. Findings distinguish existing code behavior from risks in the proposed account feature. No production exploit or financial loss is asserted.

## Established decisions the proposal must preserve

| Established rule | Audit implication |
|---|---|
| [ADR-0006: entitlement is access identity](../adr/0006-entitlement-identity.md) | A durable customer account owns access grants; it does not replace their `e_<uuid>` identity. MAC remains a binding. |
| [ADR-0012: vouchers redeem, random secrets authenticate](../adr/0012-voucher-code-not-aaa-secret.md) | Neither a voucher code nor the durable customer password becomes the NAS password. Recoverable entitlement secrets currently support reconnect and socket provisioning. |
| [ADR-0014: accepted PAP risk](../adr/0014-hotspot-pap-open-wifi-posture.md) | The accepted cleartext LAN hop is bounded by per-entitlement secrets, NAS binding, concurrency and expiry. Account adoption must not expand that exception to account passwords, cookies or OTPs. |
| [ADR-0013: operator provisioning is closed by default](../adr/0013-tenant-provisioning-posture.md) | Public customer registration is compatible with the posture. Customer sessions must never create tenants or authorize operator APIs. |
| [ADR-0005: kobo, immutable snapshots, transactional outbox](../adr/0005-money-kobo-outbox.md) and [accounting implementation](../implementation/2026-10-09-accounting-and-reporting.md) | New funding and redemption modes need explicit journal, ownership, deduplication and delivery contracts. Existing helpers are useful components, not evidence that a new money path is complete. |

## Direction worth retaining

The proposal's separation of durable portal identity from per-entitlement RADIUS identity (lines 182–191) preserves the established AAA model and avoids putting a reusable customer password into the existing PAP handoff. Preserve that boundary. The proposed Argon2id account password storage is appropriate; benchmark parameters and record the chosen minimum instead of treating any hash as equivalent. OWASP currently recommends Argon2id with at least 19 MiB memory, two iterations, and parallelism one. [OWASP Password Storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)

## Actionable findings

### P1 — Define ownership and recovery before attaching purchase history

**Document:** lines 148, 186–189, 195–197. A checkout phone number is a contact attribute, not proof of ownership. The existing `RecoverByRouterPhone` matches a public router slug and phone (`services/api/internal/payments/service.go:545–563`), and `finishPhoneRecovery` can return the underlying RADIUS password (`:620–627`). Reusing that trust level for account claiming would expose a durable account and potentially its wallet. A verified current phone also does not establish ownership of every historical purchase after number reassignment.

**Required design:** State how new purchases attach to the authenticated account, how historical grants are claimed using an existing secret/receipt or additional adjudicated evidence, and how changed/recycled numbers are handled. Do not automatically merge records solely on matching phone. Apply account and organization ownership checks to each entitlement, wallet, session, and reconnect operation. OWASP requires object-specific authorization on every request; publicly reachable customer routes still need customer authorization. [OWASP Authorization](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html)

The current `/v1/portal/{routerSlug}/recover` is public (`cmd/api/main.go:267`); its request contains only the phone (`internal/portal/handler.go:486–502`). The same response can issue a restore token (`:537–540`). Fix or explicitly restrict this legacy path for claimed grants: adding a strong new account login while leaving a weaker credential-recovery path usable would not protect their network access. A receipt reference alone is also not necessarily secret; a claim must use a possession capability, verified channel with a defined migration policy, or reviewed support evidence.

Initial-release recovery is support-assisted with independent ownership evidence and session invalidation after compromise recovery; knowledge of the phone string cannot authorize a reset. Automated email/SMS reset is deferred. If introduced later, specify generic responses, expiring single-use codes bound to the account, proof before mutation and recovery notifications. [OWASP Forgot Password](https://cheatsheetseries.owasp.org/cheatsheets/Forgot_Password_Cheat_Sheet.html)

### P1 — A signed 30-day sliding cookie is an incomplete session contract

**Document:** line 187. A sliding deadline alone lets a stolen session remain useful indefinitely while the attacker keeps using it; a signature does not provide revocation. Specify HTTPS-only `Secure` and `HttpOnly` cookies, explicit SameSite mode, narrow host scope, rotation on authentication, server-enforced absolute and idle expiry, logout revocation, password-reset revocation, and reauthentication for sensitive changes. Keep persistent convenience separate from permission to change recovery details or payment authorizations. OWASP explicitly calls for an absolute timeout independent of activity and server-side invalidation. [OWASP Session Management](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html)

Specify CSRF protection for cookie-authenticated mutations, including wallet spending and saved-payment changes. SameSite is defense in depth, not a complete CSRF design; the exact mechanism should fit the actual frontend/API origins. [OWASP CSRF Prevention](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)

Prefer the existing same-origin `/v1` proxy (`apps/web/next.config.ts:26–30`) and a distinct customer principal/session store. If a deployment uses the supported direct API origin, document credentialed fetch and an exact origin allowlist; the current Go CORS policy has `AllowCredentials: false` (`cmd/api/main.go:223`). Define whether `/me` uses a tenant-bound session or a tenant selector verified against that session. A router slug resolves location and organization; it does not authorize access to a customer object. Logged-out visitors may reach the account routes, but private reads and mutations must reject unauthenticated requests.

### P1 — Throttle account login; defer the OTP lifecycle

**Document:** lines 195–197. The proposal limits login by IP but must also count failures against the account identifier; rotating IPs bypass IP-only protection. Avoid a permanent account lockout that becomes a denial-of-service primitive. [OWASP Authentication](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html)

**Later release only:** An OTP provider does not specify Syntropy's ownership policy. Bind verification to organization, account/contact, and purpose; consume success once and enforce limits before calling the provider. NIST's out-of-band benchmark requires a maximum ten-minute validity, single acceptance, at least six digits, account-based attempt limiting, and no attempt-counter reset on resend. SMS has SIM-swap/number-porting risks. Email-address confirmation is allowed, but must not be confused with NIST out-of-band authentication assurance. NIST is a security benchmark here, not an asserted legal compliance obligation. [NIST SP 800-63B-4, §§3.1.3.1–3.1.3.3](https://pages.nist.gov/800-63-4/sp800-63b.html#sec3)

The existing `portal_rate_counters` supplies an organization/key/window counter (`migrations/000003_phase2_ops.up.sql:41–47`). Initial release needs atomic registration/login limits shared across API instances, account/phone and IP budgets, and sensible allowances for shared hotspot IPs. OTP challenge storage, resend cooldowns, provider-spend caps and challenge expiry cleanup are deferred. Termii can generate and verify codes later; Syntropy still owns authorization and abuse policy.

### P1 — CoA-NAK does not mean the session is gone

**Document:** line 81. The text endorses `upgradeNAKDone` as graceful fallback, but the implementation returns true for every `CoA-NAK` (`services/api/internal/outbox/worker.go:640–643`). A paid extension can therefore be marked delivered while the old limits remain in force.

RFC 5176 distinguishes unsupported attributes (401), NAS mismatch (403), invalid values (407), prohibited changes (501), missing session (503), and unavailable resources (506). Preserve and inspect Error-Cause; only a verified missing-session case justifies finishing without a live update. Other failures need a deliberate retry, terminal failure, or disconnect/re-authentication policy. [RFC 5176 §3.5](https://www.rfc-editor.org/rfc/rfc5176#section-3.5)

MikroTik explicitly supports CoA changes to rate, group, timeouts, and several other attributes; IP, pool, and routes require disconnect. The document should not imply that all top-up shapes work merely because a generic upgrade event exists. Test the deployed RouterOS version and quota semantics. [MikroTik RADIUS, Change of Authorization](https://help.mikrotik.com/docs/spaces/ROS/pages/328097/RADIUS#RADIUS-ChangeofAuthorization)

The current handler selects one latest live accounting session (`outbox/worker.go:539–542`). A plan allowing several devices needs a defined update target set and evidence that every intended session received the change. A database update or outbox completion alone must not make the portal claim that a live change has reached all devices.

### P1 — Hash-only RADIUS storage contradicts the proposed reconnect

**Document:** lines 55, 60, 189, 213. The chosen one-tap reconnect builds a PAP payload by retrieving the entitlement secret. Replacing that secret with only a one-way hash prevents this retrieval; account login does not recover the unrelated random entitlement password. FreeRADIUS verifies a submitted `User-Password` against a supported reference format; it does not recreate the submitted plaintext from its hash. [FreeRADIUS PAP documentation](https://www.freeradius.org/documentation/freeradius-server/4.0.0/reference/raddb/mods-available/pap.html)

Remove the suggestion that account introduction alone makes this safe. Retain separate recoverable machine credentials under the existing architecture, or design and test a replacement credential/handoff protocol first. Do not describe PAP as supporting **any** hash: compatibility is version and build dependent. The repository pins FreeRADIUS 3.2.8 (`deploy/radius/Dockerfile:8`), whereas the document cites 4.0 development documentation; use the deployed release source when implementing. [FreeRADIUS 3.2.8 PAP configuration](https://github.com/FreeRADIUS/freeradius-server/blob/release_3_2_8/raddb/mods-available/pap)

The account reconnect is still a credential disclosure to the browser/router even if the UI hides the password. Define an authorized reconnect operation that checks account ownership, organization, NAS, active status, expiry and remaining quota before using the existing handoff. Preserve destination validation, keep secrets out of URLs/logs/caches, and rate-limit repeated retrieval. The current once-only helper stops returning the password 15 minutes after initial delivery (`radiuswriter/provision.go:355–361`), while the restore path has different proof requirements. Repeated account reconnect therefore needs an explicit policy and API contract; it is not unchanged reuse of that helper. Durable account credentials and session cookies must remain on HTTPS portal endpoints.

### P2 — Recurring billing needs its own authorization and renewal model

**Document:** lines 111, 173, 206–208. Storing only `authorization_code` is insufficient: Paystack requires the original transaction email, the authorization context, and `reusable=true`. Profile email changes must not overwrite the authorization email. Paystack's authorization-charge API and its subscription product are distinct flows; subscription lifecycle events do not automatically implement a custom expiry scheduler. [Paystack Recurring Charges](https://paystack.com/docs/payments/recurring-charges/)

**Design inference:** Add explicit customer enrollment/cancellation state, tenant/provider credential ownership, payment-method revocation, unique renewal-attempt identity, and a state machine for pending/failed/succeeded attempts. A timeout is not a failed charge: reconcile its reference before charging again or falling back to the wallet, otherwise a delayed card success can coincide with a wallet debit. These are required safeguards for enabling the proposed feature, not evidence that current non-recurring checkout double-charges.

Treat the authorization as a charge-capable secret: protect storage and access, redact it from logs and account responses, and retain merchant/environment scope across credential rotation. A wallet `auto_renew` boolean is not customer consent for a new card-charging facility. Record the chosen funding order, plan/price policy and how cancellation stops future attempts.

### P1 — Verify-once is not the same as deliver-once for wallet value

**Document:** lines 119–125, 201–204. Reusing verified webhook processing is sound, but a new wallet fulfillment kind must own its own atomic delivery boundary: one provider transaction must produce one credit, the balance and ledger must agree, and retrying after a crash must not add value again. Paystack specifically warns wallet/airtime merchants to check whether value has already been delivered. [Paystack Verify Payments](https://paystack.com/docs/payments/verify-payments/)

Keep signature validation before processing and durably enqueue work before the fast acknowledgment. Paystack retries unacknowledged live events for up to 72 hours, so duplicate delivery is possible; “duplicates are guaranteed” overstates the documented behavior. [Paystack Webhooks](https://paystack.com/docs/payments/webhooks/)

**Current accounting conflict:** `migrations/000049_accounting_commerce.up.sql:33–62` posts an ordinary payment into provider clearing/deferred revenue, but a positive `customer_wallet_txns` entry into unverified funding/customer credit. Keeping ordinary payment posting and then calling `retention.WalletTopUp` would classify one verified top-up as service funding plus a second, unverified funding source. Both journals could balance while the economic allocation is wrong. The helper starts its own transaction (`retention/retention.go:333–344`), so simply calling it also does not provide one atomic receipt/credit boundary.

**Required design:** Introduce an immutable fulfillment purpose with wallet-specific receipt allocation: verified collection increases provider clearing and customer prepaid liability; spending transfers the funded amount into deferred service before recognition. Persist receipt-to-wallet and wallet-to-grant links and handle partial/excess payments, refunds after spending, and disputes explicitly. The current intent requires a router, package and snapshot (`migrations/000002_phase1_commerce.up.sql:25–32`), and fulfillment only permits `session` or `voucher` (`000016_pay_fulfillment_voucher_cipher.up.sql:10–11`). `kind=wallet_topup` is therefore a schema and fulfillment change, not just an endpoint.

Voucher-to-balance also needs a funding rule: a funded single-use voucher, complimentary access voucher and multi-use promotional voucher cannot all mint unrestricted monetary credit. Preserve single consumption, tenant scope and existing refund provenance; transfer existing funded liability rather than recording a second collection. Start with vouchers issuing account-owned grants if balance conversion has not been designed.

### P1 — Do not activate the existing renewal worker merely by adding funds

**Document:** lines 160, 202–204. `SweepRenewals` selects every active grant for an opted-in customer when expiry is less than an hour away (`retention/retention.go:100–116`). `renewOne` debits the wallet and creates a replacement starting at `NOW()`, ending at `NOW() + duration` (`:221–261`); it does not queue the replacement after the old expiry.

**Concrete consequence from source inspection:** a daily grant renewed 50 minutes early overlaps 50 minutes of purchased validity. For a 30-minute plan, an activated successor already falls inside the one-hour renewal window and can itself be renewed on a later sweep. The uniqueness guard prevents a second renewal of the same source grant, but does not stop this chain of new grants. Short durations are permitted (`packages/service.go:100–102`). A customer-level boolean also renews all qualifying purchases, without choosing which plan/service should recur. This is a static finding, not a live billing reproduction.

Define a renewable service/plan selection, one charge per scheduled period, activation timing, opt-out behavior, price-change policy and a disabled/blocked-account rule. Recheck eligibility under the debit lock. A future grant must be unenforceable before its start, or provision only when activation is due. Manual extensions and renewal attempts must coordinate so neither spends against an obsolete expiry. Keep unattended renewal off until these cases pass.

### P1 — Define data-plan operations before promising extensions and top-ups

**Document:** lines 74, 125, 188, 202–203. The proposal uses buy-again, extend, top-up and renew as if they were interchangeable. They change different resources. `entitlements.Extend` accepts only `active`/`grace` grants and modifies expiry/timeouts (`entitlements/service.go:122–192`); it does not add bytes, price the purchase, debit a wallet or attach new funded consideration. Terminal grants must not be reopened under the established domain model (`docs/domain/2026-08-03-syntropy-domain-model.md:230–235`).

Specify four separate contracts: new grant, active-grant time extension, active-grant byte add-on, and future renewal. For each, state price snapshot, start/expiry policy, byte allowance, FUP reset/carry-over, device allowance, NAS eligibility, overlapping-plan behavior and funding allocation. Account ownership across an organization does not imply that a router-bound entitlement works at another site. Show that distinction in “My plans.”

Keep accounting attribution and enforcement per entitlement unless pooled quota is deliberately introduced. A per-customer total is useful for display but is not automatically the enforcement counter. Current usage folds closed and open sessions (`acctsync/sync.go:19–93`); adding live `radacct` octets to `bytes_used` again would double count. The 60-second interim setting means usage is not an instantaneous measurement. Display freshness, avoid promising zero overshoot without enforcement evidence, and exercise multiple active sessions before advertising live shared-plan updates. CAPPORT remaining values describe the client's applicable access state, not an arbitrary total across its account. [RFC 8908 §5](https://www.rfc-editor.org/rfc/rfc8908.html#section-5)

### P2 — Preserve signup and purchase before internet access

**Original document:** lines 144, 195 required email verification before access. **Updated scope:** that dependency is removed. Signup now uses phone and password directly in the captive portal; no inbox, SMS code or OTP provider is required. The reachability and browser-continuation checks still apply.

Retain guest purchase and optional account creation/claiming after payment; never grant access to past purchases or wallet funds until independent ownership proof is supplied. Define continuation when a bank app opens a different browser and provide a full-browser account URL. Do not promise that a captive browser's cookie is shared with Safari/Chrome; verify persistence on supported devices. Prefer short-lived, single-use continuation state over durable account secrets in URLs. Email/SMS verification can be assessed later without becoming a dependency of this release. This audit did not run captive-device tests.

### P2 — Extend the privacy lifecycle; the existing erase helper is insufficient

**Document:** lines 138, 197. `customers.Erase` only clears selected entitlement/intent phone fields and customer name/email/notes, then blocks that row (`customers/service.go:289–318`). It runs separate statements and is not an account closure workflow. `Export` caps history at 200 entries (`:255–259`). The privacy sweep pseudonymizes/clears selected MAC identifiers; that does not demonstrate comprehensive accounting-log archival or complete removal of personal data (`privacy/retention.go:20–63`).

Add an inventory and tested lifecycle covering credentials, sessions, account contacts, notification destinations, provider authorizations, raw payment evidence and backups. Include OTP challenges and verified recovery contacts if those are introduced later. Revoke account sessions and future charging permissions on closure; decide the disposition of remaining wallet value and active service separately. Preserve legally required financial evidence with minimized identifiers and documented retention; do not promise erasure of every financial record. Keep service processing, privacy notice acceptance and optional marketing permission distinct.

The NDPC identifies access, rectification, portability and erasure among data-subject request categories. Its current materials also reference GAID 2025. These support reviewing the whole lifecycle rather than treating one helper as proof of compliance. [NDPC request form](https://forms.ndpc.gov.ng/dsar-request/), [NDPC FAQs](https://ndpc.gov.ng/faqs/). Full Act/GAID requirements and operator-specific retention duties still need verification; direct official Act/NDPC page fetches returned 403 in this audit. This finding is an engineering completeness assessment, not a legal compliance certification.

## Lower-priority corrections and optional improvements

- Disposable-email filtering is deferred with email verification; it is an abuse heuristic, not proof of identity.
- Line 208 says a ₦500 minimum, while lines 119 and 201 cite `price_kobo >= 5000`, which is ₦50. Correct the unit mismatch; neither price floor establishes that card-testing exposure is bounded.
- The strong statements “every mature platform” (line 14) and “100% of the verified commerce/AAA engine” (line 191) exceed what the survey establishes. Replace them with claims tied to the specific reviewed products and tested paths.
- Distinguish confirmation of an email/phone from identity proofing. Password policy, breach-password screening, and parameter migration should be specified before account implementation; Argon2id alone is not a complete authentication design.
- Original line 186 named `customers.customer_id` and proposed `CITEXT` for phones. The revised proposal now identifies `entitlements.customer_id` → `customers.id` correctly and calls for normalized phone uniqueness. Preserve one canonical format; the current `NormalizePhone` returns local `0XXXXXXXXXX` (`customers/service.go:48–71`).
- Cite ADR-0012 for voucher/AAA-secret separation and ADR-0014 for PAP risk acceptance. The original companion list and line 156 omit those decisions and over-attribute the secret policy to ADR-0006.
- Remove broad “production-grade,” “healthy end-to-end,” “schema-ready” and “matches exactly” labels unless accompanied by dated validation and limitations. The 2026-10-09 accounting implementation supersedes parts of the 2026-10-08 payment/refund description; it distinguishes processed refunds from disputed or ambiguous evidence requiring review.
- Pin source-code references to reviewed commits/releases. Mutable `master` links, marketing pages and forum reports can establish examples or operational clues, but do not establish a universal security best practice. Replace the PAP table's generic “MS-CHAPv2 / EAP” label with MS-CHAPv2/EAP-MSCHAPv2; EAP is a framework and does not imply a single password-storage requirement.

## Recommended revision of the proposed design

### 1. Make account ownership explicit without changing AAA identity

Use `customers` as the existing business/customer record. Introduce a separate customer authentication principal with a tenant-consistent relationship to it; keep operator credentials and roles separate. Define unique constraints and composite foreign keys that prevent an account, customer, intent, wallet or grant from referring across organizations. Keep the unverified phone login identifier distinct from staff-editable CRM contact fields; any future verification state requires actual proof. Decide whether one principal per customer is the initial rule; do not silently introduce family membership or account merging.

An explicit `customer_account_id` on new intents and grants can be the authorization owner; the pre-existing phone-derived `customer_id` remains CRM association until a verified claim establishes ownership. If both relationships are stored, enforce their consistency. Alternatively, design a dedicated ownership relation with equivalent constraints. Do not let adding credentials to an old phone-grouped customer row automatically expose all of its historic grants or wallet value.

Set the intent owner from the authenticated session on the server, freeze it for fulfillment, and commit grant ownership with fulfillment. The existing CRM attachment occurs after payment commit and ignores attachment failure (`payments/service.go:1097–1103`, `customers/service.go:238–243`); that is not an adequate authorization write. Guest intents remain unowned until an authenticated, proof-bearing claim operation completes atomically.

### 2. Deliver the smallest complete account feature first

Ship captive-portal registration and login with phone and password, explicit session controls, support-assisted recovery, guest purchase, authenticated direct purchase, a private plan timeline and authorized reconnect on the eligible hotspot. Email verification, SMS/other OTP and automated email/SMS reset are deferred. Include voucher redemption into a new account-owned entitlement. The account can remain usable when no plan is active; that permits shopping/account management, not unrestricted internet access.

The account portal and its required assets must stay reachable from the captive network. Define no-active-plan, expired, exhausted, provisioning-pending, blocked and wrong-hotspot states. Validate those in a full browser and the supported captive assistants, including browser switching during payment. Publish supported persistence behavior rather than promising permanent login.

### 3. Add funding and renewal only after their contracts are proven

Implement wallet funding with a distinct purpose and journal allocation, then atomic spend-to-grant. Decide whether time extensions and byte add-ons are sold; reuse only the parts of `Extend` that satisfy their new commerce contract. Reconcile balances against the journal and provider evidence. Add voucher conversion only after its valuation and refund policy is explicit.

Then introduce a selected recurring service and its schedule, cancellation, one-attempt-per-period rule and delivery timing. Add Paystack automatic charging after wallet renewal and unknown-payment recovery have been validated. Document the necessary domain-model, API/schema and architecture-decision changes before calling the expanded proposal ready to implement.

## Acceptance criteria for the revised proposal

These are required verification scenarios for implementation, not tests claimed to have run during this documentation audit.

| Scenario | Required result |
|---|---|
| Public slug + another person's phone; reused phone number; unverified historical contact | No private history, wallet access, account takeover or account-backed reconnect. Explicit claim/recovery policy applies. |
| Account A requests account B's grant, or a grant in another organization/site | Ownership and tenant checks reject it; NAS eligibility is checked independently of ownership. |
| Guest purchase followed by two concurrent account claims | At most one authorized owner; no lost ownership on fulfillment retry. |
| Signed-cookie replay after logout/reset/block; persistent activity past absolute deadline; forged cross-site spend | Revoked/expired sessions and CSRF attempts fail; operator APIs reject customer principals. |
| Phone/password signup and login with email/SMS providers absent | Account creation and login work without sending or requiring a verification message; phone ownership remains unverified. |
| Parallel registration/login attempts and rotating IPs | Atomic account/phone and IP limits apply across API instances. |
| Forgotten password or an attempted historical claim using only a phone | No automatic reset or ownership transfer; independent evidence is required for support-assisted recovery/claiming. |
| Later only: OTP resends, code replay and parallel guesses | Single-use, purpose-bound verification and distributed limits; provider spend stays within configured caps. Not an initial-release gate. |
| Verified top-up replay; crash around commit; same idempotency key with a changed amount or owner | One correctly allocated receipt and credit; changed requests conflict; no balance/journal drift. |
| Concurrent wallet purchases; spent-credit refund; promotional or multi-use voucher conversion | No overspend or invented funding; explicit refund and voucher rules preserve provenance. |
| Thirty-minute plan across repeated renewal sweeps; early renewal of a day plan; multiple grants | No renewal chain, unintended plan selection or lost validity; one charge per scheduled period. |
| Extension races expiry/renewal; expired or exhausted grant is purchased again | Explicit lifecycle outcome, no unauthorized terminal-state reopening and no duplicate charge. |
| CoA-ACK, Error-Cause 503, unsupported attribute, timeout, unavailable hub, two active devices | Delivery state reflects actual supported outcome; no blanket NAK-as-success or silently missed devices. |
| Reconnect after the original reveal window; wrong NAS; hash-only credential storage | Authorized bounded reconnect works under the chosen storage design; no durable account secret enters PAP. |
| Multi-session accounting, reconnect, delayed/duplicate updates, byte top-up and FUP boundary | No double-counting/reset of prior usage; allowance and displayed freshness agree with defined policy. |
| Paystack request times out, then succeeds late while renewal is pending | Reconciliation resolves the original attempt before any second charge or wallet fallback. |
| Customer has no mobile data or email/SMS access; bank app changes browser | Phone/password signup, guest purchase and an explicit account continuation route remain usable. |
| Account closure and export with more than 200 purchases | Complete authorized export or pagination; future authentication/charging stops; documented financial retention is preserved. |

## Verification limits

Primary technical sources were read on 2026-10-09. The original 258-line proposal was read in full and compared with accepted ADRs, the domain model, current migrations and the relevant Go handlers/workers. Existing uncommitted work was treated as the local baseline and was not edited. Report links and cited line locations were checked locally.

This was a documentation and source inspection audit. No application tests, live payment requests, production probes, database fault injection or router experiments were run. The renewal-chain and ledger-allocation consequences are deductions from the inspected code, not measured production incidents. NDPC source-access limitations are recorded above. The subsequent scope update revised the proposal and this audit to defer email/SMS verification; application code remains unchanged. Other findings remain release conditions for their respective features.
