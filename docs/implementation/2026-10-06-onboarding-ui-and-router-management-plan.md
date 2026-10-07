# Implementation Plan — Onboarding UI redesign & router management console

| Field | Value |
| :--- | :--- |
| **Document type** | Implementation Plan (UI track) |
| **Source** | [`2026-10-06-bootstrap-artifact-audit…`](../audits/2026-10-06-bootstrap-artifact-audit-and-onboarding-redesign.md) (SYN-xx) · [`2026-10-06-router-onboarding-enrollment-plan.md`](2026-10-06-router-onboarding-enrollment-plan.md) (EN-xx — this doc extends EN-25…EN-30) · code sweep of `apps/web` |
| **Product** | Syntropy |
| **Date** | 2026-10-06 |
| **Implementation status** | Proposed |
| **Work item prefix** | `UI-` (does not collide with `RB-`, `EN-`) |
| **Baselines honored** | EN-plan §3 delivery rules · RB-plan §2 rules 2.1/2.2/2.7 · MikroTik *Securing your router* (management-plane posture) · Nielsen heuristics / NN-g onboarding patterns · WAI-ARIA APG for dialogs & disclosure |

---

## 1. Scope & goals

**Track 1 — Onboarding journey.** Today the flow is fragmented across four disconnected surfaces: `get-started` (org signup) → sites page → `create-site-sheet` → `create-router-sheet/dialog` → `router-bootstrap-dialog` (hand-rolled 3-step wizard). The .rsc footer's "AFTER IMPORT" instructions (attach LAN/WLAN, AP checklist, confirm handshake) live only inside a generated script file. Goal: one stateful, recoverable journey where the operator always knows what stage the site is in, what to do next, and what to do when it fails — with field instructions that tell the truth about ports (SYN-08).

**Track 2 — Router management console.** A router detail page already exists (`/admin/routers/[id]`, Overview/Details/Network/Management tabs) with script/apply endpoints (`hardening-rsc?apply=true`, `reboot-rsc`, `tether-enable-rsc`, `metrics-enable-rsc`), the network-config job + report pattern, sessions with CoA kick (`POST /v1/sessions/{entitlementId}/kick`), and an org audit page. Goal: formalize the safety model around those capabilities — consistent confirmation primitives, online/stale gating, honest partial-failure surfacing, destructive-action patterns, freshness indicators, RBAC — instead of accreting more one-off buttons.

**Non-goals:** native mobile onboarding (`apps/pulse` is the customer app); fleet-wide firmware upgrade *orchestration* (UI shows posture only — backend policy is a separate ADR per RB-plan N5); replacing `authFetch`/`useState` conventions with react-query; public portal changes.

## 2. What exists and gets reused (anchor map)

| Capability | Anchor | Reuse in |
| :--- | :--- | :--- |
| Stepper UI (hand-rolled) | `router-bootstrap-dialog.tsx:487-546` | UI-01 extracts to shared component |
| Status polling (5 s) | `router-bootstrap-dialog.tsx:127-172` | UI-02/05, UI-12 |
| `RouterStatusBadge` + `formatHandshake` | `router-status-badge.tsx` | UI-12 header |
| Apply-over-tunnel with report lines | `POST network-config` → `job.result_report` (`management-panel` / network step toast) | UI-11 generalizes |
| Script endpoints with `?apply=true` | `hardening-rsc`, `reboot-rsc`, `tether-enable-rsc`, `metrics-enable-rsc` (`main.go:462-471`) | UI-10/11 classification |
| Sessions + CoA kick | `POST /v1/sessions/{id}/kick` (`main.go:484`), `/admin/sessions` page | UI-14 |
| Org audit log | `GET /v1/orgs/me/audit-logs`, `/admin/audit` page | UI-11 (router-scoped filter) |
| Telemetry columns (`os_version`, `board_name`, `firmware`, cpu/mem/disk) | `routers` migration 000038, `applyTelemetry` `service.go:770-821` | UI-12, UI-15 |
| Expiring download URL (unused by dialog!) | `RouterBootstrap.download_url` (`api.ts:307`), `FetchBootstrapRSC` | UI-04 |
| Role/platform gating patterns | `use-admin-session` claims, sidebar `plat` gate | UI-16 |

## 3. Design principles (best practices applied)

1. **The journey is a state, not a wizard.** Onboarding progress persists per site (readiness checklist, UI-02); an operator can leave and return mid-install. Wizards are for data entry, state is for provisioning.
2. **Failure is a first-class state.** Every failure state carries a machine-readable reason (EN-14/EN-16 taxonomy), one primary next action, and a runbook link. No dead-end error text (mirrors SYN-01's lesson at the UX layer).
3. **Field truth.** Instructions rendered in the UI must be generated from the same parameters as the script (bridge ports, mgmt port, SSID) — never static copy that can contradict the artifact (SYN-08's UX twin).
4. **Secrets are shown once, watermarked, and downloadable.** Reveal-once modals (EN-28), expiry countdowns, "superseded — do not import" banners; prefer download over on-screen secrets for anything installers may screenshot.
5. **Read-only by default; writes are two-phase.** Class-B and above actions show *what will change* before applying, then surface the per-op apply report afterwards. Never a bare button that silently pushes config.
6. **Lockout-safe gating.** Actions that can cut management (Class D) are offered only when the router is Online over the tunnel (status + fresh telemetry), match RB-plan 2.2 ordering, and always leave the OOB path documented in the same view.
7. **Honest partial failure.** Apply reports (`result_report` lines) are shown verbatim, including failures; a "success" toast never hides a failed op (pattern already correct in the network step — generalize it).
8. **Destructive actions are typed, explained, and audited.** Impact statement + type-the-name confirmation + cooldown for delete/rotate/reset; every action lands in the audit trail and is visible in-product.
9. **Data freshness is always visible.** Any view of device state shows its age; stale data is labeled, never silently presented as current.
10. **Consistency over novelty.** One stepper, one confirm dialog, one report surface, one badge family — extracted once (UI-01) and reused; no per-page hand-rolled variants (the current `confirm()` browser dialogs get replaced).
11. **Accessible by default.** Focus traps in dialogs, `aria-live` for async status, visible focus rings, reduced-motion respect, contrast-checked badges.

---

## Track 1 — Onboarding journey redesign

### UI-01 — Shared onboarding primitives · High · M

Extract from `router-bootstrap-dialog.tsx`: `<Stepper steps={[…]} current={} />` (replacing the inline block at `:487-546`), `<ConfirmDialog>` (impact-statement confirm replacing all `window.confirm` uses, incl. `:812-831` Rotate Keys), `<ApplyReportList lines={} />` (the result_report toast content as a reusable panel), `<ExpiryCountdown />` (for tokens/URLs). Home: `src/components/admin/onboarding/`.

**Acceptance.** Bootstrap dialog refactored onto the primitives with zero behavior change; each primitive has a fixture story in a `*.fixtures.tsx` used by manual review; `tsc`/lint green.

### UI-02 — Site readiness model + checklist · High · L

A per-site onboarding checklist derived from state that already exists client-side (v1 — no new endpoint): router created (`GET /v1/routers` filtered by site) → seed imported (bootstrap artifact exists via EN-18 endpoint) → tunnel Online (`status` handshake) → hardened (`hardening_pushed_at`/EN-17 stage) → network applied (`setup_state`/`last_apply_report`) → hotspot sellable (site has ≥1 active package) → first voucher sold (vouchers query). Each step: done/pending/failed state, timestamp, **next-action CTA** (deep-link: open bootstrap dialog, open network panel, create package), and owner hint (you vs installer vs device). Rendered on the site's routers view and as a compact ring/badge on site cards. Server composite endpoint (`GET /v1/sites/{id}/readiness`) deferred to a small EN-plan addendum if the client-side fan-out proves chatty — decision point recorded, not assumed.

**Acceptance.** Checklist states derive correctly from fixtures covering: brand-new site, stuck-at-seed, online-not-hardened, hardened-no-network, fully live; CTA on each pending step navigates to the owning surface.

### UI-03 — One "Add site" flow · High · M

Chain `create-site-sheet` → `create-router-sheet` → bootstrap dialog into a single guided flow with the UI-01 stepper (today: three separate sheets with no carry-through; `get-started` can already pre-create the first site — honor `first_site_name` so step 1 is pre-filled). Entry points: sites empty state, "Add site" button, get-started completion redirect.

**Acceptance.** One flow from empty org to a downloaded seed file in ≤ 4 steps; back-navigation preserves entered data; org-with-first-site lands directly at that site's checklist (UI-02).

### UI-04 — Install kit page (printable) · High · M

`/admin/routers/[id]/install-kit`: a printable, generated-from-params page — zero-touch import command (copy), seed `.rsc` via the **expiring download URL** (the dialog currently bypasses `download_url`; the kit uses it with the expiry + download-count limits that `FetchBootstrapRSC` already enforces), wiring section generated from the same params as the footer fix (EN-04): which port is WAN, which is OOB mgmt, which ports are hotspot bridge (or "none configured — attach manually"), SSID/reg-domain, AP checklist (AP/bridge mode, DHCP off, captive portal off on the AP), OOB fallback instructions (192.168.88.1), and the debug commands from the .rsc footer. Print stylesheet (A4, no interactive chrome); QR code deferred (EN-30 note stands).

**Acceptance.** Kit content matches the golden render's ports/SSID for the same router (single-source test: fixture params → compare kit strings vs rendered script comments); prints clean at A4; download link respects revocation (superseded banner per EN-26).

### UI-05 — Failure recovery UX · High · M

Map EN-14 enroll error codes and EN-16 stage beacons to recovery cards: `TOKEN_EXPIRED/CONSUMED` → Reissue (EN-25); `ROUTER_MISMATCH` → regenerate artifact; `seed_timeout` (stuck sweeper, EN-17) → "check WAN/cabling" checklist + runbook anchor; hardening pending → "waiting for first handshake" explainer. Stuck detection client-side: stage unchanged + `telemetry_at` older than 10 min ⇒ amber "stalled" chip with the checklist. Every card: reason, one primary action, runbook link (`docs/ops/router-debug-runbook.md` anchors).

**Acceptance.** Each error code has a card fixture; no failure path renders without a primary action; runbook anchors exist for each linked section (add them to the runbook as part of this item).

### UI-06 — First-run & handoff · Medium · S

Sites empty state → UI-03 flow. Post-hardening handoff panel on the checklist: "Site is live — sell your first voucher" linking to `/admin/vouchers` with the site preselected. Get-started completion redirects into admin at the created site (currently lands generically).

**Acceptance.** Empty-org walkthrough completes to a downloaded seed file; post-hardening panel appears exactly once per site (dismissable, state in localStorage).

---

## Track 2 — Router management console

### UI-10 — Action safety framework · High · M

Formalize the safety classes and wire every router action to them:

| Class | Examples (today) | UX contract |
| :--- | :--- | :--- |
| A — read | status, interfaces, telemetry, devices | instant, no confirm; freshness label (UI-12) |
| B — config, recoverable | network-config apply, Wi-Fi/radio changes, tether toggle | plan preview → ConfirmDialog → job → ApplyReportList; retry-safe |
| C — impactful | reboot (`reboot-rsc`), hardening re-push, metrics enable, CoA kick | ConfirmDialog with impact statement ("users lose internet"); result surfaced |
| D — dangerous/lockout-adjacent | key rotation, router delete, admin-posture changes | typed confirmation (type router name), Online-over-tunnel gate, OOB reminder inline, audit-visible |

Gating rule: Class C/D enabled only when `status=online` **and** telemetry fresh (< 10 min); otherwise disabled with tooltip "router not reachable — use the install kit / OOB". Class D additionally requires a fresh handshake (not just `Live`), matching RB-plan 2.2.

**Acceptance.** Matrix test fixture: every management-panel action mapped to a class; gating logic in `src/lib/router-actions.ts` **with node:test coverage** (pure functions); zero remaining `window.confirm` in the admin tree.

### UI-11 — Two-phase applies everywhere · High · M

Generalize the network-config job pattern to the `?apply=true` script endpoints: apply shows *what will be pushed* (op summary from the endpoint's script header or a small ops-summary response — small backend addition, see dependencies), runs as a job with the per-op report rendered in `ApplyReportList`, and lands in the audit trail. Offer **download fallback** explicitly when the router is offline ("apply over tunnel unavailable — download script for OOB install"), reusing UI-04 delivery.

**Acceptance.** Hardening re-push and reboot both show preview → report; offline router degrades to download mode with correct copy; audit rows exist for every apply (server already writes them — assert and filter router-scoped, see dependencies).

### UI-12 — Router detail: state you can trust · Medium · M

Overview tab upgraded: status header with `RouterStatusBadge` + last-handshake + **freshness chip** (`telemetry_at` age; > 10 min ⇒ "stale", > 1 h ⇒ "offline?"), telemetry sparklines (recharts, already a dependency) for cpu/mem/disk from existing columns, firmware/board/version line (migration-000038 columns), provisioning timeline (EN-27 `ProvisionStageBadge`), and the EN-21 drift banner when `config_version` ≠ last applied.

**Acceptance.** Freshness chip states fixture-tested; sparklines handle empty telemetry gracefully; no polling regression (existing 5 s loop reused, paused when tab hidden).

### UI-13 — Destructive ops done right · Medium · S

`DeleteRouter` (exists, `main.go:459`): preflight display (site will have no router; sessions/vouchers unaffected — state facts), typed confirmation, cooldown, audit link. Key rotation: online routers route to the EN-22 tunnel-rotation flow (no re-bootstrap); offline routers keep the re-bootstrap path with the supersession banner. Admin-posture changes (when EN-20 exposes them): Class D contract, OOB reminder.

**Acceptance.** Delete preflight renders real counts (sessions/packages referencing the router where the API exposes them; otherwise state the general impact); rotation picks the correct path from status.

### UI-14 — Sessions & kick in context · Medium · S

Router-scoped session list on the detail page (existing `/v1/sessions` filtered client-side, or a `routerId` query param if present — check during implementation; add if trivial server-side). Kick uses the Class-C ConfirmDialog with per-user impact ("this device loses internet now; they can re-pay via the portal").

**Acceptance.** Kick from router context works; kick from `/admin/sessions` unchanged; both audited.

### UI-15 — Firmware posture (N5, UI portion) · Low · S

Version chip on Overview (`os_version`/`board_name`/`firmware` columns already stored) + a policy note linking to the runbook. *Upgrade orchestration stays out of scope* — this item only makes version visible and stale-firmware findable (filter "routers on ROS < 7.x" is impossible post-gate, so the useful filter is "firmware behind current-routerboard"). Backend inventory/upgrade policy tracked as its own ADR (RB-plan N5).

**Acceptance.** Version line renders from telemetry fields incl. "unknown" state; no upgrade buttons shipped.

### UI-16 — RBAC & gating consistency · Medium · S

Server-side authz is authoritative (`auth.CanWriteOrg`, platform claim); the UI layers consistent affordances: write actions disabled (not hidden) for read-only roles with a tooltip naming the required role; Class D additionally gated on platform/owner claim where the server already requires it; the sidebar `plat` pattern extended to any platform-only panel.

**Acceptance.** Role matrix fixture: org-viewer / org-writer / platform × Class A–D shows the intended enabled/disabled state; no action is client-side-gated only (each asserts a server authz path exists).

## Backend dependencies (small, sequenced into EN milestones)

| Dependency | Building block | Needed by | Sizing |
| :--- | :--- | :--- | :--- |
| Ops-summary on script endpoints (op list for preview) | `ConfigOp` packs already typed (`rosops.go`) | UI-11 | S |
| `POST /v1/routers/{id}/reboot` as a job (wraps `RebootOps` + report) | `RebootOps` exist (`rosops.go:139`); job pattern exists (network-config) | UI-10/11 | S |
| Router-scoped audit query (`GET /v1/routers/{id}/audit-logs`, filter on existing audit rows) | audit writer already emits `router.*` events | UI-11/13 | S |
| Optional `GET /v1/sites/{id}/readiness` composite | existing endpoints (see UI-02 decision point) | UI-02 v2 | M |
| EN-14/16/17/18/21/22/25/26/27 | already planned in the EN document | UI-05/12/13/26 | — |

## Milestones

| Milestone | Items | Aligns with | Exit criteria |
| :--- | :--- | :--- | :--- |
| **UM1 — journey** | UI-01, UI-03, UI-04, UI-06 + EN-25/26 | EN-M1 (seed flow lands) | Empty org → printed install kit → CHR online, one flow, zero contradictions between kit and script |
| **UM2 — recovery & stages** | UI-02, UI-05 + EN-27 | EN-M1/M2 | Every failure fixture has a recovery card; checklist reflects stages live |
| **UM3 — management safety** | UI-10, UI-11, UI-12, UI-13 | EN-M2 (hardening closure) | Action matrix enforced; two-phase applies for B/C/D; delete/rotate reclassified |
| **UM4 — polish** | UI-14, UI-15, UI-16 | EN-M3 | Sessions-in-context, firmware posture, RBAC matrix, a11y pass |

## Test & acceptance approach

- **Logic in `src/lib` with node:test** (house pattern): `router-actions.ts` (classes/gating), `provisioning.ts` stages (EN-25), readiness derivation, freshness math (clock-injectable).
- **Fixture-driven component states**: every dialog/badge/card has a states fixture exercised in review; CI gates stay `tsc --noEmit` + lint + existing node tests.
- **a11y pass per milestone**: focus trap, `aria-live` on countdowns/reports, contrast on badges, reduced-motion — manual checklist recorded in the PR.
- **Single-source truth tests**: install-kit strings derive from the same fixture params as golden `.rsc` renders (catches the SYN-08 class of doc drift *in CI*).
- **Manual device pairing** (with the EN device-check matrix): each device check that changes UI-visible state (online → hardened, failure codes) is exercised on CHR so the fixtures match reality.

## Risks

- **Client-side readiness fan-out chatty** (UI-02 v1) → acceptable at current scale; composite endpoint is the recorded escalation path.
- **`?apply=true` endpoints lack job semantics** → UI-11 adds the reboot job endpoint; for the rest, preview + report-only wrapper is acceptable interim (typed ops already produce per-op results hub-side).
- **Stale-status false gates** (action disabled because telemetry lagged) → freshness thresholds conservative (10 min), manual refresh always available, gating logic unit-tested with injected clocks.
- **Scope creep toward a fleet-upgrade product** → UI-15 deliberately read-only; policy ADR is the gate for anything more.

## Traceability

| Source | Items |
| :--- | :--- |
| SYN-08 field-truth (UX twin) | UI-04 + single-source tests |
| SYN-01/03 dead-end/supersession (UX) | UI-04 download semantics, UI-05 recovery cards, EN-26 banner |
| SYN-14 fail-visible principle | UI-05, UI-11 |
| RB-plan 2.2 lockout ordering | UI-10 Class D gating |
| RB-plan 2.7 canary | UI-11 reports surfaced per wave |
| RB-plan N5 firmware policy gap | UI-15 (posture only) + dependency ADR |
| EN-14/16/17 error taxonomy | UI-05, UI-12 |
| EN-18 artifact lifecycle | UI-04, UI-13 |

**Status:** Proposed — UI-01 is the unblocker for everything else in Track 1; the backend dependency table should be folded into the EN-plan milestone review before UM1 starts.
