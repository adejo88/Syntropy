# Implementation Plan — Enrollment-based router onboarding (System + UI)

| Field | Value |
| :--- | :--- |
| **Document type** | Implementation Plan |
| **Source** | [`docs/audits/2026-10-06-bootstrap-artifact-audit-and-onboarding-redesign.md`](../audits/2026-10-06-bootstrap-artifact-audit-and-onboarding-redesign.md) (SYN-01…SYN-14 + carried C-items) · [`docs/implementation/2026-10-04-router-bootstrap-remediation-plan.md`](2026-10-04-router-bootstrap-remediation-plan.md) (RB-xx ledger, delivery rules) |
| **Product** | Syntropy |
| **Date** | 2026-10-06 |
| **Implementation status** | **M0 (EN-01…EN-11) implemented 2026-10-06** — generator + service changes, tests and goldens green (`go test ./...`), vet/gofmt clean. Device checks (CHR/wifi-matrix) still gate GA per §5. **EN-08 deviation:** `/ip service address=` scoping stays **pack-only** per the settled RB-07 decision (`TestRenderRSCFullZeroTouch` forbids render-time scoping — it strands Ethernet installs); EN-08 delivered the DoQ (UDP 853) drops. **EN-01 nuance:** `check-certificate=yes` requires a CA in the router's (empty-by-default) store, so the render imports the CA from `GET /pki/syntropy-root.crt` (new; `SYNTROPY_EDGE_CA_CERT_FILE`) before any validated fetch; without a configured CA, fetches stay *explicit* `check-certificate=no` with a loud warning, and the zero-touch `.rsc` download itself remains TOFU (residual, M1 chains the CA into the command). **EN-10 nuance:** `radius service=hotspot,ppp` kept — Phase-B PPPoE (`network_config.go`) still needs the ppp service. **EN-03:** IP stability + keyless WG-skip shipped; the `generation` counter lands with migration 000042 (M1). **M1 (EN-12…EN-18) implemented 2026-10-06** — migration 000042 (`enrollment_tokens`, `provision_stage`/`stage_rank`, artifact `kind`/`generation`), token service (`enroll.go`, hashed single-use tokens, `SYNTROPY_ENROLL_TTL`), `POST /v1/edge/enroll` (rate-limited, generic rejections, flat key=value response), `RenderSeedRSC` (device-generated keypair, enroll+parse into globals, globals-driven configure, abort-on-failure, no telemetry in artifact), seed bootstrap mode (`mode=seed`, `Enrollment` bundle in `BootstrapResult`), stage state machine (`seeding → enrolled → hardened → managed`, advance-only via `stage_rank`, beacon in telemetry), hardening chain now pushes telemetry + sets `hardened`. Seed goldens (`seed-default`, `seed-nowifi`) + enroll unit tests + JSON-decode simulation green; 89 fleet tests pass. **M2 UI track (EN-18 remainder, EN-25…EN-27) implemented 2026-10-06** — `GET /v1/routers/{id}/bootstrap-artifacts` (metadata only, `superseded` flag), `api.ts` provisioning types + `fetchBootstrapArtifacts`, `lib/provisioning.ts` (stage order/labels/stuck/handshake-fresh, node-tested), seed-first profile cards with keyed fallback, single-use token countdown with reissue, stage-aware provisioning display, supersession banner, `ProvisionStageBadge` on fleet cards. Web `tsc` clean, 47 node tests pass; lint +1 error vs baseline (same `set-state-in-effect` class as 18 pre-existing). **Onboarding-journey redesign pass (2026-10-06, after reading the flow end to end):** bootstrap results now carry the **resolved `port_map`** (WAN/OOB/hotspot — single source of truth with the script footer, UI-04) rendered as a port-map card; the previously-discarded `warnings`/`checklist` render as the per-mode "Before you install" notes; copy and actions are mode-aware (seed empty-state has no secrets language; "New token" replaces "Rotate Keys"+`confirm()` for seed); and the journey continues after "Register router" — the sheet hands the created router back and the sites page auto-opens its onboarding dialog (UI-03). Still open from UI-03 lite: a single Add-site wizard chaining site+router sheets. **Deferred:** scheduler-based enroll retry (operator re-runs the install command today), `router-enroll` metrics, EN-28 reveal-once modal (the seed script body already is the reveal surface; a separate modal would need a new secret-bearing API field — rejected). M3 open (EN-21…EN-23, EN-29/30). |
| **Work item prefix** | `EN-` (Enrollment / onboarding; does not collide with `RB-`, `HP-`) |
| **Baselines honored** | RB-plan §2 delivery rules · MikroTik *Securing your router* / *WireGuard* / *Hotspot* / *DHCP* docs · RFC 8910/8908 · ADR 0004 / 0010 / 0012 / 0014 · KD-HLD-14 |

---

## 1. Scope & goals

Turn the v10.1 bootstrap into an enrollment-based onboarding flow that (a) can never hand an operator a dead-end artifact (SYN-01/03/05), (b) keeps private keys and long-lived secrets out of downloadable files (SYN-07), (c) is idempotent and deterministic (SYN-02), (d) gates hardening on a working management channel (C-H2), and (e) surfaces provisioning progress in the admin UI instead of leaving operators staring at "waiting for Online".

**Track A — System** (`services/api`, `services/hub-agent`): Phase 0 generator stop-the-bleed (EN-01…EN-11), Phase 1 enrollment core (EN-12…EN-19), Phase 2 harden-over-tunnel completion (EN-20), Phase 3 drift/rotation (EN-21…EN-23).

**Track B — UI** (`apps/web`): enrollment step in the bootstrap dialog (EN-25…EN-26), provisioning stage surfaces (EN-27), credential reveal (EN-28), lifecycle admin (EN-29…EN-30).

**Non-goals (explicit):** RadSec (stays the documented C-M3 fallback), IPv6 forwarding enablement (F6 posture holds), replacing hub-agent or the paste-once `.rsc` mechanism (2026-10-04 audit Q1: keep), migrating the web app to react-query, `apps/pulse` changes.

## 2. Current-state anchor map (build on, don't rebuild)

The exploration confirms most enrollment building blocks already exist; this plan wires them, it does not re-invent them:

| Capability | Today | Anchor |
| :--- | :--- | :--- |
| WG keypair | Generated server-side per bootstrap (curve25519), private key rendered into `.rsc`, never persisted; `rotate=true` regenerates | `service.go:1536-1547` |
| Tunnel IP | `hub_ip_allocator` round-robin singleton, hub `.1` | `allocatePeerIPTx` `service.go:2255` |
| Peer registration | hub-agent `PUT /internal/v1/peers`, desired state in `wg_peers`, reconcile sweep | `hubclient.go:40`, `ReconcileHubPeers` `service.go:354` |
| Secrets | `Ensure*` pattern, KMS-enveloped columns | `service.go:825/849`, `mac_auth.go`, `router_admin.go` |
| Artifacts | `router_bootstrap_artifacts`, path-token + 72h + max 10 downloads, prior artifacts revoked on re-issue, KMS at rest (RB-12) | `storeBootstrapArtifact` `service.go:2031`, `FetchBootstrapRSC` `:2097` |
| Token-in-path edge auth | `/v1/edge/telemetry/{token}` — the auth model to copy for enroll | `handler.go:736` |
| State signals | `SyncHandshakes` sets online/offline from hub live peers; outbox worker auto-pushes hardening (`router_hardening` events); `hardening_pushed_at` | `service.go:390-463`, `outbox/worker.go:328` |
| Config push | typed `ConfigOp`s via hub-agent `ApplyOps` over tunnel; guarded admin-disable exists as separate batch | `rosops.go:13`, `PushGuardedAdminDisable` `service.go:536` |
| UI | 3-step bootstrap wizard (details → provisioning → network), status polling every 5s, Rotate Keys button, `RouterStatusBadge` | `router-bootstrap-dialog.tsx`, `router-status-badge.tsx` |

**Root cause note for SYN-01/03.** The keyless render is the `IncludeSecrets=false` / empty-key path (`rsc.go:344-347`): a re-issued artifact *after* `bootstrap_secrets_delivered_at` is deliberately secret-free — but for a router that never came Online it is also *non-functional* (no WG key ⇒ no tunnel ⇒ no management), and nothing prevents rendering, storing, or downloading it. Server-side revocation already exists; the gap is that non-functional renders are issuable at all and the UI shows no supersession/dead-file warning.

## 3. Delivery strategy (best practices applied)

1. **Every router-state change ships twice** (RB-plan 2.1): rendered script for new imports, typed `ConfigOp` batch over WG for deployed routers. No raw-RSC fleet pushes.
2. **Lockout safety ordering** (RB-plan 2.2): management-cutting changes (`admin` disable, `service address=`) only over the tunnel via the pack — *except* EN-06, which may disable `admin` in-script only when the script itself confirmed the OOB mgmt port attached (`synMgmtPortOK` global); otherwise it defers to RB-06.
3. **Golden tests in the same PR** (`go test ./internal/fleet -update-golden`): every `rsc.go`/`service.go` emit change updates assertions + goldens (`full-*.rsc`, new `seed-*.rsc`) in the same PR.
4. **Device-check gate** (RB-plan 2.4): no MikroTik in dev; items marked **device check** block GA/fleet push, not code merge. Minimum matrix: CHR smoke, `wifi-qcom` board, legacy `/interface wireless` board, no-Wi-Fi board, PPPoE WAN.
5. **Migrations expand-contract**: every change adds columns/tables with `.down.sql`; plaintext drops deferred (RB-plan 2.6).
6. **Canary waves** for anything touching fleet pushes: lab org → pilot org → 10% → fleet, gated on apply-report failure thresholds.
7. **Fail-visible**: every provisioning stage is observable (device `SYNTROPY:` log line + telemetry stage beacon + hub state), and a failed stage is a first-class UI state, never a silent `on-error={}`.
8. **Security review before merge** for the public enroll endpoint: token hashing + constant-time compare, rate limits, secret redaction in logs, audit events (§ Track A EN-19).

---

## Track A — System (`services/api`, `services/hub-agent`)

## Phase 0 — generator stop-the-bleed (ships independent of enrollment)

### EN-01 — Cert-validated fetches, actually (SYN-04) · High · S

**Problem.** `fetchCertCheck` (`rsc.go:893-905`) returns an empty suffix for public FQDNs under a "fail closed" comment; RouterOS `/tool fetch` `check-certificate` defaults to `no`, so portal-HTML and telemetry fetches are unvalidated.

**Fix.** For `https` + public FQDN (not raw-IP/localhost, not `SYNTROPY_FETCH_INSECURE=1`) return `" check-certificate=yes"`. Emit a one-time CA import step before the first fetch in every render that fetches: `/tool fetch` the Syntropy root CA from `https://<portal>/pki/syntropy-root.crt` (single TOFU fetch, documented in the render header), `/certificate import file-name=syntropy-root.crt name=syntropy-ca`, then assert `[:len [/certificate find where name=syntropy-ca]]` > 0 or log an error and continue unvalidated with a visible `SYNTROPY:` warning. Serve the CA from the API (`GET /pki/syntropy-root.crt`, static from `SYNTROPY_EDGE_CA_PEM`; unset ⇒ skip CA step and log). Hub-agent path (`FetchBootstrapRSC` consumers) unchanged.

**Acceptance.** Golden renders contain `check-certificate=yes` on every FQDN fetch and `check-certificate=no` only for lab hosts; unit test renders both branches; a test asserts bootstrap, HTML-fetch and telemetry fetches make the *same* decision for the same host.
**Device check.** CHR: fetch from a wrong-cert host fails; portal templates + telemetry still arrive with the CA installed.

### EN-02 — Refuse non-functional renders (SYN-01/05) · Critical · S

**Problem.** `RenderRSC` emits an importable but dead-end script whenever `p.WGPrivateKey == ""` (`rsc.go:344-347`); the named-admin section also vanishes with it.

**Fix.** In `Service.Bootstrap`: if the router is **not** Online and the render would be keyless, fail the request (`422 BOOTSTRAP_INCOMPLETE`, new error code) telling the operator to rotate. Keyless renders are permitted only for **Online** routers (device already holds keys — artifact is a reference/network-ops script) and get a prominent header watermark `INCOMPLETE — reference only, device already managed`. Never silently drop the `synops-*` section without also dropping the whole secrets block and the watermark.

**Acceptance.** Unit tests: not-online + empty key ⇒ error; online + empty key ⇒ watermark present; golden suite updated.

### EN-03 — Idempotent, superseded-aware bootstrap (SYN-02/03) · High · M

**Problem.** Re-running bootstrap mints a fresh keypair **and** a fresh tunnel IP each time (`allocatePeerIPTx`), so two artifacts 24 minutes apart disagree on `10.0.0.3` vs `10.0.0.4`; the hub peer table diverges from whatever imported last. Server-side revocation exists but the UI doesn't surface it.

**Fix.** In `Bootstrap`, when `rotate=false` and the router already has `wg_public_key` + `wg_allowed_ip` and is not Online: **reuse** the existing keypair/IP (re-render from stored public key is impossible — private key is never stored — so instead: reuse the *tunnel IP* and re-mint the keypair, updating `wg_peers`/hub peer atomically as today). Tunnel-IP stability is the contract hub-side (FreeRADIUS, CoA pin, firewall rules all key off it); key rotation without IP churn is fine. Add `generation` counter + `superseded_generation` to the `BootstrapResult` and the artifacts list so the UI can say "superseded by generation N".

**Acceptance.** Two consecutive `rotate=false` bootstraps for one router produce the same `wg_allowed_ip`; `rotate=true` changes the key but keeps the IP; hub `wg_peers` shows exactly one active peer; tests cover both.

### EN-04 — Footer/port truth (SYN-08, C-H1) · High · XS

Fix the static footer (`rsc.go:638`): never say "ether2 (or ether3–10)" unconditionally. Enumerate the actual hotspot-bridge ports from `params.bridge_ports` + the Wi-Fi radio; state that `ether2` is OOB mgmt when the mgmt-port attach is emitted; when no hs ports are configured, print the manual attach instruction only.

**Acceptance.** Golden renders for: ports configured / none configured / wifi-only; footer text matches emitted bridge ports in each.

### EN-05 — DHCP option 114 via documented option sets (SYN-06) · Medium · S

`writeCapportOption` (`rsc.go:908-922`) uses `dhcp-option-114=` on the network, which is not a documented parameter, inside `on-error={}` with no log. Emit instead: `/ip dhcp-server option set add name=syn-capport-set` + option membership (option sets, ROS 7.13+), attach via `dhcp-option-set=syn-capport-set`, and log `SYNTROPY: option 114 attach failed (ROS < 7.13?)` in the error handler. Keep the `/ip dhcp-server option add code=114` line.

**Acceptance.** Golden render shows the option-set form; error handlers log.
**Device check.** `/ip dhcp-server network print detail` shows the set attached on ROS ≥ 7.13; an iOS 14+ client auto-opens the portal.

### EN-06 — In-script admin posture, OOB-gated (C-H2, SYN-05) · High · M

**Problem.** Factory `admin` survives import; the RB-06 push can't run without the tunnel — exactly the failure mode the script tolerates.

**Fix.** When `IncludeSecrets`: after creating `synops-*` (existing `EnsureRouterAdminCredential` path), set a `synMgmtPortOK` global at the mgmt-port attach (line 155: set true on success, false in the error handler), and at the **end** of the script: if `$synMgmtPortOK` → `/user set admin disabled=yes` + `SYNTROPY: factory admin disabled (OOB confirmed)`; else → set a random `admin` password (reuse the synops password? No — generate-independent: reuse `AdminPass` is unacceptable; instead leave `admin` enabled with a logged warning `SYNTROPY: OOB missing - admin left enabled for RB-06`) so RB-06's guarded disable remains the fallback. RB-plan §2.2 ordering preserved: the script only cuts the default account when it has *proved* an alternate local path exists.

**Acceptance.** Golden renders cover OOB-ok (disable emitted) and OOB-missing (warning emitted, `admin` untouched); ordering test asserts `synops-*` add precedes the disable.
**Device check.** Import on CHR with ether2 present → `admin` disabled, `synops-*` login works, OOB Winbox still reachable; import with no ether2 → warning, RB-06 push later disables.

### EN-07 — IPv6 input fix + dead v6 tether rules (SYN-09, C-M5) · Medium · S

Add `chain=input action=accept connection-state=established,related,untracked` as the **first** ipv6 filter rule (before icmpv6/fe80 accepts). Since v6 forward is drop-all by design, delete the four `syntropy-tether6-*` rules (dead code) and say so in a comment — v6 anti-tether is enforced by the forward drop.

**Acceptance.** Golden assertion: established-accept is rule 0 of the v6 input chain; no `tether6` rules remain.

### EN-08 — DoQ + service scoping in the render (SYN-10, C-M4) · Medium · S

Add `chain=forward action=drop protocol=udp dst-port=853 in-interface=bridge-syntropy-hs` (and the input twin). Add `/ip service set winbox,ssh address=192.168.88.0/24,<wg-subnet>` and `api address=<wg-subnet>` to the render — values already known (`WGSubnet`, OOB CIDR); the pack pushes the same (RB-07 parity), so render and pack agree.

**Acceptance.** Golden asserts both rules and service lines; pack op-parity test (render vs `HardeningPackFull`) covers them.

### EN-09 — Default device limit (SYN-11) · Low · XS

Factory `default` hotspot user profile → `shared-users=1` (restrictive default; `syntropy-Ndev` profiles widen). RADIUS failure then fails closed.

**Acceptance.** Golden assertion + note in render comment that `syntropy-1dev…10dev` are the explicit widen path.

### EN-10 — Render hygiene (SYN-12/13, C-L1/L2) · Low · S

Remove dead code (`syntropy-1dev` duplicate add, second `/ip service set api disabled=no`, duplicate `syntropy-hs-gateway` remove). Gate the entire Wi-Fi section on `[:len [/interface find name=wlan1]] > 0` (no error spam on wifi-less boards). Telemetry: `http-method=post`, token in `http-header-field` (`X-Syntropy-Telemetry: …`), 60 s interval, URL-encode `board`/`fw` (`board` contains `+`). Script policies drop `policy,ftp` where not needed; `radius service=hotspot`; SIP ALG off (`/ip firewall service-port disable sip`).

**Acceptance.** Goldens updated; brace-balance + ordering tests pass; telemetry handler accepts the POST/header form (EN-16 lands first or feature-flagged).

### EN-11 — Armed rollback around the firewall rebuild (SYN-14) · Medium · M

Per-rule error catching prevents half-imports, not import-then-lockout. Pattern: before the firewall section, `/system scheduler add name=syntropy-rollback interval=10s start-time=startup on-event=<revert>` where `<revert>` = remove `syntropy-*` filter/NAT rules **and** `syntropy-input-final-drop`, re-add a permissive input for WG+OOB, log `SYNTROPY: ROLLBACK fired`, self-remove. On successful completion the script creates the marker (`/file` or flag global) and removes the scheduler. Rollback scope is firewall-only — deliberately **not** `/import pre-syntropy` (full-export re-import is not guaranteed-restorable on a running board).

**Acceptance.** Simulated failure (drop-rule add fails) in a lab render fires the rollback path; success path removes the scheduler; test asserts scheduler lifecycle in the golden.
**Device check.** CHR: inject a failing rule, confirm connectivity restored by rollback within 10 s.

## Phase 1 — enrollment core

### EN-12 — Migration 000042 (expand) · High · S

- `enrollment_tokens`: `id`, `router_id` FK, `token_hash` UNIQUE (sha256, no plaintext at rest), `expires_at`, `consumed_at`, `revoked_at`, `created_by_user_id`, `created_at`.
- `routers`: `provision_stage` enum `''|'seeding'|'enrolled'|'hardened'|'managed'|'failed'`, `stage_detail TEXT` (machine-readable failure reason), `stage_updated_at`.
- `router_bootstrap_artifacts`: `kind` CHECK `'bootstrap'|'seed'`, `generation INT`.
Both `.down.sql` included (RB-plan 2.5).

### EN-13 — Enrollment token service · High · M

Mint 24-byte urlsafe token; store only sha256; TTL default 15 min (`SYNTROPY_ENROLL_TTL`, generous because router NTP may not have synced at seed — allow ±5 min skew); single-use (consume in the enroll TX); revoke on router delete/bootstrap regeneration; issued by `POST /v1/routers/{id}/enroll-token` (org-authed) and returned with the seed artifact. Rate limit token issuance per org (existing auth limiter conventions).

**Acceptance.** Unit tests: TTL, single-use, revoke-on-regenerate, hashed-at-rest (column never contains the raw token), skew window.

### EN-14 — `POST /v1/edge/enroll` · Critical · L

Public endpoint (no JWT; auth = enrollment token in body — the `telemetry_token` pattern, `handler.go:736`). Body: `token, uuid, pubkey, board, ros, stage`. Pipeline, one TX:

1. Resolve token by sha256; reject `INVALID / EXPIRED / CONSUMED / ROUTER_MISMATCH` (compare `uuid` to the token's router `nas_identifier`) with machine-readable error codes — these become the UI failure reasons.
2. Validate `pubkey` (base64, 32 bytes, clamped — mirror `service.go:1536` rules).
3. Set `routers.wg_public_key`; allocate `wg_allowed_ip` **only if empty** (EN-03 IP-stability contract); upsert `wg_peers`; `upsertPlatformNAS`; stamp `bootstrap_secrets_delivered_at`; `provision_stage='enrolled'`; consume token; audit `router.enroll`.
4. Ensure credentials via the existing `Ensure*` family (KMS paths); register the hub peer (`hub.UpsertPeer`, blocking, CRITICAL-warning on failure — same as `Bootstrap`).
5. Respond **flat `key=value`** (< 4 KB, RouterOS-parseable — no JSON): `tunnel_ip`, `hub_endpoint`, `hub_pubkey`, `radius_host`, `radius_auth_port`, `radius_acct_port`, `radius_secret`, `edge_user`, `edge_password`, `mac_auth_password`, `config_version`. No PII, no secrets in logs; response logging redacted.

**Acceptance.** Integration test (httptest + stub hubclient): happy path end-to-end; each error code; double-consume rejected; pubkey validation; peer+NAS rows written; response ≤ 4 KB.
**Device check.** CHR runs the seed script (EN-15): enroll succeeds, hub shows peer, handshake within 60 s.

### EN-15 — Seed artifact generator (`RenderSeedRSC`) · Critical · L

New render: org/site params + enrollment token + CA (EN-01) + portal URLs; **no WG key, no long-lived secrets**. Body: WAN/DNS/NTP (today's step 0) → CA import → WG interface created *without* key (RouterOS auto-generates; read back `public-key` via `/interface wireguard get`) → enroll fetch (`http-method=post`, `check-certificate=yes`) with retry scheduler `syntropy-enroll` (60 s interval, 24 h bound, stage beacon per attempt) → on success parse the flat response (`:find`/`:pick` on `key=` lines) and proceed inline into the v10.1 configure body (EN-01…EN-11 applied), interpolating enrolled values. The one-paste operator experience is preserved. Keep the keyed bootstrap as an explicit **offline fallback** behind `offline=true` on `POST /bootstrap` (watermarked header, never default). Seed artifacts stored via `storeBootstrapArtifact` with `kind='seed'`, same revocation/expiry semantics.

**Acceptance.** Golden `seed-default.rsc` + `seed-nowifi.rsc`; retry-scheduler lifecycle asserted; offline fallback gated and watermarked.
**Device check.** Fresh CHR: import seed → `Online` ≤ 5 min, zero operator action; hub unreachable at install → retries, self-completes when reachable.

### EN-16 — Stage beacon in telemetry · Medium · S

`EdgeTelemetry` accepts `stage` (bounded string, same `telemetryStr` rules) and `stage_detail`; maps to `routers.provision_stage`/`stage_detail` when the reported stage is ahead of stored (never regress hub-side state from a stale beacon). The seed script and telemetry script both send it.

**Acceptance.** Handler tests: accept, bound, no-regression; UI contract (EN-27) documented in `api.ts` types.

### EN-17 — Provisioning state derivation · Medium · S

`provision_stage` transitions: `enrolled` set by EN-14; `hardened` by the existing outbox auto-hardening (`AutoHardeningPush` stamps `hardening_pushed_at` → also set stage); `managed` when `setup_completed_at` set (existing network-config apply); `failed(stage_detail)` set by enroll errors surfaced via beacon, or by a stuck-stage sweeper (stage unchanged + no telemetry for N minutes → `failed('seed_timeout')`). Liveness stays in `status` (online/offline); `provision_stage` is onboarding progress only. Expose in `GET /v1/routers/{id}/status` (single poll keeps the UI on one endpoint).

**Acceptance.** State-machine unit tests; sweeper test with fake clock; `status` payload carries both.

### EN-18 — Artifact lifecycle surfacing · Medium · S

`GET /v1/routers/{id}/bootstrap-artifacts` (org-authed): rows with `kind`, `generation`, `created_at`, `expires_at`, `download_count/max`, `revoked_at`, `consumed_*`. Extend `BootstrapResult` with `generation` + `superseded_generation`. (Inline-dialog renders bypass `FetchBootstrapRSC` — record issuance in the audit log so the trail is complete regardless of download path.)

**Acceptance.** Endpoint tests; audit rows written for both delivery paths.

### EN-19 — Enroll-endpoint security review (gate for merge) · High · S

Checklist applied as PR review + tests: constant-time token compare; per-IP and per-router rate limits on `/v1/edge/enroll`; token at rest hashed; secrets only in KMS-decrypted response, never logged; audit events (`router.enroll`, `router.enroll.rejected` with reason codes); error responses distinguishable by machines, opaque to attackers (no user enumeration — `ROUTER_MISMATCH` vs `INVALID` may collapse to one code externally; decide and document).

## Phase 2 — harden-over-tunnel completion

### EN-20 — Automated harden chain closure (C-H2 finish) · Medium · S

The outbox chain already pushes `HardeningPackFull` on first Online. Close the loop: after a successful pack, run `PushGuardedAdminDisable` (exists, currently separate) in the same worker step, then set `provision_stage='hardened'`. Failure of the admin-disable alone does **not** fail the stage — record `stage_detail='admin_disable_pending'` and retry on next sweep. Canary per RB-plan 2.7.

**Acceptance.** Worker test: pack ok + disable ok → hardened; disable fail → detail recorded, retried; second run idempotent.
**Device check.** CHR: after first handshake, pack + disable arrive; `admin` disabled; OOB unaffected.

## Phase 3 — lifecycle

### EN-21 — Config drift detection · Medium · M

`config_version` (increment on every accepted network-config apply; already implicit in `desired_network_config`/`last_apply_report`). Edge endpoint `GET /v1/edge/config-version/{token}` (telemetry-token auth); device scheduler compares a stored local copy; mismatch → re-run configure fetch (`RenderNetworkConfigRSC` path) + stage beacon. Bounded: one re-apply per hour.

### EN-22 — Hub-initiated key rotation for online routers · Medium · M

For `Online` routers, rotation should not require a site visit: admin-triggered endpoint generates a new keypair hub-side, `UpsertPeer`, then `ApplyOps` over the tunnel to set the WG private key (delivered one-time over the encrypted channel), verify handshake, prune old peer. Re-bootstrap remains the not-online path (EN-03).

**Acceptance.** Integration test with stub hub-agent; handshake-verification gate before pruning; audit `router.rotate`.
**Device check.** CHR: rotate via UI, tunnel re-establishes, no OOB needed.

### EN-23 — `radius_over_wg` honored end-to-end (C-M3 partial) · Low · S

The bootstrap param exists (`handler.go` parses it). Make the enroll response (`radius_host`) return the hub WG IP when the flag is set, and document the trade-off (hub becomes AAA chokepoint) in the ops runbook.

---

## Track B — UI (`apps/web`)

Conventions held: plain `useState`/`authFetch` (no react-query), sonner toasts, Base-UI dialog/sheet primitives, lucide icons, `node:test` for `src/lib/*.test.ts`, `tsc --noEmit` + lint in CI.

### EN-25 — API client layer · High · S (`src/lib/api.ts`)

Add types: `ProvisionStage`, `EnrollmentToken { token, expiresAt, consumedAt? }`, `BootstrapArtifactRow`, extend `RouterStatus` with `provisionStage`, `stageDetail`, `stageUpdatedAt`, and `RouterBootstrap` with `generation`, `supersededGeneration`, `kind`. Functions: `issueEnrollToken(token, routerId)`, `fetchBootstrapArtifacts(token, routerId)`, `rotateRouterKeys(token, routerId)` (wraps existing `generate({rotate:true})` semantics for the EN-22 endpoint when it lands). Pure helpers (`stageOrder`, `stageLabel`, `isStuck`) in `src/lib/provisioning.ts` **with `provisioning.test.ts`** (node:test, the house test path).

**Acceptance.** `tsc` clean; `provisioning.test.ts` covers stage ordering/labels/stuck logic.

### EN-26 — Bootstrap dialog: enrollment step · High · M (`router-bootstrap-dialog.tsx`)

Extend the existing stepper (`details → provisioning → network`) with the enrollment model:

- Step "provisioning" becomes: **(1)** `POST /bootstrap` with `{mode, offline?: false}` → for full mode the response is now the **seed artifact**: show the zero-touch command (existing copy pattern), the `.rsc` (existing inline render + Blob download), **and** the enrollment token with an expiry countdown (15:00 → 0, `setInterval`, matches the 5 s poll loop already present) and a **Reissue token** button (`EN-25 issueEnrollToken`).
- The polling wait gains stage awareness: poll `fetchRouterStatuses` (existing) and drive step UI from `provisionStage` (`seeding → enrolled → online → hardened`) instead of only `status === 'online'`; show the machine-readable `stageDetail` on failure with a link to `docs/ops/router-debug-runbook.md` anchors.
- Offline fallback: an "Advanced → offline install (secrets embedded)" disclosure, explicitly watermarked, hitting `offline=true`.
- Supersession notice: if `supersededGeneration > generation` for any artifact shown, banner "This file was superseded — do not import" (SYN-03 UX closure).

**Acceptance.** Component states rendered for every stage/failure fixture; countdown cleanup on unmount; no secrets rendered after expiry without reissue.

### EN-27 — Provisioning stage surfaces · High · M (`router-fleet-card.tsx`, `router-status-badge.tsx`, sites page)

`ProvisionStageBadge` next to `RouterStatusBadge`: 6 stages (draft/seeding/enrolled/online→`hardened`/managed + failed), color semantics (muted → blue → amber → emerald → violet → destructive), tooltip with `stageUpdatedAt` + `stageDetail`. Sites list row shows it; the fleet card gets a compact timeline (existing card layout, no new page). Failure states deep-link to the bootstrap dialog re-open with the runbook anchor.

**Acceptance.** Badge renders all stage fixtures incl. failed; a11y (aria-label, contrast ≥ 4.5:1 for badge text); no layout regression at current card widths.

### EN-28 — Credential reveal-once · Medium · S

When bootstrap issues fresh credentials (first-issue `synops-*`, per `includeSecrets`), show a reveal-once modal (copy buttons, "I stored it" confirm) — same trust UX as the zero-touch command; after dismissal the value is never re-fetched (server already enforces one-time delivery).

**Acceptance.** Modal shows only on first issue; dismissal state not persisted client-side; copy uses the existing clipboard helper.

### EN-29 — Lifecycle admin (Phase 3 UI) · Medium · M

Rotate Keys button (exists) → calls `rotateRouterKeys` (EN-22) for online routers with a confirm dialog explaining tunnel re-establish; for offline routers it keeps the current re-bootstrap flow. Artifacts drawer: `fetchBootstrapArtifacts` table (kind/generation/status/downloads/expiry) with the supersession banner. Drift banner (EN-21): when `config_version` differs from `last_apply_report`, show "config changed on hub — device will re-apply within 1 h".

**Acceptance.** Drawer states: empty, active, revoked, exhausted (HTTP 410 mapping exists server-side); rotate happy/blocked states.

### EN-30 — UI quality gates · Medium · S

`node:test` for all new `src/lib` helpers; `tsc --noEmit` + lint green; manual a11y pass on the dialog and badges (focus trap, aria-live on the countdown, reduced-motion for the spinner states). No new runtime dependencies (QR code: only if ops asks — defer).

---

## 4. Sequencing & milestones

| Milestone | Items | Depends on | Exit criteria |
| :--- | :--- | :--- | :--- |
| **M0 — stop-the-bleed** (≈1 week) | EN-01…EN-11 | — | Goldens + unit tests green; CHR smoke on render set; device checks scheduled |
| **M1 — enrollment core** (≈2–3 weeks) | EN-12…EN-19, EN-25, EN-26 (seed step only) | M0 | Fresh CHR: one import → Online ≤ 5 min, zero touch; error taxonomy visible in UI |
| **M2 — hardened closure** (≈1 week) | EN-20, EN-27, EN-28 | M1 | New site reaches `hardened` without manual push; factory `admin` disabled; UI shows timeline |
| **M3 — lifecycle** (≈1–2 weeks) | EN-21…EN-23, EN-29, EN-30 | M2 | Rotate drill passes online; drift banner verified; artifacts drawer complete |

Each milestone merges behind green CI (`api`, `web`, `openapi`, `compose-smoke`) and its own device-check gate before fleet enablement; RB-06-style canary applies to anything that pushes to deployed routers (EN-20, EN-22).

## 5. Device-check matrix (blocks GA, not merge)

| Check | Boards | Asserts |
| :--- | :--- | :--- |
| Seed E2E | CHR, one `wifi-qcom`, one legacy wireless, one no-Wi-Fi | Online ≤ 5 min; no error spam; option-114 set attached (ROS ≥ 7.13) |
| Cert validation | CHR | Wrong-cert fetch fails; CA import → portal + telemetry fetches succeed |
| Admin posture | CHR with/without ether2 | OOB-gated disable per EN-06; OOB path intact |
| Rollback drill | CHR | EN-11 fires ≤ 10 s on injected failure; success path disarms |
| Rotation | CHR | EN-22: tunnel re-establishes; old peer pruned after new handshake |
| PPPoE WAN | lab PPPoE | WG MTU 1412 variant connects |

## 6. Risks & mitigations

- **RouterOS response parsing fragility** → flat `key=value`, strict emitter format, size cap, golden-parsed fixtures; device check covers real parsing.
- **Token TTL vs unsynced clocks** → 15 min TTL + ±5 min skew; router sends no clock-dependent claims.
- **Existing fleet divergence** → M0 renders are drop-in compatible; enrollment is new-site-first; old sites converge via EN-21 drift or stay on keyed re-bootstrap (EN-03 IP stability keeps hub state coherent).
- **Enroll endpoint abuse** → EN-19 rate limits + hashed single-use tokens + audit; endpoint reveals nothing on mismatch (collapsed error code decision documented).
- **Inline-dialog bypasses download audit** → EN-18 records issuance audit for both paths; FetchBootstrapRSC keeps URL-path counts.

## 7. Traceability

| Finding (2026-10-06 audit) | Work items |
| :--- | :--- |
| SYN-01/03/05 keyless dead-end, stale downloads | EN-02, EN-03, EN-15, EN-26 |
| SYN-02 non-idempotent generation | EN-03 |
| SYN-04 cert validation inverted | EN-01 |
| SYN-06 option 114 | EN-05 |
| SYN-07 secrets in artifacts | EN-13, EN-14, EN-15 (structural); N3-at-rest already closed by RB-12 |
| SYN-08 / C-H1 footer ports | EN-04 |
| SYN-09 / C-M5 IPv6 | EN-07 |
| SYN-10 / C-M4 DoQ + service scoping | EN-08 |
| SYN-11 default profile | EN-09 |
| SYN-12/13 / C-L1/L2 hygiene | EN-10 |
| SYN-14 armed rollback | EN-11 |
| C-H2 admin posture | EN-06, EN-20 |
| C-M3 RADIUS over WAN | EN-23 (partial; RadSec stays fallback) |
| C-M6/L2 observability gaps | EN-16, EN-17 |

**Status:** Proposed — M0 ready for implementation tickets; M1 blocked only on EN-12 schema review.
