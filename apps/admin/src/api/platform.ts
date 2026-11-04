import { isSupportRead } from "./guard";
import { apiOrigin } from "./origin";
import {
  clearSupportSession,
  currentSupport,
  getAccessToken,
  setSupportSession,
  supportTokenFor,
} from "./session";

export { isProtectedOrg, isSupportRead, protectedOrgID, purgeDaysLeft } from "./guard";

export { ApiError, authFailed, roleForbidden } from "./errors";
import { ApiError } from "./errors";

function headers(access: string | null): Headers {
  const value = new Headers({
    Accept: "application/json",
    "Content-Type": "application/json",
    "X-Syntropy-Client": "admin",
  });
  if (access) value.set("Authorization", `Bearer ${access}`);
  return value;
}

async function readError(res: Response): Promise<ApiError> {
  let code = "";
  let message = `Request failed (${res.status}).`;
  try {
    const body = (await res.json()) as { error?: { code?: unknown; message?: unknown } };
    if (typeof body.error?.message === "string" && body.error.message.length > 0) {
      message = body.error.message;
    }
    if (typeof body.error?.code === "string") code = body.error.code;
  } catch {
    // Empty and non-JSON bodies still surface the status.
  }
  return new ApiError(res.status, code, message);
}

async function send(path: string, access: string | null, init?: RequestInit): Promise<unknown> {
  let res: Response;
  try {
    res = await fetch(`${apiOrigin()}${path}`, {
      method: init?.method ?? "GET",
      body: init?.body,
      credentials: "include",
      headers: headers(access),
    });
  } catch {
    throw new ApiError(0, "NETWORK", "Could not reach the API.");
  }
  if (!res.ok) throw await readError(res);
  if (res.status === 204) return null;
  const text = await res.text();
  if (!text) return null;
  return JSON.parse(text) as unknown;
}

export function platformSend(path: string, init?: RequestInit): Promise<unknown> {
  return send(path, getAccessToken(), init);
}

export type OrgRow = {
  id: string;
  name: string;
  status: string;
  created_at: string;
  subscription_status: string | null;
  deleted_at?: string | null;
  purge_after?: string | null;
  purged_at?: string | null;
};


export async function listOrgs(): Promise<OrgRow[]> {
  const body = (await platformSend("/v1/platform/orgs")) as { organizations?: OrgRow[] };
  return body.organizations ?? [];
}

export async function getOrg(id: string): Promise<OrgRow> {
  return (await platformSend(`/v1/platform/orgs/${encodeURIComponent(id)}`)) as OrgRow;
}

export type OrgSubscription = {
  status: string;
  billing_source: string;
  trial_ends_at: string | null;
  past_due_until: string | null;
  amount_kobo: number | null;
};

export async function getSubscription(id: string): Promise<OrgSubscription> {
  return (await platformSend(`/v1/platform/orgs/${encodeURIComponent(id)}/subscription`)) as OrgSubscription;
}

export async function setOrgStatus(
  id: string,
  action: "suspend" | "restore" | "delete",
  name: string,
  confirm?: string,
): Promise<void> {
  // FR-57: delete sends exactly what the operator typed; nothing is filled in.
  const body: { confirm_name: string; confirm?: string } = { confirm_name: name };
  if (action === "delete") body.confirm = confirm ?? "";
  await platformSend(`/v1/platform/orgs/${encodeURIComponent(id)}/${action}`, {
    method: "POST",
    body: JSON.stringify(body),
  });
}

export async function undeleteOrg(id: string, name: string): Promise<OrgRow> {
  return (await platformSend(`/v1/platform/orgs/${encodeURIComponent(id)}/undelete`, {
    method: "POST",
    body: JSON.stringify({ confirm_name: name }),
  })) as OrgRow;
}

// FR-56: build the export, download it once, and hand the browser a file.
// The server deletes the export after a full download; nothing is kept here.
export async function downloadOrgExport(id: string): Promise<Blob> {
  const made = (await platformSend(`/v1/platform/orgs/${encodeURIComponent(id)}/export`, {
    method: "POST",
    body: "{}",
  })) as { export_id?: string };
  if (!made.export_id) throw new ApiError(500, "EXPORT_FAILED", "The export was not created.");
  let res: Response;
  try {
    res = await fetch(
      `${apiOrigin()}/v1/platform/orgs/${encodeURIComponent(id)}/exports/${encodeURIComponent(made.export_id)}`,
      { credentials: "include", headers: headers(getAccessToken()), cache: "no-store" },
    );
  } catch {
    throw new ApiError(0, "NETWORK", "Could not reach the API.");
  }
  if (!res.ok) throw await readError(res);
  return res.blob();
}

export type PlanRow = {
  id: string;
  code: string;
  interval: string;
  amount_kobo: number | null;
  currency: string;
  max_sites: number;
  max_routers: number;
  active: boolean;
};

export async function listPlans(): Promise<PlanRow[]> {
  const body = (await platformSend("/v1/platform/plans")) as { plans?: PlanRow[] };
  return body.plans ?? [];
}

export type ActivationCodeRow = {
  id: string;
  code_hint: string;
  note: string;
  status: string;
  expires_at: string;
  redeemed_at?: string | null;
  redeemed_org?: string | null;
  redeemed_email?: string | null;
};

export async function listActivationCodes(): Promise<ActivationCodeRow[]> {
  const body = (await platformSend("/v1/activation/codes")) as { codes?: ActivationCodeRow[] };
  return body.codes ?? [];
}

export async function mintActivationCodes(input: {
  count: number;
  expires_in_days: number;
  note?: string;
}): Promise<Array<{ id: string; code: string; expires_at: string }>> {
  const body = (await platformSend("/v1/activation/codes", {
    method: "POST",
    body: JSON.stringify(input),
  })) as { codes?: Array<{ id: string; code: string; expires_at: string }> };
  return body.codes ?? [];
}

export async function voidActivationCode(id: string): Promise<void> {
  await platformSend(`/v1/activation/codes/${encodeURIComponent(id)}/void`, {
    method: "POST",
    body: "{}",
  });
}

export async function grantAdmin(
  email: string,
  role: "superadmin" | "support" = "support",
): Promise<{ user_id: string; role: string }> {
  return (await platformSend("/v1/platform/admins", {
    method: "POST",
    body: JSON.stringify({ email, role }),
  })) as { user_id: string; role: string };
}

export async function revokeAdmin(userID: string): Promise<void> {
  await platformSend(`/v1/platform/admins/${encodeURIComponent(userID)}/revoke`, {
    method: "POST",
    body: "{}",
  });
}

export async function completeSetup(token: string, password: string): Promise<void> {
  await send(
    "/v1/platform/admin/setup",
    null,
    { method: "POST", body: JSON.stringify({ token, password }) },
  );
}

export type SupportView = {
  name: string;
  status: string;
  sites: Array<{ id: string; name: string }>;
  routers: Array<{ id: string; name: string; status: string }>;
};

async function supportGet(token: string, path: string): Promise<unknown> {
  if (!isSupportRead("GET", path)) {
    throw new ApiError(403, "SUPPORT_READ_ONLY", "Support session is read-only.");
  }
  return send(path, token, { method: "GET" });
}

export async function openSupport(orgID: string): Promise<SupportView> {
  const issued = (await platformSend(
    `/v1/platform/orgs/${encodeURIComponent(orgID)}/support-session`,
    { method: "POST", body: "{}" },
  )) as { access_token?: string };
  if (!issued.access_token) {
    throw new ApiError(502, "SUPPORT", "Support session did not return a token.");
  }
  const platform = getAccessToken();
  setSupportSession(orgID, issued.access_token);
  if (getAccessToken() !== platform) {
    clearSupportSession();
    throw new ApiError(500, "SUPPORT", "Support session replaced the platform token.");
  }
  try {
    return await readSupport(orgID);
  } catch (err) {
    try {
      await endSupport(orgID);
    } catch {
      clearSupportSession();
    }
    throw err;
  }
}

export async function readSupport(orgID: string): Promise<SupportView> {
  const token = supportTokenFor(orgID);
  if (!token) throw new ApiError(403, "SUPPORT", "No support session for this organization.");
  const org = (await supportGet(token, "/v1/orgs/me")) as { id?: string; name?: string; status?: string };
  if (org.id && org.id !== orgID) {
    throw new ApiError(403, "SUPPORT", "Support session is for a different organization.");
  }
  const sites = (await supportGet(token, "/v1/sites")) as { items?: Array<{ id?: string; name?: string }> };
  const routers = (await supportGet(token, "/v1/routers")) as {
    items?: Array<{ id?: string; name?: string; status?: string }>;
  };
  return {
    name: org.name ?? "",
    status: org.status ?? "",
    sites: (sites.items ?? []).map((site) => ({ id: site.id ?? "", name: site.name ?? "" })),
    routers: (routers.items ?? []).map((router) => ({
      id: router.id ?? "",
      name: router.name ?? "",
      status: router.status ?? "",
    })),
  };
}

export async function endSupport(orgID: string): Promise<void> {
  const open = currentSupport();
  if (open?.orgID !== orgID) return;
  const token = open.token;
  try {
    await platformSend(`/v1/platform/orgs/${encodeURIComponent(orgID)}/support-session/end`, {
      method: "POST",
      body: "{}",
    });
  } finally {
    if (currentSupport()?.token === token) clearSupportSession();
  }
}
