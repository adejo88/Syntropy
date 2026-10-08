# Captive Portal Auto-Close Remediation Plan — Apple CNA Post-Voucher Dismissal

- **Date:** 2026-10-07
- **Branch:** `fix/captive-portal-rca-remediation-plan`
- **Scope:** Root cause and remediation for "captive portal browser does not close automatically after voucher redemption" (data-access standards violation).
- **Related docs:** `2026-10-07-captive-portal-e2e-rca-remediation.md`, `2026-09-26-routeros-hotspot-best-practices.md`

---

## 1. Executive Summary

After voucher redemption the captive mini-browser (Apple CNA / Android CaptivePortalLogin) must dismiss
itself and hand the guest to full internet access. Today **Android closes correctly and Apple does not**.
The cause is isolated to one decision in the router-hosted `alogin.html` template served by the API:

> `HotspotALoginHTML` (`services/api/internal/fleet/hotspot_login.go:235`) deliberately skips the
> post-login redirect for Apple user agents (`if (isApple) return;`) and instead renders a
> "Tap Done in the top right corner" page. Apple's CNA only auto-closes when it is navigated to its
> **own captive-probe URL** (`http://captive.apple.com/hotspot-detect.html`) and receives the `Success`
> body. That URL is already available in `$(link-redirect)` — it is skipped only for Apple.

The `dst` pass-through plumbing (probe URL → portal → connect.html → `/login` → `$(link-redirect)`)
was verified correct end-to-end against the live deployment
(`api.syntropy.com.ng/hotspot/lab-gate/{login,connect,alogin}.html`, verified 2026-10-07).

**Remediation is a one-page, vendor-agnostic change:** redirect every client to `$(link-redirect)`
when it is a usable http(s) destination, and demote the "connected / Tap Done" page to a fallback for
the rare case the destination is missing or unsafe. A secondary hardening removes the
`https://www.google.com` fallback destination, which silently drops the native success signal when the
original probe URL was never captured.

## 2. Evidence-Backed Root Cause

### 2.1 Verified live flow (2026-10-07)

| Step | Component | Behavior | Status |
|---|---|---|---|
| 1 | OS probe → MikroTik intercept | Serves router-hosted `login.html` with `link-orig` = device probe URL | ✅ |
| 2 | `login.html` → Gate portal | Carries `&dst=$(link-orig-esc)` and `&link-orig=$(link-orig-esc)` (live, verified) | ✅ |
| 3 | Portal `decodeDestination()` (`apps/web/src/lib/hotspot-login.ts:114`) | Preserves probe URLs; drops portal-origin/NAS-servlet dsts | ✅ |
| 4 | `ActivationCard.connect()` (`apps/web/src/components/portal/activation-card.tsx:170`) | Navigates to `http://10.10.0.1/connect.html?username&password&dst` | ✅ |
| 5 | `connect.html` `synDst()` | Keeps probe dst; POSTs PAP to `$(link-login-only)` | ✅ |
| 6 | RADIUS Access-Accept → `alogin.html` | `$(link-redirect)` = probe URL | ✅ |
| 7 | `alogin.html` JS (`hotspot_login.go:261-289`) | **Non-Apple:** `proceed()` → probe → native auto-close. **Apple:** no navigation, "Tap Done" page | ❌ root cause |

### 2.2 Why Apple never closes

- iOS/macOS close the CNA window when the CNA webview itself lands on the device's probe URL
  (`http://captive.apple.com/hotspot-detect.html`) and reads the `Success` body. There is no other
  deterministic in-page signal; periodic OS re-probes are unreliable while the CNA is open.
- `alogin.html` gates the redirect on `!isApple`, so Apple devices are parked on a static page. The
  portal acknowledges this dead-end itself (`activation-card.tsx:224-229`: *"iPhone / iPad: Tap Done…"*).

### 2.3 Why the Apple exemption exists (history)

Commit `6dff520` replaced an earlier hard-coded redirect target
(`http://connectivitycheck.gstatic.com/generate_204`) with per-device `$(link-redirect)` and excluded
Apple, because `generate_204` was a *dead end on Apple* (204 renders as a blank/error page; iOS's probe
host is `captive.apple.com`, not gstatic). The correct fix — redirect Apple to **its own** probe URL
already carried in `$(link-redirect)` — was never implemented. Commit `8e669e2` restored the `dst`
pass-through plumbing but did not touch the Apple branch.

### 2.4 Secondary defect: google.com fallback erases the success signal

`DEFAULT_HOTSPOT_DESTINATION = "https://www.google.com"` (`hotspot-login.ts:95`) is used as the
post-login `dst` whenever `decodeDestination()` returns empty (guest typed the portal URL directly,
dst round-tripped through the portal, RFC 8910 direct entry). In that path **no** client — Android
included — receives a native success signal; the CNA window shows Google inside the captive browser.

## 3. Goals / Non-Goals

**Goals**

1. G1 — CNA auto-dismisses on iOS/iPadOS/macOS within ~5 s of voucher redemption, with zero user taps.
2. G2 — Preserve the already-working Android auto-close path (`generate_204` via `$(link-redirect)`).
3. G3 — Vendor-agnostic implementation: no UA sniffing on the critical path.
4. G4 — No regression of the auto-connect dedupe (`activation-card.tsx:159-168`) or the Gate↔NAS bounce guard.
5. G5 — Rollback-safe: templates are fetched by URL and can be re-fetched/reverted without touching RouterOS config.

**Non-Goals**

- Walled-garden changes (probe hosts need no pre-auth allowlist; interception is what delivers guests in).
- RFC 8908/8910 CapportAPI work (tracked separately; DHCP option 114 already present in bootstrap).
- Payment (buy/intent) flow logic — it reuses `ActivationCard` and inherits the fix.

## 4. Remediation Design

### 4.1 P0 — Vendor-agnostic success redirect in `HotspotALoginHTML`

**File:** `services/api/internal/fleet/hotspot_login.go` (`HotspotALoginHTML`)

Replace the `isApple` branch with an unconditional, guarded `proceed()`:

```js
var raw = "$(link-redirect)";
var target = null;
try {
  var t = new URL(raw, document.location.href);
  var p = (t.pathname || "").replace(/\/+$/, "") || "/";
  var isServlet = p === "/login" || p === "/status" || p === "/logout"
    || /connect\.html$/.test(p) || /login\.html$/.test(p);
  var isPortal = p === "/p" || p.indexOf("/p/") === 0;
  if (!isServlet && !isPortal && (t.protocol === "http:" || t.protocol === "https:")) {
    target = t.href;               // Apple: captive.apple.com/hotspot-detect.html → "Success" → CNA closes
                                   // Android: …/generate_204 → 204 → CaptivePortalLogin finishes
  }
} catch (e) {}

if (target) {
  window.location.replace(target);           // immediate, no timeout, no UA branch
} else {
  document.getElementById("fallback").style.display = "block";  // static "connected" page (rare)
}
```

Design rules (each maps to a past incident):

- **No `setTimeout` before the redirect.** Navigation is same-window `replace()`; delay only adds time
  in the CNA. (Earlier versions used 2.5–3 s delays to "show the page" — unnecessary.)
- **Keep the servlet/portal guards.** They prevent alogin → `/p/…` → connect.html bounce loops (commit
  `57f93d1` class of bug) and login-page re-entries.
- **Fallback page, not fallback destination.** When `link-redirect` is unusable, show the static
  "You're connected" card (with Done guidance and a manual link) — do **not** invent `google.com`.
- **`<noscript>` meta refresh to `$(link-redirect)`** stays as-is for JS-less CNAs.
- Remove `isApple` detection from the redirect path entirely (G3). UA sniffing remains only in the
  portal's cosmetic copy if at all.

### 4.2 P1 — Retire the google.com fallback destination

**Files:** `apps/web/src/lib/hotspot-login.ts` (`DEFAULT_HOTSPOT_DESTINATION`, `buildHotspotLogin`,
`buildHotspotConnectHref`), `services/api/internal/fleet/hotspot_login.go` (`connect.html` form default).

1. When the portal cannot recover the original `dst`, send the client to connect.html **without** a
   `dst` param. connect.html's form default is `$(link-orig)` — the NAS's own record of what the client
   first requested — which is the probe URL in the captive-entry case. The fallback chain becomes:
   `portal dst → connect.html dst param → $(link-orig) at the NAS → static fallback page`.
   Never `google.com`.
2. `CNA_SUCCESS_URL` (alias export) is deleted or repointed to `""` with the historical comment updated;
   grep callers (`voucher-result.tsx`, `credentials-card.tsx`) during implementation.
3. Guard the loop case: if `$(link-orig)` is itself a `/p/…` portal path (guest typed the portal URL),
   `synDst()` must return `""` instead of `$(link-orig)`, and the alogin fallback page renders. This
   path never auto-closes (no probe exists) — the Done guidance is the correct terminal UX there.

### 4.3 P1 — Test updates

| Test | File | Change |
|---|---|---|
| Golden alogin asserts unconditional `proceed()` and absence of `isApple` gate on redirect | `services/api/internal/fleet/hotspot_login_test.go` | Update assertions; add case `link-redirect = http://captive.apple.com/hotspot-detect.html` |
| connect.html `synDst` portal-path guard returns `""` | same file | New case |
| `buildHotspotLogin` emits no dst when destination unknown (no google default) | `apps/web/src/lib/hotspot-login.test.ts` | Update `DEFAULT_HOTSPOT_DESTINATION` expectations |
| Golden `.rsc` bootstrap (template URLs unchanged) | `services/api/internal/fleet/testdata/golden/*.rsc` | No change expected; re-run to confirm |

### 4.4 P2 — Observability of the dismissal hop

The redirect happens on the NAS, outside portal telemetry. Add a best-effort
`navigator.sendBeacon()` in alogin.html to the already-walled-gardened API
(`syntropy-api` walled-garden entry) recording `{identity, ua-class, had_target, ms}` before the
redirect, so ops can measure real-world dismissal outcomes. Strictly optional; the portal's existing
`online_confirmed` latency event (`activation-card.tsx:139-150`) remains the primary SLO signal.

## 5. Rollout Plan

1. **Deploy API** (serves `api.syntropy.com.ng/hotspot/*`). No schema, no RouterOS config changes.
2. **Verify served templates:** `curl -s https://api.syntropy.com.ng/hotspot/lab-gate/alogin.html`
   shows unconditional `proceed()`; then confirm per-site slugs.
3. **Refresh NAS templates** (routers fetch every 6 h via `syntropy-hotspot-html` scheduler, golden
   `.rsc:241`): force with `/system script run syntropy-hotspot-html` over WG/API for lab router;
   other sites converge on their own schedule. Verify on-router: `/file print where name~"alogin"`.
4. **Bench verification** (Section 6 matrix) on the lab router before wider sites.
5. **Web deploy** follows for the P1 destination change; web and API can ship independently (API fix
   alone achieves G1/G2).

## 6. Verification & Acceptance Criteria

**Primary AC (G1):** iPhone (iOS 17/18), joined to the hotspot, redeeming a voucher end-to-end →
CNA window closes by itself ≤ 10 s after tapping *Connect to Wi-Fi*, with zero manual taps.

### 6.1 Device × path matrix

| Device / OS | Entry | Expected post-redeem behavior | Pass criterion |
|---|---|---|---|
| iPhone (CNA) | Wi-Fi join → probe intercept | alogin → `captive.apple.com/hotspot-detect.html` → `Success` | CNA self-closes ≤ 10 s |
| iPad (CNA) | same | same | CNA self-closes |
| macOS Safari (CNA) | same | same | window self-closes |
| Android 12–15 (CaptivePortalLogin) | probe intercept | alogin → `generate_204` → 204 | login activity auto-finishes |
| Windows 11 | `msftconnecttest.com` intercept | redirect to probe URL | "Sign in" toast clears; browser lands normally |
| Any device, no-JS / feature phone | same | `<noscript>` meta refresh to `$(link-redirect)` | client reaches probe/destination |
| Guest typed portal URL directly (dst absent) | direct entry | fallback page with Done guidance | **no** google.com inside CNA; no loop; static page renders |
| Second redeem, same tab | re-entry | `alreadyAttempted` dedupe holds | no connect/portal bounce loop |
| Restore-token / paid-by-phone path | recovery flows | same as voucher path | auto-close works |
| Desktop browser (Chrome/Firefox on LAN, post-auth) | direct portal visit | normal portal UX | unaffected |

### 6.2 Regression gates

- `go test ./internal/fleet/...` (golden HTML + rsc) and web vitest for `hotspot-login.ts` green.
- Portal events observable: `activation_ready` → `online_confirmed` latency unchanged or improved on bench.
- Apple fallback page still renders correctly if `link-redirect` is stripped (unit-simulated).

## 7. Rollback Strategy

- **API revert** to previous image reverts served `alogin.html`; routers re-fetch on the 6 h scheduler
  (or immediate `/system script run syntropy-hotspot-html`). Worst-case exposure window ≤ 6 h.
- **Router-side hotfix without API revert:** re-fetch previous file content is not retained on the NAS;
  therefore API rollback is the single rollback lever (by design — NAS holds no template history).
- No firewall, walled-garden, RADIUS, or database changes are touched by this plan, so no
  `syntropy-rollback` scheduler interaction.

## 8. Risks & Mitigations

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Redirect lands before RADIUS/firewall fully opens path (probe unreachable) → blank page in CNA | Low | Medium | Probe URL is the exact URL the device probed seconds earlier; reachability is implied by successful Access-Accept. Fallback page retains Done button. |
| `hotspot-detect.html` blocked by upstream WAN filtering | Low | Medium | Same fallback page; also visible in `sendBeacon` (P2) telemetry as `had_target=false`-style outcome. |
| Redirect loop alogin ↔ portal | Low | High | servlet + `/p/` guards retained in both `alogin.html` and `synDst()`; covered by regression matrix rows. |
| Older Apple CNA versions ignore in-page redirect | Low | Medium | This is the canonical mechanism (UniFi/Meraki pattern); `<noscript>` refresh + Done fallback remain. |
|google.com fallback removal changes UX for dst-less entries | Medium | Low | Fallback page replaces it; acceptance row added for direct-entry path. |

## 9. Implementation Checklist

- [ ] P0 `hotspot_login.go` — unconditional guarded `proceed()`; remove `isApple` gate; static fallback page (G1–G3)
- [ ] P0 golden test updates (`hotspot_login_test.go`) incl. Apple probe-URL case
- [ ] P1 `hotspot-login.ts` — drop `DEFAULT_HOTSPOT_DESTINATION` google.com; empty-dst connect handoff; remove `CNA_SUCCESS_URL` alias
- [ ] P1 `synDst()` portal-path guard returns `""`; connect.html fallback stays static
- [ ] P1 web test updates; grep and migrate `CNA_SUCCESS_URL` callers
- [ ] P2 optional `sendBeacon` alogin telemetry
- [ ] Deploy API → verify live template → force lab router template refresh
- [ ] Run Section 6.1 matrix on bench (iOS + Android + Windows minimum)
- [ ] Update `docs/ops/router-debug-runbook.md` with the verification commands
- [ ] Close the loop: record bench evidence (screenshots of CNA auto-close) in this doc's addendum
