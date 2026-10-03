const PREFIX = "syntropy_handoff_";

export function storeHandoff(intentId: string, token: string) {
  if (typeof window === "undefined" || !intentId || !token) return;
  sessionStorage.setItem(PREFIX + intentId, token);
  // Lax cookie survives CNA → Paystack → return when sessionStorage does not.
  document.cookie = `${PREFIX}${intentId}=${encodeURIComponent(token)}; Path=/; SameSite=Lax; Max-Age=7200`;
}

/** Pull `handoff` off a query string and return the search with that key removed. */
export function takeHandoffParam(search: string): { token: string; search: string } {
  const raw = search.startsWith("?") ? search.slice(1) : search;
  const q = new URLSearchParams(raw);
  const token = (q.get("handoff") ?? "").trim();
  q.delete("handoff");
  const next = q.toString();
  return { token, search: next ? `?${next}` : "" };
}

export function loadHandoff(intentId: string): string {
  if (typeof window === "undefined" || !intentId) return "";
  const fromURL = takeHandoffParam(window.location.search);
  if (fromURL.token) {
    storeHandoff(intentId, fromURL.token);
    const u = new URL(window.location.href);
    u.searchParams.delete("handoff");
    window.history.replaceState(null, "", u.pathname + u.search + u.hash);
    return fromURL.token;
  }
  const fromSession = sessionStorage.getItem(PREFIX + intentId);
  if (fromSession) return fromSession;
  const key = PREFIX + intentId + "=";
  const hit = document.cookie.split("; ").find((c) => c.startsWith(key));
  return hit ? decodeURIComponent(hit.slice(key.length)) : "";
}
