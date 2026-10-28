import type { components } from "./schema";
import { apiOrigin } from "./origin";
import { hasPlatClaim } from "./plat";
import { clearSession, getAccessToken, getRefreshToken, setSession } from "./session";

type LoginRequest = components["schemas"]["LoginRequest"];
type TokenResponse = components["schemas"]["TokenResponse"];
type ErrorEnvelope = components["schemas"]["ErrorEnvelope"];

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
  if (res.status === 401) return "Invalid email or password.";
  return "Sign-in failed.";
}

export async function login(email: string, password: string): Promise<LoginResult> {
  const body: LoginRequest = { email, password };
  let res: Response;
  try {
    res = await fetch(`${apiOrigin()}/v1/auth/login`, {
      method: "POST",
      headers: {
        Accept: "application/json",
        "Content-Type": "application/json",
      },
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
    clearSession();
    return { ok: false, kind: "refused" };
  }
  setSession(access, data.refresh_token ?? null);
  return { ok: true };
}

export async function logout(): Promise<void> {
  const access = getAccessToken();
  const refresh = getRefreshToken();
  clearSession();
  if (!access) return;
  const body: { refresh_token?: string } = {};
  if (refresh) body.refresh_token = refresh;
  try {
    await fetch(`${apiOrigin()}/v1/auth/logout`, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${access}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify(body),
    });
  } catch {
    // The memory token is already gone.
  }
}
