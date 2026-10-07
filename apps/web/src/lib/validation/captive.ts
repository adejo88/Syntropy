import { z } from "zod";

/**
 * RFC 8908 application/captive-portal+json state document.
 * Field names are the exact RFC wire names (kebab-case).
 */
export const captiveStateSchema = z.object({
  captive: z.boolean(),
  "user-portal-url": z.string().optional(),
  "can-extend-session": z.boolean().optional(),
  /** Whole seconds until expires_at; omitted when captive. */
  "seconds-remaining": z.number().int().nonnegative().optional(),
  /**
   * bytes_limit - bytes_used. Omitted when the entitlement is uncapped
   * (bytes_limit IS NULL). May exceed 2^32 — display only, never recompute.
   */
  "bytes-remaining": z.number().int().nonnegative().optional(),
});

export type CaptiveState = z.infer<typeof captiveStateSchema>;

/** Parse unknown JSON as an RFC 8908 state document; null when malformed. */
export function parseCaptiveState(value: unknown): CaptiveState | null {
  const parsed = captiveStateSchema.safeParse(value);
  return parsed.success ? parsed.data : null;
}

/**
 * URL for the RFC 8908 captive portal state endpoint — the same shape the
 * bootstrap script advertises via DHCPv4 Option 114 (RFC 8910 §4.1).
 * Kept free of "@/..." aliases so it is importable under `node --test`.
 */
export function captiveStateUrl(
  apiBase: string,
  slug: string,
  mac?: string,
  ip?: string,
): string {
  const base = (apiBase || "").replace(/\/+$/, "");
  const params = new URLSearchParams();
  if (mac) params.set("mac", mac);
  if (ip) params.set("ip", ip);
  const q = params.toString();
  return `${base}/v1/captive/${encodeURIComponent(slug)}${q ? `?${q}` : ""}`;
}

/** Fetch and validate an RFC 8908 state document. fetchImpl injectable for tests. */
export async function getCaptiveState(
  url: string,
  fetchImpl: typeof fetch = fetch,
): Promise<CaptiveState> {
  const res = await fetchImpl(url, {
    cache: "no-store",
    headers: { Accept: "application/captive-portal+json, application/json;q=0.9" },
  });
  if (!res.ok) {
    throw new Error(`captive ${res.status}`);
  }
  const state = parseCaptiveState(await res.json());
  if (!state) {
    throw new Error("captive invalid payload");
  }
  return state;
}
