# Onboarding UX Redesign — Router Enrollment Workflow

| Field | Value |
| :--- | :--- |
| **Document type** | UX Redesign (full journey spec, implementation-ready) |
| **Product** | Syntropy Admin (`apps/web`) |
| **Date** | 2026-10-06 |
| **Status** | Approved design — ready for phased implementation |
| **Scope** | Tenant onboarding: empty admin → first site → first router installed & enrolled → first config applied → handoff. Plus return-visit recovery surfaces. |
| **Out of scope** | Org signup + workspace provision watcher (`get-started`, `/onboarding/provisioning` — audited, kept as-is) · customer portal (`/p/*`) · Pulse app |
| **Related** | [Onboarding enrollment plan](../implementation/2026-10-06-router-onboarding-enrollment-plan.md) (EN-xx, backend) · [UI plan](../implementation/2026-10-06-onboarding-ui-and-router-management-plan.md) (UI-xx) · [Bootstrap audit](../audits/2026-10-06-bootstrap-artifact-audit-and-onboarding-redesign.md) (SYN-xx) · `router-debug-runbook.md` |
| **Supersedes** | The dialog-as-afterthought flow (register → grid → find card → open "Router Setup") and the keyed-bootstrap copy throughout it |

---

## 1. Why a redesign (findings from reading the flow end to end)

The current journey was built around the **keyed bootstrap** (secrets embedded in a script) and **modal wizard** (a 1,400-line dialog hanging off a fleet card). The enrollment workflow (EN-15) changed the physics — the router enrolls *itself* with a single-use token, and the operator's real job is: paste one command, plug cables per a port map, watch stages. Five structural misfits:

| # | Finding | Consequence today |
| :--- | :--- | :--- |
| F1 | **Journey breaks cold** after "REGISTER ROUTER" — the sheet closes, the operator must spot a new card in a grid and open "Router Setup" themselves | Every install starts with a scavenger hunt; Zeigarnik momentum is lost at the exact moment it should carry forward |
| F2 | **The install surface is a modal crammed into a card footer** — two dense columns, profile cards, accordion help, tabs, all inside a 94vh dialog | No room for the port map, the stage rail, or calm copy; the highest-stakes screen has the worst layout |
| F3 | **Backend truth discarded** — `warnings`/`checklist` were never rendered; the port map lived only inside the script footer | The operator learns wiring from a file they may only download, or not at all (the SYN-08 field-mistake class) |
| F4 | **One mode-blind copy deck** — seed (no secrets) and keyed (secrets!) shared the same text, same "Rotate Keys"+`confirm()` | Operators treat seed files as passwords (over-caution → hesitation) or keyed files as safe (under-caution → leak) |
| F5 | **Status is a status, not a journey** — "Waiting for WireGuard Handshake…" is the only state; seed/enroll/hardened stages existed backend-side and were invisible; failure modes had no recovery paths | A stuck site means a drive-back with no guidance; "failed" looks identical to "slow" |

**Design thesis:** onboarding is not a dialog you open; it is a **guided install flow with a live stage rail** that starts the moment you name the router and doesn't end until the checklist says the site is sellable. Return visits hit a **readiness panel**, not the wizard.

---

## 2. Journey map (before → after)

```
BEFORE                                        AFTER
─────                                         ─────
Admin (bare grid)                      ┌─►  B1  Start-here panel (empty admin)
  └─ Add Site (sheet)                  │
  └─ Register Router (sheet)           └─►  B2  Add Site (sheet, kept)
        └─ closes ✗ cold stop                └─►  B3  Add Router wizard (full-screen flow)
              └─ find card in grid                 ├─ Step 1  Identity      (form)
              └─ open "Router Setup" dialog        ├─ Step 2  Install ★     (port map +
              └─ Details → Provisioning →          │          command + token + stage rail)
                 Network (3-step modal)            └─ Step 3  Finish        (readiness +
                                                      config apply + handoff)
RETURN VISITS                                 Site card readiness strip (B4)
STUCK / FAILED                                Recovery drawer (B5)
```

Starred step is the hero screen — it gets the most design space below.

**Flow rules (best practices applied throughout):**

| Rule | Source |
| :--- | :--- |
| One primary action per screen; secondary actions visually subordinate | Fitts's law · NN/g minimalism |
| Show system status continuously; never more than ~1s of blind waiting | NN/g #1 visibility of status · Doherty threshold |
| Progressive disclosure: advanced/legacy options behind an explicit door | NN/g; derived from UI-01 |
| Errors state what happened, why, and the **one** next action (never dead ends) | NN/g #9 · SYN-01 lesson at UX layer |
| Copy is mode-honest: seed = "no secrets in the file", keyed = "treat as password" | F4 fix; security-copy principle |
| Progress is visible and persists across sessions (Zeigarnik/goal-gradient) | Readiness panel is stateful, not wizard state |
| Field truth comes from the backend, never static text | UI-04; single-source with script footer |
| Every interactive target ≥ 24px, focus visible, live regions announce async changes | WCAG 2.2 AA |

---

## 3. Screen specifications

Legend for all wireframes:

```
┌─ box ─┐   ┆░░┆ = muted/disabled   ( ) button   [T] tab   ○→● progress
```

---

### B1 — Admin first-run: "Start here"

**Purpose.** Replace the bare "No sites yet" card with a guided start that frames the whole journey in one glance (what you'll do, how long it takes, what you need). Jakob's law: this screen looks like every modern setup wizard, so it needs no explanation.

**States:** `first-run` (0 sites) · `returning` (≥1 site → this screen never shows; the sites list renders).

```
┌───────────────────────────────────────────────────────────────────────────┐
│  Sites & routers                                                          │
│                                                                           │
│   ┌───────────────────────────────────────────────────────────────────┐  │
│   │            ◆  Welcome to Syntropy                                 │  │
│   │                                                                   │  │
│   │   Get your first hotspot selling in three steps.                  │  │
│   │   Budget ~20 minutes and physical access to the router.           │  │
│   │                                                                   │  │
│   │   ① Create a site          Where the router lives                 │  │
│   │   ② Install a router       Paste one command, plug per the map    │  │
│   │   ③ Open for business      Packages + first voucher               │  │
│   │                                                                   │  │
│   │   What you need:  a RouterOS 7 MikroTik · internet on its WAN ·   │  │
│   │                   a laptop for out-of-band access                 │  │
│   │                                                                   │  │
│   │   (  Start: create your first site  )      ★ primary, alone       │  │
│   │                                                                   │  │
│   │   Already have sites from another org? Import later —             │  │
│   │   everything here works per-router.                               │  │
│   └───────────────────────────────────────────────────────────────────┘  │
└───────────────────────────────────────────────────────────────────────────┘
```

**Best practices applied.** Mental model up front (anticipate the "what is this?" question); effort+prerequisites stated before commitment (expectation management, NN/g wizard guidelines); single CTA; numbered preview = goal-gradient (progress motivates completion); no secondary escape hatch competing with the CTA.

---

### B2 — Add Site (sheet, redesigned copy)

**Purpose.** Unchanged data model (name, timezone). The redesign is copy + continuation: the submit button says what happens next.

```
┌─ Sheet (right) ──────────────────────────┐
│  CREATE SITE                             │
│  A site is a physical location —         │
│  one venue, one set of routers.          │
│                                          │
│  SITE NAME *                             │
│  ┌──────────────────────────────────┐    │
│  │ e.g. Ikeja Computer Village      │    │
│  └──────────────────────────────────┘    │
│                                          │
│  TIMEZONE                                │
│  ┌──────────────────────────────────┐    │
│  │ Africa/Lagos            ▾        │    │
│  └──────────────────────────────────┘    │
│                                          │
│  ( Disclose )      ( Create site →  ) ★  │
│                                          │
│  Next: you'll add the router and get     │
│  an install kit for it.                  │
└──────────────────────────────────────────┘
```

**Best practices.** Inline "next" preview kills the post-submit "now what?" (continuation transparency); single-column labeled-above form (NN/g form guidelines); primary action on the bottom-right of reading order, labeled by outcome not verb ("Create site →", not "Submit").

---

### B3 — Add Router wizard (the core redesign)

Replaces: `CreateRouterSheet` (data entry half) + `RouterBootstrapDialog` (install half) as separate afterthoughts. One full-screen route (`/admin/sites/[siteId]/routers/new`), three steps, live state underneath. Entry points: first-run panel (B1), per-site "Add router", "Register first router". **The wizard is resumable**: leaving mid-install and returning to the site shows the readiness panel (B4), not a restart.

**Shell (all steps):**

```
┌───────────────────────────────────────────────────────────────────────────┐
│  ← Sites / Ikeja CV / Gate Router                       Save & exit       │
├───────────────────────────────────────────────────────────────────────────┤
│   ●─ ─ ─ ─ ─○─ ─ ─ ─ ─○        Step 2 of 3 · Install                      │
│   1 Identity    2 Install     3 Finish                                    │
├───────────────────────────────────────────────────────────────────────────┤
│                                                                           │
│                        ( step body — see below )                          │
│                                                                           │
├───────────────────────────────────────────────────────────────────────────┤
│   ( Back )                                        ( primary action →  )   │
└───────────────────────────────────────────────────────────────────────────┘
```

Stepper is display + click-back only (no click-forward past gates — error prevention); "Save & exit" is honest: it saves what's saved and leaves the install resumable. Progress dots communicate 3 steps total (goal-gradient, sets expectations).

---

#### B3 · Step 1 — Identity

Purpose: the four decisions that shape the artifact. Everything else is defaulted; advanced fields are progressive-disclosed.

```
┌─────────────────────────── Step 1 · Identity ────────────────────────────┐
│                                                                          │
│   ROUTER NAME *                          PORTAL SLUG *                   │
│   ┌───────────────────────────┐          ┌───────────────────────────┐    │
│   │ Gate Router               │  ──────► │ gate-router               │    │
│   └───────────────────────────┘  auto    └───────────────────────────┘    │
│   Admin-only fleet label                 Public URL /p/gate-router       │
│   (RADIUS identity is syn-<id>,          · GLOBALLY UNIQUE across all    │
│    generated — see field note ①)         · orgs — inline conflict check  │
│                                                                          │
│   HOTSPOT LOGIN DOMAIN *                 WAN UPLINK *                    │
│   ┌──────────────────────────────────┐   ┌───────────────────────────┐    │
│   │ gate-router.wifi                 │   │ ether1                 ▾  │    │
│   └──────────────────────────────────┘   └───────────────────────────┘    │
│   Redirects phones to the portal         The port your internet comes in │
│                                                                          │
│   ▸ Advanced (AAA mode, hotspot login URL, management port)              │
│     ┆░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░┆   │
│     ┆ AAA ENFORCEMENT      RADIUS (FreeRADIUS SQL)            ▾          ┆   │
│     ┆ MANAGEMENT PORT      Auto (first free ether port)       ▾          ┆   │
│     ┆   Reserves one port for out-of-band access (192.168.88.1).         ┆   │
│                                                                          │
│   ⓘ Inline validation on blur; slug auto-derives from name until edited. │
│                                                                          │
│                                    ( Continue to install →  )  ★ primary │
└──────────────────────────────────────────────────────────────────────────┘
```

**Best practices.** Single-column two-field groups (scan path top-to-bottom); auto-derived slug with edit-stop (recognition over recall — never make users retype what the system can infer); "Advanced" collapsed by default (progressive disclosure); every constraint shown *where* it's entered (inline validation on blur, never on keystroke); the WAN label speaks the operator's language ("The port your internet comes in"), not RouterOS's.

**Field notes — exact production mapping (verified against `fleet/service.go` `CreateRouter`, migration 000001, and the rendered script):**

1. **Router name** → `routers.name`. Admin-only label (fleet cards, site grid). It **never reaches RADIUS** — the RADIUS-side identity is `nas_identifier`, generated server-side as `syn-` + first 12 hex of the router UUID (`CreateRouter`: `fmt.Sprintf("syn-%s", id.String()[:12])`; production example `syn-393c6813732`). The wizard must not imply otherwise, and a "copy NAS identifier" affordance belongs in the Finish step (FreeRADIUS `nas.shortname` must match it).
2. **Portal slug** → `routers.portal_slug`, `UNIQUE` **across all orgs** (`routers_portal_slug_unique`) with format CHECK `^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$`. Drives the public surfaces: `https://syntropy.com.ng/p/<slug>` (portal base `SYNTROPY_PUBLIC_PORTAL_BASE`), `/portal/<slug>/packages`, `/captive/<slug>`. Because uniqueness is global, Step 1 must check availability inline (debounced 409 probe) instead of surfacing the conflict only on submit — the current sheet shows it as a generic form error at the very end.
3. **Hotspot login domain** → `routers.hotspot_dns_name` → script `dns-name=` on the hotspot profile **plus** a static A record `<dns> → 10.10.0.1` in `/ip dns static`. It is an **on-site-only name**: it resolves through the router's own resolver, never public DNS. The current dialog already defaults it to `<portal-slug>.wifi` (production artifact: `main.wifi` for slug `main`; fallback `login.hotspot`) — the wizard keeps that default. Do not confuse it with `hotspot_login_base_url` (Advanced; default `http://10.10.0.1/login`), which is the PAP endpoint Pulse posts vouchers to.
4. **WAN uplink** → `routers.wan_interface` (default `ether1`) → script WAN interface-list member, DHCP client, DNS-before-WG, and masquerade out-interface. Today it is a free-text guess; the dropdown in the wireframe is a commitment: `GET /v1/routers/{id}/interfaces` (hub-detected, already exists for the Network step) must be called here so the operator picks from real ports. The WAN choice also determines the OOB reservation (`MgmtPort` auto-picks the lowest ether ≠ WAN ≠ bridge ports) — which is why it sits in Step 1, next to the fields it constrains.

---

#### B3 · Step 2 — Install ★ (hero screen)

Purpose: everything needed to get the router enrolled, in priority order: **① the command, ② the wiring, ③ the live progress.** This screen has three states that matter: `ready` (token valid), `expired` (token dead → reissue), `failed/stuck` (see B5). It replaces the dialog's entire old provisioning step.

```
┌────────────────────────── Step 2 · Install ──────────────────────────────┐
│                                                                          │
│  STAGE RAIL (live, the page's heartbeat)                                 │
│  ┌────────────────────────────────────────────────────────────────────┐ │
│  │  ● Seeded ────○ Enrolled ────○ Online ────○ Hardened ────○ Managed │ │
│  │  done/active pulse       waiting        waiting      waiting       │ │
│  │                                                                    │ │
│  │  ▸ current: "Waiting for the router to enroll…"                    │ │
│  │    last update 4s ago · auto-refreshes                             │ │
│  └────────────────────────────────────────────────────────────────────┘ │
│                                                                          │
│  ┌──────────────────────────────┐  ┌───────────────────────────────────┐│
│  │ 1 · RUN THIS ON THE ROUTER   │  │ 2 · WIRE THE PORTS                ││
│  │  (this router's install kit) │  │                                   ││
│  │ ┌──────────────────────────┐ │  │   ether1  WAN uplink (internet)   ││
│  │ │ /tool fetch url="https:… │ │  │   ether2  ⚠ Management · laptop   ││
│  │ │ …import"                 │ │  │           only · 192.168.88.1     ││
│  │ └──────────────────────────┘ │  │   ether3 ┐                        ││
│  │  ( Copy command )  ⌘⏎        │  │   ether4 ┴ AP / customer uplinks  ││
│  │                              │  │           APs: bridge mode,       ││
│  │  Alternatively:              │  │   wlan1  ┘ DHCP off, portal off   ││
│  │  ( Download .rsc )           │  │                                   ││
│  │  No secrets in this file —   │  │   ┆░ Ether2 is management only.   ┆ │
│  │  the router fetches its own  │  │   ┆░ Never plug customers there.  ┆ │
│  │  config when it enrolls.     │  │                                   ││
│  └──────────────────────────────┘  └───────────────────────────────────┘│
│                                                                          │
│  ┌── 3 · ENROLLMENT TOKEN ────────────────────────────────────────────┐ │
│  │  ⏱ 12:41 remaining · single-use · embedded in the script above     │ │
│  │  [ ▓▓▓▓▓▓▓▓▓▓▓▓▓▓░░░░░░ ]                                          │ │
│  │  ( Reissue token )   If it expires mid-install, nothing breaks —   │ │
│  │                      reissue and re-run the command.               │ │
│  └────────────────────────────────────────────────────────────────────┘ │
│                                                                          │
│  ▸ Advanced: keyed bootstrap (offline installs)                          │
│    ┆░░░ Legacy mode — embeds WireGuard keys + RADIUS secret in the file. ┆│
│    ┆░░ Only for sites with no internet at install time. Treat the file   ┆│
│    ┆░░ as a password. ( Switch to keyed bootstrap )                      ┆│
│                                                                          │
│                                        ( Skip — finish later )           │
└──────────────────────────────────────────────────────────────────────────┘
```

**Behavior.**

- Stage rail polls `/v1/routers/{id}/status` every 5s; every transition announces via `aria-live="polite"`; each node is timestamped on hover/focus.
- Token countdown de-emphasizes after 5 min remaining (amber), blocks nothing — expiry surfaces as a calm inline state with the same Reissue affordance, never a modal.
- The command is the *zero-touch* one; the `.rsc` download is the equal-alternative (Winbox drag-in path), both always visible — no tabs, no hidden second option (the old tab split made 50% of installers miss the download path).
- Port map renders from `BootstrapResult.port_map` — the exact values the script footer prints. It is **never** static text.
- "Switch to keyed bootstrap" is a deliberate, copy-warned door (offline installs only); switching regenerates and re-renders the command with secrets + password-warning copy. Switching back is symmetric.

**Best practices.** Priority ordering matches installer reality (command → cables → watch); the port map is *the* fix for the SYN-08 class of field mistakes; dual delivery (paste + download) respects both terminal and Winbox operators (recognition over recall); token expiry is non-punishing (error-recovery without blame); advanced/legacy behind one door (progressive disclosure); the stage rail makes the system feel alive (visibility of status, Doherty threshold) and shows how far remains (goal-gradient).

**Failure states (render in place of the stage rail's current node, same layout):**

```
ENROLL REJECTED                          STUCK SEEDING (>10 min, no telemetry)
┌──────────────────────────────────┐    ┌──────────────────────────────────┐
│ ✗ Enrollment rejected            │    │ ⏳ Still waiting to enroll…       │
│ The token didn't match this      │    │ The router hasn't reached us yet.│
│ router (or was already used).    │    │ Check, in order:                 │
│                                  │    │  1. WAN link light on ether1?    │
│ ( Reissue token & new command )  │    │  2. Did the command paste fully? │
│ ( Open debug runbook )           │    │  3. DNS reachable from router?   │
└──────────────────────────────────┘    │  ( Full runbook )                │
                                        └──────────────────────────────────┘
TOKEN EXPIRED                            HUB PEER FAILED (backend-reported)
┌──────────────────────────────────┐    ┌──────────────────────────────────┐
│ ⏱ Token expired — that's fine.   │    │ ✗ Router enrolled, but the hub   │
│ Reissue and re-run the command.  │    │ couldn't register its tunnel.    │
│                                  │    │ This is on our side — support    │
│ ( Reissue token & new command )  │    │ can clear it. ( Copy diagnostics)│
└──────────────────────────────────┘    └──────────────────────────────────┘
```

Every failure: what happened → why (plain language) → **one** primary next action → escape hatch (runbook/diagnostics). No dead ends, no blame.

---

#### B3 · Step 3 — Finish

Purpose: confirm the site is actually sellable, apply the Phase-B network config (the existing network panel flow), and end on a win.

```
┌────────────────────────── Step 3 · Finish ───────────────────────────────┐
│                                                                          │
│  READINESS                                    ┌───────────────────────┐ │
│  ✓ Router enrolled                            │  NETWORK SERVICES     │ │
│  ✓ Tunnel online (hardshake 3s ago)           │  Hotspot     [on ]    │ │
│  ✓ Hardened (factory admin disabled)          │  PPPoE       [off]    ││
│  ○ Network applied  ── apply below            │  Anti-tether [on ]    ││
│  ○ First voucher sold — later, in Vouchers    │  Bridge ports ether3, ││
│                                               │  ether4, wlan1        ││
│                                               │  ( Detect interfaces )││
│                                               │  ( Apply config → )   ││
│                                               └───────────────────────┘ │
│  Apply report appears here, line by line (honest partial failure).       │
│                                                                          │
│  ┌────────────────────────────────────────────────────────────────────┐ │
│  │ 🎉 Gate Router is live.                                            │ │
│  │ Next: create a package, then sell the first voucher at the venue.  │ │
│  │ ( Go to Packages →  )   ( Back to sites )                          │ │
│  └────────────────────────────────────────────────────────────────────┘ │
└──────────────────────────────────────────────────────────────────────────┘
```

**Best practices.** Readiness = the site-state contract rendered (not wizard-internal state); config apply keeps the existing two-phase preview→report pattern; completion is celebrated once and immediately hands off to the *business* next step (peak-end rule — the flow ends on the win and the next goal).

---

### B4 — Site readiness strip (return visits)

Purpose: onboarding state outlives the wizard. Any site with routers shows a readiness strip per router — the same stage contract, compact.

```
┌─ Site: Ikeja CV ────────────────── 2/2 online ──────────── ( Add router )┐
│                                                                          │
│  ┌───────────────────────────────────┐  ┌──────────────────────────────┐│
│  │ Gate Router            ● Live     │  │ Stage Router      ○ Down     ││
│  │ 10.0.0.4 · handshake 3s ago       │  │ 10.0.0.5 · no handshake 2d   ││
│  │ ▓ Hardened · Managed              │  │ ▓ Seeded · stalled 2d        ││
│  │ [ Resume setup ]  [ Metrics ]     │  │ [ Resume setup ] [ Runbook ] ││
│  └───────────────────────────────────┘  └──────────────────────────────┘│
└──────────────────────────────────────────────────────────────────────────┘
```

"Resume setup" deep-links into B3 at the current step (readiness drives `step_hint` today — kept). "Stalled" appears when stage < managed and telemetry is >10 min old.

---

### B5 — Recovery drawer (triage)

Purpose: the stuck-site path that today means "open the runbook and hope." Opens from the readiness strip; one column, zero decoration, the debug commands from the script footer rendered as copyable rows.

```
┌─ Drawer: Gate Router — recovery ────────────────────────────────┐
│  Stage: Seeded → (not yet enrolled) · last seen never           │
│                                                                 │
│  CHECKS, IN ORDER                                               │
│  1 WAN power/link        ┆░ check ether1 LEDs ┆░  ( ok )        │
│  2 Command was pasted    ┆░ re-paste from kit ┆  ( copy )       │
│  3 DNS from router       ┆░ :resolve syntropy.com.ng ┆( copy ) │
│  4 Handshake             ┆░ /interface wireguard peers print ┆ │
│                                                                 │
│  ARTIFACTS                                                      │
│  gen 3 · seed · active   ( Download kit )                       │
│  gen 2 · seed · superseded ⚠ do not import                      │
│                                                                 │
│  ( Reissue token & new kit )   ( Open full runbook )            │
└─────────────────────────────────────────────────────────────────┘
```

---

## 4. Copy deck (mode-honest, the entire delta)

| Surface | Seed (default) | Keyed (offline) |
| :--- | :--- | :--- |
| Generate CTA | "Generate seed script" | "Generate bootstrap script" |
| Secrets line | "No secrets in this file — the router fetches its own config when it enrolls." | "This file contains the WireGuard key, RADIUS secret and router password. Treat it as a password. Store offline." |
| Primary regen | "New token" (no confirm — old token is single-use; nothing printed is precious) | "Rotate keys" (confirm: invalidates previous scripts and keys) |
| Handoff line | "Hardening + telemetry arrive over the tunnel once the hub sees the handshake." | "Auto-hardening disables the factory admin after the tunnel is Online." |
| Failure voice | "That's fine — reissue and re-run." (token) / "Check, in order: …" (stuck) | Same recovery rails; adds "regenerate with keys" where key material is the subject |

Voice rules: second person, present tense, outcome-first ("Paste one command" not "A command may be executed"); never blame ("that's fine" is the default tone for recoverable states); RouterOS terms only where the operator must type them.

---

## 5. Component inventory (new primitives, built once)

| Component | Responsibility | Notes |
| :--- | :--- | :--- |
| `WizardShell` | Route-level shell: stepper, save-and-exit, gates | Replaces the hand-rolled stepper inside the dialog (UI-01) |
| `StageRail` | The 5-node live rail + current-state line | Consumes `RouterStatus.provision_stage/stage_detail`; `aria-live` |
| `InstallKitCard` | Zero-touch command + download + mode-honest secrets line | Dual delivery always visible |
| `PortMapCard` | Renders `BootstrapResult.port_map` | Never static text; server-owned truth |
| `TokenCountdown` | Expiry display + Reissue; amber at ≤5 min; calm expiry state | Timer is a child interval, not render-time `Date.now()` |
| `ReadinessChecklist` | The 5-item site contract, check/ghost | Shared by wizard Step 3 and site strip |
| `RecoveryDrawer` | Ordered checks + artifact list + reissue | Copyable runbook rows |
| `ConfirmDialog` | Typed/impact confirmations for keyed regenerate | Retires the last `window.confirm` |

---

## 6. Accessibility requirements (per screen, WCAG 2.2 AA)

- **Focus order** follows visual order in every wireframe; wizard steps are routes (real focus reset per step).
- **Stage rail and token countdown** announce via `aria-live="polite"`; countdown text is duplicated in text (not color-only); amber states keep ≥4.5:1 contrast.
- **Port map** is a semantic list (not a diagram) so screen readers get the same truth; the ⚠ on the OOB port is text, not icon-only.
- **Target size** ≥24px for all interactive elements (stepper nodes, reissue, copy).
- **Failure cards** pair icon + text + action; never color-only.

---

## 7. Implementation mapping (what exists → what changes)

| Today | Becomes | Notes |
| :--- | :--- | :--- |
| `CreateRouterSheet` (form, closes cold) | Wizard Step 1 body (same POST, same zod schema) | Sheet stays for "Add router" *without* install? No — install is always the next step; the sheet dies |
| `RouterBootstrapDialog` (1,402 lines) | Splits: Step 2 body → `InstallStep`; network panel → Step 3; superseded banner/countdown → primitives | The dialog dies; its salvageable parts are enumerated in the inventory above |
| Sites page grid + empty card | B1 first-run panel + B4 readiness strip | Strip consumes `stageViewState()` (already shipped) |
| `BootstrapResult.port_map` | Already shipped backend-side (EN-04/UI-04) | `PortMapCard` is the only consumer |
| `setup_state.step_hint` resume | Drives wizard entry step | Existing backend behavior, unchanged |
| Keyed mode | Behind the "Advanced" door in Step 2 | Same `mode=full` POST; copy switches the security posture |

**Phasing** (each phase ships standalone):
1. **P1 — Shell:** `WizardShell` route + Step 1 move (sheet → step), Step 3 move (network panel → step). Journey continuation falls out for free (the route *is* the continuation).
2. **P2 — Install:** `StageRail` + `InstallKitCard` + `PortMapCard` + `TokenCountdown` (backend already serves everything).
3. **P3 — Recovery:** failure states + `RecoveryDrawer` + site readiness strip.
4. **P4 — Keyed door + ConfirmDialog** (retires `window.confirm`); delete the dialog.

**Acceptance (journey-level).** A fresh org reaches "site is live" without touching a runbook; every failure state has a visible next action; a mid-install exit+return resumes at the right step; a stuck site is diagnosable from the readiness strip alone; no screen shows keyed-bootstrap warnings in seed mode or vice versa.

---

## 8. Open questions

1. **Multi-router sites:** does Step 2's install kit support "install next router" chaining (kit per router, one after another), or is per-router wizard always serial? (Assumed serial; revisit for stadium sites.)
2. **QR code** for the install kit (phone-in-hand installers): deferred until someone actually installs from a phone; the download path covers it.
3. **Keyed-mode door persistence:** should a site that once used keyed mode default its next router's door state? (Assumed no — seed stays the default door for every router.)
4. **Telemetry wait UX in Step 3:** network apply is enabled pre-handshake for offline sites (`allow_offline_config`); the readiness line should show "config applied offline — will converge on first connect" — copy TBD.
