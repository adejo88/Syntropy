/**
 * Public API origin for browser calls.
 * - unset / "same-origin" / "" → same host as the Next app (proxied via rewrites)
 * - absolute URL → direct cross-origin calls to Core
 * - local default only when NODE_ENV is not production
 */
export function resolveApiBase(
  raw: string | undefined = process.env.NEXT_PUBLIC_SYNTROPY_API_BASE,
  nodeEnv: string | undefined = process.env.NODE_ENV,
): string {
  if (raw === undefined) {
    if (nodeEnv === "production") {
      return "";
    }
    return "http://localhost:8080";
  }
  const v = raw.trim();
  if (v === "" || v === "same-origin" || v === "/") {
    return "";
  }
  return v.replace(/\/$/, "");
}
