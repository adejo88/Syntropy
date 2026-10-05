# Public signup lockdown — research memo (browse yes, self-serve account no)

**Date:** 2026-10-03
**Status:** Delivered → **S1-S6 decided and implemented 2026-10-03** as **ADR 0013** (`docs/adr/0013-tenant-provisioning-posture.md`). §3-§4 are kept as the option analysis that led there; §6 remains the list of surfaces that must not move.
**Scope:** How to keep Syntropy's multi-tenant architecture while the site stays publicly browsable, public *operator* account creation is closed, and we can still create accounts for ourselves.

---

## 1. The request, restated as a rule

> Visitors can come to the site and view it, but cannot create an account. We can create accounts for our own use.

That is a **posture change**, not a tenant-model change. Nothing here requires removing `org_id` scoping, the members/roles table, or the per-org RADIUS secret — the multi-tenant machinery stays exactly as it is. What changes is *who is allowed to mint a new tenant*.

The important distinction the request hinges on:

| Surface | Who uses it | Must stay public? |
| :--- | :--- | :--- |
| `/p/<slug>` captive portal, `/v1/portal/*`, `/v1/portal/redeem`, `/v1/captive/*` | **Customers** buying/redeeming vouchers | **Yes** — this is the product |
| `/` marketing site, `/docs`, pricing | Visitors | **Yes** — "come to the site view" |
| Router bootstrap / edge telemetry (path-token routes) | Installed hardware | Yes, unchanged |
| `/get-started`, `/v1/onboarding/organizations` | **Operators** minting a tenant | **No** — this is the one to close |
| `/login`, `/admin` | Operators | Yes, but with no self-serve entry door |

Only the fourth row is in scope. Everything else must be left alone — a "disable signup" change that also walls the portal would be a regression.

---

## 2. What the code does today (verified)

### 2.1 The entire public operator-creation surface is 4 routes

`services/api/cmd/api/main.go:352-356`, inside the public block — no auth middleware, no limiter:

```go
// Public org onboarding (Get started → provision job)
r.Post("/onboarding/organizations",       onboardH.CreateOrganization) // :353
r.Get ("/onboarding/jobs/{jobId}",        onboardH.GetJob)             // :354
r.Post("/onboarding/jobs/{jobId}/retry",  onboardH.RetryJob)           // :355
r.Post("/onboarding/jobs/{jobId}/complete", onboardH.Complete)         // :356
```

`internal/onboard/handler.go:19` documents `CreateOrganization` as "(public)"; `:34` documents `GetJob` as "(public — job id is unguessable UUID)". Creating an org goes `handler.go:20` → `onboard/service.go:152` → `orgs/service.go:68`, which is the only `INSERT INTO organizations` in the repo (`:120`) and always mints the creator with role `owner` (`:139`).

So: **unauthenticated tenant minting is the designed behaviour**, and it is reachable from a single POST with no key.

### 2.2 Three concrete exposures that fall out of it, independent of the posture question

These are findings, not hypotheticals. Two of them would exist even if we kept public signup.

1. **`POST /v1/onboarding/organizations` has no rate limiter at all.** Compare: redeem is guarded by two layers (`internal/agents/redeem_limit.go:30-31`, `FailureBackoff` + per-IP), login by `ratelimit.New(20, time.Minute)` (`internal/auth/handler.go:12,38`). Org creation is the cheapest public write endpoint we have and is the least protected. `orgs/service.go:68-154` does a bcrypt hash, an RADIUS secret generation, a KMS envelope encrypt and a 4-statement transaction per call, and there is **no cap on orgs-per-email or orgs-per-IP** — the only uniqueness is `users.email` (`:99-103`, `:110`). An automated pass over it is a storage/KMS-burn DoS.
2. **`POST /v1/onboarding/jobs/{jobId}/retry` is an IDOR.** `onboard/service.go:316-343`: the handler parses the UUID (`handler.go:50-56`) and the service calls `GetJob(jobID)` then re-runs `finishWorkspace(ctx, jobID, j.OrgID)` and rewrites the job row's status/steps/percent/error. Nothing compares the job to a caller. Anyone who holds any job UUID can reset another tenant's provision job to `queued` and force a re-run.
3. **`GET /v1/onboarding/jobs/{jobId}` discloses another tenant's provisioning detail** to whoever holds the UUID (handler `:35-47`, `GetJob` returns org id, status, step labels and `error_message`).

Being straight about what is *not* broken: **`Complete` is not unauthenticated.** `onboard/service.go:346-390` requires a job in status `ready` plus a match on `complete_token_hash`, where the token is 32 fresh random bytes, stored only as a sha256 (`:392-399`), single-use via `completed_at IS NULL` (`:365`). It issues a session, but only to the party the create-call already handed the token to. A lockdown must not treat it as a hole to plug the same way.

### 2.3 `POST /v1/orgs` is dead-but-live code

`internal/orgs/handler.go:32-62` implements a full org+owner create with the same password rule. It is **not routed** — the only `orgH.` bindings in `main.go` are `:367-377` (`ListMemberships`, `SwitchOrg`, `GetMe`, `PatchMe`, `EraseSubject`, members, `InviteMember`). Worth knowing: the second create path already exists and is silent, so a lockdown that only touches `/onboarding/*` leaves it available to a future careless route addition.

### 2.4 The web mirrors the API faithfully

- Landing CTAs → `/get-started`: `components/marketing/landing.tsx:219` ("Start free setup"), `:449` (each pricing model's "Get started"), `:490` ("Create organization").
- Header/footer: `site-header.tsx:89`, `:123` (mobile), `site-footer.tsx:80`.
- `login/page.tsx:112` — "New here? Get started".
- `app/get-started/page.tsx:48` — raw `fetch(${apiBase()}/v1/onboarding/organizations, {method:"POST"})`, then pushes `/onboarding/provisioning?job=…&c=…` (`:71-75`).
- `app/onboarding/provisioning/page.tsx:37-103` — polls the job, auto-POSTs `/complete`, stores the admin token, `router.replace("/admin")`.

Seven links in five files, all pointing at one endpoint. The page copy itself says "No seed data — this is your real tenant" (`get-started/page.tsx:84`).

### 2.5 There is no flag for this, on either side

Grepped the whole of `services/api` for `ALLOW_SIGNUP`, `ALLOW_ORG_CREATION`, `SIGNUPS_ENABLED`, `REGISTRATION_OPEN`, `SINGLE_TENANT`, `MULTI_TENANT`: **zero matches.** `internal/platform/config/config.go` has the env levers we do have — `DocsPublic` (`:164`), `ProvisionStrict` (`:177`), `BootstrapAllowEnvFallback` (`:178`), `SeedAdmin*` (`:180-183`), `Env` (`:161`) — and nothing about registration.

On the web side there is no `middleware.ts` at all (glob for `apps/web/src/middleware.*`: none), and the only `NEXT_PUBLIC_*` variable read anywhere is `NEXT_PUBLIC_SYNTROPY_API_BASE` (`lib/api-base.ts:8`, `next.config.ts:14`, `Dockerfile:15-16,39`). `next.config.ts` rewrites API paths only, so `/get-started` is server-rendered by Next and not proxy-gateable there. `(admin)/admin/layout.tsx:11-19` gates client-side with a localStorage token.

Consequence for the design: **there is no server-side place today where a "visitors may not create accounts" rule could be enforced.** Anything we do must add one.

### 2.6 The existing "we create it ourselves" paths — and the one that is a trap

Two mechanisms already exist:

1. **`seed.Admin`** — `cmd/api/main.go:96-108`, configured from `SYNTROPY_SEED_ADMIN_EMAIL/_PASSWORD/_ORG/_DISPLAY_NAME`. It is idempotent (`internal/seed/admin.go:28`, and `:62` "seed admin already present" / `:78` race-safe), and creates org + owner.
2. **`POST /v1/orgs/me/members` (`InviteMember`)** — `main.go:377`, `orgs/handler.go:160-259`, `orgs/service.go:234-291`. Admin/owner-gated (`auth/roles.go` `CanManageMembers`), and it creates the `users` row inline when the email is new, password min 10.

**The trap, and the single most important finding in this memo:** `ApplyProductionPolicy` **forbids** the seed path in production — `config.go:208-210` returns `fmt.Errorf("SYNTROPY_SEED_ADMIN_* must be empty in production")`, and `ProductionLocked` (`:253-254`) is true for explicit `production` *or any public (non-lab) host*, which `:172` derives from `SYNTROPY_PUBLIC_HOST`. That rule was written for the SaaS posture, where seed was a lab convenience and `/get-started` was the legitimate first-org path (`docs/design/2026-08-07-vps-edge-plane-org-provisioning.md:154` "**No seed organization** — first real owner uses **Get started**", `:425` "Empty tenant tables until first **Get started**", `:807` "/get-started | Public | Create organization form"; ADR 0008 `:14`; `docs/ops/2026-08-07-contabo-vps-install.md:9,58,62`).

So the naive plan — "hide the button, we'll use the env seed" — **does not work on our real deployment**. Close `/get-started` and you are left with exactly one production-legal way to make an account: an existing owner inviting a member. Which cannot bootstrap, because the very first owner has to come from somewhere. A lockdown must add a path that survives `ProductionLocked`, or the first account on a fresh VPS becomes impossible to make without hand-writing SQL.

---

## 3. Options

All options keep: multi-tenant schema, `/p/<slug>` portal, `/v1/portal/redeem`, `/v1/captive/*`, marketing pages, `/login`, `/agent` login. They differ in *how* accounts get minted and *where* the gate lives.

### Option A — Server-side policy flag, enforced in chi; internal creation via an authenticated admin-only route

- New config field, e.g. `SYNTROPY_ALLOW_SIGNUP` (default **off** under `ProductionLocked`, mirroring how `ProvisionStrict`/`BootstrapAllowEnvFallback` are already forced by `ApplyProductionPolicy`, `config.go:195-215`).
- `cmd/api/main.go` mounts the four `/onboarding/*` routes **only when the flag is on**; otherwise chi answers 404/405 like any unknown route. Unmounted, not "mounted and returning 403" — a route that exists but refuses is a route that can be re-enabled by one bad merge.
- Web: `/get-started` renders a "request access" state instead of the create form, and the 5 marketing CTAs (`landing.tsx:219,449,490`, `site-header.tsx:89,123`, `site-footer.tsx:80`, `login/page.tsx:112`) retarget. Because the API is the enforcement, a stale bundle or a curl request changes nothing.
- Internal creation: **fix the bootstrap hole** — make `orgs.Handler.Create` (`handler.go:32`) reachable as an **admin/owner-gated** route (e.g. `POST /v1/orgs` inside the authenticated block near `main.go:377`), plus a limiter. First tenant still needs `seed.Admin`, so relax `config.go:208-210` to allow a seed when signup is closed, or document a one-shot SQL bootstrap runbook step.
- Cost: one config field + a routing condition + a flag fetch for web + CTAs. Also the only option that keeps the door *openable* when we do want a self-serve tenant.
- Risk: two knobs that interact (`ALLOW_SIGNUP` × the production seed ban). Needs a clear rule: flag on ⇒ seed banned (today's SaaS posture); flag off ⇒ seed permitted (today's ask).

### Option B — Remove the public surface entirely; accounts created only by ops/CLI

- Delete `main.go:352-356` and the `onboard` HTTP handlers for create/retry/get; delete `/get-started` and `/onboarding/provisioning`; point all CTAs at `/login` or "Contact us".
- Add a small `cmd/provision-admin` (repo has only `cmd/api` and `cmd/worker`) that creates org + owner with the same `orgs.Create` path, run via `docker compose run`. Not exposed over HTTP at all, so `ProductionLocked` is irrelevant and `config.go:208-210` can stay as-is.
- Cost: cleanest security posture — an attacker cannot reach a code path that does not listen. Largest change, and it deletes the PR-V2 onboarding flow that several designs specify (`docs/design/…:900,927`), so it needs the reversal documented.
- Risk: no self-serve escape hatch; every new tenant is a shell session.

### Option C — Invite-token onboarding (public form exists, but only for holders of a capability)

- Keep `/get-started` but require an `invite_token` minted by an existing admin (an `InviteMember`-adjacent flow, `orgs/service.go:234-291`). Unauthenticated create becomes 403 unless a valid, single-use, expiring token accompanies it.
- Cost: conceptually the best of both — the page stays for visitors who were invited, and the capability is a random token rather than a URL. Reuses the single-use-token pattern already proven in `newCompleteToken` / `complete_token_hash` (`onboard/service.go:195,361-377`).
- Risk: most new code (token mint/redeem/expiry UI). Overkill if the real need is "two of us make tenants once a month".

### Recommendation

**Option A now, with two pieces of B bolted on.** Rationale:

1. A is the smallest change that satisfies the literal rule, and it puts the control where the rule can actually bind — server-side, in `main.go` — rather than in the marketing bundle. §2.5 proves we currently have no enforcement point at all, so establishing one is the real deliverable.
2. Independently of the posture choice, the `/complete` capability is *already* the right model (§2.2 item 3). The fix for the other three exposures is the same in every option: **a limiter on create, and an ownership check on `retry`/`get`.** Those should land whether or not the flag ships — a flag-off deployment makes them unreachable today, a flag-on one does not.
3. A alone does **not** close the bootstrap hole; it has to explicitly decide between "relax `config.go:208-210`" or "add `cmd/provision-admin`". Recommend the CLI (`B`'s piece) for that one step, because it leaves the production seed ban intact and keeps a secret out of env.

If the intent is really "we are not a SaaS any more", B is the honest answer and A is a half-measure with a switch we must remember to leave off.

---

## 4. Decisions needed before implementation — **resolved in ADR 0013**

| # | Question | Why it bites | Decision |
| :--- | :--- | :--- | :--- |
| **S1** | A, B, or C? | Determines whether a public self-serve path can ever be re-enabled without a deploy. | **A + pieces of B** — `SYNTROPY_ALLOW_SIGNUP` gate in chi, plus the CLI from B for bootstrap. C deferred |
| **S2** | First-account bootstrap: relax the production seed ban (`config.go:218-220`), add `cmd/provision-admin`, or hand-written SQL in the runbook? | Without a decision here, a fresh locked VPS has **no** legal way to create an owner (§2.6). | **`cmd/provision-admin`** — seed ban stays, no new secret in env, compose `--profile tools` |
| **S3** | Response when locked: 404 (route unmounted) or 403 + `SIGNUPS_CLOSED`? | 404 is the stronger signal and hides the surface; 403 tells a visitor "this exists, ask us". Affects the web copy. | **Unmounted ⇒ 404**; `GET /v1/onboarding/signup-state` (one boolean) stays mounted so the web renders the truth |
| **S4** | Do the CTAs become "Request access / Contact us", or vanish? | 7 links in 5 files (`landing.tsx:219,449,490`, `site-header.tsx:89,123`, `site-footer.tsx:80`, `login/page.tsx:112`). Removing "Get started" changes the marketing story, which is a product call. | **Relabel to "Request access"**, `href` unchanged; `/get-started` closed state = explanation + **Sign in** only (no new contact channel, no request-storage backend) |
| **S5** | Do `retry`/`get` ownership checks and the create limiter land now, separately from S1? | They're the parts that are findings rather than preferences. Recommend yes. | **Yes, landed with S1** — `ratelimit.New(10, time.Hour)` per IP on create; `get`/`retry` require the provisioning capability via `X-Onboarding-Token` |
| **S6** | Is self-host mode (PRD `:19` "(B) Single-tenant Self-Host") supposed to keep open signup? | The flag must default differently per mode or we break the self-host story. | Default off on any non-lab host, **self-host opens it with `SYNTROPY_ALLOW_SIGNUP=1`** — a config choice, not a fork; `ApplyProductionPolicy` reads but never forces it |

## 5. Docs this reverses (so the change needs an ADR, not just a flag)

`docs/design/2026-08-07-vps-edge-plane-org-provisioning.md:154,160,197,202,211,213,254,425,807,835,857,927` prescribe public Get-started as *the* primary onboarding path and mandate empty tenant tables. `docs/ops/2026-08-07-contabo-vps-install.md:9,58,62` are the runbook steps that follow it. `docs/implementation/2026-08-04-web-ui-ux-plan.md:83,92,168` make "Get started" the primary nav CTA. PRD `:19` states the two deployment modes; PRD `:389` FR-UI-01 makes org onboarding P0.

**Recorded as `docs/adr/0013-tenant-provisioning-posture.md`;** the three docs above are annotated in place with a pointer to it, and the Contabo runbook now carries the `--profile tools` provision-admin step.

## 6. What must not move

Whatever is chosen: `/p/<slug>` and its voucher flow, `/v1/portal/redeem` (`main.go:224-225`) with the AAA-04 limiter stack (`redeem_limit.go:29-75`), `/v1/captive/*` session stats, `/v1/auth/agent/login` (`main.go:206`), webhook receivers, and the path-token bootstrap/telemetry routes are customer- and hardware-facing. The lockdown is limited to operator tenant minting.

---

**No code was changed for this memo.** Findings above are reads of the working tree on `hotspot-hardening-and-growth` at the time of writing.

**Aftermath (2026-10-03):** §2.2 items 1-3 are fixed and §2.5's "no enforcement point exists" is no longer true — see ADR 0013. §2.1 line numbers are historical (`cmd/api/main.go` now mounts those routes only inside `if onboardH.SignupEnabled()`), and §2.6's unrouted `internal/orgs/handler.go` create remains dead-but-live, still unmounted.
