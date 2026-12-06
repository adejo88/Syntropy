# SaaS Org Provisioning and Subscription Plan Assignment

- **Date:** 2026-12-06
- **Scope:** External primary-source research on multi-tenant SaaS **organization/tenant creation** and **subscription plan assignment**. Sources: WorkOS AuthKit, Auth0 Organizations, Clerk Organizations, Stripe Billing (Products/Prices/Subscriptions), Paystack Plans/Subscriptions API, Microsoft Azure Architecture Center tenancy models, AWS Prescriptive Guidance transactional outbox, WISP OSS (Splynx, Sonar). No production inspection. This file does **not** change Syntropy schema.
- **Reading convention:** **Documented fact** means the linked source states the behavior. **Recommendation** is a Syntropy-facing implication derived from those facts; it is not a vendor claim. **Not found** is this review’s public-documentation result, not proof a product lacks a feature.
- **Syntropy posture (for gap comparison only):** Platform admin creates org + assigns plan + invites owner; public operator signup off; guest Paystack is BYOK (separate from platform SaaS billing); platform subscription lives on `org_subscriptions`; plans carry `max_sites` / `max_routers` and `amount_kobo`; abuse/org `status` is separate from subscription status. Do not treat proposed schema changes as facts.

## Executive findings

1. **Org creation and owner invite are two steps with different roles.** WorkOS, Auth0, and Clerk treat the organization as the B2B workspace; the first privileged member is either created as an active membership with a creator/admin role or invited with a pending membership and a one-time invitation link ([WorkOS Users and Organizations](https://workos.com/docs/authkit/users-organizations), [WorkOS Invitations](https://workos.com/docs/authkit/invitations), [Auth0 Invite Members](https://auth0.com/docs/manage-users/organizations/configure-organizations/invite-members), [Clerk Organizations overview](https://clerk.com/docs/guides/organizations/overview)).
2. **Closed public signup with invite-only registration is a documented AuthKit pattern.** When signup is disabled, a valid invitation code re-opens registration for that invitee only ([WorkOS Invitations](https://workos.com/docs/authkit/invitations)).
3. **Stripe separates Product (what you sell) from Price (how much / how often); Price amounts are immutable after create.** Price changes for new customers mean create a new Price and archive the old one; existing subscriptions keep the old Price until you explicitly move them ([Stripe products and prices](https://docs.stripe.com/products-prices/how-products-and-prices-work), [Stripe manage prices](https://docs.stripe.com/products-prices/manage-prices)).
4. **Paystack Plans are mutable and can reprice existing subscribers by default.** Plan Update accepts `amount` and `update_existing_subscriptions` (defaults to `true`); setting `false` limits changes to new subscriptions only ([Paystack Plan API](https://paystack.com/docs/api/plan/), [Paystack Subscriptions guide](https://docs-v2.paystack.com/payments/subscriptions/)).
5. **Shared-schema multitenancy is the default cost-efficient model for high-volume SMB SaaS.** Azure documents fully shared deployments with tenant identifiers and stronger isolation options when contracts demand them; provisioning must be idempotent and complete ([Azure tenancy models](https://learn.microsoft.com/en-us/azure/architecture/guide/multitenant/considerations/tenancy-models)).
6. **Invite email must not be sent inside the same process as the DB write without an outbox.** Dual-write (DB + email/queue) is the failure mode the transactional outbox pattern exists to fix; consumers must be idempotent because delivery is at-least-once ([AWS transactional outbox](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html)).
7. **WISP OSS onboarding order is company identity first, then ops, then staff — not “empty UUID then hope.”** Splynx: Company Information → Taxes → Locations → Partners → Administrators. Sonar: locale/billing settings → Company (required before customers can be billed); companies are disabled, not deleted ([Splynx initial steps](https://deploy.splynx.com/basic-configuration/initial-steps/), [Sonar company setup](https://docs.sonar.expert/companies/basic-company-setup)).
8. **Billing suspend and abuse/account suspend are different control planes.** Stripe pause stops service delivery and invoice generation (or pause-payment keeps access while stopping collection); Auth/org membership deactivate/revoke is a separate membership lifecycle ([Stripe pause subscriptions](https://docs.stripe.com/billing/subscriptions/pause), [WorkOS membership lifecycle](https://workos.com/docs/authkit/users-organizations)).

## 1. Organization provisioning patterns (WorkOS / Auth0 / Clerk)

### 1.1 WorkOS AuthKit

**Documented facts**

- An **Organization** is a workspace and a collection of users; membership models access. When a member leaves, resources stay with the organization ([WorkOS Users and Organizations](https://workos.com/docs/authkit/users-organizations)).
- Membership statuses: `pending` (invited), `active` (added or accepted), `inactive` (deactivated). Pending memberships are deleted/revoked rather than deactivated ([same](https://workos.com/docs/authkit/users-organizations)).
- Granular roles can live in the **application database**; WorkOS also supports environment-level roles and org custom roles ([WorkOS Users and Organizations](https://workos.com/docs/authkit/users-organizations), [WorkOS Roles and Permissions](https://workos.com/docs/authkit/roles-and-permissions)).
- **Create org for a new user (documented algorithm):** (1) check access token for `org_id`, (2) if missing, present create form, (3) create organization API, (4) create organization membership for the user, (5) refresh token with the new org id ([WorkOS Users and Organizations](https://workos.com/docs/authkit/users-organizations)).
- **Invitations:** each invite is email + specific organization; invitee must choose to join. New users sign up via the link and join that org; existing users are not auto-added without accepting (anti-phishing) ([WorkOS Invitations](https://workos.com/docs/authkit/invitations)).
- **Closed registration:** when signup is disabled, a valid invitation code opens registration for that invite ([WorkOS Invitations](https://workos.com/docs/authkit/invitations)).
- Invites can be revoked while pending; accepted/expired/revoked cannot be revoked again ([WorkOS Invitations](https://workos.com/docs/authkit/invitations)).
- Accepting an invitation shortly after send counts as email verification ([WorkOS Invitations](https://workos.com/docs/authkit/invitations)).

**Recommendation.** For Syntropy platform-admin CreateOrg: create the org row, then either (a) create the owner user + active `owner` membership in-process if the owner already exists, or (b) write a pending invite with a hashed one-time token and send email via outbox. Prefer invite-only when public signup is off, matching WorkOS closed-registration behavior.

### 1.2 Auth0 Organizations

**Documented facts**

- Invite flow: email link lets the user create an account or log in and join the organization, optionally with predefined **Organization member roles** (separate from tenant-wide RBAC roles) ([Auth0 Invite Organization Members](https://auth0.com/docs/manage-users/organizations/configure-organizations/invite-members)).
- Invitation link includes `invitation`, `organization`, and `organization_name` query params; app login route must pass `invitation` + `organization` to the Authorization endpoint ([same](https://auth0.com/docs/manage-users/organizations/configure-organizations/invite-members)).
- Management API Create Invitation: `ttl_sec` defaults to **604800 (7 days)**, max **2592000 (30 days)**; optional `roles`; `send_invitation_email: false` returns a URL for your own mailer ([Auth0 Send Membership Invitations](https://auth0.com/docs/manage-users/organizations/configure-organizations/send-membership-invitations)).
- Invited users must use the email address the invitation was sent to; expired invites are marked expired and eventually deleted ([Auth0 Invite Members](https://auth0.com/docs/manage-users/organizations/configure-organizations/invite-members)).
- Membership can also be assigned directly via Management API/Dashboard for users who already exist ([Auth0 Create First Organization / membership](https://auth0.com/docs/manage-users/organizations/create-first-organization)).

**Recommendation.** Store invite TTL explicitly (7-day default is industry-common). Prefer hashing the opaque invite token at rest; Auth0’s ticket id in the URL is the capability bearer.

### 1.3 Clerk Organizations

**Documented facts**

- Core workflow: **Create** org → **Add members** (invitations / verified domains / Enterprise SSO) → **Control access** with roles and permissions ([Clerk Organizations overview](https://clerk.com/docs/guides/organizations/overview)).
- User-created orgs: creator becomes first member with the **Creator** role (default `org:admin`). Default role for invited/joining members is `org:member` ([Clerk roles and permissions](https://clerk.com/docs/guides/organizations/control-access/roles-and-permissions), [Clerk configure](https://clerk.com/docs/guides/organizations/configure)).
- Invitations: unique invitation link by email; by default only admins invite; role assigned at invite time; revoke prevents use of the link ([Clerk invitations](https://clerk.com/docs/guides/organizations/add-members/invitations)).
- Dashboard can create Organizations; apps can disable or limit user-created organizations ([Clerk create and manage](https://clerk.com/docs/guides/organizations/create-and-manage)).

**Recommendation.** Platform-admin CreateOrg (signup off) maps to “Dashboard/API creates Organization + invites owner with `org:admin`/owner role,” not to end-user self-serve create.

### 1.4 Comparison

| Concern | WorkOS | Auth0 | Clerk |
|---|---|---|---|
| Tenant unit | Organization | Organization | Organization |
| First owner | Membership create API or invite accept | Invite with roles or assign member | Creator role on create, or invite with role |
| Pending state | Membership `pending` | Invitation object + TTL | Invitation object; revoke API |
| Closed signup | Invite code re-opens registration | Invite-only membership; app controls signup | Configurable allow-user-created-orgs |
| Roles | App DB and/or AuthKit roles | Org member roles + RBAC | `org:admin` / `org:member` (+ custom) |

## 2. Stripe Billing — plans, prices, customer + subscription at tenant create

### 2.1 Products vs Prices

**Documented facts**

- **Product** = what you sell; **Price** = how much and how often. SaaS tiers that appear as different rows on a pricing page should be **separate Products**; monthly vs annual of the same tier are **Prices on one Product** ([Stripe how products and prices work](https://docs.stripe.com/products-prices/how-products-and-prices-work)).
- After create, you **cannot** change a Price’s `currency`, `unit_amount`, or `recurring` via the API. Create a new Price, switch new checkouts to it, archive the old Price (`active=false`). Existing subscriptions remain on the old Price until updated ([Stripe manage prices](https://docs.stripe.com/products-prices/manage-prices), [Stripe how products and prices work](https://docs.stripe.com/products-prices/how-products-and-prices-work)).
- To change an existing subscription’s price: update the **subscription item** to the new `price` id (and re-pass `quantity` if not 1, or quantity resets to 1) ([Stripe change price](https://docs.stripe.com/billing/subscriptions/change-price)).

**Implication for grandfathering (documented mechanism, not a “Grandfather” flag):** leaving existing subscription items on the old Price keeps legacy rates; migrating only some items implements selective grandfathering ([Stripe manage prices](https://docs.stripe.com/products-prices/manage-prices), [Stripe change price](https://docs.stripe.com/billing/subscriptions/change-price)).

### 2.2 Customer + Subscription at tenant create

**Documented facts**

- Subscriptions associate a **Customer** with one or more recurring **Prices** (`items[].price`, optional `quantity`) ([Stripe quantities](https://docs.stripe.com/billing/subscriptions/quantities), [Stripe free trials](https://docs.stripe.com/billing/subscriptions/trials/free-trials)).
- Legacy free trial: `trial_end` or `trial_period_days` on create; subscription can start without a payment method; end behavior can cancel, pause, or create invoice if still missing PM ([Stripe free trials](https://docs.stripe.com/billing/subscriptions/trials/free-trials)). Newer **Trial Offers** are the recommended path for new integrations ([Stripe trial offers](https://docs.stripe.com/billing/subscriptions/trials)).
- Licensed `quantity` is the documented model for per-seat / per-site linear pricing; metered usage uses Billing Meters / `usage_type=metered` ([Stripe quantities](https://docs.stripe.com/billing/subscriptions/quantities)).
- **Idempotency-Key** on POST: retries with the same key return the first response; keys pruned after ≥24h; do not use PII as keys ([Stripe idempotent requests](https://docs.stripe.com/api/idempotent_requests)).

**Recommendation.** At Syntropy CreateOrg: validate plan → insert org + subscription row (`billing_source`, plan limits snapshot or FK) in one DB transaction; if charging via Stripe later, create Customer + Subscription with an idempotency key derived from `org_id` (not email). Entitlement limits (`max_sites` / `max_routers`) are application-enforced quotas, whether or not Stripe `quantity` mirrors them.

### 2.3 Pause vs cancel vs entitlements

**Documented facts**

- **Pause subscription** (flexible billing): status `paused`; stops invoice generation; webhooks include `customer.subscription.paused` and entitlements summary updates so you can **de-provision access** ([Stripe pause](https://docs.stripe.com/billing/subscriptions/pause)).
- **Pause payment collection** is a different API: keep access while stopping collection ([Stripe pause](https://docs.stripe.com/billing/subscriptions/pause) points to pause-payment).
- Trial-end without payment method can auto-pause or cancel depending on `trial_settings.end_behavior.missing_payment_method` ([Stripe free trials](https://docs.stripe.com/billing/subscriptions/trials/free-trials)).

**Recommendation.** Map platform billing failures to subscription status / entitlements. Do **not** overload the same field used for abuse/compliance lockouts (see §7).

## 3. Paystack Subscriptions Plans API

**Documented facts**

- Create Plan: `name`, `interval` (`hourly`…`annually`), `amount` in **subunit** (kobo for NGN), optional `currency`, `invoice_limit`, `send_invoices`, `send_sms` ([Paystack Plan API](https://paystack.com/docs/api/plan/), [Paystack Subscriptions](https://docs-v2.paystack.com/payments/subscriptions/)).
- Create Subscription: `customer` + `plan`; customer must already have a reusable card authorization (prior successful transaction), or subscribe via initialize-transaction with `plan` ([Paystack Subscriptions](https://docs-v2.paystack.com/payments/subscriptions/)).
- Optional `start_date` for first debit (useful for free period or plan switch) ([same](https://docs-v2.paystack.com/payments/subscriptions/)).
- Failed subscription charges are **not retried** by Paystack; statuses include `active`, `non-renewing`, `attention`, `completed`, `cancelled` ([same](https://docs-v2.paystack.com/payments/subscriptions/)).
- **Update Plan** accepts `amount`, `interval`, `name`, … and **`update_existing_subscriptions`**: `true` (default) applies changes to existing subscriptions; `false` applies only to new ones. Sample response: `"Plan updated. 1 subscription(s) affected"` ([Paystack Plan API](https://paystack.com/docs/api/plan/)).

**Amount immutability implications**

| System | Mutating catalog amount | Effect on existing subscribers |
|---|---|---|
| Stripe Price | Not allowed; create new Price | Unchanged until you update subscription items |
| Paystack Plan | Allowed via Update Plan | **Defaults to affecting existing** unless `update_existing_subscriptions=false` |

**Recommendation.** For platform SaaS fees billed through Paystack: treat plan codes as versioned commercial offers. Prefer create-new-plan + migrate (or always pass `update_existing_subscriptions=false` when editing display/catalog) rather than silently repricing active orgs. Snapshot `amount_kobo` (and limits) onto `org_subscriptions` at assign time so historical invoices remain explainable even if the catalog plan row later changes.

**Not found (this review):** a Paystack primary doc stating that Plan `amount` is immutable after create. The Update API documents the opposite.

**Gap vs Syntropy guest BYOK:** guest hotspot payments use the WISP’s Paystack keys (ADR 0003). Platform `org_subscriptions` / `amount_kobo` are a **different merchant integration**. Do not share plan codes or authorizations across those two money planes.

## 4. SaaS tenancy models and provision checklist

### 4.1 Shared schema vs alternatives

**Documented facts (Azure)**

- Tenancy is a spectrum from fully isolated (nothing shared) to fully shared (everything shared). Fully multitenant deployments share one set of infrastructure; isolation is enforced in application code and tenant identifiers ([Azure tenancy models](https://learn.microsoft.com/en-us/azure/architecture/guide/multitenant/considerations/tenancy-models)).
- Shared infrastructure is cheaper and necessary at large tenant counts; single-tenant stamps suit high isolation / compliance buyers ([same](https://learn.microsoft.com/en-us/azure/architecture/guide/multitenant/considerations/tenancy-models)).
- Security risk of shared deployments: never return one tenant’s data to another; identity must consider **tenant and user** ([same](https://learn.microsoft.com/en-us/azure/architecture/guide/multitenant/considerations/tenancy-models)).

**Recommendation.** Syntropy’s shared-schema `organizations` + `org_id` on domain tables matches the Azure “fully multitenant / shared” default. Escalate isolation only if a contract requires it.

### 4.2 Provision checklist (derived)

**Recommendation** (synthesized from WorkOS create-org steps, Clerk create+invite, Stripe Customer+Subscription, Azure shared-tenant isolation):

1. **Authorize** platform admin; reject if public signup path.
2. **Validate plan** exists, is sellable, and limits (`max_sites`, `max_routers`) and `amount_kobo` are coherent.
3. **Idempotency:** accept client idempotency key or derive from stable admin intent; do not double-create org on retry.
4. **Single DB transaction:** insert organization; default roles/empty workspace seeds if any; insert owner membership **or** pending invite (token hash + expiry); insert `org_subscriptions` with plan FK/snapshot, status, `billing_source`; copy legal/registration fields onto legal/brand profiles if approving from an application (do not drop them — see §7); write audit events + outbox rows for invite email.
5. **Commit**, then relay outbox (email).
6. **Optional external billing:** create payment-provider Customer/Subscription with Idempotency-Key; store external ids on subscription row in a follow-up transaction or saga.
7. **Return** org id, invite status, subscription status — empty sites/routers/packages until the owner acts.

**Empty workspace:** WorkOS frames the org as the container for resources; membership does not invent domain data ([WorkOS Users and Organizations](https://workos.com/docs/authkit/users-organizations)). Splynx/Sonar still require **company identity fields** before useful billing (see §5).

## 5. WISP OSS company onboarding order (plans / limits relevance)

### 5.1 Splynx

**Documented facts** — first-run order ([Splynx initial steps](https://deploy.splynx.com/basic-configuration/initial-steps/)):

1. Company Information (details, partner details, VAT, logo) — used in invoice/quote/receipt templates  
2. Tax rates → attach to company  
3. Locations  
4. Partners  
5. Administrators (roles/permissions)  
6. SSL  

Tariff/plan configuration is a **subsequent** product step (tutorial “Next” is tariff plans), not step 1.

### 5.2 Sonar

**Documented facts**

- Instance setup ends with **creating the company**; at least one company is required to add and bill customers ([Sonar company setup](https://docs.sonar.expert/companies/basic-company-setup)).
- Companies **cannot be deleted, only disabled**; accounts on a disabled company remain ([same](https://docs.sonar.expert/companies/basic-company-setup)).
- Company carries operating Name vs Checks Payable To, tax ID, address, logo, portal URL, billing communications delay ([same](https://docs.sonar.expert/companies/basic-company-setup)).

**Relevance to Syntropy plans/limits:** OSS products onboard **operator company identity** before network and before day-to-day admin seats. SaaS **platform** plan assignment (max sites/routers, platform fee) is orthogonal to the WISP’s own subscriber tariffs — but CreateOrg should still leave a coherent company record, not an orphan UUID.

**Not found (this review):** Splynx/Sonar public docs describing a **SaaS multi-tenant platform** that assigns a platform subscription plan with `max_sites`/`max_routers` to each ISP company. Those products are primarily single-ISP (or multi-company-in-one-instance) BSS, not Syntropy-shaped platform tenancy.

## 6. Idempotency, audit, invite tokens, transactional outbox

### 6.1 Idempotency

**Documented facts**

- Stripe: client-supplied `Idempotency-Key` on POST; safe retries; parameter mismatch with same key errors; avoid PII keys ([Stripe idempotent requests](https://docs.stripe.com/api/idempotent_requests)).
- AWS outbox: consumers must track processed message IDs because brokers deliver at-least-once ([AWS transactional outbox](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html)).

**Recommendation.** CreateOrg and InviteOwner APIs should accept idempotency keys. Unique constraints on `(org_id)` subscription “current” row and on invite `(org_id, email, pending)` prevent logical duplicates.

### 6.2 One-time invite tokens

**Documented facts**

- Auth0: invitation ticket in URL; TTL 7 days default / 30 days max; expire then delete from dashboard ([Auth0 invite](https://auth0.com/docs/manage-users/organizations/configure-organizations/invite-members), [Auth0 send invitations](https://auth0.com/docs/manage-users/organizations/configure-organizations/send-membership-invitations)).
- Clerk: unique invitation link; revoke invalidates ([Clerk invitations](https://clerk.com/docs/guides/organizations/add-members/invitations)).
- WorkOS: invitation code; revoke pending; accept = intent ([WorkOS Invitations](https://workos.com/docs/authkit/invitations)).
- Auth0/WorkOS: accepting invite can mark email verified ([Auth0](https://auth0.com/docs/manage-users/organizations/configure-organizations/invite-members), [WorkOS](https://workos.com/docs/authkit/invitations)).

**Recommendation.** Generate high-entropy token; store **only hash**; single-use (`accepted_at` / delete); enforce TTL; revoke path; rate-limit sends (Clerk and WorkOS document invitation email quotas).

### 6.3 Transactional outbox for invites

**Documented facts**

- Dual write (DB update + send message/email) can leave inconsistent state if either side fails ([AWS transactional outbox](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html)).
- Pattern: write business row + outbox row in **one transaction**; relay publishes after commit; do not notify on rollback; duplicates possible → idempotent consumers ([same](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html)).

**Recommendation.** Insert invite + `outbox(invite.email)` in the CreateOrg/Invite transaction; worker sends mail. Never `COMMIT` then best-effort SMTP without a durable retry record.

### 6.4 Audit

**Documented facts**

- Stripe emits subscription lifecycle webhooks (`created`, `updated`, `paused`, `resumed`, `trial_will_end`, etc.) for access provisioning ([Stripe pause](https://docs.stripe.com/billing/subscriptions/pause), [Stripe free trials](https://docs.stripe.com/billing/subscriptions/trials/free-trials)).
- WorkOS documents explicit membership state transitions (pending/active/inactive) ([WorkOS Users and Organizations](https://workos.com/docs/authkit/users-organizations)).

**Recommendation.** Emit immutable audit events for: org.created, plan.assigned, invite.created/sent/accepted/revoked, subscription.status_changed, abuse.status_changed — with actor (platform admin vs system vs owner).

## 7. Common anti-patterns

| Anti-pattern | Why it hurts | Primary-source basis |
|---|---|---|
| **Orphan org without subscription** | No entitlement source; limits and billing undefined | Stripe model assumes Customer+Subscription for recurring access ([Stripe quantities](https://docs.stripe.com/billing/subscriptions/quantities)); Azure shared tenancy still needs clear tenant lifecycle ([Azure](https://learn.microsoft.com/en-us/azure/architecture/guide/multitenant/considerations/tenancy-models)) |
| **Mutating plan/price amounts under existing subscribers** | Silent reprice or broken history | Stripe forbids Price amount mutation ([Stripe manage prices](https://docs.stripe.com/products-prices/manage-prices)); Paystack Update Plan **can** reprice existing by default ([Paystack Plan API](https://paystack.com/docs/api/plan/)) |
| **Mixing abuse suspend with billing suspend** | Compliance lockout looks like non-payment (and vice versa); wrong restore path | Stripe pause/cancel/past_due are billing states ([Stripe pause](https://docs.stripe.com/billing/subscriptions/pause)); WorkOS membership deactivate is access lifecycle ([WorkOS](https://workos.com/docs/authkit/users-organizations)) |
| **Legal fields only on registration, dropped at approve** | Invoices/MoR/compliance lose CAC, tax ID, legal name | Sonar/Splynx keep company legal/trading fields on the company record ([Sonar](https://docs.sonar.expert/companies/basic-company-setup), [Splynx](https://deploy.splynx.com/basic-configuration/initial-steps/)) |
| **Sending invite email without outbox** | Org committed, owner never invited (or email sent on rolled-back create) | [AWS transactional outbox](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html) |
| **Auto-adding users to orgs without accept** | Phishing / unwanted tenancy | WorkOS requires invitee choice ([WorkOS Invitations](https://workos.com/docs/authkit/invitations)) |
| **Public self-serve CreateOrg while “signup off”** | Undermines closed posture | WorkOS models closed registration via invites ([WorkOS Invitations](https://workos.com/docs/authkit/invitations)); Clerk can disallow user-created orgs ([Clerk configure](https://clerk.com/docs/guides/organizations/configure)) |

## 8. Solid CreateOrg algorithm (order and transaction boundaries)

**Recommendation** — ordered algorithm for a Syntropy-like WISP hotspot SaaS (platform admin creates org + assigns plan + invites owner; public signup off):

```
INPUT: admin_actor, org_name, plan_id, owner_email, optional legal/brand fields,
       idempotency_key, billing_source ("manual"|"stripe"|"paystack"|…)

1. AUTHZ: require platform admin; deny unauthenticated/public.

2. IDEMPOTENCY: if idempotency_key seen → return prior result.

3. VALIDATE PLAN (read-only, outside or at start of tx):
   - plan exists and is assignable
   - read amount_kobo, max_sites, max_routers, interval
   - reject archived/disabled plans

4. BEGIN TRANSACTION
   4a. INSERT organizations (status=active or pending_owner; NOT abuse-flagged)
   4b. INSERT default legal/brand profile rows; COPY registration legal fields if approving an application
       (do not drop CAC/tax/legal name)
   4c. Ensure default RBAC role definitions exist for this org (or use global role slugs)
   4d. OWNER:
       - if user(owner_email) exists: INSERT org_members(role=owner, active)
       - else: INSERT invite(email, role=owner, token_hash, expires_at);
               INSERT outbox(type=owner_invite_email, payload=…)
   4e. INSERT org_subscriptions(
         org_id, plan_id,
         status=active|trialing|manual,
         billing_source,
         amount_kobo_snapshot, max_sites_snapshot, max_routers_snapshot,
         …)
   4f. INSERT audit_events: org.created, subscription.assigned, invite.created
   4g. COMMIT

5. OUTBOX RELAY (async): send invite email; mark outbox published; retries idempotent.

6. OPTIONAL PROVIDER CALLS (after commit, saga with compensation):
   - Stripe: Customer + Subscription with Idempotency-Key = f(org_id, plan_id)
   - Paystack: only if platform collects SaaS fees via Paystack AND authorization exists;
     else leave billing_source=manual / invoice-later
   - Persist external customer/subscription ids; audit

7. RESPONSE: org_id, subscription_id, invite_id|membership_id, limits
```

**Transaction boundary rules**

- **In DB transaction:** org, profiles, membership/invite hash, subscription row, audit, outbox.  
- **Out of DB transaction:** SMTP/API to Stripe/Paystack (use outbox/saga).  
- **Never:** commit org without subscription row; send email then roll back org; set `organizations.status=suspended` for non-payment when subscription already has `past_due`/`paused`.

## 9. Gap notes vs typical WISP hotspot SaaS (Syntropy-like)

| Syntropy-like posture | Primary-source alignment | Gap / watch-out |
|---|---|---|
| Platform admin creates org + assigns plan + invites owner | Matches Clerk Dashboard create + invite; WorkOS closed signup + invite; Auth0 Management invite | Must not leave public `POST /onboarding/organizations` open |
| Public signup off | WorkOS invitation-only registration | Bootstrap first platform admin still needs a non-seed production path |
| Guest Paystack BYOK separate from platform fee | Paystack keys = one integration/business ([Paystack auth / add business](https://support.paystack.com/en/articles/10643330) — see sibling org-model research) | Never put guest MoR on platform subscription Paystack account |
| Platform subscription on `org_subscriptions` | Stripe Customer+Subscription; Azure tenant lifecycle | Always insert subscription in same tx as org |
| Plans: `max_sites` / `max_routers` / `amount_kobo` | Stripe Product+Price + app entitlements; licensed quantity optional | Enforce limits in app; snapshot amounts/limits on assign |
| Abuse status ≠ subscription status | Stripe pause vs membership deactivate | Separate columns/enums and restore workflows |
| Registration legal fields | Sonar/Splynx company identity | Copy onto legal profile on approve; do not drop |

**Not found:** a single primary vendor cookbook titled “CreateOrg for WISP hotspot SaaS.” The algorithm in §8 is a **Recommendation** composed from the cited primitives.

## Sources (primary)

- [WorkOS Users and Organizations](https://workos.com/docs/authkit/users-organizations)
- [WorkOS Invitations](https://workos.com/docs/authkit/invitations)
- [WorkOS Roles and Permissions](https://workos.com/docs/authkit/roles-and-permissions)
- [Auth0 Invite Organization Members](https://auth0.com/docs/manage-users/organizations/configure-organizations/invite-members)
- [Auth0 Send Membership Invitations](https://auth0.com/docs/manage-users/organizations/configure-organizations/send-membership-invitations)
- [Clerk Organizations overview](https://clerk.com/docs/guides/organizations/overview)
- [Clerk invitations](https://clerk.com/docs/guides/organizations/add-members/invitations)
- [Clerk roles and permissions](https://clerk.com/docs/guides/organizations/control-access/roles-and-permissions)
- [Stripe how products and prices work](https://docs.stripe.com/products-prices/how-products-and-prices-work)
- [Stripe manage products and prices](https://docs.stripe.com/products-prices/manage-prices)
- [Stripe change subscription price](https://docs.stripe.com/billing/subscriptions/change-price)
- [Stripe subscription quantities](https://docs.stripe.com/billing/subscriptions/quantities)
- [Stripe free trials](https://docs.stripe.com/billing/subscriptions/trials/free-trials)
- [Stripe trial offers](https://docs.stripe.com/billing/subscriptions/trials)
- [Stripe pause subscriptions](https://docs.stripe.com/billing/subscriptions/pause)
- [Stripe idempotent requests](https://docs.stripe.com/api/idempotent_requests)
- [Paystack Plan API](https://paystack.com/docs/api/plan/)
- [Paystack Subscriptions](https://docs-v2.paystack.com/payments/subscriptions/)
- [Azure tenancy models](https://learn.microsoft.com/en-us/azure/architecture/guide/multitenant/considerations/tenancy-models)
- [AWS transactional outbox](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html)
- [Splynx initial configuration](https://deploy.splynx.com/basic-configuration/initial-steps/)
- [Sonar company setup](https://docs.sonar.expert/companies/basic-company-setup)
