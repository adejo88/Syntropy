/** Client session keys for operator / agent consoles. */

export const ADMIN_TOKEN_KEY = "syntropy_admin_token";
export const AGENT_TOKEN_KEY = "syntropy_agent_token";
export const AGENT_ID_KEY = "syntropy_agent_id";
export const AGENT_BALANCE_KEY = "syntropy_agent_balance";

export const LAB_ADMIN_EMAIL = "admin@lab.syntropy.io";
export const LAB_ADMIN_PASSWORD = "ChangeMe-Lab-Admin-1!";

export function subscribeStorage(onStoreChange: () => void) {
  window.addEventListener("storage", onStoreChange);
  return () => window.removeEventListener("storage", onStoreChange);
}

export function getAdminToken() {
  return localStorage.getItem(ADMIN_TOKEN_KEY) ?? "";
}

export function setAdminToken(token: string) {
  if (token) localStorage.setItem(ADMIN_TOKEN_KEY, token);
  else localStorage.removeItem(ADMIN_TOKEN_KEY);
}
