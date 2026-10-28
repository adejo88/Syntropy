// Module scope on purpose: a plat access token must not be readable from
// web storage after XSS on this origin. The refresh credential is the
// HttpOnly syntropy_refresh cookie. This script does not hold it.
let accessToken: string | null = null;

export function getAccessToken(): string | null {
  return accessToken;
}

export function setSession(access: string): void {
  accessToken = access;
}

export function clearSession(): void {
  accessToken = null;
}
