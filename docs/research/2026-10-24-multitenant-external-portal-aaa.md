# Multi-tenant hotspot platform: external captive portal, FreeRADIUS, and WireGuard on one VPS

- **Date:** 2026-10-24
- **Question:** Syntropy already runs a paid hotspot (portal, vouchers, Paystack-class gateways, FreeRADIUS, WireGuard, one VPS). What does it take to run that same business properly as a multi-tenant service where a person registers their own company, and where an access point that supports an external captive portal can use Syntropy as both the splash server and the AAA RADIUS server?
- **Status:** Research and target design. Nothing in this note is implemented by writing it.
- **Code base of record:** this tree, read against `services/api`, `deploy/radius`, `apps/web`, and the accepted ADRs. Production behaviour that differs is called out.

This note supersedes the scattered conclusions in the October 2026 portal and signup memos where they disagree. Those memos stay as history. The decisions they already shipped (entitlement identity, voucher code separate from the RADIUS password, PAP risk, signup closed on a locked host) stay in force until a later ADR changes them.

---

## 1. Answer

Keep one deployment on the VPS. Keep FreeRADIUS on PostgreSQL. Keep WireGuard as a management tunnel for routers Syntropy configures. Keep customer internet at the venue.

Change four boundaries:

1. **The company is the tenant, the site is the venue, the NAS is any device that asks RADIUS and redirects to the portal.** Today the tenant exists, but the sellable unit is one MikroTik router.
2. **Each NAS has its own RADIUS client identity.** A single `0.0.0.0/0` secret is acceptable only as a temporary CGNAT fallback for routers whose source address Syntropy cannot see. It is not tenant isolation.
3. **The portal finishes login in a way that matches the NAS.** MikroTik HTTP PAP stays. Access points that redirect and then do RADIUS get a form posted only to a host that company registered. UniFi-style gear is authorized by the controller API, because that is how its external portal works. Do not build Huawei’s binary Portal protocol.
4. **A stranger may register a company, and the company stays inert until the owner proves the email.** The create path already exists and is unmounted on production. Turning the flag on without verification hands every registrant a workspace and, on the current VPS, the platform RADIUS secret.

---

## 2. What the code does today

### 2.1 Tenancy is real

`organizations` is the root. Sites, routers, members, payments, entitlements, and the outbox all carry `org_id`. Creating an organization inserts the org, the owner user, an `owner` membership, and a 32-byte RADIUS secret sealed with KMS and bound to that org (`services/api/internal/orgs/service.go`, `Create`). Roles are `owner`, `admin`, `cashier`, `viewer`. `org.status` can be `suspended`.

Signup is `POST /v1/onboarding/organizations`, then a DB-only provision job. It does not touch Docker or the host. That matches ADR 0008. ADR 0013 leaves the route unmounted when `SYNTROPY_ALLOW_SIGNUP` is off, which is the production default. `provision-admin` is how the operator creates the first company on a locked VPS.

Two limits sit on that create path:

- One email can own one user row (`users.email` is unique). `Create` returns a conflict if the email exists, so a signed-in owner cannot register a second company. `org_members` and org switch already allow one user in several orgs. The create path does not use that.
- The job is rate-limited (10 creates per hour per IP) and the poll/retry routes need the one-time capability token. There is no email proof. A pending company is not a status the schema has. `organizations.status` starts as `active`.

### 2.2 The venue is a router, not a site

`sites` exist, but the public portal is `/p/{portal_slug}` and `portal_slug` is unique on `routers`, not on sites. Voucher redeem writes `radcheck` `NAS-Identifier ==` that router’s `syn-…` id (`services/api/internal/radiuswriter/provision.go`). A second router in the same company cannot accept the same login. FreeRADIUS treats multiple check rows for one attribute as a conjunction, so adding a second `NAS-Identifier ==` row would make the user unable to log in anywhere.

`router_access_points` is a bridged radio: name, MAC, and a MikroTik hotspot `ip-binding` bypass so the AP itself is not captured. Phones still hit the MikroTik hotspot. An AP left in router mode hides those phones behind its own NAT, and the MikroTik hotspot never sees them.

### 2.3 RADIUS is one public listener and one secret

FreeRADIUS uses the SQL schema in the same database (`nas`, `radcheck`, `radreply`, `radacct`). The running client is `deploy/radius/raddb/clients.conf`:

- `127.0.0.1` and `0.0.0.0/0`, both with `SYNTROPY_RADIUS_SECRET`
- `require_message_authenticator = yes` and `limit_proxy_state = yes` (BlastRADIUS, CVE-2024-3596)
- Auth UDP 1812, accounting UDP 1813

`read_clients = yes` loads the SQL `nas` table at process start only. The table is kept in sync with the same catch-all row (`fleet.EnsurePlatformNAS`, `nasname = 0.0.0.0/0`). Packet handling follows `clients.conf`. A new SQL row does nothing until a restart, and a second catch-all cannot carry a second secret: RFC 2865 chooses the shared secret from the source address, and one `0.0.0.0/0` wins.

Each company has a sealed secret, and bootstrap knows how to use it. `ShouldUsePlatformRADIUS` returns true whenever `SYNTROPY_RADIUS_SECRET` is at least 16 characters (`fleet/peerip.go`). Production sets that variable, so every enrolled router is given the platform secret (`fleet/enroll.go`). The per-org secret is stored and then ignored.

`NAS-Identifier == syn-…` stops a valid password from working on a different router. It does not stop someone who has the platform secret. That person can send an Access-Request from any address, set `NAS-Identifier` to any router they want to impersonate, and try passwords against the whole user table. The secret is present in every router export, so one compromised router discloses the secret that authenticates every company.

Replies are in good shape for a MikroTik hotspot: `Session-Timeout`, `Idle-Timeout`, `Acct-Interim-Interval = 60`, `Mikrotik-Rate-Limit`, `Mikrotik-Group`, WISPr bandwidth, 64-bit byte caps, and `Class` set to the entitlement id so accounting echoes it (RFC 2866 §5.5, `radiuswriter/attrs.go`). Workers fold `radacct` into the commercial byte counter and disconnect over CoA when the quota or a refund says so.

### 2.4 The portal is an external splash for MikroTik only

MikroTik’s own hotspot documentation is the flow Syntropy implements. The router’s `login.html` sends the browser to `https://syntropy.com.ng/p/{slug}` with `mac`, `ip`, `link-login`, and `dst`. After payment or voucher redeem, the browser POSTs PAP to the router’s `connect.html`, and the router asks RADIUS. MikroTik documents this as: allow the external server in the walled garden, redirect `login.html`, then send the browser back to the hotspot login URL with username and password. The hotspot then asks RADIUS.

The browser will only POST to `login.hotspot`, `hotspot.local`, or an RFC1918 address (`apps/web/src/lib/hotspot-login.ts`, `allowedHotspotLogin`). That is the right guard against an open redirect stealing the password. It also rejects a controller whose login URL is a public hostname, which is what many external-portal APs use.

CoA and the RouterOS API go over WireGuard. The hub does not carry customer traffic (ADR 0007). RouterOS incoming RADIUS is UDP 3799. MikroTik’s RADIUS manual still cites RFC 3576; RFC 5176 is the current CoA specification and is what the hub-agent speaks. Auth and accounting stay on the public UDP ports because a CGNAT router can dial out and cannot receive CoA (ADR 0004).

On the OpenShip VPS, the radius container is published on loopback and host NAT forwards public UDP 1812/1813. WireGuard is UDP 51820, brought up by the one-shot `wireguard-ensure` service because the CLI cannot grant `NET_ADMIN` to a normal service. Those NAT rules are not host-persistent until that script runs again.

### 2.5 Business controls worth keeping

These are already the right hotspot-business rules. A multi-tenant version should not loosen them.

| Rule | Where it lives |
| :--- | :--- |
| The login identity is the entitlement (`e_<uuid>`), not the MAC. MAC randomization would otherwise mint a new customer per visit. | ADR 0006 |
| The printed voucher code looks up the entitlement. The RADIUS password is a separate random value. | ADR 0012 |
| Money is integer kobo. The company’s own payment keys settle the sale. Syntropy does not hold the customer’s funds. | ADR 0003, ADR 0005 |
| A full refund deletes `radcheck` / `radreply` in the same transaction and queues a disconnect. | `payments/adjustments.go` |
| Grace is short and capped per MAC, IP, and phone. | `organizations.grace_policy` |
| Interim accounting is 60 seconds, stale sessions close after a few missed interims, and a NAS reboot’s Accounting-On closes that NAS’s open rows. | `radiuswriter`, `acctsync` |
| PAP on the open guest LAN is an accepted risk only because the password is single-NAS, expiring, and revocable. | ADR 0014 |
| Customer traffic is not routed through the VPS. | ADR 0007 |

---

## 3. The five gaps

| Ask | Already true | Missing |
| :--- | :--- | :--- |
| Multi-tenant | Org, members, catalog, money, and RADIUS rows are org-scoped. | The RADIUS secret and the portal are not. One secret serves every company. One voucher is pinned to one router. |
| External captive portal and AAA for APs that support it | MikroTik external login, FreeRADIUS, WISPr rate attributes, RFC 8908 state from `radacct`. | No NAS type other than a MikroTik router. Login POST cannot target a registered public host. Bridged APs are radios, not RADIUS clients. |
| A person registers their own company | Create-org transaction, provision job, capability token, IP limit. | Production does not mount the route. Create conflicts on an existing email. There is no verification step, and a new org is `active` immediately. With the platform secret set, enrollment would disclose that secret. |
| One VPS | OpenShip project, private Postgres, public 443, UDP 1812/1813 and 51820. | NAT for RADIUS is easy to lose on reboot. There is no RadSec listener. FreeRADIUS will not see a new client until restart. |
| FreeRADIUS and WireGuard | Both run. WG is management and CoA. RADIUS is public Auth/Acct. | WG is not used to give each managed router its own RADIUS source address, which is the straightforward way to give each company its own secret. |

---

## 4. Target model

```
Company (organization)
  └── Site (one venue, one portal URL, one price list)
        └── NAS (MikroTik gateway, or an external AP / controller)
              └── Sessions (radacct) and entitlements (the logins)
```

A company can have many sites. A site can have many NAS devices. Vouchers, packages, and payments belong to the site. A login works on every NAS registered to that site and on no NAS outside it.

### 4.1 Two ways to attach a venue

**Managed gateway.** The company enrolls a MikroTik. Syntropy builds the hotspot, DHCP, walled garden, and WireGuard peer, as it does now. Extra APs are bridged radios with a bypass for the AP’s own MAC. Phones sit on the hotspot bridge. This remains the best setup when the company wants Syntropy to own the box, and when the last mile is CGNAT.

**External NAS.** The company’s AP or controller is already the DHCP server, the NAT, and the captive enforcer. Syntropy does not log into it and does not push a script. The admin UI shows a card the owner copies:

- Portal URL `https://syntropy.com.ng/p/{siteSlug}`
- RADIUS server, the VPS address, UDP 1812 and 1813
- A secret generated for that NAS, shown once
- The `NAS-Identifier` the AP must send (Syntropy allocates it, the owner types it into the AP)
- The pre-auth allow list: `syntropy.com.ng`, `api.syntropy.com.ng`, the payment hosts that company has turned on, and DNS
- Which rate attributes this vendor understands
- Whether CoA can reach the AP

Both modes share the portal, the voucher and payment flow, the entitlement, and FreeRADIUS. They differ in who redirects, who receives the login, and whether CoA has a path back.

### 4.2 Planes on the VPS

| Plane | What it carries | Where it terminates |
| :--- | :--- | :--- |
| Customer data | Guest internet | The venue NAS. The VPS does not NAT it and WireGuard does not route it. |
| Portal | HTTPS splash, pay, voucher | The existing edge, port 443, to the web and API containers. |
| AAA | RADIUS Access and Accounting | FreeRADIUS, public UDP 1812/1813, or RadSec later. |
| Management | WireGuard, RouterOS API, CoA to managed routers | UDP 51820 and the hub-agent, unpublished, on the tunnel. |

WireGuard’s cryptokey routing forwards only what a peer’s allowed IPs name. Each managed router keeps a `/32`. The hub has no default route for guest subnets. That is the whole safety property from the [WireGuard paper](https://www.wireguard.com/papers/wireguard.pdf) applied to this product: the tunnel is a set of management addresses, not a WAN.

---

## 5. FreeRADIUS for many companies on one server

### 5.1 Why the catch-all secret cannot be the multi-tenant design

RFC 2865 identifies a RADIUS client by source IP and associates one shared secret with that client. FreeRADIUS dynamic clients work the same way: the virtual server looks up `nas.nasname` by `Packet-Src-IP-Address` and returns `FreeRADIUS-Client-Secret` for that IP. The upstream example is `raddb/sites-available/dynamic-clients` in FreeRADIUS 3.2. `read_clients = yes` is the worse variant of the same idea: it reads the `nas` table once at startup (the comment in `mods-available/sql` says so).

Consequences:

- Two companies behind one CGNAT address cannot have two UDP secrets. The source IP is the same, so the secret is the same.
- A secret configured on `0.0.0.0/0` is the secret for every source IP that does not hit a more specific client.
- Putting that secret in every company’s router export makes every company a holder of every other company’s transport secret.

`NAS-Identifier` in `radcheck` is an authorization check. The NAS sets the attribute. It is useful once the client is already authenticated as a known NAS. It is not a substitute for the client secret.

### 5.2 Three client tiers

Use all three. Pick the tier from what the NAS can do. Do not fall back silently to the platform secret.

**Tier A — tunnel address, for managed MikroTik.** The router sends Auth and Accounting out the WireGuard interface, source `10.0.0.x`. The SQL `nas` row is that `/32`, the secret is the company’s own sealed secret, and `NAS-Identifier` is still required. CoA already returns over the same tunnel to UDP 3799. Compromising one router discloses one company’s secret. CGNAT stops mattering because the source address Syntropy sees is the tunnel address, which is unique.

This is ADR 0004’s deferred “Auth/Acct over the tunnel” option, and it is the right default for every router Syntropy enrolls. Public 1812 remains for tier B and C only. `RadiusOverWG` today is opt-in and breaks if the RADIUS host is still a public name that routes via the WAN. Enrollment should set the RADIUS host to the hub’s tunnel address whenever the peer exists.

**Tier B — stable public IP, for an external NAS the owner can name.** One `nas` row per IP, unique secret, `require_message_authenticator = yes`. Dynamic clients load the row on first packet so a new site does not restart FreeRADIUS. The lookup is the one in the stock `dynamic-clients` site: select secret, shortname, and NAS type by source IP. If the IP changes, authentication stops until the owner updates it. That is the correct failure. A stale IP must not keep working.

**Tier C — no stable IP and no tunnel.** Cheap APs on CGNAT land here. UDP cannot give them a private secret. The choices, in order:

1. **RadSec** when the AP supports it. RADIUS over TLS identifies the client by the certificate or the PSK identity, and many clients may share a source IP. The current specification work is [draft-ietf-radext-radiusdtls-bis](https://datatracker.ietf.org/doc/draft-ietf-radext-radiusdtls-bis/) (it obsoletes RFC 6614). RouterOS RadSec forces the shared secret to the string `radsec` ([MikroTik RADIUS](https://help.mikrotik.com/docs/spaces/ROS/pages/328097/RADIUS)). The VPS would listen on TCP 2083. This is the clean CGNAT answer for RouterOS 7.16 and newer, and for any external AP with a RadSec client.
2. **A WireGuard peer on the external NAS**, same as tier A, when someone can install it (a MikroTik in front, or a small router that only tunnels RADIUS).
3. **Refuse the NAS** until one of those exists. A shared platform secret for “any external AP” reopens the cross-tenant hole. Do not offer it as a setup option.

### 5.3 Authorization after the client is known

Once the packet is from a registered NAS, policy is:

1. `NAS-Identifier` matches that `nas` row. A mismatch is a reject. The NAS does not get to name a different site.
2. The company and the site are `active`. A suspended company fails here even if `radcheck` rows remain.
3. The username’s entitlement is active and its site is this NAS’s site.
4. `Expiration`, `Simultaneous-Use`, and the existing reply attributes apply.

Implement the site check in FreeRADIUS `unlang` (or a SQL function the `authorize` section calls), not as several `NAS-Identifier` check rows. Check rows of the same attribute are ANDed. A site with four APs needs one membership test, not four equality rows.

Keep writing `Class = entitlement id`. Keep 60-second interim updates. Keep gigaword folding. Keep Accounting-On closing that NAS’s open sessions.

### 5.4 Reply attributes depend on the vendor

Send every NAS the standard attributes: `Session-Timeout`, `Idle-Timeout`, `Acct-Interim-Interval`. Send vendor rate limits only to a NAS whose dictionary understands them.

| NAS | Rate limit | Notes |
| :--- | :--- | :--- |
| MikroTik hotspot | `Mikrotik-Rate-Limit` (vendor 14988, type 8), `Mikrotik-Group` | What `BuildAccessReplyAttrs` sends today. CoA can change the rate mid-session. |
| Generic / WISPr | `WISPr-Bandwidth-Max-Down` and `WISPr-Bandwidth-Max-Up` | Already computed in `attrs.go`. Safe to send alongside MikroTik attributes; other vendors ignore the VSA. |
| A vendor with its own VSA | That vendor’s attribute, from a small map on the NAS row | Add the map when the first real AP of that vendor is on a bench. Do not guess Huawei or Aruba attribute numbers into the default reply. |

`Session-Timeout` is the enforcement that always works. CoA is the enforcement that works when Syntropy can address the NAS: over WireGuard for tier A, or to a public IP and port the owner configured for tier B. An external AP behind NAT without a tunnel gets no mid-session disconnect. The UI should say that, and the session timeout should be the plan length, not a long idle grant.

### 5.5 Database role

FreeRADIUS keeps a dedicated role: `SELECT` on `nas`, `radcheck`, `radreply`, and the group tables; `INSERT`/`UPDATE` on `radacct` and `radpostauth`. It does not own tables and it does not read payment tables. That grant is already the direction of migrations `000024` and `000035`. Dynamic-client queries must stay inside that grant. The API remains the only writer of `radcheck` and `radreply`.

`radacct` growth is the VPS capacity problem, not Access-Requests. Retain detail for the operator’s revenue and dispute window, then drop or fold old rows. The commercial byte counter already lives on the entitlement.

---

## 6. External captive portal

IETF captive-portal standards cover the phone, not the access point.

- RFC 8910: the DHCP server tells the client the captive API URL (option 114).
- RFC 8908: the client asks that URL whether it is captive.

Syntropy’s `/v1/captive/{slug}` answers from open `radacct` rows. For an external NAS, option 114 is a line on the setup card, because Syntropy does not configure that DHCP server. The hotspot redirect still has to exist for phones that ignore option 114.

The NAS-facing half is vendor-specific. Three backhauls cover the gear a hotspot business actually meets. Anything else waits until a unit is on the bench.

### 6.1 Browser form, then the NAS asks RADIUS

This is MikroTik, and it is Omada when authentication is External RADIUS (or Hotspot RADIUS) with an external web portal.

MikroTik’s hotspot manual: the walled garden allows the portal, `login.html` posts `mac`, `ip`, `link-login`, and `link-orig` to the external server, and the external server sends the browser back to the router’s login URL with username and password. The router then sends RADIUS. Syntropy already does this, including the no-JavaScript form in `connect.html`.

Omada’s external-RADIUS portal (Omada Network Support, “API and Code Sample for RADIUS Server with External Web Portal”, controller 4.1.5 and later) redirects with `clientMac`, `clientIp`, `apMac` or `gatewayMac`, `ssidName`, and `originUrl` (3.x used `ap`, `ssid`, `redirectUrl`). The controller, not Syntropy, sends the RADIUS Access-Request. The browser finish step is a form POST to `https://{controller}/portal/radius/browserauth` (controller 5.3.1 and later; the cloud controller uses the regional host such as `euw1-api-omada-controller.tplinkcloud.com`). The older `/portal/radius/auth` call is JSON from the portal server and is the wrong shape for a captive browser. That controller host is a public name, so it has to be on the NAS’s registered login-host list. A separate Omada document, “External Portal Server”, is the API-authorize mode in §6.2 and uses `clientMac`, `apMac`, `ssidName`, `redirectUrl`, `site`, and `t`. Treat the parameter names as a per-firmware map.

For this backhaul the portal already has the right finish step, with two changes:

- Normalize the vendor’s query names to `mac`, `ip`, `dst`, and `link-login` before the redeem page runs.
- Allow the POST target only if its host is on that NAS’s registered login-host list. RFC1918 and `login.hotspot` stay allowed for managed gateways. An arbitrary host in the query string stays rejected, because that is how a captive page is turned into a password form for someone else’s server.

### 6.2 Controller API authorizes the MAC

This is UniFi’s external portal, and it is also Omada’s separate “External Portal Server” mode used by several commercial splash vendors. In that Omada mode the controller redirects, and the portal calls the controller to authorize. RADIUS is optional there. Do not assume every Omada site wants RADIUS. Ask which authentication type the owner turned on.

UniFi’s published external hotspot API (Network application 9.1 and later) is `POST /v1/sites/{siteId}/clients/{clientId}/actions` with `AUTHORIZE_GUEST_ACCESS`, plus time, data, and rate limits. The API key is created under the controller’s integrations settings. Older controllers used a local admin and `authorize-guest` on `/api/s/{site}/cmd/stamgr`. The redirect carries the client MAC (`id`), the AP MAC (`ap`), the original URL, and the SSID. Ubiquiti documents RADIUS as a different hotspot authentication method, not as the way an external portal completes login.

Syntropy can support this only when the API can reach the controller: a cloud controller, or a controller the company has put on the WireGuard hub. Store an API key sealed with KMS, the same way payment secrets are stored. Do not store the owner’s full controller admin password if a key exists. The VPS must not be given a path to a controller that is only on the venue LAN unless the tunnel is up.

Until that adapter exists, a UniFi site is not an external NAS in this product. Bridging UniFi APs into a managed MikroTik hotspot still works, with UniFi’s own portal and DHCP left off.

### 6.3 WISPr XML

`login.html` already emits a WISPr `LoginURL`. Keep that on the external portal response for clients and controllers that look for it (common on Ruckus-class hotspots). Confirm the parameter names against the current controller manual before building a Ruckus-specific card. The RADIUS tier rules in §5 do not change.

### 6.4 What not to implement

Huawei’s Portal protocol (CMCC-style UDP handshake, often port 2000) is a private protocol. Where a Huawei AP can do an HTTP redirect and a normal RADIUS client, use §6.1. Where it cannot, leave it unsupported. A binary portal server is a second AAA stack and it is how secrets and session state fork away from FreeRADIUS.

Do not hairpin guest traffic to the VPS to “make CoA easy”. Session-Timeout is the honest tool when CoA cannot get back.

### 6.5 Walled garden

The pre-auth allow list is part of bringing a NAS online, for both modes. Minimum:

- The portal host and the API host
- The payment hosts for the gateways that company has enabled (Paystack, Monnify, OPay)
- DNS, and DHCP on the guest LAN
- Nothing else, and not the AP’s management address

A missing payment host looks like a failed payment. A wide-open garden looks like free internet. The managed-gateway bootstrap already installs a garden. The external-NAS card is a checklist the owner applies on their controller, and the admin UI can mark the site “selling” only after an Accounting-Start arrives for a test login. That test is the definition of done.

### 6.6 Redirect adapter

One function at the edge of the portal:

| Vendor field | Canonical |
| :--- | :--- |
| MikroTik `mac`, `ip`, `link-login`, `dst` / `link-orig` | as today |
| Omada `clientMac`, `clientIp`, `originUrl` or `redirectUrl`, controller login target | `mac`, `ip`, `dst`, `link-login` |
| UniFi `id`, `ap`, `url` | `mac`, `ap_mac`, `dst`; finish is the API, not a form POST |

Unknown extra parameters are ignored. The site slug in the path is the venue. The NAS is identified by the registered `NAS-Identifier` or, for UniFi, by the AP MAC the owner inventoried. A redirect that names no known NAS is a portal page that can take payment only if the owner has a single NAS on that site; otherwise it asks the guest to reconnect so the AP can attach the parameters. Guessing the NAS attaches a login to the wrong device.

---

## 7. Company registration

Self-serve is the product. The October 2026 lockdown was right about the hazards and wrong as a permanent commercial posture. Re-open the existing route on the SaaS deployment, and add the controls that memo listed as the reason it was dangerous.

### 7.1 The flow

1. Public form: company name, owner name, email, password (minimum 10, as now), and acceptance of terms. Optional first site name, default timezone `Africa/Lagos`.
2. `Create` runs as it does now: org, owner, sealed RADIUS secret, audit row, provision job. New: `organizations.status = 'pending'` until the email proof succeeds. A pending company cannot enroll a NAS, create a package, open a payment intent, or pass the RADIUS policy in §5.3.
3. The proof is a single-use token mailed to the owner, same shape as the onboarding capability token (random, stored as a hash, expires). Clicking it sets `active` and signs the owner in.
4. The workspace is empty: one site, no NAS, no payment keys. The next screen offers “Add a MikroTik” and “Add an access point that has its own portal”.
5. A person who already has an account creates another company while signed in. That path inserts a new org and a new `owner` membership for the existing user. It does not insert a second `users` row and it does not hit the email unique constraint. Staff still join by invite, which already exists.

`provision-admin` stays for the operator’s own company and for a locked self-host install. `SYNTROPY_ALLOW_SIGNUP` stays the switch. The SaaS VPS sets it on. A private install leaves it off. ADR 0008 still holds: signup writes rows, it does not install WireGuard or talk to Docker.

### 7.2 Abuse controls on a public create

- Keep the per-IP hourly limit, and cap creates per email and per day before the mail is sent.
- The pending state is what makes a bot farm cheap to ignore. Unverified rows can be deleted by age.
- Suspend is the off switch for a live company: status `suspended`, RADIUS policy rejects, portal redeem rejects, and open sessions get CoA where a path exists. Deleting `radcheck` for that org is the backstop when CoA cannot run.
- The platform RADIUS secret is never shown, never mailed, and never placed in a new company’s router export. Tier A uses the org secret. Tier B uses a per-NAS secret created at NAS registration and shown once.

### 7.3 What the company configures before it can sell

Payment keys (BYOK), at least one package, and one NAS that has produced an Accounting-Start. Branding on the portal is per company and per site. The hostname stays `syntropy.com.ng` until custom domains are a real project. A custom domain is a certificate and a walled-garden problem, not a schema problem, and it should not block registration.

---

## 8. VPS

One machine remains the right size until `radacct` or UDP loss says otherwise. ADR 0009 (Postgres is not multi-master) still applies. A second FreeRADIUS later is a second reader of the same database, not a second writer of `radcheck`.

On this OpenShip host, keep:

- Edge on 80/443. Do not put Caddy beside it. Do not publish the hub-agent.
- Postgres and the API on the project network only.
- UDP 1812 and 1813 forwarded to the radius container by a script that runs on boot, not only on deploy. The current `ensure-wireguard.sh` NAT is lost across a host reboot until the next deploy.
- UDP 51820 for WireGuard. Keys live on the WireGuard volume. Back up that volume with the database.
- TCP 2083 only when RadSec is actually configured.

FreeRADIUS, the API, and the worker share one Postgres. The radius pool is already capped (`max = 32` in `mods-available/sql`) so it cannot consume `max_connections`. Keep that cap when dynamic clients add lookups.

Operational checks that define “the VPS is serving a company”:

- A tier A router’s Access-Request arrives from `10.0.0.x`, not from the public WAN.
- A tier B NAS’s Access-Request arrives from the IP on its `nas` row.
- Accounting-Start, an interim, and a Stop all land in `radacct` with `Class` equal to the entitlement.
- CoA disconnect, when the tier has a path, clears the open session.
- A suspended company’s Access-Request is Reject.

---

## 9. Hotspot business practices this design is built around

These are the practices that make a multi-tenant hotspot business survivable. Each one is either already in the code or is a direct consequence of the tiers above.

**The guest is an entitlement, not a MAC and not a phone.** Phones rotate MACs. A phone number is how someone recovers a purchase they already paid for, which the portal already does. It is not the RADIUS username.

**The voucher code is not the Wi-Fi password.** Printing, photographing, and sharing codes are normal in this business. The code redeems once into a random RADIUS password. Sharing the code after redeem does not share the session, because Simultaneous-Use and the NAS binding still apply.

**One venue, one price, many radios.** Packages and vouchers are sold at the site. Pinning them to one radio is what breaks a hall with four APs. Pinning them to the whole company is what lets a Lagos voucher work in Abuja. The site is the commercial boundary.

**The company is the merchant.** Their payment keys, their settlement, their refunds. Syntropy records the intent, the entitlement, and the RADIUS state. Holding customer funds would make the platform a party to every venue’s dispute. BYOK avoids that.

**Refunds and expiry cut access in the same transaction as the money decision.** A refund that only writes a ledger row leaves a working password. The current refund path deletes the RADIUS rows and queues a disconnect. Keep that order when the NAS is external. Where CoA cannot run, `Session-Timeout` and the deleted password still end the next attempt, and the open session runs until the timeout. Say so on the refund screen for tier B NATs.

**Short grace, hard caps.** The grace policy on the organization is the right tool. Grace that marks the payment fulfilled is not; that bug is already fixed in the local tree. Grace must not consume the sale.

**Fair use is a rate change, not a silent disconnect**, and only on a NAS whose CoA path can carry the vendor rate attribute. On a NAS without CoA, the plan’s `Session-Timeout` and byte cap at accept time are the contract.

**Open the guest SSID. Do not pretend the LAN is private.** ADR 0014 stays for the MikroTik PAP hop. For an external NAS, prefer the controller API (§6.2) or CHAP if the vendor’s form supports it, so the portal is not posting a password to a host the company has not registered. The registered-host allow list is the control.

**A bridged AP is a radio. A routed AP is a different NAS.** Do not mix them on one hotspot bridge. Router mode hides clients. If the owner wants the AP to be the captive enforcer, register it as an external NAS and do not also enroll it as a bypassed radio.

**Prove the path before taking money.** Accounting-Start is the signal that redirect, walled garden, shared secret, and `NAS-Identifier` all match. A portal URL alone is not a site.

**Suspend is immediate and boring.** One status, enforced in the portal and in RADIUS. No special-case “disable this router but leave its password working”.

**Log the company, not the guest’s life.** Audit org create, NAS registration, secret display, payment-key changes, refunds, and suspend. RADIUS accounting is the session record the owner needs for a dispute. It is not a product to resell.

---

## 10. Build order

This is the order that makes each step shippable on the current VPS. It is not a sprint plan.

1. **Site portal and site-scoped authorization.** `/p/{siteSlug}` resolves the venue. Managed routers at that site all accept the entitlement. `unlang` checks NAS membership. Existing router slugs redirect. No new vendor yet. This removes the “one hall, one router” commercial bug without changing FreeRADIUS transport.
2. **Tier A secrets.** Enrolled MikroTik routers send Auth and Accounting from their tunnel address with the org secret. The platform catch-all stops being what bootstrap installs. Public 1812 stays up for anything not yet moved. Dynamic clients, or a reload that is part of NAS registration, so a new peer does not depend on someone restarting FreeRADIUS by hand.
3. **Registration.** `pending` until email proof. Signed-in second company. `SYNTROPY_ALLOW_SIGNUP=1` on the SaaS VPS only after step 2, so a new company cannot be handed the platform secret. Persist the UDP NAT across reboot before that flag is turned on.
4. **External NAS, form backhaul.** A NAS row with public IP or RadSec, a setup card, the redirect map for MikroTik (done) and Omada external RADIUS, and the login-host allow list. CoA only if a return address exists. WISPr attributes on by default for that NAS.
5. **UniFi and Omada controller-API backhaul.** Separate adapter, sealed API key, controller must be reachable. Not part of step 4.
6. **RadSec on 2083** for managed RouterOS that can do it, then for external APs that can do it. It replaces tier C’s “we cannot serve you” for those devices.

Steps 1–3 are the multi-tenant product. Step 4 is the external-AP product. Steps 5 and 6 are coverage.

---

## 11. Sources

**This repository**

- ADR 0003 (BYOK), 0004 (hybrid AAA), 0006 (entitlement identity), 0007 (WireGuard is management), 0008 (signup is database-only on one VPS), 0012 (voucher code), 0013 (signup unmounted when locked), 0014 (PAP accepted with those controls).
- `services/api/internal/orgs/service.go` — company create and the sealed secret.
- `services/api/internal/onboard/service.go` — public create and the provision job.
- `services/api/internal/fleet/enroll.go`, `fleet/peerip.go` — platform secret wins when `SYNTROPY_RADIUS_SECRET` is set.
- `services/api/internal/fleet/service.go` — `0.0.0.0/0` NAS row.
- `services/api/internal/radiuswriter/provision.go`, `radiuswriter/attrs.go` — `NAS-Identifier` check and reply attributes.
- `deploy/radius/raddb/clients.conf`, `deploy/radius/README.md` — the live client and the startup-only SQL load.
- `apps/web/src/lib/hotspot-login.ts` — which login URLs the browser may POST to.
- `services/api/migrations/000001_phase0_core.up.sql` — org, member, site, router.

**Standards and vendor manuals**

- RFC 2865, RADIUS authentication. Client and shared secret are bound to the source address. https://www.rfc-editor.org/rfc/rfc2865
- RFC 2866, RADIUS accounting, including `Class` echoed by the NAS. https://www.rfc-editor.org/rfc/rfc2866
- RFC 5176, Dynamic Authorization (CoA and Disconnect). Obsoletes RFC 3576. https://www.rfc-editor.org/rfc/rfc5176
- RFC 8908 and RFC 8910, captive portal API and the DHCP/RA option that points at it. They do not define how the NAS is told to let the client through. https://www.rfc-editor.org/rfc/rfc8908 https://www.rfc-editor.org/rfc/rfc8910
- draft-ietf-radext-radiusdtls-bis, RadSec. Client identity is the certificate or the PSK identity, so many clients may share a source IP. https://datatracker.ietf.org/doc/draft-ietf-radext-radiusdtls-bis/
- FreeRADIUS 3.2 `sites-available/dynamic-clients`. Loads a client from SQL by source IP on first packet. https://github.com/FreeRADIUS/freeradius-server/blob/v3.2.x/raddb/sites-available/dynamic-clients
- BlastRADIUS, CVE-2024-3596. The deployed `clients.conf` already requires Message-Authenticator. https://www.blastradius.fail/
- MikroTik RADIUS, including NAS-Identifier, RadSec’s forced secret `radsec`, and incoming CoA. https://help.mikrotik.com/docs/spaces/ROS/pages/328097/RADIUS
- MikroTik HotSpot captive portal. https://help.mikrotik.com/docs/spaces/ROS/pages/56459266/HotSpot+-+Captive+portal
- MikroTik hotspot customisation, section “External authentication”: walled garden, `login.html` posts `mac`, `ip`, `link-login`, and `link-orig` to the external server, and the external server posts username and password back to the router’s `/login`. The hotspot then asks RADIUS. https://help.mikrotik.com/docs/spaces/ROS/pages/87162881/Hotspot+customisation
- Omada, RADIUS with an external web portal (controller 4.1.5 and later): redirect parameters, and form POST to `/portal/radius/browserauth`. https://support.omadanetworks.com/us/document/13025/
- Omada, external portal server (controller API authorize, not the RADIUS form) for 5.0.15 through 6.2.0. https://support.omadanetworks.com/us/document/13080/
- Ubiquiti, external hotspot authorization API (`AUTHORIZE_GUEST_ACCESS`) for Network 9.1 and later. https://help.ui.com/hc/en-us/articles/31228198640023-External-Hotspot-API-for-Authorization-Clients
- Ubiquiti, hotspot authentication methods: RADIUS and External Portal Server are different choices. https://help.ui.com/hc/en-us/articles/115000166827-UniFi-Hotspots-and-Captive-Portals
- WireGuard paper, cryptokey routing. https://www.wireguard.com/papers/wireguard.pdf

Omada parameter names moved between controller 3.x, 4.x, and 6.x. The adapter has to key off the firmware the company reports, not off a single example URL. UniFi’s legacy `stamgr` call is widely deployed and is not the API Ubiquiti documents for 9.1; support the documented API first.
