const DEFAULT_ORIGIN = "https://api.syntropy.com.ng";

export function apiOrigin(): string {
  const configured = import.meta.env.VITE_API_ORIGIN?.trim();
  if (!configured) return DEFAULT_ORIGIN;
  return configured.replace(/\/$/, "");
}
