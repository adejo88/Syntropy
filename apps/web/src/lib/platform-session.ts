/**
 * Platform console session (admin host only).
 *
 * - The access token lives in memory only: never localStorage/sessionStorage,
 *   so nothing on the tenant site can read it and a reload starts clean.
 * - The refresh credential is the API's host-only, HttpOnly, SameSite=Strict
 *   syntropy_refresh cookie on the admin host. Every call is same-origin
 *   through the Next /v1 proxy, so the browser's Origin is the admin origin
 *   and the API sets member.is_platform_admin on login and refresh.
 * - X-Syntropy-Client: admin marks the call as the platform client; a
 *   cross-site form cannot set it.
 */

export const PLATFORM_CLIENT_HEADER = "X-Syntropy-Client";

export type PlatformClaims = {
  sub?: string;
  email?: string;
  role?: string;
  plat?: boolean;
  exp?: number;
};

export type LoginResult =
  | { ok: true }
  | { ok: false; mfa: "required" | "invalid" }
  | { ok: false; error: string; code?: string };

type Listener = () => void;

let accessToken: string | null = null;
let ready = false;
let inflight: Promise<string | null> | null = null;
const listeners = new Set<Listener>();

function emit(): void {
  for (const l of listeners) l();
}

export function subscribePlatform(l: Listener): () => void {
  listeners.add(l);
  return () => listeners.delete(l);
}

export function getPlatformToken(): string | null {
  return accessToken;
}

/** True once the first silent refresh has finished (either way). */
export function platformReady(): boolean {
  return ready;
}

export function decodeClaims(token: string | null | undefined): PlatformClaims | null {
  if (!token) return null;
  const parts = token.split(".");
  if (parts.length !== 3) return null;
  try {
    const b64 = parts[1].replace(/-/g, "+").replace(/_/g, "/");
    const json = typeof atob === "function" ? atob(b64) : Buffer.from(b64, "base64").toString("utf8");
    return JSON.parse(json) as PlatformClaims;
  } catch {
    return null;
  }
}

function setToken(token: string | null): void {
  accessToken = token;
  ready = true;
  emit();
}

/** For tests only. */
export function resetPlatformSessionForTest(): void {
  accessToken = null;
  ready = false;
  inflight = null;
  listeners.clear();
}

function headers(): Headers {
  return new Headers({
    Accept: "application/json",
    "Content-Type": "application/json",
    [PLATFORM_CLIENT_HEADER]: "admin",
  });
}

async function errorOf(res: Response): Promise<{ code: string; message: string }> {
  try {
    const body = (await res.json()) as { error?: { code?: string; message?: string } };
    return { code: body.error?.code ?? "", message: body.error?.message ?? `Request failed (${res.status}).` };
  } catch {
    return { code: "", message: `Request failed (${res.status}).` };
  }
}

type IssuedSession = {
  access_token?: string;
  member?: { is_platform_admin?: boolean };
};

// Authula access tokens do not carry org, role, or plat. The login and refresh
// JSON member is the platform flag.
function acceptedAccessToken(body: IssuedSession): string | null {
  if (!body.access_token) return null;
  return body.member?.is_platform_admin === true ? body.access_token : null;
}

/** Sign in on the admin host. A session that is not a platform admin is refused and discarded. */
export async function platformLogin(email: string, password: string, totpCode?: string): Promise<LoginResult> {
  let res: Response;
  try {
    res = await fetch("/v1/auth/login", {
      method: "POST",
      credentials: "same-origin",
      headers: headers(),
      body: JSON.stringify({
        email: email.trim().toLowerCase(),
        password,
        ...(totpCode ? { totp_code: totpCode.replace(/\s+/g, "") } : {}),
      }),
    });
  } catch {
    return { ok: false, error: "Could not reach the API." };
  }
  if (!res.ok) {
    const err = await errorOf(res);
    if (err.code === "MFA_REQUIRED") return { ok: false, mfa: "required" };
    if (err.code === "MFA_INVALID") return { ok: false, mfa: "invalid" };
    if (err.code === "ACCOUNT_LOCKED" || err.code === "RATE_LIMITED") {
      return { ok: false, error: "Too many attempts. Wait a few minutes and try again.", code: err.code };
    }
    return { ok: false, error: "Invalid email or password.", code: err.code };
  }
  const body = (await res.json()) as IssuedSession;
  const token = acceptedAccessToken(body);
  if (!token) {
    await platformLogout();
    return { ok: false, error: "This account is not a platform administrator.", code: "NOT_PLATFORM_ADMIN" };
  }
  setToken(token);
  return { ok: true };
}

/**
 * Exchange the refresh cookie for a new plat access token. Concurrent callers
 * share one request (the API rotates the refresh token on every use).
 */
export function refreshPlatform(): Promise<string | null> {
  if (inflight) return inflight;
  inflight = (async () => {
    try {
      const res = await fetch("/v1/auth/refresh", {
        method: "POST",
        credentials: "same-origin",
        headers: headers(),
      });
      if (!res.ok) {
        setToken(null);
        return null;
      }
      const body = (await res.json()) as IssuedSession;
      const token = acceptedAccessToken(body);
      setToken(token);
      return token;
    } catch {
      setToken(null);
      return null;
    } finally {
      inflight = null;
    }
  })();
  return inflight;
}

export async function platformLogout(): Promise<void> {
  const token = accessToken;
  setToken(null);
  try {
    const h = headers();
    if (token) h.set("Authorization", `Bearer ${token}`);
    await fetch("/v1/auth/logout", { method: "POST", credentials: "same-origin", headers: h });
  } catch {
    // The in-memory token is already gone; the cookie expires on its own.
  }
}

/**
 * fetch for /v1/platform/*: Bearer from memory, one silent refresh on 401,
 * then the caller sees the error.
 */
export async function platformFetch(path: string, init: RequestInit = {}): Promise<Response> {
  const send = (token: string | null) => {
    const h = new Headers(init.headers);
    if (!h.has("Accept")) h.set("Accept", "application/json");
    if (init.body && !h.has("Content-Type")) h.set("Content-Type", "application/json");
    h.set(PLATFORM_CLIENT_HEADER, "admin");
    if (token) h.set("Authorization", `Bearer ${token}`);
    return fetch(path, { ...init, credentials: "same-origin", headers: h });
  };
  let token = accessToken ?? (await refreshPlatform());
  let res = await send(token);
  if (res.status === 401) {
    token = await refreshPlatform();
    if (token) res = await send(token);
  }
  return res;
}
