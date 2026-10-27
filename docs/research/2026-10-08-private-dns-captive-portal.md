# Private DNS (DoT) vs the Captive Portal — Why "Portal Works, Redeem Works, Then No Internet"

- **Date:** 2026-10-08
- **Scope:** Online research into Android Private DNS (DNS-over-TLS) behavior on captive-portal networks, mapped against the Syntropy hotspot, and the operator options. **No code changes** — analysis only.
- **Companion docs:** `2026-10-08-captive-portal-standards-device-agnostic.md`, `docs/ops/router-debug-runbook.md`

---

## 1. Executive Answer

The reported behavior is the textbook interaction between **Android Private DNS (strict mode)** and
any captive portal, and Syntropy's network is behaving as designed at every step:

1. **While captive (pre-auth):** Android applies Private DNS **only to validated networks**. On an
   unvalidated (captive) network it uses the plain network DNS — which is the router's
   intercepted resolver — so the splash appears and voucher redemption works normally.
2. **After login:** the network validates, Android switches the connection to **strict Private
   DNS** and opens DoT (TCP 853) to the user's chosen resolver — which the hotspot firewall
   **resets immediately** (`syntropy-reject-dot`). Strict mode never falls back to plaintext: the
   AOSP validator reports `PRIVATE_DNS_BROKEN`, and what happens next depends on the device's
   NetworkStack — newer mainline stacks bypass to plaintext (internet works, maybe a
   notification); others keep the network marked invalid ("connected, no internet") or surface
   OEM strings like **"Private DNS not supported on this network."** That variance is why some
   devices recover and some don't.

The firewall behavior is deliberate and matches industry practice: a **TCP RST** (not a silent
drop) makes the DoT failure instantaneous so compliant stacks fall back fast; a silent drop would
mean 5–15 s timeouts per lookup. The full current mitigation set is already deployed: RST on
TCP/853, drop on UDP/853 (DoQ), TLS-SNI blocks for the major DoH providers, the
`use-application-dns.net` canary block (Firefox disables its auto-DoH when it sees it), and the
splash-page copy telling Android users to set Private DNS to **Automatic**.

The one genuine design decision left on the table is **allowing TCP/853 outbound for
authenticated clients only** (§5), which makes strict-mode users work post-login at the cost of
bypassing the network resolver. Everything else is device-side.

## 2. Private DNS Modes and Their Captive-Portal Behavior

Android 9+ Private DNS implements the two RFC 8310 privacy profiles over DNS-over-TLS:

| Mode | What Android does | On a captive network | After voucher login (853 RST'd) |
|---|---|---|---|
| **Off** | plaintext DNS to the network resolver | portal + internet work | works |
| **Automatic** (opportunistic) | tries DoT to an auto-discovered provider; **silent fallback to plaintext on any failure** | works (falls back immediately) | works (falls back immediately) |
| **Strict** (hostname, e.g. `dns.google`, `one.one.one.one`) | resolves the DoT hostname, then requires TCP 853 to that host; **no plaintext fallback, by design** | Private DNS is not applied to the unvalidated network, so plaintext (intercepted) DNS is used → **splash shows, redeem works** | validation re-runs with strict DoT → RST → `PRIVATE_DNS_BROKEN` → **device-dependent**: modern NetworkStack bypasses to plaintext (internet, sometimes a warning); other builds keep the network invalid → "connected, no internet" or an OEM "Private DNS not supported" notice |

Two AOSP details explain everything the field reports:

- **Private DNS applies only after validation.** The `EvaluatingPrivateDnsState` re-evaluation in
  AOSP `NetworkMonitor` runs once the network passes the initial HTTP probe — that is exactly the
  post-login moment, which is why the failure window opens *after* a successful redeem.
- **The NetworkStack is a mainline (Play-updatable) module.** The `PRIVATE_DNS_BROKEN` handling
  differs by module version and OEM skin, independent of the Android version printed in Settings.
  That is the root of "some devices show Private DNS not supported, some just lose internet,
  some work after a moment."

(DoH nuance: some 2022+ builds attempt DNS-over-HTTP/3 for Private DNS; the same strict-mode
no-fallback principle applies, and the DoH path is already covered by the SNI blocks + canary.)

## 3. What Syntropy Already Does (all verified in the deployed bootstrap v10.2 / templates)

| Mitigation | Where | Why it's the best practice |
|---|---|---|
| **RST** on TCP/853 from the hotspot bridge (input + forward) | bootstrap `syntropy-reject-dot(-fwd)` | Instant failure instead of a 5–15 s hang — lets Android's validator fail fast and fall back; a silent DROP is the known anti-pattern |
| **DROP** on UDP/853 (DNS-over-QUIC) | bootstrap `syntropy-block-doq(-fwd)` | DoQ has no interception path either |
| **TLS-SNI block** of `cloudflare-dns.com`, `dns.google`, `dns.quad9.net`, `dns.adguard.com` | bootstrap `syntropy-block-doh` | Prevents apps' hard-coded DoH from silently bypassing the network resolver |
| **Canary block** of `use-application-dns.net` | bootstrap `syntropy-block-doh` | Signals Firefox to disable its network-wide DoH auto-config (Mozilla's documented mechanism) |
| **User copy on the splash** ("Private DNS set to a fixed hostname? Set it to Automatic…") | `HotspotLoginHTML` | The only reliable fix is on the device; telling the user at the exact moment of failure is the accepted practice (same advice every venue portal gives) |

## 4. Why "Private DNS not supported" appears on only some devices

- `PRIVATE_DNS_BROKEN` handling lives in the **NetworkStack mainline module**, updated via Play
  independently of the OS version: newer stacks mark the network "private DNS broken" and resolve
  via plaintext (guest gets internet plus possibly a warning); older/OEM stacks leave the network
  invalid → the OS shows "no internet" or the vendor's "Private DNS not supported" string.
- Vendor skins (Xiaomi, Huawei, Tecno…) translate the same AOSP result differently.
- Devices *with* the problem genuinely have no DNS on that SSID (strict mode), so every app
  fails — nothing portal-side can resolve it except the device setting (or §5).

## 5. Operator Options (design notes — not implemented)

**A. Keep the current posture (recommended default).** RST + drop + canary + splash copy is the
industry-standard combination. No change.

**B. Allow DoT for authenticated clients only (product decision).** After voucher login, strict
Private DNS would work: on user login, a hotspot `on-login` script adds the client IP to an
address-list (`hs-auth`); a firewall rule accepting TCP/853 for `src-address-list=hs-auth` is
placed before `syntropy-reject-dot-fwd`; the lease/logout path removes it.
Trade-off: strict-mode users bypass the network resolver entirely (DNS-level controls and
analytics don't see them). Worth a deliberate product decision, not a default.

**C. Not viable / anti-patterns.** Router-side DoT server (RouterOS cannot serve DoT);
intercepting DoT (TLS — impossible); DHCP/RA signaling to disable Private DNS (no such option
exists); silent-DROP instead of RST (worse UX); widening DoH SNI blocks to everything
(unenforceable — DoH endpoints are unbounded).

**D. Support surface.** The splash copy is the first line; attendants can be briefed with the
one-liner: *"If your Android says no internet after the code: Settings → Network → Private DNS →
Automatic."* iOS/macOS have no system-wide Private DNS (only per-app DoH or config profiles), so
this is an Android-only failure class; iCloud Private Relay rides 443 and is unaffected by the
853 rules.

## 6. Sources

- [Google Public DNS — DNS-over-TLS strict vs opportunistic profiles](https://developers.google.com/speed/public-dns/docs/dns-over-tls)
- [AOSP NetworkMonitor source — EvaluatingPrivateDnsState / PRIVATE_DNS_BROKEN](https://android.googlesource.com/platform/frameworks/base/+/refs/tags/android-9.0.0_r49/services/core/java/com/android/server/connectivity/NetworkMonitor.java)
- [AOSP NetworkStack (current NetworkMonitor, mainline)](https://cs.android.com/android/platform/superproject/+/master:packages/modules/NetworkStack/src/com/android/server/connectivity/NetworkMonitor.java)
- [source.android.com — Network Stack / captive portal detection](https://source.android.com)
- [Purple — Captive portal login checklist (Private DNS modes on portals)](https://www.purple.ai)
- [Cloudflare Community — strict Private DNS does not fall back when 853 is blocked](https://community.cloudflare.com)
- [Pi-hole Discourse — Private DNS requires reachable DoT on 853](https://discourse.pi-hole.net)
- [DNSFilter — public Wi-Fi captive portal connection issues](https://help.dnsfilter.com/en-us/articles)
- [PrivacyGuides — Google declining Private DNS DoH expansion; DoH/3 nuance](https://discuss.privacyguides.net)
