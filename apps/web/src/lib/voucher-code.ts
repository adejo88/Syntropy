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
