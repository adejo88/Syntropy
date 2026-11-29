# Authula identity module — implementation plan

| Field | Value |
|---|---|
| Date | 29 November 2026 |
| Status | Plan only. No production adoption. |
| Product requirements | `docs/prd/2026-11-29-authula-identity-prd.md` |
| System specification | `WISP_Billing_SaaS_Master_System_Specification_Go_Revised.md` §4.1, §21.1–§21.6, §26.1, §26.3, §26.6 item 1 |
| Pinned Authula | `github.com/Authula/authula` **v1.51.0** (`5011dcf7`), Apache-2.0, `go 1.27.4` |
| First release that counts | Phase A and Phase B, with the provider flag still `local` |

> **Implementation update:** Authula is now the default and only staff session
> issuer. `local` is an explicit migration/rollback path and still validates
> isolated agent/support credentials. In Authula-only mode, legacy member tokens
> are rejected and legacy password/TOTP verification is used only to establish an
> Authula identity link. The historical phase descriptions below document the
> original rollout plan. No production deployment or completed sustained-load
> result is implied.

This plan introduces one application-owned identity seam and, only after a proof, an Authula adapter behind it. It is the first module of the modular monolith. It does not move any other bounded context.

Authula is not approved by writing this plan. Adoption is the Phase C decision. If a mandatory gate fails, the work stops on the local adapter and the API keeps today's login behavior.

## 1. Purpose and non-goals

### Purpose

Staff and platform users sign in through one Go interface, `identity.Provider`. The first implementation is the code that already runs. Authula, if the proof passes, becomes the store for their passwords, email verification, authentication sessions, refresh rotation, TOTP secrets, and signing keys. Syntropy PostgreSQL remains the store for tenants, memberships, roles, and permissions.

The seam is the modular-monolith increment. Later modules follow the same rule: one public service, private storage, and a composition root in `cmd/api`.

### Non-goals

- No edit to billing, ledger, access, vouchers, network, catalog, subscribers, notifications, or reporting, except the identity call sites listed in Phase B.
- No Ent, Atlas, sqlc, or Asynq.
- No Authula Organizations, Access Control, or API Key plugin. A global Authula role grants nothing. PRD §6.3 and §17.2 POC-14 are answered here as **rejected for this plan**.
- No subscriber customer-account passwords, guest-purchase claims, or sales-agent phone/PIN login. Those routes stay as they are. They are not Authula users and the interface has no method that accepts them.
- No verified-registration saga, staff-invitation product, Flutter storage change, or OpenAPI shape change in this plan. The PRD sequences those after the seam (PRD §19 steps 3, 7, and 8). They need their own plans.
- No live membership query on every request beyond what the process does today. See the revocation gap in section 9.
- No mount of Authula's HTTP routes on the public Chi router. `/v1/auth/login`, `/v1/auth/refresh`, `/v1/auth/logout`, `/v1/auth/switch-org`, and `/v1/auth/agent/login` keep their paths and JSON.

## 2. Current behavior to preserve

Citations are the code, which wins where a document disagrees. The low-level design (`docs/design/lld/2026-08-03-syntropy-lld-critical-modules.md` Module 1) describes RS256, a `Service` interface, and Redis rate limits. The running code is HS256, a concrete `auth.Service`, and an in-process lockout. Preserve the code.

| Behavior | Where it lives | What must stay true through Phase B |
|---|---|---|
| Email and bcrypt password | `services/api/internal/auth/service.go` `LoginCode` (lines 142–163). `HashPassword` uses `bcrypt.DefaultCost` (line 347). | Wrong password and unknown email both become `ErrInvalidCredentials`. The client sees `AUTH_UNAUTHORIZED` / "Invalid credentials" (`handler.go` lines 101–116). |
| Membership selection | `syntropy_login_membership` in `services/api/migrations/000058_rls.up.sql` (line 52). Called from `LoginCode` (service.go lines 181–202). | One active membership on an active organization. Outcome `org_not_active` is audited and still shown to the client as invalid credentials. |
| Platform flag | `LoginCode(..., allowPlat)`. `handler.go` line 84 sets `allowPlat` only for an admin origin. `issuePair` (service.go lines 205–211) sets `plat` only when `allowPlat` and `users.is_platform_admin`. | A tenant-host login of a platform admin stays `plat=false`. |
| TOTP at login | `services/api/internal/auth/totp.go`. Secrets are KMS-encrypted columns on `users` from `migrations/000072_platform_mfa.up.sql`. `LoginCode` returns `ErrMFARequired` or `ErrMFAInvalid` (service.go lines 163–173). | Enabled TOTP with an empty code is `MFA_REQUIRED`. A bad code is `MFA_INVALID` and counts toward lockout. |
| Access token | `services/api/internal/auth/tokens.go` `IssueAccessFull` and `signAccess` (lines 86–157). Algorithm is `jwt.SigningMethodHS256` only (line 151). Parser rejects any other method (lines 159–172). | Claims keep `user_id`, `org_id`, `role`, `typ`, `email`, `plat`, `sup`, issuer, audience, `jti`. `plat` and `sup` cannot both be true (`support_token_test.go`). |
| Refresh rotation | `service.go` `Refresh` (lines 244–331). Opaque token, hash stored on `refresh_tokens`, `SELECT … FOR UPDATE`, revoke, insert the next hash. Live user, member, and org status come from `syntropy_refresh_member`. | Reuse of an already-revoked refresh fails. The code does **not** revoke the rest of that user's refresh family. The local adapter keeps that behavior. Family revocation is an Authula proof item, not a silent change to local refresh. |
| Logout | `service.go` `Logout` (lines 334–344). Empty refresh is success. | Cookie and JSON logout both remain. |
| Cookies | `services/api/internal/auth/cookie.go`. Name `syntropy_refresh`, path `/v1/auth`, HttpOnly, Secure except plain-http local admin, SameSite Strict, no Domain. Set only when `WantsRefreshCookie` (admin origin, or missing Origin plus `X-Syntropy-Client`). | Tenant-host login still returns `refresh_token` in JSON and does not set the cookie. Platform login still omits the JSON refresh when the cookie is set (`handler.go` `writeTokens`). |
| Org switch | `services/api/internal/orgs/handler.go` `SwitchOrg` calls `auth.Service.SwitchOrg` (service.go lines 115–131). Always `allowPlat=false` (handler comment at line 276). | Inactive membership and inactive org still fail. Switching never mints `plat=true`. |
| Support token | `tokens.go` `IssueSupportAccess` (lines 111–136). 15 minutes, role viewer, `sup=true`, `plat=false`, no refresh. Caller is `services/api/internal/platformadmin/orgs.go` line 212. | Stays on `auth.TokenService`. It is a support grant, not an Authula session. The local validator must still parse it. |
| Agent token | `IssueAccessTyped(..., "agent")`. Route `POST /v1/auth/agent/login` in `services/api/internal/agents/handler.go`. | Untouched. `ValidateAccess` on the local adapter must still accept `typ=agent` so agent middleware does not break. |
| Lockout | In-process, in `auth.Handler.Login` (`handler.go` lines 54–81, test `lockout_test.go`). Five failures lock the normalized email. IP throttle uses `loginLimit`. | Stays in the HTTP handler. It is not moved into the provider and not replaced by Authula's rate limiter in this plan. |
| Audit | `auth.Service.RecordAudit` (`service.go` lines 50–54) from the login, refresh, and logout handlers. Actions `auth.login` and the existing refresh/logout actions. Failed login is platform-scoped and written before the response. | The adapter writes no audit row. The handler keeps these events. |
| Active user | `middleware.RequireActiveUser` reads `users.status` (`active_user.go` lines 24–45). Wired after `Authenticate` in `cmd/api/main.go` line 531. | A disabled user fails the next request. This check stays in middleware and keeps using PostgreSQL. |
| Routes | `cmd/api/main.go` lines 312–314 and 534: `POST /v1/auth/login`, `/auth/refresh`, and under the authenticated group `/auth/switch-org`. Logout is `POST /v1/auth/logout` (`openapi/openapi-v1.yaml`). | Paths, status codes, and error codes above stay stable through Phase E. |
| Web and Pulse | `apps/web/src/app/login/page.tsx` posts `/v1/auth/login`. `apps/web/src/lib/platform-session.ts` calls login, refresh, and logout. `apps/pulse/lib/core/http/auth_interceptor.dart` stores bearer access and refresh strings. | No client edit in this plan. Clients keep working while tokens remain bearer strings plus the existing cookie. |
| Customer accounts | `customeraccounts.NewHandler` in `cmd/api/main.go` line 257. Separate password store. | No identity method accepts a customer-account id. |

`users` and `org_members` already exist (`migrations/000001_phase0_core.up.sql` lines 33–57). `users.email` is `CITEXT`. Roles in code are `owner`, `admin`, `cashier`, `viewer` (`auth/roles.go`).

## 3. Target module

### Package layout

```text
services/api/internal/identity/          public types and Provider. Imports no auth package and no Authula.
services/api/internal/identity/local/    local adapter. Imports identity and auth.
services/api/internal/identity/authula/  created in Phase D only after Phase C passes. Imports identity and Authula.
labs/authula-proof/                      Phase C module with its own go.mod. Not imported by services/api.
```

`cmd/api` is the only production composition root that constructs an adapter. `cmd/worker` does not. `cmd/provision-admin` keeps calling `auth.HashPassword` and does not construct Authula.

There is no import cycle: `identity` does not import `auth`; `identity/local` imports both; `auth` may import `identity` for the handler injection in Phase B.

### Public types

These types live in `services/api/internal/identity/identity.go`. They contain no Authula struct and no `auth.Claims` type.

```go
package identity

type ProviderName string

const (
    ProviderLocal  ProviderName = "local"
    ProviderAuthula ProviderName = "authula"
)

// Principal is the authenticated staff, platform, support, or agent actor.
// Role, Plat, and Sup are echoes of the token for handler selection.
// They are not authorization. Callers still load membership from PostgreSQL
// where they already do.
type Principal struct {
    Provider   ProviderName
    UserID     uuid.UUID
    OrgID      uuid.UUID
    Role       string
    Email      string
    Typ        string // "member" or "agent"
    Plat       bool
    Sup        bool
    SessionID  string // empty for the local HS256 token, which has no server session id
    AuthTime   time.Time
}

type Session struct {
    AccessToken  string
    RefreshToken string
    ExpiresIn    int
    Principal    Principal
}

type LoginCommand struct {
    Email     string
    Password  string
    TOTPCode  string
    AllowPlat bool
}

type RefreshCommand struct {
    RefreshToken string
    AllowPlat    bool
}

type SwitchCommand struct {
    UserID uuid.UUID
    OrgID  uuid.UUID
    Email  string
}

type StepUpCommand struct {
    UserID     uuid.UUID
    Action     string
    TargetID   string
    TOTPCode   string
}

type StepUp struct {
    ID        uuid.UUID
    ExpiresAt time.Time
}

type Provider interface {
    Login(ctx context.Context, cmd LoginCommand) (Session, error)
    Refresh(ctx context.Context, cmd RefreshCommand) (Session, error)
    Logout(ctx context.Context, refreshToken string) error
    ValidateAccess(ctx context.Context, raw string) (Principal, error)
    SwitchOrganization(ctx context.Context, cmd SwitchCommand) (Session, error)
    RevokeUser(ctx context.Context, userID uuid.UUID) error
    RevokeMembership(ctx context.Context, userID, orgID uuid.UUID) error
    StartStepUp(ctx context.Context, cmd StepUpCommand) (StepUp, error)
    VerifyStepUp(ctx context.Context, cmd StepUpCommand) (StepUp, error)
    UserIDBySubject(ctx context.Context, subject string) (uuid.UUID, error)
}
```

`SwitchOrganization` is on the interface because `orgs.Handler` issues a session today. Leaving that call on `auth.Service` would leave a second session issuer.

Sentinel errors in the same package: `ErrInvalidCredentials`, `ErrMFARequired`, `ErrMFAInvalid`, `ErrInvalidRefresh`, `ErrOrgNotActive`, `ErrMemberInactive`, `ErrUserDisabled`, `ErrNotLinked`, `ErrStepUpUnsupported`, `ErrProviderUnavailable`. The HTTP handlers map them to the codes already returned. `ErrStepUpUnsupported` is not mapped to a new public error in this plan, because no route calls step-up yet.

### What each adapter does

**Local adapter** (`identity/local.Adapter`) holds `*auth.Service` and `*auth.TokenService`.

| Method | Local behavior |
|---|---|
| `Login` | `auth.Service.LoginCode`. Copy the token pair into `Session`. `Provider` is `local`. |
| `Refresh` | `auth.Service.Refresh`. |
| `Logout` | `auth.Service.Logout`. |
| `ValidateAccess` | `TokenService.ParseAccess`. Rejects anything that is not HS256, which is already the parser's rule. |
| `SwitchOrganization` | `auth.Service.SwitchOrg`, which always passes `allowPlat=false`. |
| `RevokeMembership` | `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND org_id = $2 AND revoked_at IS NULL`. Does not delete access JWTs. That matches today: access tokens die by expiry, refresh dies by revoke. |
| `RevokeUser` | Same update without the org predicate. |
| `StartStepUp`, `VerifyStepUp` | Return `ErrStepUpUnsupported`. No route calls them. Action-bound step-up does not exist in the current handlers. Inventing a grant table here would change the product. |
| `UserIDBySubject` | Return `ErrNotLinked` until Phase D. |

**Authula adapter** is specified in Phase D. It is not compiled into `services/api` before that phase.

**Dispatcher** (`identity.Dispatch`), added in Phase D and selected by config in Phase E:

- `ValidateAccess` looks at the JWT header `alg` and `iss` only. `HS256` goes to local. `EdDSA` goes to Authula. Any other `alg` fails closed. The dispatcher never tries the other key.
- `Login` uses Authula only when `SYNTROPY_IDENTITY_PROVIDER=authula` **and** the email already has a link row. Everyone else stays on the local adapter, including every current user.
- Agent tokens (`typ=agent`) and support tokens (`sup=true`) are always local HS256. The Authula adapter returns `ErrInvalidCredentials` if asked to mint one.

### Import rule

| Importer | May import |
|---|---|
| Any package under `services/api/internal` except `identity/authula` | `internal/identity` (the parent package only) |
| `services/api/cmd/api` | `internal/identity` and `internal/identity/local` |
| `services/api/internal/identity/local` | `internal/auth` |
| `services/api/internal/identity/authula` and `labs/authula-proof` | `github.com/Authula/authula` |
| Every other package | neither `identity/local`, nor `identity/authula`, nor `github.com/Authula/authula` |

`payments`, `fleet`, `agents`, `customeraccounts`, `platformadmin`, and `orgs` do not import Authula. `orgs` may import `internal/identity` in Phase B for `SwitchOrganization` only. `platformadmin` keeps `IssueSupportAccess` on `auth.TokenService`.

Phase B adds `services/api/internal/identity/imports_test.go`, a `go/parser` walk of `services/api` (stdlib only, no new module dependency). The test fails on a forbidden import.

### Handler shape after Phase B

`auth.Handler` keeps cookies, lockout, rate limit, and audit. Its login, refresh, and logout methods call `identity.Provider` instead of `auth.Service.LoginCode`, `Refresh`, and `Logout`. `cmd/api` passes `local.New(authSvc, tokenSvc)`.

```text
POST /v1/auth/login
  auth.Handler lockout and audit
    -> identity.Provider.Login
      -> local.Adapter
        -> auth.Service.LoginCode
```

Middleware `Authenticate` calls `Provider.ValidateAccess` and stores `identity.Principal`. `middleware.Principal` continues to expose user id, org id, role, typ, plat, and sup, filled from that value, so `RequireRoles`, `RequireTyp`, and `ForbidPlat` stay. `RequireActiveUser` still queries `users.status`.

## 4. Source of truth

| Concern | Owner | Evidence |
|---|---|---|
| Staff and platform password, email verification, reset | Authula, only after Phase C passes and only for linked users | Authula email/password plugin hashes with Argon2id (`core/services/argon2_password_service.go` in v1.51.0: time 1, 64 MiB, parallelism 4, 32-byte tag). Syntropy stores bcrypt. These are not the same record. |
| Authentication session and refresh for linked users | Authula `sessions` plus the JWT plugin's refresh store | Session service: create, get by token, delete, delete all by user (`core/services/session_service.go`). JWT refresh is a separate service (`plugins/jwt/services/refresh_token_service.go`). |
| Signing keys and JWKS | Authula JWT plugin | `plugins/jwt/services/key_service.go` generates Ed25519 and records algorithm `EdDSA`. JWKS route is `/.well-known/jwks.json` under Authula's base path (`plugins/jwt/routes.go`). |
| TOTP secret for a linked user who enrolled in Authula | Authula TOTP plugin | Plugin id is the TOTP plugin (`plugins/totp/plugin.go`). Current Syntropy secrets stay in `users.totp_*` until a user is migrated. This plan does not copy those ciphertexts. |
| Link from Authula subject to Syntropy user | Syntropy PostgreSQL | Phase D table below. Authula's `users.id` is not `public.users.id`. |
| `public.users`, `org_members`, roles, `is_platform_admin`, `platform_role` | Syntropy PostgreSQL | `000001_phase0_core.up.sql`, `000040_platform_admin.up.sql`, `000070_platform_console_reads.up.sql`. |
| Which org a session may act in | Syntropy, at login, refresh, and switch | `syntropy_login_membership`, `syntropy_refresh_member`, `SwitchOrg`. Authula's `organization_id` claim is not read as membership. The JWT plugin sets that claim on machine tokens (`plugins/jwt/services/token_service.go` `GenerateMachineToken`), not as a Syntropy membership proof. |
| Permission catalog, location scope, plan caps, support grants, break-glass | Syntropy application code and PostgreSQL | PRD §6.1. Unchanged. |
| Support access token | Syntropy `auth.TokenService.IssueSupportAccess` | No refresh, no Authula session. |
| Agent PIN and customer-account password | Existing `agents` and `customeraccounts` packages | Not linked. |
| Subscriber identity link | Out of this plan | PRD §9 `SubscriberIdentityLink` waits for a later plan. |
| Authula tables | Schema `authula` in a proof database, never `public` | v1.51.0 core Postgres migration creates unqualified `users`, `accounts`, `sessions`, and `verifications` (`migrations/core.go`, postgres branch). `Down` drops `users`. `DatabaseConfig` has `provider`, `url`, and pool fields only (`models/config.go` lines 67–73). There is no schema field. `authula.New` runs core and plugin migrations immediately and panics on failure (`auth.go` lines 54–131). |

### Link table (Phase D)

The PRD asks for an `IdentityMapping` with a provider name (`docs/prd/2026-11-29-authula-identity-prd.md` §9). A single nullable column on `users` cannot record the provider. The migration stores the same fact as a table, which is the nullable unique subject the seam asked for.

`services/api/migrations/000080_identity_links.up.sql`:

```sql
CREATE TABLE identity_links (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id),
    provider    text NOT NULL CHECK (provider = 'authula'),
    subject     text NOT NULL,
    linked_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, subject),
    UNIQUE (provider, user_id)
);
```

No backfill in the migration. A row is inserted only when a cohort migration, run by a later plan, links a person. Existing users stay unlinked and keep bcrypt.

Authula's own tables are not created by this migration. `golang-migrate` does not run Authula's `Migrator`.

## 5. Proof phase

Phase C is `labs/authula-proof`, a separate Go module so `services/api` stays on `go 1.25.0` until Security and Architecture accept the toolchain bump. Authula v1.51.0 declares `go 1.27.4` (`go.mod` on tag `v1.51.0`). Importing it from `services/api` before that decision fails the build.

The lab uses a disposable Postgres, no production DSN, and no copy of production passwords. It calls `authula.New` only inside that module. Plugins enabled for the proof: email/password, session, JWT, TOTP, rate limit. Organizations, access control, API keys, OAuth, and magic link stay disabled.

`authula.New` is not a safe production constructor until POC-02 passes. It migrates on startup and panics. The public API process must not call it on the Syntropy database in any phase that has not passed POC-02.

### Gates

Each gate is a Go test in `labs/authula-proof` or a written failure in `labs/authula-proof/RESULTS.md`. A written failure stops Phase D.

| Gate | How it is tested | Pass | Fail, and what stops |
|---|---|---|---|
| POC-01 Library and Chi | Mount `(*authula.Auth).Handler()` on a private `chi` mux at base path `/authula`. One test request hits a stub business handler with the actor from `GetActorFromRequest`. | Actor id is present and is not a Syntropy org role. | Standalone mode is recorded as the alternative. This plan does not then implement standalone. A follow-on plan is required. Library mode stays the only candidate. |
| POC-02 Schema isolation | Start from a database that already has `public.users` shaped like `000001_phase0_core.up.sql`. Connect Authula with a DSN whose `search_path` is only `authula` (lib/pq `options=-csearch_path=authula`, which is **not** documented by Authula; the test is the proof). Diff `public` before and after `New`. Call `DropCoreMigrations` and diff again. | `public.users` row count and columns are unchanged. Authula tables exist only in schema `authula`. `Down` drops `authula.users` only. Startup does not run DDL against `public`. | **Stop.** Do not construct Authula from `cmd/api`. The local adapter remains the identity provider. Record that v1.51.0 has no schema setting and that unqualified `CREATE TABLE users` plus `DROP TABLE users` can destroy Syntropy. |
| POC-03 Registration | Call the email/password sign-up, verify, and reset use cases or their HTTP handlers on the lab mux. | Duplicate sign-up and replay of a verification token are safe. Pending users are distinguishable. | Password reset and verification stay out of Syntropy routes. The adapter does not grow `Register` in this plan. |
| POC-04 Sessions and JWT | Sign in, refresh at `/token/refresh`, read JWKS, sign out through `CoreAPI.SignOut` (`core/api.go`). | Access token is EdDSA. Wrong `iss`, `aud`, `kid`, and `alg` fail. `alg=none` fails. | Do not issue EdDSA tokens from `cmd/api`. |
| POC-05 Refresh replay | Two concurrent refreshes with one refresh token, then a third use of the loser. | One successor works. Reuse of the loser invalidates that Authula session. | If reuse does not invalidate the session, Authula refresh is not turned on. Local refresh behavior stays as section 2 describes. |
| POC-06 MFA | Enroll TOTP, reject a replayed step, reject a used backup code. | Document whether trusted-device state can be disabled. Syntropy will not honor a trusted device as a step-up bypass (PRD §4). | Do not migrate `users.totp_*`. Login MFA stays on the local adapter. |
| POC-07 Tenant authorization | Two lab users, and a direct write of an Authula organization or role row if those plugins are present but disabled. | With the plugins disabled, no Authula API returns a Syntropy role. A hand-inserted Authula role is not read by the adapter. | This gate fails closed if the adapter would copy an Authula role into `org_members`. |
| POC-08 Revocation | `SessionService.DeleteAllByUserID`, then present the old access token. Also stop the lab process and present a token signed by a still-valid key. | Document the actual behavior: cookie session dead after delete; EdDSA access token still valid until `exp` unless the JWT blacklist is consulted. | If revocation of an access token requires a reachable Authula database on every request, record the latency and the outage result. Phase E must fail closed when that check cannot run. There is no fail-open. |
| POC-09 Password migration | Attempt to verify one known bcrypt hash with `Argon2PasswordService.Verify`. | Expected result is **failure**. The plan already forbids hash conversion (PRD §13.1). The test records the failure so nobody imports `password_hash` into `accounts.password`. | A pass would be a surprise and still would not authorize a silent copy. Security would have to accept it in a later plan. |
| POC-10 Abuse | CSRF cookie on the lab mux, rate-limit plugin, generic sign-in error for unknown email, log scan for the password fixture. | Negative tests fail closed. Logs do not contain the password, OTP, or refresh token. | Do not replace `auth.Handler` lockout with the plugin. |
| POC-11 Operations | Kill Postgres during `ValidateToken`. Take a dump of schema `authula` and restore it into an empty schema. | Login and refresh return a provider-unavailable error. Restore does not alter `public`. JWKS private key is in the dump; the test states where, and the runbook must treat that dump as a secret. | If the private key cannot be restored without the Authula process, record it. Exit then requires forced reauthentication, which the PRD allows (§22). |
| POC-12 Performance | 50 sign-in requests per second for 15 minutes and 200 local validations per second, on the lab, not production (PRD §15.1). | p95 validate ≤ 50 ms when validation does not call Authula. p95 login ≤ 1 s while Postgres is healthy. No replay test issues two live refresh tokens. | Adoption waits. The local adapter does not need this number. |
| POC-13 Exit | Delete the lab schema `authula` after copying `identity_links` rows to a file. Local bcrypt login of an unlinked user still works. | Business tables unchanged. Linked users without a remaining bcrypt secret are listed as stranded. | If the test cannot list stranded users, cutover is blocked. |
| POC-14 Plugins | Read-only. Do not enable Organizations, Access Control, or API Keys. | Written rejection in `RESULTS.md`: membership and permissions stay in PostgreSQL and `auth/roles.go`. | A later ADR may reopen one plugin. This plan will not. |

POC-09 is expected to fail the bcrypt check. That failure is a successful proof of the migration rule, not a failed gate. The gate fails only if someone treats the failure as permission to copy hashes anyway.

### Programmatic API gap

`authula.New` returns `*Auth` with `Handler()`, `Api` (`GetMe`, `SignOut`), `GetActorFromRequest`, and `DB()`. Email/password sign-in is `plugins/email-password/usecases.NewSignInUseCase`, whose constructor takes services the public `Auth` value does not document as stable getters. Phase C must show one supported way to sign in, refresh, and validate without mounting those routes on Syntropy's public router:

1. Preferred: a public Go method on `*Auth` or a documented service lookup that returns the sign-in use case.
2. Acceptable: the adapter calls the lab mux in-process (`httptest` against `Handler()`) and translates the status code into `identity` errors.
3. Not acceptable: copying Authula use-case source into `services/api`, or mounting `/email-password/sign-in` on `/v1`.

If neither 1 nor 2 works, Phase D is blocked. The local adapter still ships.

### Go version and driver

| Fact | Source | Plan |
|---|---|---|
| Syntropy API is `go 1.25.0` and uses `pgx` | `services/api/go.mod` | Unchanged in Phases A, B, and D's compile of `cmd/api` until Phase E is approved. |
| Authula v1.51.0 is `go 1.27.4` and opens Postgres with `database/sql` and `lib/pq` | `go.mod`, `internal/bootstrap/database.go` lines 76–77 | Separate pool. It cannot share a `pgx.Tx` or the session GUCs set in `internal/platform/db`. Authula tables must not be under Syntropy RLS. The mapping table is written by the Syntropy pool, not by Authula's pool. |
| License Apache-2.0 | `LICENSE` on v1.51.0 | Compatible with a library embed. Record the tag in `go.mod` of the lab module with an exact version, not `latest`. |

## 6. Implementation phases

Each phase leaves `cmd/api`, `cmd/worker`, hub-agent, and `apps/web` deployable. The default provider is `local`. Production behavior does not change until Phase E, and Phase E does not start unless every mandatory gate has passed.

### Phase A — interface and local adapter

**Change.** Add the `identity` package and the local adapter. Wire `cmd/api` to construct the adapter and pass it into `auth.Handler`, which calls it for login, refresh, and logout. Cookie, lockout, audit, and JSON stay in the handler. Routes stay registered where they are.

**Files.**

- Add `services/api/internal/identity/identity.go`
- Add `services/api/internal/identity/local/adapter.go`
- Add `services/api/internal/identity/local/adapter_test.go`
- Edit `services/api/internal/auth/handler.go` so `Login`, `Refresh`, and `Logout` call the provider
- Edit `services/api/cmd/api/main.go` to construct `local.New` next to the existing `auth.NewService` (today lines 145–147 and 240)

**Schema.** None.

**Tests.**

- Adapter login copies a bcrypt success into `Session` and sets `ProviderLocal`.
- Unknown email and bad password are `ErrInvalidCredentials`.
- TOTP enabled with an empty code is `ErrMFARequired`.
- Refresh rotates one `refresh_tokens` row and rejects the spent token.
- Logout of an empty string succeeds.
- `ValidateAccess` accepts a current HS256 member token and an agent token, and rejects a token signed with a different method.
- `SwitchOrganization` of an inactive member returns `ErrMemberInactive` and does not set `Plat`.
- `UserIDBySubject` returns `ErrNotLinked`.
- `StartStepUp` returns `ErrStepUpUnsupported`.
- Existing `auth` cookie, lockout, support-token, and org-status tests pass unchanged.

**Done when.** `go test ./internal/identity/... ./internal/auth/...` passes, and a login through `auth.Handler` still returns the current status codes. `git grep` of `github.com/Authula/authula` in `services/api` is empty.

### Phase B — callers and the import fence

**Change.** Staff and platform session issue and validation go through `identity.Provider`. Agent issuance, support issuance, and password hashing for new users stay on `auth`.

**Call sites to move.**

| Call site | Now | After |
|---|---|---|
| `auth.Handler` login, refresh, logout | Done in Phase A | Stays |
| `services/api/internal/orgs/handler.go` `SwitchOrg` (call at line 244) | `h.auth.SwitchOrg` | `identity.Provider.SwitchOrganization` |
| `services/api/internal/platform/middleware/auth.go` `Authenticate` (line 23) | `tokens.ParseAccess` | `Provider.ValidateAccess`, then the same context keys |

**Call sites that stay.**

| Call site | Why it stays |
|---|---|
| `platformadmin/orgs.go` `IssueSupportAccess` | Support grant. Still HS256, `sup=true`, no refresh. |
| `agents` handler `POST /v1/auth/agent/login` | Different principal. Not an Authula user. |
| `orgs/service.go` and `platformadmin/service.go` `auth.HashPassword` | User creation stays bcrypt until a later registration plan. |
| `platformadmin/mfa.go` updates of `users.totp_*` | Current TOTP store. Not moved. |
| `customeraccounts` | Subscriber passwords. |
| `cmd/provision-admin` | Still hashes a bootstrap password with bcrypt. |
| `cmd/worker` | No staff token parsing. |

**Files.**

- Edit `orgs/handler.go` and `platform/middleware/auth.go`
- Edit `cmd/api/main.go` so the same `Provider` value is passed to the org handler and to `Authenticate`
- Add `services/api/internal/identity/imports_test.go`
- Adjust `middleware/auth_test.go` and `orgs/switch_test.go` to construct `local.Adapter`

**Schema.** None.

**Tests.**

- The import test walks `services/api` with `go/parser`. It fails if any file outside `internal/identity/authula` imports `github.com/Authula/authula`, or if any file outside `cmd/api` and `internal/identity/local` imports `internal/identity/local`.
- Cross-org switch test still returns the current denial (`customeraccounts/rls_test.go` already covers login and switch and must keep passing).
- Agent login test still receives `typ=agent` and `RequireTyp("member")` still rejects it.
- Support token still parses, with `sup=true` and `plat=false`.

**Done when.** Those tests pass and no domain package imports Authula. Deployables are unchanged: same routes, same tokens.

### Phase C — proof, not production

**Change.** Add `labs/authula-proof` with its own `go.mod` requiring `github.com/Authula/authula v1.51.0`. Implement the gate tests in section 5. Write `labs/authula-proof/RESULTS.md` with pass or fail for each gate, the exact commit `5011dcf7`, and the Go toolchain used.

Do not edit `services/api/go.mod`. Do not add the dependency to the API module. Do not point the lab at a production or shared development database that contains Syntropy `public.users`.

**Schema.** The lab creates schema `authula` in a disposable database. Syntropy migrations are not applied there except the POC-02 fixture of a `public.users` table.

**Done when.** `RESULTS.md` exists. Either every mandatory gate passes, or the first failing gate is written down and Phases D and E are marked blocked in that file. Phase A and Phase B remain the shipped identity module.

### Phase D — adapter, link table, dual-read

**Starts only if** POC-01, POC-02, POC-04, POC-05, POC-07, POC-08, POC-11, and POC-13 passed, and POC-09 confirmed bcrypt is not accepted.

**Change.** Add the Authula adapter behind the interface. Add the link table. Add a dispatcher that selects the validator by `alg` and `iss`. `cmd/api` still defaults to the local adapter and does not call `authula.New`.

The adapter is compiled into `services/api` only in this phase, which is also the phase that bumps `services/api/go.mod` to the toolchain Authula requires. That bump is part of the review, not a side effect. If the bump is refused, the adapter stays in `labs/authula-proof` and this phase stops.

**Files.**

- Add `services/api/migrations/000080_identity_links.up.sql` and `.down.sql`
- Add `services/api/internal/identity/authula/adapter.go` and `adapter_test.go`
- Add `services/api/internal/identity/dispatch.go`
- Edit `services/api/internal/platform/config/config.go` with `IdentityProvider` defaulting to `local`, and `AuthulaDatabaseURL`, `AuthulaBasePath` (`/authula`), issuer, and audience. Empty URL means the Authula adapter is not constructed.
- Do not call `authula.New` from `cmd/api` in this phase. Tests construct it against a disposable schema.

**Dispatcher rules.**

- HS256 with the Syntropy issuer: local `ParseAccess`.
- EdDSA with the Authula issuer: Authula validate. On Authula database error, return `ErrProviderUnavailable`. The HTTP layer maps that to `503` and does not fall through to HS256.
- Linked user and flag still `local`: login stays bcrypt. The flag is not honored until Phase E.
- Shadow mode, off by default (`SYNTROPY_IDENTITY_SHADOW=0`): when a lab user is linked, the test process checks the password with both adapters and records agreement. It returns the local session only. Shadow mode is a test flag, not a production double-write of passwords.

**Tests.**

- Migration test: two links for one user and provider fail; two users with one subject fail; `public.users` email uniqueness is unchanged.
- Dispatcher: an HS256 token never reaches the Authula validator; an EdDSA token never reaches `ParseAccess`.
- Adapter unit test with a fake of the small client interface the proof selected (Go method or in-process handler). The test does not need a live Authula when the client is faked. One integration test, build-tagged `authula`, runs against disposable Postgres and is not part of the default `go test ./...` until the toolchain bump is accepted.
- Unlinked user login does not insert `identity_links` and does not call Authula.

**Done when.** Default `go test` for `services/api` passes with Authula not constructed, the link migration applies on a fixture database, and `cmd/api` still starts with no `AuthulaDatabaseURL`.

### Phase E — flag, revocation, rollback

**Starts only if** Phase D is done and Operations has accepted the backup note from POC-11.

**Change.** `SYNTROPY_IDENTITY_PROVIDER=authula` constructs Authula at process start, using a DSN whose search path is schema `authula` only, and only when POC-02 still describes that DSN as safe. Login of a **linked** user uses the Authula adapter. Login of everyone else uses local. `ValidateAccess` uses the dispatcher from Phase D.

Revocation check for an EdDSA access token: if POC-08 showed that `Delete` does not make `ValidateToken` fail before `exp`, the adapter also checks the session or blacklist API the proof recorded. If that check errors, the request is `503`, not `200`. HS256 validation does not call Authula, so an Authula outage does not log out today's staff.

Rollback is `SYNTROPY_IDENTITY_PROVIDER=local` and a restart. The process stops calling `authula.New`. `identity_links` rows stay. EdDSA access tokens are still accepted until the longest access TTL the proof recorded (Authula default must be read in the proof; Syntropy's current access TTL is the `JWTAccessTTL` config, 15 minutes in the low-level design and whatever `config` sets now). After that window, a follow-up config `SYNTROPY_IDENTITY_ACCEPT_EDDSA=0` rejects EdDSA. Refresh tokens that Authula issued fail closed. Users who still have `users.password_hash` log in locally. Users whose only secret is in schema `authula` are stranded until an administrator sets a bcrypt password through the existing admin path. The rollback drill prints that set:

```sql
SELECT u.id, u.email
FROM identity_links l
JOIN users u ON u.id = l.user_id
WHERE l.provider = 'authula'
  AND (u.password_hash IS NULL OR u.password_hash = '');
```

Today every `users.password_hash` is `NOT NULL` (`000001`). The stranded set is empty until a later migration allows a null hash. This plan does not make the column nullable. Cutover therefore cannot delete bcrypt hashes. A linked user keeps both secrets until a later plan removes bcrypt. That is the exit path: turn the flag off, keep the hashes, stop Authula writes.

**Files.**

- Edit `cmd/api/main.go` to honor the flag
- Add `services/api/internal/identity/dispatch_test.go` cases for the flag and for provider-down
- Add `docs/ops` only if Operations asks. This plan does not add a runbook file. The drill steps are the SQL and the flag above.

**Schema.** None beyond `000080`.

**Tests.**

- Flag `local`: linked user still uses bcrypt; Authula is not constructed when the URL is empty.
- Flag `authula` in the build-tagged integration test: linked user gets an EdDSA access token; unlinked user gets HS256; agent login is still HS256.
- Authula database down: linked login returns unavailable; unlinked login still returns HS256; an in-flight HS256 request still validates.
- Rollback: after the flag returns to `local`, a new login for a user with bcrypt is HS256, and the `identity_links` row is still there.

**Done when.** The rollback drill has been run on the disposable database, the stranded-user query has been run, and Security has a written adoption note. Until that note exists, the shipped default remains `local`.

## 7. Phase summary

| Phase | Schema | User-visible change | Deployable after |
|---|---|---|---|
| A | None | None | Yes. Local adapter behind the same routes. |
| B | None | None | Yes. Switch-org and middleware use the interface. |
| C | Disposable lab only | None | Yes. Lab is not in the API image. |
| D | `identity_links` | None while the flag stays `local` | Yes, if the Go bump is accepted. Otherwise stop. |
| E | None | Linked users, only after the flag is turned on | Yes. Flag defaults to `local`. |

Phases A and B are a complete delivery. They are the modular identity boundary. Phases C through E are the Authula decision and must not be started inside the Phase A or Phase B review.

## 8. OpenAPI and clients

No OpenAPI edit in Phases A through D. Both copies stay as they are:

- `services/api/openapi/openapi-v1.yaml`
- `docs/api/openapi-v1.yaml`

Paths that stay: `/v1/auth/login`, `/v1/auth/refresh`, `/v1/auth/logout`, `/v1/auth/agent/login`, `/v1/auth/switch-org`. Error codes that stay: `AUTH_UNAUTHORIZED`, `AUTH_INVALID_REQUEST`, `MFA_REQUIRED`, `MFA_INVALID`, `RATE_LIMITED`, `ACCOUNT_LOCKED`.

Phase E adds one response only if the build-tagged test shows Authula can be down: `503` with code `AUTH_PROVIDER_UNAVAILABLE` on login and refresh for a linked user. That is an OpenAPI change in both mirrors, done in the Phase E review, not before. Bearer access tokens remain opaque strings to the client. Pulse (`auth_interceptor.dart`) and the web login page do not branch on algorithm.

Cookie name, path, and SameSite stay. Authula's own cookie configuration (`models/config.go` `SessionConfig`) is not the Syntropy cookie. The handler keeps writing `syntropy_refresh` from the refresh token the provider returns. If the proof shows Authula returns only a cookie and no refresh string, Phase E is blocked until the adapter can read that refresh value server-side without putting Authula's cookie name on the public API.

CSRF for the platform cookie stays on today's SameSite Strict and same-origin proxy. This plan does not add a CSRF token. POC-10 records whether that is enough for the platform host. A gap becomes a follow-on, not a silent Authula CSRF middleware on tenant routes.

## 9. Risks

**Schema collision.** Authula v1.51.0 creates `public.users` if the search path is `public`, and `DropCoreMigrations` drops `users`. Syntropy's `users` table is the tenant identity root. POC-02 is a hard stop. The API process never calls `authula.New` against the application DSN.

**Separate pools and RLS.** Authula uses `lib/pq`. Syntropy sets tenant GUCs on the pgx pool. Authula must not see those GUCs and must not be granted Syntropy table rights. The database role in the Authula URL is a new role with `USAGE` on schema `authula` only. Creating that role is an operations change paired with Phase E, not a migration in `000080`.

**Bcrypt and Argon2id.** No conversion. Unlinked users stay on bcrypt. Linked users keep bcrypt so rollback works. A later plan may drop bcrypt only after the stranded-user query is empty and the exit drill has been repeated.

**Revocation SLO.** The specification says a disabled membership takes effect on the next protected request, with no access-token grace (§21.3 and PRD §6.2). Today's `Authenticate` does not reload `org_members`. It reloads `users.status` only, and refresh reloads membership. This plan does not close that gap, because closing it is authorization work in every handler, not an Authula integration. Phase E fails closed for Authula session revocation of EdDSA tokens. HS256 membership behavior stays as it is. A later authorization plan owns the live membership check.

**Step-up.** §21.2 requires fresh step-up for secret reveal, exports, role changes, connector enrollment, refunds, and sensitive router actions. The current handlers do not issue action-bound grants. `StartStepUp` returns `ErrStepUpUnsupported` so the gap stays visible. Wiring those routes is outside this plan. Trusted devices, if Authula enables them by default, are turned off in the lab config. They must not skip step-up.

**MFA store.** Platform MFA writes `users.totp_ciphertext` (`platformadmin/mfa.go`). Those secrets are not exported into Authula. A linked user who still has local TOTP is verified by the local adapter. Moving enrollment is a later plan after POC-06.

**In-memory lockout.** `accountLockout` is per process (`lockout_test.go`). Two API replicas do not share it. This plan does not claim to fix that. Authula's rate-limit plugin is not a drop-in replacement until POC-10 says it is shared across replicas.

**Support and agent tokens.** Dual-read must not send them to Authula. The dispatcher treats non-EdDSA as local. Tests in Phase B and Phase D cover `sup` and `typ=agent`.

**Provider outage.** EdDSA validation that needs Authula's database fails closed with `503`. It does not accept the token because the signature happens to be well formed if the proof showed a revocation lookup is required. HS256 keeps working so the flag can be turned off.

**Secrets.** Authula JWT private keys and session tokens are secrets. Lab logs are scanned in POC-10. The Authula DSN is not committed. Example secrets in Authula's own `.env.example` are not copied into `deploy/`.

**Go toolchain.** Bumping `services/api` from 1.25.0 to 1.27.4 is a Phase D review item. It is not done early to "be ready".

**Hooks.** Authula hooks can run custom code (`README` hooks section, `auth.go` `RegisterHook`). This plan registers none. A hook must not write Syntropy business tables or call a provider inside Authula's transaction (PRD §12.4).

## 10. Packages this plan will not edit

These trees are out of scope for every phase. A phase that seems to need one of them is the signal to stop and split a new plan.

- `services/api/internal/payments`
- `services/api/internal/paystack`, `monnify`, `opay`, `gateway`
- `services/api/internal/accounting`
- `services/api/internal/entitlements`, `grace`, `sessions`, `radiuswriter`, `acctsync`
- `services/api/internal/agents` (agent login stays)
- `services/api/internal/customeraccounts`, `customeraccess`, `customers`
- `services/api/internal/packages`
- `services/api/internal/fleet`, `socket`
- `services/api/internal/outbox`
- `services/api/internal/comms`, `push`, `platformmail`
- `services/api/internal/reports`
- `services/api/internal/platformbilling`
- `services/hub-agent`
- `deploy/radius`
- `apps/web` and `apps/pulse`

`platformadmin` is edited only if a test fixture must compile after the middleware signature change. Its MFA SQL, support-token mint, and user-admin password hash stay. `orgs` is edited only at `SwitchOrg`. `auth` is edited only at the handler injection. `cmd/worker` is not edited.

## Order of work

1. Phase A review and tests.
2. Phase B review, import test, and the same auth integration tests.
3. Stop. The identity module is in place. Authula is not a dependency of the API.
4. Phase C lab, on its own review. Write the pass or fail.
5. Phase D only after the gates in section 6. Default flag remains `local`.
6. Phase E only after the rollback drill. Default flag remains `local` until the adoption note.

Shipping Phase A and Phase B without Authula is the intended first result.
