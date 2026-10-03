# Portal UI spec — voucher-first captive portal

Date: 2026-10-03
Branch: `ui-update`
Status: Draft for product-owner review
Supersedes: the tabbed VOUCHER/BUY PLAN layout in `apps/web/src/app/(portal)/p/[slug]/page.tsx`

---

## 1. Goals / non-goals

### Goals

- A guest holding a paper voucher gets online with **one decision**: type the code, tap connect.
- Buying a plan becomes a **deliberate navigation**, never the default view.
- Cut every element that asks the guest to decide before they have acted (tabs, mode
  toggles, up-front phone gate, promo field).
- Survive the reality of the channel: handwritten codes, low-end Android, a Wi-Fi
  link that does not yet pass traffic, browsers with no reliable back button.

### Non-goals (unchanged by this spec)

- Payment backends and the intent lifecycle (`/v1/portal/intents`, `/confirm`,
  provider checkout URLs, handoff token storage in `apps/web/src/lib/handoff.ts`).
- The branding API contract (`PortalBranding` in `apps/web/src/lib/api.ts`) — all
  org-configurable strings/colors below still come from it; nothing is hardcoded.
- The captive handoff protocol: RouterOS splash params (`mac`, `ip`, `link-login`,
  `dst`, `link-orig`), RFC 8908 state probe (`/v1/captive/{slug}`), PAP
  auto-connect via `CredentialsCard`/`submitHotspotLogin`.
- Voucher issuance formats (admin side, `crockford` charset — see
  `apps/web/src/lib/validation/voucher.ts`).
- The stats page (`/p/{slug}/stats`) and intent page
  (`/p/{slug}/intent/[intentId]`) keep their current contracts; only their entry
  points change.

---

## 2. Information architecture

### URL shape

| Route | Screen | Notes |
|---|---|---|
| `/p/{slug}` | Voucher screen (default) | Splash handoff target; unchanged params. |
| `/p/{slug}?code=XXXX` | Voucher screen, code prefilled | QR/deep-link param (§4). |
| `/p/{slug}/buy` | Buy page | Hidden entirely when `branding.enable_online_payment === false`. |
| `/p/{slug}/intent/{intentId}` | Checkout handoff | Unchanged; only reached from `/buy`. |
| `/p/{slug}/stats` | Session stats | Reached from the connected banner; unchanged. |

Rationale for a real route (`/buy`) instead of a client-side tab: the guest's
back button, even an unreliable one, and share/autocomplete behavior work in the
screen's favor; the voucher screen never ships plan-fetching code on the critical
path, which matters on a link that starts dead.

### Before → after element map

| Current element (today's `page.tsx`) | New location | Reason |
|---|---|---|
| `PortalTabStrip` (VOUCHER \| BUY PLAN) | **Deleted** | A choice demanded before any action; Hick's violation. |
| `VoucherRedeem` card | **Voucher screen**, sole content | The single task. |
| Restore-session expando (inside `VoucherRedeem`) | **Voucher screen**, same progressive disclosure | Already correct: hidden until asked for. |
| Auto restore-token redemption (`localStorage` `syntropy_restore_{slug}`) | **Voucher screen**, unchanged | Silent return visits skip the screen entirely. |
| Phone-number gate card | **Buy page**, moved *after* plan selection (Step 2 sheet, §3.2) | Blocks nothing on the voucher path; still needed for receipt/restore on buy path. |
| "Already paid? Connect this phone" recovery | **Voucher screen**, inside the restore expando (as a phone mode, §3.1) | It is session recovery — same intent family as restore. |
| Promo code field | **Buy page**, Step 2 sheet (optional, collapsed) | Only meaningful against a chosen amount. |
| Fulfillment tiles "THIS DEVICE / AS VOUCHER" | **Buy page**, Step 2 sheet, after plan tap | Deliberate choice late in funnel; default `session` visible and changeable. |
| Payment-method chooser (`showChooser`) | **Buy page**, Step 2 sheet (only when >1 method) | Fewer methods → never shown. |
| Category filter chips + grouped `PackageCard` list | **Buy page** | Plans live here only. |
| Empty state "NO ACTIVE PLANS AVAILABLE" | **Buy page** | On voucher screen it is invisible irrelevance (this is the current real state at `/p/main`). |
| RFC 8908 seamless-return banner (`data-testid="captive-state-banner"`) | **Voucher screen top**, display-only | Correct today; keep. |
| `CredentialsCard` success block + provisioning loader | **Voucher screen**, replaces form after success | The reward state. |
| FAQ accordion | **Voucher screen bottom**, cut from 3 questions to 2 | Each answer must point at the one action. |
| `ContactHelp` attendant card | **Voucher screen bottom** | The counter attendant is the real support channel for vouchers. |
| `SocialFooter` | **Buy page footer only** | Marketing noise on the emergency screen; kept where browsing mood exists. |
| NDPA footer (`PortalChrome`) | Both screens, unchanged | Compliance copy stays. |

Decision counts (the acceptance test made numeric):

| Screen | Decisions asked | Irreducible because |
|---|---|---|
| Voucher screen | **1** — the code | Paste/restore/help are links, not choices between paths. |
| Buy page, initial | **1** — which plan | Phone/mode/method appear only after the plan tap. |
| Buy Step 2 sheet | **≤3**, in fixed order (phone → delivery → method) | Each only renders when it applies. |

---

## 3. Screen-by-screen spec

Layout: mobile-first, content column max-width 430px, centered; 360px is the
minimum design width. Tablet (≥744px): same single column, no multi-column
reflow — the portal is a phone artifact. All cards keep the current flat
`rounded-none border bg-card` visual language; accent color from
`branding.accent_color` via `portalAccent()`; header chrome (`PortalChrome`:
site name, logo, banner, amenities, announcement) is unchanged on both screens.

### 3.1 Voucher screen (default, `/p/{slug}`)

Top-to-bottom order:

1. `PortalChrome` header (unchanged).
2. Seamless-return banner — only when `captive.captive === false` (device already
   has a live session). Existing `captiveBannerText()` copy:
   `"You're connected — 45m left · 1.2 GB data left."` + `VIEW DATA STATS` link to
   `/p/{slug}/stats`. The redeem form stays below it; banner never gates it.
3. Success block (when `access` present): `CredentialsCard` exactly as today
   (auto-connect POST to the NAS, copyable username/password, restore token
   handling). Titles: `"Session restored"` / `"You're ready to connect"`.
4. Provisioning block (activation pending): see state machine below.
5. **The voucher card** — the only interactive element:

```
Heading:    Voucher access
Sub:        Enter the code from your ticket to get on the Wi‑Fi.

[ VOUCHER CODE                      ]     ← single input, autofocus on desktop keyboards;
                                               no autofocus on phones (keyboard covering
                                               the page hides the error line).
[ PASTE ]  (right-aligned, above input)

[  ⏻ CONNECT TO WI‑FI                ]     ← full-width primary button, min-height 48px

No code? Enter a phone number instead ▾     ← expando, contains BOTH:
    · restore-token field (was "Have an active session? Restore session")
    · phone field + "Already paid? Connect this phone" (recoverRouterLogin)
No ticket at the counter? → Buy a Wi‑Fi plan  ← link, styled as secondary text, to /buy
```

Copy strings (verbatim, lift into React):

```
"Voucher access"
"Enter the code from your ticket to get on the Wi‑Fi."
"Voucher code"
"CONNECT TO WI‑FI"
"Connecting…"
"Code pasted from clipboard"
"No code? Enter a phone number instead"
"No ticket at the counter? Buy a Wi‑Fi plan"
"Restore code or voucher code"
"Already paid? Connect this phone"
"Checking payment…"
```

Error strings — replace the generic set in `sessionErrorMessage()` where guest
copy exists; the typed code must never be cleared on error:

```
VOUCHER_NOT_FOUND → "We can't find that code. Check it against the ticket — O and 0, I and 1 are easy to mix."
VOUCHER_USED      → "That code has already been used. Ask the attendant for a new one, or buy a plan."
SESSION_EXPIRED   → "Your session ended. Enter your voucher code again, or buy a plan."
PROOF_INVALID /
RESTORE_INVALID   → "That restore code doesn't work any more. Enter your voucher code instead."
network failure   → "We couldn't reach the Wi‑Fi office. Wait a few seconds, then tap connect again."
```

Rendering rule: errors appear as one line under the input, in `text-destructive`
with an icon (no color-only signaling, matching today's `role="alert"` block).
The input keeps its content and re-focuses.

**Input normalization spec** (extends `redeemVoucherSchema`, which already does
`trim → strip [\s-] → uppercase → min 4`):

- Add a Crockford alias pass before submit, applied only to the alias-free
  alphabet used by voucher issuance (`voucherFormatSchema` charset `crockford`
  excludes `I L O U`): `O→0`, `D→0`, `I→1`, `L→1`, `U→V`, `Q→0`? — **only O, I, L, U**
  mappings; every mapping is collision-free because printed codes cannot contain
  the excluded characters. `S→5` and `B→8` are **forbidden** (both are valid in
  non-crockford formats).
- Display keeps what the guest typed; normalization applies to the submitted
  value. If the alias pass fixed ≥1 character, the success/error path is
  unchanged; no guest-facing jargon about charsets.
- `autoCapitalize="characters"`, `spellCheck={false}`, `enterKeyHint="go"`,
  `inputMode="text"` stay as today; add `pattern` hint only, no masking.
- Paste path (`handlePaste`) unchanged, then normalization pass.

**Primary button state machine** (supersedes the scattered booleans):

```
idle ──tap──▶ validating ──schema fail──▶ error(code kept)
validating ──POST /v1/portal/redeem ok──▶ redeeming
redeeming  ──res.ready && user && pass──▶ success (CredentialsCard, autoConnect)
redeeming  ──no creds yet (ready=false)─▶ activating
activating ──poll fetchHotspotLogin ≤15× @1200ms, creds appear ─▶ success
activating ──polls exhausted─────────────▶ pending ("Voucher accepted — one more moment…" + RETRY)
redeeming  ──API error───────────────────▶ error(code kept, single retry hint)
```

The `activating` view (highest-anxiety moment — spec'd fully):

```
Spinner + "Activating your Wi‑Fi…"
Sub:        "This takes a few seconds. Keep this page open."
Then, at success, CredentialsCard already handles the NAS redirect.
If the browser didn't bounce automatically (autoConnect blocked):
"Tap connect one more time" + visible [ CONNECT ] fallback (same submitHotspotLogin path).
```

6. FAQ accordion — 2 items, each answering one question with the one action:

```
Q: "How do I connect?"      A: "Enter the code from your ticket and tap Connect to Wi‑Fi. Keep this page open until the Wi‑Fi icon goes live."
Q: "My code doesn't work."  A: "Check capital letters are not needed — just type what you see. If it still fails, the attendant at the counter can reissue, or you can buy a plan yourself."
```

(Deleted: "Can I use my plan on multiple devices?" — belongs on the buy page plan
detail or dropped entirely.)

7. `ContactHelp` attendant card — unchanged behavior (Call desk / WhatsApp / SMS),
   copy `NEED HELP OR CASH VOUCHER?` retained. It is the human fallback for the
   default error path and must stay above the FAQ.

### 3.2 Buy page (`/p/{slug}/buy`)

Initial view = plans only. No phone field, no tiles, no promo box until a plan
is tapped.

```
Header:      (PortalChrome, same as voucher screen)
Title row:   ← Enter voucher code        ← secondary link back to /p/{slug}
Heading:     Buy a Wi‑Fi plan
Sub:         Pay with bank transfer or card. You're connected right after payment.

[plan cards …]
```

Plan list rules (Hick's law inside the list):

- Sort by **duration ascending, then price ascending** (shortest/cheapest first —
  the impulse entry point for a guest without a ticket).
- Group via existing `groupPackages()`/`packageGroup()`; group order: shortest
  duration group first.
- **Max 3 visible cards per group** initially, then `SHOW ALL (n)` text button.
  Categories chips row is deleted — with groups sorted and capped, filters add a
  decision instead of removing one.
- One card may carry `"MOST POPULAR"` only if `branding` supplies no better
  signal; replace today's arbitrary `featuredId = items[1].id` with the plan
  flagged in a (future) admin setting — until that exists, **no badge** (no
  silent marketing defaults).
- Card content unchanged (`PackageCard`: name, price ₦, duration, quota,
  rate-limit, FUP where present). CTA label per card: `PAY & CONNECT` (it is the
  only action).
- If `enable_online_payment === false` OR `methods.length === 0`: the page must
  still exist but show the empty-state (§3.4 `plans-empty`) and the buy links
  elsewhere are hidden server-side of the render (fetches still guard: `/buy`
  shows `"Online payment isn't enabled here yet. Ask the counter for a voucher
  ticket."` + back link).

Step 2 sheet (opens on plan tap; a bottom sheet on mobile, inline card ≥744px):

```
Title:       {{plan.name}} — ₦{{price}}
Order, each rendered only when it applies:
 1. Phone   (required, 11 digits starting 0)   ← prefilled from localStorage
                                                       `syntropy_portal_phone` when present,
                                                  always shown in the field, edit-visible.
    hint:    "Used for your receipt and to restore this session later."
 2. Delivery — two tiles, default `THIS DEVICE` (selected state is explicit, not silent):
    THIS DEVICE   Connects automatically          (fulfillment: "session")
    AS A VOUCHER  Get a code for another device   (fulfillment: "voucher")
 3. Payment method — shown only when methods.length > 1; first method pre-selected,
    selected state visible (label text + border + check icon, not color alone).
 4. Promo code — collapsed line: "Have a promo code? Add it" → expands optional field.
    hint: "A valid code changes the amount on the bank page."

[ PAY NOW ]     ← disabled until phone valid; never hidden, so the guest sees what remains
[ cancel ]      ← returns to plan list, sheet state discarded
```

- Validation messages reuse the current progressive hints (`"8 of 11 digits entered"`
  style) verbatim from today's `phoneHint` logic.
- `PAY NOW` → `createIntent({package_id, router_slug, provider, phone, mac_address,
  client_ip, link_login, dst, fulfillment, promo_code})` — exact payload already in
  `api.ts`; then non-mock `checkout_url` → `window.location.assign`, else
  `/p/{slug}/intent/{id}` preserving `window.location.search` (unchanged).
- Voucher-delivery purchases: after `/intent` confirms with a code, show the code
  as copyable text plus a `USE IT NOW` link to `/p/{slug}?code=…` (closes the loop
  back to the single-task screen).
- Social footer and FAQ (multi-device question, if kept) live at the bottom of
  this page only.

### 3.3 Credentials / success card

`CredentialsCard` contract unchanged. Additions for the redesign:

- When `access.restored` is true on first paint (silent auto-restore), the card's
  description stays `"Connecting you on the router with your remaining time."` —
  the guest makes zero decisions on a return visit.
- Re-display rule: if the guest navigates `/buy → back` mid-session, the voucher
  screen shows the credentials card (state lifted to a client store or re-derived
  from the restore token), never the redeem form.

### 3.4 State inventory

| State | Screen | Trigger / detection | Render | Exit |
|---|---|---|---|---|
| `boot-loading` | Voucher | first paint, before captive probe returns | skeleton card, header real | probe settles (~300ms budget) |
| `connected-banner` | Voucher | `captive.captive === false` | banner + stats link, form still below | redeem/buy unaffected (display-only) |
| `auto-restored` | Voucher | `redeemRestoreToken` succeeds from localStorage | CredentialsCard `Session restored` | — |
| `idle` | Voucher | default | voucher card | — |
| `validating` | Voucher | submit, schema fail | inline one-line error, code kept | fix input |
| `redeeming` | Voucher | POST in flight | button spinner `"Connecting…"` | response |
| `activating` | Voucher | redeem ok, creds pending | spinner block §3.1, 15×1200ms poll | CredentialsCard |
| `pending` | Voucher | poll exhausted | `"Voucher accepted — one more moment…"` + RETRY (re-polls) | CredentialsCard / error |
| `error` codes | Voucher | API error | per-code copy table §3.1, code kept | retry |
| `buy-loading` | Buy | `fetchPackages` in flight | 3 skeleton cards | response |
| `plans-empty` | Buy | `items.length === 0` **(real state today)** | `"No plans are on sale here right now."` + `"Ask the counter for a voucher ticket."` + back link | — |
| `payment-off` | Buy | `methods.length === 0` | copy above §3.2 | — |
| `api-offline` | Both | fetch fail / non-2xx | voucher: form stays usable, network error on submit; buy: `"Couldn't load plans — RETRY"` card | retry |
| `session-already-active` | Voucher | redeem returns `restored: true` | CredentialsCard `Session restored` | — |
| `captive-no-portal` | n/a | splash never fired | out of scope (RouterOS side); portal cannot render if unreachable — note as accepted risk | — |

---

## 4. Navigation spec

- **Voucher → Buy**: one text link inside the voucher card ("No ticket at the
  counter? Buy a Wi‑Fi plan"). Not a button — it must not compete with CONNECT.
  Hidden when `enable_online_payment === false`.
- **Buy → Voucher**: explicit link at the top of `/buy`: `"← Enter voucher code"`.
  Never rely on browser back: captive-portal browsers (in-app WebViews, iOS
  captive sheets) give no usable back, so **every exit is a visible link** on
  both screens, and no screen is reachable only via back-navigation.
- **RouterOS splash entry**: unchanged `?mac=&ip=&link-login=&dst=&link-orig=`
  params; they are preserved across voucher→buy→intent hops (today only the
  intent hop preserves them — spec: append `window.location.search` when
  building the `/buy` href too).
- **QR on paper vouchers**: encode `https://{portal}/p/{slug}?code={VOUCHER}`.
  On load, `?code` is normalized (§3.1 rules) and prefilled into the input, and
  the guest still taps CONNECT — prefill is visible, never auto-submitted (no
  silent defaults). After a successful redeem the `?code=` param is stripped
  from history to keep reloads honest.
- **Return flow after payment**: provider checkout → `/p/{slug}/intent/{id}` →
  credentials. If `fulfillment === "voucher"`, the intent page's code display
  gains the `USE IT NOW → /p/{slug}?code=…` link.
- Deep links must 404-proof: unknown `/p/{slug}/*` children fall back to the
  voucher screen.

---

## 5. Accessibility & text

- Input text **≥16px** (iOS no-zoom guarantee) — today's `text-base md:text-lg`
  qualifies; error hints must go from `text-[11px]` to **min 13px**, labels stay
  uppercase but ≥12px. Guest-facing copy at sentence case for the reading line
  (uppercase only on buttons/chips).
- Primary CTA contrast ≥4.5:1 against `bg-primary` after `portalAccent()`
  validation; the spec's "≥1.2" refers to the button's touch-area ratio vs body
  text line-height rhythm — practical rule: **button ≥48px tall, full-width**.
- Touch targets ≥44×44px for PASTE, links, tiles (expand invisible padding, not
  just visual size).
- Focus order = reading order per screen; Step 2 sheet traps focus and returns
  it to the tapped card on close; `PAY NOW` disabled state must be announced
  with its reason (`aria-describedby` → phone hint).
- Screen readers: status text always pairs icon + word ("Connected", "Failed") —
  no color-only or icon-only signaling anywhere.
- Language: no jargon strings — banned guest-facing words: *intent, entitlement,
  MAC, CoA, RADIUS, restore token* (use "session code" in the one place the
  restore field needs a label).
- Reduced-motion: ping/spinner animations respect `prefers-reduced-motion`
  (static icon fallback).

---

## 6. No silent defaults (register)

Every value the portal picks for the guest, all visible + changeable:

| Default | Where | Visible as | Change mechanism |
|---|---|---|---|
| Saved phone number | Buy Step 2 | prefilled input | edit field |
| Delivery = `THIS DEVICE` | Buy Step 2 | selected tile, explicit border+check | tap other tile |
| Payment method = first enabled | Buy Step 2 | selected chip | tap another |
| Prefilled `?code=` from QR | Voucher screen | input content | edit/clear |
| Promo code = empty, collapsed | Buy Step 2 | closed one-liner | expand |
| Voucher screen (not buy) as landing | routing | the screen itself | tap buy link |
| Saved phone persistence | `localStorage` | — | documented in hint line "Used for your receipt…" + never shown anywhere else; acceptable per NDPA footer copy |

The old behavior where `branding.default_tab === "plans"` could make plans the
landing tab is **reinterpreted**: it now makes `/buy` the landing route (a
visible redirect, still a site-level opt-in — never a guest-level surprise).

---

## 7. Instrumentation (minimal set)

One event per funnel edge; each answers exactly one decision-relevant question.

| Event | Payload (non-PII) | Question it answers |
|---|---|---|
| `voucher_screen_view` | slug, referrer (splash/qr/direct), had_restore_token | Does voucher-first match actual traffic mix? |
| `redeem_attempt` | slug, normalized-length, alias_fixed_count, via_qr | Are handwritten-code errors real, and does alias normalization help? |
| `redeem_success` | slug, ms_to_ready | Time-to-connect: the single KPI of this screen. |
| `nav_to_buy` | slug, minutes_since_screen_view | Are ticket-less guests finding the buy path? |
| `plan_selected` | slug, package_id, price_kobo | Hick's check: does the tap distribution match the 3-card cap? |
| `step2_completed` | fulfillment, provider, promo_used | Is delivery/method friction killing checkout? |
| `intent_confirmed` | intent age, fulfillment | End-to-end buy conversion. |
| `activation_timeout` | slug, ms | Is the 15×1200ms poll budget right? |

Transport: none exists today (`api.ts` has no telemetry calls) — implement as
fire-and-forget `POST /v1/portal/events` (new endpoint, batchable, no auth,
rate-limited like existing portal routes) or a stub logger first. Flagged in
open questions.

---

## 8. Migration & risk notes

- **Splash URLs**: RouterOS bootstrap scripts already point at `/p/{slug}?mac=…`
  — unchanged; no router reprovisioning needed.
- **Bookmarked/handoff URLs**: `/p/{slug}` renders the new screen; the old
  `?tab=voucher|plans` query is ignored (a redirect `/p/{slug}?tab=plans` →
  `/p/{slug}/buy` is client-side only; there is no `middleware` today and adding
  one for this is not worth it — the redirect lives in the page component).
- **`branding.default_tab`** keeps its wire value for admin compatibility; the
  portal reinterprets it (§6). No admin UI change in this milestone.
- **Rollout**: ship behind `PortalBranding` — reuse the existing
  `theme_preset` field or add `portal_layout: "tabs" | "voucher_first"` (default
  `"tabs"`) so per-site rollback needs only an admin toggle + redeploy-free
  config. Recommended: add the field; it is one enum on an API already shaping
  all portal copy.
- **Risk — `/buy` dead-end when plans empty**: the live site `/p/main` today has
  zero active plans. With plans behind a navigation, an owner who forgets to
  publish plans also hides all payment paths. Mitigation: the empty state must
  name the attendant action (spec'd §3.4 `plans-empty`), and admin onboarding
  docs (`docs/`) call out the flag.
- **Risk — QR param abuse**: `?code=` makes enumerated links; redeem is already
  guarded by rate limiting in the API (`h.rl`) and codes are bearer secrets —
  acceptable; never auto-redeem prefilled codes.
- **Risk — clipboard permission on captive WebViews**: `handlePaste` may throw;
  existing toast fallback ("Clipboard access was not permitted") already covers
  it; manual typing remains the primary path (spec never assumes paste works).

---

## 9. Open questions (with recommendations)

1. **Alias normalization client-side or server-side?** — Recommend client-side
   pre-submit pass (spec §3.1), server unchanged; keeps `redeem` strict for
   anti-abuse and lets us measure `alias_fixed_count` before deciding to move it
   into the API.
2. **Does the phone gate need to exist at all on the buy path?** — Recommend
   keep (receipt + `recoverRouterLogin` depend on it) but confirm with ops that
   WhatsApp receipt delivery is live for all sites before Step 2 copy promises
   it.
3. **`portal_layout` per-site flag: new branding field vs. repurposing
   `theme_preset`?** — Recommend new explicit enum field; theme is already
   overloaded by `PortalChrome`.
4. **Telemetry transport** — Recommend the stub logger first (server logs),
   real `/v1/portal/events` endpoint only if `redeem_success` timing can't be
   derived from existing API logs.
5. **Paper-voucher QR printing**: does the voucher-print format (admin
   `issueVoucherBatch`) need a QR field in the printed ticket now? — Recommend
   yes, include `?code=` QR in the ticket template this milestone; the flow
   degrades gracefully to manual typing without it.

---

## Acceptance test (single sentence, for reviewers)

> Can a guest holding a paper voucher get online without ever making a decision
> this spec did not intend for them to make?

Every screen, state, and link above must pass that question; any element that
fails it is cut in review, not defended.

---

## 9. Implementation notes (2026-10-03, branch `ui-update`)

Two deviations from the drafted spec, resolved during implementation:

1. **Alias pass runs *after* failure, not pre-submit (§3.1, OQ1).** The raw
   sanitized code is POSTed first; only on `VOUCHER_NOT_FOUND` does the client
   retry once with the O→0 / I→1 / L→1 / U→V alias map. Reason: some venues
   issue special (non-Crockford) codes that legitimately contain I, L, O or U;
   a pre-submit rewrite would silently corrupt those. `alias_fixed_count` is
   still tracked on the successful retry, so OQ1's measurement goal is met.
2. **No `portal_layout` rollback flag (OQ3).** Voucher-first is the only
   layout; per-site dual-layout rendering was judged a backwards-compat shim
   that doubles the state matrix. Sites that previously landed on plans keep
   working via a visible redirect: `branding.default_tab === "plans"` (and
   legacy `?tab=plans` URLs) redirect to `/p/{slug}/buy`. Rollback is a code
   revert, not a toggle. Two exceptions implemented in review: a deep link
   carrying `?code=` never redirects (the guest's prefilled voucher wins), and
   the buy page's back link uses `?tab=voucher` so an explicit guest choice
   overrides the site-level plans-first default (otherwise the loop is
   inescapable on `default_tab: "plans"` sites).
