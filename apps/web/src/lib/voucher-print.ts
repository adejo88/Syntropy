/**
 * Premium voucher print engine.
 *
 * Supports high-density economical layouts (A4 24-up compact, 28-up micro,
 * 10-up card, continuous 58mm/80mm eco thermal rolls) and compact 2D QR codes
 * with zero external dependencies.
 */

import { generateQrSvg } from "./qr-svg.ts";
// Grouping/normalization live in voucher-code so the printed card and the
// redeem input share one rule; re-exported here for the print API surface.
import {
  groupVoucherCode,
  normalizeVoucherCode,
} from "./voucher-code.ts";

export { groupVoucherCode, normalizeVoucherCode };

export type PrintVoucher = {
  code: string;
  price_kobo: number;
  package_name?: string;
  duration_label?: string;
  expires_label?: string;
  site_name?: string;
  /** Devices the code allows at once. Unknown = omitted from the card. */
  shared_users?: number | null;
  /** Redemptions the code allows. Unknown = omitted from the card. */
  max_redemptions?: number | null;
};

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

export type PrintOpts = {
  brand?: string;
  layout?: PrintLayout;
  showPrice?: boolean;
  showBarcode?: boolean; // 1D Code128
  showQr?: boolean; // 2D QR Code (defaults to true)
  qrTarget?: "portal" | "gateway" | "code-only";
  portalBaseUrl?: string; // defaults to current origin or connect.syntropy.com.ng
  slug?: string;
  gatewayIp?: string;
  copies?: number;
};

/**
 * Device count for a printed card.
 * A reprint names the plan captured on that code, so the package selected in
 * the create form must not overwrite it. That package is only the count for
 * a batch just issued against it.
 */
export function resolveVoucherDeviceCount(input: {
  code?: number | null;
  inventory?: number | null;
  selectedPackage?: number | null;
  codeNamesItsPlan: boolean;
}): number | undefined {
  for (const n of [input.code, input.inventory]) {
    if (n != null && n >= 1) return n;
  }
  if (
    !input.codeNamesItsPlan &&
    input.selectedPackage != null &&
    input.selectedPackage >= 1
  ) {
    return input.selectedPackage;
  }
  return undefined;
}

/**
 * Card footer. Only asserts what the caller actually knows, so a batch whose
 * plan allows several devices or redemptions is not labelled "single use".
 */
export function voucherFootnote(
  v: Pick<PrintVoucher, "shared_users" | "max_redemptions">,
): string {
  const parts: string[] = [];
  if (v.shared_users != null) {
    parts.push(v.shared_users > 1 ? `${v.shared_users} devices` : "1 device");
  }
  if (v.max_redemptions != null) {
    parts.push(
      v.max_redemptions > 1
        ? `${v.max_redemptions} redemptions`
        : "Single use",
    );
  }
  return parts.join(" · ") || "Wi‑Fi access";
}

/**
 * Formats voucher expiry into a compact, non-wrapping badge for printed cards.
 * Prevents multi-line word breaks like "90 DAYS FROM / ISSUE".
 * Examples:
 *   "90 days from issue" -> "Exp 90d"
 *   "90 days"            -> "Exp 90d"
 *   "24 hours"           -> "Exp 24h"
 *   "2026-12-31"         -> "Exp 31/12/26"
 *   "10/05/2026"         -> "Exp 10/05/26"
 */
export function formatCompactExpiry(raw?: string): string {
  if (!raw) return "Exp 90d";
  const trimmed = raw.trim();
  if (!trimmed) return "Exp 90d";

  const daysMatch = trimmed.match(/^(\d+)\s*days?(?:\s+from\s+issue)?$/i);
  if (daysMatch) return `Exp ${daysMatch[1]}d`;

  const hoursMatch = trimmed.match(/^(\d+)\s*hours?(?:\s+from\s+issue)?$/i);
  if (hoursMatch) return `Exp ${hoursMatch[1]}h`;

  if (/^(exp|valid)\b/i.test(trimmed)) {
    return trimmed.replace(/\s+from\s+issue$/i, "");
  }

  const dateParsed = Date.parse(trimmed);
  if (!isNaN(dateParsed) && (trimmed.includes("-") || trimmed.includes("/"))) {
    const d = new Date(dateParsed);
    const day = String(d.getDate()).padStart(2, "0");
    const month = String(d.getMonth() + 1).padStart(2, "0");
    const year = String(d.getFullYear()).slice(-2);
    return `Exp ${day}/${month}/${year}`;
  }

  return trimmed.length <= 12 ? `Exp ${trimmed}` : trimmed.slice(0, 12);
}

/**
 * Resolves the payload encoded in the printed QR code.
 */
export function resolveQrPayload(
  code: string,
  opts?: Pick<PrintOpts, "qrTarget" | "portalBaseUrl" | "slug" | "gatewayIp">,
): string {
  const target = opts?.qrTarget || "portal";
  if (target === "code-only") {
    return code;
  }
  if (target === "gateway") {
    const ip = opts?.gatewayIp || "10.10.0.1";
    return `http://${ip}/login?code=${encodeURIComponent(code)}`;
  }

  // Target: "portal"
  const slug = opts?.slug;
  if (!slug) {
    // A portal QR without the /p/<slug> path would encode an orphaned root URL
    // that no route reads — the guest scans it and lands nowhere. Degrade to a
    // scannable bare code instead, and tell the operator the print is missing
    // its site context.
    console.warn(
      "[voucher-print] qrTarget=portal needs a slug; encoding the code only",
    );
    return code;
  }
  let base = opts?.portalBaseUrl;
  if (!base && typeof window !== "undefined" && window.location?.origin) {
    const host = window.location.hostname;
    // Do not embed unroutable localhost into printed QR code meant for mobile phones
    if (host !== "localhost" && host !== "127.0.0.1" && host !== "0.0.0.0") {
      base = window.location.origin;
    }
  }
  if (!base) {
    base = "https://connect.syntropy.com.ng";
  }
  base = base.replace(/\/+$/, "");
  return `${base}/p/${encodeURIComponent(slug)}?code=${encodeURIComponent(code)}`;
}

/** Minimal Code128B barcode encoder → SVG path. */
export function code128Svg(text: string, height = 36): string {
  const CODE_B = 104;
  const STOP = 106;
  const patterns: Record<string, string> = {};
  const table =
    "11011001100 11001101100 11001100110 10010011000 10010001100 10001001100 10011001000 10011000100 10001100100 11001001000 11001000100 11000100100 10110011100 10011011100 10011001110 10111001100 10011101100 10011100110 11001110010 11001011100 11001001110 11011100100 11001110100 11101101110 11101001100 11100101100 11100100110 11101100100 11100110100 11100110010 11011011000 11011000110 11000110110 10100011000 10001011000 10001000110 10110001000 10001101000 10001100010 11010001000 11000101000 11000100010 10110111000 10110001110 10001101110 10111011000 10111000110 10001110110 11101110110 11010001110 11000101110 11011101000 11011100010 11011101110 11101011000 11101000110 11100010110 11101101000 11101100010 11100011010 11101111010 11001000010 11110001010 10100110000 10100001100 10010110000 10010000110 10000101100 10000100110 10110010000 10110000100 10011010000 10011000010 10000110100 10000110010 11000010010 11001010000 11110111010 11000010100 10001111010 10100111100 10010111100 10010011110 10111100100 10011110100 10011110010 11110100100 11110010100 11110010010 11011011110 11011110110 11110110110 10101111000 10100011110 10001011110 10111101000 10111100010 11110101000 11110100010 10111011110 10111101110 11101011110 11110101110 11010000100 11010010000 11010011100 1100011101011";
  const codes = table.split(" ");
  for (let i = 0; i < 95; i++) {
    patterns[String.fromCharCode(32 + i)] = codes[i];
  }

  let sum = CODE_B;
  let bars = codes[CODE_B];
  const raw = text.toUpperCase();
  for (let i = 0; i < raw.length; i++) {
    const ch = raw[i];
    const idx = ch.charCodeAt(0) - 32;
    if (idx < 0 || idx > 94) continue;
    sum += idx * (i + 1);
    bars += codes[idx];
  }
  const check = sum % 103;
  bars += codes[check] + codes[STOP];

  const moduleWidth = 1.4;
  let x = 0;
  let path = "";
  for (let i = 0; i < bars.length; i++) {
    const w = Number(bars[i]) * moduleWidth;
    if (i % 2 === 0) {
      path += `M${x},0h${w}v${height}h-${w}z`;
    }
    x += w;
  }
  const width = x + 4;
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}" role="img" aria-label="barcode">${path ? `<path d="${path}" fill="#0a0a0a"/>` : ""}</svg>`;
}

export function formatMoneyKobo(kobo: number): string {
  return new Intl.NumberFormat("en-NG", {
    style: "currency",
    currency: "NGN",
    minimumFractionDigits: 0,
  }).format(kobo / 100);
}

function escapeHtml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function getPageCapacity(layout: PrintLayout): number {
  switch (layout) {
    case "a4-compact-24":
      return 24;
    case "a4-micro-28":
      return 28;
    case "a4-card-10":
      return 10;
    case "a4-3x3":
      return 9;
    case "a4-2x4":
      return 8;
    case "roll-58":
    case "roll-58-eco":
    case "roll-80":
    case "roll-80-eco":
      return 999999; // Continuous roll
  }
}

export function buildPremiumVoucherPrintHTML(
  vouchers: PrintVoucher[],
  opts?: PrintOpts,
): string {
  const brand = opts?.brand || "Syntropy";
  const layout = opts?.layout || "a4-compact-24";
  const showPrice = opts?.showPrice !== false;
  const showQr = opts?.showQr !== false;
  // If barcode is not explicitly specified, show it for legacy layouts, hide for compact layouts
  const showBarcode =
    opts?.showBarcode ??
    (layout === "a4-2x4" || layout === "a4-3x3" || layout === "roll-58" || layout === "roll-80");
  const copies = Math.min(5, Math.max(1, opts?.copies ?? 1));

  // Flatten vouchers by copies
  const allVouchers: PrintVoucher[] = [];
  for (let c = 0; c < copies; c++) {
    for (const v of vouchers) {
      allVouchers.push(v);
    }
  }

  const capacity = getPageCapacity(layout);
  const pages: PrintVoucher[][] = [];
  for (let i = 0; i < allVouchers.length; i += capacity) {
    pages.push(allVouchers.slice(i, i + capacity));
  }

  const isRoll = layout.startsWith("roll-");
  const isCompact24 = layout === "a4-compact-24";
  const isMicro28 = layout === "a4-micro-28";
  const isCard10 = layout === "a4-card-10";

  function renderCard(v: PrintVoucher): string {
    const raw = normalizeVoucherCode(v.code);
    const code = groupVoucherCode(raw);
    const sn = `${raw.slice(0, 4)}…${raw.slice(-2)}`;
    const qrUrl = resolveQrPayload(raw, opts);
    const qrSvg = showQr
      ? generateQrSvg(qrUrl, {
          size: isMicro28 ? 64 : isCard10 ? 96 : 80,
          title: `Scan to connect: ${code}`,
        })
      : "";
    const barcode = showBarcode ? code128Svg(raw, isCompact24 ? 24 : 36) : "";
    const planName = v.package_name || "Wi‑Fi access";
    const duration = v.duration_label || "";
    const expiry = formatCompactExpiry(v.expires_label);
    const footnote = voucherFootnote(v);

    if (isCompact24) {
      return `
      <article class="card card-compact-24">
        <header class="c-head">
          <span class="c-brand">${escapeHtml(brand)}</span>
          <span class="c-plan" title="${escapeHtml(planName)}">${escapeHtml(planName)}</span>
          ${showPrice ? `<span class="c-price">${formatMoneyKobo(v.price_kobo)}</span>` : ""}
        </header>
        <div class="c-split">
          ${showQr ? `
            <div class="c-qr-col">
              <div class="c-qr">${qrSvg}</div>
              <span class="c-qr-lbl">SCAN TO GO</span>
            </div>
          ` : ""}
          <div class="c-data-col">
            <div class="c-code">${escapeHtml(code)}</div>
            ${showBarcode ? `<div class="c-barcode">${barcode}</div>` : ""}
            <div class="c-meta">
              ${duration ? `<span>${escapeHtml(duration)}</span><span class="c-dot">·</span>` : ""}
              <span>${escapeHtml(footnote)}</span>
            </div>
            <div class="c-foot">
              <span class="c-serial">SN ${escapeHtml(sn)}</span>
              <span class="c-expiry">${escapeHtml(expiry)}</span>
            </div>
          </div>
        </div>
      </article>`;
    }

    if (isMicro28) {
      return `
      <article class="card card-micro-28">
        <header class="c-head">
          <span class="c-brand">${escapeHtml(brand)}</span>
          ${showPrice ? `<span class="c-price">${formatMoneyKobo(v.price_kobo)}</span>` : ""}
        </header>
        <div class="c-plan" title="${escapeHtml(planName)}">${escapeHtml(planName)}</div>
        <div class="c-split">
          ${showQr ? `
            <div class="c-qr-col">
              <div class="c-qr">${qrSvg}</div>
            </div>
          ` : ""}
          <div class="c-data-col">
            <div class="c-code">${escapeHtml(code)}</div>
            <div class="c-meta">
              ${duration ? `<span>${escapeHtml(duration)}</span>` : `<span>${escapeHtml(footnote)}</span>`}
            </div>
            <div class="c-foot">
              <span class="c-serial">SN ${escapeHtml(sn)}</span>
            </div>
          </div>
        </div>
      </article>`;
    }

    if (isCard10) {
      return `
      <article class="card card-card-10">
        <header class="c-head">
          <span class="c-brand">${escapeHtml(brand)}</span>
          <span class="c-badge">SECURE ACCESS</span>
          ${showPrice ? `<span class="c-price">${formatMoneyKobo(v.price_kobo)}</span>` : ""}
        </header>
        <p class="c-plan">${escapeHtml(planName)}</p>
        <div class="c-split">
          ${showQr ? `
            <div class="c-qr-col">
              <div class="c-qr">${qrSvg}</div>
              <span class="c-qr-lbl">CAMERA SCAN AUTO-CONNECT</span>
            </div>
          ` : ""}
          <div class="c-data-col">
            <div class="c-code">${escapeHtml(code)}</div>
            ${showBarcode ? `<div class="c-barcode">${barcode}</div>` : ""}
            <div class="c-meta-grid">
              <div><dt>Duration</dt><dd>${escapeHtml(duration || "—")}</dd></div>
              <div><dt>Devices</dt><dd>${escapeHtml(footnote)}</dd></div>
              <div><dt>Expires</dt><dd>${escapeHtml(expiry)}</dd></div>
            </div>
          </div>
        </div>
        <footer class="c-foot">
          <span>Redeem at hotspot portal</span>
          <span class="c-serial">SN ${escapeHtml(sn)}</span>
        </footer>
      </article>`;
    }

    if (layout === "roll-58-eco" || layout === "roll-80-eco") {
      return `
      <article class="card card-${layout}">
        <div class="c-split">
          ${showQr ? `
            <div class="c-qr-col">
              <div class="c-qr">${qrSvg}</div>
              <span class="c-qr-lbl">SCAN</span>
            </div>
          ` : ""}
          <div class="c-data-col">
            <div class="c-head">
              <span class="c-brand">${escapeHtml(brand)}</span>
              ${showPrice ? `<span class="c-price">${formatMoneyKobo(v.price_kobo)}</span>` : ""}
            </div>
            <div class="c-plan">${escapeHtml(planName)}</div>
            <div class="c-code">${escapeHtml(code)}</div>
            <div class="c-meta">
              ${duration ? `<span>${escapeHtml(duration)}</span><span class="c-dot">·</span>` : ""}
              <span>${escapeHtml(footnote)}</span>
            </div>
            <div class="c-foot">
              <span class="c-serial">SN ${escapeHtml(sn)}</span>
              <span class="c-expiry">${escapeHtml(expiry)}</span>
            </div>
          </div>
        </div>
        <div class="c-cut-line">┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈</div>
      </article>`;
    }

    // Default / legacy fallback (a4-2x4, a4-3x3, roll-58, roll-80)
    return `
      <article class="card card-legacy">
        <header class="c-head-legacy">
          <span class="brand">${escapeHtml(brand)}</span>
          <span class="badge">SECURE ACCESS</span>
        </header>
        <p class="plan">${escapeHtml(planName)}</p>
        <div class="code">${escapeHtml(code)}</div>
        ${showQr ? `<div class="c-qr-center">${qrSvg}</div>` : ""}
        ${showBarcode ? `<div class="barcode">${barcode}</div>` : ""}
        <dl class="meta">
          ${showPrice ? `<div><dt>Price</dt><dd>${formatMoneyKobo(v.price_kobo)}</dd></div>` : ""}
          <div><dt>Duration</dt><dd>${escapeHtml(duration || "—")}</dd></div>
          <div><dt>Valid until</dt><dd>${escapeHtml(expiry)}</dd></div>
        </dl>
        <footer class="foot">
          <span>${escapeHtml(footnote)}</span>
          <span class="serial">SN ${escapeHtml(sn)}</span>
        </footer>
      </article>`;
  }

  const pagesHtml = pages
    .map(
      (cardsInPage) => `
    <div class="sheet-page sheet-${layout}">
      <div class="sheet-grid grid-${layout}">
        ${cardsInPage.map(renderCard).join("")}
      </div>
    </div>`,
    )
    .join("");

  const pageCss =
    layout === "roll-58" || layout === "roll-58-eco"
      ? "@page { margin: 0; size: 58mm auto; }"
      : layout === "roll-80" || layout === "roll-80-eco"
        ? "@page { margin: 0; size: 80mm auto; }"
        : isCompact24 || isMicro28
          ? "@page { margin: 6mm; size: A4 portrait; }"
          : "@page { margin: 8mm; size: A4 portrait; }";

  return `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <title>${escapeHtml(brand)} Vouchers · ${escapeHtml(layout)}</title>
  <style>
    ${pageCss}
    * { box-sizing: border-box; }
    body {
      margin: 0; padding: ${isRoll ? "0" : "12px"};
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Oxygen, Ubuntu, Cantarell, sans-serif;
      background: #f4f4f5; color: #09090b;
    }
    .no-print-bar {
      margin: 0 0 12px;
      font-size: 13px;
      color: #71717a;
      display: flex;
      justify-content: space-between;
      align-items: center;
    }
    .sheet-page {
      background: #fff;
      margin: 0 auto 16px;
      page-break-after: always;
      break-after: page;
      box-shadow: 0 1px 3px rgba(0,0,0,0.06);
    }
    .sheet-page:last-child {
      page-break-after: auto;
      break-after: auto;
      margin-bottom: 0;
    }

    /* Common Card Styles */
    .card {
      background: #fff;
      box-sizing: border-box;
      break-inside: avoid;
      position: relative;
    }

    /* A4 Compact 24 Grid (3 x 8 = 24 / sheet) */
    .sheet-a4-compact-24 {
      width: 198mm;
      box-sizing: border-box;
    }
    .grid-a4-compact-24 {
      display: grid;
      grid-template-columns: repeat(3, 1fr);
      grid-auto-rows: 35mm;
      border-top: 0.5pt dashed #cbd5e1;
      border-left: 0.5pt dashed #cbd5e1;
    }
    .card-compact-24 {
      height: 35mm;
      padding: 2.8mm 3.2mm;
      border-right: 0.5pt dashed #cbd5e1;
      border-bottom: 0.5pt dashed #cbd5e1;
      display: flex;
      flex-direction: column;
      justify-content: space-between;
      overflow: hidden;
    }
    .card-compact-24 .c-head {
      display: flex;
      justify-content: space-between;
      align-items: baseline;
      gap: 4px;
      line-height: 1.1;
    }
    .card-compact-24 .c-brand {
      font-size: 8pt;
      font-weight: 800;
      letter-spacing: 0.06em;
      text-transform: uppercase;
      color: #0f766e;
    }
    .card-compact-24 .c-plan {
      font-size: 8pt;
      font-weight: 600;
      color: #334155;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      flex: 1;
      text-align: center;
    }
    .card-compact-24 .c-price {
      font-size: 8.5pt;
      font-weight: 800;
      color: #09090b;
      white-space: nowrap;
    }
    .card-compact-24 .c-split {
      display: flex;
      align-items: center;
      gap: 3mm;
      flex: 1;
      margin-top: 1mm;
    }
    .card-compact-24 .c-qr-col {
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      flex-shrink: 0;
    }
    .card-compact-24 .c-qr svg {
      width: 20mm;
      height: 20mm;
      display: block;
    }
    .card-compact-24 .c-qr-lbl {
      font-size: 5.5pt;
      font-weight: 700;
      letter-spacing: 0.05em;
      color: #64748b;
      margin-top: 1px;
    }
    .card-compact-24 .c-data-col {
      flex: 1;
      min-width: 0;
      display: flex;
      flex-direction: column;
      justify-content: center;
    }
    .card-compact-24 .c-code {
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 13pt;
      font-weight: 800;
      letter-spacing: 0.12em;
      color: #09090b;
      line-height: 1.1;
      white-space: nowrap;
      overflow: hidden;
    }
    .card-compact-24 .c-barcode {
      margin-top: 1mm;
    }
    .card-compact-24 .c-barcode svg {
      max-width: 100%;
      height: 16px;
    }
    .card-compact-24 .c-meta {
      font-size: 6.8pt;
      color: #334155;
      font-weight: 600;
      margin-top: 1mm;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
      line-height: 1.2;
    }
    .card-compact-24 .c-dot {
      margin: 0 3px;
      color: #cbd5e1;
      font-weight: 400;
    }
    .card-compact-24 .c-foot {
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 1.5mm;
      font-size: 5.6pt;
      margin-top: 1mm;
      line-height: 1.2;
      white-space: nowrap;
    }
    .card-compact-24 .c-serial,
    .card-compact-24 .c-expiry {
      white-space: nowrap;
      flex-shrink: 0;
    }
    .card-compact-24 .c-serial {
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-weight: 600;
      color: #94a3b8;
      letter-spacing: 0.04em;
    }
    .card-compact-24 .c-expiry {
      font-weight: 700;
      color: #64748b;
      text-transform: uppercase;
      letter-spacing: 0.05em;
    }

    /* A4 Micro 28 Grid (4 x 7 = 28 / sheet) */
    .sheet-a4-micro-28 {
      width: 198mm;
      box-sizing: border-box;
    }
    .grid-a4-micro-28 {
      display: grid;
      grid-template-columns: repeat(4, 1fr);
      grid-auto-rows: 40mm;
      border-top: 0.5pt dashed #cbd5e1;
      border-left: 0.5pt dashed #cbd5e1;
    }
    .card-micro-28 {
      height: 40mm;
      padding: 2.2mm 2.8mm;
      border-right: 0.5pt dashed #cbd5e1;
      border-bottom: 0.5pt dashed #cbd5e1;
      display: flex;
      flex-direction: column;
      justify-content: space-between;
      overflow: hidden;
    }
    .card-micro-28 .c-head {
      display: flex;
      justify-content: space-between;
      align-items: baseline;
      font-size: 7.5pt;
    }
    .card-micro-28 .c-brand { font-weight: 800; color: #0f766e; text-transform: uppercase; }
    .card-micro-28 .c-price { font-weight: 800; color: #09090b; }
    .card-micro-28 .c-plan {
      font-size: 7.5pt;
      font-weight: 600;
      color: #334155;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      margin-top: 0.5mm;
    }
    .card-micro-28 .c-split {
      display: flex;
      align-items: center;
      gap: 2mm;
      flex: 1;
    }
    .card-micro-28 .c-qr svg {
      width: 17mm;
      height: 17mm;
      display: block;
    }
    .card-micro-28 .c-code {
      font-family: ui-monospace, monospace;
      font-size: 10.5pt;
      font-weight: 800;
      letter-spacing: 0.08em;
      color: #09090b;
    }
    .card-micro-28 .c-meta {
      font-size: 6.5pt;
      color: #334155;
      font-weight: 600;
      margin-top: 0.8mm;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .card-micro-28 .c-foot {
      font-size: 5.5pt;
      color: #94a3b8;
      font-family: ui-monospace, monospace;
      text-transform: uppercase;
      margin-top: 0.5mm;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }

    /* A4 Card 10 Grid (2 x 5 = 10 / sheet) */
    .sheet-a4-card-10 {
      width: 194mm;
      box-sizing: border-box;
    }
    .grid-a4-card-10 {
      display: grid;
      grid-template-columns: repeat(2, 1fr);
      grid-auto-rows: 55mm;
      gap: 3mm;
      padding: 2mm 0;
    }
    .card-card-10 {
      height: 55mm;
      padding: 4mm 5mm;
      border: 1px solid #e2e8f0;
      border-radius: 8px;
      display: flex;
      flex-direction: column;
      justify-content: space-between;
      box-shadow: 0 1px 2px rgba(0,0,0,0.03);
    }
    .card-card-10 .c-head { display: flex; justify-content: space-between; align-items: center; }
    .card-card-10 .c-brand { font-size: 10pt; font-weight: 800; color: #0f766e; text-transform: uppercase; letter-spacing: 0.08em; }
    .card-card-10 .c-badge {
      font-size: 7pt; font-weight: 700; color: #0f766e;
      background: #f0fdfa; border: 1px solid #99f6e4;
      border-radius: 999px; padding: 1px 6px;
    }
    .card-card-10 .c-price { font-size: 11pt; font-weight: 800; color: #09090b; }
    .card-card-10 .c-plan { margin: 1mm 0 2mm; font-size: 9pt; color: #475569; font-weight: 600; }
    .card-card-10 .c-split { display: flex; align-items: center; gap: 4mm; flex: 1; }
    .card-card-10 .c-qr svg { width: 25mm; height: 25mm; display: block; }
    .card-card-10 .c-qr-lbl { font-size: 5.5pt; font-weight: 700; color: #64748b; margin-top: 1.5px; text-align: center; }
    .card-card-10 .c-data-col { flex: 1; min-width: 0; }
    .card-card-10 .c-code {
      font-family: ui-monospace, monospace;
      font-size: 16pt; font-weight: 800; letter-spacing: 0.16em;
      color: #09090b; margin-bottom: 2mm;
    }
    .card-card-10 .c-meta-grid {
      display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 4px;
      border-top: 0.5pt dashed #e2e8f0; padding-top: 2mm; margin-top: 1mm;
    }
    .card-card-10 .c-meta-grid dt { font-size: 6.5pt; text-transform: uppercase; color: #94a3b8; }
    .card-card-10 .c-meta-grid dd { margin: 1px 0 0; font-size: 8pt; font-weight: 600; color: #1e293b; }
    .card-card-10 .c-foot {
      display: flex; justify-content: space-between;
      font-size: 6.5pt; color: #94a3b8; text-transform: uppercase;
      margin-top: 2mm; border-top: 0.5pt solid #f1f5f9; padding-top: 1.5mm;
    }

    /* Roll 58 Eco & Roll 80 Eco */
    .sheet-roll-58-eco { width: 54mm; margin: 0 auto; }
    .grid-roll-58-eco { display: flex; flex-direction: column; width: 54mm; }
    .card-roll-58-eco {
      padding: 3mm 1mm;
      width: 54mm;
      box-sizing: border-box;
      break-inside: avoid;
    }
    .card-roll-58-eco .c-split { display: flex; align-items: center; gap: 2mm; }
    .card-roll-58-eco .c-qr svg { width: 18mm; height: 18mm; display: block; }
    .card-roll-58-eco .c-qr-lbl { font-size: 5pt; font-weight: 700; text-align: center; color: #64748b; }
    .card-roll-58-eco .c-data-col { flex: 1; min-width: 0; }
    .card-roll-58-eco .c-head { display: flex; justify-content: space-between; font-size: 7pt; }
    .card-roll-58-eco .c-brand { font-weight: 800; color: #000; text-transform: uppercase; }
    .card-roll-58-eco .c-price { font-weight: 800; color: #000; }
    .card-roll-58-eco .c-plan { font-size: 7pt; color: #333; margin: 0.5mm 0; }
    .card-roll-58-eco .c-code {
      font-family: ui-monospace, monospace;
      font-size: 11pt; font-weight: 800; letter-spacing: 0.1em; color: #000;
    }
    .card-roll-58-eco .c-meta {
      font-size: 6.8pt;
      color: #334155;
      font-weight: 600;
      margin-top: 0.8mm;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .card-roll-58-eco .c-foot {
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 1.5mm;
      font-size: 5.5pt;
      margin-top: 0.8mm;
      white-space: nowrap;
    }
    .card-roll-58-eco .c-serial,
    .card-roll-58-eco .c-expiry {
      white-space: nowrap;
      flex-shrink: 0;
    }
    .card-roll-58-eco .c-serial {
      font-family: ui-monospace, monospace;
      color: #94a3b8;
      font-weight: 600;
    }
    .card-roll-58-eco .c-expiry {
      color: #64748b;
      font-weight: 700;
      text-transform: uppercase;
    }
    .card-roll-58-eco .c-cut-line { font-size: 7pt; color: #aaa; text-align: center; margin-top: 2mm; }

    .sheet-roll-80-eco { width: 76mm; margin: 0 auto; }
    .grid-roll-80-eco { display: flex; flex-direction: column; width: 76mm; }
    .card-roll-80-eco {
      padding: 3mm 2mm;
      width: 76mm;
      box-sizing: border-box;
      break-inside: avoid;
    }
    .card-roll-80-eco .c-split { display: flex; align-items: center; gap: 3mm; }
    .card-roll-80-eco .c-qr svg { width: 22mm; height: 22mm; display: block; }
    .card-roll-80-eco .c-qr-lbl { font-size: 6pt; font-weight: 700; text-align: center; color: #64748b; }
    .card-roll-80-eco .c-data-col { flex: 1; min-width: 0; }
    .card-roll-80-eco .c-head { display: flex; justify-content: space-between; font-size: 8pt; }
    .card-roll-80-eco .c-brand { font-weight: 800; color: #000; text-transform: uppercase; }
    .card-roll-80-eco .c-price { font-weight: 800; color: #000; }
    .card-roll-80-eco .c-plan { font-size: 8pt; color: #333; margin: 0.5mm 0; }
    .card-roll-80-eco .c-code {
      font-family: ui-monospace, monospace;
      font-size: 14pt; font-weight: 800; letter-spacing: 0.12em; color: #000;
    }
    .card-roll-80-eco .c-meta {
      font-size: 7.2pt;
      color: #334155;
      font-weight: 600;
      margin-top: 1mm;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .card-roll-80-eco .c-foot {
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 2mm;
      font-size: 6pt;
      margin-top: 1mm;
      white-space: nowrap;
    }
    .card-roll-80-eco .c-serial,
    .card-roll-80-eco .c-expiry {
      white-space: nowrap;
      flex-shrink: 0;
    }
    .card-roll-80-eco .c-serial {
      font-family: ui-monospace, monospace;
      color: #94a3b8;
      font-weight: 600;
    }
    .card-roll-80-eco .c-expiry {
      color: #64748b;
      font-weight: 700;
      text-transform: uppercase;
    }
    .card-roll-80-eco .c-cut-line { font-size: 8pt; color: #aaa; text-align: center; margin-top: 2mm; }

    /* Legacy A4 & Roll layout styles */
    .grid-a4-2x4 { display: grid; grid-template-columns: repeat(2, 1fr); gap: 12px; width: 194mm; }
    .grid-a4-3x3 { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; width: 194mm; }
    .grid-roll-58 { display: flex; flex-direction: column; gap: 8px; width: 54mm; }
    .grid-roll-80 { display: flex; flex-direction: column; gap: 10px; width: 76mm; }
    .card-legacy {
      border: 1px solid #e4e4e7;
      border-radius: 12px;
      padding: 14px 12px 10px;
      position: relative;
      overflow: hidden;
    }
    .card-legacy::before {
      content: "";
      position: absolute; inset: 0 0 auto 0; height: 3px;
      background: linear-gradient(90deg, #0f766e, #14b8a6);
    }
    .c-head-legacy { display: flex; justify-content: space-between; align-items: center; margin-bottom: 6px; }
    .brand { font-size: 11px; font-weight: 700; letter-spacing: 0.12em; text-transform: uppercase; color: #0f766e; }
    .badge {
      font-size: 9px; font-weight: 700; letter-spacing: 0.08em;
      color: #0f766e; border: 1px solid #99f6e4; background: #f0fdfa;
      border-radius: 999px; padding: 2px 7px;
    }
    .plan { margin: 0 0 8px; font-size: 12px; color: #52525b; font-weight: 500; }
    .code {
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
      font-size: 20px; font-weight: 800; letter-spacing: 0.16em;
      text-align: center; color: #09090b; margin: 6px 0 8px;
    }
    .c-qr-center { display: flex; justify-content: center; margin: 4px 0 8px; }
    .c-qr-center svg { width: 80px; height: 80px; }
    .barcode { display: flex; justify-content: center; margin: 0 0 10px; }
    .barcode svg { max-width: 100%; height: auto; }
    .meta {
      display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 6px;
      margin: 0; border-top: 1px dashed #e4e4e7; padding-top: 8px;
    }
    .meta dt { font-size: 9px; text-transform: uppercase; letter-spacing: 0.06em; color: #a1a1aa; margin: 0; }
    .meta dd { margin: 2px 0 0; font-size: 11px; font-weight: 600; color: #18181b; }
    .foot {
      display: flex; justify-content: space-between; margin-top: 8px;
      font-size: 9px; color: #a1a1aa; text-transform: uppercase; letter-spacing: 0.04em;
    }
    .serial { font-family: ui-monospace, monospace; }

    @media print {
      body { background: #fff; padding: 0; }
      .no-print-bar { display: none !important; }
      .sheet-page { box-shadow: none !important; margin: 0 !important; width: 100% !important; }
    }
  </style>
</head>
<body>
  <div class="no-print-bar">
    <span>${escapeHtml(brand)} · ${allVouchers.length} Vouchers · Layout: ${escapeHtml(layout)}</span>
    <button onclick="window.print()" style="padding: 4px 12px; cursor: pointer;">Print</button>
  </div>
  ${pagesHtml}
  <script>window.onload=function(){window.print()}</script>
</body>
</html>`;
}

export function openVoucherPrintWindow(
  vouchers: PrintVoucher[],
  opts?: PrintOpts,
) {
  const w = window.open("", "_blank");
  if (!w) return false;
  w.document.write(buildPremiumVoucherPrintHTML(vouchers, opts));
  w.document.close();
  return true;
}
