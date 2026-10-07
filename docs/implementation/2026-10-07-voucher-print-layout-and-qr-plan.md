# Implementation Plan: Voucher Print Layout Optimization & Compact QR Code Integration

**Date**: 2026-10-07  
**Status**: Ready for Execution  
**Target Branch**: `feat/voucher-print-optimization-and-qr`  
**Related Design Doc**: [docs/design/2026-10-07-voucher-print-optimization-and-qr-architecture.md](file:///Users/adejo/Documents/Syntropy/docs/design/2026-10-07-voucher-print-optimization-and-qr-architecture.md)

---

## 1. Overview & Objectives

This implementation plan delivers:
1. **High-Density, Space-Economical Voucher Layouts**:
   - `a4-compact-24` (3 × 8 grid, 24 vouchers/sheet, horizontal card split).
   - `a4-micro-28` (4 × 7 grid, 28 vouchers/sheet, ultra-economy micro-tickets).
   - `a4-card-10` (2 × 5 grid, 10 vouchers/sheet, standard business-card proportions).
   - `roll-58-eco` & `roll-80-eco` (compressed thermal tickets, reducing paper roll usage by >50%).
   - Shared-border guillotine cutting lines (`0.5pt dashed #cbd5e1` with single-cut alignment).
2. **Compact 2D QR Code Generation**:
   - Self-contained, zero-dependency SVG QR encoder in TypeScript (`apps/web`).
   - Native `pw.BarcodeWidget` integration with `Barcode.qrCode()` in Flutter (`apps/pulse`).
   - Dynamic target URL resolution (Portal auto-fill `?code=` vs. local gateway `http://10.10.0.1/login`).
   - Side-by-side horizontal card geometry that keeps card height under 34mm.
3. **Updated Operator UI in Web and Mobile**:
   - Admin and Agent voucher printing dialogs with layout selection and QR toggles.
   - Pulse mobile PDF print layout refactor.

---

## 2. Phase-by-Phase Execution Plan

### Phase 1: Pure-TypeScript Zero-Dependency SVG QR Code Generator

**Target Files**:
- Create: `apps/web/src/lib/qr-svg.ts`
- Create: `apps/web/src/lib/qr-svg.test.ts`

**Specifications**:
- Implement a lightweight, robust QR code generator that outputs `<svg ...><path d="..." fill="#000"/></svg>`.
- Support Byte and Alphanumeric mode encoding for payloads up to 100 characters (covers all URL and voucher code lengths).
- Use ISO/IEC 18004 standard Reed-Solomon polynomial generation for ECC Level L (7%) and Level M (15%).
- Matrix generation automatically selects the smallest sufficient QR Version (Version 1 to 4).
- Add 2-module quiet zone and render all black modules as a single contiguous SVG path (`d="M x y h 1 v 1 h -1 z ..."`) for instant browser rendering and minimal memory footprint.
- Unit tests:
  - Validates correct SVG output dimensions, viewBox, and module count.
  - Test encoding of short voucher codes and full portal URLs.
  - Verify deterministic output and valid SVG structure.

---

### Phase 2: Web Voucher Print Engine Overhaul & Compact Layouts

**Target Files**:
- Modify: `apps/web/src/lib/voucher-print.ts`
- Modify: `apps/web/src/lib/voucher-print.test.ts`
- Modify: `apps/web/package.json` (add `qr-svg.test.ts` to `npm test` script)

**Specifications**:
- Extend `PrintLayout` type:
  ```typescript
  export type PrintLayout =
    | "a4-2x4"
    | "a4-3x3"
    | "a4-compact-24"
    | "a4-micro-28"
    | "a4-card-10"
    | "roll-58"
    | "roll-58-eco"
    | "roll-80"
    | "roll-80-eco";
  ```
- Extend `PrintOpts`:
  ```typescript
  export type PrintOpts = {
    brand?: string;
    layout?: PrintLayout;
    showPrice?: boolean;
    showBarcode?: boolean; // 1D Code128
    showQr?: boolean;      // 2D QR Code (defaults to true)
    qrTarget?: "portal" | "gateway" | "code-only";
    portalBaseUrl?: string; // defaults to window.location.origin
    slug?: string;
    copies?: number;
  };
  ```
- Implement the horizontal split card CSS and HTML:
  - Left column: 18mm × 18mm QR code + "SCAN" caption.
  - Right column: Voucher code in bold monospace (13–15pt), Package name, Duration, Price.
  - Shared hairline borders (`border: 0.5pt dashed #cbd5e1`) for zero-waste guillotine cutting.
- Implement the compressed thermal layouts (`roll-58-eco` and `roll-80-eco`):
  - Tight 35mm vertical ticket height with side-by-side or inline centered QR code.
  - Tear-off dashed guide.

---

### Phase 3: Web Admin & Agent UI Integration

**Target Files**:
- Modify: `apps/web/src/app/(admin)/admin/vouchers/page.tsx`
- Modify: `apps/web/src/app/(admin)/admin/vouchers/[id]/page.tsx`
- Modify: `apps/web/src/app/(agent)/agent/page.tsx`
- Modify: `apps/web/src/components/admin/voucher-print-grid.tsx`

**Specifications**:
- Update `LAYOUT_OPTIONS` dropdown in `AdminVouchersPage`:
  - Default layout set to `a4-compact-24` ("A4 · 24 vouchers (Compact Eco)").
  - Include `a4-micro-28`, `a4-card-10`, `roll-58-eco`, `roll-80-eco`, as well as legacy `a4-2x4`.
- Add "Show QR code" checkbox to the print options dialog (enabled by default).
- Add "Show barcode" toggle (disabled by default when QR is enabled to maximize space economy).
- Pass current site slug and portal base URL so QR codes directly resolve to the active site's captive portal.

---

### Phase 4: Pulse Mobile Flutter PDF Engine & QR Integration

**Target Files**:
- Modify: `apps/pulse/lib/features/vouchers/presentation/voucher_delivery.dart`
- Modify: `apps/pulse/lib/features/vouchers/presentation/voucher_pages.dart`
- Modify: `apps/pulse/test/features/pulse_pages_test.dart`

#### Phase 4a: Optimized PDF Batch Printing (A4 Grid & Thermal)
- Refactor `printVouchers(VoucherIssue issue)`:
  - Replace the current wasteful single-column stack with an optimized multi-card grid.
  - Layout: 3 columns × 8 rows (24 cards per A4 sheet) using `pw.GridView`.
  - Add `pw.BarcodeWidget(barcode: pw.Barcode.qrCode(), data: qrUrl, width: 18 * PdfPageFormat.mm, height: 18 * PdfPageFormat.mm)` on the left side of each card.
  - Add support for 58mm thermal rolls via continuous roll page format (`PdfPageFormat(58 * PdfPageFormat.mm, ...)`).
- Update unit/widget tests in `test/features/pulse_pages_test.dart` to verify the new grid layout and QR rendering.

#### Phase 4b: Beautiful Tall Digital Card & "Send to Number" Dispatch
- **Create**: `apps/pulse/lib/features/vouchers/presentation/voucher_tall_card.dart`
  - High-polish mobile ticket card widget with ticket notches, gradient header, hero plan info, centerpiece QR code (`Barcode.qrCode()`), prominent voucher code, and 3-step connection guide.
  - Wrap in a `RepaintBoundary` to support snapshotting to high-res PNG image bytes.
- **Update**: `apps/pulse/lib/features/vouchers/presentation/voucher_pages.dart`
  - Single-voucher view on `VoucherIssuedPage` embeds the `VoucherTallCard`.
  - Add **"Send to Phone Number"** modal / bottom sheet:
    - Input customer phone number (with Nigerian `080...` / `+234...` formatting).
    - One-tap **"Send via WhatsApp"** launching `wa.me/234XXXXXXXXXX?text=...` with formatted digital ticket copy and portal link.
    - One-tap **"Send via Telegram"**.
    - One-tap **"Share Card Image"** capturing the `VoucherTallCard` to PNG and sharing via `SharePlus`.
- **Update**: `apps/pulse/lib/features/vouchers/domain/voucher_message.dart`
  - Enhance text formatting to generate an attractive emoji-accented ticket pass for WhatsApp/Telegram.

---

### Phase 5: Verification & Quality Assurance

1. **Automated Unit & Integration Tests**:
   - `apps/web`: `npm test` verifying SVG QR generator, layout calculations, and HTML markup.
   - `apps/web`: `npm run typecheck` and `npx eslint`.
   - `apps/pulse`: `flutter test` verifying PDF generation and widget interactions.
2. **Print Rendering Verification**:
   - Inspect generated HTML output in browser print preview across Chrome/Safari/Edge.
   - Verify pagination: exactly 24 vouchers on page 1 of A4 with zero overflow onto page 2.
   - Verify QR scannability with smartphone camera.
   - Verify 58mm thermal roll preview width and tear-off guides.
