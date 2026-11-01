# Syntropy as a multi-tenant SaaS on its own VPS

| Field | Value |
| :--- | :--- |
| **Author** | Syntropy architecture |
| **Date** | 2026-10-27 |
| **Status** | Draft |
| **Product** | Syntropy (one product: captive portal, vouchers, BYOK venue payments, FreeRADIUS, WireGuard management) |
| **Source of truth** | This tree. Where a document and the code disagree, the code wins and the disagreement is named below. |
| **Builds on** | `docs/design/2026-10-24-multitenant-external-portal-aaa.md` and `docs/research/2026-10-24-multitenant-external-portal-aaa.md`. Site-scoped AAA is not redesigned here. |
| **Does not change** | The shared OpenShip host, Jengre Petroleum, or AURIX. This document does not deploy, and it does not flip `SYNTROPY_ALLOW_SIGNUP`. |

---

## Decision

Run Syntropy on a VPS that hosts nothing else. One organization is one company. Companies register, prove the email, and pay Syntropy for the platform on a Syntropy-owned Paystack merchant account, using Paystack Subscriptions (Plans). That money is integer kobo in its own tables. It is not a venue sale. Venue guests keep paying the company through that company's own Paystack, Monnify, or OPay keys (ADR 0003). The two Paystack accounts, webhooks, secrets, and ledgers never meet.

The box is one Docker Compose project: Caddy on 80/443, web, api, worker, one Postgres 16 primary, one FreeRADIUS, one WireGuard hub, one hub-agent. Customer packets stay at the venue (ADR 0007). WireGuard is management, CoA, and the RouterOS API. FreeRADIUS stays one process on the same database (ADR 0004, ADR 0009). There is no Kubernetes, no second Postgres writer, and no database per company.

Public signup stays unmounted until a new company cannot be given `SYNTROPY_RADIUS_SECRET`. That gate is already the rule in the 2026-10-24 design (decision 8, tier A). This document adds the VPS, the company subscription, and the checks that keep a pending or suspended company from logging in, enrolling, selling, or authenticating. It does not reopen site-scoped AAA.

The current production process is not this box. It is OpenShip project `syntropy` (`proj_qwRNQAG6MvwOaYFQ`) on shared VPS `169.58.144.247` (OpenShip server Salanium, `ef0be0b0-41cf-4f9c-a51a-e0026e98615d`), which also runs Jengre Petroleum and AURIX. Public HTTP there is the OpenShip edge, not Caddy. Source is GitHub `adejo88/Syntropy` branch `main`, linked 2026-10-27. Auto-deploy is off. The running release at the time of writing was still `dep_EjXsZ_u9QTlQlG9c`. Those facts are the operator record for this design. This writing did not call the OpenShip API to re-check them. Nothing in the pull requests below targets that host.

---

## Overview

Syntropy already has the tenant row, the per-org sealed RADIUS secret, the venue ledger, and the edge processes. What it does not have is a machine of its own, or a way for a company to pay Syntropy. `organizations` is the tenant (`services/api/migrations/000001_phase0_core.up.sql`). `orgs.Service.Create` inserts the org, the owner, the membership, and a 32-byte secret sealed with `kms.AAD(orgID, kms.PurposeRadiusSecret)`. Production does not mount `POST /v1/onboarding/organizations` while `SYNTROPY_ALLOW_SIGNUP` is off (`services/api/cmd/api/main.go`, ADR 0013). `ApplyProductionPolicy` refuses `SYNTROPY_SEED_ADMIN_EMAIL` and `SYNTROPY_SEED_ADMIN_PASSWORD` (`services/api/internal/platform/config/config.go`). The first company on a locked host is `cmd/provision-admin`.

Turning the flag on today would hand the registrant the platform RADIUS secret. `fleet.ShouldUsePlatformRADIUS` is true whenever `SYNTROPY_RADIUS_SECRET` is at least 16 characters (`services/api/internal/fleet/peerip.go`). `enrollNetContext` and `Bootstrap` then put that secret in the `.rsc` (`enroll.go`, `service.go`). The live client is `client syntropy-cgnat` at `0.0.0.0/0` in `deploy/radius/raddb/clients.conf`. `NAS-Identifier` is an authorization check the NAS sets, not client authentication (RFC 2865). The 2026-10-24 design replaces that for new companies with tier A (tunnel source `10.0.0.x`, org secret, dynamic clients). This document assumes that work and does not restated it as a new AAA design. It does correct migration numbers, because `000055` is already `000055_outage_credit_overlap.up.sql`.

---

## Background & Motivation

### What the code does today

| Fact | Where |
| :--- | :--- |
| Org status is `active`, `suspended`, or `deleted`. Default `active`. There is no `pending`. | `000001_phase0_core.up.sql` |
| `users.email` is unique. `Create` returns `ErrConflict` if the email exists. | `orgs/service.go` `Create` |
| Login does **not** read `organizations.status`. `ListMemberships` does (`o.status = 'active'`). `SwitchOrg` and `Refresh` do not. | `auth/service.go` lines 72–80, 101–114, 145–158, 234–245 |
| A member access token lasts 15 minutes. `middleware.Authenticate` does not re-read the org. | `openship.json` `SYNTROPY_JWT_ACCESS_TTL`, `platform/middleware/auth.go` |
| No Go writer of `organizations.status = 'suspended'` was found. Portal package routes do not check org status. `customeraccounts` router lookup does (`o.status = 'active'`). | `portal/`, `customeraccounts/service.go` |
| Venue Paystack is BYOK. Webhook is `POST /v1/webhooks/paystack/{pathToken}`, HMAC-SHA512 with **that org's** secret. | `credentials/service.go`, `webhooks/handler.go`, ADR 0003 |
| There is no platform subscription table, no platform Paystack secret, and no second webhook. | Tree search, 2026-10-27 |
| `finance_journals` is the operator's venue books. Syntropy's own income is not a table. The 2026-10-09 accounting note already says it must be separate books. | `000048_accounting_journal.up.sql`, `docs/research/2026-10-09-financial-accounting-controls.md` |
| API and worker pools are `MaxConns = 10` each. | `platform/db/db.go` `Connect` |
| FreeRADIUS SQL pool is `start = 5`, `min = 5`, `max = 24`, `spare = 3`. `read_clients = no`. | `deploy/radius/raddb/mods-available/sql` |
| Postgres image is `postgres:16-alpine`. The OpenShip compose sets no `max_connections`. The image default is 100. The SQL module comment assumes 100. | `deploy/compose/docker-compose.openship.yml` |
| OpenShip compose does **not** run PgBouncer. `docker-compose.yml` and the HA overlay do. | File headers in both compose files |
| Radius in `docker-compose.openship.yml` is published `1812:1812/udp` and `1813:1813/udp` with no `127.0.0.1` bind. | That file, service `radius` |
| Production behaviour is loopback publish plus host DNAT. `ensure-wireguard.sh` writes `syntropy-radius-publish.service` only when the unit is not already active. The 2026-10-18 reboot dropped that NAT for about 15 hours. | `deploy/openship/ensure-wireguard.sh` lines 164–212 |
| `wireguard-ensure` is the only service that mounts `/var/run/docker.sock`. It creates `syntropy-os-wireguard` and `syntropy-os-hub-agent` because OpenShip CLI 0.8.0 cannot set `CapAdd`. | `docker-compose.openship.yml`, `ensure-wireguard.sh` |
| Hub `10.0.0.1/24`, UDP 51820, subnet `10.0.0.0/24`. `PEERS=0`, `ALLOWEDIPS=0.0.0.0/0` on the linuxserver container. | `ensure-wireguard.sh` lines 80–84 |
| Hub peers are `/32`s from `allocatePeerIPTx` (octets 2–254, 253 tries) applied by `wghost.ApplyPeer`. | `fleet/service.go`, `hub-agent/internal/wghost/apply.go` |
| The router's peer `allowed-address` is the hub subnet from `deriveMgmtSubnet`, not `0.0.0.0/0`. The script adds a route only for that subnet. | `fleet/rsc.go` around the WireGuard section |
| CoA is UDP 3799 from the worker via hub-agent, then 1700 as a fallback. The router firewall accepts both. ADR 0004's "UDP 1700" is the old single port. | `outbox/worker.go`, `hub-agent/internal/coa/handler.go`, `hub-agent/internal/ros/exec.go` |
| `backup.sh` is `pg_dump` and gzip. It does not copy `syntropy_os_wireguard_config`. | `deploy/compose/backup.sh` |
| API applies migrations on startup, then listens. | `cmd/api/main.go` `db.RunMigrations` |
| Sites are venues (`sites.org_id`). Routers are NAS rows (`routers.site_id`, `nas_identifier`, `wg_allowed_ip`). `router_access_points` is a bridged radio, not a RADIUS client. | `000001`, `000044` |
| `radacct` grows by session, not by interim row. Stock accounting updates the open row. `acctsync.foldStopped` copies stopped octets into `entitlements.bytes_closed` once. Privacy nulls MAC text after 90 days and does not delete the row. | `acctsync/sync.go`, `privacy/retention.go` `DefaultRetentionDays = 90` |
| Handshake sync runs every 10 seconds into `routers.last_handshake_at`. | `outbox/worker.go` `handshakeEvery: 10 * time.Second` |

### Disagreements this design follows the code on

| Claim | Code | What this design does |
| :--- | :--- | :--- |
| 2026-10-24 design: login requires `o.status = 'active'`. | Only `ListMemberships` does. `Login`, `Refresh`, and `SwitchOrg` do not. | Add the check. Do not document the current login as if it already enforced it. |
| 2026-10-24 schema starts at `000055_site_portal`. | Latest migration is `000055_outage_credit_overlap.up.sql`. | Subscription migration is `000056_platform_subscription`. AAA migrations from that design are renumbered from `000057` when they are written. The AAA behaviour is unchanged. |
| Research note: RADIUS pool `max = 32`, `read_clients = yes`. | Module file is `max = 24`, `read_clients = no`. README still says 32. | Keep 24 and `read_clients = no`, as the 2026-10-24 design already decided. |
| ADR 0009: FreeRADIUS `start = 10`, `max = 32`, and PgBouncer for the API. | OpenShip has no PgBouncer. Pools are 10 and 24. | Dedicated box stays direct to one primary. No PgBouncer in v1. |
| ADR 0008: `./deploy/vps/deploy.sh` with host WireGuard and Caddy on one Contabo box. | Production is OpenShip. `deploy.sh` is the wrong tool for `169.58.144.247`. | New compose file for a new host. Do not run `deploy.sh` against the shared VPS. Caddy is correct only on the dedicated host, because that host has no OpenShip edge. |
| `docker-compose.openship.yml` publishes RADIUS on all interfaces. | The ensure script and the 2026-10-18 outage describe loopback plus DNAT. | Treat the script as the shared host. The dedicated host publishes 1812/1813 with Docker and does not install the NAT unit. |
| ADR 0004: one catch-all secret plus `NAS-Identifier` is the multi-tenant design. | That is what `ShouldUsePlatformRADIUS` does. It is not isolation. | Keep the 2026-10-24 tier A / B / C rules. Do not invent a fourth tier. |

### Pain

A company cannot buy Syntropy. The only create paths are the CLI, platform-admin seed, and activation redeem, and seed passwords are illegal in production. The process that would take a card does not exist, and the process that would take a venue's card is the company's own Paystack. Mixing them would make Syntropy the merchant for guest vouchers, which ADR 0003 forbids, and would write Syntropy's revenue into `finance_journals`, which are the operator's books.

The shared VPS is the wrong place to add that. `wireguard-ensure` holds the host Docker socket because the OpenShip CLI cannot set `CapAdd`. RADIUS NAT is a host iptables rule that has already been lost on reboot. Those are properties of living beside other projects. A dedicated box can run WireGuard as a normal compose service, publish UDP with Docker, and keep the socket unmounted.

---

## Goals & Non-Goals

### Goals

1. One VPS, one compose project, reboot-safe Postgres, WireGuard keys, and RADIUS. Customer traffic never transits the host.
2. Organization remains the tenant. Isolation is `org_id` plus per-org secrets, not a database per company.
3. Public create yields `organizations.status = pending` until the email token is consumed, as the 2026-10-24 design specifies. Pending and abuse-`suspended` cannot log in, enroll, sell, or pass RADIUS.
4. A separate subscription state: `pending`, `trialing`, `active`, `past_due`, `suspended`. Platform fees settle to Syntropy's Paystack account.
5. New companies do not receive `SYNTROPY_RADIUS_SECRET`. Signup stays unmounted until tier A enrollment from the 2026-10-24 design is what `Bootstrap` and `EnrollEdge` put in a script.
6. One FreeRADIUS, dynamic clients for new per-org secrets, `radacct` retained and queried so interim updates do not dominate the database.
7. A backup that restores Postgres and the WireGuard public key together, with a check that the restored key matches `org_network_profiles.wg_hub_public_key`.

### Non-goals

- Kubernetes, a second Postgres primary, Patroni, or a database per company (ADR 0009).
- Publishing hub-agent or TCP 8090.
- Editing `openship.json`, `docker-compose.openship.yml`, or `ensure-wireguard.sh` in the pull requests for this design. Those files are the shared host.
- Changing Jengre, AURIX, DNS for the shared host, or running `deploy/vps/deploy.sh` against `169.58.144.247`.
- Redesigning site portal slugs, tier B external NAS, UniFi, Omada, or RadSec. Those remain the 2026-10-24 document.
- Making Syntropy the merchant for a guest voucher, wallet, or hotspot checkout.
- Paystack Billing invoices, Flutterwave, or Stripe as the platform cashier.
- A second WireGuard subnet, a second VPS, or per-tenant FreeRADIUS processes.
- Flipping `SYNTROPY_ALLOW_SIGNUP` in the same change as a migration.

---

## Proposed Design

### Planes

Guest internet stops at the venue NAS. The VPS sees HTTPS for the portal, RADIUS for access and accounting, and WireGuard for management.

```mermaid
flowchart LR
  phone[Guest phone]
  nas[Venue NAS]
  caddy[Caddy 80 and 443]
  web[web]
  api[api]
  worker[worker]
  pg[(Postgres primary)]
  fr[FreeRADIUS UDP 1812 and 1813]
  wg[WireGuard 10.0.0.1 UDP 51820]
  hub[hub-agent 8090 unpublished]

  phone -->|guest traffic stays at the venue| nas
  phone -->|HTTPS portal| caddy
  caddy --> web
  caddy -->|/v1| api
  api --> pg
  worker --> pg
  nas -->|Auth and Acct, public UDP, legacy and tier B| fr
  nas -->|Tier A Auth and Acct from 10.0.0.x| wg
  wg -->|DNAT destination only, source kept| fr
  fr --> pg
  api -->|HTTP on the compose network| hub
  worker -->|CoA request| hub
  hub -->|UDP 3799 then 1700, and RouterOS API| wg
  wg --> nas
```

| Plane | Carries | Who may talk | Not published |
| :--- | :--- | :--- | :--- |
| Guest data | Phone to internet | Venue NAS only | No route, no NAT, no `AllowedIPs` for guest prefixes |
| Portal | Splash, pay, voucher, admin | Internet → Caddy → `web:3000` or `api:8080` | api, web, and worker have no host ports |
| AAA | Access and Accounting | Internet → FreeRADIUS UDP 1812/1813. Tier A from `10.0.0.0/24` after the 2026-10-24 tunnel DNAT | No TCP 1812. No RadSec 2083 |
| Management | WireGuard, CoA, RouterOS | Internet → UDP 51820. api and worker → `http://wireguard:8090` with `X-Hub-Token` | TCP 8090, Postgres 5432, Docker socket |
| Platform money | Company pays Syntropy | Browser → Caddy → api → Paystack, using the platform secret | Tenant `paystack_credentials` are not read |
| Venue money | Guest pays the company | Existing BYOK path only | Platform secret is not read |

### VPS

#### Processes, networks, ports, volumes

New file `deploy/compose/docker-compose.saas.yml`. It does not replace `docker-compose.openship.yml`. Network name `syntropy`. No `network_mode: host`. No Docker socket. No `privileged: true`.

| Service | Image or build | Host ports | Talks to | Volume |
| :--- | :--- | :--- | :--- | :--- |
| `caddy` | the Caddy service already in `docker-compose.yml`, same `deploy/compose/Caddyfile` | `80/tcp`, `443/tcp`, `443/udp` (HTTP/3, already in that compose) | `web:3000`, `api:8080` | `caddy_data`, `caddy_config` |
| `web` | `apps/web` | none | `api:8080` via `SYNTROPY_API_PROXY_TARGET` | none |
| `api` | `services/api`, command `/app/api` | none. Listens `:8080` on the compose network | `postgres:5432`, `http://wireguard:8090` | none |
| `worker` | same image, command `/app/worker` | none. Health stays `127.0.0.1:8081` inside the container | same as api | none |
| `postgres` | `postgres:16-alpine` | none | nobody initiates | `syntropy_pg` |
| `postgres-roles` | one-shot, same role script as today | none | postgres | none |
| `radius` | `deploy/radius`, image `freeradius/freeradius-server:3.2.8` | `1812/udp`, `1813/udp` on `0.0.0.0` | `postgres:5432` as `syntropy_radius` | none |
| `wireguard` | `lscr.io/linuxserver/wireguard`, `cap_add: [NET_ADMIN]`, device `/dev/net/tun` | `51820/udp` only | peers, and DNAT of tunnel RADIUS to `radius` | `syntropy_os_wireguard_config` |
| `hub-agent` | `services/hub-agent`, `network_mode: service:wireguard`, `cap_add: [NET_ADMIN]` | none. Shares the WireGuard netns, listens `0.0.0.0:8090` **inside that netns** | `wg0` | `syntropy_os_hub_agent_data` |

`network_mode: service:wireguard` is the compose form of what `ensure-wireguard.sh` does with `--network container:syntropy-os-wireguard`. Hub-agent cannot publish a host port in that mode. A review check on the rendered compose fails if `8090`, `5432`, or `8080` appears as a host binding.

Caddy is the edge because this host has no OpenShip proxy. The checked-in `Caddyfile` already sends `/v1/*`, `/healthz`, `/readyz`, `/bootstrap/*`, `/network-config/*`, `/hotspot/*`, and `/openapi.*` to `api:8080`, and everything else to `web:3000`. That is the same split Next uses on the OpenShip host. Do not put a second proxy beside Caddy.

Postgres command, so the image default is not an accident:

```text
postgres
  -c max_connections=100
  -c shared_buffers=1GB
  -c log_min_duration_statement=500
```

Container memory limit 3 GiB, `shm_size` 1 GiB. Sizing assumption for v1, not a SKU found in the tree: 4 vCPU, 8 GiB RAM, 160 GB SSD. One api and one worker. A second api replica is forbidden until the connection budget below is rewritten.

Host firewall, `deploy/saas/ufw-syntropy.sh`, allow only `22/tcp`, `80/tcp`, `443/tcp`, `443/udp`, `51820/udp`, `1812/udp`, `1813/udp`. Default deny incoming. The script is idempotent and does not run on the shared host.

#### Who must not talk

- No container mounts `/var/run/docker.sock`. The socket exists on the OpenShip host only because CLI 0.8.0 cannot set `CapAdd`. Compose on this box can. `wireguard-ensure` is not a service here.
- `syntropy_radius` is not granted payment tables, `org_subscriptions`, or `platform_invoices`. It keeps the grants in `deploy/compose/pg-sync-roles.sh`: `SELECT` on `nas`, `radcheck`, `radreply`, group tables; `INSERT`/`UPDATE` on `radacct` and `radpostauth`.
- The platform Paystack secret is an environment variable on api and worker. It is not written to `paystack_credentials` and not passed to FreeRADIUS.
- Guest CIDRs (`10.10.0.0/24` in the default `.rsc`, or any other venue LAN) are not routes on the host and not `AllowedIPs` on hub peers.

#### Reboot

| Thing | Survives because |
| :--- | :--- |
| Postgres data | Volume `syntropy_pg`, `restart: unless-stopped` |
| WireGuard private key | Volume `syntropy_os_wireguard_config` (`/config/server/privatekey-server`, `publickey-server`). The linuxserver image writes these on first start and reuses the volume |
| Hub address `10.0.0.1/24` and route `10.0.0.0/24 dev wg0` | Must be in the persisted `wg0.conf` `Address` and `PostUp`. `ensure-wireguard.sh` already sed-patches this after the 2026-10-06 and 2026-10-18 blackholes. The dedicated box runs the same patch from `deploy/saas/wireguard-postup.sh` as the container's entry wrapper. It does not use the Docker socket. A boot without the patch brings the interface up as `10.0.0.1/32` with no subnet route: handshakes work, CoA and RouterOS dials die |
| Hub peers | `wghost.ApplyPeer` calls `wg set` and then `persistWG`. Desired state is also `wg_peers`. The worker calls `ReconcileHubPeers` on its existing interval |
| RADIUS UDP | Docker publishes `1812/udp` and `1813/udp`. The daemon restores published ports when the container restarts. There is no `syntropy-radius-publish.service` and no `route_localnet` on this host. Copying the OpenShip NAT would reintroduce the 2026-10-18 outage |
| TLS certificates | `caddy_data` |
| Hub-agent peer file | `syntropy_os_hub_agent_data` (`SYNTROPY_PEERS_PERSIST_PATH`) |

Host prerequisite, not a container: `wireguard` kernel module loaded at boot (`modprobe` from a systemd unit on the host). Unknown whether a given Ubuntu image has it built in. The OpenShip script loads it by a privileged container on the Docker socket. This box does not.

#### Deploy and update

Auto-deploy stays off. The operator, on the new host only:

```text
cd /opt/syntropy
git fetch origin
git checkout <sha on adejo88/Syntropy main>
docker compose -f deploy/compose/docker-compose.saas.yml up -d --build
```

`cmd/api/main.go` runs `db.RunMigrations` before it listens. The worker `depends_on` api with `condition: service_healthy`, and `/healthz` is served only after migrations return. Take the backup in the next section before `up`. Rollback is the previous git sha plus a restore of that backup if a migration has already committed. `Down` migrations are not the production rollback. Secrets live in `/opt/syntropy/deploy/compose/.env` mode `0600`, or a systemd `EnvironmentFile` of the same mode. They are not in git and not in `openship.json`.

`deploy/vps/deploy.sh` remains the old single-host installer. Its usage example mentions `root@169.58.144.247`. Do not run it against that address. Do not point it at the new host either until its Caddy-and-host-WireGuard path is replaced by the compose above. The compose file is the installer for this design.

Cutover of the live company off Salanium is not a step in these pull requests. Today's `.rsc` stores the WireGuard endpoint as the hostname from `hostOnly(SYNTROPY_WG_HUB_ENDPOINT)` (`syntropy.com.ng:51820`), so a DNS change can move the tunnel. `enrollNetContext` resolves `radius_host` to an IPv4 because RouterOS `/radius add` rejects hostnames (comment dated 2026-10-04). That IP is baked into the script. A DNS change does not move RADIUS until tier A points `address` at `10.0.0.1`. Moving the live router is a re-bootstrap after the new box is proven, and it is not done by editing the shared host.

### Tenancy

```mermaid
flowchart TB
  org[organizations one company]
  sub[org_subscriptions platform fee]
  site[sites one venue]
  router[routers one managed NAS]
  radio[router_access_points bridged radio]
  nasrow[nas RADIUS client]
  ent[entitlements the login]
  org --> sub
  org --> site
  site --> router
  site --> nasrow
  router --> radio
  router --> nasrow
  site --> ent
```

A site is the venue: one portal, one price list, one voucher scope, once the 2026-10-24 site-slug work lands. A router is a NAS Syntropy enrolls. A bridged radio is not a NAS. An external AP, later, is a `nas` row with no `routers` row, as that design says. This document does not change that model.

Isolation is the row's `org_id` and a secret sealed for that org. There is one database `syntropy`, one schema `public`. Roles stay `syntropy_app`, `syntropy_migrate`, `syntropy_radius`, and the superuser.

#### Signup

The state machine for the company is the one in the 2026-10-24 design. This document does not replace it.

```mermaid
stateDiagram-v2
  [*] --> OrgPending: public CreateOrganization
  OrgPending --> OrgActive: consume email token
  OrgPending --> OrgDeleted: sweeper, 7 days, no routers, no payments
  [*] --> OrgActive: provision-admin, Seed, or activation Redeem
  OrgActive --> OrgSuspended: abuse suspend
  OrgSuspended --> OrgActive: platform admin only
```

`CreateOrganization` gains the mode argument from that design (`public`, `operator`, `activation`, `member`). Public mode inserts `organizations.status = 'pending'` and does not return the email token in JSON. Operator and activation modes insert `active` and do not send mail, because a pending row cannot log in and those callers are how a locked host gets its first owner. `SYNTROPY_ALLOW_SIGNUP` off means the public route is not registered (`main.go`), not that it returns 403.

The same transaction inserts `org_subscriptions` (below). Public mode inserts subscription `pending`. Operator mode inserts subscription `active` with `billing_source = 'operator'` so the operator's own company is not stuck behind a Paystack checkout. Activation mode does the same: the code is the proof of a human, and billing is still `operator` until a later product decision says invite codes should pay. That choice is called out under Open Questions. It is not a silent charge.

Email proof stays the 2026-10-24 token: 32 bytes, base64 RawURL, SHA-256 in `org_email_verifications.token_hash`, 24 hours, single use, platform SMTP, not the tenant's Termii keys. Consuming it sets `organizations.status = 'active'`, `users.email_verified_at`, and moves the subscription from `pending` to `trialing` with `trial_ends_at = now() + trial`.

`pending` is not in the check constraint today. The signup migration adds it. The subscription migration does not, so a schema-only deploy cannot create a status the old binary cannot read.

#### What pending and suspended companies cannot do

Two columns. They are not aliases.

| Column | Values that block | Login | Enroll, bootstrap, sell | RADIUS |
| :--- | :--- | :--- | :--- | :--- |
| `organizations.status` | `pending`, `suspended`, `deleted` | No new session. `Refresh` fails. Access tokens die within 15 minutes, and member routes check on each request so the window is one query, not 15 minutes | 403 `ORG_NOT_ACTIVE` | Reject. No new `radcheck`. Suspend deletes `radcheck` and `radreply` for that org and enqueues CoA, as the 2026-10-24 suspend does |
| `org_subscriptions.status` | see the next section | Owner may log in | Depends on the subscription state | Depends on the subscription state |

Abuse suspend is `organizations.status = 'suspended'`. It wins over a paid subscription. Non-payment is `org_subscriptions.status = 'suspended'`. The owner can still open billing. They cannot enroll or sell. Using one column for both would either lock the owner out of the payment page or let an abuse case keep a 15-minute token and a working RADIUS password.

Paths that must filter `org_id`, and that must also refuse a non-active org. The `org_id` indexes that already exist are listed. A handler that loads by primary key still has to check the org on the row. A missing `org_id` predicate is a cross-tenant read, not a performance issue.

| Path | Function | Filter |
| :--- | :--- | :--- |
| `POST /v1/auth/login` | `auth.Service.Login` | Join `organizations` and require `status = 'active'`. Today it does not |
| `POST /v1/auth/refresh` | `auth.Service.Refresh` | Same, on the refresh token's `org_id` |
| `POST /v1/auth/switch-org` | `auth.Service.SwitchOrg` | Same. `ListMemberships` already hides non-active orgs |
| Member routes | new middleware after `Authenticate` | `SELECT status FROM organizations WHERE id = $org`. 403 `ORG_NOT_ACTIVE` unless `active`. Billing routes are the exception only when the **subscription** is the thing that is suspended, not the org |
| `CreateRouter`, `Bootstrap`, `EnrollEdge` | `fleet/service.go`, `fleet/enroll.go` | `org_id` on the router, and org `active`, and subscription allows enroll |
| Package create, payment intent, voucher redeem | `packages.Service.Create`, `payments.Service.CreateIntent`, `agents.Service.RedeemVoucher` | Existing `org_id` predicates stay. Add org `active` and subscription allows sell. Redeem is a guest path: it checks the org that owns the slug, not the caller's JWT |
| Portal and captive | `ResolvePortal` when the 2026-10-24 resolver exists. Until then `ResolveRouterBySlug` and `customeraccounts` router lookup | Org `active`. `customeraccounts/service.go` already has this on one lookup. Portal handlers do not |
| RADIUS | `syntropy_site_authorize` from the 2026-10-24 design, plus the subscription predicate in this document | The function is `SECURITY DEFINER`. `syntropy_radius` does not get `SELECT` on `organizations` |

Indexes already on the hot predicates: `organizations` primary key, `idx_org_members_user`, `idx_org_members_org`, `idx_sites_org`, `idx_routers_org`, `idx_routers_site`, `idx_routers_status`, `idx_packages_org_active`, `idx_payment_intents_org_status`, `idx_entitlements_org_status`, `idx_vouchers_org_status`, `idx_entitlements_radius_username` on `(org_id, radius_username)`. The username-only join in `acctsync` and in `syntropy_site_authorize` does not match that index's leading column. `000056` adds `entitlements (radius_username) WHERE radius_username IS NOT NULL`.

### Company subscription

Syntropy sells one thing: use of this platform. The cashier is Paystack Subscriptions on a merchant account Syntropy owns. The plan is created with `POST /plan`. The first charge is `POST /transaction/initialize` with that `plan` code, which is the documented way Paystack creates the subscription and emits `charge.success` and `subscription.create`. Later cycles emit `invoice.create` about three days before the charge, then `charge.success` or `invoice.payment_failed`, then `invoice.update`. Cancel emits `subscription.not_renew` and, on the next date, `subscription.disable`. Amounts in those events are kobo. The webhook URL configured on **this** Paystack account is `https://api.syntropy.com.ng/v1/webhooks/platform/paystack`.

That is not `POST /v1/webhooks/paystack/{pathToken}`. The tenant route loads `paystack_credentials` and calls `DecryptPaystackSecret` (`webhooks/handler.go`). The platform route must not call that function. A test locks the ban. HMAC-SHA512 uses `SYNTROPY_PLATFORM_PAYSTACK_SECRET_KEY` and the same `paystack.VerifyHMAC` the tenant path uses. The header is `x-paystack-signature`. There is no IP allowlist in the tree today. HMAC is the control. An allowlist can be added later. It is not a substitute for the signature.

Why this and not the alternatives is under Alternatives. Short version: Nigerian hotspot operators pay in NGN with cards and bank channels Paystack already clears. The codebase already speaks Paystack. The subscription product owns the schedule and the dunning events. A hand-rolled `authorization_code` charger would be a second state machine, and the customer-account research already says not to mix that API with Paystack's subscription events. Paystack Billing, meaning payment requests and invoices, does not run the renewal. The tenant BYOK keys stay exactly where they are, settling to the company.

```mermaid
sequenceDiagram
  participant Owner
  participant Web
  participant API
  participant PG as Postgres
  participant PS as Paystack platform account

  Owner->>Web: register company
  Web->>API: POST /v1/onboarding/organizations
  API->>PG: org pending, subscription pending, email token hash
  API-->>Owner: mail with link, no token in JSON
  Owner->>API: POST /v1/onboarding/verify
  API->>PG: org active, subscription trialing
  Owner->>API: POST /v1/platform/billing/checkout
  API->>PS: transaction initialize with plan code
  PS-->>Owner: Paystack checkout
  PS->>API: POST /v1/webhooks/platform/paystack
  API->>PG: charge.success amount matches plan, subscription active
```

#### States

`trial_days` default 14 (`SYNTROPY_PLATFORM_TRIAL_DAYS`). `past_due_days` default 7 (`SYNTROPY_PLATFORM_PAST_DUE_DAYS`). Both are integers in config, not prices. Paystack has no trial field that skips the first charge. A transaction with a plan charges immediately. The trial is therefore Syntropy's clock, with no Paystack customer yet. Checkout is what creates the Paystack subscription, and it ends the trial early if the owner pays before `trial_ends_at`.

| Status | How it is entered | Login | Enroll and new routers | Sell (package, intent, redeem) | RADIUS |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pending` | Public create, before the email token is consumed | No, because the org is also `pending` | No | No | No |
| `trialing` | Email verified, `trial_ends_at` in the future, or operator extends it | Yes | Yes, inside the plan caps (v1: 1 site, 2 routers) | Yes, inside the caps | Yes |
| `active` | `subscription.create` after `charge.success` for the plan amount, or `billing_source = operator` | Yes | Yes, inside the caps | Yes | Yes |
| `past_due` | `invoice.payment_failed`, or trial ended with no subscription code. `past_due_until = now() + past_due_days` | Yes, billing banner | No new router and no new site | Yes, so a failed renewal does not stop a venue the same minute | Yes, until `past_due_until` |
| `suspended` | `past_due_until` passed, or `subscription.disable` without a replacement charge | Yes, **billing routes only** | No | No | No. Same transaction deletes `radcheck` and `radreply` for the org's `radius_username`s and enqueues `coa_disconnect` |

`organizations.status = suspended` is stricter than the last row: no login at all, including billing.

Plan caps are columns on `platform_plans` (`max_sites`, `max_routers`). v1 ships one plan, code `syntropy-monthly`, interval `monthly`. `amount_kobo` is not inserted by the migration. If `SYNTROPY_PLATFORM_PLAN_AMOUNT_KOBO` is set and no plan row exists, the API calls Paystack `POST /plan` once and stores `paystack_plan_code` and `amount_kobo`. If the env is unset, checkout returns 503 `PLAN_NOT_CONFIGURED`. Trial still runs. The first paying company cannot check out until the amount is set. Changing the amount later does not pass `update_existing_subscription`. Existing subscribers keep the Paystack plan they bought. A price change is a new plan row and an explicit migrate, not a silent edit.

Money columns are `bigint` kobo. Currency is `NGN` only. A `charge.success` whose `data.amount` is not the plan's `amount_kobo` is stored and does not move the state. No `float`, no naira string.

The webhook handler (`platformbilling.Handler`) accepts only `charge.success`, `subscription.create`, `subscription.disable`, `subscription.not_renew`, `invoice.create`, `invoice.update`, `invoice.payment_failed`. Anything else is 200 and ignored, so Paystack stops retrying, and an audit row records the event name. Idempotency is a unique `provider_event_key` (Paystack event id when present, otherwise SHA-256 of the raw body). The body is not logged. `authorization.authorization_code` is not stored. Syntropy does not run merchant-initiated charges against this card. Paystack's plan does. Storing the code would make a second charger possible and would put a charge credential next to venue secrets.

`subscription.not_renew` sets `cancel_at_period_end` and leaves status `active` until `subscription.disable` or the period end the event names. Disable without a newer successful charge moves to `suspended` and cuts RADIUS as in the table.

The worker sweep sits next to the existing minute loop in `outbox/worker.go`. It does not get its own process. It moves `trialing` to `past_due` when `trial_ends_at` has passed and `paystack_subscription_code` is null, and moves `past_due` to `suspended` when `past_due_until` has passed. Both transitions are conditional updates (`UPDATE ... WHERE status = $expected`) so two workers cannot double-cut.

Operator companies (`billing_source = operator`) are skipped by the sweep. They do not expire.

#### What is deliberately not shared with venue payments

| | Platform subscription | Venue guest payment |
| :--- | :--- | :--- |
| Merchant | Syntropy's Paystack account | The company's keys in `paystack_credentials` |
| Secret | `SYNTROPY_PLATFORM_PAYSTACK_SECRET_KEY` in the env file | KMS envelope, `kms.PurposePaystack`, AAD bound to `org_id` |
| Webhook | `/v1/webhooks/platform/paystack` | `/v1/webhooks/paystack/{pathToken}` and `/v1/webhooks/{provider}/{pathToken}` |
| Tables | `org_subscriptions`, `platform_invoices`, `platform_webhook_events` | `payment_intents`, `payments`, `webhook_events`, `finance_journals` |
| Effect of a paid event | Subscription status | Entitlement and `radcheck` via the outbox |
| Refund of a guest | Not this path | `cutCoveredRefundAccess` in `payments/adjustments.go` |

A platform refund, if Paystack sends `refund.processed` for a subscription charge, is recorded on `platform_invoices` only. It does not call `AcceptAdjustment` and it does not delete a guest entitlement. If the refund is the subscription itself, the state moves to `suspended` by the disable or by an explicit operator action, not by the venue refund code.

### WireGuard

One hub. Subnet `10.0.0.0/24`. Hub address `10.0.0.1`. Listen UDP 51820. `SYNTROPY_WG_SUBNET` and `SYNTROPY_WG_HUB_ENDPOINT` stay the config the API already reads. `allocatePeerIPTx` in `fleet/service.go` hands out octets 2 through 254, stored on `wg_peers.allowed_ip` and `routers.wg_allowed_ip`. `ValidPeerOctet` rejects 0, 1, and 255. The loop tries 253 times and then returns `WG peer IP pool exhausted`. That is the peer limit of this `/24`: 253 routers on this VPS. v1 does not allocate a second subnet. Enrollment fails with that error rather than widening `AllowedIPs`.

`HubClient.UpsertPeer` sends `allowed_ip` to `PUT /internal/v1/peers`. `wghost.ApplyPeer` runs `wg set ... allowed-ips <ip>/32` and `ip route replace <ip>/32 dev wg0`. The router's script does the other half: `allowed-address` is `deriveMgmtSubnet` (the `10.0.0.0/24`), and the only route via `wg-syntropy` is that subnet (`rsc.go`). Guest traffic keeps the venue default route.

`ALLOWEDIPS=0.0.0.0/0` on the linuxserver container is verified in `ensure-wireguard.sh` (and in `docker-compose.openship-wireguard.yml`) next to `PEERS=0`. LinuxServer uses `ALLOWEDIPS` as the template for generated peer slots. `PEERS=0` generates no slots. It is not the `AllowedIPs` of peers the API enrolls. The dedicated compose keeps `PEERS=0` so the image does not invent peers, and it still sets `ALLOWEDIPS=0.0.0.0/0` only because that is the image's unused-slot template. A comment in the compose file says so. `ApplyPeer` gains a reject: the allowed IP must be inside `10.0.0.0/24` and must be a `/32`. A `/0` or a venue LAN never reaches `wg set`.

The container runs `ip_forward=1` because the linuxserver image and the current ensure script set it, and because `ip route replace` for the peer `/32` needs forwarding inside the namespace. That is not a default route and not a MASQUERADE. The postup script installs `FORWARD` policy DROP, then ACCEPT for `10.0.0.0/24` to the compose interface and back. A mistaken peer allow-list then fails closed. Cryptokey routing is the primary control. The filter is the backstop.

CoA and the RouterOS API ride the tunnel. The worker posts to hub-agent. Hub-agent sends CoA to the peer at UDP 3799 and falls back to 1700 (`coa/handler.go`). RouterOS API (8728/8729) is not published on the host. Tier A auth and accounting, when the 2026-10-24 forwarding lands, are DNAT of UDP 1812/1813 destined to `10.0.0.1` onto the `radius` container, with no SNAT, so `Packet-Src-IP-Address` stays `10.0.0.x`. This document does not change that forwarding design. The dedicated compose is where the rules live, in `wireguard-postup.sh`, not in `ensure-wireguard.sh`.

Handshake monitoring already runs every 10 seconds (`SyncHandshakes`). ADR 0007's target is detection under 2 minutes. `deploy/saas/check-handshake.sh` is a systemd timer, every minute, that exits non-zero when a non-disabled router with a `wg_allowed_ip` has `last_handshake_at` null or older than 2 minutes. It logs `wg_handshake_stale` with `router_id` and `org_id`. There is no Prometheus in `internal/metrics`. This design does not add one. Journald is the channel, same posture as the 2026-10-24 observability section.

Keys. The hub private key is only on `syntropy_os_wireguard_config`. Router private keys are not stored. The comment in `rsc.go` is right: a re-export without the private key would orphan the tunnel. `wg_peers.public_key` can be reapplied by `ReconcileHubPeers` only if the hub private key is the one those routers have in `endpoint` and `public-key`. Losing the volume means re-bootstrap, not a rebuild from Postgres. Backup is the next section's job.

`org_network_profiles.wg_hub_private_key_ref` is a reference column from `000012`. It is not the key. Do not start writing the private key into that column.

### FreeRADIUS

One daemon. Image and module file stay. Pool stays:

```text
start = 5
min = 5
max = 24
spare = 3
```

`read_clients` stays `no`. The static client `syntropy-cgnat` (`0.0.0.0/0`, secret `@RADIUS_SECRET@`, `require_message_authenticator = yes`, `limit_proxy_state = yes`) stays until the 2026-10-24 retirement PR. New companies do not receive that secret. `ShouldUsePlatformRADIUS` is removed from enroll and bootstrap secret selection by that design's tier A change, not by a parallel change here. Until that code is in the binary, `SYNTROPY_ALLOW_SIGNUP` stays off. The API boot check from that design stands: refuse the flag when `Bootstrap` would still copy `s.radiusSecret` into the script.

Per-org secrets. `organizations.radius_secret_*` is the sealed copy (`PurposeRadiusSecret`). FreeRADIUS cannot decrypt KMS, so the string it checks is `nas.secret` in plaintext. That is already true for the platform secret. Tier A writes the org secret onto the `nas` row whose `nasname` is `host(wg_allowed_ip)`, as the 2026-10-24 design specifies. The sealed row remains the source. The plaintext row is the transport copy, readable by `syntropy_radius` and by no other new grant. It is not returned by any GET. Rotation still waits for a FreeRADIUS restart while `lifetime = 0`, which that design already accepted. This document does not set `lifetime = 300`.

`NAS-Identifier` is not client authentication. It stays an authorization check inside `syntropy_site_authorize`. A new company is a new source address and a new secret, or it is not enrolled.

Dynamic clients do not need a restart to learn a peer. The virtual server and the `10.0.0.0/24` network stanza are specified in the 2026-10-24 design, including the refusal of `testing123` and the refusal of a dynamic `0.0.0.0/0` beside the static catch-all. Stock FreeRADIUS 3.2.8 adds at most one new client per second. After a restart the fleet relearns at that rate. That is not a reason to raise the SQL pool.

#### Auth versus accounting

Auth is not the capacity problem. The 2026-10-24 sizing still holds: tens of logins per minute per busy venue, not thousands of Access-Requests per second, on one process. Each accept reads `radcheck` and `radreply_auth` and, once the policy exists, calls one SQL function. Those queries are short. Pool 24 is enough if they stay under a few tens of milliseconds. `log_min_duration_statement = 500` is how we notice if they do not.

Accounting is the capacity problem. Interim is 60 seconds (`Acct-Interim-Interval` in `radiuswriter/attrs.go`, and `radius-interim-update=1m` in `rsc.go`). FreeRADIUS updates the open `radacct` row. It does not insert a row per interim. Write rate is about one update per open session per minute. At 500 concurrent sessions that is about 8 updates per second. At 2,000 sessions, about 33 per second. Both fit in pool 24 if the update is a primary-key write. 500 concurrent sessions is a planning number for the first year of this VPS. It is not a measurement of the live database. This writing did not query production `radacct`.

The columns an interim updates (`acctupdatetime`, octet counters, `acctsessiontime`) are not in `idx_radacct_session_active` (`username, acctstoptime` WHERE `acctstoptime IS NULL`). Postgres can HOT-update those rows. Do not add an index on `acctupdatetime`. It would turn every interim into a cold update and is how the table starts to dominate.

#### Retention and the queries that must stay indexed

The commercial counter is `entitlements.bytes_closed` plus open octets (`acctsync.Sync`). A dispute window does not need every interim forever, because the interim is not a row. It needs the stopped session until the fold has happened and the operator's refund window has passed.

| Query | Index |
| :--- | :--- |
| Open session by username (`simul`, quota, `refreshOpenUsage`) | `idx_radacct_session_active` |
| Open by `acctuniqueid` | `radacct_active_session_idx` |
| Fold stopped rows (`usage_folded_at IS NULL`) | `idx_radacct_unfolded` |
| Authorize and fold join on `entitlements.radius_username` | new `idx_entitlements_radius_username_lookup` in `000056` |
| Delete retained detail | new `idx_radacct_retain` on `(acctstoptime) WHERE usage_folded_at IS NOT NULL` |

Retention job, in the worker, not in FreeRADIUS. Once a day, batches of 5,000:

```sql
DELETE FROM radacct
 WHERE radacctid IN (
   SELECT radacctid FROM radacct
    WHERE usage_folded_at IS NOT NULL
      AND acctstoptime < now() - interval '90 days'
    ORDER BY radacctid
    LIMIT 5000
 );
```

90 days matches `privacy.DefaultRetentionDays`, which already nulls `callingstationid` on that horizon and leaves the row. The delete runs only after the fold, so `bytes_closed` has the octets. Open rows are never deleted. `CloseStale` (4 minutes) and `PurgeGhosts` stay as they are. A session that never stops is a ghost, not a retention row.

`radpostauth` stays a support trail without the password (`patch-sql-queries.sh` and migration `000036`). It is not the billing source and not the client-seen source. The 2026-10-24 design's `radius_client_seen` table is still how CoA learns that a router has used the org secret. This document does not replace it.

Subscription predicate, added inside `syntropy_site_authorize` when that function is created. It is not a second policy file and it does not ship as an `unlang` reject before the 2026-10-24 shadow image:

```sql
-- v_org is the org id the function already resolved for this NAS.
AND EXISTS (
    SELECT 1
      FROM org_subscriptions sub
     WHERE sub.org_id = v_org
       AND (
            sub.billing_source = 'operator'
         OR sub.status = 'active'
         OR (sub.status = 'trialing' AND sub.trial_ends_at > now())
         OR (sub.status = 'past_due' AND sub.past_due_until > now())
       )
)
```

Until that function is enforcing, the API suspend path is the RADIUS backstop: deleting `radcheck` means the next Access-Request fails even with the platform secret. That is weaker than the predicate, and it is why the predicate is on the list of things that must be true before the first paying company. A stolen platform secret can still forge `NAS-Identifier` while `syntropy-cgnat` exists. The 2026-10-24 rollout bounds that. Signup does not widen it.

### Postgres

One primary. Container `postgres`, database `syntropy`, image `postgres:16-alpine`. No replica in v1. ADR 0009's standby is a later host, not a second writer on this one. The API, the worker, and FreeRADIUS all use this primary. FreeRADIUS does not point at PgBouncer. The OpenShip stack does not run PgBouncer either. The `max = 32` and "pgbouncer (40)" comment in `mods-available/sql` describes `docker-compose.yml` and the HA overlay, not this box and not the live OpenShip project.

| Client | Connections | Where set |
| :--- | :--- | :--- |
| api | 10 | `platform/db/db.go` `cfg.MaxConns = 10` |
| worker | 10 | same `Connect` |
| FreeRADIUS | 24 | `mods-available/sql` `max = 24` |
| Migrations, backup, superuser | 5 reserved | `max_connections = 100` leaves them |
| Ad-hoc `psql` | 10 reserved | not a service |
| **Sum of services** | **44** | under 100, with the reserve |

Do not raise the RADIUS pool to the README's 32. Do not add a second api container. `postgres-roles` is a one-shot and exits. It is not in the steady budget.

Statements that need the indexes above, plus the ones that already have them:

- Member login and refresh: `idx_org_members_user`, organizations primary key.
- Subscription sweep: `idx_org_subscriptions_due` on `(status, trial_ends_at)` and `(status, past_due_until)` as partial indexes where those timestamps are not null. The sweep's `UPDATE ... WHERE status = 'trialing' AND trial_ends_at < now()` must not seq-scan once the table is every company.
- Webhook idempotency: unique `platform_webhook_events.provider_event_key`.
- `nas.nasname` unique is the 2026-10-24 migration, not this one. Do not add it here. The current table has `idx_nas_shortname` only.
- `radacct` interim update by `acctuniqueid`: the unique index is the access path. Leave it.

#### Backup, restore, and the key check

`deploy/compose/backup.sh` stays the script for `docker-compose.yml`. It does not learn OpenShip paths and it does not learn this host. New script `deploy/saas/backup.sh`:

1. `pg_dump -Fc -U postgres -d syntropy` to a temp file. Refuse to publish an empty or unreadable archive. The existing script's rule stands: a failed dump must not replace the last good file.
2. `tar` the volume `syntropy_os_wireguard_config` in the same minute. The archive contains `server/publickey-server` and `server/privatekey-server`. Mode `0600`. The private key is the backup. It is not copied into the database.
3. Write a sidecar `publickey-server.sha256` next to both files.
4. Optional `BACKUP_UPLOAD_COMMAND`, same contract as `backup.sh`: one argument, the finished path, no shell.
5. Delete local files older than 14 days only after the upload command returns success, if a command is set. If it is not set, keep the local files and log that the copy is not off-box.

Restore is a scratch volume, not the live data directory, until the check passes.

```text
pg_restore --data-only is not enough
create a new volume, restore the custom dump into an empty syntropy database
untar the wireguard archive onto a new volume
public_from_volume=$(cat publickey-server)
public_from_db=$(psql -Atc "SELECT DISTINCT wg_hub_public_key FROM org_network_profiles WHERE wg_hub_public_key IS NOT NULL")
```

The check fails unless every non-null `wg_hub_public_key` equals `public_from_volume`. Routers were given that string. A restored database pointed at a fresh linuxserver volume will generate a new key, handshakes will fail, and `ReconcileHubPeers` will install the old public keys on a hub the routers do not trust. Do not start `api` in that state. The fix is to mount the restored key volume, not to generate a new one.

Run the check on a schedule once a month against a scratch database on this same host, then drop the scratch database. A backup that has never been restored is not a backup. The monthly job must not use the live `syntropy_pg` volume as its target.

`org_network_profiles` can contain a placeholder. `usableHubPublicKey` in the fleet code ignores `LAB_HUB_PUBLIC_KEY` and `HUB_PUBLIC_KEY_CONFIGURE_ME`. The check uses the same ignore list. An empty table is a failure on a box that has enrolled a router, and a pass on a brand-new box that has not. The script takes a flag `--require-key` which the monthly timer sets once the first router exists.

### Before the first paying company

All of these are true. None of them is implied by merging a migration.

1. The process is the dedicated compose on a host that is not `169.58.144.247`. Jengre and AURIX are untouched.
2. A reboot test: Postgres comes back, `wg show` has `10.0.0.1/24` and the peer `/32`s, public UDP 1812 answers without `syntropy-radius-publish.service`, hub-agent is not on a host port, the Docker socket is not mounted.
3. A restore drill: the WireGuard public key in the restored volume matches `org_network_profiles.wg_hub_public_key`.
4. Tier A from the 2026-10-24 design is what a new `.rsc` contains. A test renders a script and asserts it does not contain `SYNTROPY_RADIUS_SECRET`. The boot refusal of `SYNTROPY_ALLOW_SIGNUP` is in the binary.
5. `syntropy_site_authorize` is enforcing, and the subscription predicate above is in that function. The shadow log is clean for the live site.
6. Email verification works against a mailbox the operator controls. The token is not in the create JSON.
7. `SYNTROPY_PLATFORM_PLAN_AMOUNT_KOBO` is set. A test charge on the **platform** Paystack account, in test mode first, moves one subscription to `active`. The tenant webhook handler is not on the stack trace.
8. `Login`, `Refresh`, `SwitchOrg`, and the member middleware reject `pending` and `suspended` orgs. A subscription in `suspended` can open billing and cannot redeem a voucher.
9. Existing companies were backfilled to `billing_source = operator`, `status = active`, so the live venue does not go dark when the gate turns on.
10. `SYNTROPY_ALLOW_SIGNUP` is still off in the environment. Turning it on is a config change after this list, in its own step, not in the schema pull request.

### Explicitly later

- RadSec on TCP 2083, including RouterOS's forced shared secret `radsec`. Not published until the 2026-10-24 RadSec PR.
- A second VPS, a Postgres standby, or a second FreeRADIUS process reading the same primary. Not a second writer.
- Per-tenant RADIUS processes, per-tenant databases, and a second WireGuard `/24`.
- Tier B external NAS, UniFi `AUTHORIZE_GUEST_ACCESS`, Omada controller-API authorize, Huawei's binary portal.
- Retiring `client syntropy-cgnat`. That is the 2026-10-24 PR 11, after every live router sources auth from `10.0.0.x`. Signup may open before that PR, with the residual risk that design already names: a stolen old export still works until the catch-all is gone. New companies still must not receive the secret.
- Cutting the live router over from Salanium. DNS and re-bootstrap, after this box has passed the reboot and restore tests. Not part of the pull requests.
- Paystack `update_existing_subscription` when the price changes.
- Prometheus.

---

## API / Interface Changes

No change to venue payment routes. `PUT /v1/orgs/me/paystack` and `POST /v1/webhooks/paystack/{pathToken}` stay.

| Method | Path | Who | Behaviour |
| :--- | :--- | :--- | :--- |
| POST | `/v1/webhooks/platform/paystack` | Paystack, platform account | HMAC with the platform secret. Idempotent. Never calls `DecryptPaystackSecret`. Mounted only when `SYNTROPY_PLATFORM_BILLING=1` |
| POST | `/v1/platform/billing/checkout` | owner, org `active`, subscription `trialing` or `past_due` or `suspended` | Initializes a Paystack transaction for `platform_plans.amount_kobo` and the stored plan code. Returns the Paystack `authorization_url`. No secret in the response |
| GET | `/v1/platform/billing` | owner or admin | Status, `trial_ends_at`, `past_due_until`, plan amount, caps. No Paystack secret, no `authorization_code` |
| POST | `/v1/onboarding/organizations` | public, only if signup is mounted | Unchanged URL. Also inserts `org_subscriptions` `pending`. Response still has no email token and no platform secret |
| POST | `/v1/onboarding/verify` | public, token in body | Defined by the 2026-10-24 design. Also sets subscription `trialing` |

`SYNTROPY_PLATFORM_BILLING` defaults off. Off means the three billing routes are not mounted. Signup does not depend on the flag being on for the table to exist. Checkout depends on the flag.

Error codes, stable strings: `ORG_NOT_ACTIVE`, `SUBSCRIPTION_REQUIRED`, `PLAN_NOT_CONFIGURED`, `PLAN_CAP`, `WEBHOOK_HMAC_INVALID`.

`EnsurePlatformNAS` is unchanged by this document. It still runs on api boot (`main.go`). Removing it is the 2026-10-24 retirement PR, which must deploy the no-op binary before anyone deletes the `0.0.0.0/0` row.

---

## Data Model Changes

Next free number is `000056`. golang-migrate, paired up and down, embedded by `services/api/migrations/embed.go`. The down migration drops the new tables and the new indexes. It does not drop `organizations` columns, because this migration does not add any.

`000056_platform_subscription.up.sql`:

```sql
CREATE TABLE platform_plans (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code                text NOT NULL UNIQUE,
    interval            text NOT NULL CHECK (interval IN ('monthly')),
    amount_kobo         bigint CHECK (amount_kobo IS NULL OR amount_kobo > 0),
    currency            text NOT NULL DEFAULT 'NGN' CHECK (currency = 'NGN'),
    max_sites           int NOT NULL CHECK (max_sites > 0),
    max_routers         int NOT NULL CHECK (max_routers > 0),
    paystack_plan_code  text UNIQUE,
    active              boolean NOT NULL DEFAULT true,
    created_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE org_subscriptions (
    org_id                      uuid PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    plan_id                     uuid REFERENCES platform_plans(id),
    status                      text NOT NULL CHECK (status IN (
                                    'pending', 'trialing', 'active', 'past_due', 'suspended')),
    billing_source              text NOT NULL CHECK (billing_source IN ('paystack', 'operator')),
    trial_ends_at               timestamptz,
    past_due_until              timestamptz,
    current_period_end          timestamptz,
    cancel_at_period_end        boolean NOT NULL DEFAULT false,
    paystack_customer_code      text,
    paystack_subscription_code  text,
    created_at                  timestamptz NOT NULL DEFAULT now(),
    updated_at                  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_org_subscriptions_trial
    ON org_subscriptions (trial_ends_at)
    WHERE status = 'trialing' AND trial_ends_at IS NOT NULL;
CREATE INDEX idx_org_subscriptions_past_due
    ON org_subscriptions (past_due_until)
    WHERE status = 'past_due' AND past_due_until IS NOT NULL;

CREATE TABLE platform_invoices (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    provider            text NOT NULL DEFAULT 'paystack',
    provider_reference  text,
    provider_invoice    text,
    amount_kobo         bigint NOT NULL CHECK (amount_kobo >= 0),
    currency            text NOT NULL DEFAULT 'NGN' CHECK (currency = 'NGN'),
    status              text NOT NULL CHECK (status IN ('pending', 'success', 'failed', 'refunded')),
    paid_at             timestamptz,
    raw_event_sha256    bytea NOT NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_reference)
);
CREATE INDEX idx_platform_invoices_org ON platform_invoices (org_id, created_at DESC);

CREATE TABLE platform_webhook_events (
    provider_event_key  text PRIMARY KEY,
    event_name          text NOT NULL,
    org_id              uuid REFERENCES organizations(id) ON DELETE SET NULL,
    received_at         timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_entitlements_radius_username_lookup
    ON entitlements (radius_username)
    WHERE radius_username IS NOT NULL;

CREATE INDEX idx_radacct_retain
    ON radacct (acctstoptime)
    WHERE usage_folded_at IS NOT NULL;

INSERT INTO org_subscriptions (org_id, status, billing_source)
SELECT id, 'active', 'operator' FROM organizations
WHERE NOT EXISTS (
    SELECT 1 FROM org_subscriptions s WHERE s.org_id = organizations.id
);
```

The `INSERT ... SELECT` backfills every company that exists at migrate time, including the live venue, as an operator subscription that the sweep will not expire. Companies created by a binary that does not yet insert the row are repaired by the same statement in the gate's startup path, so a deploy gap fails closed only for orgs the reconciler has not seen, and the reconciler runs before the gate returns `SUBSCRIPTION_REQUIRED`. A missing row after startup is a bug, not a free tenant. The gate treats a missing row as `SUBSCRIPTION_REQUIRED`.

`syntropy_radius` receives no grant on these tables. The `SECURITY DEFINER` function in the later AAA migration is the only reader, with `REVOKE ALL FROM PUBLIC` in that same file, as the 2026-10-24 design requires for every new function.

`amount_kobo` on the plan is nullable until the API stores what Paystack accepted. Invoices are not nullable: a row is written only when an event names an amount.

No column is added to `payment_intents`, `paystack_credentials`, or `finance_journals`.

---

## Alternatives Considered

**Stay on the shared OpenShip VPS and add the subscription there.** Rejected. The Docker socket, the loopback RADIUS NAT, and the neighbour projects are the reason for a new host. The subscription also needs signup, and signup on that host still distributes the platform RADIUS secret. This design does not require the new host in order to create the tables. It does require the new host before `SYNTROPY_ALLOW_SIGNUP=1`.

**Paystack Billing invoices, or a hand-rolled charge on a platform Paystack account, instead of Subscriptions.** Rejected as the scheduler. Paystack's invoice and payment-request APIs are how a merchant sends a one-off bill. They do not own a renewal clock. Charging a stored `authorization_code` on our own timer is the other option, and `docs/research/2026-10-09-self-service-customer-accounts-audit.md` already separates that API from Paystack's subscription events so the two do not get mixed for venue auto-renew. The platform fee uses the subscription events (`invoice.create`, `invoice.payment_failed`, `subscription.disable`) so dunning is Paystack's. The account is still a separate platform merchant. "Separate account" and "Subscriptions product" are not alternatives to each other. The account is required either way. The product choice is Subscriptions, on that account.

**Reuse the company's BYOK Paystack keys to charge the subscription.** Rejected. Those keys settle to the company. Syntropy would be invoicing the company into the company's own merchant account, or, worse, a bug would charge a guest's checkout with the platform plan code. ADR 0003 and the 2026-10-09 accounting note both forbid treating venue collections as Syntropy revenue.

**Stripe, or Flutterwave.** Rejected for v1. The gateway code, the HMAC, and the kobo amounts are Paystack. Nigerian operators already pay and settle in NGN through Paystack. A second provider is a second webhook and a second secret, and it does not help the first company. Flutterwave is not in the gateway contract the accounting note inspected.

**One `organizations.status` value for email, abuse, and non-payment.** Rejected. `Login` would have to treat `past_due` as active and `suspended` as both "cannot pay" and "must pay". The 2026-10-24 design already defined `pending` and `suspended` for email and abuse. Overloading that check fights that design. Two columns, abuse wins.

**Per-tenant database or per-tenant FreeRADIUS.** Rejected. ADR 0008 and ADR 0009. One primary, one daemon. A later FreeRADIUS is a second reader, named under Explicitly later, not in these pull requests.

---

## Security & Privacy Considerations

**Threat: signup hands out the platform RADIUS secret.** Severity critical. Mitigation: `SYNTROPY_ALLOW_SIGNUP` stays off until tier A scripts are what enroll writes, with the boot refusal from the 2026-10-24 design. This document does not weaken that gate. The platform secret remains in the environment for the localhost client and for `syntropy-cgnat` until that design's retirement PR. It is never mailed and never placed in a new company's export.

**Threat: platform webhook accepted as a venue payment, or the reverse.** Severity critical. Mitigation: different paths, different secrets, different tables. The platform handler does not import the tenant credential service. The tenant handler does not read `SYNTROPY_PLATFORM_PAYSTACK_SECRET_KEY`. HMAC failure is 401 and an audit row. Replay is the unique `provider_event_key`.

**Threat: Syntropy becomes the merchant for a guest.** Severity critical, regulatory. Mitigation: no code path copies a platform charge into `payment_intents` or `finance_journals`. Guest checkout still uses `credentials.Service` and the org secret. A test sends a platform `charge.success` and asserts zero new `payment_intents` rows.

**Threat: `authorization_code` stored and reused.** Severity high. Mitigation: the platform handler drops that field. It is not a column.

**Threat: pending org or suspended abuser keeps a session.** Severity high. Today this is true: `Login` and `Refresh` ignore `organizations.status`, and the access token is good for 15 minutes with no database check. Mitigation: the checks in Tenancy. Member middleware does one primary-key read. Abuse suspend also deletes `radcheck` so RADIUS does not wait for the token.

**Threat: non-payment interpreted as abuse, or abuse left able to open billing.** Severity medium. Mitigation: two columns, table in Tenancy. Subscription `suspended` allows billing routes only. Org `suspended` allows none.

**Threat: Docker socket on the new host.** Severity high. Mitigation: the saas compose does not mount it. `wireguard-ensure` is not started. Review check on the compose file.

**Threat: guest traffic hairpins because `ip_forward=1` or `ALLOWEDIPS=0.0.0.0/0`.** Severity high if a peer is mis-set. The env var is not a peer, as verified. Mitigation: `ApplyPeer` rejects anything but a `/32` inside `10.0.0.0/24`. Postup `FORWARD` policy DROP. No MASQUERADE. No default route in the WireGuard namespace. Router `allowed-address` stays the hub subnet.

**Threat: RADIUS NAT lost on reboot.** Severity critical on the shared host. Mitigation on the new host: Docker publishes the UDP ports. Do not install `syntropy-radius-publish.service` there.

**Threat: backup without the hub private key.** Severity high. A restored database cannot rebuild it. Mitigation: the volume is in `deploy/saas/backup.sh`, and the public-key check blocks starting the API against a mismatched volume.

**Threat: secrets in git, logs, or `openship.json`.** The platform secret, the database URLs, the JWT secret, the KMS key, the hub token, and `SYNTROPY_RADIUS_SECRET` are env-file only, mode `0600`. Webhook logs carry the event name and the subscription code, not the body. `slog` lines follow `accesslog.go` and do not grow a secret attribute.

**Threat: `nas.secret` plaintext.** Accepted, same as today, because `rlm_sql` reads it. The org-level copy is sealed. The radius role's grants stay the narrow ones. New functions that return a secret are `SECURITY DEFINER` with `REVOKE ALL FROM PUBLIC`, in the AAA migration that creates them, not granted to `syntropy_app` beyond what `000029` already did.

**Privacy.** The platform mail contains the company name and the verify link. It is not a marketing list. RADIUS accounting remains the session record the company needs for a dispute. It is not sold. `callingstationid` is still nulled at 90 days by `privacy.SweepExpiredIdentifiers`. The new delete of folded `radacct` rows happens at the same horizon, after the commercial counter has taken the octets. Audit `org.create`, subscription status changes, checkout start, webhook accept and reject, and suspend. Metadata has ids and amounts in kobo, never a secret and never the email token.

**PAP on the guest LAN.** Unchanged. ADR 0014.

---

## Observability

No Prometheus. `internal/metrics` stays atomic counters. Logs are `slog` with `component`, the shape in `platform/middleware/accesslog.go`.

| Signal | Where | Page when |
| :--- | :--- | :--- |
| `wg_handshake_stale` | `deploy/saas/check-handshake.sh`, timer 1 minute | any non-disabled router with no handshake for 2 minutes. Sync itself is every 10 seconds |
| Public 1812 after reboot | `radclient` Status-Server or a discarded Access-Request from the host to its public IP | ICMP unreachable or timeout. This is the 2026-10-18 failure mode. On this box it means Docker did not restore the publish |
| `component=platformbilling` webhook reject | api log | any `WEBHOOK_HMAC_INVALID` in production |
| `subscription_suspended` | worker log, with `org_id` | every transition. Not a page by itself. A page if the live operator org is the id |
| `PLAN_NOT_CONFIGURED` | api log | any, once signup is on |
| `ORG_NOT_ACTIVE` | access log, status 403 | informational, except a spike |
| Postgres connections | `pg_stat_activity` grouped by `usename` | `syntropy_radius` above 24, or total above 80 |
| Slow SQL | `log_min_duration_statement = 500` | any `radacct` update or `syntropy_site_authorize` over 500 ms |
| Backup | `backup.sh` stdout and the upload command's exit | non-zero, or the monthly restore check mismatch |
| `/readyz` | existing handler | worker cannot reach `http://wireguard:8090/healthz`, or outbox lag. The shared host has been 503 for this reason before. The new box treats it as paging |

Accounting proof for one company stays a SQL query, not a service: Access-Request source matches the `nas` row, Start / interim / Stop carry `class` equal to the entitlement id, CoA clears the session when the tier has a path, a suspended org or a suspended subscription is Access-Reject.

---

## Rollout Plan

Flags, default off. None of these defaults change in the migration pull request.

| Flag | Default | Turns on when |
| :--- | :--- | :--- |
| `SYNTROPY_PLATFORM_BILLING` | off | Webhook and checkout are deployed, plan amount is set, a test-mode charge has been verified |
| `SYNTROPY_ALLOW_SIGNUP` | off | The "before the first paying company" list is true. Config change, separate from the schema deploy |
| `SYNTROPY_TIER_A_ENROLL` | off, owned by the 2026-10-24 design | Source-IP test passes. Required before signup |
| `SYNTROPY_SITE_AUTHZ` | `shadow` then `enforce`, owned by that design | Subscription predicate is in the function before `enforce` if this document's SQL has merged. If enforce already happened, the predicate is a follow-up image, still before signup |

Order of deploys on the new host, after the compose is up and empty:

1. Schema `000056` with the operator backfill. No routes mounted. The live company, once restored or recreated with `provision-admin`, is `billing_source = operator`.
2. Login and middleware org check. Safe when every org is `active`, which is the only status the current constraint allows until the signup migration.
3. Billing flag on, in test mode, one operator-driven checkout. Confirm the tenant `webhook_events` table did not grow.
4. Tier A and site authz, including the subscription predicate, per the 2026-10-24 rollout. Do not delete `syntropy-cgnat` in this work.
5. Signup migration (`pending`) and mailer. Flag still off.
6. Flag on, after the checklist.

Rollback of the flag is `SYNTROPY_ALLOW_SIGNUP=0` and a recreate of the api container. The route is unmounted. Pending rows can sit. Operator companies keep working. Rollback of a bad `000056` on an empty host is drop and restore. Rollback on a host that already took a platform payment is restore of the pre-migration dump, not `Down`, because `platform_invoices` would be the only record of the charge. Take the dump immediately before step 1 and immediately before step 6.

The shared host does not receive this compose, this firewall script, or this flag.

---

## Key Decisions

1. **Dedicated compose, not OpenShip, for the target.** The shared host cannot grant `CapAdd`, so WireGuard needs a container that holds the Docker socket. The dedicated host does not. Caddy replaces the OpenShip edge only on the new host. The OpenShip files stay, because Jengre and AURIX and the current Syntropy project still use them.

2. **Docker publishes RADIUS. The NAT unit does not move.** Loopback plus DNAT is how the OpenShip publish is reached, and it has already been lost on reboot. On a box we control, `1812/udp` and `1813/udp` in compose survive `dockerd` restart. Hub-agent stays off the host network.

3. **One primary, pools 10, 10, and 24, `max_connections = 100`.** That is the code, not ADR 0009's 32 and not the README. No PgBouncer in v1. No second writer.

4. **Organization is the tenant. Subscription is a second column family.** Email and abuse use `organizations.status`, including `pending` from the 2026-10-24 design. Non-payment uses `org_subscriptions.status`. Abuse wins. A company that has not paid can still open billing. A company that is pending email or abuse-suspended cannot log in.

5. **Paystack Subscriptions on a Syntropy merchant account.** Not BYOK, not `finance_journals`, not `payment_intents`. Integer kobo. Webhook path `/v1/webhooks/platform/paystack`. Trial is our clock because Paystack charges the first plan transaction immediately.

6. **Existing companies are `billing_source = operator`.** The migration backfill is what keeps the current venue selling. The sweep does not expire those rows. Public create does not use that source.

7. **Signup stays closed until tier A.** Same gate as the 2026-10-24 decision 8. This document adds the subscription predicate and the login bugfix. It does not open the route.

8. **WireGuard `/24`, 253 peers, `/32` only.** `ALLOWEDIPS=0.0.0.0/0` with `PEERS=0` is the linuxserver template for slots that are not created. Hub peers come from `allocatePeerIPTx` and `ApplyPeer`. `ApplyPeer` will reject a wider prefix.

9. **`radacct` detail is 90 days after fold.** Interims are updates. The commercial counter is `entitlements.bytes_closed`. Retention deletes folded rows and does not index `acctupdatetime`.

10. **Backup is the database and the key volume, checked against `wg_hub_public_key`.** Postgres does not contain the hub private key. A restore that generates a new key is a failed restore.

11. **AAA migrations are renumbered, not rewritten.** `000055` is outage credit. This design owns `000056`. The 2026-10-24 behaviour starts at `000057` when implemented.

---

## Open Questions

1. **Plan price.** `SYNTROPY_PLATFORM_PLAN_AMOUNT_KOBO` is deliberately not chosen here. The first paying company needs a number the operator will defend. Caps of 1 site and 2 routers on the trial are a starting proposal, not a price.
2. **Activation codes and billing.** This design marks `activation.Redeem` as `billing_source = operator`, so a locked-host invite does not charge. If invite codes are how a stranger is supposed to become a paying company, Redeem should insert `trialing` instead. That is a product call before the signup flag, not a schema change.
3. **Staging hostname.** The new box needs a name before `syntropy.com.ng` moves. Unknown. Caddy and `SYNTROPY_PUBLIC_HOST` take whatever the operator sets. The Paystack webhook URL has to match that name until cutover, and then it has to be edited on the Paystack dashboard in the same window as DNS.
4. **Live `radacct` volume.** Not measured in this writing. The 90-day delete is safe only because fold copies octets first. If a production row is older than 90 days and `usage_folded_at` is null, the delete does not touch it. Confirm the fold is caught up before relying on disk maths.
5. **Monthly restore drill location.** Same host, scratch cluster, is the v1 answer. A second disk or another VPS is better and is explicitly later. The drill must not restore over `syntropy_pg`.

---

## References

- `docs/design/2026-10-24-multitenant-external-portal-aaa.md` and `docs/research/2026-10-24-multitenant-external-portal-aaa.md`
- ADR 0003 BYOK, ADR 0004 hybrid AAA, ADR 0005 kobo, ADR 0007 WireGuard is management, ADR 0008 single VPS and database-only signup, ADR 0009 one primary, ADR 0013 signup unmounted when locked, ADR 0014 PAP
- `docs/research/2026-10-09-financial-accounting-controls.md` (Syntropy subscription income is separate books)
- `docs/research/2026-10-09-self-service-customer-accounts-audit.md` (authorization charges are not the subscription product)
- `services/api/migrations/000001_phase0_core.up.sql`, `000002_phase1_commerce.up.sql` (`radacct`, `wg_peers`, `nas`), `000012_org_provisioning.up.sql` (`org_network_profiles`), `000017_entitlement_radius_username.up.sql`, `000033_quota_timeout_renew.up.sql`, `000045_radacct_class.up.sql`, `000055_outage_credit_overlap.up.sql`
- `services/api/internal/orgs/service.go` `Create`
- `services/api/internal/auth/service.go` `Login`, `Refresh`, `SwitchOrg`, `ListMemberships`
- `services/api/internal/onboard/handler.go` `SignupEnabled`, `services/api/cmd/api/main.go` route mount and `EnsurePlatformNAS`
- `services/api/internal/fleet/peerip.go` `ShouldUsePlatformRADIUS`, `ValidPeerOctet`
- `services/api/internal/fleet/enroll.go` `enrollNetContext`
- `services/api/internal/fleet/service.go` `allocatePeerIPTx`, `EnsurePlatformNAS`, `Bootstrap`
- `services/api/internal/fleet/rsc.go` peer `allowed-address` and `/radius add`
- `services/api/internal/fleet/hubclient.go` `UpsertPeer`
- `services/hub-agent/internal/wghost/apply.go` `ApplyPeer`
- `services/hub-agent/internal/coa/handler.go` ports 3799 and 1700
- `services/api/internal/webhooks/handler.go`, `services/api/internal/credentials/service.go`, `services/api/internal/paystack/client.go` `VerifyHMAC`
- `services/api/internal/platform/db/db.go` `MaxConns = 10`
- `services/api/internal/acctsync/sync.go`, `services/api/internal/privacy/retention.go`
- `services/api/internal/outbox/worker.go` handshake interval
- `deploy/radius/raddb/clients.conf`, `deploy/radius/raddb/mods-available/sql`
- `deploy/openship/ensure-wireguard.sh`
- `deploy/compose/docker-compose.openship.yml`, `deploy/compose/docker-compose.yml`, `deploy/compose/Caddyfile`, `deploy/compose/backup.sh`
- `openship.json`
- Paystack Subscriptions: https://paystack.com/docs/payments/subscriptions/
- Paystack webhooks, including `invoice.create`, `invoice.payment_failed`, `subscription.create`, `subscription.disable`, `subscription.not_renew`: https://paystack.com/docs/payments/webhooks/
- RFC 2865 (client secret is the source address), RFC 2866 (`Class`), RFC 5176 (CoA)

---

## PR Plan

Order is the order of merge. Each PR is reviewable without deploying and without setting `SYNTROPY_ALLOW_SIGNUP`. Do not combine a migration with a production deploy or with the signup flag. Do not edit `openship.json`, `deploy/compose/docker-compose.openship.yml`, or `deploy/openship/ensure-wireguard.sh` in these PRs. The 2026-10-24 AAA pull requests stay that document's plan. Where this list depends on them, it says so. Their migration numbers move to `000057` and up because `000055` and `000056` are taken.

### PR 1 — Dedicated compose

- **Title:** Add the Syntropy-only VPS compose
- **Depends on:** none
- **Files:** `deploy/compose/docker-compose.saas.yml`, `deploy/saas/ufw-syntropy.sh`, `deploy/saas/wireguard-postup.sh`, `services/hub-agent/internal/wghost/apply.go` (reject allowed IPs that are not a `/32` inside `10.0.0.0/24`), a compose config test that fails if host ports include `8090`, `5432`, or `8080`
- **Changes:** Caddy, web, api, worker, postgres, postgres-roles, radius, wireguard, hub-agent, as in the VPS section. `cap_add: NET_ADMIN` on wireguard and hub-agent. Hub-agent uses `network_mode: service:wireguard`. No Docker socket. No `privileged`. RADIUS published `1812/udp` and `1813/udp`. Postgres `max_connections=100`, `shared_buffers=1GB`, no host port. Postup script sets `10.0.0.1/24`, the subnet route, tunnel RADIUS DNAT with source preserved, and `FORWARD` DROP. `PEERS=0`. `ALLOWEDIPS=0.0.0.0/0` stays the unused-slot template, with a comment. Firewall script allows only the ports in the VPS section. No service is started by the merge.

### PR 2 — Backup and restore check

- **Title:** Back up Postgres and the WireGuard volume together
- **Depends on:** PR 1 (volume name and compose path)
- **Files:** `deploy/saas/backup.sh`, `deploy/saas/restore-check.sh`, a shell test that a fixture public key matches and a mismatched key fails
- **Changes:** `pg_dump -Fc` and a tar of `syntropy_os_wireguard_config` in one run. Restore check compares `publickey-server` to `org_network_profiles.wg_hub_public_key`, ignoring the lab placeholders `usableHubPublicKey` already ignores. Does not modify `deploy/compose/backup.sh`. Does not restore over the live volume. No timer is installed on the shared host.

### PR 3 — Subscription schema

- **Title:** Add platform subscription tables
- **Depends on:** none for the migration. Deploy it only with the api binary that understands the tables, and only after a dump
- **Files:** `services/api/migrations/000056_platform_subscription.up.sql`, `.down.sql`
- **Changes:** The DDL in Data Model Changes, including the operator backfill and the two new indexes. No HTTP routes. No status value added to `organizations`. No grant to `syntropy_radius`. No flag.

### PR 4 — Org status on login

- **Title:** Reject pending and suspended orgs at login
- **Depends on:** none. Behaviour change is empty while every org is `active`, which is the only status the current check constraint allows
- **Files:** `services/api/internal/auth/service.go` (`Login`, `Refresh`, `SwitchOrg`), `services/api/internal/platform/middleware/auth.go` or a sibling middleware, `services/api/cmd/api/main.go` to mount it on the member group, tests next to the auth tests
- **Changes:** Same predicate `ListMemberships` already uses. Member routes return 403 `ORG_NOT_ACTIVE`. Billing exception is not in this PR, because those routes do not exist yet. Does not add `pending` to the check constraint.

### PR 5 — Platform Paystack webhook and checkout

- **Title:** Charge the platform fee on a separate Paystack account
- **Depends on:** PR 3
- **Files:** `services/api/internal/platformbilling/` (handler, service, hmac test), `services/api/internal/platform/config/config.go`, `services/api/cmd/api/main.go`, `services/api/internal/paystack/client.go` only if initialize-with-plan does not already exist
- **Changes:** Routes in the API section. Flag `SYNTROPY_PLATFORM_BILLING` default off, routes unmounted when off. HMAC with `SYNTROPY_PLATFORM_PAYSTACK_SECRET_KEY`. Idempotency table from PR 3. Does not call `DecryptPaystackSecret`. Does not write `payment_intents` or `finance_journals`. Drops `authorization_code`. Amount mismatch does not move status. A test uses the tenant secret and expects 401, and uses a platform `charge.success` and expects zero venue intents.

### PR 6 — Subscription gates and sweep

- **Title:** Stop enroll and sell when the subscription does not allow it
- **Depends on:** PR 3, PR 4, PR 5
- **Files:** `services/api/internal/fleet/service.go` (`CreateRouter`, `Bootstrap`), `services/api/internal/fleet/enroll.go`, `services/api/internal/packages/service.go`, `services/api/internal/payments/service.go` `CreateIntent`, `services/api/internal/agents/service.go` redeem, `services/api/internal/outbox/worker.go`, startup reconciler for a missing `org_subscriptions` row
- **Changes:** The allow table in Company subscription. Operator rows are allowed. `past_due` can sell and cannot add a router. `suspended` deletes `radcheck` and `radreply` for that org and enqueues CoA, and the member middleware from PR 4 allows only the billing routes in that case. Org `suspended` still blocks billing. Sweep transitions are conditional updates. Caps return `PLAN_CAP`. Missing row after reconcile returns `SUBSCRIPTION_REQUIRED`. No signup flag.

### PR 7 — Subscription predicate for RADIUS

- **Title:** Teach site authorization about the subscription
- **Depends on:** the 2026-10-24 migration that creates `syntropy_site_authorize` (renumbered, not `000055`). If that function does not exist yet, this PR waits. It does not add a second unlang policy
- **Files:** that function's migration (a follow-up `REPLACE`), `deploy/radius/raddb/policy.d/syntropy-site-authz` only if the shadow file already exists, a SQL test for the four subscription statuses
- **Changes:** The `EXISTS` predicate in the FreeRADIUS section. `REVOKE ALL FROM PUBLIC` stays. No reject in this PR if the radius image is still shadow. Enforce remains the 2026-10-24 observation gate. Signup stays off.

### PR 8 — Subscription row on company create

- **Title:** Insert the subscription when a company is created
- **Depends on:** PR 3, and the 2026-10-24 signup migration that adds `pending` (renumbered). This PR does not add a second definition of `pending` if that migration is in the same release. If that migration has not merged, this PR includes the `organizations_status_check` change exactly as that design wrote it, and says so in the PR body
- **Files:** `services/api/internal/orgs/service.go` `Create`, `services/api/internal/onboard/service.go` `CreateOrganization`, `services/api/cmd/provision-admin/main.go`, `services/api/internal/platformadmin/service.go` `Seed`, `services/api/internal/activation/service.go` `Redeem`
- **Changes:** Public mode inserts subscription `pending` and does not send the platform secret. Operator and activation modes insert `active` and `billing_source = operator`, and do not call the mailer. Verify moves `pending` to `trialing`. Tests lock Seed and Redeem to org `active` and subscription `operator`. `SYNTROPY_ALLOW_SIGNUP` default stays off. The PR does not set the flag in `openship.json` or in the saas env example as `1`.
