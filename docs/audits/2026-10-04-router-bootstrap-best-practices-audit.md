# Router bootstrap audit — "is this the best way" + "are we on best practice for ops & security"

**Date:** 2026-10-04
**Scope:** the `.rsc` emitted by `RenderRSC` (`services/api/internal/fleet/rsc.go`, bootstrap v10.0 **as remediated 2026-10-03**), the helpers it calls (`tether.go`, `rosops.go`, `mac_auth.go`, `radiuswriter/attrs.go`), the API path that builds/validates/stores it (`fleet/service.go` `Bootstrap` → `ValidateBootstrapParams` → `storeBootstrapArtifact` → `FetchBootstrapRSC`, `handler.go`), and the metrics-enable scripts (`MetricsEnableRSC` / `MetricsEnableOps`).
**Baselines:** `docs/audits/2026-09-26-routeros-hotspot-best-practices.md` (§2.1 MikroTik hardening, §2.2 operator practice) · `docs/audits/2026-10-03-mikrotik-generated-script-audit.md` (M1–M9 remediation ledger) · ADR 0004 · ADR 0012 · ADR 0013.
**Method:** re-read the generator and the full call path end-to-end at current HEAD, re-checked every open M-item against the code, ran the fleet test suite (`go test ./internal/fleet` — **ok**), and audited the two questions against the established baseline. Nothing here is re-derived from stale renders: every line citation is from the file as it stands today.

**Status (2026-10-04, later the same day): remediated** — N1–N7 and the carried M-items are implemented per [`docs/implementation/2026-10-04-router-bootstrap-remediation-plan.md`](../implementation/2026-10-04-router-bootstrap-remediation-plan.md) §8 (bootstrap v10.1; RB-06 fleet rollout canary-gated on the listed device checks). The findings below describe the pre-remediation state and are kept for the record.

---

## 1. Executive summary

**Q1 — Is generating a `.rsc` script the best way to bootstrap a router? Yes.** The mechanism (paste-once `fetch`+`import` command → safety-gated, idempotent, self-hardening script → typed `ConfigOp` push over WireGuard afterwards) is the right architecture for this fleet, and the implementation quality of that mechanism is now high: version gate + pre-change export before any mutation, validate-then-render parameter flow, default-deny input firewall, WG-scoped management, IPv6 off, cert-validating fetches, one-time key delivery, revocable expiring download tokens. The alternatives (netinstall custom default-config, hub-driven API push only) are complements for specific situations, not replacements. The structural weaknesses are not in the mechanism — they are (a) the second-phase hardening pack is still a **manual** push (HP-05), and (b) there is **no drift/upgrade story** after day one.

**Q2 — Are we on best practice for operations and security? Mostly, with a documented open half and two new findings.** Everything the 2026-10-03 audit marked Done holds (verified in code + tests). But MT-02/05/06/07/08 and M9 are all still open in the current code, and this pass found two new items the prior audits did not cover:

| ID | Finding | Severity |
| :--- | :--- | :--- |
| **N1** | `MetricsEnableRSC`/`MetricsEnableOps` hardcode `check-certificate=no` — the metrics path regressed HP-01 after the bootstrap fixed it | Medium |
| **N2** | Telemetry scripts call `/tool fetch` with a policy that omits `ftp` — by the codebase's own convention (the HTML-fetch script grants `ftp`), fetch likely fails silently, meaning fleet telemetry may never send (**device check needed**) | Medium |
| N3 | Carried: bootstrap artifacts (now embedding RADIUS secret + ROS API password + MAC-auth password on *every* export) are stored plaintext in Postgres (F8) | Medium |
| N4 | Carried: duplicate `192.168.88.1/24` on two bridges (mgmt OOB + factory bridge) — overlapping L3 (old L3 residue) | Low-Med |
| N5 | No RouterOS package/firmware upgrade policy anywhere — the only lifecycle control is the v7 gate at import | Low-Med |
| N6 | `SYNTROPY_FETCH_INSECURE` lab flag is undocumented in `.env.example` / `deploy/vps/env.example` | Low |
| N7 | CoA listener has no source restriction beyond the interface rule (`/radius incoming set accept=yes` accepts any peer that reaches 3799 on WG) | Low |

**Verification limit (unchanged):** there is no MikroTik in the dev stack. This audit proves what the generator emits, what the validator rejects, and what the API stores. RouterOS runtime behaviour claims are marked **device check needed** where they matter (N2, MT-02 runtime, MT-04 rejection behaviour).

---

## 2. What changed since the 2026-10-03 audit (verified remediations)

Confirmed in current code and covered by tests that pass:

- **MT-01 closed** — one guarded Wi-Fi section; `TestRenderRSCWifiDisabledEmitsNoRadioConfig` asserts zero occurrences of the radio config when `WifiEnabled=false` (`rsc.go:460-491`, `rsc_test.go:428`).
- **MT-03 closed** — one `BootstrapParams` built, validated, then rendered (`service.go:1498-1546`); `ValidateBootstrapParams` now covers interface names, SSIDs, secrets, WG keys, addresses/CIDRs, endpoint port, URL shape (`rsc.go:956-1095`); `TestValidateBootstrapParamsRejectsMetacharactersInEveryField` reflects over every string field (`rsc_test.go:390`).
- **MT-04 closed** — tier loop emits `syntropy-1dev … syntropy-10dev` (`rsc.go:424-426`), `tether.go:66-68` add-then-set converges both fresh and provisioned boards, `default` stays unlimited; `TestBootstrapProfilesCoverEveryRADIUSGroup` derives the required set from `radiuswriter.BuildAccessReplyAttrs` so the two can't drift (`rsc_test.go:475`).
- **MT-10 closed** — count assertions, resource-existence asserts, brace-structure test (`rsc_test.go:319, 428, 451`).
- **HP-01 cert validation** — bootstrap, HTML-template fetch, and the zero-touch command all fail closed on public FQDNs; `check-certificate=no` survives only for raw-IP/localhost lab hosts and the `SYNTROPY_FETCH_INSECURE=1` override (default off, `service.go:71`) — with one exception, N1 below.
- **HP-02/03** — terminal input drop and guest→WG forward block present and ordering-tested (`rsc.go:591-597`, `TestRenderRSCHardeningBaseline`).
- **F9** — RouterOS 7 gate aborts before any change; `pre-syntropy` export runs first (`rsc.go:263-271`).
- **F10** — anti-sharing TTL rules installed enabled only when `hotspot.anti_sharing` is set (`tether.go:28-53`, `service.go:1526`); `addresses-per-mac=1` always (`tether.go:69`).
- **HP-16 MAC auth** — per-router 18-byte crypto/rand secret, KMS envelope, MAC auth off entirely on KMS failure (`mac_auth.go:44-64`, `rsc.go:400-407`).
- **HP-09 telemetry** — HTTPS scheme for public FQDN hosts in the *URL construction* (`service.go:1487-1491`, `service.go:789-801`).
- **Artifact/token hygiene** — 24-byte random path token, 72 h expiry, 10-download cap, prior tokens revoked on regenerate, `no-store` on the response (`service.go:1683-1712`, `handler.go:141-164`).

---

## 3. Q1 — Is this the best way to do it?

### 3.1 The delivery mechanism: yes, and here is why

The design choices each match the strongest available option for their situation:

| Situation | Mechanism in repo | Alternative | Verdict |
| :--- | :--- | :--- | :--- |
| Clean/field board, operator present | paste-once WAN+DNS+`fetch`+`import` command (`rsc.go:1099-1133`) | Winbox drag-and-drop, USB import | **Right** — the only option that also fixes DNS/DHCP-client prerequisites on a factory board, and it is what MikroTik's own zero-touch guidance converges on |
| Brand-new board at scale | same fetch/import | netinstall with custom default-config script | netinstall is *better* for the very first power-up of a bulk purchase, but it cannot reach boards already in the field and requires physical access; the fetch path covers both, so keep it primary and treat netinstall as an optional later optimization |
| Post-bootstrap changes | typed `ConfigOp` deny-by-default menu pushed over WG (`rosops.go:13-22`) | raw script push, REST API | **Right** — raw `.rsc` import stays as the narrow bootstrap-only path; the op menu is the conformant steady-state channel |
| Script safety on the device | version gate, pre-change export, `:do {} on-error={}` idempotency, comment-scoped cleanup | — | Matches the best generators; only the three unscoped removes (MT-05) fall short of the script's own convention |

The failure-visibility design is also right: every step `:put`s and `:log`s with a filterable `SYNTROPY:` prefix, the DHCP/DNS wait loops continue-with-warning rather than abort half-configured, and unsupported RouterOS aborts *before* mutation.

### 3.2 The structural weaknesses in the approach (not the syntax)

1. **The hardening story is two-phase but the second phase is manual.** Bootstrap deliberately defers `service address=` restriction and the rest of MT-06 to the hardening pack (HP-05), and that pack is still only reachable as a per-router manual action (`rosops.go:192-238`; no automatic push on first Online). Best practice for a fleet operator is: the pack pushes automatically once the WG handshake is confirmed online — that is exactly the lockout-safe moment the 2026-09-26 audit (F2 remediation note) defined. **This is the single highest-leverage change left in the bootstrap story.**
2. **No day-two lifecycle.** Nothing in the script, the op menu, or the docs addresses RouterOS package/firmware upgrades (N5), config drift, or backup scheduling. The platform has the telemetry to know a router is stale (30 s telemetry, disk metrics on the metrics-enable path) but no policy actuates on it.
3. **Golden-file fidelity is good but not golden.** M8's resource/count asserts are real, but there is no per-combination golden file (profile × Wi-Fi × anti-sharing × MAC-auth) that fails on any *unexpected* token — the class of bug M8 was raised to prevent is prevented for the asserted resources only.

---

## 4. Q2 — Operations & security scorecard

Against the §2.1/§2.2 baseline of `2026-09-26-routeros-hotspot-best-practices.md`:

| Baseline item | Status | Evidence |
| :--- | :--- | :--- |
| Cert validation on all fetches (HP-01) | **Closed in bootstrap / regressed in metrics (N1)** | `rsc.go:653-685`, `:1099-1133` fail closed; `service.go:762, 779` hardcode `check-certificate=no` |
| Default-deny input + WAN forward drop (HP-02) | **Closed** | `rsc.go:591-593`; tested |
| Guest→WG mgmt block (HP-03) | **Closed** | `rsc.go:596`; tested |
| `vpn_only` shares the hardening base (HP-07) | **Closed** | `rsc.go:310-321` |
| Version gate + pre-change export (HP-04) | **Closed** | `rsc.go:263-271` |
| No ports by default / Wi-Fi gated (HP-08) | **Closed for ports; Wi-Fi scoping still open (MT-02)** | `service.go:1458-1462`, `rsc.go:484, 487-488` |
| RouterOS hardening: services, mac-server, neighbor, bandwidth, cloud, IPv6, strong-crypto | **Closed** | `rsc.go:602-621` |
| RouterOS hardening: `romon`, `proxy`, `socks`, `upnp`, syncookies, WAN bogons | **Open (MT-06)** | 0 occurrences in emit |
| Services source-restricted (`address=`) | **Open (MT-06)** | firewall accepts only; `/ip service set … address=` never emitted |
| Factory `admin` account | **Open (MT-06)** — highest residual exposure | `admin` untouched; `ssh`/`winbox`/`api` enabled (firewall-scoped) |
| Remote syslog | **Open (MT-06)** — logs die with a stolen/wiped box | no `/system logging action` in emit |
| Watchdog / self-healing | **Open** | none |
| `/system backup save` (in addition to export) | **Open** | export only |
| Guest SMTP/25 drop, DoH `tls-host`, rogue-DHCP bridge filter | **Open (MT-07)** | §4 P3 items never landed |
| Walled-garden discipline (no OS probe hosts) | **Held** | `rsc.go:91-129` |
| CoA restricted to tunnel | **Closed (interface), tightenable (N7)** | `rsc.go:394` + firewall `:574` |
| Interim updates ≤ 10 min | **Conflict (M9)** | profile `radius-interim-update=10m` (`rsc.go:409`) vs `Acct-Interim-Interval: 60` (`attrs.go:145`) |
| PAP on open Wi-Fi post-D3 | **Open decision (M7)** — needs the ADR | `login-by=http-pap,…` (`rsc.go:400`) |
| RADIUS over public internet by default | **Accepted posture (KD-HLD-14), secret ≥32B KMS-sealed** | `service.go:1508-1514` |
| Secrets at rest | **Open (F8/N3)** — plaintext `rsc_body` in Postgres, now carrying 3 secrets per export | `service.go:1703-1709` |
| Telemetry transport | **HTTPS URL / no cert validation (N1, N2)** | `service.go:1487-1491, 762, 779` |
| RouterOS upgrade policy | **Open (N5)** | nothing in emit, ops, or docs |
| Ops honesty to the operator | **Good** — warnings list is specific and includes the CRITICAL cases | `service.go:1565-1594` |

---

## 5. New findings this pass

### N1 — Medium: the metrics-enable path regressed HP-01

`MetricsEnableRSC` (`service.go:732-766`) and the pushed `MetricsEnableOps` (`:771-787`) both build an HTTPS telemetry URL for public-FQDN hosts via `telemetryBaseURL` (`:789-801`) and then hardcode `check-certificate=no` on the fetch inside the script (`:762`, `:779`) — unconditionally, not behind `InsecureFetch`. The bootstrap telemetry block (`rsc.go:508-525`) honors the flag; the metrics scripts predate/ignore it. Effect: every router enabled for metrics after bootstrap validates no TLS cert, so the 30 s token-bearing beacon is MITM-injectable even though the URL is HTTPS. The bootstrap v10 render and the metrics-enable render disagree on the same host — that inconsistency is itself the tell.

**Fix shape:** thread the same `InsecureFetch`/lab-host decision used by `RenderRSC` through `MetricsEnableRSC`/`MetricsEnableOps`; while there, align the telemetry payload (bootstrap sends cpu+mem only; metrics-enable sends cpu+mem+disk) and consider POST-with-header for the token (F7 residual).

### N2 — Medium (device check needed): telemetry script policy omits `ftp` for `/tool fetch`

Both telemetry scripts declare `policy=read,write,test,policy` and invoke `/tool fetch` (`rsc.go:521`, `service.go:762`). The HTML-template script in the same render declares `policy=ftp,read,write,policy,test` for the same command (`rsc.go:680`) — the codebase's own convention treats fetch as requiring the `ftp` policy, which matches RouterOS behaviour. If so, every telemetry run dies at the fetch, is swallowed by `on-error={}`, and the fleet never reports — silently. Since telemetry is the ops plane's heartbeat, verify on a device (`/system script run syntropy-telemetry` then check the log for the trap) and either add `ftp` or drop the policy claim to what is actually needed.

### N3 — Medium (carried F8, blast radius grew): artifacts at rest

`storeBootstrapArtifact` inserts the full script plaintext (`service.go:1703-1709`). On first issue that was the WG private key; today every export embeds the org RADIUS secret, the ROS API password, and the MAC-auth password (`rsc.go:60-62`, `service.go:1508, 1539-1540`). The ROS and MAC-auth secrets are KMS-wrapped in their own columns, then handed to a table that stores the render of them in cleartext. Fix shape unchanged from F8: encrypt `rsc_body`/`zero_touch_cmd`/`download_url` with the same envelope, or generate-on-fetch from stored material.

### N4 — Low-Medium (carried L3): overlapping mgmt subnets

`rsc.go:373-374` puts `192.168.88.1/24` on `bridge-syntropy-mgmt` **and** on the factory bridge `bridge`. Two L3 interfaces sharing one subnet produce ARP-flux/egress ambiguity, and the factory bridge has no DHCP (deliberate), so the "fallback" address is only reachable if the operator hand-configures a client. Either scope the fallback to the mgmt bridge only, or document the factory-bridge address as a deliberate operator decision.

### N5 — Low-Medium (ops): no RouterOS lifecycle policy

The script requires 7.x but nothing advances the fleet's RouterOS. Best practice for an internet-exposed MikroTik fleet is a stated upgrade channel (stable), a scheduled upgrade path (the hub-agent op menu intentionally has no upgrade op — add it as a reviewed op or as a documented manual runbook), and upgrade advisories surfaced in admin. Until then, N5 is the gap a Winbox-CVE class event will exploit.

### N6 — Low: the lab flag is undocumented

`SYNTROPY_FETCH_INSECURE` (`service.go:54, 71`) is the only switch that downgrades cert validation, and it appears in neither `.env.example` nor `deploy/vps/env.example`. Document it (with a "never in production" note) so an auditor can grep for it.

### N7 — Low: CoA source not pinned

`/radius incoming set accept=yes port=3799` (`rsc.go:394`) accepts from any peer; only the firewall limits it to the WG interface. Pinning to the hub's tunnel address (`src-address=10.66.0.1` style, or the mgmt subnet) in the firewall `syntropy-coa-in` rule makes the CoA plane require both the WG key *and* a hub source address — cheap defense in depth against a compromised peer router.

---

## 6. Carried-forward open items (current evidence)

| # | Item | Status in current code |
| :--- | :--- | :--- |
| **M2 / MT-02** | Wi-Fi scoping | The enabled branch still reconfigures `name~"^wifi"` (regex over *all* wifi-stack radios, `rsc.go:484`) and unconditionally attaches `wifi1`/`wifi2` to the hotspot bridge (`:487-488`) regardless of `WifiIface`. The "never touch radios we didn't create" decision still needs to be made and enforced. |
| **M5 / MT-05** | Blanket removes | `/ip hotspot remove [find]` (`rsc.go:327`), `/ip dhcp-server remove [find interface=bridge]` (`:330`), NTP `servers remove [find]` (`:627`) still touch non-Syntropy config. |
| **M6 / MT-06+07** | Hardening half | `romon`/`proxy`/`socks`/`upnp`/syncookies/WAN-bogons/syslog/`service address=`/`admin`/watchdog/backup + SMTP/DoH/rogue-DHCP — all still absent from the emit. Riding the automatic HP-05 push (§3.2-1) is the cheapest landing. |
| **M7 / MT-08** | PAP accepted-risk ADR | `login-by=http-pap` on open Wi-Fi now carries D3's live high-entropy credentials; the accepted-risk (or F11 option 2 direction) still is not written down. `RadiusOverWG` remains an opt-in footgun with only a warning (`service.go:1587-1589`). |
| **M9** | Interim conflict | `attrs.go:145` still sends `Acct-Interim-Interval: 60` against the profile's `radius-interim-update=10m` (`rsc.go:409`); RouterOS takes the shorter. Decide per the §5 note in the 2026-10-03 audit (check `acctsync/fold.go` consumers first). |

---

## 7. Bottom line

1. **The way it is done is right.** Keep the fetch/import zero-touch, keep the typed op push as the steady-state channel, and close the approach's real gaps: make the hardening pack push automatically on first WG Online (HP-05), and stand up the day-two lifecycle (upgrade policy + drift awareness, N5).
2. **Security posture is strong where it claims to be and honest about what is missing** — but the open half (M6: `admin`, `address=`, syslog) plus N1/N3 are the items a penetration test would still report. N1 is a one-line-class fix that restores an already-established criterion; M6's `admin`-account item is the highest-residual-exposure item in the whole bootstrap.
3. **Fix order if approved:** N1 (small, restores HP-01) → N2 device check + policy fix (restores the ops heartbeat) → automatic HP-05 push carrying M6's `service address=` + `admin` + syslog → M2/M5 scoping batch → N3 artifact encryption → M7/M9 as decisions, not code.
