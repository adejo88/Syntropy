# Settings UX redesign

Date: 2026-10-09  
Status: Proposed design and implementation plan  
Scope: Web operator console, `/admin/settings`  
Basis: Current working-tree source, existing Syntropy design system, UI/UX Pro Max, and primary UX/accessibility guidance. This is a source review; no authenticated browser or usability session was performed. Application implementation has not been changed.

## 1. Direction

Make settings a calm configuration workspace: recognizable categories, a clear statement of what each change affects, and consistent editing and save behavior. Put the actual settings before setup summaries and explanatory banners.

Retain the existing admin shell, theme tokens, current app typography, Lucide icons, and shadcn/Base UI components. The current `globals.css` differs from the historical design-system master; use the current semantic tokens and avoid a global theme change in this work.

Primary journeys:

- Rename the organization without scrolling past a readiness dashboard.
- Connect or replace a payment provider's credentials and copy that provider's webhook.
- Adjust temporary internet access without interpreting “3-clock” terminology.
- Customize a selected site's portal and understand when changes become public.
- Configure one notification channel without filling in unrelated channels.
- Add a colleague and understand their permissions and sign-in requirements.

## 2. Current implementation and findings

The route selects one of six conditionally mounted panels through `?tab=`. Desktop uses a 260px grouped navigation rail; mobile uses a horizontally scrolling row. General and grace share parent organization data; payments, communications, and portal branding fetch their own data. Team receives the parent member list.

| Priority | Finding and source | Redesign response |
| --- | --- | --- |
| P0 | `payments-panel.tsx` takes the first available webhook and tells users to paste it into every provider dashboard. `credentials/service.go` constructs provider-specific webhook paths. | Remove the universal webhook callout. Show each provider's own URL beside its setup instructions. |
| P0 | `team-panel.tsx` says “Send Invitation”; `orgs/service.go:InviteMember` creates active membership and can create a user with the supplied password. | Use “Add member,” explain access starts immediately, and do not claim email delivery or mandatory password expiry. |
| P1 | Conditional panel mounting and `onSelectSite` discard in-memory edits. Payment drawer dismissal also clears its form. There is no dirty-state guard. | Protect section changes, site changes, drawer dismissal, and leaving the page. |
| P1 | The parent fetches five resources before showing any section. Non-success responses can leave null/default data without an error. Child payment/comms loaders lack complete rejection handling. | Independent resource states, explicit error handling, section-level retry, and targeted refresh after mutations. |
| P1 | Payments and comms update local state but do not update the parent's navigation badges/readiness. Team refresh reloads the entire page content. | Share resource ownership; update confirmed state after saves without unmounting unrelated forms. |
| P1 | The general panel derives “100% production readiness” from credentials, site count, and optional communications. Navigation also calls general “Ready” unconditionally. | Replace percentage/health claims with factual setup details. Credentials stored does not prove a working integration; a site count does not prove router readiness. |
| P1 | Payment environment selection is overwritten by key-prefix inference, including an OPay heuristic. Provider PUT requires a complete replacement credential set. | Derive environment for Paystack/Monnify with clear feedback; respect explicit supported OPay environment. Distinguish replacing credentials from enabling checkout. |
| P1 | Grace reads `isSubmitting` but bypasses `handleSubmit`, so request progress does not correctly follow the submit lifecycle. Inputs have narrower bounds than the Zod schema and omit field errors. | Use the form submission lifecycle, visible pending state, shared bounds, and inline errors. |
| P1 | Settings do not adapt actions to role permissions, while backend org/member/credential mutations require owner/admin. | Show permitted actions; explain read-only/restricted sections and handle API 403 explicitly. |
| P2 | 9–11px badges/helper text, small copy/preset controls, color-only mobile status dots, and pulsing setup indicators create readability/accessibility concerns. Some labels lack matching input IDs; the custom grace toggle suppresses visible focus. | Larger readable text, 44px interaction targets, visible focus, programmatic labels, and text states. Verify contrast in both themes. |
| P2 | Portal editing adds six more segmented sections to the settings navigation. Preview appears below the form until `xl`, and top/bottom publish controls repeat. | Group fields around tasks; show one persistent publish action and an explicit mobile preview mode. |
| P2 | Portal editor builds `/p/...` from the site name, but public portal routes use `Router.portal_slug`. The preview uses sample data and a subset of the live portal. | Resolve real router portal links for the selected site, and label the preview as a sample. |
| P2 | Hardcoded “NDPA Verified,” “hardware-backed” encryption, “zero lost payments,” and instantaneous router deployment claims exceed what these UI responses establish. | Replace with factual copy tied to confirmed saved state and actual scope. Avoid certification/delivery claims without supporting data. |

Reviewed files: [settings route](../../apps/web/src/app/(admin)/admin/settings/page.tsx), [navigation](../../apps/web/src/components/admin/settings/settings-nav.tsx), all six active panels in [settings](../../apps/web/src/components/admin/settings/), [preview](../../apps/web/src/components/admin/settings/portal-preview.tsx), [validation](../../apps/web/src/lib/validation/settings.ts), [API types](../../apps/web/src/lib/api.ts), admin shell/session/layout, and relevant org/credential services and role rules. `paystack-panel.tsx` and the `settings-tabs.tsx` alias have no consumers found in the current source search; confirm before deleting either.

## 3. Information architecture

Keep the six existing tab IDs and URLs so bookmarks remain valid. Simplify visible names:

| Group | Section | Existing tab ID | Scope |
| --- | --- | --- | --- |
| Organization | General | `general` | Current organization |
| Organization | Team & access | `team` | Current organization |
| Payments | Payment providers | `payments` | Current organization |
| Payments | Payment grace | `grace` | Current organization |
| Guest experience | Portal appearance | `portal` | Selected site |
| Guest experience | Notifications | `notifications` | Current organization |

Desktop: compact 208–224px settings rail, simple labels, restrained active state. Remove descriptions and badges from every navigation row; show integration states in their corresponding content. The existing global app sidebar stays intact.

Use available content width to determine layout. If the global sidebar plus settings rail leaves too little room for a useful form, use the compact section selector even on a nominally desktop viewport.

Mobile/tablet: a labeled “Settings section” selector showing the full active section name, with all six choices available. This replaces the horizontally scrolling category row. Changing the selector uses the same navigation and dirty-state logic as desktop.

Navigation should use real links with `aria-current="page"`. Use history push for deliberate section selection so Back returns to the previous section; replace only for normalization. Preserve unrelated query parameters. Invalid/missing tabs resolve to General. Focus the section heading after user-initiated navigation, without stealing focus during background data refresh.

## 4. Layout and visual hierarchy

Desktop structure, inside the existing admin shell:

```text
Settings
Configure <organization name>

Organization          General
  General             Organization-wide settings
  Team & access       Name and organization details.

Payments              Organization name
  Payment providers   [ Current name                         ]
  Payment grace       Used to identify your organization.

Guest experience      Organization details
  Portal appearance   Status       <actual status>
  Notifications       ID           <copyable ID>

                      Related setup (secondary, factual)
                      Payment providers · Sites · Notifications

                      Unsaved changes   [Discard] [Save changes]
```

- One section heading and short description; explicit scope immediately below it.
- Ordinary forms have a readable maximum width around 720–800px. Portal editing can use the full available width for editor plus preview.
- Use 24–32px between sections, 16px within groups, and subtle separators. Cards should identify real groups rather than enclose every label or statistic.
- Use 16px inputs/body copy, 14px secondary copy/navigation, and at least 12px status text. IDs and credential values use monospace.
- Use semantic theme tokens for foreground, muted text, borders, primary, and error. Success/warning variants must have suitable light and dark contrast.
- Remove decorative gradients and pulsing warnings. Use short color/opacity transitions and honor reduced motion.
- Sticky actions sit within the content area, with sufficient bottom padding and mobile safe-area inset. They must not cover inputs, errors, or focused controls.

## 5. Editing contract

Use explicit save/publish for settings drafts. Successful API responses become the saved baseline; edits are dirty only when they differ from that baseline.

| State | Visible behavior |
| --- | --- |
| Loading | Section-shaped skeleton and accessible busy state; no invented defaults presented as saved data. |
| Unchanged | Neutral saved state; Save disabled. |
| Dirty | “Unsaved changes” with Discard and Save changes. |
| Saving | “Saving…”; prevent duplicate submission and editing the submitted form until completion. |
| Saved | Inline success near actions, announced politely; optional toast supplements it. |
| Invalid | Errors next to fields; focus first invalid field on submit. Reveal its group if collapsed. |
| Request failed | Preserve inputs; show retryable error near the action. |
| Restricted | Explain permission requirement; do not offer an action destined to fail. |

Unsaved-change behavior:

- Settings section/site change or editor dismissal: show “Discard unsaved changes?” with Keep editing and Discard changes. Perform the pending navigation only after discard.
- Internal app navigation and Back/Forward must also respect dirty state. Verify the supported Next.js navigation behavior before implementation; do not rely on a settings-link guard alone.
- Browser refresh/close uses `beforeunload` only while dirty. No secrets or credential drafts go into localStorage, URLs, analytics, or logs.
- Keep portal drafts when moving between its internal field groups. Changing site is a separate scope change.
- Enable/disable provider checkout is an immediate discrete action with pending state and explicit impact copy. Confirm disabling only when the saved data shows it is the last enabled, configured live provider. Apply changes after API success.

Prefer validation on blur and submit, with correction feedback after a field first becomes invalid. Attach helper/errors using `aria-describedby` and invalid state with `aria-invalid`. All copy/reveal controls need specific accessible names and clipboard failure feedback.

## 6. Section designs

### General

Show editable organization name first; actual organization status and copyable ID below. Render owner information only when the API supplies it. Move setup links and audit-log link to a quiet secondary area. Remove the readiness percentage and hardcoded verification seal. Optional communications should not look like a blocker.

### Payment providers

Use a compact list: provider name, “Credentials stored / Not configured,” “Test / Live,” “Checkout enabled / Disabled,” and one Configure/Manage action. Put payment rails and extra instructions in the provider editor.

The drawer follows a short sequence: credentials → environment → provider-specific webhook instructions. Prefill safe values from `public_config`. Keep existing secrets masked as stored state; require a new complete credential set for the explicit “Replace credentials” operation because the current PUT contract requires it. Do not imply blank secrets preserve payment credentials.

Paystack/Monnify environment follows recognized key prefixes; show the inferred mode and validate contradictions before submission. OPay uses the explicit environment supported by its API contract, without guessing from the public key. Connect success says “Credentials saved”; it does not say webhook delivery or payments were tested. No Test connection button until an endpoint exists.

Use the returned provider object to refresh shared status. Preserve the legacy Paystack fallback on 404, with consistent environment inference. Do not turn 403/5xx/network failures into “Not configured.”

### Payment grace

Lead with “Temporary internet access” and its enable control. Use an existing accessible primitive or properly labeled native checkbox with visible focus.

Replace three repeated clock cards with stacked fields:

1. Temporary access duration — display minutes, map to `max_duration_sec`.
2. Payment confirmation window — display a human duration, map to `payment_intent_ttl_sec`.
3. Late confirmation window — display days, map to `late_fulfill_days`.

Retain presets as shortcuts without unverified “Recommended” claims. Unit conversion must preserve exact stored values, including non-whole minutes; do not round silently. Resolve current HTML/schema bounds against actual policy behavior before narrowing accepted values. Disabling temporary access must not implicitly disable confirmation windows; explain that distinction after checking the backend policy semantics. Move lifecycle explanation below the form into an optional help disclosure. Success says “Policy saved,” without claiming propagation to every router.

### Portal appearance

Show a prominent labeled site selector and “Applies to portals for this site.” Resolve router links from actual `portal_slug`; if there are several routers, provide their labeled links. If none exist, explain that there is no router portal to open yet.

Group fields as Appearance, Welcome content, Checkout, Support & links, and Terms & privacy. Start with Appearance expanded; keep group labels descriptive and permit more than one group to open. Keep advanced media URLs behind a disclosure. Preserve existing branding fields during edits, including fields without an exposed control; do not silently drop stored values.

Preview stays beside the editor when both have enough space. On narrow screens expose an Edit/Preview control that preserves the draft and restores focus predictably. Label it “Sample preview · unpublished changes” and identify sample plan/session data. Use shared portal components; do not imply all support/legal content is previewed when it is absent.

Use one sticky action bar: Discard and Publish changes. Explain that publication updates the public portal for the selected site. Upload is a separately persisted operation today: verify whether the endpoint also updates branding, and make that timing explicit rather than promising Discard reverses an upload. Disable site switching while an upload/save is in flight, validate file type/size early, and preserve the current image on failure.

### Notifications

Show three channel summaries: SMS, WhatsApp, Telegram. Expand Configure/Edit for the selected channel, keeping unrelated fields out of view. Each editor saves only changed fields for that channel through the existing comms endpoint and updates shared returned status.

Say “Configured,” not “Delivery verified.” Explain blank secret inputs keep stored notification credentials according to the existing contract. Clearing/removing credentials, testing delivery, and displaying the existing WhatsApp URL require contract review; do not create unsupported controls or imply an empty input means unset. Channel copy must describe actual supported events, not aspirational alerts.

### Team & access

Put the member directory first: labeled search, email, role, and actual membership status. “Add member” opens a focused dialog instead of displaying account creation fields at all times.

Default role to Viewer; offer Admin, Cashier, Viewer with short permission descriptions checked against backend authorization. Explain how the provided password is used for new accounts and that existing accounts keep their current password. Treat server role `admin` correctly in API types; `OrgMember` currently lists `manager` instead. Keep historical role handling separate from assignable roles.

Use `crypto.getRandomValues` for generated passwords, with reveal/copy controls and accurate feedback. Clear secret fields after success/dismissal. Do not label passwords temporary unless expiry/change-on-first-login exists. Member removal, role editing, session management, and email invitations remain outside this redesign because the reviewed routes do not provide them.

## 7. Implementation structure and sequence

Keep Go Core as the API boundary. Generic skill advice about Server Actions does not justify changing the current auth/storage architecture for this redesign.

| Step | Deliverable | Likely files |
| --- | --- | --- |
| 1 | Correct misleading copy, provider webhook handling, member/role semantics, and grace submission progress. | Existing panels, `lib/api.ts`, `lib/validation/settings.ts` |
| 2 | Settings section metadata, responsive navigation, scope/header component, and independent section states. | Settings route/nav; new `settings-section.tsx` and `use-settings-resources.ts` |
| 3 | Shared save footer and navigation guard; integrate General and Grace first. | New `settings-save-bar.tsx`, `settings-change-guard.tsx`; general/grace panels |
| 4 | Provider/channel editors, field errors, per-resource refresh, permission-aware actions. | Payments/comms panels; narrowly scoped provider/channel editor components |
| 5 | Site-scoped portal editor, protected switching, responsive preview, single publish action. | Portal panel/preview; portal field-group components |
| 6 | Directory-first team page and add-member dialog; remove obsolete files only after confirming references. | Team panel; new `add-member-dialog.tsx`; legacy aliases/panel |
| 7 | Accessibility/responsive/error-path verification and page design-system override documenting the shipped choices. | `design-system/syntropy/pages/settings.md`, behavior tests, existing web checks |

The resource hook owns saved org/members/providers/comms/sites plus independent loading/error/retry state. Panels own their drafts and mutations; successful results update the owning resource without resetting unrelated drafts. Abort/ignore obsolete requests on org/token/site changes. Separate field editors from resource orchestration; avoid replacing the current large panels with one generic schema renderer or another oversized page.

This can ship on existing endpoints. Any verified contract gap becomes a separately scoped change; do not bundle new invitation delivery, integration health checks, credentials deletion, or policy rules into cosmetic work. Read the installed Next.js guidance required by `apps/web/AGENTS.md` before application code changes.

## 8. Acceptance and validation

- Existing six `?tab=` links work; Back/Forward, invalid tab, and query preservation behave consistently.
- Editing General/Grace/Portal then switching sections, sites, closing a drawer, navigating elsewhere, or refreshing cannot silently lose work.
- Each provider displays/copies its own webhook; test credentials never receive a production-ready label; environment and backend response agree.
- Saving provider/comms/team changes refreshes corresponding shared state without blanking the whole settings page or resetting other drafts.
- Slow/failed requests, empty sites/members, 403, legacy 404, validation failure, and clipboard failure have accurate actionable states.
- Grace cannot double-submit; all number errors are visible and durations round-trip exactly.
- Portal sample preview is identified, publication scope is explicit, and links use actual router slugs. Failed upload/publication preserves editable data.
- Adding a member uses supported roles and truthful account/password copy; generated passwords use cryptographic randomness.
- Complete all tasks using keyboard only. Check screen-reader labels, active navigation, focus restoration, error announcement, and save status.
- Check both themes at 375/768/1024/1440px, 200% zoom, and with reduced motion. No page-level horizontal overflow; 44px controls; body text contrast at least 4.5:1; focus and controls remain visible around sticky bars.
- Add focused behavioral coverage for dirty guards, status refresh, provider webhook/environment handling, and duration conversion. Use the existing test approach; introduce browser coverage only with an appropriate authenticated fixture.
- Run web lint, typecheck, tests, and production build during implementation. Record pre-existing failures separately; the current working tree contains unrelated ongoing work.

Suggested usability check: ask an operator to rename the organization, connect a provider, adjust grace duration, publish one site's portal, and add a Viewer without coaching. Record completion, wrong-scope edits, and uncertainty about saving. Treat this as validation of the proposal, not as research already conducted.

## 9. Design references

Visible, programmatically associated labels underpin accessible forms: [W3C WAI: Labeling controls](https://www.w3.org/WAI/tutorials/forms/labels/).

Pair field-specific correction guidance with clear submission feedback and move focus to the first invalid control when appropriate: [W3C WAI: User notifications](https://www.w3.org/WAI/tutorials/forms/notifications/).

Defer secondary/advanced options while leaving common tasks easy to find: [Nielsen Norman Group: Progressive disclosure](https://www.nngroup.com/articles/progressive-disclosure/).

Local design inputs: [Syntropy master](../../design-system/syntropy/MASTER.md), current semantic tokens, and UI/UX Pro Max form/navigation searches. The layout, labels, scope model, and implementation sequence above are project-specific recommendations based on the reviewed source.

## 10. Implementation and verification

Implemented the six sections, responsive navigation, independent loading/retry, focused credential editors, save/discard feedback, read-only roles, dirty-change guard, exact grace duration editing, and site-specific portal editor. Shipped page rules are in [settings design rules](../../design-system/syntropy/pages/settings.md).

Validation used an isolated local Next.js harness with dummy organization, site, router, provider, and messaging responses; no live configuration was changed. Checked dirty section/site navigation, cancelling Back within settings and to another admin route with the Navigation API disabled, native Back with the API enabled, save pending states, failed-save recovery, provider-specific webhook display, last-live-provider disable confirmation, SMS save refresh, Viewer default, actual router slugs, and portal publication. Checked light/dark desktop layouts, mobile edit/preview, and page overflow at 375, 768, 1024, and 1440px. Corrected an inherited full-viewport preview height and a sidebar flex overflow at tablet width.

Web typecheck, all 104 tests (including seven new settings tests), targeted settings ESLint, and production build pass. Repository-wide lint still reports existing errors outside the settings changes. Full screen-reader testing, a complete keyboard-only usability session, real provider delivery, and operator usability research remain follow-up validation; they are not claimed as completed by these fixture checks.

Theme correction: removed settings-specific button casing, letter spacing, font sizing, and rounded container overrides. Shared app component styles remain authoritative; UX layout and behavior improvements are retained.
