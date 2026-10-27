# Multi-tenant hotspot: site portal, RADIUS client tiers, and verified signup

| Field | Value |
| :--- | :--- |
| **Author** | Syntropy architecture |
| **Date** | 2026-10-24 |
| **Status** | Draft |
| **Product** | Syntropy (Salanium Technologies) |
| **Source of truth** | `docs/research/2026-10-24-multitenant-external-portal-aaa.md`, checked against this tree |
| **Supersedes** | The SaaS outcome of ADR 0013 only, and only after the gate in [Key Decisions](#key-decisions). ADR 0013 stays in force for a locked host. |

This document is implementation-ready. It does not invent a second product. Where the research memo and the code disagree, the design follows the code and says so in [Disagreements](#disagreements-between-the-research-and-the-tree).

---

## Overview

Syntropy already sells captive access from one OpenShip VPS: an org-scoped ledger, integer-kobo BYOK payments, FreeRADIUS on the same Postgres, and WireGuard as a management tunnel. The sellable unit is still one MikroTik. `routers.portal_slug` is the public URL, `radiuswriter` writes a single `NAS-Identifier ==` row into `radcheck`, and every enrolled router is given `SYNTROPY_RADIUS_SECRET` because `ShouldUsePlatformRADIUS` is true whenever that secret is at least 16 characters (`services/api/internal/fleet/peerip.go`, `enroll.go`, `service.go` `Bootstrap`).

The target is the model in the research note. An organization is the company. A site is the venue: one portal URL, one price list, one voucher scope. A NAS is either a managed MikroTik gateway or, later, an external AP or controller. A login works on every NAS of that site and on no NAS outside it. The same MAC may authenticate again on another NAS of that site; the previous open session is disconnected when that tier has a CoA path, and otherwise runs until `Session-Timeout` or `CloseStale`. FreeRADIUS stays one process. Customer packets stay at the venue (ADR 0007). Signup stays a database write (ADR 0008). The public route stays unmounted while `SYNTROPY_ALLOW_SIGNUP` is off (ADR 0013). It is turned on for the SaaS VPS only after new companies stop receiving the platform RADIUS secret. Public create inserts `pending` until a single-use hashed email token is consumed. Operator and activation creates stay `active`, because those callers do not prove a mailbox and a pending row cannot log in.

---

## Background & Motivation

### What is true in this tree

Tenancy is real. `organizations` is the root (`services/api/migrations/000001_phase0_core.up.sql`). Sites, routers, members, payments, entitlements, and the outbox all carry `org_id`. `orgs.Service.Create` inserts the org, the owner `users` row, an `owner` membership, and a 32-byte RADIUS secret sealed with `kms.AAD(orgID, kms.PurposeRadiusSecret)`. `users.email` is `UNIQUE`. `Create` returns `ErrConflict` when the email already exists, so a signed-in owner cannot open a second company through that function as it stands. `organizations.status` is an inline check of `active`, `suspended`, `deleted` (Postgres will have named it `organizations_status_check` unless someone renamed it; confirm in `pg_constraint`). There is no `pending`. New rows default to `active`. Login requires `o.status = 'active'` (`auth/service.go`).

The public portal is `/p/{slug}` in `apps/web/src/app/(portal)/p/[slug]/`. `fleet.Service.ResolveRouterBySlug` looks up `routers.portal_slug`, not `sites`. The same lookup is copied in `portal/captive.go` (`GET /v1/captive/{routerSlug}`), `payments.Service` intent create, `payments.RecoverByRouterPhone` (`r.portal_slug = $1`), and `customeraccounts.Service.routerBySlug` (including `SoleRouterSlug`). `customeraccounts/resources.go` filters entitlements with `e.router_id`. `CreateSite` (`fleet/service.go`) inserts `org_id`, `name`, and `timezone` and allocates no slug.

`CreateRouter` allocates the NAS identifier with this expression and no other (`fleet/service.go`):

```go
nasID := fmt.Sprintf("syn-%s", strings.ReplaceAll(id.String()[:12], "-", ""))
```

A UUID string is `8-4-4-4-12`. The first 12 characters include the hyphen at index 8. Stripping it yields 11 hex digits. `a1b2c3d4-e5f6-7890-abcd-ef1234567890` becomes `syn-a1b2c3d4e5f`. The expression stays. Changing it would desync every bootstrapped router. `radiuswriter.Provisioner.ProcessProvision` deletes every `radcheck` row for the username and then inserts `NAS-Identifier ==` that value, plus `Cleartext-Password`, `Simultaneous-Use`, and `Expiration`. FreeRADIUS ANDs repeated check items of the same attribute, so a second equality row would lock the user out of every NAS. `router_access_points` (migration `000044`) is a bridged radio MAC bypass, not a RADIUS client.

RADIUS transport is one public listener and one secret. `deploy/radius/raddb/clients.conf` defines `127.0.0.1` and `0.0.0.0/0`, both with `@RADIUS_SECRET@`, `require_message_authenticator = yes`, and `limit_proxy_state = yes`. `fleet.EnsurePlatformNAS` / `upsertPlatformNAS` keep a SQL `nas` row `nasname = 0.0.0.0/0`, `shortname = syntropy-cgnat`. `cmd/api/main.go` calls `EnsurePlatformNAS` on every boot and exits if it returns an error. The live module sets `read_clients = no` (`deploy/radius/raddb/mods-available/sql`). Packet handling follows `clients.conf`. CoA is `POST /internal/v1/coa` on the hub-agent, UDP 3799, over the tunnel. `outbox.Runner.handleCoA` loads `session_bindings.wg_coa_target_ip` or `routers.wg_allowed_ip` for `COALESCE(sb.nas_id, e.router_id)` — the router that sold the grant — and signs with `packetSecret()`, which prefers `SYNTROPY_RADIUS_SECRET` and otherwise `nas.secret` of `0.0.0.0/0`.

`radacct` is created in `000002_phase1_commerce.up.sql` with `username`, `nasipaddress inet NOT NULL DEFAULT '0.0.0.0'`, `callingstationid`, `acctstarttime`, `acctstoptime`, octet columns, `class`, and the other stock columns in that `CREATE TABLE`. There is no `nasidentifier` column. No later migration adds one. `radpostauth` (`000006_radius_sql_extras.up.sql`) is `id`, `username`, `pass`, `reply`, `authdate`, `class`. It has no source address. `session_bindings` has `nas_identifier`, `radius_username` (unique), `nas_id` referencing `routers`, and `wg_coa_target_ip`.

`RadiusOverWG` exists in `rsc.go` and defaults to false (`fleet/handler.go`). When it is on, the script sets `/radius` `src-address` to the peer address. The RADIUS `address` is still whatever `enrollNetContext` resolved, which is the public host turned into an IPv4. A public destination does not enter the tunnel. Production WireGuard is `10.0.0.0/24`, hub `10.0.0.1`, UDP 51820 (`deploy/compose/docker-compose.openship.yml`, `deploy/openship/ensure-wireguard.sh`). The `onboard.Service` fallback string `10.66.0.0/24` applies only when `EdgeConfig.WGSubnet` is empty. This VPS is not empty. `ensure-wireguard.sh` creates the linuxserver container with `ALLOWEDIPS=0.0.0.0/0` and `PEERS=0`. That variable is the template for unused peer slots. Hub peers are the `/32` values the API allocates.

`rsc.go` `writeCapportLease` already emits DHCP option 114 per lease, not per network, because a per-network option answers `captive: true` forever behind hotspot masquerade. The URL is `{scheme}://{portalFQDN}/v1/captive/{portalSlug}`.

Signup is `POST /v1/onboarding/organizations` → `onboard.Service.CreateOrganization` → `orgs.Service.Create`, then a DB-only provision job. `cmd/api/main.go` mounts that route only when `onboard.Handler.SignupEnabled()` is true. The handler rate-limits creates at 10 per hour per client IP. `CreateOrganization` has three other callers: `cmd/provision-admin`, `platformadmin.Seed` on every API start (discards a random password, tolerates `ErrConflict`, re-reads the user, login waits on the setup token), and `activation.Service.Redeem`. Redeem claims the code, calls `CreateOrganization`, and on any error releases the code back to `pending`. `orgs.Handler.Create` is a `POST /v1/orgs` method that inserts a new `users` row and a password. It is not mounted. `main.go` mounts memberships, switch-org, `/orgs/me`, and members. Nothing in signup opens `docker.sock`. `wireguard-ensure` does, and it must stay the only thing that does.

`deploy/compose/backup.sh` runs `pg_dump` and gzip. It does not copy `syntropy_os_wireguard_config`.

`deploy/radius/docker-entrypoint.sh` inserts `-sql` and `-expiration` at the top of `authorize` when `has_module_call` misses them. The helper matches `^[[:space:]]*-?${mod}`, so a dashed name counts as present. The leading dash tells FreeRADIUS to ignore module `fail`. It does not ignore `reject`. `deploy/radius/healthcheck.sh` returns success immediately when `/tmp/syntropy-aaa-probe.ok` is younger than 300 seconds, before it runs the grant probe. `deploy/radius/Dockerfile` copies `clients.conf` and `mods-available/sql` and symlinks modules under `mods-enabled`. A virtual server is enabled under `sites-enabled`. The image is `freeradius/freeradius-server:3.2.8`. The dynamic-clients virtual server is not in this repo; it is the stock file in that image.

### Pain

One hall with two MikroTiks cannot share a login. One compromised router export discloses the secret that authenticates every company, because `NAS-Identifier` is an authorization check the NAS itself sets, not client authentication (RFC 2865). A stranger cannot register a company on production, and turning the flag on with the current enroll path would hand them that secret. An AP that redirects to a public controller hostname cannot finish login: `allowedHotspotLogin` (`apps/web/src/lib/hotspot-login.ts`) and `payments.AllowedHotspotLogin` allow only `login.hotspot`, `hotspot.local`, an extra host stored on that router, or an RFC1918/loopback address.

### Load and latency this design is sized for

One VPS, one Postgres, one FreeRADIUS. The radius SQL pool stays at the value in the module file (see disagreements): `max = 24`. A dynamic client is learned once per new source address inside `10.0.0.0/24`, then kept (`lifetime = 0`). Stock FreeRADIUS 3.2.8 adds at most one new dynamic client per second, and that cap is not configurable. After a restart the fleet relearns at that rate. It is not a reason to raise the pool. Access-Request budget on this host is whatever a single venue already produces (tens of logins per minute, not thousands). Accounting is the capacity problem: `radacct` grows with 60-second interims. No second Postgres writer (ADR 0009). No guest traffic on the VPS.

---

## Goals & Non-Goals

### Goals

1. `/p/{siteSlug}` is the venue. Existing `routers.portal_slug` values redirect. A voucher or payment for a site authenticates on every NAS of that site and nowhere else. The same MAC on a second NAS of that site is allowed by `Simultaneous-Use`. The previous open session is CoA-disconnected when the tier has a path; otherwise it runs until `Session-Timeout` or `CloseStale` (4 minutes). `acctsync.refreshOpenUsage` sums every open `radacct` row, so two open sessions double the quota burn until one stops.
2. Tier A: a managed MikroTik sends Auth and Accounting from its WireGuard address with the org's KMS-sealed secret. CoA stays on the tunnel to UDP 3799.
3. Tier B: an external NAS with a stable public IPv4, its own secret, `require_message_authenticator = yes`, loaded by FreeRADIUS dynamic clients so registration does not restart the process. This tier answers packets only after the static catch-all is gone (PR 11). Until then the static client would authenticate that IP with the platform secret.
4. Tier C: no stable IP and no tunnel. Refuse. Do not attach the NAS to `0.0.0.0/0`. The API never creates that row as a product tier.
5. Verified self-serve signup on the SaaS VPS only, after goal 2 is what new companies receive. Pending orgs cannot enroll, sell, or pass RADIUS. Operator and activation creates are active without mail.
6. Keep the business rules in [Business rules](#business-rules-that-stay).
7. Move the live site (one platform NAS `0.0.0.0/0`, router-scoped slugs, vouchers pinned by one `NAS-Identifier` check row) without an authentication outage.

### Non-goals

- RadSec (TCP 2083, RouterOS shared secret forced to the string `radsec`) before site-scoped authorization is enforced. Named as the later tier. Do not publish 2083 until that PR.
- UniFi `AUTHORIZE_GUEST_ACCESS` and Omada's controller-API "External Portal Server" mode in the same PR as the browser-form backhaul.
- Huawei CMCC / binary Portal (UDP, often port 2000).
- Custom portal domains, multi-master Postgres, a second FreeRADIUS writer, hairpinning guest traffic to the VPS.
- IPv6 NAS clients. v1 reads `Packet-Src-IP-Address` only.
- Changing PAP-on-the-open-LAN for managed MikroTik (ADR 0014). The controls stay: entitlement username, voucher code is not the password, expiring, revocable, and after this design the password is single-site rather than single-NAS.
- A CHAP finish in the form PR. The registered-host allow-list is the v1 control for where the browser may POST. ADR 0014 still covers the MikroTik hop.
- Replacing BYOK or holding customer funds (ADR 0003, ADR 0005).
- A default route in the WireGuard namespace, or peer `AllowedIPs` wider than the allocated `/32`, to make tier B CoA easy.

---

## Key Decisions

1. **Organization, site, NAS.** The company is `organizations`. The venue is `sites` (portal URL, price list, voucher scope). The NAS is a managed `routers` row or, from the external-NAS PR on, a `nas` row with `router_id` null. A bridged radio stays in `router_access_points` and is not a NAS. Mixing a routed AP into the hotspot bridge stays unsupported.

2. **Site membership is one SQL predicate, not several `NAS-Identifier` check rows.** Identical check attributes are ANDed by FreeRADIUS. The predicate lives in `syntropy_site_authorize`, called from unlang. The identifier class is `^syn-[0-9a-f]{11}$`, taken from `CreateRouter`'s expression, not from a 12-digit reading of that expression. `radiuswriter` keeps writing `NAS-Identifier ==` through the shadow image. It stops reinserting that row only in the deploy whose radius flag defaults to `enforce`. `Class` remains the entitlement UUID. `ProcessProvision`'s `DELETE FROM radcheck` puts the check row back in the same transaction until that enforce deploy.

3. **Dynamic clients sit beside the static catch-all. `read_clients` stays `no`.** The checked-in module has `read_clients = no` because a SQL load of `syntropy-cgnat` duplicates the static client and fights the BlastRADIUS flags. Most-specific client wins in FreeRADIUS 3.2.8. A static `0.0.0.0/0` blocks a dynamic network of `0.0.0.0/0` only. A dynamic network of `10.0.0.0/24` still runs. The tier-A PR adds that `/24` and leaves `client syntropy-cgnat` in `clients.conf` with the platform secret, so not-yet-moved routers keep authenticating on the public path. `syntropy_radius_client` returns the secret of the specific `nas` row for `Packet-Src-IP-Address` and returns no row otherwise. It never returns the `0.0.0.0/0` row. The `0.0.0.0/0` dynamic network is introduced in the retirement PR, after the static client is removed, with the same no-row function, so probes do not become clients. The stock virtual server adds one new client per second, the authorize request is empty, and a dynamic network cannot be an IPv4 `/32`.

4. **Tier is chosen explicitly. No silent fallthrough to the platform secret.** `ShouldUsePlatformRADIUS` is removed from the enroll and bootstrap secret selection. It is not a tier. A NAS that qualifies for neither A nor B is rejected with `NAS_TIER_UNSUPPORTED` and no `nas` row. The API does not offer `0.0.0.0/0` as a tier.

5. **Tier A destination is the hub tunnel address, not a public IP with `src-address` set.** `rsc.go` already emits `src-address` when `RadiusOverWG` is true, but `enrollNetContext` still resolves `radius_host` to a public A record. Enrollment sets `address` to the hub address on the configured subnet (`10.0.0.1` on this VPS) and `src-address` to the peer `/32`. `RadiusOverWG` becomes the default whenever `wg_allowed_ip` is set. Guest `AllowedIPs` stay the peer `/32` (ADR 0007). Auth/Acct on the tunnel are management packets, not customer traffic. `ALLOWEDIPS=0.0.0.0/0` on the linuxserver container is not copied onto those peers.

6. **Preserve the source address across the namespace boundary.** `10.0.0.1` is inside `syntropy-os-wireguard`. FreeRADIUS is the `radius` container. Destination NAT only, no masquerade, and a route back to `10.0.0.0/24`, so `Packet-Src-IP-Address` is still `10.0.0.x`. If the radius process sees the bridge IP, the packet misses the `/24`, hits the static catch-all, and fails against a router that now holds the org secret. Revert that router. Do not remove the static client to paper over a bad source address.

7. **CoA secret and target follow the NAS that can answer, and only after that NAS has used the secret.** `handleCoA` stops calling the global `packetSecret()`. `secretForNAS` returns the org secret on the peer's `nas` row only when `radius_client_seen` has a row for that identifier whose `src` is `host(routers.wg_allowed_ip)` and `seen_at` is after the row was written. Until that observation, it returns the platform secret (`SYNTROPY_RADIUS_SECRET`, else `nas.secret` of `0.0.0.0/0`) for a router that is not yet tier A. The script change is atomic: address, `src-address`, and secret together. The database row can exist before the router loads the `.rsc`. CoA during that gap uses the platform secret, because the router still has it. `radpostauth` has no source IP, so the observation is a row the radius policy writes, not a guess from `radpostauth`. Tier B CoA is off in v1: `coa_available` is false, the UI does not say otherwise, and `Session-Timeout` is the enforcement. No default route is added in the WireGuard namespace, and peer `AllowedIPs` stay `/32`. Secret rotation with `lifetime = 0` is not live until FreeRADIUS restarts (the cached client keeps the old secret) and the router has loaded the new secret. The operator is told the new secret is not live during that window. A 300-second lifetime is not used: it would relearn every peer at one client per second.

8. **Signup re-opens only as a superseding decision, and only on the SaaS VPS, and only after decision 5 is what `Bootstrap` and `EnrollEdge` put in a new script.** ADR 0013 is not quietly reversed. Locked means the public route is unmounted and `provision-admin` remains the first-company tool. `SYNTROPY_ALLOW_SIGNUP` stays the switch for that route. A private install leaves it off. The SaaS host sets it on only when a test asserts the rendered `.rsc` does not contain `SYNTROPY_RADIUS_SECRET`. The platform secret is never shown, mailed, or exported. Leaving the flag off does not by itself preserve locked-host behaviour once `CreateOrganization` grows a mode argument: `platformadmin.Seed`, `provision-admin`, and `activation.Redeem` pass operator or activation mode and stay `active`. Residual risk until the live router is re-bootstrapped and the SQL `0.0.0.0/0` row is deleted is called out in the rollout.

9. **Pending is a real status for public create only.** Public `Create` inserts `organizations.status = 'pending'` until a single-use SHA-256 email token is consumed. Pending cannot enroll, create a package, open a payment intent, redeem, or pass `syntropy_site_authorize`. Operator mode (`provision-admin` and `platformadmin.Seed`) inserts `active`, sets `email_verified_at`, and does not send mail. Activation mode (`activation.Redeem`) does the same: the code is the proof. Redeem releases the code on any error, so a mailer 503 after the org commit would free the code and leave `users.email` taken. The mailer 503 applies only to public mode. A signed-in user creates another org as a new `owner` membership and no second `users` row. `orgs.Handler.Create` is replaced; it is not mounted.

10. **The browser may POST credentials only to `login.hotspot`, `hotspot.local`, an RFC1918 or loopback host, or a host stored on that NAS.** An arbitrary host in the query string stays rejected. Omada's form target `https://{controller}/portal/radius/browserauth` (controller 5.3.1+, cloud on the regional API host) is allowed only when that host is on the NAS. UniFi is a different backhaul and a later PR. v1 does not add a CHAP finish. Omada's documented browser finish is that form POST. The allow-list is the control. ADR 0014 still accepts PAP on the managed MikroTik hop.

11. **A site is selling when `sites.live_at` is set by an observed Accounting-Start, and the payment refusal is a flag that defaults off.** `acctsync.MarkSitesLive` sets `live_at` once, idempotently, from `radacct.username` joined to `entitlements.radius_username` after `entitlements.site_id` is backfilled. There is no `radacct.nasidentifier` to join on, and this design does not add one: the stock accounting INSERT does not write it. `SYNTROPY_REQUIRE_SITE_LIVE` defaults off. Payment intents return 409 `SITE_NOT_LIVE` only when that flag is on and `live_at` is null. The flag stays off until an operator has run the backfill against production and confirmed the live site's `live_at`. Test voucher redeem stays allowed either way. New sites can redeem a test voucher before `live_at`.

12. **FreeRADIUS role stays least privilege, and new functions are not executable by `PUBLIC`.** The policy functions are `SECURITY DEFINER`, `search_path = public`, owned by the migration role. `syntropy_radius` gets `EXECUTE` and no new table grants. Grants follow the prefix loop in migrations `000024` and `000035`. The same migration runs `REVOKE ALL ON FUNCTION ... FROM PUBLIC` for every new function, including the ones that return `nas.secret`. Postgres grants `EXECUTE` to `PUBLIC` on a new function unless that revoke is present. The API remains the only writer of `radcheck` and `radreply`.

13. **Radius SQL pool max stays 24**, which is the value in `deploy/radius/raddb/mods-available/sql`, not the 32 written in `deploy/radius/README.md` and the research note.

14. **Do not implement Huawei's binary Portal, and do not hairpin guest traffic to make CoA easy.** Tier B `coa_available` stays false. `Session-Timeout` enforces when CoA has no path.

---

## Disagreements between the research and the tree

Design follows the file cited in the last column.

| Claim in the research | What the tree says | Design |
| :--- | :--- | :--- |
| Radius SQL pool `max = 32` in `mods-available/sql` | The module file sets `max = 24`, with a comment that Postgres `max_connections = 100` must cover pgbouncer (40) plus API/worker pools. `deploy/radius/README.md` still documents `max = 32`. | Keep `max = 24`. Do not raise the module to the README. Update the README when the tier-A PR touches it. |
| `read_clients = yes` loads `nas` at process start | `mods-available/sql` sets `read_clients = no`. The comment says a SQL load duplicates `syntropy-cgnat` and fights BlastRADIUS flags. `clients.conf` and the README still describe `read_clients = yes`. | Leave `read_clients = no`. Use a dynamic-clients virtual server for `10.0.0.0/24` beside the static catch-all. |
| Radius is published on loopback and host NAT is lost on reboot until the next deploy | `openship.json` and `docker-compose.openship.yml` publish `1812:1812/udp` and `1813:1813/udp` with no `127.0.0.1` bind. `deploy/openship/ensure-wireguard.sh` says the live OpenShip publish is loopback, documents the 2026-10-18 reboot that dropped DNAT for 15 hours, and installs `syntropy-radius-publish.service` when the unit is not already active. | Treat the script as the production behaviour. Change the OpenShip bindings to `127.0.0.1:1812:1812/udp` and `127.0.0.1:1813:1813/udp`. The unit is required, not optional. `docker-compose.yml`, `docker-compose.local.yml`, and `docker-compose.dokploy.yml` also publish 1812 on all interfaces. They are not the SaaS host and are out of scope for this rebind. |
| Accounting-On from a NAS reboot closes that NAS's open rows, as application behaviour | There is no Go handler. `acctsync.CloseStale` (4 minutes) and `PurgeGhosts` close ghosts. Stock FreeRADIUS `queries.conf` has an `accounting-on` query that matches `nasipaddress` only. `patch-sql-queries.sh` does not remove it. `radacct` has no `nasidentifier` column. | Neutralise the stock query so a shared CGNAT `nasipaddress` cannot close another tenant. Replace it with two `SECURITY DEFINER` functions described below. Do not add `radacct.nasidentifier`. |
| Packages, vouchers, and payments already belong to the site | `packages` has `org_id` only and an inline `UNIQUE (org_id, name, service_type)`. `vouchers` are unique on `(org_id, code_hash)`. `payment_intents.router_id` is `NOT NULL`. `ListPackages` calls `ListActiveForOrg`. Redeem resolves `routers.portal_slug`. | Add nullable `site_id`. Replace the package unique key with a partial unique index on `(org_id, site_id, name, service_type)` where `site_id` is not null, and keep a partial unique index for `site_id IS NULL`. Filter the portal by site. `site_id IS NULL` means "every site of this org" until an owner assigns it. External NAS, which has no `routers` row, is what drops the `NOT NULL` on `payment_intents.router_id`. |
| `organizations.status` can represent pending | Inline check is `active`, `suspended`, `deleted`. Default `active`. Login already requires `o.status = 'active'`. Portal voucher redeem does not check org status. No Go writer of `suspended` was found. | The signup migration adds `pending`. Enforce `active` in the portal and in the SQL function. The site-portal migration does not touch this check. Add the suspend writer described below. |
| Email proof uses the same shape as the onboarding capability token | `newCompleteToken` is 32 random bytes, base64 RawURL, SHA-256 stored on `org_provision_jobs.complete_token_hash`. There is no mail sender in `services/api`. Tenant comms credentials are BYOK and empty on a new org. | Same token shape, different table. A platform SMTP mailer, not Termii. The email token is never in the JSON body. The existing job capability token stays for poll/retry. Public mode is the only caller that sends mail. |
| The WireGuard volume is already in the database backup | `deploy/compose/backup.sh` is `pg_dump` and gzip only. The volume name is `syntropy_os_wireguard_config`. | The tunnel PR adds that volume to the backup and a restore check. Losing it means re-enroll, not a replay from Postgres. |

---

## Proposed Design

### Planes

```mermaid
flowchart LR
  phone[Guest phone]
  nas[Venue NAS]
  edge[OpenShip edge :443]
  web[web container]
  api[api container]
  pg[(Postgres private)]
  fr[FreeRADIUS]
  wg[WireGuard 10.0.0.1 UDP 51820]
  hub[hub-agent unpublished]

  phone -->|customer traffic stays here| nas
  phone -->|HTTPS portal| edge --> web --> api --> pg
  nas -->|Tier B Auth/Acct public UDP 1812/1813 after PR 11| fr
  nas -->|Legacy WAN, static catch-all, until PR 11| fr
  nas -->|Tier A Auth/Acct from 10.0.0.x| wg
  wg -->|DNAT dst only, source preserved| fr
  fr --> pg
  api -->|CoA over tunnel UDP 3799| hub --> wg --> nas
```

| Plane | Carries | Termination |
| :--- | :--- | :--- |
| Customer data | Guest internet | Venue NAS. The VPS does not carry it. WireGuard does not carry it. |
| Portal | Splash, pay, voucher | Existing edge, 443, web and API. No second Caddy. |
| AAA | RADIUS Access and Accounting | FreeRADIUS UDP 1812/1813. Public DNAT for tier B (after PR 11) and for not-yet-moved routers. Tunnel DNAT for tier A. |
| Management | WireGuard, RouterOS API, CoA | UDP 51820 and hub-agent. Hub-agent has no host port. `docker-compose.openship-wireguard.yml` publishes only `51820:51820/udp`. |

### Tenancy

```mermaid
flowchart TB
  org[organizations]
  site[sites]
  router[routers managed MikroTik]
  radio[router_access_points bridged radio]
  nasrow[nas RADIUS client]
  ent[entitlements e_uuid]
  org --> site
  site --> router
  site --> nasrow
  router --> radio
  router --> nasrow
  site --> ent
  ent --> rad[radcheck / radreply / radacct]
```

A login's scope is `entitlements.site_id`. `entitlements.router_id` remains the router that sold or redeemed the grant when the NAS is a managed router. It is no longer an authentication boundary. `session_bindings.nas_id` keeps its foreign key to `routers`. The external-NAS PR adds `session_bindings.nas_row_id` rather than retargeting that foreign key.

`sites` today has no status and no slug (`000001`, branding in `000007`, media in `000026`). After this design:

- `sites.portal_slug` is unique, same format as `routers_portal_slug_format` (`^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$`, the same expression as `portalSlugRE` in `fleet/service.go`, length 3–64).
- `sites.status` is `active` or `suspended`. Existing rows backfill `active`.
- `sites.live_at` is the first observed Accounting-Start. Null means the setup card is not done. Payment intents are refused only when `SYNTROPY_REQUIRE_SITE_LIVE` is on.

**Slug function.** One function, used by `CreateSite` and by public create. Lowercase the name. Replace every rune outside `[a-z0-9]` with `-`. Collapse repeated hyphens. Trim hyphens. If the result is shorter than 3 characters, prefix `site` (`"A"` → `sitea`, empty → `site`). The base is at most 59 characters so that `-` plus 4 hex digits still fits in 64, and the trim must not leave a trailing hyphen. On unique-index conflict, append `-` and 4 hex digits using that trimmed base. `CreateSite` calls this. It no longer inserts a site with a null slug. Public create always inserts one site: the name is `first_site_name` when that is non-empty, otherwise the org name. Today public create inserts a site only when `first_site_name` is non-empty (`onboard/service.go`).

Portal resolution order in `ResolveRouterBySlug`'s replacement, `ResolvePortal`:

1. `sites.portal_slug = $1` and `sites.status = 'active'` and the org is `active`.
2. Else `portal_slug_redirects.slug = $1` → the site slug. The web issues a redirect. The API also accepts the old slug for one release and returns `canonical_slug`, so a captive browser that does not follow a redirect from an intermediate host still loads.
3. Else 404. Do not guess, except the existing `LegacyCaptiveSlug` (`main`) / `SoleRouterSlug` behaviour, which moves with the resolver: if the requested slug is `main`, it did not match, and the deployment has exactly one active site, use that site. More than one site is not guessed.

`ResolvePortal` then picks a router for callers that still need `payment_intents.router_id` (`NOT NULL` until `000059`):

| Non-disabled routers on the site | Request identified a NAS | Result |
| :--- | :--- | :--- |
| 0 | either | Site context, router nil. Payment create returns 409 `NO_NAS`. Voucher redeem sets `entitlements.site_id` and leaves `router_id` null. |
| 1 | either | That router. |
| Many | yes, and it is a router of this site | That router. |
| Many | no | Payment and other commercial FKs write the oldest non-disabled router's id. That id is not the authentication boundary. List and connect queries filter `entitlements.site_id`. Customer-account connect does not 409 because the site has more than one router. |

The same resolver replaces `ResolveRouterBySlug` in `portal/handler.go`, `portal/captive.go`, `payments.Service` intent create, `payments.RecoverByRouterPhone`, `customeraccounts.Service.routerBySlug`, and `agents.Service` redeem. Phone recovery joins `sites.portal_slug` or `portal_slug_redirects`, then every payment intent whose router belongs to that site, not one `routers.portal_slug`. `customeraccounts/resources.go` stops filtering `e.router_id = $4` for listing access; it filters `e.site_id`. A RouterOS action that needs a router id uses the table above. `rsc.go` `writeCapportLease` receives the site slug. A one-router site keeps its current slug, so existing golden URLs such as `/v1/captive/lab-gate` stay when that slug was the router's.

### Authorize policy

`NAS-Identifier` in the packet is compared to the NAS we already authenticated as a client. It is not how the client is authenticated.

The character class is the allocator, extracted once:

```go
// FormatNasIdentifier is the only allocator. The expression is the one
// CreateRouter already ships. The first 12 characters of a UUID string
// contain one hyphen, so the result is syn- plus 11 hex digits.
func FormatNasIdentifier(id uuid.UUID) string {
    return fmt.Sprintf("syn-%s", strings.ReplaceAll(id.String()[:12], "-", ""))
}
```

`CreateRouter` and tier B registration both call it. A test parses `a1b2c3d4-e5f6-7890-abcd-ef1234567890`, expects `syn-a1b2c3d4e5f`, and expects `^syn-[0-9a-f]{11}$` to match `FormatNasIdentifier` for a set of random UUIDs. The test does not build the string by hand as `syn-` plus 12 hex digits.

`syntropy_radius` cannot read `organizations` or `entitlements` (migrations `000024` and `000035`). The function is `SECURITY DEFINER`, owned by the migration role, `search_path = public`. `EXECUTE` is granted with the same `rolname ~ '^syntropy[-_]radius'` loop, and the same migration revokes `PUBLIC`. No `SELECT` grant on app tables.

```sql
-- Called only after unlang has rejected a NAS-Identifier outside
-- ^syn-[0-9a-f]{11}$. User-Name is passed as %{SQL-User-Name}.
CREATE OR REPLACE FUNCTION syntropy_site_authorize(
    p_username text,
    p_nas_identifier text,
    p_src inet
) RETURNS boolean
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = public
AS $$
DECLARE
    v_site uuid;
    v_org_status text;
    v_site_status text;
    v_legacy boolean;
BEGIN
    IF p_username IS NULL OR p_username = '' OR p_nas_identifier IS NULL THEN
        RETURN false;
    END IF;
    IF p_nas_identifier !~ '^syn-[0-9a-f]{11}$' THEN
        RETURN false;
    END IF;

    -- Specific row: nasname is host text with no mask (10.0.0.2, not 10.0.0.2/32).
    -- The 0.0.0.0/0 row is legacy and is not a site.
    SELECT n.site_id,
           false,
           o.status,
           COALESCE(s.status, 'active')
      INTO v_site, v_legacy, v_org_status, v_site_status
      FROM nas n
      LEFT JOIN organizations o ON o.id = n.org_id
      LEFT JOIN sites s ON s.id = n.site_id
     WHERE position('/' IN n.nasname) = 0
       AND host(n.nasname::inet) = host(p_src)
       AND n.nas_identifier = p_nas_identifier
     LIMIT 1;

    IF NOT FOUND THEN
        IF NOT EXISTS (SELECT 1 FROM nas WHERE nasname = '0.0.0.0/0') THEN
            RETURN false;
        END IF;
        SELECT r.site_id, o.status, COALESCE(si.status, 'active')
          INTO v_site, v_org_status, v_site_status
          FROM routers r
          JOIN organizations o ON o.id = r.org_id
          JOIN sites si ON si.id = r.site_id
         WHERE r.nas_identifier = p_nas_identifier
           AND r.status <> 'disabled'
         LIMIT 1;
        IF NOT FOUND THEN
            SELECT n.site_id, o.status, COALESCE(si.status, 'active')
              INTO v_site, v_org_status, v_site_status
              FROM nas n
              JOIN organizations o ON o.id = n.org_id
              JOIN sites si ON si.id = n.site_id
             WHERE n.nas_identifier = p_nas_identifier
               AND n.nasname <> '0.0.0.0/0'
             LIMIT 1;
        END IF;
        IF NOT FOUND THEN
            RETURN false;
        END IF;
        v_legacy := true;
    END IF;

    IF v_org_status IS DISTINCT FROM 'active' THEN
        RETURN false;
    END IF;
    IF v_site_status IS DISTINCT FROM 'active' THEN
        RETURN false;
    END IF;
    IF v_legacy AND v_site IS NULL THEN
        RETURN false;
    END IF;

    RETURN EXISTS (
        SELECT 1
          FROM entitlements e
         WHERE e.radius_username = p_username
           AND e.site_id = v_site
           AND e.status IN ('active', 'grace')
    );
END;
$$;

REVOKE ALL ON FUNCTION syntropy_site_authorize(text, text, inet) FROM PUBLIC;
-- plus the 000024/000035 EXECUTE grant to syntropy_radius in the same file.
```

Until tier A inserts per-peer `nas` rows, every production packet hits the legacy branch. That branch is the step-1 policy: the packet's `NAS-Identifier` must name a router on the entitlement's site, and the org and site must be `active`. A stolen platform secret can still forge `NAS-Identifier`. That is the current exposure. It ends when the `0.0.0.0/0` row is deleted and the static client is gone, because the function then returns false unless the source IP is that NAS's row and the identifier matches it.

Unlang lives in `deploy/radius/raddb/policy.d/syntropy-site-authz`. The section name is `syntropy_site_authz`. The call in the default site's `authorize` section is a positive module call, after `sql`, with no leading dash. `insert_into_authorize` in `docker-entrypoint.sh` inserts at the top of `authorize` and is how `-sql` and `-expiration` get there. Do not use it for this policy. A dashed `-syntropy_site_authz` ignores module `fail` and must not satisfy the startup check. Extend the checker with a separate predicate that matches `^[[:space:]]+syntropy_site_authz[[:space:]]*(#.*)?$` on a line after the `sql` or `-sql` line. `has_module_call`'s `-?` does not count as success for this name. The entrypoint fails the container start when that undashed call is missing. `reject` is still honoured if someone later adds a dash; the dash is forbidden because `fail` would be swallowed and because the checker would otherwise lie.

Enforce form:

```
syntropy_site_authz {
    if (&NAS-Identifier !~ /^syn-[0-9a-f]{11}$/) {
        update reply {
            &Reply-Message := "Unknown NAS"
        }
        reject
    }
    if ("%{sql:SELECT syntropy_site_authorize('%{SQL-User-Name}', '%{NAS-Identifier}', '%{Packet-Src-IP-Address}'::inet)}" != "t") {
        update reply {
            &Reply-Message := "Site authorization failed"
        }
        reject
    }
    updated
}
```

`Packet-Src-IP-Address` is set by the server from the socket, not from a NAS attribute. The identifier is restricted to the allocator class before it is interpolated, and the function checks the class again. `SQL-User-Name` is the escaped username `rlm_sql` already uses in `simul_count_query`. Do not interpolate raw `%{User-Name}`.

Shadow form, the PR 2 image: the same conditions write one stdout line `site_authz_would_reject` via linelog and fall through with `updated`. They do not `reject`. The operator reads `docker logs` on the radius container. `internal/metrics` is atomic counters on the API (`AuditWriteFails` and little else) and is not the gate. A would-reject on every live login means the class does not match `FormatNasIdentifier`, or `entitlements.site_id` was not backfilled, or the identifier does not match a router of that site. Fix the data or the class before enforce. Do not read it as a bad `site_id` alone.

`Expiration`, `Simultaneous-Use`, and `radreply_auth` stay where they are. `patch-sql-queries.sh` keeps `authorize_reply_query` pointed at `radreply_auth` (migration `000033`). The site function does not replace that view. Order in `authorize`: `preprocess`, `chap`/`pap` as the stock site has them, `sql` (checks and the reply view), `syntropy_site_authz`, `expiration`, `session` (`sql`). Rejecting in `syntropy_site_authz` after `sql` means a wrong site never receives `Access-Accept`.

`simul_count_query` counts `DISTINCT callingstationid`, excludes the current `Calling-Station-Id`, and uses a 90-second window. The same MAC on a second NAS of the site is inside that limit, so Access-Accept succeeds while the first session is still open. On that accept, when `secretForNAS` has a path to the router stored on `session_bindings` (`nas_id` / `wg_coa_target_ip`), enqueue one `coa_disconnect` for the previous open `radacct` row. When it has no path, do not enqueue a retry loop. The previous session runs until `Session-Timeout` or `CloseStale` (4 minutes). For one MikroTik with bridged radios the binding's router is the right box. For two external APs, v1 has no CoA path (`coa_available` false). `refreshOpenUsage` keeps summing every open row, so the quota double-count lasts until the old row stops. Refunds use the same worker and the same `secretForNAS` rule.

`radiuswriter.ProcessProvision` keeps deleting `radcheck` for the username and reinserting `NAS-Identifier ==` in the shadow image, in the same transaction. The enforce deploy (PR 3) stops the reinsert. A renewal, upgrade, or re-provision on the shadow image therefore still leaves the check row in place. Deleting existing check rows is a job in the enforce deploy, not a statement in `up.sql`, and not a side effect of the shadow image. See [Live-site migration](#live-site-migration).

The entrypoint writes `/tmp/syntropy-site-authz` with `shadow` or `enforce` before it execs FreeRADIUS. `healthcheck.sh` writes the same file at the top of the script, before the `/tmp/syntropy-aaa-probe.ok` early return. A write placed after that return does not run on the steady-state tick. The delete job reads the file inside the radius container and runs only when the contents are `enforce`.

### Client tiers on one FreeRADIUS

```mermaid
flowchart TD
  pkt[Access-Request]
  pkt --> spec{Most specific client}
  spec -->|source in 10.0.0.0/24| dyn[dynamic_tunnel lifetime 0]
  spec -->|any other IPv4, while syntropy-cgnat exists| legacy[Static platform secret]
  dyn --> row{syntropy_radius_client returns a secret?}
  row -->|yes| orgsec[Org secret, MA required]
  row -->|no| drop[Packet discarded. No client added]
  legacy --> authz[syntropy_site_authorize legacy branch]
  orgsec --> authz
```

**Tier A — managed MikroTik.** `nas.nasname` is `host(routers.wg_allowed_ip)`, text with no mask (`10.0.0.2`, never `10.0.0.2/32`). `secret` is the decrypted org secret, the same string `Bootstrap` writes into the `.rsc`. `nas_identifier` is the router's existing value from `FormatNasIdentifier`. `type` stays `other`. `nas.shortname` is that `syn-…` identifier so it stays unique under `idx_nas_shortname`. The FreeRADIUS dynamic client's shortname is the source IP, set in unlang, and is not this column. `require_message_authenticator` is yes on the dynamic network stanza. CoA target for a managed router stays the tunnel address, UDP 3799, hub-agent, with `secretForNAS`.

`enroll.go` `enrollNetContext` and `service.go` `Bootstrap` today do:

```go
nc.radiusSecret = strings.TrimSpace(s.radiusSecret)
if !ShouldUsePlatformRADIUS(nc.radiusSecret) {
    nc.radiusSecret = base64.RawURLEncoding.EncodeToString(secretBytes)
}
```

Replace that with the org-secret branch only when `SYNTROPY_TIER_A_ENROLL` is on. `EnsurePlatformNAS` still writes `SYNTROPY_RADIUS_SECRET` onto the legacy `0.0.0.0/0` row until PR 11. It is not the secret source for a router script. A tier-A bootstrap upserts `nas` where `nasname = host(wg_allowed_ip)`. It does not change `nas.secret` on a live router to the org secret and then CoA with that secret in the same step. `secretForNAS` waits for `radius_client_seen`.

**Tier B — stable public IPv4.** One `nas` row. `nasname` is that address in host form, no mask. Unique secret generated the same way as the org secret (32 random bytes, base64 RawURL, truncated to 64 characters). Shown once in the create response. Not mailed. `nas_identifier` comes from `FormatNasIdentifier` on a new UUID, so the class does not grow. Owner types that identifier into the AP. `login_hosts text[]` holds the controller hosts the browser may POST to. `vendor` is `mikrotik`, `omada`, `generic`, or `unifi` (unifi cannot finish in the form PR). `coa_address` may be stored. `coa_available` in the API response is false. v1 does not send CoA to it.

The handler rejects any address that is not a single public IPv4 unicast. The rejected ranges, checked in the handler next to the parse, are:

- not IPv4, including every IPv6 address (`Packet-Src-IPv6-Address` is a different attribute and v1 does not read it)
- `0.0.0.0/8`
- `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`
- `100.64.0.0/10` (CGNAT, RFC 6598). This is the space the managed fleet already sits in. It is not a tenant's stable public identity. The first registrant of a carrier address would otherwise hold the secret for everyone behind it
- `127.0.0.0/8`
- `169.254.0.0/16`
- `224.0.0.0/4` multicast
- `240.0.0.0/4` and `255.255.255.255`
- an address already stored in `nas.nasname`

**Tier C — no stable IP and no tunnel.** `POST` returns 422 `NAS_TIER_UNSUPPORTED`. No row. The error text names the later options in order: RadSec, or a WireGuard peer that makes the device tier A, or refuse. It must not offer the platform secret or a `0.0.0.0/0` row.

**Dynamic clients.** Copy the image's `raddb/sites-available/dynamic-clients` (FreeRADIUS 3.2.8; the file is not in this repo) into `deploy/radius/raddb/sites-available/dynamic-clients`. Delete examples 1–3. Example 1 sets `FreeRADIUS-Client-Secret = "testing123"` and the section ends in an unconditional `ok`. Leaving either of those in a world-reachable virtual server is a client whose secret is `testing123`, or a client added for every probe. The authorize request is empty. There are no request attributes. The only useful value on IPv4 is `Packet-Src-IP-Address`. `Packet-Src-IPv6-Address` is separate and unused in v1. If authorize does not return `ok`, the new client is ignored and the packet is discarded. A dynamic network must have a netmask; an IPv4 `/32` is not allowed, so peers are not each a dynamic network. The server adds one new client per second and that limit cannot be changed. Enable the virtual server with a Dockerfile symlink `sites-available/dynamic-clients` → `sites-enabled/dynamic-clients`. The existing symlink for `sql` is `mods-enabled` and does not enable a virtual server. The virtual server name is `dynamic_clients`, matching the `dynamic_clients = dynamic_clients` reference.

The lookup function returns a secret or no row. It does not return `nasname`. Mapping `nasname` of the fallback row onto `FreeRADIUS-Client-IP-Address` would define a catch-all client. Mapping `shortname` `syntropy-cgnat` onto every source would collide with `idx_nas_shortname` and with the static client.

```sql
CREATE OR REPLACE FUNCTION syntropy_radius_client(src inet)
RETURNS TABLE (secret text)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = public
AS $$
    SELECT n.secret
      FROM nas n
     WHERE position('/' IN n.nasname) = 0
       AND host(n.nasname::inet) = host(src)
     LIMIT 1
$$;

REVOKE ALL ON FUNCTION syntropy_radius_client(inet) FROM PUBLIC;
```

No `OR nasname = '0.0.0.0/0'` branch. Unknown IPs return no row.

Unlang in the copied virtual server, and nothing else in `authorize`:

```
server dynamic_clients {
    authorize {
        if (!&Packet-Src-IP-Address) {
            noop
        }
        else {
            update control {
                &FreeRADIUS-Client-IP-Address := "%{Packet-Src-IP-Address}"
                &FreeRADIUS-Client-Shortname := "%{Packet-Src-IP-Address}"
                &FreeRADIUS-Client-Secret := "%{sql:SELECT secret FROM syntropy_radius_client('%{Packet-Src-IP-Address}'::inet)}"
                &FreeRADIUS-Client-NAS-Type := "other"
            }
            if (&control:FreeRADIUS-Client-Secret && &control:FreeRADIUS-Client-Secret != "") {
                ok
            }
            else {
                noop
            }
        }
    }
}
```

`clients.conf` from the tier-A PR through the day before PR 11:

```
client localhost {
    ipaddr = 127.0.0.1
    secret = @RADIUS_SECRET@
    require_message_authenticator = yes
    limit_proxy_state = yes
    nastype = other
    shortname = localhost
}

client syntropy-cgnat {
    ipaddr = 0.0.0.0/0
    secret = @RADIUS_SECRET@
    require_message_authenticator = yes
    limit_proxy_state = yes
    shortname = syntropy-cgnat
}

# More specific than syntropy-cgnat, so tunnel packets hit this network
# and the virtual server runs. Public packets stay on syntropy-cgnat.
client dynamic_tunnel {
    ipaddr = 10.0.0.0/24
    dynamic_clients = dynamic_clients
    lifetime = 0
    require_message_authenticator = yes
    limit_proxy_state = yes
}
```

`lifetime = 0` keeps a learned peer until the process restarts. It does not re-add every peer every 300 seconds at one client per second. A secret change or a tier B IP change is not live until FreeRADIUS restarts, or that one cached client is dropped, and the NAS has the new secret or the new address. The UI says the new secret is not live during that window. Do not publish the FreeRADIUS control socket. Do not set `lifetime = 300`. After a restart each new peer, and later each new tier B address, is learned at one per second. Document that delay in the tier-A runbook.

`require_message_authenticator` on the network stanza applies to dynamic clients unless `FreeRADIUS-Client-Require-MA` overrides it. Do not override it.

The localhost client keeps the platform secret for `radtest` from inside the container. It is not installed on any router.

The entrypoint refuses to start if `dynamic-clients` contains `testing123`, or if any client has both `ipaddr = 0.0.0.0/0` and `dynamic_clients =`. It does not refuse the pair "static `syntropy-cgnat`" plus "dynamic `10.0.0.0/24`". That pair is the rollout.

**Tunnel forwarding.** Add to `ensure-wireguard.sh`, in the wireguard network namespace, next to the existing public DNAT:

- `route_localnet` is only for the public `127.0.0.1` DNAT. Do not send tunnel RADIUS through it.
- In the `syntropy-os-wireguard` namespace, DNAT UDP `dpt 1812` and `1813` destined to `10.0.0.1` to the `radius` container IP on the OpenShip network. Resolve that IP at unit start from Docker DNS (`radius`). Re-resolve on the unit's `ExecStart`, which already re-runs on boot.
- No `MASQUERADE` and no `SNAT` on this flow. No default route in this namespace.
- On the `radius` container, route `10.0.0.0/24` via the wireguard container's address on the OpenShip network. `syntropy-os-wireguard` is attached to the OpenShip network as alias `wireguard`, and hub-agent uses that container's netns, so this route is a real path.
- `ALLOWEDIPS=0.0.0.0/0` with `PEERS=0` stays a template for unused slots. The DNAT edit must not apply that value to hub peers. Peer `AllowedIPs` stay the `/32` from the API (ADR 0007).
- Acceptance test, from a router or `radclient` bound to a peer address: FreeRADIUS log shows `Packet-Src-IP-Address = 10.0.0.x`, not a `172.16` bridge address. If it shows the bridge address, revert the router to the public path. The static catch-all still answers that public path. The router change that points `address` at `10.0.0.1` waits until the source-preserving path works. Ship the forward path first, dark, while routers still use the public IP.

**CoA path by tier**

| Tier | Disconnect target | Secret |
| :--- | :--- | :--- |
| A, after `radius_client_seen` for that peer | hub-agent → tunnel address of the router the session is bound to (`session_bindings.wg_coa_target_ip`, else `host(routers.wg_allowed_ip)`), UDP 3799 | that `nas.secret` (org secret) |
| A, row written, router has not yet authenticated from `10.0.0.x` | same tunnel address if the tunnel is up | platform secret. The `.rsc` still has it until the atomic script load |
| B, any `coa_address` | none in v1 | `Session-Timeout` already on the accept. Response field `coa_available` is false |
| Legacy, not yet moved | the selling router's tunnel address, as `handleCoA` does today | platform secret |
| Same MAC, second NAS, previous session | the previous binding's router when that tier has a path | `secretForNAS` for that router. Otherwise no CoA |

`handleCoA`'s SELECT keeps reading the binding and the router. `secretForNAS` replaces `packetSecret()` on that request. The hub-agent uses the secret on the request body and does not learn a second global secret. A mismatch is silent: the router ACKs only the secret in its `/radius` entry.

`radius_client_seen` is written by unlang from `syntropy_site_authz` when the function returns true, via `syntropy_note_client_seen(identifier text, src inet)`, which upserts `(nas_identifier, src, seen_at)`. The function checks the 11-hex class and returns without writing otherwise. `REVOKE ALL FROM PUBLIC`. `EXECUTE` for `syntropy_radius` only. `secretForNAS` treats `seen_at` as the observation that the router has authenticated with the secret currently on its `nas` row. `radpostauth` is not a substitute; it has no source address.

**Reply attributes.** `BuildAccessReplyAttrs` writes one `radreply` set per username: `Session-Timeout`, `Idle-Timeout` 1800, `Acct-Interim-Interval` 60, `Mikrotik-Rate-Limit`, `Port-Limit` (equal to `shared_users`; it is a standard attribute, not a VSA), `Mikrotik-Group` for shared users 1..10, WISPr bandwidth, 64-bit byte caps, and `Class` = `entitlementID.String()`. Keep writing that full set for every vendor. Do not fork the function on `nas.vendor`. A login has to work on every NAS of the site, and those NAS devices can differ. The rows are per username.

The form-backhaul PR filters in unlang, after `sql` has loaded the reply, using the `nas` row for this packet's source address (legacy catch-all: the router's vendor, which is MikroTik). Drop reply attributes whose names start with `Mikrotik-`. Leave `Port-Limit`, `Session-Timeout`, `Idle-Timeout`, `Acct-Interim-Interval`, WISPr, byte caps, and `Class`. Unknown VSAs are not invented for Huawei or Aruba.

`radreply_auth` (`000033`) rewrites `Session-Timeout` and, past the fair-use threshold, `Mikrotik-Rate-Limit` from `package_snapshot->>'fup_rate_limit'`. The same PR extends that view so the same threshold rewrites `WISPr-Bandwidth-Max-Down` and `WISPr-Bandwidth-Max-Up`. Provision stores the bit values in the snapshot as `fup_wispr_down` and `fup_wispr_up`, computed with the existing `RateToWISPrBits`. When those keys are absent the view leaves the stored WISPr value. The filter can then drop `Mikrotik-*` and a non-MikroTik NAS still receives the fair-use rate. Until that view ships, fair use on a non-MikroTik NAS would be the rate captured at the previous accept only, which is why the filter and the view land together, before a second vendor is allowed to finish login.

**Accounting-On.** `radacct` has no `nasidentifier`. Do not add one, and do not filter a query on it. The stock `accounting-on` statement in `queries.conf` matches `nasipaddress` only. `patch-sql-queries.sh` replaces that statement with a no-op (`SELECT true WHERE false`, or deletes the query) so it cannot run. Accounting packets do not pass through the authorize class check. The implementation is two functions and unlang that chooses between them. There is no `UPDATE` in the unlang, and no query text that pastes `%{NAS-Identifier}` or `%{NAS-IP-Address}` into a `WHERE` clause.

```sql
-- Specific client. p_src is Packet-Src-IP-Address, which the server set.
-- Closes rows only when the NAS stored that same address in nasipaddress.
-- MikroTik often stores a LAN address, so this updates nothing and
-- CloseStale (4 minutes) is the backstop. No identifier argument.
CREATE OR REPLACE FUNCTION syntropy_accounting_on_specific(p_src inet)
RETURNS void
LANGUAGE sql
SECURITY DEFINER
SET search_path = public
AS $$
    UPDATE radacct
       SET acctstoptime = now(),
           acctterminatecause = 'NAS-Reboot'
     WHERE acctstoptime IS NULL
       AND nasipaddress = p_src;
$$;

-- Legacy catch-all. Re-checks the allocator class. Updates only usernames
-- whose entitlement site is the site of that router. A shared CGNAT
-- nasipaddress is not a predicate. If the class fails, updates nothing.
CREATE OR REPLACE FUNCTION syntropy_accounting_on_legacy(p_nas_identifier text)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
AS $$
BEGIN
    IF p_nas_identifier IS NULL OR p_nas_identifier !~ '^syn-[0-9a-f]{11}$' THEN
        RETURN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM nas WHERE nasname = '0.0.0.0/0') THEN
        RETURN;
    END IF;
    UPDATE radacct ra
       SET acctstoptime = now(),
           acctterminatecause = 'NAS-Reboot'
     WHERE ra.acctstoptime IS NULL
       AND ra.username IN (
            SELECT e.radius_username
              FROM entitlements e
              JOIN routers r ON r.site_id = e.site_id
             WHERE r.nas_identifier = p_nas_identifier
               AND r.status <> 'disabled'
               AND e.radius_username IS NOT NULL
       );
END;
$$;

REVOKE ALL ON FUNCTION syntropy_accounting_on_specific(inet) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_accounting_on_legacy(text) FROM PUBLIC;
```

Unlang in the accounting section, for `Accounting-On` and `Accounting-Off`:

- If a `nas` row exists whose host-form `nasname` equals `Packet-Src-IP-Address`, call `syntropy_accounting_on_specific` with that server-set address only.
- Else if `NAS-Identifier` matches `^syn-[0-9a-f]{11}$` and the `0.0.0.0/0` row still exists, call `syntropy_accounting_on_legacy` with that identifier. The function checks the class again.
- Else do nothing. A catch-all packet whose identifier fails the class closes no rows.

`CloseStale` (4 minutes) and `PurgeGhosts` stay. Interim stays 60 seconds because `simul_count_query` uses a 90-second window and the hotspot profile sets `radius-interim-update=1m` (`rsc.go`).

`acctsync.MarkSitesLive` runs next to `CloseStale` in the worker loop:

```sql
UPDATE sites s
   SET live_at = now()
 WHERE s.live_at IS NULL
   AND EXISTS (
        SELECT 1
          FROM entitlements e
          JOIN radacct ra ON ra.username = e.radius_username
         WHERE e.site_id = s.id
           AND ra.acctstarttime IS NOT NULL
   );
```

The `WHERE live_at IS NULL` makes it idempotent. A stopped session still counts: the site has already produced a start. A second statement covers a binding whose username is on `session_bindings` and whose `nas_identifier` matches a router of the site, for rows the entitlement join missed. It uses `session_bindings.nas_identifier` and `session_bindings.radius_username`. It does not read a `radacct.nasidentifier` column.

### Redirect adapter and portal finish

One function, `canonicalPortalQuery`, in `apps/web/src/lib/hotspot-login.ts` (or `portal-redirect.ts` next to it). The server-side twin is `payments.AllowedHotspotLogin`, which must accept the same host list. Both are wrong if only one is updated.

| Vendor field | Canonical |
| :--- | :--- |
| MikroTik `mac`, `ip`, `link-login`, `dst` or `link-orig` | `mac`, `ip`, `linkLogin`, `dst`. Finish `form`. |
| Omada external RADIUS `clientMac`, `clientIp`, `originUrl` or `redirectUrl`, `apMac` or `gatewayMac` | `mac`, `ip`, `dst`, `apMac`. `linkLogin` is `https://{host}/portal/radius/browserauth` only if `{host}` is on that NAS's `login_hosts`. Finish `form`. |
| UniFi `id`, `ap`, `url` | `mac`, `apMac`, `dst`. Finish `controller_api`. The form PR renders "this access point finishes login through its controller, which is not enabled yet". It does not POST the password anywhere. |

Unknown query keys are ignored. The site slug in the path is the venue. The NAS is the `syn-…` identifier if the AP put it on the query (document the parameter `nas` for vendors that can add a static argument) or the `apMac` the owner inventoried on the NAS row. If the redirect names no known NAS, `ResolvePortal`'s router table applies. Many routers and no NAS identity still sell against the site; the oldest router id is only the commercial FK while `payment_intents.router_id` is `NOT NULL`.

Payment intent creation uses that resolution. For a managed router, `payment_intents.router_id` stays that router. Redeem (`agents.Service.RedeemVoucher`) resolves the site slug, checks `vouchers.site_id` is null or equal to the site, and sets `entitlements.site_id` from the site. It still stores `router_id` when the NAS is a router.

**Omada finish.** HTML form POST, `application/x-www-form-urlencoded`, action `https://{controller}/portal/radius/browserauth`. Controller 5.3.1 and later. Cloud uses the regional host the owner registered, for example `euw1-api-omada-controller.tplinkcloud.com`. Do not call `/portal/radius/auth`. Field names move between 3.x, 4.x, and 6.x. The adapter keys off `nas.firmware_family` (`3`, `4`, `5+`), default `5+`, using the names in the research note. The exact body fields are copied from Omada document 13025 at implementation time and locked in a test fixture. This document does not invent them. The host allow-list is the control. v1 does not implement a CHAP finish alongside this form. Research prefers CHAP when a vendor form supports it; Omada's documented browser finish is this POST, and the allow-list is what keeps the password on a host the company registered. ADR 0014 still covers PAP for the managed MikroTik hop.

**UniFi, later PR.** `POST /v1/sites/{siteId}/clients/{clientId}/actions` with `AUTHORIZE_GUEST_ACCESS`, time, data, and rate limits, Network application 9.1 and later. API key sealed with a new AAD purpose `unifi_hotspot` in `kms/aad.go`, same envelope columns as payment secrets. Do not store the controller admin password when a key exists. The controller URL must resolve to a public address or to an address in the hub subnet. An RFC1918 controller that is not on the tunnel is a 422 `CONTROLLER_UNREACHABLE`. Legacy `authorize-guest` on `/api/s/{site}/cmd/stamgr` is not the first implementation.

**Walled garden and option 114.** Managed bootstrap already installs a garden (`rsc.go`) and already emits DHCP option 114 per lease via `writeCapportLease`. After site slugs, that URL uses the site slug: `{scheme}://{portalFQDN}/v1/captive/{siteSlug}`. The external-NAS setup card and the registration response both include that captive API URL and list it as the option-114 value. The card also lists `syntropy.com.ng`, `api.syntropy.com.ng`, the payment hosts for providers that org has enabled (`gateway.Paystack`, `gateway.Monnify`, `gateway.Opay`), and DNS. Not the AP management address. `acctsync.MarkSitesLive` sets `sites.live_at`. The UI does not treat a null `live_at` as a hard stop unless `SYNTROPY_REQUIRE_SITE_LIVE` is on, and that flag is not turned on by the form PR.

**WISPr.** `login.html` already emits `LoginURL`. Keep it on the external portal response. No Ruckus-specific card in these PRs.

### NAS registration API

Authenticated, `auth.CanWriteOrg`, org `active`, site `active` and owned by the org. Mounted only when `SYNTROPY_EXTERNAL_NAS` is on. Startup refuses that flag while `clients.conf` still contains the static `syntropy-cgnat` client. A row inserted earlier would store a secret the public packet never uses, because most-specific matching leaves public IPv4 on the static client until PR 11.

`POST /v1/sites/{siteId}/nas`

```json
{
  "name": "Hall AP",
  "tier": "b",
  "vendor": "omada",
  "firmware_family": "5+",
  "public_ip": "102.89.1.20",
  "login_hosts": ["euw1-api-omada-controller.tplinkcloud.com"],
  "coa": { "address": "102.89.1.20", "port": 3799 },
  "ap_macs": ["aa:bb:cc:dd:ee:ff"]
}
```

`tier` other than `b` is 422. `public_ip` uses the IPv4 range list above. `login_hosts` are hostnames or IPs, no paths, no userinfo, at most 8. The create response is the only time `secret_once` is returned:

```json
{
  "id": 42,
  "nas_identifier": "syn-a1b2c3d4e5f",
  "secret_once": "<base64>",
  "radius": { "host": "syntropy.com.ng", "auth_port": 1812, "acct_port": 1813 },
  "portal_url": "https://syntropy.com.ng/p/hall",
  "captive_api_url": "https://syntropy.com.ng/v1/captive/hall",
  "dhcp_option_114": "https://syntropy.com.ng/v1/captive/hall",
  "require_message_authenticator": true,
  "coa_available": false,
  "walled_garden": ["syntropy.com.ng", "api.syntropy.com.ng"]
}
```

`coa_available` is false for every tier B row in v1. The admin UI does not render it as available. `GET` after create omits the secret. `POST /v1/sites/{siteId}/nas/{id}/rotate-secret` returns a new `secret_once` and updates `nas.secret`. With `lifetime = 0` the old secret stays in the FreeRADIUS client cache until a restart. The response tells the operator the new secret is not live until that restart and until the AP has loaded it. `PATCH` may replace `public_ip`, `login_hosts`, `coa`, and `ap_macs`. Replacing `public_ip` changes `nasname` to the new host form and deletes the old value in the same transaction. The previous IP remains a cached dynamic client until restart. The UI says so. It must not keep a second row.

Tier A is not this route. It remains `CreateRouter`, bootstrap, and enroll.

Audit actions: `nas.create`, `nas.secret_reveal`, `nas.secret_rotate`, `nas.update`, `nas.delete`. Metadata has ids and the new IP, never the secret. `slog` lines follow `accesslog.go`: `component=fleet`, no secret attribute.

### Signup state machine

```mermaid
stateDiagram-v2
  [*] --> Pending: public POST, mode public
  Pending --> Active: consume email token, set email_verified_at
  Pending --> Deleted: sweeper, age 7 days, no routers, no payments
  [*] --> Active: mode operator or activation
  Active --> Suspended: owner or platform admin
  Suspended --> Active: platform admin
  Active --> Deleted: existing delete path
```

`CreateOrganization` takes an explicit mode.

| Mode | Callers | Status | Mail | 503 `MAILER_NOT_CONFIGURED` |
| :--- | :--- | :--- | :--- | :--- |
| `public` | `POST /v1/onboarding/organizations` when the flag mounts it | `pending` | platform SMTP, token never in JSON | yes, this mode only |
| `operator` | `cmd/provision-admin`, `platformadmin.Seed` | `active`, `email_verified_at` and `terms_accepted_at` set | none | no |
| `activation` | `activation.Service.Redeem` | `active`, `email_verified_at` set. The code is the proof | none | no |
| `member` | signed-in second company | `active` if `users.email_verified_at` is set, otherwise `pending` and a verification mail | only in the pending branch | only in that pending branch |

`SYNTROPY_ALLOW_SIGNUP` remaining off unmounts the public route. It does not keep `CreateOrganization` on today's "always active, no mail" behaviour. Seed, provision-admin, and Redeem pass a mode. A test asserts Seed and Redeem insert `status = active` and that the mail sender is not called. Seed still discards the random password, tolerates `ErrConflict`, and re-reads the user. Login still requires `active`, which is why Seed and Redeem cannot insert `pending`.

Public form fields stay `CreateRequest`: org name, owner name, email, password (minimum 10, `orgs.Service.Create`), plus `terms_accepted` which must be true. Optional `first_site_name`, timezone always `Africa/Lagos` (already the column default). `Create` grows an optional `ExistingUserID` for `member` mode. When it is set, skip the `users` insert and the email uniqueness check, require the caller to be that user, and insert only the org and the membership. When it is not set, keep today's conflict on `users.email`.

`orgs.Handler.Create` today decodes `owner_email` and `owner_password` and calls `orgs.Service.Create`, which inserts a users row. Replace that method with the `member` handler. Do not mount the old one. Body is `{ "name", "first_site_name" }`. No password. The route is `POST /v1/orgs` for an authenticated member.

Public create:

1. Rate limit stays `ratelimit.New(10, time.Hour)` per IP in `onboard/handler.go`. Add a count of orgs created for that email in the last 24 hours, cap 3, checked before KMS and before mail.
2. Insert org with `status = 'pending'`, `terms_accepted_at = now()`. Seal the RADIUS secret as today. Do not return the plaintext.
3. Always insert one site, slug from the function above.
4. Insert `org_email_verifications` using `newCompleteToken`'s shape: 32 bytes, base64 RawURL, SHA-256 in `token_hash`, `expires_at` 24 hours, `consumed_at` null.
5. Send mail with the platform mailer. The link hits `POST /v1/onboarding/verify` with the raw token, or a web page that POSTs it. On success, one transaction sets `consumed_at`, `organizations.status = 'active'`, `users.email_verified_at = now()`, and `auth.Service.IssueForMember` as `Complete` already does.
6. The HTTP create response keeps `job_id` and `complete_token` for the existing poll routes. It does not include the email token. Lab (`ProductionLocked` false) may log the verify URL at `slog` level Info. Production must not.
7. If the mailer is not configured, public mode returns 503 `MAILER_NOT_CONFIGURED` and leaves the org `pending`. Do not put the token in the response. Do not set `SYNTROPY_ALLOW_SIGNUP=1` until the mailer has sent a message in staging. Operator and activation modes do not take this branch.

Resend: `POST /v1/onboarding/organizations/{orgId}/verification/resend`, authorized by the job capability token (`X-Onboarding-Token`) or by a session for that user. Three per hour per org. Invalidates the previous unused hash.

Sweeper, in the existing worker loop: delete orgs with `status = 'pending'` and `created_at < now() - interval '7 days'` and no routers and no payment intents. Cascades remove the membership. Delete the `users` row only when it has zero memberships left.

**What pending cannot do.** At the start of `CreateRouter`, `Bootstrap`, `EnrollEdge` issue, `packages.Service.Create`, payment-intent create, and `RedeemVoucher`: load `organizations.status` and return 403 `ORG_NOT_ACTIVE` unless it is `active`. The RADIUS function is the backstop if a row was written anyway.

**Suspend.** `POST /v1/orgs/me/suspend` for an owner, and the existing platform-admin surface for staff. One transaction: `status = 'suspended'`, delete `radcheck` and `radreply` for every `radius_username` of that org, enqueue `coa_disconnect` for each entitlement that has a CoA path (`secretForNAS` returns a target). Portal redeem and payment return 403. The RADIUS function returns false even if a password row survived. Resume is platform-admin only and does not restore deleted RADIUS rows; the owner re-issues vouchers. That is harsher than a router disable, and it is the point: a disabled router must not leave a password that still works.

**Mailer.** New `internal/mail.Sender` interface with `Send(ctx, to, subject, body)`. Production implementation is SMTP. Environment, in the OpenShip env store, not in `openship.json`:

| Variable | Meaning |
| :--- | :--- |
| `SYNTROPY_SMTP_HOST` | relay hostname |
| `SYNTROPY_SMTP_PORT` | default `587` |
| `SYNTROPY_SMTP_USERNAME` | AUTH username. Empty means no AUTH |
| `SYNTROPY_SMTP_PASSWORD` | AUTH password |
| `SYNTROPY_SMTP_FROM` | From address |
| `SYNTROPY_SMTP_TLS` | `starttls` (default), `tls` (implicit, typical port 465), or `none`. `ProductionLocked` refuses `none` |

Tenant `comms_credentials` are not used. No `docker.sock`. ADR 0008 is unchanged: signup writes rows and, in public mode, sends one email.

### Business rules that stay

| Rule | Where it stays |
| :--- | :--- |
| Username is `e_` + compact entitlement UUID for hotspot, `p_` for PPPoE (`radiuswriter.LoginUsername`, ADR 0006). Not the MAC, not the phone, not the voucher code. | Unchanged. |
| Voucher code is a lookup secret. RADIUS password is `randomPassword(16)` (`provision.go`, ADR 0012). | Unchanged. The code is scoped to the site, not to one NAS. |
| Money is integer kobo. Minimum package price stays 5000. Currency `NGN`. BYOK. | `packages.price_kobo`, ADR 0003, ADR 0005. |
| Full refund deletes `radcheck` and `radreply` and queues `coa_disconnect` in the same transaction. Partial refund does not. | `cutCoveredRefundAccess` in `payments/adjustments.go`. The worker uses `secretForNAS`. No path: the refund copy says the open session runs until `Session-Timeout`, and `CloseStale` may stop the accounting row in 4 minutes without kicking the radio. The ledger still records the refund. |
| Same MAC on another NAS of the site is inside `Simultaneous-Use`. | `patch-sql-queries.sh`. Previous open session is CoA'd when `secretForNAS` has a path; otherwise `Session-Timeout` or `CloseStale`. `refreshOpenUsage` sums every open row until one stops. |
| Grace caps: 300s default, 3 per MAC per hour, 5 per IP per hour, 10 per phone per day. Policy on `organizations.grace_policy`. Grace source does not close the payment intent (`provisionClosesIntent`). | `grace/service.go`. Grace and payment intents are rejected for a null `live_at` only when `SYNTROPY_REQUIRE_SITE_LIVE` is on, and while the org is not `active`. Test voucher redeem stays allowed. |
| Interim 60s. `CloseStale` 4 minutes. `simul_count_query` 90 seconds. Gigaword fold. `Class` echoed into `radacct`. | `attrs.go`, `patch-sql-queries.sh`, `class` on `radacct` in `000002`. |
| PAP on the open guest LAN for MikroTik. | ADR 0014. External NAS posts the form only to a registered host. v1 does not add CHAP. |
| Customer traffic is not routed through the VPS. | ADR 0007. Tier A does not add guest prefixes to `AllowedIPs`. `ALLOWEDIPS=0.0.0.0/0` on the container template is not a peer allow-list. |

### VPS

One OpenShip host. Edge owns 80/443. Postgres and the API are on the project network only. Hub-agent is not published. UDP 51820 is WireGuard. The hub private key lives on the volume `syntropy_os_wireguard_config`. `deploy/compose/backup.sh` does not copy that volume; it runs `pg_dump` and gzip. The tunnel PR adds a copy of the volume beside the dump, and a restore check that the server public key in the backup matches the live interface. Losing the volume means re-enroll. Peers cannot be rebuilt from Postgres alone.

Public UDP 1812/1813: the boot unit `syntropy-radius-publish.service` from `ensure-wireguard.sh` is the supported path on the SaaS host. The unit is installed on every run of the script, not only when `systemctl is-active` is false, so a hand-edited unit cannot drift. `WantedBy=multi-user.target`, `After=docker.service`. `openship.json` and `docker-compose.openship.yml` port bindings become `127.0.0.1:1812:1812/udp` and `127.0.0.1:1813:1813/udp`. `deploy/compose/docker-compose.yml`, `docker-compose.local.yml`, and `docker-compose.dokploy.yml` publish 1812 on all interfaces. They are not the SaaS host. This design does not rebind them. A health probe after boot sends a RADIUS Status-Server or a discarded Access-Request to the public IP and fails if the host returns ICMP unreachable. The 2026-10-18 outage is the test case.

FreeRADIUS pool in `mods-available/sql` stays:

```
start = 5
min = 5
max = 24
spare = 3
```

Dynamic-client queries use the same pool. Do not point the radius role at pgbouncer if the current DSN is direct to Postgres; leave the DSN alone.

TCP 2083 is not added to compose, `openship.json`, or the firewall in the PRs before RadSec.

`radacct` retention is unchanged by this design. The commercial counter is `entitlements.bytes_used` / `bytes_closed`. A later retention job can drop detail; it is not required to ship tiers.

### Schema

Next migration number is `000055` (`000054_access_point_management` is the latest). golang-migrate, paired `.up.sql` / `.down.sql`, embedded by `services/api/migrations/embed.go`. Grant pattern at the bottom of each file matches `000024` / `000035` for the radius role and the `syntropy_app` block used by earlier migrations. Every new function's migration includes `REVOKE ALL ON FUNCTION ... FROM PUBLIC` in the same file as the `EXECUTE` grant. Down migrations drop functions and new tables and leave new columns if dropping them would fail on data. State that in the PR.

**`000055_site_portal` (PR 1).** No change to `organizations.status`. No `syntropy_site_authorize`. No `DELETE FROM radcheck`.

```sql
ALTER TABLE sites
    ADD COLUMN portal_slug text,
    ADD COLUMN status text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'suspended')),
    ADD COLUMN live_at timestamptz;

ALTER TABLE sites
    ADD CONSTRAINT sites_portal_slug_format
    CHECK (portal_slug IS NULL OR portal_slug ~ '^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$');
CREATE UNIQUE INDEX sites_portal_slug_unique ON sites (portal_slug)
    WHERE portal_slug IS NOT NULL;

CREATE TABLE portal_slug_redirects (
    slug text PRIMARY KEY
        CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$'),
    site_id uuid NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    router_id uuid REFERENCES routers(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE packages ADD COLUMN site_id uuid REFERENCES sites(id);
-- 000002 declares UNIQUE (org_id, name, service_type) inline.
-- Confirm the name in pg_constraint (expected packages_org_id_name_service_type_key).
ALTER TABLE packages DROP CONSTRAINT packages_org_id_name_service_type_key;
CREATE UNIQUE INDEX packages_org_site_name_service_unique
    ON packages (org_id, site_id, name, service_type)
    WHERE site_id IS NOT NULL;
CREATE UNIQUE INDEX packages_org_name_service_null_site_unique
    ON packages (org_id, name, service_type)
    WHERE site_id IS NULL;
CREATE INDEX idx_packages_site ON packages (site_id) WHERE site_id IS NOT NULL;

ALTER TABLE vouchers ADD COLUMN site_id uuid REFERENCES sites(id);
CREATE INDEX idx_vouchers_site ON vouchers (site_id) WHERE site_id IS NOT NULL;

ALTER TABLE nas
    ADD COLUMN site_id uuid REFERENCES sites(id),
    ADD COLUMN nas_identifier text,
    ADD COLUMN tier text NOT NULL DEFAULT 'legacy'
        CHECK (tier IN ('legacy', 'a', 'b')),
    ADD COLUMN login_hosts text[] NOT NULL DEFAULT '{}',
    ADD COLUMN coa_address inet,
    ADD COLUMN coa_port int,
    ADD COLUMN vendor text,
    ADD COLUMN firmware_family text,
    ADD COLUMN ap_macs macaddr[] NOT NULL DEFAULT '{}';
```

`radsec` is not in this check. PR 10's `000060` extends it. An insert of `radsec` before that migration fails the check, which is what we want.

Backfill, in the same migration, after the columns exist, in this order:

- `entitlements.site_id` where it is null and `router_id` is not: `UPDATE entitlements e SET site_id = r.site_id FROM routers r WHERE e.site_id IS NULL AND e.router_id = r.id`.
- For each site, if it has exactly one non-disabled router, `sites.portal_slug = routers.portal_slug` when that slug is not taken. The live venue's URL does not change and no redirect is required.
- If it has several routers, the oldest router's slug becomes `sites.portal_slug`. The other slugs go into `portal_slug_redirects`.
- A router slug that was copied onto the site is not also a redirect.
- `packages.site_id`: if the org has exactly one site, set it. Otherwise leave null. The new partial unique indexes allow two sites to each have a package named `Daily`. A null `site_id` row keeps the old org-wide uniqueness.
- `vouchers.site_id`: if the org has exactly one site, set it. If the voucher has `redeemed_entitlement_id`, set it from that entitlement's `site_id` when the entitlement has one.
- `sites.live_at = now()` where `entitlements.site_id` equals the site and a `radacct` row has `username = entitlements.radius_username` and `acctstarttime IS NOT NULL`. Second pass: `session_bindings.radius_username` joined to `radacct.username`, and `session_bindings.nas_identifier` joined to `routers.nas_identifier` of that site. Do not reference `radacct.nasidentifier`.

Portal package list becomes `site_id = $site OR (site_id IS NULL AND org_id = $org)`. A null row and a site row can both be named `Daily` and both will list; new creates require `site_id`, so that overlap is legacy only. `packages.Service.Create` requires `site_id`. The admin client `apps/web/src/components/admin/create-package-dialog.tsx` and `create-package-sheet.tsx` send it, defaulting to the only site and requiring a choice when the org has several.

**`000056_site_authorize` (PR 2)** creates `syntropy_site_authorize`, `syntropy_accounting_on_specific`, `syntropy_accounting_on_legacy`, and `syntropy_note_client_seen`, the `radius_client_seen` table (`nas_identifier text PRIMARY KEY`, `src inet NOT NULL`, `seen_at timestamptz NOT NULL`), the `EXECUTE` grants, and `REVOKE ALL ... FROM PUBLIC` on each function. No `DELETE FROM radcheck`. The radius role gets no new table grants; it calls the functions.

**`000057_radius_client_fn` (PR 5)** creates `syntropy_radius_client(inet)`, the `EXECUTE` grant, and `REVOKE ALL ON FUNCTION syntropy_radius_client(inet) FROM PUBLIC`, plus:

```sql
CREATE UNIQUE INDEX nas_nasname_unique ON nas (nasname);
```

The migration aborts if any `nasname` has `count(*) > 1`. It does not drop rows. The only intended catch-all value is a single `0.0.0.0/0`. A test inserts `nasname = host('10.0.0.2/32'::inet)` which is the text `10.0.0.2`, calls `syntropy_radius_client('10.0.0.2')`, and expects that secret. The same test shows `nasname = '10.0.0.2/32'` does not match `host(src)`. Tier A writes the host form.

**`000058_signup_verification` (PR 6)** moves the status check here, out of the site-portal migration:

```sql
-- Confirm the name in pg_constraint before DROP. 000001's inline CHECK
-- is what Postgres names organizations_status_check.
ALTER TABLE organizations DROP CONSTRAINT organizations_status_check;
ALTER TABLE organizations ADD CONSTRAINT organizations_status_check
    CHECK (status IN ('pending', 'active', 'suspended', 'deleted'));

ALTER TABLE users ADD COLUMN email_verified_at timestamptz;
ALTER TABLE organizations ADD COLUMN terms_accepted_at timestamptz;

CREATE TABLE org_email_verifications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_org_email_verifications_org
    ON org_email_verifications (org_id)
    WHERE consumed_at IS NULL;
```

Operator and activation callers set `email_verified_at` and `terms_accepted_at` for the company they create. Do not backfill `email_verified_at` for every existing user. A signed-in legacy owner who creates a second org is `pending` until they verify. Operators who should not hit that can set the column for the known production owner in a one-shot, outside the migration.

**`000059_external_nas` (PR 8, the form PR)**

```sql
ALTER TABLE payment_intents ALTER COLUMN router_id DROP NOT NULL;
ALTER TABLE payment_intents ADD COLUMN nas_row_id int REFERENCES nas(id);
ALTER TABLE session_bindings ADD COLUMN nas_row_id int REFERENCES nas(id);
```

Exactly one of `router_id`, `nas_row_id` on new intents, enforced in the service layer. A `CHECK` is awkward because historical rows have only `router_id`. This migration also replaces `radreply_auth` so the fair-use branch rewrites the two WISPr attributes from `fup_wispr_down` and `fup_wispr_up` on `package_snapshot`, using the same threshold the view already uses for `Mikrotik-Rate-Limit`.

`nas.secret` stays plaintext. FreeRADIUS reads it. That is already true for the platform secret. The radius role's new privilege is `EXECUTE` on the functions, not a new table grant. `syntropy_app` already has broad grants from `000001` and `000029`; this design does not widen them.

**`000060_radsec_tier` (PR 10)** replaces the `nas.tier` check so the allowed values are `legacy`, `a`, `b`, and `radsec`. Confirm the constraint name in `pg_constraint` (the inline check from `000055`). No listener change in the migration itself.

### Live-site migration

The production shape this sequence is written for: one SQL and `clients.conf` client `0.0.0.0/0`, router-scoped portal slugs, vouchers whose `radcheck` contains one `NAS-Identifier == syn-` plus 11 hex digits. Do not assume there is only one router in the database. Cutting `NAS-Identifier` off before the policy is enforcing re-opens every password to every NAS that knows the platform secret.

1. Deploy `000055` and the web redirect. Slug backfill makes a one-router site keep its current URL. Multi-router sites redirect the non-canonical slugs. `radcheck` is untouched. Guests keep logging in. This step is reversible by routing `/p/{slug}` at routers again; the columns can stay. `SYNTROPY_REQUIRE_SITE_LIVE` stays off. Confirm `sites.live_at` on the live venue after the username backfill before anyone turns that flag on.
2. Deploy the radius image with `syntropy_site_authz` in **shadow**. The image still inserts `NAS-Identifier` check rows. `ProcessProvision` still puts the row back after its `DELETE`. Read `docker logs` on the radius container for `site_authz_would_reject`. A line on every live login is the 11-hex class, a missing `entitlements.site_id`, or a router mismatch. Fix that. Do not enforce. There is no delete job in this image.
3. Deploy the **enforce** image: radius flag defaults to `enforce`, and `ProcessProvision` stops reinserting `NAS-Identifier`. The old check rows are still in place, so FreeRADIUS ANDs them with the function. The live NAS keeps working. A second NAS of the same site still fails until step 4, because the check row is still there. That is acceptable for this step. Roll back by putting the policy back in shadow and restoring inserts; do not delete rows first. Tier A enrollment depends on this deploy, not on the shadow merge.
4. Run the delete job only after `docker exec` on the radius container shows `/tmp/syntropy-site-authz` equal to `enforce`, and a `radclient` from the operator network (localhost client) against a fixture user with no `NAS-Identifier` row returns Access-Accept when the identifier and site match, and Access-Reject when the identifier is a different site. The job is:

```sql
DELETE FROM radcheck
 WHERE attribute = 'NAS-Identifier'
   AND username IN (
        SELECT radius_username FROM entitlements WHERE radius_username IS NOT NULL
   );
```

Rollback insert, from `entitlements` and `routers`, if the policy mis-fires:

```sql
INSERT INTO radcheck (username, attribute, op, value)
SELECT e.radius_username, 'NAS-Identifier', '==', r.nas_identifier
  FROM entitlements e
  JOIN routers r ON r.id = e.router_id
 WHERE e.radius_username IS NOT NULL
   AND r.nas_identifier IS NOT NULL
   AND NOT EXISTS (
        SELECT 1 FROM radcheck c
         WHERE c.username = e.radius_username
           AND c.attribute = 'NAS-Identifier'
   );
```

5. Tier A forwarding is deployed and tested with one spare peer before any production router changes `address`. Then re-bootstrap the live router. Confirm Access-Request source `10.0.0.x` and a `nas` row whose `nasname` is `host(wg_allowed_ip)`. The public path still works for any router not yet moved, because `client syntropy-cgnat` is still in `clients.conf`. `syntropy_radius_client` does not fall back to `0.0.0.0/0`. CoA for that router uses the platform secret until `radius_client_seen` shows the peer address.
6. When every router that has had an Access-Request in seven days is on a specific `nas` row and sourcing from `10.0.0.x`, run PR 11: deploy the `EnsurePlatformNAS` no-op, prove a boot did not recreate the row, then `DELETE` the SQL row, then replace the static client with dynamic `0.0.0.0/0`. Unknown IPs then have no client. Signup may already be open (decision 8). This step is what makes a stolen old export useless, and it is what makes a tier B secret the secret FreeRADIUS actually checks.
7. Open signup only after step 5's code is in production (new scripts do not contain the platform secret) and the mailer works. Prefer to re-bootstrap the live router in the same window. Do not block the flag on step 6 if a router is stranded on the public path, and do not delete the catch-all while any live router still sources from the WAN. Do not enable `SYNTROPY_EXTERNAL_NAS` before step 6.

### Failure modes

| Failure | What the guest or operator sees | Severity | What we do |
| :--- | :--- | :--- | :--- |
| Tier B public IP changes and the owner updates `nasname` | The new IP is learned only after a FreeRADIUS restart, at one new client per second. The old IP keeps the cached client until that restart. | High for that venue, contained | UI says both facts. No fallback row. `lifetime` stays 0 so the tunnel fleet is not relearned every 300 seconds. |
| Tunnel down | Tier A Auth never arrives. Guest cannot log in. People already online depend on the last accept and `Session-Timeout`. Management API and CoA also fail. | High for that venue | Router keeps the public path only until it has been moved. After the move, the failure is honest. Do not silently rewrite the router back to the platform secret. Alert on `last_handshake_at` older than 2 minutes for a router whose `nas.tier = 'a'`. |
| Tunnel DNAT masquerades the source | The packet misses `10.0.0.0/24` and hits `syntropy-cgnat` with the platform secret, which the moved router no longer has. | Critical | The acceptance test on source IP is a merge gate for pointing a router at `10.0.0.1`. Wrong source means the router change does not ship. The static client stays. |
| Walled garden or option 114 missing the portal or a payment host | Portal never loads, or the payment spins, or the OS captive API stays `captive: true`. | High for sales | Setup card lists the captive URL and option 114. `live_at` stays null until a start is observed. Checkout is refused only after `SYNTROPY_REQUIRE_SITE_LIVE` is turned on, which waits for the live site's backfill. A test voucher is how the owner proves the path. |
| Garden too wide | Free internet before login. | High | Managed bootstrap does not gain extra hosts. External card lists the minimum. No "allow all" toggle. |
| Secret leaked from a tier A router | That org's NAS can be impersonated from the tunnel. | High, one org | Rotation writes a new org secret and re-bootstraps those routers. The cached dynamic client keeps the old secret until restart. The operator is told it is not live yet. Other orgs are unaffected once the catch-all is gone. |
| Secret leaked from a not-yet-moved router | Platform secret. Forged `NAS-Identifier` against any site the legacy branch still allows. | Critical while the catch-all exists | Same as today. The site function limits it to a real site's identifier, which the attacker can still set. Retire the catch-all. Signup does not distribute this secret. |
| Tier B secret disclosed | Anyone who can source from that IP can try passwords for that site, after the restart that loads the new cache. | High, one site | Rotate endpoint. Restart named in the response. Audit `nas.secret_reveal`. |
| CoA aimed at the org secret before the `.rsc` loads | Disconnect NAK. The session stays up. | Medium, one venue, during cutover | `secretForNAS` stays on the platform secret until `radius_client_seen.src` is the peer. |
| CoA has no path (tier B, or no observation) | Refund and quota disconnect do not kick the session. Next login fails because `radcheck` is gone. Open session runs until `Session-Timeout`. | Medium, say so in the UI | `coa_available: false`. Refund copy. No default route. No hairpin. |
| Same MAC, second NAS, no CoA path | Both sessions stay up. Quota sums both open rows. | Medium, from the second NAS onward | `Session-Timeout` and `CloseStale` (4 minutes). One CoA attempt only when a path exists. |
| Email token stolen from a mailbox | Attacker activates the org and is signed in as the owner. | High for that new tenant | Single-use, 24h, hashed at rest. Pending org has no NAS and no payment keys. |
| Pending org sweeper deletes a slow signup | Owner must register again. | Low | 7 days. Resend exists. |
| `read_clients` flipped back to yes | Duplicate client, BlastRADIUS flag fight, or a restart required for every NAS. | High | Leave the module flag `no`. The dynamic virtual server is the loader for the `/24`. |
| Dynamic `0.0.0.0/0` defined while `syntropy-cgnat` still exists | The dynamic network never runs. Public packets stay on the platform secret. | High, and silent | Entrypoint refuses that pair. Tier A uses `10.0.0.0/24`, which does run beside the static client. |
| `testing123` or a bare `ok` left in the copied virtual server | Every probe becomes a client, or becomes a client with a known secret, at one per second. | Critical | Examples 1–3 are deleted. `ok` only when the function returns a secret. Entrypoint greps for `testing123`. |
| Signup flag on before the enroll code changes | New company receives the platform secret in the `.rsc`. | Critical | Boot refuses `AllowSignup` when `RouterSecretIsPlatform` says `Bootstrap` would still copy `s.radiusSecret`. Tests in `enroll_test.go` lock it. |
| Public create's pending status applied to Seed or Redeem | Platform admin cannot log in (`status` must be `active`). Redeem's 503 releases the code and the next redeem is `ErrConflict` because the email was taken. | Critical on a locked host | Modes. Mailer 503 is public-only. Flag off is not the protection. |
| Host reboot drops public DNAT | Fleet-wide Access timeout, portal loop, as on 2026-10-18. | Critical, whole platform | `syntropy-radius-publish.service` enabled, OpenShip bindings are loopback, probe after boot. |
| Accounting-On from a shared CGNAT IP | Could close another tenant's open `radacct` rows if matched only on `nasipaddress`. | High | Stock query neutralised. Legacy path updates by entitlement site after the 11-hex class check. Specific path uses `Packet-Src-IP-Address` only. |
| `EnsurePlatformNAS` runs after the catch-all row was deleted | The next API boot inserts `0.0.0.0/0` again and a stolen platform secret works. | Critical | PR 11 deploys the no-op binary first. The DELETE aborts unless the running API reports `platform_nas=noop`. |
| Omada firmware uses different query names | Canonical fields empty, reconnect message, no login posted to the wrong host. | Medium | `firmware_family` on the NAS. Default `5+`. Log the raw keys at Info without logging a password. |

---

## API / Interface Changes

### Portal resolution

`GET /v1/portal/{slug}/packages` and the sibling portal routes keep their paths. The handler calls `ResolvePortal` instead of `ResolveRouterBySlug`. Response gains:

```json
{
  "canonical_slug": "hall",
  "site_id": "...",
  "live": true,
  "login_hosts": ["login.hotspot"],
  "items": []
}
```

`live` is true when `sites.live_at` is set. It does not by itself 409. Payment intent create returns 409 `SITE_NOT_LIVE` only when `SYNTROPY_REQUIRE_SITE_LIVE` is on and `live_at` is null, 409 `NO_NAS` when the site has zero non-disabled routers while `router_id` is still `NOT NULL`, and 403 `ORG_NOT_ACTIVE` when the org is not `active`.

When the slug is a redirect, the JSON still returns the site, and `canonical_slug` differs. The web page `apps/web/src/app/(portal)/p/[slug]/page.tsx` calls `redirect()` from `next/navigation` to `/p/{canonical_slug}` with the original query string preserved (`mac`, `ip`, `link-login`, `dst`, `code`). Printed voucher QRs that contain `/p/{oldRouterSlug}?code=` keep working.

`POST /v1/portal/redeem` body is unchanged (`code`, slug, mac). Slug may be a site slug or a redirect slug.

`GET /v1/captive/{slug}` uses the same resolver. Option 114 points at `/v1/captive/{siteSlug}`.

### Company registration

| Method | Path | Who | Change |
| :--- | :--- | :--- | :--- |
| POST | `/v1/onboarding/organizations` | public, only if the flag mounts it | Mode `public`. Org is `pending`. Response has no email token. |
| POST | `/v1/onboarding/verify` | public, token in body | New. Consumes the hash, activates, sets session cookies the same way `Complete` does. |
| POST | `/v1/onboarding/organizations/{orgId}/verification/resend` | job capability or session | New. |
| POST | `/v1/orgs` | signed-in member | Replaces the unmounted `orgs.Handler.Create`. Mode `member`. No `users` insert. No password. |
| POST | `/v1/orgs/me/suspend` | owner | New. |
| GET | `/v1/onboarding/signup-state` | public | Unchanged. Still the boolean the web uses. |

`provision-admin` stays `docker compose --profile tools run --rm provision-admin` and calls mode `operator`. `platformadmin.Seed` calls mode `operator`. `activation.Redeem` calls mode `activation`. None of those are mounted as a new HTTP route.

### Router script

`RadiusOnce.SecretOnce` is the org secret when `SYNTROPY_TIER_A_ENROLL` is on. `RadiusOnce.Server` is the hub tunnel IP when the peer exists. The `.rsc` sets `src-address` to the peer IP. `NasIdentifier` is unchanged and still comes from `FormatNasIdentifier`. Option 114 uses the site slug.

### External NAS

`POST/PATCH/GET /v1/sites/{siteId}/nas` and `POST .../rotate-secret`, as specified. No equivalent under `/v1/routers`. The flag stays off until PR 11 has removed the static catch-all.

### UniFi, later

`POST /v1/sites/{siteId}/nas/{id}/controller-authorize` is internal to the portal finish, not a browser call. The browser never sees the API key. Request from the portal server carries the entitlement id and the client MAC. The server calls the controller. Not in the form-backhaul PR.

---

## Data Model Changes

See [Schema](#schema). Summary of ownership after the migrations:

| Data | Scope key | Notes |
| :--- | :--- | :--- |
| Price list | `packages.site_id`, null only for legacy rows | Create requires site. Unique per site, and unique per org among null rows. |
| Voucher | `vouchers.site_id` | Redeem rejects a different site. Null legacy rows redeem on any site of that org until backfilled. Single-site orgs are backfilled. |
| Entitlement | `entitlements.site_id` required for new rows | Authorize joins on it. |
| RADIUS client | `nas.nasname` host-form source IP, no mask | Not `NAS-Identifier`. Not `0.0.0.0/0` as a tier the API creates. |
| Portal URL | `sites.portal_slug` | Router slugs redirect. |
| Org RADIUS secret | KMS envelope on `organizations`, plaintext only on the tier A `nas.secret` and in the one-time script | Never the platform secret for a new script. |
| Email proof | `org_email_verifications.token_hash` | SHA-256, single use. Public mode only. |
| Tunnel observation | `radius_client_seen` | Written by the radius policy. Gates `secretForNAS`. |

`payment_intents.router_id` stays `NOT NULL` until `000059`. Until then every selling NAS is a router, and a site with zero routers cannot open an intent (`NO_NAS`).

---

## Alternatives Considered

**Several `NAS-Identifier ==` rows, or a regex check item, instead of a site function.** FreeRADIUS ANDs multiple rows of the same attribute, which is the bug this design exists to remove. A regex large enough for every NAS of a site has to be rewritten on every registration, and it is still an attribute the NAS sets. Rejected.

**Keep `read_clients = yes` and restart FreeRADIUS on NAS registration.** The module file turned `read_clients` off on purpose. A restart drops in-flight accounting on a single process and races the live site. Dynamic clients are the stock FreeRADIUS 3.2 mechanism and do not need a restart to add a client. Rejected as the loader. A restart remains the way a `lifetime = 0` cache drops a rotated secret, and that restart is named.

**Remove the static `0.0.0.0/0` client in the tier-A PR and serve legacy routers by returning the `0.0.0.0/0` row from `syntropy_radius_client`.** Stock dynamic clients add one client per second, the authorize request is empty, and a returned `nasname` of `0.0.0.0/0` defines a catch-all. Every probe becomes a client while the function returns a row. Rejected.

**Most-specific client: keep the static catch-all, add a dynamic network only for `10.0.0.0/24`.** A static `0.0.0.0/0` blocks a dynamic network of the same width. It does not block `10.0.0.0/24`. Public 1812 stays up for routers not yet moved. The `/24` learns tier A peers with the org secret. The function returns no row for an unknown IP, so it never manufactures a client from the catch-all row. The `0.0.0.0/0` dynamic network waits until the static client is removed. **Adopted.** The product rule is unchanged: the API does not create a `0.0.0.0/0` tier (`NAS_TIER_UNSUPPORTED`, no row).

**One platform secret forever, isolation only by `NAS-Identifier`.** This is the current design. It is not tenant isolation. Any holder of the secret impersonates any NAS. Rejected as the end state. Kept temporarily as the static client and the legacy branch so the live site is not cut over in one reboot.

**Per-tenant FreeRADIUS or per-tenant VPS.** Contradicts ADR 0008 and ADR 0009, and the research answer is one deployment. A second FreeRADIUS later would be a second reader of the same database. Rejected for this design.

**RadSec as the first external-NAS transport.** It is the right CGNAT answer and it is a different listener, certificate story, and RouterOS secret (`radsec`). Shipping it inside the form-backhaul PR blocks external NAS on gear that already has a stable IP. Deferred to its own PR, after site authorization is enforced, with migration `000060` extending the tier check.

**Putting the email token in the create JSON response "until mail works".** That is an unauthenticated account-activation secret in a browser and in access logs. Rejected. The flag stays off until mail works.

**Signed-in second company inserts another `users` row with a plus-address, or mounts `orgs.Handler.Create`.** `users.email` is unique and `org_members` already models the relationship. The existing handler inserts a password and a second users row, which is the conflict this design removes. Rejected.

**Add `radacct.nasidentifier` so Accounting-On and `live_at` can filter on it.** The checked-in `CREATE TABLE` has no such column, and the stock accounting INSERT is what `patch-sql-queries.sh` leaves in place. A column that INSERT does not fill would match nothing. Rejected. Backfill joins `radacct.username`. Accounting-On uses the two functions above.

**Give the WireGuard namespace a default route so tier B CoA can leave.** That namespace would become a router, and a peer `AllowedIPs` wider than `/32` would pull guest prefixes onto the VPS (ADR 0007). Rejected. Tier B `coa_available` stays false. `Session-Timeout` enforces.

**`lifetime = 300` so a rotated secret dies without a restart.** The stock server relearns at one client per second. A five-minute lifetime puts the whole `/24` back in that queue. Rejected. `lifetime = 0`, and the operator is told that rotation waits for a restart.

---

## Security & Privacy Considerations

**Threat: cross-tenant RADIUS.** Client authentication is source IP plus secret (RFC 2865). Authorization is `syntropy_site_authorize`. The legacy catch-all is the hole. It is time-bounded by the rollout, and new companies do not receive its secret. BlastRADIUS controls stay: `require_message_authenticator = yes` and `limit_proxy_state = yes` on localhost, on `syntropy-cgnat`, and on `dynamic_tunnel`. No per-NAS downgrade in v1. The `clients.conf` comment that mentions pre-7.15 compat is historical; the file already requires the attribute. Do not reintroduce `no`.

**Threat: the secret-returning function.** `syntropy_radius_client` returns `nas.secret` and is `SECURITY DEFINER`. `REVOKE ALL ... FROM PUBLIC` is in the same migration as the grant. `search_path = public`. The radius role already has `SELECT` on `nas`; the function must not be an oracle for every other role. The same revoke covers `syntropy_site_authorize`, both accounting-on functions, and `syntropy_note_client_seen`.

**Threat: Accounting-On injection.** The stock query is neutralised. Unlang does not build an `UPDATE` string. The legacy function re-checks `^syn-[0-9a-f]{11}$` and updates by entitlement site. The specific function takes only the server-set source address.

**Threat: open redirect of the hotspot password.** `allowedHotspotLogin` and `AllowedHotspotLogin` remain the gate. Registered hosts are an allow-list on the NAS row, not a pattern. `.wifi` stays a public gTLD and is not a wildcard (the comment in both files). v1 does not add CHAP. The allow-list is the control for the form POST. ADR 0014 still covers the MikroTik PAP hop.

**Threat: signup abuse and locked-host lockout.** IP limit, per-email daily cap, pending status for public mode, 7-day delete, no platform secret in the export, mail token hashed and single-use. `SYNTROPY_ALLOW_SIGNUP` off means the public route is not mounted. Operator and activation modes stay `active` and do not call the mailer, so Seed and Redeem keep working on a locked host. The old `orgs.Handler.Create` is not mounted.

**Threat: secret in logs and in `nas`.** Do not log `secret`, `secret_once`, or the org secret. `nas.secret` is plaintext because `rlm_sql` requires it. The radius role can read it through the function and must not be granted the payment tables. API responses omit it after create. Rotation plus a named FreeRADIUS restart is the response to disclosure.

**Threat: CoA or RouterOS API exposed.** Hub-agent stays unpublished. CoA is not a public UDP 3799 on the VPS. Tier B CoA is not sent. No default route in the wireguard namespace. Peer `AllowedIPs` stay `/32`. `ALLOWEDIPS=0.0.0.0/0` on the linuxserver template is not applied to peers.

**Threat: CGNAT address registered as tier B.** `100.64.0.0/10` is rejected in the handler. A carrier address is not a tenant boundary.

**Threat: email verification as a tracking product.** The mail contains the org name and the link. It is not a marketing list. RADIUS accounting stays the session record the owner needs for a dispute. It is not sold.

**Privacy.** Audit org create, NAS registration, secret reveal, secret rotate, payment-key changes, refunds, and suspend. Those actions already have an audit table (`audit_logs`, plus `auditlog.RecordStandalone` used by `CreateRouter`). New actions use that helper. Do not put the token or the secret in `metadata`.

**PAP.** ADR 0014 stays for the MikroTik hop. External form POST is only to a registered host. Controller-API backhaul does not put the RADIUS password in the browser at all; that is why it is a separate PR rather than a flag on the form.

---

## Observability

The API logs with `slog` and `component`, the same shape as `platform/middleware/accesslog.go`. There is no Prometheus scraper in `internal/metrics` (atomic counters only). Do not add a metrics stack in these PRs.

Shadow review is an operator step: `docker logs` on the radius container, looking for `site_authz_would_reject`. Any line blocks the enforce image. It is not an API counter.

| Signal | Where | Alert |
| :--- | :--- | :--- |
| `site_authz_would_reject` / `site_authz_reject` | radius stdout via linelog. Enforce rejects also land in `radpostauth.reply`. `radpostauth` has no source IP | any would-reject line during shadow blocks enforce |
| `/tmp/syntropy-site-authz` | written by the entrypoint at start, and by `healthcheck.sh` before the probe-cache return | delete job runs only when the file says `enforce` |
| `radius_src` `10.0.0.x` versus public | FreeRADIUS client log after tier A | a tier A router's requests still arriving from a public IP means the script or the route is wrong |
| `radius_client_seen.seen_at` | table written by the policy | page if a tier A bootstrap has no row from the peer IP after 10 minutes |
| Handshake age | existing `routers.last_handshake_at` | older than 2 minutes on `tier = a` |
| Public 1812 after boot | `syntropy-radius-publish.service` result plus a probe | probe failure is paging, same severity as the 2026-10-18 outage |
| `ORG_NOT_ACTIVE` on portal routes | access log status 403 | informational |
| Mailer errors | `component=onboard` | any production failure while the public flag is on. Operator and activation modes do not send |
| `AuditWriteFails` | existing counter | already intended to be alerted |

Accounting proof for a company, from the research, becomes a support query and not a new service: Access-Request source matches the `nas` row, Accounting-Start / interim / Stop carry `Class` equal to the entitlement id, CoA clears the session when `secretForNAS` has a path, a suspended org's Access-Request is Reject.

---

## Rollout Plan

Feature flags, all default off except where noted:

| Flag | Meaning | Default |
| :--- | :--- | :--- |
| `SYNTROPY_SITE_AUTHZ` | `off`, `shadow`, `enforce` inside the radius container. The API reads the same name before it stops inserting `NAS-Identifier` | `shadow` on PR 2. `enforce` only on the PR 3 image |
| `SYNTROPY_TIER_A_ENROLL` | bootstrap/enroll write the org secret and the tunnel address | off until the source-IP test passes |
| `SYNTROPY_ALLOW_SIGNUP` | mount public create | off on production until the enroll flag is on and the mailer is configured. Does not change Seed, Redeem, or provision-admin |
| `SYNTROPY_EXTERNAL_NAS` | mount `POST /v1/sites/{id}/nas` | off. Startup refuses it while static `syntropy-cgnat` is still in `clients.conf` |
| `SYNTROPY_REQUIRE_SITE_LIVE` | 409 `SITE_NOT_LIVE` when `live_at` is null | off until the operator confirms the live site's `live_at` after the `000055` backfill |

Order is the PR plan. Signup does not open before tier A enrollment. External NAS does not authenticate before site scope is enforced, and its flag does not go on before the static catch-all is removed. Customer traffic stays off the VPS.

Rollback:

- Portal slugs: web can resolve routers again; redirects are additive.
- Site authz: set the radius flag back to `shadow` and restore `NAS-Identifier` rows with the insert in [Live-site migration](#live-site-migration). The shadow image still knows how to write the check row.
- Tier A for one router: re-bootstrap with the tunnel address reverted and the platform secret only if `syntropy-cgnat` still exists. If it does not, fix the tunnel. Do not recreate `0.0.0.0/0` as a convenience.
- Signup: set `SYNTROPY_ALLOW_SIGNUP=0` and redeploy the API. The public route is unmounted. Pending rows can sit. Operator and activation modes keep working. No Docker rollback.
- External NAS: delete the `nas` row. The cached client for that IP remains until a FreeRADIUS restart (`lifetime = 0`). The UI says so.

The live site is the first tenant in every step. A step that has not been tried against that router's slug and its real `syn-` plus 11 hex identifier does not proceed.

---

## Open Questions

1. **Platform mailer vendor.** The SMTP interface is specified, including port, TLS mode, and username. Whether that SMTP is a transactional provider or a local relay is an operator choice. The public flag does not go on until a message is received at a mailbox the operator controls. Needs a name and a from-address.
2. **Legacy owners and `email_verified_at`.** The design does not backfill the column. Confirm the production owner should be set by a one-shot so a second company is not forced through pending.
3. **Org-wide packages where an org has more than one site.** Null `site_id` keeps today's behaviour and its own partial unique index. Confirm there is no production org in that state before requiring a site on every existing row. The migration is safe either way; the product question is whether to clone rows.
4. **Omada form field names** are fixed from document 13025 at implementation, per `firmware_family`. This document deliberately does not freeze a guessed body.

Tier B CoA from the hub namespace is decided: no default route, no `AllowedIPs` wider than `/32`, `coa_available` false, `Session-Timeout` enforces. It is not left open for the form PR.

---

## References

- Research: `docs/research/2026-10-24-multitenant-external-portal-aaa.md`
- ADR 0003 BYOK, ADR 0004 hybrid AAA, ADR 0005 kobo, ADR 0006 entitlement identity, ADR 0007 WireGuard is management, ADR 0008 signup is database-only, ADR 0009 Postgres is not multi-master, ADR 0012 voucher code is not the RADIUS password, ADR 0013 signup unmounted when locked, ADR 0014 PAP accepted with the named controls
- `services/api/internal/orgs/service.go` `Create`, `services/api/internal/orgs/handler.go` `Create` (unmounted)
- `services/api/internal/onboard/service.go` `CreateOrganization`, `newCompleteToken`
- `services/api/internal/onboard/handler.go` create limit and `SignupEnabled`
- `services/api/cmd/api/main.go` route mount and `EnsurePlatformNAS`
- `services/api/cmd/provision-admin/main.go`
- `services/api/internal/platformadmin/service.go` `Seed`
- `services/api/internal/activation/service.go` `Redeem`
- `services/api/internal/fleet/peerip.go` `ShouldUsePlatformRADIUS`
- `services/api/internal/fleet/enroll.go` `enrollNetContext`
- `services/api/internal/fleet/service.go` `Bootstrap`, `EnsurePlatformNAS`, `ResolveRouterBySlug`, `CreateRouter`, `CreateSite`, `portalSlugRE`
- `services/api/internal/fleet/rsc.go` `RadiusOverWG`, `writeCapportLease`
- `services/api/internal/radiuswriter/provision.go`, `attrs.go` (`Port-Limit`, WISPr, `RateToWISPrBits`), `username.go`
- `services/api/internal/payments/adjustments.go` `cutCoveredRefundAccess`
- `services/api/internal/payments/service.go` `RecoverByRouterPhone`, `services/api/internal/payments/helpers.go` `AllowedHotspotLogin`
- `services/api/internal/portal/captive.go`, `services/api/internal/customeraccounts/service.go`, `resources.go`
- `services/api/internal/acctsync/sync.go` `refreshOpenUsage`
- `services/api/internal/outbox/worker.go` `handleCoA`, `packetSecret`
- `apps/web/src/lib/hotspot-login.ts` `allowedHotspotLogin`
- `apps/web/src/components/admin/create-package-dialog.tsx`, `create-package-sheet.tsx`
- `deploy/radius/raddb/clients.conf`, `deploy/radius/raddb/mods-available/sql`, `deploy/radius/Dockerfile` (image `freeradius/freeradius-server:3.2.8`)
- `deploy/radius/docker-entrypoint.sh` `has_module_call`, `deploy/radius/healthcheck.sh`, `deploy/radius/patch-sql-queries.sh`
- `deploy/openship/ensure-wireguard.sh` (`ALLOWEDIPS`, `PEERS`)
- `deploy/compose/backup.sh`
- `openship.json`, `deploy/compose/docker-compose.openship.yml`, and the non-OpenShip compose files that stay out of scope
- `services/api/migrations/000001_phase0_core.up.sql`, `000002_phase1_commerce.up.sql` (`radacct` columns, `packages` unique, `session_bindings`), `000006_radius_sql_extras.up.sql` (`radpostauth`), `000012_org_provisioning.up.sql`, `000024_aaa_session_quota.up.sql`, `000033_quota_timeout_renew.up.sql` (`radreply_auth`), `000035_aaa_radius_reply_auth_grant.up.sql`, `000044_router_access_points.up.sql`
- RFC 2865, RFC 2866, RFC 5176, RFC 6598, RFC 8908, RFC 8910
- FreeRADIUS 3.2.8 `raddb/sites-available/dynamic-clients` (stock file in the image, not in this repo): one new client per second, empty authorize request, dynamic network cannot be `/32`, `ok` required or the packet is discarded
- MikroTik RADIUS (RadSec forces secret `radsec`), MikroTik Hotspot external login
- Omada external RADIUS portal (document 13025) and External Portal Server (document 13080)
- Ubiquiti external hotspot API, Network 9.1 `AUTHORIZE_GUEST_ACCESS`

---

## PR Plan

Order is mandatory. Signup does not open before tier A. External NAS does not ship as a production authenticator before site scope is enforced, and its flag stays off until the static catch-all is removed. Each PR leaves the live site authenticating. Shadow is not enforce. Enforce is an observation gate, not a merge result.

### PR 1 — Site portal resolution and slug redirects

- **Depends on:** none
- **Files:** `services/api/migrations/000055_site_portal.up.sql` and `.down.sql`, `services/api/internal/fleet/service.go` (`ResolvePortal`, `CreateSite` slug, `CreateRouter` slug checks), `services/api/internal/portal/handler.go`, `services/api/internal/portal/captive.go`, `services/api/internal/payments/service.go` (intent create and `RecoverByRouterPhone`), `services/api/internal/customeraccounts/service.go`, `resources.go`, `handler.go`, `support.go`, `services/api/internal/agents/service.go`, `services/api/internal/packages/service.go`, `services/api/internal/fleet/rsc.go` (option 114 uses the site slug), `services/api/internal/acctsync/sync.go` (`MarkSitesLive`), `apps/web/src/app/(portal)/p/[slug]/page.tsx`, `apps/web/src/components/admin/create-package-dialog.tsx`, `apps/web/src/components/admin/create-package-sheet.tsx`, voucher print slug in `apps/web/src/app/(admin)/admin/vouchers/page.tsx`
- **Changes:** Schema and backfill for `sites.portal_slug`, redirects, package unique indexes, nullable `packages.site_id` and `vouchers.site_id`, entitlement `site_id` backfill, `live_at` backfill by `radacct.username`. No `organizations.status` change. No RADIUS policy. No `radcheck` delete. `/p/{oldRouterSlug}` redirects to the site slug with the query string preserved. One-router sites keep their current slug. `CreateSite` allocates a slug with the algorithm in [Tenancy](#tenancy). Public create always inserts one site. Admin package create sends `site_id`. Captive, phone recovery, and customer-account lookups use `ResolvePortal`. `SYNTROPY_REQUIRE_SITE_LIVE` defaults off. Zero routers → payment 409 `NO_NAS`. Many routers and no NAS identity → oldest router id is the commercial FK only.

### PR 2 — Site authorization, shadow

- **Depends on:** PR 1
- **Files:** `services/api/migrations/000056_site_authorize.up.sql` and `.down.sql`, `deploy/radius/raddb/policy.d/syntropy-site-authz`, `deploy/radius/docker-entrypoint.sh`, `deploy/radius/healthcheck.sh`, `deploy/radius/Dockerfile` (COPY the policy file), `deploy/radius/patch-sql-queries.sh` (neutralise stock accounting-on), `services/api/internal/fleet/service.go` (`FormatNasIdentifier` only; the expression is unchanged), a test that runs the class against that function
- **Changes:** Install `syntropy_site_authorize`, the two accounting-on functions, and `syntropy_note_client_seen`, each with `REVOKE ALL FROM PUBLIC`. Default `SYNTROPY_SITE_AUTHZ=shadow`. The policy logs `site_authz_would_reject` and does not `reject`. The call is undashed and after `sql`. `has_module_call`'s dash does not satisfy the check. The entrypoint writes `/tmp/syntropy-site-authz` at start; healthcheck writes it before the probe-cache return. `ProcessProvision` is unchanged and keeps writing `NAS-Identifier ==`. No delete job. Shadow review is `docker logs`. PR 1 must not ship this function.

### PR 3 — Site authorization, enforce

- **Depends on:** PR 2 deployed, and `docker logs` clean of `site_authz_would_reject` against the live site. This is an observation gate, not a consequence of merging PR 2.
- **Files:** `services/api/internal/radiuswriter/provision.go`, the radius entrypoint default for `SYNTROPY_SITE_AUTHZ`, the worker job that runs the delete
- **Changes:** This image defaults the flag to `enforce`. `ProcessProvision` stops reinserting `NAS-Identifier` after its `DELETE`. The delete job runs only when `/tmp/syntropy-site-authz` is `enforce` and the localhost `radclient` fixture accepts a matching site and rejects a different one. No `DELETE FROM radcheck` in a migration. Roll back with the insert in [Live-site migration](#live-site-migration). Tier A depends on this deploy.

### PR 4 — Tier A forwarding, dark

- **Depends on:** none for the ops path. Do not point a router at it until the source-IP test passes. Safe to develop beside PR 2. Must merge before PR 5.
- **Files:** `deploy/openship/ensure-wireguard.sh`, the systemd unit it writes, `openship.json`, `deploy/compose/docker-compose.openship.yml`, `deploy/compose/backup.sh`, `deploy/compose/docker-compose.openship-wireguard.yml` only if a route or sysctl is required, a short note in `deploy/radius/README.md` correcting `read_clients` and the pool size
- **Changes:** Destination NAT from `10.0.0.1:1812` and `:1813` to the radius container with the source address preserved, route back to `10.0.0.0/24`, no masquerade, no default route in the wireguard namespace. `ALLOWEDIPS=0.0.0.0/0` is not applied to hub peers. OpenShip radius ports become `127.0.0.1:1812:1812/udp` and `127.0.0.1:1813:1813/udp`. `syntropy-radius-publish.service` reinstalls on every script run. Non-OpenShip compose files are out of scope and are not edited. `backup.sh` gains a copy of `syntropy_os_wireguard_config` and a restore check. Routers are not reconfigured.

### PR 5 — Tier A secrets and the tunnel dynamic network

- **Depends on:** PR 3 enforce deploy, and PR 4's source-IP test
- **Files:** `deploy/radius/raddb/clients.conf`, `deploy/radius/raddb/sites-available/dynamic-clients`, `deploy/radius/Dockerfile` (`sites-enabled` symlink and COPY), `deploy/radius/docker-entrypoint.sh` (refuse `testing123`; refuse a dynamic `0.0.0.0/0` beside the static catch-all; allow static `syntropy-cgnat` beside `10.0.0.0/24`), `services/api/internal/fleet/enroll.go`, `services/api/internal/fleet/service.go` (`Bootstrap`, `EnsurePlatformNAS` still maintains the legacy row), `services/api/internal/fleet/rsc.go`, `services/api/internal/fleet/peerip.go`, `services/api/internal/outbox/worker.go` (`secretForNAS` inside `handleCoA`), `services/api/migrations/000057_radius_client_fn.up.sql` and `.down.sql`, tests `enroll_test.go`, the nasname round-trip test, `rsc` golden files under `services/api/internal/fleet/testdata/golden/`
- **Changes:** Keep `client syntropy-cgnat`. Add `client dynamic_tunnel` for `10.0.0.0/24`, `lifetime = 0`. `syntropy_radius_client` returns the specific row's secret or no row. Unlang sets `FreeRADIUS-Client-IP-Address` and `FreeRADIUS-Client-Shortname` from `Packet-Src-IP-Address`. Examples deleted. `SYNTROPY_TIER_A_ENROLL` default off, then on: org secret, hub address `10.0.0.1`, `src-address` the peer IP, `nasname = host(wg_allowed_ip)`. `ShouldUsePlatformRADIUS` is not used for the script. CoA uses the org secret only after `radius_client_seen`. Re-bootstrap the live router only after a spare peer has authenticated. Do not delete the SQL catch-all. Do not set `SYNTROPY_ALLOW_SIGNUP`.

### PR 6 — Verified self-serve signup

- **Depends on:** PR 5 merged and `SYNTROPY_TIER_A_ENROLL` on, so new scripts cannot contain the platform secret
- **Files:** `services/api/migrations/000058_signup_verification.up.sql` and `.down.sql` (this is where `pending` enters `organizations_status_check`), `services/api/internal/orgs/service.go`, `services/api/internal/orgs/handler.go` (replace `Create`; do not mount the old body), `services/api/internal/onboard/service.go`, `services/api/internal/onboard/handler.go`, `services/api/cmd/api/main.go`, `services/api/cmd/provision-admin/main.go`, `services/api/internal/platformadmin/service.go`, `services/api/internal/activation/service.go`, new `services/api/internal/mail`, `services/api/internal/platform/config/config.go`, portal and fleet guards for `pending`, worker sweeper, web get-started form
- **Changes:** Mode `public` is pending plus SMTP. Mode `operator` (provision-admin and Seed) and mode `member`/`activation` behaviour are as in [Signup](#signup-state-machine). Mailer 503 is public-only. SMTP env includes port, TLS, and username. The public route stays unmounted when the flag is off. Turning the flag on is a config change after this PR, not a side effect of the merge. Document that this supersedes ADR 0013 on the SaaS host only. A test locks Seed and Redeem to `active` with no mail send.

### PR 7 — External NAS registration API

- **Depends on:** PR 3 enforce. Columns already exist from `000055`. The tier check already allows `b`. Production enablement also depends on PR 11.
- **Files:** new fleet NAS handler, audit actions, admin setup card. No new migration.
- **Changes:** `POST /v1/sites/{siteId}/nas` for tier B. Tier C returns 422 and writes nothing. Secret shown once. v1 is IPv4 only; the handler rejects the ranges listed in [Tier B](#client-tiers-on-one-freeradius), including `100.64.0.0/10`. `nasname` is host form. `coa_available` is false. The response includes `captive_api_url` and `dhcp_option_114`. Flag `SYNTROPY_EXTERNAL_NAS` default off, and startup refuses it while `syntropy-cgnat` remains. No portal form changes yet. A lab FreeRADIUS without the static client can radtest the row. Production public packets still hit the platform secret until PR 11.

### PR 8 — Redirect adapter and Omada form backhaul

- **Depends on:** PR 7
- **Files:** `apps/web/src/lib/hotspot-login.ts`, `apps/web/src/lib/hotspot-login.test.ts`, `services/api/internal/payments/helpers.go`, portal finish page, `services/api/migrations/000059_external_nas.up.sql` and `.down.sql`, the unlang reply filter, `radiuswriter` snapshot keys for fair-use WISPr
- **Changes:** Canonical query mapping for MikroTik and Omada external RADIUS. POST target must be on `login_hosts`. Allow-list replaces a CHAP finish for v1. Ambiguous NAS uses `ResolvePortal`'s commercial-FK rule and does not guess a radio. This PR does not turn on `SYNTROPY_REQUIRE_SITE_LIVE`. Walled-garden checklist, captive URL, and option 114 on the card. Unlang drops `Mikrotik-*` for a non-MikroTik NAS and leaves `Port-Limit`. `radreply_auth` rewrites WISPr from `fup_wispr_down` / `fup_wispr_up`. Refund copy when CoA has no path. Not UniFi. Not Huawei. Not `/portal/radius/auth`.

### PR 9 — UniFi and Omada controller-API backhaul

- **Depends on:** PR 8
- **Files:** new portal adapter, `kms/aad.go` purpose `unifi_hotspot`, sealed key columns on `nas` or a `nas_controller_credentials` table, outbound HTTP from the API
- **Changes:** `AUTHORIZE_GUEST_ACCESS` for UniFi Network 9.1. Omada External Portal Server (document 13080) as a separate mode from the RADIUS form, selected by a field on the NAS. Controller must be publicly reachable or on the tunnel. Not the legacy `stamgr` API. Not in PR 8.

### PR 10 — RadSec listener

- **Depends on:** PR 3 (site function enforced) and PR 5 (client identity). Not before site scope.
- **Files:** FreeRADIUS RadSec virtual server, TCP 2083 published only in this PR, firewall, `services/api/migrations/000060_radsec_tier.up.sql` and `.down.sql`, RouterOS script branch that sets secret `radsec` and the RadSec parameters MikroTik documents
- **Changes:** The migration extends `nas.tier` to include `radsec`. Without it the insert fails the `000055` check. First for managed RouterOS that can do it, then for an external AP that can. This is what replaces "refuse" for a CGNAT device. Do not open 2083 before the virtual server exists. Do not put RadSec clients on `0.0.0.0/0`.

### PR 11 — Retire the platform catch-all

- **Depends on:** every live router observed sourcing Auth from `10.0.0.x` for seven days, and PR 5. This is the production gate for `SYNTROPY_EXTERNAL_NAS`.
- **Files:** `EnsurePlatformNAS` in `services/api/internal/fleet/service.go` and the boot call in `cmd/api/main.go`, a one-shot SQL script (not a migration that runs under the old binary), `deploy/radius/raddb/clients.conf`, `deploy/radius/README.md`
- **Changes:** Ship a binary whose `EnsurePlatformNAS` is a no-op: it does not insert or refresh `0.0.0.0/0`, and it returns nil so boot does not exit. Deploy it. Confirm a restart left the existing row in place and the process reports `platform_nas=noop` (a field on the existing health response that the old binary does not send). The DELETE script aborts unless that field is present on the running API. Then remove `client syntropy-cgnat` and add `client dynamic_wan` with `ipaddr = 0.0.0.0/0`, `dynamic_clients = dynamic_clients`, `lifetime = 0`, and the same authenticator flags. `syntropy_radius_client` already returns no row for an unknown IP, so probes do not become clients. After restart each new tier B address is learned at one per second. `syntropy_site_authorize`'s legacy branch returns false once the SQL row is gone. A stolen historical platform secret no longer authenticates. The product API still never creates a `0.0.0.0/0` tier.
