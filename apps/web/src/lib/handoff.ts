const PREFIX = "syntropy_handoff_";

export function storeHandoff(intentId: string, token: string) {
  if (typeof window === "undefined" || !intentId || !token) return;
  sessionStorage.setItem(PREFIX + intentId, token);
  // Lax cookie survives CNA → Paystack → return when sessionStorage does not.
  document.cookie = `${PREFIX}${intentId}=${encodeURIComponent(token)}; Path=/; SameSite=Lax; Max-Age=7200`;
}

export function loadHandoff(intentId: string): string {
  if (typeof window === "undefined" || !intentId) return "";
  const fromSession = sessionStorage.getItem(PREFIX + intentId);
  if (fromSession) return fromSession;
  const key = PREFIX + intentId + "=";
  const hit = document.cookie.split("; ").find((c) => c.startsWith(key));
  return hit ? decodeURIComponent(hit.slice(key.length)) : "";
}
