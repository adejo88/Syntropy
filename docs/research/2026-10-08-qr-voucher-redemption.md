# QR Voucher Redemption — Payload Design, Captive Behavior, Security, and Print Spec

- **Date:** 2026-10-08
- **Question:** How should Syntropy encode voucher redemption into QR codes — on printed voucher cards and in the portal — such that a guest can scan a paper voucher on a not-yet-authenticated phone and land on the Gate voucher screen with the code prefilled, without weakening the security model or fighting the captive-network redirect chain?
- **Companion docs:** `2026-08-09-captive-portal-end-to-end.md` (packet path, walled-garden contract), `2026-10-08-captive-portal-standards-device-agnostic.md` (RFC 7710/8910/8908 + WISPr survey, per-OS CNA behavior), `2026-10-08-third-party-ap-portal-adapters.md` (NAS-facing backhaul split).

---

## 0. Headline finding: most of this already exists in the repo

Before the survey: Syntropy already implements QR voucher redemption end to end on the portal side. What is missing is wiring on the print side, not machinery:

- The portal reads `?code=` and prefills the redeem form, **never auto-submitting** — `apps/web/src/app/(portal)/p/[slug]/page.tsx:56` and `:360`, `apps/web/src/components/portal/voucher-redeem.tsx:40-41` ("Prefilled from ?code= (QR on paper vouchers). Visible, never auto-submitted."), sanitized at `:91`.
- `?code=` is stripped from the URL after a successful redeem so a reload cannot re-offer a spent code — `page.tsx:269-276`.
- A zero-dependency ISO/IEC 18004 QR generator exists — `apps/web/src/lib/qr-svg.ts:1-8` (Byte Mode, Versions 1–6, ECC L/M, SVG path output, default ECC M and quiet zone 2 per `qr-svg.ts:21-23`).
- The premium print engine already builds the right payload and embeds QRs — `apps/web/src/lib/voucher-print.ts:136-164` (`resolveQrPayload`: `${base}/p/${slug}?code=${code}` for the `portal` target) and `:279-285` (`generateQrSvg` at 17–25 mm per layout).
- The redeem endpoint treats QR input as a first-class case — `services/api/internal/agents/redeem_limit.go:36-41` explicitly normalizes "`abcdefghjk` from a QR deep link" into the same rate-limit key as a typed code.

The one broken link: the print call sites never pass `slug` (or `portalBaseUrl`) into `openVoucherPrintWindow` — `apps/web/src/app/(admin)/admin/vouchers/page.tsx:267-293` passes `qrTarget: "portal"` but no `slug`; `apps/web/src/app/(agent)/agent/page.tsx:203-210` likewise. With no slug, `resolveQrPayload` emits `${origin}?code=X` (empty path, `voucher-print.ts:162-163`), and nothing at the site root reads `code` (no `?code=` consumer outside `(portal)/p`; the root `apps/web/src/app/page.tsx` is the marketing/login shell). Those printed QRs open an orphaned URL. Meanwhile the legacy `apps/web/src/components/admin/voucher-print-grid.tsx:51-68` is text-only. Section 7 turns this into the concrete fix list.

---

## 1. QR payload design

### 1.1 The three options

| Option | Example | Assessment for Syntropy |
|---|---|---|
| (a) Full redemption URL | `https://connect.syntropy.com.ng/p/<slug>?code=AB12CD34EF` | **Correct choice.** The only option that survives a captive redirect chain (see §2), carries the router context (`/p/<slug>`) so redeem is scoped, and renders as a tappable link on every phone camera. |
| (b) Raw code string | `AB12CD34EF` | Smallest symbol (V1), but the scanner shows a bare string with no affordance — the guest must still find the portal URL themselves, which is exactly the step QRs exist to remove. Only useful as the `code-only` escape hatch when no portal host is known. |
| (c) Structured payload (GS1-style) | GS1 Digital Link `https://host/01/GTIN/21/SERIAL` | Designed for product identity (GTIN + serial/lot), parsed by GS1 resolvers and retail POS scanners. Syntropy has no GTIN identity and its URLs are already structured; adopting GS1 syntax adds spec weight with zero interoperability gain. Relevant only if vouchers were ever scanned at a retail POS. Source: GS1, [Best practices for creating your QR Code powered by GS1](https://ref.gs1.org/docs/2023/QR-Code_powered-by-GS1-best-practices). |

Every comparable system in §6 does some form of (a): a URL with the credential embedded as a query parameter, prefilled into a login form. GS1's own framing supports the general principle — the payload should be "a special kind of URL that performs two functions": *identifies* the object (here, the portal + slug) and *provides an entry point* to act on it (GS1 best practices, URL above).

### 1.2 What goes inside the URL

Encode **only the voucher code**, in its **normalized form** (no grouping dashes), percent-encoded as a query value. Syntropy already does this: `renderCard` normalizes before resolving (`voucher-print.ts:275,278`) and `encodeURIComponent`s the code (`:163`). Normalization costs nothing — the portal sanitizes either way (`apps/web/src/lib/voucher-code.ts:14-16`, API `radiuswriter.NormalizeVoucherCode`) — and a 10-char Crockford body keeps the symbol at Version 3–4 instead of growing it. The code is the only secret; nothing else (no session tokens, no restore tokens, no MACs) belongs in a printed artifact.

Keep the param name `code`. It is already consumed by the portal page (`page.tsx:56`), forwarded to session stats (`services/api/internal/portal/captive.go:648-655`), and used by the "Use it now" deep link in `apps/web/src/components/portal/voucher-result.tsx:147-155`.

### 1.3 Auto-redeem vs. prefill-then-confirm

**Prefill-then-user-confirms is the right design, and it is already implemented** (`voucher-redeem.tsx:41`: "Visible, never auto-submitted"). The tradeoffs:

- **Accidental redemption.** Vouchers are spend-on-tap (`redemptions_used` increments inside the redeem transaction, `services/api/internal/agents/service.go:683-700`). Auto-submitting on page load means a misdirected scan — a guest photographing a table of vouchers, a camera roll grouping, a roommate borrowing the phone — burns a single-use code with zero interaction. With prefill, the burn requires a deliberate tap on "Connect to Wi-Fi".
- **Quishing (QR phishing).** A QR is an opaque pointer; the user cannot read the URL before navigating (HHS treats this as the core of the quishing threat — "QR Codes and Phishing as a Threat to the HPH Sector", HHS 405(d) white paper, Oct 2023, [hhs.gov PDF](https://www.hhs.gov/sites/default/files/qr-codes-and-phishing-as-a-threat-to-the-hph-white-paper.pdf); CISA has separately flagged malicious QR codes including device-linking quishing in threat advisories, e.g. the Nov 2025 spyware advisory on [cisa.gov](https://www.cisa.gov/news-events/cybersecurity-advisories/aa25-332a)). If scanning auto-granted internet, an attacker's sticker QR over a legitimate card becomes a one-tap fraud vector. A visible prefill screen with the site name in chrome is the moment of human verification.
- **Captive mechanics.** Auto-redeem would also have to survive the CNA (Captive Network Assistant) window and then drive the router `connect.html` PAP POST (`fleet/hotspot_login.go:163-240`) unattended — more moving parts in the most fragile flow on the stack. Confirmed-submit keeps a human at each transition.
- **Multi-device/multi-redemption codes.** Codes can carry `max_redemptions > 1` (`service.go:686-689`); auto-redeem on every scan would consume the budget on look-only scans. Prefill + resume means a same-MAC reconnect does not burn another redemption at all (`services/api/internal/agents/voucher_resume.go:16-33`).

The cost of prefill is one extra tap, which the button label already reframes as the action the guest wants ("Connect to Wi-Fi", `voucher-redeem.tsx:313-327`).

---

## 2. Captive-network behavior: does `?code=` survive the redirect?

Two paths exist for a scanned QR on an unauthenticated phone, and they behave differently.

### 2.1 Path A — portal host in the walled garden (the supported path)

MikroTik hotspot allows selected hosts to be reached by unauthenticated clients via the walled garden and `ip hotspot ip-binding` bypass ([HotSpot – Captive portal, help.mikrotik.com](https://help.mikrotik.com/docs/spaces/ROS/pages/56459266/HotSpot+-+Captive+portal)). Syntropy's deployment contract already requires exactly this: the canonical walled garden is "Gate host, API, PSPs — not OS captive-probe hosts", and its absence is failure mode #9 ("Pay page can't load") in the companion doc (`2026-08-09-captive-portal-end-to-end.md` §3, §4 step 6).

On this path the phone's full browser (opened by the camera app or the CNA handing off after "open in browser") loads `https://<portal-host>/p/<slug>?code=X` **directly**, TLS intact, query string intact. Nothing intercepts it, nothing rewrites it. Prefill works as shipped. This is why the walled garden is not optional for QR vouchers — it is the same precondition the buy flow already depends on.

### 2.2 Path B — interception via the router splash

If the portal host is *not* allowed, the unauthenticated TCP connection is intercepted by the hotspot and the router serves its own `login.html` with the MikroTik variable contract: `$(link-orig)` is "the original URL requested before redirection" and `dst` is "the original URL to open on successful login" ([Hotspot customisation, help.mikrotik.com](https://help.mikrotik.com/docs/display/ROS/Hotspot+customisation)). Two problems:

1. **HTTPS cannot be transparently redirected** — the router cannot forge the portal's certificate, so the browser shows a connection error rather than a splash. (This is why `NormalizePortalBase` forces HTTP for bare-IP deployments: "CNA mini-browsers reject self-signed HTTPS" — `services/api/internal/fleet/hotspot_login.go:14-40`.)
2. **Even over HTTP, the code does not arrive as `?code=`.** Syntropy's `login.html` forwards `mac, ip, username, link-login, link-orig, identity, server-name, dst` to Gate — but not `code` (`hotspot_login.go:74-82`). The scanned URL survives only *inside* `dst=$(link-orig-esc)` (MikroTik URL-escapes the full original URL, query included). Gate currently reads `code` only from its own query (`page.tsx:56`) and uses `dst` solely for the post-login redirect (`page.tsx:350`), so a QR scanned on a mis-configured network silently loses its prefill.

### 2.3 Native captive windows (iOS/Android/macOS/Windows)

The OS CNA behavior itself is friendly to QR payloads. Each OS probes a fixed URL (Apple `captive.apple.com/hotspot-detect.html` expecting the body `Success`; Android `generate_204` expecting HTTP 204; Windows `msftconnecttest.com`), decides "captive" on any other response, and opens a mini-browser at whatever URL the network redirected the probe to — the OS appends nothing and strips nothing from the portal's own redirect URL (per-OS probe table and token table: companion doc `2026-10-08-captive-portal-standards-device-agnostic.md` §2; Android 204-vs-redirect behavior: [unix.stackexchange.com](https://unix.stackexchange.com/questions/431439/why-isnt-androids-captive-portal-detection-triggering-a-browser-window) and the AOSP `CaptivePortalLogin` module). RFC 8910 (DHCP option 114 announcing the portal API URI) and RFC 8908 (the `application/captive-portal+json` state API, served by Syntropy at `GET /v1/captive/{slug}` with `user-portal-url` built as `base + "/p/" + slug` — `captive.go:29,387-476`) complement this, but Apple has no option-114 client, so the legacy redirect path remains the universal layer (companion standards doc §1).

The practical consequence: in the CNA, the guest sees the portal just as in Path A (if walled-gardened) and can complete prefill redemption inside the mini-browser; `connect.html` performs the same-origin PAP POST and `alogin.html` bounces the CNA back to its own probe URL to trigger auto-dismiss (`hotspot_login.go:204-240,252-326`). The QR URL is only ever the *entry* URL; it does not need to survive post-auth redirects.

### 2.4 Requirements summary

| Requirement | Status |
|---|---|
| Portal host (and API + PSP hosts) in walled garden / ip-binding bypass | Deployment contract already; precondition for QR prefill (e2e doc §4; [MikroTik docs](https://help.mikrotik.com/docs/spaces/ROS/pages/56459266/HotSpot+-+Captive+portal)) |
| Scanned URL resolves over valid TLS pre-auth | Yes on walled-garden path; `NormalizePortalBase` downgrades bare IPs to HTTP (`hotspot_login.go:14-40`) |
| `code` query param preserved end-to-end | Intact on Path A; dropped to `dst`-only on Path B — add a defensive dst fallback (§7) |
| DNS on the guest bridge points at the router | Yes — DHCP `dns-server=10.10.0.1` (e2e doc §3 failure #10) |
| OS probe hosts NOT walled-gardened | Existing rule; keeps CNAs detecting captivity (e2e doc §3 failure #12) |

---

## 3. Security best practices

The redeem path is an unauthenticated authentication exchange: the code *is* the password. The controls below map to what the codebase already does, plus the gaps.

1. **Entropy ≥ the lookup-secret floor.** NIST SP 800-63B §5.1.2.1 requires look-up secrets generated from an approved CSPRNG with at least 20 bits of entropy ([pages.nist.gov/800-63-3/sp800-63b.html](https://pages.nist.gov/800-63-3/sp800-63b.html)); OWASP ASVS v5 V6.2 carries the same 20-bit minimum for pre-generated secret codes ([github.com/OWASP/ASVS](https://github.com/OWASP/ASVS/blob/master/5.0/en/0x15-V6-Authentication.md)). Syntropy enforces this mechanically: `minCodeLength` clamps every format so the keyspace clears 2^20 (`agents/codeformat.go:96-109`), and the default 10-char Crockford body is 50 bits (`agents/codeformat.go:30-38`). Generation uses rejection sampling to keep `byte % size` unbiased (`agents/codeformat.go:148-174`).
2. **Hashed-at-rest under a per-org pepper.** Codes are stored as HMAC-SHA256 under an HKDF pepper derived from the KMS master, explicitly justified against NIST §5.1.2.2 ("a 50-bit look-up secret … the digests are cheap to brute-force offline" — `services/api/internal/voucherhash/` package docs; sibling construction in `services/api/internal/activation/hash.go:1-11`). A QR on paper does not change the threat: the printed code and the stored verifier must remain unlinkable after the batch table leaks.
3. **Rate limiting as a SHALL, keyed for QR input.** NIST §5.2.2 mandates throttling for memorized-secret verifiers; with ≤50-bit codes the repo records this as a SHALL, not a nicety (`redeem_limit.go:13-16`). Two layers exist: per-code exponential backoff (10 failures → 30 s doubling to 1 h, ceiling 100 attempts, address-independent) and per-IP 30 failures / 10 min (`redeem_limit.go:29-32`). Critically, the key is the *normalized* code, so a QR deep link and a hand-typed code share one counter (`redeem_limit.go:36-41`), and `VOUCHER_USED`/expiry errors do not count as auth failures, so a guest retrying a spent ticket cannot self-lockout (`redeem_limit.go:62-69`). The portal handlers add their own 60/min limiter (`portal/handler.go:63`).
4. **Single-use / bounded redemption.** `redemptions_used` vs `max_redemptions` inside the redeem transaction (`service.go:683-700`), MAC-bound resume so a reconnecting device does not consume another redemption (`voucher_resume.go:16-46`), and spent rows have their plaintext ciphertext nulled (`service.go:691-697`).
5. **No secrets beyond the code in the QR.** The URL carries code + slug only (`voucher-print.ts:136-164`). Restore tokens — a strictly more powerful credential — are deliberately excluded from print payloads and only issued to the redeeming browser (`service.go:730`, `portal/handler.go:536-543`).
6. **Confirmation UX as the quishing control.** Per §1.3: visible prefill, never auto-submit, branded portal chrome showing where the scan landed. Complementary human-facing mitigations from the HHS/CISA guidance (URL above): print the destination host in readable text under the QR ("Scan to connect — connect.syntropy.com.ng") so a guest can compare what the scanner shows, and keep stickers-over-QR tamper in mind for counter displays (public-poster QRs are higher risk than per-voucher card QRs, which are worthless after first redeem).
7. **Audit logging — gap.** The redeem transaction records the state change (voucher row update + `provision` outbox event, `service.go:683-715`) but writes no `audit_logs` row; the only audit insert in the agents service today is `wallet.topup` (`service.go:245-250`, table from migration `000043_audit_actor_device`). A redemption is worth an audit row (`action='voucher.redeem'`, metadata: router slug, MAC, redemption count) — it is the money-adjacent event on this path. Add it as best-effort with the same SAVEPOINT-style tolerance the topup path documents.

---

## 4. QR ergonomics and print spec (ISO/IEC 18004 in practice)

Governing standard: ISO/IEC 18004 (QR Code symbology; current edition [iso.org/standard/83389.html](https://www.iso.org/standard/83389.html)). Practitioner summary, with Syntropy values:

| Parameter | Standard / rule of thumb | Syntropy value |
|---|---|---|
| Error correction level | L ≈7%, M ≈15%, Q ≈25%, H ≈30% recoverable damage; M–Q for general print, H only for logo overlays ([Denso Wave, qrcode.com](https://www.qrcode.com/en/about/error_correction.html)) | **M** (default of `generateQrSvg`, `qr-svg.ts:22`; sufficient on clean cards). Consider **Q** for thermal-roll output, where printhead wear and paper fade are the dominant damage mode. L is not appropriate for print. |
| Quiet zone | ≥ 4 modules on all sides (ISO/IEC 18004) | `quietZone: 2` at print time (`voucher-print.ts:281`) and default 2 in the generator. Acceptable on white-bordered cards where surrounding whitespace effectively extends the zone; for poster/sticker use where neighbors touch, use 4. |
| Minimum module size | ~0.5 mm/module floor; total symbol ≥ ~15 mm, 20–25 mm recommended at arm's length ([Triton Store size guide](https://tritonstore.com.au/insights/qr-code-size/), [Wave Connector minimum-size guide](https://wavecnct.com/resources/how-small-can-a-qr-code-be)) | Smallest card QR is 17 mm (`a4-micro-28`, `voucher-print.ts:689-692`); compact-24 and rolls are 18–22 mm; card-10 is 25 mm. A 10-char payload lands at V3–V4 (29–33 modules), so 17 mm ≈ 0.45–0.5 mm/module — at the floor; fine for laser/offset, marginal for cheap thermal. |
| Scan distance | ~10:1 (symbol width : scan distance); 20 mm code ≈ 20 cm comfortable phone-camera range ([Wave Connector](https://wavecnct.com/resources/how-small-can-a-qr-code-be)) | All card layouts target near-distance (guest holds the ticket). If a counter ever hangs a single poster QR (slug-only, no code), size for 3× the expected distance. |
| Contrast | Dark-on-light, ≥ ~40% luminance contrast; avoid inverted (light-on-dark) and colored-on-colored | Black `#000` modules on white card (`voucher-print.ts` card CSS prints to white); screen rendering inherits token colors only on the light `bg-card`. |
| Screen vs print rendering | Vector (SVG) for print; raster fine on screen at 2× DPI | The in-house generator emits a single `<path>` SVG (`qr-svg.ts:1-8`) — resolution-independent in print, so "300 dpi print" is automatic. SVG is preferred over PNG for print exactly because the printer rasterizes at native DPI; PNG needs manual 300-dpi sizing (`skip2/go-qrcode` PNG at `Size` px would need px = mm × dpi / 25.4). |
| Payload discipline | Fewer bytes → fewer modules → bigger modules at fixed size | Normalized (dash-free) code + short slug keeps the symbol at V3–V4. `https://connect.syntropy.com.ng/p/hotel-main?code=AB12CD34EF` is ~55 bytes → V4-M (33×33). |

---

## 5. Generation options in this stack

| Library | Where it runs | Notes for Syntropy |
|---|---|---|
| **`apps/web/src/lib/qr-svg.ts` (in-house)** | Browser (Next.js client) | Already present, zero dependencies, ISO 18004 Byte Mode V1–6 with Reed–Solomon ECC, single-path SVG (`qr-svg.ts:1-8,376`), unit-tested (`qr-svg.test.ts`). V1–6 caps payload at ~166 bytes (V6-L) — any portal URL fits. **Recommended: keep using it.** |
| `qrcode.react` / `qrcode` (node-qrcode) | Browser / Node | The standard React choice ([github.com/zpao/qrcode.react](https://github.com/zpao/qrcode.react)) and the fuller-featured Node encoder ([github.com/soldair/node-qrcode](https://github.com/soldair/node-qrcode)). Would add a dependency and duplicate an existing capability; only worth it if a future payload needs V7+ or kanji mode. |
| `skip2/go-qrcode` | Go server | Popular but dormant since 2020 ([github.com/skip2/go-qrcode](https://github.com/skip2/go-qrcode)); PNG-centric. |
| `boombuler/barcode` | Go server | Dependency-free, multi-symbology incl. Code128 — matches the repo's existing Code128-in-TS approach ([github.com/boombuler/barcode](https://github.com/boombuler/barcode)). |
| `piglig/go-qr` | Go server | Newer, PNG+SVG, benchmarked faster than both above ([pkg.go.dev](https://pkg.go.dev/github.com/piglig/go-qr)). |

**Decision: client-side generation stays.** Voucher QRs are static per code and rendered at print time inside an operator/agent browser session (`openVoucherPrintWindow` writes a self-contained HTML document, `voucher-print.ts:948-957`) — no server round-trip is needed, the API's Go binary stays free of a rendering concern, and offline POS operation (agents print over BLE thermal links too, `apps/web/src/lib/ble-thermal.ts`) keeps working without the API. Introduce a Go library only if a future server-rendered artifact (e.g. batch PDF export, email receipts) needs QRs; `boombuler/barcode` would be the fit since it also does Code128.

---

## 6. Comparable systems

| System | How voucher QRs are encoded | Source |
|---|---|---|
| **MikroTik hotspot + User Manager** | Credentials are per-user `username`/`password` pairs (often identical); hotspot ecosystems embed them in the login URL — the stock login form carries `dst` and posts username/password; custom templates prefill via query params. User Manager issues users and printable tickets for hotspot. | [Hotspot customisation](https://help.mikrotik.com/docs/display/ROS/Hotspot+customisation), [User Manager](https://help.mikrotik.com/docs/display/ROS/User+Manager), [forum practice thread](https://forum.mikrotik.com/t/hotspot-and-user-manager-with-logon-page/9392) |
| **Splynx / Powerlynx** | Prepaid vouchers are code+password pairs with configurable length/charset; Powerlynx exports print-ready voucher batches as PDF/CSV with code, price, data, validity — **no QR** in the current product; guests type the code on the splash page. | [Splynx vouchers config](https://wiki.splynx.com/configuration/main_configuration/vouchers), [prepaid vouchers](https://wiki.splynx.com/customer_management/prepaid_vouchers), [Powerlynx paid Wi-Fi vouchers](https://powerlynx.app/paid-wifi-vouchers) (QR absence verified by fetch, 2026-10-08) |
| **IronWifi** | Pre-generated access codes (username/password, case-sensitive) with time/data caps; external captive portals accept credentials as URL parameters, which is how vendors build scan-to-login QRs. | [IronWifi vouchers](https://help.ironwifi.com/user-guide/vouchers) |
| **RADIUSdesk + CoovaChilli** | The UAM (universal access method) URL pattern: Chilli appends `?challenge=&uamip=&...` to `uamurl`, and operators prefill `username=`/`password=` query params on that URL — RADIUSdesk's dynamic-login-page docs are the canonical writeup. This is the direct ancestor of Syntropy's `?code=` prefill. | [RADIUSdesk dynamic keys / UAM URL](https://radiusdesk.com/wiki24/radius/login_dynamic_keys), [OpenWrt CoovaChilli guide](https://openwrt.org/docs/guide-user/services/captive-portal/wireless.hotspot.coova-chilli) |
| **Hotel/venue portals (uamurl-style generally)** | Same pattern: QR → `https://portal/login?username=X&password=Y` → form prefill → user taps Connect. None auto-submit by default, for the same accidental-redemption reasons as §1.3. | Pattern per RADIUSdesk/Chilli docs above |

The sector consensus matches the recommendation in §1: **URL + credential-as-query-param + prefill + explicit submit**, with the code (not a session token) as the only embedded secret.

---

## 7. Concrete recommendation for Syntropy

### 7.1 The design

1. **Payload.** `https://<public-portal-host>/p/<router-slug>?code=<normalized-voucher-code>` — exactly what `resolveQrPayload(..., {qrTarget:"portal"})` already emits (`voucher-print.ts:149-163`). Param name stays `code`. Normalized (dash-free) code inside the QR; the human-readable grouped code stays printed beside it (`voucher-print.ts:275-277`). Portal host comes from `SYNTROPY_PUBLIC_PORTAL_BASE` on the API side (`services/api/internal/platform/config/config.go:94`) and from window origin (excluding localhost) or the `connect.syntropy.com.ng` fallback on the web side (`voucher-print.ts:150-160`).
2. **Interaction.** Prefill-then-confirm, as shipped: `?code=` → `initialCode` → sanitized, visible, never auto-submitted (`page.tsx:56,360`; `voucher-redeem.tsx:40-41,91`); strip `?code=` after success (`page.tsx:269-276`); `?code=` presence already suppresses the plans-first redirect so the guest always lands on the voucher screen (`page.tsx:160-169`).
3. **QR rendering.** Existing `generateQrSvg`, ECC **M**, quiet zone 2 on cards (4 for any future poster), single-path SVG, black on white (`qr-svg.ts`; `voucher-print.ts:279-285`).
4. **Captive behavior.** Walled garden must include the portal host (existing contract, e2e doc §4). Add one defensive change for Path B below.

### 7.2 Changes, by file

| File | Change |
|---|---|
| `apps/web/src/app/(admin)/admin/vouchers/page.tsx:267-293` | Pass `slug` (the router slug the batch is issued against) and, when the operator runs the admin on a different host than the portal, `portalBaseUrl`, into `openVoucherPrintWindow`. If no slug is known, default `qrTarget` to `"code-only"` instead of `"portal"` so the QR degrades to a scannable code rather than an orphaned root URL. This is the fix for the current broken QRs. |
| `apps/web/src/app/(agent)/agent/page.tsx:203-210` | Same: thread the active router slug into the print options (agents are scoped per router session, so it is available in state). |
| `apps/web/src/lib/voucher-print.ts` (`resolveQrPayload`, `:136-164`) | Fail safe: when `qrTarget === "portal"` and neither `slug` nor a usable origin is available, return the bare code (current behavior already returns code-only when `slug` is absent — keep that, and consider logging a console warning so operators notice misconfigured prints). |
| `apps/web/src/app/(portal)/p/[slug]/page.tsx:55-56` | Defensive dst fallback: `const qrCode = search.get("code") \|\| codeFrom(search.get("dst")) \|\| codeFrom(search.get("link-orig"))`, where `codeFrom` parses the param URL and extracts its own `code` query value. This recovers prefill when a scanned QR is intercepted by a network whose walled garden is misconfigured (§2.2 Path B), since `login.html` delivers the original URL only inside `dst` (`hotspot_login.go:74-82`). Purely additive; on a correct deployment it never fires. |
| `apps/web/src/components/admin/voucher-print-grid.tsx` | Retire in favor of `openVoucherPrintWindow` (the agent page already made this switch, `(agent)/agent/page.tsx:203`), or embed `generateQrSvg` per card as a stopgap. Its remaining consumer is `apps/web/src/app/(admin)/admin/agents/page.tsx:19`. |
| `services/api/internal/agents/service.go` (redeem transaction, `:683-715`) | Add a best-effort `audit_logs` insert (`action: 'voucher.redeem'`, entity: voucher id, metadata: `router_slug`, masked `mac_address`, `redemptions_used`) following the existing topup pattern and its best-effort tolerance (`:245-250`). |
| `apps/web/src/lib/voucher-print.ts` (thermal layouts) | Consider ECC `Q` for `roll-*` layouts once the in-house generator grows Q support (`qr-svg.ts` implements L/M only; extending the version table is mechanical — same `ecQ` shape as `ecL`/`ecM`). |

### 7.3 Security posture summary (all already in place unless noted)

| Control | Where |
|---|---|
| ≥20-bit lookup-secret floor (NIST SP 800-63B §5.1.2.1 / OWASP ASVS V6.2) — default 50-bit Crockford | `agents/codeformat.go:96-109,30-38` |
| HMAC-peppered, per-org digests at rest | `voucherhash` package; `activation/hash.go:1-11` |
| Dual-layer redeem throttling, QR-normalized keying, retry-safe failures | `agents/redeem_limit.go:29-69` |
| Bounded redemptions + MAC resume (no double-burn) | `agents/service.go:683-700`; `voucher_resume.go:16-46` |
| No secrets beyond the code in the QR; restore tokens never printed | `voucher-print.ts:136-164` |
| Confirm-before-redeem UX (quishing mitigation); host printed as text | `voucher-redeem.tsx:40-41`; add host line to card footer |
| Redeem audit row | **Missing — add** (`service.go:245` pattern) |
| Rate limit bypass hardening (XFF only honored behind Caddy) | Noted risk in `redeem_limit.go:26-28`; unchanged by QR work |

### 7.4 What not to do

- Do **not** auto-submit redemption on page load (§1.3).
- Do **not** put usernames/passwords or restore tokens in QR payloads — the sector's username/password-in-URL convention (§6) maps cleanly onto Syntropy's single `code`, which is already the RADIUS username material; adding the password would double the QR density for zero benefit since the redeem API only asks for the code (`agents/handler.go:399-414`).
- Do **not** mint a second, shortened "QR code" format alongside the voucher code — it would double the enumeration surface and the rate-limit keys; the existing Crockford body *is* the QR payload.
- Do **not** rely on the router `login.html` to forward `code` as a first-class param — `dst` fallback (§7.2) is the only interception-safe mechanism, and the walled garden remains the primary guarantee.

---

## 8. Implementation postscript (2026-10-08) — what the scan-off actually found

Implementing §7.2 turned the "why doesn't the scanner read these codes?" question into
three hard generator bugs, all confirmed by decoding rendered symbols with a real
decoder (jsQR) and by cell-level diffing against the `qrcode` package as ground truth:

1. **Format information was written MSB-first.** ISO/IEC 18004 places format bit 0
   (the LSB of the BCH codeword) at module (0,8) and bit 14 at (8,0). Both the original
   hardcoded `0x5412` loop and the first fix wrote them in reverse, so *every symbol the
   generator ever produced* carried an invalid format string — scanners reject at the
   format check before reading any data. Fixed in `qr-svg.ts` (`writeFormatBits`).
2. **The format string was hardcoded to ECC M + mask 0** regardless of the level the
   data was actually encoded with — any `ecc: "L"` symbol was undecodable by
   construction. Format info is now derived from the real (level, mask) pair
   (`formatInfoBits`, BCH(15,5) with generator 0x537, XOR 0x5412).
3. **The Reed–Solomon generator polynomial was not monic** (`poly[0] *= factor` kept a
   ∏α^i scalar), so every error-correction codeword was wrong. Ported to the textbook
   synthetic division over the monic ∏(x + α^i) (`rsGeneratorPoly` / `rsComputeEcc`).

Also fixed while here: the V5-M block table carried the V5-H shape (4 blocks /
174 data codewords — impossible for V5's 134 total), routing every 63–84 byte payload
(common portal-URL lengths) onto a corrupt symbol; mask selection now evaluates all
eight masks with the ISO penalty score instead of fixing mask 0; the quiet zone default
is the spec's 4 modules; and `?code=` is recovered from `dst`/`link-orig` when a
misconfigured walled garden delivers the scanned URL inside the redirect instead of as
a query param (`codeFromCarriedUrl`).

Verification: `apps/web/src/lib/qr-svg.test.ts` now rasterizes each generated matrix and
decodes it with jsQR — round-trips cover ECC M and L, the gateway URL, code-only
payloads, and every block layout in the version table (V4/V5/V6 pinned by matrix side
length). Payload fail-safes (`resolveQrPayload` degrading to code-only without a slug)
and the dst fallback are unit-tested; `go build`/`go vet`/`go test ./internal/agents/`
cover the redeem audit row.
