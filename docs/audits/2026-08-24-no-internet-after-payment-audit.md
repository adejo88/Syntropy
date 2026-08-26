# Audit Report: No Internet Access After Voucher Redemption or Payment

| | |
|---|---|
| **Date** | 2026-08-24 |
| **System** | Syntropy Wi-Fi monetization platform (API `services/api`, Web `apps/web`, Worker, Hub-Agent, FreeRADIUS `deploy/radius`) |
| **Symptom** | Payment completes / voucher redeems successfully (DB shows entitlement `active`), but the customer device never gets internet access |
| **Severity** | **Critical — revenue-blocking**, affects 100% of paid/redemption flows |
| **Scope** | Full-stack trace: portal UX → payment webhook → outbox → RADIUS provisioning → FreeRADIUS → RouterOS hotspot |

---

## 1. Executive Summary

The billing pipeline is **not** the bug. Payments are verified, entitlements are created,
outbox `provision` events run, `radcheck`/`radreply` rows are written, and entitlements
flip to `active`. The break is in the **last mile**: getting the paid device to actually
perform its first RADIUS authentication against the MikroTik hotspot.

There are three stacked defects, all on the post-payment auto-login path:

1. **RC-1 (primary, functional):** The portal auto-login **CHAP-hashed the password with
   a stale hotspot challenge** captured *before* checkout. After the minutes-long
   Paystack/Monnify/OPay round-trip the challenge was expired → FreeRADIUS computed a
   different MD5 → **Access-Reject on every attempt**, while the dashboard showed
   `active`.
2. **RC-2 (primary, silent):** On the HTTPS portal, the cross-origin form POST to the
   router's plain-HTTP `/login` is **blocked by browsers as mixed content with no
   JS-visible error** — the auto-submit frequently never reached the NAS at all.
3. **RC-3 (provisioning):** The bootstrap `.rsc` emitted an invalid RouterOS parameter
   (`/radius add … nas-id="…"`) **unwrapped by `on-error`**, aborting the whole import on
   freshly provisioned routers before the hotspot server/walled garden were installed;
   and `/system identity` was never set, so the tenant-isolation check item
   `NAS-Identifier == routers.nas_identifier` could never match.

All three are being remediated in the currently **uncommitted working tree** (bootstrap
v8.5, PAP-only login, router-hosted `connect.html`). This report documents the defects,
validates the fixes in flight, and lists residual gaps.

---

## 2. How Access Is Supposed To Work (trace)

```mermaid
sequenceDiagram
    participant P as Phone (CNA)
    participant N as MikroTik Hotspot
    participant G as Portal/Gate (web)
    participant API as Core API
    participant W as Outbox Worker
    participant FR as FreeRADIUS (SQL)

    P->>N: HTTP request (pre-auth)
    N-->>P: login.html → redirect to Gate ?mac&link-login&dst
    P->>G: pick package / enter voucher
    G->>API: POST /v1/portal/intents (+ mac only in return URL!)
    P->>PSP: pay (minutes elapse…)
    PSP->>API: webhook charge.success → outbox verify_and_fulfill
    W->>API: FulfillPaidHint → MarkPaid → entitlement(pending_fulfillment) + outbox provision
    W->>FR-db: ProcessProvision → radcheck/radreply/session_bindings, status=active
    G->>G: poll intent → reveal hotspot_login (handoff token)
    G->>N: AUTO-LOGIN (username/password) ← ★ where it broke
    N->>FR: Access-Request (PAP/CHAP)
    FR-->>N: Access-Accept (Session-Timeout, Rate-Limit, caps)
    N-->>P: internet
```

Key backend steps verified healthy:

| Step | Code | Status |
|---|---|---|
| Intent create, idempotency, provider registry | `payments/service.go:165-407` | ✅ |
| Webhook ACK-fast → outbox `verify_and_fulfill` | `webhooks/handler.go:98-117` | ✅ |
| Verify-with-provider + amount invariant | `payments/helpers.go:138-146`, `service.go:536-689` | ✅ |
| Entitlement + `provision` outbox (txn) | `payments/service.go:850-921` (`MarkPaid`) | ✅ |
| Voucher redeem → sync provision + MAC bind | `agents/service.go:548-688` | ✅ |
| Provisioner writes `Cleartext-Password`, `Expiration`, replies, session binding | `radiuswriter/provision.go:96-260` | ✅ |
| Expiry/data-cap sweeps, CoA disconnect | `outbox/worker.go:118-151,319-403`, `acctsync/sync.go` | ✅ |
| FreeRADIUS SQL authorize injection guard | `deploy/radius/docker-entrypoint.sh:116-185` | ✅ |

---

## 3. Root Causes

### RC-1 — Stale-challenge CHAP auto-login ⇒ guaranteed Access-Reject (Critical)

**Where:** git HEAD of

- `apps/web/src/lib/hotspot-login.ts` → `buildHotspotLogin()` (committed version)
- `apps/web/src/components/portal/credentials-card.tsx` → `submitHotspotLogin(..., { chapId, chapChallenge })`

**Mechanism:**

1. Phone hits the hotspot; MikroTik serves `login.html` carrying a **per-session CHAP
   challenge** (`$(chap-id)`, `$(chap-challenge)`), which Gate stored in its URL.
2. User pays (30 s – several minutes across PSP redirect round-trips) or types a voucher.
3. Committed `buildHotspotLogin()` decided:
   ```
   useChap = !isChapPlaceholder(chapId) && !isChapPlaceholder(chapChallenge)
   password = useChap ? mikrotikChapPassword(chapId, password, chapChallenge) : password
   ```
4. MikroTik challenges rotate (new trial/login page load during the PSP bounce). The
   posted response was MD5'd against a **dead challenge**. FreeRADIUS computes
   `MD5(chap-id + Cleartext-Password + chap-challenge)` from the live request values and
   compares → mismatch → **Access-Reject**.
5. Result: `entitlements.status='active'`, `radcheck` correct, yet every auto-login
   bounces back to Gate — precisely "paid but no internet". Both voucher and payment
   flows share this path, explaining the uniform symptom.

The working tree removes the entire CHAP client path and forces plaintext PAP
(`hotspot-login.ts` diff: *"Always PAP plaintext. CHAP-hashing … makes FreeRADIUS compare
an MD5 hex to Cleartext-Password → Access-Reject"*) and drops `http-chap` from
`login-by` in `fleet/rsc.go` (profile now `http-pap,cookie,mac-cookie`) and
`fleet/network_config.go`.

### RC-2 — Mixed-content blocking of the auto-submit (Critical, silent)

**Where:** committed `credentials-card.tsx` `submitHotspotLogin()`.

Portal is served over HTTPS (`https://syntropy.com.ng/p/<slug>`); the hotspot login
endpoint is plain HTTP on the NAS (`http://<dns-name|ip>/login`). Browsers **block
cross-origin HTTPS→HTTP form POST/fetch as mixed content with no JS-visible error**.
The committed code partially worked around this with a top-level GET navigation, but
combined with RC-1 and CNA quirks (popup blocking noted in-code), users were left on
"Connecting your phone…" forever — matching the recorded symptom video.

**Fix in working tree:** navigate the top level to a **router-hosted same-origin**
`connect.html` (`fleet/hotspot_login.go` `HotspotHTMLFiles`, served at
`GET /hotspot/{slug}/{file}`), which performs the PAP POST from the NAS origin —
no mixed content, no CNA popup path.

### RC-3 — Bootstrap `.rsc`: invalid `nas-id=` parameter + unset identity (High, fresh installs)

**Where:** `fleet/rsc.go` section 5 at HEAD (v8.4):

```
/radius add address=… secret="…" service=hotspot,login,ppp timeout=5s \
    authentication-port=… accounting-port=… nas-id="<slug>" comment=syntropy
```

Two problems:

- RouterOS `/radius add` has **no `nas-id` parameter** → the command errors. It was not
  wrapped in `:do {} on-error={}`, so on a clean import **the script aborted mid-file**:
  hotspot profile/server, walled garden, and `login.html` install never ran.
- Tenant isolation relies on `radcheck ('NAS-Identifier','==', routers.nas_identifier)`
  written by `radiuswriter/provision.go:172-175`. Nothing set `/system identity`, so the
  NAS sent its default identity → **check-item mismatch → Reject even with correct
  password**.

**Fix in working tree (v8.5):** `nas-id=` removed, `/system identity set name=<nas_id>`
added, command guarded with `on-error` logging (`rsc.go:439-456`).

### RC-4 — Contributing infrastructure findings

| ID | Finding | Evidence | Risk |
|---|---|---|---|
| RC-4a | SQL `nas` table empty on fresh VPS (`read_clients = no`); ops/CoA secret lookup fell back to `nas WHERE nasname='0.0.0.0/0'` and found nothing | `deploy/radius/raddb/mods-available/sql:28`, `outbox/worker.go:405-417` | CoA/disconnect silently no-op; mitigated by new `EnsurePlatformNAS()` boot step (`cmd/api/main.go:123-126`) |
| RC-4b | `keepalive-timeout=2m` on `syntropy-1dev` profile dropped idle hotspot hosts quickly | `fleet/rosops.go:174-178`, `tether.go:46-52` (now `none`) | Users kicked despite remaining time |
| RC-4c | OS captive-probe hosts inside the walled garden made devices believe they had internet; CNA never opened the portal | `rsc.go` `CanonicalWalledGarden` (probe hosts removed in v8.5) | Discovery failure ("don't see the portal") |
| RC-4d | `require_message_authenticator = yes` on the `0.0.0.0/0` client (BlastRADIUS hardening) will **drop all requests** from RouterOS firmware that doesn't send Message-Authenticator | `deploy/radius/raddb/clients.conf:20-27` | Verify field firmware ≥ 7.10-era patches; otherwise all auth fails regardless of app fixes |
| RC-4e | Hardcoded infra defaults replaced with required env (`SYNTROPY_RADIUS_HOST`, WG keys) + radius healthcheck wired into compose | `docker-compose.yml` diff | Positive change; ensure VPS env updated before deploy |

### Design gap (non-blocking but real): device↔session MAC is unbound until first login

- `CreateIntent` stores the buyer's MAC **only in the checkout return URL**
  (`payments/helpers.go:227-251`); the column `payment_intents.mac_address` is never
  populated (`INSERT` at `payments/service.go:283-296` omits it).
- `ProcessProvision` creates `session_bindings` **without** `mac_address`
  (`radiuswriter/provision.go:219-228`).
- Therefore the RFC 8908 endpoint `GET /v1/captive/{slug}?mac=` keeps answering
  `captive:true` after payment until (a) voucher path's `bindSessionMAC`
  (`agents/service.go:690-699`) or (b) `acctsync` backfill from `radacct.callingstationid`
  (`acctsync/sync.go:56-67`) — i.e., only *after* a successful first login.
- Impact today is degraded CNA/auto-detect UX and MAC-based restore; it becomes
  access-relevant only if you intend MAC-bound zero-touch login. Recommend persisting
  intent MAC and threading it through the `provision` payload.

---

## 4. Why "voucher OR payment" both failed

Both fulfillments converge on the identical hand-off: reveal credentials →
`CredentialsCard` auto-connect → NAS `/login` → FreeRADIUS. RC-1/RC-2 sit exactly on
that shared segment; backend ledgers diverge only in how the entitlement was funded.

---

## 5. Validation of the In-Flight Fix (working tree, uncommitted)

| Change | File(s) | Verdict |
|---|---|---|
| PAP-only `login-by`, remove `http-chap` | `rsc.go`, `network_config.go` | ✅ correct — PAP pairs with `Cleartext-Password`; authorize order injects `-sql` before modules so cleartext is available (`docker-entrypoint.sh:140-156`) |
| Router-hosted `connect.html` same-origin PAP POST | `hotspot_login.go`, `rsc.go writeConnectHTMLFallback`, web `hotspot-login.ts` | ✅ eliminates mixed content; note credentials transit as query params to the NAS page — acceptable, document it |
| Remove `nas-id=`, set identity, guard radius add | `rsc.go:439-456` | ✅ restores fresh-install provisioning and `NAS-Identifier ==` matching |
| `EnsurePlatformNAS` at API boot | `cmd/api/main.go` | ✅ populates SQL `nas` catch-all for CoA |
| Radius container pinning, healthcheck, fail-loud authorize surgery, `make test-radius` | `deploy/radius/*`, `Makefile` | ✅ strong regression guards |
| `SYNTROPY_RADIUS_HOST`/WG keys become required env | compose | ✅ prevents silent wrong-host routing |

**Deploy checklist before declaring fixed:**

1. Re-bootstrap each router with the v8.5 `.rsc` (removes legacy `cna-*` walled-garden
   entries and re-adds radius client correctly).
2. Confirm `SYNTROPY_RADIUS_SECRET` equals the secret baked into clients.conf and the
   org secret used at provisioning.
3. From the router: `/tool fetch` the four html files; verify
   `/radius print detail` (no `invalid` flag) and a test
   `/log print follow` during login showing `Access-Accept`.
4. Sanity SQL: `SELECT status,count(*) FROM entitlements GROUP BY 1;` and confirm
   corresponding `radcheck` rows exist for `e_*` usernames.
5. Test matrix: voucher on clean device · card payment on clean device · repeat inside
   iOS CNA and Android CNA · expiry sweep disconnects.

---

## 6. Recommendations (prioritized)

**P0 — ship the working tree**
1. Commit/deploy the v8.5 bootstrap + PAP-only auto-login stack (RC-1/2/3 fixes).
2. Add an end-to-end smoke: seed unused voucher → POST `/v1/portal/redeem` with
   provisioner attached → assert `ready=true`, `radcheck` row exists, then simulate NAS
   PAP auth (radtest) → expect `Access-Accept`.

**P1 — observability so this class of bug pages you**
3. Alert on `outbox.status='dead'` counts and on intents stuck
   `fulfillment_pending > 10 min` (late-fulfill sweeper exists but nothing surfaces it).
4. Log FreeRADIUS `Access-Reject` reasons (post-auth `reply` column exists —
   `radpostauth` already populated) into a dashboard grouped by
   `NAS-Identifier`/reason; RC-1 would have been visible within minutes.
5. Surface `GetIntent` provisioning lag past the frontend's 120 s poll window
   (`intent/[intentId]/page.tsx:193`) — show "we'll SMS your voucher" fallback instead
   of an eternal spinner.

**P2 — close the design gap**
6. Persist `mac_address` on `payment_intents` and include it in the `provision`
   outbox payload; set `session_bindings.mac_address` in `ProcessProvision` (mirroring
   `bindSessionMAC`) so RFC 8908 reports non-captive immediately after payment.
7. Decide policy on `require_message_authenticator` per-firmware; consider a documented
   minimum RouterOS version in `docs/ops`.
8. Keep credentials-out-of-URL improvement on the radar (connect.html reads query params;
   consider POST-ing from a tiny auto-submitted form instead).

**Best-practice notes observed (keep):** transactional outbox with reclaim/poison
thresholds; idempotent `MarkPaid` with amount invariant; once-only credential reveal via
hashed handoff tokens; fail-loud FreeRADIUS entrypoint; pinned 3.2.8 image.

---

## 7. Conclusion

Money handling was never broken. The outage is a **client-side auto-login defect
(stale CHAP challenge + mixed-content submit)** compounded by a **router-bootstrap
defect (`nas-id=` abort + identity mismatch)** — all four layers of the last mile had to
work, and none did. The uncommitted v8.5 changeset addresses each root cause correctly;
ship it behind the deploy checklist above, then land the P1 observability items so the
next regression announces itself.
