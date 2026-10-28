// Module scope on purpose: a plat access token must not be readable from
// web storage after XSS on this origin. Refresh is kept only so logout can
// revoke it. This shell does not call switch-org.
let accessToken: string | null = null;
let refreshToken: string | null = null;

export function getAccessToken(): string | null {
  return accessToken;
}

export function setSession(access: string, refresh: string | null): void {
  accessToken = access;
  refreshToken = refresh;
}

export function clearSession(): void {
  accessToken = null;
  refreshToken = null;
}

export function getRefreshToken(): string | null {
  return refreshToken;
}
