import type { components } from "./schema";
import { apiOrigin } from "./origin";
import { hasPlatClaim } from "./plat";
import { clearSession, getAccessToken, setSession } from "./session";

type LoginRequest = components["schemas"]["LoginRequest"];
type TokenResponse = components["schemas"]["TokenResponse"];
type ErrorEnvelope = components["schemas"]["ErrorEnvelope"];

const clientHeader = "X-Syntropy-Client";

export type LoginResult =
  | { ok: true }
  | { ok: false; kind: "refused" }
  | { ok: false; kind: "error"; message: string };

async function errorMessage(res: Response): Promise<string> {
  try {
    const body = (await res.json()) as ErrorEnvelope;
    const message = body.error?.message;
    if (typeof message === "string" && message.length > 0) return message;
  } catch {
    // The API sometimes replies with an empty body.
  }
  if (res.status === 401) return "Invalid email, password, or authenticator code.";
  return "Sign-in failed.";
}

function platformHeaders(access?: string | null): Headers {
  const headers = new Headers({
    Accept: "application/json",
    "Content-Type": "application/json",
    [clientHeader]: "admin",
  });
  if (access) headers.set("Authorization", `Bearer ${access}`);
  return headers;
}

export async function login(email: string, password: string, totpCode = ""): Promise<LoginResult> {
  const body: LoginRequest & { totp_code?: string } = { email, password };
  if (totpCode.trim()) body.totp_code = totpCode.trim();
  let res: Response;
  try {
    res = await fetch(`${apiOrigin()}/v1/auth/login`, {
      method: "POST",
      credentials: "include",
      headers: platformHeaders(),
      body: JSON.stringify(body),
    });
  } catch {
    clearSession();
    return { ok: false, kind: "error", message: "Could not reach the API." };
  }
  if (!res.ok) {
    clearSession();
    return { ok: false, kind: "error", message: await errorMessage(res) };
  }
  let data: TokenResponse;
  try {
    data = (await res.json()) as TokenResponse;
  } catch {
    clearSession();
    return { ok: false, kind: "error", message: "Sign-in failed." };
  }
  const access = data.access_token;
  if (!access || !hasPlatClaim(access)) {
    if (access) setSession(access);
    await logout();
    if (!access) return { ok: false, kind: "error", message: "Sign-in failed." };
    return { ok: false, kind: "refused" };
  }
  setSession(access);
  return { ok: true };
}

// restoreSession refreshes the HttpOnly cookie. The access token stays in memory.
export async function restoreSession(): Promise<boolean> {
  let res: Response;
  try {
    res = await fetch(`${apiOrigin()}/v1/auth/refresh`, {
      method: "POST",
      credentials: "include",
      headers: platformHeaders(),
      body: "{}",
    });
  } catch {
    clearSession();
    return false;
  }
  if (!res.ok) {
    clearSession();
    return false;
  }
  let data: TokenResponse;
  try {
    data = (await res.json()) as TokenResponse;
  } catch {
    clearSession();
    return false;
  }
  const access = data.access_token;
  if (!access || !hasPlatClaim(access)) {
    if (access) setSession(access);
    await logout();
    return false;
  }
  setSession(access);
  return true;
}

export async function logout(): Promise<void> {
  const access = getAccessToken();
  clearSession();
  try {
    await fetch(`${apiOrigin()}/v1/auth/logout`, {
      method: "POST",
      credentials: "include",
      headers: platformHeaders(access),
      body: "{}",
    });
  } catch {
    // The memory token is already gone. The cookie clear is best-effort.
  }
}
