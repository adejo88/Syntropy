const supportReads = new Set(["/v1/orgs/me", "/v1/sites", "/v1/routers"]);

export function isSupportRead(method: string, path: string): boolean {
  return method === "GET" && supportReads.has(path);
}

export const protectedOrgID = "506a3ec4-2337-492c-9897-8a0d213bace8";

export function isProtectedOrg(id: string): boolean {
  return id.toLowerCase() === protectedOrgID;
}

// Whole days until a deleted org is purged (FR-72). null when not pending.
export function purgeDaysLeft(row: { purge_after?: string | null; purged_at?: string | null }, now = Date.now()): number | null {
  if (!row.purge_after || row.purged_at) return null;
  const end = Date.parse(row.purge_after);
  if (Number.isNaN(end)) return null;
  return Math.max(0, Math.ceil((end - now) / 86_400_000));
}
