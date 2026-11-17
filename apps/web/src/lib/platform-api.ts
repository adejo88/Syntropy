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
  deleted_at?: string | null;
  purge_after?: string | null;
  purged_at?: string | null;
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


// ---- Phase 1 console reads and lifecycle (FR-37..58, FR-66, FR-72, FR-76) ----

export function queryString(opts: Record<string, string | number | undefined | null>): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(opts)) {
    if (value === undefined || value === null || value === "") continue;
    params.set(key, String(value));
  }
  const raw = params.toString();
  return raw ? `?${raw}` : "";
}

export type Page<T> = { items: T[]; total: number; limit: number; offset: number };

function asPage<T>(
  body: { total?: number; limit?: number; offset?: number },
  items: T[],
): Page<T> {
  return {
    items,
    total: body.total ?? items.length,
    limit: body.limit ?? 50,
    offset: body.offset ?? 0,
  };
}

export type PlatformStats = {
  orgs_by_status: Record<string, number>;
  subscriptions_by_status: Record<string, number>;
  routers_total: number;
  routers_online: number;
  routers_apply_failed: number;
  vouchers_sold_24h: number;
  vouchers_sold_30d: number;
  active_sessions: number;
  computed_at: string;
};

export async function getPlatformStats(token: string): Promise<PlatformStats> {
  return (await platformSend("/v1/platform/stats", token)) as PlatformStats;
}

export type FleetFilter = "" | "online" | "offline" | "offline_1h" | "apply_failed";

export const fleetFilters: Array<{ value: FleetFilter; label: string }> = [
  { value: "", label: "All" },
  { value: "online", label: "Online" },
  { value: "offline", label: "Offline" },
  { value: "offline_1h", label: "Offline over 1 hour" },
  { value: "apply_failed", label: "Apply failed" },
];

export function isFleetFilter(raw: string): raw is FleetFilter {
  return fleetFilters.some((f) => f.value === raw);
}

export type FleetRouter = {
  id: string;
  org_id: string;
  org_name: string;
  site_name: string | null;
  name: string;
  nas_identifier: string | null;
  wg_address: string | null;
  status: string | null;
  setup_state: string | null;
  provision_stage: string | null;
  online: boolean;
  last_seen_at: string | null;
  os_version: string | null;
  board_name: string | null;
  firmware: string | null;
  bootstrap_frozen: boolean;
  created_at: string;
};

export async function listRouters(
  token: string,
  opts: { org_id?: string; status?: FleetFilter; limit?: number; offset?: number } = {},
): Promise<Page<FleetRouter>> {
  const body = (await platformSend(`/v1/platform/routers${queryString(opts)}`, token)) as {
    routers?: FleetRouter[];
    total?: number;
    limit?: number;
    offset?: number;
  };
  return asPage(body, body.routers ?? []);
}

export type RouterDetail = Record<string, unknown> & {
  id: string;
  name: string;
  org_id: string;
  org_name: string;
  bootstrap_frozen: boolean;
};

export async function getRouter(id: string, token: string): Promise<RouterDetail> {
  return (await platformSend(`/v1/platform/routers/${encodeURIComponent(id)}`, token)) as RouterDetail;
}

export type OrgUsage = {
  sites: number;
  routers: number;
  routers_online: number;
  members: number;
  vouchers_total: number;
  vouchers_sold_30d: number;
  active_sessions: number;
  plan_code: string | null;
  plan_max_sites: number | null;
  plan_max_routers: number | null;
  max_sites: number | null;
  max_routers: number | null;
  override: {
    max_sites: number | null;
    max_routers: number | null;
    reason: string;
    expires_at: string | null;
    updated_at: string;
  } | null;
};

export async function getOrgUsage(orgID: string, token: string): Promise<OrgUsage> {
  return (await platformSend(`/v1/platform/orgs/${encodeURIComponent(orgID)}/usage`, token)) as OrgUsage;
}

export async function setOrgLimits(
  orgID: string,
  token: string,
  input: { max_sites?: number | null; max_routers?: number | null; reason: string; expires_at?: string | null },
): Promise<void> {
  await platformSend(`/v1/platform/orgs/${encodeURIComponent(orgID)}/limits`, token, {
    method: "PUT",
    body: JSON.stringify(input),
  });
}

export async function clearOrgLimits(orgID: string, token: string): Promise<void> {
  await platformSend(`/v1/platform/orgs/${encodeURIComponent(orgID)}/limits`, token, { method: "DELETE" });
}

export type UserMembership = { org_id: string; org_name: string; role: string; status: string };

export type PlatformUserRow = {
  id: string;
  email: string;
  display_name: string | null;
  status: string;
  is_platform_admin: boolean;
  platform_role: PlatformRole | string | null;
  last_login_at: string | null;
  created_at: string;
  memberships: UserMembership[];
};

export async function searchUsers(q: string, token: string): Promise<PlatformUserRow[]> {
  const body = (await platformSend(`/v1/platform/users${queryString({ q })}`, token)) as {
    users?: Array<PlatformUserRow & { memberships?: unknown }>;
  };
  return (body.users ?? []).map((u) => ({
    ...u,
    memberships: Array.isArray(u.memberships) ? (u.memberships as UserMembership[]) : [],
  }));
}

export async function lockUser(id: string, reason: string, token: string): Promise<void> {
  await platformSend(`/v1/platform/users/${encodeURIComponent(id)}/lock`, token, {
    method: "POST",
    body: JSON.stringify({ reason }),
  });
}

export async function unlockUser(id: string, reason: string, token: string): Promise<void> {
  await platformSend(`/v1/platform/users/${encodeURIComponent(id)}/unlock`, token, {
    method: "POST",
    body: JSON.stringify({ reason }),
  });
}

export async function revokeUserSessions(id: string, token: string): Promise<void> {
  await platformSend(`/v1/platform/users/${encodeURIComponent(id)}/sessions/revoke`, token, {
    method: "POST",
    body: "{}",
  });
}

export type ResetResult = { delivery: "email" | "console_link"; reset_url?: string; expires_at: string };

export async function issuePasswordReset(id: string, token: string): Promise<ResetResult> {
  return (await platformSend(`/v1/platform/users/${encodeURIComponent(id)}/password-reset`, token, {
    method: "POST",
    body: "{}",
  })) as ResetResult;
}

export type AuditRow = {
  id: string;
  created_at: string;
  org_id: string | null;
  org_name: string | null;
  actor_user_id: string | null;
  actor_email: string | null;
  actor_type: string | null;
  action: string;
  entity_type: string | null;
  entity_id: string | null;
  metadata: unknown;
  outcome: string | null;
};

export type AuditFilter = {
  org_id?: string;
  actor?: string;
  action?: string;
  from?: string;
  to?: string;
  limit?: number;
  offset?: number;
};

export async function listAudit(filter: AuditFilter, token: string): Promise<Page<AuditRow>> {
  const body = (await platformSend(`/v1/platform/audit-logs${queryString(filter)}`, token)) as {
    entries?: AuditRow[];
    total?: number;
    limit?: number;
    offset?: number;
  };
  return asPage(body, body.entries ?? []);
}

export type AuditChain = { ok: boolean; total: number; broken: number; first_broken: string | null };

export async function verifyAuditChain(token: string): Promise<AuditChain> {
  return (await platformSend("/v1/platform/audit-logs/verify", token)) as AuditChain;
}

export type HealthComponent = {
  component: string;
  status: "ok" | "degraded" | "down" | "stale" | string;
  reported_status?: string;
  detail: Record<string, unknown>;
  interval_seconds?: number;
  reported_at: string;
};

export type PlatformHealth = {
  checked_at?: string;
  db: { status: string; migration_version: number | null; migration_dirty: boolean | null };
  components: HealthComponent[];
};

export async function getPlatformHealth(token: string): Promise<PlatformHealth> {
  return (await platformSend("/v1/platform/health", token)) as PlatformHealth;
}

export type CreateOrgInput = {
  name: string;
  owner_email: string;
  owner_name?: string;
  plan_id: string;
};

export type CreateOrgResult = {
  org_id: string;
  owner_user_id: string;
  delivery: "email" | "console_link";
  email_id?: string;
  invite_url?: string;
  expires_at: string;
};

export async function createOrg(input: CreateOrgInput, token: string): Promise<CreateOrgResult> {
  return (await platformSend("/v1/platform/orgs", token, {
    method: "POST",
    body: JSON.stringify(input),
  })) as CreateOrgResult;
}

export async function undeleteOrg(id: string, name: string, token: string): Promise<OrgRow> {
  return (await platformSend(`/v1/platform/orgs/${encodeURIComponent(id)}/undelete`, token, {
    method: "POST",
    body: JSON.stringify({ confirm_name: name }),
  })) as OrgRow;
}

export type OrgMember = {
  user_id: string;
  email: string;
  display_name: string | null;
  role: string;
  status: string;
  user_status: string;
};

export async function listOrgMembers(orgID: string, token: string): Promise<OrgMember[]> {
  const body = (await platformSend(`/v1/platform/orgs/${encodeURIComponent(orgID)}/members`, token)) as {
    members?: OrgMember[];
  };
  return body.members ?? [];
}

export async function renameOrg(orgID: string, name: string, token: string): Promise<void> {
  await platformSend(`/v1/platform/orgs/${encodeURIComponent(orgID)}`, token, {
    method: "PATCH",
    body: JSON.stringify({ name }),
  });
}

export async function transferOwner(
  orgID: string,
  userID: string,
  confirmName: string,
  token: string,
): Promise<void> {
  await platformSend(`/v1/platform/orgs/${encodeURIComponent(orgID)}/owner`, token, {
    method: "POST",
    body: JSON.stringify({ user_id: userID, confirm_name: confirmName }),
  });
}

export type EmailRow = {
  id: string;
  kind: string;
  org_id: string | null;
  to_email: string;
  subject: string;
  status: string;
  attempts: number;
  last_error: string | null;
  created_at: string;
  sent_at: string | null;
};

export type EmailList = Page<EmailRow> & { email_enabled: boolean };

export async function listEmails(
  token: string,
  opts: { status?: string; limit?: number; offset?: number } = {},
): Promise<EmailList> {
  const body = (await platformSend(`/v1/platform/emails${queryString(opts)}`, token)) as {
    emails?: EmailRow[];
    total?: number;
    limit?: number;
    offset?: number;
    email_enabled?: boolean;
  };
  return { ...asPage(body, body.emails ?? []), email_enabled: Boolean(body.email_enabled) };
}

export async function resetAdminMfa(userID: string, token: string): Promise<void> {
  await platformSend(`/v1/platform/admins/${encodeURIComponent(userID)}/mfa/reset`, token, {
    method: "POST",
    body: "{}",
  });
}

/** Days left in the 30-day restore window, or null if not deleted. */
export function purgeDaysLeft(purgeAfter: string | null | undefined): number | null {
  if (!purgeAfter) return null;
  const ms = new Date(purgeAfter).getTime() - Date.now();
  if (Number.isNaN(ms)) return null;
  return Math.max(0, Math.ceil(ms / (1000 * 60 * 60 * 24)));
}

export function toISOFromLocal(local: string): string | undefined {
  if (!local) return undefined;
  const date = new Date(local);
  return Number.isNaN(date.getTime()) ? undefined : date.toISOString();
}

export function parsePageParams(
  search: URLSearchParams,
  defaults: { limit?: number } = {},
): { limit: number; offset: number } {
  const defaultLimit = defaults.limit ?? 50;
  let limit = Number(search.get("limit") ?? defaultLimit);
  let offset = Number(search.get("offset") ?? 0);
  if (!Number.isFinite(limit) || limit <= 0) limit = defaultLimit;
  if (limit > 200) limit = 200;
  if (!Number.isFinite(offset) || offset < 0) offset = 0;
  return { limit: Math.floor(limit), offset: Math.floor(offset) };
}

export function replaceSearch(
  current: URLSearchParams,
  updates: Record<string, string | number | undefined | null>,
): string {
  const next = new URLSearchParams(current.toString());
  for (const [key, value] of Object.entries(updates)) {
    if (value === undefined || value === null || value === "") next.delete(key);
    else next.set(key, String(value));
  }
  return next.toString();
}

// ---- Company registrations (public applications) ----

export type RegistrationStatus = "pending_verification" | "pending_review" | "approved" | "rejected";

export const registrationStatuses: { value: "" | RegistrationStatus; label: string }[] = [
  { value: "pending_review", label: "Ready for review" },
  { value: "pending_verification", label: "Awaiting email confirmation" },
  { value: "approved", label: "Approved" },
  { value: "rejected", label: "Rejected" },
  { value: "", label: "All" },
];

export function isRegistrationStatus(raw: string): raw is "" | RegistrationStatus {
  return registrationStatuses.some((s) => s.value === raw);
}

export function registrationStatusLabel(status: string): string {
  return registrationStatuses.find((s) => s.value === status)?.label ?? status;
}

export type RegistrationRow = {
  id: string;
  status: RegistrationStatus;
  company_name: string;
  contact_name: string;
  email: string;
  state: string;
  city: string;
  business_type: string;
  expected_sites: string;
  expected_routers: string;
  email_verified: boolean;
  created_at: string;
  reviewed_at: string | null;
  org_id: string | null;
};

export type RegistrationDetail = Omit<RegistrationRow, "email_verified"> & {
  phone_e164: string | null;
  heard_from: string | null;
  notes: string | null;
  consent_version: string;
  consented_at: string;
  marketing_opt_in: boolean;
  email_verified_at: string | null;
  reviewed_by_email: string | null;
  reject_reason: string | null;
  plan_id: string | null;
};

export type RegistrationList = Page<RegistrationRow> & { email_enabled: boolean };

export async function listRegistrations(
  token: string,
  opts: { status?: string; q?: string; limit?: number; offset?: number } = {},
): Promise<RegistrationList> {
  const body = (await platformSend(`/v1/platform/registrations${queryString(opts)}`, token)) as {
    registrations?: RegistrationRow[];
    total?: number;
    limit?: number;
    offset?: number;
    email_enabled?: boolean;
  };
  return { ...asPage(body, body.registrations ?? []), email_enabled: Boolean(body.email_enabled) };
}

export type RegistrationCounts = Record<RegistrationStatus, number>;

export async function getRegistrationCounts(token: string): Promise<RegistrationCounts> {
  const body = (await platformSend("/v1/platform/registrations/counts", token)) as {
    counts?: Partial<RegistrationCounts>;
  };
  return {
    pending_verification: body.counts?.pending_verification ?? 0,
    pending_review: body.counts?.pending_review ?? 0,
    approved: body.counts?.approved ?? 0,
    rejected: body.counts?.rejected ?? 0,
  };
}

export async function getRegistration(id: string, token: string): Promise<RegistrationDetail> {
  return (await platformSend(`/v1/platform/registrations/${encodeURIComponent(id)}`, token)) as RegistrationDetail;
}

export type ApproveRegistrationResult = CreateOrgResult & { registration_id: string };

export async function approveRegistration(
  id: string,
  input: { plan_id: string; company_name?: string },
  token: string,
): Promise<ApproveRegistrationResult> {
  return (await platformSend(`/v1/platform/registrations/${encodeURIComponent(id)}/approve`, token, {
    method: "POST",
    body: JSON.stringify(input),
  })) as ApproveRegistrationResult;
}

export async function rejectRegistration(
  id: string,
  input: { reason: string; notify: boolean; share_reason: boolean },
  token: string,
): Promise<{ ok: boolean; notified: boolean }> {
  return (await platformSend(`/v1/platform/registrations/${encodeURIComponent(id)}/reject`, token, {
    method: "POST",
    body: JSON.stringify(input),
  })) as { ok: boolean; notified: boolean };
}

/** Badge text for the nav: the review queue size, capped for space. */
export function reviewBadge(n: number | null | undefined): string | null {
  if (!n || n < 1) return null;
  return n > 99 ? "99+" : String(n);
}
