# Implementation Plan — Router Bootstrap Remediation

| Field | Value |
| :--- | :--- |
| **Document type** | Implementation Plan (Remediation) |
| **Source** | [`docs/audits/2026-10-04-router-bootstrap-best-practices-audit.md`](../audits/2026-10-04-router-bootstrap-best-practices-audit.md) (N1–N7, carried M-items) · [`docs/audits/2026-10-03-mikrotik-generated-script-audit.md`](../audits/2026-10-03-mikrotik-generated-script-audit.md) (M2/M5/M6/M7/M9 ledger) |
| **Product** | Syntropy |
| **Date** | 2026-10-04 |
| **Implementation status** | **Waves 1, 2 and 4 implemented 2026-10-04** (RB-01…RB-05, RB-07, RB-09…RB-18 code+tests; bootstrap bumped to v10.1). **Wave 3's fleet rollout (RB-06) is code-complete but canary-gated**: the push machinery, outbox event, migration 000038 and hub-agent allowances are merged; enabling it on real routers requires the device checks below (no MikroTik in the dev stack) and the canary sequence. Remote syslog stays dark until `SYNTROPY_SYSLOG_ENABLE=1` with a sink present. |
| **Work item prefix** | `RB-` (Router Bootstrap remediation; does not collide with `HP-`) |
| **Baselines honored** | MikroTik *Securing your router* checklist (§2.1 of the 2026-09-26 audit), hotspot-operator practice (§2.2), ADR 0004 / 0010 / 0012 / **0014**, ADR 0013, KD-HLD-14 |

---

## 1. Scope & goals

Close every finding the 2026-10-04 audit raised, in the order a penetration test and a fleet-scale outage would rank them:

1. **Restore already-established criteria** that regressed or never landed on some paths: cert validation on metrics (N1), telemetry that actually sends (N2), CoA source pinning (N7).
2. **Finish the second-phase hardening** the bootstrap deliberately defers: automatic hardening-pack push on first WireGuard Online, carrying `service address=`, the `admin` posture, remote syslog, romon/proxy/socks/upnp/syncookies/WAN-bogons (MT-06) and the operator-practice trio SMTP/DoH/rogue-DHCP (MT-07).
3. **Fix the generator's remaining scoping defects**: Wi-Fi radio selection (MT-02/M2) and the three blanket removes (MT-05/M5).
4. **Close the ops-plane gaps**: artifacts at rest (N3/F8), RouterOS lifecycle (N5), env-flag documentation (N6), mgmt-subnet duplication (N4), CLI debug runbook (§5 of this plan).
5. **Record the two standing decisions** as ADRs/decisions, not code comments: PAP on open Wi-Fi post-D3 (M7) and the interim-update conflict (M9).

**Non-goals (explicit):** IPv6 support (stays disabled — F6 posture), redesign of the zero-touch mechanism itself (audited as correct), raw `ip-binding type=bypassed` (forbidden by ADR 0010), RadSec (kept as the M7 fallback option, not this plan).

## 2. Delivery strategy (best practices applied)

**2.1 Every router-state change ships twice.** Bootstrap script (new imports) *and* typed `ConfigOp` batch pushed over WG (deployed routers) — never a raw-RSC fleet push. This is the HP-plan rule; it continues.

**2.2 Lockout safety ordering.** Any change that can cut management access (`service address=`, `admin` disable) is applied **only after** the router's WG handshake is confirmed Online, pushed as ops over the tunnel, never inside the bootstrap script. The OOB path (`bridge-syntropy-mgmt` / factory bridge) stays intact by design; the pack never touches it.

**2.3 Golden tests in the same PR.** Every `rsc.go`/`service.go` emit change updates `rsc_test.go` assertions in the same PR, plus the brace-balance and ordering checks. RB-16 upgrades the suite to golden files so the "asserted resources only" gap closes too.

**2.4 Device-check gate.** No MikroTik exists in the dev stack. Items marked **device check** (RB-02, RB-07, RB-08, RB-13) block *GA/fleet push*, not the code merge; the lab router is the canary for each.

**2.5 Infra before code.** Remote syslog (RB-07) needs a sink on the VPS (rsyslog/vector listening on the WG interface) — that ticket leads the code that points routers at it.

**2.6 Migrations expand-contract.** The artifact-encryption change (RB-12) adds columns first, backfills, and drops plaintext in a later migration, each with a `.down.sql`.

**2.7 Canary waves for fleet pushes.** Hardening pack rolls: lab org → one pilot org → 10% → fleet, with `PushOutcome`/apply-report failure thresholds gating each wave.

---

## 3. Phase A — restore established criteria (small, immediate)

### RB-01 — Metrics scripts honor cert validation (N1) · Medium · S

**Problem.** `MetricsEnableRSC` (`service.go:732-766`) and `MetricsEnableOps` (`service.go:771-787`) hardcode `check-certificate=no` on the 30 s telemetry fetch, even though `telemetryBaseURL` builds an HTTPS URL for public FQDNs. The bootstrap telemetry block honors the lab flag; the metrics scripts ignore it — two emitters disagreeing on the same host.

**Fix.** Extract the lab-host decision (`host == "" || localhost || raw IP`, or `SYNTROPY_FETCH_INSECURE=1`) into one helper used by `RenderRSC`, `MetricsEnableRSC`, and `MetricsEnableOps`. While there, align the payload (bootstrap sends cpu+mem; metrics sends cpu+mem+disk — send all three from both) and switch the beacon to POST with the token in a header (F7 residual) if the edge accepts it.

**Acceptance.**
- Rendered metrics RSC contains `check-certificate=no` **only** when the host is raw-IP/localhost or the flag is set; unit test renders both cases and counts occurrences.
- One helper is the single source of the decision; a test asserts bootstrap and metrics renders make the *same* choice for the same inputs.

### RB-02 — Telemetry script policy + payload parity (N2) · Medium (device check) · S

**Problem.** Both telemetry scripts run `/tool fetch` under `policy=read,write,test,policy` (`rsc.go:521`, `service.go:762`). The HTML-fetch script in the same render grants `ftp` for the same command (`rsc.go:680`) — the codebase's own convention says fetch requires the `ftp` policy. If RouterOS enforces it, every beacon dies inside `on-error={}` and the fleet heartbeat is silently dead.

**Fix.** Add `ftp` to the telemetry script policy in both emitters (harmless if unneeded, fatal-if-missing when needed).

**Device check (gates GA).** On the lab router: `/system script run syntropy-telemetry`, then `/log print where topics~"script"` for the trap; confirm a telemetry row arrives in the API. Record the result in this doc.

### RB-03 — Pin the CoA source (N7) · Low · S

**Problem.** `/radius incoming set accept=yes port=3799` (`rsc.go:394`) accepts from any peer; the firewall limits CoA to the WG interface (`rsc.go:574`) but not to the hub's address — a compromised peer router could send CoA to this one.

**Fix.** Add an optional `WGHubAddress` bootstrap param (the hub's tunnel IP, known at provisioning); when present emit the firewall accept with `src-address=<hub-ip>`; absent, keep the interface-only rule and log a warning. Mirror in `HardeningPackOps` for deployed routers.

**Acceptance.** With the param set, the emitted rule is `chain=input action=accept protocol=udp dst-port=3799 in-interface=wg-syntropy src-address=<hub-ip>`; without it, behaviour unchanged. Test both.

### RB-04 — Document the lab flag (N6) · Low · XS

Add `SYNTROPY_FETCH_INSECURE` to `.env.example` and `deploy/vps/env.example` with a "lab only — never in production" comment and a pointer to HP-01. Acceptance: `grep -r FETCH_INSECURE .env.example deploy/vps/env.example` finds it; ops install doc mentions it.

### RB-05 — De-duplicate the mgmt subnet (N4) · Low-Med · S

**Problem.** `rsc.go:373-374` places `192.168.88.1/24` on `bridge-syntropy-mgmt` **and** on the factory bridge — two L3 interfaces sharing one subnet (ARP-flux/egress ambiguity).

**Fix.** Keep the address on `bridge-syntropy-mgmt` only; replace the factory-bridge duplicate with a comment telling the operator the OOB fallback lives on the mgmt bridge (or the WG tunnel). If the factory-bridge address is kept as a deliberate fallback, gate it behind an explicit operator opt-in and say so in the render.

**Acceptance.** Clean-board render has exactly one `192.168.88.1/24` address statement; `TestRenderRSCKeepsEthernetManagement` updated accordingly.

### RB-18 — Import only on successful fetch · Low · XS

The zero-touch command runs `; :delay 2s; /import …` unconditionally (`rsc.go:1125-1131`), so a failed fetch ends with a confusing "could not read file" import error. Nest the import inside the fetch's success path (`:do { /tool fetch …; /import … } on-error={ :put "…" }`) so the failure message is the only one shown.

---

## 4. Phase B — second-phase hardening, made automatic (the big one)

### RB-06 — Auto-push the hardening pack on first WG Online (HP-05) · High · M

**Problem.** The pack exists (`rosops.go:192-238`) but only as a manual per-router action. A board that imported the bootstrap sits without the second-phase controls until someone remembers.

**Fix.** When the hub observes the first WG handshake for a router (the signal the admin UI already surfaces), enqueue an outbox event `router.online_first` consumed by the push worker: `HardeningPackOps` + RB-03/RB-07/RB-09 items, recorded as `PushOutcome` with retries. Push only once per router (idempotency marker column or event dedupe), and only when the router is Online — the tunnel is the lockout-safe transport by definition.

**Acceptance.**
- A router that reports Online receives the pack within a configurable window; apply report stored; failure retries with backoff and stays visible in admin.
- Manual push endpoint remains (escalation path), marked as such in the UI.
- Canary sequence executed before fleet: lab org → pilot org → 10% → all.

### RB-07 — Carry MT-06 into bootstrap + pack · Medium (device check) · M

Emit in bootstrap and push via pack (typed ops; see 2.1):

| Control | RouterOS commands | Notes |
| :--- | :--- | :--- |
| Side-channel planes | `/tool romon set enabled=no` · `/ip proxy set enabled=no` · `/ip socks set enabled=no` · `/ip upnp set enabled=no` | Add to `writeServiceHardening` + `HardeningPackOps`; `setOp` on the four menus |
| SYN cookies | `/ip settings set tcp-syncookies=yes` | Same |
| WAN bogons | address-list `syntropy-bogons` (10/8, 172.16/12, 192.168/16, 127/8, 169.254/16, 224/4, 240/4) + forward/input drops | **Ordering nuance:** only the *forward* drop adds value post-`syntropy-drop-wan-fwd-new` (spoofed-RFC1918 in `established` state is the residual, and typed ops cannot `move` a rule above the established-accept). Emit bogon drops *before* the established accepts in bootstrap; in the pack, accept the residual and note it — or add a guarded `move` action to the op menu as a separate decision. |
| Service `address=` | `/ip service set winbox address=<wg-subnet>,192.168.88.0/24` · same for `ssh` · `api address=<wg-subnet>` | Pack-only (lockout-safe over the tunnel, 2.2). Values come from the router's known WG peer subnet + the fixed OOB CIDR. |
| Remote syslog | `/system logging action add name=syntropy-syslog target=remote remote=<hub-wg-ip>:514 src-address=<router-wg-ip>` + `/system logging add topics=info,warning,error action=syntropy-syslog` | Needs the VPS sink (2.5): rsyslog/vector bound to the WG interface only, retention policy documented (NDPR note for session logs). Gate the emit on a `SYNTROPY_SYSLOG_HOST` config; skip with a warning when unset. |

**Acceptance.** Rendered full-mode script contains each control once; pack pushes them idempotently (second push produces no diffs); **device check**: lab router keeps management reachable over WG and OOB after the pack, and syslog rows appear on the VPS sink.

### RB-08 — `admin` account posture · Medium (device check) · M

**Problem.** The factory `admin` account survives bootstrap on every board while `ssh`/`winbox`/`api` are enabled — the #1 compromise vector the MikroTik checklist names.

**Fix (two-phase, lockout-safe).**
1. *Bootstrap*: create the named operator credential — `synops-<routerid-short>` in the existing `syntropy-edge`… no: management needs `full`. Create a new group `syntropy-admin` (`policy=local,telnet,ssh,ftp,reboot,read,write,policy,test,winbox,password,web,api` — the full set) and the user with an 18-byte `crypto/rand` password, KMS-sealed, delivered **once** in the result UI exactly like the WG key. `/user` provisioning is currently deny-by-default in the op menu (`service.go:771`), so this rides the bootstrap script only — which already creates users.
2. *Pack, after Online*: `disable` the factory `admin` (`/user set [find name=admin] disabled=yes` — never delete it; RouterOS reserves the name) **after** verifying the hub can authenticate as the new user over API. Verification failure → skip the disable, surface in admin.

**Acceptance.** Fresh import: named credential works, factory admin disabled at pack time; credential reveal happens once; **device check**: factory admin disabled on lab router with WG + OOB access intact; physical reset-button recovery documented in the ops runbook.

### RB-09 — MT-07 operator-practice rules · Medium · S

Add to bootstrap + pack:

```
/ip firewall filter add chain=forward action=drop protocol=tcp dst-port=25 \
    in-interface=bridge-syntropy-hs out-interface-list=WAN comment=syntropy-block-smtp
/ip firewall filter add chain=input action=drop protocol=udp src-port=67 \
    in-interface=bridge-syntropy-hs comment=syntropy-drop-rogue-dhcp
```

(the router's own DHCP offers are output-chain, so the rogue filter cannot break provisioning) and a DoH blocklist via `tls-host` (`*.cloudflare-dns.com`, `dns.google`, `dns.quad9.net`, `dns.adguard.com`, `use-application-dns.net`) on the forward chain from the hotspot bridge. `tls-host` matching is CPU-visible — keep the list short and measure on the lab router.

**Acceptance.** Rules present in render + pack; a rogue DHCP server plugged into a bridge port cannot hand out leases (**device check**); DoH lookup from a guest browser fails while the walled-garden PSPs still work.

### RB-10 — Wi-Fi scoping (MT-02/M2) · High · S

**Decision to record (M2): the generator touches only the radio it was told to.** Replace `find name~"^wifi"` (`rsc.go:484`) with the single validated `WifiIface`; delete the unconditional `wifi1`/`wifi2` bridge-port adds (`rsc.go:487-488`). A radio not named by `wifi_iface` is never configured and never bridged — same rule `filterBridgePorts` already enforces for ports.

**Acceptance.** Render with `WifiEnabled=true, WifiIface=wlan1` contains zero `name~` radio matches and zero `wifi1`/`wifi2` statements; existing count tests extended to assert the enabled case touches exactly one interface.

### RB-11 — Scope the blanket removes (MT-05/M5) · Medium · S

`rsc.go:327` (`/ip hotspot remove [find]`) → `[find name=hs-syntropy]`; `:330` (`/ip dhcp-server remove [find interface=bridge]`) → drop it (factory DHCP on the factory bridge is legitimate cleanup only on a *clean* board — instead log `:log warning "SYNTROPY: factory DHCP on bridge left in place — remove manually if present"`); `:627` (NTP `servers remove [find]`) → scope to `comment~"syntropy"` or add-only. Every removal of pre-existing config is preceded by a `:log warning` naming what was removed.

**Acceptance.** No unscoped `remove [find]` remains in the emitted script (assert in the golden test); a board with a hand-built hotspot survives re-bootstrap with it intact.

---

## 5. Phase C — ops plane & decisions

### RB-12 — Encrypt bootstrap artifacts at rest (N3/F8) · Medium · M

Expand: add `rsc_body_ciphertext`, `…_dek_wrapped`, `…_kms_key_id`, `…_key_version` to `router_bootstrap_artifacts`; write KMS-envelope (same `kms.AAD(orgID, …)` pattern as the ROS/MAC-auth secrets); `FetchBootstrapRSC` decrypts on serve. Backfill active rows; contract: drop the plaintext columns in a later migration. If backfill volume is trivial, prefer **generate-on-fetch** (re-render from stored material) so no render is persisted at all.

**Acceptance.** Postgres contains no plaintext `rsc_body` (checked by a migration test); fetch/expire/revoke/count behaviour unchanged; `.down.sql` present.

### RB-13 — RouterOS lifecycle (N5) · Medium · M

1. **Visibility first:** telemetry payload gains `ver=[/system resource get version]`, `board=[/system resource get board-name]`, `rb=[/system routerboard get current-firmware]` (both emitters); admin router card shows version + staleness.
2. **Policy:** ADR or ops doc declaring the stable channel, upgrade windows, and the rule "upgrade = backup export → upgrade → verify WG handshake + hotspot login".
3. **Actuation:** optional guarded `upgrade` op in the hub-agent menu (operator-initiated only, with a pre-flight `/system backup save`), or a documented manual runbook if the menu is to stay minimal. Fleet upgrade waves reuse RB-06's push pipeline.

**Acceptance.** Telemetry carries version (**device check**); admin shows it; runbook merged; upgrade path chosen and written down.

### RB-14 — ADR: PAP on open Wi-Fi post-D3 (M7) · Decision · S

Write the accepted-risk ADR: with ADR 0012, `http-pap` now carries a live high-entropy credential over the open LAN to the router's hotspot HTTP listener. Record the chosen option: (a) accept with compensating controls (short cookie lifetime, per-NAS binding, revocation — all existing), or (b) direction-quote F11 option 2 (portal performs the RADIUS Access-Request; router gets a one-time token) as a future workstream. Either way the `RadiusOverWG` footgun gets its own paragraph (warning exists at `service.go:1587-1589`; the ADR states when the flag is legitimate).

### RB-15 — Interim-update conflict (M9) · Decision + S code · S

Read `internal/acctsync/fold.go` consumers first. Then either stop sending `Acct-Interim-Interval` (`attrs.go:145`) and rely on the profile's `radius-interim-update=10m`, or intentionally set both to the same value (60 s only if the acct-sync fold genuinely needs 1-minute freshness — then write that down and revisit L5's load concern). One source of truth, one test asserting profile ↔ attribute agreement.

### RB-16 — Golden files per combination (MT-10 continuation) · Low · M

Golden file per (full/vpn_only × Wi-Fi × anti-sharing × MAC-auth) render, failing on any unexpected token, plus the reflection rule from M8 kept green. This is what prevents the next "duplicated block passes as idempotent" class of bug.

### RB-17 — CLI debug runbook + the print-command fixes · Low · S

See §6 for the per-command review. Concretely:
1. Replace the fragile `/radius monitor 0` in the bootstrap footer (`rsc.go:543`) with `/radius monitor [find comment="syntropy-radius"]`.
2. Add the WG handshake check (the actual success signal) to the footer: `/interface wireguard peers print`.
3. Consolidate all verified commands into `docs/ops/router-debug-runbook.md` (login, session, AAA, tunnel, files, logs) so docs and script stop drifting.

---

## 6. CLI print/debug command review (audit addendum — answered)

Every print/debug command the script emits or recommends, checked against RouterOS 7 syntax:

| Command (where it appears) | Verdict | Note |
| :--- | :--- | :--- |
| `/log print where message~"SYNTROPY"` (script footer `rsc.go:259`, design docs) | **Correct** | `~` regex-match on the log `message` property is the documented filter. |
| `:put` / `:log info|warning|error "SYNTROPY: …"` (progress helpers `rsc.go:826-842`) | **Correct** | `:put` reaches the import terminal; `:log` severities are valid. |
| `:put ("SYNTROPY: DNS ready (" . $synDnsHost . ")")` (`rsc.go:901-905`) | **Correct** | Concatenation with `.` inside parentheses is valid scripting. |
| `/ip hotspot active print` (`rsc.go:543`, ops docs) | **Correct** | Standard session check. |
| `/ip hotspot host print` (`rsc.go:543`, ops docs) | **Correct** | Shows learned hosts incl. unauthenticated. |
| **`/radius monitor 0`** (`rsc.go:543`) | **Fragile — fix (RB-17)** | Syntactically valid, but positional index `0` is whatever client sorts first: after `/radius remove [find comment~"syntropy"]` + re-add on a board that also has another RADIUS entry, it monitors the wrong server. Use the find-scoped form. |
| `/interface bridge port print where bridge=bridge-syntropy-hs` (design/ops docs) | **Correct** | Matches the baseline AP-verification step. |
| `/ip address print where comment~"syntropy-hs"`, `/ip dns static print where comment~"syntropy"`, `/file print where name~"hotspot"` (research/design docs) | **Correct** | All valid `where` filters. |
| `/log print follow` (design doc) | **Correct** | Add `where message~"SYNTROPY"` for signal. |
| `/import file-name=syntropy-bootstrap.rsc verbose=yes` (zero-touch command) | **Correct** | `verbose` prints each executed command — right choice for a paste-once. |
| `:while`/`:delay` wait loops, `:resolve`, `[:parse "…"]`, `/export compact` | **Correct** | All valid v7 scripting. |

**What the footer is missing (added to RB-17):** the first thing a failing site needs is the tunnel state — `/interface wireguard peers print` (last-handshake, rx/tx) and `/ip route print where comment~"syntropy-mgmt-route"` — plus `/radius incoming print` (CoA listener) and `/log print follow where message~"SYNTROPY"`. The current three-command list checks the hotspot but skips the management plane the script exists to establish.

## 7. Sequencing & effort

| Wave | Items | Why this order |
| :--- | :--- | :--- |
| **Wave 1 (days)** | RB-01, RB-02 (+device check), RB-03, RB-04, RB-05, RB-18 | One-to-three-line-class fixes that restore criteria the project already accepted; no product input needed. |
| **Wave 2 (week 1)** | RB-10, RB-11, RB-16 | Generator scoping defects; golden files land alongside so the fixes cannot regress silently. |
| **Wave 3 (weeks 2-3)** | RB-06 → RB-07 → RB-08 → RB-09 | The automatic pack push is the vehicle; its contents (MT-06/07, `admin`) ride it in that dependency order; syslog sink ticket (2.5) filed at wave start. |
| **Wave 4 (parallel, decisions)** | RB-12, RB-13, RB-14, RB-15, RB-17 | Independent workstreams: encryption migration, lifecycle policy, the two ADRs, runbook. |

**Verification limit for this plan, stated up front:** Waves 1-2 are provable by the existing test suite. Wave 3's router-side behaviour (syslog delivery, rogue-DHCP filtering, admin disable, pack idempotency on a real board) requires the lab router — each wave-3 item carries its device-check bullet and none is GA until it passes.

---

## 8. Implementation status (2026-10-04)

| Item | Status | Where it landed |
| :--- | :--- | :--- |
| RB-01 metrics cert-check | **Done** | `fetchCertCheck` (rsc.go) is the single decision point; `MetricsEnableRSC`/`MetricsEnableOps` use it; `TestFetchCertCheckSingleDecision` |
| RB-02 telemetry `ftp` policy + parity | **Done** (device check pending) | `telemetryScriptSource` shared body, `policy=read,write,test,policy,ftp` in both emitters; `TestRenderRSCTelemetryScriptPolicyAndPayload` |
| RB-03 CoA src pin | **Done** | `BootstrapParams.WGHubAddress` (derived from `wgSubnetBase`+".1"), pinned accept in bootstrap + re-pin op in pack; `TestRenderRSCPinsCoAWhenHubAddressGiven` |
| RB-04 env docs | **Done** | `SYNTROPY_FETCH_INSECURE`, `SYNTROPY_WG_HUB_ADDRESS`, `SYNTROPY_SYSLOG_ENABLE` in `.env.example`, `deploy/compose/.env.example`, `deploy/vps/env.example` |
| RB-05 mgmt subnet dedupe | **Done** | factory-bridge duplicate removed; `TestRenderRSCMgmtSubnetSingleInterface` |
| RB-18 import guard | **Done** | zero-touch tail imports only when the file exists; `TestFetchImportCommandsImportGuard` |
| RB-10 Wi-Fi scoping | **Done** | single validated `WifiIface`, no regex, no wifi1/wifi2; `WifiIface != WAN` validation; extended radio-once test |
| RB-11 scoped removes | **Done** | hotspot/DHCP/NTP removals comment-scoped + pre-existing config logged, never destroyed; `TestRenderRSCNoUnscopedRemoves` |
| RB-06 auto-push machinery | **Done (canary-gated)** | `SyncHandshakes` enqueues `router_hardening` for online, bootstrapped, un-pushed routers; outbox worker case → `AutoHardeningPush` → `HardeningPackOpsFor` → `PushRouterOps`; `hardening_pushed_at` marker (migration 000038) |
| RB-07 MT-06 remainder | **Done in emit** (device check pending) | romon/proxy/socks/upnp/syncookies in bootstrap + pack; WAN bogons before established accepts; `service address=` pack-only; remote syslog config-gated; hub-agent menus extended (`/ip/service`, `/ip/settings`, `/tool/romon`, `/ip/proxy`, `/ip/socks`, `/ip/upnp`, `/system/logging[/action]`) |
| RB-08 admin posture | **Done in code** (device check pending) | `EnsureRouterAdminCredential` (KMS `router_admin` purpose, deliver-once), bootstrap creates `syntropy-admin` group + user, guarded `disable_factory_admin` action in hub-agent (only `/user` op reachable), auto-push disables `admin` only when the named credential exists |
| RB-09 guest hygiene | **Done in emit** (device check pending) | SMTP/25 drop, rogue-DHCP src-port-67 drop, DoH `tls-host` blocklist (5 hosts) in bootstrap + pack (optional ops) |
| RB-12 artifact encryption | **Done** | migration 000038 ciphertext columns, KMS `bootstrap_artifact` purpose on store, decrypt + lazy backfill on fetch; plaintext column kept for the later contract migration |
| RB-13 lifecycle telemetry | **Done (emit + API)** | beacon carries `ver`/`board`/`fw`; `EdgeTelemetry` parses bounded strings; stored in `routers.os_version/board_name/firmware`; exposed on `RouterStatus`. Admin UI card is the remaining (web) follow-up |
| RB-14 PAP posture | **Done** | ADR 0014 accepted |
| RB-15 interim decision | **Done** | 60 s kept deliberately (CloseStale 4 m + simul 90 s window depend on it); profile now `1m` matching the attribute; documented in `attrs.go` + `rsc.go` |
| RB-16 golden files | **Done** | `TestRenderRSCGoldenFiles` (full×{default,wifi,antishare,macauth}, vpn×{default,antishare}), timestamp-normalized, `-update-golden` regenerates |
| RB-17 CLI runbook | **Done** | footer fixed (WG peers print first, find-scoped radius monitor), `docs/ops/router-debug-runbook.md` merged |

**Device-check gates before the fleet rollout (lab router):** RB-02 beacon arrives after `/system script run syntropy-telemetry`; RB-07 pack applies on a real board with WG + OOB access intact and syslog rows land on the VPS sink; RB-08 named credential logs in, factory `admin` disables, reset-button recovery works; RB-09 rogue-DHCP server plugged into a bridge port cannot hand out leases; RB-13 telemetry shows version. The canary order (lab → pilot → 10% → fleet) is the rollout gate, per §2.7.

---

## 9. Bench verification on real hardware (2026-10-04, L009UiGS-2HaxD, RouterOS 7.24.4)

The device checks §8 gated were run against a physical board (reset, admin credential set, ether1 = upstream WAN, ether4 = direct cable to the operator's Mac running the full dev stack). **The import now completes end-to-end** — identity set, all sections applied, session alive throughout.

**Device-verified generator bugs found and fixed the same day** (each reproduced interactively first, then fixed in `rsc.go` with a test or golden update):

| # | Bug | Fix |
| :--- | :--- | :--- |
| 1 | `/import` runs each line as a separate job — `:local synVer` was empty at the version gate; **every import aborted** | version read inlined; no cross-line locals in the emit |
| 2 | `/radius add address=<hostname>` rejected outright ("invalid or unexpected argument base") — only IPs accepted | generation-time DNS resolution + loud warning on failure |
| 3 | `/ipv6 settings set disable-ipv6=yes` kills link-local management the instant it runs (it cut the operator's session mid-import) | replaced with v6 default-deny firewall (input/forward) + ICMPv6 + link-local mgmt accepts |
| 4 | `/ip cloud set ddns-enabled=no` is a **syntax error** on 7.24 — the enum is now `yes\|auto` only (this was the "line 302" abort) | emit `ddns-enabled=auto update-time=no` |
| 5 | telemetry `source="…"` had a hand-balanced escape breaking the string mid-line (import abort at the script add) | body built raw once, escaped exactly once via `escapeRSC` |
| 6 | zero-touch preamble raced the WAN DHCP rebind (fixed `:delay 3s`) and the import guard then imported a **stale file from a previous attempt** | wait for `status=bound`; remove stale files before fetch |

**Dev-stack fixes:** WG hub key split-brain (compose `.env` key ≠ the keypair in the wireguard volume — routers could never handshake), hub-agent missing `NET_ADMIN` (peer registration 502), hub-agent key-file env names pointing at nonexistent files, telemetry beacon URL dropping the API port, migration 000038 applied.

**Gates passed on device:**
- Import completes; `SYNTROPY: bootstrap complete` + identity `syn-devtest-01`; management session survives the whole import (v6 firewall design).
- RB-08: named admin `synops-f0d72d93` created on-device and **verified by SSH login**; factory `admin` untouched (correct — the auto-push owns that step and couldn't fire here).
- RB-12: latest artifacts store `rsc_body=''` + 29.5 KB ciphertext; decrypt-on-fetch unchanged.
- RB-02: telemetry script **executes** and its fetch attempts a connection (no policy trap) — the `ftp`-policy fix is proven up to the network boundary.
- RB-10: radio untouched (`Wi-Fi radio left untouched` emitted; radio disabled on the board).
- RB-11: re-imports logged `pre-existing hotspot(s)/DHCP left in place` and preserved them.
- RB-18: failed fetch → `no file downloaded — import skipped`, no stale-file import.

**Blocked by the bench network (not by code):** the upstream network enforces client isolation (ARP/broadcast pass, all unicast Mac↔router dropped — proven by fetch hangs at `status: connecting`, ARP-only reachability on both WAN and cable paths, and macOS local-network gating on Docker's published ports). Therefore: WG handshake, RB-06 auto-push (armed, `hardening_pushed_at` NULL, correctly waiting for Online), CoA, the telemetry row landing, and the RADIUS smoke test remain for a bench where the Mac is on the same L2 as the router's WAN (Ethernet instead of Wi-Fi, or isolation off). The delivery method for the artifact on this bench was `scp` over IPv6 link-local + local `/import` — a valid operator fallback worth remembering.

### 9.1 Cable-path completion (same day, later)

The user's correction — en8↔ether4 **is** a shared L2 — closed the rest. The Mac leased `192.168.88.50` from the router's management DHCP; WG hub endpoint, RADIUS host, and telemetry were repointed at it; the artifact was re-delivered (scp over link-local, later plain IPv4 OOB) and re-imported. **Every gate then closed on real hardware:**

| Gate | Result |
| :--- | :--- |
| WireGuard handshake → **Online** | hub handshake landed over the cable; app card flipped online |
| **RB-06 auto-push fired for real** | outbox `router_hardening` → worker → `AutoHardeningPush` → pack applied over the tunnel; `hardening_pushed_at` stamped |
| **RB-07 pack on device** | side-channel planes, syncookies, service `available-from=10.0.0.0/24[,OOOB]`, SMTP/rogue-DHCP rules — verified by direct reads |
| **RB-08 fully closed** | named admin `synops-*` in group `full`; guarded disable executed as that credential; factory `admin` = **X (disabled)**, login rejected; OOB + WG management intact |
| **RB-13** | telemetry row: `os_version=7.24.4`, `board=L009UiGS-2HaxD`, `firmware=7.20.8` |
| RB-12 | latest artifacts sealed (0 plaintext / ~29.5 KB ciphertext) |
| RADIUS live AAA | config verified end-to-end (client → reachable IP, org secret); a live Access-Request still needs a client device on the hotspot |

**Device-verified fixes this stage** (all in code + tests): the dev hub-agent's `INSECURE_LAB=1` stub fabricated all-OK results (flipped off — it had masked every real exec); the `outbox` event-type CHECK constraint rejected `router_hardening` (migration 000039 + the enqueue failure is now logged); ROS 7.24 API rejects same-sentence `?queries` on `/remove` (print-then-remove-by-`.id`, trap surfaced); `/user` print queries are `?key=val`; ROS 7.24 renamed service `address=` → `available-from=`; RouterOS refuses to disable the **last `full`-group user**, so the named admin is provisioned into `full`; the wireguard container needed an explicit `10.0.0.0/24 dev wg0` route (Address had no prefix).

**Residuals for the follow-up:** hub→router ROS API (8728) reachability flapped during tunnel establishment (live-metrics WARNs) — observe under load; `available-from` for the OOB list is derived from the hardcoded `192.168.88.0/24` (fine for the fixed lab OOB; production boards get WG-subnet + their OOB); radius live login test pending a hotspot client.


### 9.2 CoA/kick bench closure (2026-10-05)

The full loop — portal → voucher → FreeRADIUS Accept → hotspot session → admin kick → session removed — closed on hardware. The kick's CoA path exposed the last bench bug: **each `rotate` reassigns the router's tunnel IP, stranding `session_bindings.wg_coa_target_ip`** (the bench had rotated through `.18→.27` during Wi-Fi testing; CoA packets toward `.25` were encrypted with a dead peer key and silently lost — 26 orphaned hub peers had accumulated). Fixed in the bootstrap TX: every rotate now refreshes `session_bindings.wg_coa_target_ip` in the same transaction as the IP assignment. Bench hygiene: stale hub peers pruned (`wg set wg0 peer … remove`); hub-agent peer-pruning on rotate remains a production follow-up. Other fixes this stage: the hotspot template endpoint was never registered (now at root, port-preserving fetches), option-114/template URLs preserve explicit ports, `isLabHost` treats RFC1918 as lab, and the login page carries the Private-DNS hint (Android strict Private DNS cannot resolve on captive networks — confirmed on the bench).
### 9.3 Follow-ups closed with the second bench session (2026-10-05)

- **Rotate-time CoA stranding (the "kick not working" bug):** every rotate reassigns the tunnel IP; live `session_bindings.wg_coa_target_ip` rows pointed at dead IPs and CoA packets were encrypted toward superseded hub peers (26 had accumulated). Bootstrap now (a) refreshes bindings in the same TX as the IP assignment and (b) prunes this router's superseded hub peers asynchronously (`ListStorePeers` → `RemovePeer`, logged). Verified live: one rotate pruned 26 stale peers, leaving exactly the current one.
- **Captive-state inversion (the "online but no internet" bug):** `ByMAC` authenticated devices off redeem-time bindings; it now requires an open `radacct` session (matching `ByIP`), so a paid-but-unconnected phone stays `captive:true` and the Connect handoff stays visible. The handoff, PAP login, Accept, and session were then verified live.
- **Auto-connect suppression:** the portal's auto-login guard was keyed by page path only — the bench phone suppressed every improved retry within one tab. Now keyed per (login URL, username).
- **Residual (device investigation):** upgrade CoA for a live hotspot session NAKs (`CoA-NAK`); the session-id is present in the binding and the event is terminal-marked, so no retry storm, but the exact RouterOS 7.24 attribute expectation for rate-limit CoA upgrades needs a device-side trace.


### 9.4 CoA fallback shipped and verified live (2026-10-05, final)

The upgrade-NAK investigation concluded differently than expected: RouterOS 7.24 **silently drops** CoA packets (Disconnect and upgrade alike) for sessions whose `acct-session-id` it does not recognize — and that id **churns on every re-auth** (bench: `80000015 → 80000016` within minutes), so any binding-snapshot id goes stale in minutes. Raw-packet probes with correct secret + Message-Authenticator + live attributes confirmed the drop (firewall counter grows, no response). Fixes shipped:

1. **Live session-id at send time** — CoA now prefers the open `radacct.acctsessionid` over the binding snapshot (`worker.handleCoA`).
2. **ROS fallback for disconnect** — when a Disconnect gets no ACK, the worker removes the hotspot active session via the guarded `disconnect_session` ROS op through the proven 8728 push channel (privilege-separated like the admin-disable guard; hub-agent guards `/ip/hotspot/active` behind the single guarded action). **Verified live**: kick → CoA timeout → fallback op → session removed on the router (`/ip/hotspot/active` empty) and `radacct` closed.
3. **Rotate pruning automated** — bootstrap prunes this router's superseded hub peers (bench: 26 stale peers removed in one rotate).
4. **Upgrade CoA residual, narrowed**: RouterOS NAKs upgrades with `session already gone` semantics even with matching ids — the device-side trace (Winbox sniffer on `wg-syntropy` port 3799 during an extend) remains the path to the exact attribute expectation; the fallback does not depend on it.