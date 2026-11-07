const supportReads = new Set(["/v1/orgs/me", "/v1/sites", "/v1/routers"]);

export function isSupportRead(method: string, path: string): boolean {
  return method === "GET" && supportReads.has(path);
}

export const protectedOrgID = "506a3ec4-2337-492c-9897-8a0d213bace8";

export function isProtectedOrg(id: string): boolean {
  return id.toLowerCase() === protectedOrgID;
}
