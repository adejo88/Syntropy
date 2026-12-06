# Settings UI redesign (layout + unslop)

Date: 2026-12-06  
Status: Approved for planning  
Approach: A — Screenshot-aligned shell + unslop  
Primary surface: `apps/web` tenant admin Settings (`/admin/settings`)

## Goal

Restyle organization Settings to match the reference structure (flat left rail with icons, sentence-case content header, card-style forms) and remove AI-slop copy/chrome with [unslop-ui](https://github.com/felipebasurto/unslop-ui) including `--surface`. Keep the same tabs, panels, APIs, and change-guard behavior.

## Non-goals

- No information-architecture reshuffle of the eight tabs
- No nested Account sub-tabs (Profile / Password / MFA / Sessions stay one scroll)
- No API, schema, auth, or role-matrix changes
- No new settings features
- No platform-console (`/platform`) settings work in this pass

## Current state

- Page: `apps/web/src/app/(admin)/admin/settings/page.tsx`
- Nav: `apps/web/src/components/admin/settings/settings-nav.tsx` (categories Organization / Payments / Guest experience; desktop rail + mobile select)
- Shared chrome: `settings-section.tsx` (scope eyebrow, uppercase title, description, sticky save bar)
- Panels: general, billing, team, account, payments, grace, portal, notifications (comms)
- Layout CSS: `apps/web/src/app/globals.css` (`.settings-*` container queries)
- Shell: `AdminShell` with `title="Settings"` and `subtitle="Organization configuration"`

## Decisions (approved)

1. **Scope:** Layout + polish only. Same `SettingsTabId` values and panel components.
2. **Rail:** Flat list of the eight tabs with Lucide icons. Drop category group labels.
3. **Shell:** Keep AdminShell title `Settings`. Drop subtitle `Organization configuration` (U3).
4. **Content header:** Drop `SettingsSection` scope eyebrow (`Organization-wide` / `Site-specific`). Sentence-case title. Keep a description only when it adds a fact the title does not already say.
5. **Save UX:** Keep sticky `SettingsSaveBar` (Discard + Save + dirty status).
6. **Forms:** Prefer bordered / Card blocks consistent with the screenshots without a field-by-field rebuild of every panel.
7. **Unslop:** Final pass with `--surface` on settings files only.
8. **Icons:** Keep destination icons in the settings rail (matches reference).

## Target UX

### Left rail

- Ordered flat list (existing order):
  1. General
  2. Billing
  3. Team & access
  4. Your account
  5. Payment providers
  6. Payment grace
  7. Portal appearance
  8. Notifications
- Each item: icon + label, active `bg-muted` (or equivalent muted fill), muted inactive text, hover state
- Wide layouts: sticky rail via existing `@container settings` rules
- Narrow layouts: keep the compact `<select>` labeled "Settings section"
- Remove `SETTINGS_CATEGORIES` grouping from the rendered rail (category field may remain unused or be deleted if nothing else depends on it)
- Descriptions on `SETTINGS_TABS` stay out of the rail (they are not shown today)

### Content column

- `SettingsSection` header:
  - No scope line
  - `h2` sentence case, normal tracking (no `uppercase tracking-wider`)
  - Optional short description under the title when it carries a concrete fact
- Read-only role banner and `PlatformBillingBanner` stay above the active panel
- Focus management on `#settings-heading` after tab change stays
- Forms use shared card / bordered surfaces where the panel already groups fields; do not invent nested horizontal tabs

### Account panel

- Remains one page with stacked sections: profile, password, MFA, sessions
- Each section keeps its own `SettingsSection` + save behavior as today
- Visual polish only (headers, spacing, card edges)

## Unslop-ui application

Target files under:

- `apps/web/src/app/(admin)/admin/settings/`
- `apps/web/src/components/admin/settings/`
- Related settings CSS in `globals.css`

Apply interface + decoration rules, then surface rules (`U17`–`U20`, `U25`).

Expected cuts / rewrites (illustrative, confirmed during implementation):

| Tell | Example in current UI | Fix |
|------|------------------------|-----|
| U1 eyebrow | `Organization-wide`, `Site-specific` | Delete |
| U3 subtitle reflex | Shell `Organization configuration`; section blurbs that only restate the title | Delete or keep only factual lines |
| U7 over-labeling | Helper text that repeats the visible label | Cut helpers that add nothing; keep constraints |
| U11 | Decorative tinted icon boxes if any appear in panels | Remove boxes; rail icons stay |
| U19 | Heavy heading weight / uppercase shout | Medium weight, sentence case |
| U18 | Off-scale spacing if introduced | Snap to 4/8/12/16/20/24/32 scale |
| U20 | `transition-all` / scale hovers if present | Named short transitions |

**Keep on purpose**

- Visible form labels
- Role read-only banner
- Platform billing banner (real subscription state)
- Dirty / saving / saved status on the save bar
- MFA enabled / pending badges when bound to real state
- Password constraint helper text
- Destructive / empty / error copy that already states what happened and what to do next

**Do not invent** metrics, plan names, or marketing claims during rewrites.

## Architecture / components

| Unit | Responsibility | Depends on |
|------|----------------|------------|
| `settings/page.tsx` | Tab routing, change-guard requests, panel switch | `settings-nav`, panels, AdminShell |
| `settings-nav.tsx` | Flat rail + mobile select | `SETTINGS_TABS`, `settingsHref` |
| `settings-section.tsx` | Header + save bar + load state | shadcn Button/Alert/Skeleton |
| Panel components | Existing domain editors | settings APIs / resources |
| `globals.css` `.settings-*` | Container-query layout | page class names |

No new data layer. Prefer editing shared `SettingsSection` / nav once so all panels inherit the chrome.

## Error handling and access

Unchanged:

- Cashier / viewer read-only banner except billing and account
- Owner-only platform billing banner
- Dirty navigation dialogs from `SettingsChangeGuard`
- Load errors with Try again

## Testing and verification

1. Typecheck / existing settings-related unit tests if any still pass
2. Browser verification on `/admin/settings`:
   - Each `?tab=` panel renders
   - Rail active state and keyboard focus on heading after switch
   - Dirty discard / leave guard still blocks navigation
   - Mobile viewport: section select works; touch targets ≥ 44px remain
   - Account: profile, password, MFA, sessions still save independently
3. Unslop report appended to the implementation PR / plan completion notes (verdict + rule table)

## Risks

- Flattening categories removes a weak IA cue; mitigated by keeping current tab order and clear labels
- Description cuts may feel abrupt if a panel title is generic; keep factual descriptions (e.g. password sign-out behavior)
- Portal panel is dense; polish chrome without rewriting the portal editor IA in this pass

## Out of scope follow-ups (tasks, not this work)

- Nested Account sub-tabs like the reference Profile demo
- Full per-field Card rebuild of every panel (Approach C)
- Platform settings screens
- Adding a project `.unslop-ui/taste.md` (optional later)
