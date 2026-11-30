# Company registrations

Companies apply at `https://<domain>/register`. Nobody gets an account from the
form. A platform superadmin reviews each application at
`https://admin.<domain>/platform/registrations` and approves it (creates the
organization and invites the contact as owner) or rejects it.

This is separate from `SYNTROPY_ALLOW_SIGNUP` (instant self-serve tenants,
ADR 0013), which stays off. Activation codes at `/get-started` keep working.

## Enable

| Variable | Where | Notes |
| :--- | :--- | :--- |
| `SYNTROPY_ALLOW_REGISTRATION=1` | api | Mounts `/v1/public/registrations*`. Off = 404 and the form says registration is closed. |
| `RESEND_API_KEY`, `SYNTROPY_EMAIL_FROM` | api, worker | Strongly recommended. Without them applications skip email confirmation, are flagged "Email not confirmed", and approval shows a one-time set-password link to send by hand. |
| `TURNSTILE_SITE_KEY` + `TURNSTILE_SECRET` | api | Optional Cloudflare Turnstile. Both or neither (boot fails otherwise). Verified server side, fail closed, action `register`. |
| `TURNSTILE_HOSTNAMES` | api | Comma list; defaults to the `SYNTROPY_PUBLIC_APP_BASE` host. |
| `SYNTROPY_PRIVACY_URL`, `SYNTROPY_TERMS_URL` | api | Linked from the consent box. Privacy defaults to `/privacy`. |
| `SYNTROPY_PRIVACY_EMAIL` | web | Contact shown on `/privacy` for data requests. |

Recreate `api`, `worker` and `web` after changing them. Rollback is
`SYNTROPY_ALLOW_REGISTRATION=0` and recreating `api`; queued applications stay
reviewable in the console.

The privacy notice at `/privacy` is a starting point written against NDPA 2023 /
GAID 2025. Have it reviewed before going live. When its text changes, bump
`registration.ConsentVersion` (stored on every application).

## Flow

1. `GET /v1/public/registrations/config` issues a signed form token (HMAC of
   issue time; submissions under 3 s or over 24 h are refused).
2. `POST /v1/public/registrations` (16 KB max) validates the two-step form
   server side and always answers `202` with the same message, whether the
   email is new, already applied, or already has an account (OWASP: no
   account enumeration). Honeypot and too-fast submissions get the same `202`
   and are dropped.
3. A confirmation link (`/register/verify?t=…`) is emailed. The token is 32
   random bytes, stored as SHA-256 only, valid 24 h (NIST SP 800-63B), single
   use, rotated on resubmit (max 5 sends). The page needs a button press, so
   mail scanners cannot confirm on the applicant's behalf. If the address
   already has an account, a "you already have an account" email is sent
   instead (at most once a day).
4. Confirmed applications become **Ready for review**; the applicant gets a
   "we received it" email. The admin sidebar shows a count badge.
5. Approve: pick the plan (defaults to `operator`), optionally edit the name.
   Uses the same path as Organizations → New: org created, owner invited by
   email or shown a one-time link.
6. Reject: reason (3–500 chars) kept for audit; optionally email the applicant
   (confirmed addresses only), optionally including the reason.

Support admins can read the queue but not approve or reject. Every submit,
verify, approve, reject and purge is in the platform audit log; emails appear
there as SHA-256 only.

## Abuse controls

Per IP: 5 submits/hour, 20/day; 20 verifies/hour. Per email: 3/day (silently
dropped). Global: 300/hour. Limits are per api process. Client IP is taken
from `X-Forwarded-For` only when the peer is in `SYNTROPY_TRUSTED_PROXY_CIDRS`.
Names may not contain URLs. Unconfirmed addresses never receive text the
applicant typed.

## Retention

The worker runs `syntropy_registration_purge()` every 6 hours:

- unconfirmed applications: deleted after 30 days;
- rejected: deleted after 90 days;
- approved: personal fields scrubbed after 180 days (the org itself holds the
  contact from then on).

## Tables and code

- `services/api/migrations/000082_company_registrations.up.sql`
- `services/api/internal/registration` (public API, validation, form token, Turnstile, emails)
- `services/api/internal/platformadmin/registrations.go` (review API)
- `apps/web/src/app/register`, `apps/web/src/app/privacy`,
  `apps/web/src/app/(platform)/platform/registrations`
