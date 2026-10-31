// Module scope on purpose: a plat access token must not be readable from
// web storage after XSS on this origin. The refresh credential is the
// HttpOnly syntropy_refresh cookie. This script does not hold it.
// A support token is a second variable. It must not replace accessToken.
let accessToken: string | null = null;
let supportToken: string | null = null;
let supportOrgID: string | null = null;

export function getAccessToken(): string | null {
  return accessToken;
}

export function setSession(access: string): void {
  accessToken = access;
}

export function setSupportSession(orgID: string, token: string): void {
  supportToken = token;
  supportOrgID = orgID;
}

export function supportTokenFor(orgID: string): string | null {
  if (!supportToken || supportOrgID !== orgID) return null;
  return supportToken;
}

export function currentSupport(): { orgID: string; token: string } | null {
  if (!supportToken || !supportOrgID) return null;
  return { orgID: supportOrgID, token: supportToken };
}

export function clearSupportSession(): void {
  supportToken = null;
  supportOrgID = null;
}

export function clearSession(): void {
  accessToken = null;
  supportToken = null;
  supportOrgID = null;
}
