> **Updated 2026-11-11.** The Vite `apps/admin` console is retired. The current contract is in [the system console PRD](./2026-11-01-system-console-prd.md#current-hosting-and-session-2026-11-11).

# Product Requirements Document (PRD)

# Syntropy platform portal

| Field | Value |
| :--- | :--- |
| **Document type** | Product Requirements Document (PRD) |
| **Product** | Syntropy platform portal (`apps/admin`). Where the owners of Syntropy operate. |
| **Company** | Salanium Technologies |
| **Version** | `1.2.0` |
| **Status** | Draft for review. The engineering contract is the [2026-10-28 multi-tenant design](../design/2026-10-28-multitenant-saas-and-vite-admin.md). |
| **Date** | 2026-11-01 |
| **Parent product** | [Syntropy PRD](./2026-08-03-syntropy-prd.md) |
| **Host** | `admin.syntropy.com.ng` |
| **Primary user** | Platform owner (`users.is_platform_admin`). Not an organization owner, admin, cashier, or viewer. |
| **API** | Syntropy Core. The console is a client. It does not hold a database, a Paystack secret, or a RADIUS socket. |

---

## Document control

| Version | Date | Changes |
| :--- | :--- | :--- |
| 1.0.0 | 2026-11-01 | First product spec for the system console: organizations, subscriptions, plans, support, export, activation codes, and platform administrators. |
| 1.1.0 | 2026-11-01 | Review pass. Adds the permissions model, user stories, audit-event catalogue, rollout, risks, dependencies, assumptions and open questions. Corrects the claims that differed from the code at `fix/deploy-readiness`: the protected-org error is 409, not 403; the logged setup URL points at the web app; the API origin depends on the deployment. Adds the requirements for live admin re-checks and security headers. |
| 1.2.0 | 2026-11-01 | Audience correction. This portal is where the owners of Syntropy operate. Organizations are records those owners manage. An organization member does not sign in here. |

**Reviewers:** Product owner, API lead, a platform owner who operates production. Names: TBD (see §19).

**Conventions:** *Must*, *must not* and *may* are normative. Each requirement has an ID (FR-n, NFR-n, SEC-n) and is tested by a row in §12. **Assumption:** marks something this document takes as given without confirming it. **Open question:** marks a decision that is still needed (collected in §18).

**Approval gate:** This PRD is the product description of the console. Screen and API changes that contradict it need a revision of this document or of the 2026-10-28 design.

---

## 1. Executive summary

This portal is where the owners of Syntropy operate the platform. It is not an organization admin. An organization does not sign in here.

Syntropy sells the platform to companies, and each company sells internet to its own guests. Those are two different jobs and two different apps. A platform owner signs in at `admin.syntropy.com.ng` and operates the platform: which companies exist, whether a company is allowed to run, whether that company has paid Syntropy, who else may operate the platform, and the code that invites the next company. An organization signs in at `syntropy.com.ng` and runs its own network: sites, routers, packages, vouchers, customers, and its own Paystack account.

From here a platform owner lists every company and every platform subscription, suspends a company for abuse, reads that company's sites and routers for support, and exports its data once. The portal does not sell a guest voucher, edit a router, or start a Paystack checkout. Checkout stays on the company's own settings page. Abuse and non-payment are two different statuses, shown as two different facts.

---

## 2. Problem

### 2.1 What fails today

The organization console at `syntropy.com.ng/admin` is built for one company. A token from that login can see only that company's rows. There is no screen where a platform owner can see every company, tell a paid subscription from an abuse suspension, or open a read-only view of another company's sites without becoming a member.

Activation codes, which create the next company, sit in that organization sidebar. A cashier of one hotspot should not mint a code that creates another company.

There is also no product distinction between "this company has not paid Syntropy" and "this company is shut for abuse." Using one switch for both either locks the owner out of the billing page or leaves an abuse case able to keep selling.

### 2.2 Outcome

> A platform owner can see every company, its abuse status, and its platform subscription, take the matching action, and leave, without operating that company's network and without a token that can write as the company.

---

## 3. Goals, metrics, and non-goals

### 3.1 Goals

1. One directory of organizations, with abuse status and subscription status on the same row.
2. Abuse actions (suspend, restore, delete) are explicit, named, and audited. Non-payment is visible and is not an abuse button.
3. Support can see a company's name, status, sites, and routers, and cannot change them.
4. A new company is invited with a single-use activation code. The full code is shown once.
5. The person who signs in is a platform owner (`users.is_platform_admin`). An organization owner, admin, cashier, or viewer is refused.

### 3.2 How we know it works (acceptance metrics)

These are release gates checked by tests (§12), not usage KPIs. Operational KPIs, such as the time to suspend an abuse case or the number of support sessions per week, are TBD (open question Q6).

| Signal | Target |
| :--- | :--- |
| An organization owner token opens the console | Never. The screen is the refusal, and no directory request is sent after the token is dropped. |
| A platform token calls a tenant write route (`POST /v1/sites`, package create, voucher issue) | Never from this app. |
| Suspend, restore, delete, export, support start, and support end | Each writes an audit event with the platform owner and the organization. |
| Export of one organization | One download. The stored export is then gone. A second download of the same id fails. |
| The live production organization | Suspend, delete, and export are refused by the API (409 `LIVE_ORG_PROTECTED`) and are not offered in the console. |
| A revoked or disabled platform administrator | The next `/v1/platform/*` call is refused (403), even if the access token has not expired. |

### 3.3 Non-goals

- Moving the organization console, the agent desk, the captive portal, or Pulse into this app.
- A redirect from `syntropy.com.ng/admin` or `/agent`.
- Checkout, plan-price editing, or holding Syntropy's Paystack secret in the browser.
- Guest payments, vouchers, packages, RADIUS users, or finance journals.
- Public signup. Signup stays closed (`SYNTROPY_ALLOW_SIGNUP` off) until the shared RADIUS client is gone.
- Platform billing in production. `SYNTROPY_PLATFORM_BILLING` stays unset until a separate decision is made. While it is unset, the owner checkout routes are not mounted, so FR-26 describes the target behaviour, not today's (Q3).
- Impersonation as a member, or any write as a company. Support is read-only only.
- A permissions table, custom roles, or a cashier who can write.
- Switching the platform token into a company with `switch-org`.
- A second database, a second VPS, or a path on `syntropy.com.ng` that serves this app. The edge maps one hostname to one container.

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

## 5. Information architecture

The portal has six signed-in destinations and one public setup page. Every destination is something a platform owner does to a company, a plan, an activation code, or another platform owner. It has no organization home and no agent desk.

| Path | Screen | Who |
| :--- | :--- | :--- |
| `/` | Organization directory | Platform owner |
| `/orgs/:id` | Organization | Platform owner |
| `/orgs/:id/subscription` | Subscription | Platform owner |
| `/plans` | Plans | Platform owner |
| `/activation-codes` | Activation codes | Platform owner |
| `/admins` | Platform owners | Platform owner |
| `/setup` | Set the first password | Anyone with a one-time setup token |

Navigation is those four list destinations: Organizations, Plans, Activation codes, Platform owners. Organization and subscription are reached from a row, not from the top nav.

Unknown paths inside the portal show that the page is not part of the platform portal. They do not fall through into a company workspace.

---

## 6. Journeys

Each journey is a user story: *As a platform owner, I want …, so that …*. Its acceptance criteria are the **Acceptance** lists in the matching part of §7: 6.1 → §7.2, 6.2 → §7.1 and §7.3, 6.3 → §7.4, 6.4 → §7.6, 6.5 → §7.5, 6.6 → §7.8, 6.7 → §7.9.

### 6.1 First sign-in

The deployment creates the platform administrator without a usable password and logs a one-time setup URL. That URL currently points at the web app (`<SYNTROPY_PUBLIC_APP_BASE>/setup-admin?t=…`), not at this console. The console's `/setup` accepts the same token pasted by hand. Which page is canonical is open question Q1. The operator opens the setup page, enters the token, and chooses a password of at least 10 characters. The token dies. The page does not create an organization. **Note:** the seed itself (not the page) creates a new organization named by `SYNTROPY_PLATFORM_ADMIN_ORG` when the seed email has no account yet. Seed with an existing operator's email to avoid this (Q2). The operator then signs in with email and password.

### 6.2 See the companies

After sign-in the directory loads. Each row is a company name, its abuse status, and its subscription status. The operator opens one company. The detail page shows the same two facts and the actions that match them.

### 6.3 Shut a company for abuse

The operator types the company name exactly and suspends it. The company's status becomes `suspended`. Members cannot keep operating. This is not the button for an unpaid invoice. Restore asks for the same name confirmation. Delete asks for the name and a second confirmation. The live production organization has none of these actions.

### 6.4 Read why a company cannot sell

The operator opens the subscription. The page shows status, billing source, trial end, past-due deadline, and the amount in kobo. It does not take a card and it does not change the status. If the status is `past_due` or `suspended` for non-payment, the company's owner fixes that on `syntropy.com.ng` settings. The operator can see that the owner still has a path to pay.

### 6.5 Look at a company's network without joining it

The operator opens a read-only support session. The console shows the company name, status, sites, and routers. The platform sign-in stays in place. Ending the session, or leaving the page, drops the support token. That token cannot suspend, export, mint a code, or invite a member.

### 6.6 Invite the next company

The operator mints one or more activation codes, with an optional note and an expiry. The full code is on screen once. The list after that shows a hint, the note, the status, the expiry, and who redeemed it. An unused code can be voided. A redeemed or voided code cannot.

### 6.7 Add another platform owner

The platform owner grants the platform flag to an existing active member by email. That person then signs in on this host and receives `plat`. Revoke removes the flag, and the revoked person's next platform request is refused. The last platform owner cannot be removed. Granting the flag does not make that person an owner inside a company, and a company owner role does not grant this portal.

---

## 7. Functional requirements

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

## 8. What the platform owner does versus what the company does

| Job | Where |
| :--- | :--- |
| List every company and every subscription | This console |
| Suspend, restore, or delete a company for abuse | This console, with name confirmation |
| Export a company once | This console |
| See sites and routers for support | This console, read-only, 15 minutes |
| Mint and void activation codes | This console |
| Grant or revoke a platform administrator | This console |
| Run sites, routers, packages, vouchers, customers, agents | `syntropy.com.ng` |
| Pay Syntropy, or update the card | `syntropy.com.ng` settings, owner only |
| Sell a guest session | The company's portal, with that company's Paystack keys |

Platform subscription money is Syntropy's. It is not a row in the company's finance journal and it does not grant a guest entitlement. Guest payments stay on the company's own merchant account.

---

## 9. Screen behavior

| State | Directory | Organization | Subscription | Plans | Codes |
| :--- | :--- | :--- | :--- | :--- | :--- |
| Loading | "Loading…" and no table | No actions until the row loads | "Loading…" | "Loading…" | No void buttons until the list loads |
| Empty | "No organizations." | Not used for a missing id. A missing id is an error. | The alert from the API | "No monthly plan is stored." | "No codes." |
| 401 or 403 | Refusal | Refusal | Refusal | Refusal | Refusal |
| Other error | Alert, no fabricated rows | Alert | Alert | Alert | Alert |
| Protected organization | Row still listed | No suspend, delete, or export | Read still available | — | — |

Buttons that call the API are disabled while a request is in flight. Confirmation text is not cleared by a failed request, so the operator can correct it.

The console uses the Exact Blue tokens from `Syntropy-Blue-Brand/Web/brand-tokens.css`. It does not introduce a second palette. Type is Inter. The wordmark is the existing Syntropy mark, not a redraw.

---

## 10. Security and privacy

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

### 10.1 Audit logging

| Event | Written by | Fields |
| :--- | :--- | :--- |
| Suspend, restore, delete | API service / DB definer | actor user ID, org ID, old → new status, time |
| Export requested and downloaded | API | actor, org, export ID |
| `support_enter`, `support_exit` | API | actor, org |
| Grant and revoke of the platform flag | DB definer | actor, target user |
| Activation code mint and void | API | actor, code hint |

**Assumption:** the audit rows are append-only for application roles. Where platform admins read audit history (screen or SQL only) is open question Q8.

---

## 11. Non-functional requirements

- The console is a static Vite build behind nginx on port 8080. Unknown paths return the shell. `/v1` is not proxied by the production container. The browser calls the API origin baked in at build time (`VITE_API_ORIGIN`). That defaults to `https://api.syntropy.com.ng` (OpenShip). The VPS compose defaults to `https://syntropy.com.ng`, where Caddy serves the API (override with `SYNTROPY_ADMIN_API_ORIGIN`). That origin must list `https://admin.syntropy.com.ng` in `SYNTROPY_CORS_ORIGINS`.
- The container has no database URL, no tenant Paystack secret, and no KMS key.
- The production service publishes no host port on `0.0.0.0`. OpenShip routes `admin.syntropy.com.ng` to port 8080. On the VPS, Caddy adds the site only when `CADDY_ADMIN_SITE` is set.
- CI builds and tests `apps/admin` on every push (`admin` job). There is no lint config for the admin app yet (R6).
- Performance and availability targets are TBD (Q6). **Assumption:** the console is low-traffic, used by a handful of operators.
- Types for the API come from `docs/api/openapi-v1.yaml`. A route change updates that spec and the console's generated types together.
- The console does not import the Next.js API client. That client mixes portal state and organization tokens.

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

## 13. Out of scope for the console screens

These are real product rules, and they are not screens on `admin.syntropy.com.ng`:

- The RADIUS cutover, the live router's script, and removal of the shared `0.0.0.0/0` client.
- Public signup and the marketing `/get-started` form.
- The owner's billing banner and checkout on Next.js.
- Per-company rate limits and accounting retention.
- Editing a plan price, refunding a guest, or recording a journal entry.

When those land, this console still only shows the result: a subscription status, an organization status, and a directory row.

---

## 14. Rollout and migration

1. Merge `fix/deploy-readiness`. CI must pass the `admin` job.
2. Deploy as part of the multi-tenant upgrade (`deploy/vps/MULTITENANT-UPGRADE.md`, "Admin console"). Set `CADDY_ADMIN_SITE=admin.syntropy.com.ng`, add the origin to CORS and point DNS for the admin host (TBD who owns DNS).
3. Finish platform-admin setup immediately after the api first starts (SEC-3).
4. Move activation-code minting from the org sidebar to the console. The org app already has no link (FR-33).
5. Smoke test: refusal for an owner token, the directory, a support session, and the protected org showing no destructive controls.
6. Rollback: remove `CADDY_ADMIN_SITE` and re-run the bootstrap. The console holds no state.

Target dates: TBD.

## 15. Risks

| ID | Risk | Mitigation |
| :--- | :--- | :--- |
| R1 | Setup URL leaked from logs | Single use, 24h expiry; finish setup at once; restrict log access |
| R2 | Platform admin account compromise | Live re-check, refresh cookie scoped to the admin origin, audited actions. MFA is not specified (Q9) |
| R3 | Accidental delete of a real tenant | Name plus `confirm=delete`; audited. Whether delete is reversible is TBD (Q10) |
| R4 | Protected org guard bypassed | Enforced in three server layers |
| R5 | Broad CSP `connect-src https:` | Narrow it to the API origin at build time |
| R6 | No lint on the admin app | Add an eslint config and a CI step |
| R7 | Seed creates an extra "Platform" org | Seed with an existing operator email (Q2) |

## 16. Dependencies

- The 2026-10-28 multi-tenant design and migrations through 000065.
- Syntropy Core API platform routes, `/v1/activation/codes` and the auth cookie flow.
- Platform billing (`platformbilling`) for subscription data. It is read-only here.
- Edge: OpenShip, or VPS Caddy, plus DNS for `admin.syntropy.com.ng`.
- Brand tokens in `Syntropy-Blue-Brand`.

## 17. Assumptions

- A1 One email is one user across all orgs.
- A2 Platform owners are the people who own Syntropy. No customer organization receives the flag.
- A3 The protected org ID is fixed (§4.1).
- A4 Audit rows are append-only (§10.1).
- A5 The console is low-traffic (§11).

## 18. Open questions

- Q1 Which setup page is canonical: the web `/setup-admin?t=` that the seed logs, or the console `/setup`? Should the seed log the console URL?
- Q2 Should the seed refuse to create a new org when the email is unknown?
- Q3 When is `SYNTROPY_PLATFORM_BILLING` enabled, and who decides? Until then FR-24 to FR-29 show empty or `operator` data.
- Q4 Should the protected org become configurable, or a list?
- Q5 Should the API add `GET /v1/platform/admins` so `/admins` lists everyone?
- Q6 Which operational KPIs and SLOs apply?
- Q7 What is the retention policy for downloaded exports?
- Q8 Where can platform admins read the audit log?
- Q9 Is MFA required for platform admins, and when?
- Q10 Is delete a soft delete that can be restored? What is the data-retention period after delete?
- Q11 The plan price (`amount_kobo`) and v1 caps (1 site, 2 routers) come from the database. Confirm the business values (TBD).

---

## 19. Approval

| Role | Name | Date | Decision |
| :--- | :--- | :--- | :--- |
| Product owner | | | |
| API lead | | | |
| Production operator | | | |
