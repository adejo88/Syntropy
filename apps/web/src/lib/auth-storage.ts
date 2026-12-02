/** Client session keys and storage sync for operator / agent consoles. */

export const ADMIN_TOKEN_KEY = "syntropy_admin_token";
export const ADMIN_REFRESH_KEY = "syntropy_admin_refresh";
export const AGENT_TOKEN_KEY = "syntropy_agent_token";
export const AGENT_ID_KEY = "syntropy_agent_id";
export const AGENT_BALANCE_KEY = "syntropy_agent_balance";

const listeners = new Set<() => void>();

function emitStorageChange() {
  for (const listener of listeners) {
    listener();
  }
}

function hasLocalStorage(): boolean {
  return typeof localStorage !== "undefined";
}

function hasSessionStorage(): boolean {
  return typeof sessionStorage !== "undefined";
}

export function subscribeStorage(onStoreChange: () => void) {
  listeners.add(onStoreChange);
  const onStorage = (e: StorageEvent) => {
    if (
      !e.key ||
      e.key === ADMIN_TOKEN_KEY ||
      e.key === ADMIN_REFRESH_KEY ||
      e.key === AGENT_TOKEN_KEY
    ) {
      onStoreChange();
    }
  };
  if (typeof window !== "undefined") {
    window.addEventListener("storage", onStorage);
  }
  return () => {
    listeners.delete(onStoreChange);
    if (typeof window !== "undefined") {
      window.removeEventListener("storage", onStorage);
    }
  };
}

export function getAdminToken(): string {
  if (!hasLocalStorage()) return "";
  return localStorage.getItem(ADMIN_TOKEN_KEY) ?? "";
}

function clearRefreshStorage() {
  if (hasLocalStorage()) {
    localStorage.removeItem(ADMIN_REFRESH_KEY);
  }
  if (hasSessionStorage()) {
    sessionStorage.removeItem(ADMIN_REFRESH_KEY);
  }
}

export function setAdminToken(token: string) {
  if (!hasLocalStorage()) return;
  if (token) {
    localStorage.setItem(ADMIN_TOKEN_KEY, token);
  } else {
    localStorage.removeItem(ADMIN_TOKEN_KEY);
    clearRefreshStorage();
  }
  emitStorageChange();
}

export function getRefreshToken(): string {
  if (hasLocalStorage()) {
    const stored = localStorage.getItem(ADMIN_REFRESH_KEY);
    if (stored) return stored;
  }
  if (hasSessionStorage()) {
    const legacy = sessionStorage.getItem(ADMIN_REFRESH_KEY) ?? "";
    if (legacy && hasLocalStorage()) {
      localStorage.setItem(ADMIN_REFRESH_KEY, legacy);
      sessionStorage.removeItem(ADMIN_REFRESH_KEY);
    }
    return legacy;
  }
  return "";
}

export function setRefreshToken(token: string) {
  if (!hasLocalStorage() && !hasSessionStorage()) return;
  if (token) {
    if (hasLocalStorage()) localStorage.setItem(ADMIN_REFRESH_KEY, token);
    if (hasSessionStorage()) sessionStorage.removeItem(ADMIN_REFRESH_KEY);
  } else {
    clearRefreshStorage();
  }
  emitStorageChange();
}

export function setAdminSession(accessToken: string, refreshToken?: string) {
  if (!hasLocalStorage()) return;
  if (accessToken) {
    localStorage.setItem(ADMIN_TOKEN_KEY, accessToken);
    if (refreshToken) {
      localStorage.setItem(ADMIN_REFRESH_KEY, refreshToken);
      if (hasSessionStorage()) sessionStorage.removeItem(ADMIN_REFRESH_KEY);
    }
  } else {
    localStorage.removeItem(ADMIN_TOKEN_KEY);
    clearRefreshStorage();
  }
  emitStorageChange();
}

export function decodeJwtPayload<T extends Record<string, unknown> = Record<string, unknown>>(
  token: string,
): T | null {
  if (!token) return null;
  try {
    const parts = token.split(".");
    if (parts.length !== 3) return null;
    const normalized = parts[1].replace(/-/g, "+").replace(/_/g, "/");
    const padLen = (4 - (normalized.length % 4)) % 4;
    const b64 = normalized + "=".repeat(padLen);
    const json =
      typeof atob === "function"
        ? atob(b64)
        : Buffer.from(b64, "base64").toString("utf8");
    const payload = JSON.parse(json);
    return payload && typeof payload === "object" ? (payload as T) : null;
  } catch {
    return null;
  }
}

export function tokenExpiryMs(token: string): number | null {
  const payload = decodeJwtPayload(token);
  if (payload && typeof payload.exp === "number" && Number.isFinite(payload.exp)) {
    return payload.exp * 1000;
  }
  return null;
}

export function isTokenExpired(token: string, skewSeconds = 0): boolean {
  if (!token) return true;
  const expMs = tokenExpiryMs(token);
  if (expMs === null) return false;
  const nowSec = Math.floor(Date.now() / 1000);
  return Math.floor(expMs / 1000) <= nowSec + skewSeconds;
}
