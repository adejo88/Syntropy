# Implementation Plan — Hotspot Hardening & Growth

| Field | Value |
| :--- | :--- |
| **Document type** | Implementation Plan (Remediation & Growth) |
| **Source** | [`docs/audits/2026-09-26-routeros-hotspot-best-practices.md`](../audits/2026-09-26-routeros-hotspot-best-practices.md) (audit + best practices + gap analysis) |
| **Product** | Syntropy |
| **Version** | `1.0.0` |
| **Date** | 2026-09-27 |
| **Supersedes** | Nothing (complements [`2026-08-03-syntropy-implementation-plan.md`](2026-08-03-syntropy-implementation-plan.md); its PR-01…30 catalog is untouched) |
| **Work item prefix** | `HP-` (Hardening & growth Plan) |

---

## 1. Scope & goals

Turn the audit's findings and the peer-gap analysis into a sequenced, testable delivery plan:

1. **Close the four serious router-security gaps** (cert validation, input-chain terminal drop, guest→mgmt forward block, unhardened `vpn_only`) — and push the fixes to **already-deployed routers**, not just new bootstrap imports.
2. **Fix the voucher-roaming failure** (same-router cross-AP) at its root and by mitigation.
3. **Ship device onboarding** (POS / smart TV / CCTV) — the stated business need.
4. **Build the retention commerce loops** peers have and we don't: live WhatsApp/SMS reminders, customer wallet + auto-renewal, and the smaller parity items.

**Non-goals (explicit):** IPv6 support (disabled instead — F6), ticketing/helpdesk, PPPoE postpaid billing cycles, card-charged auto-renewal (wallet model first), and any raw `ip-binding type=bypassed` (forbidden by ADR 0010).

## 2. Delivery strategy (best practices applied to this codebase)

**2.1 Two delivery paths for every router-config change.** The bootstrap script only reaches *new* imports. Every change in Phases A/B/C that alters router state must ship twice:

- **Bootstrap v10** — the full zero-touch script (bump `rsc.go` header to v10.0; version marker asserted in golden tests).
- **Hardening pack** — the same changes as typed `ConfigOp` batches pushed over the WG plane to deployed routers via the existing pipeline (`rosops.go`, hub-agent allow-list, apply reports). Never raw RSC push.

**2.2 Infra before code.** F1 (certificate validation) depends on a public-CA certificate on the API/portal host. That is an *infra ticket with lead time* — filed in Phase A week 1, code behind a flag until green.

**2.3 Golden tests discipline.** `rsc_test.go` golden assertions update in the same PR as every `rsc.go` change; a new brace-balance + ordering check runs per PR. The FreeRADIUS SQL patch gets executable tests extended in `patch-sql-queries.test.sh`.

**2.4 Migrations: expand-contract.** Every schema change adds nullable columns/tables first, backfills lazily, contracts in a later phase. Every migration ships a `.down.sql`.

**2.5 Feature flags, org-scoped.** New behavior lands dark behind org-level flags (see §6), canaried on the lab org, then pilot orgs, then GA. Router-side changes canary on one lab router before any fleet push.

**2.6 Money and secrets discipline.** Wallet operations are kobo-exact, ledger-backed, idempotent (per ADR 0005), row-locked (`FOR UPDATE`), never negative. Secrets (POS `mac-auth-password`, POS-VLAN PSK) are KMS-wrapped, generated per site, one-time reveal — never derived from identifiers (audit §3-L3).

**2.7 Observability gates.** Every new loop (reminders, renewals, CoA handoff, device provisioning) emits structured logs + counters and gets an alert before GA, not after.

**2.8 Security review gate.** Phases A and C get a review pass against the audit doc before canary: no secrets in logs, fail-closed defaults, injection-surface validation (audit §3-L2).

## 3. Dependency graph (critical path)

```
Infra: public CA cert on api/portal host ──► HP-01 (cert validation)
HP-02/03/04 (firewall + guard) ──► Hardening pack push (HP-05) ──► fleet canary
HP-06 (simul_count_query) ────────────────► HP-10 (CoA session handoff)
HP-08 (login-by=mac bootstrap) ──► HP-11 (device onboarding v1) ──► HP-12 (pairing v2)
HP-20 (live comms providers) ──► HP-21 (reminder sweep) ──► HP-23 (renewal notices)
HP-22 (wallet) ──► HP-24 (auto-renew)
```

## 4. PR catalog (HP-01…HP-26)

### Phase A — Security hardening (P0, weeks 1–2)

| ID | Item | Changes | Rollout | Tests & acceptance | Size |
|----|------|---------|---------|--------------------|------|
| HP-00 | Infra: public-CA cert on API + portal hosts (Let's Encrypt, auto-renewal) | Infra ticket; DNS/HTTP-01; reverse-proxy config | — | Cert chains validate via `openssl s_client`; renewal job monitored | S |
| HP-01 | **F1 — certificate validation on** for `/tool fetch` (bootstrap download, hotspot HTML, telemetry) | `rsc.go` `fetchMode` drops `check-certificate=no`; lab override flag `SYNTROPY_FETCH_INSECURE=1` only when org flag set; `FetchImportCommand` fails closed with manual-download fallback message | Flag `fetch_validate_certs` (lab off → on); bootstrap v10 | Golden tests assert no `check-certificate=no` when flag on; fail-closed error text present; MITM test on lab router with self-signed host rejected | S |
| HP-02 | **F2 — terminal input drop** | `rsc.go`: append `chain=input action=drop` final rule after LAN accepts; bootstrap v10 | Bootstrap + hardening pack | Golden test asserts final drop after `syntropy-lan-icmp`; lab router: guest cannot reach 8291/22/8728, WG/Winbox mgmt unaffected | S |
| HP-03 | **F3 — guest→WG mgmt forward block** | `rsc.go`: `chain=forward action=drop in-interface=<hs-bridge> out-interface=wg-syntropy` after established; bootstrap v10 | Bootstrap + hardening pack | Golden test asserts rule + ordering; lab: `10.66.0.1` unreachable from hotspot client, hub pull still works (output path) | S |
| HP-04 | **F9 — version guard + pre-change export** | `rsc.go` preamble: abort unless RouterOS 7.x; `/export compact file=pre-syntropy` before destructive sections | Bootstrap v10 | Golden tests; ROS 6.x simulator test aborts cleanly with message | S |
| HP-05 | **Hardening pack push for deployed fleet** | New `ConfigOp` batch (HP-02/03/04 rules) + dashboard "Apply security updates" per router/org; apply-report surfaced | Per-org canary → GA | Push to lab router; apply report all-ok; repeat push idempotent (rules deduped by comment); alerts on report failures | M |

**Phase A exit:** audit findings F1–F4, F9 closed on new bootstrap *and* deployed fleet; security review sign-off.

### Phase B — Correctness & hygiene (P1, weeks 3–5)

| ID | Item | Changes | Rollout | Tests & acceptance | Size |
|----|------|---------|---------|--------------------|------|
| HP-06 | **F-B — relaxed `simul_count_query`** (kills the cross-AP 4-min lockout) | `patch-sql-queries.sh`: add `AND acctupdatetime > NOW() - INTERVAL '90 seconds'`; extend `patch-sql-queries.test.sh` | Radius container redeploy (stateless) | Container test asserts query text; integration: two MACs same username within window behaves per spec | S |
| HP-07 | **F4 — shared hardening base for `vpn_only`** | `rsc.go` restructure: base sections (WAN/DNS, WG, firewall incl. HP-02/03, services, NTP) applied by both profiles; hotspot sections only in `full` | Bootstrap v10 | Golden tests for both profiles; `vpn_only` golden asserts firewall + service-hardening present | M |
| HP-08 | **F5/F6 + L1 — ports default, IPv6 off, dead knobs** | Default = no bridge ports attached (warn in output + checklist); `ipv6 settings set disable-ipv6=yes`; honor `WifiEnabled`; remove inert `DisableUnusedServices`/`HotspotLoginBase` params; stop building `SYNTROPY-MGMT` until used | Bootstrap v10 | Golden updates; `vpn_only`/`full` snapshots; checklist text asserts no-ports warning | S |
| HP-09 | **F7 — telemetry over HTTPS (POST, header token)** | `service.go` telemetry URL https (after HP-00); script POSTs with token header; reconcile comment vs behavior | Flag `telemetry_https` | Golden; hub accepts header-token telemetry; no token in access logs (assert in Gate logs test) | S |
| HP-10 | **F-C — CoA session handoff on resume** | `agents/resumeRedeemed`: on MAC ≠ `session_bindings.mac_address`, enqueue CoA Disconnect to old session (`wg_coa_target_ip`, acct-session-id from radacct) before returning credentials; verify stop within grace, else surface "wait" message | Flag `session_handoff` | Unit tests with fake hub; e2e lab: roam AP-A→AP-B (different SSID), resume succeeds without 4-min wait; audit-log entry of disconnect | M |
| HP-11 | **F10 — anti-sharing wired to `anti_sharing` flag** | `service.go`: when `AntiSharingEnabled`, emit TTL/mangle rules enabled=yes + `shared-users=1` radreply (Mikrotik-Group syntropy-1dev already gated on shared_users=1); else current disabled-default | Org flag `anti_sharing` (exists in desired config) | Unit: flag on → enabled rules + group attr; off → disabled rules; golden for both | S |
| HP-12 | **F8 — encrypt bootstrap artifacts at rest** | Migration: `router_bootstrap_artifacts` + `*_ciphertext/dek/key_id/version` columns; insert encrypts with KMS envelope (reuse ROS-password envelope path); lazy backfill on read | Migration + flag `artifact_encryption` | Unit: round-trip encrypt/decrypt; DB read without KMS fails closed; `.down.sql` present | M |
| HP-13 | **L-batch — escaping, validation, OOB, hardening extras** | `escapeRSC` newline handling; server-side allowlist validation for `NasIdentifier`, `RadiusHost`, WG endpoint, CIDR/pool params, `ExtraWalledGarden`; quoted-value emission; random per-site mgmt-SSID pass (if SSID kept); `/ip ssh set strong-crypto=yes`, MAC-server/neighbor-discovery/bandwidth-server restrictions, remote syslog over WG; remove `interim 2m`→10m; drop output no-op rules | Bootstrap v10 + flag `hardening_extras` | Injection tests (params with metacharacters rejected); golden updates; lab router smoke (mgmt still reachable) | M |
| HP-14 | **F-D — honest reject UX** | `error.html`/portal surface FreeRADIUS reject reason mapped to friendly copy ("still connected at another access point…"); map `simultaneous-use` reject | With HP-06 | Portal e2e: reject shows actionable message, not generic | S |
| HP-15 | **§7.3-2 — per-tier router profiles (N-user defense in depth)** | Bootstrap creates `syntropy-2dev/5dev…` profiles with matching `shared-users`; `attrs.go` sends `Mikrotik-Group` for every tier (not just N=1) | Bootstrap v10 + flag `tier_profiles` | Golden: tier N → group attr + profile exists; lab: 2-user plan allows 2 devices, 3rd blocked at router even with RADIUS down | S |

**Phase B exit:** roaming lockout eliminated (HP-06/10/14), all P1 audit items closed, golden suite green.

### Phase C — Device onboarding (revenue, weeks 6–8)

| ID | Item | Changes | Rollout | Tests & acceptance | Size |
|----|------|---------|---------|--------------------|------|
| HP-16 | **Bootstrap MAB support** | `rsc.go` hotspot profile: add `mac` to `login-by`, `mac-auth-password` = random per-site secret (KMS-wrapped column on `routers`, one-time reveal like voucher codes) | Flag `device_mab` (per org) | Golden: `login-by=...,mac` + password set; secret not printed in script comments (audit L3 lesson); unregistered MAC falls through to portal (lab test) | S |
| HP-17 | **Device onboarding v1 — MAC registration** | Migration: `devices` (org, router, mac, class, name, status, package/entitlement link, registered_by, KMS-reveal fields); provisioner path `source='device'` reusing `ProcessProvision` (radcheck: Cleartext-Password=`mac-auth-password`, `NAS-Identifier==`, `Simultaneous-Use:=1`, `Expiration`; radreply: class profile per §8.6); admin UI (site → Devices) + portal "Register a device" (owner enters MAC from device settings); username `dev_<compactMAC>` | Org flag `device_onboarding` | Unit: provision rows per class profile; e2e: register POS MAC → device online without browser; revoke → CoA disconnect (reuse worker path); cross-site MAC rejected | L |
| HP-18 | **Device-class profiles & plans** | Packages gain `device_class` (pos/tv/cctv); class → RADIUS profile map (rate, idle/keepalive, session timeout) per audit §8.6; TV plans: `idle-timeout=none`, per-device rate cap; CCTV: no Session-Timeout, upstream-weighted rate | With HP-17 | Golden per class; lab: TV plan streams 4K within cap; CCTV session survives 4-min ghost sweeper | M |
| HP-19 | **Onboarding v2 — pairing code (TVs) + POS VLAN template** | (a) Device displays code → portal binds pending MAC (single pending per site rule + `?mac=` fallback); (b) parameterized `bridge-syntropy-pos` block (subnet, PSK, firewall allowlist) in bootstrap for opt-in sites | Flags `device_pairing`, `pos_vlan` | e2e pairing on Android TV; VLAN template golden; PSK random per site, one-time reveal | L |

**Phase C exit:** agents can register POS/TV/CCTV devices as paid plans; revoke works; PCI posture documented (§8.4).

### Phase D — Retention commerce loops (weeks 8–11)

| ID | Item | Changes | Rollout | Tests & acceptance | Size |
|----|------|---------|---------|--------------------|------|
| HP-20 | **Live comms providers** | Termii live SMS (keys per org, KMS-wrapped — service already stubbed), WhatsApp Business templates (Meta approval lead time — file week 8), Telegram admin alerts (live bot); delivery status written to `notification_logs`; retry/backoff; quiet hours | Org flag `live_comms`; mock retained for tests | Contract tests per provider; DND/failed sends logged; no PII in logs | M |
| HP-21 | **Reminder sweep** | Cron sweep (pg advisory lock, `SKIP LOCKED`): entitlements expiring in 72h/24h/1h → enqueue `notify` outbox events (worker already handles them, `worker.go:466`); dedupe per entitlement+threshold+channel; transactional messages exempt from `consent_marketing`, marketing messages honor it | Flag `expiry_reminders` | Unit: thresholds/dedupe/quiet hours; e2e: expiring voucher gets 1 WhatsApp + 1 SMS, not 5; NDPR note in docs | M |
| HP-22 | **Customer wallet** | Migration: `customers.balance_kobo`, `customer_wallet_txns` (ledger, kobo, idempotency keys); top-up via Paystack/Monnify (reuse existing flows); ledger entries on every mutation; refund path | Flag `customer_wallet` | Unit: concurrent top-up/deduct under row lock; ledger = balance invariant test; webhook idempotency replay test | L |
| HP-23 | **Auto-renewal from wallet** | Cron: due-for-renew entitlements (opt-in per customer) → deduct wallet → reuse provision/renew path; failure → notify + grace per existing grace policy; never negative | Flag `wallet_auto_renew` | Unit: renew on exact balance, insufficient balance → grace + notify; e2e on lab org; alert on renewal failures | M |
| HP-24 | **OPay PSP live** | `internal/gateway` registry: OPay client (HMAC webhook verify, idempotency), BYOK keys per org, walled-garden hosts already present | Org-level enablement | Contract + webhook replay tests; sandbox e2e purchase | M |
| HP-25 | **Add-ons / mid-session top-up** | Portal "Buy more data/speed" on active session → new mini-entitlement → CoA `upgrade` (action exists) merges `Session-Timeout`/rate/`Mikrotik-Total-Limit` | Flag `session_addons` | Unit: radreply merge math; e2e: top-up raises cap without re-login | M |

**Phase D exit:** reminder → renewal loop closes without human touch; wallet invariant tests green in CI.

### Phase E — Growth & parity (weeks 12+, cut lines allowed)

HP-26 bundle (each independently shippable, priority order): revenue dashboards + CSV export (extend `internal/reports`); router config **drift audit** (hub-agent reads state → diff vs `desired_network_config` → per-router report + badge); OTP/SMS login for customer self-service (reuses `restore` tokens); PDF invoices/VAT (FIRS-ready fields); agent commissions (percent scheme → ledger on voucher-sale outbox event); portal i18n (en first, ha/yo/ig placeholders); splash ad slots; VTU resale API; happy-hour/time-of-day packages.

## 5. Traceability (audit → plan)

| Audit item | HP | Audit item | HP |
|---|---|---|---|
| F1 cert (§3) | HP-00/01 | F-B, F-C, F-D roaming (§5.7) | HP-06/10/14 |
| F2 input drop | HP-02/05 | F10 anti-sharing (§3) | HP-11 |
| F3 forward block | HP-03/05 | §7.3 N-user profiles | HP-15 |
| F4 vpn_only | HP-07 | §8.2/8.5 MAB + device v1/v2 | HP-16–19 |
| F5 ports, F6 IPv6, L1 | HP-08 | §8.3 POS VLAN | HP-19 |
| F7 telemetry | HP-09 | §9.2-1/2 notifications, wallet, auto-renew | HP-20–23 |
| F8 artifacts | HP-12 | §9.2-5 OPay | HP-24 |
| F9 guard/backup | HP-04 | §9.2-12 add-ons | HP-25 |
| L2–L5 hardening batch | HP-13 | §9.2-4/8/9/10/11/16/17 + P3 | HP-26 |

## 6. Feature flags (org-scoped unless noted)

| Flag | Default | Purpose | Removal |
|---|---|---|---|
| `fetch_validate_certs` | on after HP-00 | HP-01 kill-switch | Phase B end |
| `hardening_extras` | off → on | HP-13 router hardening extras | GA +1 release |
| `session_handoff` | off | HP-10 CoA handoff | GA +1 release |
| `device_mab` / `device_onboarding` / `device_pairing` / `pos_vlan` | off | Phase C | keep (product) |
| `expiry_reminders` / `live_comms` | off | Phase D | keep |
| `customer_wallet` / `wallet_auto_renew` / `session_addons` | off | Phase D | keep |
| `telemetry_https`, `tier_profiles`, `artifact_encryption` | on after validation | low-risk switches | +1 release |

## 7. Definition of Done (per item)

Golden/unit tests updated and green; migration with `.down.sql` and expand-contract note; feature-flagged with lab-org canary ≥48h soak; apply-report/alerts observed clean on lab router (router-touching items); structured logs + counters; audit doc section updated (`Closed by HP-xx`); no secrets in logs or script comments; security-review pass for Phases A/C items.

## 8. Test strategy highlights

- **Golden RSC suite** (`rsc_test.go`): every bootstrap change updates goldens + new ordering/brace assertions; two-profile snapshots (full/vpn_only).
- **FreeRADIUS integration** (docker compose): `simul_count_query` behavior matrix (same MAC, different MAC, stale ghost, N-user tiers); `patch-sql-queries.test.sh` in CI.
- **Roaming chaos test** (lab rig): dual-SSID APs, phone roam, verify resume + CoA handoff + no lockout (HP-06/10/14 combined).
- **Wallet invariants**: ledger-sum = balance under concurrent load; webhook replay idempotency.
- **Comms**: provider contract tests + dedupe tests; kill-switch tested.
- **Fleet push**: hardening pack idempotent (re-push clean), apply-report failures alert.

## 9. Rollout & canary

Lab org/router → 2 pilot orgs → GA, minimum 48h soak per ring for router-touching changes; hardening pack pushes are per-org with operator-visible apply reports and a documented OOB-console escape hatch; comms volume ramps (10% → 100% of orgs) with bounce/complaint monitoring; zero-touch URL serves the *versioned* script so any rollback is a version pin.

## 10. Risk register

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Cert issuance/renewal breaks bootstrap downloads | M | High | HP-00 monitoring + manual-download fallback + flag rollback |
| Hardening pack locks operators out | L | High | Lab-first, append-only rules (accepts precede drops), OOB console documented, apply-report gate |
| `simul_count_query` relax widens credential sharing | M | Med | 90s window + `Simultaneous-Use` still enforced; monitor concurrent-session metric |
| CoA handoff disconnects wrong session | L | Med | Target by acct-session-id + username; audit log; flag |
| Device MAC spoofing abuse | M | Med | Per-NAS binding, per-device rate caps, Simultaneous-Use 1, revocation, admin approval UI |
| WhatsApp template approval delay | M | Med | File week 8; SMS fallback from day one |
| Wallet ledger drift | L | High | Invariant tests in CI, reconciliation sweep, kobo-int only |
| Auto-renew double-charge/renew | L | High | Idempotency keys + advisory locks + unique (entitlement, cycle) constraint |

## 11. Milestones

| Week | Milestone |
|---|---|
| 1–2 | Phase A done: certs live, firewall fixes on bootstrap + fleet pack canary |
| 3–5 | Phase B done: roaming failure eliminated end-to-end on lab rig; P1 audit items closed |
| 6–8 | Phase C v1 done: first POS registered and billing as a device plan |
| 8–11 | Phase D: reminders live, wallet + auto-renew GA on pilot orgs |
| 12+ | Phase E per cut lines; audit doc retired to "all findings closed" |

## 12. Related documents

- Source audit: [`docs/audits/2026-09-26-routeros-hotspot-best-practices.md`](../audits/2026-09-26-routeros-hotspot-best-practices.md)
- Original plan: [`docs/implementation/2026-08-03-syntropy-implementation-plan.md`](2026-08-03-syntropy-implementation-plan.md)
- ADRs: 0004 (hybrid AAA), 0005 (kobo outbox), 0006 (entitlement identity), 0010 (emergency bypass)

## Document history

| Version | Date | Author | Change |
|---|---|---|---|
| 1.0.0 | 2026-09-27 | — | Initial plan from the 2026-09-26 audit |
