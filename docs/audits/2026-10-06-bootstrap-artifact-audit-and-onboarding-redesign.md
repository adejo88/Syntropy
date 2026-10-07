# Bootstrap artifact audit (v10.1 keyed/keyless pair) + onboarding workflow redesign

**Date:** 2026-10-06
**Scope:** Two rendered bootstrap artifacts for the same router `393c6813-7321-4028-924a-b65749117d84` (`syn-393c6813732`), both labelled bootstrap **v10.1**, plus the generator path that produces them:

| Artifact | generated-at | WG private key | WG tunnel IP | Named admin `synops-*` |
| :--- | :--- | :--- | :--- | :--- |
| A (keyed) | 2026-10-06T09:20:31Z | embedded in script | `10.0.0.4/32` | created in-script |
| B (keyless, downloaded 10:46 local) | 2026-10-06T08:56:25Z | **omitted** (`rsc.go:344-347`) | `10.0.0.3/32` | **absent** |

Generator code examined: `services/api/internal/fleet/rsc.go` (`fetchCertCheck`, `writeCapportOption`, `writeHotspotHTMLFetch`, keyless branch at :344, footer at :638).

**Baselines:** [`2026-10-04-router-bootstrap-best-practices-audit.md`](2026-10-04-router-bootstrap-best-practices-audit.md) (N1–N7 ledger) · [`2026-10-04-router-bootstrap-remediation-plan.md`](../implementation/2026-10-04-router-bootstrap-remediation-plan.md) §8 (RB-xx register) · MikroTik help: *Securing Your Router*, *WireGuard*, *Hotspot*, *Firewall*, *DHCP* · RFC 8910/8908 · RFC 2865.

**Method:** byte-diff of A vs B, line-level review of both renders, targeted code reading of the emission paths, WebSearch verification of RouterOS DHCP option 114 mechanics. RouterOS runtime behaviour claims are marked **device check needed** where relevant.

---

## 1. Executive summary

The paste-once `.rsc` mechanism itself remains sound (2026-10-04 audit Q1 conclusion holds). What this pass found is that the **artifact pipeline around it can hand an operator a dead-end file**, and that one previously-"remediated" security control is not actually emitted:

1. **SYN-01 (critical): the keyless artifact is a remote-management deadlock.** It ships no WireGuard private key, and every management channel (API 8728, SSH, Winbox, CoA) is reachable only through the tunnel — which can never come up. The hub cannot push the key because its only inbound path is the dead tunnel; telemetry is pull-only. Importing B produces a fully-configured hotspot with **no remote management, forever**, unless someone returns to site.
2. **SYN-02/03 (high): artifact generation is non-idempotent and stale artifacts stay downloadable.** Same router, 24 minutes apart: tunnel IP `10.0.0.3` → `10.0.0.4`, named-admin section present → absent. The *older* keyless file was still downloadable at 10:46 after the 09:20 keyed regeneration. Last-import-wins leaves the hub peer table diverged from the device.
3. **SYN-04 (high): `fetchCertCheck` fail-closed logic is inverted.** For public FQDNs it returns an *empty* suffix — i.e. no `check-certificate` flag — and RouterOS `/tool fetch` defaults to `check-certificate=no`. Portal HTML and the telemetry token (URL-embedded) are therefore fetchable/spoofable by a WAN MITM. The 2026-10-04 audit's "cert-validating fetches" claim does not hold for public FQDN hosts.

**Recommendation:** ship Phase 0 generator stop-the-bleed fixes (§4.5) immediately — they are small — then adopt the enrollment-based onboarding redesign (§4.2–4.4), which eliminates the embedded-private-key and embedded-secret class of problems entirely by generating keys on the device and exchanging short-lived enrollment tokens for per-router secrets.

---

## 2. New findings register (SYN-xx)

| ID | Severity | Where | Finding |
| :--- | :--- | :--- | :--- |
| SYN-01 | **Critical** | `rsc.go:344-347`; artifact B lines 92–94, 268–296 | Keyless artifact = permanent remote-management deadlock |
| SYN-02 | High | artifact A vs B | Non-idempotent generation: WG IP `10.0.0.3`→`10.0.0.4`, admin section appears/disappears for the same router UUID |
| SYN-03 | High | artifact download path | Stale (keyless) artifact remained downloadable after a newer keyed regeneration existed |
| SYN-04 | High | `rsc.go:893-905`, `:518`, `:615` | `fetchCertCheck` returns "" for public FQDNs; RouterOS default `check-certificate=no` → TLS fetches unvalidated |
| SYN-05 | High | artifact B | Keyless variant also omits `synops-*` admin: no ops credential, factory `admin` unmanaged, RB-06 push impossible (no tunnel) |
| SYN-06 | Medium | `rsc.go:908-922` | `dhcp-option-114=` is not a documented RouterOS network parameter; silent `on-error={}` hides failure (RFC 8910 quietly absent) |
| SYN-07 | Medium | artifacts A+B | Identical long-lived secrets across all artifacts of a router (RADIUS secret, edge API password, mac-auth password, telemetry token); no rotation path; token never expires |
| SYN-08 | Medium | `rsc.go:638` vs `:448` | Footer instructs APs into `ether2` = OOB mgmt port; `ether3–10` never bridged to the hotspot bridge |
| SYN-09 | Medium | artifact lines 317–320 | IPv6 input chain lacks `established,related` accept before blanket drop; v6 tether rules are incomplete (63 only) and dead (v6 forward is drop-all) |
| SYN-10 | Low | artifact lines 302–309 | No `address=` scoping on `/ip service` (firewall covers it; MikroTik hardening guide wants both) |
| SYN-11 | Low | artifact lines 194–199 | Factory `default` hotspot profile set to `shared-users=unlimited` (RB-11 violation; widens failure mode if RADIUS returns no group) |
| SYN-12 | Low | artifact lines 183–199, 210–213, 306/358, 114/119 | Dead code: `syntropy-1dev` added twice, `api disabled=no` twice, `syntropy-hs-gateway` removed twice |
| SYN-13 | Low | artifact line 362, 332–349 | Telemetry URL not encoded (`+` in board names → spaces); Wi-Fi block logs errors on wifi-less boards; script policies include `policy,ftp` unnecessarily |
| SYN-14 | Low | artifact (absent) | No armed rollback: per-rule catching prevents half-imports but not import-then-lockout; MikroTik *safe mode* / timed-revert pattern absent |

### Detail on the critical/high items

**SYN-01 — keyless deadlock.** When `p.WGPrivateKey == ""` the generator emits the WG interface without a key plus the comment "Re-generate with Rotate keys (or until first Online)" (`rsc.go:347`). RouterOS auto-generates a keypair when a WireGuard interface is created without `private-key`; the hub does not know that public key, so the hub peer rejects every handshake. Recovery channels, all blocked:

- Router API (8728/22/8291): accepted only `in-interface=wg-syntropy` or from `192.168.88.0/24` (artifact lines 268–269); WAN `new` is dropped (292) and a terminal drop closes the rest (295).
- CoA (3799): accepted only from `10.0.0.1` via WG (266) — same dead tunnel.
- Telemetry: router→hub HTTPS fetch, pull-only; carries no key material and cannot receive config.

"Until first Online" therefore cannot occur. The header even instructs "Confirm WireGuard last-handshake in Syntropy Admin → Sites" — an event that will never fire for an artifact-B install. **Fix:** refuse to render/export a keyless artifact for profiles that expect Online (auto-issue keys at artifact-request time), and/or implement the §4 enrollment flow where the device generates its own keys.

**SYN-02/03 — artifact lifecycle.** Two renders 24 minutes apart for one router disagree on tunnel IP and on whether an admin user is provisioned. Whatever imports last wins on the device, but the hub peer table and FreeRADIUS NAS view may hold the other value (CoA source is pinned to `10.0.0.1` so that part is stable). The download channel served the *superseded* keyless artifact at 10:46 — an operator printing install packets can ship the dead file. **Fix:** deterministic tunnel-IP derivation from the router UUID; artifact version monotonic per router; superseded artifacts rejected/expired on download; download audit log (who/when/which version).

**SYN-04 — cert validation inverted.** `fetchCertCheck` (`rsc.go:893-905`) returns `check-certificate=no` only for lab hosts and returns `""` otherwise, under the comment "fail closed on public FQDNs". Omitting the flag is not fail-closed: RouterOS `check-certificate` **defaults to `no`** (MikroTik `/tool fetch` docs), so every FQDN fetch — portal HTML templates and the token-bearing telemetry URL — runs unvalidated. **Fix:** return `check-certificate=yes` for public FQDNs, import/pin a Syntropy CA into `/certificate` at bootstrap before the first fetch, keep `=no` strictly for lab. Add a golden-test assertion that the flag appears for FQDN hosts.

**SYN-06 — DHCP option 114.** `/ip dhcp-server network set … dhcp-option-114=syn-capport` is not a parameter in the RouterOS DHCP documentation; the documented mechanism is `/ip dhcp-server option` (present, correct) attached via **option sets** (`dhcp-option-set=`, RouterOS 7.13+). Both the set and the clear are wrapped in `on-error={}` with no log, so on versions where the parameter doesn't exist, RFC 8910 portal advertisement silently never happens (breaks iOS 14+/Android 11+ auto-open). **Fix:** use the documented option-set mechanism, log a warning in the error handler, verify post-import with `/ip dhcp-server network print detail` (**device check needed** on the fleet's 7.x versions).

---

## 3. Carried findings (render-level, from the 2026-10-06 render audit)

These remain open in v10.1 renders and are tracked here so the register is complete. Severity as previously assessed:

| ID | Severity | Summary | Fix sketch |
| :--- | :--- | :--- | :--- |
| C-H1 | High | Footer boilerplate tells installers APs plug into `ether2 (or ether3–10)`; `ether2` is the OOB mgmt bridge port; no ether port is bridged to the hotspot bridge (only `wlan1`) | Fix `rsc.go:638`; enumerate actual `syntropy-hs-port` members or omit the list |
| C-H2 | High | Factory `admin` never disabled/passworded by the import; deferred to RB-06 push which cannot run without the tunnel (and is exactly the failure mode the script tolerates) | Create `synops-*` first, disable `admin` last, in-script |
| C-M3 | Medium | RADIUS AAA over public WAN (UDP 1812/1813): only User-Password is obfuscated (RFC 2865); accounting/CoA attributes cleartext; offline shared-secret brute-force possible | Relay RADIUS over the WG tunnel via the hub, or accept documented risk |
| C-M4 | Medium | DoT blocked (TCP 853 reject) but DoQ (UDP 853) passes; DoH blocklist best-effort | Add UDP 853 drop for the hotspot bridge |
| C-M5 | Medium | IPv6 input: no `established,related` accept before drop — on v6-capable uplinks the router's own fetch/telemetry return traffic dies | Add the accept as first v6 rule; finish or drop the v6 tether rules |
| C-L1 | Low | `radius service=hotspot,ppp` → `hotspot` only; WG listen accept could exclude hotspot bridge; WG MTU 1420 needs 1412 on PPPoE; no SIP ALG disable | Minor generator edits |
| C-L2 | Low | Telemetry every 30s (2,880/day); token in URL path (server-side logs) | 60s+ interval; move token to `http-header-field` and POST |

**Positive verification (no action):** RB-11 scoped removals with "left in place" warnings, per-rule error catching with logs, MGMT interface-list scoping of mac-server/mac-winbox/neighbor-discovery, bandwidth-server/romon/proxy/socks/upnp disabled, bogons on WAN ingress, CoA firewall-scoped to `10.0.0.1` via WG, `!dynamic` filtering so hotspot dynamic `hs-*` input chains survive the final drop, DHCP option value quoting and walled-garden wildcard syntax correct, N2 telemetry-fetch `ftp` policy present in the v10.1 render (ledger item verified fixed).

---

## 4. Redesigned router onboarding workflow

### 4.1 Goals and non-goals

**Goals:** (1) true zero-touch — one import, tunnel Online, no site return trip; (2) private keys never leave the device; (3) no long-lived secrets inside downloadable artifacts; (4) deterministic, idempotent, auditable artifacts; (5) hardening applied only after a working management channel exists; (6) hub-visible provisioning state with actionable failure reasons.

**Non-goals:** replacing the paste-once `.rsc` mechanism (2026-10-04 Q1: keep it); netinstall/factory imaging (complement for future volume); replacing API-over-WG config push (keep as the managed-state channel).

### 4.2 Design principles

1. **Device-generated keys.** RouterOS auto-generates the WireGuard keypair when the interface is created without `private-key`; the script reads it with `/interface wireguard get [find name=wg-syntropy] public-key`. The hub binds pubkey → router UUID. The private key never exists outside the router — eliminating the SYN-01/05/07 class.
2. **Enrollment token ≠ credential.** Single-use, ~15-minute TTL, bound to the router UUID, stored hashed hub-side, consumed on first use — the standard CPE/zero-trust enrollment pattern (Tailscale/Netbird enrollment tokens, TR-069-style bootstrap).
3. **Outbound-only call-home during bootstrap.** Devices sit behind untrusted WANs; the hub never needs pre-tunnel inbound access. The router POSTs enrollment and pulls config; push starts only after the tunnel is up.
4. **Staged provisioning with gates:** `Seed → Enroll → Configure → Online → Harden → Managed`, every stage observable hub-side and logged device-side (`SYNTROPY:` milestones + a stage beacon in telemetry).
5. **Fail-visible, fail-recoverable:** enrollment retries on a device scheduler; OOB remains open until Harden completes; a failed stage is a *state*, not a silent warning.
6. **Idempotency & supersession:** tunnel IP derived deterministically from the router UUID; artifacts versioned; superseded artifacts expired.

### 4.3 Target sequence

**0. Hub — site creation.** Operator creates the Site: hub allocates the router UUID, derives the WG tunnel IP deterministically (hash of UUID into `10.0.0.0/24`, `.1` reserved for the hub), mints an enrollment token, and emits a **seed script** containing *no long-lived secrets* — only the enrollment token (acceptable inside the artifact given TTL + single-use; alternative: enter it interactively on the console).

**1. SEED (device).** WAN DHCP + DNS + NTP (as today); import the Syntropy CA into `/certificate` (embedded in the seed script) so the very first fetch can use `check-certificate=yes`; create the WG interface (auto keypair) and read the public key; enroll:

```
/tool fetch url="https://api.syntropy.com.ng/v1/edge/enroll" http-method=post \
    http-data="uuid=$uuid&token=$token&pubkey=$pubkey&board=$board&ros=$ver&stage=seed" \
    check-certificate=yes output=user as-value
```

The hub responds with a **flat `key=value` body** (not JSON — RouterOS scripting parses flat lines reliably with `:find`/`:pick`): `tunnel_ip`, `hub_pubkey`, `radius_secret`, `edge_password`, `mac_auth_password`, `config_version`. The script sets the WG address and hub peer from these values. A `syntropy-enroll` scheduler retries every 60 s (bounded, e.g. 24 h) until success — a site with no internet at install time self-completes later instead of dead-ending.

**2. ENROLL (hub).** Validate token (single-use, TTL, UUID match) → register the peer pubkey with the WG hub (cryptokey routing enforces it) → return the per-router secrets → mark state `Enrolled` → audit-log the enrollment.

**3. CONFIGURE (device).** The same run proceeds to the configure stage: hotspot/bridge/walled-garden/firewall rebuild — today's v10.1 content with the §4.5 fixes — interpolating the enrolled values. The "one paste" operator experience is preserved; only the *key material's origin* changes.

**4. ONLINE (hub).** First telemetry receipt + WG last-handshake → state `Online`. Today's manual "Confirm last-handshake in Admin → Sites" becomes automatic.

**5. HARDEN (hub push over WG API — the gate).** Only now, with a working channel: create the `synops-*` admin (hub-generated password), disable the factory `admin`, apply `/ip service address=` scoping, close any seed remnants, verify the config hash. This makes RB-06 genuinely automatable — hardening arrives *through* the channel it protects, instead of being deferred to a channel that may never exist.

**6. MANAGED.** Config push over WG API (existing `ConfigOp` path); drift detection (hub publishes `config_version`, device scheduler compares a stored local copy and re-fetches on mismatch); key rotation at any time through the tunnel; artifact supersession stops mattering because the device no longer depends on re-issued files.

### 4.4 Hub-side changes (`services/api`)

- `POST /v1/edge/enroll`: token validation, peer registration, secret issuance, audit. Response format flat `key=value`, small (<4 KB; `output=user as-value` size limits).
- Enrollment token model: hashed storage, TTL, single-use, reissue UI, issuance audit (extends the existing expiring download-token work from the 10-04 audit).
- Site state machine: `Provisioning → Seeded → Enrolled → Online → Hardened → Managed` plus `Failed(stage, reason)`; telemetry gains a `stage=` beacon so the Admin site view shows *why* a site is stuck (today the only failure detail lives in the device log).
- Artifact lifecycle: supersede on regeneration (older versions expire/refuse download), download audit (who/when/version), deterministic WG IP derivation with collision check, delete or watermark the keyless render branch (`rsc.go:344-347`) as `INCOMPLETE — DO NOT IMPORT`.

### 4.5 Phase 0 — generator stop-the-bleed (independent of the redesign)

Small `rsc.go` fixes that should ship regardless:

1. `fetchCertCheck`: public FQDN → `check-certificate=yes`; keep `=no` for raw-IP/localhost/lab (`SYN-04`); add the CA-import step before the first fetch.
2. Refuse (or loudly watermark) keyless renders for profiles expecting Online (`SYN-01/05`).
3. Deterministic WG tunnel IP from router UUID (`SYN-02`).
4. Footer: correct AP-uplink text; `ether2` is OOB (`SYN-08`, `rsc.go:638`).
5. Option 114 via documented option sets + `on-error` logging (`SYN-06`).
6. In-script admin hardening: create `synops-*`, then disable factory `admin` (`C-H2`).
7. IPv6 `established,related` accept first; UDP 853 drop; `/ip service address=` scoping; `default` profile `shared-users=1`; remove dead code; gate Wi-Fi block on `wlan1` presence; URL-encode telemetry or POST with header token; SIP ALG off (`SYN-09..13`).
8. Armed rollback around the firewall rebuild: schedule a revert-from-`pre-syntropy` timer, disarm on successful completion (the `reload in 10` pattern; `SYN-14`).

### 4.6 Rollout plan

| Phase | Content | Exit criteria |
| :--- | :--- | :--- |
| 0 | §4.5 fixes + golden-test assertions (cert flag present for FQDN; no keyless renders; deterministic IP; admin-disable present) | `go test ./internal/fleet` green with new assertions; one CHR smoke import |
| 1 | Enrollment endpoint + token model + seed/configure split; keyless render removed | Fresh CHR reaches `Online` ≤ 5 min from one import, no operator action |
| 2 | Harden-over-tunnel (RB-06 automation), stage beacon, state machine in Admin | Sites page shows per-stage state; factory `admin` disabled on all new sites |
| 3 | Drift detection + config_version; key rotation through tunnel; offline keyed artifact kept behind an explicit "offline mode" flag | Rotate drill passes; stuck-site triage needs no console access |

### 4.7 Test plan

- **Golden renders:** assert `check-certificate=yes` on FQDN fetches; assert no keyless render path; assert deterministic tunnel IP for a fixed UUID; assert `synops-*` creation and `admin` disable ordering.
- **Device matrix (device check needed):** CHR smoke; `wifi-qcom` board; legacy `/interface wireless` board; no-Wi-Fi board (error-free run); PPPoE WAN (MTU 1412); option-114 presence via `/ip dhcp-server network print detail`.
- **Enrollment E2E:** happy path; token expiry; re-enroll after rotate; tunnel-IP collision; hub unreachable at install (seed retries, later self-completes).
- **Failure drills:** import-then-lockout (armed rollback reverts), DNS failure during seed, telemetry-only state (tunnel dead) surfaces as `Failed(Enroll)` in Admin.

### 4.8 Risks

- RouterOS scripting JSON parsing is fragile → flat `key=value` enrollment responses, no JSON.
- `output=user as-value` size limits → keep enrollment response small; the configure bundle stays in the script body.
- Public-CA dependence for `check-certificate=yes` → avoided by importing the Syntropy CA at seed (pinning), which also covers self-hosted hubs.
- Enrollment token leakage window → TTL + single-use + hashed storage + audit; rotation drill.
- Existing fleet → Phase 0 renders are drop-in compatible; enrolled flow applies to new sites; existing sites converge via the MANAGED-stage drift mechanism.

---

**Status:** open. Findings SYN-01..SYN-14 slot into the remediation ledger alongside RB-xx; Phase 0 items are ready for an implementation ticket.
