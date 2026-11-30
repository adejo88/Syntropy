/**
 * Host routing for the single Next.js build that serves two sites:
 *
 * - the tenant site (syntropy.com.ng, …): operator console, portal, agent desk;
 * - the platform admin host (admin.syntropy.com.ng): /platform/* only.
 *
 * Kept free of Next imports so node --test can exercise it directly.
 */

/** Lower-cased hostname without port or trailing dot. */
export function hostnameOf(host: string | null | undefined): string {
  if (!host) return "";
  let h = host.trim().toLowerCase();
  if (h.startsWith("[")) {
    const end = h.indexOf("]");
    return end > 0 ? h.slice(0, end + 1) : h;
  }
  const colon = h.lastIndexOf(":");
  if (colon > -1) h = h.slice(0, colon);
  return h.replace(/\.$/, "");
}

/** Parses SYNTROPY_ADMIN_HOSTS (comma-separated hostnames; scheme and port ignored). */
export function parseAdminHosts(raw: string | undefined): string[] {
  return (raw ?? "")
    .split(",")
    .map((h) => hostnameOf(h.trim().replace(/^https?:\/\//i, "").split("/")[0]))
    .filter(Boolean);
}

/**
 * The admin host is an exact configured hostname, or, with nothing
 * configured, any host whose first DNS label is "admin" (admin.syntropy.com.ng,
 * admin.localhost). Tenants never get their own subdomains, so the default is
 * unambiguous.
 */
export function isAdminHost(host: string | null | undefined, configured: string[]): boolean {
  const h = hostnameOf(host);
  if (!h) return false;
  if (configured.length > 0) return configured.includes(h);
  return h.includes(".") && h.split(".")[0] === "admin";
}

const PLATFORM_PREFIX = "/platform";

/** Paths both hosts serve as-is: the API proxy, health, Next assets, icons. */
const SHARED_PREFIXES = ["/v1/", "/_next/", "/brand/"];
const SHARED_EXACT = new Set([
  "/healthz",
  "/readyz",
  "/favicon.ico",
  "/icon.svg",
  "/apple-icon.png",
  "/apple-touch-icon.png",
  "/robots.txt",
]);

function isShared(path: string): boolean {
  return SHARED_EXACT.has(path) || SHARED_PREFIXES.some((p) => path.startsWith(p));
}

export function isPlatformPath(path: string): boolean {
  return path === PLATFORM_PREFIX || path.startsWith(PLATFORM_PREFIX + "/");
}

/** Old tenant-host setup page; the link now points at the admin host. */
const RETIRED = new Set(["/setup-admin"]);

export type HostDecision =
  | { action: "next"; site: "admin" | "tenant" }
  | { action: "redirect"; site: "admin"; location: string }
  | { action: "not-found"; site: "admin" | "tenant" };

/**
 * Admin host: /platform/** plus shared paths; "/" redirects to /platform;
 * everything else 404s (no operator console, portal, or agent desk there).
 * Tenant host: /platform/** 404s; everything else is unchanged.
 */
export function decideHost(host: string | null | undefined, path: string, configured: string[]): HostDecision {
  if (isAdminHost(host, configured)) {
    if (path === "/" || path === "") return { action: "redirect", site: "admin", location: PLATFORM_PREFIX };
    if (isPlatformPath(path) || isShared(path)) return { action: "next", site: "admin" };
    return { action: "not-found", site: "admin" };
  }
  if (isPlatformPath(path) || RETIRED.has(path)) return { action: "not-found", site: "tenant" };
  return { action: "next", site: "tenant" };
}

/**
 * Strict CSP for the admin host. Scripts need the per-request nonce
 * ('strict-dynamic' lets Next's nonce'd loader pull its chunks). Styles allow
 * inline attributes because the UI kit and charts set style="" at runtime.
 * The API is same-origin through the Next proxy, so connect-src is 'self'.
 */
export function adminCsp(nonce: string, dev: boolean): string {
  return [
    "default-src 'self'",
    `script-src 'self' 'nonce-${nonce}' 'strict-dynamic'${dev ? " 'unsafe-eval'" : ""}`,
    "style-src 'self' 'unsafe-inline'",
    "img-src 'self' data: blob:",
    "font-src 'self' data:",
    `connect-src 'self'${dev ? " ws: wss:" : ""}`,
    "object-src 'none'",
    "base-uri 'none'",
    "form-action 'self'",
    "frame-ancestors 'none'",
    "frame-src 'none'",
    "worker-src 'self' blob:",
    "manifest-src 'self'",
  ].join("; ");
}

/**
 * Baseline CSP for the tenant site. It is not nonce-strict: the captive
 * portal posts hotspot logins to the router's own address and API_BASE may be
 * absolute, so it locks down what is safe everywhere: no plugins, no <base>
 * rewrites, no framing.
 */
export const TENANT_CSP = ["object-src 'none'", "base-uri 'self'", "frame-ancestors 'none'"].join("; ");

/** Response headers both hosts send on pages. */
export const COMMON_SECURITY_HEADERS: Record<string, string> = {
  "X-Content-Type-Options": "nosniff",
  "X-Frame-Options": "DENY",
  "Referrer-Policy": "strict-origin-when-cross-origin",
  "Permissions-Policy": "camera=(), microphone=(), geolocation=(), payment=()",
};
