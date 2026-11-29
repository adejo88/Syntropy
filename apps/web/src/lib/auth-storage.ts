/** Client session keys for operator / agent consoles. */

export const ADMIN_TOKEN_KEY = "syntropy_admin_token";
export const ADMIN_REFRESH_KEY = "syntropy_admin_refresh";
const ADMIN_MEMBER_KEY = "syntropy_admin_member";

export type StoredMember = {
  role?: string;
  email?: string;
};

export function decodeJwtPayload(token: string): Record<string, unknown> | null {
  if (!token) return null;
  const parts = token.split(".");
  if (parts.length !== 3) return null;
  try {
    const b64 = parts[1].replace(/-/g, "+").replace(/_/g, "/");
    const padded = b64 + "=".repeat((4 - (b64.length % 4)) % 4);
    return JSON.parse(atob(padded)) as Record<string, unknown>;
  } catch {
    return null;
  }
}

export function setAdminMember(member: StoredMember | null) {
  if (typeof window === "undefined") return;
  if (member && (member.role || member.email)) {
    sessionStorage.setItem(
      ADMIN_MEMBER_KEY,
      JSON.stringify({ role: member.role ?? "", email: member.email ?? "" }),
    );
  } else {
    sessionStorage.removeItem(ADMIN_MEMBER_KEY);
  }
}

export function getAdminMember(): StoredMember | null {
  if (typeof window === "undefined") return null;
  const raw = sessionStorage.getItem(ADMIN_MEMBER_KEY);
  if (!raw) return null;
  try {
    const parsed = JSON.parse(raw) as StoredMember;
    if (!parsed || typeof parsed !== "object") return null;
    return parsed;
  } catch {
    return null;
  }
}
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
    setAdminMember(null);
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
  const payload = decodeJwtPayload(token);
  if (!payload) return false;
  if (typeof payload.exp === "number") {
    const now = Math.floor(Date.now() / 1000);
    return payload.exp <= now;
  }
  return false;
}
