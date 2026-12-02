import { resolveApiBase } from "./api-base.ts";
import {
  getAdminToken,
  getRefreshToken,
  isTokenExpired,
  setAdminSession,
  setAdminToken,
} from "./auth-storage.ts";

/** Refresh proactively this many seconds before access-token expiry. */
export const ADMIN_REFRESH_SKEW_SEC = 60;
const FETCH_REFRESH_SKEW_SEC = 30;

export type RefreshOutcome = {
  token: string;
  /** True when no refresh credential exists or the server rejected it (400/401/403). */
  rejected: boolean;
};

let inflight: Promise<RefreshOutcome> | null = null;

/** For tests only. */
export function resetAdminSessionForTest(): void {
  inflight = null;
}

function notifyExpired(): void {
  setAdminToken("");
  if (typeof window !== "undefined") {
    window.dispatchEvent(new Event("syntropy_auth_expired"));
  }
}

async function withCrossTabLock<T>(fn: () => Promise<T>): Promise<T> {
  const locks = typeof navigator !== "undefined" ? navigator.locks : undefined;
  if (locks && typeof locks.request === "function") {
    return locks.request("syntropy_admin_refresh", fn);
  }
  return fn();
}

/**
 * Single-flight refresh for tenant admin / operator sessions.
 * Concurrent callers (and browser tabs via Web Locks) share the rotated token
 * instead of racing on a single-use refresh credential.
 */
export function refreshAdminAccess(failedToken?: string): Promise<RefreshOutcome> {
  if (inflight) return inflight;

  inflight = withCrossTabLock(async (): Promise<RefreshOutcome> => {
    const latest = getAdminToken();
    if (latest && latest !== failedToken && !isTokenExpired(latest, FETCH_REFRESH_SKEW_SEC)) {
      return { token: latest, rejected: false };
    }

    const refresh = getRefreshToken();
    if (!refresh) {
      return { token: "", rejected: true };
    }

    try {
      const res = await fetch(`${resolveApiBase()}/v1/auth/refresh`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ refresh_token: refresh }),
      });

      if (!res.ok) {
        if (res.status === 400 || res.status === 401 || res.status === 403) {
          setAdminToken("");
          return { token: "", rejected: true };
        }
        return { token: "", rejected: false };
      }

      const body = (await res.json().catch(() => ({}))) as {
        access_token?: unknown;
        refresh_token?: unknown;
      };
      const access = typeof body.access_token === "string" ? body.access_token : "";
      const nextRefresh =
        typeof body.refresh_token === "string" ? body.refresh_token : "";

      if (!access) {
        return { token: "", rejected: false };
      }

      setAdminSession(access, nextRefresh || undefined);
      return { token: access, rejected: false };
    } catch {
      return { token: "", rejected: false };
    }
  }).finally(() => {
    inflight = null;
  });

  return inflight;
}

export async function revokeAdminRefreshToken(refreshToken: string): Promise<void> {
  if (!refreshToken) return;
  try {
    await fetch(`${resolveApiBase()}/v1/auth/logout`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ refresh_token: refreshToken }),
      keepalive: true,
    });
  } catch {
    // Best-effort revocation; local credentials are already cleared.
  }
}

function authHeaders(access: string, init?: RequestInit): Headers {
  const headers = new Headers(init?.headers);
  headers.set("Authorization", `Bearer ${access}`);
  const isForm = typeof FormData !== "undefined" && init?.body instanceof FormData;
  if (!isForm && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  return headers;
}

export async function authFetch(
  path: string,
  token: string,
  init?: RequestInit,
): Promise<Response> {
  let access = token || getAdminToken();

  if (isTokenExpired(access, FETCH_REFRESH_SKEW_SEC)) {
    const latest = getAdminToken();
    if (latest && latest !== access && !isTokenExpired(latest, FETCH_REFRESH_SKEW_SEC)) {
      access = latest;
    } else {
      const outcome = await refreshAdminAccess(access);
      if (outcome.token) {
        access = outcome.token;
      } else if (outcome.rejected) {
        notifyExpired();
        throw new Error("Session expired. Please log in again.");
      } else if (isTokenExpired(access, 0)) {
        throw new Error("Unable to refresh session. Please try again.");
      }
    }
  }

  const res = await fetch(`${resolveApiBase()}${path}`, {
    ...init,
    headers: authHeaders(access, init),
  });

  if (res.status === 401) {
    const outcome = await refreshAdminAccess(access);
    if (outcome.token) {
      return fetch(`${resolveApiBase()}${path}`, {
        ...init,
        headers: authHeaders(outcome.token, init),
      });
    }
    if (outcome.rejected) {
      notifyExpired();
    }
  }

  return res;
}
