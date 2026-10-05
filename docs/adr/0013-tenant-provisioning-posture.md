# ADR 0013: Tenant provisioning is closed by default; the CLI is the bootstrap path

| Field | Value |
| :--- | :--- |
| **Status** | Accepted |
| **Date** | 2026-10-03 |
| **Deciders** | Product / Platform / Security |
| **Related** | `docs/research/2026-10-03-signup-lockdown-multi-tenant-posture.md` (S1-S6 resolved here); ADR 0008; `docs/design/2026-08-07-vps-edge-plane-org-provisioning.md`; `docs/ops/2026-08-07-contabo-vps-install.md` |

---

## Context

The ask is a posture rule, not a tenant-model change: *"visitors can come to the site and
view it, but cannot create an account. We can create accounts for our own use."* Multi-tenancy
stays exactly as built — `org_id` scoping, members/roles, per-org sealed RADIUS secrets all
unchanged. What changes is **who is allowed to mint a tenant**.

The research memo established four things by reading the working tree (all verified before
this ADR):

1. The entire public operator-creation surface is 4 chi routes in the unauthenticated block
   (`cmd/api/main.go`): `POST /onboarding/organizations`, `GET /onboarding/jobs/{id}`,
   `POST /onboarding/jobs/{id}/retry`, `POST /onboarding/jobs/{id}/complete`. Unauthenticated
   tenant minting was the *designed* behaviour.
2. There was **no enforcement point anywhere** for a "visitors may not create accounts" rule:
   no `ALLOW_SIGNUP`-style env lever in `internal/platform/config`, and no
   `apps/web/src/middleware.ts`. Anything had to add one.
3. Three exposures existed independently of the posture choice: `POST /organizations` had **no
   rate limiter** (while redeem has two layers and login has one), and `retry`/`get` compared
   the job UUID to nobody — an IDOR that let any holder of any job id reset or read another
   tenant's provisioning. `complete` was *not* a hole: it already requires the single-use,
   sha256-stored capability token minted at create (`onboard/service.go`, `newCompleteToken`).
4. **The obvious plan was a trap.** `ApplyProductionPolicy` forbids `SYNTROPY_SEED_ADMIN_*` on
   any production *or public non-lab* host (`config.go:218-220`, `ProductionLocked` at `:273`).
   That rule was written for the SaaS posture where `/get-started` was the legitimate first-org
   path. So "hide the button, we'll seed with env" leaves a fresh locked VPS with **no legal way
   to create its first owner** — the first-account bootstrap hole.

Design docs (`docs/design/2026-08-07-vps-edge-plane-org-provisioning.md`, the Contabo runbook,
`docs/implementation/2026-08-04-web-ui-ux-plan.md`) prescribe public Get-started as *the*
primary onboarding path and mandate empty tenant tables. Reversing them is why this needs an
ADR rather than a flag.

---

## Decision

**Option A from the memo (server-side policy flag, enforced in chi), with two pieces of Option
B bolted on.** Specifically:

1. **`SYNTROPY_ALLOW_SIGNUP` gates self-serve tenant creation** (`config.go:188`). Default is
   `!ProductionLocked(...)`: open in the lab, closed on any production or public host.
   `ApplyProductionPolicy` **reads** the value but deliberately does not **force** it, so an
   operator can open the door deliberately (`SYNTROPY_ALLOW_SIGNUP=1`) without a code change.
   A forced-off lever would have made the self-host mode of the PRD unfixable from config.
2. **Locked means unmounted, not refusing** (memo S3). When the flag is off, the four
   onboarding routes are never registered (`cmd/api/main.go:356`), so chi answers 404 like any
   unknown path. A route that exists but returns 403 is a route that can be re-enabled by one
   careless merge; a closed deployment must not advertise that the endpoint is there.
   `GET /v1/onboarding/signup-state` — a read-only boolean — **is** always mounted, because the
   web needs to render the truth rather than guess.
3. **The first account comes from a CLI, not from relaxing the seed ban** (memo S2). New
   `services/api/cmd/provision-admin` runs the same `onboard.Service.CreateOrganization` the web
   form called, so a CLI tenant is byte-identical (org + owner + sealed RADIUS secret + network
   profile + provision job). It is shipped in the api image and wired into both compose files as
   a `profiles: ["tools"]` one-shot:
   `docker compose --profile tools run --rm provision-admin -email … -org …`.
   `SYNTROPY_SEED_ADMIN_* must be empty in production` is left **intact** — the production seed
   ban is a good rule, and the password is prompted on stdin (or
   `SYNTROPY_PROVISION_PASSWORD`) so it never lands in argv, shell history, or `docker inspect`.
4. **The three findings are fixed regardless of the flag** (memo S5), because a flag-on
   deployment leaves them reachable today:
   - `ratelimit.New(10, time.Hour)` per client IP on create, checked before any DB work
     (`onboard/handler.go:16,50`) — the bcrypt + KMS + 4-statement transaction is the cheapest
     public write we have.
   - `get` and `retry` require the provisioning capability
     (`Service.VerifyJobCapability`, matched against `complete_token_hash`) before serving.
   - The capability travels in `X-Onboarding-Token`, with the query param kept as a fallback —
     the header so the token does not appear in access logs on every 1.5 s poll.
5. **The visitor-facing surface changes copy only** (memo S4). All 7 marketing CTAs
   (`landing.tsx` ×3, `site-header.tsx` ×2, `site-footer.tsx`, `login/page.tsx`) now read
   **"Request access"** with `href="/get-started"` unchanged. `/get-started` fetches
   `signup-state` and renders an explanation plus **Sign in** when closed — no new contact
   channel, no request-storage backend, since the marketing site genuinely has neither a
   mailto nor a contact route and inventing one is a product decision this ADR does not make.
6. **Nothing customer-facing or hardware-facing moves.** `/p/<slug>` and its voucher flow,
   `/v1/portal/redeem` with the AAA-04 limiter stack, `/v1/captive/*`, `/v1/auth/agent/login`,
   webhooks, and the path-token bootstrap/telemetry routes stay public and unmodified. The
   lockdown is confined to operator tenant minting.

---

## Consequences

**Positive**

- The rule binds where it can actually be enforced: a stale bundle, a curl, or a hand-typed URL
  cannot create a tenant on a locked deployment.
- A locked deployment leaks no surface — 404 on the four routes, no `SIGNUPS_CLOSED` string
  anywhere to grep for.
- The bootstrap hole is closed without weakening the production seed ban, and the operator
  password never enters env or logs.
- `retry`/`get` stop being IDORs and create stops being an unthrottled KMS/storage burn, whether
  or not the flag ever ships open again.
- Self-host (PRD mode (B)) keeps open signup as a config choice, not a fork.

**Negative / tradeoffs**

- Two knobs now interact and the rule is explicit: flag **on** ⇒ seed admin banned (the old
  SaaS posture); flag **off** ⇒ use the CLI. `SYNTROPY_ALLOW_SIGNUP=1` on a public host is
  therefore a deliberate, self-inflicted re-opening of unauthenticated tenant minting — it is
  supported, not safe by default.
- Closing signup does not remove multi-tenancy: the schema, the per-org secrets and the
  `orgs`-level code paths (including the unrouted `internal/orgs/handler.go` create) still
  exist. `POST /v1/orgs` remains dead-but-live, so a future route addition must respect the
  same flag.
- "Request access" is a label, not a funnel. Visitors who want a tenant have nowhere to leave a
  detail; if that becomes a sales problem, the fix is a real channel (memo Option C, invite
  tokens, is the natural next step), not a re-opened form.
- The `signup-state` fetch is public and unauthenticated by design (one boolean). It tells an
  observer whether this deployment accepts signups — acceptable, since a 404 on
  `POST /organizations` already said the same thing.

**Verification (live, dev, 2026-10-03)**

- Closed posture (`SYNTROPY_ALLOW_SIGNUP=0`): `POST /v1/onboarding/organizations` → **404**,
  `signup-state` → `{"signup_enabled":false}`.
- Open posture: create → provision job → `complete` → `/admin` signed in, end to end.
- `provision-admin` in the container created a ready tenant and printed the step table; password
  prompted on stdin.
- Capability gating: `GET`/`POST retry` on a job with no token → 400, wrong token → 404, correct
  token → 200.
- Create limiter: the 11th attempt inside the window from one IP → **429**
  `ONBOARD_THROTTLED`.
- Browser: `/get-started` renders the closed panel and the form under the two postures; all 7
  CTAs read "Request access".

---

## Follow-ups

- `services/api/README.md:24` still lists `POST /v1/orgs` as "public (onboarding)"; `openapi`
  `openapi-v1.yaml:224` likewise. Both should describe the flag-gated reality.
- Runbook step added to `docs/ops/2026-08-07-contabo-vps-install.md` for the
  `--profile tools` provision-admin invocation, replacing "first real owner uses Get started".
- The docs the memo enumerated as reversed are annotated in place (design
  `2026-08-07-vps-edge-plane-org-provisioning.md`, web UI/UX plan) with a pointer here.
- Deferred, not decided: memo Option C (invite-token onboarding) if a real access funnel is
  wanted; D3 option (c) from ADR 0012 remains separate.
