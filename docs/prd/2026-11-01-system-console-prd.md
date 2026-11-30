> **Updated 2026-11-11.** The Vite `apps/admin` console is retired. The platform console is the Next.js app on `admin.syntropy.com.ng` (`/platform/*`), from the same build as the tenant site. Details that name Vite, nginx:8080, `VITE_API_ORIGIN`, or `SYNTROPY_ADMIN_API_ORIGIN` are historical; the current contract is the "Current hosting and session" section at the end.

# Product Requirements Document (PRD)

# Syntropy platform console (SaaS operator console)

| Field | Value |
| :--- | :--- |
| **Document type** | Product Requirements Document (PRD) |
| **Product** | Syntropy platform console (Next.js `apps/web` on `admin.syntropy.com.ng`, `/platform/*`) |
| **Company** | Salanium Technologies |
| **Version** | `2.1.1` |
| **Status** | Draft for owner review. Owner decisions of 2026-11-04 applied (§17). |
| **Date** | 2026-11-04 |
| **Parent product** | [Syntropy PRD](./2026-08-03-syntropy-prd.md) |
| **Engineering contract** | [2026-10-28 multi-tenant design](../design/2026-10-28-multitenant-saas-and-vite-admin.md) |
| **Code baseline** | Branch `fix/deploy-readiness` (local review branch) |
| **Previous version** | [`2026-11-01-system-console-prd.v1.1.0.md`](./2026-11-01-system-console-prd.v1.1.0.md) |

---

## Document control

| Version | Date | Changes |
| :--- | :--- | :--- |
| 1.0.0 | 2026-11-01 | First spec: organizations, subscriptions, plans, support, export, activation codes, platform administrators. |
| 1.1.0 | 2026-11-01 | Review pass: permissions model, audit catalogue, rollout, risks, open questions; corrections against the code. |
| 1.2.0 | 2026-11-01 | Audience correction: the console is for Syntropy's own operators only. (The v1.1.0 backup file carries this 1.2.0 text.) |
| 2.0.0 | 2026-11-04 | Scope expanded to a full SaaS operator console after a gap analysis against the code. Adds personas and RBAC, a current-state table, FR-37 to FR-75 in three phases with Given/When/Then acceptance, API, audit and role per FR, MFA, health, fleet, usage, users, audit viewer, billing (behind flag), data model and migration rules, constraints, rollout, metrics, risks, and Q12 to Q15. FR-1 to FR-36 keep their numbers. |
| 2.1.0 | 2026-11-04 | Owner decisions applied: Q1, Q2, Q3, Q5, Q8, Q9, Q10, Q12, Q13, Q15 decided. MFA becomes optional (TOTP, recommended for superadmins, status shown in the admin list; SEC-4, FR-48, FR-49, FR-50, tests, R2, new R13). Soft delete with 30-day restore and purge moves to Phase 1 (FR-72 rewritten, new FR-76). Email via Resend moves to Phase 1 (FR-66) because manual create invites the owner by email with a plan picked by the admin (FR-42). Seed refuses unknown emails (FR-58). Billing goes live only after Phase 1 is live and stable. |
| 2.1.1 | 2026-11-04 | §6.2 current-state table updated after the Phase 1 build (FR-37 to FR-58, FR-66, FR-72, FR-76) on the review branch. Plan caps remain display-only (not enforced) by decision. |

**Conventions:** *must*, *must not*, *may* are normative. IDs: FR-n (functional), NFR-n (non-functional), SEC-n (security). Priorities: **P0** needed to launch multi-tenant, **P1** next, **P2** later. **Assumption:** taken as given. **Open question:** in §18.

**Approval gate:** screen or API changes that contradict this PRD need a revision of it or of the 2026-10-28 design. No production change happens without the owner's explicit approval (§13).

---

## 1. Summary

Syntropy is a multi-tenant voucher Wi-Fi SaaS. Each organization runs MikroTik routers, sells vouchers and serves RADIUS sessions. The platform console is where Syntropy's own operators run the business: see every tenant, its fleet and usage, help it, limit or suspend it, and (later) bill it.

v1 delivered a thin, safe core: the directory, abuse suspend/restore/delete, a 15-minute read-only support session, one-time export (API), read-only plans and subscriptions, activation codes and grant/revoke of the platform flag. v2 turns that into an operator console comparable to mature SaaS back offices while keeping the v1 safety rules: no tenant writes with a platform token, the live org protected, billing and signup off in production.

## 2. Goals and non-goals

### 2.1 Goals
- G1: An operator can answer "is the platform healthy, who are our tenants, what do they use, which routers are failing" from the console alone (FR-37 to FR-40, FR-52).
- G2: Every tenant lifecycle action an operator needs at launch is available without SQL: create, edit, transfer owner, set limits, extend trial/comp, suspend, restore, delete, export (FR-13 to FR-17, FR-41 to FR-45, FR-56, FR-57).
- G3: Platform access is protected: optional TOTP MFA (recommended for superadmins), two roles, live re-check, every action audited and viewable (FR-46 to FR-51, SEC-1 to SEC-8).
- G4: Billing, plans CRUD and revenue are fully built behind `SYNTROPY_PLATFORM_BILLING` so they can be enabled by decision, not by new code (Phase 2). Decided (Q3): billing goes live only after Phase 1 is live and stable.

### 2.2 Non-goals
- Platform billing in production. `SYNTROPY_PLATFORM_BILLING` stays unset in production until Phase 1 is live and stable, then the owner enables it (Q3 decided). Phase 2 code ships dark.
- Public signup. `SYNTROPY_ALLOW_SIGNUP` stays unset or `0` in production. Manual org creation (FR-42) does not mount `/v1/onboarding/organizations`.
- Writing tenant data (sites, routers, packages, vouchers, customers) from the platform token. Tenants do that in `syntropy.com.ng`.
- Router operations from the console: no bootstrap, unfreeze, enroll, script import, RADIUS or CoA packet. The fleet view is read-only (FR-38, FR-39).
- Initiating refunds in Syntropy (done in the Paystack dashboard; FR-63 records them).
- An in-house ticket system (FR-74 integrates an external desk).

## 3. Success metrics

| Metric | Target | How measured |
| :--- | :--- | :--- |
| P0 FRs passing acceptance tests | 100% before launch | CI (`api`, `admin` jobs) and §12 |
| Superadmins with MFA enrolled (recommended, optional) | Tracked; goal 100% of superadmins | MFA status in `GET /v1/platform/admins` |
| Platform write actions with an audit row | 100% | Test per write route; SQL check |
| Time to find why a tenant cannot sell (status, subscription, router) | < 2 minutes, no SQL | Operator walkthrough at rollout |
| Time to suspend an abuse case | < 1 minute | Walkthrough |
| Console P95 page data load | < 1 s for lists up to 1,000 rows | NFR-P1 |
| Production incidents caused by a console release | 0 | Post-release review |

Operational SLOs beyond these remain Q6.

---

## 4. Who uses which app

This portal has one user: a platform owner. The account flag is `users.is_platform_admin`. The other people below are listed so it is obvious they belong on the organization app, not here.

| Person | App | Sign-in | What the token is |
| :--- | :--- | :--- | :--- |
| Platform owner | This portal | Email and password, and `users.is_platform_admin` | `typ=member`, `plat=true`. Issued only for this origin. |
| Organization member | `syntropy.com.ng` | Email and password, then one membership | `typ=member`, role `owner`, `admin`, `cashier`, or `viewer`, `plat=false` |
| Sales agent | `syntropy.com.ng/agent` | Phone and PIN | `typ=agent`. No refresh. Not this console. |
| Customer | Captive portal account | Phone and password for that company | Cookie. Not a user row. Not this console. |
| Guest | Captive portal | None | No token. |

Owner and admin are the only writers inside a company. Cashier and viewer are read-only. That rule is enforced by the API. This console does not reimplement it and does not show those roles as things the operator can grant inside a company.

One email is one person in the whole database. A second company is a second membership, reached from the organization app. The console does not create a second account for the same email.

A person who is both a platform administrator and a company owner uses two sign-ins. The platform token stays on `admin.syntropy.com.ng`. The company token stays on `syntropy.com.ng`. The platform token is not a way to sell, enroll a router, or change that company's packages.

### 4.1 Permissions model

There are two independent axes. The platform flag `users.is_platform_admin` is global. The membership role (`owner`, `admin`, `cashier`, `viewer`) is per organization. Neither one implies the other.

| Capability | Platform admin (`plat=true`) | Support token (`sup=true`, viewer) | Org owner/admin | Org cashier/viewer |
| :--- | :--- | :--- | :--- | :--- |
| List and read every organization and subscription | Yes | No | No | No |
| Suspend, restore, delete, export an org | Yes, except that the protected org cannot be suspended, deleted or exported | No (403) | No | No |
| Read one org's profile, sites and routers | Through a support session only | Yes, read-only, 15 min | Own org | Own org |
| Write tenant data (sites, routers, packages, vouchers) | No (tenant routes reject `plat`) | No | Own org | No |
| Mint or void activation codes | Yes | No | No | No |
| Grant or revoke the platform flag | Yes (the last admin cannot be removed) | No | No | No |
| Start platform checkout | No | No | Owner, when platform billing is enabled | No |

Enforcement sits in four layers. The API middleware (Authenticate → member → `RequirePlatformAdmin` → `RequireLivePlatformAdmin`) is the first. The platform GUC is set only on `/v1/platform/*`. The database definers check that GUC. The protected-org guard runs in the handler, the service and the database. The console's hidden buttons are convenience only.

**Live re-check (SEC-1):** every platform request re-reads `is_platform_admin` and `status = 'active'` from the database. If that lookup fails, the request is refused with 503 `PLATFORM_CHECK_FAILED` (fail closed). Revocation therefore takes effect at once, not at token expiry.

**Assumption:** the protected org ID `506a3ec4-2337-492c-9897-8a0d213bace8` is hard-coded in the API and the database definers. Protecting a second org needs a code and migration change (Q4).

---


### 4.2 Personas and platform roles (v2)

| Persona | Role | Phase | Can | Cannot |
| :--- | :--- | :--- | :--- | :--- |
| Platform superadmin | `superadmin` | 1 | Everything in this PRD, including grant/revoke, limits, lifecycle writes, export, MFA reset of others | Write tenant data; operate routers; act on the protected org's suspend/delete/export |
| Support agent | `support` | 1 | Read directory, org, fleet, usage, audit, health, users; open read-only support sessions; add notes (FR-68) | Any lifecycle, billing, limit, user-lock, grant or export action (403 `PLATFORM_ROLE_FORBIDDEN`) |
| Billing admin | `billing_admin` | 2 | Plans, subscriptions, invoices, revenue (FR-59 to FR-65) | Lifecycle, users, grants |

Roles are stored on the platform-admin record (new column, migration 000066+) and carried in the token. The live re-check (SEC-1) re-reads the role on every request, so a role change applies at once. Today the code has one flag only: `users.is_platform_admin`, checked by `RequirePlatformAdmin` and `RequireLivePlatformAdmin` in `services/api/internal/platform/middleware/auth.go`. **Decided (owner, 2026-11-04, Q13):** superadmin + read-only support in Phase 1; billing admin in Phase 2.

---

## 5. Scope by phase

| Phase | Priority | Contents | FRs | Flags | Estimate |
| :--- | :--- | :--- | :--- | :--- | :--- |
| Done (v1) | – | Sign-in, setup, directory, suspend/restore/delete, support, subscription/plan reads, activation codes, grant/revoke | FR-1 to FR-36 | none | Built |
| Phase 1 | P0 | Dashboard, fleet, usage and limits, create (email invite + plan)/edit/transfer org, trial extend/comp, audit viewer, optional MFA, admin list, roles, health, user search/lock/reset, export button, delete confirmation, seed URL, Resend email, soft delete/restore/purge | FR-37 to FR-58, FR-66, FR-72, FR-76 (25) | none; signup and billing stay off | 4 to 5 weeks |
| Phase 2 | P1 | Plans CRUD, plan change/cancel, invoices, payments, refunds, dunning, revenue, feature flags, notes, wider support, data metering, billing role | FR-59 to FR-65, FR-67 to FR-71 (12) | billing items behind `SYNTROPY_PLATFORM_BILLING`; enabled only after Phase 1 is live and stable | 3 weeks |
| Phase 3 | P2 | Announcements, ticket integration, alerting and charts | FR-73 to FR-75 (3) | none | about 2 weeks |

Estimates are for one developer, on a review branch, and exclude production rollout.

### 5.1 Information architecture (v2)

| Path | Screen | Roles | Phase |
| :--- | :--- | :--- | :--- |
| `/` | Dashboard + organization directory | all | 1 (directory v1) |
| `/orgs/new` | Create organization | superadmin | 1 |
| `/orgs/:id` | Organization: profile, usage/limits, actions, support, audit, notes, billing tabs | all (actions by role) | v1 + 1/2 |
| `/orgs/:id/subscription` | Subscription | all | v1 |
| `/fleet`, `/fleet/:id` | Cross-tenant routers | all | 1 |
| `/users`, `/users/:id` | Cross-tenant users | all (writes superadmin) | 1 |
| `/audit` | Audit log | all | 1 |
| `/health` | System health | all | 1 |
| `/admins` | Platform administrators | all (writes superadmin) | v1 + 1 |
| `/account/mfa` | Optional MFA enrolment, recovery codes | self | 1 |
| `/plans` | Plans | all (writes superadmin/billing) | v1 + 2 |
| `/activation-codes` | Activation codes | superadmin | v1 |
| `/billing/invoices`, `/billing/payments`, `/revenue` | Billing | superadmin, billing_admin | 2 |
| `/flags` | Feature flags | superadmin | 2 |
| `/announcements` | Announcements | superadmin | 3 |
| `/setup` | First password (public, one-time token) | anyone with token | v1 |

Unknown paths show that the page is not part of the console (`apps/admin/src/routes/match.ts`).

---

## 6. Current state (code at `fix/deploy-readiness`)

### 6.1 Where things live

- Console: `apps/admin/src/routes/*.tsx` (directory, org, subscription, plans, activation, admins, setup, console, nav), `apps/admin/src/api/*.ts` (session, plat, guard, platform, client), `apps/admin/nginx.conf` (CSP, `X-Frame-Options: DENY`), `apps/admin/Dockerfile`.
- Platform routes: `services/api/cmd/api/main.go` (platform group behind `Authenticate` → `RequireTyp("member")` → `RequirePlatformAdmin` → `RequireLivePlatformAdmin`), handlers in `services/api/internal/platformadmin/` and `services/api/internal/activation/`.
- Platform billing (unmounted unless `SYNTROPY_PLATFORM_BILLING=1`, `services/api/internal/platform/config/config.go`): `services/api/internal/platformbilling/` (webhook `/v1/webhooks/platform/paystack`, `platform_invoices`, trial→past_due sweep, refund status mapping), migrations `000061`, `000062`.
- Audit writes: `platform.support_enter/exit` (`platformadmin/orgs.go`), org status and export events and `platform.admin_grant/revoke` (migration `000059_platform_org_exports`), activation mint/void (`activation/service.go`). Org-scoped reader only: `GET /v1/orgs/me/audit-logs`.
- Health: `/healthz`, `/readyz`, `/metrics` (outbox snapshot) in `services/api/internal/health`.

### 6.2 Capability status

Updated 2026-11-04 after the Phase 1 build on `fix/deploy-readiness` (local commits, not deployed).

| Capability | Today | Status | Gap → FR |
| :--- | :--- | :--- | :--- |
| Sign-in, refresh, plat check, logout | `api/session.ts`, `api/plat.ts` | Done | – (FR-1 to FR-6) |
| Setup page | `routes/setup.tsx` (prefills `?t=`), `POST /v1/platform/admin/setup` | Done | seed logs `<admin origin>/setup?t=`, refuses unknown emails, audits `platform.admin_seed` (FR-58) |
| Directory + KPIs | `routes/directory.tsx`, `routes/dashboard.tsx`, `GET /v1/platform/orgs`, `/stats` | Done | FR-37 done; purge countdown shown |
| Suspend / restore | `routes/org.tsx`, `/platform/orgs/{id}/suspend\|restore` | Done | restore refuses deleted orgs (use undelete) |
| Delete | `routes/org.tsx`, typed `delete` + name | Done | FR-57; soft delete, 30-day `/undelete` (410 `ORG_PURGED` after purge) FR-72; worker purge FR-76 (`internal/orgpurge`, migration 000071) |
| Export | `POST /platform/orgs/{id}/export`, `GET …/exports/{exportId}`, "Export data" button | Done | FR-56 (download once, nothing kept in the browser) |
| Protected org | `api/guard.ts`, API 409 `LIVE_ORG_PROTECTED`, purge skips it | Done | – |
| Read-only support | `routes/org.tsx`, `api/platform.ts`, `auth/support_token_test.go` | Done | wider views → FR-69 |
| Subscription | `routes/subscription.tsx`, trial extend / comp | Done (read + FR-45) | change/cancel → FR-60 |
| Plans read | `routes/plans.tsx`, `GET /v1/platform/plans` | Done (read) | CRUD → FR-59 |
| Activation codes | `routes/activation.tsx`, `/v1/activation/codes` | Done | – |
| Platform admins | `routes/admins.tsx`, list with role + MFA status, grant/revoke | Done | FR-50, FR-51 |
| Fleet across tenants | `routes/fleet.tsx`, `GET /v1/platform/routers[/{id}]` | Done | FR-38, FR-39 |
| Usage and limits | `routes/usage.tsx`, `GET …/usage`, `PUT/DELETE …/limits` | Done (display) | FR-40 (at/over-limit flags), FR-41; **caps are not enforced** on site/router create (decision, Phase 1); FR-70 later |
| Create / edit / owner transfer | `routes/lifecycle.tsx`, `POST /platform/orgs`, `PATCH …`, `POST …/owner`, `GET …/members` (picker) | Done | FR-42 to FR-44 |
| Audit viewer | `routes/audit.tsx`, `GET /v1/platform/audit-logs` | Done | FR-46, FR-47 |
| MFA | `routes/mfa.tsx`, `/v1/platform/mfa*`, TOTP on login (`totp_code`) | Done (optional) | FR-48, FR-49 |
| System health | `routes/health.tsx`, `GET /v1/platform/health` (heartbeat rows, migration version) | Done | FR-52 |
| User management across tenants | `routes/users.tsx`, `routes/user-actions.tsx`, search (audited), lock/unlock, reset link, revoke sessions | Done | FR-53 to FR-55; `last_login_at` written on login |
| Invoices / payments / refunds / dunning | backend in `platformbilling` (flag-gated), no UI | Partial | FR-61 to FR-64 (Phase 2) |
| Revenue (MRR/ARR) | none | Missing | FR-65 (Phase 2) |
| Email | `internal/platformmail` (Resend, worker, retries, idempotency), `GET /v1/platform/emails` | Done | FR-66; sending domain / from-address still TBD |
| Feature flags per tenant | global env flags only | Missing | FR-67 (Phase 2) |
| Notes / tickets | none | Missing | FR-68, FR-74 |
| Announcements | device push only (`internal/push`) | Missing | FR-73 |
| GDPR / deletion | org-side erase/export routes, `internal/retention`, platform soft delete + purge | Done (Phase 1) | purge keeps audit and immutable money records, scrubs PII |
| Tests | admin node tests; Go tests for every Phase 1 FR in `platformadmin`, `auth`, `platformmail`, `middleware` | Done (Phase 1) | §12 |
| Admin lint | `apps/admin/eslint.config.js`, `npm run lint`, CI step | Done | NFR-O4 |

---

## 6A. Journeys (v1, unchanged)



Each journey is a user story: *As a platform owner, I want …, so that …*. Its acceptance criteria are the **Acceptance** lists in the matching part of §7: 6.1 → §7.2, 6.2 → §7.1 and §7.3, 6.3 → §7.4, 6.4 → §7.6, 6.5 → §7.5, 6.6 → §7.8, 6.7 → §7.9.

### 6A.1 First sign-in

The deployment creates the platform administrator without a usable password and logs a one-time setup URL. That URL currently points at the web app (`<SYNTROPY_PUBLIC_APP_BASE>/setup-admin?t=…`), not at this console. The console's `/setup` accepts the same token pasted by hand. Which page is canonical is open question Q1. The operator opens the setup page, enters the token, and chooses a password of at least 10 characters. The token dies. The page does not create an organization. **Note:** the seed itself (not the page) creates a new organization named by `SYNTROPY_PLATFORM_ADMIN_ORG` when the seed email has no account yet. Seed with an existing operator's email to avoid this (Q2). The operator then signs in with email and password.

### 6A.2 See the companies

After sign-in the directory loads. Each row is a company name, its abuse status, and its subscription status. The operator opens one company. The detail page shows the same two facts and the actions that match them.

### 6A.3 Shut a company for abuse

The operator types the company name exactly and suspends it. The company's status becomes `suspended`. Members cannot keep operating. This is not the button for an unpaid invoice. Restore asks for the same name confirmation. Delete asks for the name and a second confirmation. The live production organization has none of these actions.

### 6A.4 Read why a company cannot sell

The operator opens the subscription. The page shows status, billing source, trial end, past-due deadline, and the amount in kobo. It does not take a card and it does not change the status. If the status is `past_due` or `suspended` for non-payment, the company's owner fixes that on `syntropy.com.ng` settings. The operator can see that the owner still has a path to pay.

### 6A.5 Look at a company's network without joining it

The operator opens a read-only support session. The console shows the company name, status, sites, and routers. The platform sign-in stays in place. Ending the session, or leaving the page, drops the support token. That token cannot suspend, export, mint a code, or invite a member.

### 6A.6 Invite the next company

The operator mints one or more activation codes, with an optional note and an expiry. The full code is on screen once. The list after that shows a hint, the note, the status, the expiry, and who redeemed it. An unused code can be voided. A redeemed or voided code cannot.

### 6A.7 Add another platform owner

The platform owner grants the platform flag to an existing active member by email. That person then signs in on this host and receives `plat`. Revoke removes the flag, and the revoked person's next platform request is refused. The last platform owner cannot be removed. Granting the flag does not make that person an owner inside a company, and a company owner role does not grant this portal.

---


---

## 7. Functional requirements

FR-1 to FR-36 are the v1 requirements, kept with their numbers and text. Status per FR is in §6.2. New requirements start at FR-37 (§7.10 onward).

The API is the authority. Hiding a button is not the control. Every acceptance check below is true when the handler agrees, not only when the screen looks right.

### 7.1 Sign-in and session

**FR-1.** The sign-in form sends the email trimmed and lowercased, and the password, to `POST /v1/auth/login` with `credentials: 'include'` and `X-Syntropy-Client: admin`.

**FR-2.** The access token lives in a module variable. The console does not write it to `localStorage` or `sessionStorage`. It does not read `refresh_token` from the JSON body.

**FR-3.** On load, the console calls `POST /v1/auth/refresh` with an empty body, the same credentials, and the same header. Failure shows the sign-in form.

**FR-4.** A token whose `plat` claim is missing or false is refused. The copy says this sign-in is for an organization, and that this portal is only for a platform owner. The console does not open an organization home. The token is dropped.

**FR-5.** Sign-out clears the memory token and posts `POST /v1/auth/logout` with the same credentials and header.

**FR-6.** The console never calls `POST /v1/auth/switch-org`.

Acceptance:

- An owner of one company, with `plat` absent, sees the refusal and the directory is not requested.
- Reloading the page restores the session from the cookie when the cookie is valid, and shows sign-in when it is not.
- The access token is not present in web storage after sign-in, refusal, or sign-out.

### 7.2 Setup

**FR-7.** `/setup` is public. It posts the token and the new password to `POST /v1/platform/admin/setup`. The password is at least 10 characters.

**FR-8.** Success tells the operator the link is dead and offers sign-in. A wrong, expired, or used token is one error. The page does not reveal which.

Acceptance:

- A used token cannot set a second password.
- Setup does not sign the operator in and does not create a company.

### 7.3 Organization directory

**FR-9.** `/` calls `GET /v1/platform/orgs` after a platform sign-in. Each row shows name, organization status, and subscription status. The name links to `/orgs/:id`.

**FR-10.** The directory returns id, name, status, created time, and subscription status. It does not return secrets, Paystack keys, RADIUS secrets, or member passwords.

**FR-11.** Empty, loading, and error states are explicit. A 401 or 403 returns the operator to the refusal. Any other failure is an alert and does not pretend the directory is empty unless the API returned an empty list.

Acceptance:

- Two companies appear as two rows. One company's subscription status is not shown as the other's.
- A response that omits subscription status renders "none", not a crash.

### 7.4 Organization actions

**FR-12.** `/orgs/:id` loads that organization. It shows the abuse status and the subscription status, and it links to the subscription page.

**FR-13.** Suspend and restore require the operator to type the company name. The body is `{ "confirm_name": "<name>" }`. The API rejects a mismatch.

**FR-14.** Delete requires the company name and a second confirmation. The body adds `"confirm": "delete"`. Delete sets organization status to `deleted`.

**FR-15.** Export asks the API to prepare an export and then downloads that file once. The console does not keep the file in component state after the download starts. The server deletes the export after the download.

**FR-16.** The live production organization `506a3ec4-2337-492c-9897-8a0d213bace8` cannot be suspended, deleted, or exported. The console does not show those controls. The API still refuses them if a client sends the call.

**FR-17.** Restore remains available when a protected organization's status is not `active`, so an operator can undo a suspension if one were ever recorded. Suspend, delete, and export stay hidden.

Acceptance:

- Suspend with the wrong name does not change status.
- Delete without `confirm=delete` does not change status.
- Export of the live organization returns 409 `LIVE_ORG_PROTECTED` and no file is saved.
- After a successful suspend, the directory shows `suspended` for that company only.

### 7.5 Support session

**FR-18.** "Open read-only support" calls `POST /v1/platform/orgs/{id}/support-session` with the platform token. The returned access token has `role=viewer`, `typ=member`, `plat=false`, `sup=true`, a 15-minute expiry, and no refresh token.

**FR-19.** The console stores that token beside the platform token. It does not replace the platform token.

**FR-20.** The support token is used only for `GET /v1/orgs/me`, `GET /v1/sites`, and `GET /v1/routers`. The screen shows the company name, status, site names, and router names with status.

**FR-21.** If the organization id in `GET /v1/orgs/me` is not the id the operator opened, the console stops and does not render the other company's rows.

**FR-22.** End support, and leaving the organization page, calls `POST /v1/platform/orgs/{id}/support-session/end` with the platform token and then drops the support token.

**FR-23.** The support view cannot suspend, delete, export, mint an activation code, invite a member, or open another support session.

Acceptance:

- A support token sent to `POST /v1/platform/orgs/{id}/suspend` receives 403.
- After end, a later support read is refused until the operator opens a new session.
- The platform token still works for the directory after the support token is dropped.

### 7.6 Subscriptions

**FR-24.** `/orgs/:id/subscription` is a read. It shows status, billing source, trial end, past-due deadline, and amount in integer kobo. Missing times and a missing amount render as an em dash.

**FR-25.** The page states that non-payment is the subscription status and that abuse suspend stays on the organization. It has no checkout button and no control that writes `org_subscriptions`.

**FR-26.** The company's owner starts checkout on `syntropy.com.ng`, for the company on their own token only. The console does not collect a card and does not display Syntropy's Paystack secret.

Subscription states the operator must be able to read:

| Status | Meaning on this screen | What the company can still do |
| :--- | :--- | :--- |
| `pending` | Not yet in a trial | Cannot operate. The organization is pending too. |
| `trialing` | Trial clock is running. Default 14 days. | Can sign in, enroll, and sell inside the plan caps. |
| `active` | Paid, or `billing_source` is `operator` | Can operate inside the caps. Operator companies do not expire. |
| `past_due` | Renewal failed, or the trial ended unpaid. Default grace is 7 days. | Can sign in and sell. Cannot add a site or a router. |
| `suspended` | Grace ended, or the Paystack subscription was disabled | Owner can open billing only. Cannot enroll or sell. |

Abuse suspend is `organizations.status = suspended`. It is stricter: the company cannot sign in at all, including to billing. A paid subscription does not override it.

Amounts are bigint kobo. The console does not convert them to a naira decimal. Currency for the plan is NGN.

Acceptance:

- An `operator` company still shows `active` after its trial date would have passed.
- A `past_due` company and a `suspended` organization are not labeled the same.
- The subscription page issues no `POST` except the authenticated read's session refresh.

### 7.7 Plans

**FR-27.** `/plans` lists platform plans. v1 is one monthly plan. Each card shows the code, interval, amount in kobo, currency, site cap, router cap, and whether it is active.

**FR-28.** The list is read-only. There is no create, edit, or price change. An empty list says that no monthly plan is stored.

**FR-29.** v1 caps are 1 site and 2 routers on the monthly plan. The console displays the caps the API returns. It does not hard-code a second plan.

Acceptance:

- A platform administrator cannot change `amount_kobo` from this screen.
- A 401 or 403 on the plan list returns the refusal, not an empty plan list.

### 7.8 Activation codes

**FR-30.** `/activation-codes` lists the latest codes. Each row shows the hint, note, status, expiry, and the redeemed company and email when present. The full code is never in the list.

**FR-31.** Mint accepts a count from 1 to 50, an expiry from 1 to 365 days, and a note of at most 200 characters. The response shows each full code once, with its expiry. Leaving the page is allowed to drop that list. The API will not show the full code again.

**FR-32.** Void is offered only for a `pending` code. Voiding a redeemed or already voided code fails and the row stays.

**FR-33.** This page is not in the organization sidebar on `syntropy.com.ng`. A cashier who still opens the old URL gets 403.

Acceptance:

- After mint, a reload shows the hint and not the full code.
- The organization app's navigation has no activation-codes link.

### 7.9 Platform administrators

**FR-34.** `/admins` shows the signed-in administrator from the token (`sub` and email) and any administrator granted in this session.

**FR-35.** Grant takes an email, trimmed and lowercased, and calls the platform grant route. The email must already be an active member. The console does not create a user and does not set a password.

**FR-36.** Revoke calls the platform revoke route. The API rejects removal of the last platform administrator. The console shows that error.

Acceptance:

- Granting an unknown email fails with the API message and adds no row.
- Revoking the last administrator leaves the flag set.
- After revoke, the revoked administrator's still-valid access token gets 403 on `GET /v1/platform/orgs`.

**Known limitation:** the API has no `GET /v1/platform/admins` list, so `/admins` cannot show every administrator. Whether to add one is open question Q5.

---


### 7.10 New requirements, Phase 1 (P0, launch)

**FR-37. Platform dashboard KPIs** · P0 · Dashboard

`/` gains a dashboard above the directory: orgs by status, subscriptions by status, routers online/offline/`apply_failed`, vouchers sold (24h/30d), active sessions, platform alerts from FR-52.

- *Acceptance:* Given a platform admin is signed in, when they open `/`, then each KPI shows a number from one API call, with the time it was computed; an API error shows an alert, never a zero.
- *API:* `GET /v1/platform/stats`
- *Audit:* none (read)
- *Role:* superadmin, support

**FR-38. Cross-tenant fleet list** · P0 · Fleet

`/fleet` lists every router across orgs: org, router name, NAS identifier, WireGuard address, online/offline, last seen, bootstrap/apply status, RouterOS version. Filters: org, status, `apply_failed`, offline > 1h. Paginated, server-side.

- *Acceptance:* Given routers exist in two orgs, when the admin filters by `apply_failed`, then only matching routers from both orgs are listed; no router secret, admin password, WireGuard private key or RADIUS secret is in the response.
- *API:* `GET /v1/platform/routers?status=&org_id=&cursor=`
- *Audit:* none (read)
- *Role:* superadmin, support

**FR-39. Router detail (read-only)** · P0 · Fleet

`/fleet/:id` shows status history, last telemetry, bootstrap artifacts metadata and the last config job result. No write controls: bootstrap, unfreeze, enroll and script import stay in the org app and stay frozen for frozen routers.

- *Acceptance:* Given router `bbccb1b3-ad51-463b-a6bc-3fec691eb21b` is frozen, when the admin opens it, then the page shows `BOOTSTRAP_FROZEN` and offers no action; the API has no platform route that bootstraps or unfreezes.
- *API:* `GET /v1/platform/routers/{routerId}`
- *Audit:* none (read)
- *Role:* superadmin, support

**FR-40. Org usage vs limits** · P0 · Usage & limits

`/orgs/:id` shows counts: sites, routers, vouchers (total/30d), active sessions, members, against the plan caps (or override).

- *Acceptance:* Given an org on the 1-site/2-router plan has 2 routers, when the admin opens the org, then routers shows `2 / 2` flagged at limit.
- *API:* `GET /v1/platform/orgs/{orgId}/usage`
- *Audit:* none (read)
- *Role:* superadmin, support

**FR-41. Per-org limit override** · P0 · Usage & limits

A superadmin can set an override for site and router caps with a reason and optional expiry. The API's existing cap enforcement reads override first, then plan.

- *Acceptance:* Given an org at its router cap, when a superadmin sets routers=3 with a reason, then the org can add a third router; clearing the override restores the plan cap; existing routers are never removed.
- *API:* `PUT/DELETE /v1/platform/orgs/{orgId}/limits`
- *Audit:* `platform.org_limits_set`, `platform.org_limits_clear` (old, new, reason)
- *Role:* superadmin

**FR-42. Create an org manually** · P0 · Tenant lifecycle

Decided (Q15): a superadmin creates an org with name, owner email and a plan picked from the stored plans. No activation code is needed and public signup is not used. If the email has an account it gets an owner membership; otherwise the owner is invited by email (FR-66, Resend) with a one-time setup link (72h). The subscription row is created on the chosen plan with `billing_source=operator` while billing is off.

- *Acceptance:* Given `SYNTROPY_ALLOW_SIGNUP` is 0 and billing is unset, when a superadmin creates org "Acme" for a new email and picks the monthly plan, then the org exists with status `active` on that plan, exactly one invite email is queued, no activation code is consumed, and `/v1/onboarding/organizations` remains unmounted.
- *API:* `POST /v1/platform/orgs` (body: name, owner_email, plan_id)
- *Audit:* `platform.org_create` (org, plan, owner email hash), `platform.owner_invite_sent`
- *Role:* superadmin

**FR-43. Edit org profile** · P0 · Tenant lifecycle

Edit display name, contact email/phone, internal reference. Not slug-changing fields that routers depend on (NAS identifiers, router slugs).

- *Acceptance:* Given an org, when a superadmin renames it, then the name changes in the directory and the org app; audit shows old and new.
- *API:* `PATCH /v1/platform/orgs/{orgId}`
- *Audit:* `platform.org_update` (field, old, new)
- *Role:* superadmin

**FR-44. Transfer ownership** · P0 · Tenant lifecycle

Move the `owner` role to another active member of the same org; the previous owner becomes `admin`. Name confirmation required. Refused for the protected org unless the protected-org owner list is confirmed (Q4).

- *Acceptance:* Given an org with owner A and admin B, when the superadmin transfers to B and types the org name, then B is owner, A is admin, both see it at next refresh; at least one owner always exists.
- *API:* `POST /v1/platform/orgs/{orgId}/owner`
- *Audit:* `platform.org_owner_transfer` (from, to)
- *Role:* superadmin

**FR-45. Extend trial / comp** · P0 · Subscriptions

Without billing on, a superadmin can extend `trial_ends_at` or set the org as complimentary (`billing_source=operator`, status `active`) with a reason and end date. No Paystack call.

- *Acceptance:* Given `SYNTROPY_PLATFORM_BILLING` unset and an org trialing, when the superadmin extends the trial by 30 days, then `trial_ends_at` moves by 30 days, the sweep does not move it to `past_due` early, no request leaves to Paystack.
- *API:* `POST /v1/platform/orgs/{orgId}/subscription/extend`, `.../comp`
- *Audit:* `platform.subscription_extend`, `platform.subscription_comp` (old, new, reason)
- *Role:* superadmin

**FR-46. Platform audit log viewer** · P0 · Audit

`/audit` lists audit rows across orgs with filters: actor, org, action prefix (`platform.*`), date range. Read-only; rows cannot be edited or deleted from any role (append-only). Viewing is itself not audited per row but export of the log is.

- *Acceptance:* Given platform actions happened yesterday, when the admin filters `platform.org_suspend`, then the matching rows show actor email, org, time, metadata; there is no edit or delete control.
- *API:* `GET /v1/platform/audit-logs?actor=&org_id=&action=&from=&to=&cursor=`
- *Audit:* `platform.audit_export` when exported
- *Role:* superadmin, support (support: no export)

**FR-47. Per-org audit tab** · P0 · Audit

`/orgs/:id` has an Audit tab using the same endpoint filtered by org.

- *Acceptance:* Given an org with member actions, when the admin opens the tab, then both org and platform actions on that org are listed.
- *API:* `GET /v1/platform/audit-logs?org_id=`
- *Audit:* none
- *Role:* superadmin, support

**FR-48. Optional TOTP enrolment** · P0 · Security

Decided (Q9): MFA is optional. Any platform admin may enrol a TOTP authenticator (RFC 6238, 30s, 6 digits) from `/account/mfa` and gets 10 single-use recovery codes. It is recommended for superadmins: the console shows a persistent recommendation banner to a superadmin without MFA. The TOTP secret is KMS-encrypted at rest; recovery codes are stored hashed and shown once. An admin can disable their own MFA after entering a valid code.

- *Acceptance:* Given a superadmin without MFA signs in, when they open the console, then they are signed in normally, see the recommendation banner, and can enrol; after enrolment the recovery codes are shown once.
- *API:* `POST /v1/platform/mfa/enroll`, `POST /v1/platform/mfa/verify`
- *Audit:* `platform.mfa_enroll`, `platform.mfa_disable`, `platform.mfa_recovery_regenerate`
- *Role:* all platform roles (self)

**FR-49. MFA challenge for enrolled admins** · P0 · Security

For an admin who has enrolled, login returns an MFA challenge instead of a `plat=true` token until a TOTP or recovery code is verified. Admins without MFA sign in with password only. Rate-limited (5 failures → 15 min lock). A superadmin can reset another admin's MFA (not their own).

- *Acceptance:* Given an enrolled admin with the right password, when they submit a wrong code 5 times, then sign-in is locked for 15 minutes and the attempt is audited.
- *API:* `POST /v1/auth/login` → `mfa_required`; `POST /v1/auth/mfa`; `POST /v1/platform/admins/{userId}/mfa/reset`
- *Audit:* `platform.mfa_failed`, `platform.mfa_lockout`, `platform.mfa_reset`
- *Role:* all; reset: superadmin

**FR-50. List platform admins (Q5 decided: yes)** · P0 · Admins & RBAC

`/admins` lists every platform admin: email, role, MFA status (enrolled / not enrolled, flagged for superadmins without MFA), last sign-in, status.

- *Acceptance:* Given three admins exist, when any admin opens `/admins`, then all three are listed with their MFA status; revoke for the last superadmin is disabled and refused by the API.
- *API:* `GET /v1/platform/admins`
- *Audit:* none (read)
- *Role:* superadmin, support (read)

**FR-51. Roles: superadmin and read-only support (Q13 decided)** · P0 · Admins & RBAC

The platform flag gains a role: `superadmin` (all FRs) or `support` (read-only: directory, org, fleet, usage, audit view, support sessions; no suspend/delete/export/mint/grant/limits/billing writes). Role is in the token claim and re-checked live (SEC-1). Grant (FR-35) takes a role.

- *Acceptance:* Given a support admin, when they call `POST /v1/platform/orgs/{id}/suspend`, then 403 `PLATFORM_ROLE_FORBIDDEN`, audited; the button is not shown.
- *API:* `POST /v1/platform/admins` (body: email, role), `PATCH /v1/platform/admins/{userId}`
- *Audit:* `platform.admin_grant`, `platform.admin_role_change`, `platform.role_denied`
- *Role:* superadmin

**FR-52. System health page** · P0 · System health

`/health` shows the last reported status of api, worker, outbox queue depth/age, RADIUS (auth/acct last success), WireGuard (peer count, latest handshake age), DB, and migration version. Components report periodically to the DB (heartbeat table); the page and API read those rows and never make live calls to RADIUS, routers or the tunnel. A component not reporting within 2× its interval is shown `stale`.

- *Acceptance:* Given the worker stopped 10 minutes ago, when the admin opens `/health`, then worker is `stale` with its last heartbeat time; no RADIUS or CoA packet is sent by the request.
- *API:* `GET /v1/platform/health`
- *Audit:* none (read)
- *Role:* superadmin, support

**FR-53. Cross-tenant user search** · P0 · Users

Search users by email or name prefix; show memberships (org, role), status, last sign-in, platform flag. No password hashes.

- *Acceptance:* Given a user in two orgs, when the admin searches their email, then one row with two memberships.
- *API:* `GET /v1/platform/users?q=&cursor=`, `GET /v1/platform/users/{userId}`
- *Audit:* `platform.user_search` (query hash)
- *Role:* superadmin, support

**FR-54. Lock / unlock a user** · P0 · Users

Locking sets `status=disabled` and revokes refresh tokens; unlock restores. Reason required. Cannot lock yourself or the last superadmin.

- *Acceptance:* Given an active user, when a superadmin locks them, then their next refresh fails, their access token is refused on the next request (live check), audit records the reason.
- *API:* `POST /v1/platform/users/{userId}/lock`, `.../unlock`
- *Audit:* `platform.user_lock`, `platform.user_unlock`
- *Role:* superadmin

**FR-55. Password reset link and revoke sessions** · P0 · Users

Generate a one-time reset link (24h, shown once / emailed after FR-66) and revoke all sessions. The admin never sees or sets the password.

- *Acceptance:* Given a user who forgot their password, when a superadmin issues a reset link, then a single-use link is shown once; the old password still works until reset; using it twice fails.
- *API:* `POST /v1/platform/users/{userId}/password-reset`, `POST /v1/platform/users/{userId}/sessions/revoke`
- *Audit:* `platform.user_password_reset_issued`, `platform.user_sessions_revoke`
- *Role:* superadmin

**FR-56. Export button (completes FR-15)** · P0 · Data export

Org page shows Export for non-protected orgs; it calls the existing export route and downloads once. Currently missing in `apps/admin/src/routes/org.tsx`.

- *Acceptance:* Given a non-protected org, when the superadmin exports, then one file downloads; a second download returns an error; nothing is kept in component state.
- *API:* existing `POST /v1/platform/orgs/{orgId}/export`, `GET .../exports/{exportId}`
- *Audit:* existing `platform.org_export_*`
- *Role:* superadmin

**FR-57. Delete second confirmation (completes FR-14)** · P0 · Tenant lifecycle

Delete requires a separate field where the operator types `delete`; `confirm:"delete"` is sent only from that field. Today `apps/admin/src/api/platform.ts:112` adds it automatically.

- *Acceptance:* Given the name typed but not `delete`, when the superadmin presses Delete, then no request is sent; the status is unchanged.
- *API:* existing `POST /v1/platform/orgs/{orgId}/delete`
- *Audit:* existing `platform.org_delete`
- *Role:* superadmin

**FR-58. Seed logs the console setup URL (Q1/Q2 decided)** · P0 · Setup

The console `/setup` is the canonical setup page. The seed logs `https://admin.syntropy.com.ng/setup?t=…` and refuses an email that has no account (no org is created by the seed).

- *Acceptance:* Given a fresh deploy, when the api seeds the first admin, then the logged URL is the console's; with an unknown email the seed fails with a clear error and no org or user is created.
- *API:* n/a (seed in `services/api/internal/seed`)
- *Audit:* `platform.admin_seed`
- *Role:* n/a

**FR-66. Platform email service (Resend)** · P0 · Notifications

Transactional email via Resend (Q12 decided; sending domain and from-address TBD) for owner invites (FR-42), reset links (FR-55), and later dunning and announcements, sent from the worker via the outbox with retries. The Resend API key is a secret env value, never logged. Templates versioned; no secrets in emails beyond one-time links.

- *Acceptance:* Given an invite is created, when the worker processes the outbox, then exactly one email is sent; a provider failure retries with backoff.
- *API:* internal; `GET /v1/platform/emails?status=` for delivery log
- *Audit:* `platform.email_sent`, `platform.email_failed`
- *Role:* system

**FR-72. Soft delete, 30-day restore, purge (Q10 decided)** · P0 · Tenant lifecycle

Delete (FR-14) is a soft delete: status `deleted`, `deleted_at` set, sign-in and portal sales for the org refused, routers' RADIUS auth refused. A superadmin can restore within 30 days (name confirmation) back to the previous status. After 30 days a purge job running as `syntropy_worker` (in `internal/retention`) removes tenant data and keeps a tombstone row and the audit history. The directory shows days left before purge. The protected org can never be deleted, so it is never purged.

- *Acceptance:* Given an org deleted 10 days ago, when a superadmin restores it and types its name, then status returns to its pre-delete value and members can sign in again.
- *API:* `POST /v1/platform/orgs/{orgId}/undelete`; purge is a worker job, no route
- *Audit:* `platform.org_undelete`, `platform.org_purge_scheduled`, `platform.org_purge` (system actor)
- *Role:* superadmin; purge: system (`syntropy_worker`)

**FR-76. Purge safety** · P0 · Tenant lifecycle

The purge job only selects orgs with status `deleted` and `deleted_at` older than 30 days, never the protected org, processes one org per transaction, and is idempotent.

- *Acceptance:* Given an org deleted 31 days ago and one deleted 29 days ago, when the nightly purge runs, then only the first is purged; a rerun purges nothing more; restore of the purged org returns 410 `ORG_PURGED`.
- *API:* none
- *Audit:* `platform.org_purge`
- *Role:* system


### 7.11 New requirements, Phase 2 (P1, billing items behind `SYNTROPY_PLATFORM_BILLING`)

**FR-59. Plans CRUD** · P1 · Plans

Create, edit, archive plans: code, name, interval, `amount_kobo`, currency, site/router caps, active. Price changes create a new plan version; existing subscriptions keep their price until changed (FR-60). Behind `SYNTROPY_PLATFORM_BILLING` for activation in Paystack.

- *Acceptance:* Given billing off, when a superadmin creates a draft plan, then the plan is stored inactive; no Paystack plan is created until billing is on.
- *API:* `POST/PATCH /v1/platform/plans`, `POST /v1/platform/plans/{id}/archive`
- *Audit:* `platform.plan_create`, `platform.plan_update`, `platform.plan_archive`
- *Role:* superadmin (later billing admin)

**FR-60. Change plan / cancel** · P1 · Subscriptions

Change an org's plan (effective now or at period end) and cancel (at period end or immediately). With billing on, the change is mirrored to Paystack; with billing off only `operator` subscriptions can be changed.

- *Acceptance:* Given billing on and an org on plan A, when the admin changes to plan B at period end, then the subscription shows the scheduled change; Paystack is updated by the API, never by the browser.
- *API:* `POST /v1/platform/orgs/{orgId}/subscription/change`, `.../cancel`
- *Audit:* `platform.subscription_change`, `platform.subscription_cancel`
- *Role:* superadmin, billing admin

**FR-61. Invoices list** · P1 · Billing

`/billing/invoices` and the org's billing tab list `platform_invoices`: reference, amount kobo, status, dates. No raw webhook body, no card data.

- *Acceptance:* Given invoices exist, when the admin filters `failed`, then only failed invoices are listed.
- *API:* `GET /v1/platform/invoices?org_id=&status=`
- *Audit:* none
- *Role:* superadmin, billing admin

**FR-62. Payments and failed payments** · P1 · Billing

Failed and pending charges per org with retry count and next attempt; link to the org.

- *Acceptance:* Given a failed renewal, when the admin opens Failed payments, then the org is listed with its `past_due_until`.
- *API:* `GET /v1/platform/payments?status=failed`
- *Audit:* none
- *Role:* superadmin, billing admin

**FR-63. Refunds (record only)** · P1 · Billing

Refunds are issued in the Paystack dashboard; the webhook (`internal/platformbilling/service.go` `invoiceStatus` handles `refunded`/`reversed`) updates the invoice and the console shows it. The console does not initiate refunds in v2.

- *Acceptance:* Given a refund done in Paystack, when the webhook arrives, then the invoice shows `refunded` with time.
- *API:* read via FR-61
- *Audit:* `platform.invoice_refunded` (webhook)
- *Role:* superadmin, billing admin

**FR-64. Dunning** · P1 · Billing

On `past_due`, send reminders at day 0, 3, 7 (configurable) via FR-66 until `past_due_until`; then the existing sweep moves to `suspended` (subscription status, not abuse status).

- *Acceptance:* Given an org becomes past_due, when 3 days pass without payment, then the second reminder is sent once; the outbox records it.
- *API:* worker job; `GET /v1/platform/orgs/{orgId}/dunning`
- *Audit:* `platform.dunning_sent`
- *Role:* system

**FR-65. MRR / ARR / churn** · P1 · Revenue

`/revenue`: MRR, ARR, new, churned, net revenue by month, computed from active paid subscriptions in kobo (operator/comp excluded and shown separately).

- *Acceptance:* Given 3 paid orgs at ₦X, when the admin opens Revenue, then MRR = sum of monthly-normalised amounts; numbers match an SQL check in tests.
- *API:* `GET /v1/platform/revenue?from=&to=`
- *Audit:* none
- *Role:* superadmin, billing admin

**FR-67. Per-tenant feature flags** · P1 · Feature flags

A flag table with platform default and per-org override (boolean, with reason). The API reads flags through one cached helper. Global env flags (`SYNTROPY_ALLOW_SIGNUP`, `SYNTROPY_PLATFORM_BILLING`) are not overridable per org.

- *Acceptance:* Given flag `x` default off, when a superadmin enables it for one org, then only that org sees the feature; the change is audited.
- *API:* `GET /v1/platform/flags`, `PUT /v1/platform/orgs/{orgId}/flags/{key}`
- *Audit:* `platform.flag_set`
- *Role:* superadmin

**FR-68. Internal notes and tags** · P1 · Support

Notes (markdown, author, time) and tags on an org, visible only to platform admins. Not visible to the org.

- *Acceptance:* Given an org, when support adds a note, then the note shows on the org page with author; the org app cannot read it.
- *API:* `GET/POST /v1/platform/orgs/{orgId}/notes`, `PUT .../tags`
- *Audit:* `platform.note_add`
- *Role:* superadmin, support

**FR-69. Wider read-only support views** · P1 · Support

The support token may also read vouchers, sessions, packages and payments of that org (read-only, same 15-min token).

- *Acceptance:* Given an open support session, when support opens Sessions, then sessions of that org are shown; any write call with the support token is 403.
- *API:* support token on `GET /v1/vouchers`, `/v1/sessions`, `/v1/packages`, `/v1/payments/recent`
- *Audit:* existing `platform.support_enter/exit`
- *Role:* superadmin, support

**FR-70. Data metering and history** · P1 · Usage

Daily per-org snapshots: routers, vouchers sold, sessions, bytes in/out from `radacct`. 13 months retained.

- *Acceptance:* Given radacct rows exist, when the nightly job runs, then one snapshot per org per day; a chart shows 30/90 days.
- *API:* `GET /v1/platform/orgs/{orgId}/usage/history`
- *Audit:* none
- *Role:* superadmin, support

**FR-71. Billing admin role** · P1 · Admins & RBAC

Add `billing_admin`: billing reads/writes (FR-59..65) and read-only org directory.

- *Acceptance:* Given a billing admin, when they try to suspend an org, then 403.
- *API:* as FR-51
- *Audit:* as FR-51
- *Role:* superadmin


### 7.12 New requirements, Phase 3 (P2)

**FR-73. Announcements** · P2 · Notifications

Banner/in-app announcements to all orgs or selected orgs, with schedule and expiry; optional email via FR-66.

- *Acceptance:* Given an announcement for all orgs, when an org owner signs in, then the banner shows until dismissed or expired.
- *API:* `POST/GET /v1/platform/announcements`, `GET /v1/announcements` (org)
- *Audit:* `platform.announcement_publish`
- *Role:* superadmin

**FR-74. Ticketing integration** · P2 · Support

Link an external help desk (provider TBD): show open tickets for an org on its page via the desk API. No ticket system built in-house.

- *Acceptance:* Given a desk is configured, when support opens an org, then open tickets for that org's email domain/owner are listed.
- *API:* `GET /v1/platform/orgs/{orgId}/tickets`
- *Audit:* none
- *Role:* superadmin, support

**FR-75. Alerting and charts** · P2 · Observability

Alert rules on health and KPIs (router offline > X, outbox age, failed payments) delivered by email/Telegram; trend charts on the dashboard.

- *Acceptance:* Given outbox oldest item > 10 min, when the rule evaluates, then one alert is sent and deduplicated until resolved.
- *API:* `GET/PUT /v1/platform/alerts`
- *Audit:* `platform.alert_rule_change`
- *Role:* superadmin


---

## 8. Non-functional requirements

### 8.1 Security
- **SEC-1** Live re-check: every platform request re-reads the admin flag, role and status; lookup failure → 503 `PLATFORM_CHECK_FAILED` (exists in `RequireLivePlatformAdmin`).
- **SEC-2** CSP, `X-Frame-Options: DENY`, no inline script (exists in `apps/admin/nginx.conf`).
- **SEC-3** Finish platform-admin setup immediately after the first api start.
- **SEC-4** TOTP MFA is optional (Q9 decided). Any admin may enrol; it is recommended for superadmins (banner) and the admin list shows each admin's MFA status (FR-48 to FR-50). For an enrolled admin, no `plat=true` token is issued without a verified code. Compensating controls: password at least 10 characters, login rate limit, live re-check, audit of every sign-in and action.
- **SEC-5** RBAC is enforced in the API (middleware per route and in definers), never only by hidden buttons (FR-51).
- **SEC-6** Every platform write and every security event writes an audit row in the same transaction as the change. Audit rows are append-only for application roles.
- **SEC-7** Support access is read-only, 15 minutes, no refresh, and the console renders nothing whose org id differs from the opened org (FR-18 to FR-23).
- **SEC-8** Protected live org `506a3ec4-2337-492c-9897-8a0d213bace8` cannot be suspended, deleted or exported (409 `LIVE_ORG_PROTECTED`), enforced in handler, service and DB. New lifecycle writes (FR-41, FR-43, FR-44) on it need superadmin and a typed name.
- **SEC-9** Router-freeze invariants: no platform route may bootstrap, unfreeze, enroll, import a script for, or send RADIUS/CoA to a router. Router `bbccb1b3-ad51-463b-a6bc-3fec691eb21b` must still return 409 `BOOTSTRAP_FROZEN` from the org route. The console never calls router write routes.
- **SEC-10** No secrets in any platform response: router passwords, RADIUS secrets, WireGuard keys, Paystack secrets, KMS material, password hashes, TOTP secrets, raw webhook bodies.
- **SEC-11** Tenant routes continue to reject `plat=true`; the console never calls `POST /v1/auth/switch-org`.
- **SEC-12** Rate limits: login and MFA (FR-49); user search 60/min per admin; export 5/hour per admin.

### 8.2 Security and privacy (v1 rules, still in force)

- The access token is memory-only. The refresh credential is the `HttpOnly` cookie `syntropy_refresh` on `api.syntropy.com.ng`, set only for `Origin: https://admin.syntropy.com.ng`.
- `SameSite=None` and `Secure` are required because the console and the API are different sites.
- Logout and cookie refresh send `X-Syntropy-Client: admin`. A cross-site form cannot set that header.
- Tenant routes reject `plat=true`. A stolen platform token cannot operate a company.
- A support token is not a platform token. A token with both `plat` and `sup` is a defect in the issuer.
- The directory, the subscription read, and the support view do not include Paystack secrets, RADIUS secrets, KMS material, password hashes, or raw webhook bodies.
- Export is audited, single use, and then deleted on the server.
- The live production organization cannot be suspended, deleted, or exported from this product.
- Login is rate-limited (20 per minute). Setup is rate-limited per IP. The console does not retry a 429 in a loop.
- **SEC-1** Platform access is re-checked live on every request (§4.1).
- **SEC-2** The console's nginx sends CSP (`default-src 'self'`, `frame-ancestors 'none'`, `object-src 'none'`), `X-Frame-Options: DENY`, `nosniff`, `Referrer-Policy: no-referrer`, HSTS and `Permissions-Policy`. The SPA shell is `no-store`. `connect-src` is currently `'self' https:`; narrowing it to the API origin is tracked as R5.
- **SEC-3** The setup URL is a credential while it is in the logs. Finish setup straight after the first deploy, and restrict log access.
- **Privacy:** an export contains one organization's personal data (members, customers). It is downloaded once, deleted on download and swept after 24h. Retention of downloaded copies outside Syntropy is the operator's responsibility; the policy is TBD (Q7).

#### 8.2.1 Audit logging (v1 catalogue; v2 events are listed per FR)

| Event | Written by | Fields |
| :--- | :--- | :--- |
| Suspend, restore, delete | API service / DB definer | actor user ID, org ID, old → new status, time |
| Export requested and downloaded | API | actor, org, export ID |
| `support_enter`, `support_exit` | API | actor, org |
| Grant and revoke of the platform flag | DB definer | actor, target user |
| Activation code mint and void | API | actor, code hint |

**Assumption:** the audit rows are append-only for application roles. Where platform admins read audit history (screen or SQL only) is open question Q8.

---


### 8.3 Performance
- **NFR-P1** List endpoints are cursor-paginated (default 50, max 200) and P95 < 500 ms server time at 1,000 orgs / 5,000 routers.
- **NFR-P2** Dashboard stats (FR-37) P95 < 1 s; may be cached up to 60 s and show the computed time.
- **NFR-P3** Platform reads must not lock tenant tables; heavy aggregates use snapshots (FR-70).

### 8.4 Privacy and retention
- **NFR-R1** Exports: single download, deleted on download, swept after 24 h (exists). Downloaded-copy policy: Q7.
- **NFR-R2** Deleted orgs: soft delete, restorable for 30 days, then purged by a `syntropy_worker` job (Q10 decided; FR-72, FR-76).
- **NFR-R3** Audit logs retained at least 24 months. Usage snapshots 13 months.
- **NFR-R4** User search queries are audited by hash, not cleartext.

### 8.5 Observability
- **NFR-O1** Components (api, worker, RADIUS, WireGuard sidecar) write heartbeats; the health page reads them (FR-52). It never makes live calls.
- **NFR-O2** Structured logs with request id and actor id for every platform route; no secrets in logs.
- **NFR-O3** `/metrics` exposes platform route counts and latencies.
- **NFR-O4** CI runs build, tests and lint for `apps/admin` (lint config to add).

### 8.6 Delivery (from v1)
- The console is a static Vite build behind nginx on 8080, API origin baked in at build (`VITE_API_ORIGIN`, default `https://api.syntropy.com.ng`). The API must list `https://admin.syntropy.com.ng` in `SYNTROPY_CORS_ORIGINS`.
- The container has no DB URL, Paystack secret or KMS key. Types come from `docs/api/openapi-v1.yaml`; a route change updates the spec and `apps/admin/src/api/schema.d.ts` together.

---

## 9. Data model and migrations

Rules:
- New schema only in migrations **000066 and later**. Migrations 000054 to 000062 are never edited (000063 is the approved audit rename; 000064/000065 are on the branch).
- Platform reads across tenants go through `SECURITY DEFINER` functions owned by a non-login role, with a fixed `search_path`, that check the platform GUC set only on `/v1/platform/*` (pattern of 000059). App roles get `EXECUTE` only.
- Writes go through definers that write the audit row in the same transaction.
- The worker uses role `syntropy_worker` (created by the `postgres-roles` service); grants for new jobs (dunning, snapshots, heartbeats) are added to it, not to `syntropy_app`.

| Migration (proposed) | Adds | FRs |
| :--- | :--- | :--- |
| 000066_platform_admin_roles_mfa | `platform_admins(user_id, role, mfa_secret_enc NULL, mfa_enrolled_at NULL, recovery_hashes, last_login_at)` (MFA columns nullable: optional); backfill `superadmin` for current flag holders | FR-48 to FR-51 |
| 000067_platform_reads | definers: `platform_stats()`, `platform_routers(...)`, `platform_router(id)`, `platform_org_usage(id)`, `platform_users(q)`, `platform_audit(...)`, `platform_admins_list()` | FR-37 to FR-40, FR-46, FR-47, FR-50, FR-53 |
| 000068_org_limits_lifecycle | `org_limit_overrides(org_id, sites, routers, reason, expires_at)`; `organizations.deleted_at`, `pre_delete_status`, `org_tombstones`; definers for create (with plan)/update/owner transfer/extend/comp, undelete, purge (EXECUTE granted to `syntropy_worker` only), lock/unlock, reset token; `email_outbox` | FR-41 to FR-45, FR-54, FR-55, FR-66, FR-72, FR-76 |
| 000069_component_heartbeats | `component_heartbeats(component, instance, status, detail jsonb, reported_at)` | FR-52 |
| 000070+ (Phase 2) | plan versions, `platform_payments`, `dunning_events`, `feature_flags`/`org_feature_flags`, `org_notes`/`org_tags`, `org_usage_daily` | FR-59 to FR-65, FR-67 to FR-71 |
| later (Phase 3) | `announcements`, `alert_rules` | FR-73, FR-75 |

Each migration has a down file and a migration test under `services/api/migrations/*_test.go`.

---

## 10. Constraints

- `SYNTROPY_ALLOW_SIGNUP` stays unset or `0` and `SYNTROPY_PLATFORM_BILLING` stays unset in production. Phase 2 billing code is built and tested with the flag on in CI/local only.
- No production change (deploy, env, OpenShip, Caddy, WireGuard, DB) without the owner's explicit approval. No `down -v` of local stacks.
- The health page reads reported status; it never calls RADIUS, routers, or the tunnel. No RADIUS/CoA packet to 10.0.0.2.
- RADIUS client `syntropy-cgnat` stays; RADIUS is not bound to 127.0.0.1.
- Router `bbccb1b3-ad51-463b-a6bc-3fec691eb21b` stays frozen; org `506a3ec4-2337-492c-9897-8a0d213bace8` is not suspended or deleted.
- No secrets committed or printed.

## 11. Dependencies

| Dependency | Needed by | Status |
| :--- | :--- | :--- |
| Email provider: Resend (Q12 decided) | FR-42, FR-55, FR-64, FR-66, FR-73 | Account, API key (secret env), sending domain and from-address TBD (Q12a). Until the domain is verified, invite and reset links are also shown once in the console. |
| TOTP library (Go) + QR rendering (console) | FR-48 (optional MFA) | To choose |
| KMS (existing `internal/kms`) | TOTP secret encryption | Exists |
| Paystack (platform account) | FR-59 to FR-63 | Exists in code, flag off |
| Heartbeat reporters in worker, RADIUS, WireGuard sidecar | FR-52 | To build |
| External help desk | FR-74 | TBD (Q14) |
| DNS for `admin.syntropy.com.ng`, OpenShip domain, CORS origin, `SYNTROPY_PLATFORM_ADMIN_EMAIL` | Console go-live | Owner action |

---

## 12. Test plan

| Case | Expected |
| :--- | :--- |
| Owner token, `plat` absent or false | Refusal. No directory. |
| Platform token | Directory loads. |
| `plat` token against `POST /v1/sites` from this app | The app does not send it. |
| Support token against suspend, export, and mint | 403. |
| Support read of a different organization id | Not rendered. |
| Suspend with the wrong name | Status unchanged. |
| Delete without the second confirmation | Status unchanged. |
| Live organization suspend, delete, export | 409 `LIVE_ORG_PROTECTED`. Controls hidden. |
| Revoked or disabled admin with a valid token | 403 on the next platform call |
| Platform lookup error | 503 `PLATFORM_CHECK_FAILED` |
| Console response headers | CSP and frame headers present (SEC-2) |
| Export downloaded twice | Second download fails. |
| Mint, then reload | Hint only. |
| Void a redeemed code | Rejected. |
| Grant an unknown email | Rejected. No row added. |
| Revoke the last administrator | Rejected. Flag remains. |
| `operator` subscription after the trial date | Still `active`. |
| Token storage | No access token in `localStorage` or `sessionStorage`. |

---


### 12.1 v2 test additions
- Every FR-37+ acceptance criterion is a test (Go handler/integration test against Postgres with RLS, and an `apps/admin` test for the screen rule).
- Role matrix: every platform write route called with `support` → 403 `PLATFORM_ROLE_FORBIDDEN`; with `superadmin` → success; with an org token → 401/403.
- MFA (optional): an admin without MFA signs in with password only and a superadmin sees the recommendation banner; an enrolled admin gets no `plat=true` token without a verified code; lockout after 5 failures; recovery code single-use; the admin list shows correct MFA status.
- Delete lifecycle: restore within 30 days returns the previous status; purge runs as `syntropy_worker`, skips orgs deleted < 30 days and the protected org, is idempotent, and audits `platform.org_purge`; restore after purge returns 410.
- Manual create: invite email queued once via Resend (mocked in tests), plan set as chosen, no activation code consumed, signup routes stay unmounted.
- Seed: unknown email fails without creating a user or org; logged URL is the console `/setup`.
- Audit: each write route asserts exactly one audit row with actor and target.
- Secrets: response-shape tests assert no secret fields on fleet, users, health, invoices.
- Freeze: a test asserts no platform route can reach bootstrap/unfreeze/enroll; org route for `bbccb1b3…` still returns 409 `BOOTSTRAP_FROZEN`.
- Flags: with billing unset, Phase 2 billing routes are not mounted (404) and FR-45 makes no outbound Paystack call; with signup 0, FR-42 works and `/v1/onboarding/organizations` is not mounted.
- Health: a stale heartbeat renders `stale`; the handler makes no network call (asserted with a mock transport).
- Missing v1 cases to add now: wrong-name suspend, delete without the confirm word, double export download, void of a redeemed code, grant to unknown email, revoke last admin, 503 `PLATFORM_CHECK_FAILED`.

---

## 13. Release and rollout

1. Build each phase on a review branch; CI (`api`, `radius-xc`, `openapi`, `secrets`, `compose-smoke`, `web`, `admin`) must pass. Push and merge only with the owner's approval.
2. Rehearse migrations on a copy of the production dump (currently at version 53 → target) before any deploy.
3. Back up and pin the current production image before deploy (recorded-commit issue: production runs `354defc`).
4. Deploy order: postgres-roles, api, worker, web, radius, admin, at a quiet hour, with the owner's approval.
5. Console go-live: attach `admin.syntropy.com.ng`, add the CORS origin, set `SYNTROPY_PLATFORM_ADMIN_EMAIL`, complete setup immediately (SEC-3), superadmins are encouraged to enrol MFA (FR-48) before any other action.
6. Smoke: refusal for an owner token, dashboard, fleet, a support session, protected org shows no destructive controls, health shows all components reporting.
7. Phase 2 ships dark. `SYNTROPY_PLATFORM_BILLING` is enabled only after Phase 1 is live and stable (Q3 decided), on the owner's go-ahead, with its own checklist.
8. Rollback: redeploy the pinned images; the console holds no state; new migrations are additive and the old api ignores new tables.

---

## 14. Risks

| ID | Risk | Mitigation |
| :--- | :--- | :--- |
| R1 | A platform token used to write tenant data | Tenant routes reject `plat`; tests |
| R2 | Platform admin compromise | Optional MFA (FR-48/49), roles, live re-check, audit viewer, login lockout |
| R3 | Accidental delete of a real tenant | Name + typed `delete` (FR-57); soft delete with 30-day restore (FR-72); purge safety (FR-76) |
| R4 | Fleet view becomes a path to router writes | Read-only routes only; SEC-9 tests |
| R5 | Cross-tenant reads leak secrets | Definers return explicit columns; response-shape tests (SEC-10) |
| R6 | No lint for `apps/admin` | NFR-O4 |
| R7 | Seed creates an extra "Platform" org | FR-58 (Q2) |
| R8 | Billing accidentally enabled in production | Flag defaults off; startup log; CI test that routes are unmounted without the flag |
| R9 | Health page triggers live traffic to RADIUS/routers | Heartbeat design (NFR-O1); mock-transport test |
| R10 | Dashboard aggregates slow the tenant DB | Caching and snapshots (NFR-P2, NFR-P3) |
| R11 | Email links phished or reused | Single-use, short expiry, audited; shown once |
| R12 | Production backups failing since 2026-10-15 | Owner to fix before deploy (outside this PRD; noted for rollout) |
| R13 | MFA is optional, so a superadmin with only a password is a single point of compromise | Banner recommending MFA, MFA status visible in the admin list, audit of sign-ins, live revoke; revisit making MFA required for superadmins once more operators exist |
| R14 | Purge removes data that was still needed | 30-day window, days-left shown, purge audited, tombstone kept, backups (R12) |

---

## 15. Out of scope

Tenant operations (sites, routers, packages, vouchers, agents, customers, finance) stay in `syntropy.com.ng`. Router control, RADIUS/CoA, WireGuard changes, refunds initiated in Syntropy, and an in-house ticket system are out of scope.

## 16. Assumptions

- One email is one person; a second org is a second membership.
- The protected org id is hard-coded (Q4).
- Low traffic: a handful of operators.
- Paystack remains the platform billing provider.

---

## 17. Open questions

Decided items are marked **Decided (owner, 2026-11-04)**.

- Q1 Which setup page is canonical? **Decided (owner, 2026-11-04):** the console `/setup`; the seed logs that link (FR-58).
- Q2 Should the seed refuse unknown emails? **Decided (owner, 2026-11-04):** yes (FR-58).
- Q3 When is `SYNTROPY_PLATFORM_BILLING` enabled? **Decided (owner, 2026-11-04):** after Phase 1 is live and stable; it stays behind the flag until then.
- Q4 Should the protected org become configurable or a list? **Open.**
- Q5 Add `GET /v1/platform/admins`? **Decided (owner, 2026-11-04):** yes (FR-50).
- Q6 Which operational KPIs and SLOs apply beyond §3? **Open.**
- Q7 Retention policy for downloaded exports? **Open.**
- Q8 Where can platform admins read the audit log? **Decided (owner, 2026-11-04):** an audit log screen in the console (FR-46, FR-47).
- Q9 Is MFA required? **Decided (owner, 2026-11-04):** no. TOTP is optional, recommended for superadmins, status shown in the admin list (SEC-4, FR-48 to FR-50, R13).
- Q10 Is delete soft and restorable? **Decided (owner, 2026-11-04):** soft delete, restorable for 30 days, then purged by a `syntropy_worker` job (FR-72, FR-76).
- Q11 Confirm plan price (`amount_kobo`) and v1 caps (1 site, 2 routers). **Open.**
- Q12 Email provider? **Decided (owner, 2026-11-04):** Resend (FR-66).
  - Q12a Sending domain and from-address. **Open.**
- Q13 Role model? **Decided (owner, 2026-11-04):** superadmin + read-only support in Phase 1; billing admin in Phase 2 (FR-51, FR-71). Detail still assumed: support sees user emails and audit metadata; a superadmin cannot reset their own MFA.
- Q14 Which help desk, if any, for FR-74? **Open.**
- Q15 Manual org create? **Decided (owner, 2026-11-04):** the owner is invited by email and the admin picks the plan; no activation code (FR-42).

## 18. Approval

| Role | Name | Decision | Date |
| :--- | :--- | :--- | :--- |
| Product owner | TBD | | |
| API lead | TBD | | |
| Platform operator | TBD | | |


## Current hosting and session (2026-11-11)

The Vite console (`apps/admin`) has been deleted. One Next.js build (`apps/web`) serves two hosts:

- **Tenant host** (`syntropy.com.ng`): organization console (`/admin`), agent desk, captive portal. `/platform/**` and the retired `/setup-admin` return 404.
- **Admin host** (`admin.syntropy.com.ng`, or the first DNS label `admin`, or `SYNTROPY_ADMIN_HOSTS`): only `/platform/**` plus shared `/v1` and assets. `/` redirects to `/platform`. Everything else 404s. Caddy (and OpenShip) points this hostname at the same `web:3000` container.

Session separation:

- Plat is minted only when the request Origin is in `SYNTROPY_ADMIN_ORIGINS` (default `https://admin.syntropy.com.ng`). The tenant host cannot obtain it.
- On the admin host the access token lives in memory. The refresh credential is the host-only, HttpOnly, SameSite=Strict `syntropy_refresh` cookie (`Path=/v1/auth`). Cookie refresh with `X-Syntropy-Client: admin` re-mints plat. JSON body refresh never mints plat.
- The tenant site stores no platform token (leftovers are dropped) and shows no platform nav.
- The admin host sends a nonce-strict CSP. The tenant host sends a baseline CSP (`object-src 'none'; frame-ancestors 'none'`) plus the usual security headers.

Platform plans are written only through audited SECURITY DEFINER functions. The catalog seeds a single unbilled `operator` plan (1 site, 2 routers); prices are set in the console. MRR counts only active Paystack subscriptions on priced plans.

Email (Resend) is enabled only when both `RESEND_API_KEY` and `SYNTROPY_EMAIL_FROM` are set. Superadmins cannot issue password-reset links for platform admins.

Env (names only): `SYNTROPY_ADMIN_ORIGINS`, `SYNTROPY_ADMIN_HOSTS`, `SYNTROPY_TRUSTED_PROXY_CIDRS`, `SYNTROPY_EMAIL_FROM`, `RESEND_API_KEY`, `CADDY_ADMIN_SITE`. `SYNTROPY_ADMIN_API_ORIGIN` and `VITE_API_ORIGIN` are gone. `admin.syntropy.com.ng` is no longer a CORS origin (calls are same-origin).
