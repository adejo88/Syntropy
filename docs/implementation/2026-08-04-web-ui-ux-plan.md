# Implementation Plan: Syntropy Web UI/UX (shadcn + full product surfaces)

| Field | Value |
| :--- | :--- |
| **Status** | Ready for execution |
| **Date** | 2026-08-04 |
| **App** | `apps/web` (Next.js 16 App Router, Tailwind v4) |
| **Design authority** | Brand ADR-0001 + `design-system/syntropy/MASTER.md` + UI/UX Pro Max |
| **Product** | Syntropy by Salanium Technologies |

---

## 1. Goals

1. **Install shadcn/ui** on the existing Next.js app with Tailwind CSS v4 (CLI, not hand-rolled primitives).
2. **Design and implement** all product UI surfaces with high UX quality that represents **network commerce infrastructure** (Vercel / Stripe / Datadog class).
3. Ship a **modern marketing landing page** that sells the control plane + suite (Core, Edge, Gate, Radius, Ledger, Pulse).

### Success criteria

- [ ] `npx shadcn` components usable; theme tokens match brand (void / cyan / mint / silver)
- [ ] Landing page: hero → problem → suite → how it works → social proof → CTA
- [ ] Gate portal: package list, checkout status, hotspot handoff (mobile-first, 44px targets)
- [ ] Admin/Pulse: login, P&L, nav shell with trust-grade dark UI
- [ ] Agent: login, issue vouchers, print grid/BLE affordances
- [ ] A11y: focus rings, contrast ≥ 4.5:1, reduced-motion, no emoji icons
- [ ] `npm run build` + lint pass; no layout shift on fonts

---

## 2. Design system (Syntropy-specific)

Fuse **canonical brand** with Pro Max **Enterprise Gateway + Soft UI Evolution** (balanced variance, standard motion/density).

### 2.1 Positioning

| Axis | Decision |
| :--- | :--- |
| **Audience** | WISP/WiFi operators, network + finance operators |
| **Tone** | Precise, calm, infrastructure-grade — not consumer hotspot |
| **Tagline** | Order in the network. |
| **Anti-patterns** | Playful gradients, AI purple, emoji icons, hidden credentials, hover-only UX |

### 2.2 Color tokens (dark-first, light supported)

Map brand → CSS variables (shadcn-compatible):

| Token | Dark (default app chrome) | Role |
| :--- | :--- | :--- |
| `--background` | Void `#070A0F` | Canvas |
| `--card` | Deep space `#0B1220` | Panels |
| `--foreground` | Stark `#F4F7FA` | Primary text |
| `--muted-foreground` | Silver `#94A3B8` | Secondary text |
| `--border` | `#1E293B` | Hairlines / lattice |
| `--primary` | Electric cyan `#22D3EE` | CTA, live, focus ring |
| `--primary-foreground` | Void `#070A0F` | On-cyan |
| `--secondary` | Deep space blue `#1E3A5F` | Secondary buttons |
| `--success` / accent mint | Neon mint `#34D399` | Healthy / paid |
| `--destructive` | `#F87171` | Errors (not pure red on black) |
| `--ring` | Cyan `#22D3EE` | Focus |

Light mode (landing optional toggle or marketing sections): slate background `#F8FAFC`, foreground `#020617`, primary cyan darkened for AA (`#0891B2`).

### 2.3 Typography

| Use | Font | Source |
| :--- | :--- | :--- |
| UI / headings | **Geist** (variable) | `next/font` (already present) |
| Data / code / IDs | **JetBrains Mono** or Geist Mono | `next/font` |
| Base size | 16px body, line-height 1.5 | Pro Max typography rules |

Do **not** load Google Fonts via `<link>` (CLS); use `next/font` only.

### 2.4 Motion

- Transitions **150–300ms**, ease-out; interactive hover only
- Landing suite grid: subtle stagger **if** `prefers-reduced-motion: no-preference`
- No width/height animations; prefer opacity/transform
- Tables/admin: **no** bouncy overshoot

### 2.5 Landing structure (Feature-rich + Enterprise gateway)

1. **Nav** — Logo, Suite, Docs, Login, **Request access** (primary; href `/get-started`) — label changed by [ADR 0013](../adr/0013-tenant-provisioning-posture.md), route unchanged
2. **Hero** — “Order in the network.” + one-liner + dual CTA (Start free / View docs)
3. **Problem** — Fragmented edge, RADIUS, payments (before → after lattice)
4. **Suite** — 6 product cards: Core, Edge, Gate, Radius, Ledger, Pulse
5. **How it works** — 3 steps: Connect routers → Sell packages → Enforce & reconcile
6. **Trust** — Architecture one-liner, BYOK (never holds funds), Nigeria WISP focus
7. **CTA band** — Deploy with Compose / Talk to us
8. **Footer** — Salanium Technologies, suite links, legal placeholders

Primary CTA: **Request access** → `/get-started` (create form when `SYNTROPY_ALLOW_SIGNUP=1`, otherwise an explanation + **Sign in** — ADR 0013). Secondary: **Login**.

---

## 3. Information architecture (routes)

```
/                     Marketing landing (public)
/admin                Operator console (Pulse shell + auth)
/admin/pnl            P&L (existing API)
/agent                Agent voucher desk
/p/[slug]             Gate captive portal packages
/p/[slug]/intent/[id] Payment status + hotspot login
```

Shared layouts:

| Route group | Layout |
| :--- | :--- |
| `(marketing)` | Landing chrome, dark marketing |
| `(portal)` | Minimal Gate chrome, mobile-first, no marketing nav |
| `(admin)` | Sidebar/top nav, auth-aware shell |
| `(agent)` | Compact agent shell |

---

## 4. Phase A — shadcn + Tailwind foundation

### A1. Initialize shadcn (CLI)

From `apps/web`:

```bash
npx shadcn@latest init -y
# Ensure Tailwind v4 + CSS variables; components in src/components/ui
```

If init conflicts with existing Tailwind 4 setup, use documented shadcn + Tailwind v4 path (`components.json`, `globals.css` CSS variables).

### A2. Install component set (CLI, not hand-written)

```bash
npx shadcn@latest add button card input label badge separator \
  sheet dialog dropdown-menu tabs table skeleton alert \
  sonner avatar navigation-menu sheet form
```

Add as needed: `select`, `checkbox`, `progress`, `tooltip`, `scroll-area`.

### A3. Theme wiring

- Rewrite `globals.css` with brand tokens (`:root` + `.dark`)
- Default **class `dark`** on `<html>` for product surfaces; landing can force dark
- `lib/utils.ts` (`cn`) from shadcn
- Lucide icons only

### A4. Design tokens file

Optional: `src/styles/tokens.ts` or only CSS vars (prefer CSS vars per shadcn).

**DoD A:** `npx shadcn add button` works; sample page renders Button/Card with cyan primary on void.

---

## 5. Phase B — Marketing landing

### B1. Structure

- `src/app/(marketing)/layout.tsx` — nav + footer
- `src/app/(marketing)/page.tsx` or move root `page.tsx` to marketing layout
- Sections as components under `src/components/marketing/`

### B2. Components

| Component | Notes |
| :--- | :--- |
| `SiteHeader` | Sticky, blur, Login + Request access (→ `/get-started`; ADR 0013) |
| `Hero` | Lattice/node accent SVG, CTAs 44px min |
| `ProblemSection` | Fragmented vs unified |
| `SuiteGrid` | 6 cards, icons Lucide, hover 200ms |
| `HowItWorks` | Numbered steps |
| `TrustBand` | BYOK, RADIUS-first, multi-tenant |
| `CtaBand` | High-contrast cyan on void |
| `SiteFooter` | Legal + suite |

### B3. UX rules

- Mobile: hamburger/sheet nav
- Focus-visible rings (cyan)
- Skeleton not needed (static marketing)
- Semantic headings h1→h2 only once h1

**DoD B:** Landing Lighthouse-friendly; works at 375/768/1440; matches brand voice.

---

## 6. Phase C — Gate (captive portal)

### C1. Layout

- No marketing chrome; full-viewport void
- Safe bottom padding for mobile browsers

### C2. Pages

| Page | UX |
| :--- | :--- |
| `/p/[slug]` | Site name, optional phone field, package cards, price in ₦, primary Pay CTA |
| `/p/[slug]/intent/[id]` | Status badge, poll with skeleton/spinner, hotspot credentials once, restore token display |

### C3. Components

- `PackageCard`, `PaymentStatus`, `HotspotCredentials` (copy buttons, monospaced secrets)
- Error: inline `Alert` near action
- Loading: `Skeleton` for package list

**DoD C:** Touch targets ≥ 44px; credentials never emoji; copy-to-clipboard with feedback.

---

## 7. Phase D — Admin (Pulse shell)

### D1. Shell

- Sidebar (desktop) / sheet (mobile): Overview, P&L, Agents, Settings (stubs OK)
- Header: org context, logout
- Auth: email/password form with labels (not placeholder-only)

### D2. Pages

| Page | Content |
| :--- | :--- |
| `/admin` | Login or dashboard summary |
| `/admin/pnl` | Revenue / expenses / profit cards + table |

Use shadcn `Card`, `Table`, `Skeleton` while loading.

**DoD D:** Keyboard login; error messages under fields; dark AA contrast.

---

## 8. Phase E — Agent desk

### E1. UX

- Login phone + PIN (visible labels)
- Issue form: package ID or future select, quantity
- Results: monospaced codes, print PDF grid, BLE affordance with clear capability message

### E2. Components

- `VoucherPrintSheet`, `CodeList`
- Success toast via Sonner

**DoD E:** Codes readable; print works without BLE; no full code on reprint (hint only API).

---

## 9. Phase F — Polish & verification

- [ ] `prefers-reduced-motion` disables staggers
- [ ] Lucide everywhere (no emoji)
- [ ] `cursor-pointer` on clickable elements
- [ ] Empty / error / loading states for all data views
- [ ] `npm run lint` + `typecheck` + `build`
- [ ] Manual pass: 375px Gate + 1440px landing
- [ ] Rebuild web Docker image if compose is primary run path

---

## 10. File plan (expected)

```
apps/web/
  components.json
  src/
    components/
      ui/                 # shadcn
      marketing/          # landing
      portal/             # gate
      admin/              # pulse shell
      agent/
      layout/             # shared header/footer/sidebar
    lib/
      utils.ts
      api.ts              # existing, keep
    app/
      (marketing)/...
      (portal)/...
      (admin)/...
      (agent)/...
      globals.css         # brand tokens
design-system/syntropy/
  MASTER.md               # exists
  pages/
    landing.md            # page override (optional)
    gate.md
    admin.md
```

---

## 11. Execution order (commits)

1. `chore(web): shadcn init + brand tokens + base components`
2. `feat(web): marketing landing page`
3. `feat(web): gate portal redesign`
4. `feat(web): admin shell + pnl`
5. `feat(web): agent desk redesign`
6. `chore(web): a11y motion polish + build verify`

---

## 12. Out of scope (this plan)

- Real Paystack JS popup (mock URL flow remains)
- Full multi-org switcher, maps, real-time WebSocket Pulse charts (stub summary cards OK)
- Logo illustration production assets (use lattice/node SVG mark)

---

## 13. Approval gate

**Approve this plan to execute Phase A→F.**  
On approval: run shadcn CLI first, then implement surfaces in order, verify build.

### Key decisions locked unless you override

| Decision | Choice |
| :--- | :--- |
| Theme | Dark-first product; marketing dark |
| Accent | Electric cyan (brand), mint for success only |
| Fonts | Geist + mono via next/font |
| Component kit | shadcn (Radix) + Lucide |
| Landing pattern | Feature-rich suite showcase + enterprise CTAs |
