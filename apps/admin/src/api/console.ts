// Console reads and writes added for PRD v2.1.0 Phase 1.
import { platformSend } from "./platform";

export type PlatformRole = "superadmin" | "support";

export { query } from "./query";
import { query } from "./query";

const enc = encodeURIComponent;

export type Me = { user_id: string; email: string; role: PlatformRole | "" };
export async function getMe(): Promise<Me> {
  return (await platformSend("/v1/platform/me")) as Me;
}

export type Stats = {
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
export async function getStats(): Promise<Stats> {
  return (await platformSend("/v1/platform/stats")) as Stats;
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
export type FleetFilter = "" | "online" | "offline" | "offline_1h" | "apply_failed";
export type Page<T> = { items: T[]; total: number; limit: number; offset: number };

export async function listRouters(opts: {
  org_id?: string;
  status?: FleetFilter;
  limit?: number;
  offset?: number;
}): Promise<Page<FleetRouter>> {
  const body = (await platformSend(`/v1/platform/routers${query(opts)}`)) as {
    routers?: FleetRouter[];
    total?: number;
    limit?: number;
    offset?: number;
  };
  return { items: body.routers ?? [], total: body.total ?? 0, limit: body.limit ?? 50, offset: body.offset ?? 0 };
}

export type RouterDetail = Record<string, unknown> & {
  id: string;
  name: string;
  org_id: string;
  org_name: string;
  bootstrap_frozen: boolean;
};
export async function getRouter(id: string): Promise<RouterDetail> {
  return (await platformSend(`/v1/platform/routers/${enc(id)}`)) as RouterDetail;
}

export type Usage = {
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
export async function getUsage(org: string): Promise<Usage> {
  return (await platformSend(`/v1/platform/orgs/${enc(org)}/usage`)) as Usage;
}
export async function setLimits(
  org: string,
  input: { max_sites?: number | null; max_routers?: number | null; reason: string; expires_at?: string | null },
): Promise<Usage> {
  return (await platformSend(`/v1/platform/orgs/${enc(org)}/limits`, {
    method: "PUT",
    body: JSON.stringify(input),
  })) as Usage;
}
export async function clearLimits(org: string): Promise<void> {
  await platformSend(`/v1/platform/orgs/${enc(org)}/limits`, { method: "DELETE" });
}

export type Membership = { org_id: string; org_name: string; role: string; status: string };
export type UserRow = {
  id: string;
  email: string;
  display_name: string | null;
  status: string;
  is_platform_admin: boolean;
  platform_role: PlatformRole | null;
  last_login_at: string | null;
  created_at: string;
  memberships: Membership[];
};
export async function searchUsers(q: string): Promise<UserRow[]> {
  const body = (await platformSend(`/v1/platform/users${query({ q })}`)) as { users?: UserRow[] };
  return body.users ?? [];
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
export type AuditFilter = { org_id?: string; actor?: string; action?: string; from?: string; to?: string; limit?: number; offset?: number };
export async function listAudit(filter: AuditFilter): Promise<Page<AuditRow>> {
  const body = (await platformSend(`/v1/platform/audit-logs${query(filter)}`)) as {
    entries?: AuditRow[];
    total?: number;
    limit?: number;
    offset?: number;
  };
  return { items: body.entries ?? [], total: body.total ?? 0, limit: body.limit ?? 50, offset: body.offset ?? 0 };
}

export type AdminRow = {
  user_id: string;
  email: string;
  display_name: string | null;
  role: PlatformRole;
  status: string;
  mfa_enrolled: boolean;
  last_login_at: string | null;
  created_at: string;
};
export async function listAdmins(): Promise<AdminRow[]> {
  const body = (await platformSend("/v1/platform/admins")) as { admins?: AdminRow[] };
  return body.admins ?? [];
}
export async function setAdminRole(userID: string, role: PlatformRole): Promise<void> {
  await platformSend(`/v1/platform/admins/${enc(userID)}`, { method: "PATCH", body: JSON.stringify({ role }) });
}

export type HealthComponent = {
  component: string;
  status: "ok" | "degraded" | "down" | "stale";
  reported_status: string;
  detail: Record<string, unknown>;
  interval_seconds: number;
  reported_at: string;
};
export type Health = {
  checked_at: string;
  db: { status: string; migration_version: number | null; migration_dirty: boolean | null };
  components: HealthComponent[];
};

// FR-52: reported status only; the API makes no live calls.
export async function getHealth(): Promise<Health> {
  return (await platformSend("/v1/platform/health")) as Health;
}
