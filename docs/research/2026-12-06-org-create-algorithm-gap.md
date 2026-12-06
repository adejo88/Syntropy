# Platform CreateOrg + Plans — Algorithm Gap Report

- **Date:** 2026-12-06
- **Scope:** Code-backed review of admin-portal organization creation and platform plans, compared to WISP/SaaS best-practice research. Sources for practice: sibling notes `2026-12-06-wisp-organization-model.md` and `2026-12-06-saas-org-provisioning-plans.md`. This file does **not** change schema.
- **Reading convention:** **Documented fact** = current Syntropy code/PRD behavior. **Gap** = mismatch with decided PRD or with cited best practices. **Recommendation** = target algorithm (not yet implemented).

## Executive findings

1. **CreateOrg is a two-phase pipeline, not one transaction.** Phase A (`onboard.CreateOrganization` → `orgs.Create`) commits the org, owner user, RADIUS envelope, provisional `org_subscriptions`, and provision job. Phase B (`syntropy_platform_finish_create`) assigns the chosen plan, setup token, invite email queue, and platform audit. A failure between phases leaves a usable orphan tenant.
2. **Plans catalog practices are largely sound** for a closed billing posture: SECURITY DEFINER writes, refuse price change when in use, protect `operator` plan, archive instead of silent reprice. Caps live on the plan; enforcement is application-side.
3. **Abuse vs billing status is already split** (`organizations.status` vs `org_subscriptions.status`) and matches Stripe/WorkOS guidance.
4. **Company identity is still thin.** Create and approve only persist trading `name` + owner email. Registration fields (contact, phone, city/state, business type) are scrubbed later and never copied onto legal/brand profiles.
5. **PRD and code disagree on two CreateOrg behaviors:** invite TTL (PRD 72h vs code 7d) and existing owner email (PRD: add owner membership vs code: `OWNER_EXISTS` conflict).

## 1. Current algorithm (Documented fact)

### 1.1 UI — `/platform/organizations/new`

Fields: organization name, owner email, optional owner name, active `plan_id`. Support role is read-only. On success: show invite URL once when email is off, else say invite is queued.

### 1.2 API — `POST /v1/platform/orgs`

`platformadmin.CreateOrg` (`lifecycle.go`):

1. Require lifecycle provisioner configured.
2. Normalize email; validate name length 2–120; require active `plan_id`.
3. Generate a **discard password** (≥10 chars).
4. Call `onboard.CreateOrganization` (same path as public onboarding, no activation code).
5. Lookup owner user id by email.
6. Mint one-time setup token (hash + 7-day expiry).
7. Call `syntropy_platform_finish_create(actor, org, owner, plan, hash, expires, subject?, body?)`.
8. Return `org_id`, delivery mode (`email` | `console_link`), optional `invite_url`.

Approve registration (`ApproveRegistration`) reuses this path with applicant company name / contact / email and the admin-picked plan, then links the registration row. It does **not** copy registration PII onto org profiles.

### 1.3 Phase A — `orgs.Create` (one DB transaction)

1. Allocate `org_id`; KMS-seal RADIUS secret with AAD `org_id||radius`.
2. Refuse if owner email already exists (`ErrConflict` → platform `OWNER_EXISTS`).
3. Insert `users` (bcrypt of discard password) + `syntropy_insert_organization` (org row + `org_members` owner).
4. Store RADIUS envelope on org.
5. Insert `org_subscriptions` `active` / `billing_source=operator` with **no plan** (`ON CONFLICT DO NOTHING`).
6. Dead/secondary branch tries trialing+plan or another operator insert with `ON CONFLICT DO NOTHING` — **never wins** after step 5.
7. Commit. Then onboard finishes workspace job (RADIUS check, network profile from edge env).

### 1.4 Phase B — `syntropy_platform_finish_create` (SECURITY DEFINER)

1. Guard platform admin GUC.
2. Re-validate plan active.
3. Upsert `org_subscriptions`: set `plan_id`, `status=active`, `billing_source=operator`.
4. Store setup token hash/expiry on user.
5. Audit `platform.org_create` (plan + owner email SHA-256).
6. Optionally insert `platform_emails` `owner_invite` + audit `platform.owner_invite_sent`.

### 1.5 Plans

| Behavior | Implementation |
|---|---|
| Catalog seed | Unbilled `operator` plan (1 site, 2 routers) |
| Create | `syntropy_platform_create_plan` — code, amount_kobo nullable, caps, active; audit |
| Update price | Refused if any subscription or checkout references the plan, or Paystack plan code set (`PLAN_IN_USE`) |
| Caps / active | Mutable with audit |
| Delete | Blocked if in use or code=`operator` (`PLAN_PROTECTED`) |
| CreateOrg assign | Only active plans; operator-billed while platform billing flag is off |

UI at `/platform/plans` supports full CRUD; FR-59 originally gated Paystack activation behind `SYNTROPY_PLATFORM_BILLING`, but catalog writes are already live for operator use.

## 2. What already matches best practice

| Practice | Evidence |
|---|---|
| Closed public signup; admin creates + invites | ADR 0013; FR-42; onboarding route unmounted when signup off |
| Invite via durable queue (not fire-and-forget SMTP in request) | `platform_emails` + worker/Resend; console link fallback |
| Token hashed at rest, single-use setup | `setup_token_hash` / `setup_token_expires_at` |
| Abuse ≠ non-payment | Org status vs subscription status (design 2026-10-27 / PRD) |
| Shared-schema tenancy + `org_id` | Azure shared model alignment |
| Price grandfathering on catalog | Refuse in-use price mutation; create new plan for new price (Stripe-like; safer than Paystack default reprice) |
| Guest MoR ≠ platform fee | ADR 0003 BYOK vs `org_subscriptions` |
| Audit of create + invite | `platform.org_create`, `platform.owner_invite_sent` |
| Soft company lifecycle | Soft delete / purge elsewhere; Sonar-style disable preference |

## 3. Gaps

| # | Gap | Severity | Detail |
|---|---|---|---|
| G1 | **Two-phase create without compensation** | High | If Phase A commits and Phase B fails, org exists with discard password, subscription without chosen plan (or plan-less operator), no invite. Anti-pattern: orphan tenant / incomplete provision (research §7). |
| G2 | **No idempotency key on CreateOrg** | Medium | Retries can create a second org for the same intent. Stripe documents Idempotency-Key for POST creates. |
| G3 | **Existing email refused** | Medium | PRD FR-42: “If the email has an account it gets an owner membership.” Code returns 409 `OWNER_EXISTS`. WorkOS/Auth0 allow invite-or-assign for existing users (with accept semantics for invites). |
| G4 | **Invite TTL: PRD 72h vs code 7d** | Low | Auth0 default is 7 days; either is fine, but PRD and code should match. |
| G5 | **Legal/brand fields dropped** | High (ops) | WISP OSS puts trading vs legal name, address, tax/CAC, phone, logo on company before useful billing. Registration captures some fields; approve only uses name/email/contact; profiles not created. Sibling org-model research §7–8. |
| G6 | **Subscription amount/limits not snapshotted** | Medium | Caps are live FK to `platform_plans`. Cap edits immediately affect all subscribers. Research recommends snapshot `amount_kobo` / max sites/routers at assign (especially before Paystack billing). |
| G7 | **Provisional subscription insert is confusing** | Low | `orgs.Create` always inserts plan-less operator then Phase B upserts. Secondary trialing branch is unreachable. Harder to reason about; risk if finish_create skipped. |
| G8 | **Discard password is a real credential until setup** | Medium | Owner user is `active` with a random password hash. Prefer pending invite / must-set-password gate until setup completes (Clerk/WorkOS pending membership patterns). |
| G9 | **No default legal/brand/timezone profile rows** | Medium | Splynx/Sonar company-first onboarding; Powerlynx timezone on location. Syntropy sites default `Africa/Lagos` only when a first site is named (platform CreateOrg does not pass `FirstSite`). |
| G10 | **Plans UI copy vs unbilled create** | Low | Create dialog marks price `required` while handler allows blank unbilled; create-org copy correctly says plans may be unbilled. |

## 4. Recommended CreateOrg algorithm

Target shape for Syntropy (aligns with research §8; keeps FR-42 closed signup + operator billing while flag off):

```
INPUT: actor, name, owner_email, owner_name?, plan_id,
       optional registration_id | legal/brand fields,
       Idempotency-Key

1. AUTHZ: platform superadmin (support denied).

2. IDEMPOTENCY: if key seen → return stored CreateOrgResult.

3. VALIDATE:
   - name 2–120
   - email normalize + parse
   - plan exists AND active
   - if registration_id: status pending_review

4. BEGIN TRANSACTION (single DB transaction; platform admin GUC)
   4a. INSERT organizations (trading name, status=active)
   4b. INSERT org_legal_profiles / org_brand_profiles defaults
       (timezone Africa/Lagos, locale en-NG; copy registration fields if any)
   4c. KMS-seal org RADIUS envelope (or defer to same tx helper)
   4d. OWNER:
       - if users.email exists:
           INSERT org_members(owner) if not already member of another
           conflicting policy; OR refuse with clear code per product decision
           (decide: allow multi-org owner vs OWNER_EXISTS)
       - else:
           INSERT users with unusable password marker + setup_token_hash/expiry
           INSERT org_members(owner)
   4e. INSERT org_subscriptions(
         plan_id,
         status='active',
         billing_source='operator',   -- while PLATFORM_BILLING off
         amount_kobo_snapshot = plan.amount_kobo,
         max_sites_snapshot = plan.max_sites,
         max_routers_snapshot = plan.max_routers
       )  -- exactly once; no provisional plan-less row
   4f. INSERT platform_emails outbox row when email enabled
   4g. INSERT audit: platform.org_create, platform.owner_invite_sent
   4h. If registration: mark approved + link org_id
   4i. COMMIT

5. AFTER COMMIT: enqueue workspace job (network profile) — non-fatal if edge pending
6. Worker sends invite; clear body_text after accept by provider
7. RESPONSE: org_id, delivery, invite_url once if console_link
```

**Transaction boundary rules**

- **In tx:** org, profiles, membership/user, subscription with plan + snapshots, invite token, email outbox, audit, registration link.
- **After commit:** Resend/SMTP; hub-agent ping; optional Paystack plan/customer when `SYNTROPY_PLATFORM_BILLING` is on (saga + idempotency key = `org_id`).
- **Never:** commit org without subscription+plan; send email then roll back; use `organizations.status` for non-payment.

## 5. Recommended plan rules (keep + tighten)

1. Keep refuse-in-use price mutation; new commercial offer = new plan row (Stripe Price model). When wiring Paystack Update Plan, always pass `update_existing_subscriptions=false` unless an explicit migrate job runs.
2. Snapshot caps and amount onto `org_subscriptions` at assign; org limit checks read snapshots (overrides table can still raise caps).
3. Keep unbilled `operator` plan for console creates while billing is off.
4. Align FR-59: catalog CRUD for operator is fine with billing off; Paystack `POST /plan` only when billing on and amount set.
5. Archive (active=false) for retirement; delete only unused non-operator plans.

## 6. Suggested fix order (no code in this note)

1. **Collapse CreateOrg into one transactional finish** (fix G1, G7) — highest reliability win.
2. **Decide existing-email policy** and align PRD vs code (G3).
3. **Align invite TTL** in PRD or code (G4).
4. **Add legal/brand profile rows + copy on approve** (G5, G9) — follows org-model research.
5. **Snapshot plan commercial fields on subscription** (G6) before enabling platform Paystack billing.
6. **Idempotency-Key** on `POST /v1/platform/orgs` (G2).
7. **Pending-setup gate** so discard password cannot sign in (G8).

## 7. Authority map

| Doc | Role |
|---|---|
| `docs/prd/2026-11-01-system-console-prd.md` FR-42…45, FR-59 | Product requirements |
| `docs/design/2026-10-27-syntropy-saas-vps.md` | Subscription states, billing split |
| `docs/design/2026-10-28-multitenant-saas-and-vite-admin.md` | Tenancy / roles |
| `docs/research/2026-12-06-wisp-organization-model.md` | Operator company identity |
| `docs/research/2026-12-06-saas-org-provisioning-plans.md` | SaaS invite + plan practices |
| This file | Gap analysis vs current code |

## 8. Code pointers

- UI: `apps/web/src/app/(platform)/platform/organizations/new/page.tsx`
- UI plans: `apps/web/src/app/(platform)/platform/plans/page.tsx`
- CreateOrg: `services/api/internal/platformadmin/lifecycle.go`
- Finish SQL: `services/api/migrations/000071_platform_tenant_lifecycle.up.sql`
- Orgs create: `services/api/internal/orgs/service.go`
- Onboard: `services/api/internal/onboard/service.go`
- Approve: `services/api/internal/platformadmin/registrations.go`
- Plan writes: `services/api/migrations/000078_platform_plan_writes.up.sql`
