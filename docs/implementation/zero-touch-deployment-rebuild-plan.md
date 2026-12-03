# Syntropy Zero-Touch Deployment Rebuild Plan

## 0. Goals and non-goals

### Goals

Rebuild router provisioning so that it has **no silent failures, bounded blast radius, and a truthful recovery path for every failure**.

The target architecture provides:

1. One desired-state document and one plan builder.
2. One configuration authority with an explicit lease per router.
3. At-least-once delivery made safe by idempotent reconciliation and actual-state verification.
4. Journaled evidence for every mutation, verification, reboot, and recovery action.
5. No `ready` status until the required functional checks pass.
6. Backward-compatible migration for routers already enrolled.

### Non-goals

- RouterOS failures, WAN outages, and hardware reboots cannot be eliminated.
- “Exactly once” delivery is not promised. A worker can fail after a router mutation and before its journal write.
- A hub-side probe is not treated as proof of guest-side captive-portal behavior.
- Rollback is not automatic for every failure; a bad rollback can be more disruptive than a partial apply.
- A one-time successful apply does not imply permanent health. Readiness is time-bounded and can degrade later.

---

## 1. Current architecture and actual failure surface

### 1.1 Components

| Component | Role | Key files |
|---|---|---|
| Admin web | Router creation, Connect kit, Configuration wizard, status/recovery | `apps/web/src/app/(admin)/admin/routers/new/page.tsx`, `router-setup-dialog.tsx`, `onboarding/stage2-wizard.tsx` |
| API fleet service | Artifacts/tokens, enrollment, specs/plans, router state | `services/api/internal/fleet/{bootstrap_token,enroll,stage1_rsc,stage2,stage2_wizard,stage2_plan,service}.go` |
| Outbox worker | Stage 2 applies, legacy hardening, handshake sync | `services/api/internal/outbox/worker.go`, `services/api/internal/fleet/service.go:548-624` |
| Hub-agent | WG peers and typed ROS API execution | `services/hub-agent/internal/ros/{exec,handler,api}.go` |
| RouterOS device | Connect script, hotspot/DHCP/firewall/RADIUS client | `stage1_rsc.go`, `stage2_plan.go` |
| FreeRADIUS | NAS clients, auth/accounting, CoA | `deploy/radius`, `services/api/internal/radiuswriter` |
| Portal | Public captive pages `/p/{slug}` | `apps/web/src/app/(portal)`, `services/api/internal/portal` |

### 1.2 Current configuration paths

There are more configuration writers than the original three-stage description suggests:

1. **Staged Connect + Stage 2** — `stage1_rsc.go` → `stage2.go` / `stage2_plan.go`.
2. **Legacy seed/full bootstrap** — `seed_rsc.go`, including a different `syntropy-edge` group policy.
3. **Phase-B Network Config** — `setup.go:ApplyNetworkConfig` → `network_config.go`, which omits portal/walled-garden configuration and has separate firewall/VLAN rollback behavior.
4. **Background/repair writers** — periodic `ensureCoASource`, `AutoHardeningPush`, site NAS refresh, tether enforcement, and guarded admin disable.

A single-writer design must inventory and govern all of these paths, not just Phase-B.

### 1.3 Important current-code facts

- `status=online` means a recent WireGuard handshake only; it does not prove ROS API, RADIUS, or portal health.
- Stage 2 creates hotspot profiles, DNS, user tiers, and walled-garden, but **does not install hotspot HTML**. `writeHotspotHTMLFetch` belongs to the legacy RSC path (`rsc.go:583`), and general `/file` and `/tool` operations are denied by the hub allowlist.
- `ValidateInputChainPlan` checks only the submitted batch, not the effective on-device rule order.
- Ordinary Stage 2 `/radius/add` does not call `ensureEdgeSecretPolicy`; that check is specific to the CoA path.
- `ensureEdgeSecretPolicy` currently returns early when read/write/api/password/sensitive are present (`exec.go:580-583`), so it does not prove the full policy, including `policy`.
- Worker Stage 2 errors are marked outbox `done` (`worker.go:546-548`), so transient failures currently require manual re-apply.
- Stage 2 preview and apply are not bound by a spec hash; the worker rereads current DB state.
- A CoA/firewall rule added with remove+add can land behind an existing terminal drop unless effective ordering is verified and corrected.

---

## 2. Exact state machines and sequences

### 2.1 Current state fields

| Field | Meaning | Writer |
|---|---|---|
| `routers.provision_stage` | Legacy rank: `seeding(1) → enrolled(2) → hardened(3) → managed(4)` (`000042_enrollment.up.sql:44-51`) | Enroll, Stage 2, Phase-B |
| `routers.provision_status` | `NULL`, `pending_paste`, `connected`, `configuring`, `ready`, `failed` (`000083`) | `ConfirmStage1`, `MarkStage1Connected`, `ApplyStage2`, `RequestStage2Apply` |
| `routers.stage2_cursor` | Next Stage 2 step index | `ApplyStage2` |
| `routers.stage2_spec` | Mutable desired spec | Wizard save |
| `routers.stage2_spec_applied` | Last successful redacted spec | `ApplyStage2` completion |
| `routers.setup_state` | Older Phase-B wizard state | `setup.go` |
| `routers.status` | `pending`, `offline`, `online`, `disabled` | Handshake sync, enroll, admin patch |
| `router_presence.presence` | UI online/offline projection | `recordPresence` |
| `router_config_jobs.status` | Phase-B job state | `ApplyNetworkConfig` |
| `stage_detail` | Human progress/failure text | Provisioning/apply |
| `router_bootstrap_artifacts` | Generation, token/confirm hashes, expiry, revocation, downloads | Bootstrap issuance |
| `hardening_pushed_at` | Legacy auto-hardening marker | Legacy hardening |

### 2.2 Happy path

```text
Create router + artifact
  status=pending, provision_status=pending_paste
  artifact generation=N+1; previous artifacts/tokens revoked

Paste Connect command
  guarded WAN/DHCP/DNS prelude → fetch stage1 .rsc → detached import

Stage 1 lifeline
  ROS 7 check + interface wait
  backup/export + run-scoped undo watchdog
  WAN + wg-syntropy + WG input accept
  POST /v1/edge/enroll
    validate org/token/NAS/key/subscription
    consume token + allocate IP + update router/session/NAS/peer records
    hub.UpsertPeer before DB commit
    return tunnel config + edge credentials
  add tunnel address/peer/route/LAN membership
  create edge group/user + enable/scope API
  poll confirm until hub observes handshake
  provision_status=connected; undo disarmed

Configuration wizard
  load inventory/defaults/spec/diff/issues
  save + preview plan without secrets
  apply → configuring + queued outbox event

Worker
  build plan from current spec/network context
  for each step after cursor:
    online/credential checks → ValidateInputChainPlan → hub.ApplyOps
    hub validates allowlist → dial/login → sequential ops → stop on failure
  persist cursor per successful step
  telemetry/admin disable best effort
  provision_status=ready + stage2_spec_applied
```

### 2.3 Failure forks

```text
Token expired/revoked/consumed
  enroll returns HTTP 200 + error=TOKEN_* → abort before peer/user
  undo removes only comment-keyed Connect objects; WAN DHCP remains

Hub unavailable/peer failure/key mismatch
  enroll transaction rolls back; retry after hub recovery is possible

WAN/DNS/TLS/fetch failure
  script logs and aborts; current UI gets limited evidence without device log

No handshake
  confirm=wait; undo remains armed
  a later valid handshake may independently mark connected

Step N fails
  provision_status=failed + stage_detail
  outbox currently marked done, not retried
  operator fixes cause and reapplies from cursor

Reboot/tunnel loss mid-step
  hub retries connection-lost ops up to 3 times
  addAlreadyApplied checks landed adds
  no explicit reboot/uptime verification currently

Day-2 edit
  changed spec resets cursor to 0
  current remove+add behavior can disrupt existing sessions

Recovery/reissue
  new artifact generation and token; previous artifacts revoked
```

---

## 3. Feature and writer coupling map

| Feature/writer | Dependencies and effects |
|---|---|
| WAN/DHCP/DNS | Required for enroll, WG, NTP, RADIUS, portal. WAN type/interface changes can destroy the tunnel and are a separate high-risk apply class. |
| WG peer/address | Required for ROS pushes, CoA, tunnel RADIUS, presence. Depends on hub registration, endpoint/key, routes, and UDP/13231 input accept. |
| ROS API + edge account | Required for every Stage 2 mutation and inventory read. Depends on group policy and `/ip service` scoping. |
| Edge group policy | `/radius` secrets and group administration require specific permission bits. The edge account must not be assumed capable of repairing its own policy. |
| Input/forward firewall | Controls hub access, guest isolation, CoA, DHCP/DNS/NTP. Effective order matters; batch validation alone is insufficient. |
| Bridge/VLAN/rollback | Supports guest/AP networking. VLAN changes may disrupt the router or tunnel. Scheduler rollback must not fire unexpectedly after reboot. |
| Hotspot server/profile/HTML | Drives captive portal and sessions. Requires guest interface, DNS, tier profiles, HTML bundle, and correct portal slug. Re-apply must not kick healthy sessions. |
| Walled-garden | Allows unauthenticated portal/payment access. `dst-host` and IP behavior must be verified with router DNS and the guest path, not only from the hub. |
| RADIUS/incoming CoA | Drives voucher auth/accounting/disconnect. Requires NAS identity, secret, source address/ports, and safe non-destructive probes. |
| WiFi | Board/package dependent (`wifi` vs `wireless`); must use capability detection. |
| NTP/timezone | Affects token timing, accounting, logs, and vouchers. Enroll/artifact/confirm TTLs must be explicit about skew. |
| Outbox/reconcilers | Stage 2, hardening, NAS refresh, takeover. Must share a per-router lease and retry/circuit-breaker policy. |
| Portal `/p/{slug}` | Requires public HTTPS plus router-side interception/walled-garden/HTML. VPS `curl` proves only the public half. |
| Vouchers/sessions | Depends on RADIUS tiers and CoA. Production probes must never disconnect arbitrary paying users. |
| Hub peer persistence | Enroll transaction and hub availability determine tunnel survival across restarts. |

---

## 4. Failure-mode matrix

| Failure | Detection | Blast radius | Required recovery |
|---|---|---|---|
| Release lacks migrations already applied in DB | Preflight applied-version closure fails before rollout | Platform rollout blocked | Keep current release; fix manifest/release and redeploy |
| Old edge group lacks required policy | RADIUS op returns `not enough permissions (9)`; capability probe | One router stops at RADIUS | Proven privileged management login repairs group; then re-apply |
| Edge cannot grant itself `policy` | Privileged group-set trap | All routers with old group | Guarded management-credential action; never loop edge self-elevation |
| Walled-garden missing | Guest gets `ERR_CONNECTION_CLOSED`; router rows empty | All clients of router | Reconcile correct portal/walled-garden and verify from guest path |
| Hotspot HTML stale or missing | Router files/bundle hash incorrect; wrong portal slug | Guests see factory/stale portal | Guarded `ensure_hotspot_html` with versioned bundle and backup |
| Phase-B offline after apply | Uptime/reboot, ROS login failure, dial timeout, presence | Router + clients | Local management if needed; capture evidence before further mutation |
| Terminal input drop kills hub | Actual chain shows drop before management accepts | Router management + clients | Validate effective chain; restore accepts and verify live API |
| VLAN rollback timer race | Router log/scheduler shows unexpected rollback | Router network reverts | Remove timer rollback; journal-driven recovery only |
| Preview/apply spec mismatch | Missing/mismatched `apply_id` or spec hash | Wrong interfaces/WAN can be pushed | Immutable versioned spec snapshot and optimistic save concurrency |
| Worker crash after mutation before journal | Step actual state differs from journal | Duplicate/skipped ops possible | At-least-once recovery probes actual state before retry |
| Empty step cursor not persisted | `ApplyStage2:84-86` | Resume inconsistency | Persist every transition, including empty steps |
| `set` matches nothing but returns OK | Post-state verification fails | Silent drift | Treat unmet expected state as failure |
| Suppressed `on-error={}` failure | Stage 1 result file/device error codes | Partial Connect appears successful | Record every suppressed critical failure and report it |
| Hotspot profile remove/add | Active sessions disappear on re-apply | Client outage | Add-if-missing/set-if-different; never remove in-use profiles |
| CoA accept appended after drop | Effective input chain probe | CoA silently ignored | Read/move/order rules; verify effective sequence |
| Reboot mid-apply | Uptime decreases + handshake/API loss | Partial config | Pause apply, re-preflight, reconcile from actual state |
| Portal “ready” but unusable | No guest-path proof | False readiness | Separate config verification from guest verification |
| Reconciliation loop | Repeated failed applies on every handshake | Router/API load and client churn | Per-router lease, retry budget, backoff, circuit breaker |
| Probe disconnects a customer | CoA sent to arbitrary active session | Paying user disconnected | Synthetic test session only; routine checks non-destructive |

### Production offline incident — hypotheses and proof

No single cause is confirmed. The recovery process must capture:

1. Uptime/reboot and ROS/VLAN logs (`/system resource print`, `/log print`).
2. API user/group/service and a local `syntropy-edge` login test.
3. Effective input/forward rules, including established/WG accepts before drops.
4. Scheduler entries, backups, identity, and config history for rollback/reset evidence.
5. WAN DHCP/routes/handshake and upstream reachability.

---

## 5. Target architecture and invariants

### 5.1 Canonical model

- **Desired state:** versioned `Stage2Spec`, stored server-side. It is the only operator intent.
- **Observed state:** router capabilities and actual configuration, used for drift detection and recovery. It never becomes intent and never supplies missing secrets.
- **Plan:** deterministic output of spec version + network context + capabilities. The same inputs produce the same hash.
- **Apply:** an immutable spec snapshot executed under a per-router lease.
- **Journal:** evidence of plan, mutations, actual state, verification, errors, and recovery.
- **Health projection:** tunnel/API/RADIUS/portal/configuration readiness, with timestamps. It can become degraded after a previously successful apply.

### 5.2 Delivery invariants

1. Delivery is **at-least-once**. Retry correctness comes from idempotency and actual-state reconciliation, not journal position alone.
2. A per-router lease covers applies, background repair, CoA reconciliation, and fleet migration.
3. Every plan is statically validated before push and dynamically verified against actual state after push.
4. `add` means add-if-missing; `set` means set-if-different; an already-correct row is untouched.
5. No general arbitrary scripts are accepted by the hub. Privileged/file/CoA actions are dedicated typed actions.
6. Management access is preserved until final verified hardening. Factory/local recovery remains available until then.
7. Default failure policy is **hold safely**. Rollback is opt-in per step and must itself be proven non-disruptive.
8. Background repair has bounded retries, backoff, and a circuit breaker; it never loops forever.

### 5.3 State-model correction

Do not add `failed_verification`, `needs_policy_repair`, or `needs_local_recovery` to `routers.provision_status` without a migration. Prefer:

- existing `routers.provision_status` for the current high-level lifecycle during migration;
- `router_stage2_applies.status` for apply-specific states;
- `router_health` for time-stamped `tunnel/API/RADIUS/portal/configuration` states;
- derived UI projections instead of adding more independent router state machines.

Longer term, `provision_stage`, `provision_status`, `setup_state`, `status`, and `router_presence` should collapse into one lifecycle plus health projections.

---

## 6. Implementation phases

## Phase 0 — Production remediation and evidence capture

This precedes the large rebuild because a router without management access cannot be a canary.

1. Restore local management access using factory LAN/Winbox or serial.
2. Capture uptime, logs, users/groups, API service, WG state, effective firewall, scheduler entries, backups, and WAN state.
3. Probe the named management credential; do not assume `EnsureRouterAdminCredential` proves it works.
4. Repair the edge group using a proven privileged management login, not the edge account.
5. Reconcile RADIUS, walled-garden, and hotspot HTML.
6. Verify on a real unauthenticated guest device: captive page, voucher login, accounting, and synthetic CoA test if applicable.

**Acceptance criteria**

- No additional mutation occurs until actual router state is recorded.
- Portal works on a real guest device, not only from VPS `curl`.
- RADIUS and CoA evidence is collected without disconnecting a real customer.

## Phase 1 — Canonical desired state, versioning, and secure journal

Add a migration such as `000090_zero_touch_apply_journal.up.sql` with:

- `routers.stage2_spec_version bigint NOT NULL DEFAULT 0`.
- `router_stage2_applies`: IDs, org/router, spec version/hash, encrypted or redacted spec snapshot, status, current step, attempt, error class/evidence, lease/expiry, timestamps.
- `router_stage2_step_results`: apply/step/op indexes, result, error/note, verification evidence, timestamp.
- `router_capabilities`: ROS/board/packages/API scope/edge policy/observed time.
- `router_health`: readiness dimensions and last verified/degraded timestamps.
- RLS policies, role grants, required indexes, and retention jobs.

Security requirements:

- Store a canonical redacted spec for display/diff.
- Secrets use the existing KMS envelope pattern or secret references; never plain `spec_json` with PPPoE passwords.
- Full router exports are not centrally stored unencrypted. Keep them local or encrypt them with KMS.
- Use canonical JSON for hashes. Do not raw-hash low-entropy secret values; use redacted content or HMAC where secret coverage is required.
- Apply/spec snapshots and journals get retention limits.

Concurrency requirements:

- Saving a spec uses optimistic compare-and-swap on `stage2_spec_version`; stale saves are rejected.
- `QueueStage2Apply` stores the exact snapshot/hash and `apply_id`.
- A per-router lease with expiry covers applies and reconcilers. Lease recovery probes actual state before continuing.

**Acceptance criteria**

- Preview, queued apply, worker, and UI all reference the same `apply_id` and hash.
- Two admins cannot silently overwrite each other’s desired state.
- No plaintext PPPoE/RADIUS/WG secrets appear in journal rows or logs.

## Phase 2 — Single-writer plan engine and actual-state reconciliation

**Files:** `stage2_plan.go`, `network_config.go`, `setup.go`, `service.go`, `input_chain.go`.

1. Remove Phase-B as an independent plan. During compatibility, translate its request into `Stage2Spec` and invoke the same orchestrator; old clients receive an explicit versioned response. Then delete `network_config.go`.
2. Inventory and classify every other writer: `ensureCoASource`, auto-hardening, NAS refresh, tether, admin disable, bootstrap undo. Each becomes orchestrator-owned, reconciler-owned under the same lease, read-only, or retired.
3. Add `ValidateStage2Plan` for the whole plan:
   - effective management-accept/drop invariants;
   - hotspot requires portal host, DNS, RADIUS, HTML bundle, and walled-garden;
   - RADIUS/CoA required fields present;
   - no WAN/WG/management port is a customer port;
   - no removal of in-use hotspot profiles;
   - hub allowlist and size limits;
   - deterministic plan hash.
4. Reconciliation uses actual state:
   - add-if-missing;
   - set-if-different;
   - no-op when correct.
5. WAN changes are a separate high-risk apply class and are never silently mixed into routine hotspot/day-2 edits.

**Acceptance criteria**

- Equivalent legacy/wizard input produces the same plan through one engine.
- Re-apply of a correct router performs no mutations.
- No Phase-B or background writer can bypass the per-router lease.

## Phase 3 — Executor protocol v2 and guarded privileged actions

**Files:** `services/hub-agent/internal/ros/{exec,handler,api}.go`.

Add typed actions, not arbitrary script execution:

- `probe_capabilities`: ROS/board/packages/interfaces/API scope/group policy/uptime.
- `assert_state`: expected rows/attributes and effective rule order.
- `repair_edge_policy`: privileged policy repair using a proven full-management login; never ordinary edge self-elevation.
- `ensure_hotspot_html`: versioned HTML bundle delivery with backup and post-install verification.
- `functional_probe`: constrained read-only/config probes; arbitrary `/tool` and `/file` remain forbidden.

Hotspot HTML action contract:

1. API serves an immutable, portal-slug-aware HTML bundle with version and SHA-256.
2. Executor downloads only that signed/identified bundle through the guarded action.
3. Existing hotspot files are backed up locally.
4. Install is idempotent; matching hash means no-op.
5. Verify the resulting login flow points to the expected portal origin and slug.
6. Do not restart hotspot or remove active sessions merely to update HTML.

Policy repair contract:

- Probe management login first; do not create/rotate credentials to make repair possible.
- Never place privileged credentials in outbox payloads, journals, or logs.
- Repair requires the complete measured permission set, not only read/write/api/password/sensitive.
- Document the RouterOS permission matrix for every operation. Keep always-on edge privileges minimal; use privileged actions for group management and sensitive writes where feasible.
- Invalid management credentials stop repair immediately with `needs_local_recovery`.

Executor responses include op results, post-state, uptime, ROS version, reconnect/reboot occurrence, and redacted evidence. Error classes are `offline`, `auth_failed`, `permission`, `menu_unsupported`, `trap`, `timeout`, `rebooted`, and `verification_failed`.

**Acceptance criteria**

- Old groups are detected accurately and repaired only through a proven privileged path.
- Stale hotspot HTML can be upgraded without arbitrary file access or session teardown.
- Simulated reboot produces `rebooted`, not a generic op error.

## Phase 4 — Stage 1 lifeline hardening

**Files:** `stage1_rsc.go`, `seed_rsc.go`, `bootstrap_token.go`, `enroll.go`.

1. Keep Stage 1 limited to WAN, WG, enroll, edge user, API service, and confirm. Unify legacy group creation with the canonical compatibility policy.
2. Record a machine-readable `syntropy-connect-result.txt` containing WAN/fetch/enroll/peer/API-user/policy/confirm outcomes. Critical `on-error={}` suppressions are recorded, not silently discarded.
3. Undo watchdog remains run-scoped, cancels only on server-confirmed handshake, never removes pre-existing objects, and reports cleanup errors. No interactive backup load.
4. Enroll/artifact/confirm TTLs are made explicit and consistent. Document the current enroll 15m, artifact 30m, confirm 2h relationship or unify them, including NTP-skew handling.
5. Enroll response carries config and required-policy versions. Incomplete Stage 1 evidence prevents `connected` even if WG alone works.
6. Preserve transactional enroll, hashed single-use tokens, hub peer registration before commit, and rollback on hub failure.

**Acceptance criteria**

- Factory default, no-defaults wipe, and repeat Connect are idempotent.
- Every abort has a stable code visible in Admin without requiring device-log access.
- An older watchdog cannot tear down a newer Connect run.

## Phase 5 — Journaled apply orchestration and failure policy

**Files:** `stage2.go`, `outbox/worker.go`.

Apply flow:

```text
acquire lease → load immutable spec/hash → static plan validation
  → probe capabilities/current state → reconcile one step
  → read actual state/effective order → verify → journal
  → repeat → functional verification → verified_ready_at
```

Recovery flow:

```text
worker restart / lease recovery
  → reacquire lease → probe current step actual state
  → already correct: journal verified and continue
  → otherwise: rebuild remaining plan from actual state and continue
```

Failure policy is assigned per step:

- `retry`: bounded transient retry with exponential backoff.
- `hold`: stop safely and preserve current state; default for verification failure.
- `rollback_step`: only for steps whose inverse is proven non-disruptive.
- `roll_forward`: complete a safe missing dependency.
- `manual`: operator decision required, especially WAN/high-risk changes.

Additional rules:

- No rollback while the router is unreachable.
- No scheduler-based rollback that can fire unexpectedly after reboot.
- Rollback also passes effective input-chain validation and a live API check.
- Persist every cursor transition, including empty steps.
- Transient outbox failures retry with a budget; permanent failures do not loop.
- Reconciliation uses per-router/per-day attempt limits and a circuit breaker.

**Acceptance criteria**

- Killing the worker or rebooting at every step index in simulation leaves an accurate journal and a recoverable router.
- An already-applied-but-unjournaled step is recognized from actual state rather than duplicated.
- Repeated verification failure opens the circuit breaker instead of causing apply churn.

## Phase 6 — Verified readiness gates and safe high-risk changes

Configuration verification and guest verification are separate.

### Configuration verification

- WAN route/DNS and fresh tunnel handshake.
- Guest gateway/pool/DHCP interface/network agreement.
- RADIUS client rows, listener/source/port, NAS row, and non-destructive auth/accounting probe using synthetic test identity.
- Hotspot server/profile/tier profiles/DNS static/walled-garden/HTML hash and slug.
- Effective firewall ordering, including management accepts before drops and CoA accept placement.
- No in-use hotspot profile is removed.

### Guest-path verification

A hub-only probe is insufficient. Readiness requires one of:

1. a real unauthenticated test client on the guest network; or
2. a tightly controlled router-originated guest-interface probe with the correct source path.

It must prove captive interception, DNS behavior, portal HTTPS, expected slug, voucher login, and accounting. Until such evidence exists, the state is `configured_unverified`, not `ready`.

CoA Disconnect is tested only against a synthetic session. Routine readiness checks never target arbitrary production sessions.

### WAN/high-risk changes

Static/PPPoE WAN migration and other tunnel-threatening changes:

- use a separate apply class and explicit confirmation;
- happen after non-disruptive config is verified;
- require local/OOB recovery and pre-change evidence;
- end with tunnel re-establishment and full verification;
- are never automatically rolled back while unreachable.

## Phase 7 — Fleet migration and continuous health

Add a reconciler in `services/api/internal/fleet`:

1. Probe each online router’s capabilities, policy, HTML bundle, firewall, and current apply/health state.
2. Classify `legacy_bootstrap`, `edge_policy_outdated`, `phase_b_config`, `hotspot_html_stale`, `firewall_drift`, or `healthy`.
3. Repair in order:
   - privileged edge-policy repair with proven management credentials;
   - edge re-login and RADIUS capability check;
   - migrate to the DB desired spec using actual-state reconciliation;
   - verify configuration and request guest verification where required.
4. Invalid credentials produce `needs_local_recovery` in health/journal, not repeated login attempts.
5. Process routers one at a time with rate limits, maintenance windows, and circuit breakers. Never mass-restart or mass-reapply.

Health is time-bounded: `verified_ready_at` can later become `degraded` when tunnel/API/RADIUS/portal checks fail. A previous success is not permanent proof.

**Acceptance criteria**

- Old policy and stale HTML migrate without a site visit when management credentials work.
- Unavailable credentials produce a precise local-recovery state.
- Reconciliation is idempotent across worker restarts and cannot loop indefinitely.

## Phase 8 — Observability and admin UX

**API/logs/metrics**

- Structured events: `connect_started`, `enroll_rejected{code}`, `handshake_confirmed`, `apply_step{apply,step,attempt}`, `verification_failed{gate}`, `router_rebooted`, `policy_repaired`, `html_updated`, `circuit_open`.
- Track handshake age, apply duration, error class, last verification, and readiness timestamps without unbounded label cardinality or secrets.
- Redact RADIUS secrets, tokens, passwords, and full secret-bearing specs.

**Web**

- `apps/web/src/lib/provisioning.ts`: separate `tunnel_online`, `api_ready`, `radius_ready`, `portal_ready`, `config_ready`, and `configured_unverified`.
- `stage-rail.tsx`, `install-diagnostics.ts`: stable error codes map to exact actions.
- `stage2-wizard.tsx`: show apply ID, spec version/hash, current step, actual evidence, retry eligibility, and circuit-breaker state.
- `router-setup-dialog.tsx`: Connect → Configure → Verify/Finish; no Phase-B form.
- `apps/web/src/app/(admin)/admin/routers/[id]/page.tsx`: health dimensions, last apply, migration status, and recovery actions.

**Acceptance criteria**

- Every failure in section 4 has a distinct UI state and recovery action.
- An operator can distinguish public portal failure, router config failure, and guest-path failure without VPS SSH.

## Phase 9 — Deployment and migration safety

**Files:** `deploy/single-host/deploy.sh`, migration embed/tests, CI.

1. Generate a migration manifest from the release tree.
2. Validate **applied-version closure**, not globally contiguous numbering:
   - every version recorded as applied in the DB exists in the release;
   - all ancestors required by the newest release migration are present;
   - ordering is deterministic.
3. Require down files only for new migrations that explicitly support rollback; older gaps/legacy migrations are not retroactively rejected.
4. Run preflight before host mutation and retain current automatic rollback. Never run down migrations automatically.
5. CI migrates an empty DB and a production-like upgraded DB.
6. Record release migration version in `/opt/syntropy/release.env`.

**Acceptance criteria**

- The 000083–000088 incident fails locally before any host mutation.
- A legitimate historical migration gap does not create a false deploy failure.

---

## 7. Testing strategy

### Unit and golden tests

- `stage1_rsc_test.go`, `rsc_test.go`: factory/no-defaults/re-run contracts, canonical compatibility policy, recorded critical errors, watchdog run scoping.
- `stage2_plan_modes_test.go`: plan snapshots for hotspot/static/PPPoE WAN/day-2, portal/walled-garden/HTML always present.
- Full-plan lockout and effective-order tests, including a pre-existing terminal drop.
- Secret redaction/encryption, spec canonicalization, optimistic version tests.
- Migration applied-version closure and RLS/grant tests.

### Executor and orchestrator sim tests

Extend `services/hub-agent/internal/ros/*_test.go` and `services/api/internal/fleet/*_sim_test.go`:

- Lost add reply and duplicate prevention.
- Old group repair, group-set trap, privileged success/failure.
- HTML bundle correct hash, stale bundle upgrade, wrong slug rejection, no session teardown.
- Auth failure vs offline vs permission vs unsupported menu.
- Reboot at every step; worker restart before/after op and journal write.
- `set` matching nothing causes verification failure.
- Effective CoA rule is moved before an existing drop.
- Transient retry, permanent no-retry, and circuit-breaker behavior.
- Preview/apply hash mismatch rejected.
- Re-apply preserves active sessions.
- Rollback policies hold/retry/manual correctly; no rollback while unreachable.

### Hardware-in-the-loop

Boards: **L009UiGS-2HaxD ROS 7.25.2**, one ROS 7.24 board, and one no-defaults wiped board.

1. Factory and no-defaults Connect; repeat while old watchdog is pending.
2. Enroll hub down/up, token expiry, confirm timeout and cleanup.
3. Prove the permission matrix for `/radius/add`, `/user/group/set`, HTML action, and inventory.
4. Reboot after every step; capture actual state and journal.
5. VLAN filtering on/off with an active tunnel; record uptime and evidence.
6. Real Android and iOS guests: captive page, voucher login, accounting, synthetic CoA session.
7. Day-2 apply with an active voucher session: session remains.
8. Migrate a router from the current production failure state.

### Production readiness gate

Before `verified_ready_at`:

- router configuration verification passes;
- an unauthenticated guest receives the expected portal slug and can authenticate;
- RADIUS test auth/accounting succeeds using a synthetic identity;
- only a synthetic CoA session is disconnected;
- no real customer session is used for readiness probes.

---

## 8. Rollout plan

1. **Complete Phase 0 remediation** on the affected production router and capture baseline evidence.
2. **Deploy secure journal/versioning read paths** without changing live apply behavior; run migrations with RLS/grants/retention.
3. **Deploy read-only capability probes** to inventory policy, HTML, firewall, and spec drift.
4. **Canary privileged policy repair and HTML delivery** on a lab router, then one production router during low traffic. Verify with a real guest.
5. **Enable executor v2 and verified Stage 2** for canaries. Legacy output may be compared read-only but may not act as another writer.
6. **Enable per-router leases and reconciler** with low retry budgets and circuit breakers.
7. **Retire Phase-B** after all clients use the new flow; return an explicit compatibility error for old clients during the transition, then delete `network_config.go`.
8. **Migrate the fleet one router at a time.** Stop rollout on unexpected reboot, client-session loss, or verification regression.
9. **Rollback strategy:** feature flags disable new mutations but leave management access and existing configuration intact. DB migrations remain forward-only.

Completion requires every enrolled router to have a measured compatible policy, current HTML, one plan engine, an accurate journal, and verified readiness.

---

## 9. Operator recovery runbooks

### A. `not enough permissions (9)`

```routeros
/user group print detail where name=syntropy-edge
/user print detail where comment=syntropy-metrics
/user group set syntropy-edge policy=read,write,api,test,reboot,password,sensitive,policy,!local,!telnet,!ssh,!ftp,!web
/ip service print detail where name=api
```

Use a proven full-management account if the edge account cannot set group policy. Then Admin → Router → Configuration → Apply. Do not repeatedly retry the edge login.

### B. Captive portal `ERR_CONNECTION_CLOSED`

```routeros
/ip hotspot walled-garden print
/ip hotspot walled-garden ip print
/ip dns static print where name=login.hotspot
/ip hotspot profile print detail where name=syntropy-profile
/file print where name~"hotspot"
/ping app.173-212-201-114.sslip.io
```

Verify portal rows, DNS, HTML bundle/slug, and guest path. Public VPS `curl -I https://app.<domain>/p/<slug>` checks only the public side. Apply the unified Configuration rather than maintaining hand edits.

### C. Router offline after apply

```routeros
/system resource print
/log print where message~"SYNTROPY" or message~"reboot" or message~"VLAN"
/user print detail
/user group print detail
/ip service print
/interface wireguard print detail
/interface wireguard peers print detail
/ip firewall filter print chain=input
/system scheduler print
/system history print
```

Check reboot/uptime first, then credentials/API service, then effective firewall and rollback evidence. Recover locally; do not re-paste blindly while an old undo watchdog may still exist.

### D. Apply failed mid-step

Inspect apply ID, spec version/hash, step/op, error class, uptime, and verification evidence.

- `offline/timeout/rebooted`: restore tunnel; retry resumes the same apply after actual-state reconciliation.
- `permission`: runbook A or privileged repair.
- `verification_failed`: hold and inspect the failed gate; do not mark ready manually.
- `invalid_spec`: fix wizard issues and create a new apply version.
- circuit breaker open: fix the underlying drift; do not force repeated applies.

### E. Enrollment rejected

```text
TOKEN_EXPIRED/CONSUMED/REVOKED → regenerate Connect kit (new generation).
HUB_UNAVAILABLE/HUB_PEER_FAILED → check hub-agent; retry only if token was not consumed.
ROUTER_MISMATCH → router identity/NAS ID must match the artifact.
No handshake → WAN DHCP, UDP/13231 input accept, hub peer, endpoint/key, CGNAT.
```

### F. Deploy migrate failure

Do not manually run down migrations. Restore `current` to the previous release and run `syntropy-compose up -d`; fix release migration closure and redeploy. Current `deploy.sh` already performs automatic rollback on rollout failure.

---

## 10. Definition of done

1. One desired-state spec and one configuration authority exist; Phase-B and background jobs cannot bypass the per-router lease.
2. Delivery is explicitly at-least-once, with idempotent reconciliation and actual-state recovery after crashes.
3. Every op, verification, reboot, and recovery is journaled with apply ID, spec version/hash, and redacted evidence.
4. Hotspot HTML is delivered by a guarded, versioned executor action and verified for the correct portal slug.
5. `verified_ready_at` requires configuration checks plus valid guest-path evidence; a hub-only probe is insufficient.
6. RADIUS/CoA checks are non-destructive and use only synthetic test identities/sessions.
7. Old edge policies can be repaired without deadlock and without a site visit when a proven management credential works.
8. Reboots, lost replies, worker restarts, and tunnel loss are detected and resumed without duplicating mutations.
9. No scheduler rollback can fire unexpectedly; failure policy defaults to holding management access, not automatic destructive rollback.
10. Re-running any stage is idempotent and does not kick healthy client sessions.
11. Deployment validates applied-version closure before host mutation.
12. Every known production failure has a distinct detection signal, bounded retry behavior, and a documented recovery.
13. The ROS 7.24/7.25 factory and no-defaults hardware matrix passes, including real Android and iOS captive-portal tests.
