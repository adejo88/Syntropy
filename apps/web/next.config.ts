import type { NextConfig } from "next";

/**
 * Proxy Core API under the web origin so the browser never needs a separate
 * CORS/API host. Destination is resolved at build time (standalone).
 *
 * Prefer SYNTROPY_API_PROXY_TARGET (private or public Core URL).
 * Fall back to NEXT_PUBLIC_SYNTROPY_API_BASE when it is an absolute URL.
 */
function apiProxyTarget(): string {
  const proxy = process.env.SYNTROPY_API_PROXY_TARGET?.trim();
  if (proxy) return proxy.replace(/\/$/, "");

  const pub = process.env.NEXT_PUBLIC_SYNTROPY_API_BASE?.trim();
  if (pub && pub !== "same-origin" && pub !== "/" && /^https?:\/\//i.test(pub)) {
    return pub.replace(/\/$/, "");
  }

  return "http://localhost:8080";
}

const apiTarget = apiProxyTarget();

// Dev server only: hosts other than localhost (e.g. a LAN IP that hotspot
// clients reach the portal on) must be listed or Next blocks /_next dev
// resources and the page never hydrates (buttons do nothing).
const allowedDevOrigins = (process.env.SYNTROPY_DEV_ALLOWED_ORIGINS ?? "")
  .split(",")
  .map((h) => h.trim())
  .filter(Boolean);

const nextConfig: NextConfig = {
  output: "standalone",
  ...(allowedDevOrigins.length ? { allowedDevOrigins } : {}),
  async headers() {
    return [{ source: "/p/:path*", headers: [
      { key: "Referrer-Policy", value: "no-referrer" },
      { key: "X-Frame-Options", value: "DENY" },
    ] }];
  },
  async rewrites() {
    return [
      { source: "/v1/:path*", destination: `${apiTarget}/v1/:path*` },
      { source: "/healthz", destination: `${apiTarget}/healthz` },
      { source: "/readyz", destination: `${apiTarget}/readyz` },
      { source: "/docs", destination: `${apiTarget}/docs` },
      { source: "/docs/:path*", destination: `${apiTarget}/docs/:path*` },
      { source: "/bootstrap/:path*", destination: `${apiTarget}/bootstrap/:path*` },
      { source: "/network-config/:path*", destination: `${apiTarget}/network-config/:path*` },
      { source: "/hotspot/:path*", destination: `${apiTarget}/hotspot/:path*` },
      { source: "/openapi.yaml", destination: `${apiTarget}/openapi.yaml` },
      { source: "/openapi.json", destination: `${apiTarget}/openapi.json` },
      { source: "/openapi/:path*", destination: `${apiTarget}/openapi/:path*` },
    ];
  },
};

export default nextConfig;
