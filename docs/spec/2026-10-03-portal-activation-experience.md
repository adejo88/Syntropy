# Portal activation experience (addendum to voucher-first spec)

Date: 2026-10-03 · Branch: `ui-update` · Parent: `2026-10-03-portal-voucher-first-ui-spec.md`

## Problem

After a guest enters a valid voucher, today's UI (a) shows an "Active" badge
before the device is actually online, (b) auto-redirects to the router login
after a silent 3s countdown, (c) dumps username/password/restore token as the
main event, and (d) ends polling timeouts on a vague sentence with no action.
None of that celebrates the one success moment the portal exists for.

## Screen: Activation card (replaces the voucher form after a successful redeem)

Three visible stages, one card, no other decisions on screen:

1. **Code verified** — ✓ immediately on redeem success. The celebration beat.
2. **Preparing your session** — spinner while the page polls
   `fetchHotspotLogin` (budget unchanged: 15 × 1200 ms). ✓ when credentials land.
3. **Connecting you to Wi‑Fi** — active once credentials exist:
   - Primary action **"Connect now"** (explicit, always enabled).
   - Auto-connect kept but *visible and cancellable*: "Connecting in 3… 2… 1…"
     with a **Cancel** control (no silent defaults). Cancel stops the timer;
     Connect now remains.
   - Fallback credentials collapse behind **"Wi‑Fi doesn't start? Enter these
     manually"** (username, password, session code, copy buttons — the current
     CredRow block, hidden by default).

### States

| State | Trigger | Shown |
| --- | --- | --- |
| preparing | redeem ok, no credentials yet | stages 1✓ 2● 3○ |
| ready | credentials received | stages 1✓ 2✓ 3 + Connect/countdown |
| timeout | poll budget exhausted | "Still activating your session." + **Try again** (re-polls same entitlement) + attendant hint |
| online | captive probe returns `captive: false` while card mounted | green "You're online" + remaining time/data (RFC 8908 fields) + stats link |

### Online confirmation (best-effort, never a guess)

While the card is in `ready`, poll `GET /v1/captive/{slug}?mac=` every 4 s.
Only a real `captive === false` flips to the online state. The "Active" badge
is removed entirely — it previously lied before connection. After the
`connect.html` handoff the browser leaves our page; if the guest returns
(back button), the same probe confirms and celebrates.

## Copy strings

- Stage labels: "Code verified" / "Preparing your session" / "Connecting you to Wi‑Fi"
- Connect CTA: "Connect now"
- Countdown: "Connecting in {n}s — Cancel"
- Timeout: "Still activating your session. This can take a few seconds." / button "Try again" / note "If it doesn't start, the attendant can help."
- Manual fallback trigger: "Wi‑Fi doesn't start? Enter these manually"
- Online: "You're online" + "Enjoy — {duration} left · {data} left."

## Accessibility

- Card root `role="status"` `aria-live="polite"`; stage transitions announced.
- Countdown text `aria-live="polite"`; Cancel is a real button, ≥ 44 px target.
- Manual-credentials expando uses `aria-expanded`; focus stays on the card.

## Telemetry (stub logger)

New events: `connect_tapped` (auto|manual), `autoconnect_cancelled`,
`activation_ready` (ms since redeem), `online_confirmed` (ms since redeem).

## Out of scope

- Intent page (`/p/{slug}/intent/*`) keeps `CredentialsCard` unchanged for now.
- No changes to redeem/poll API contracts.

## Acceptance test

> After typing a correct code, does the guest see exactly one thing happening
> at a time, never get moved without knowing why, and only be told "you're
> online" when it is true?
