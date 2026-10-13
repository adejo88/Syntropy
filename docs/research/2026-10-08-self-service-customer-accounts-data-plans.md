# Customer Self-Service Accounts & Data Plans — Prior Art, Standards, and a Design Direction for Syntropy

- **Date:** 2026-10-08
- **Scope:** How the hotspot/WISP world implements durable, customer-owned accounts (self-registration, always-can-login, buy/re-buy plans over time) versus per-purchase credentials; the standards answers (WISPr, 802.11u OSU/Passpoint/OpenRoaming); the RADIUS/NAS mechanics that constrain it; commerce patterns (wallet vs per-plan vs subscription, webhook fulfillment, voucher hybrids); verification/anti-abuse; and a prioritized design direction mapped to the verified Syntropy codebase.
- **Companion docs:** `docs/research/2026-10-08-radius-aaa-accounting.md` (AAA/accounting baseline), `docs/research/2026-10-03-signup-lockdown-multi-tenant-posture.md` (operator vs customer surface split — customer surfaces stay public), `docs/research/2026-10-08-captive-portal-standards-device-agnostic.md` (WISPr → CAPPORT lineage), `docs/design/2026-08-26-captive-portal-e2e-system-design.md` (normative: ADR-0004/0005/0006, PAP last mile, entitlement-is-identity).
- **Volatile facts** (product features, prices, OS defaults) are date-stamped. Product screenshots/features cited from vendor docs as of 2026-10.
- **Initial-release scope (updated 2026-10-09):** Customers create an account from the captive portal using their phone number and a password. Email verification and SMS/other OTP verification are deferred to a later release; email is not required for signup. The phone is an unverified login identifier, not proof of ownership of historical purchases. Registration and login require no verification message. Vendor verification examples below remain background research, not launch requirements.
- **Companion audit:** [Design audit and release conditions](2026-10-09-self-service-customer-accounts-audit.md).
- **Implementation plan:** [Sequenced work packages, contracts and release gates](../implementation/2026-10-09-self-service-customer-accounts-plan.md).

---

## 1. Prior Art / Landscape

### 1.1 The pattern in one line

Every mature hotspot/WISP platform that supports repeat customers converges on the same shape: **one durable customer login at the business layer; the RADIUS username is derived from (or IS) that account; purchases provision/extend a plan bound to the account; vouchers are a fallback sales channel that feeds the same account.** Syntropy currently inverts this — the RADIUS username is the entitlement (`e_<uuid>`), and the "customer" row is a phone-keyed CRM shadow record.

### 1.2 Platform-by-platform

| Platform | Durable customer login? | Self-registration? | Plan purchase / re-buy | RADIUS provisioning model | Citation |
|---|---|---|---|---|---|
| **MikroTik User Manager** | Yes (admin-created users) | **No** — accounts are admin-created (`add-batch-users` exists; no signup) | Users can **buy profiles** from their `/um/` web page — but **PayPal only**, "approved" status required | User Manager IS the RADIUS server (RouterOS-internal, one SQLite DB per router); profiles+limitations attach to users; users see own stats at `/um/` | [MikroTik User Manager docs](https://help.mikrotik.com/docs/spaces/ROS/pages/2555940/User+Manager) (2026-10) |
| **PHPNuxBill** | Yes — `tbl_customers` with username+password; username is typically the phone | **Yes** — "Self registration" is a headline feature, with optional `sms_otp_registration` (file-based OTP, 20-min expiry) | Logged-in customer orders packages (`order.php`, requires email on file) or activates vouchers; "User Balance" + "**Auto Renewal Package using Balance**" | Account username **is** the RADIUS username: `system/devices/Radius.php` writes `radcheck` (`Cleartext-Password`), `radreply` (`Mikrotik-Rate-Limit` etc.), `radusergroup` (`groupname = plan_<id>`), `nas`, reads `radacct`; `customerDeactivate` triggers RADIUS Disconnect | [docs](https://phpnuxbill.org/getting-started/introduction), [how-it-works](https://phpnuxbill.org/getting-started/how-its-works), source [register.php](https://github.com/hotspotbilling/phpnuxbill/blob/master/system/controllers/register.php), [Radius.php](https://github.com/hotspotbilling/phpnuxbill/blob/master/system/devices/Radius.php) (read 2026-10-08) |
| **Splynx** | Yes — full customer portal | **Yes** — self-signup flow: coverage check → plan cards → registration form → OTP verify (phone/email) → add-ons → checkout → auto-provision; "the system creates a CRM lead before checkout" (abandoned-cart recovery); optional eSignature | Portal: pay invoices, **top up account balance**, buy add-ons/extra traffic, order new services (per-segment "Labels" gate which plans are self-orderable) | RADIUS-backed PPPoE/hotspot/DHCP auth; "service auto-setup can generate login credentials and provision the connection without any manual work" | [Self-registration](https://splynx.com/blog/system-configuration/splynx-self-registration/), [Customer portal](https://splynx.com/blog/customer-service/customer-portal-overview/), [wiki: MikroTik hotspot+RADIUS](https://wiki.splynx.com/network-management/authentication_of_customers/mikrotik_hotspot_radius) (2026-10) |
| **Sonar** | Yes — portal registration is **linked to the account email the ISP already has** (operator creates the account; customer claims it) | "New portal user? Register an account here!" → email lookup → temp password email. Not open anonymous signup | Bill pay, auto-pay, invoices, **data-usage graph over 12 billing periods**, **Data Top-Offs** purchasable when capped, contracts, tickets | Sonar is BSS/CRM; RADIUS is via integrated/fed RADIUS (docs focus on billing+portal) | [Using Sonar's Customer Portal](https://docs.sonar.expert/getting-started/how-to-using-sonar-s-customer-portal), [portal checklist](https://docs.sonar.expert/baseline-config/customer-portal-configuration-checklist) (2026-10) |
| **Powercode Command** | Yes — white-labeled customer portal | Portal sign-up per product page (prospects self-serve; autopay wiring documented for Visp below) | Pay bills, **change services**, tickets, autopay | BSS provisions via UAPI + webhooks | [powercode.com/command](https://powercode.com/command), [KB](https://kb.powercode.com/?ht_kb_category=documentation) (2026-10) |
| **Visp.net** | Yes | **Yes** — "Signup Portal lets prospects register for service," with **automatic Autopay enrollment for online-signup customers** | Autopay (card/eCheck on file) with configurable retry | Full BSS | [Configure AutoPay](https://visp.net/help_documentation/configure-autopay-in-visp/) (2026-10) |
| **Azotel SIMPLer** | Yes — end-user portal | Operator-led onboarding (no public signup documented) | View/edit account, invoices, pay online, usage, speed tests; auto-pay via direct debit/e-check/card; deferred auto-payment after activation | Full WISP BSS | [azotel.com/simpler-features](https://azotel.com/simpler-features) (2026-10) |
| **WispHub** | Yes | Regionally focused (LatAm); docs in Spanish | Recurring payments via gateways / digital accounts (e.g., Mercado Pago subscriptions); automated cutoff + multi-channel payment notices | MikroTik-oriented BSS | [wisphub.net documentation](https://wisphub.net/documentacion/pasarelas-de-pago-23/#1-8) (2026-10) |
| **Wispro** | Yes (`cloud.wispro.co`) | — | Spanish-market ISP billing; English feature docs thin (not verified beyond login pages) | — | [cloud.wispro.co](https://www.cloud.wispro.co/sign_in) (unverified content) |
| **CoovaChilli (UAM)** | n/a — delegates | **No** — chilli redirects to `uamserver`; auth (incl. CHAP challenge) is forwarded to RADIUS via WISPr/ChilliSpot VSAs | n/a | The NAS never owns users; identity lives wherever RADIUS points | [chilli.conf(5)](https://coova.github.io/CoovaChilli/chilli.conf(5).html), [doc/attributes](https://github.com/coova/coova-chilli/blob/master/doc/attributes) (2026-10) |
| **pfSense / OPNsense captive portal** | n/a — delegates | **No** — "None (click-through)", local User Manager, LDAP, or RADIUS; with RADIUS there is **no portal user management**; vouchers and MAC pass-through ("Users of that MAC address will never have to authenticate again") are the credential-less paths | n/a | RADIUS reply attrs (WISPr-BW, Session-Timeout, pfSense-Max-Total-Octets) enforce limits | [pfSense CP config](https://docs.netgate.com/pfsense/en/latest/captiveportal/configuration.html), [OPNsense RADIUS](https://docs.opnsense.org/manual/how-tos/user-radius.html) (2026-10) |
| **Antamedia HotSpot** | Yes — self-service portal lets guests "manage their WiFi account details, consent, autologin, access status, purchased plans, usage limits and personal data" | Signup/vouchers per product pages (feature claims, not deep docs) | Vouchers + billing + WiFi marketing | Proprietary hotspot software (not RADIUS-first) | [antamedia.com/self-service-customer-portal](https://antamedia.com/self-service-customer-portal/), [antamedia.com/hotspot](https://antamedia.com/hotspot/) (2026-10; marketing claims) |

**Landscape takeaway.** MikroTik User Manager is the ceiling of what a single-router appliance gives you (stats + PayPal profile purchase, no signup, no multi-gateway, one SQLite DB). PHPNuxBill is the closest open-source analog to Syntropy's market (MikroTik hotspot, prepaid vouchers, NGN-adjacent usage in Africa/Asia) and its whole product is the **account** layer Syntropy lacks. Splynx/Sonar/Visp show the BSS-grade version: email-anchored accounts, OTP-verified signup, balance + autopay + usage display.

---

## 2. Standards: WISPr, 802.11u OSU / Passpoint, OpenRoaming

| Standard | Self-enrollment model | Status (2026-10) | Lesson for Syntropy |
|---|---|---|---|
| **WISPr 1.0** (Wi-Fi Alliance, 2002-ish) | Smart client reads `<WISPAccessGatewayParam>` XML embedded in the splash (HTML comment), auto-POSTs credentials; defines redirect/login RADIUS attributes (`WISPr-Bandwidth-Max-Up/Down`, `WISPr-Redirection-URL`, `WISPr-Session-Terminate-Time`) | WFA effectively abandoned it; WISPr 2.0 (championed by iPass ~2011) also stalled; de-facto WISPr 1.0 attributes still implemented by Aruba/Ruckus/MikroTik/pfSense | Already half-shipped: Syntropy emits `WISPr-Bandwidth-Max-*` in radreply (`services/api/internal/radiuswriter/attrs.go:173-178`) and serves WISPr XML commented in `fleet/hotspot_login.go`. Smart-client auto-auth is a dead end (OSes mostly ignore the XML) — see the device-agnostic research doc. [Wikipedia WISPr](https://en.wikipedia.org/wiki/WISPr), [Microsoft WISPr overview](https://learn.microsoft.com/en-us/windows-hardware/drivers/mobilebroadband/wispr-authentication) |
| **Hotspot 2.0 / IEEE 802.11u (Passpoint)** | **Release 2 Online Sign-Up (OSU):** device joins a dedicated **OSEN-secured SSID** (OSEN = "OSU Server-Only authenticated L2 encryption"), reaches the OSU server, user enrolls, credentials/profile are provisioned back to the device — no portal in the traditional sense | R1 (ANQP network selection) certified broadly; R2 (OSU/OSEN/remediation) certification exists but real-world OSU deployments are rare; WBA's NGH white paper notes R2 onboarding requires the separate open/OSEN SSID; MikroTik's newer `wifi` package has partial 802.11u (interworking) support, forum threads confirm gaps on `wifi-qcom-be` | The *idea* is exactly the product ask (self-enroll once, auto-connect forever) but the mechanism requires Passpoint-capable APs + OS support + OSU server + certificate chain (OSU-Provider CA). Non-viable for Syntropy's Grandstream/MikroTik open-SSID hotspot estates today; revisit only if a carrier-grade Passpoint path appears. [Cisco 9800 Hotspot 2.0 guide](https://www.cisco.com/c/en/us/td/docs/wireless/controller/9800/16-12/config-guide/b_wl_16_12_cg/hotspot2.html), [MikroTik forum 802.11u thread](https://forum.mikrotik.com/t/802-11u-hotspot-2-0-interworking-anqp-on-wifi-qcom-be-hap-be-media-and-wifi-mediatek-hap-be-lite/271241) |
| **OpenRoaming (WBA)** | Federation of ANPs + Identity Providers over **RadSec (RADIUS/TLS)**; devices with an OpenRoaming profile connect with zero portal | WBA-run federation; R2 2021 (commercial templates) → R3/R5; GSMA collaboration on signaling | Shows the end-state the industry wants ("departure from captive portals") but it is a federation membership game (certificates, RadSec, settlement), not a hotspot product feature. Watch, don't build. [WBA OpenRoaming](https://wballiance.com/openroaming/how-it-works), [IETF draft-tomas-openroaming](https://www.ietf.org/archive/id/draft-tomas-openroaming-00.html) |

**Lessons.** (1) The industry tried to kill the portal twice (smart clients, Passpoint OSU) and failed on device reality — the captive portal remains the universal enrollment surface, which is where Syntropy already is. (2) What durable accounts add is **not** on the RADIUS wire; it is the business layer above it. (3) WISPr attributes are worth keeping exactly as far as Syntropy has them (bandwidth caps as fallback).

---

## 3. Technical Mechanics (with Syntropy status)

### 3.1 RADIUS identity & password storage — the PAP/CHAP constraint

| Auth protocol | NAS sends | Server needs | Storage that works | Source |
|---|---|---|---|---|
| **PAP** (incl. MikroTik `http-pap`) | `User-Password` (obfuscated with shared secret) | the known-good password to hash-and-compare | **Any** hash: cleartext, NT, MD5, SSHA1, crypt… | [FreeRADIUS Authentication wiki](https://wiki.freeradius.org/features/Authentication), [rlm_pap ref](https://www.freeradius.org/documentation/freeradius-server/4.0.0/reference/raddb/mods-available/pap.html) |
| **CHAP / MikroTik `http-chap`** | `CHAP-Password = MD5(id + password + challenge)`; `CHAP-Challenge` | **Cleartext** (must recompute MD5 over the challenge) | Cleartext only | [rlm_chap how-to](https://www.freeradius.org/documentation/freeradius-server/4.0.0/howto/modules/chap/index.html) |
| **MS-CHAPv2 / EAP** | MS-CHAP response | cleartext **or NT-hash** | `Cleartext-Password` or `NT-Password` | [rlm_mschap ref](https://www.freeradius.org/documentation/freeradius-server/4.0.0/reference/raddb/mods-available/mschap.html) |

- MikroTik `http-chap` additionally requires **JavaScript + `md5.js` in login.html** to hash `chap-id`/`chap-challenge` client-side — the exact mechanism that caused Syntropy's RC-1 (stale challenge → permanent Access-Reject), which is why the working tree froze **PAP-only** (`docs/design/2026-08-26-captive-portal-e2e-system-design.md` RC-1/RC-2; profile is `login-by=http-pap,cookie,mac-cookie`, `services/api/internal/fleet/network_config.go:187`).
- **Design consequence for accounts:** because Syntropy is PAP-only, FreeRADIUS *could* verify customer passwords against salted hashes (`{ssha}` etc.) instead of `Cleartext-Password` — a real hardening option once customers type their own password in the portal (no server-side reveal needed). Today's **once-only reveal model depends on cleartext**: `RevealCredentials` reads the password back out of `radcheck` with a 15-minute window (`services/api/internal/radiuswriter/provision.go:325-377`), and the random 16-char password lives only in `radcheck` (`provision.go:189-192`).

**Syntropy status:** ✅ PAP-only end-to-end (`apps/web/src/lib/hotspot-login.ts` always builds PAP plaintext; same-origin `connect.html` POST). ⚠️ Password storage is cleartext-in-radcheck by design (reveal-once, HP strategy in `docs/design/2026-08-03-syntropy-data-model.md` §5).

### 3.2 Plan → enforcement attributes

| Attribute / knob | What it does | Syntropy status | Evidence |
|---|---|---|---|
| `Mikrotik-Rate-Limit` (VSA 14988:8) | rx/tx rates + burst; precedence over Ascend, then WISPr attrs | ✅ normalized and written | `attrs.go:140-153`; [MikroTik RADIUS docs](https://help.mikrotik.com/docs/spaces/ROS/pages/328097/RADIUS) |
| `Mikrotik-Group` (VSA 3) | Applies a router-local user/profile group — **changeable via CoA** | ✅ `syntropy-Ndev` per shared-users | `attrs.go:160-164`; MikroTik RADIUS docs (2026-10) |
| `Session-Timeout` / `Idle-Timeout` (27/28) | Override profile defaults; CoA-modifiable | ✅ remaining-time bounded by expiry | `attrs.go:146-148`, `sync.go:191`; MikroTik RADIUS docs |
| `Mikrotik-Total-Limit` (+`-Gigawords`), Recv/Xmit equivalents | Byte caps without 32-bit wrap | ✅ both 32-bit + Gigawords | `attrs.go:180-186`, `gigawords.go` |
| `Expiration` check item (rlm_expiration) | Wall-clock rejection after expiry | ✅ `BuildExpirationCheck` | `provision.go:199-201`, `attrs.go:199-207` |
| `Simultaneous-Use` (radcheck) + FreeRADIUS `session { sql }` | Concurrent-session cap; needs accounting + stale-session cleanup (missed Stops leave ghosts) | ✅ written per plan `shared_users`; FR entrypoint patches `session { sql }` | `provision.go:196-197`; `deploy/radius` entrypoint; [FreeRADIUS Simultaneous-Use how-to](https://www.freeradius.org/documentation/freeradius-server/3.2.11/howto/simultaneous_use.html) (2026-10) |
| `rlm_sqlcounter` (`Max-All-Session`, `Max-Daily-Session`…) | Server-side counters over **accumulated** accounting across sessions/plans | ❌ not used — Syntropy folds octets into `entitlements.bytes_used` via acctsync instead; the account-era analog is a per-customer aggregate counter | `internal/acctsync` fold; [rlm_sqlcounter wiki](https://wiki.freeradius.org/modules/Rlm_sqlcounter) |
| FUP (fair-usage) rate step-down | Swap plan rate after usage threshold | ✅ `FUPRate` exists | `radiuswriter/fup.go`; [Splynx FUP concept](https://splynx.com/blog/customer-service/customer-portal-overview/) for the portal-display analog |

### 3.3 Live plan changes: CoA (RFC 5176) — upgrade-in-place vs disconnect-and-reauth

- RFC 5176 defines CoA-Request (change attributes/session) and Disconnect-Request; MikroTik honors CoA for `Session-Timeout`, `Idle-Timeout`, and `Mikrotik-Group` ([RFC 5176](https://www.rfc-editor.org/info/rfc5176); [MikroTik RADIUS docs](https://help.mikrotik.com/docs/spaces/ROS/pages/328097/RADIUS)).
- **Upgrade-in-place** (push new rate/timeout to the live session) is the right default for top-ups/extensions: no TCP reset, accounting session survives, `radacct` continuity keeps usage attribution. **Disconnect-and-reauth** is needed when the enforcement *shape* changes (different `Mikrotik-Group` rate profile on older ROS, pool change) or when the session is already gone.
- **Syntropy status:** ✅ both. `outbox/worker.go:289-290` routes `upgrade` → `handleCoA` (pushes Session-Timeout + rate; line 494-520), and `upgradeNAKDone` (line 540-542) treats a NAK "session already gone" as done — i.e., upgrade falls back gracefully to reauth-on-next-login. Disconnect (`coa_disconnect`) handles expiry/quota. The pending work for accounts is purely *when* to enqueue these events (wallet-funded extension mid-session), not *how*.

### 3.4 "Always logged in" for returning customers on an open hotspot

| Mechanism | How it works | Fragility | Syntropy status |
|---|---|---|---|
| **MAC binding** (`login-by=mac`, `Calling-Station-Id`-keyed radcheck) | Router authenticates the MAC silently | **Apple private Wi-Fi address**: per-network random MAC since iOS 14; on **open/no-security networks iOS 18+ defaults to *Rotating* every 2 weeks** (Fixed is default only on WPA2+); erased/reset settings also rotate it. Apple explicitly calls out networks that "use MAC addresses for authentication" as the broken case. **Android**: per-SSID persistent randomized MAC since 10 (not per-connection), but user-resettable. | ❌ not the default (ADR-0006: MAC is a binding, not the user); ✅ exists for registered devices only: `devices` table + per-router `mac_auth_password` (`migrations/000031_devices.up.sql`, `000030_router_mac_auth.up.sql`, `provision.go:137-143`). Sources: [Apple HT102509](https://support.apple.com/en-us/102509), [Apple Platform Security](https://support.apple.com/guide/security/sec31e483abf/web), [Android MAC randomization](https://source.android.com/docs/core/connect/wifi-mac-randomization-behavior) (2026-10) |
| **MikroTik `mac-cookie`** | After first PAP login the hotspot records username/password per MAC and re-logins silently until `mac-cookie-timeout` (default 3d); removed on logout, limit reached, or duplicate-MAC | Same MAC-randomization caveat, plus cookie dies on logout click | ✅ already enabled: `login-by=http-pap,cookie,mac-cookie`, `http-cookie-lifetime=1d` (`fleet/network_config.go:187`; [MikroTik HotSpot docs](https://help.mikrotik.com/docs/spaces/ROS/pages/56459266/HotSpot+-+Captive+portal)) |
| **Portal session token / auto-reconnect** | Business-layer cookie (weeks-long) holds the account; portal shows active entitlements and re-POSTs `connect.html` (PAP) in one tap | Needs the customer to open the portal once (CNA probe or bookmark); survives MAC rotation | ⚠️ partial today: single-entitlement `restore_token_hash` + phone recovery (`internal/restore/service.go:31-78`, `/v1/portal/restore`, `RecoverByRouterPhone` in `internal/portal/handler.go:486-502`). No account = no multi-purchase timeline |
| **`cookie` login (http-cookie)** | Router-side cookie auto-relogin within `http-cookie-lifetime` | Dies with browser storage; device-local only | ✅ enabled, 1 day (`network_config.go:187`) |
| **WISPr smart-client auto-auth** | Splash XML + OS client auto-POSTs stored creds | OSes mostly ignore it; dead direction | ⚠️ XML served/commented; see device-agnostic doc |
| **802.1X / WPA-Enterprise (+ Passpoint)** | True persistent per-user auth; credentials live in the supplicant | Needs secure SSID (breaks the open-hotspot product), AP support (Grandstream constraint is a stated non-goal), cert or cred management per customer | ❌ explicit non-goal today (`docs/design/2026-08-26-captive-portal-e2e-system-design.md` Non-Goals); the honest end-state for "never log in again," priced accordingly |

**Net:** on an open hotspot, *zero-interaction* persistence is unachievable and shouldn't be promised (Apple rotates MACs on open SSIDs); *one-tap* persistence via a durable portal session + PAP reconnect is achievable today and is what every practical platform ships.

### 3.5 Walled garden for payments

- RouterOS supports DNS-name rules (`dst-host` with `*`/`?` and regex) in `/ip hotspot walled-garden`, and IP/subnet rules in `walled-garden ip`; **HTTPS content can't be matched by hostname on the wire**, so volatile CDN IPs behind gateways are the operational risk — DNS-name rules re-resolve ([MikroTik HotSpot docs](https://help.mikrotik.com/docs/spaces/ROS/pages/56459266/HotSpot+-+Captive+portal); forum confirms hostname rules resolve periodically: [thread](https://forum.mikrotik.com/t/hotspot-walled-garden-https-problem/65856)).
- **Syntropy status:** ✅ `CanonicalWalledGarden` already enumerates Paystack (`paystack.com`, `*.paystack.com`, `*.paystack.co`, `js/checkout/api.paystack.*`) and Monnify hosts (`services/api/internal/fleet/rsc.go:132-140`). Paystack documents a **3-IP webhook allowlist** (52.31.139.75 / 52.49.173.169 / 52.214.14.220, dated 2026-10) for inbound webhooks — irrelevant for the *customer's browser* walled garden, which needs whatever `js.paystack.co`/checkout CDNs serve that day; expect drift and keep the list data-driven. [Paystack webhooks doc](https://paystack.com/docs/payments/webhooks/).

---

## 4. Commerce & Billing Patterns

### 4.1 Wallet vs per-plan purchase vs recurring subscription

| Pattern | Who ships it | Mechanics | Fit for Syntropy |
|---|---|---|---|
| **Prepaid wallet / balance** | PHPNuxBill ("User Balance", "Auto Renewal Package using Balance" — [docs](https://phpnuxbill.org/getting-started/introduction)); Splynx ("top-up the account balance within the portal" — [portal](https://splynx.com/blog/customer-service/customer-portal-overview/)) | Credit once (card/gateway/voucher), debit per renewal; atomic balance guards | **Already half-built**: `customers.balance_kobo`, `auto_renew`, `customer_wallet_txns` (migration `000032`); retention worker debits and provisions renewals (`internal/retention/retention.go:148-261`). **Missing: any funding endpoint** — `retention.WalletTopUp` (line 298) has no caller |
| **Per-plan direct purchase** | Everyone (incl. Syntropy today) | Intent → checkout → webhook → provision | ✅ live and healthy end-to-end |
| **Recurring subscription / autopay** | Visp (autopay + auto-enroll at signup), Azotel (auto-pay card/direct-debit), WispHub (gateway subscriptions), Paystack native subscriptions | Card-on-file / authorization token; dunning on failure | **Schema-ready, PSP-ready**: `customers.auto_renew` exists; Paystack supports merchant-initiated recurring charges via `data.authorization.authorization_code` (`reusable: true`) with `subscription.create`/`not_renew` events ([webhooks doc](https://paystack.com/docs/payments/webhooks/), 2026-10). Not wired |
| **Grace periods** | Syntropy-specific; rare elsewhere (Splynx does dunning reminders instead) | Unpaid short window while checkout completes | ✅ exists with MAC/IP/phone rate limits (`internal/grace/service.go`; org `grace_policy` in data model §6) |

### 4.2 Webhook → fulfillment idempotency & verification (Paystack)

- **Signature:** `x-paystack-signature` = HMAC-SHA512 of the **raw body** with the secret key; verify before parsing/processing ([Paystack webhooks](https://paystack.com/docs/payments/webhooks/), 2026-10).
- **Respond fast:** acknowledge with 200 quickly; retries are ~every 3 min for the first 4 tries, then hourly for up to 72 h — so handlers must be **idempotent because duplicates are guaranteed** ("If the same webhook is sent multiple times... avoid double fulfillment").
- **Verify, don't trust:** the docs direct you to **Verify Transaction** (`GET /transaction/verify/:reference`) as the authoritative check; verify-before-fulfill avoids forged/failed events.
- **Fraud:** Paystack runs "Chargeback and Fraud Monitoring Programs" that flag merchants with excessive fraud disputes ([support article](https://support.paystack.com/en/articles/4513922)); card-testing (small charges to validate stolen cards) is the merchant-side exposure a low-value hotspot checkout invites — secondary sources: [Stripe on card testing](https://stripe.com/en-jp/resources/more/what-is-card-testing-fraud-heres-how-you-can-protect-your-business), [hCaptcha](https://www.hcaptcha.com/learning/fraud-prevention/card-testing-fraud). Controls that matter here: minimum charge amount (Syntropy floor `price_kobo >= 5000`), per-IP/phone intent rate limits, no pre-auth endpoints.
- **Syntropy status:** ✅ matches the doc's guidance exactly — HMAC verify in `webhooks/handler.go:133-137` (and gateway adapters line 93-97), **ACK-fast enqueue** (`EnqueuePaidHint` → outbox `verify_and_fulfill`, `payments/service.go:780-816`), worker re-verifies via provider API (`FulfillPaidHint`, line 817-833), refund/dispute → `RevokeByReference`. Idempotency: unique `paystack_reference`/`transaction_id` + `idempotency_key`.

### 4.3 Voucher + account hybrid

- PHPNuxBill's history is the template: vouchers were the original product ("first made specifically for selling Vouchers"), and once accounts arrived they became "only an alternative" — a voucher is activated **into the logged-in account**, extending/renewing that account's plan ([how-it-works](https://phpnuxbill.org/getting-started/how-its-works)).
- **Syntropy status:** ✅ voucher redemption is fully built (`agents.RedeemVoucher`, `internal/agents/service.go:568+`; routes `/v1/portal/redeem` in `cmd/api/main.go:268-269`) but it mints a *standalone* entitlement — a customer with an account cannot currently apply a voucher to their account's remaining time. `entitlements.Extend` (admin-only, `internal/entitlements/service.go:122-123`) already implements the "add duration + refresh Session-Timeout via CoA" primitive the hybrid needs.
- Bonus: multi-use vouchers (`max_redemptions`) already exist (`migrations/000025`), useful for family/shared accounts later.

---

## 5. Verification & Anti-Abuse for Self-Registration

**Release scope:** Email verification, SMS OTP and other OTP channels are future options. Signup/login throttling, password hashing, session security and purchase-ownership checks remain initial-release requirements. Do not automatically attach existing purchases or wallet value by matching an unverified phone number.

| Control | Options & evidence | Syntropy status |
|---|---|---|
| **SMS OTP** | Termii **Send Token API** (send+verify OTP across SMS/WhatsApp/voice/email) — [developers.termii.com/send-token](https://developers.termii.com/send-token); Nigerian **DND** numbers need the **DND (Transactional) route**, not the Generic (Promotional) route — [messaging API](https://developers.termii.com/messaging-api), [Termii DND explainer](https://blog.termii.com/the-dnd-service-in-nigeria-everything-you-need-to-know). Cost is per-SMS (provider pricing; not published on doc pages — unverified). Termii is already the modeled SMS provider (`comms_credentials.termii_*`, data model §6) | ⚠️ plumbing exists (`internal/comms`, `notification_logs` has an `otp` event type in the data model) but no OTP endpoint; no termii token API call found in code |
| **Email verification** | Free, but weaker identity anchor; block disposable domains — widely-used list: [disposable-email-domains/disposable-email-domains](https://github.com/disposable-email-domains/disposable-email-domains). Secondary sources on layering OTP + email exist; treat as secondary | ❌ nothing; `customers.email` is a nullable free-text column |
| **Signup/OTP rate limiting** | Limit **before** the provider call; cap per phone+IP+device, short expiry, bounded attempts (secondary: [Prelude OTP best practices](https://prelude.so/blog/otp-best-practices), [Centinel on SMS pumping](https://www.centinelanalytica.com/blog/prevent-otp-request-abuse)). PHPNuxBill ships the minimal version: file-based OTP, 20-min expiry (`register.php`). Syntropy's `portal_rate_counters` table (data model §11) exists for exactly this and is **unused**; the portal runs an in-memory per-IP limiter only (`internal/portal/handler.go:448-592`) | ⚠️ per-IP in-memory only; DB-backed counters available but unwired |
| **Account sharing** | RADIUS `Simultaneous-Use` per plan (`shared_users`) + `Port-Limit` (✅ both written today); multi-session detection via `radacct` (distinct `callingstationid` per username window — data already collected; Class=entitlement_id just landed per the AAA doc) | ⚠️ enforcement yes; detection/reporting missing |
| **Data protection (Nigeria NDPA 2023)** | Six lawful bases (§25), controller bears the burden of proving consent (§26), data-subject rights incl. access/rectification; NDPC (ndpc.gov.ng) + GAID are the authority. Durable accounts raise the bar vs throwaway credentials: store least PII, hash passwords (argon2/bcrypt), honor erase/export. Retention of accounting logs: Syntropy already rotates/archives `radacct` by policy (data model §11; `internal/retention`, `internal/privacy`) | ✅ `customers.Erase` (NDPR-style strip, `internal/customers/service.go:289-319`) + `Export` (line 247) exist; privacy retention worker runs in the worker loop (`cmd/worker/main.go:88`). Password hashing for **customer accounts** must be added at the app layer (radcheck cleartext constraint noted in §3.1) |

---

## 6. UX Best Practices for Prepaid Self-Service Portals

1. **Captive portal → create account with phone and password → choose plan → pay → online.** No email or SMS verification step in the initial release. Gate already has plan cards + intent polling; guest purchase remains available, with optional account creation afterward. A guest purchase can be attached only with an authenticated account and valid purchase/restore proof, never by matching a phone alone. Splynx's verified signup remains a future-flow reference ([self-registration](https://splynx.com/blog/system-configuration/splynx-self-registration/)).
2. **Show usage and money together.** Sonar shows a 12-period usage graph and sells Data Top-Offs from the cap warning; Splynx shows balance + CAP/FUP status + add-on traffic on one dashboard ([Sonar portal](https://docs.sonar.expert/getting-started/how-to-using-sonar-s-customer-portal), [Splynx portal](https://splynx.com/blog/customer-service/customer-portal-overview/)). Syntropy has the data: `entitlements.bytes_used` (folded), `radacct` live octets, RFC 8908 `bytes-remaining`/`seconds-remaining` already served (`internal/portal/captive.go`), and a `/stats` page (`apps/web/src/app/(portal)/p/[slug]/stats`).
3. **Multi-device honesty.** Plans carry `shared_users`; the portal should say what a plan allows and let the customer see sessions (Syntropy: `session_bindings` MAC + `/stats`). Don't promise "logged in forever" — Apple rotates MACs on open SSIDs (§3.4); ship "open the portal, tap reconnect."
4. **Low-bandwidth / low-end devices.** Keep the portal shell tiny, no-JS fallbacks, PAP POST over same-origin (already the Syntropy last-mile doctrine — `connect.html`). This is Syntropy practice + secondary platform folklore (Antamedia/MikroTik templates); no formal standard — treat as secondary.
5. **Keep recovery separate from the login identifier.** Initial-release login uses phone and password. Automated email/SMS password reset is deferred; forgotten-password recovery requires a support-assisted process with independent ownership evidence. Existing purchase restore capabilities can prove ownership of their specific grants, but knowing a phone number cannot reset an account or claim its history. The current phone-only paid-login recovery must not bypass account protection for claimed grants (see the companion audit).

---

## 7. How This Maps to Syntropy Today (verified against code)

**What exists (file-path evidence):**

- **Per-purchase identity, by design.** RADIUS username = `e_<uuid>`/`p_<uuid>` from the entitlement; "Phone and voucher code are display/restore only — never the AAA key" (`services/api/internal/radiuswriter/username.go:79-91`, ADR-0006). Random 16-char password, `Cleartext-Password` + `Simultaneous-Use` + `Expiration` + `NAS-Identifier` rows in radcheck, plan attrs in radreply (`radiuswriter/provision.go:120-241`, `attrs.go:125-188`). Once-only reveal with a 15-min window (`provision.go:325-377`).
- **Customer CRM shadow, not an account.** `customers` = phone-keyed org record with name/email/notes/status/consent, `created_from` ∈ {portal, admin, payment, voucher}; auto-created from the checkout phone (`payments/service.go:1101-1102`); **no password, no login** (`migrations/000025_voucher_format_and_customers.up.sql:13-28`; `internal/customers/service.go`). All `/v1/customers*` routes are org-JWT admin routes (`cmd/api/main.go:504-510`).
- **Portal = per-purchase flows only.** Packages, payment methods, intent create/poll/confirm, grace, restore-token, phone recovery, voucher redeem — nothing that authenticates a *person* across purchases (`cmd/api/main.go:255-271`; `internal/portal/handler.go`).
- **Commerce engine is production-grade and account-agnostic.** BYOK multi-PSP (Paystack/Monnify/OPay), HMAC-verified webhooks → ACK-fast outbox → provider-verified fulfillment → entitlement → provision; refund/dispute revocation (`internal/webhooks/handler.go`, `internal/payments/service.go`, `internal/gateway`).
- **Wallet + auto-renew: schema and worker exist, no entry door.** `customers.balance_kobo`, `auto_renew`, `customer_wallet_txns` (`migrations/000032_customer_wallet.up.sql`); `SweepRenewals` debits and provisions `auto_renew` entitlements with SMS-on-failure (`internal/retention/retention.go:148-261`, wired in `cmd/worker/main.go:88`); `WalletTopUp` defined but never called (`retention.go:298`); no portal route credits a wallet.
- **Device persistence niches.** Registered MAC devices (`devices` table + per-router `mac_auth_password`, `migrations/000030/000031`) and `mac-cookie`+`cookie` login already on the hotspot profile (`fleet/network_config.go:187`).
- **CoA upgrade + disconnect** (`internal/outbox/worker.go:289-542`), **FUP rate step** (`radiuswriter/fup.go`), **admin Extend/Regenerate** (`internal/entitlements/service.go:122,299`).

**What's missing (the gap the operator is asking about):**

| Gap | Today | Needed for self-service accounts |
|---|---|---|
| Customer identity | phone-keyed CRM row, no credentials | org-scoped account: normalized phone login identifier + **argon2id hash**; phone ownership remains unverified |
| Login/session | none (portal is anonymous per-purchase) | portal session cookie + login/register/logout endpoints under `/v1/portal`; no OTP endpoint in the initial release |
| "My plans" timeline | entitlement list only in admin UI (`custH.Entitlements`) | customer-facing active/expired entitlements, usage, balance |
| Wallet funding | `WalletTopUp` uncalled | wallet top-up as a payment intent kind + webhook fulfillment (engine exists) |
| Voucher→account | voucher mints standalone entitlement | redeem into balance or extend account plan (Extend primitive exists) |
| Recurring | `auto_renew` flag debits wallet only | optional Paystack `authorization_code` recurring charge |
| Verification and abuse controls | no OTP endpoints; per-IP in-memory limiter; `portal_rate_counters` unused | initial release: DB-backed account/IP limits and ownership checks; email/SMS verification and OTP-specific controls deferred |

Note the posture guardrail from `docs/research/2026-10-03-signup-lockdown-multi-tenant-posture.md`: customer surfaces (`/p/<slug>`, `/v1/portal/*`, `/v1/captive/*`) are deliberately public and stay public — customer self-registration is additive there and does not reopen operator self-signup.

---

## 8. Recommended Design Direction (prioritized)

### P1 — Portal-layer accounts; RADIUS identity stays per-entitlement

Keep ADR-0006 intact: the RADIUS username remains `e_<uuid>` per entitlement (fresh `Simultaneous-Use`/`Expiration`/plan-attr semantics per purchase, zero churn in `radiuswriter`, `acctsync`, FreeRADIUS). Add durability **above** it:

1. New `customer_accounts` (org_id, normalized phone unique per org, password_hash [argon2id], status, created_from). Phone ownership remains unverified; do not populate verification timestamps without proof. Email is not required for signup. Link `entitlements.customer_account_id` as the authorization owner; the existing `entitlements.customer_id` → `customers.id` relation remains a CRM association and cannot establish ownership from a phone match.
2. Portal endpoints: `POST /v1/portal/{slug}/auth/register|login|logout`, `GET /v1/portal/me` (entitlements + usage + balance). No verification/OTP endpoint in the initial release. Signed cookie (HttpOnly, SameSite), 30-day sliding session, subject to the companion audit's session-security requirements.
3. Buying a plan while logged in = same `CreateIntent` path, but stamp `customer_account_id`; webhook → provision unchanged. Re-login shows every past purchase; "Buy again / extend" buttons re-enter the flow.
4. Login UX on the hotspot: returning customer opens portal → sees active entitlement → one-tap `connect.html` PAP reconnect (no credential reveal needed — build the login payload from the entitlement's radcheck at request time via the existing handoff pattern).

Why this shape wins: PHPNuxBill/Splynx prove the model; it reuses 100% of the verified commerce/AAA engine; it never puts a durable password into `radcheck` (which PAP-reveal constraints currently force to be cleartext).

### P1 — Password authentication & rate limiting before launch

- Register and log in from the captive portal using **phone number + password**. No email verification, SMS code or other OTP is required or sent for these flows.
- Use DB-backed counters in `portal_rate_counters` for registration and login, with account/normalized-phone and IP limits shared across API instances. Retain password hashing with argon2id and the companion audit's session and authorization controls.
- Bind new purchases to the authenticated account on the server. Claiming older purchases requires independent purchase/restore proof or reviewed support evidence; unverified contact matching must not expose history, wallet balances or reconnect credentials.
- Automated email/SMS password reset is deferred. Define support-assisted recovery with independent evidence and session revocation. Keep privacy notices, marketing consent and account erasure/export requirements explicit.

### Later — Optional contact verification

- Revisit email verification and SMS OTP via Termii when needed. OTP endpoints, provider setup, delivery budgets, expiry/replay controls and optional disposable-email filtering belong to that later workstream and are not initial-release dependencies.

### P2 — Wallet top-up + voucher-into-account (the "buy whichever plan suits me" loop)

- Expose wallet funding: a `kind=wallet_topup` payment intent (min ₦ floor already enforced at `price_kobo >= 5000`), fulfilled by the same webhook→verify→credit path (call the orphaned `retention.WalletTopUp`), receipt via existing comms.
- "Extend my plan from balance" button: debit wallet → `entitlements.Extend`-style extension (duration + refreshed `Session-Timeout`) → enqueue **CoA upgrade** (`outbox` `upgrade`, already built) so an online session picks up new time without reconnect.
- Voucher redemption gains an account mode: credit balance or extend, falling back to today's standalone-entitlement behavior for anonymous redemption (agents/vouchers unaffected).
- This activates the already-shipped auto-renew worker (`SweepRenewals`) with real funding, plus SMS renew-failure notices (already coded, `retention.go:263-287`).

### P2 — Recurring auto-renew on Paystack (optional, after wallet proves out)

Store `authorization.authorization_code` on successful checkout (Paystack marks it `reusable`), charge it on expiry when `auto_renew` is set, fall back to wallet, then SMS dunning. All guarded by the same verify-before-fulfill discipline ([Paystack webhooks](https://paystack.com/docs/payments/webhooks/)). Card-testing exposure stays bounded by the ₦500 minimum and intent rate limits.

### P3 — Device persistence & harder auth, priced honestly

- Extend the `devices` MAC-auth niche to consumer devices ("remember this phone"), with the explicit caveat that Apple rotates MACs on open SSIDs (~2 weeks) so it is best-effort ([support.apple.com/en-us/102509](https://support.apple.com/en-us/102509)).
- Consider salted-hash password storage in `radcheck` for account-era RADIUS users once the portal builds logins itself (PAP verifies any hash; loses the reveal-once feature, which accounts make unnecessary).
- Multi-session/share detection as admin analytics over `radacct` distinct `callingstationid` per account window (Class attribute already lands per the AAA doc).
- Keep 802.1X/WPA-Enterprise, Passpoint OSU, and OpenRoaming on the watchlist — none are buildable on the current open-SSID MikroTik/Grandstream estate (§2, §3.4).

### Not recommended

- **Making the customer phone/email the RADIUS username** (the PHPNuxBill literal model): it couples a credential to per-plan `Simultaneous-Use`/`Expiration` semantics, breaks the `e_` convention `acctsync` and admin tooling join on, and buys nothing the portal-layer account doesn't. If ever wanted, `u_<account_id>` prefixed radcheck rows are a clean later migration.
- **Auto-login via MAC alone as a product promise**: unachievable on open SSIDs per Apple/Android docs; market it as one-tap reconnect.
- **Adding email/SMS verification to the initial signup flow**: it is deferred by product scope. Account login throttling and authorization remain required; using an OTP provider later does not replace those controls.

---

## 9. Sources

**Platforms / prior art**
- [MikroTik User Manager (official)](https://help.mikrotik.com/docs/spaces/ROS/pages/2555940/User+Manager) · [MikroTik HotSpot / captive portal](https://help.mikrotik.com/docs/spaces/ROS/pages/56459266/HotSpot+-+Captive+portal) · [MikroTik RADIUS attributes (VSA 14988)](https://help.mikrotik.com/docs/spaces/ROS/pages/328097/RADIUS)
- [PHPNuxBill introduction](https://phpnuxbill.org/getting-started/introduction) · [how it works](https://phpnuxbill.org/getting-started/how-its-works) · [register.php](https://github.com/hotspotbilling/phpnuxbill/blob/master/system/controllers/register.php) · [devices/Radius.php](https://github.com/hotspotbilling/phpnuxbill/blob/master/system/devices/Radius.php) · [order.php](https://github.com/hotspotbilling/phpnuxbill/blob/master/system/controllers/order.php)
- [Splynx self-registration](https://splynx.com/blog/system-configuration/splynx-self-registration/) · [customer portal](https://splynx.com/blog/customer-service/customer-portal-overview/) · [wiki: MikroTik hotspot + RADIUS](https://wiki.splynx.com/network-management/authentication_of_customers/mikrotik_hotspot_radius)
- [Sonar customer portal docs](https://docs.sonar.expert/getting-started/how-to-using-sonar-s-customer-portal) · [portal config checklist](https://docs.sonar.expert/baseline-config/customer-portal-configuration-checklist)
- [Powercode Command](https://powercode.com/command) · [Visp AutoPay](https://visp.net/help_documentation/configure-autopay-in-visp/) · [Azotel SIMPLer features](https://azotel.com/simpler-features) · [WispHub payment-gateway docs](https://wisphub.net/documentacion/pasarelas-de-pago-23/) · [Antamedia self-service portal](https://antamedia.com/self-service-customer-portal/)
- [pfSense captive portal configuration](https://docs.netgate.com/pfsense/en/latest/captiveportal/configuration.html) · [OPNsense RADIUS how-to](https://docs.opnsense.org/manual/how-tos/user-radius.html) · [CoovaChilli chilli.conf(5)](https://coova.github.io/CoovaChilli/chilli.conf(5).html) · [coova-chilli doc/attributes](https://github.com/coova/coova-chilli/blob/master/doc/attributes)

**Standards**
- [RFC 5176 — Dynamic Authorization (CoA/Disconnect)](https://www.rfc-editor.org/info/rfc5176) · [RFC 2865/2866/2869 — RADIUS AAA](https://www.rfc-editor.org)
- [WISPr (Wikipedia overview)](https://en.wikipedia.org/wiki/WISPr) · [Microsoft WISPr authentication](https://learn.microsoft.com/en-us/windows-hardware/drivers/mobilebroadband/wispr-authentication) · [Cisco Catalyst 9800 Hotspot 2.0 config](https://www.cisco.com/c/en/us/td/docs/wireless/controller/9800/16-12/config-guide/b_wl_16_12_cg/hotspot2.html) · [WBA OpenRoaming](https://wballiance.com/openroaming/how-it-works) · [MikroTik forum: 802.11u on wifi-qcom-be](https://forum.mikrotik.com/t/802-11u-hotspot-2-0-interworking-anqp-on-wifi-qcom-be-hap-be-media-and-wifi-mediatek-hap-be-lite/271241)

**RADIUS mechanics**
- [FreeRADIUS Authentication wiki (password storage vs protocol)](https://wiki.freeradius.org/features/Authentication) · [rlm_pap reference](https://www.freeradius.org/documentation/freeradius-server/4.0.0/reference/raddb/mods-available/pap.html) · [rlm_mschap reference](https://www.freeradius.org/documentation/freeradius-server/4.0.0/reference/raddb/mods-available/mschap.html) · [rlm_chap how-to](https://www.freeradius.org/documentation/freeradius-server/4.0.0/howto/modules/chap/index.html) · [Simultaneous-Use how-to](https://www.freeradius.org/documentation/freeradius-server/3.2.11/howto/simultaneous_use.html) · [rlm_sqlcounter wiki](https://wiki.freeradius.org/modules/Rlm_sqlcounter)

**Device identity**
- [Apple: use private Wi-Fi addresses](https://support.apple.com/en-us/102509) · [Apple Platform Security: Wi-Fi privacy](https://support.apple.com/guide/security/sec31e483abf/web) · [Android MAC randomization behavior](https://source.android.com/docs/core/connect/wifi-mac-randomization-behavior)

**Commerce / payments**
- [Paystack webhooks (HMAC-SHA512, retries, duplicates, IP allowlist, subscriptions, authorization_code)](https://paystack.com/docs/payments/webhooks/) · [Paystack verify payments](https://paystack.com/docs/payments/verify-payments/) · [Paystack chargeback & fraud monitoring programs](https://support.paystack.com/en/articles/4513922) · [Stripe: card testing (secondary)](https://stripe.com/en-jp/resources/more/what-is-card-testing-fraud-heres-how-you-can-protect-your-business)

**Verification / privacy**
- [Termii messaging API (DND vs generic route)](https://developers.termii.com/messaging-api) · [Termii send token (OTP)](https://developers.termii.com/send-token) · [Termii DND explainer](https://blog.termii.com/the-dnd-service-in-nigeria-everything-you-need-to-know) · [disposable-email-domains list](https://github.com/disposable-email-domains/disposable-email-domains) · [Prelude OTP best practices (secondary)](https://prelude.so/blog/otp-best-practices) · [Centinel: OTP abuse/SMS pumping (secondary)](https://www.centinelanalytica.com/blog/prevent-otp-request-abuse) · [Nigeria Data Protection Act 2023 (official PDF)](https://cert.gov.ng/ngcert/resources/Nigeria_Data_Protection_Act_2023.pdf) · [NDPC — ndpc.gov.ng](https://ndpc.gov.ng)

**Syntropy code evidence (this repo)**
- `services/api/internal/radiuswriter/username.go`, `provision.go`, `attrs.go`, `fup.go`, `gigawords.go`
- `services/api/internal/portal/handler.go`, `captive.go`; `services/api/internal/payments/service.go`; `services/api/internal/webhooks/handler.go`
- `services/api/internal/customers/service.go`, `handler.go`; `services/api/internal/retention/retention.go`; `services/api/internal/restore/service.go`; `services/api/internal/agents/service.go`; `services/api/internal/entitlements/service.go`; `services/api/internal/outbox/worker.go`
- `services/api/cmd/api/main.go` (routes), `services/api/cmd/worker/main.go` (retention wiring)
- Migrations: `services/api/migrations/000025_voucher_format_and_customers.up.sql`, `000030_router_mac_auth.up.sql`, `000031_devices.up.sql`, `000032_customer_wallet.up.sql`
- `services/api/internal/fleet/network_config.go` (hotspot profile `login-by`), `services/api/internal/fleet/rsc.go` (walled garden)
- `docs/design/2026-08-03-syntropy-data-model.md`, `docs/design/2026-08-26-captive-portal-e2e-system-design.md`, `docs/research/2026-10-03-signup-lockdown-multi-tenant-posture.md`, `docs/research/2026-10-08-captive-portal-standards-device-agnostic.md`, `docs/research/2026-10-08-radius-aaa-accounting.md`
