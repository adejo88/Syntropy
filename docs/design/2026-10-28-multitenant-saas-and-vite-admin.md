> **Retired (2026-11-11).** The Vite `apps/admin` console described in this document has been removed. The platform console is the same Next.js build (`apps/web`) on `admin.syntropy.com.ng`, host-routed to `/platform/*`, with a memory-only session and a host-only refresh cookie. Plat is minted only for `SYNTROPY_ADMIN_ORIGINS`. See the [system console PRD](../prd/2026-11-01-system-console-prd.md) and `deploy/vps/MULTITENANT-UPGRADE.md`.

# Syntropy multi-tenant SaaS on the current OpenShip VPS, and a Vite platform console

| Field | Value |
| :--- | :--- |
| **Author** | Syntropy architecture |
| **Date** | 2026-10-28 |
| **Status** | Draft |
| **Product** | Syntropy (Salanium Technologies) |
| **Deployment** | OpenShip project `syntropy` on `169.58.144.247`. Do not redesign the host. |
| **Reconciles** | `docs/design/2026-10-24-multitenant-external-portal-aaa.md` (Draft) and `docs/research/2026-10-24-multitenant-external-portal-aaa.md`. Where either disagrees with the tree, this document follows the tree and says so. |
| **Does not replace** | ADR 0007, 0008, 0009, 0013, 0014. Signup stays unmounted until the gate in [Key Decisions](#key-decisions). |
| **Product correction** | 2026-10-28, after review. Updated 2026-11-01. `apps/admin` is where the owners of Syntropy operate the platform. Organizations are the records they manage. `apps/web` is where an organization signs in and runs its own network. The organization console does not move into Vite. |

This document is implementation-ready for one shared database, one shared schema, and one deployment. The organization **data plane is already shared-schema multi-tenant**. The **access plane is one tenant**. The product is not multi-tenant ready today.

---

## Overview

Syntropy on this VPS is one company selling captive access through one MikroTik. Postgres already partitions the ledger by `organizations.id`: sites, routers, packages, payments, entitlements, members, and the outbox carry `org_id`. The Go API takes that id from the access JWT, which is minted from `org_members`, and `POST /v1/auth/switch-org` refuses a non-member (`services/api/internal/orgs/handler.go`). That is the control plane.

The access plane is not tenant-scoped. `deploy/radius/raddb/clients.conf` authenticates every NAS, including `0.0.0.0/0`, with the same `@RADIUS_SECRET@`. `fleet.ShouldUsePlatformRADIUS` is true whenever `SYNTROPY_RADIUS_SECRET` is at least 16 characters (`services/api/internal/fleet/peerip.go`), and both `Bootstrap` and `enrollNetContext` then put that platform secret into the generated script (`fleet/service.go`, `fleet/enroll.go`). Each organization also gets a 32-byte secret sealed with `kms.AAD(orgID, kms.PurposeRadiusSecret)`, and that secret is not what the NAS uses. `radiuswriter.ProcessProvision` isolates logins with a single `radcheck` row `NAS-Identifier ==`, which the NAS itself asserts. That is authorization, not authentication (RFC 2865). There is no Postgres RLS and no tenant GUC anywhere in `services/api/migrations`.

Two different people use two different apps. An organization signs in at `syntropy.com.ng` and works in the Next.js app that already exists: `apps/web/src/app/(admin)/admin/`, `apps/web/src/app/(agent)/agent/`, and the captive portal under `apps/web/src/app/(portal)/p/[slug]/`. That app never lists another company. A platform owner (`users.is_platform_admin`) signs in at `admin.syntropy.com.ng`, a Vite app, and operates the platform: the companies, their subscriptions, and the codes that invite the next company. An organization member does not use that host. The OpenShip edge maps one hostname to one container port and does not split paths (`docs/ops/2026-10-03-openship-vps-self-deploy.md`), so the platform console is its own container. It calls only the Go API. Pulse stays Flutter and keeps calling the Next origin.

The live company must keep authenticating through every pull request: organization `506a3ec4-2337-492c-9897-8a0d213bace8`, router `bbccb1b3-ad51-463b-a6bc-3fec691eb21b`, NAS identifier `syn-bbccb1b3ad5`, WireGuard `10.0.0.2`, hotspot DNS `login.hotspot`. The static catch-all stays until that router has authenticated with its own org secret from `10.0.0.2` and a test proves it. No password and no RADIUS secret belong in this document or in a new script.

---

## Background & Motivation

### Current-state map

Three planes share one project network. They do not share one trust boundary.

```mermaid
flowchart TB
  subgraph edge["OpenShip edge :80/:443 — not ours"]
    hweb["syntropy.com.ng and www → web:3000"]
    hapi["api.syntropy.com.ng → api:8080"]
  end
  subgraph ui["UI plane"]
    web["web Next.js<br/>org console + portal + agent + marketing"]
    pulse["apps/pulse Flutter<br/>API_ORIGIN https://syntropy.com.ng"]
  end
  subgraph control["Control plane — org_id from the server"]
    api["api :8080"]
    worker["worker"]
    pg[("Postgres syntropy")]
  end
  subgraph access["Access plane — one secret"]
    radius["FreeRADIUS UDP 1812/1813"]
    wg["syntropy-os-wireguard<br/>10.0.0.1 UDP 51820"]
    hub["hub-agent<br/>http://wireguard:8090 unpublished"]
  end
  guest["Guest at the venue"] --> mikrotik["Live MikroTik 10.0.0.2<br/>NAS syn-bbccb1b3ad5"]
  mikrotik -->|"Auth/Acct, public path, platform secret"| radius
  mikrotik <-->|"management /32 only"| wg
  hub -->|"CoA UDP 3799 then 1700"| mikrotik
  web -->|"rewrites /v1 to http://api:8080"| api
  pulse --> web
  api --> pg
  worker --> pg
  radius --> pg
  api --> hub
  worker --> hub
  edge --> web
  edge --> api
```

**Control plane.** `organizations` is the tenant root (`services/api/migrations/000001_phase0_core.up.sql`). `status` is `active | suspended | deleted`, default `active`. `users.email` is `CITEXT` and `UNIQUE`. `org_members` is unique on `(org_id, user_id)` with roles `owner | admin | cashier | viewer`. `orgs.Service.Create` allocates the org id, seals a 32-byte RADIUS secret with `kms.AAD`, inserts the user, and returns `ErrConflict` if the email already exists (`services/api/internal/orgs/service.go`). It cannot open a second company for an existing email. `InviteMember` looks the email up and inserts another membership; that, plus `POST /v1/auth/switch-org`, is the second-company path.

`auth.Claims` carries `org_id`, `role`, `typ` (`member | agent`), and `plat` (`services/api/internal/auth/tokens.go`). `plat` is set only from `users.is_platform_admin` and only on `typ=member` (`IssueAccessFull`). `middleware.Authenticate` reads the Bearer token and stores the claims. `RequirePlatformAdmin` requires `typ=member` and `plat`. Handlers take `middleware.OrgID`, not a body field, for tenant scope. `AccessLog` logs `org_id` from those claims (`services/api/internal/platform/middleware/accesslog.go`). `POST /v1/auth/switch-org` loads the role from `org_members` and audits `auth.org_switch` / `ORG_NOT_MEMBER`.

**What the prompt called "login requires `o.status = 'active'` is not what `Login` does.** `ListMemberships` is the only query in `auth/service.go` that joins `organizations` and requires `o.status = 'active'`. `Login` checks `users.status` and `org_members.status` only. `Refresh` checks the user and the membership, not the organization. `SwitchOrg` checks the membership only. `orgs.Service.Get` hides `deleted` and still returns `suspended`. A grep of `*.go` and `*.sql` found no writer of `organizations.status` to `suspended` or `deleted`. The check constraint allows both values. They are unused. `customeraccounts.Service.routerBySlug` does require `o.status = 'active'`. `fleet.Service.ResolveRouterBySlug` and `agents.Service.RedeemVoucher` do not: both filter `routers.status <> 'disabled'` and do not join `organizations`. `payments.Service.CreateIntent` resolves the company with `ResolveRouterBySlug`, then `packages.Get(ctx, rt.OrgID, packageID)`, which is `WHERE id = $1 AND org_id = $2`. The application check is real. The database is not: `payment_intents.package_id REFERENCES packages(id)` and `payment_intents.router_id REFERENCES routers(id)` are single-column (`000002_phase1_commerce.up.sql`). A cross-org id is not rejected by Postgres. Customer accounts already are: `UNIQUE (org_id, id)` and composite foreign keys in `000050_customer_accounts.up.sql`.

**Access plane.** `clients.conf` defines `localhost` and `syntropy-cgnat` (`ipaddr = 0.0.0.0/0`), both with `@RADIUS_SECRET@`, `require_message_authenticator = yes`, and `limit_proxy_state = yes`. `deploy/radius/raddb/mods-available/sql` sets `read_clients = no` because a SQL load of `syntropy-cgnat` would duplicate the static client and fight the BlastRADIUS flags. The pool is `max = 24`. `deploy/radius/README.md` still says `max = 32`. The module file wins. `cmd/api/main.go` calls `EnsurePlatformNAS` on boot. `upsertPlatformNAS` deletes and reinserts `nasname = 0.0.0.0/0`, `shortname = syntropy-cgnat`, with the platform secret, and the bootstrap transaction comments that many CGNAT orgs cannot each own `0.0.0.0/0`, so isolation is `NAS-Identifier` (`fleet/service.go`).

`CreateRouter` allocates the identifier and nothing else does:

```1520:1521:services/api/internal/fleet/service.go
	id := uuid.New()
	nasID := fmt.Sprintf("syn-%s", strings.ReplaceAll(id.String()[:12], "-", ""))
```

A UUID string is `8-4-4-4-12`. The first 12 characters include the hyphen at index 8. Stripping it yields 11 hex digits. `bbccb1b3-ad51-463b-a6bc-3fec691eb21b` is `syn-bbccb1b3ad5`. Do not "fix" this to 12 digits. `ProcessProvision` deletes `radcheck` and `radreply` for the username, then inserts `Cleartext-Password`, `Simultaneous-Use`, `Expiration`, and one `NAS-Identifier ==` row (`services/api/internal/radiuswriter/provision.go`). FreeRADIUS ANDs identical check attributes, so a second equality row locks the user out. Usernames are `e_` plus the compact entitlement UUID, or `p_` for PPPoE (`radiuswriter/username.go`).

`radacct` is created in `000002` with `nasipaddress inet NOT NULL DEFAULT '0.0.0.0'` and no `nasidentifier` column. No later migration adds one. `deploy/radius/patch-sql-queries.sh` rewrites simul-count, the authorize reply source, post-auth, and the Class opt-in. It does not replace the stock Accounting-On query, which matches `nasipaddress` only. `acctsync.CloseStale` closes open rows with no interim for 4 minutes. `PurgeGhosts` is the hourly backstop. Neither is Accounting-On.

`outbox.Runner.packetSecret` returns `SYNTROPY_RADIUS_SECRET` if set, otherwise `nas.secret` where `nasname = '0.0.0.0/0'` (`outbox/worker.go`). `handleCoA` sends that secret to hub-agent with `Port: 3799`. Hub-agent defaults to 3799 and also tries 1700 (`services/hub-agent/internal/coa/handler.go`). ADR 0007 names UDP 1700. The code pins 3799 and falls back to 1700. Follow the code. CoA targets `session_bindings.wg_coa_target_ip` or `routers.wg_allowed_ip`. The live router is `10.0.0.2`.

`RadiusOverWG` defaults to false (`fleet/handler.go`). When it is set, `rsc.go` adds `src-address` on `/radius` but still uses `RadiusHost` as the server address. `enrollNetContext` resolves that host from the network profile, which on this VPS is the public name, not `10.0.0.1`. A public destination does not enter the tunnel, so the source address FreeRADIUS sees today is the venue's CGNAT address, which is why the catch-all exists.

**UI plane.** Next.js `apps/web` (package `@syntropy/web`). Routes that exist:

| Surface | Path |
| :--- | :--- |
| Marketing | `src/app/page.tsx` |
| Operator login shell | `src/app/login/page.tsx`, and `AdminLogin` inside `(admin)/admin/layout.tsx` |
| Get started / onboarding | `src/app/get-started/page.tsx`, `src/app/onboarding/provisioning/page.tsx` |
| Platform password setup | `src/app/setup-admin/page.tsx` |
| Operator console | `(admin)/admin/` — overview, sites, routers and setup, sessions, packages, vouchers, customers, entitlements, agents, radius radcheck and radacct, payments, pnl, branding, settings, audit, activation-codes |
| Agent desk | `(agent)/agent/page.tsx` |
| Captive portal | `(portal)/p/[slug]/` plus `account`, `buy`, `intent/[intentId]`, `stats` |

The sidebar is `apps/web/src/components/admin/app-sidebar.tsx`. Activation codes render only when the unverified JWT payload has `plat`. The API enforces the same claim. Payments and branding are pages; they are not all in that sidebar. `docs/standards/2026-08-03-monorepo-conventions.md` still describes `apps/web` as portal plus admin. That sentence is what this split changes.

Operator tokens today: access JWT in `localStorage` key `syntropy_admin_token`, refresh in `sessionStorage` key `syntropy_admin_refresh` (`apps/web/src/lib/auth-storage.ts`). The agent desk uses `localStorage` key `syntropy_agent_token`. Customer-account sessions are already HttpOnly cookies (`apps/web/src/lib/customer-account.ts`). Member login returns JSON tokens. The API does not `Set-Cookie` a member refresh token. `next.config.ts` proxies `/v1`, `/healthz`, `/readyz`, `/docs`, `/bootstrap`, `/network-config`, `/hotspot`, and `/openapi.*` to `SYNTROPY_API_PROXY_TARGET`, which the manifest sets to `http://api:8080`. Pulse `apps/pulse/config/production.json` sets `API_ORIGIN` to `https://syntropy.com.ng`, so the phone app uses that same proxy. It does not move.

**Publish map, from the manifests, not from older memory.** `openship.json` and `deploy/compose/docker-compose.openship.yml`:

| Service | How it is reached |
| :--- | :--- |
| `web` | Edge hostnames `syntropy.com.ng` and `www.syntropy.com.ng` to container port 3000. Extra host bind `127.0.0.1:3100:3000`. |
| `api` | `exposed: true`, `exposedPort` 8080, `customDomain` `api.syntropy.com.ng`. No host port. `SYNTROPY_HTTP_ADDR=:8080`. |
| `worker` | Not exposed. Health `127.0.0.1:8081` inside the container. |
| `postgres` | Not exposed. Database `syntropy`. Volume `pg_data`. |
| `radius` | Host ports `1812:1812/udp` and `1813:1813/udp` with **no** `127.0.0.1` address. `exposed: false`. Not an edge route. |
| `hub-agent` | Not an OpenShip service. `wireguard-ensure` starts `syntropy-os-hub-agent` in the WireGuard network namespace. TCP 8090 is not published. |
| `wireguard-ensure` | One-shot. The only service that mounts `/var/run/docker.sock`. |

`docs/ops/2026-10-03-openship-vps-self-deploy.md` matches the web loopback port `3100` and the unrestricted RADIUS publish strings. It is stale where it says the API has no public hostname: `openship.json` sets `customDomain` `api.syntropy.com.ng`, and CORS already lists that origin. Historical loopback ports 20004 and 20005 are not in these files. `deploy/openship/ensure-wireguard.sh` still says OpenShip publishes RADIUS on `127.0.0.1` only, installs a PREROUTING DNAT of public UDP 1812/1813 to `127.0.0.1`, and writes `syntropy-radius-publish.service` so the rules survive reboot. The comment and the manifest disagree. The manifest is what a later deploy applies. Binding `1812:1812/udp` publishes on all host interfaces. The DNAT-to-loopback unit is then either redundant (docker-proxy already has the port) or harmful if nothing accepts `127.0.0.1:1812` after a rebind. This design treats the unit as required and changes the manifest to the loopback bind the script already assumes. It does not do that in the same change that removes the catch-all.

WireGuard is UDP 51820, subnet `10.0.0.0/24`, hub `10.0.0.1`, endpoint `syntropy.com.ng:51820`. Peer `AllowedIPs` allocated by `allocatePeerIPTx` are `/32` (`FormatPeerIP`). `ensure-wireguard.sh` sets the hub address to `10.0.0.1/24` because the image otherwise installs a `/32` and black-holes the subnet. `ALLOWEDIPS=0.0.0.0/0` on the linuxserver container is the unused peer-slot template, not the MikroTik peer. Guest traffic stays at the venue (ADR 0007, ADR 0008). There is no second Postgres writer (ADR 0009). OpenShip compose does not run pgbouncer; the SQL module comment that reserves 40 pgbouncer connections describes a different compose file.

**KMS.** `kms.AAD` is `org_id||purpose` (`services/api/internal/kms/aad.go`). Purposes include `radius_secret`, `paystack`, voucher, RouterOS API, and bootstrap artifacts. Production has one environment key, `SYNTROPY_KMS_MASTER_KEY_B64`, 32 bytes (`platform/config/config.go`). There is no cloud KMS on this VPS. Per-tenant CMK is out of scope. `Decrypt` still accepts historical nil-AAD envelopes (`kms/local.go`). Do not print the key.

**Signup.** `SYNTROPY_ALLOW_SIGNUP` defaults to off when `ProductionLocked` is true, and the manifest sets it to `0`. `POST /v1/onboarding/organizations` is unmounted when the flag is off (`cmd/api/main.go`). `GET /v1/onboarding/signup-state` stays mounted. Activation validate and redeem stay mounted. `platformadmin.Seed` runs on API start and refuses a usable password from `SYNTROPY_SEED_ADMIN_*` in production. The first company is `cmd/provision-admin` or that seed. `orgs.Handler.Create` (`POST /v1/orgs`) exists and is not mounted.

**Tests that already exist.** `accounting.TestSettlementAndIsolation` rejects a bank match for a random org id. `customeraccounts` integration covers a cross-tenant read. `voucherhash` shows two orgs do not share a code digest. Fleet, payments, and RADIUS do not have an equivalent suite.

**Rate limits that already exist.** Per source IP: onboarding create 10/hour (`onboard/handler.go`), activation validate 10/hour and redeem 6/hour, login and refresh 20/minute, agent login 20/minute, agent PIN 5 per 15 minutes, enroll 30/minute, hotspot reveal 20/minute, platform setup 10/hour. Per org, keyed with `customer_account_settings.rate_limit_key`: customer auth 120 per 15 minutes per IP and 5 per phone (`customeraccounts/service.go`). `POST /v1/portal/intents` has no limiter. The in-process limiter is per API process, not shared across a future second replica. This VPS has one API process.

**Capacity.** One VPS, one Postgres, one FreeRADIUS. API and worker pools are `MaxConns = 10` each (`platform/db/db.go`). Radius SQL `max = 24`. Access-Request budget is tens of logins per minute per venue, not thousands. Accounting is the growth problem, and the growth is session starts, not interim updates. `rsc.go` sets `radius-interim-update=1m`. `patch-sql-queries.sh` does not replace the stock accounting start, interim, or stop statements. It only enables the Class columns on them. Stock FreeRADIUS PostgreSQL inserts a `radacct` row on Accounting-Start and updates that row on interim and stop. Row count follows session churn. The earlier arithmetic of 50 open sessions times 1,440 interims (about 72,000 rows a day, about 6.5 million rows and 1–2 GB at 90 days) is not a sizing input for this VPS and is withdrawn. `privacy.SweepExpiredIdentifiers` nulls MAC addresses after `DefaultRetentionDays` (90). It does not delete the rows. The retention job below deletes stopped rows. It does not raise the pool.

### Pain

1. One exported script discloses the secret that authenticates every company. `NAS-Identifier` is chosen by the NAS.
2. A second company cannot be sold a router without sharing that secret. `ShouldUsePlatformRADIUS` is not a tier.
3. Commerce foreign keys do not bind `org_id`. A bug that inserts another org's package id succeeds.
4. There is no forced database policy behind the `WHERE org_id = $n` that each handler remembers on its own.
5. `suspended` and `deleted` do nothing on login, voucher redeem, payment intent, enroll, or RADIUS.
6. Organization staff and Syntropy staff share one Next bundle. Activation codes and any future subscription directory sit in the same JavaScript as the captive portal. A system administrator needs a separate origin. The organization console stays in Next.js.
7. The edge cannot peel a path off `syntropy.com.ng` onto a different process. The platform console needs its own hostname and its own container. `/admin` on `syntropy.com.ng` stays the organization app.
8. Turning `SYNTROPY_ALLOW_SIGNUP` on with the current enroll path would hand the platform secret to a new company. ADR 0013 stays in force until that stops.

### Load this design is sized for

Do not add a database, a FreeRADIUS process, or a connection-pool increase to hide a leak. The radius pool stays 24. The API pool stays 10. Accounting retention, below, is how `radacct` stays bounded.

---

## Goals & Non-Goals

### Goals

1. Tenant id comes from the authenticated server context. A client-supplied `org_id` is never authorization. Public portal routes resolve the org from `routers.portal_slug`, then set that id on the server. They do not accept it from the body.
2. Every tenant read and write is scoped in Go, and Postgres RLS on `syntropy_app` is defense in depth for the tables listed below. The FreeRADIUS role and the worker have a documented bypass. `radcheck`, `radreply`, `radacct`, and `nas` do not get tenant policies.
3. Composite foreign keys on commerce relationships so org A cannot reference org B's package, router, site, or intent. Migration order and the backfill check are specified.
4. Per-tenant RADIUS client authentication for managed routers. `NAS-Identifier` remains authorization inside `syntropy_site_authorize`, one SQL predicate, not several check rows.
5. Ciphertext stays bound with AAD `org_id||purpose`. One environment master key stays the KMS for this VPS.
6. `suspended` and `deleted` fail closed on login, refresh, switch-org, portal redeem, payment intent, enroll, and bootstrap as soon as those checks ship. RADIUS authorize fails closed only when `SYNTROPY_SITE_AUTHZ=enforce` (PR 18). Shadow logs and does not reject. `radcheck` still has `Cleartext-Password` and one `NAS-Identifier ==` row until that deploy, so a suspended org keeps getting Access-Accept until then. The end state is still fail-closed on all of those paths. Do not describe the suspend route or the shadow deploy as the RADIUS gate.
7. Isolation tests ship in the same pull requests as the behavior, not as a follow-up.
8. Per-org limits on the expensive public writes, and a 90-day bound on stopped accounting rows. The radius pool is not raised.
9. Platform admin stays `users.is_platform_admin` / JWT `plat`. It is audited. It is not a tenant owner who typed another `org_id`.
10. The live router keeps authenticating. The static catch-all remains until `10.0.0.2` succeeds with the org secret.
11. `apps/admin` is the platform portal, used by the owners of Syntropy to operate companies and platform subscriptions. Next.js stays the application an organization logs into and uses, including the agent desk and the captive portal. Nothing under `(admin)` or `(agent)` is redirected or deleted.

### Non-goals

RadSec, UniFi, Omada, and Huawei portal protocols. Custom portal domains. Multi-master Postgres. A second FreeRADIUS writer. Hairpinning guest traffic. IPv6 NAS clients. Per-tenant databases, per-tenant VPS, or per-tenant CMK. Replacing BYOK (ADR 0003). Changing PAP on the open LAN (ADR 0014). Moving Pulse off Flutter. Rewriting `/p/[slug]` in Vite. Publishing RADIUS on `0.0.0.0`. Putting `docker.sock` on the API. A second public reverse proxy, `deploy/vps/deploy.sh`, or an edge takeover. Caddy on 80/443. Changing the NAS-identifier expression. Adding `radacct.nasidentifier`.

---

## Proposed Design

### Target planes on the existing OpenShip layout

```mermaid
flowchart TB
  subgraph edge["openship-edge :443 — one hostname, one container port"]
    direction LR
  end
  guest["Guest phone at venue"] --> mt["MikroTik<br/>tier A: src 10.0.0.x secret=org"]
  edge -->|"syntropy.com.ng, www"| web
  edge -->|"admin.syntropy.com.ng"| admin
  edge -->|"api.syntropy.com.ng"| api

  subgraph project["OpenShip project syntropy — private network"]
    web["web<br/>Next.js :3000<br/>org console, portal, agent, marketing<br/>127.0.0.1:3100"]
    admin["admin<br/>Vite static :8080<br/>platform orgs and subscriptions<br/>no host port"]
    api["api :8080<br/>syntropy_app"]
    worker["worker<br/>syntropy_worker BYPASSRLS"]
    pg[("postgres:16<br/>db syntropy")]
    radius["radius<br/>127.0.0.1:1812-1813/udp"]
  end

  subgraph hostnet["Host namespace, started only by wireguard-ensure"]
    wg["syntropy-os-wireguard<br/>10.0.0.1/24 UDP 51820"]
    hub["syntropy-os-hub-agent :8090<br/>alias wireguard"]
  end

  web -->|"/v1 proxy, portal only"| api
  admin -->|"HTTPS Bearer or cookie<br/>no Paystack, no SQL"| api
  api --> pg
  worker --> pg
  radius --> pg
  api --> hub
  worker --> hub
  mt -->|"Auth/Acct to 10.0.0.1<br/>DNAT, no masquerade"| wg
  wg -->|"src preserved"| radius
  mt -.->|"until cutover: public UDP<br/>platform secret, catch-all"| radius
  hub -->|"CoA 3799/1700 over WG"| mt
```

The edge is not replaced. `admin` is a new service in `openship.json` and `deploy/compose/docker-compose.openship.yml`, same shape as `api`: `exposed: true`, `exposedPort` `"8080"`, `customDomain` `admin.syntropy.com.ng`, no `ports` entry on `0.0.0.0`. DNS A for `admin.syntropy.com.ng` points at `169.58.144.247`, the same way `api.syntropy.com.ng` already does. The operator attaches that domain in the existing OpenShip project. They do not run `openship edge takeover`. `www` stays a project domain on web port 3000. It is not a pattern for path-splitting, and this design does not ask the edge to send `/admin` on `syntropy.com.ng` to a different container.

`SYNTROPY_CORS_ORIGINS` on api and worker gains `https://admin.syntropy.com.ng`. It already lists the web origins and `https://api.syntropy.com.ng`. The admin container does not proxy `/v1`. The portal keeps the Next rewrites because captive clients are walled-gardened to `syntropy.com.ng` and `login.hotspot`, and because Pulse already calls the web origin.

### Tenant lifecycle

```mermaid
sequenceDiagram
  participant Op as Platform admin or CLI
  participant API as api
  participant DB as Postgres
  participant Mail as later, not this VPS yet

  Op->>API: provision-admin, or activation redeem, or later signup
  API->>DB: organizations + users or membership + sealed radius secret
  Note over API,DB: operator and activation insert status=active
  Note over API,Mail: public signup stays unmounted
  Op->>API: POST /v1/orgs/me/members
  API->>DB: second membership if email exists
  Op->>API: POST /v1/auth/switch-org
  API->>DB: membership and o.status=active
  API-->>Op: new JWT, org_id from the row, audit auth.org_switch
  Op->>API: POST /v1/platform/orgs/{id}/suspend
  Note over API: plat claim, audited, not the live org in any test
  API->>DB: status=suspended via platform definer
  Note over API,DB: login, portal, enroll fail closed in PR 4 and PR 6
  Note over API,DB: RADIUS Access-Accept continues until PR 18 enforce
```

**Create.** Three callers, all already funneled through `onboard.Service.CreateOrganization` except the unmounted `orgs.Handler.Create`:

| Caller | Who | Status on insert | When |
| :--- | :--- | :--- | :--- |
| `cmd/provision-admin` | Operator shell. Password on stdin or `SYNTROPY_PROVISION_PASSWORD`. | `active` | First company and any later operator-created company. Stays available while signup is unmounted. |
| `platformadmin.Seed` | API start. `SYNTROPY_SEED_ADMIN_*` empty in production. Setup token, 24h, `POST /v1/platform/admin/setup`. | `active` | Already the platform operator. Do not point seed env at the live company. |
| `activation.Service.Redeem` | Single-use code minted by `RequirePlatformAdmin`. Rate-limited per IP. | `active` | The code is the proof. Redeem already releases the code on error. |
| `POST /v1/onboarding/organizations` | Public. | not mounted | Stays unmounted. A later signup PR may insert `pending` only after the script gate. Do not add `pending` before that PR. The check constraint today has no `pending`. |

**Second company for an existing email.** Add `POST /v1/orgs` as an authenticated route, not the unmounted public handler. Body is `{ "name": "..." }`. The caller becomes `owner` of a new organization. No second `users` row. `orgs.Service.Create` learns a mode that accepts an existing `user_id` and skips the email insert. The unauthenticated `Create` signature used by provision-admin and activation still creates the user and still returns `ErrConflict` on a duplicate email. Audit `org.create`. The new org gets its own sealed RADIUS secret (AAD uses the new org id) and its own `org_network_profiles` row via the existing provision job. It does not receive `SYNTROPY_RADIUS_SECRET` in any artifact once the script PR has landed. Until that PR, this route stays unmounted too, so a second company cannot be enrolled onto the platform secret. The route mounts in the same PR that removes the platform secret from new scripts. That company's `EnrollEdge` still calls `upsertPlatformNAS` with `s.radiusSecret` only, so the `0.0.0.0/0` row does not take the new org's secret.

**Invite.** `POST /v1/orgs/me/members` stays. Roles remain `admin`, `cashier`, `viewer`. Owner is not an invite role (`ParseInviteRole`). Password is required only when the email is new.

**Switch.** `POST /v1/auth/switch-org` stays. The membership lookup, including `organizations.status = 'active'`, runs inside `syntropy_switch_member` (see row-level security). A missing membership and a non-active org both return today's client response: `403 AUTH_FORBIDDEN` with "Not a member of that organization" (`orgs/handler.go`). `ORG_NOT_MEMBER` is the audit `reason` today, not an HTTP code. It appears once in Go. A non-active org writes audit `reason` `ORG_NOT_ACTIVE` on a row whose `org_id` is the caller's current org, with the target id in metadata. `ORG_NOT_MEMBER` uses that same caller org. `orgs/handler.go` today sets `OrgID` to the target on both the denial and the success insert, with `from_org_id` only in metadata. The denial stays on the caller's org, which is the GUC the Bearer token already set. The success insert is the one that moves: `syntropy_switch_member` accepts the target, `WithResolvedOrg` sets `syntropy.org_id` to the target, and the row's `org_id` equals that GUC. The client string does not change and does not contain the status. `ORG_NOT_ACTIVE` is not a new client error code.

**Suspend and restore.** New routes, `RequirePlatformAdmin` only:

- `POST /v1/platform/orgs/{orgId}/suspend`
- `POST /v1/platform/orgs/{orgId}/restore`

Both require the body `{ "confirm_name": "<organizations.name>" }` so a mis-click cannot match. The write is `syntropy_platform_set_org_status`, not an `UPDATE` from `syntropy_app` under the caller's JWT org. The function inserts `audit_logs` as the table owner with `actor_type=user`, action `platform.org_suspend` or `platform.org_restore`, and `org_id` of the target. `RecordStandalone` is not the path: under RLS that insert would match zero rows and the error is swallowed. There is still no tenant-owner path to set `status`. The live org `506a3ec4-2337-492c-9897-8a0d213bace8` is refused in the handler test and is not suspended from any fixture. Suspend does not drop rows, does not rotate the KMS key, and does not delete the WireGuard peer in the first version. From PR 4 and this route, login, refresh, switch-org, portal resolve, redeem, intent, enroll, and bootstrap fail closed. RADIUS does not. PR 7 installs `syntropy_site_authorize` in shadow, which logs and does not `reject`. `radcheck` still authorizes until PR 18 sets `SYNTROPY_SITE_AUTHZ=enforce`. Sessions already open run until `Session-Timeout`, CoA, or `CloseStale` (4 minutes). The same suspend transaction inserts `coa_disconnect` outbox rows for open entitlements of that org. The worker can see every org. It does not use the platform secret in a new script.

**Delete and export.** `POST /v1/platform/orgs/{orgId}/delete` sets `status=deleted` through the same definer, after the same name confirmation plus `{ "confirm": "delete" }`. It does not `DROP` and does not cascade-delete from the handler. `deleted` fails closed on the HTTP paths the same way as `suspended`, and on RADIUS only after PR 18. `GET /v1/orgs/me` already hides `deleted`. Export is `POST /v1/platform/orgs/{orgId}/export`, audited `platform.org_export`. The worker writes a gzip of org-scoped rows into `platform_org_exports.payload` (`bytea`). `api` and `worker` do not share a filesystem. `docker-compose.openship.yml` shares `pg_data` and nothing else. There is no new host volume. `POST` returns `{ "export_id": "..." }` and does not return the gzip. `GET /v1/platform/orgs/{orgId}/exports/{exportId}` requires `plat` and not `sup`, audits `platform.org_export_download`, streams the blob, and deletes the row only after the response has been fully written. A failed write leaves the row. The worker also deletes rows older than 24 hours. Columns excluded from the gzip: every `*_ciphertext`, `*_dek_wrapped`, `radius_secret_*`, `password_hash`, `token_hash`, `rate_limit_key`, and `nas.secret`. Customer phones and payment amounts are included because they are the tenant's own ledger and the request is the platform operator, audited. This is not a second database and not a backup replacement. `deploy/compose/backup.sh` stays `pg_dump` of the whole database. The WireGuard volume `syntropy_os_wireguard_config` is still not in that dump. Losing it means re-enroll. A later ops change can copy that volume. It is not required to isolate tenants.

**Pending public signup.** Not in this rollout. When it is added, it is a superseding note on ADR 0013, not a silent default change. Public create inserts `pending`, which means altering `organizations_status_check`. Pending fails every check that `suspended` fails. A single-use SHA-256 email token, same shape as `newCompleteToken` (32 random bytes, base64 RawURL, hash stored), flips the row to `active`. Operator and activation creates stay `active` and do not send mail. There is no mailer in `services/api` today. Do not bolt Termii, which is per-org BYOK and empty on a new org, into platform mail. Until that mailer exists, the route stays unmounted even after scripts are clean. The script test is necessary and not sufficient.

### Access plane

#### Tiers

| Tier | Who | Authentication | Authorization | CoA | This VPS |
| :--- | :--- | :--- | :--- | :--- | :--- |
| A | Managed MikroTik with a WireGuard `/32` | Packet source is `host(routers.wg_allowed_ip)`. Secret is the org secret, not `SYNTROPY_RADIUS_SECRET`. | `syntropy_site_authorize` | Tunnel, UDP 3799 then 1700, hub-agent | The live router, after the proof. New routers, after the script PR. |
| B | Stable public IPv4, no tunnel | Its own `nas` row and secret. Dynamic clients. `require_message_authenticator = yes`. | Same function | Off. `Session-Timeout` and `CloseStale`. UI must not say otherwise. | Not until the static catch-all is gone. A public IP would otherwise match `syntropy-cgnat` and the platform secret. |
| C | No stable IP and no tunnel | Refuse. Error `NAS_TIER_UNSUPPORTED`. No `nas` row. | — | — | Never `0.0.0.0/0` as a product NAS. |

`router_access_points` (migration `000044`) stays a bridged radio, not a RADIUS client. Organization is the company. Site is the venue: price list and voucher scope. NAS is `routers` for tier A, and later a `nas` row with `router_id` null for tier B. The captive URL stays `routers.portal_slug`.

That last sentence rejects the 2026-10-24 draft's first move, which redirects `/p/{routerSlug}` to a new site slug. The rejection is from the code. `ResolveRouterBySlug`, `RedeemVoucher`, `customeraccounts.routerBySlug`, `payments.CreateIntent`, and `portal/captive.go` all key off `routers.portal_slug`. `sites` has no slug column. The live hotspot profile and `DefaultHotspotDNSName` (`login.hotspot`) already point at the router slug. A redirect inside the walled garden is a new failure for the one router this host must not drop. Site scope is the authorization predicate and `packages.site_id`. A second router on the same site gets its own slug and shows the same site packages. The old slug keeps working.

#### What a new script contains

`ShouldUsePlatformRADIUS` is removed from secret selection in `Bootstrap` and `enrollNetContext`. It is not a tier. When `routers.wg_allowed_ip` is set, `RenderRSC` still emits two `/radius` rows. `rsc.go` removes every client whose comment matches `syntropy` and then adds both. Auth stays on the first row. The second row is what makes RouterOS accept CoA from the hub. Do not drop it.

- `service=hotspot,ppp`, `address` = hub tunnel address `10.0.0.1` (`SYNTROPY_WG_SUBNET` base plus `.1`), `src-address` = the peer address without the mask, `secret` = the org secret just decrypted with `kms.AAD(orgID, PurposeRadiusSecret)`, comment `syntropy-radius`. `RadiusOverWG` is true whenever the peer address exists, so `src-address` is emitted.
- `service=login`, `address` = the same hub address, `secret` = that same org secret, `timeout=1s`, comment `syntropy-coa-source`. `rsc.go` already says `service=login` is not a second authentication server. Keep that comment and that row.

`RadiusHost` for the hotspot/ppp row stops being the public A record for tier A. Guest `AllowedIPs` stay the peer `/32`. Auth and accounting on the tunnel are management packets, not customer traffic (ADR 0007). The linuxserver `ALLOWEDIPS=0.0.0.0/0` template is not copied onto peers.

`includeSecrets` does not gate the RADIUS secret. `Bootstrap` sets `RadiusSecret: radiusSecret` with the comment "always inject org secret (re-exportable)" (`fleet/service.go`), and `RenderRSC` writes `/radius add ... secret=` whenever `RadiusSecret` is non-empty (`rsc.go`). `includeSecrets` gates the WireGuard private key and the named admin password only. The comment at the hub-peer registration says so. `FetchBootstrapRSC` serves the stored artifact and does not re-render. The setup UI's bootstrap call does re-render. Importing that render does not require `rotate=true`. After this change, that import would move the router off the platform secret. "Do not press rotate" is not the control.

The control is a handler check in the script PR, on three entry points, for router `bbccb1b3-ad51-463b-a6bc-3fec691eb21b`:

- `Bootstrap` returns `409 BOOTSTRAP_FROZEN` before it renders, before `upsertPlatformNAS`, and before a tier-A `nas` insert.
- `IssueEnrollToken` returns the same `409` and does not mint a token.
- `EnrollEdge` (`POST /v1/edge/enroll`) is the handler that returns `radius_secret`. After the token-hash lookup has identified that router, and before `UPDATE enrollment_tokens SET consumed_at` (`fleet/enroll.go`, the consume that today runs before `upsertPlatformNAS`), it returns `409 BOOTSTRAP_FROZEN`. It does not build `enrollResponseData`. A token already issued for that router (TTL defaults to 15 minutes) stays unconsumed. `nc.radiusSecret` is not copied into a response.

`FetchBootstrapRSC` still serves the stored artifact. That artifact is the script the router already has. PR 16 is the only change that removes that UUID from the freeze list, and it does so in the maintenance window after the previous artifact has been copied.

`upsertPlatformNAS` keeps writing `nasname = 0.0.0.0/0` with `s.radiusSecret` (`SYNTROPY_RADIUS_SECRET`) until PR 19. `Bootstrap`, `EnsurePlatformNAS`, and `EnrollEdge` all pass that argument. `EnrollEdge` today passes `nc.radiusSecret`. `enrollNetContext` copies `s.radiusSecret` only while `ShouldUsePlatformRADIUS` is true; otherwise it is the decrypted org secret, truncated to 64 characters. PR 15 removes that function from secret selection, so `nc.radiusSecret` becomes the org secret. `upsertPlatformNAS` then `DELETE`s `nasname = 0.0.0.0/0` OR `shortname = syntropy-cgnat` and inserts whatever secret it was given. PR 15 also mounts authenticated `POST /v1/orgs`. A second company's enroll would replace the secret `syn-bbccb1b3ad5` still uses on the public path. `read_clients = no`, so packet auth stays on `clients.conf`, and CoA's env-empty fallback reads this row. The call argument stays `s.radiusSecret` on every path that still calls the function, including a second company's enroll.

The per-router row is a different insert, `upsertTierANAS`, in the same transaction as a render and as an `EnrollEdge` that is allowed to complete: `nasname` = `host(wg_allowed_ip)`, `shortname` = the 11-hex identifier, `secret` = the org secret, `org_id` and `router_id` set. It does not delete `0.0.0.0/0`. The frozen router does not take this insert until PR 16, and that insert commits before the HTTP response returns the script. A failed dynamic lookup rejects. It does not fall through to the catch-all. The row has to exist before the router starts sending the org secret from `10.0.0.2`.

A unit test renders a script with `SYNTROPY_RADIUS_SECRET` set to a 16+ character fixture and fails if that fixture appears in the output. The production flag `SYNTROPY_ALLOW_SIGNUP` stays `0` until that test is green in CI. The test fixture is not the production secret. The production secret is never printed, mailed, or written into a golden file. PR 15 does not deploy until PR 14b has shown a non-live peer accept with an org secret. The live router's already-delivered script is unchanged by the merge.

#### Source address across the WireGuard namespace

FreeRADIUS is the `radius` container. `10.0.0.1` is inside `syntropy-os-wireguard`. If the packet is masqueraded, FreeRADIUS sees the docker bridge address, misses `10.0.0.0/24`, and falls through to `syntropy-cgnat`. A router that has already been given the org secret then fails, because the catch-all expects the platform secret.

`wireguard-ensure` is the only place that may add the forward, because it is already the only `docker.sock` holder:

1. In the WireGuard netns, DNAT UDP `dpt 1812` and `1813` destined to `10.0.0.1` to the `radius` container address. No `MASQUERADE`, no `SNAT`.
2. On the project bridge, route `10.0.0.0/24` via the WireGuard container's project-network address, so the reply to `10.0.0.2` returns through `wg0`. Conntrack handles the DNAT reverse.
3. Do not add a default route in the WireGuard namespace.
4. A probe from a netns address in `10.0.0.0/24` must show `Packet-Src-IP-Address` equal to that address in the FreeRADIUS log. The probe is not the live peer until the cutover PR.

Public UDP 1812/1813 is a different path and stays until the loopback rebind. The wg DNAT does not touch it. The live router keeps sending to the public address with the platform secret.

#### Dynamic clients beside the catch-all

`read_clients` stays `no`. Re-verified: the module comment and `clients.conf` both say a SQL load duplicates `syntropy-cgnat` and fights `require_message_authenticator`. The README that says `read_clients = yes` is wrong. Do not flip the module to match the README.

Add a client that is more specific than `0.0.0.0/0`:

```
client dynamic_tunnel {
    ipaddr = 10.0.0.0/24
    proto = udp
    dynamic_clients = dynamic_clients
    lifetime = 0
    max_clients = 1024
    require_message_authenticator = yes
    limit_proxy_state = yes
}
```

`max_clients = 1024` (raised from 64 on fix/deploy-readiness) leaves headroom over the hub address pool; it only caps the in-memory dynamic client table. `deploy/radius/Dockerfile` is `FROM freeradius/freeradius-server:3.2.8`. That line stays. Stock FreeRADIUS 3.2 learns at most one new dynamic client per second. That is acceptable: a peer is learned once (`lifetime = 0`), not once per login. It is not a reason to raise the SQL pool. After a restart the fleet relearns at that rate. The live router is still on the public path, so a restart does not depend on that relearn. CI's config check is `freeradius -XC`, matching the image `CMD` binary.

`syntropy_radius_client(src inet)` is `SECURITY DEFINER`, `search_path = pg_catalog, public`, owned by `syntropy_migrate`. It returns `nas.secret` for the router whose `wg_allowed_ip` equals `src`, `routers.status <> 'disabled'`, and `organizations.status = 'active'`. It returns no row for anything else. It never returns the `0.0.0.0/0` row. `REVOKE ALL ON FUNCTION syntropy_radius_client(inet) FROM PUBLIC` is in the same migration as `GRANT EXECUTE` to `syntropy_radius` only. Postgres grants `EXECUTE` to `PUBLIC` by default. The finance functions in `000048_accounting_journal.up.sql` already revoke it. Copy that, do not invent a weaker pattern.

The virtual server is a file, not a comment. PR 14 adds `deploy/radius/raddb/sites-available/dynamic_clients` and enables it. `clients.conf` names `dynamic_clients = dynamic_clients`. A missing server makes `freeradius -XC` fail, and the process does not start. The catch-all cannot answer if the process is down.

```
server dynamic_clients {
    authorize {
        if (&Packet-Src-IP-Address !~ /^10\.0\.0\.[0-9]+$/) {
            reject
        }
        update control {
            &FreeRADIUS-Client-Secret := "%{sql:SELECT syntropy_radius_client('%{Packet-Src-IP-Address}')}"
        }
        if (!&control:FreeRADIUS-Client-Secret) {
            reject
        }
        update control {
            &FreeRADIUS-Client-IP-Address := "%{Packet-Src-IP-Address}"
            &FreeRADIUS-Client-Shortname := "%{Packet-Src-IP-Address}"
            &FreeRADIUS-Client-NAS-Type := "other"
            &FreeRADIUS-Client-Require-MA := yes
        }
        ok
    }
}
```

`Packet-Src-IP-Address` is the only expansion in that `SELECT`, and the `if` above it allows only a dotted address in `10.0.0.0/24`. An empty function result `reject`s. It does not add a client and it does not fall through to `syntropy-cgnat`. Most-specific client already selected `dynamic_tunnel`.

Most-specific client wins. A packet from `10.0.0.2` matches `dynamic_tunnel`, not `syntropy-cgnat`. A packet from a CGNAT address still matches `syntropy-cgnat`. That is the property that keeps the live router up while a lab peer uses the org secret. The integration test sends one Access-Request from a non-live tunnel address with the platform-secret fixture and expects reject, and one from a non-tunnel address with the catch-all fixture and expects the existing accept path. It does not source the reject test from `10.0.0.2`. That address is the live peer.

`nas` rows for tier A use `nasname` = the peer address, `shortname` = the 11-hex NAS identifier (unique, `idx_nas_shortname`), `secret` = the org secret, `org_id` and `router_id` set. `nas` already has `org_id` and `router_id` (`000002`). The columns are `id`, `nasname`, `shortname`, `type`, `ports`, `secret`, `server`, `community`, `description`, `org_id`, `router_id`. No later migration adds one. They are not loaded at start because `read_clients = no`. They exist so `syntropy_radius_client` can read `secret` as the function owner.

A column `REVOKE` does not remove a table `GRANT`. On Postgres 16, `GRANT SELECT ON nas` plus `REVOKE SELECT (secret)` still allows `SELECT secret`. `pg-sync-roles.sh` grants `SELECT, INSERT, UPDATE, DELETE ON ALL TABLES` to `syntropy_app` and `GRANT SELECT ON nas` to `syntropy_radius` on every start. `000024` and `000035` already granted `SELECT ON nas` to the radius role. `000029` granted all tables to `syntropy_app`. `syncAppPermissions` in `services/api/internal/platform/db/migrate.go` runs from `RunMigrations` after `m.Up()`, on every API start, and grants `SELECT, INSERT, UPDATE, DELETE` on every public table except `finance_%`, `audit_%`, `payments`, `wallet_ledger`, `customer_wallet_txns`, and `webhook_events`. `nas` is not in that exclusion list. A revoke that lived only in the role script is undone the next time the API starts.

Both boot paths end with the same two statements, after every table grant, and `syncAppPermissions` runs them when the role exists:

```sql
REVOKE SELECT ON TABLE public.nas FROM syntropy_app, syntropy_worker, syntropy_radius;
GRANT SELECT (id, nasname, shortname, type, ports, server, community, description, org_id, router_id)
    ON TABLE public.nas TO syntropy_app, syntropy_worker, syntropy_radius;
```

That list is every `000002` column except `secret`. Table-level `INSERT`, `UPDATE`, and `DELETE` stay for `syntropy_app`, so `upsertPlatformNAS` and `upsertTierANAS` can write `secret`. Those statements do not `RETURNING secret`. `DELETE WHERE nasname` or `shortname` uses the column `SELECT` on those two names. `syntropy_radius` does not gain `INSERT` or `UPDATE` on `nas`. `BYPASSRLS` on `syntropy_worker` does not bypass column privileges. The only readers of `secret` are `syntropy_radius_client` (`EXECUTE` to `syntropy_radius`) and `syntropy_coa_secret` (`EXECUTE` to `syntropy_worker`). `syntropy_app` has neither `EXECUTE`. The API decrypts the org secret from `organizations` with AAD when it renders a script. Do not edit `000024`, `000029`, or `000035`; they have been applied, and these boot statements override them. Default privileges still grant table `SELECT` on tables created later. `nas` already exists, and the trailing statements are what keep it. Both embeddings of `pg-sync-roles.sh` move with the script. A test as each of the three roles expects `SELECT secret FROM nas` to fail and `SELECT nasname FROM nas` to succeed.

#### Site authorization, one predicate

`radiuswriter` keeps writing one `NAS-Identifier ==` row until the enforce deploy. It does not write a second one. The predicate is new, and in shadow mode it does not reject.

```sql
CREATE FUNCTION syntropy_site_authorize(p_user text, p_nas text, p_src inet)
RETURNS boolean
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT EXISTS (
        SELECT 1
        FROM entitlements e
        JOIN routers sold ON sold.id = e.router_id AND sold.org_id = e.org_id
        JOIN routers nasr
          ON nasr.org_id = e.org_id
         AND nasr.site_id = sold.site_id
         AND nasr.nas_identifier = p_nas
         AND nasr.status <> 'disabled'
        JOIN organizations o ON o.id = e.org_id AND o.status = 'active'
        WHERE e.radius_username = p_user
          AND e.status IN ('active', 'grace')
          AND p_nas ~ '^syn-[0-9a-f]{11}$'
          AND (
                host(nasr.wg_allowed_ip) = host(p_src)
                OR (
                    p_src IS DISTINCT FROM host(nasr.wg_allowed_ip)::inet
                    AND EXISTS (
                        SELECT 1 FROM nas catchall
                        WHERE catchall.nasname = '0.0.0.0/0'
                    )
                )
          )
    );
$$;
```

The legacy arm is the residual hole: while `0.0.0.0/0` exists, a holder of the platform secret can still assert any 11-hex identifier. The function does not pretend otherwise. The arm becomes false when that row is gone, which is the last PR, after the live proof. The tunnel arm is the real check: the NAS identifier must belong to a non-disabled router on the same site as the entitlement, the org must be `active`, and the packet source must be that router's WireGuard address. Same site, not same router, so a second tier-A router on the venue can accept a voucher sold on the first. The identifier class is 11 hex digits because that is what `CreateRouter` emits.

Unlang in `sites-enabled/default`, after the undashed `sql` module in `authorize`, is the site predicate. It is not the whole policy. `syntropy_site_authorize` is `STABLE` and a `SELECT`. It does not write `radius_client_seen`, and it is not changed to `VOLATILE` to do so. `docker-entrypoint.sh` `has_module_call` treats a dashed name as present, so this call is not dashed. User-Name is expanded only after it matches the username `radiuswriter` actually writes (`e_` or `p_` plus 32 hex digits, `radiuswriter/username.go`). NAS-Identifier is expanded only after the 11-hex check. Anything else takes the shadow or enforce branch as a would-reject, and the SQL function is not called with that string.

```
if (&User-Name !~ /^(e|p)_[0-9a-f]{32}$/ || &NAS-Identifier !~ /^syn-[0-9a-f]{11}$/) {
    update control {
        &Tmp-String-0 := "f"
    }
}
else {
    update control {
        &Tmp-String-0 := "%{sql:SELECT CASE WHEN syntropy_site_authorize('%{User-Name}', '%{NAS-Identifier}', '%{Packet-Src-IP-Address}'::inet) THEN 't' ELSE 'f' END}"
    }
}
if (&control:Tmp-String-0 != "t") {
    # SYNTROPY_SITE_AUTHZ=shadow: linelog site_authz_would_reject, do not reject
    # SYNTROPY_SITE_AUTHZ=enforce: reject
}
```

The same policy file inserts the observation from `post-auth`, which runs on Access-Accept. It does not run inside `Post-Auth-Type REJECT`, and the `dynamic_clients` virtual server does not call it. `syntropy_note_client_seen(p_nas text, p_src inet)` returns `boolean`, is `VOLATILE`, `SECURITY DEFINER`, owner `syntropy_migrate`, `search_path = pg_catalog, public`, `REVOKE ALL FROM PUBLIC`, `EXECUTE` only for `syntropy_radius`. It upserts `radius_client_seen` when `nas.shortname = p_nas`, `nas.nasname = host(p_src)`, and `nasname` is not `0.0.0.0/0`. A packet that arrives before that tier-A row exists writes nothing.

```
post-auth {
    if (&Packet-Src-IP-Address =~ /^10\.0\.0\.[0-9]+$/ && &NAS-Identifier =~ /^syn-[0-9a-f]{11}$/) {
        update request {
            &Tmp-String-1 := "%{sql:SELECT syntropy_note_client_seen('%{NAS-Identifier}', '%{Packet-Src-IP-Address}'::inet)}"
        }
    }
}
```

The entrypoint wraps the `reject` in the enforce branch only. Shadow logs `site_authz_would_reject` and does not `reject`. `enforce` rejects when the function is false and is also the deploy that stops inserting `NAS-Identifier ==`. Default in the manifest is `shadow` until the shadow log for `syn-bbccb1b3ad5` is clean, then `enforce` in its own PR. Shadow is not fail-closed. `deploy/radius/healthcheck.sh` checks that `freeradius` or `radiusd` is running and that the grant probe passes. It is not an HTTP readiness, and `openship.json` gives the `radius` service ports and no `readiness` block. A bad unlang file makes the process crash. OpenShip will not fail that deploy on an HTTP probe that does not exist. PR 7 and PR 14 run `freeradius -XC` in CI against an image that still contains `client syntropy-cgnat`, and the entrypoint runs the same check before `exec`. Rollback is the previous image tag, not a readiness gate.

`Class` stays the entitlement id. `000045` and the Class opt-in in `patch-sql-queries.sh` stay. Do not add `radacct.nasidentifier`.

#### Accounting-On

`patch-sql-queries.sh` replaces the stock `accounting-on` query with a no-op (`SELECT true WHERE false`) so a shared CGNAT `nasipaddress` cannot close another tenant. Two `SECURITY DEFINER` functions, also revoked from `PUBLIC`, do the update. Unlang chooses. It does not paste `%{NAS-Identifier}` into a query string.

- `syntropy_accounting_on_specific(p_src inet)` closes open `radacct` rows whose username joins to an entitlement on the router with `host(wg_allowed_ip) = host(p_src)`.
- `syntropy_accounting_on_legacy(p_nas text)` runs only when `p_nas ~ '^syn-[0-9a-f]{11}$'` and the catch-all row still exists. It closes open rows for entitlements on that NAS's site, not every row with the same `nasipaddress`.

`syntropy_radius` gets `EXECUTE` and no new table grants. `000024` and `000035` are the grant-loop precedent.

#### CoA secret

`packetSecret` in `outbox/worker.go` stays the platform env secret for every router that has not yet presented the org secret. The SQL fallback `SELECT secret FROM nas WHERE nasname = '0.0.0.0/0'` is removed in PR 14b, which is after the column grants in PR 5 have taken table `SELECT` off `nas`. `syntropy_worker` cannot read `secret` either. `secretForNAS` calls `syntropy_coa_secret(nasname text)`, `SECURITY DEFINER`, `EXECUTE` granted only to `syntropy_worker`, and only when `radius_client_seen` has a row for that NAS identifier whose `src` is `host(wg_allowed_ip)` and `seen_at` is after the tier-A `nas` row was written. Otherwise it returns the env secret. The row is written by the `post-auth` call to `syntropy_note_client_seen` in the same policy file as `syntropy_site_authorize`. `radpostauth` does not store `Packet-Src-IP-Address`, and the `STABLE` authorize function does not insert. Until the observation exists, CoA uses the platform secret. After PR 16 the new script's `syntropy-coa-source` row carries the org secret, so platform-secret CoA to `10.0.0.2` fails until the first Access-Accept from that source has written `radius_client_seen` for `syn-bbccb1b3ad5`. Access-Accept can succeed in that gap. Disconnect CoA cannot. The PR 16 proof requires that row, with `src = 10.0.0.2` and `seen_at` after the tier-A insert, before it treats `secret_source=org` as the CoA result. The live router's current `syntropy-coa-source` row still has the platform secret, which is why CoA stays on the env secret until that proof. The script change is atomic: both `/radius` rows, `src-address`, and the org secret together. The `service=login` row uses the secret the router will actually use for CoA, which is the org secret only on a script this design has rendered, and the platform secret on the script the live router already has. Tier B `coa_available` is false. Rotation with `lifetime = 0` is not live until FreeRADIUS restarts and the router has loaded the new secret. The API response for a rotate says so. Do not set `lifetime = 300`. That would relearn every peer at one client per second. `outbox/worker.go` is on PR 14b, not left implied.

#### Loopback publish

Change `openship.json` and `docker-compose.openship.yml` radius ports from `1812:1812/udp` to `127.0.0.1:1812:1812/udp`, and the same for 1813. Do not publish 1812 on `0.0.0.0`. Other compose files (`docker-compose.yml`, `docker-compose.local.yml`, `docker-compose.dokploy.yml`) are not this host. Leave them. The change merges only after `systemctl is-enabled syntropy-radius-publish.service` is true on the VPS, because today the unrestricted bind is what answers if the DNAT unit is missing. `wireguard-ensure` already installs that unit. The PR does not remove the catch-all and does not change the live script.

### Row-level security

RLS is defense in depth against a forgotten `WHERE org_id`. It is not a wall against a compromised API process. `syntropy_app` is the role that sets the GUC. A handler that sets the GUC to the wrong org defeats the policy. The JWT middleware is what picks the org. RLS makes a raw `SELECT * FROM packages` return no rows.

**GUC.** `syntropy.org_id`, text, empty when unset. `pgxpool` `BeforeAcquire` reads `middleware.OrgID` from the query context and runs `SELECT set_config('syntropy.org_id', $1, false)`. `AfterRelease` sets it back to empty so a pooled connection cannot leak. `middleware.OrgID` is set only from a Bearer JWT (`Authenticate` in `platform/middleware/auth.go`). Login, refresh, slug resolve (fleet and `customeraccounts`, including the `main` sole-router count), agent login, webhook token lookup, enrollment, and customer-session hash run before that, on tables this section puts under a policy. Those statements do not use the GUC. They call the definers below, which return an org id, and only then does the handler call `WithResolvedOrg`. A client field named `org_id` is not copied into that context. Webhooks already resolve `webhook_path_token` to one org and then HMAC with that org's secret (`webhooks/handler.go`, `credentials/service.go`). The definer returns the org id and not the ciphertext. The HMAC load runs after the GUC is set.

**Lookups that run before the GUC exists.** Each function is `SECURITY DEFINER`, owner `syntropy_migrate`, `SET search_path = pg_catalog, public`, `REVOKE ALL FROM PUBLIC`, `GRANT EXECUTE` to `syntropy_app` only. They are the same shape as `finance_post`.

| Function | Replaces | Returns |
| :--- | :--- | :--- |
| `syntropy_login_membership(p_user uuid)` | The `org_members` select in `auth.Service.Login` | Latest active membership whose org is `active`. No row is `ErrMemberInactive`. |
| `syntropy_list_memberships(p_user uuid)` | `ListMemberships` | Every active membership of an active org. One GUC cannot. |
| `syntropy_refresh_member(p_user uuid, p_org uuid)` | The `users` join `org_members` in `Refresh` | Email, user status, membership status, role, `is_platform_admin`, org status. `refresh_tokens` itself stays outside RLS. |
| `syntropy_switch_member(p_user uuid, p_org uuid)` | `SwitchOrg`'s membership select | Role only when the membership is active and the org is active. The caller's GUC is still the old org. |
| `syntropy_resolve_router_slug(p_slug text)` | `ResolveRouterBySlug`'s slug select, `customeraccounts.routerBySlug`, the sole-router count in `customeraccounts.router` (`slug == fleet.LegacyCaptiveSlug`, which is `"main"`), and the `LegacyCaptiveSlug` count in `ResolveRouterBySlug` (`FROM routers r WHERE r.status <> 'disabled'`) | Router, site name, org id, org status. When the slug misses and `p_slug` is `main`, the function counts routers with `status <> 'disabled'` whose organization is `active` (the join `customeraccounts.router` already uses) and, when that count is 1, returns that router. The Go methods do not keep their own `SELECT` against `routers`. The caller sets the GUC only when status is `active`, and only then runs account, rate-limit, and audit queries. Captive, redeem, `CreateIntent`, and `/portal/{routerSlug}/account/login`, `register`, and `auth-context` all start here. |
| `syntropy_agent_by_phone(p_phone text)` | `LoginAgent`'s phone select | Matching agent rows. Ambiguous phone stays the current error. GUC is set from the chosen row. |
| `syntropy_webhook_org(p_token text)` | `WHERE webhook_path_token = $1` on `paystack_credentials`, and the telegram token on `comms_credentials` | `org_id` only. |
| `syntropy_enrollment_org(p_token_hash text)` | Enrollment token load | `org_id` and `router_id` via `routers`. |
| `syntropy_customer_session_org(p_hash bytea)` | Customer session cookie load | `org_id` from `customer_account_sessions.token_hash`. |
| `syntropy_bootstrap_artifact(p_token text)` | `FetchBootstrapRSC` | Stored script bytes. This download does not re-render. |
| `syntropy_insert_organization(...)` | The insert of `organizations` and the owner `org_members` row inside `orgs.Service.Create` | New org id. The caller then `set_config('syntropy.org_id', new_id, true)` for the rest of that transaction, so the sealed-secret update matches `WITH CHECK`. Provision-admin, activation redeem, and authenticated `POST /v1/orgs` all use it. A GUC pointing at the caller's old org does not satisfy `id = current org`. |

Platform suspend, restore, and delete are `syntropy_platform_set_org_status(p_org uuid, p_status text, p_actor uuid)`. It updates a row only when `current_setting('syntropy.platform_admin', true) = 'on'`. It does not require `syntropy.org_id` to equal `p_org`. The API does not point the tenant GUC at the target. The function inserts the audit row itself, as owner, with the target `org_id`. A normal `UPDATE organizations` from the platform admin's home org matches zero rows and does not error. That is why the definer exists.

**Worker bypass.** The worker claims any org's outbox, sweeps expiry, runs `CloseStale`, and scrubs MACs. One GUC cannot see every org in one statement. New role `syntropy_worker` with `BYPASSRLS`, created in `deploy/compose/pg-sync-roles.sh`. That script is copied into `openship.json` `advanced.files` and into the `PG_SYNC_B64` blob in both `openship.json` and `docker-compose.openship.yml`. All three copies move together. Password is `POSTGRES_WORKER_PASSWORD` in the OpenShip env store, not in git. The worker's `SYNTROPY_DATABASE_URL` uses `syntropy_worker`. The API's URL stays `syntropy_app`. The worker still writes `org_id` on every insert it already writes. Bypass is not a license to insert a null org.

**FreeRADIUS bypass.** Do not grant `BYPASSRLS` to `syntropy_radius`. Do not enable RLS on the tables it reads and writes. Its grants stay what `pg-sync-roles.sh` and `000035` already list, except `nas`: column `SELECT` on every `nas` column except `secret`, plus `SELECT` on `radcheck`, `radreply`, `radgroupcheck`, `radgroupreply`, `radusergroup`; `SELECT, INSERT, UPDATE` on `radacct`, `radpostauth`, `nasreload`; `SELECT` on `radreply_auth`. New access is `EXECUTE` on the functions above, including `syntropy_note_client_seen`. The SQL module cannot `SET` a tenant GUC per packet. Tenant isolation for those tables is client authentication plus `syntropy_site_authorize`.

**Tables that get a policy**, `ENABLE ROW LEVEL SECURITY`, policy `TO syntropy_app` only:

`USING (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid)`
`WITH CHECK` the same expression.

An empty GUC matches nothing. Fail closed.

| Table | Notes |
| :--- | :--- |
| `organizations` | Policy is `id = current org`, not `org_id`. Inserts go through `syntropy_insert_organization`. Platform directory does not use this policy. |
| `org_members`, `sites`, `routers`, `packages`, `payment_intents`, `payments`, `entitlements`, `vouchers`, `voucher_batches`, `agents`, `wallet_ledger`, `outbox`, `customers`, `devices`, `wg_peers`, `customer_accounts`, `customer_account_sessions`, `customer_account_settings`, `customer_claims`, `customer_account_recoveries`, `customer_wallet_txns` | Direct `org_id`. |
| `paystack_credentials`, `comms_credentials`, `payment_provider_credentials`, `router_bootstrap_artifacts`, `webhook_events` | Direct `org_id`. The pre-GUC token lookup is the definer, not a missing policy. |
| `enrollment_tokens` | `000042` has no `org_id`. `000058` adds `org_id NOT NULL`, backfilled from `routers`, then this same predicate. The hash lookup stays the definer. |
| `expense_ledger`, `notification_logs`, `grace_grants`, `portal_rate_counters`, `org_network_profiles`, `org_provision_jobs`, `router_config_jobs`, `router_outages`, `router_access_points`, `site_media`, `member_push_devices`, `entitlement_outage_credits` | Direct `org_id`. |
| `audit_logs`, `audit_logs_archive` | `000046` dropped `NOT NULL` on `audit_logs.org_id`. `WITH CHECK` is `org_id IS NOT DISTINCT FROM NULLIF(current_setting('syntropy.org_id', true), '')::uuid` when that setting is non-empty, and `org_id IS NULL` when it is empty. A tenant handler with a GUC cannot hide an event by writing NULL. Pre-auth failures, which have an empty GUC, can still insert the NULL rows `000046` allowed. `USING` is `org_id` equal to the GUC, so NULL rows are not listed on a tenant audit page. The check is not widened to "NULL or the current GUC". A non-NULL `org_id` is inserted only after `WithResolvedOrg` has set `syntropy.org_id` to that same id on the connection `RecordStandalone` uses. `RecordStandalone` logs a rejected insert and continues, so the test asserts the row. Successful `auth.login` (`auth/handler.go`, the insert that sets `OrgID` to the membership just returned) follows `syntropy_login_membership` with `WithResolvedOrg` of that org. Failed logins (`LOGIN_THROTTLED`, `AUTH_INVALID_CREDENTIALS`, `AUTH_USER_DISABLED`, `AUTH_MEMBER_INACTIVE`) stay NULL with an empty GUC. `SwitchOrg` denial (`ORG_NOT_MEMBER` and `ORG_NOT_ACTIVE`) writes the caller's current org, which the Bearer token already put in the GUC, and leaves the target id in metadata. Success calls `syntropy_switch_member`, then `WithResolvedOrg` of the target, then inserts that target as `org_id`. The handler does not point the GUC at an org the caller has not just been accepted into. `auditWebhook` inserts that pass `&orgID`, and the `comms.telegram_webhook` insert, run after `WithResolvedOrg` of the resolved org. That set happens before the HMAC load and before the insert. `WEBHOOK_TOKEN_UNKNOWN` stays NULL. `auth.logout`, once it is off `Authenticate`, sets the GUC from claims when claims exist and then inserts that org; no claims means no audit row. Platform status inserts run inside `syntropy_platform_set_org_status` as owner. Worker inserts run as `syntropy_worker` with `BYPASSRLS`. Neither path uses this `WITH CHECK`. |
| `session_bindings` | No `org_id`. Policy is `EXISTS (SELECT 1 FROM entitlements e WHERE e.id = entitlement_id AND e.org_id = current org)`. Do not add a column in this PR. Subqueries in a policy are still subject to RLS on `entitlements`, which is the same GUC, so this does not open a second org. |
| `router_presence` | No `org_id` (`000034`). Policy is `EXISTS (SELECT 1 FROM routers r WHERE r.id = router_id AND r.org_id = current org)`. |
| `platform_org_exports` | New in `000059`. Policy is `current_setting('syntropy.platform_admin', true) = 'on'`, not an org match. The worker inserts with `BYPASSRLS`. |
| Finance tables that already have `org_id`: `finance_journals`, `finance_lines`, `finance_period_closes`, `finance_refunds`, `finance_provider_events`, `finance_settlements`, `finance_settlement_payments`, `finance_bank_matches`, `finance_payment_observations`, `finance_expense_payments`, `finance_contracts` | Same `org_id` predicate. `SECURITY DEFINER` `finance_post` runs as `syntropy_migrate`, the table owner. Do **not** `FORCE ROW LEVEL SECURITY`. Owner bypass is what keeps those functions working. `syntropy_app` is not the owner, so the policy still applies to the API. |

**Tables that do not get a policy, and why.**

| Table | Why not |
| :--- | :--- |
| `radcheck`, `radreply`, `radacct`, `radpostauth`, `radusergroup`, `radgroupcheck`, `radgroupreply`, `radreply_auth`, `nas`, `nasreload` | No reliable tenant column the stock FreeRADIUS queries filter on. `nas.org_id` is null on the catch-all. The radius role must read the non-secret columns. A policy with no matching role denies every row, which would reject every login. `nas.secret` is withheld by never granting table-level `SELECT` on `nas`, then granting the other columns. A column `REVOKE` does not do that. See the dynamic-clients section. RLS is not what protects that column. |
| `users` | No `org_id`. Email is globally unique. `InviteMember` looks up by email before a membership exists. |
| `refresh_tokens` | Lookup is by token hash before the org is known. A policy would make `Refresh` return no row. The membership join is `syntropy_refresh_member`, not a policy on this table. |
| `activation_codes` | Platform-scoped. `redeemed_org_id` is nullable. The route is `RequirePlatformAdmin`. |
| `hub_ip_allocator`, `audit_evidence_keys` | Global. Not a tenant. |
| `host_service_inventory` | Global host inventory (`000012`). No `org_id`. |
| `finance_accounts` | Global chart of accounts (`000048`). No `org_id`. |

Platform directory is `platform_list_organizations()`, `SECURITY DEFINER`, owner `syntropy_migrate`, `REVOKE ALL FROM PUBLIC`, `GRANT EXECUTE` to `syntropy_app`. The function returns rows only when `current_setting('syntropy.platform_admin', true) = 'on'`. `BeforeAcquire` sets that GUC only when the request context is marked by `RequirePlatformAdmin`, not merely because the JWT has `plat`. A platform admin using `/v1/packages` still has only `syntropy.org_id` set and sees one tenant. The function is spoofable by any code in the API process that sets the GUC. The HTTP middleware is the real gate. The GUC check stops a random query in a tenant handler from listing every company.

Do not `FORCE` RLS. Forcing it would put `syntropy_migrate` and the finance functions under the policy and break posting unless every function set the GUC.

Rollout of the policy is the migration that `ENABLE`s it, in the same PR as `BeforeAcquire`, the definers, and the call sites that use them. The integration test runs as `syntropy_app` with RLS on and covers, before the migration is applied on the VPS: `Login`, `Refresh`, `ListMemberships`, `SwitchOrg` into a second org, `ResolveRouterBySlug` for a live-shaped fixture, `LoginAgent`, a webhook token lookup, `orgs.Service.Create`, and a platform status update through the definer. A missed call site returns an empty list, not another tenant's rows. That empty list is the failure mode of the slug lookup itself, which is why the definer is required and the test calls the handler, not only a query that already has a GUC. Rollback is `DISABLE ROW LEVEL SECURITY`. RADIUS is unaffected because those tables have no policy. Existing hotspot sessions keep their `radcheck` rows.

### Composite foreign keys

Next migration number is `000056`. `000055_outage_credit_overlap` is already taken. The 2026-10-24 draft's `000055_site_portal` must not be reused.

**Order.**

1. `000056_commerce_org_keys.up.sql` adds `UNIQUE (org_id, id)` on `sites`, `routers`, `packages`, `payment_intents`, `entitlements`, `vouchers`, and `voucher_batches`. `id` is already the primary key, so the extra unique is a composite foreign-key target, not a new identity. It cannot fail if `id` is unique. `vouchers` has no `package_id`. Package identity on a voucher is `package_snapshot` plus `voucher_batches.package_id` (`000004_phase3_agents.up.sql`). Do not add `FOREIGN KEY (org_id, package_id)` on `vouchers`. That column is not there and the migration would fail.
2. The same migration runs the backfill check and **aborts** if any row is cross-org. It does not rewrite rows.
3. It adds composite foreign keys `NOT VALID`, then `VALIDATE CONSTRAINT`. Validation takes a share lock, not an access-exclusive lock for the whole check, which matters on a live `payment_intents`.
4. It drops the single-column foreign keys only after validation.

**Backfill check**, run inside the migration, `RAISE EXCEPTION` on any hit:

```sql
SELECT 'payment_intents.package' WHERE EXISTS (
  SELECT 1 FROM payment_intents pi
  JOIN packages p ON p.id = pi.package_id
  WHERE pi.org_id <> p.org_id);
SELECT 'payment_intents.router' WHERE EXISTS (
  SELECT 1 FROM payment_intents pi
  JOIN routers r ON r.id = pi.router_id
  WHERE pi.org_id <> r.org_id);
SELECT 'entitlements.router' WHERE EXISTS (
  SELECT 1 FROM entitlements e
  JOIN routers r ON r.id = e.router_id
  WHERE e.router_id IS NOT NULL AND e.org_id <> r.org_id);
SELECT 'entitlements.site' WHERE EXISTS (
  SELECT 1 FROM entitlements e
  JOIN sites s ON s.id = e.site_id
  WHERE e.site_id IS NOT NULL AND e.org_id <> s.org_id);
SELECT 'entitlements.intent' WHERE EXISTS (
  SELECT 1 FROM entitlements e
  JOIN payment_intents pi ON pi.id = e.payment_intent_id
  WHERE e.payment_intent_id IS NOT NULL AND e.org_id <> pi.org_id);
SELECT 'payments.intent' WHERE EXISTS (
  SELECT 1 FROM payments py
  JOIN payment_intents pi ON pi.id = py.intent_id
  WHERE py.org_id <> pi.org_id);
SELECT 'voucher_batches.package' WHERE EXISTS (
  SELECT 1 FROM voucher_batches b
  JOIN packages p ON p.id = b.package_id
  WHERE b.org_id <> p.org_id);
SELECT 'vouchers.batch' WHERE EXISTS (
  SELECT 1 FROM vouchers v
  JOIN voucher_batches b ON b.id = v.batch_id
  WHERE v.batch_id IS NOT NULL AND v.org_id <> b.org_id);
SELECT 'payment_intents.voucher' WHERE EXISTS (
  SELECT 1 FROM payment_intents pi
  JOIN vouchers v ON v.id = pi.voucher_id
  WHERE pi.voucher_id IS NOT NULL AND pi.org_id <> v.org_id);
SELECT 'devices.router' WHERE EXISTS (
  SELECT 1 FROM devices d
  JOIN routers r ON r.id = d.router_id
  WHERE d.org_id <> r.org_id);
SELECT 'devices.package' WHERE EXISTS (
  SELECT 1 FROM devices d
  JOIN packages p ON p.id = d.package_id
  WHERE d.package_id IS NOT NULL AND d.org_id <> p.org_id);
SELECT 'devices.entitlement' WHERE EXISTS (
  SELECT 1 FROM devices d
  JOIN entitlements e ON e.id = d.entitlement_id
  WHERE d.entitlement_id IS NOT NULL AND d.org_id <> e.org_id);
SELECT 'routers.site' WHERE EXISTS (
  SELECT 1 FROM routers r
  JOIN sites s ON s.id = r.site_id
  WHERE r.org_id <> s.org_id);
SELECT 'wg_peers.router' WHERE EXISTS (
  SELECT 1 FROM wg_peers w
  JOIN routers r ON r.id = w.router_id
  WHERE w.org_id <> r.org_id);
```

`session_bindings` has `nas_id UUID REFERENCES routers(id)` and no `org_id` (`000002`). A composite foreign key of the same shape cannot be added without a column this PR does not add. The migration asserts, and aborts on a hit, and then stops:

```sql
SELECT 'session_bindings.nas' WHERE EXISTS (
  SELECT 1 FROM session_bindings sb
  JOIN entitlements e ON e.id = sb.entitlement_id
  JOIN routers r ON r.id = sb.nas_id
  WHERE sb.nas_id IS NOT NULL AND e.org_id <> r.org_id);
```

That is an assertion, not a constraint. A later migration may add `session_bindings.org_id`. This one does not. If a later migration renamed a child table, the check is skipped only when `to_regclass` is null. Do not skip a table that exists.

**Constraints to add**, `MATCH SIMPLE` so a null optional id still passes:

| Child | Columns | Parent |
| :--- | :--- | :--- |
| `routers` | `(org_id, site_id)` | `sites (org_id, id)` |
| `payment_intents` | `(org_id, package_id)` | `packages (org_id, id)` |
| `payment_intents` | `(org_id, router_id)` | `routers (org_id, id)` |
| `payments` | `(org_id, intent_id)` | `payment_intents (org_id, id)` |
| `entitlements` | `(org_id, router_id)` | `routers (org_id, id)` |
| `entitlements` | `(org_id, site_id)` | `sites (org_id, id)` |
| `entitlements` | `(org_id, payment_intent_id)` | `payment_intents (org_id, id)` |
| `voucher_batches` | `(org_id, package_id)` | `packages (org_id, id)` |
| `vouchers` | `(org_id, batch_id)` | `voucher_batches (org_id, id)` |
| `payment_intents` | `(org_id, voucher_id)` | `vouchers (org_id, id)` |
| `devices` | `(org_id, router_id)` | `routers (org_id, id)` |
| `devices` | `(org_id, package_id)` | `packages (org_id, id)` |
| `devices` | `(org_id, entitlement_id)` | `entitlements (org_id, id)` |
| `wg_peers` | `(org_id, router_id)` | `routers (org_id, id)` |

Nullable columns (`entitlements.router_id`, `entitlements.site_id`, `entitlements.payment_intent_id`, `vouchers.batch_id`, `payment_intents.voucher_id`, `devices.package_id`, `devices.entitlement_id`) use `MATCH SIMPLE`. A null optional id still passes. `devices.router_id` and `voucher_batches.package_id` are not null. There is no `vouchers.package_id` constraint.

Single-column names from the unnamed `REFERENCES` in `000002` are `payment_intents_package_id_fkey` and `payment_intents_router_id_fkey`. Nothing in later migrations drops them. The migration still looks the constraint up in `pg_constraint` and fails if the single-column foreign key is not the one it is about to drop.

Customer-account composite keys in `000050` stay as they are. Do not rebuild them.

`packages.site_id` is a nullable column added in `000057`, after the unique key exists. Partial unique indexes replace `UNIQUE (org_id, name, service_type)`:

- `(org_id, site_id, name, service_type) WHERE site_id IS NOT NULL`
- `(org_id, name, service_type) WHERE site_id IS NULL`

`site_id IS NULL` means every site of that org, which is how every current package behaves. The portal lists `site_id IS NULL OR site_id = router.site_id`. Assigning a package to a site is an owner action, not a migration rewrite. The live company's packages stay `NULL` and keep selling on `syn-bbccb1b3ad5`.

### Fail closed on organization status

One helper, `orgs.RequireActive(ctx, orgID) error`, used at the start of:

| Path | Today |
| :--- | :--- |
| `auth.Service.Login`, `Refresh`, `SwitchOrg` | Membership only, except `ListMemberships` |
| `fleet.Service.ResolveRouterBySlug` | `routers.status <> 'disabled'` |
| `agents.Service.RedeemVoucher` | Same, then org-keyed voucher hash |
| `payments.Service.CreateIntent` | Through `ResolveRouterBySlug` |
| `fleet` enroll and `Bootstrap` | Loads the org secret and does not read `organizations.status` |
| `syntropy_site_authorize` | New. Shadow does not reject. Enforce, in PR 18, is when a suspended org stops getting Access-Accept. |

`customeraccounts.routerBySlug`, the sole-router fallback in `customeraccounts.router`, and the `LegacyCaptiveSlug` count in `fleet.ResolveRouterBySlug` call `syntropy_resolve_router_slug`. They do not query `routers` directly. Under RLS an empty GUC matches nothing, and these routes have no JWT: `/portal/{routerSlug}/account/login`, `register`, and `auth-context`. The definer returns the row, the caller calls `WithResolvedOrg` only when the org is `active`, and account, rate-limit, and audit queries run after that. `deleted` and `suspended` both fail. `active` is the only success. The live org is `active`, so this is a no-op for it. Do not special-case its UUID in production code. Tests use a second org. The three call sites are on the PR 5 test list.

### Platform admin is not a tenant owner

`plat` stays the claim. New routes live under `/v1/platform/` behind `RequirePlatformAdmin`:

| Method | Path | Effect |
| :--- | :--- | :--- |
| `GET` | `/v1/platform/orgs` | `platform_list_organizations()`. Id, name, status, created_at. No secrets. |
| `POST` | `/v1/platform/orgs/{id}/suspend` | Status, name confirmation, audit. |
| `POST` | `/v1/platform/orgs/{id}/restore` | Status, name confirmation, audit. |
| `POST` | `/v1/platform/orgs/{id}/delete` | Status `deleted`. |
| `POST` | `/v1/platform/orgs/{id}/export` | Audited export job. Returns `export_id`. |
| `GET` | `/v1/platform/orgs/{id}/exports/{exportId}` | Stream the gzip once, then delete the row. |
| `POST` | `/v1/platform/orgs/{id}/support-session` | Short-lived token. `plat` false. |

Support session claims, added next to `plat` in `auth.Claims`:

- `org_id` = the target organization
- `role` = `viewer`
- `typ` = `member`
- `plat` = false
- `sup` = true
- `exp` = 15 minutes
- no refresh token

`RequirePlatformAdmin` allows any `typ=member` token with `plat` and does not look at `sup` (`middleware/auth.go`). A support token minted with `plat=true` could call suspend, delete, export, activation-code mint, and another support session. `CanWriteOrg` is already false for `viewer` (`auth/roles.go`), so a service-layer `sup` check does not add a platform-admin boundary. The support token is not a platform admin. Exit is dropping that token and using the original platform access token, which the SPA keeps in a separate module variable and does not overwrite. The SPA then calls `POST /v1/platform/orgs/{id}/support-session/end` with that original token, which audits `platform.support_exit`. The support token gets 403 on every `/v1/platform/*` route because `plat` is false. The issuer must not set `plat` and `sup` on the same token. A test mints a support token and asserts 403 on suspend. `CanWriteOrg` remains false for `viewer`. This is not `switch-org`. `switch-org` still requires a real membership and still does not set `sup`.

Activation codes stay the routes that already exist: `POST/GET /v1/activation/codes`, `POST /v1/activation/codes/{codeId}/void`.

### Noisy neighbor

New limits, in addition to the ones already listed. Keys are the server-resolved org id, not a body field. The in-process limiter is acceptable on one API process. Document that a second API replica would need a shared store. Do not add one now.

| Route | Limit | Why |
| :--- | :--- | :--- |
| `POST /v1/portal/intents` | 60 per 10 minutes per org, and 30 per hour per client IP | Paystack call. No limiter today. A venue does not open 60 checkouts in 10 minutes. |
| `POST /v1/portal/redeem` and `/portal/voucher/redeem` | 600 per 10 minutes per org, on top of the existing code backoff and IP failure limiter | Tens of logins per minute stay under 600 per 10 minutes. A tight loop does not. |
| `POST /v1/edge/enroll` | 30 per hour per org once the token has resolved an org, on top of 30/minute per IP | Enrollment is rare. |

Accounting retention, in the worker, same process as `SweepExpiredIdentifiers`: delete stopped `radacct` rows older than 90 days, in batches of 1000, until a batch is short. PostgreSQL `DELETE` has no `LIMIT`. The statement is:

```sql
DELETE FROM radacct
WHERE ctid IN (
    SELECT ctid FROM radacct
    WHERE acctstoptime IS NOT NULL
      AND acctstoptime < now() - interval '90 days'
    LIMIT 1000
);
```

Never delete `acctstoptime IS NULL`. Never delete `radcheck` from this job. Metric `radacct_rows_deleted`. Alert if the table's estimated row count grows for seven days while the job reports zero deletes. Do not raise `max` above 24 to make the deletes cheaper. If the delete cannot keep up, shorten the batch interval, not the pool. The bound is 90 days of stopped sessions. It is not sized from interim updates.

### Each organization functions on its own

An organization is one company. After the pull requests in this document, company A cannot read, write, sell, or authenticate as company B. They still share one VPS, one Postgres, and one FreeRADIUS process. Independence here means authority and data, not a private machine.

| What is separate | How |
| :--- | :--- |
| Catalog, vouchers, payments, entitlements, customers, agents, finance journals | `org_id` on every row. Handlers take that id from the JWT. Composite foreign keys reject a write that points at another company's package, router, site, intent, or voucher batch. |
| Who may sign in | Membership is `(user_id, org_id)`. `switch-org` issues a new token only after that row exists. The Next.js app shows the org on the token and no other. |
| Guest portal | `routers.portal_slug` resolves one router and therefore one org. A voucher code is hashed with that org's key. Another company's code is a miss. |
| Venue money | Paystack, Monnify, and OPay keys are sealed with AAD `org_id\|\|purpose`. The webhook path token loads that org's secret and no other. Guest payments settle to the company's own merchant account (ADR 0003). |
| Router login | After tier A, the NAS authenticates with that org's secret from its WireGuard address. `syntropy_site_authorize` accepts the user only on that org's site. |
| Platform fee | `org_subscriptions` is Syntropy's book, not a row in the company's `finance_journals`. Suspending one subscription does not change another company's status. |
| Abuse control | `organizations.status = 'suspended'` fails closed for that org's login, portal, enroll, and, after enforce, RADIUS. Other orgs stay `active`. |

What is shared, on purpose:

- One database and one API process. Row-level security on `syntropy_app` is what stops a forgotten `WHERE` from returning the other company. It is not a second database.
- One FreeRADIUS process and one `radacct` table. Usernames are `e_<entitlement uuid>`, so they do not collide. Until the `0.0.0.0/0` client is removed, a stolen router script from company A can still present company B's NAS identifier. That is why the product is not independent on the access plane today. Network independence starts when PR 16 moves the live router onto its org secret and finishes when PR 19 removes the catch-all. Public signup is PR 20 and stays unmerged until that client is gone.
- One KMS master key for the VPS. Ciphertext is bound to the org. The key is not.
- `users.email` is unique in the whole database. One person has one user row. A second company is an invite plus `switch-org`, not a second account with the same email. The two companies' data stay in two tokens.
- The platform console can list every organization. That login is `plat`. It is not an organization owner, and an organization token cannot call it.

Today, before those pull requests, the Next.js handlers already scope reads and writes by the JWT org. Two companies do not share a package list or a payment list through those handlers. They do not yet have separate RADIUS authentication, and Postgres will still accept a cross-org package id on `payment_intents` because that foreign key is single-column. Independence of the network starts at PR 16 and is finished when PR 19 removes the catch-all.

### Users and roles

The API is the authority. Next.js and the Vite app display the handler's answer. Hiding a button is not a control. This plan does not add a permissions table, custom roles, or a cashier write set. The write gates stay the three helpers in `services/api/internal/auth/roles.go`: `CanWriteOrg`, `CanManageMembers`, and `CanManageCredentials`. Each is true only for `owner` and `admin`.

Five kinds of person use the system. A role belongs to one of those kinds. It is not a field the client sends.

| Kind | App | Sign-in | What the token is |
| :--- | :--- | :--- | :--- |
| Syntropy system administrator | Vite, `admin.syntropy.com.ng` | `users.email` and password, and `users.is_platform_admin` | `typ=member`, `plat=true`. Issued only for that origin. |
| Organization member | Next.js `/admin`, and Pulse with the same token | `users.email` and password, then one `org_members` row | `typ=member`, `role` is `owner`, `admin`, `cashier`, or `viewer`, `plat=false` |
| Sales agent | Next.js `/agent` | Phone and PIN on `agents`, not a `users` row | `typ=agent`, no refresh, `plat` absent |
| Customer | Next.js `/p/[slug]/account` | Phone and password for that org (ADR 0015) | HttpOnly session cookie. Not a JWT. Not a `users` row. |
| Guest | Next.js `/p/[slug]` | None | No token. The portal slug selects the org. |

`users.email` is one person in the whole database. A second company is a second `org_members` row and a second token, reached with `POST /v1/auth/switch-org`. The role on the new token is the role stored on that row. `UNIQUE (org_id, user_id)` means one role per company. `Login` and `Refresh` require `users.status = 'active'` and `org_members.status = 'active'`. `InviteMember` inserts `active` immediately. The check constraint also allows `invited` and `disabled`. This plan does not add an invitation email or a member-remove route. `ParseInviteRole` accepts `admin`, `cashier`, and `viewer`. It rejects `owner`. The owner row is the one `orgs.Service.Create` inserts with the organization.

#### System administrators (Vite)

A system administrator manages the deployment. The organization role on their user, if they also belong to a company, is not what the Vite app uses.

| They can | They cannot |
| :--- | :--- |
| Sign in at `admin.syntropy.com.ng` when `is_platform_admin` is true | Sign in there when the flag is false. The shell shows a refusal, not an organization home. |
| List every organization, its status, and its platform subscription | Read a tenant Paystack secret, RADIUS secret, or voucher code |
| Suspend, restore, and delete an organization, with the org name confirmed and an audit row | Change `finance_journals` or sell a voucher |
| Mint, list, and void activation codes | Open `/admin` or `/agent` on `syntropy.com.ng` as a substitute for this job |
| Open a 15-minute support session on one organization | Keep that session, refresh it, or use it to suspend, export, mint, or invite |
| Export one organization once, then the payload is deleted | Call `switch-org` from the Vite app |
| Grant `is_platform_admin` to an existing active user who already has an active membership, and revoke it | Grant the flag to a new email, create an organization from the Vite app, or revoke the last platform administrator |

`plat` is set from `users.is_platform_admin` only when the login or the cookie refresh comes from `https://admin.syntropy.com.ng`. A login or a JSON refresh on `syntropy.com.ng` issues `plat=false` even when the flag is true. The admin-origin login sets the `syntropy_refresh` cookie and omits `refresh_token` from the JSON body, so the browser script never holds a refresh credential that could be replayed as the organization role. Cookie refresh mints `plat` from the flag. JSON refresh mints `plat=false`. Tenant routes (`RequireTyp("member")` outside `/v1/platform/`) reject `plat=true` with 403 before the handler. The platform token can still carry the user's home `org_id`, because `refresh_tokens.org_id` is `NOT NULL`. That id is bookkeeping. It is not permission to operate the company. A platform administrator who also runs a company signs in again on `syntropy.com.ng` and receives a normal membership token.

Support is not a user and not a membership. The claims are already specified under platform admin: `role=viewer`, `typ=member`, `plat=false`, `sup=true`, 15 minutes, no refresh. The Vite app holds the platform token in a separate variable and uses the support token only to read that one organization. `switch-org` does not set `sup`.

The first platform password is the existing one-time setup token (`POST /v1/platform/admin/setup`), moved to the Vite `/setup` page when that page exists. `SYNTROPY_SEED_ADMIN_EMAIL` and `SYNTROPY_SEED_ADMIN_PASSWORD` stay empty in production. Grant and revoke are `POST /v1/platform/admins` and `POST /v1/platform/admins/{userId}/revoke`, audited as `platform.admin_grant` and `platform.admin_revoke`. Revoke fails when it would leave zero rows with `is_platform_admin`.

#### Organization members (Next.js)

These four roles are the check constraint on `org_members.role`. Owner and admin are the only writers. Cashier and viewer are readers. The team panel in `apps/web/src/components/admin/settings/team-panel.tsx` currently describes cashier as voucher and sales access. That sentence is false against `CanWriteOrg`. The panel copy changes to this table. Cashier stays a named role so a later product change can attach a counter workflow without a migration. This plan does not attach one.

| Action | Owner | Admin | Cashier | Viewer |
| :--- | :---: | :---: | :---: | :---: |
| Sign in at `syntropy.com.ng` and see only the JWT org | yes | yes | yes | yes |
| `switch-org` to another company they belong to | yes | yes | yes | yes |
| Patch the org name and grace policy | yes | yes | — | — |
| Invite `admin`, `cashier`, or `viewer` | yes | yes | — | — |
| Invite or promote `owner` | — | — | — | — |
| Read or write Paystack, other payment providers, and comms | yes | yes | — | — |
| Create and change sites, routers, packages, vouchers, entitlements, agents, expenses | yes | yes | — | — |
| Bootstrap a router, kick a session, verify a payment | yes | yes | — | — |
| Read sites, routers, packages, sessions, vouchers, customers, recent payments | yes | yes | yes | yes |
| Read audit, finance journals, P&L, revenue, or export | yes | yes | — | — |
| Read the agent list and wallet balances | yes | yes | — | — |
| Top up an agent wallet, void a voucher, print a batch | yes | yes | — | — |
| Issue a customer-account reset after recording evidence | yes | yes | — | — |
| Start platform-subscription checkout for this org | yes | — | — | — |
| Suspend this org, list other orgs, mint an activation code | — | — | — | — |
| Register this user's own Pulse device | yes | yes | yes | yes |

Owner is the membership created with the company, and the only role that may start the platform checkout. Admin can run the company and invite staff. Admin cannot change `organizations.status`, call `/v1/platform/*`, or make another owner. There is no member-remove route in this plan. `ErrLastOwner` remains the error if a later change removes or demotes an owner, and that change has to leave one `owner` row.

Reads that any member may call stay on the member group in `cmd/api/main.go`. Three reads are looser than this table today, and PR 4 closes them. No migration:

- `GET /v1/orgs/me/paystack`, `GET /v1/orgs/me/comms`, and `GET /v1/orgs/me/payment-providers` do not check a role. They require `CanManageCredentials`. The Paystack secret is already absent from the GET body. The public key and the webhook URL are still owner and admin only.
- `GET /v1/agents` returns wallet balances to every member. It requires `CanWriteOrg`. An agent's own login response still includes that agent's balance.
- Finance reads (`/v1/finance/*`, `/v1/reports/pnl`, `/v1/reports/revenue`, expense list) allow every member. They require `CanWriteOrg`. `GET /v1/payments/recent` stays available to cashier and viewer.
- `push.allowed` admits owner, admin, and viewer, and omits cashier. Any active member may register and delete only their own device. Pulse does not add a role.

Audit list already requires `CanManageMembers`. Customer-account support already requires it (ADR 0015). Credential writes already require `CanManageCredentials`.

#### Sales agents (Next.js `/agent`)

An agent is a counter seller with a wallet. `LoginAgent` issues `typ=agent` and puts the agent id in `sub`. The role claim is the string `agent`, which is not an `org_members` role. There is no agent refresh route. The access token lasts 15 minutes, then the desk asks for the PIN again. The token is accepted on `POST /v1/agents/{agentId}/vouchers/batches` only when `agentId` is that agent. A member owner or admin may call the same route for an agent of their org. Top-up, create, void, print, and special issue stay on the member group and require `CanWriteOrg`. An agent token on any other member route receives 403 from `RequireTyp("member")`.

#### Customers and guests (Next.js portal)

A guest uses `/p/[slug]` without an account. They can list that router's packages, start a payment, and redeem a voucher. The slug resolves one org on the server. A guest body cannot choose a different org.

A customer registers on `/p/[slug]/account` with a phone and password for that org. The session is the cookie in ADR 0015. The customer sees and reconnects their own grants. They do not see another customer's phone, grants, or payments. Staff never read or choose the customer's password. An owner or admin can issue a 15-minute single-use reset only after recording evidence that is not the phone, the MAC, or the public receipt. Reset, password change, block, and closure revoke the customer sessions. Closure keeps the ledger rows.

#### What a person holds in each app

| Person | Vite `admin.syntropy.com.ng` | Next.js `syntropy.com.ng` | Pulse |
| :--- | :--- | :--- | :--- |
| System administrator | Platform directory, subscriptions, activation codes, support view | Only if they also have a membership, and only with a `plat=false` token from this host | Same membership token as Next.js |
| Owner or admin | Refusal | Full organization console for the JWT org | Operational read and their own push device |
| Cashier or viewer | Refusal | Read-only organization console | Same read, own push device |
| Agent | Refusal | `/agent` only | No agent login |
| Customer or guest | Refusal | `/p/[slug]` only | No |

### Admin application

#### Who uses which app

| App | Host | Who | What they do |
| :--- | :--- | :--- | :--- |
| `apps/web` (Next.js) | `syntropy.com.ng` | Organization owner, admin, cashier, viewer, agent | Run that one company: sites, routers, packages, vouchers, payments, customers, sessions, settings, agent desk. Guests use `/p/[slug]`. |
| `apps/admin` (Vite) | `admin.syntropy.com.ng` | Syntropy system administrator (`users.is_platform_admin`, JWT `plat`) | List organizations, suspend and restore, read a support view, manage platform subscriptions. |
| `apps/pulse` (Flutter) | calls `https://syntropy.com.ng` | Organization staff on a phone | Unchanged. It is not a second tenant console and it is not the platform console. |

An organization login never lands on `admin.syntropy.com.ng`. A system administrator does not use the Next.js `(admin)` routes to manage other companies. If a system administrator also owns a company, that work is a normal membership token on `syntropy.com.ng`. The platform token stays on the Vite origin. Duties and the role matrix are in [Users and roles](#users-and-roles).

#### What the Vite app is

`apps/admin`, package `@syntropy/admin`. Vite, React 19, TypeScript, the same major React line as `apps/web`. Tailwind tokens copied from `Syntropy-Blue-Brand/Web/brand-tokens.css` at build time, not a new palette. No Next.js. No tenant Paystack secret, no `SYNTROPY_KMS_MASTER_KEY_B64`, no `DATABASE_URL`, no FreeRADIUS socket. The Dockerfile is multi-stage: `node` builds `dist/`, nginx listens on 8080 and `try_files` to `index.html` for the SPA. `/v1` is not proxied. A request that is not an asset returns the shell. The API stays on `api.syntropy.com.ng`.

Build arg `VITE_API_ORIGIN=https://api.syntropy.com.ng`. It is public, the same way `NEXT_PUBLIC_SYNTROPY_API_BASE` is public. It is not a secret.

The Next.js organization console stays where it is. Do not port `apps/web/src/app/(admin)`, `apps/web/src/app/(agent)`, or `apps/web/src/components/admin`. Do not 308-redirect `/admin` or `/agent`. Do not delete those routes.

#### Why a hostname, not a path

`docs/ops/2026-10-03-openship-vps-self-deploy.md`: "The edge routes one hostname to one container port and issues the certificate. It does not split paths the way `deploy/compose/Caddyfile` does." `www.syntropy.com.ng` works because it is a second hostname pointed at the **same** web container port. That does not let a path on `syntropy.com.ng` leave the Next container. `/admin` on that host is the organization console and stays there. The platform console is a second hostname because it is a different application, not because the organization UI is moving. Path-based routing on the edge is rejected because the ops doc says the edge does not do it, and nothing in `openship.json` shows a path rule.

#### Authentication

The API change is additive. The Next.js organization console keeps JSON login and does not receive the platform cookie.

Production web sets `NEXT_PUBLIC_SYNTROPY_API_BASE=same-origin` (`openship.json`, `docker-compose.openship.yml`). `apps/web/src/lib/api-base.ts` then returns `""`, and `next.config.ts` rewrites `/v1/:path*` to `http://api:8080`. The browser's login URL is `https://syntropy.com.ng/v1/auth/login`, not `api.syntropy.com.ng`. A `Set-Cookie` with no `Domain` is stored for the host the browser called. Setting the cookie on every login would put it on `syntropy.com.ng`, which is the opposite of a host-only API cookie.

`POST /v1/auth/login`, `POST /v1/auth/refresh`, and `POST /v1/auth/switch-org` return JSON `access_token` and `refresh_token` for `syntropy.com.ng`, and that access token has `plat=false`. They set `syntropy_refresh` only when the request `Origin` is `https://admin.syntropy.com.ng` or the request already carries `X-Syntropy-Client`. An admin-origin login sets the cookie, mints `plat` from `users.is_platform_admin`, and omits `refresh_token` from the JSON body. Same-origin Next logins do not get the cookie. Tenant routes reject `plat=true`.

| Cookie | Flags | When |
| :--- | :--- | :--- |
| `syntropy_refresh` | `HttpOnly; Secure; SameSite=None; Path=/v1/auth`. No `Domain` attribute. | Admin origin only. The browser stores it for `api.syntropy.com.ng` because that is the host the Vite app calls. |

There is no `syntropy_agent_refresh`. `POST /v1/auth/agent/login` returns only `access_token` (`agents/handler.go`). There is no agent refresh route. Access TTL in `openship.json` is 15 minutes. The agent desk keeps the access token in memory and asks for the PIN again when it expires. Do not invent a refresh token for agents in this design.

`SameSite=None` is required because `admin.syntropy.com.ng` and `api.syntropy.com.ng` are different sites. `Secure` is required with `None`. `cmd/api/main.go` sets `AllowCredentials: false` and `AllowedHeaders: ["*"]`. Credentialed browser calls fail until `AllowCredentials` is true, `AllowedOrigins` stays the explicit list (the admin origin is added, `*` is not used), and `AllowedHeaders` is an explicit list that includes `Authorization`, `Content-Type`, `X-Syntropy-Client`, and `X-Request-Id`. A wildcard header list is illegal with credentials.

Refresh credentials: if the JSON body contains `refresh_token`, honor it and do not require `X-Syntropy-Client`. That is what `refreshAccess` in `apps/web/src/lib/api.ts` sends, and it does not set the header. If the body is empty and the cookie is present, require the header, and reject with 403 when it is missing. If both are present, the JSON body wins and the header is not required. A cross-site form cannot set a custom header, so the preflight is the CSRF control for the cookie path only. The access token is not a cookie. `Authenticate` keeps reading only `Authorization: Bearer`.

`POST /v1/auth/logout` is mounted behind `Authenticate` today (`main.go`), so a cookie-only call is 401. Move it out of that group. The handler revokes a refresh token from the JSON body or from the cookie, clears `syntropy_refresh` with the same flags, and returns 204 even when no Bearer token is present. Audit `auth.logout` only when claims are present.

The Vite app stores the access token in a module variable, not in `localStorage` and not in `sessionStorage`. On load it calls `POST /v1/auth/refresh` with `credentials: 'include'`, an empty body, and `X-Syntropy-Client`. Failure shows the login form. Logout clears the memory token and posts logout with the same credentials and header. The Next.js organization app keeps `auth-storage.ts` and JSON refresh. It is not deleted. Agent PIN login stays on Next.js. There is still no agent refresh cookie.

This is an explicit change from `apps/web/src/lib/api.ts` for the platform origin only. Matching `setAdminToken` into `localStorage` on `admin.syntropy.com.ng` would put a `plat` JWT where any XSS on the platform console can read it. The organization console is unchanged.

The platform app does not call `switch-org` to enter a customer company. A support session does not replace the saved platform access token. The organization app is where `switch-org` is used, and only among orgs the user is a member of.

#### Information architecture

The Vite app has no organization console and no agent desk.

| Path on `admin.syntropy.com.ng` | Who | API gate |
| :--- | :--- | :--- |
| `/` | `plat` | `GET /v1/platform/orgs` |
| `/orgs/:id` | `plat`, then a read-only support session | `POST /v1/platform/orgs/{id}/support-session`. `sup` is `viewer` and `plat=false`. |
| `/orgs/:id/subscription` | `plat` | platform subscription read and the suspend/restore actions below |
| `/plans` | `plat` | `platform_plans`. v1 is one monthly plan. |
| `/activation-codes` | `plat` | existing activation-code routes, moved off the organization sidebar |
| `/setup` | public, one-time setup token | existing `POST /v1/platform/admin/setup`, still rate-limited per IP |

`RequirePlatformAdmin` rejects every other token, including an organization owner. The pages call `/v1/platform/*` only. Do not embed another company's rows in the JavaScript bundle. The directory is fetched after a `plat` login.

The Next.js app keeps the routes it has today. Role gates stay in the API.

| Path on `syntropy.com.ng` | Who | API gate |
| :--- | :--- | :--- |
| `/admin` and the existing pages under it (sites, routers, sessions, packages, vouchers, customers, entitlements, agents, payments, radius, pnl, branding, settings, audit) | owner, admin, cashier, viewer, as each handler already allows | JWT `org_id`. `CanWriteOrg` for writes. |
| `/admin/settings` billing banner | that org's owner | own subscription only: checkout and past-due state. Not the directory. |
| `/agent` | `typ=agent` for one org | no `plat`, no `switch-org` |
| `/p/[slug]` | guest, and that org's customer account | slug resolves one org |
| `/login`, `/get-started`, `/setup-admin` | public | setup-admin remains the one-time platform bootstrap on the marketing host until the Vite `/setup` page is the one operators use. Do not redirect `/admin`. |

Activation codes leave the organization sidebar. A cashier who opens the old Next.js activation URL gets 403 from `RequirePlatformAdmin`, and the page is removed from `apps/web` in the same PR that adds it to the Vite app. The rest of `(admin)` stays.

Cashier and viewer stay what `auth/roles.go` implements: neither `CanWriteOrg`, nor `CanManageMembers`, nor `CanManageCredentials`. The Next.js app hides write buttons. The API still returns 403.

#### Platform subscription

Syntropy charges the company for the platform. That money is not a guest voucher and it does not enter `finance_journals`. The rules are the ones in `docs/design/2026-10-27-syntropy-saas-vps.md` under "Company subscription": Syntropy-owned Paystack Subscriptions, integer kobo, webhook `POST /v1/webhooks/platform/paystack`, states `pending`, `trialing`, `active`, `past_due`, `suspended`. Abuse suspend remains `organizations.status`. Non-payment is `org_subscriptions.status`. The owner can still open the billing banner in Next.js when only the subscription is suspended. They cannot enroll or sell. RADIUS for that org stops only when site authorization is enforced, same as the abuse path.

Two corrections to that 2026-10-27 document:

- This host stays the OpenShip project. Do not build the Caddy VPS that document describes.
- The subscription migration is `000061_platform_subscription`, after `000060`. It is not `000056`. `000056` through `000060` are already assigned above.

The Vite app is where a system administrator sees every company's subscription, plan, and status. The Next.js settings page is where that company's owner starts checkout for their own row. The owner never receives the platform Paystack secret. The browser receives a checkout URL the API created.

#### Shared types

`docs/api/README.md` already names the generator:

```
npx openapi-typescript docs/api/openapi-v1.yaml -o apps/web/src/lib/api/schema.d.ts
```

Point the admin app at the same source:

```
npx openapi-typescript docs/api/openapi-v1.yaml -o apps/admin/src/api/schema.d.ts
```

`services/api/openapi/openapi-v1.yaml` is the copy embedded in the binary. A PR that changes a route updates both YAML files, which is the existing rule in `docs/api/README.md`. The admin fetch wrapper is new and small. It does not import `apps/web/src/lib/api.ts`. That file mixes portal packages, captive state, and operator tokens.

#### What stays

| Stays on Next.js, `syntropy.com.ng` | Lives only on the Vite app |
| :--- | :--- |
| `/`, marketing, `/login`, `/get-started`, `/onboarding` | `/`, `/orgs`, `/orgs/:id`, `/plans` |
| `(admin)/admin/**` except activation codes | `/activation-codes`, `/setup` |
| `(agent)/agent` | |
| `(portal)/p/[slug]` including account, buy, intent, stats | |
| Next rewrites for `/v1`, `/bootstrap`, `/hotspot`, `/network-config`, `/openapi.*` | |
| Organization billing banner under settings | Subscription directory for every company |

`/get-started` stays on the marketing origin because signup, when it eventually exists, is a public form for a new company, not a system-admin tool. While the flag is off, the page keeps rendering `signup-state` and does not offer a create button. Do not move `/p/[slug]`. Walled-garden asset limits, the existing proxy, and hotspot redirect hosts are why.

There is no redirect from `/admin` or `/agent`. Organization bookmarks stay on `syntropy.com.ng`. Pulse is untouched. Its origin stays `https://syntropy.com.ng`.

### Diagram: tier A login, live path unchanged until cutover

```mermaid
sequenceDiagram
  participant NAS as MikroTik 10.0.0.2
  participant WG as wg netns 10.0.0.1
  participant FR as FreeRADIUS
  participant DB as Postgres

  Note over NAS,FR: Until cutover the live NAS still uses the public path and the platform secret
  NAS->>FR: Access-Request from CGNAT to public :1812
  FR->>FR: client syntropy-cgnat matches 0.0.0.0/0
  FR->>DB: radcheck for e_ plus entitlement
  FR-->>NAS: Access-Accept if NAS-Identifier matches the one row

  Note over NAS,DB: After proof, the same router uses the tunnel
  NAS->>WG: Access-Request src 10.0.0.2 dst 10.0.0.1:1812
  WG->>FR: DNAT, source unchanged
  FR->>DB: syntropy_radius_client 10.0.0.2 returns org secret
  FR->>DB: syntropy_site_authorize user, syn-bbccb1b3ad5, 10.0.0.2
  FR-->>NAS: Access-Accept or reject
```

---

## API / Interface Changes

No existing success response loses a field in the first admin PR. Cookie headers are added. New routes:

```
POST /v1/orgs                         authenticated member, second company, mounts with the script PR
POST /v1/platform/orgs/{id}/suspend   plat, body confirm_name
POST /v1/platform/orgs/{id}/restore   plat, body confirm_name
POST /v1/platform/orgs/{id}/delete    plat, body confirm_name and confirm=delete
POST /v1/platform/orgs/{id}/export    plat, returns export_id
GET  /v1/platform/orgs/{id}/exports/{exportId}   plat, one download, then delete
GET  /v1/platform/orgs                plat
POST /v1/platform/orgs/{id}/support-session   plat and not sup, returns access token with plat=false, no refresh
POST /v1/platform/orgs/{id}/support-session/end   the original plat token
POST /v1/auth/logout                  no Bearer required; clears refresh cookie
```

`auth.Claims` gains `sup bool \`json:"sup,omitempty"\``. Old tokens without the claim are not support tokens. A token with both `plat` and `sup` is a bug in the issuer. The tests reject that shape.

`SYNTROPY_SITE_AUTHZ` is `off | shadow | enforce`. Manifest default `shadow` only after the function exists. Before that PR the variable is unset and the entrypoint does not call the function.

`SYNTROPY_ALLOW_SIGNUP` stays `0` in `openship.json`.

Error codes already used stay: `AUTH_FORBIDDEN`, `ORG_NOT_FOUND`. `ORG_NOT_MEMBER` stays an audit reason, not a new HTTP code. The switch-org client response stays `AUTH_FORBIDDEN` / "Not a member of that organization". `ORG_NOT_ACTIVE` is written only to `audit_logs.reason`. It is not a client error code. New client code: `NAS_TIER_UNSUPPORTED`, and `BOOTSTRAP_FROZEN` for the live-router handler check. Portal and RADIUS responses to guests stay generic.

---

## Data Model Changes

| Migration | Change | Live effect if data is clean |
| :--- | :--- | :--- |
| `000056_commerce_org_keys` | `UNIQUE (org_id, id)` including `voucher_batches`, backfill check, composite FKs listed above, `session_bindings` assertion only, drop the single-column FKs that were replaced | None. Aborts if any cross-org row exists. Does not reference `vouchers.package_id`. |
| `000057_package_site` | nullable `packages.site_id`, partial unique indexes, composite FK to `sites` | Existing packages stay null and still list. |
| `000058_rls` | policies and pre-GUC definers, `enrollment_tokens.org_id` backfill, no `FORCE`, no radius-table policies. `nas` table `SELECT` is revoked and the non-secret columns are granted at the end of `syncAppPermissions` and of `pg-sync-roles.sh` | Empty results only where a query forgot both the GUC and its definer. RADIUS unchanged. Login, fleet slug resolve, and the customer-account slug resolve go through definers. |
| `000059_platform_org_exports` | `platform_org_exports (id, org_id, requested_by, payload bytea, created_at)`. Status values already exist. Ships in PR 6, after `000058` is on main. | Suspend remains an `UPDATE` inside the platform definer, not a new check value. |
| `000060_radius_functions` | `syntropy_site_authorize`, both accounting-on functions, `syntropy_radius_client`, `syntropy_coa_secret`, `syntropy_note_client_seen`, `radius_client_seen`, all `REVOKE ALL FROM PUBLIC`. Ships in PR 7, after `000059` is on main. | No behavior until unlang calls them. Shadow does not reject. The `post-auth` call is what inserts `radius_client_seen`. |

`radius_client_seen` is `(nas_identifier text PRIMARY KEY, src inet NOT NULL, seen_at timestamptz NOT NULL)`, created in `000060`. The radius role has no table grant on it. It calls `syntropy_note_client_seen`.

`RunMigrations` uses golang-migrate. `Migrations.Next` returns the next version present in the source index. A version lower than `schema_migrations.version` is never applied, and migrate does not error. The numbers above are contiguous and each one is higher than every migration already merged (`000055` is the current head). PR 2 owns `000056`, PR 3 owns `000057`, PR 5 owns `000058`, PR 6 owns `000059`, PR 7 owns `000060`. PR 5 depends on PR 3. PR 6 depends on PR 5. PR 7 depends on PR 6. The PR 7 edge exists so `000060` cannot apply while `000059` is absent. The radius SQL does not read `platform_org_exports`. The other way around, leaving radius at `000059` and making PR 6 depend on PR 7, would hold suspend and export until the radius image ships. `000061_platform_subscription` is PR 11 and depends on PR 7 so `000060` is already on main. A later migration is `000062` or higher, and the PR that adds it depends on the PR that owns the previous number. PR 14b adds no migration. `syntropy_coa_secret` and `syntropy_note_client_seen` are in `000060`.

Do not add `organizations.status = 'pending'` in these migrations.

---

## Alternatives Considered

**1. Database-per-tenant, or schema-per-tenant.** Rejected. ADR 0009 is one Postgres writer. This VPS is one instance. A second database does not fix RADIUS, which has one SQL module and one `radacct`. The data plane is already shared-schema. The hole is the access plane and the missing composite keys.

**2. Keep NAS-Identifier rows as the only isolation, and skip dynamic clients.** Rejected. The attribute is supplied by the client. A second equality row locks the user out, which is why site scope cannot be "one check row per router". The 2026-10-24 draft's single SQL predicate matches the code and is adopted. Client authentication still has to be the org secret from the tunnel address, or the predicate is advisory while the catch-all exists.

**3. Move the organization console into the Vite app, or serve Vite under Next `/admin`.** Rejected. Organizations already log in and work at `syntropy.com.ng/admin`. Moving that UI would break bookmarks and put guest portal and company operations through a second deploy. Serving the platform UI under `/admin` would also collide with the organization console and would ask the edge to split paths, which it does not. The Vite app is a second service on `admin.syntropy.com.ng`, the same shape as `api.syntropy.com.ng`, and it is only the platform portal for Syntropy's owners.

**4. HttpOnly access token, no Bearer memory token.** Rejected for the admin app. Every API call would be a cookie call and every state-changing route would need CSRF protection, including routes the Next portal calls same-origin without a cookie. Splitting "access in memory, refresh in a host-only cookie" changes only login, refresh, switch-org, and logout. The portal keeps Bearer JSON.

**5. `FORCE ROW LEVEL SECURITY` plus `BYPASSRLS` on `syntropy_migrate`.** Rejected. Finance `SECURITY DEFINER` functions are the table owner. Forcing RLS makes them subject to the policy unless the owner is `BYPASSRLS`, which is a broader bypass than "the worker role". Not forcing, and attaching the policy `TO syntropy_app` only, is the smaller change that still covers the API.

**6. Raise the radius pool or add `radacct.nasidentifier`.** Rejected. The module file is 24, and the README's 32 is already a disagreement this design does not adopt. A `nasidentifier` column the stock INSERT does not fill would match nothing. `patch-sql-queries.sh` does not add it, and this design does not ask it to.

---

## Security & Privacy Considerations

| Threat | Severity | Mitigation |
| :--- | :--- | :--- |
| Stolen bootstrap script authenticates as every company | High, current | New scripts stop embedding `SYNTROPY_RADIUS_SECRET`. Catch-all removed only after the live proof. Signup stays off until the test passes. |
| Forged `NAS-Identifier` while the catch-all exists | High, current, time-bounded | Documented legacy arm. Not described as fixed until the `0.0.0.0/0` client and SQL row are gone. |
| Cross-org package or router id | Medium | Application `Get` already scopes. Composite FK rejects the write. |
| Forgotten `WHERE org_id` | Medium | RLS on `syntropy_app`, empty GUC matches nothing. Tests per PR. |
| Platform admin confused with tenant owner | High if it shipped as switch-org | Separate routes. Support token is `sup` plus `viewer` plus `plat=false`. `RequirePlatformAdmin` then rejects it. No refresh. Audit enter and exit. `plat` on a normal tenant route does not set the platform GUC. |
| XSS on the admin origin steals a session | Medium | Access token in memory. Refresh cookie is set only for the admin origin, `HttpOnly`, no `Domain`, so it is stored for `api.syntropy.com.ng`. Next same-origin login does not receive it. |
| CSRF on cookie refresh | Medium | Header required only when the cookie is the credential. A JSON `refresh_token` is honored without the header because the Next.js organization app stays, and that path mints `plat=false`. CORS credentials are on, origins are explicit, headers are explicit. |
| Accounting-On from a shared CGNAT address | High | Stock query neutralized. Legacy function filters by the 11-hex identifier's site. |
| `syntropy_radius_client` returns secrets | High if granted to `PUBLIC` | `REVOKE ALL FROM PUBLIC` in the same migration. Execute only for `syntropy_radius`. |
| Worker `BYPASSRLS` used by the API | High if the URL is swapped | Different database URL. API config rejects a URL whose user is `syntropy_worker` at startup. |
| Suspend described as a RADIUS outage | High if shadow is treated as reject | HTTP paths fail closed in PR 4 and PR 6. RADIUS Access-Accept continues until PR 18. CoA disconnect is still enqueued. Tests do not suspend the live org. |
| Every tenant RADIUS secret readable via `SELECT secret FROM nas` | High once tier-A rows exist | Table-level `SELECT` on `nas` is revoked from `syntropy_app`, `syntropy_worker`, and `syntropy_radius` at the end of `syncAppPermissions` and of `pg-sync-roles.sh`, then the other columns are granted. A column `REVOKE` leaves the table grant in place, and API startup re-grants that table. `syntropy_radius_client` and `syntropy_coa_secret` are the only readers of `secret`. |
| Secret in a new `.rsc` golden or log | High | The test compares against an env fixture and fails on presence. Logs already must not print `RadiusSecret`. `slog` lines in the new path log `secret_source=org\|platform`, never the value. |
| RLS on `radcheck` rejects every login | High if someone "finishes the job" | Explicit non-goal. Called out in the migration comment. |
| Second `NAS-Identifier ==` row | High | `ProcessProvision` keeps deleting by username first, and keeps inserting at most one, until enforce stops inserting it. |
| `docker.sock` on a new admin or api container | High | Not added. `wireguard-ensure` remains the only mount. |
| Paystack secret in the admin bundle | High | Admin has no credential env. Settings screens `PUT` through the API, which seals with AAD. The browser never receives the secret back. `GetPaystack` already must not return it. The new UI does not add a reveal. |

Guest PII in `radacct` stays under the existing 90-day MAC scrub. Row deletion after 90 days of `acctstoptime` reduces the retained set. Export excludes ciphertext and password hashes. NDPA erasure (`POST /v1/orgs/me/privacy/erase`) is unchanged and still org-scoped.

PAP on the open LAN stays ADR 0014. This design does not add CHAP. The voucher code stays a redeem token, not the AAA password (ADR 0012, `LoginUsername`).

---

## Observability

Existing: `AccessLog` already logs `request_id`, method, path, status, milliseconds, `org_id`. `metrics.AuditWriteFails` and `WebhookAcks` stay. Do not log tokens, cookies, or secrets.

Add counters, process-local, same style as `metrics.go`, scraped only if a later exporter exists. Until then they are log lines once a minute from the worker, not a new Prometheus stack:

| Name | Labels | Alert |
| :--- | :--- | :--- |
| `auth_org_not_active` | `path` | none at low volume. Page if it fires for the live org id. |
| `rate_limit_denied` | `route`, `scope=ip\|org` | sustained `portal/intents` denies |
| `radius_authz_shadow_mismatch` | `nas` 11-hex only | non-zero for `syn-bbccb1b3ad5` blocks the enforce PR |
| `radius_client_learned` | none | spike after every restart is expected, one per second |
| `coa_secret_source` | `platform` or `org` | live router should stay `platform` until the proof, then `org` |
| `radacct_rows_deleted` | none | zero for seven days while row estimate climbs |
| `rls_empty_org` | `route` | a tenant route that acquired a connection with an empty GUC. This is a bug, page. |

FreeRADIUS logs the client shortname. After tier A that shortname is the NAS identifier, which is not secret. They must not log `FreeRADIUS-Client-Secret`.

Outbox lag and `/readyz` stay the worker health signal. Do not add a second health port.

---

## Rollout Plan

One VPS. There is no second stack to canary except "do not touch the live script". Order is the PR plan. Feature flags that exist:

| Flag | Default on this host | Turns off by |
| :--- | :--- | :--- |
| `SYNTROPY_ALLOW_SIGNUP` | `0`, route unmounted | leaving it `0` |
| `SYNTROPY_SITE_AUTHZ` | unset, then `shadow`, then `enforce` in its own deploy | set back to `shadow` or `off` and restart radius. `radcheck` NAS-Identifier row is still inserted until the enforce deploy, so `off` does not lock users out. |
| RLS | on when `000058` is applied | down migration `DISABLE ROW LEVEL SECURITY` |
| Catch-all | present | not flag-gated. Removal is a deliberate last change with a preflight. |

**Live-router proof, before any catch-all edit.** From a netns address that is not `10.0.0.2`, confirm dynamic clients reject the platform-secret fixture and that a non-live fixture accepts with its org secret (PR 14b). Until PR 16, `Bootstrap`, `IssueEnrollToken`, and `EnrollEdge` for `bbccb1b3-ad51-463b-a6bc-3fec691eb21b` return `409 BOOTSTRAP_FROZEN`. `EnrollEdge` returns before it sets `consumed_at`. A re-export rewrites the RADIUS secret even when `rotate` is false, so the freeze is what keeps the delivered script in place. Then, in a maintenance window the operator accepts:

1. Copy the previous sealed artifact from `router_bootstrap_artifacts` (`PurposeBootstrapArtifact`) before anything else. Restore is re-applying that script, not a database rollback.
2. Remove the freeze for that UUID only, call bootstrap once, and do not import the script until the transaction has committed the tier-A `nas` row for `10.0.0.2` / `syn-bbccb1b3ad5`. Peer address stays `10.0.0.2`. `upsertPlatformNAS` is still the platform secret.
3. Import the script. Confirm FreeRADIUS saw `Packet-Src-IP-Address = 10.0.0.2`.
4. Confirm one real hotspot login Access-Accept and one accounting interim. That Access-Accept is the `post-auth` call that inserts `radius_client_seen`.
5. Require a `radius_client_seen` row for `syn-bbccb1b3ad5` with `src = 10.0.0.2` and `seen_at` after the tier-A `nas` insert before treating CoA `secret_source=org` as success. The new script's `syntropy-coa-source` row carries the org secret. Until the observation exists, `secretForNAS` still uses the platform secret, which will not match that new row. Access-Accept can succeed in the gap. Disconnect CoA cannot. If Access-Accept fails, re-apply the previous artifact immediately. The catch-all still matches the public path.
6. Only then is the catch-all eligible for removal, in a separate PR, on a separate day. PR 17 is not that day.

**Rollback of the script.** Re-apply the previous artifact. The catch-all is still there, so the old public path works. Do not remove the catch-all in the same deploy as the re-bootstrap.

**Rollback of loopback publish.** Put the port strings back and redeploy. Do not do this experiment on the same day as the re-bootstrap.

**Platform-console rollback.** Remove the `admin` service from the project. Organization staff never left `syntropy.com.ng/admin`. Guests never left `/p/[slug]`. There is no redirect to undo.

---

## Open Questions

None that block implementation.

The one operational confirmation is not a design choice: before the loopback-rebind PR, `systemctl is-enabled syntropy-radius-publish.service` must be true on `169.58.144.247`. If it is not, run `wireguard-ensure` once so the unit is installed, and do not change the port bind in that same boot. Recommendation is that gate, not a different bind address.

Whether cashier should later gain a narrower write set is product work. This plan does not add it. `CanWriteOrg` stays owner and admin. The cashier and viewer rows in [Users and roles](#users-and-roles) are the contract.

---

## Do not do this on this VPS

- Do not run `deploy/vps/deploy.sh`, do not start Caddy, do not `openship edge takeover`, do not add a second public reverse proxy.
- Do not publish UDP 1812 or 1813 on `0.0.0.0`. The fix is `127.0.0.1` plus the existing DNAT unit.
- Do not mount `docker.sock` on `api`, `worker`, `web`, `admin`, or `radius`. `wireguard-ensure` stays the only mount, and it only creates `syntropy-os-wireguard` and `syntropy-os-hub-agent`.
- Do not put `SYNTROPY_RADIUS_SECRET` in a new script, a golden file, a log line, or this document.
- Do not set `SYNTROPY_ALLOW_SIGNUP=1` until the script test is green and the live router has authenticated with the org secret. Unmounted stays the closed behavior (ADR 0013).
- Do not set `SYNTROPY_SEED_ADMIN_EMAIL` or `SYNTROPY_SEED_ADMIN_PASSWORD` in production.
- Do not add a second Postgres writer, a second FreeRADIUS, or guest traffic on the VPS.
- Do not change `CreateRouter`'s NAS expression, and do not insert a second `NAS-Identifier ==` row.
- Do not add `radacct.nasidentifier`.
- Do not `FORCE ROW LEVEL SECURITY` onto the finance owner functions, and do not enable RLS on `radcheck`, `radreply`, `radacct`, or `nas`.
- Do not raise the radius SQL pool above 24.
- Do not point the admin container at Postgres, FreeRADIUS, or Paystack.
- Do not move `/p/[slug]` into the Vite app.
- Do not give the admin origin a walled-garden allow so guests load the console.
- Do not remove `client syntropy-cgnat` until the proof for `10.0.0.2` / `syn-bbccb1b3ad5` has passed.
- Do not rotate the live router as a side effect of a migrate or a deploy. The freeze is a handler check on `bbccb1b3-ad51-463b-a6bc-3fec691eb21b`, not an operator promise.
- Do not pass an org secret to `upsertPlatformNAS`, including `nc.radiusSecret` from `EnrollEdge`. The catch-all row keeps `SYNTROPY_RADIUS_SECRET` until PR 19.
- Do not consume the enrollment token for `bbccb1b3-ad51-463b-a6bc-3fec691eb21b` before `EnrollEdge` has returned `409 BOOTSTRAP_FROZEN`.
- Do not `REVOKE SELECT (secret)` and treat that as removing `GRANT SELECT` on `nas`. Revoke table `SELECT`, then grant the other columns, in both boot paths.
- Do not ship a golang-migrate version lower than the highest version already on main. `Migrations.Next` never applies it.
- Do not set `syntropy_refresh` on a request whose `Origin` is `https://syntropy.com.ng`.
- Do not rely on an OpenShip HTTP readiness probe for the UDP radius service. It has none.

---

## Risks

| Risk | Severity | Mitigation |
| :--- | :--- | :--- |
| Loopback rebind without the systemd unit drops every login | High | Preflight `is-enabled`. Separate PR from script cutover. Rollback is the old port string. |
| Tier-A DNAT masquerades and the live router is already on the org secret | High | DNAT PR happens before any live re-bootstrap. Probe asserts the source address. Catch-all still serves the public path. |
| RLS enabled before pre-auth lookups use definers | High | Same PR as the definers. Tests cover login, refresh, switch-org, slug resolve, agent login, webhook token, and org create before the migration is applied on the VPS. Failure mode is empty, not cross-tenant. Down migration disables RLS. RADIUS unaffected. |
| Composite FK validation locks a hot table | Low | `NOT VALID` then `VALIDATE`. Abort on dirty data rather than updating it under the lock. |
| Shadow unlang or a missing dynamic-clients server prevents FreeRADIUS from starting | High | `openship.json` gives `radius` ports `1812:1812/udp` and `1813:1813/udp` and no `readiness` block. HTTP readiness cannot fail this deploy. CI runs `freeradius -XC` on an image that still loads `client syntropy-cgnat`. The entrypoint runs the same check before `exec`. Rollback is the previous image tag. PR 14 does not merge without the virtual server file in the image. |
| Enforce mode with the NAS-Identifier row removed, function false, live user locked out | High | Enforce is its own PR, after shadow mismatch for `syn-bbccb1b3ad5` is zero, and after the tunnel proof. Rollback is `SYNTROPY_SITE_AUTHZ=shadow` plus the provision path still inserting the check row. Do not delete existing check rows in the enforce migration. `ProcessProvision` simply stops adding them on the next write. Existing rows still work if the function is wrong, until a reprovision deletes them. So enforce and "stop inserting" ship together, and a reprovision of the live entitlement is not part of the deploy. |
| Platform hostname before DNS or certificate | Medium | The Vite service is unused until `https://admin.syntropy.com.ng/` returns the shell. Next.js `/admin` is never redirected, so organization staff are unaffected. |
| `pg-sync-roles.sh` updated in git and not in the `PG_SYNC_B64` blob | Medium | One PR touches the script, the blob, and `openship.json` `advanced.files`. A test decodes the blob and diffs it against the script. |
| `EnrollEdge` writes an org secret onto `nasname = 0.0.0.0/0` | High once PR 15 mounts a second company | Freeze returns `409` before `consumed_at` is set. `upsertPlatformNAS` receives `s.radiusSecret` on that path through PR 19. `upsertTierANAS` is the insert that stores the org secret, and it does not delete the catch-all. |
| A higher golang-migrate version skips a lower file | High | Numbers are `000056` through `000060` in PR order 2, 3, 5, 6, 7. Each migration PR depends on the PR that added the previous number. `schema_migrations` never moves past a hole. |

---

## Disagreements with the 2026-10-24 draft and the research note

The draft is input. These rows are claims the draft makes that this document does not copy.

| Draft claim | What the tree shows | This design |
| :--- | :--- | :--- |
| `Login` requires `o.status = 'active'` (`auth/service.go`) | Only `ListMemberships` joins `organizations`. `Login`, `Refresh`, and `SwitchOrg` do not. | Add the check. Do not describe it as already true. |
| Move the public URL from `routers.portal_slug` to a site slug in the first migrations | Every portal resolver uses `routers.portal_slug`. `sites` has no slug (`000001`). The live hotspot uses that URL. | Keep the router slug. Site is the authorization and price-list scope. |
| Signup migration adds `organizations.status = 'pending'` | The check is `active \| suspended \| deleted`. There is no `pending` today, which the draft also says. | Do not add `pending` in `000056`–`000060`. The draft adds it in its signup migration. This design defers that until a later signup change that also has a platform mailer. That is the sequencing delta, not a claim that the check already contains `pending`. |

These are not draft claims. The draft already rejected them, or they belong to another document. This design agrees with the draft on each of them.

| Source | Claim | What the tree and the draft show |
| :--- | :--- | :--- |
| Research note, README, and the `clients.conf` header | Pool `max = 32`, `read_clients = yes` | Module file: `max = 24`, `read_clients = no`. Draft decision 13 is "pool max stays 24." This design keeps the module file. |
| Research note | Radius is published on loopback today | `openship.json` and `docker-compose.openship.yml` publish `1812:1812/udp` and `1813:1813/udp`. The draft already says that, and that the rebind waits on `syntropy-radius-publish.service`. This design's rebind is the same conclusion. |
| Research note | `organizations.status` can represent `pending` today | The draft says there is no `pending` in the check. The tree matches the draft. |
| ADR 0007 decision 4 | CoA is UDP 1700 only | The draft's current-state section and tier-A decision say UDP 3799. The worker sends `Port: 3799`. `rsc.go` sets incoming port 3799. Hub-agent tries 3799, then 1700. This design agrees with the draft and the code, and keeps the 1700 fallback. It does not "correct" the draft. |

Ops-doc rows, not draft rows. `docs/ops/2026-10-03-openship-vps-self-deploy.md` still says the API has no public hostname, while `openship.json` sets `customDomain` `api.syntropy.com.ng` and `exposedPort` 8080. The same doc says the edge maps one hostname to one container port and does not split paths. Web is `127.0.0.1:3100:3000`. Ports 20004 and 20005 are not in the current manifests. The admin service follows `api`. Do not reintroduce 20004 or 20005.

Adopted from the draft, because the code still matches: organization / site / NAS, tier A/B/C, one SQL predicate, dynamic clients beside the catch-all, `read_clients` stays no, signup stays off until scripts lose the platform secret, preserve `Packet-Src-IP-Address`, do not add `radacct.nasidentifier`, `REVOKE ALL FROM PUBLIC` on new functions, pool stays 24, peer `AllowedIPs` stay `/32`.

---

## References

- `docs/design/2026-10-24-multitenant-external-portal-aaa.md` and `docs/research/2026-10-24-multitenant-external-portal-aaa.md`
- `docs/ops/2026-10-03-openship-vps-self-deploy.md`, `openship.json`, `deploy/compose/docker-compose.openship.yml`, `deploy/openship/ensure-wireguard.sh`
- ADR 0007 (WireGuard management plane), ADR 0008 (no guest traffic on the VPS), ADR 0009 (no multi-master), ADR 0012 (voucher code is not the AAA secret), ADR 0013 (signup closed, CLI bootstrap), ADR 0014 (PAP on open Wi-Fi)
- `docs/api/openapi-v1.yaml`, `docs/api/README.md`, `services/api/openapi/openapi-v1.yaml`
- `services/api/internal/platform/middleware/auth.go`, `services/api/internal/auth/service.go`, `services/api/internal/auth/tokens.go`, `services/api/internal/orgs/service.go`
- `services/api/internal/fleet/service.go` (`CreateRouter`, `upsertPlatformNAS`, `ResolveRouterBySlug`), `fleet/peerip.go`, `fleet/enroll.go`, `fleet/rsc.go`, `fleet/handler.go`
- `services/api/internal/radiuswriter/provision.go`, `radiuswriter/username.go`
- `services/api/internal/outbox/worker.go` (`handleCoA`, `packetSecret`)
- `services/hub-agent/internal/coa/handler.go`
- `deploy/radius/raddb/clients.conf`, `deploy/radius/raddb/mods-available/sql`, `deploy/radius/patch-sql-queries.sh`, `deploy/radius/docker-entrypoint.sh`
- `services/api/migrations/000001_phase0_core.up.sql`, `000002_phase1_commerce.up.sql`, `000040_platform_admin.up.sql`, `000048_accounting_journal.up.sql`, `000050_customer_accounts.up.sql`
- `apps/web/src/lib/auth-storage.ts`, `apps/web/src/lib/api.ts`, `apps/web/next.config.ts`, `apps/web/src/components/admin/app-sidebar.tsx`
- `apps/pulse/config/production.json`
- `services/api/internal/kms/aad.go`

---

## Key Decisions

1. **The product is not multi-tenant ready.** The ledger is shared-schema and org-scoped. The NAS is not. Every later decision follows from that split, verified in `clients.conf`, `ShouldUsePlatformRADIUS`, and `ProcessProvision`.

2. **Tenant id is the JWT `org_id` or a definer lookup, never the body.** `switch-org` already checks membership and audits reason `ORG_NOT_MEMBER` against the caller's org. The success audit sets the GUC to the target first. The HTTP code stays `AUTH_FORBIDDEN`. Portal and customer-account routes resolve `routers.portal_slug` through `syntropy_resolve_router_slug`, including the `main` sole-router count, before the GUC is set. Empty GUC sees no tenant rows.

3. **RLS covers `syntropy_app` only, and not the RADIUS tables.** `radcheck`, `radreply`, `radacct`, and `nas` have no policy because the FreeRADIUS SQL module cannot take a tenant GUC and a policy with no matching role would deny every login. `nas.secret` stays unreadable because table `SELECT` is not granted to the app, worker, or radius roles. Column `SELECT` covers the other `000002` columns. Pre-auth lookups and platform status writes are `SECURITY DEFINER` functions, because an empty GUC would otherwise hide `org_members` and `routers` and a platform `UPDATE` would match zero rows. Audit inserts set that GUC before they write a non-NULL `org_id`. The `WITH CHECK` still allows NULL only when the GUC is empty. The worker gets `syntropy_worker` with `BYPASSRLS` because its sweeps are cross-org by design. Bypass does not grant `SELECT` on `nas.secret`. The API refuses to start if its database user is `syntropy_worker`. RLS is not `FORCE`d, so owner-executed `finance_post` keeps working.

4. **Composite foreign keys are the write barrier the single-column references are not.** `000050` already did this for customer accounts. Commerce tables get `UNIQUE (org_id, id)` and composite FKs only after a backfill query proves no cross-org row. The voucher parent is `voucher_batches.package_id`, not a `vouchers.package_id` column that does not exist. `payment_intents.voucher_id` and the `devices` foreign keys are in the same migration. `session_bindings.nas_id` is an assertion, not a fake composite key. Dirty data aborts the migration.

5. **NAS-Identifier is authorization. The org secret from the WireGuard address is authentication.** Tier A is `10.0.0.1` plus `src-address` plus the sealed org secret. Tier B waits until the catch-all is gone. Tier C is refused. `0.0.0.0/0` is never a product client. `read_clients` stays `no`. Dynamic clients for `10.0.0.0/24` sit beside the static catch-all. The pool stays 24.

6. **One site predicate, one check row, 11 hex digits.** `syntropy_site_authorize` is the predicate. A second `NAS-Identifier ==` row is forbidden because FreeRADIUS ANDs them. The identifier regex is `^syn-[0-9a-f]{11}$` because `CreateRouter` strips a hyphen out of the first 12 characters. The live NAS `syn-bbccb1b3ad5` is that function applied to `bbccb1b3-ad51-463b-a6bc-3fec691eb21b`.

7. **The captive URL stays `routers.portal_slug`.** Moving it to a site slug would change every resolver and the live hotspot redirect. Site scope is packages and the SQL predicate. This rejects the 2026-10-24 draft's first URL migration for a reason that is in the code.

8. **`suspended` and `deleted` fail closed on the HTTP paths, and RADIUS follows at enforce.** No Go writer exists today, and `Login` does not read the column. Platform definers write the status. Login, refresh, switch-org, redeem, intent, enroll, and bootstrap require `active` in PR 4 and PR 6. `syntropy_site_authorize` also requires `active`, and that predicate rejects only when `SYNTROPY_SITE_AUTHZ=enforce` (PR 18). Shadow logs. The live org stays active. Tests do not suspend it.

9. **Signup stays unmounted.** ADR 0013. The gate is a test that a rendered script does not contain `SYNTROPY_RADIUS_SECRET`, and then the live-router proof. `pending` is not added before that. Second-company create for an existing email mounts in the same PR that stops putting the platform secret in scripts, so a new org cannot be enrolled onto the catch-all.

10. **KMS stays one environment key and AAD `org_id||purpose`.** Per-tenant CMK is out of scope on this VPS. There is no cloud KMS in the deploy.

11. **Platform admin is `plat`, and support is `sup` plus `viewer` plus `plat=false`.** It is not an owner token for another org, and it is not a platform admin. `RequirePlatformAdmin` checks `plat` only. The platform GUC is set only on `/v1/platform/*`. `plat` is minted only for the admin origin. A token with `plat=true` is refused on tenant routes. A person who also belongs to a company uses Next.js with a separate membership token that has `plat=false`. The Vite app does not call `switch-org` to enter a tenant. Exit from support uses the original platform token the SPA kept.

12. **The platform console is a new container on `admin.syntropy.com.ng`. The organization console stays in Next.js.** The edge maps one hostname to one container port and does not split paths. `api.syntropy.com.ng` is the precedent. The Vite app calls only the Go API and only `/v1/platform/*` plus platform login. Access token is memory. The refresh cookie is set only when `Origin` is the platform host, because Next calls the API same-origin through `syntropy.com.ng` and a host-only cookie would otherwise stick there. A JSON `refresh_token` still works without `X-Syntropy-Client` and mints `plat=false`. The admin origin omits that field and uses the cookie. There is no agent refresh cookie. `/admin` and `/agent` are not redirected and are not deleted. Pulse stays on `https://syntropy.com.ng`. Platform subscriptions follow `docs/design/2026-10-27-syntropy-saas-vps.md`, on this OpenShip host, in migration `000061`.

13. **The live router is not the test subject for a merge, and "do not press rotate" is not the control.** Every bootstrap render re-emits the RADIUS secret. `includeSecrets` gates the WireGuard key and the named admin password only. PR 15 returns `409 BOOTSTRAP_FROZEN` for `bbccb1b3-ad51-463b-a6bc-3fec691eb21b` from `Bootstrap`, from `IssueEnrollToken`, and from `EnrollEdge` before the token is consumed and before a response secret is built. `upsertPlatformNAS` is called with `s.radiusSecret` only, including from `EnrollEdge`, until PR 19. A second company's enroll does not replace the catch-all secret. The tier-A `nas` row is `upsertTierANAS` in the same transaction as a render or an allowed enroll, and not for that frozen router until PR 16. Both `/radius` rows stay, including `syntropy-coa-source`. Catch-all and the public path remain until PR 16 shows `10.0.0.2` authenticating with the org secret and `radius_client_seen` has that NAS. A bad radius image is rolled back by image tag. OpenShip has no HTTP readiness on UDP 1812. Loopback rebind stays PR 17 and waits on `syntropy-radius-publish.service`.

14. **Accounting growth is session starts plus retention, not a bigger pool and not interim inserts.** Stock queries insert on Accounting-Start and update on interim and stop. Stopped `radacct` rows older than 90 days are deleted with `WHERE ctid IN (SELECT ... LIMIT 1000)`. Open rows stay. Stock Accounting-On is neutralized so a shared `nasipaddress` cannot close another tenant. No `nasidentifier` column. The 72,000-rows-a-day figure is withdrawn.

15. **Isolation tests are in the PR that adds the behavior.** Fleet, payments, and RADIUS do not have the suite accounting, customer accounts, and voucher hashing already have. A PR in the plan below without its test is not done.

16. **Roles stay the five principals and the four membership roles.** System administrators use the Vite app. Organization members, agents, customers, and guests use Next.js. Owner and admin are the only writers. Cashier and viewer are readers. `plat` is origin-scoped and is refused on tenant routes. Support is a 15-minute viewer token, not a membership. No permissions table and no cashier write set. The matrix is [Users and roles](#users-and-roles).

---

## PR Plan

Each PR is reviewable on its own and leaves organization `506a3ec4-2337-492c-9897-8a0d213bace8` and NAS `syn-bbccb1b3ad5` authenticating on the public path with the platform secret. None of them removes `client syntropy-cgnat`. PR 16 is the only step that changes what `10.0.0.2` sends, and it is not merged on a timer. Earlier PRs can still take the process down, which is why PR 7 and PR 14 require `freeradius -XC` and an image-tag rollback, and why PR 15 freezes that router's `Bootstrap`, `IssueEnrollToken`, and `EnrollEdge` handlers. "Do not press rotate" is not a control. PR 17 is not the same day as PR 16 and is not combined with PR 14.

golang-migrate applies the next version above `schema_migrations` and never goes back. Migration numbers in this plan are contiguous and each is higher than `000055`: `000056` in PR 2, `000057` in PR 3, `000058` in PR 5, `000059` in PR 6, `000060` in PR 7. Each of those PRs depends on the PR that added the previous number. An earlier PR does not depend on a migration that exists only in a later PR. A later PR does not ship a lower number. `000061_platform_subscription` is PR 11 and depends on PR 7. A later migration is `000062` or higher.

### PR 1 — Characterize isolation, no behavior change

- **Title:** `test: cross-tenant fleet, payment, and radius seams`
- **Files:** `services/api/internal/fleet/*_test.go`, `services/api/internal/payments/*_test.go`, `services/api/internal/radiuswriter/provision_test.go`, `services/api/internal/agents/voucher_hash_test.go` if an redeem case fits better beside the existing hash test
- **Depends on:** nothing
- **Description:** Two orgs in one database. Org B cannot `Get` org A's router, package, or intent through the service. `CreateIntent` for A's slug and B's package returns not found. `RedeemVoucher` of A's code on B's slug returns not found. `ProcessProvision` for A's entitlement does not write `NAS-Identifier` of B's router. Document the current hole in a comment on the payment test: the service rejects it, a raw insert of B's `package_id` onto A's intent still satisfies the single-column FK. No production change.

### PR 2 — Composite keys

- **Title:** `db: composite org foreign keys on commerce rows`
- **Files:** `services/api/migrations/000056_commerce_org_keys.up.sql`, `.down.sql`, a migration test that inserts a cross-org package id and expects SQLSTATE `23503` after the migration
- **Depends on:** PR 1
- **Description:** `UNIQUE (org_id, id)` on the parents listed in the design, including `voucher_batches`. Backfill checks for `payment_intents.voucher_id`, `voucher_batches.package_id`, `vouchers.batch_id`, and `devices` router, package, and entitlement. Composite FKs `NOT VALID`, then `VALIDATE`, then drop the single-column FKs those constraints replace. No `vouchers.package_id` column and no composite FK pretending it exists. `session_bindings.nas_id` is the assertion query only. Abort if any cross-org row exists. No application change. The live router does not read these constraints on Access-Request.

### PR 3 — Package site scope, URL unchanged

- **Title:** `db: optional package site, portal slug stays on the router`
- **Files:** `services/api/migrations/000057_package_site.up.sql`, `.down.sql`, `services/api/internal/packages/service.go`, portal list query used by `portal/captive.go`
- **Depends on:** PR 2
- **Description:** Nullable `packages.site_id`, partial unique indexes, list filter `site_id IS NULL OR site_id = router.site_id`. Existing rows stay null. `routers.portal_slug` is not renamed and not redirected. Test: a package with site B is hidden on a router of site A inside the same org, and a null site package is visible.

### PR 4 — Organization status is checked

- **Title:** `auth: active organization required on login, portal, and enroll`
- **Files:** `services/api/internal/auth/service.go`, `services/api/internal/orgs/service.go` (`RequireActive`), `fleet/service.go` (`ResolveRouterBySlug`, `Bootstrap`), `fleet/enroll.go`, `agents/service.go` (`RedeemVoucher`), `orgs/handler.go` (audit reason `ORG_NOT_ACTIVE`)
- **Depends on:** PR 1
- **Description:** `Login`, `Refresh`, and `SwitchOrg` require `organizations.status = 'active'`. The client response for switch-org stays `AUTH_FORBIDDEN` / "Not a member of that organization". Audit reason `ORG_NOT_ACTIVE` is not an HTTP code. Portal resolve, redeem, and enroll call `RequireActive`. The live org is active. Test with a second org set to `suspended` and `deleted`. Do not add a suspend HTTP route yet, so nothing in production can flip the live row from this PR. Test updates the row directly. RADIUS is unchanged. The same PR applies the read gates in [Users and roles](#users-and-roles): credential GETs require `CanManageCredentials`; `GET /v1/agents` and the finance reads require `CanWriteOrg`; any active member may register only their own push device. Cashier and viewer stay unable to write. No new role value.

### PR 5 — RLS

- **Title:** `db: row level security for syntropy_app`
- **Files:** `services/api/migrations/000058_rls.up.sql`, `.down.sql`, `services/api/internal/platform/db/db.go`, `services/api/internal/platform/db/migrate.go` (`syncAppPermissions`), `services/api/internal/customeraccounts/service.go`, `services/api/internal/auth/handler.go`, `services/api/internal/orgs/handler.go`, `services/api/internal/webhooks/handler.go`, `services/api/internal/fleet/service.go` (`ResolveRouterBySlug`), portal and webhook call sites that need `WithResolvedOrg`, `deploy/compose/pg-sync-roles.sh`, the same script inside `openship.json` and the `PG_SYNC_B64` blobs, `platform/config/config.go` (reject `syntropy_worker` on the API URL)
- **Depends on:** PR 3 and PR 4. `000057` is on main before `000058`, so a later merge of the package-site file is not skipped.
- **Description:** Policies and exclusions listed in the design, including credential tables, `voucher_batches`, finance tables, and the `audit_logs` NULL rule. `TO syntropy_app`, no `FORCE`, no radius-table policies. Pre-GUC definers for login, list memberships, refresh, switch-org, slug resolve (fleet, `customeraccounts.routerBySlug`, and both sole-router counts), agent phone, webhook token, enrollment, customer session, bootstrap artifact download, and org insert. `enrollment_tokens.org_id` is backfilled from `routers`. `BeforeAcquire` / `AfterRelease` set and clear `syntropy.org_id` only after that lookup. Successful login, switch-org success, webhook audits, and the telegram webhook set the GUC to the org they insert. Switch-org denial keeps the caller's org. Worker URL uses new role `syntropy_worker` `BYPASSRLS`. The end of `syncAppPermissions` and the end of `pg-sync-roles.sh` `REVOKE SELECT ON TABLE nas` from `syntropy_app`, `syntropy_worker`, and `syntropy_radius`, then `GRANT SELECT` on `id`, `nasname`, `shortname`, `type`, `ports`, `server`, `community`, `description`, `org_id`, and `router_id`. Table `INSERT`, `UPDATE`, and `DELETE` stay for `syntropy_app`. Integration tests, as `syntropy_app` with RLS on, cover login (the success row is stored, the failure row is NULL), refresh, switch-org denial on the caller org and success on the target, `ResolveRouterBySlug`, `customeraccounts.routerBySlug`, the `main` sole-router fallback, the fleet sole-router count, agent login, webhook org lookup and its audit row, org create, empty GUC seeing zero packages, and org A's GUC not seeing org B. A role test expects `SELECT secret FROM nas` to fail for those three roles and `SELECT nasname` to succeed. A decode test diffs `PG_SYNC_B64` against `pg-sync-roles.sh`. RADIUS table grants are otherwise unchanged, so a radius login does not take a new lock beyond the migration's brief `ENABLE` on tenant tables. Do not apply this on the VPS until those tests pass.

### PR 6 — Platform suspend, directory, support session

- **Title:** `api: platform org directory, suspend, and read-only support`
- **Files:** `services/api/internal/platformadmin/`, `services/api/internal/auth/tokens.go`, `services/api/internal/auth/roles.go`, `services/api/cmd/api/main.go`, both OpenAPI YAML files, `services/api/migrations/000059_platform_org_exports.up.sql`
- **Depends on:** PR 5. That puts `000058` on main before `000059`. PR 5 already depends on PR 4, which is where login and switch-org learn `RequireActive`. The status writer is `syntropy_platform_set_org_status`, which runs only when the platform GUC is on. This PR does not wait on PR 7.
- **Description:** Routes in the API section. Support token is `role=viewer`, `typ=member`, `plat=false`, `sup=true`, 15 minutes, no refresh. `RequirePlatformAdmin` then returns 403. The SPA keeps the original platform token and calls `support-session/end` with it. Export writes `bytea` in `platform_org_exports`. `GET .../exports/{exportId}` audits and deletes the row after a full response. No shared volume. `POST /v1/platform/admins` sets `is_platform_admin` on an existing active user who already has an active membership. `POST /v1/platform/admins/{userId}/revoke` clears it and refuses when no platform administrator would remain. Both audit. Neither route creates a user or an organization. Handler test: the live org id is refused, a non-`plat` token gets 403, and a support token gets 403 on suspend. Suspend of a fixture org makes `Login` fail. It does not make RADIUS fail. Shadow, when PR 7 exists, still does not reject. RADIUS Access-Accept for a suspended fixture stops at PR 18. This PR does not suspend `506a3ec4-2337-492c-9897-8a0d213bace8`. CoA disconnect rows are still inserted for the fixture.

### PR 7 — RADIUS functions in shadow

- **Title:** `radius: site authorize and accounting-on, shadow only`
- **Files:** `services/api/migrations/000060_radius_functions.up.sql`, `.down.sql`, `deploy/radius/patch-sql-queries.sh`, `deploy/radius/docker-entrypoint.sh`, `deploy/radius/Dockerfile`, `deploy/radius/healthcheck.sh`, a new policy file under `deploy/radius/`
- **Depends on:** PR 6. `000059` is on main before `000060`. The radius SQL does not read `platform_org_exports`. The dependency is there so golang-migrate cannot apply `000060` while `000059` is absent. PR 6 already carries PR 4's org-status checks.
- **Description:** Install the functions with `REVOKE ALL FROM PUBLIC`, including `syntropy_coa_secret` and `syntropy_note_client_seen`. This is the only migration those two functions ship in. Neutralize stock Accounting-On. The authorize unlang calls `syntropy_site_authorize` and does not write. The `post-auth` unlang calls `syntropy_note_client_seen` on Access-Accept when the source matches `/^10\.0\.0\.[0-9]+$/` and the NAS identifier matches `/^syn-[0-9a-f]{11}$/`. Shadow logs and does not `reject`. `ProcessProvision` still writes one `NAS-Identifier ==` row. `read_clients` stays `no`. Pool stays 24. `clients.conf` catch-all is not edited. CI builds the image and runs `freeradius -XC` with `client syntropy-cgnat` still loaded. The entrypoint runs that check before `exec`. Rollback is the previous image tag. `openship.json` has no `readiness` block on `radius`, so do not describe an HTTP probe as the gate. Test the 11-hex class against `syn-bbccb1b3ad5` and reject a 12-digit variant. Test that a second org's NAS identifier does not authorize the first org's username when the source is the first org's tunnel address, and that the legacy arm still returns true while the catch-all row exists. Test that an Access-Accept from `10.0.0.0/24` with an 11-hex NAS inserts `radius_client_seen`, and that `syntropy_site_authorize` alone does not. Shadow is not fail-closed.

### PR 8 — Per-org rate limits and accounting retention

- **Title:** `api: per-org public write limits and radacct retention`
- **Files:** `services/api/cmd/api/main.go`, `services/api/internal/payments/`, `services/api/internal/agents/`, `services/api/internal/privacy/retention.go` or `acctsync`, worker wiring in `services/api/cmd/worker/main.go`
- **Depends on:** nothing functional. Lands after PR 1 so the tests have two orgs.
- **Description:** Intent and redeem limits in the table above. Delete stopped `radacct` older than 90 days with `WHERE ctid IN (SELECT ctid ... LIMIT 1000)`. Do not change `mods-available/sql` `max`. Test: org A hitting the cap does not increment org B's counter. Test: an open `radacct` row is not deleted. Do not cite interim-insert arithmetic as the size of the table.

### PR 9 — Platform console container, no traffic cut

- **Title:** `admin: scaffold the Vite platform console`
- **Files:** `apps/admin/**`, `apps/admin/Dockerfile`, `openship.json`, `deploy/compose/docker-compose.openship.yml`, `docs/standards/2026-08-03-monorepo-conventions.md` (one paragraph: web is the organization app and the portal, admin is the system console), `docs/ops/2026-10-03-openship-vps-self-deploy.md` (add the hostname row)
- **Depends on:** nothing in RADIUS
- **Description:** nginx on 8080, `customDomain` `admin.syntropy.com.ng`, no host port, no database, no tenant Paystack env. CORS origin added on api and worker. Shell with a `plat` login against the existing JSON API. A non-`plat` token sees a refusal, not an organization home. Generated types from `docs/api/openapi-v1.yaml`. DNS and the certificate are an OpenShip domain attach, not an edge takeover. Next.js is unchanged. `/admin` and `/agent` stay. The captive portal is unchanged.

### PR 10 — Cookie refresh for the platform origin only

- **Title:** `auth: httpOnly refresh cookie for admin.syntropy.com.ng`
- **Files:** `services/api/internal/auth/handler.go`, CORS config, `apps/admin/src/api/session.ts`, OpenAPI
- **Depends on:** PR 9
- **Description:** Set `syntropy_refresh` only for `Origin: https://admin.syntropy.com.ng` or when `X-Syntropy-Client` is already present. Do not set it on same-origin Next logins. A login or cookie refresh from the admin origin mints `plat` from `users.is_platform_admin` and omits `refresh_token` from the JSON body. A login or JSON refresh from `syntropy.com.ng` mints `plat=false` and still returns `refresh_token`, so `refreshAccess` keeps working. If the body has `refresh_token`, honor it with no custom header and with `plat=false`. Require the header only when the cookie is the only credential. Tenant routes reject `plat=true` with 403. `AllowCredentials` becomes true. `AllowedHeaders` becomes an explicit list, not `*`. Logout moves off `Authenticate` and clears the cookie without a Bearer token. No agent refresh cookie. Agent login stays on Next.js, access-token only. Test: a login with `Origin: https://syntropy.com.ng` sets no cookie and `plat=false` even when `is_platform_admin` is true. Test: admin-origin login sets the cookie, omits JSON `refresh_token`, and that access token receives 403 on `GET /v1/packages`. Test: cookie is `HttpOnly`, `Secure`, `SameSite=None`, no `Domain` attribute. Test: cookie-only refresh without the header is 403. Test: Next-style JSON refresh still returns a body when a cookie is also present. Test: logout without Bearer returns 204 and clears the cookie.

### PR 11 — Platform subscription tables

- **Title:** `db: org subscriptions separate from venue books`
- **Files:** `services/api/migrations/000061_platform_subscription.up.sql`, `.down.sql`, a small `platformbilling` package, `POST /v1/webhooks/platform/paystack`, the owner billing banner in `apps/web` settings
- **Depends on:** PR 7, so `000060` is on main before `000061`. The behavior is the company-subscription section of `docs/design/2026-10-27-syntropy-saas-vps.md`, on this OpenShip host, not on a new Caddy VPS.
- **Description:** `platform_plans` and `org_subscriptions`. One monthly plan. Amounts are kobo. Syntropy's Paystack account is not a tenant BYOK key and does not write `finance_journals`. Owner checkout stays on Next.js and only for the JWT org. Non-payment suspends that org's subscription, not `organizations.status`, and does not touch another org. Do not set `SYNTROPY_ALLOW_SIGNUP`.

### PR 12 — Platform screens only

- **Title:** `admin: organizations, subscriptions, and activation codes`
- **Files:** `apps/admin/src/routes/**`, thin platform API client. Remove the activation-codes page from `apps/web/src/app/(admin)/admin/activation-codes/`. Do not edit `(portal)`, `(agent)`, or the rest of `(admin)`.
- **Depends on:** PR 6, PR 9, PR 10, and PR 11
- **Description:** Routes in the platform table: directory, org detail, read-only support session, subscription status, plans, activation codes, setup, and the grant/revoke list for platform administrators. No organization console and no agent desk. No `localStorage` token. An organization owner token receives 403. The Vite app lists every subscription. Types regenerated when OpenAPI changes.

### PR 13 — Do not remove the organization console

- **Title:** `web: keep the organization console`
- **Files:** `apps/web/src/components/admin/settings/team-panel.tsx` only, for the role descriptions
- **Depends on:** nothing
- **Description:** Do not delete `apps/web/src/app/(admin)`, `apps/web/src/app/(agent)`, or `auth-storage.ts`, and do not add a redirect from `/admin` or `/agent`. Pulse stays. The portal stays. The team-panel copy matches [Users and roles](#users-and-roles): cashier and viewer are read-only, and cashier is not described as a sales writer.

### PR 14 — Tunnel path for tier A, catch-all untouched

- **Title:** `net: DNAT tunnel RADIUS without masquerade`
- **Files:** `deploy/openship/ensure-wireguard.sh`, `deploy/radius/raddb/clients.conf` (`client dynamic_tunnel` only), `deploy/radius/raddb/sites-available/dynamic_clients`, the sites-enabled link, `deploy/radius/docker-entrypoint.sh` (`freeradius -XC` before exec)
- **Depends on:** PR 7
- **Description:** DNAT `10.0.0.1:1812/1813` to the radius container, no masquerade, return route for `10.0.0.0/24`. Add `client dynamic_tunnel` for `10.0.0.0/24` with `lifetime = 0` and the authenticator flags. The virtual server in the design sets `FreeRADIUS-Client-Secret` from `syntropy_radius_client` and `reject`s when that returns empty. A missing server fails `freeradius -XC`, and CI refuses the image. Do not edit `client syntropy-cgnat`. Rollback is the previous image tag, not an OpenShip HTTP readiness the UDP service does not have. Probe from an address in `10.0.0.0/24` that is not `10.0.0.2`: the log shows that source, and a platform-secret fixture is rejected. The live router still uses the public path and is not re-bootstrapped. `wireguard-ensure` remains the only `docker.sock` user.

### PR 14b — Tier-A nas row and CoA lookup, no script change

- **Title:** `radius: write per-router nas rows without touching the catch-all secret`
- **Files:** `services/api/internal/fleet/service.go` (`upsertTierANAS`), `services/api/internal/outbox/worker.go` (`packetSecret`, `secretForNAS`), tests. No new migration. `syntropy_coa_secret` and `syntropy_note_client_seen` are already in PR 7's `000060`.
- **Depends on:** PR 7 and PR 14
- **Description:** `upsertTierANAS` inserts `nasname = host(wg_allowed_ip)`, `shortname` = the 11-hex identifier, `secret` = the org secret, `org_id` and `router_id` set. It does not delete `nasname = 0.0.0.0/0`. `upsertPlatformNAS` still writes `s.radiusSecret` only, on bootstrap and on any enroll this PR touches. This PR does not change `RenderRSC` and does not call bootstrap for `bbccb1b3-ad51-463b-a6bc-3fec691eb21b`. A non-live fixture peer, not `10.0.0.2`, gets a row and an Access-Accept with its org secret through `dynamic_tunnel`. That accept is what the PR 7 `post-auth` unlang uses to insert `radius_client_seen`. This PR's Go does not insert that row. `packetSecret` uses the env platform secret first and no longer runs `SELECT secret FROM nas`. `syntropy_coa_secret` is granted to `syntropy_worker` only and returns the org secret only after `radius_client_seen`. Until that row exists, CoA stays on the platform secret. Do not deploy PR 15 until this probe has accepted.

### PR 15 — New scripts use the org secret

- **Title:** `fleet: tier A scripts stop embedding the platform RADIUS secret`
- **Files:** `services/api/internal/fleet/service.go`, `fleet/enroll.go`, `fleet/handler.go`, `fleet/rsc.go`, `fleet/rsc_test.go`, `fleet/peerip.go` (stop using `ShouldUsePlatformRADIUS` for secret selection)
- **Depends on:** PR 14 and PR 14b. Do not deploy until the non-live org-secret accept in PR 14b is green.
- **Description:** New renders use `10.0.0.1`, peer `src-address`, and the org secret on both `/radius` rows, including `service=login` comment `syntropy-coa-source`. `RadiusOverWG` defaults true when `wg_allowed_ip` is set. The same transaction calls `upsertTierANAS` for a router that is allowed to enroll, and calls `upsertPlatformNAS` with `s.radiusSecret` only. `EnrollEdge` does that too. It does not pass `nc.radiusSecret`. `Bootstrap`, `IssueEnrollToken`, and `EnrollEdge` return `409 BOOTSTRAP_FROZEN` for router `bbccb1b3-ad51-463b-a6bc-3fec691eb21b`. In `EnrollEdge` that return is after the router id is known and before `consumed_at` is set, and the handler does not build `enrollResponseData`. `FetchBootstrapRSC` still serves the stored artifact. Unit test fails if the platform-secret fixture appears in a new script, fails if `syntropy-coa-source` is missing, fails if a second org's enroll changes the `0.0.0.0/0` secret, and fails if the frozen router's token is consumed. `SYNTROPY_ALLOW_SIGNUP` stays `0`. The second-company route mounts here. Its enroll gets an org-secret script and a tier-A `nas` row, and the catch-all row stays on the platform secret. This PR does not remove the freeze and does not bootstrap the live router.

### PR 16 — Prove the live router, then leave the catch-all

- **Title:** `ops: re-bootstrap the live router onto the org secret`
- **Files:** none required if the artifact is produced by the existing bootstrap API. A short ops note in `docs/ops/` only if the operator wants the steps beside the 2026-10-03 deploy doc. Prefer the rollout section of this design as the runbook rather than a new essay.
- **Depends on:** PR 14, PR 14b, and PR 15 deployed, shadow mismatch for `syn-bbccb1b3ad5` understood, `syntropy-radius-publish.service` enabled if PR 17 has already landed
- **Description:** The only PR that changes what `10.0.0.2` sends. It removes that UUID from the `Bootstrap`, `IssueEnrollToken`, and `EnrollEdge` freeze inside the maintenance window, after a copy of the previous sealed artifact in `router_bootstrap_artifacts`. Bootstrap then inserts the tier-A `nas` row in the same transaction and returns the script. `upsertPlatformNAS` in that transaction still receives `s.radiusSecret`. The operator imports that script. Keep the peer address. Confirm source `10.0.0.2`, Access-Accept, and an interim. The Access-Accept is what the `post-auth` unlang uses to insert `radius_client_seen` for `syn-bbccb1b3ad5` with `src = 10.0.0.2`. Require that row, and require `seen_at` after the tier-A `nas` insert, before treating CoA `secret_source=org` as success. If the row is missing, `secretForNAS` stays on the platform secret and Disconnect to the new `syntropy-coa-source` row fails. Access-Accept can still succeed. If the accept fails, re-apply the previous artifact. The router is then on the platform secret again, and the catch-all still matches the public path. Do not delete `client syntropy-cgnat` in this PR. Do not combine this with PR 17.

### PR 17 — Publish RADIUS on loopback

- **Title:** `deploy: bind RADIUS UDP to 127.0.0.1`
- **Files:** `openship.json`, `deploy/compose/docker-compose.openship.yml`, one line in `docs/ops/2026-10-03-openship-vps-self-deploy.md` that currently says the ports are `1812:1812/udp`
- **Depends on:** `systemctl is-enabled syntropy-radius-publish.service` on the host. Independent of PR 16, but not on the same day.
- **Description:** `127.0.0.1:1812:1812/udp` and `127.0.0.1:1813:1813/udp`. Public reachability remains the DNAT unit the ensure script already installs. No catch-all edit. No script edit. Other compose files are out of scope.

### PR 18 — Enforce site authorization

- **Title:** `radius: enforce site authorize and stop writing NAS-Identifier checks`
- **Files:** `services/api/internal/radiuswriter/provision.go`, radius env `SYNTROPY_SITE_AUTHZ=enforce` in the manifest, tests
- **Depends on:** PR 16 passed, and `radius_authz_shadow_mismatch` for `syn-bbccb1b3ad5` is zero
- **Description:** Unlang rejects when the function is false. `ProcessProvision` stops inserting `NAS-Identifier ==` and still deletes and reinserts password, simultaneous-use, and expiration. It does not delete check rows for users it is not reprovisioning, so the live session's existing row remains until the next natural reprovision, at which point the function is the gate. Do not reprovision the live entitlement as part of the deploy. Rollback is `SYNTROPY_SITE_AUTHZ=shadow`.

### PR 19 — Retire the catch-all

- **Title:** `radius: remove the platform catch-all client`
- **Files:** `deploy/radius/raddb/clients.conf`, `fleet/service.go` (`EnsurePlatformNAS` becomes a no-op that does not delete the row by itself), a one-shot SQL comment in the PR description for deleting `nasname = '0.0.0.0/0'` after the API no longer reinserts it
- **Depends on:** PR 16 and PR 18
- **Description:** This is the PR that makes a stolen historical platform secret useless. It merges only after the live router has accepted a login from `10.0.0.2` with the org secret. `EnsurePlatformNAS` stops writing the row so the next boot does not put it back. The `DELETE` runs after that binary is the one that is healthy. `syntropy_radius_client` already returns no row for an unknown source, so a scan of the old secret does not become a dynamic client. Tier B is still not implemented. Tier C is still refused.

### PR 20 — Signup, blocked

- **Title:** `onboarding: do not mount public signup`
- **Files:** none until the gate is true
- **Depends on:** PR 15's test green in CI, and PR 16's proof
- **Description:** Not mergeable on those conditions alone. ADR 0013 stays. A future change that mounts `POST /v1/onboarding/organizations` also adds `pending`, a platform mailer that is not Termii, and the fail-closed checks for `pending`. It is out of this plan until those exist. The correct merge today is no merge.
