/** Customer session secrets stay in HttpOnly cookies. Every mutation fetches a
 * fresh session-bound CSRF token through the same-origin API proxy. */
export type AccountContext = {
  authenticated: boolean;
  csrf_token: string;
  registration_enabled: boolean;
  purchases_enabled: boolean;
  router_slug?: string;
};
export type AccountPlan = {
  id: string;
  router_slug: string | null;
  name: string;
  status: string;
  service_type: string;
  starts_at: string;
  expires_at: string;
  bytes_used: number;
  bytes_limit: number | null;
  usage_updated_at: string | null;
};
export type AccountSession = {
  id: string;
  device_label: string;
  current: boolean;
  last_seen_at: string;
};
export type AccountOrder = {
  id: string;
  name: string;
  status: string;
  amount_kobo: number;
  currency: string;
  fulfillment: string;
  created_at: string;
};
export async function accountResult<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const data = await res.json().catch(() => null);
    throw new Error(data?.error?.message || `Request failed (${res.status})`);
  }
  return res.json() as Promise<T>;
}
export async function portalFetch(
  input: string,
  init: RequestInit = {},
): Promise<Response> {
  const url = new URL(
    input,
    typeof window === "undefined" ? "http://localhost" : window.location.origin,
  );
  const path = `${url.pathname}${url.search}`;
  const headers = new Headers(init.headers);
  if (
    init.method &&
    !["GET", "HEAD", "OPTIONS"].includes(init.method.toUpperCase())
  ) {
    const context = await accountResult<{
      authenticated: boolean;
      csrf_token: string;
    }>(
      await fetch("/v1/portal/account-session", {
        credentials: "same-origin",
        cache: "no-store",
      }),
    );
    if (context.authenticated) {
      headers.set("X-Customer-CSRF", context.csrf_token);
      headers.set("Content-Type", "application/json");
    }
  }
  return fetch(path, {
    ...init,
    headers,
    credentials: "same-origin",
    cache: "no-store",
  });
}
export function accountPath(slug: string, suffix: string): string {
  return `/v1/portal/${encodeURIComponent(slug)}/account${suffix}`;
}
export async function accountContext(slug: string): Promise<AccountContext> {
  return accountResult(
    await fetch(accountPath(slug, "/auth-context"), {
      credentials: "same-origin",
      cache: "no-store",
    }),
  );
}
export async function accountRead<T>(slug: string, suffix: string): Promise<T> {
  return accountResult(await portalFetch(accountPath(slug, suffix)));
}
export async function accountWrite<T>(
  slug: string,
  suffix: string,
  body: unknown = {},
  method = "POST",
): Promise<T> {
  const context = await accountContext(slug);
  return accountResult(
    await fetch(accountPath(slug, suffix), {
      method,
      credentials: "same-origin",
      cache: "no-store",
      headers: {
        "Content-Type": "application/json",
        "X-Customer-CSRF": context.csrf_token,
      },
      body: JSON.stringify(body),
    }),
  );
}
const claimKey = "syntropy_guest_claims_v1";
type GuestClaim = { id: string; token: string; expires: number };
export function guestClaims(): GuestClaim[] {
  try {
    const rows: unknown = JSON.parse(sessionStorage.getItem(claimKey) || "[]");
    if (!Array.isArray(rows)) return [];
    return rows.filter((row): row is GuestClaim =>
      Boolean(
        row &&
        typeof row.id === "string" &&
        typeof row.token === "string" &&
        row.token.length === 43 &&
        typeof row.expires === "number" &&
        row.expires > Date.now(),
      ),
    );
  } catch {
    return [];
  }
}
export function storeGuestClaim(id: string, token: string): void {
  try {
    sessionStorage.setItem(
      claimKey,
      JSON.stringify(
        [
          ...guestClaims().filter((row) => row.id !== id),
          { id, token, expires: Date.now() + 24 * 3600_000 },
        ].slice(-10),
      ),
    );
  } catch {
    /* A guest purchase does not depend on browser storage. */
  }
}
export function forgetGuestClaim(id: string): void {
  try {
    sessionStorage.setItem(
      claimKey,
      JSON.stringify(guestClaims().filter((row) => row.id !== id)),
    );
  } catch {
    /* storage unavailable */
  }
}
