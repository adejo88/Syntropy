# MikroTik generated-script audit — `RenderRSC` against the established baseline

**Date:** 2026-10-03
**Status:** Findings delivered; **M1 + M3 + M4 + M8 approved and implemented** (2026-10-03, see §6). M2/M5/M6/M7/M9 still need a decision.
**Target:** the `.rsc` produced by `RenderRSC` (`services/api/internal/fleet/rsc.go`, 1023 lines, bootstrap v10.0) and the helpers it calls (`tether.go`, `rosops.go`, `mac_auth.go`, `radiuswriter/attrs.go`).
**Baseline ("what has already been established"):** `docs/audits/2026-09-26-routeros-hotspot-best-practices.md` (§2.1 MikroTik hardening, §2.2 hotspot-operator practice, F1-F12, L1-L5, §7.3, §8.2) · `docs/implementation/2026-09-27-hotspot-hardening-and-growth-plan.md` (HP-01…HP-26 acceptance criteria) · ADR 0004 (RADIUS-first hybrid AAA) · ADR 0012 (voucher code is not an AAA secret) · D3 (random per-entitlement RADIUS password) · `docs/research/2026-08-09-captive-portal-end-to-end.md` (never allowlist OS probe hosts).

**Method:** read the generator end-to-end, **rendered it live** through the real code path with a throwaway test in the package (`go test ./internal/fleet`, file since deleted), and diffed behaviour against each established item. Every number and script line quoted below is from that render, not from reading the template.

**Verification limit, stated up front:** there is no MikroTik in the dev stack (it is FreeRADIUS + Postgres + api + web, `deploy/compose/docker-compose.local.yml`). This audit proves what the generator **emits**; it cannot prove how RouterOS **behaves** on a device. Two claims are marked "device check needed" for exactly that reason.

---

## 1. Summary

Bootstrap v10 closed most of the 2026-09-26 findings and the closures are real and test-covered (see §2). Three things did not land, and two of them landed **half-way in a way that reads as fixed**:

| ID | Finding | Severity | Established as |
| :--- | :--- | :--- | :--- |
| MT-01 | `WifiEnabled` is still not honored — the open-SSID block renders unconditionally | **High** | F5 / L1 / HP-08 |
| MT-02 | `[find name~"^wifi"]` flattens **every** radio to the open guest config | **High** | §2.2 staff-SSID rule |
| MT-03 | `wifi_iface` reaches the script unescaped and unvalidated → command injection | **High** | L2 / HP-13 acceptance |
| MT-04 | `syntropy-1dev` is named by every 1-device Access-Accept but never created by bootstrap | **High** | §7.3-2 / HP-15 acceptance |
| MT-05 | Blanket `remove [find]` destroys non-Syntropy hotspot/DHCP/NTP config | Medium | HP-08 principle |
| MT-06 | Half of §2.1 hardening is still absent (syslog, `service address=`, romon/proxy/upnp, syncookies, admin, backup, watchdog) | Medium | L4 / HP-13 |
| MT-07 | §2.2 network-hygiene additions absent (SMTP/25, DoH `tls-host`, rogue-DHCP) | Medium | §4 P3 |
| MT-08 | F11/F12 unchanged — and D3 moved their severity | Medium | F11 / F12 / ADR 0012 |
| MT-09 | Dead knobs and false comments (`sanitizeMgmtPass`, `ScriptSections`, `BridgeName`) | Low | L1 |
| MT-10 | Root cause of MT-01/03/04: golden tests assert **text**, not **resources** | Low (process) | — |

MT-01 and MT-04 are the ones that change what a customer experiences. MT-03 is the one a penetration test would report.

**Update after remediation (2026-10-03):** MT-01, MT-03, MT-04 and the MT-10 test-fidelity gap are
closed — see §6 for what landed and which tests hold it. **MT-02 is not closed** (M2 is still an
open decision), and MT-05/06/07/08/09 are untouched.

---

## 2. What is genuinely fixed (fair credit, verified)

Rendered full-mode script with `InsecureFetch=false`:

| Baseline item | Status | Evidence from the render |
| :--- | :--- | :--- |
| F1 / HP-01 cert validation | **closed** | `check-certificate=no` occurrences = **0** in the production render; lab override only (`rsc.go:684-686`, `:539-541`, `fetchCommand` `:1011-1013` keys it off raw-IP/localhost) |
| F2 / HP-02 terminal input drop | **closed** | `writeBaseFirewall` ends input with `action=drop comment=syntropy-input-final-drop` (`rsc.go:618`), asserted at `rsc_test.go:252` |
| F3 / HP-03 guest→WG forward block | **closed** | `syntropy-fwd-block-guest-wg` present + ordering asserted (`rsc_test.go:274-280`) |
| F4 / HP-07 `vpn_only` unhardened | **closed** | `rsc.go:312-314` emits base firewall + services + NTP before returning; `TestRenderRSCVPNOnlyOmitsLAN` |
| F9 / HP-04 version guard + pre-change export | **closed** | `:if ([:pick $synVer 0 1] != "7") … :error` before any mutation (`rsc.go:263-269`) |
| F10 / HP-11 anti-sharing wired | **closed** | `AntiSharingEnabled(r.DesiredNetworkConfig)` (`service.go:1530`) drives `tether.go:32-35`; enabled run must not carry `disabled=yes` (`tether_test.go:32-35`) |
| L3 predictable mgmt passphrase | **closed** | `mac_auth.go:44-48` = 18 `crypto/rand` bytes, KMS-sealed with `kms.PurposeMACAuth` (`:37`); nothing derives from NAS id. `sanitizeMgmtPass` is now dead (MT-09) |
| L5 interim-update 2m | **closed** | `radius-interim-update=10m` (`rsc.go:407`); note it now *conflicts* with `attrs.go:146 Acct-Interim-Interval: 60` — see §5 |
| L4 partial | **closed for**: `strong-crypto` ✓, mac-server ✓, mac-winbox ✓, mac-ping ✓, neighbor-discovery ✓, bandwidth-server ✓, `ip cloud` ✓, IPv6 disabled ✓ | presence-verified, one occurrence each |
| §2.2 "never allowlist OS probe hosts" | **closed / held** | `CanonicalWalledGarden` (`rsc.go:89-127`) carries the rationale in-code and contains no probe host |
| §2.2 DoT blocked | **closed** | `syntropy-reject-dot` + `-fwd` reject 853 with `tcp-reset` (`rsc.go:606-607`) |
| §2.2 short lease + authoritative | **closed** | `lease-time=1h authoritative=yes` (`rsc.go:339-340`) |
| RFC 8910 option 114 | **closed / held** | `writeCapportOption` (`rsc.go:658-673`) |
| HP-13 escaping | **partially closed** | `escapeRSC` now flattens `\r\n` and escapes `\ " $` (`:831-837`); `ValidateBootstrapParams` + `hostnameRe/ifaceRe/nasRe/poolRe` exist (`:936-985`) — but coverage misses the fields that moved most recently (MT-03) |

---

## 3. Findings

### MT-01 — HIGH: `WifiEnabled` is still not honored; the open SSID is emitted on every full-mode router

The 2026-10 gate for this was explicit: HP-08 "honor `WifiEnabled`" (`2026-09-27-…-plan.md:79`), against L1 "`WifiEnabled` never read — open SSID always emitted" (`2026-09-26-…best-practices.md:271`).

A guarded block was added at `rsc.go:455-486` — and the **old unguarded block was left in place directly beneath it** (`rsc.go:488-516`, an almost character-identical copy minus the `if`). The guard therefore changes nothing: it only makes the section appear twice when enabled.

Rendered with `WifiEnabled: false` (verbatim from the render):

```rsc
# --- 10. Wi-Fi radio left untouched (not enabled for this site) ---

# --- 10. Optional on-board open Wi-Fi radio SSID ---
# Fallback SSID=Syntropy WIFI (open) on router radio if present
:do { [:parse "/interface wireless security-profiles add name=syntropy-guest-open mode=none"] } on-error={}
:do { [:parse "/interface wireless set [find default-name=wlan1] mode=ap-bridge ssid=\"Syntropy WIFI\" security-profile=syntropy-guest-open disabled=no band=2ghz-b/g/n"] } on-error={}
:do { /interface bridge port add bridge=bridge-syntropy-hs interface=wlan1 comment=syntropy-hs-port } on-error={}
…
:do { /interface bridge port add bridge=bridge-syntropy-hs interface=wifi2 comment=syntropy-hs-port } on-error={}
```

Occurrence counts, same render: `WifiEnabled=false` → `syntropy-guest-open` ×4, `/interface wifi set` ×3, `bridge port add … interface=wifi1` ×1, while `left untouched` also ×1. `WifiEnabled=true` → exactly double (8 / 6 / 2). The disabled case and the enabled case differ by **one comment line**.

Why it matters, in the order the baseline states it:

1. **An open RF network is created at a site that never asked for one.** §2.2 (`best-practices.md:122`) treats "guest SSID open" and "staff/ops SSID WPA2, separate VLAN/bridge" as the same decision; here there is no decision. Anyone in RF range of that site gets bridged into `bridge-syntropy-hs` and hits the portal — or, if the portal is down, the hotspot is an open L2 path to the same bridge the paid customers are on.
2. **It violates the HP-08 principle through a different door.** `rsc.go:220-222` says "never attach ports by default — an unlisted uplink must not be bridged into the customer hotspot", and `filterBridgePorts` (`:806-826`) enforces that for `BridgePorts`. The Wi-Fi block then attaches `wlan1`, `wifi1` and `wifi2` regardless, with hardcoded names that ignore `WifiIface` entirely.
3. On boards where `wlan1` is the operator's existing private AP radio, or where `wifi1/wifi2` are not customer-facing, the import **re-provisions infrastructure the script was told not to touch**, and every line is `on-error={}` so it fails silently in the other direction too.

**Fix shape (not applied):** delete `rsc.go:488-516`. The guarded block above it already does the job. Add a golden test that renders `WifiEnabled=false` and asserts `syntropy-guest-open` count is 0 — MT-10 explains why no existing test caught this.

---

### MT-02 — HIGH: the Wi-Fi section reconfigures *every* wireless interface, not the guest one

Inside both copies of the block (`rsc.go:479` and `:512`):

```rsc
:do { [:parse "/interface wifi set [find name~\"^wifi\"] configuration=syntropy-guest-cfg disabled=no"] } on-error={}
```

`name~"^wifi"` is a regex match against **all** interfaces whose name starts with `wifi`, so on a Wave2 / wifi-stack board with a private SSID on `wifi2`, that command replaces its configuration with the open guest profile. There is no per-interface scoping to `WifiIface`, no check that the interface already carries a syntropy configuration, and no restore path — the pre-change `/export compact` (`rsc.go:269`) is the only recovery.

This is the §2.2 staff-SSID rule (`best-practices.md:122`) broken by the generator itself, and it is also a *self-inflicted* version of the F5/HP-08 "don't touch what isn't ours" finding: the previous fix scope was ports; the radios needed the same treatment.

**Fix shape:** drive all radio commands from a single validated `WifiIface`, never a prefix regex, and skip any interface lacking `comment=syntropy-*`.

---

### MT-03 — HIGH: `wifi_iface` is interpolated unescaped and is not validated; a second RouterOS command escapes the quoting context

Path, verified end-to-end:

- Operator JSON → `handler.go:203` (`WifiIface string \`json:"wifi_iface"\``) → `:223` `opts.WifiIface = body.WifiIface` (authenticated org owner/admin, `POST /v1/routers/{id}/bootstrap`).
- `service.go:1540` → `BootstrapParams.WifiIface`.
- **`ValidateBootstrapParams` (`rsc.go:945-985`) has no rule for `WifiIface`** — and the call site (`service.go:1498-1503`) never passes it in, so adding a rule there would *still* not cover this field.
- `rsc.go:471-472, 504-505` interpolate it as raw `%s` inside a double-quoted string that is itself inside `[:parse "…"]`; `rsc.go:473, 506` interpolate it raw into an unquoted `interface=` token.

Rendered with `WifiIface = wlan1"] ; /user add name=pwned password=hax0r group=full ; :put "`:

```rsc
:do { /interface bridge port add bridge=bridge-syntropy-hs interface=wlan1"] ; /user add name=pwned password=hax0r group=full ; :put " comment=syntropy-hs-port } on-error={}
:do { [:parse "/interface wireless set [find default-name=wlan1"] ; /user add name=pwned password=hax0r group=full ; :put "] mode=ap-bridge …"] } on-error={}
```

`injected 'name=pwned' survived verbatim: true`, and `ValidateBootstrapParams` returned **nil** for the whole parameter set. The `bridge port` line is the plain form: the value terminates the `interface=` argument and appends `/user add … group=full`, i.e. a new admin-level command, inside a script the operator pastes into New Terminal.

Honest boundary: the attacker must already hold an org-owner/admin session, and the blast radius is a router in their own org — so this is privilege *escalation to device root* rather than unauth RCE. It still fails HP-13's acceptance criterion verbatim: "Injection tests (params with metacharacters rejected)" (`2026-09-27-…-plan.md:84`). And L2 (`best-practices.md:273`) predicted exactly this residue: *"All admin-controlled today … but a stray quote/space corrupts — or injects into — a script that runs as admin. Validate with allowlists server-side; emit quoted values consistently."*

Also unescaped/unvalidated and interpolated, by the same inspection: `BridgeName` (`:333-342`, `:360-361`, `:506` — no caller sets it today, MT-09), `WifiIface`, `DNSPrimary`/`DNSSecondary` (`:886 /ip dns set servers=%s,%s`), `NTPPrimary` (`:653`), `WGAllowedIP`/`WGPeerAllowed` (`:300`, `:302`, `:306`), `RadiusSrcAddress` (`:388`), `LocalMgmtCIDR` (`:602`), `ROSAPIUser` (`:524-527`). Of these, `wifi_iface`/`wifi_ssid` are the only ones reachable from an HTTP request body today; the rest are server- or env-derived. `GuestSSID`/`WifiSSID` **are** `escapeRSC`-ed (`:467`, `:500`), but note the render of `Shop "Free" $SSID`: `ssid=\"Shop \"Free\" \$SSID\"` — the value is escaped once while sitting inside a string that `:parse` re-parses, so single-escaping is the wrong layer count. **Device check needed** for whether RouterOS's second parse reconstitutes the quote; the fix is the same either way (validate SSID against a charset, or escape for the innermost layer).

**Fix shape:** extend `ValidateBootstrapParams` with `ifaceRe` for `WifiIface`, `poolRe`/CIDR checks for the WG and mgmt addresses, host checks for DNS/NTP — **and** pass the same fields at the call site (`service.go:1498`) that `RenderRSC` will actually receive, ideally by validating the final `BootstrapParams` struct once rather than a hand-picked subset.

---

### MT-04 — HIGH: `Mikrotik-Group: syntropy-1dev` is sent for every single-device entitlement, but bootstrap never creates that profile

Chain, each link verified:

1. `radiuswriter/attrs.go:138-140`: `if sharedUsers < 1 { sharedUsers = 1 }` — so **1 is the default tier**.
2. `attrs.go:151-152` emits `{"Mikrotik-Group", "syntropy-1dev"}` with the comment *"name an existing per-tier profile (created by bootstrap v10)"*.
3. `rsc.go:419` creates the tiers — from `[]int{2, 3, 4, 5, 6, 8, 10}`. **`1` is not in the list.**
4. `rsc.go:418` claims the opposite: *"syntropy-1dev is created/tuned by the single-device block above"*.
5. That "single-device block" is `WriteSingleDeviceEnforcement` → `tether.go:61`: `:do { /ip hotspot user profile **set** [find name=syntropy-1dev] … } on-error={}` — a `set` on an empty `find`, wrapped so the failure is silent.
6. `tether.go:62` then sets the `default` profile to `shared-users=unlimited`.
7. The only place that **creates** `syntropy-1dev` is `rosops.go:175-177` (`HardeningPackOps`), reachable solely through the manual per-router `GET/POST /v1/routers/{routerId}/hardening-rsc` action (`main.go:399-400` → `handler.go:555-585`) — and `2026-09-26-…best-practices.md:175,191` still record "Fleet hardening-pack push (HP-05) **still pending**".

So on a router that was bootstrapped with v10 and has not been manually pushed the hardening pack, the group named in every one of its Access-Accepts does not exist, and the profile it would fall back to has been deliberately set to unlimited. That is precisely the guarantee HP-15 was raised to provide — "the router-side shared-users limit survives even when RADIUS is unreachable" (`rsc.go:415-417`, plan `:85` acceptance: "tier N → group attr + **profile exists**") — and it is missing for the most common plan shape. `Port-Limit: 1` (`attrs.go:147`) still arrives in the same reply, so this is degraded defense-in-depth, not a total failure of concurrency control. **Device check needed** for what RouterOS does with a `Mikrotik-Group` naming a nonexistent profile (ignore, or fall back to `default`) — the code-level defect and the false comment stand either way.

Why the suite is green: `tether_test.go:24` asserts the string `"shared-users=1"` appears in the render, and the vacuous `set [find …]` line contains it. See MT-10.

**Fix shape:** add `1` to the create list at `rsc.go:419` (`shared-users=1`) and drop the duplicate `set` in `tether.go:61`, or have `tether.go` `add` with `on-error` falling back to `set` as `rsc.go:360-362` already does for bridge ports.

---

### MT-05 — MEDIUM: blanket destructive removes touch configuration that is not ours

`rsc.go:325` `/ip hotspot remove [find]` — no filter, removes **every** hotspot server on the board, including a management or legacy hotspot an operator built by hand. `rsc.go:328` `/ip dhcp-server remove [find interface=bridge]` deletes DHCP on the *factory* bridge (a different interface from the hotspot bridge this script creates). `rsc.go:652` `/system ntp client servers remove [find]` wipes all NTP servers, including a site-specific internal one, then adds exactly `NTPPrimary`.

Every other destructive section in the generator is comment-scoped and models the right convention — `:592-593` `remove [find where !dynamic and comment~"syntropy-"]`, `:429-433` walled-garden `comment~"syntropy"`, `tether.go:42-45`. These three are the exceptions, and bootstrap is not a once-only event (`rotate=true` re-runs it; `rsc.go:246`).

**Fix shape:** scope to `name=hs-syntropy` / `name=mgmt-dhcp` / `comment~"syntropy"` as the neighbouring blocks already do; where a factory default genuinely must be cleared, `:put`/log what was removed.

---

### MT-06 — MEDIUM: the remaining half of §2.1 is still not emitted

Presence-checked across the rendered full-mode script; `0` occurrences each:

| §2.1 requirement (`best-practices.md:39-81`) | In script? |
| :--- | :--- |
| `remote syslog` (`/system logging action` → syslog over WG) | ✗ — and HP-13 names it explicitly (plan `:84`) |
| `/ip service set winbox address=…` / `ssh address=…` | ✗ — services are toggled (`rsc.go:635-636`) but not source-restricted, so the firewall accepts are the only control |
| `/tool romon set enabled=no` | ✗ |
| `/ip proxy set enabled=no`, `/ip upnp set enabled=no` | ✗ |
| `/ip settings set tcp-syncookies=yes` | ✗ |
| "Change or disable the factory `admin` account" | ✗ — `/user` is touched only to create `syntropy-edge` (`rsc.go:524-527`) |
| `/system backup save … password=…` (§2.1 asks for backup *and* export) | ✗ — only `/export compact file=pre-syntropy` (`rsc.go:269`) |
| Drop RFC1918/bogons arriving from WAN | ✗ — `syntropy-drop-wan-new` covers `connection-state=new` only |
| Watchdog/Netwatch self-healing | ✗ |

`admin` and `service address=` are the two with real exposure: the Meris-era vector §2.1 calls out (#1 compromise route on internet-exposed MikroTiks) is a default-credential admin, and this script leaves it in place while enabling `ssh`, `winbox` and `api` (`rsc.go:633-636`). The input drop (F2/HP-02) means guests cannot reach those ports, but WAN-reachable management for a board that kept the factory `admin` is exactly the scenario HP-02 was written to bound.

---

### MT-07 — MEDIUM: §2.2 network hygiene is still missing

Also `0` occurrences in the render: outbound SMTP/25 drop from guests (`best-practices.md:99-104` gives the exact rule and the blocklist rationale — "universal WISP practice to avoid the venue IP landing on blocklists"); DoH mitigation via `tls-host` (§2.2 `:97`, the documented reason walled-garden `dst-host` entries silently stop matching for Firefox/Chrome users); rogue-DHCP protection on the guest bridge (`:123`, directly relevant because the design *expects* external APs bridged into `bridge-syntropy-hs` — see `rsc.go:562-566`).

These three are all §4 P3 ("Additions from §2.2", `:299`), so nothing here is a new idea; they remain open.

Note the DoT reject (`rsc.go:606-607`) blocks port 853 but not DoH (443 to DNS resolvers), and the walled garden has no `tls-host` entries, so the §2.2 DoH failure mode is unaddressed on the payment PSPs the same allowlist exists for.

---

### MT-08 — MEDIUM: F11 and F12 are unchanged, and D3/ADR 0012 moved their severity

Render confirms `login-by=http-pap,cookie,mac-cookie` (plus `mac` when MAC auth is on, `rsc.go:398-403`), no `https-pap`, no `radsec`; `RadiusOverWG` still defaults false (`handler.go:177-178`, `service.go:1518`).

What changed since 2026-09-26 is **what PAP carries**. ADR 0012 + D3 made the printed voucher code a redeem-only look-up secret and gave each entitlement a random RADIUS password. So the on-air sniffable credential is no longer a single-use, low-entropy code that AAA-03 already disarmed — it is a live, high-entropy, expiry-bounded credential that authenticates directly against RADIUS on the tethered MAC. F11's option 2 ("portal performs the RADIUS Access-Request itself, hands the router a one-time token", `best-practices.md:260`) is now the direction D3 implies; it has not been written down as the accepted choice.

F12's footgun text is still true verbatim: with `RadiusOverWG=true`, `rsc.go:387-389` binds `src-address` to the tunnel IP while `RadiusHost` remains a public FQDN, so the socket leaves via WAN. `service.go:1586-1587` now emits a warning, which is an improvement in honesty, not in behaviour. §2.1/§2.2 (`:112`) asks for RadSec or tunneled RADIUS as the conformant shape; the org shared secret is ≥32 bytes and KMS-sealed (`orgs/service.go:80-87`), which satisfies the "keep the secret ≥24 random bytes" half of F12's remediation only.

---

### MT-09 — LOW: dead knobs and comments that contradict the code

- `sanitizeMgmtPass` (`rsc.go:758-774`) has no callers — grep finds only its own definition. It existed to build the NAS-derived passphrase L3 objected to; `mac_auth.go:44` replaced it. L1's "remove dead knobs" instruction applies verbatim.
- `BridgeName` (`rsc.go:167-170`) is never set by any caller (no `BridgeName:` in `service.go`), so the parameter is inert — while also being an unvalidated interpolation target (MT-03 render, `name=evil" ; /user set admin password=x ; #` emitted unquoted and `ValidateBootstrapParams` = nil). Latent, not reachable.
- `ScriptSections` advertises `"Firewall: syntropy rules then move to top (ordering-safe)"` (`rsc.go:137`) to the admin UI. The only `/move` in the emitted script is `tether.go:53` for `syntropy-tether-drop`; `writeBaseFirewall` relies on wipe-then-append order. The label overstates what the admin is being promised.
- `rsc.go:418` and `attrs.go:150` both assert `syntropy-1dev` is created by bootstrap. It is not (MT-04). Two files, same false premise — worth checking whether HP-15's acceptance was signed off against the comment rather than the render.

---

### MT-10 — LOW (process, and the reason the above shipped): golden tests assert text presence, not resources or coverage

- `grep -in wifi internal/fleet/rsc_test.go` and `grep -in ssid …` both return **zero matches**. No test renders the Wi-Fi section at all, which is why MT-01/02 sat unnoticed in a suite that runs the full `RenderRSC`. (The only guest-related assertions are the `syntropy-fwd-block-guest-wg` ones at `:210,275,280`.)
- `tether_test.go:24` asserts `"shared-users=1"` as a substring; the vacuous `set [find …]` satisfies it (MT-04).
- `TestValidateBootstrapParams` (`rsc_test.go:345-373`) tests injection on `NasIdentifier`, `RadiusHost`, `HSGatewayCIDR`, `ExtraWalledGarden` — the four fields that *are* covered — and none of `WifiIface`, `WifiSSID`, `BridgeName`, DNS/NTP/WG addresses (MT-03). HP-13's criterion "params with metacharacters rejected" is met for the fields someone thought to test.

Suggested shapes, for when this is approved: a golden file per (profile × WifiEnabled × AntiSharing × MacAuth) combination that fails on any unexpected token; assertions of the form "`add name=syntropy-<N>dev` exists for every N that `attrs.go` can emit"; a table test that reflects over `BootstrapParams` and asserts every string field either matches an allowlist or is `escapeRSC`-ed *and* quoted; and a count assertion (`strings.Count(rsc, "syntropy-guest-open") == 0` when disabled) so a duplicated block cannot pass as idempotent.

---

## 4. Interaction with the AAA work just landed (D1-D4, ADR 0012)

- **NAS-Identifier check item (D1).** `rsc.go:555` sets `/system identity set name="<NasIdentifier>"` and `:556` reminds that `nas.shortname` must equal it. `nasRe` validates the value (`:946`). Consistent with what provisioning writes. Unverifiable here without a device — the earlier live verification of D1 was done with `radclient`, not RouterOS.
- **MAC auth (HP-16).** `login-by` gains `mac` and `mac-auth-password` only when the per-router secret exists (`rsc.go:400-404`); the secret is 18 random bytes KMS-sealed (`mac_auth.go:44-48`) and the fallback is MAC-off / portal-only (`service.go:1496`, `rsc.go:400`). This is the right shape and closes L3's "never derive from public identifiers" for the new path. Residual: HP-16's own acceptance says "unregistered MAC falls through to the portal" — worth an explicit device test, since `mac-cookie` ordering in `login-by` decides it.
- **Per-tier profiles (HP-15)** are created for 2..10 only — MT-04.
- **D3's random RADIUS password** is what PAP now carries — MT-08.

---

## 5. One open question found while rendering (not a finding yet)

`rsc.go:407` sets `radius-interim-update=10m` at the hotspot profile while `attrs.go:145` sends `Acct-Interim-Interval: 60` in every Access-Accept. RouterOS takes the shorter of profile vs. RADIUS-supplied interval, so live sessions will Interim-Report every 60 s — the exact load L5 called "aggressive for DB/RADIUS at fleet scale" and HP-13 said to drop. Either the attribute should stop being sent, or the intent (1-minute accounting freshness for the acct-sync fold) should be written down. Decide before touching either: `internal/acctsync/fold.go` may be the consumer that needs 60 s.

---

## 6. Remediation status

Approved set was **M1 + M3 + M4** (plus **M8** as the regression guard), implemented and
live-verified 2026-10-03. The rest remain open decisions.

| # | Decision | Blocking | Status |
| :--- | :--- | :--- | :--- |
| **M1** | Delete the duplicate Wi-Fi block (MT-01) — pure regression fix, no product input | nothing; smallest and highest-value | **Done** — one gated section; `TestRenderRSCWifiDisabledEmitsNoRadioConfig` asserts `strings.Count(...) == 0` for `syntropy-guest-open`, `syntropy-guest-cfg`, `syntropy-open-sec`, `interface wireless set` and the `interface wifi set/security/configuration` lines, so a re-duplicated block cannot pass as idempotent |
| **M2** | Should the generator ever touch radios it did not create? Decide scoping rule (MT-02) | M1 | **Open** — untouched by M1; the enabled branch still finds by pattern |
| **M3** | Inject `WifiIface`/`WifiSSID`/`BridgeName`/DNS/NTP/WG addresses into `ValidateBootstrapParams` **and** validate the full struct at the call site (MT-03) | nothing | **Done** — `ValidateBootstrapParams` now covers the whole struct (iface/SSID/secret/key/UUID/address-CIDR/endpoint-port/URL shape), and `fleet/service.go` builds **one** `BootstrapParams`, validates it, then renders that same value, so a later field cannot reach the router unvalidated. `TestValidateBootstrapParamsRejectsMetacharactersInEveryField` reflects over every string field |
| **M4** | Create `syntropy-1dev` in bootstrap vs. make the hardening pack (HP-05) automatic (MT-04) | product decision on HP-05 | **Done** via "create in bootstrap" — the tier loop emits `syntropy-1dev … syntropy-10dev` (the old list skipped 1, 7 and 9), `tether.go` add-then-sets `1dev` and relaxes `default`, and `TestBootstrapProfilesCoverEveryRADIUSGroup` derives the required set from `radiuswriter.BuildAccessReplyAttrs` so the two cannot drift |
| **M5** | Scope the three blanket `remove [find]` calls (MT-05) — loses factory-default cleanup on dirty boards | accept leftovers on non-clean boards | **Open** |
| **M6** | Which of MT-06/MT-07 lands now (syslog + `service address=` + admin user are the ones with exposure) | needs a syslog target and a decision on what to do with `admin` | **Open** |
| **M7** | Record the accepted-risk decision for PAP-on-open-Wi-Fi post-D3, or schedule F11 option 2 (MT-08) | ADR — interacts with 0012 | **Open** |
| **M8** | Test-fidelity changes (MT-10): golden files, resource-existence asserts, param reflection | none — do alongside M1-M4 | **Done** — resource-existence + count asserts + reflection table; `TestRenderRSCWifiEnabledEmitsRadioOnce` requires each wireless resource to appear exactly once |
| **M9** | `Acct-Interim-Interval 60` vs `radius-interim-update=10m` (§5) | check `acctsync/fold.go` first | **Open** |

**Verification limit unchanged:** no MikroTik in the dev stack, so the above proves what the
generator emits and what the validator rejects. The MT-02/MT-04 runtime behaviour on a real
board still needs a device check.

**Suggested order if approved:** M1 + M3 + M4 together (each is small, all three are established-criterion failures with renders above), then M8 so the next change cannot regress the same way, then M5/M6 as a hardening batch, with M7 as an ADR.
