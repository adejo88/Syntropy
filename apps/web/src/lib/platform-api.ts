import { platformFetch } from "./platform-session.ts";

/**
 * The platform console only runs on the admin host and always calls the API
 * same-origin through the Next /v1 proxy, so the refresh cookie stays
 * host-only and the API sees the admin Origin.
 */
export function apiBase(): string {
  return "";
}

export const protectedOrgID = "506a3ec4-2337-492c-9897-8a0d213bace8";

export function isProtectedOrg(id: string): boolean {
  return id.toLowerCase() === protectedOrgID;
}

const supportReads = new Set(["/v1/orgs/me", "/v1/sites", "/v1/routers"]);

export function isSupportRead(method: string, path: string): boolean {
  return method === "GET" && supportReads.has(path);
}

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

/**
 * The session is gone: 401 after the silent refresh, or 403 AUTH_FORBIDDEN
 * (platform access revoked). PLATFORM_ROLE_FORBIDDEN is a support admin
 * trying a superadmin action, which is an error message, not a logout.
 */
export function authFailed(err: unknown): boolean {
  return (
    err instanceof ApiError &&
    (err.status === 401 || (err.status === 403 && err.code !== "PLATFORM_ROLE_FORBIDDEN"))
  );
}

let supportToken: string | null = null;
let supportOrgID: string | null = null;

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

async function readError(res: Response): Promise<ApiError> {
  let code = "";
  let message = `Request failed (${res.status}).`;
  try {
    const body = (await res.json()) as {
      error?: { code?: unknown; message?: unknown };
    };
    if (
      typeof body.error?.message === "string" &&
      body.error.message.length > 0
    ) {
      message = body.error.message;
    }
    if (typeof body.error?.code === "string") code = body.error.code;
  } catch {
    // Empty and non-JSON bodies still surface the status.
  }
  return new ApiError(res.status, code, message);
}

async function platformSend(
  path: string,
  _token: string,
  init?: RequestInit,
): Promise<unknown> {
  let res: Response;
  try {
    res = await platformFetch(`${apiBase()}${path}`, {
      method: init?.method ?? "GET",
      body: init?.body,
    });
  } catch (err) {
    if (err instanceof ApiError) throw err;
    throw new ApiError(0, "NETWORK", (err as Error).message || "Could not reach the API.");
  }
  if (!res.ok) throw await readError(res);
  if (res.status === 204) return null;
  const text = await res.text();
  if (!text) return null;
  return JSON.parse(text) as unknown;
}

export type PlanBreakdown = {
  plan_id: string;
  code: string;
  interval: string;
  /** null for an unbilled plan (operator). */
  amount_kobo: number | null;
  currency: string;
  /** Active, trialing and past-due orgs on the plan. */
  subscriber_count: number;
  /** Active Paystack subscriptions on a priced plan: the only revenue. */
  paying_count: number;
  total_mrr_kobo: number;
  max_sites: number;
  max_routers: number;
};

export type MonthlyTrend = {
  month_name: string;
  revenue_kobo: number;
  paying_count: number;
  total_tenants: number;
};

export type RecentActivity = {
  org_id: string;
  org_name: string;
  plan_code: string;
  status: string;
  billing_source: string;
  amount_kobo: number;
  updated_at: string;
};

export type RevenueAnalytics = {
  total_mrr_kobo: number;
  projected_arr_kobo: number;
  active_subscriptions: number;
  trialing_subscriptions: number;
  past_due_subscriptions: number;
  operator_comped_count: number;
  total_organizations: number;
  arpu_kobo: number;
  plan_breakdown: PlanBreakdown[];
  monthly_trend: MonthlyTrend[];
  recent_activity: RecentActivity[];
};

export async function getRevenueAnalytics(token: string): Promise<RevenueAnalytics> {
  return (await platformSend(
    "/v1/platform/analytics/revenue",
    token,
  )) as RevenueAnalytics;
}

export type OrgRow = {
  id: string;
  name: string;
  status: string;
  created_at: string;
  subscription_status: string | null;
  billing_source?: string | null;
  trial_ends_at?: string | null;
  current_period_end?: string | null;
  plan_id?: string | null;
  plan_code?: string | null;
  plan_name?: string | null;
  amount_kobo?: number | null;
  currency?: string | null;
  max_sites?: number | null;
  max_routers?: number | null;
  owner_email?: string | null;
  owner_name?: string | null;
  sites_count?: number;
  routers_count?: number;
};

export async function listOrgs(token: string): Promise<OrgRow[]> {
  const body = (await platformSend("/v1/platform/orgs", token)) as {
    organizations?: OrgRow[];
  };
  return body.organizations ?? [];
}

export async function getOrg(id: string, token: string): Promise<OrgRow> {
  return (await platformSend(
    `/v1/platform/orgs/${encodeURIComponent(id)}`,
    token,
  )) as OrgRow;
}

export type OrgSubscription = {
  status: string;
  billing_source: string;
  trial_ends_at: string | null;
  past_due_until: string | null;
  amount_kobo: number | null;
};

export async function getSubscription(
  id: string,
  token: string,
): Promise<OrgSubscription> {
  return (await platformSend(
    `/v1/platform/orgs/${encodeURIComponent(id)}/subscription`,
    token,
  )) as OrgSubscription;
}

export async function setOrgStatus(
  id: string,
  action: "suspend" | "restore" | "delete",
  name: string,
  token: string,
  secondConfirm?: string,
): Promise<void> {
  if (isProtectedOrg(id) && action !== "restore") {
    throw new ApiError(
      409,
      "LIVE_ORG_PROTECTED",
      "This organization cannot be suspended, deleted, or exported.",
    );
  }
  const body: { confirm_name: string; confirm?: string } = {
    confirm_name: name,
  };
  if (action === "delete") body.confirm = secondConfirm ?? "";
  await platformSend(
    `/v1/platform/orgs/${encodeURIComponent(id)}/${action}`,
    token,
    {
      method: "POST",
      body: JSON.stringify(body),
    },
  );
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

export type CreatePlanPayload = {
  code: string;
  interval?: string;
  /** null creates an unbilled plan. */
  amount_kobo: number | null;
  currency?: string;
  max_sites: number;
  max_routers: number;
  active?: boolean;
};

export type UpdatePlanPayload = {
  amount_kobo?: number;
  max_sites?: number;
  max_routers?: number;
  active?: boolean;
};

export async function listPlans(token: string): Promise<PlanRow[]> {
  const body = (await platformSend("/v1/platform/plans", token)) as {
    plans?: PlanRow[];
  };
  return body.plans ?? [];
}

export async function createPlan(
  payload: CreatePlanPayload,
  token: string,
): Promise<PlanRow> {
  return (await platformSend("/v1/platform/plans", token, {
    method: "POST",
    body: JSON.stringify(payload),
  })) as PlanRow;
}

export async function updatePlan(
  id: string,
  payload: UpdatePlanPayload,
  token: string,
): Promise<PlanRow> {
  return (await platformSend(`/v1/platform/plans/${encodeURIComponent(id)}`, token, {
    method: "PATCH",
    body: JSON.stringify(payload),
  })) as PlanRow;
}

export async function deletePlan(
  id: string,
  token: string,
): Promise<void> {
  await platformSend(`/v1/platform/plans/${encodeURIComponent(id)}`, token, {
    method: "DELETE",
  });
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

export async function listActivationCodes(
  token: string,
): Promise<ActivationCodeRow[]> {
  const body = (await platformSend("/v1/activation/codes", token)) as {
    codes?: ActivationCodeRow[];
  };
  return body.codes ?? [];
}

export async function mintActivationCodes(
  input: {
    count: number;
    expires_in_days: number;
    note?: string;
  },
  token: string,
): Promise<Array<{ id: string; code: string; expires_at: string }>> {
  const body = (await platformSend("/v1/activation/codes", token, {
    method: "POST",
    body: JSON.stringify(input),
  })) as { codes?: Array<{ id: string; code: string; expires_at: string }> };
  return body.codes ?? [];
}

export async function voidActivationCode(
  id: string,
  token: string,
): Promise<void> {
  await platformSend(`/v1/activation/codes/${encodeURIComponent(id)}/void`, token, {
    method: "POST",
    body: "{}",
  });
}

export type PlatformRole = "superadmin" | "support";

export type PlatformAdminRow = {
  user_id: string;
  email: string;
  display_name: string | null;
  role: PlatformRole | string;
  status: string;
  mfa_enrolled: boolean;
  last_login_at: string | null;
  created_at: string;
};

export type PlatformMe = { user_id: string; email: string; role: PlatformRole | string };

/** The caller's live role (re-read from the database on every request). */
export async function getPlatformMe(token: string): Promise<PlatformMe> {
  return (await platformSend("/v1/platform/me", token)) as PlatformMe;
}

export async function listAdmins(token: string): Promise<PlatformAdminRow[]> {
  const body = (await platformSend("/v1/platform/admins", token)) as { admins?: PlatformAdminRow[] };
  return body.admins ?? [];
}

export async function grantAdmin(
  email: string,
  token: string,
  role: PlatformRole = "support",
): Promise<{ user_id: string }> {
  return (await platformSend("/v1/platform/admins", token, {
    method: "POST",
    body: JSON.stringify({ email: email.trim().toLowerCase(), role }),
  })) as { user_id: string };
}

export async function setAdminRole(userID: string, role: PlatformRole, token: string): Promise<void> {
  await platformSend(`/v1/platform/admins/${encodeURIComponent(userID)}`, token, {
    method: "PATCH",
    body: JSON.stringify({ role }),
  });
}

export type MfaStatus = { enabled: boolean; pending: boolean };

export async function getMfaStatus(token: string): Promise<MfaStatus> {
  return (await platformSend("/v1/platform/mfa", token)) as MfaStatus;
}

export async function enrollMfa(token: string): Promise<{ secret: string; otpauth_uri: string }> {
  return (await platformSend("/v1/platform/mfa/enroll", token, { method: "POST", body: "{}" })) as {
    secret: string;
    otpauth_uri: string;
  };
}

export async function confirmMfa(code: string, token: string): Promise<void> {
  await platformSend("/v1/platform/mfa/confirm", token, {
    method: "POST",
    body: JSON.stringify({ code: code.replace(/\s+/g, "") }),
  });
}

export async function disableMfa(code: string, token: string): Promise<void> {
  await platformSend("/v1/platform/mfa/disable", token, {
    method: "POST",
    body: JSON.stringify({ code: code.replace(/\s+/g, "") }),
  });
}

export async function revokeAdmin(
  userID: string,
  token: string,
): Promise<void> {
  await platformSend(
    `/v1/platform/admins/${encodeURIComponent(userID)}/revoke`,
    token,
    {
      method: "POST",
      body: "{}",
    },
  );
}

export async function exportOrg(id: string, token: string): Promise<void> {
  if (isProtectedOrg(id)) {
    throw new ApiError(
      409,
      "LIVE_ORG_PROTECTED",
      "This organization cannot be exported.",
    );
  }
  const issued = (await platformSend(
    `/v1/platform/orgs/${encodeURIComponent(id)}/export`,
    token,
    {
      method: "POST",
      body: "{}",
    },
  )) as { export_id?: string };
  if (!issued.export_id) {
    throw new ApiError(502, "EXPORT", "Export did not return an id.");
  }
  let res: Response;
  try {
    res = await platformFetch(
      `${apiBase()}/v1/platform/orgs/${encodeURIComponent(id)}/exports/${encodeURIComponent(issued.export_id)}`,
      { method: "GET", headers: { Accept: "application/gzip" } },
    );
  } catch {
    throw new ApiError(0, "NETWORK", "Could not reach the API.");
  }
  if (!res.ok) throw await readError(res);
  const blob = await res.blob();
  if (typeof window !== "undefined") {
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = `syntropy-org-${id}.gz`;
    link.rel = "noopener";
    document.body.appendChild(link);
    link.click();
    link.remove();
    // Revoking synchronously can cancel the download in some browsers.
    window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
  }
}

export type SupportView = {
  name: string;
  status: string;
  sites: Array<{ id: string; name: string }>;
  routers: Array<{ id: string; name: string; status: string }>;
};

async function supportGet(token: string, path: string): Promise<unknown> {
  if (!isSupportRead("GET", path)) {
    throw new ApiError(
      403,
      "SUPPORT_READ_ONLY",
      "Support session is read-only.",
    );
  }
  let res: Response;
  try {
    res = await fetch(`${apiBase()}${path}`, {
      method: "GET",
      headers: {
        Accept: "application/json",
        Authorization: `Bearer ${token}`,
        "X-Syntropy-Client": "admin",
      },
    });
  } catch {
    throw new ApiError(0, "NETWORK", "Could not reach the API.");
  }
  if (!res.ok) throw await readError(res);
  return res.json();
}

export async function openSupport(
  orgID: string,
  token: string,
): Promise<SupportView> {
  const issued = (await platformSend(
    `/v1/platform/orgs/${encodeURIComponent(orgID)}/support-session`,
    token,
    { method: "POST", body: "{}" },
  )) as { access_token?: string };
  if (!issued.access_token) {
    throw new ApiError(
      502,
      "SUPPORT",
      "Support session did not return a token.",
    );
  }
  setSupportSession(orgID, issued.access_token);
  try {
    return await readSupport(orgID);
  } catch (err) {
    try {
      await endSupport(orgID, token);
    } catch {
      clearSupportSession();
    }
    throw err;
  }
}

export async function readSupport(orgID: string): Promise<SupportView> {
  const token = supportTokenFor(orgID);
  if (!token) {
    throw new ApiError(
      403,
      "SUPPORT",
      "No support session for this organization.",
    );
  }
  const org = (await supportGet(token, "/v1/orgs/me")) as {
    id?: string;
    name?: string;
    status?: string;
  };
  if (org.id && org.id !== orgID) {
    throw new ApiError(
      403,
      "SUPPORT",
      "Support session is for a different organization.",
    );
  }
  const sites = (await supportGet(token, "/v1/sites")) as {
    items?: Array<{ id?: string; name?: string }>;
  };
  const routers = (await supportGet(token, "/v1/routers")) as {
    items?: Array<{ id?: string; name?: string; status?: string }>;
  };
  return {
    name: org.name ?? "",
    status: org.status ?? "",
    sites: (sites.items ?? []).map((site) => ({
      id: site.id ?? "",
      name: site.name ?? "",
    })),
    routers: (routers.items ?? []).map((router) => ({
      id: router.id ?? "",
      name: router.name ?? "",
      status: router.status ?? "",
    })),
  };
}

export async function endSupport(
  orgID: string,
  token: string,
): Promise<void> {
  const open = currentSupport();
  if (open?.orgID !== orgID) return;
  const supToken = open.token;
  try {
    await platformSend(
      `/v1/platform/orgs/${encodeURIComponent(orgID)}/support-session/end`,
      token,
      {
        method: "POST",
        body: "{}",
      },
    );
  } finally {
    if (currentSupport()?.token === supToken) clearSupportSession();
  }
}

export function formatWhen(iso: string | null | undefined): string {
  if (!iso) return "—";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleString();
}

export function formatKobo(amount: number | null | undefined): string {
  if (amount == null) return "—";
  return `${amount.toLocaleString("en-NG")} kobo`;
}

export function formatNaira(amountKobo: number | null | undefined): string {
  if (amountKobo == null) return "—";
  return `₦${(amountKobo / 100).toLocaleString("en-NG")}`;
}

export function formatTrialRemaining(trialEndsAt: string | null | undefined): string {
  if (!trialEndsAt) return "";
  const diff = new Date(trialEndsAt).getTime() - Date.now();
  if (diff <= 0) return "Expired";
  const days = Math.ceil(diff / (1000 * 60 * 60 * 24));
  return `${days}d left`;
}

export function message(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

/** One-time platform-admin setup (token from the api startup log). Public. */
export async function completePlatformSetup(token: string, password: string): Promise<void> {
  let res: Response;
  try {
    res = await fetch(`${apiBase()}/v1/platform/admin/setup`, {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json", "X-Syntropy-Client": "admin" },
      body: JSON.stringify({ token, password }),
    });
  } catch {
    throw new ApiError(0, "NETWORK", "Could not reach the API.");
  }
  if (!res.ok) throw await readError(res);
}
