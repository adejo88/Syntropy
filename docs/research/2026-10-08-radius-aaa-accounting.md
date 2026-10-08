# RADIUS AAA Accounting — Standards, How Syntropy Uses It, Best-Practice Gaps

- **Date:** 2026-10-08
- **Scope:** Online research into RADIUS accounting standards and operational best practice, mapped against the actual Syntropy implementation (FreeRADIUS + PostgreSQL + MikroTik NAS), with a prioritized list of improvements.
- **Why accounting is load-bearing here:** it is not just billing data — the RFC 8908 captive-state endpoint (`internal/portal/captive.go`) answers `captive:false` **only** when an open `radacct` row exists for the device, quota enforcement and session stats read `radacct` octets, and `session_bindings` MAC/`acct_session_id` are back-filled from accounting. Accounting is effectively the live-session source of truth for the whole portal.

---

## 1. The Standards Map

| Standard | Defines | Used here |
|---|---|---|
| RFC 2865 | RADIUS authentication | ✅ PAP via `radcheck` (Cleartext-Password), NAS-Identifier isolation |
| **RFC 2866** | **Accounting**: `Acct-Status-Type` Start(1)/Stop(2), Accounting-On(7)/Off(8), `Acct-Session-Id`, octet/packet counters, `Acct-Terminate-Cause` | ✅ default FreeRADIUS pg queries → `radacct` (one row per session, updated in place) |
| **RFC 2869** | **Interim-Update (3)**, `Acct-Interim-Interval`, **`Acct-Input/Output-Gigawords`** (32-bit wrap fix), EAP-Message | ✅ `radius-interim-update=1m` on the NAS profile; Gigawords both directions (below) |
| RFC 5176 | CoA / Disconnect-Messages | ✅ outbox → `coaclient` over WG UDP 3799 (disconnect on expiry/quota, "upgrade" on plan change) |
| RFC 6614 (RadSec) | RADIUS over TLS (TCP 2083) | ❌ not used — RouterOS 7.16+ supports it (secret forced to `radsec`) |
| CVE-2024-3596 (BlastRADIUS) | MD5 chosen-prefix forgery of Response Authenticator on Access-Request-less traffic | ✅ flipped 2026-10-08: `require_message_authenticator = yes` + `limit_proxy_state = yes` on both clients (fleet requires RouterOS ≥7.15; per-NAS `= no` documented as the only rollback) |

## 2. The Accounting Lifecycle in Syntropy (verified against code)

```
Redeem ──▶ radcheck/radreply_auth provisioned (radiuswriter: attrs.go)
   │        Mikrotik-Rate-Limit · Mikrotik-Group syntropy-Ndev · WISPr-BW
   │        Mikrotik-Total-Limit + Mikrotik-*-Gigawords (64-bit byte caps, attrs.go:174-186)
   │        Session-Timeout (radreply_auth override)
Phone login ──▶ RADIUS Access-Request(PAP) ──▶ Access-Accept ──▶ Accounting Start  ┐
Interim-Update every 60s (RB-15: intentional, pairs with CloseStale 4 min)         │ radacct
Exhausted/expired ──▶ acctsync.enforceActive ──▶ outbox ──▶ CoA Disconnect ◀───────┘ single row
Logout/reject ──▶ Accounting Stop (Acct-Terminate-Cause)
NAS reboot ──▶ Accounting-On/Off ──▶ FreeRADIUS delete_stale_sessions=yes closes that NAS's rows
Worker (15s): acctsync.Sync = foldStopped (closed octets → entitlements.bytes_used)
              + refreshOpenUsage (GREATEST(acct octets, stored))
              + enforceActive (track acct_session_id, backfill MAC from callingstationid,
                enqueue coa_disconnect "data_exhausted" when QuotaExhausted)
              + CloseStale(4m) fast path · PurgeGhosts(1h) backstop (worker.go:157-169)
```

The design deliberately splits roles: **`radacct` = live truth** (am I online, how many octets so
far), **`entitlements.bytes_used` = folded commercial record** (`acctsync.FoldedUsage` merges
closed-session octets with the open session), and **radreply_auth = the enforcement knobs**
(Session-Timeout, rate) that `acctsync.refreshReplyLimits` keeps current.

## 3. Best-Practice Conformance Matrix

| Practice | Source | Syntropy status | Evidence |
|---|---|---|---|
| One row per session, updated in place (Start/Interim/Stop) | RFC 2866 + FR default queries | ✅ default pg queries | `sql` module `$INCLUDE queries.conf` |
| Interim updates as liveness signal | RFC 2869 | ✅ 60 s (NAS profile), intentional | `attrs.go:145` (RB-15) |
| Stale-session cleanup ≈ 2.5–4× interim interval | FR community heuristic | ✅ CloseStale 4 min + PurgeGhosts 1 h | `worker.go:157-169` |
| **Accounting-On/Off handling** (NAS reboot closes stale rows) | RFC 2866 | ✅ `delete_stale_sessions = yes` | `sql` module |
| 64-bit octets (Gigawords) — both NAS→server and server→NAS caps | RFC 2869 | ✅ `SplitOctetsGigawords` for caps; default queries fold radacct Gigawords | `gigawords.go`, `attrs.go:183` |
| Session/quota enforcement beyond Accept-time limits | RFC 5176 | ✅ CoA disconnect (`data_exhausted`, expiry) + CoA upgrade | `outbox/worker.go:151,290,318` |
| Identity back-fill from accounting (`callingstationid` → MAC, `acct_session_id`) | — | ✅ `enforceActive` | `sync.go:121-135` |
| Post-auth trail must not store credentials | best practice | ✅ owned INSERT writes username/reply only (AAA-02) | `sql` module `post-auth` |
| DB connection hygiene under accounting load | ops | ✅ bounded pool, `uses=1000`, `lifetime=1800` | `sql` module `pool` |
| Session-Timeout bounding lifetime | RFC 2865/2866 | ✅ radreply_auth + refreshReplyLimits push | `sync.go:191` |
| Dual-stack double counting | — | ✅ n/a (hotspot v4-only, IPv6 forwarded traffic dropped) | bootstrap v6 rules |
| **Message-Authenticator required end-to-end** | CVE-2024-3596 | ⚠️ compat mode only (`= no`); RouterOS ≥7.15 can do better | `clients.conf` (RC-4d) |
| **Per-NAS shared secrets** | best practice | ⚠️ single secret on `0.0.0.0/0` catch-all; isolation via radcheck NAS-Identifier. NAS registration already exists (`fleet/service.go` INSERT INTO nas); unique secrets are transport-bound — behind CGNAT the source IP is the WAN address, so they require WG-scoped or RadSec transport first (RouterOS 7.16+ RadSec) | `clients.conf`, `service.go` |
| **Accounting rows self-describing (Class attr)** | RFC 2866 §5.5 | ✅ end-to-end 2026-10-08: `Class = entitlement_id` at Access-Accept (`attrs.go`) → NAS echo → FreeRADIUS 3.2 `class` opt-in (patch-sql-queries.sh) + migration 000045 `radacct.class` persists it on Start/Interim/Stop | `radiuswriter`, `patch-sql-queries.sh` |

## 4. Prioritized Recommendations

### P1 — BlastRADIUS closure plan (security)

The current compat mode is a documented, deliberate stopgap (RC-4d): RouterOS builds older
than 7.15 do not send Message-Authenticator, and requiring it would reject them. Best practice
post-CVE-2024-3596 is **require everywhere**: RouterOS **7.15+** added per-RADIUS-client
"require message auth", and FreeRADIUS supports `require_message_authenticator = yes` +
`limit_proxy_state = yes`.

Concrete plan: the bootstrap already pins RouterOS 7.x —
1. extend the bootstrap/router-version gate to require **≥7.15** for new enrollments;
2. record the ROS version already reported by `/v1/edge/enroll` per router;
3. once the fleet's minimum version crosses 7.15, flip both client flags to `yes`
   (config-only change, no schema impact). Interim compensating control: RADIUS UDP 1812/1813
   is reachable only from NAS WAN IPs today — consider scoping the catch-all to observed
   source ranges if the fleet is stable.

### P2 — `Class = entitlement_id` on Access-Accept (robustness + analytics)

RFC 2866 §5.5: the server sends `Class`, the NAS **must** echo it unchanged in every
Start/Interim/Stop. Setting `Class = <entitlement_id>` makes every `radacct` row
self-describing — joins stop depending on the `e_<uuid>` UserName convention, multi-NAS
(third-party AP) accounting lands pre-attributed, and per-session revenue reporting
(vouchers → entitlement → radacct) becomes a straight join. One reply line in
`radiuswriter`, one column read where needed.

### ~~P2 — Standardize interim cadence via `Acct-Interim-Interval` reply~~ (already done)

Correction on first research pass: the Access-Accept reply **already emits
`Acct-Interim-Interval: 60`** (`attrs.go`, RB-15 — the same value the NAS profile carries).
The only remaining nicety is making the value per-plan-tier configurable; no code change
required for correctness.

### P3 — Per-NAS secrets / transport scoping (defense in depth)

Today one secret protects the `0.0.0.0/0` catch-all (needed for CGNAT WAN sources;
isolation is radcheck-level). Two incremental upgrades, in order: (a) populate the `nas`
table per router and flip `read_clients = yes` alongside the catch-all once every NAS is
registered, giving per-NAS secrets and per-client flags (including the P1 flip per NAS);
(b) longer term, move auth/acct into the WireGuard tunnel for NASes that support it —
RouterOS 7.16+ RadSec (RFC 6614) or plain UDP scoped to the WG subnet removes the public
UDP surface entirely (note RouterOS RadSec forces the secret to `radsec`).

### P3 — Accounting as the analytics feed

`radacct` is already a clean fact table (session, octets in/out, NAS, terminate cause,
timestamps). With the Class attribute now emitted, admin reporting (the PnL/sessions pages) can be
served by pure SQL views: per-site concurrent-session curves, plan-usage histograms, churn
at expiry, FUP threshold hit-rates — no new write path, just read models over data already
collected.

### Not recommended

- **Insert-only accounting** (append every packet): breaks the FR default model, multiplies
  write load for little gain at this scale; the fold + GREATEST reconcile already gives an
  auditable trail.
- **Removing the UserName convention now**: keep `e_<uuid>` usernames; add Class as a
  redundant key, migrate reads later.

## 5. Sources

- [RFC 2866 — RADIUS Accounting](https://www.rfc-editor.org/info/rfc2866)
- [RFC 2869 — RADIUS Extensions (Interim-Update, Gigawords)](https://www.rfc-editor.org/info/rfc2869)
- [RFC 5176 — Dynamic Authorization (CoA/Disconnect)](https://www.rfc-editor.org/info/rfc5176)
- [RFC 6614 — RadSec (RADIUS over TLS)](https://www.rfc-editor.org)
- [FreeRADIUS — Acct-Status-Type subsystem (session semantics, uniqueness pitfalls)](https://freeradius.org/rfc/acct_status_type_subsystem)
- [FreeRADIUS — Proxying RadSec](https://freeradius.org)
- [MikroTik — RADIUS docs (require message auth, RadSec secret=radsec)](https://help.mikrotik.com/docs/spaces/ROS/pages/328097/RADIUS)
- [MikroTik forum — 7.15 "require message auth" behavior](https://forum.mikrotik.com/t/resolved-how-to-fix-mikrotik-login-failed-with-radius-added-require-message-auth-option-on-v7-15/176604)
- [Cisco ISE — Blast-RADIUS (CVE-2024-3596) mitigation](https://www.cisco.com/c/en/us/support/docs/security/identity-services-engine/222287-blast-radius-cve-2024-3596-protocol-sp.html)
- [NVD — CVE-2024-3596](https://nvd.nist.gov)
- [IANA RADIUS Types registry (Acct-Status-Type values)](https://www.iana.org/assignments/radius-types)
