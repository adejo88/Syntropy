import { NextResponse, type NextRequest } from "next/server";
import {
  adminCsp,
  COMMON_SECURITY_HEADERS,
  decideHost,
  parseAdminHosts,
  TENANT_CSP,
} from "@/lib/admin-host";

const adminHosts = parseAdminHosts(process.env.SYNTROPY_ADMIN_HOSTS);

function withHeaders(res: NextResponse, csp: string): NextResponse {
  res.headers.set("Content-Security-Policy", csp);
  for (const [k, v] of Object.entries(COMMON_SECURITY_HEADERS)) res.headers.set(k, v);
  return res;
}

/**
 * One build, two sites. The admin host (admin.syntropy.com.ng) serves only the
 * platform console; the tenant host never serves it. The API still enforces
 * the plat claim and admin origin; this keeps each site's surface and CSP apart.
 */
export function proxy(request: NextRequest) {
  const path = request.nextUrl.pathname;
  const decision = decideHost(request.headers.get("host"), path, adminHosts);

  if (decision.action === "not-found") {
    const res = new NextResponse("Not found", {
      status: 404,
      headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
    });
    return withHeaders(res, decision.site === "admin" ? "default-src 'none'; frame-ancestors 'none'" : TENANT_CSP);
  }
  if (decision.action === "redirect") {
    const url = request.nextUrl.clone();
    url.pathname = decision.location;
    url.search = "";
    return NextResponse.redirect(url);
  }
  if (path.startsWith("/v1/") || path.startsWith("/_next/")) {
    return NextResponse.next();
  }

  if (decision.site === "admin") {
    const nonce = Buffer.from(crypto.randomUUID()).toString("base64");
    const csp = adminCsp(nonce, process.env.NODE_ENV === "development");
    const requestHeaders = new Headers(request.headers);
    requestHeaders.set("x-nonce", nonce);
    requestHeaders.set("Content-Security-Policy", csp);
    const res = NextResponse.next({ request: { headers: requestHeaders } });
    res.headers.set("Cache-Control", "no-store");
    return withHeaders(res, csp);
  }

  const res = withHeaders(NextResponse.next(), TENANT_CSP);
  if (path.startsWith("/p/") || path === "/register/verify") res.headers.set("Referrer-Policy", "no-referrer");
  return res;
}

// Every path except immutable build assets, prefetches included, so a
// prefetch cannot reach a route the host refuses.
export const config = {
  matcher: ["/((?!_next/static|_next/image).*)"],
};
