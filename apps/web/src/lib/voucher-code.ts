/**
 * Voucher code normalization per docs/spec/2026-10-03-portal-voucher-first-ui-spec.md §3.1.
 * Crockford-issued codes exclude I L O U; guests mistyping from paper tickets
 * substitute them constantly. S→5 / B→8 are deliberately NOT mapped: both are
 * valid letters in non-crockford (special) codes.
 */
const ALIAS_MAP: Record<string, string> = {
  O: "0",
  I: "1",
  L: "1",
  U: "V",
};

export function sanitizeVoucherCode(raw: string): string {
  return raw.trim().replace(/[\s-]+/g, "").toUpperCase();
}

export function containsAmbiguousChars(sanitized: string): boolean {
  return /[ILOU]/.test(sanitized);
}

/** Alias-fix pass; only meaningful for codes with no legitimate I L O U. */
export function applyVoucherAliases(sanitized: string): {
  code: string;
  aliasFixes: number;
} {
  let aliasFixes = 0;
  const code = sanitized.replace(/[ILOU]/g, (ch) => {
    aliasFixes += 1;
    return ALIAS_MAP[ch]!;
  });
  return { code, aliasFixes };
}

/**
 * Display grouping shared by printed voucher cards and the redeem input, so a
 * guest reads the same shape on paper and on screen. Mirrors
 * radiuswriter.GroupVoucherCode (and voucher-print's copy, which re-exports
 * this): 10 chars break 5-5, otherwise fours, then threes, then halves.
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

/** Strict entry normalization: uppercase, drop everything but A-Z0-9. */
export function normalizeVoucherCode(raw: string): string {
  return raw.toUpperCase().replace(/[^A-Z0-9]/g, "");
}

function joinEvery(code: string, size: number): string {
  const parts: string[] = [];
  for (let i = 0; i < code.length; i += size) {
    parts.push(code.slice(i, i + size));
  }
  return parts.join("-");
}
