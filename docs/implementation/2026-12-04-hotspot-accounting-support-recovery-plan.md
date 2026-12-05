# Hotspot Accounting, Session Truth, and Customer Recovery Plan

- **Date:** 2026-12-04
- **Status:** Software Phases 0–6 are deployed to production (`5a08a18`, schema 98). Accounting dry-run is attached; `--apply` was not run. RouterOS/phone acceptance is blocked on hardware (MAIN ROUTER offline, lab 192.168.1.55 unreachable).
- **Scope:** MAIN ROUTER production evidence, RouterOS 7.25.2, FreeRADIUS 3.2/PostgreSQL, Go accounting/read paths, admin/customer UI, and support operations
- **Companion research:** `docs/research/2026-12-04-wisp-accounting-support-practices.md`

### Implementation status (2026-12-05, continued)

- Phase 4 now evaluates named alerts (`accounting.accept_without_start`, `stale_open`, `usage_mismatch`, `counter_regression`, `fresh_row_closed`, `sync_lag`, `dead_jobs`, `stale_ratio_nas`) with owners and severities. Worker `/metrics` and the platform health heartbeat carry the snapshot; the worker degrades when any alert is present. Duplicate-packet and >4 GiB wraps stay in the unique-session and RADIUS Gigawords folds, not the pager.
- `vouchers.redeem_by` is unused-code shelf life (migrations 000097–000098). Issuance copies `expires_at` into it. Operator-approved Redeem rejects a past `redeem_by` for new grants (`VOUCHER_REDEEM_BY` / HTTP 410). Existing entitlements keep `expires_at`. NULL `redeem_by` still redeems. Admin voucher and support UIs label shelf life separately from access expiry with `redeem_by_enforced: true`.
- `docs/api/openapi-v1.yaml` now lists the support and session recovery paths. Session summary documents `stale_open_sessions` and `usage_mismatches`.
- PostgreSQL integration for migrations 000092–000098 ran on disposable `syntropy-acct-test-pg` (`127.0.0.1:55432`, database `syntropy_accounts_test`), including a >4 GiB fold and a past-`redeem_by` unused code that Redeem refuses.
- Implemented observe-only Accounting-On/Off events, durable per-session checkpoints, late-counter folding, stale-stop consistency, dry-run/idempotent audited reconciliation, per-session APIs/UI, aggregate voucher/portal usage, and accounting health counters.
- Added NAS-generation worker reconciliation with last-activity estimated stops and separate reconciliation timestamps/provenance. Exact-session admin/support disconnects now preserve the entitlement and other devices through both CoA and the RouterOS fallback.
- Added explicit live/delayed/final/unavailable usage freshness, unavailable-usage UI, complete same-site shared-voucher grant history, authorization reservations, and pre-Start concurrency fixtures.
- Added support-case/event/action schema, audited service credits and provisioning retry, targeted support disconnects, and safe payment/Access/reservation/outbox evidence in the support timeline.
- Configuration-backed live/stale windows (`SYNTROPY_ACCOUNTING_FRESH_AFTER` / `STALE_AFTER`) now parameterize session, portal, support, takeover, and health SQL. Worker heartbeats include accounting mismatch counts and degrade when any stay non-zero. Org admin sessions list the same stale-open and usage-mismatch counts.
- Outcome-linked support actions observe terminal CoA/provision/SMS ACK/NAK/failure without raw payloads. Targeted disconnect, stale reservation release, verified device transfer (existing takeover path), and delivery retry (same entitlement/payment, portal URL only) are atomic and idempotent.
- Owner-only voucher replacement voids unused or unused-in-practice codes and issues a linked unused replacement of the same package. Material usage is rejected. The plaintext code never enters the case timeline.
- Dual-approval policy (defaults: 24h time credit, 5 GiB data credit, ₦5,000 refund request, replacement opt-in) queues a pending approval; a second owner applies it. Same-actor approval is forbidden.
- Refund requests record `awaiting_provider` evidence and never insert `finance_refunds` or cut access. Provider webhooks remain the money path.
- All 18 complaint labels now have a recommended executable path on the case timeline (resume, provision retry, delivery retry, disconnect, reservation release, transfer, credit, replacement, refund request, or network diagnosis note).
- Production (2026-12-05): verified backup `/opt/syntropy/backups/syntropy-20261205T163735+0100.dump`; `make deploy-single-host HOST=deploy@173.212.201.114` to `5a08a18`; schema `98|f`; all services healthy. `provision-admin accounting reconcile --dry-run` reports 3 mismatches (incident `8bfaade9` 0→104,857,727 would exhaust). `--apply` not run. `provision-admin` accounting uses the worker DSN so RLS does not hide entitlements.
- Still pending: RouterOS 7.25.2 phone acceptance with a dedicated test voucher, audited backfill, and fleet rollout. MAIN ROUTER is offline; lab 192.168.1.55 is unreachable. Do not reuse voucher `4X****9N`.

## 1. Executive diagnosis and confidence

### Confirmed production failure

The reported session was authenticated and worked on RouterOS, but Syntropy prematurely closed its accounting row and permanently folded it at zero.

At `2026-12-04 08:34:28 UTC`, RouterOS sent `Accounting-On` and the voucher's `Start` with the same event timestamp. Syntropy's Accounting-On path can bulk-close the router's sessions. By `08:34:48`, the row had been folded with zero usage. RouterOS continued sending Interim-Updates every 60 seconds and a final Stop at `08:53:23`, but Syntropy displayed zero bytes and treated the closed row as offline/“Idle.”

The final evidence is unambiguous:

- RADIUS input: **7,281,989 bytes**; output: **97,575,738 bytes**.
- Total: **104,857,727 bytes**, 127 bytes above the voucher's **104,857,600-byte** cap.
- Entitlement projection: **0 bytes used**, **0 bytes closed**.
- `usage_folded_at`: **08:34:48**; final accounting update: **08:53:23**.
- No audit/outbox operation closed this entitlement, and it was too fresh for the four-minute stale sweeper.

**Confidence: high** on the failure chain and on Accounting-On/Start racing as the trigger. The precise database interleaving is inferred from packet timing, the close paths, and the fold timestamp; a concurrent regression test must reproduce it before the fix. This plan does not claim the issue is fixed.

The active-session and “Idle” symptoms follow from the same stopped row. A current read at 09:57 UTC found no open rows, so zero active sessions is correct **now** and must not be confused with the historical mismatch.

### Additional code-level defects found

1. `apps/web/src/app/(admin)/admin/sessions/page.tsx` labels every valid entitlement without an open row “Idle.” It does not measure traffic idleness.
2. `services/api/internal/sessions/service.go` counts entitlements, not distinct network sessions. Multiple devices on one grant can be undercounted, and the two queries are capped at 500/200 rows.
3. Live usage reads compare the entitlement total with only the latest open row. They do not reliably aggregate multiple open sessions.
4. `services/api/internal/acctsync/sync.go` assumes a stopped row never changes. A late Stop/correction after folding is permanently ignored.
5. `services/api/internal/portal/captive.go` and `services/api/internal/agents/voucher_ops.go` still contain latest-redemption-only lookup behavior that can hide earlier grants of a shared voucher.
6. Detailed portal lookup scope is inconsistent with the site-roaming rules used during redemption; it must be made explicit and tested.
7. `CloseStale` uses detection time as the stop time while `PurgeGhosts` uses last observed activity. The two policies can produce different commercial durations.
8. Stopped `radacct` retention deletion after 90 days makes a durable usage projection essential; raw accounting cannot remain the only historical total.

## 2. Current-state sequence diagrams

### Intended path

```text
Phone -> RouterOS /login -> Access-Request -> FreeRADIUS
     <- Access-Accept: Session-Timeout, Acct-Interim-Interval=60,
       Mikrotik-Group, rate/data limits, Class=entitlement-id

RouterOS -> Accounting Start --------> radacct open row
RouterOS -> Interim every 60s ------> cumulative 64-bit counters
Worker every 30s -------------------> bytes_closed + open counters
Admin/customer API -----------------> session + usage projections
RouterOS -> Accounting Stop --------> final counters -> fold once
```

`radacct` is the network accounting observation. `entitlements` is the commercial right and usage projection. RouterOS `/ip hotspot active` is the authoritative NAS-observed active session. None alone proves every dimension of customer experience.

### Observed failing path

```text
08:34:28  Accounting-On + Start (same event second)
          Accounting-On scoped close races the new Start
          -> the new row is left stopped
08:34:48  acctsync.foldStopped -> usage_folded_at set, 0 bytes folded
08:35:28  First Interim (5,930,395 total bytes)
          stock Interim UPDATE requires acctstoptime IS NULL
          fallback INSERT conflicts and does nothing
...       More Interims arrive; UI remains 0 / offline / “Idle”
08:53:23  Real Stop: 104,857,727 bytes
          fallback Stop updates the already-stopped row
          usage_folded_at prevents the final total being folded
```

## 3. Evidence table

| Evidence | Confirmed fact | Interpretation | Remaining uncertainty |
|---|---|---|---|
| FreeRADIUS detail file | Accounting-On and Start at 08:34:28; Interims through 08:52:28; Stop at 08:53:23 | Authentication and accounting reached the server; this was not a total accounting outage | Exact concurrent SQL commit order needs regression reproduction |
| `radacct` | Final total 104,857,727; stop cause `NAS-Request`; NAS 10.0.0.8 | Router recorded real usage and final Stop | Usage between the last Interim and Stop is represented only by final Stop |
| Fold marker | Folded at 08:34:48, before all Interims | The one-time fold happened prematurely | Which precise close statement won the race, although Accounting-On is the evidenced scoped close path |
| Entitlement | `bytes_used=0`, `bytes_closed=0`, cap 104,857,600 | Commercial projection is wrong and cannot enforce the cap correctly | Historical scope beyond this single row needs a dry-run fleet report |
| Audit/outbox | No close/kick operation for this entitlement | No evidence of an intentional admin disconnect | Public endpoint access logs are not a complete packet history |
| Session UI | `online=false` renders “Idle” | UI wording is not an idleness measurement | True traffic idleness requires NAS idle data or counter deltas |

## 4. Vendor and protocol research

The full sourced comparison and 38 primary-source URLs are in `docs/research/2026-12-04-wisp-accounting-support-practices.md`.

| Source | Documented behavior relevant here | Syntropy decision |
|---|---|---|
| RFC 2866 / RFC 2869 | Start/Stop are acknowledged; Interims are cumulative; Gigawords extend counters; no universal stale multiplier ([2866](https://www.rfc-editor.org/rfc/rfc2866.html), [2869](https://www.rfc-editor.org/rfc/rfc2869.html)) | Replace monotonic session snapshots; never sum Interims; measure and expose freshness |
| RouterOS | RADIUS accounting, active idle fields, MAC-cookie removal, and lost-Stop/new-Start guidance ([RADIUS](https://help.mikrotik.com/docs/spaces/ROS/pages/328097/RADIUS), [HotSpot](https://help.mikrotik.com/docs/spaces/ROS/pages/56459266/HotSpot+-+Captive+portal)) | Keep NAS presence, accounting freshness, idleness, and commercial validity separate |
| FreeRADIUS | One compact row per unique session; Accounting-On has a lighter out-of-band alternative; simultaneous-use has a pre-Start race ([queries](https://github.com/FreeRADIUS/freeradius-server/blob/v3.2.x/raddb/mods-config/sql/main/postgresql/queries.conf), [policy](https://github.com/FreeRADIUS/freeradius-server/blob/v3.2.x/raddb/policy.d/accounting)) | Avoid request-path bulk closes; reconcile out of band; reserve concurrency slots atomically |
| Splynx | Searchable session/operations logs and configurable accounting behavior ([sessions](https://github.com/splynx/docs/blob/master/files/en/administration/logs/sessions/sessions.md), [operations](https://github.com/splynx/docs/blob/master/files/en/administration/logs/operations/operations.md)) | Build an evidence timeline, not only a status badge |
| Powerlynx | Shared limits, activation-based expiry, payment-linked Finalize, device replacement and MAC-change caveats ([vouchers](https://docs.powerlynx.app/system/vouchers.html), [FAQ](https://docs.powerlynx.app/faq.html)) | Use idempotent payment recovery and verified device replacement |
| Sonar | Usage history plus distinct reversal/refund actions and explanations ([account view](https://docs.sonar.expert/accounts/account-view-overview), [reversals/refunds](https://docs.sonar.expert/billing/reversals-and-refunds-overview)) | Never conflate technical repair, access credit, and money refund |
| Visp.net | Subscriber usage and staff action logs ([usage](https://visp.net/help_documentation/checking-a-subscribers-usage/), [logs](https://visp.net/help_documentation/isp-logs/)) | Provide customer-readable statements and staff accountability |
| Radius Manager | Activation/expiry options, per-session traffic, and revoke-over-delete workflow ([manual](https://dmasoftlab.com/documents/user_manual.pdf)) | Preserve voucher history and distinguish redeem-by from access expiry |
| UniFi | Current public page documents expiration/bandwidth/data quotas, not the recovery semantics needed here ([Hotspot](https://help.ui.com/hc/en-us/articles/115000166827-UniFi-Hotspots-and-Captive-Portals)) | Do not invent behavior that public documentation does not establish |

Powercode's public material supports ticket/escalation workflow, but this review did not find sufficient first-party voucher lifecycle detail to use it as an accounting reference ([Powercode Command](https://powercode.com/command/)).

## 5. Failure-mode matrix

| Failure | Detection | Blast radius | Recovery |
|---|---|---|---|
| Accounting-On/Start race closes a fresh row | Same-NAS On/Start correlation; open Interims after server close; fresh-row closure counter | All first sessions on a NAS; potentially site-wide | Observe On out of band; never bulk-close fresh sessions; reconcile stale rows in worker |
| Early fold discards later counters | `acctupdatetime > usage_folded_at` with total mismatch | Entitlement quota, customer balance, reports | Per-session fold watermark/delta ledger; dry-run then audited backfill |
| Access-Accept without Start | Accept older than 90s without matching session | One login; possible systemic RADIUS failure | Check NAS/RADIUS/SQL health; alert; do not claim connected |
| Missing Interims | Open row age >150s | Presence and concurrency become uncertain | “Accounting delayed”; NAS probe; close stale only after 240s with reason |
| Lost Stop | Open row stale; new Start for same device/NAS | Ghost slots and inflated duration | Freshness close at last activity; targeted supersession, never all voucher sessions |
| Duplicate Start/Interim/Stop | Same AcctUniqueId and unchanged/regressed counters | Double charging if summed | Unique session key and monotonic high-water delta |
| Counter regression/reset | Current 64-bit total below checkpoint | Undercharging or corrupt reports | Quarantine anomaly; no negative delta; alert and investigate |
| >4 GiB counters | Gigawords nonzero; low-counter wrap | Usage/quota wrong | Combine high/low 32-bit values before all calculations |
| Multiple active devices | More than one fresh session per entitlement | Active count and shared quota understated | Session-per-row read model; aggregate all open sessions atomically |
| Worker outage | Last successful sync >45s; growing mismatch | All tenants | Alert; catch up idempotently; expose stale UI rather than zero |
| RADIUS SQL write failure | Failed accounting query/health write grant | All accounting | Fail readiness; retain detail evidence; recover/replay safely |
| Router reboot without Stop | Accounting-On/Off, uptime reset, stale sessions | NAS/site | Record NAS generation; worker closes only eligible old sessions |
| Stage 2 replay during repair | Hotspot profile/server remove/recreate | Valid customers disconnected | Do not replay Stage 2 for this fix; use non-disruptive targeted convergence only |
| UI query failure/stale cache | Missing `usage_as_of`, API error | Misleading support decision | Show Unknown, never 0 B/Idle as fallback |

## 6. Target accounting and support architecture

### 6.1 Independent state axes

Do not collapse these into one `status` field:

- **Authorization:** none / accepted / rejected, with timestamp and reason.
- **Network session:** not_started / open / stopped / nas_closed / administratively_reconciled.
- **Accounting freshness:** fresh / delayed / unknown, with `last_accounting_received_at`.
- **NAS presence/idleness:** active / idle / absent / unknown, only when probed from RouterOS.
- **Commercial entitlement:** issued / active / grace / suspended / exhausted / expired / revoked / replaced / compensated.
- **Usage freshness:** live / delayed / final / unavailable, with `usage_as_of`.

Initial labels using the existing 60-second Interim and 30-second worker cadence:

- **Online:** open row and last accounting ≤150 seconds ago.
- **Accounting delayed:** open row, 150–240 seconds since the last observation.
- **Disconnected:** observed Stop or confirmed NAS closure.
- **Plan active, not connected:** valid entitlement without a fresh network session.
- **Unknown:** insufficient telemetry; never render this as Idle or zero usage.
- **Idle:** only when NAS idle data exists, or as a hint after at least two fresh Interims with no byte delta. Do not use it as a synonym for offline.

The 150/240-second thresholds are starting policy aligned with the existing simultaneous-use and stale workers, not protocol mandates. Make them configuration-backed and measure before changing fleet-wide.

### 6.2 Durable per-session usage ledger

Replace the boolean-like `usage_folded_at` terminal assumption with a durable session checkpoint/projection:

```text
entitlement_usage_sessions
- org_id, entitlement_id, acct_unique_id (unique)
- radius_username, nas/session identifiers (no FK dependent on radacct retention)
- folded_input_octets, folded_output_octets
- first_observed_at, last_observed_at, last_folded_at
- reconstructed_start, counter_regression, close_reason
```

For every stopped row, in one transaction and deterministic lock order:

1. Read current cumulative 64-bit counters.
2. Lock the entitlement/session checkpoint.
3. Apply only `max(current - previously_folded, 0)` once.
4. Update the checkpoint and entitlement projection atomically.
5. Flag regression instead of subtracting usage.
6. Preserve checkpoints when raw `radacct` is later deleted.

For open rows, compute `bytes_used = bytes_closed + SUM(all current open sessions)`. Do not add each Interim to lifetime usage and do not compare against only the latest open session.

Migration backfill must preserve commercial history:

- Seed checkpoints from existing stopped `radacct` rows, including rows already marked folded.
- For each entitlement, preserve any residual `bytes_closed` not represented by retained raw rows, then recompute from checkpoints.
- This makes `max(existing_bytes_closed, retained_stopped_total)` the initial safe projection while retaining an auditable reconciliation report.
- The observed production row should reconcile to **104,857,727 bytes**. Deleted raw rows cannot be reconstructed; report them as uncertainty rather than inventing data.
- Run dry-run mismatch output first; no direct SQL edits to individual customers.

### 6.3 Accounting-On/Off and stale reconciliation

Stop synchronous bulk-closing from the FreeRADIUS request path. `deploy/radius/raddb/policy.d/syntropy-site-authz` should record an observed NAS generation/event, not close the new Start that may be racing it.

The worker should:

- Close only sessions eligible under a NAS-generation/freshness policy, never a fresh Start.
- Preserve the existing 150-second simultaneous-use live window and 240-second stale closure behavior initially.
- Use last observed activity for estimated stale stop time and record detection/reconciliation time separately.
- Give administrative closures distinct reasons and uncertainty flags.
- Supersede an old session on a new Start only when NAS + entitlement + device/session evidence identifies it. Never close every session sharing a voucher username.

### 6.4 Session and usage read model

Create one session-per-row query/view keyed by `AcctUniqueId`, joining the entitlement through the established username/Class mapping. Include router/site, device evidence, accounting state/freshness, close reason, and usage timestamps.

- Active Sessions counts distinct fresh network sessions, not entitlements.
- A grant with two devices shows two sessions and aggregate usage.
- Valid entitlements without sessions remain a separate commercial list.
- Use cursor pagination rather than fixed 500/200 limits.
- Target disconnects by exact `radacct`/NAS/`Acct-Session-Id`; a “disconnect all” action requires explicit scope confirmation.
- Fix shared-voucher detail/stats to use `source_id` consistently, not only `redeemed_entitlement_id`.
- Make router-versus-site lookup scope match redemption roaming policy.

### 6.5 Support case and audit model

Add tenant-scoped `support_cases` and append-only `support_case_events` linked to existing immutable `audit_logs`:

- Customer complaint, exact reported time/timezone, severity, owner, state, resolution.
- Voucher/payment/entitlement/device/NAS/session references.
- Evidence snapshots and uncertainty notes; no passwords, full voucher codes, restore tokens, or RADIUS secrets.
- Before/after values, reason code, idempotency key, actor, approver, request ID, and customer communication.
- Separate technical reconciliation, service credit/replacement, and financial refund/reversal records.

Reuse `internal/auditlog` and its tamper-evident chain. Do not add a parallel unaudited mutation path. Best-effort redemption audit gaps must not become support-action gaps: support commands and their audit/outbox records commit atomically; failed attempts use the existing detached audit pattern.

Permission tiers:

- **Viewer/cashier:** read permitted evidence, guide same-device resume, resend already-authorized delivery; no usage edits.
- **Org admin:** targeted disconnect, verified device transfer, stale reservation release, failed-outbox replay.
- **Owner/finance approver:** time/data credit, voucher replacement, refund/reversal within policy; dual approval above configured thresholds.
- **System reconciler:** dry-run and apply accounting repair with reason and report; never anonymous direct SQL.

### 6.6 Voucher lifecycle and concurrency rules

Keep separate:

- `redeem_by`: shelf-life of an unused code.
- `starts_at/expires_at`: access window after redemption.
- `max_redemptions`: number of grants a code can create.
- `shared_users`/device policy: concurrent devices per grant.
- `bytes_limit`: commercial quota semantics, explicitly per grant or shared pool.

Operator-approved policy (2026-12-05): unused codes with a past `redeem_by` are refused at Redeem (`VOUCHER_REDEEM_BY`). Existing active entitlements keep `entitlements.expires_at` and still resume. NULL `redeem_by` still grants access.

FreeRADIUS documents a pre-Start simultaneous-use race. Add authorization-time session/device reservations with expiration and reconciliation; open accounting rows alone are insufficient. Preserve current per-grant quota semantics unless a separate product ADR explicitly adopts a shared-pool voucher model.

## 7. Customer-complaint decision matrix

| Complaint | Evidence and diagnosis | Permitted recovery and audit |
|---|---|---|
| 1. “My voucher is not working” | Normalize code; classify unknown, redeem-by, void, wrong site/org, device lock, payment/provision, Access-Reject, or no Start | Show the exact safe reason; use the matching workflow below. Never begin by resetting usage |
| 2. “Voucher already used” | Find every grant, bound/current device, payment, Access/Start, and remaining balance | Same device: resume. Different verified device: policy-controlled takeover. Unauthorized use: revoke and issue linked replacement with idempotency key |
| 3. “Expired before first use” | Check `redeem_by`, issue terms, redemption attempts, and whether any grant exists | Owner-approved replacement/void-and-link under the unused-voucher policy; do not alter access history |
| 4. “Expired earlier than expected” | Compare activation, configured duration, access expiry, compensation, and Stop history | Explain timeline; apply audited time credit only for proven outage/error or goodwill policy |
| 5. “Paid but no voucher” | Verify provider transaction, payment intent, fulfillment outbox, voucher creation, and delivery | Idempotently finalize/retry/resend against the same payment; no second charge or duplicate voucher |
| 6. “Old phone worked, new phone does not” | Verify customer and device history, active slots, MAC change, and remaining grant | Verified restore/takeover; end only the old targeted session; audit both devices pseudonymously |
| 7. “Phone was reset” | Restore-token availability plus purchase/customer proof | Issue one-time restore or controlled transfer; do not reveal another session's credentials |
| 8. “Private/random MAC changed” | Compare timestamped MAC history; do not treat unfamiliar MAC as fraud | Use verified restore/device replacement. Never make permanent first-MAC binding the only recovery path |
| 9. “I keep disconnecting” | NAS active/idle/keepalive, Session-Timeout/data cap, Stop cause, CoA ACK/NAK, router uptime | Fix network/policy cause; targeted reconnect. Do not automatically issue a new voucher |
| 10. “Connected to Wi-Fi, no internet” | DHCP, hotspot host vs active, WAN/DNS/NAT, RADIUS state | Repair edge connectivity. Voucher replacement is not a WAN/DNS fix |
| 11. “Portal active, cannot browse” | Compare commercial validity, NAS active session, forwarding and captive state | NAS probe and flow diagnosis; show uncertainty if accounting is the only signal |
| 12. “Idle/offline while browsing” | Fresh Interims and byte deltas versus UI row state | Correct read model/label; preserve raw evidence; do not disconnect the working session |
| 13. “Usage is wrong” | Per-session 64-bit statement, shared sessions, fold checkpoints, missing intervals, last update | Reconcile demonstrable errors with append-only adjustment; otherwise present uncertainty and apply written goodwill policy |
| 14. “Old active session blocks me” | Last accounting age, reservation, NAS active probe, exact session ID | Release only proven stale reservation or targeted NAS session; record ACK/Stop verification |
| 15. “Maximum devices reached” | Concurrent reservations and fresh sessions per grant, not voucher-wide assumptions | Release stale slot, disconnect a chosen device, or verified transfer; do not raise limits silently |
| 16. “Redeemed at wrong site” | Voucher/org/site policy and actual grant/router history | Explain site restriction; owner-approved transfer/replacement if unused/no material use; never silently rewrite router history |
| 17. “Redeemed the wrong voucher” | Ownership, usage, other voucher state, payment link | If unused/no use, revoke-and-replace with linkage. Otherwise owner decision; preserve both histories |
| 18. “Refund/replacement/more data or time” | Payment, delivered usage, outage/error evidence, prior recovery, policy threshold | Separate financial refund from access replacement/credit. Use reason, idempotency, approver and immutable ledger entries |

Every case ends with a customer-safe statement: plan and remaining balance, session start/end or unconfirmed end, location, last accounting update, upload/download/total, adjustments, and case reference.

## 8. Ordered implementation phases

All schema work uses new forward migrations starting after `000091`; never edit already-applied migrations.

### Phase 0 — Lock down the production reproduction

**Owner:** RADIUS/backend. **Files:** `services/api/migrations/radius_functions_test.go`, `services/api/internal/acctsync/*_test.go`, `deploy/radius/patch-sql-queries.test.sh`, new accounting integration fixtures.

- Replay the captured sequence: Accounting-On + Start in the same second, Interims, then Stop.
- Run concurrent On/Start repeatedly and assert the fresh row stays open.
- Assert current code produces the red signal: fold marker before final counters and entitlement usage below RADIUS usage.
- Add the late-Stop-after-fold case before changing the fold algorithm.

**Acceptance:** deterministic regression fails on the pre-fix code and covers the exact captured counters. **Rollback:** tests only; no production behavior.

### Phase 1 — Eliminate the Accounting-On race without customer disconnects

**Owner:** RADIUS/network. **Files:** `deploy/radius/raddb/policy.d/syntropy-site-authz`, `deploy/radius/docker-entrypoint.sh`, new migration for NAS generation events, `services/api/internal/acctsync/sync.go`, `services/api/internal/outbox/worker.go`.

- Make Accounting-On/Off observational in the request path.
- Reconcile eligible stale sessions out of band with scoped NAS generation and freshness rules.
- Keep existing interim/simultaneous-use settings; no Stage 2 replay.

**Acceptance:** the first login after Accounting-On remains fresh/open through all Interims; older ghost sessions close after policy delay; another NAS/tenant is untouched. **Rollback:** retain observe-only mode and restore the prior read path; do not roll back to synchronous bulk-close while the race remains.

### Phase 2 — Durable usage checkpoints and audited backfill

**Owner:** backend/database. **Files:** `services/api/internal/acctsync/sync.go`, `fold.go`, new migrations, `services/api/internal/privacy/retention.go`, reconciliation command under `services/api/cmd/provision-admin/`.

- Add checkpoint schema and monotonic delta folding.
- Add dry-run mismatch report, residual-history preservation, and apply report.
- Make raw `radacct` retention independent of commercial usage history.
- Keep dual-write compatibility during the expand/contract rollout.

**Acceptance:** duplicate replays never double count; late final Stop increases usage exactly once; regression never decreases it; retained totals survive raw-row deletion; observed row reconciles to 104,857,727 in dry-run. **Rollback:** additive tables remain; old reads supported until the rollback window closes.

### Phase 3 — Correct session/usage APIs and UI semantics

**Owner:** backend + web. **Files:** `services/api/internal/sessions/service.go`, `internal/portal/captive.go`, `internal/agents/voucher_ops.go`, `services/api/openapi/openapi-v1.yaml`, `apps/web/src/app/(admin)/admin/sessions/page.tsx`, voucher/entitlement pages, `components/portal/session-stats.tsx`, related tests.

- Implement per-session read model, aggregate usage, freshness timestamps, cursor pagination, and exact-session actions.
- Replace “Idle” with truthful states; display “last accounting updated.”
- Show Unknown rather than zero when telemetry is unavailable.
- Fix shared-voucher grant lookup and site/router scope.

**Acceptance:** two devices produce two active sessions; aggregate usage equals closed + all open counters; stale/offline/plan-active/unknown render distinctly; earlier shared-voucher grants remain visible. **Rollback:** API compatibility fields remain for one release.

### Phase 4 — Accounting observability and health gates

**Owner:** platform/on-call. **Files:** `deploy/radius/aaa-grant-probe.sh`, `healthcheck.sh`, `services/api/internal/metrics/`, `internal/accounting/reconciliation.go`, `internal/outbox/worker.go`, admin health surfaces.

- Structured lifecycle logs for On/Start/Stop, synthetic closes, fold deltas, and anomalies with tenant-safe correlation IDs.
- Metrics for packet results, fresh/stale counts, sync lag/duration, counter regressions, reconstructed Starts, CoA outcomes, and NAS/API mismatches.
- Extend readiness beyond auth reads to accounting write privileges without inserting fake customer rows.
- Alerts: Accept without Start >90s; sync success age >45s; fresh-row server close; counter regression; material usage mismatch for two syncs; stale ratio by NAS; dead accounting jobs.

**Acceptance:** each failure in Section 5 has a log/metric, owner, and tested alert. No raw voucher/password/secret labels or logs. **Rollback:** alerting is additive; readiness rollback requires explicit review, not silent suppression.

### Phase 5 — Support timeline and controlled recovery

**Owner:** support operations + backend/web. **Files:** new `services/api/internal/support/`, `internal/auditlog/`, `internal/agents/service.go`, `internal/entitlements/service.go`, `internal/restore/`, `internal/outbox/takeover.go`, `internal/payments/service.go`, new migrations, `apps/web/src/components/admin/support/`, voucher detail UI and OpenAPI.

- Build the unified payment → voucher → entitlement → Access → Start → Interim → Stop/CoA timeline.
- Add case ownership, evidence bundles, targeted recovery, device transfer, delivery retry, compensation, and replacement/refund workflows.
- Make queued/sent/ACK/NAK/observed-Stop distinct states.
- Require idempotency and immutable before/after audit for every mutation.

**Acceptance:** all 18 complaints have an executable decision path, permission checks, tenant-isolation tests, and customer-safe outcome. A support action cannot commit without its audit record. **Rollback:** disable new actions while keeping read-only timeline and existing audited paths.

### Phase 6 — Voucher validity and authorization-time slot reservations

**Owner:** product + RADIUS/backend. **Files:** `services/api/internal/agents/service.go`, `internal/radiuswriter/`, FreeRADIUS policy, device/outbox modules, new migrations and admin policy UI.

- Explicitly model redeem-by versus access expiry.
- Add expiring authorization reservations and reconcile them with Start/Stop/stale events.
- Test concurrent logins before any Start; preserve intended per-grant/shared-pool semantics through an ADR.

**Acceptance:** concurrent auth cannot exceed device limits; retries do not consume two slots; stale reservations expire; no active grant is shortened by migration. **Rollback:** additive reservation reads fail closed to the existing safe per-grant policy only after load/behavior review; do not silently oversubscribe.

## 9. Testing and hardware validation

### Automated

- Unit: cumulative counters, deltas, duplicate packets, regressions, Gigawords, freshness state.
- PostgreSQL integration: concurrent On/Start, late Stop, worker retries, retention, residual backfill, tenant isolation.
- FreeRADIUS container integration: real Accounting-On/Start/Interim/Stop packets and SQL query behavior.
- Auth concurrency: multiple simultaneous requests before Start; reservation timeout and retry.
- API/UI: multiple sessions per grant, all freshness states, unknown-versus-zero, shared-voucher lookup, cursor pagination.
- Support: every complaint, role/approval boundary, idempotent recovery, immutable audit and no secret exposure.
- Existing `make ci`, RADIUS static tests, hotspot handoff simulations, migration preflight and backward-compatibility checks.

### Real MikroTik L009UiGS-2HaxD / RouterOS 7.25.2

1. Create a dedicated test voucher with enough data for the test; do not reuse the exhausted production voucher.
2. Connect a real phone, generate continuous traffic for at least three Interims.
3. Within 90 seconds of each Interim, admin and customer usage must increase and show `usage_as_of`; Active Sessions must show one fresh session.
4. Verify two phones on an allowed grant produce two sessions and correct aggregate usage.
5. Sleep/wake and reconnect: same entitlement, preserved usage/expiry, no duplicate session folding.
6. Reboot the router during traffic: no fresh post-reboot Start is closed; old sessions reconcile after the configured delay.
7. Simulate lost Stop and late Stop: no ghost slot remains beyond policy and late counters fold once.
8. Exceed 4 GiB in an integration/lab fixture; verify totals and caps.
9. Stop the real session: Active Sessions returns to zero and final usage matches the last NAS counters within documented packet timing.
10. Confirm another router/tenant's session is never closed by this NAS's Accounting-On.

No phase is complete solely because `radacct` contains bytes; the real phone, router active table, database, admin UI, and customer portal must agree with explicit freshness.

## 10. Deployment and fleet rollout

1. Merge only after Phase 0–3 regression coverage for the production failure is green.
2. Run `make ci` and the standard migration-completeness preflight.
3. Take a verified backup; run accounting reconciliation in dry-run and attach the mismatch report to the release.
4. Deploy additively using `make deploy-single-host HOST=deploy@173.212.201.114`; require schema clean and every service healthy.
5. Use expand/contract: additive schema + dual-write, then read switch, then remove legacy assumptions after the rollback window.
6. **Do not run a full Stage 2 replay.** `stage2_plan.go` removes/recreates hotspot objects and can disconnect customers. Current MAIN ROUTER already sends 60-second Interims.
7. If an older router needs interim convergence, add a targeted, verified `radius-interim-update=received` operation that does not remove hotspot sessions.
8. Run the real-phone acceptance sequence before declaring the incident fixed.
9. Apply the audited backfill only after the new accounting path is proven. Report expected commercial consequences, including entitlements that become exhausted when corrected.
10. Roll back application/read switches on failed acceptance while retaining additive evidence. Do not restore the dangerous Accounting-On bulk-close or delete newly collected checkpoints.

## 11. Operator runbooks

### A. Customer is browsing but usage/status is zero or Idle

1. Open the support timeline by tenant + voucher hint/entitlement; record the exact current time/timezone.
2. Check fresh NAS session, `radacct` counters, `usage_as_of`, fold checkpoint, and the last successful worker sync.
3. Inspect the NAS's FreeRADIUS detail file for On/Start/Interim/Stop; do not disconnect a working customer to make the UI agree.
4. If `last_observed_at > last_folded_at` and totals differ, mark an accounting reconciliation case.
5. Run the proposed `provision-admin accounting reconcile --entitlement <id> --dry-run`; review expected before/after and apply only through the audited repair action.
6. If the phone is still online but accounting is closed/stale, use the Accounting-On runbook below.

Read-only evidence query template (use a support read-only role, never a superuser from the UI):

```sql
SELECT ra.acctuniqueid, ra.acctstarttime, ra.acctupdatetime, ra.acctstoptime,
       ra.acctinputoctets, ra.acctoutputoctets, ra.acctterminatecause,
       e.bytes_closed, e.bytes_used, e.bytes_limit
FROM radacct ra
JOIN entitlements e ON e.radius_username = ra.username
WHERE e.id = :'entitlement_id'
ORDER BY ra.acctstarttime DESC;
```

### B. “Voucher already used”

1. Verify the normalized code without logging it; inspect all grants and redemptions.
2. Same device and valid balance: resume the same entitlement.
3. Changed device: verify customer and use restore/takeover policy; target only the old session.
4. Wrong site/org: explain restriction and use the approved transfer/replacement path.
5. Suspected unauthorized use: revoke and issue a linked replacement; never delete the original or accuse based only on a private MAC.

### C. Paid but voucher/access missing

1. Verify provider status independently and match org, merchant, environment, reference, amount, and currency.
2. Inspect payment intent, voucher creation, provisioning and delivery outbox.
3. Retry/finalize/resend using the original payment idempotency key.
4. Escalate payment mismatch to finance; do not create an unpaid manual voucher as a shortcut.

### D. Usage dispute

1. Produce the per-session upload/download/total statement with last-update and missing intervals.
2. Check multiple devices, duplicate/reconstructed sessions, counter regression and late Stop.
3. Compare checkpoint projection with raw counters using dry-run.
4. Correct only demonstrable projection errors by append-only adjustment. If evidence is incomplete, state uncertainty and use the published goodwill/credit policy.

### E. Stale session/device slot blocks login

1. Check reservation and last accounting age; probe RouterOS for the exact active session.
2. If fresh on the NAS, do not close it as stale; diagnose accounting transport instead.
3. If absent/stale, release the exact reservation/session and record the evidence.
4. Verify the customer can resume without another voucher and record the resulting Start.

### F. Accounting-On closes fresh sessions

1. Correlate On and Start timestamps for the NAS and check for Interims after a server-assigned close.
2. Confirm request-path bulk close is disabled/observe-only.
3. Do not replay Stage 2 and do not disconnect current customers.
4. Let the worker reconcile only stale rows; deploy the regression-tested fix if observe-only is not active.

### G. Connected but no internet

1. Separate DHCP association, hotspot host, authenticated active session, accounting, and commercial validity.
2. Check WAN, gateway, DNS, NAT/forwarding and captive probe behavior on the NAS.
3. Do not reset voucher usage or issue a replacement for a network-layer fault.
4. Escalate with router/site/time evidence if the edge is unhealthy.

## 12. Assumptions, unresolved questions, and risks

- Production inspection was read-only. No router, FreeRADIUS, database, voucher, or entitlement state was changed.
- One complete production session was available; the automated race/fleet tests are still required before generalizing the fix.
- The exact close interleaving is inferred with high confidence, not claimed as a packet-to-transaction trace.
- 60-second Interim, 30-second sync, 150-second freshness, and 240-second stale closure are initial values to measure under load, not universal vendor standards.
- Existing `max_redemptions`, `shared_users`, and quota semantics must not be changed without a product decision. A shared-pool voucher redesign, if desired, needs its own ADR and migration.
- Server-side unused-code shelf-life enforcement is operator-approved: past `redeem_by` refuses new grants and does not shorten existing entitlements.
- Historical usage missing from both retained `radacct` and commercial totals cannot be reconstructed; report uncertainty rather than fabricating it.
- No new third-party Go dependency is needed for the proposed SQL/Go implementation. Any future packet replay tooling must justify its dependency and security model.
