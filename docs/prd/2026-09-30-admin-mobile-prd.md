# Product Requirements Document (PRD)

# Syntropy Pulse — Admin mobile

| Field | Value |
| :--- | :--- |
| **Document type** | Product Requirements Document (PRD) |
| **Product** | Syntropy Pulse (mobile) |
| **Company** | Salanium Technologies |
| **Version** | `1.1.0` |
| **Status** | Draft for review. Implementation starts after this document is approved. |
| **Date** | 2026-09-30 |
| **Parent product** | [Syntropy PRD](./2026-08-03-syntropy-prd.md) v1.0.2 |
| **Brand** | Pulse is the suite name for operator telemetry ([brand identity](../brand/syntropy-brand-identity.md)). This app is that surface on a phone. |
| **Primary user** | Org **owner**, **admin**, and **viewer** of a Nigerian WISP or hotspot business |
| **API** | Syntropy Core (`services/api`), the same `/v1` the web admin already uses |
| **Clients** | iOS and Android from one Flutter codebase (`apps/pulse`) |

---

## Document control

| Version | Date | Changes |
| :--- | :--- | :--- |
| 1.0.0 | 2026-09-30 | Initial Pulse mobile PRD. Scope is operate-from-the-pocket against the admin API that already ships. |
| 1.1.0 | 2026-09-30 | Client is Flutter (stable), feature-first, Riverpod, go_router. Replaces the earlier Expo decision. |

**Reviewers:** Product owner, API lead, the person who will ship the store builds.

**Approval gate:** This PRD is agreed before any `apps/pulse` scaffold, store listing, or push-token migration.

---

## 1. Executive summary

Alhaji Usman runs sites from a car, a tower, or a shop counter. The web admin at `/admin` is the control center: sites, packages, Paystack keys, vouchers, RADIUS rows, P&L. It assumes a desk, a wide screen, and time.

Pulse on the phone is the **response surface**. It tells him a site has gone quiet, shows who is online and what came in today, and lets him finish the two actions a customer is waiting for: kick a stuck session, or extend or revoke an entitlement. Configuration that can mis-provision a router, leak a gateway secret, or print a voucher book stays on the web.

The app is a client of Core. It does not talk to PostgreSQL, FreeRADIUS, Paystack, or RouterOS. Money stays integer kobo. A phone session uses the same org member login as the web (`POST /v1/auth/login`), with the refresh token in the operating-system secure store.

---

## 2. Problem

### 2.1 What fails today

The web admin already lists sites, live sessions, customers, entitlements, payments, packages, vouchers, agents, RADIUS tables, P&L, settings, and the audit log. An owner who is not in front of that UI learns about a down site only if they happen to open a laptop or if a Telegram log line reaches them. Comms today records a Telegram send in-process; there is no device push.

Standing next to an angry customer, the owner needs three facts and two buttons: is this site up, is this phone’s plan still active, kick or extend. The web can do all of that. The phone browser session is a poor place to keep a refresh token, and it does not wake the owner when the WireGuard handshake goes stale.

### 2.2 Outcome

> An owner or admin can see that a site is down, find a customer by phone, and kick or extend access, from a locked phone, without opening the web admin.

A viewer can see the same health and revenue and cannot change access.

---

## 3. Goals, metrics, and non-goals

### 3.1 Goals

| ID | Goal |
| :--- | :--- |
| G1 | A site that stops handshaking is visible on the lock screen within two minutes of Core already treating it as stale, while the app is backgrounded. |
| G2 | From a cold start on a usable mobile network, the owner sees today’s revenue, online session count, and site health in one screen. |
| G3 | Kick, extend, and revoke use the existing Core routes, write an audit row, and confirm on the phone before the request is sent. |
| G4 | Owner, admin, and viewer sign in with the existing email and password. Cashier and agent tokens are rejected. |
| G5 | The refresh token never sits in a web view, a screenshot-friendly log, or a backup that Core does not control. |
| G6 | One codebase ships to iOS and Android. The web admin remains the place to configure the business. |

### 3.2 Success metrics

| Metric | Target for the first store release | How to tell |
| :--- | :--- | :--- |
| Home usable after unlock | p95 ≤ 2.5s on a 4G profile once the access token is cached | Client timing around the home aggregate |
| Push: handshake already stale in Core → notification visible | ≤ 2 min while the app is backgrounded | Staging router with a stopped handshake, device in background |
| Kick or extend, confirm to API 2xx | ≤ 60s from the customer screen for a practiced owner | Timed script on a staging org |
| Cross-org data on a screen | 0 | Member of org A never renders org B rows |
| Cashier or agent login that reaches home | 0 | Role check before the first authenticated call |
| Secret material on device | Refresh token in Keychain / Keystore only. No Paystack secret, RADIUS secret, or bootstrap script | Review plus a secrets grep on the app binary’s network layer |

### 3.3 Non-goals for the first release

| Item | Where it stays |
| :--- | :--- |
| Captive portal, payment, or “am I online?” for end customers | Syntropy Gate on the web |
| Agent wallet, voucher issue, thermal or PDF print | Agent desk on the web |
| Creating a site, generating `.rsc`, applying RouterOS config, reboot or hardening scripts | Web admin, Sites & routers |
| Entering or revealing Paystack, Monnify, OPay, or SMS secrets | Web admin, Settings |
| Editing packages, promos, branding, walled garden, team invites | Web admin |
| RADIUS `radcheck` / `radacct` browsers | Web admin |
| Expense entry and full P&L | Web admin, Financial P&L. Home may show today’s gross revenue from the existing revenue report |
| Cash refunds, Paystack disputes | Out of product. Compensation remains a time credit on the worker |
| Offline queue of kicks, grants, or wallet changes | Mutations require a live Core response |
| A second API or a mobile-only database | Core remains the system of record |

---

## 4. Personas and journeys

### 4.1 Personas

| Persona | Role | On the phone |
| :--- | :--- | :--- |
| **Alhaji Usman** | `owner` | Must know revenue and site health, and must be able to fix a customer in front of him |
| **Tunde** | `admin` | Same operate actions as the owner. Cannot be given a path to gateway secrets from this app |
| **Auditor Ada** | `viewer` | Reads home, sites, sessions, customers, payments. Every mutation control is absent |
| **Funke** | agent / cashier | Not a user of this app. The login error tells her to use the agent desk |

### 4.2 Journeys that must work

#### J1 — Site went quiet

1. A router’s handshake crosses the same stale threshold Core already uses for fleet health.
2. Core sends a push to every registered device for that org whose member is owner, admin, or viewer.
3. The notification names the site and the router. Tapping it opens that site.
4. The site screen shows status, last handshake, and active sessions.
5. When the handshake returns, a second notification says the site is back. Opening it shows the recovered state.

**Acceptance:** Backgrounded device shows the down notification within the G1 budget on staging. The payload contains no customer phone, no password, and no tunnel key. Tapping a notification after logout lands on the sign-in screen, then on the site if the member still belongs to that org.

#### J2 — Morning check

1. Usman unlocks the phone. Biometric gate, if he turned it on, runs before any org data renders.
2. Home shows, for the active org: today’s gross paid revenue in naira, count of online sessions, count of sites up versus sites known, and the routers that are down.
3. Pull to refresh re-reads Core. A failed refresh keeps the last successful numbers and shows the time they were loaded.

**Acceptance:** Amounts render from integer kobo with the same naira formatting rule as the web admin. A viewer sees the same home and no action buttons.

#### J3 — Customer is standing here

1. Usman searches by Nigerian phone number.
2. The customer row shows active and recent entitlements: package name, status, expiry, remaining time, and whether the data cap is exhausted.
3. He can extend by a chosen number of minutes, or revoke. Each action requires an explicit confirm that states the customer phone and the effect.
4. Core performs the same entitlement extend or revoke the web uses, including RADIUS updates and audit.

**Acceptance:** A second tap while the request is in flight does not send a second extend. An error from Core is shown as the API message. The screen reloads the entitlement from Core after a 2xx.

#### J4 — Stuck session

1. From a site, or from search, he opens live sessions.
2. A row shows username, site, router, uptime, and the bytes Core already reports.
3. Kick asks for confirm, then calls the existing session kick route (CoA disconnect).
4. The row leaves the live list when Core no longer returns it. If Core accepts the kick and the NAS has not dropped the row yet, the row stays and the screen says the disconnect was queued.

**Acceptance:** Viewer has no kick control. Kick of a session outside the member’s org returns the same not-found behavior as the web.

#### J5 — Sign in and leave

1. Email and password go to `POST /v1/auth/login`.
2. Role is read from the member payload. `cashier` and any non-admin role stop on an error screen. `owner`, `admin`, and `viewer` continue.
3. Refresh token is stored in the OS secure store. Access token is held in memory and renewed with `POST /v1/auth/refresh` before expiry.
4. Sign out calls `POST /v1/auth/logout`, deletes the refresh token, and clears cached org data.
5. Optional biometric lock is a local gate over the already stored session. It is not a second password sent to Core.

**Acceptance:** Invalid credentials use the same generic 401 copy as the API. Ten failures from the device show the API rate-limit error. Uninstall or sign-out leaves no refresh token a later install can reuse.

---

## 5. Scope of the first release

### 5.1 Screens

| Screen | Reads | Writes |
| :--- | :--- | :--- |
| Sign in | — | Login |
| Home | Revenue today, session count, site up/down | Pull to refresh, register this device for push |
| Sites | Site list, router status, last handshake | — |
| Site detail | Routers on that site, their sessions | — |
| Live sessions | Sessions for the org or one site | Kick (owner, admin) |
| Customer search | Customers by phone, their entitlements | — |
| Entitlement | Status, expiry, usage versus cap | Extend, revoke (owner, admin) |
| Payments | Recent payment intents: status, amount, package, phone, time | — |
| Account | Member email, role, org name, app version | Biometric toggle, sign out, notification permission |

Tab bar: **Home**, **Sites**, **Sessions**, **Customers**. Payments and Account sit on Home as secondary entries so the thumb bar stays four items.

### 5.2 Actions mapped to Core as it exists

| Phone action | Existing capability | Role |
| :--- | :--- | :--- |
| Sign in, refresh, sign out | `POST /v1/auth/login`, `/refresh`, `/logout` | Any member; app then rejects cashier |
| Today’s revenue | Reports revenue for the current calendar day in `Africa/Lagos` | owner, admin, viewer |
| Sites and router status | Fleet list sites, list routers, router status | owner, admin, viewer |
| Live sessions | Sessions list | owner, admin, viewer |
| Kick | Sessions kick | owner, admin |
| Find customer | Customers list filtered by phone | owner, admin, viewer |
| Entitlements on that customer | Customer entitlements | owner, admin, viewer |
| Extend | Entitlements extend | owner, admin |
| Revoke | Entitlements revoke | owner, admin |

Manual grant, voucher issue, agent top-up, package edit, and router bootstrap are **not** in the first release even though Core already has routes for them. They are easy to mis-tap on a phone and they are not required for J1–J5.

### 5.3 The one Core addition

Core has no device-push registry. The first release adds a small, org-scoped API:

| Route | Behavior |
| :--- | :--- |
| `POST /v1/me/devices` | Registers this install: platform (`ios` or `android`), push token, app version. Idempotent on `(member, platform, token)`. |
| `DELETE /v1/me/devices/{id}` | Removes it. Sign-out deletes the token this install registered. |
| Worker fan-out | When fleet already decides a router has become stale, or has become healthy again after being stale, enqueue one push per registered device in that org. |

Push copy is fixed and short:

- Down: `{site name}: {router name} is offline.`
- Back: `{site name}: {router name} is back online.`

The worker sends through one provider (Firebase Cloud Messaging for Android, and FCM HTTP v1 or APNs via the same provider for iOS). The provider server key lives in Core’s environment, never in the app. A failed send retries on the existing outbox. A token the provider says is dead is deleted.

No sales push, no per-payment push, and no marketing push in the first release. Those wake the owner too often and hide the outage alert.

### 5.4 Later releases (not designed here)

Recorded so the first build does not grow them silently:

1. Manual grant of an existing package, with the same confirm pattern as extend.
2. Payment detail and “still pending” state for a single intent.
3. Today’s revenue by site, still read-only.
4. Optional sales push with an org-level minimum amount, default off.

Router setup, secrets, voucher print, and P&L editing stay on the web until a later PRD says otherwise.

---

## 6. Product decisions

### 6.1 Client

Flutter on the stable channel, Dart 3, one package at `apps/pulse` (package name `syntropy_pulse`). The same project builds the iOS and Android binaries. The web admin stays Next.js. The phone app does not wrap `/admin` in a WebView: that layout is wrong on a phone, and a WebView would put the refresh token back in a browser.

Store binaries are the only release path. There is no code-push runtime. A change to auth, storage, or push ships as a store build.

The first release is dark, using the brand tokens (Void Black, Deep Space Blue, Electric Cyan, Neon Mint, Stark Silver) as a Material 3 `ColorScheme` plus a `ThemeExtension` for status colors. Widgets read the extension. They do not hard-code hex values.

#### Architecture

Feature-first, four layers. Widgets paint state. They do not call HTTP, parse JSON, or decide roles.

| Layer | Owns | Must not own |
| :--- | :--- | :--- |
| **presentation** | Screens, widgets, `go_router` pages | Dio, JSON, secure storage |
| **application** | `AsyncNotifier`s, commands (kick, extend, revoke), form state | Widget trees, raw HTTP |
| **domain** | Entities, repository interfaces, pure rules (role gate, kobo formatting, Lagos day bounds, minute cap) | Flutter imports, JSON annotations |
| **data** | Dio sources, DTO mapping, secure-store and home-cache adapters | Screen layout |

Features for the first release: `session`, `home`, `sites`, `live_sessions`, `customers`, `payments`, `account`, `push`. Shared plumbing lives in `lib/core` (HTTP client, failures, clock, secure storage port). `lib/app` wires theme, router, and flavors.

#### Libraries

| Concern | Choice |
| :--- | :--- |
| State and DI | `flutter_riverpod` with `riverpod_generator`. Tests override providers. No service locator. |
| Routing | `go_router` with a `StatefulShellRoute` for Home, Sites, Sessions, and Customers. Auth redirect comes from the session notifier. |
| Models | Domain entities are plain Dart. Data DTOs use `freezed` and `json_serializable` and map at the repository boundary. |
| HTTP | One `Dio` client. An auth interceptor attaches the access token and single-flights refresh. A 401 after a failed refresh clears the session. |
| Failures | A sealed `ApiFailure` (`unauthorized`, `rateLimited`, `offline`, `rejected` with Core code and message, `unexpected`). Screens switch on the type. |
| Secrets | `flutter_secure_storage` for the refresh token (Keychain / Keystore). Access token stays in memory. |
| Home cache | One versioned JSON document in the app support directory. It is not in the secure store. |
| Biometric | `local_auth`, as a local gate in front of the router. |
| Push | `firebase_messaging`, with `flutter_local_notifications` so a foreground alert is visible. |
| Connectivity | `connectivity_plus` disables kick, extend, and revoke while offline. |
| Copy | `flutter gen-l10n`, English only. User-facing strings live in the arb file. |
| Lint | `very_good_analysis`. `flutter analyze` is clean. No `print`, no `dynamic` JSON in widgets. |

#### Flavors

Two flavors, `staging` and `production`. The API origin is compiled in with `--dart-define-from-file`. The production binary has no control that points it at another host. Application id: `ng.com.syntropy.pulse` (staging suffix `.staging`). Display name: **Syntropy Pulse**.

#### What this rules out

A second state library beside Riverpod. A Melos multi-package split before a second Flutter app exists. Code generation of the Core client from OpenAPI in the first release: the surface in §5.2 is small enough to type by hand against the contract tests. Generated clients can replace the hand-written data sources later without changing domain interfaces.

### 6.2 Identity and session

| Rule | Requirement |
| :--- | :--- |
| Login | Email and password. Same rate limit and generic 401 as Core. |
| Access token | Memory only. Renew before `expires_in`. |
| Refresh token | OS secure store (iOS Keychain, Android Keystore via `flutter_secure_storage`). Rotated on every refresh because Core already rotates it. |
| Biometric | Local opt-in. Gates rendering of cached and live org data. Does not replace the Core password. |
| Org | The member payload’s org is the only org rendered. If Core later returns several memberships, the app shows an org switcher that re-reads every screen. The first release supports the single active membership Core returns today. |
| Roles | `owner` and `admin` see writes in §5.2. `viewer` does not. Any other role sees a blocking explanation and a sign-out control. |
| Deep link | `ng.com.syntropy.pulse://sites/{siteId}` from a notification. Unknown ids show “That site is not in this organization.” |

Bundle identifier: `ng.com.syntropy.pulse`. Display name: **Syntropy Pulse**.

### 6.3 Network behavior

- Foreground home and the open site poll every 30 seconds, and on pull to refresh.
- Background freshness is the push in §5.3, not a background poll.
- The last successful home payload is cached on device so J2 can paint immediately. The screen labels the data with the time Core was asked. Cached data older than 15 minutes is visibly stale.
- Mutations are disabled when the device reports no network. They are not queued.
- Lists page the way Core already pages. The phone asks for a small page (20) and loads more as the user scrolls.
- Phone search normalizes to the same Nigerian phone form Core uses before the request is sent.

### 6.4 Money, time, and copy

- Transport and storage stay integer kobo. The screen shows naira the same way `formatNaira` does on the web.
- “Today” is the calendar day in `Africa/Lagos`, including on a phone set to another zone, so the number matches the owner’s books.
- Extend asks for whole minutes, from 1 to 1440 (24 hours). The client sends seconds to the existing extend API (`minutes × 60`). Core’s remaining-seconds floor still applies.
- Status is a word plus a color. Offline is not communicated by red alone.
- Voice follows the brand: short, operational, no consumer slang.

### 6.5 Confirmations and audit

Kick, extend, and revoke open a confirm sheet that names the target and the effect. The confirm button is the only control that calls Core. Core’s existing audit log is the record. The phone does not keep a second audit log.

### 6.6 Privacy on the device

- Notifications contain site and router names only.
- Customer phones appear inside the app after unlock, not on the lock screen.
- The app does not request contacts, location, camera, or Bluetooth.
- Screenshots are not blocked (owners share screens to support). Logs in release builds omit tokens, passwords, and full phone numbers.

---

## 7. Information architecture

```
Sign in
  └─ Home
       ├─ Sites → Site
       ├─ Sessions (org-wide) → Kick
       ├─ Customers → search → Customer → Entitlement → Extend / Revoke
       ├─ Payments (read)
       └─ Account → biometric, notifications, sign out

Notification → Site
```

Empty states:

| Screen | Copy direction |
| :--- | :--- |
| No sites | “No sites yet. Add a router from the web admin.” |
| No sessions | “Nobody is online.” |
| No customer | “No customer with that phone.” |
| No payments today | Home revenue shows ₦0. The payments list says “No payments in this list.” |
| Push denied | Home shows a single line: alerts are off, with a control that opens system settings. The rest of the app still works. |

---

## 8. Functional requirements

| ID | Requirement | Acceptance |
| :--- | :--- | :--- |
| FR-1 | Sign in with email and password against Core | 200 stores the refresh token in the secure store and enters Home for owner, admin, viewer |
| FR-2 | Reject cashier and unknown roles | No Home data is requested after the role check fails |
| FR-3 | Refresh and sign out | Refresh rotates the stored token. Sign out calls Core and deletes local session and home cache |
| FR-4 | Biometric lock | When enabled, org screens do not render until the OS biometric (or device PIN fallback) succeeds |
| FR-5 | Home aggregate | Shows Lagos-day gross revenue, online sessions, sites up / sites total, and the names of down routers |
| FR-6 | Stale cache | Failed load shows the previous success and its timestamp. Older than 15 minutes is marked stale |
| FR-7 | Sites | Each site shows router status and last handshake age |
| FR-8 | Sessions | Filter by the open site or show the org. Kick confirms, calls Core, and reloads the list |
| FR-9 | Customer search | Query is a phone number. Results are that org’s customers only |
| FR-10 | Entitlement detail | Shows status, expiry, package, bytes used versus cap when a cap exists |
| FR-11 | Extend | Confirm sheet, 1–1440 minutes, one in-flight request, then reload |
| FR-12 | Revoke | Confirm sheet names the phone and says access will stop, then reload |
| FR-13 | Payments list | Recent intents with status, naira amount, package, phone, time. Read only |
| FR-14 | Device registration | After notification permission, `POST /v1/me/devices`. Sign-out deletes that registration |
| FR-15 | Outage push | Down and back notifications match §5.3 and deep-link to the site |
| FR-16 | Viewer | FR-8 kick, FR-11, and FR-12 controls are not rendered |
| FR-17 | Offline mutations | Kick, extend, and revoke controls are disabled without a network |
| FR-18 | Errors | Core `{error:{code,message}}` message is shown. 401 clears the session and returns to sign in |

---

## 9. Non-functional requirements

| ID | Requirement |
| :--- | :--- |
| NFR-1 | Release builds talk only to the configured Core HTTPS origin. No cleartext exception. |
| NFR-2 | Certificate pinning is not required for the first release. TLS validation stays on. |
| NFR-3 | The home request fan-out is at most the revenue, session, and router-status calls that already exist, issued in parallel. A dedicated home route is allowed only if that fan-out misses the 2.5s budget on staging. |
| NFR-4 | The app stays usable at a 360pt wide portrait width. Landscape is not a designed layout. |
| NFR-5 | Touch targets are at least 48 logical pixels. Text scales with the OS text-size setting up to the largest size that keeps Home readable. Confirm actions expose a `Semantics` label. |
| NFR-6 | First release supports the phones the pinned Flutter stable toolchain supports, with a floor of iOS 16 and Android 8 (API 26). Tablets open the phone layout. Touch targets are at least 48 logical pixels. |
| NFR-7 | Crash and API failures are visible to the operator as an error state. A crash reporter may be added only if it scrubs tokens and phone numbers before send. |
| NFR-8 | Push registration and send are idempotent. Two workers must not produce two “is offline” notifications for the same router transition. |

---

## 10. Security

This app inherits the admin threat model in `docs/design/2026-08-03-syntropy-security-design.md`.

| Threat | Control |
| :--- | :--- |
| Stolen phone | Biometric gate optional; refresh token in the secure store; sign-out revokes the Core refresh token; short-lived access token |
| Cashier or agent token reused | App refuses the role before Home |
| Org mix-up | Every request carries the member access token; Core already scopes by `org_id` |
| Push token theft | Token can only address a notification. Copy has no credentials. Dead tokens are removed |
| Lock-screen disclosure | Notification text is site and router only |
| Secret exfiltration | The app never calls credential-read routes. Settings screens for gateway keys are not built |
| Over-extend by a mis-tap | Minute cap 1440, confirm sheet, single in-flight request |

Owner and admin can still extend or revoke a real customer. That power matches the web. The audit log remains the detective control.

---

## 11. Analytics and operations

First release events, without customer phone or token values:

| Event | Why |
| :--- | :--- |
| `app_open` | Is the install used |
| `home_loaded` with duration | G2 |
| `push_opened` with `down` or `back` | G1 actually brings them in |
| `kick_confirmed`, `extend_confirmed`, `revoke_confirmed` with success or Core error code | J3 and J4 |
| `role_rejected` | Cashier installs |

Distribution for the first build is TestFlight and Play internal testing against the staging Core. Production store release waits until J1 and J3 pass on staging with a real device on each platform. The production API origin is the same host the web admin uses (`https://syntropy.com.ng` today). A staging origin is a build-time setting, not a switch inside the production binary.

---

## 12. Test plan (requirements level)

| Layer | What |
| :--- | :--- |
| Unit | Domain rules: kobo to naira, Lagos “today” bounds, phone normalization, role gate, extend minute bounds, notification copy. No Flutter binding required. |
| Widget | Home, confirm sheets, and the role-rejected screen, with Riverpod overrides and `mocktail` repositories |
| Contract | Data sources for login, revenue, sites, sessions, kick, customer search, extend, and revoke against recorded Core fixtures |
| Device | `integration_test` sign-in on an emulator, plus J1–J5 on one physical iPhone and one physical Android, including background push, biometric on, airplane mode, and a viewer account |
| API | Device register/delete and the outage push idempotency, including a dead-token delete |

No browser pass of the web admin is a substitute for the device pass. No live customer router is required: staging can mark a router stale.

---

## 13. Release slices

Build in this order so each slice is usable on a device before the next one starts.

| Slice | Ships | Proves |
| :--- | :--- | :--- |
| **S1** | Sign in, role gate, Home, Sites, Sessions read, Payments read, Account sign-out | J2 and J5 without push |
| **S2** | Customer search, entitlement detail, extend, revoke, kick | J3 and J4 |
| **S3** | Device registry, outage push, deep link | J1 |

S1 is an internal build. The store release is S3.

---

## 14. Resolved choices

These were the forks most likely to be re-litigated during the build. They are decided here.

| Question | Decision |
| :--- | :--- |
| Native, PWA, or WebView? | Flutter stable app in `apps/pulse`. The web admin stays the desk. |
| State and structure? | Feature-first layers. Riverpod, go_router, freezed DTOs, Dio. Domain rules stay free of Flutter. |
| Who is it for? | Owner, admin, viewer. Agents stay on the web desk. |
| How much of `/admin` is copied? | The operate journeys in §4.2 only. |
| What wakes the phone? | Site down and site back. Sales pings wait. |
| Where do secrets go? | They do not. Gateway and RADIUS secrets stay on the web. |
| What is the product called? | Syntropy Pulse, the suite name for operator telemetry. |

---

## 15. Approval

Reply with changes, or approve this document. After approval, the next artifact is an implementation plan for S1–S3. No mobile project is created before that approval.
