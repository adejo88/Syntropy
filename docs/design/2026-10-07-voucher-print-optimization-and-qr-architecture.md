# Architecture & Research: Voucher Print Layout Optimization & Compact QR Code Integration

**Date**: 2026-10-07  
**Status**: Draft / Proposed  
**Context**: Syntropy Platform (Web Admin, Agent Kiosk, Pulse Mobile)  
**Authors**: Syntropy Engineering & Platform Architecture

---

## 1. Executive Summary & Operational Context

In hotspot operations (cafes, retail shops, kiosks, hotels, student hostels, and campuses—particularly in Nigeria and emerging markets), physical voucher printing is an ongoing operational expenditure (OPEX):
- Paper reams (70–80 gsm A4) cost between ₦6,000 and ₦8,000 per 500 sheets (~₦14–₦16/sheet).
- Replacement toner or ink cartridges cost between ₦15,000 and ₦35,000.
- 58mm thermal rolls cost ₦400–₦600 per 25-meter roll.
- Manual cutting labor (using scissors or desktop guillotine cutters) takes substantial kiosk operator time when handling batches of 50–500 vouchers.

Concurrently, user friction at the captive portal is high when guests are required to manually type 10–12 character codes on budget smartphones with small keypads. A printed QR code enables instantaneous camera capture and auto-redemption, but if integrated carelessly, it can balloon the card size and double the paper consumption.

This document synthesizes:
1. **In-depth research on voucher print economics, layout geometry, printer channels, and best practices.**
2. **Mathematical and physical analysis of QR code sizing, error correction, payload minimization, and scannability.**
3. **The technical architecture to integrate compact QR codes into both the Next.js Web frontend and Flutter Pulse mobile client without wasting space.**

---

## 2. Research: Print Channels, Economics & Layout Options

### 2.1 Hardware Channels in Hotspot Environments

| Channel | Typical Hardware | Media Type | Printable Area | Primary Operator |
| :--- | :--- | :--- | :--- | :--- |
| **A4/Letter Batch Printing** | Laser (HP LaserJet) or Ink-Tank (Epson EcoTank) | Standard 70/80 gsm A4 Sheet (210 × 297 mm) | ~194 × 281 mm (8mm margins) | Network Administrators, Campus Bookstores, Wholesale Resellers |
| **58mm POS Thermal Roll** | Bluetooth/USB Mini Thermal Printers (ESC/POS, 203 DPI) | Continuous 58mm roll (paper width: 57mm, roll length: ~20–30m) | 48mm width (~384 dots) × variable height | Kiosk Cashiers, Street Agents (Pulse Android + BLE Printer) |
| **80mm POS Thermal Roll** | Desktop POS Receipt Printers (Epson TM-T20, Xprinter, Sunmi) | Continuous 80mm roll (roll length: ~50–80m) | 72mm width (~576 dots) × variable height | Hotel Receptions, Supermarkets, Fuel Stations |
| **Direct Thermal Labels** | Label Printers (Zebra, Xprinter, Niimbot) | Die-cut peelable sticker rolls (e.g., 50×30 mm or 40×30 mm) | Fixed label dimensions | Scratch-card / sticker distribution on product packaging |

---

### 2.2 Layout Density & Cost Model Comparison (A4 Sheet)

Currently, the web system offers `a4-2x4` (8 vouchers/sheet) and `a4-3x3` (9 vouchers/sheet). Here is the comparative economics across various layout densities:

| Layout ID | Grid (Cols × Rows) | Vouchers / Sheet | Card Dimensions | Paper Cost / 1,000 Vouchers | Sheets Needed / 1,000 | Relative Paper Savings |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| `a4-2x4` *(Current)* | 2 × 4 | **8** | ~95 × 68 mm | ~₦1,875 (125 sheets) | 125 | Baseline (0%) |
| `a4-3x3` *(Current)* | 3 × 3 | **9** | ~63 × 91 mm | ~₦1,666 (111 sheets) | 111 | 11.2% savings |
| `a4-2x5` *(Business Card)* | 2 × 5 | **10** | ~95 × 54 mm | ~₦1,500 (100 sheets) | 100 | 20.0% savings |
| `a4-3x6` *(Standard Grid)* | 3 × 6 | **18** | ~63 × 45 mm | ~₦833 (56 sheets) | 56 | 55.6% savings |
| `a4-3x8` *(Compact Eco)* | 3 × 8 | **24** | ~63.5 × 34 mm | ~₦625 (42 sheets) | 42 | **66.7% savings** |
| `a4-4x7` *(Dense Micro)* | 4 × 7 | **28** | ~47 × 38 mm | ~₦535 (36 sheets) | 36 | **71.4% savings** |
| `a4-4x8` *(Ultra Micro)* | 4 × 8 | **32** | ~47 × 33.5 mm | ~₦468 (32 sheets) | 32 | **75.0% savings** |

> [!IMPORTANT]
> Transitioning from `a4-2x4` (8/sheet) to `a4-3x8` (24/sheet) cuts paper and toner expenditure by **66.7%**! For an operator issuing 5,000 vouchers a month, paper consumption drops from **625 sheets down to 209 sheets**.

---

### 2.3 Thermal Roll Economy (58mm and 80mm)

On continuous thermal rolls, cost is determined by **ticket height**:
- A standard 58mm roll is 25 meters (25,000 mm) long.
- **Unoptimized layout (vertical stack)**: ~75mm length per voucher $\rightarrow$ 333 vouchers per roll (~₦1.50 per voucher).
- **Optimized layout (compact horizontal/inline)**: ~35mm length per voucher $\rightarrow$ **714 vouchers per roll** (~₦0.70 per voucher, **53% reduction in paper consumption**).

---

### 2.4 Layout Best Practices for Space & Cost Economy

1. **Horizontal Two-Column Split Inside the Card**:
   - Stacking items vertically forces excessive height:
     ```
     [Brand]
     [Plan Name]
     [Big Voucher Code]
     [1D Barcode (48px high)]
     [Metadata: Price / Expiry]
     [Footnote]
     ```
     Total height: **75mm to 90mm**.
   - Instead, a horizontal split partitions the card into **Left (Visual QR)** and **Right (Alphanumeric & Plan Details)**:
     ```
     ┌────────────────────────────────────────────────────────┐
     │ Syntropy              1-DAY UNLIMITED             ₦500 │
     ├───────────────┬────────────────────────────────────────┤
     │  ┌─────────┐  │  CODE:  B7K49-MP2X5                    │
     │  │  QR     │  │  VALID: 24 Hours (Active)              │
     │  │ (18mm)  │  │  USE:   Single device · 90-day expiry  │
     │  └─────────┘  ├────────────────────────────────────────┤
     │   SCAN TO GO  │  Or browse: login.hotspot              │
     └───────────────┴────────────────────────────────────────┘
     ```
   - Total card height shrinks to **32mm–34mm**, perfectly enabling the 3 × 8 (24/sheet) A4 grid.

2. **Ink and Toner Conservation**:
   - **No solid dark headers or color flood fills**: Solid black or colored headers consume 5× more toner and can wrinkle cheap 70gsm paper.
   - **Hairline borders**: 0.5pt to 0.75pt neutral gray borders (`#cbd5e1` or `#71717a`).
   - **High-contrast monochrome typography**: `#09090b` for core text; `#52525b` for labels.

3. **Guillotine-Friendly Cutting Alignment (Single-Cut Grid)**:
   - Traditional card printing leaves a 2–3mm gap between cards. Cutting a sheet of 24 cards with scissors requires 24 individual card cutouts (48 cuts).
   - **Best Practice: Shared Borders (`border-collapse: collapse`) with Hairline Crop Marks**:
     Cards share cut borders directly with zero whitespace gap. A guillotine paper cutter makes only:
     - 2 continuous vertical slices (dividing 3 columns).
     - 7 continuous horizontal slices (dividing 8 rows).
     **Total: 9 cuts to separate all 24 vouchers in under 15 seconds!**

---

## 3. Research: Compact QR Code Engineering

### 3.1 Scannability vs. Size Physics

To guarantee reliable scanning across the full spectrum of customer devices (from entry-level Android devices like itel, Tecno Pop, and Infinix Smart to flagship iPhones):
1. **Module (Dot) Physical Size**:
   - The absolute optical minimum for mobile camera sensors is **0.4mm per module**.
   - The comfortable threshold for instant camera lock without manual tap-to-focus is **0.55mm – 0.65mm per module**.
2. **Camera Distance**:
   - At a standard handheld distance of 10–18 cm, a **16mm × 16mm to 20mm × 20mm** QR code occupies ~15–20% of the camera viewfinder, initiating autofocus lock within 300ms.
3. **Quiet Zone (Margin)**:
   - The QR specification (ISO/IEC 18004) specifies a 4-module quiet zone.
   - In controlled print environments with white card backgrounds, a **2-module quiet zone** is universally recognized by modern decoders (ZXing, iOS Camera, Google Lens), saving 15% physical width.

---

### 3.2 Error Correction Level (ECC) & Module Matrix

QR codes support four Error Correction Levels:
- **Level L (Low)**: ~7% recovery. Fewest modules.
- **Level M (Medium)**: ~15% recovery. Excellent balance of density and scratch resistance.
- **Level Q (Quartile)**: ~25% recovery.
- **Level H (High)**: ~30% recovery. Densest modules.

| Payload Length | ECC Level | QR Version | Matrix Size | Physical Size at 0.55mm/module |
| :--- | :--- | :--- | :--- | :--- |
| **10–15 chars** *(Raw Code)* | L | Version 1 | 21 × 21 | **11.5 mm** |
| **10–15 chars** *(Raw Code)* | M | Version 2 | 25 × 25 | **13.8 mm** |
| **35–45 chars** *(Shortened URL)* | L | Version 2 | 25 × 25 | **13.8 mm** |
| **35–45 chars** *(Shortened URL)* | M | Version 3 | 29 × 29 | **16.0 mm** |
| **50–65 chars** *(Full Portal URL)* | L | Version 3 | 29 × 29 | **16.0 mm** |
| **50–65 chars** *(Full Portal URL)* | M | Version 4 | 33 × 33 | **18.2 mm** |
| **80+ chars** *(Unoptimized URL)* | M | Version 6 | 41 × 41 | **22.5 mm** |

> [!TIP]
> By shortening the URL and utilizing **ECC Level L or M**, the QR matrix stays at **Version 2 or Version 3 (25×25 or 29×29 modules)**. At 18mm × 18mm, each module is ~0.62mm wide, delivering **100% first-pass scan reliability** even on budget camera sensors and 203 DPI thermal paper.

---

### 3.3 What the QR Code Encodes: Payload Strategy

#### Strategy A: Universal Web Portal Auto-Fill URL (Recommended Default)
- **Format**: `https://{portalHost}/p/{slug}?code={rawCode}`  
  (Example: `https://connect.syntropy.com.ng/p/ikeja?code=B7K49MP2X5`)
- **Length**: ~48–54 characters.
- **Why it works**:
  - The customer scans using their native phone camera.
  - If connected to cellular data, it opens the portal with the voucher preloaded and instructs them to join the Wi-Fi.
  - If connected to the hotspot Wi-Fi (open SSID), MikroTik's walled garden permits the Syntropy portal domain. The portal recognizes `?code=...`, autofills the voucher input, and initiates authentication via `hotspot-login.ts`.

#### Strategy B: Local Gateway Direct Login (Offline / Island Mode)
- **Format**: `http://10.10.0.1/login?username={rawCode}&password={rawCode}` or `http://login.hotspot/login?code={rawCode}`
- **Length**: ~38–42 characters.
- **Why it works**:
  - Requires zero internet connection.
  - Directly triggers MikroTik HTTP PAP authentication on the hotspot gateway when the device is on Wi-Fi.

#### Strategy C: Wi-Fi DPP / Easy Connect URI
- **Format**: `WIFI:T:nopass;S:{ssid};;` (joins Wi-Fi) or pairing Wi-Fi join with captive URL.
- Because captive hotspots operate with an open SSID and browser splash page, direct Wi-Fi network QR codes can join the network, but the phone still pops up the captive network assistant (CNA). A portal URL remains the most direct path to internet activation.

---

### 3.4 Vector SVG vs. Raster PNG in Print Generation

1. **Zero External Dependencies / Zero HTTP Requests**:
   - Loading external QR web services (`api.qrserver.com`, Google Chart API) fails when the admin or agent is offline or printing inside a captive walled garden.
2. **Pure Vector Scalability**:
   - An SVG `<path d="M..."/>` string renders at native device resolution (whether 300/600 DPI on an office laser printer or 203 DPI on a thermal head).
   - Raster PNG images blur or produce antialiased gray edges that confuse thermal printer thresholds.
3. **Size Footprint**:
   - A pure SVG path for a 29×29 QR code is under **1.8 KB** of text.

---

## 4. Technical Architecture & Component Design

### 4.1 Layout Definitions & Schema Expansion

In `apps/web/src/lib/voucher-print.ts`:

```typescript
export type PrintLayout =
  | "a4-2x4"       // Legacy large cards (8/sheet)
  | "a4-3x3"       // Legacy square cards (9/sheet)
  | "a4-compact-24" // New recommended default: 3x8 grid (24/sheet), horizontal card split with QR
  | "a4-micro-28"  // New ultra-economy: 4x7 grid (28/sheet), dense micro-tickets
  | "a4-card-10"   // New standard business card size: 2x5 grid (10/sheet)
  | "roll-58"      // 58mm thermal receipt roll (vertical stack)
  | "roll-58-eco"  // 58mm thermal roll (compressed 35mm length with QR)
  | "roll-80"      // 80mm thermal receipt roll (vertical stack)
  | "roll-80-eco"; // 80mm thermal roll (side-by-side QR)

export type QrTargetMode = "portal" | "gateway" | "code-only";

export type PrintOpts = {
  brand?: string;
  layout?: PrintLayout;
  showPrice?: boolean;
  showBarcode?: boolean; // 1D Code128 barcode
  showQr?: boolean;      // 2D QR Code (defaults to true)
  qrTarget?: QrTargetMode; // Defaults to "portal"
  portalBaseUrl?: string;  // e.g. "https://connect.syntropy.com.ng"
  slug?: string;           // Portal site slug
  copies?: number;
};
```

---

### 4.2 Lightweight Zero-Dependency QR SVG Generator

Create a self-contained, lightweight QR Code SVG generator in `apps/web/src/lib/qr-svg.ts` (~120 lines):
- Encodes standard Alphanumeric or Byte mode payloads (up to ~80 chars).
- Uses Reed-Solomon error correction (Level L / M).
- Generates a single unified `<path d="..."/>` containing all black modules for minimal SVG DOM footprint and instantaneous browser rendering.

---

### 4.3 Pulse Mobile (`apps/pulse`) Native PDF Architecture

In `apps/pulse/lib/features/vouchers/presentation/voucher_delivery.dart`:
- Replace the single-column full-width container stack with a 3-column × 8-row `pw.GridView` on A4.
- Use `pw.BarcodeWidget(barcode: pw.Barcode.qrCode(), data: qrUrl, width: 18 * PdfPageFormat.mm, height: 18 * PdfPageFormat.mm)`.
- Support 58mm and 80mm roll presets using custom `PdfPageFormat(58 * PdfPageFormat.mm, double.infinity, marginAll: 2 * PdfPageFormat.mm)`.

---

### 4.4 Pulse Mobile: Beautiful Tall Digital Card & "Send to Number" Personal Dispatch

When a client requests a voucher in-person (kiosk, front desk, cybercafe walk-in, street agent):
1. **The "Send to Number" Dispatch Flow**:
   - Operator can provide a customer phone number during generation or tap **"Send to Phone Number"** directly on `VoucherIssuedPage`.
   - The phone number dialog provides auto-formatting for Nigerian numbers (`0803...` $\rightarrow$ `+234 803...`).
   - Quick one-tap direct dispatch buttons:
     - **WhatsApp**: Direct chat launch via `wa.me/234XXXXXXXXXX?text=...`.
     - **Telegram**: Direct chat launch via `t.me/share/url?url=...&text=...`.
     - **System Share**: Native mobile share sheet via `SharePlus`.

2. **The "Tall Card" Digital Pass Specification**:
   - A dedicated mobile ticket component (`VoucherTallCard`) designed specifically for smartphone viewports and WhatsApp/Telegram image sharing:
     - **Aspect Ratio**: 9:16 or 3:5 portrait ticket proportions (~340px width × ~560px height).
     - **Styling**: Cyberpunk-clean dark theme (`voidBlack`, `deepSpace`, glowing `cyan` accents, ticket edge notch cutouts, and dashed perforation dividers).
     - **Ticket Header**: "SYNTROPY WI-FI ACCESS PASS" badge + active site name.
     - **Hero Plan Details**: Plan name (`1-DAY UNLIMITED`), prominent price in Naira (`₦500`), duration badge (`24 Hours`).
     - **Centerpiece QR Code**: High-contrast, scannable QR code (20mm equivalent, ~160px) rendered natively via `CustomPainter` using `package:barcode`.
     - **Grouped Alphanumeric Code**: Large monospace code (`B7K49 - MP2X5`) with tap-to-copy convenience.
     - **Instant Access Link**: Direct portal link (`https://connect.syntropy.com.ng/p/{slug}?code={code}`).
     - **3-Step Connection Guide**:
       1. Connect to Wi-Fi SSID
       2. Scan QR or visit portal
       3. Enjoy high-speed access
     - **Footer**: Single-device badge, expiration date, support contact.
   - **Image Export & Sharing**:
     - The widget is wrapped in a `RepaintBoundary` allowing the cashier to tap **"Share Card as Image"**.
     - Generates a high-DPI PNG image stored temporarily in cache and dispatched directly through WhatsApp or Telegram.
   - **Rich Markdown Companion**:
     - Accompanied by formatted markdown copy with emojis and direct one-tap portal links.

---

## 5. Security & Invariant Guarantees

1. **Voucher Secrets & Privacy**:
   - The QR code contains the plaintext voucher code in its query parameter. This is identical in exposure to the printed alphanumeric code on the card.
   - Printing operations only happen at generation time (or authorized reprint for unused codes) as dictated by repository standards.
2. **Double Redemption Prevention**:
   - The QR code simply opens the portal with `?code=...`. The backend entitlement checks and double-spend guarantees remain strictly enforced by `/v1/portal/voucher/redeem` and RADIUS accounting.
3. **Captive Walled Garden Compatibility**:
   - When using `qrTarget: "portal"`, the target domain must be reachable inside the hotspot walled garden (configured by default in `rsc.go`).
   - When using `qrTarget: "gateway"`, the target is the local bridge gateway `10.10.0.1`, which is always accessible without DNS.
