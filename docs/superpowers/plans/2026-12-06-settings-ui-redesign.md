# Settings UI Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Restyle tenant admin Settings to a flat icon rail and sentence-case card chrome, then unslop copy/surface, without changing tabs, APIs, or change-guard behavior.

**Architecture:** Shared chrome changes land in `settings-nav.tsx` and `settings-section.tsx` so every panel inherits them. Panel files get copy/surface cleanup and light Card wrapping only. Tab IDs, `settingsHref`, and `SettingsChangeGuard` stay.

**Tech Stack:** Next.js App Router, React client components, Tailwind, shadcn Card/Button, Lucide, existing `settings.test.ts` (node:test).

**Spec:** `docs/superpowers/specs/2026-12-06-settings-ui-redesign-design.md`

---

## File map

| File | Responsibility |
|------|----------------|
| `apps/web/src/components/admin/settings/settings-nav.tsx` | Flat rail + mobile select; drop category groups |
| `apps/web/src/components/admin/settings/settings-section.tsx` | Sentence-case header; no scope eyebrow |
| `apps/web/src/app/(admin)/admin/settings/page.tsx` | Drop AdminShell subtitle |
| Panel files under `components/admin/settings/` | Unslop descriptions/helpers; Card wrap where natural |
| `apps/web/src/app/globals.css` | Settings layout spacing only if needed |
| `apps/web/src/lib/settings.test.ts` | Keep green; add nav order assertion if useful |

---

### Task 1: Flatten settings nav

**Files:**
- Modify: `apps/web/src/components/admin/settings/settings-nav.tsx`
- Modify: `apps/web/src/lib/settings.test.ts` (add order assertion)
- Test: `apps/web/src/lib/settings.test.ts`

- [x] **Step 1: Add failing/extended test for tab order**

Append to `apps/web/src/lib/settings.test.ts`:

```ts
import { SETTINGS_TABS } from "@/components/admin/settings/settings-nav";

describe("settings tabs", () => {
  it("keeps the flat rail order used by Settings", () => {
    assert.deepEqual(
      SETTINGS_TABS.map((tab) => tab.id),
      [
        "general",
        "billing",
        "team",
        "account",
        "payments",
        "grace",
        "portal",
        "notifications",
      ],
    );
  });
});
```

- [x] **Step 2: Run test**

Run: `cd apps/web && node --import tsx --test src/lib/settings.test.ts`

Expected: PASS on existing tests; new import may fail if path alias needs the project's usual test runner. If `@/` fails under plain node, import via relative path `../components/admin/settings/settings-nav.ts` instead and re-run.

- [x] **Step 3: Flatten nav implementation**

In `settings-nav.tsx`:

1. Remove `category` from `SettingsTabItem` and from each `SETTINGS_TABS` entry (or keep the field unused only if something else reads it — prefer delete).
2. Delete `SETTINGS_CATEGORIES`.
3. Mobile `<select>`: map `SETTINGS_TABS` directly (no `<optgroup>`).
4. Desktop rail: single list of `Link`s from `SETTINGS_TABS` (no category headings).
5. Keep icon + label, active `bg-muted`, `min-h-11`, `transition-colors` (not `transition-all`).

Example rail body:

```tsx
<nav aria-label="Settings" className="settings-rail space-y-1">
  {SETTINGS_TABS.map((tab) => {
    const Icon = tab.icon;
    return (
      <Link
        key={tab.id}
        href={href(tab.id)}
        scroll={false}
        aria-current={active === tab.id ? "page" : undefined}
        className={cn(
          "flex min-h-11 items-center gap-3 rounded-md px-3 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-ring",
          active === tab.id
            ? "bg-muted text-foreground"
            : "text-muted-foreground hover:bg-muted/60 hover:text-foreground",
        )}
      >
        <Icon aria-hidden="true" className="size-4 shrink-0" />
        {tab.label}
      </Link>
    );
  })}
</nav>
```

Keep `description` on tab items only if still used elsewhere; otherwise remove dead fields.

- [ ] **Step 4: Re-run settings tests**

Run: `cd apps/web && node --import tsx --test src/lib/settings.test.ts`  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/components/admin/settings/settings-nav.tsx apps/web/src/lib/settings.test.ts
git commit -m "feat(settings): flatten settings rail to match screenshot nav"
```

---

### Task 2: SettingsSection header + shell subtitle

**Files:**
- Modify: `apps/web/src/components/admin/settings/settings-section.tsx`
- Modify: `apps/web/src/app/(admin)/admin/settings/page.tsx`
- Modify: `apps/web/src/components/admin/settings/portal-branding-panel.tsx` (remove `scope` prop usage)

- [ ] **Step 1: Update SettingsSection**

Replace the header to drop `scope` and uppercase:

```tsx
export function SettingsSection({
  title,
  description,
  children,
}: {
  title: string;
  description?: string;
  children: ReactNode;
}) {
  return (
    <section className="space-y-6">
      <header className="space-y-1.5 border-b pb-6">
        <h2
          id="settings-heading"
          tabIndex={-1}
          className="font-heading text-2xl font-semibold tracking-tight outline-none"
        >
          {title}
        </h2>
        {description ? (
          <p className="max-w-2xl text-sm leading-relaxed text-muted-foreground">
            {description}
          </p>
        ) : null}
      </header>
      {children}
    </section>
  );
}
```

- [ ] **Step 2: Drop shell subtitle**

In `settings/page.tsx` `SettingsShell`:

```tsx
<AdminShell title="Settings" onLogout={() => request(logout)}>
```

- [ ] **Step 3: Remove `scope=` from portal panel**

In `portal-branding-panel.tsx`, delete `scope="Site-specific"`.

- [ ] **Step 4: Commit**

```bash
git add apps/web/src/components/admin/settings/settings-section.tsx \
  apps/web/src/app/\(admin\)/admin/settings/page.tsx \
  apps/web/src/components/admin/settings/portal-branding-panel.tsx
git commit -m "feat(settings): sentence-case section headers without scope eyebrows"
```

---

### Task 3: Card surface + unslop panel copy

**Files:**
- Modify panels: `org-general-panel.tsx`, `account-panel.tsx`, `billing-panel.tsx`, `team-panel.tsx`, `payments-panel.tsx`, `grace-policy-panel.tsx`, `comms-panel.tsx`, `portal-branding-panel.tsx` as needed
- Optional: `platform-billing-banner.tsx` only if U rules fire

- [ ] **Step 1: Add SettingsFormCard helper (optional, prefer inline Card)**

Prefer wrapping each panel's primary form block:

```tsx
import {
  Card,
  CardContent,
} from "@/components/ui/card";

// inside SettingsSection children, around fields:
<Card className="max-w-2xl rounded-xl shadow-none">
  <CardContent className="space-y-5 pt-(--card-spacing)">
    {/* fields */}
  </CardContent>
</Card>
```

Override `CardTitle` uppercase if used: `className="normal-case tracking-tight"`.

Do this for Account profile/password forms and General name form first; denser panels (portal, payments) get border polish only if low-risk.

- [ ] **Step 2: Unslop copy per panel**

Apply U1/U3/U4/U7/U21/unslop writing rules. Concrete edits:

| Location | Change |
|----------|--------|
| `org-general-panel` description | `"Manage your organization name and view its details."` → `"Name and identifiers for this company."` or delete if title is enough; keep details list |
| `org-general-panel` help `"The name used to identify…"` | Delete (U7) |
| `org-general-panel` related links `ArrowUpRight` | Remove arrow icons (U21); links stay |
| `org-general` "Related configuration" muted heading | Keep as section label or rename `"Related"` |
| Account profile description | Keep factual email/sign-in line or shorten |
| Password description | Keep (states sign-out side effect) |
| MFA / Sessions descriptions | Keep factual lines |
| Billing / Team / Grace / Comms / Portal | Cut blurbs that only restate the title; keep constraints and side effects |
| Any `→` / decorative emoji | Remove |

Do not invent features or numbers.

- [ ] **Step 3: Surface pass**

- Replace `transition-all` with `transition-colors` in settings files if found
- Snap odd spacing to 4/8/12/16/20/24 scale
- No hue gradients / edge accent stripes for emphasis
- Align rail icon column (already consistent)

- [ ] **Step 4: Commit**

```bash
git add apps/web/src/components/admin/settings/
git commit -m "refactor(settings): card forms and unslop settings copy"
```

---

### Task 4: Verify + unslop report

**Files:** none required beyond fixes found during verify

- [ ] **Step 1: Unit tests**

Run: `cd apps/web && node --import tsx --test src/lib/settings.test.ts`  
Expected: PASS

- [ ] **Step 2: Typecheck settings-touched packages if practical**

Run: `cd apps/web && npx tsc --noEmit -p tsconfig.json` (or project script)  
Expected: no new errors in settings files

- [ ] **Step 3: Browser verification**

Open `/admin/settings` (local admin host). Confirm:

1. Flat rail, active state, icons
2. Each `?tab=` panel loads
3. Heading focus after tab change
4. Dirty leave guard still works
5. Mobile select still switches sections
6. Account sections still save independently

- [ ] **Step 4: Write unslop report in the final commit message body or a short note under the plan**

Verdict + table (U1, U3, U7, U21, U19, …) as required by unslop-ui.

- [ ] **Step 5: Final commit if verify fixes landed**

```bash
git add -A apps/web/src/components/admin/settings apps/web/src/app/(admin)/admin/settings apps/web/src/app/globals.css docs/superpowers/plans/2026-12-06-settings-ui-redesign.md
git commit -m "chore(settings): verify settings redesign and record unslop pass"
```

---

## Spec coverage checklist

- Flat rail + icons → Task 1  
- Drop categories → Task 1  
- Drop shell subtitle → Task 2  
- Drop scope eyebrow / sentence-case header → Task 2  
- Sticky save bar kept → Task 2 (untouched API)  
- Card forms without nested Account tabs → Task 3  
- Unslop + surface → Task 3–4  
- Browser verify → Task 4  
- No API/tab-id changes → all tasks  

---

## Unslop report (final pass)

**Verdict: Light.**

| Rule | Found | Fixed | Kept |
|------|-------|-------|------|
| U1 eyebrow | 2 | 2 | |
| U3 subtitle reflex | 8 | 8 | |
| U7 over-labeling | 1 | 1 | |
| U19 heavy / uppercase heading | 1 | 1 | |
| U21 arrow on links | 4 | 4 | |
| U18 off-scale spacing | 1 | 1 | |
| length | 6 | 6 | |

**Rewritten**

- "Manage your organization name and view its details." → deleted (U3)
- "The name used to identify your organization in Syntropy." → deleted (U7)
- "Related configuration" → "Related" (length)
- "Organization configuration" shell subtitle → deleted (U3)
- "Customize what guests see when they connect. Choose a site before editing or publishing." → "Choose a site before editing or publishing guest portal branding." (U3)
- "The Syntropy plan for this company. Guest voucher payments stay on your own merchant account." → "Guest voucher payments stay on your own merchant account." (U3)
- "See who can sign in to this company, invite colleagues, and manage their roles. Invitees set their own password through a one-time link." → "Invitees set their own password through a one-time link." (U3)
- "Connect your merchant account to accept online payments. Payments settle through your provider; Syntropy stores the credentials used for checkout." → "Payments settle through your provider. Syntropy stores the credentials used for checkout." (U3 / unslop 13)
- "Give guests temporary internet access to complete a bank transfer, and choose how long payment confirmations are accepted." → "Temporary access while a guest finishes a bank transfer, and how long payment confirmations are accepted." (U3)
- "Configure your organization's messaging channels. Stored credentials indicate configuration; they do not confirm that a message has been delivered." → "Stored credentials mean a channel is configured. They do not confirm delivery." (U3)
- "Optional. When this is on,…" → "When this is on,…" (length)

**Kept on purpose**

- Password description (sign-out side effect)
- Email-change password requirement helper
- "At least 10 characters" constraint
- MFA / sessions factual descriptions
- Platform billing banner (real `past_due` / `suspended` state)
- Role read-only banner
- Dirty / saving status on save bar
- Rail Lucide icons (approved; match reference)
- Table `scope` attributes (accessibility, not U1)

**Tasks**

- [ ] Optional later: nested Account sub-tabs (out of scope)
- [ ] Optional later: project `.unslop-ui/taste.md`

**Browser verification (2026-12-06, syntropy-local2 web rebuilt)**

- Flat icon rail on wide layout; sentence-case General header; Card form; Related links without arrows
- Account: profile, password, MFA, sessions stacked
- Mobile: Settings section select switches tabs
- Dirty leave guard dialog still opens on tab change
