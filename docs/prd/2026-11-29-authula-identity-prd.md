# Authula Identity Product Requirements Document

> **Product:** Syntropy  
> **Capability:** Identity, authentication, session lifecycle, MFA, and identity integration  
> **Document status:** Proposed for proof of concept; Authula is not yet approved for adoption  
> **Date:** 29 November 2026  
> **Authoritative system specification:** `WISP_Billing_SaaS_Master_System_Specification_Go_Revised.md`, especially Sections 3–9, 20–21, 26–30, 38, and 40  
> **Implementation baseline:** Go/Chi/pgx API, Next.js web, Flutter operations client, PostgreSQL RLS, JWT/TOTP, existing organizations and memberships  
> **Delivery constraint:** proof of concept first, then incremental migration without a big-bang identity rewrite

## 1. Executive decision summary

Syntropy SHOULD evaluate Authula as its authentication and identity-session provider, but MUST NOT treat it as the source of truth for WISP authorization.

The recommended target is:

- **Authula owns:** authentication credentials, email verification, password reset, authentication sessions, refresh-token rotation, JWT/JWKS signing, TOTP/backup codes, and authentication-security events.
- **Syntropy owns:** tenants, tenant memberships, platform roles, WISP permission catalog, role assignments, location/object scopes, subscriber-to-identity links, support access, break-glass, entitlements, RLS policy, network access, billing, and every business mutation.
- **Deployment starting point:** evaluate **Authula Library Mode** inside the Go modular monolith to preserve one process and use lifecycle hooks. Standalone mode is the fallback if library-mode migration, schema, security, or operability requirements cannot be met.
- **Migration starting point:** place an application-owned identity interface in front of the existing JWT/TOTP implementation. Add Authula behind that interface, prove feature parity and security, then migrate by cohort using dual-read compatibility—not by duplicating credential or membership ownership.

Adoption is conditional on the POC and exit gates in this document. Authula’s Organizations and Access Control plugins are evaluation candidates, not defaults for canonical tenant membership or WISP authorization.

## 2. Background and current-state evidence

### 2.1 Existing project capabilities worth preserving

The current project already provides:

- bcrypt member passwords and JWT access tokens with issuer/audience checks (`services/api/internal/auth/service.go`, `services/api/internal/auth/tokens.go`);
- opaque, hashed, rotating refresh tokens with live user/membership/organization status checks (`services/api/internal/auth/service.go:241-330`);
- TOTP with encrypted secrets and last-step replay prevention (`services/api/internal/auth/totp.go`);
- organization switching, active-membership checks, platform-role middleware, and short-lived support tokens;
- organization/member/location data and RLS-backed tenant isolation;
- activation-code, self-service, CLI, and platform-console tenant creation;
- customer accounts, guest purchase claims, customer sessions, and recovery;
- operator, platform, subscriber, and Flutter authentication experiences that require migration compatibility.

These controls are useful. Authula adoption must improve lifecycle coverage and assurance without discarding working tenant and business authorization.

### 2.2 Current gaps this PRD addresses

- Mandatory verified registration and a durable provisioning saga are incomplete.
- Current JWTs use application-specific HS256 rather than rotatable asymmetric signing/JWKS.
- Tenant roles are limited to owner/admin/cashier/viewer; privileged MFA and action-bound step-up are not uniformly required.
- Identity, tenant membership, subscriber identity, and support authorization are related but not governed through one explicit identity boundary.
- There is no provider-neutral migration path for asymmetric keys, session revocation evidence, identity events, backup/restore, and provider exit.
- Existing authentication paths must be aligned with mandatory privileged MFA, granular permissions, location scopes, and queued-job revalidation.

### 2.3 Authula capabilities relevant to the POC

Authula’s official documentation currently describes:

- Library and Standalone deployment modes;
- email/password registration, Argon2 hashing, verification, reset, and email change;
- secure cookie sessions and bearer authentication;
- Ed25519 JWTs, JWKS publication, key rotation, refresh rotation, and replay handling;
- TOTP, backup codes, and trusted devices;
- organizations, members, teams, and invitations;
- role/permission management and role-assignment expiry;
- scoped/expiring API keys and machine tokens;
- hooks, event bus, rate limiting, secondary storage, and OpenTelemetry.

These are documented capabilities, not proof of compatibility with Syntropy. Exact version, configuration, migration behavior, security posture, and operational behavior MUST be pinned and tested in the POC. Sources appear in Section 24.

## 3. Product goals

1. Provide secure, verified self-service registration and invitation-based onboarding for platform users, tenant staff, and subscribers.
2. Establish one application-owned identity boundary for login, session validation, organization switching, MFA, step-up, revocation, and recovery.
3. Modernize signing to Ed25519/JWKS with explicit issuer, audience, key rotation, and refresh replay protection.
4. Enforce privileged MFA and sensitive-action step-up without confusing login MFA with business authorization.
5. Preserve tenant isolation and least privilege across web, mobile, background jobs, support access, and future machine credentials.
6. Enable incremental migration of current users without password disclosure, forced global reset, or authentication downtime beyond an approved cutover window.
7. Maintain a tested exit path back to application-owned authentication or to another identity provider.

## 4. Non-goals

This PRD does not authorize:

- making Authula authoritative for WISP permissions, location scopes, subscriptions, entitlements, or billing;
- allowing a global Authula role alone to authorize tenant access;
- adopting Authula Organizations, Teams, Access Control, or API Key plugins without their specific POC gates;
- duplicating every Syntropy organization/member into Authula automatically;
- replacing RouterOS/RADIUS credentials, voucher codes, WireGuard identities, or NAS secrets with Authula identities;
- implementing social login, passwordless magic-link login, external enterprise SSO, SCIM, or custom role editing in the initial release;
- enabling organization-owned external API keys before the post-ICR API release;
- allowing trusted devices to bypass mandatory privileged step-up;
- accepting identity-provider success as proof that tenant provisioning succeeded;
- a big-bang migration or unreviewed Authula automatic migrations in production.

## 5. Actors and primary use cases

### 5.1 Platform users

- Register or receive an invitation through a controlled platform flow.
- Authenticate with mandatory MFA and maintain sessions/devices.
- Perform role-restricted platform work.
- Obtain time-limited, scoped support access through an explicit grant.
- Use break-glass only through separately approved recovery controls.

### 5.2 Tenant owners and staff

- Register, verify email, accept terms, and activate a tenant through the provisioning saga.
- Accept invitations, choose a membership, switch organizations, and manage staff within delegated authority.
- Authenticate with role-appropriate MFA and step up for sensitive actions.
- Lose access promptly after membership, role, location, or tenant status changes.

### 5.3 Subscribers

- Register or claim an account through verified contact information.
- Link a verified identity to an existing guest purchase or voucher-derived service.
- Authenticate through approved password/OTP flows and recover sessions securely.
- View only their own services, invoices, sessions, and privacy data.

### 5.4 Agents and machine clients

- Existing phone/PIN voucher agents remain compatible during migration and are evaluated separately rather than silently converted to tenant staff.
- Future machine clients receive scoped, expiring credentials with no refresh token and only a subset of the creator’s permissions.
- Router/NAS/connector identities remain device credentials, not human Authula accounts.

### 5.5 Background jobs and support actors

- Jobs carry identity, tenant, actor, authentication-strength, support-grant, correlation, and revalidation context.
- Support personnel act through scoped, expiring grants, not ordinary tenant membership or shared owner credentials.

## 6. Identity and authorization ownership model

### 6.1 Source-of-truth table

| Concern | Authoritative owner | Authula role |
|---|---|---|
| Password, email verification, reset | Authula if adopted | Primary |
| Authentication session and refresh rotation | Authula if adopted | Primary |
| JWT signing keys/JWKS | Authula if adopted | Primary |
| TOTP secret/backup codes | Authula if adopted | Primary; migration required from current KMS state |
| Identity-to-legacy-user mapping | Syntropy PostgreSQL | Mapping/reference only |
| Tenant and business profile | Syntropy PostgreSQL | Not delegated |
| Tenant membership and owner invariant | Syntropy PostgreSQL | Not delegated by default |
| Platform role | Syntropy PostgreSQL | Never granted by tenant flows |
| WISP permission catalog | Syntropy application | Application-defined |
| Role assignment and location scope | Syntropy PostgreSQL | Authula RBAC MAY be evaluated as a projection only |
| Subscriber-to-identity link | Syntropy PostgreSQL | Verified link only |
| Support access/break-glass | Syntropy PostgreSQL + policy service | Application-only |
| Step-up grant for business action | Syntropy application | Authula supplies recent MFA evidence where possible |
| RLS/database authorization | Syntropy PostgreSQL | Authula MUST NOT bypass it |
| Network/voucher/payment secrets | Syntropy KMS/domain services | Not Authula identity data |

### 6.2 Non-negotiable boundary

Authentication proves who the actor is and how strongly they authenticated. It does not prove what they may do.

Every protected business request MUST evaluate current tenant membership, role/permission, resource scope, tenant status, action risk, and support grant server-side. Token claims are hints for selecting context, not durable authorization evidence. Membership or role changes take effect at the next protected request; there is no access-token-lifetime grace window for revoked authorization.

### 6.3 Authula organization and RBAC plugins

The POC MUST compare two options:

- **Preferred default:** do not use Authula organization membership or global role assignment as canonical state. Keep Syntropy entities and use Authula only for authentication.
- **Optional projection:** if Authula’s organization-scoped claims materially improve integration, project approved membership changes outward while Syntropy remains canonical. Never accept unsynchronized Authula changes as authorization.

Authula’s documented `organization_id` claim MAY be used, but it maps to Syntropy `org_id`. It MUST NOT be used as proof of membership or as a replacement for composite tenant FKs and RLS.

Phone OTP, voucher proof, guest-purchase claims, restore tokens, captive handoffs, and subscriber device/session binding remain application-owned flows unless separately proven and approved. The POC MUST NOT assume Authula provides these WISP-specific capabilities.

## 7. Release scope

### 7.1 Stage A — POC only

- Library-mode integration in a disposable environment with a parallel standalone fallback.
- Email/password, email verification, sessions/JWT/JWKS, refresh rotation, TOTP/backup codes, and security events.
- Tenant mapping, authorization preservation, migration isolation, backup/restore, and exit demonstration.
- No production users or irreversible migrations.

### 7.2 Stage B — identity foundation

- Application-owned identity interface and current-provider adapter.
- Verified registration and tenant saga integration.
- Authula login/refresh/logout/session flows and organization switching.
- Privileged MFA and step-up enforcement.
- Dual-read token validation for controlled migration.

### 7.3 Stage C — staff and subscriber migration

- Staff invitations, membership/location policy, recovery, and revocation.
- Subscriber identity linking and guest purchase claims.
- Cohort migration for owners/staff/subscribers and Flutter.
- Audit, observability, privacy, backup/restore, and incident runbooks.

### 7.4 Stage D — controlled production adoption

- Pilot cohort, compatibility evidence, go/no-go approval, progressive rollout, and legacy retirement.
- Organization-owned external API keys, social/OAuth login, magic links, SCIM, and enterprise SSO remain separate later PRDs.

## 8. Functional requirements

### 8.1 Registration and identity lifecycle

- **IDN-001:** The system MUST create a pending registration before granting ordinary tenant or platform access.
- **IDN-002:** Email verification is mandatory for self-service tenant registration. Phone verification remains risk-based unless Product/Security changes the approved policy.
- **IDN-003:** Registration records terms/privacy document versions, acceptance timestamp, and evidence metadata.
- **IDN-004:** Identity creation and tenant provisioning are separate saga states. Identity success MUST NOT be reported as workspace success.
- **IDN-005:** Registration, verification, invitation acceptance, and provisioning retries are idempotent and cannot duplicate identities, memberships, organizations, trials, slugs, or notifications.
- **IDN-006:** Unverified identities cannot activate a tenant membership or obtain an ordinary member session.
- **IDN-007:** Closed deployments retain the existing invitation/activation-code/CLI posture; Authula’s public sign-up capability is disabled unless deliberately enabled.
- **IDN-008:** Console-created owners receive a single-use expiring setup/invitation link through the existing safe delivery pattern.
- **IDN-009:** Duplicate-email responses do not reveal whether an identity exists or which tenants it belongs to.
- **IDN-010:** Orphaned identities, incomplete registrations, and failed provisioning runs appear in an operations queue with safe replay and manual review.

### 8.2 Login, refresh, logout, and organization switching

- **IDN-011:** Email/password login uses Authula’s verified flow when enabled; legacy login remains available only during approved migration.
- **IDN-012:** Access tokens are Ed25519-signed and validated against explicit issuer, audience, `kid`, algorithm, expiry, token type, and session status.
- **IDN-013:** Refresh tokens are opaque or provider-issued single-use credentials, hashed at rest, rotated atomically, and protected against malicious replay.
- **IDN-014:** Logout revokes the current refresh/session credential; logout-all revokes all sessions for the identity within the same revocation boundary.
- **IDN-015:** Organization switching mints a new context only after validating active membership and tenant status. It does not elevate platform or subscriber authority.
- **IDN-016:** Platform tokens are issued only on approved platform origins and cannot be used on tenant routes. Tenant tokens never acquire platform authority from an email address alone.
- **IDN-017:** A session list includes device metadata, created/last-seen/expiry times, and current-device status without exposing token material.
- **IDN-018:** Account/password/MFA changes revoke affected sessions according to the security policy and require fresh authentication.

### 8.3 MFA and recovery

- **IDN-019:** MFA is mandatory for all privileged platform users, tenant owners/admins, network administrators, billing officers, refund/adjustment approvers, and secret exporters.
- **IDN-020:** TOTP enrollment requires recent password verification and an authenticated session. Enrollment is complete only after verifying a valid code.
- **IDN-021:** Backup codes are single-use, hashed at rest, shown once, and invalidated after use.
- **IDN-022:** Trusted-device support is disabled by default for privileged roles. Where enabled for other users, it never bypasses step-up and has a bounded lifetime/revocation path.
- **IDN-023:** MFA recovery verifies identity using a separate controlled process, preserves audit evidence, and does not let support silently disable MFA.
- **IDN-024:** TOTP replay is rejected within the provider’s anti-replay model and during migration from the current last-step implementation.

### 8.4 Step-up authentication for sensitive actions

- **IDN-025:** Credential/voucher-secret reveal, high-risk export, role/owner change, connector enrollment/revocation, refund/adjustment approval, and sensitive router actions require recent step-up authentication.
- **IDN-026:** The default maximum step-up age is five minutes. High-risk operations MAY use a shorter period through policy.
- **IDN-027:** A step-up grant is bound to actor, action class, tenant, optional target, authentication strength, issuance, and expiry. It is not a general “MFA passed once” bypass.
- **IDN-028:** Step-up success does not replace permission, membership, location, tenant, or support-grant checks.
- **IDN-029:** A business mutation and its step-up evidence are correlated in the audit event without recording the OTP or secret.

### 8.5 Staff invitations, membership, and revocation

- **IDN-030:** Invitations are single-use, expiring, tenant-bound, role/scope-bound, and require the invited user’s verified email before acceptance.
- **IDN-031:** A user can belong to multiple tenants and hold different roles/scopes in each; authorization is evaluated only within the selected tenant.
- **IDN-032:** A tenant always has at least one active owner before leaving provisioning or completing an owner-removal/transfer operation.
- **IDN-033:** Disabling a user, membership, role assignment, location scope, tenant, or support grant denies the next protected request and invalidates queued privileged work on revalidation.
- **IDN-034:** Membership and role changes do not require waiting for access-token expiry.
- **IDN-035:** Role assignment cannot exceed the grantor’s role-management ceiling or create platform permissions.

### 8.6 Subscriber identity and guest claims

- **IDN-036:** A subscriber CRM record is not automatically an authentication identity. A verified `SubscriberIdentityLink` is required.
- **IDN-037:** Guest purchase claims are single-use, expiring, tenant-bound, and bound to the intended payment/order before linking an identity.
- **IDN-038:** Identity linking cannot transfer another subscriber’s orders, vouchers, sessions, invoices, or personal data merely by matching a phone/email.
- **IDN-039:** Subscriber recovery uses generic anti-enumeration responses, rate limits, and proof appropriate to the account’s verified contacts and risk.
- **IDN-040:** Subscriber identity migration preserves existing guest purchase, voucher, restore, and privacy workflows.

### 8.7 Support and break-glass identity

- **IDN-041:** Support access uses a separate grant containing actual actor, tenant, purpose, scope, issue/expiry, approval where required, and revocation state.
- **IDN-042:** Support tokens are short-lived, read-only by default, not refreshable, and never carry both platform-support and ordinary platform-admin meanings.
- **IDN-043:** Every support action records actual platform actor and effective tenant subject. Impersonation never changes the actor’s identity to the tenant owner.
- **IDN-044:** Break-glass uses separate strongly protected credentials/approval, high-severity alerting, and post-use review. It is not an Authula administrative backdoor.

### 8.8 Future machine identity

- **IDN-045:** External API credentials are disabled in ICR. When enabled, they are hashed, scoped, tenant-bound, expiring, rate-limited, rotatable, and visible only at creation.
- **IDN-046:** Machine permissions are a subset of the creator’s permissions and cannot include support, owner, or platform authority unless separately approved.
- **IDN-047:** Machine access tokens never receive refresh tokens and are rejected after key/client/tenant revocation.

## 9. Canonical identity data requirements

The following are logical product entities, not a directive to duplicate Authula tables.

| Entity | Required content and rule |
|---|---|
| IdentityMapping | Internal identity ID, provider name, immutable provider subject, legacy user ID where applicable, status, created/linked timestamps. Unique `(provider, subject)` and unique active legacy mapping. |
| Registration | Pending identity reference, normalized email/phone, verification state, terms evidence, source, expiry, attempts, completed timestamp. |
| TenantMembership | Existing canonical org/user role/status membership. No independent `StaffUser` table. |
| RoleAssignment | Membership, role, scope, assigned by, validity window, ceiling. |
| LocationScope | Role assignment and allowed location/object scope; server-derived relationships only. |
| SubscriberIdentityLink | Subscriber, identity, tenant, verification method/evidence, linked by/at, status. Unique active identity link per approved policy. |
| AuthenticationSessionReference | Provider session ID, identity, device metadata, issued/last-seen/expiry/revocation state; no raw token. |
| StepUpGrant | Actor, tenant, action class, target, auth strength, issued/expiry, evidence reference; single-use for high-risk actions. |
| SupportAccessGrant | Actual actor, tenant, purpose, scope, approval, issue/expiry, revocation. |
| IdentityEvent | Append-only auth/lifecycle/security event with correlation, outcome, reason, safe metadata, and no secrets. |
| TenantProvisioningRun | Durable saga state, idempotency key, step attempts, orphan/error classification. |
| MachineCredential | Post-ICR only: tenant/owner, hash, scopes, expiry, rate limit, prefix/start/last, revocation. |

Sensitive provider data is mapped by immutable subject, not by email alone. Email change MUST NOT silently merge identities or transfer tenant/subscriber ownership.

## 10. Lifecycle state machines

### 10.1 Registration

```text
PendingEmailVerification → IdentityVerified → Provisioning → Active
          │                       │               │
          ├→ Expired              └→ FailedRetryable / FailedManualReview
          └→ Cancelled
```

An identity MAY exist in pending form but cannot gain ordinary access before required verification and provisioning succeed.

### 10.2 Membership

```text
Invited → Active ↔ Suspended → Revoked
   │          │
   └→ Expired └→ Revoked
```

Only active, unexpired, appropriately scoped membership permits business authorization.

### 10.3 Authentication session

```text
PendingMFA → Active → ExpiringSoon → Expired
    │          ├→ Revoked
    │          └→ Compromised
    └→ Expired
```

### 10.4 Support grant

```text
Requested → Approved → Active → Expired
    │           │         └→ Revoked
    └→ Denied   └→ Revoked
```

State transitions use explicit commands with authorization, preconditions, atomic persistence, and audit. Generic CRUD cannot independently edit these statuses.

## 11. Token, session, and transport requirements

### 11.1 Token profile

- Signing algorithm: Ed25519/EdDSA only after Authula adoption; reject `none`, HS256, algorithm confusion, wrong `kid`, and unexpected issuer/audience.
- Access-token default: 15 minutes.
- Refresh default: 7 days with single-use rotation and a short concurrency grace window (5–10 seconds) followed by session invalidation on malicious reuse.
- `organization_id` maps to the selected Syntropy org. Application-specific `plat`, `sup`, role, and location claims are not accepted as authorization without live policy validation.
- JWT private keys are encrypted at rest, backed up under separate controls, and published publicly only through JWKS.
- Key-grace period exceeds maximum access-token lifetime. Rotation is executed operationally, not assumed to occur continuously in a long-running process.

### 11.2 Browser sessions

- Prefer HttpOnly, Secure cookies for first-party browser flows where compatible. Cookie names are environment-specific and do not reveal tenant or user identity.
- SameSite is Lax by default; stricter policy is used for platform administration where compatible.
- Cookie-authenticated mutations require CSRF protection. Bearer-only flows do not claim CSRF protection from SameSite alone.
- Refresh tokens returned in JSON bodies are never written to logs, analytics, URLs, support tickets, or untrusted storage. Existing localStorage use is migrated to the approved browser-session model deliberately.
- Authentication and token responses use `Cache-Control: no-store`.

### 11.3 Mobile/API sessions

- Flutter and native API clients use Authorization Bearer tokens with secure platform storage and serialized refresh behavior.
- No API key or refresh token is included in QR codes, captive return URLs, crash reports, or application logs.
- A captive portal session never grants operator authority.

### 11.4 Validation failure and provider outage

- Invalid, expired, revoked, wrong-tenant, wrong-type, or wrong-audience credentials fail closed with generic errors.
- Authula outage disables new login/refresh/provider-dependent operations. Existing protected requests continue only where the local validator can verify token and current business authorization safely; there is no fail-open fallback.
- Recovery does not bypass membership, MFA, support, or RLS checks.

## 12. Deployment and integration requirements

### 12.1 Library-first decision

Library Mode is preferred for the POC because Syntropy already runs a Go modular monolith and Authula documents direct Go APIs and library-only service hooks. It avoids another network hop and simplifies audit/provisioning hooks.

Library adoption is allowed only if the POC proves:

- migration startup can be controlled and made compatible with reviewed expand/contract deployment;
- Authula tables/schema and Syntropy tables cannot be accidentally dropped, renamed, or given unsafe privileges;
- request/tenant context, OTel, error mapping, and audit integration work with Chi;
- service hooks cannot bypass tenant authorization or call external side effects inside database transactions;
- backup/restore and exit migration are demonstrated.

Standalone Mode is preferred if Library Mode fails these constraints or if independent identity scaling/security isolation is demonstrably necessary. Standalone adoption adds explicit timeout, retry, TLS, service discovery, availability, and failure-mode requirements rather than being treated as transparent.

### 12.2 Database and migration isolation

- Authula automatic migrations are never run unreviewed in production, regardless of their presence in official documentation.
- The POC determines schema/table naming, migration disable/control support, database roles, and compatibility with the project’s migration tool and RLS.
- Authula tables MUST NOT be placed under Syntropy tenant policies without evaluating their authentication-specific access patterns.
- Syntropy migration and runtime roles remain separate. Authula receives only necessary privileges on its own data.
- Backup and restore include Authula identities/session signing material and mapping consistency, but raw sessions are not required to survive every disaster if forced reauthentication is an approved recovery policy.

### 12.3 Application identity interface

Create an internal interface covering:

```text
Register / VerifyRegistration / Invite / AcceptInvitation
Authenticate / Refresh / Logout / LogoutAll / ListSessions / RevokeSession
ValidateAccess / SwitchOrganization
EnableMFA / VerifyMFA / RecoverMFA / StepUp
MigrateLegacyIdentity / Health / Close
```

The interface exposes application identities and safe provider references, not Authula models. Handlers and business modules do not import Authula types directly. Existing JWT/TOTP and Authula implementations sit behind it.

### 12.4 Events and side effects

- Authentication/identity events carry actor, provider, tenant where known, correlation/causation, outcome, reason, and safe device metadata.
- Events required for provisioning/audit are persisted transactionally with their source operation where possible and emitted through outbox.
- Provider event-bus delivery is assumed at-least-once; consumers deduplicate.
- No email, RouterOS command, payment, or tenant container operation occurs inside an Authula hook’s authentication transaction.
- Hooks cannot elevate the actor, suppress authorization errors, or turn failed operations into success.

### 12.5 Configuration and secret management

Production configuration includes:

- explicit stable issuer/audience, secure base URL/path, allowed origins, and proxy trust;
- secure cookies, CSRF, password policy, verification/reset expiry, session limits, and rate limits;
- secondary storage for blacklist/JWKS cache when required, with documented shared-state behavior across replicas;
- protected application secrets and signing-key recovery;
- no example JWT/KMS/hub secrets and no committed Authula credentials;
- OTel export and safe log redaction.

Changing issuer or audience is a hard credential cutover requiring notice and reauthentication planning.

## 13. Migration and compatibility requirements

### 13.1 Migration principles

- No plaintext password export, hash-format conversion assumption, or global forced reset is permitted.
- Current bcrypt hashes are not assumed to be compatible with Authula Argon2 records. Existing users authenticate through the legacy provider until they complete a secure password reset/migration or an explicitly verified inline migration supported by the POC.
- Tenant membership, roles, organizations, support grants, subscribers, payments, and service entitlements retain their existing IDs and ownership.
- Legacy refresh tokens expire naturally within their existing TTL unless a security event requires earlier revocation.
- Dual-read validation is time-bounded and observable. Dual credential writes are avoided except through a single migration facade with one authoritative outcome.

### 13.2 Cohorts

1. New synthetic users and new tenant registrations.
2. Platform operators with recovery support available.
3. Small pilot tenant owners/admins.
4. Remaining tenant staff and existing console users.
5. Subscribers/guest accounts and Flutter users.
6. Legacy retirement after error/revocation/reconciliation targets are met.

### 13.3 Dual-read compatibility

- Token validator selects provider by explicit trusted metadata such as `iss`/`kid`/format, never by trying secrets indiscriminately.
- Legacy HS256 and Authula EdDSA paths have separate key handling and tests.
- Legacy support tokens remain viewer-only; platform `plat` and support `sup` cannot both be true.
- Compatibility ends on a published date only after all refresh credentials are rotated/expired and client versions support Authula.

### 13.4 Rollback and exit

Rollback restores the legacy validator and registration path while retaining canonical business data. Authula-created identities remain mapped so rollback does not duplicate users.

An exit drill exports identity mappings and business ownership, disables new Authula writes, validates the legacy/replacement provider, and revokes provider sessions according to policy. Rollback MUST NOT restore deprecated public RADIUS behavior or bypass MFA introduced after migration.

## 14. Security and privacy requirements

### 14.1 Threat controls

| Threat | Required control |
|---|---|
| Credential brute force | Per-route/IP/account rate limits, backoff, generic failure, monitoring, and distributed behavior verified across replicas |
| Email/user enumeration | Generic registration/reset/recovery responses and timing-safe behavior |
| Token theft/XSS | HttpOnly/Secure cookies where applicable, CSP, no tokens in storage/logs/URLs, short access TTL, rotation/revocation |
| Refresh replay | Atomic rotation, hashed storage, concurrency grace, malicious reuse session invalidation, client serialization guidance |
| CSRF | SameSite plus explicit anti-CSRF on cookie mutations |
| Tenant IDOR | Live membership/scope checks, composite FKs, RLS, cross-tenant integration tests |
| Invitation/account-link hijack | Single-use expiring tokens, verified email, tenant/role binding, no automatic merge by email |
| Privilege escalation | Grant ceiling, platform/tenant separation, step-up, current-policy checks |
| Signing-key compromise | Encrypted keys, rotation/JWKS grace, refresh revocation, incident runbook |
| MFA bypass | Mandatory role policies, backup-code controls, no trusted-device step-up bypass, recovery audit |
| Authula migration defect | Reviewed migrations, schema/role isolation, backup/restore and exit drill |
| Provider outage | Explicit degraded behavior, no fail-open authentication or authorization |

### 14.2 Data protection

- Store only identity/contact and session metadata required for security and business purposes.
- Passwords, OTPs, backup codes, raw refresh/session/API tokens, JWT private keys, voucher secrets, and payment/router secrets are never logged.
- Audit and OTel metadata exclude full contact details and raw credentials.
- Session/device/security-event retention is specified in the data inventory and legal-hold schedule.
- Identity deletion/anonymization preserves required financial/security evidence without retaining unnecessary credentials or profile data.
- NDPA breach assessment and notification workflows include Authula and subprocessors, including the Act’s applicable 72-hour requirement.
- Production identity data is not copied to lower environments without authorization and effective anonymization.
- New and reset human passwords MUST be 12–128 characters and screened against a compromised-password corpus where the integration supports it; otherwise Syntropy supplies that check. Legacy passwords are evaluated at reset/migration rather than being silently weakened. Password policy does not rely on arbitrary composition rules or forced periodic rotation.

## 15. Non-functional requirements

### 15.1 Performance and availability

- Authentication-related application availability target: 99.9% monthly, excluding no platform dependency failures.
- Local token validation target: p95 ≤ 50 ms under the approved load envelope, excluding external Authula calls.
- Login/refresh endpoint target: p95 ≤ 1 second while required dependencies are healthy.
- Membership revocation takes effect at the next protected request; no token-lifetime grace is allowed.
- Email/provider delivery has separate asynchronous status and is not required for login response timing.
- POC load includes at least 50 authentication requests/second for 15 minutes and 200 local token validations/second, plus duplicate refresh/replay traffic, without violating correctness. This is a test baseline, not an advertised capacity limit.

### 15.2 Observability

Measure:

- login success/failure/MFA-required/MFA-failure and lockout rates;
- registration verification/provisioning age and orphan count;
- refresh rotation/reuse/session revocation and blacklist latency;
- token validation latency/error/unknown-`kid` rates;
- organization-switch and authorization-denial rates by safe reason;
- step-up success/failure and sensitive-action correlation;
- Authula database/secondary-storage/JWKS/OTel health;
- migration cohort, dual-read traffic, legacy remaining count, and rollback status.

Logs/traces include correlation and provider, never secrets. Authentication-security alerts have named owners and runbooks.

### 15.3 Accessibility and client compatibility

- Login, verification, MFA, recovery, staff, and security screens target WCAG 2.2 AA and keyboard use.
- Errors are understandable without revealing account existence or tenant information.
- Current Next.js and supported Flutter clients receive a documented migration window and fallback behavior.
- Low-bandwidth verification and recovery remain usable.

## 16. UX and API requirements

### 16.1 User experiences

The implementation updates or adds:

- `apps/web/src/app/get-started/page.tsx`: pending verification and resumable onboarding rather than immediate active-workspace assumptions;
- `apps/web/src/app/onboarding/provisioning/page.tsx`: durable saga progress/retry/orphan guidance;
- `apps/web/src/app/login/page.tsx` and platform login: MFA and provider-transition handling;
- `apps/web/src/app/set-password/page.tsx`: invitation/reset/migration-safe password set;
- team/security/settings: invitations, roles/scopes, sessions/devices, MFA, backup codes, and step-up;
- `apps/web/src/components/portal/customer-account.tsx`: verified linking, session management, and privacy-safe recovery;
- `apps/pulse/lib/features/session`: serialized refresh, device-session state, and provider-compatible token storage.

No UI implies that hiding a control is authorization.

### 16.2 API conventions

- Existing `/v1/auth/*`, onboarding, organization-switch, customer-session, and platform routes retain compatible shapes where practical.
- New/changed contracts are versioned in both OpenAPI mirrors and include safe error codes, correlation, expiry, and retry behavior.
- Errors distinguish authentication required, MFA required, step-up required, membership/scope denied, verification pending, rate limited, and provider unavailable without disclosing sensitive state.
- Registration/provisioning status exposes state and safe next action, not secret tokens or another tenant’s existence.
- Webhook/payment/RADIUS endpoints are not migrated to interactive Authula sessions; their existing signature/device trust remains separate.

## 17. POC plan and adoption gates

### 17.1 POC setup

- Pin the exact Authula module/image version and record license, maintainer/security history, dependencies, and upgrade policy.
- Use disposable PostgreSQL, Mailpit/provider sandbox, Redis or approved secondary storage, synthetic identities, and no production data/secrets.
- Implement the thinnest useful Library Mode integration behind the application identity interface. Keep a small Standalone deployment for comparison if needed.
- Enable only email/password, session/JWT, TOTP, rate limit, secondary storage, and required observability initially. Organizations/RBAC/API keys are separate POC tracks.

### 17.2 Mandatory gates

| Gate | Evidence required | Pass condition |
|---|---|---|
| POC-01 Deployment | Library configuration and Chi integration | Authenticated request reaches business handler with safe actor context; standalone tradeoff documented if used |
| POC-02 Migration control | Startup/DDL review and role/schema tests | Production startup cannot execute unreviewed DDL; a reviewed migration path exists and Syntropy tables/roles are untouched |
| POC-03 Registration | Sign-up, verification, reset, duplicate/retry tests | Verified idempotent registration and safe pending states work |
| POC-04 Sessions/JWT | Login/refresh/logout/switch/list/revoke tests | Ed25519/JWKS, issuer/audience, session revocation, and client compatibility work |
| POC-05 Refresh replay | Concurrent and malicious refresh tests | One rotation wins; malicious reuse invalidates session; no duplicate credentials |
| POC-06 MFA | TOTP enrollment/verify/backup/trusted-device tests | Mandatory policies, recovery, and no step-up bypass work |
| POC-07 Tenant authorization | Two tenants, multiple roles/locations, IDOR suite | No cross-tenant access; global Authula role alone grants nothing |
| POC-08 Revocation | User/membership/role/tenant/support revocation | Next protected request and queued-job revalidation deny access |
| POC-09 Migration | Legacy user/password/session and mapping tests | No password export, identity duplication, or membership rewrite; rollback works |
| POC-10 Security | CSRF, rate limit, enumeration, cookie, secret scan, key rotation | All negative tests and log review pass; malicious input fails closed |
| POC-11 Operations | OTel, health, backup/restore, key recovery, outage tests | Actionable telemetry and recovery evidence exist; no silent degradation |
| POC-12 Performance | Authentication/token/replay load and large-tenant data | Section 15 targets pass with no correctness regression |
| POC-13 Exit | Disable Authula and restore/replace provider | Business data/mapping remain usable; no provider lock-in |
| POC-14 Optional plugins | Organizations, Access Control, API keys evaluated separately | Each is accepted, projected with ownership rules, or explicitly rejected without blocking auth adoption |

### 17.3 Adoption decision

Authula is adopted only if all mandatory gates pass, no critical/high unresolved issue remains, Security/Architecture approve the ownership model, Operations approves backup/recovery, and Product approves the migration UX. A failed optional Organizations/RBAC plugin does not block use of authentication plugins if the preferred ownership boundary remains intact.

## 18. Acceptance criteria

### 18.1 Registration and onboarding

- [ ] A new operator verifies email, accepts versioned terms, and receives exactly one workspace after induced registration/provisioning retries.
- [ ] Unverified identities cannot log in or activate memberships.
- [ ] Activation-code, console invite, and closed-deployment CLI onboarding retain their approved behavior.
- [ ] Orphaned runs are visible and safely replayable without duplicate identities or trials.

### 18.2 Authentication and sessions

- [ ] Ed25519 tokens validate through JWKS with correct issuer/audience/expiry/session status.
- [ ] Wrong algorithm, `kid`, issuer, audience, type, and revoked session are rejected.
- [ ] Concurrent refresh produces one valid lineage; malicious reuse invalidates the session.
- [ ] Logout, logout-all, password change, and MFA change revoke required sessions.
- [ ] Organization switching permits only active memberships and never adds platform authority.
- [ ] Browser, Flutter, and captive-client flows preserve their intended trust boundaries.

### 18.3 MFA and step-up

- [ ] Every role in IDN-019 requires MFA; other roles follow approved risk policy.
- [ ] TOTP replay and used backup codes fail.
- [ ] Trusted devices cannot bypass sensitive-action step-up.
- [ ] Sensitive action without fresh step-up is denied even with a valid access token and role.
- [ ] Support cannot silently disable MFA or bypass recovery audit.

### 18.4 Tenant isolation and authorization

- [ ] Two tenants using identical email/username/location names cannot access each other’s data through IDs, joins, exports, jobs, support, or pool reuse.
- [ ] Revoked membership/role/location/tenant/support grant takes effect at the next request and privileged job revalidation.
- [ ] Granting a role beyond the actor’s ceiling fails.
- [ ] Authula organization or global-role data changed out of band does not authorize a Syntropy business action.
- [ ] Location-restricted staff cannot access another location through any API or export.

### 18.5 Migration and recovery

- [ ] Existing users can migrate without revealing passwords or duplicate identity/membership records.
- [ ] Legacy and Authula tokens cannot be confused or accepted across audiences.
- [ ] Pilot rollback restores safe legacy authentication without losing new identity mappings or business data.
- [ ] Backup/restore preserves required identity mapping and key recovery; session recovery follows approved reauthentication policy.
- [ ] Authula outage and exit do not create fail-open access or uncontrolled network behavior.

### 18.6 Security and operations

- [ ] Rate limits work across the intended production replica topology.
- [ ] Authentication logs/audits contain no passwords, OTPs, backup codes, raw tokens, private keys, or secret payloads.
- [ ] All POC and Section 15 performance checks pass.
- [ ] Incident, key-compromise, provider-outage, privacy-breach, and rollback runbooks pass tabletop exercises.

## 19. Delivery sequence

1. **Identity seam:** introduce application-owned interface, legacy adapter, actor/context mapping, and baseline tests without changing user behavior.
2. **POC:** execute all mandatory gates and record adoption/rejection decisions.
3. **Verified registration:** add pending registration, email verification, terms evidence, and tenant saga integration.
4. **Session foundation:** add Authula login/refresh/JWKS/logout/session management and dual-read validation.
5. **Authorization continuity:** enforce live membership/role/location checks and queued-job revalidation.
6. **MFA/step-up:** enforce role policies and sensitive-action grants before enabling higher-risk operations.
7. **Staff/invitations:** migrate tenant staff, console-created owners, organization switching, and recovery.
8. **Subscribers/clients:** migrate customer identity links, guest claims, portal, and Flutter.
9. **Pilot/cutover:** run cohort rollout, backup/restore/incident drills, and go/no-go review.
10. **Legacy retirement:** remove dual-read only after compatibility evidence and owner approval.

Each stage is independently reversible and must not start until the previous stage’s acceptance checks pass.

## 20. Analytics and audit events

Required events include:

- registration started/verified/completed/failed;
- invitation issued/accepted/revoked/expired;
- login success/failure/locked, MFA required/success/failure/recovery;
- refresh rotated/reused/throttled/malicious;
- session created/revoked/expired and logout-all;
- organization switched/switch denied;
- role/membership/location assigned/changed/revoked;
- step-up issued/denied/used/expired;
- support grant requested/approved/used/revoked and break-glass used;
- identity linked/migrated/merged-refused;
- signing-key rotated/compromised and provider outage/recovery.

Events include actor, provider, tenant where applicable, action, outcome, safe reason, correlation/causation, IP/device metadata where permitted, and no credentials or unnecessary PII.

## 21. Operational procedures

Before production adoption, publish and exercise:

- identity provider deploy/upgrade/rollback and migration rehearsal;
- user lockout, invitation recovery, MFA recovery, and owner recovery;
- refresh replay and session-compromise response;
- signing-key rotation/compromise and JWKS outage response;
- Authula/PostgreSQL/secondary-storage outage and read-only/degraded behavior;
- tenant provisioning orphan cleanup and identity-mapping reconciliation;
- privacy request, breach assessment, data retention, and legal hold;
- legacy cutover, cohort rollback, and complete provider exit.

Direct SQL repair of identities, memberships, or role assignments requires approved change evidence and subsequent authorization reconciliation. Normal recovery uses audited commands.

## 22. Assumptions and open decisions

| Topic | Working default | Decision owner / trigger for change |
|---|---|---|
| Authula adoption | Candidate only; no production commitment | Security + Architecture after mandatory POC gates |
| Deployment mode | Library first; standalone fallback | Architecture + Operations after migration/failure tests |
| Canonical tenant membership | Syntropy PostgreSQL, not Authula Organizations | Architecture; changes require a new ADR |
| RBAC | Syntropy permission catalog and assignments; Authula RBAC optional projection | Security + Product |
| Browser credential storage | Migrate toward HttpOnly Secure cookies; native secure storage for Flutter | Security + Frontend |
| Access/refresh TTL | 15 minutes / 7 days with rotation | Security; stricter for privileged/support |
| Step-up freshness | 5 minutes default | Security + Product for action-specific changes |
| Trusted devices | Disabled for privileged roles and never a step-up bypass | Security |
| Phone verification | Risk-based initially | Product + Security |
| Password migration | Reset/verified migration; no hash conversion assumption | Security + Product |
| Legacy token retirement | After cohort migration and legacy refresh expiry/revocation | Product + Security + Operations |
| Session restore after disaster | Forced reauthentication is acceptable if communicated | Product + Security + Operations |
| External API keys/social/magic link/SSO | Separate post-ICR PRDs | Product |
| Agent phone/PIN migration | Separate evaluation; preserve current flow initially | Product + Security |

## 23. Required implementation artifacts after approval

Before production rollout, Engineering produces:

- an ADR selecting deployment mode, ownership, token profile, and exit strategy;
- an identity threat model and route/action authorization matrix;
- a version-pinned Authula configuration and database/migration design;
- a data inventory, retention schedule, and subprocessor update;
- a detailed dual-read/cohort migration and rollback plan;
- updated OpenAPI, UI flows, runbooks, and test evidence;
- an explicit decision to adopt or reject Organizations, Access Control, and API Key plugins.

## 24. References

Authula’s documented capabilities and configuration are inputs to the POC, not guarantees of suitability. Exact implementation MUST be checked against the pinned version.

- [Authula project overview and deployment modes](https://www.authula.dev/)
- [Authula documentation](https://www.authula.dev/docs)
- [Authula GitHub repository](https://github.com/Authula/authula)
- [Email & Password plugin](https://www.authula.dev/docs/plugins/email-password)
- [Session plugin](https://www.authula.dev/docs/plugins/session)
- [JWT plugin](https://www.authula.dev/docs/plugins/jwt)
- [Bearer plugin](https://www.authula.dev/docs/plugins/bearer)
- [TOTP plugin](https://www.authula.dev/docs/plugins/totp)
- [Organizations plugin](https://www.authula.dev/docs/plugins/organizations)
- [Access Control plugin](https://www.authula.dev/docs/plugins/access-control)
- [API Key plugin](https://www.authula.dev/docs/plugins/api-key)
- [OpenTelemetry plugin](https://www.authula.dev/docs/plugins/otel)
- [OWASP Application Security Verification Standard](https://owasp.org/www-project-application-security-verification-standard/)
- [OWASP API Security Top 10](https://owasp.org/www-project-api-security/)
- [Nigeria Data Protection Act 2023](https://ndpc.gov.ng/wp-content/uploads/2024/03/Nigeria_Data_Protection_Act_2023.pdf)

---

**End of Authula Identity PRD.**
