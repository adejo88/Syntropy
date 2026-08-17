/** Client session keys for operator / agent consoles. */

export const ADMIN_TOKEN_KEY = "syntropy_admin_token";
export const ADMIN_REFRESH_KEY = "syntropy_admin_refresh";
export const AGENT_TOKEN_KEY = "syntropy_agent_token";
export const AGENT_ID_KEY = "syntropy_agent_id";
export const AGENT_BALANCE_KEY = "syntropy_agent_balance";

export function subscribeStorage(onStoreChange: () => void) {
  window.addEventListener("storage", onStoreChange);
  return () => window.removeEventListener("storage", onStoreChange);
}

export function getAdminToken() {
  return localStorage.getItem(ADMIN_TOKEN_KEY) ?? "";
}

export function setAdminToken(token: string) {
  if (token) localStorage.setItem(ADMIN_TOKEN_KEY, token);
  else {
    localStorage.removeItem(ADMIN_TOKEN_KEY);
    setRefreshToken("");
  }
}

export function getRefreshToken() {
  if (typeof window === "undefined") return "";
  return sessionStorage.getItem(ADMIN_REFRESH_KEY) ?? "";
}

export function setRefreshToken(token: string) {
  if (typeof window === "undefined") return;
  if (token) sessionStorage.setItem(ADMIN_REFRESH_KEY, token);
  else sessionStorage.removeItem(ADMIN_REFRESH_KEY);
}

export function isTokenExpired(token: string): boolean {
  if (!token) return true;
  try {
    const parts = token.split(".");
    if (parts.length !== 3) return false;
    const payload = JSON.parse(atob(parts[1]));
    if (payload && typeof payload.exp === "number") {
      const now = Math.floor(Date.now() / 1000);
      return payload.exp <= now;
    }
    return false;
  } catch {
    return false;
  }
}
