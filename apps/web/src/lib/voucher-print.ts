/** Premium voucher print HTML + simple Code128 barcode (CODE B) as SVG. */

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

/**
 * Display grouping for print. Mirrors radiuswriter.GroupVoucherCode so the
 * printed card matches the code_hint the operator sees in tables.
 */
export function groupVoucherCode(raw: string): string {
  const code = normalizeVoucherCode(raw);
  const n = code.length;
  if (n <= 4) return code;
  if (n === 10) return `${code.slice(0, 5)}-${code.slice(5)}`;
  if (n % 4 === 0) return joinEvery(code, 4);
  if (n % 3 === 0) return joinEvery(code, 3);
  if (n % 2 === 0) return `${code.slice(0, n / 2)}-${code.slice(n / 2)}`;
  return code;
}

function normalizeVoucherCode(raw: string): string {
  return raw.toUpperCase().replace(/[^A-Z0-9]/g, "");
}

function joinEvery(code: string, size: number): string {
  const parts: string[] = [];
  for (let i = 0; i < code.length; i += size) {
    parts.push(code.slice(i, i + size));
  }
  return parts.join("-");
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
    parts.push(v.shared_users > 1 ? `${v.shared_users} devices` : "One device");
  }
  if (v.max_redemptions != null) {
    parts.push(
      v.max_redemptions > 1
        ? `${v.max_redemptions} redemptions`
        : "Single use",
    );
  }
  return parts.join(" · ") || "Redeem at the login page";
}

/** Minimal Code128B barcode encoder → SVG path. */
export function code128Svg(text: string, height = 48): string {
  const CODE_B = 104;
  const STOP = 106;
  // Patterns for digits/uppercase only subset — expand for full alphabet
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

  const moduleWidth = 1.6;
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

export type PrintLayout = "a4-2x4" | "a4-3x3" | "roll-58" | "roll-80";

export type PrintOpts = {
  brand?: string;
  layout?: PrintLayout;
  showPrice?: boolean;
  showBarcode?: boolean;
  copies?: number;
};

export function buildPremiumVoucherPrintHTML(
  vouchers: PrintVoucher[],
  opts?: PrintOpts,
): string {
  const brand = opts?.brand || "Syntropy";
  const layout = opts?.layout || "a4-2x4";
  const showPrice = opts?.showPrice !== false;
  const showBarcode = opts?.showBarcode !== false;
  const copies = Math.min(5, Math.max(1, opts?.copies ?? 1));
  const minWidth =
    layout === "roll-58" ? "200px" : layout === "roll-80" ? "260px" : layout === "a4-3x3" ? "180px" : "240px";
  const pageSize =
    layout === "roll-58"
      ? "58mm auto"
      : layout === "roll-80"
        ? "80mm auto"
        : "A4";
  const cards = vouchers
    .map((v) => {
      const raw = normalizeVoucherCode(v.code);
      const code = groupVoucherCode(raw);
      // The barcode carries the ungrouped code so a scan yields the exact
      // value the portal expects, whatever grouping the card prints with.
      const barcode = code128Svg(raw, 44);
      return `
      <article class="card">
        <header class="top">
          <span class="brand">${escapeHtml(brand)}</span>
          <span class="badge">SECURE ACCESS</span>
        </header>
        <p class="plan">${escapeHtml(v.package_name || "Wi‑Fi access")}</p>
        <div class="code">${escapeHtml(code)}</div>
        ${showBarcode ? `<div class="barcode">${barcode}</div>` : ""}
        <dl class="meta">
          ${showPrice ? `<div><dt>Price</dt><dd>${formatMoneyKobo(v.price_kobo)}</dd></div>` : ""}
          <div><dt>Duration</dt><dd>${escapeHtml(v.duration_label || "—")}</dd></div>
          <div><dt>Valid until</dt><dd>${escapeHtml(v.expires_label || "90 days")}</dd></div>
        </dl>
        <footer class="foot">
          <span>${escapeHtml(voucherFootnote(v))}</span>
          <span class="serial">SN ${escapeHtml(raw.slice(0, 4))}…${escapeHtml(raw.slice(-2))}</span>
        </footer>
      </article>`;
    })
    .join("");
  const repeated = Array.from({ length: copies }, () => cards).join("");

  return `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <title>${escapeHtml(brand)} Vouchers</title>
  <style>
    @page { margin: 10mm; size: ${pageSize}; }
    * { box-sizing: border-box; }
    body {
      margin: 0; padding: 16px;
      font-family: "Segoe UI", system-ui, -apple-system, sans-serif;
      background: #f4f4f5; color: #09090b;
    }
    h1 { font-size: 14px; letter-spacing: 0.12em; text-transform: uppercase; color: #71717a; margin: 0 0 16px; }
    .grid {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(${minWidth}, 1fr));
      gap: 12px;
    }
    .card {
      background: #fff;
      border: 1px solid #e4e4e7;
      border-radius: 12px;
      padding: 16px 14px 12px;
      position: relative;
      overflow: hidden;
      break-inside: avoid;
      box-shadow: 0 1px 2px rgb(0 0 0 / 4%);
    }
    .card::before {
      content: "";
      position: absolute; inset: 0 0 auto 0; height: 3px;
      background: linear-gradient(90deg, #0f766e, #14b8a6);
    }
    .top { display: flex; justify-content: space-between; align-items: center; margin-bottom: 8px; }
    .brand { font-size: 11px; font-weight: 700; letter-spacing: 0.14em; text-transform: uppercase; color: #0f766e; }
    .badge {
      font-size: 9px; font-weight: 700; letter-spacing: 0.08em;
      color: #0f766e; border: 1px solid #99f6e4; background: #f0fdfa;
      border-radius: 999px; padding: 2px 8px;
    }
    .plan { margin: 0 0 10px; font-size: 12px; color: #52525b; font-weight: 500; }
    .code {
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
      font-size: 22px; font-weight: 800; letter-spacing: 0.18em;
      text-align: center; color: #09090b; margin: 8px 0 10px;
    }
    .barcode { display: flex; justify-content: center; margin: 0 0 12px; }
    .barcode svg { max-width: 100%; height: auto; }
    .meta {
      display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 6px;
      margin: 0; border-top: 1px dashed #e4e4e7; padding-top: 10px;
    }
    .meta dt { font-size: 9px; text-transform: uppercase; letter-spacing: 0.06em; color: #a1a1aa; margin: 0; }
    .meta dd { margin: 2px 0 0; font-size: 11px; font-weight: 600; color: #18181b; }
    .foot {
      display: flex; justify-content: space-between; margin-top: 10px;
      font-size: 9px; color: #a1a1aa; text-transform: uppercase; letter-spacing: 0.04em;
    }
    .serial { font-family: ui-monospace, monospace; }
    @media print {
      body { background: #fff; padding: 0; }
      .card { box-shadow: none; }
    }
  </style>
</head>
<body>
  <h1>${escapeHtml(brand)} · Access vouchers</h1>
  <div class="grid">${repeated}</div>
  <script>window.onload=function(){window.print()}</script>
</body>
</html>`;
}

function escapeHtml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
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
