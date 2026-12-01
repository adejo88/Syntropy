import { portalFetch, storeGuestClaim } from "./customer-account";
import {
  getRefreshToken,
  isTokenExpired,
  setAdminToken,
  setRefreshToken,
} from "@/lib/auth-storage";
import { loadHandoff, storeHandoff } from "@/lib/handoff";
import { getCaptiveState, captiveStateUrl } from "@/lib/validation/captive";
import type { CaptiveState } from "@/lib/validation/captive";
import { resolveApiBase } from "@/lib/api-base";

export { resolveApiBase };

const API_BASE = resolveApiBase();

export function apiBase() {
  return API_BASE;
}

/** Resolve branding image src (https or same-origin public media path). */
export function brandingAssetUrl(path?: string | null): string {
  if (!path) return "";
  if (/^https?:\/\//i.test(path) || path.startsWith("data:")) return path;
  const base = API_BASE;
  if (!base) return path;
  return base + (path.startsWith("/") ? path : `/${path}`);
}

export type PortalPackage = {
  id: string;
  name: string;
  service_type: string;
  price_kobo: number;
  currency?: string;
  duration_sec: number;
  data_bytes: number | null;
  rate_limit: string;
  shared_users?: number;
  active?: boolean;
  framed_pool?: string | null;
  fup_rate_limit?: string | null;
  fup_threshold_bytes?: number | null;
  promo_code?: string | null;
  promo_percent?: number | null;
  promo_max_redemptions?: number | null;
  promo_expires_at?: string | null;
};

export type PortalBranding = {
  logo_url?: string | null;
  banner_url?: string | null;
  background_url?: string | null;
  primary_color?: string | null;
  accent_color?: string | null;
  secondary_color?: string | null;
  theme_preset?: string | null;
  welcome_message?: string | null;
  tagline?: string | null;
  announcement_banner?: string | null;
  default_tab?: "plans" | "voucher" | string | null;
  support_phone?: string | null;
  support_whatsapp?: string | null;
  location_note?: string | null;
  facebook_url?: string | null;
  instagram_url?: string | null;
  tiktok_url?: string | null;
  x_url?: string | null;
  website_url?: string | null;
  terms_url?: string | null;
  custom_terms_text?: string | null;
  show_ndpa_badge?: boolean | null;
  show_logo?: boolean | null;
  enable_online_payment?: boolean | null;
};

export type Site = {
  id: string;
  name: string;
  timezone?: string;
  branding?: PortalBranding | Record<string, unknown> | null;
};

export type Router = {
  id: string;
  site_id?: string;
  name: string;
  portal_slug: string;
  nas_identifier: string;
  enforcement_mode: "radius" | "socket";
  hotspot_login_base_url?: string;
  location?: string | null;
  description?: string | null;
  hotspot_dns_name?: string | null;
  wan_interface?: string;
  setup_state?: string;
  allow_offline_config?: boolean;
  wg_allowed_ip?: string | null;
  last_apply_report?: ApplyReportItem[];
  setup_completed_at?: string | null;
  status?: string;
  anti_sharing?: boolean;
  desired_network_config?: Record<string, unknown> | null;
};

// EN-17: onboarding progress, separate from liveness `status`.
export type ProvisionStage =
  | ""
  | "seeding"
  | "enrolled"
  | "hardened"
  | "managed"
  | "failed";

export type RouterStatus = {
  router_id: string;
  status?: string;
  last_handshake_at?: string | null;
  wg_allowed_ip?: string | null;
  online: boolean;
  provision_stage?: ProvisionStage;
  provision_status?: "pending_paste" | "connected" | "configuring" | "ready" | "failed" | string;
  stage2_cursor?: number;
  stage_detail?: string;
  stage_updated_at?: string | null;
  cpu_load_pct?: number | null;
  memory_used_pct?: number | null;
  uptime_sec?: number | null;
  temperature_c?: number | null;
  tx_bps?: number | null;
  rx_bps?: number | null;
  disk_used_pct?: number | null;
  telemetry_at?: string | null;
  os_version?: string | null;
  board_name?: string | null;
  firmware?: string | null;
  live?: boolean;
  stale?: boolean;
};

export type ApplyReportItem = {
  code: string;
  message: string;
  ok: boolean;
};

// Per-op outcome from the hub-agent structured-op push (ros/exec).
export type RosOpResult = {
  index: number;
  menu?: string;
  action?: string;
  ok: boolean;
  error?: string;
  note?: string;
};

export type RouterSetupState = {
  router_id: string;
  setup_state: string;
  online: boolean;
  allow_offline_config: boolean;
  can_configure_network: boolean;
  step_hint: "details" | "provisioning" | "network" | "done" | string;
  name: string;
  portal_slug: string;
  location?: string | null;
  description?: string | null;
  hotspot_dns_name?: string | null;
  wan_interface: string;
  nas_identifier: string;
  wg_allowed_ip?: string | null;
  last_handshake_at?: string | null;
  desired_network_config?: Record<string, unknown> | null;
  last_apply_report?: ApplyReportItem[];
  guidance?: string[];
};

export type RouterInterface = {
  name: string;
  type: string;
  running: boolean;
  is_wan_candidate: boolean;
  bridge?: string | null;
  disabled: boolean;
  source: string;
};

export type RouterInterfacesResponse = {
  router_id: string;
  online: boolean;
  source: string;
  wan_interface: string;
  items: RouterInterface[];
  detected_at: string;
  message?: string;
};

export type NetworkConfigJob = {
  id: string;
  router_id: string;
  // Honest push outcomes: succeeded | failed | pending_zero_touch (| running legacy)
  status: "running" | "succeeded" | "failed" | "pending_zero_touch" | string;
  result_report?: ApplyReportItem[];
  error_message?: string | null;
  apply_rsc?: string;
  zero_touch?: {
    command: string;
    fetch_only?: string;
    url: string;
    expires_at?: string;
  };
  created_at: string;
  finished_at?: string | null;
};

export type LiveSession = {
  entitlement_id: string;
  radius_username: string;
  display_name?: string;
  package_name?: string;
  mac_address?: string | null;
  framed_ip?: string | null;
  nas_identifier?: string | null;
  acct_session_id?: string | null;
  phone?: string | null;
  service_type?: string;
  source?: string;
  status: string;
  expires_at?: string;
  bytes_used?: number;
  bytes_limit?: number | null;
  router_name?: string | null;
  site_name?: string | null;
  session_time_sec?: number | null;
  input_octets?: number | null;
  output_octets?: number | null;
  total_octets?: number;
  online?: boolean;
  acct_start_time?: string | null;
};

export type OrgMembership = {
  org_id: string;
  org_name: string;
  role: string;
  status: string;
};

export type EntitlementStatus =
  | "active"
  | "expired"
  | "revoked"
  | "pending"
  | "pending_fulfillment"
  | "grace";

export type Entitlement = {
  id: string;
  org_id?: string;
  router_id?: string | null;
  service_type?: string;
  source?: "payment" | "voucher" | "grace" | "admin" | "recharge" | string;
  status: EntitlementStatus | string;
  package_name?: string;
  display_name?: string;
  package_snapshot?: {
    name?: string;
    price_kobo?: number;
    duration_sec?: number;
    rate_limit?: string;
  } | null;
  starts_at?: string;
  expires_at?: string | null;
  bytes_limit?: number | null;
  bytes_used?: number;
  phone?: string | null;
  pppoe_username?: string | null;
  radius_username?: string | null;
  credentials_delivered_at?: string | null;
  created_at?: string;
  router_name?: string | null;
  site_name?: string | null;
};

export type GracePolicy = {
  enabled: boolean;
  max_duration_sec: number;
  payment_intent_ttl_sec: number;
  late_fulfill_days: number;
};

export type CommsCredentialsPublic = {
  whatsapp_api_url?: string | null;
  termii_sender_id?: string | null;
  termii_configured?: boolean;
  whatsapp_configured?: boolean;
  telegram_chat_id?: string | null;
  telegram_configured?: boolean;
  telegram_webhook_url?: string | null;
  updated_at?: string;
};

export type PaymentIntentStatus = {
  intent_id: string;
  status: string;
  amount_kobo?: number;
  currency?: string;
  provider?: string;
  provider_reference?: string;
  paystack_reference?: string;
  checkout_url?: string;
  channel?: string | null;
  entitlement_id?: string | null;
  provision_status?: string;
  grace_access_until?: string | null;
  payment_intent_expires_at?: string;
  package_snapshot?: {
    name?: string;
    price_kobo?: number;
  } | null;
};

export type RevenueGroupBy = "day" | "site" | "package" | "channel";

// EN-15: the single-use enrollment token bundle returned with seed-mode
// bootstraps (the token is already embedded in the rendered script).
export type EnrollIssue = {
  token: string;
  expires_at: string;
};

export type RouterBootstrap = {
  router_id: string;
  nas_identifier: string;
  portal_slug: string;
  mode?: "full" | "vpn_only" | "seed";
  enrollment?: EnrollIssue;
  // EN-04/UI-04: resolved physical port truth (matches the script footer).
  port_map?: {
    wan: string;
    oob?: string;
    hotspot?: string[];
  };
  rsc: string;
  wireguard: {
    private_key_once?: string;
    public_key?: string;
    endpoint?: string;
    allowed_ip?: string;
    persistent_keepalive?: number;
  };
  radius: {
    server: string;
    auth_port: number;
    acct_port: number;
    secret_once?: string;
    nas_identifier: string;
  };
  hotspot_login_base_url?: string;
  secrets_delivered?: boolean;
  sections?: string[];
  ports?: string[];
  checklist?: string[];
  warnings?: string[];
  download_url?: string;
  expires_at?: string;
  max_downloads?: number;
  artifact_id?: string;
  zero_touch?: {
    command: string;
    fetch_only: string;
    url: string;
    expires_at: string;
  };
};

// EN-18: onboarding artifact metadata (bodies only leave via the expiring
// download route — never through this listing).
export type BootstrapArtifactRow = {
  id: string;
  kind: "bootstrap" | "seed";
  mode: string;
  generation: number;
  created_at: string;
  expires_at: string;
  download_count: number;
  max_downloads: number;
  last_downloaded_at?: string | null;
  revoked_at?: string | null;
  superseded: boolean;
};

export type Expense = {
  evidence_reference?: string;
  paid_kobo?: number;
  id: string;
  category: string;
  title: string;
  amount_kobo: number;
  expense_date: string;
  notes?: string;
  voided_at?: string | null;
};

export type PnlReport = {
  from: string;
  to: string;
  currency: string;
  revenue_kobo: number;
  gateway_revenue_kobo?: number;
  agent_topup_kobo?: number;
  voucher_redeemed_kobo?: number;
  expenses_kobo: number;
  pnl_kobo?: number;
  profit_kobo?: number;
  revenue_policy?: string;
};

export type RevenueReport = {
  from: string;
  to: string;
  currency: string;
  total_kobo: number;
  rows?: Array<{
    key: string;
    amount_kobo: number;
    count: number;
  }>;
};

export type Agent = {
  id: string;
  name: string;
  phone: string;
  wallet_balance_kobo: number;
  commission_rate: number;
  status: "active" | "disabled";
};

export type OrgProfile = {
  id: string;
  name: string;
  status?: string;
  owner_email?: string;
  grace_policy?: GracePolicy;
};

export type PaystackPublic = {
  public_key?: string;
  webhook_url?: string;
  updated_at?: string;
};

export type PaymentProviderId = "paystack" | "monnify" | "opay";

export type PaymentProviderPublic = {
  provider: PaymentProviderId | string;
  enabled: boolean;
  environment: string;
  public_config: Record<string, unknown>;
  webhook_url?: string;
  configured: boolean;
  updated_at?: string;
};

export type PortalPaymentMethod = {
  provider: PaymentProviderId | string;
  label: string;
  environment: string;
};

export type OrgMember = {
  id: string;
  user_id: string;
  org_id?: string;
  role: "owner" | "admin" | "cashier" | "viewer";
  email: string;
  display_name?: string | null;
  status: "active" | "invited" | "disabled";
  invited_at?: string | null;
  joined_at?: string | null;
  last_login_at?: string | null;
};

export type MemberList = {
  items: OrgMember[];
  total: number;
  page: number;
  limit: number;
};

export type InviteResult = {
  member: OrgMember;
  delivery: "email" | "console_link" | "existing_account";
  invite_url?: string;
  email_id?: string | null;
};

export type AuditLog = {
  id: string;
  actor_user_id?: string | null;
  actor_type?: string;
  actor_email?: string | null;
  actor_name?: string | null;
  actor_agent_id?: string | null;
  actor_agent_name?: string | null;
  actor_device_id?: string | null;
  /** Decimal string preserves the full database BIGINT sequence. */
  seq?: string;
  row_hash?: string | null;
  prev_hash?: string | null;
  action: string;
  /** API field */
  entity_type?: string | null;
  entity_id?: string | null;
  metadata?: Record<string, unknown> | null;
  ip?: string | null;
  created_at: string;
  /** success | failure | denied; rows predating outcome tracking read as success */
  outcome?: string;
  /** machine-readable failure cause (VOUCHER_NOT_FOUND, AUTH_INVALID_PIN, …) */
  reason?: string | null;
  request_id?: string | null;
  user_agent?: string | null;
  /** @deprecated aliases kept for older UI */
  target_type?: string;
  target_id?: string;
  details?: Record<string, unknown>;
};

async function refreshAccess(): Promise<string> {
  const refresh = getRefreshToken();
  if (!refresh) return "";
  const res = await fetch(`${apiBase()}/v1/auth/refresh`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ refresh_token: refresh }),
  });
  if (!res.ok) {
    setRefreshToken("");
    return "";
  }
  const body = await res.json().catch(() => ({}));
  const access = String(body.access_token || "");
  if (access) setAdminToken(access);
  if (body.refresh_token) setRefreshToken(String(body.refresh_token));
  return access;
}

function authHeaders(access: string, init?: RequestInit): HeadersInit {
  const headers: Record<string, string> = {
    Authorization: `Bearer ${access}`,
  };
  if (!(init?.body instanceof FormData)) {
    headers["Content-Type"] = "application/json";
  }
  const extra = init?.headers;
  if (extra && typeof extra === "object" && !Array.isArray(extra) && !(extra instanceof Headers)) {
    Object.assign(headers, extra as Record<string, string>);
  }
  return headers;
}

export async function authFetch(
  path: string,
  token: string,
  init?: RequestInit,
) {
  let access = token;
  if (isTokenExpired(access)) {
    access = await refreshAccess();
    if (!access) {
      setAdminToken("");
      if (typeof window !== "undefined") {
        window.dispatchEvent(new Event("syntropy_auth_expired"));
      }
      throw new Error("Session expired. Please log in again.");
    }
  }

  const res = await fetch(`${apiBase()}${path}`, {
    ...init,
    headers: authHeaders(access, init),
  });

  if (res.status === 401) {
    const retried = await refreshAccess();
    if (retried) {
      return fetch(`${apiBase()}${path}`, {
        ...init,
        headers: authHeaders(retried, init),
      });
    }
    setAdminToken("");
    if (typeof window !== "undefined") {
      window.dispatchEvent(new Event("syntropy_auth_expired"));
    }
  }

  return res;
}

export async function fetchPackages(slug: string): Promise<{
  router_slug: string;
  site_name: string;
  branding?: PortalBranding | null;
  hotspot_dns_name?: string | null;
  hotspot_login_base_url?: string | null;
  hotspot_login_hosts?: string[];
  items: PortalPackage[];
}> {
  const res = await portalFetch(`${apiBase()}/v1/portal/${slug}/packages`, {
    cache: "no-store",
  });
  if (!res.ok) {
    throw new Error(`packages ${res.status}`);
  }
  return res.json();
}

export async function fetchPaymentMethods(
  slug: string,
): Promise<{ items: PortalPaymentMethod[] }> {
  const res = await portalFetch(
    `${apiBase()}/v1/portal/${slug}/payment-methods`,
    { cache: "no-store" },
  );
  if (!res.ok) {
    // Older API: assume Paystack only
    if (res.status === 404) {
      return { items: [{ provider: "paystack", label: "Paystack", environment: "test" }] };
    }
    throw new Error(`payment-methods ${res.status}`);
  }
  return res.json();
}

export type { CaptiveState };

export type SessionStats = {
  connected: boolean;
  status?: "active" | "grace" | "expired" | "revoked" | string;
  plan_name?: string;
  service_type?: string;
  rate_limit?: string;
  source?: string;
  starts_at?: string;
  expires_at?: string;
  seconds_remaining?: number;
  seconds_total?: number;
  bytes_used?: number;
  bytes_limit?: number | null;
  bytes_remaining?: number | null;
  fup_rate_limit?: string | null;
  fup_active?: boolean;
  mac_address?: string;
  framed_ip?: string;
  radius_username?: string;
  can_extend_session?: boolean;
  shared_users?: number;
  session_time_sec?: number | null;
  input_octets?: number | null;
  output_octets?: number | null;
  total_octets?: number;
  online?: boolean;
  router_name?: string;
  site_name?: string;
};

/**
 * RFC 8908 captive portal state for a router portal. The optional mac
 * identifies this device — the API cannot see client IPs through the NAT'd
 * MikroTik, so identity must be explicit (RFC 8910 discovery + ?mac=).
 */
export async function fetchCaptiveState(
  slug: string,
  mac?: string,
  ip?: string,
): Promise<CaptiveState> {
  return getCaptiveState(captiveStateUrl(apiBase(), slug, mac, ip));
}

/**
 * Public self-serve posture. When the API is closed to signups the create
 * route is not mounted at all, so this endpoint answers 404 and we treat that
 * as "closed" rather than surfacing a fetch error to visitors. activation
 * stays available: code redemption is the production onboarding path.
 */
export type SignupState = {
  signup_enabled: boolean;
  activation_enabled: boolean;
  /** SYNTROPY_ALLOW_REGISTRATION: /register takes applications. */
  registration_enabled: boolean;
};

export async function fetchSignupState(): Promise<SignupState> {
  try {
    const res = await fetch(`${apiBase()}/v1/onboarding/signup-state`, {
      cache: "no-store",
    });
    if (!res.ok) {
      return { signup_enabled: false, activation_enabled: true, registration_enabled: false };
    }
    const body = (await res.json()) as Partial<SignupState>;
    return {
      signup_enabled: Boolean(body.signup_enabled),
      // Older APIs predate the field; redeem then 400s with a clear message.
      activation_enabled: body.activation_enabled !== false,
      registration_enabled: Boolean(body.registration_enabled),
    };
  } catch {
    return { signup_enabled: false, activation_enabled: true, registration_enabled: false };
  }
}

export type OnboardingPlan = {
  id: string;
  code: string;
  name: string;
  interval: string;
  amount_kobo: number;
  currency: string;
  max_sites: number;
  max_routers: number;
  trial_days: number;
  features: string[];
};

export async function fetchOnboardingPlans(): Promise<OnboardingPlan[]> {
  try {
    const res = await fetch(`${apiBase()}/v1/onboarding/plans`, {
      cache: "no-store",
    });
    if (!res.ok) return [];
    return (await res.json()) as OnboardingPlan[];
  } catch {
    return [];
  }
}

/** Check a tenant activation code without consuming it. */
export async function validateActivationCode(code: string): Promise<{
  code_hint: string;
  note: string;
  expires_at: string;
}> {
  return publicPost(`${apiBase()}/v1/activation/validate`, { code });
}

/**
 * Redeem a tenant activation code: creates the organization and returns the
 * same payload as the closed signup form (job_id + complete_token), which the
 * /onboarding/provisioning page consumes.
 */
export async function activateOrganization(body: {
  code: string;
  org_name: string;
  owner_name: string;
  email: string;
  phone?: string;
  password: string;
  country: string;
  currency: string;
  first_site_name?: string;
  plan_code?: string;
}): Promise<{ job_id: string; complete_token?: string }> {
  return publicPost(`${apiBase()}/v1/activation/redeem`, body);
}

/** One-time platform-admin setup (token from the api startup log). */
export async function completeAdminSetup(
  token: string,
  password: string,
): Promise<{ ok: boolean }> {
  return publicPost(`${apiBase()}/v1/platform/admin/setup`, { token, password });
}

async function publicPost<T>(url: string, body: unknown): Promise<T> {
  const res = await fetch(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    let msg = `request ${res.status}`;
    let code: string | undefined;
    try {
      const j = await res.json();
      code = j?.error?.code;
      msg = j?.error?.message || j?.message || msg;
    } catch {
      /* keep */
    }
    const err = new Error(msg) as Error & { code?: string };
    err.code = code;
    throw err;
  }
  return res.json();
}

export type ActivationCode = {
  id: string;
  code_hint: string;
  note: string;
  status: "pending" | "claimed" | "redeemed" | "voided" | string;
  expires_at: string;
  created_at: string;
  redeemed_at?: string | null;
  redeemed_org?: string | null;
  redeemed_email?: string | null;
  voided_at?: string | null;
};

export async function mintActivationCodes(
  token: string,
  body: { count: number; expires_in_days: number; note?: string },
): Promise<{ codes: Array<{ id: string; code: string; expires_at: string }> }> {
  const res = await authFetch(`/v1/activation/codes`, token, {
    method: "POST",
    body: JSON.stringify(body),
  });
  return authJson(res, "mint codes");
}

export async function listActivationCodes(
  token: string,
): Promise<{ codes: ActivationCode[] }> {
  const res = await authFetch(`/v1/activation/codes`, token, {
    cache: "no-store",
  });
  return authJson(res, "list codes");
}

export async function voidActivationCode(
  token: string,
  codeId: string,
): Promise<{ ok: boolean }> {
  const res = await authFetch(`/v1/activation/codes/${codeId}/void`, token, {
    method: "POST",
  });
  return authJson(res, "void code");
}

async function authJson<T>(res: Response, what: string): Promise<T> {
  if (!res.ok) {
    let msg = `${what} ${res.status}`;
    try {
      const j = await res.json();
      msg = j?.error?.message || j?.message || msg;
    } catch {
      /* keep */
    }
    throw new Error(msg);
  }
  return res.json();
}

/**
 * Rich live session stats for connected users (data quota, countdown, active bandwidth).
 */
export async function fetchSessionStats(
  slug: string,
  opts?: { mac?: string; token?: string; ip?: string; code?: string },
): Promise<SessionStats> {
  const cleanSlug = slug?.trim();
  if (!cleanSlug) {
    throw new Error("Router slug is required");
  }
  const q = new URLSearchParams();
  if (opts?.mac) q.set("mac", opts.mac);
  if (opts?.token) q.set("token", opts.token);
  if (opts?.ip) q.set("ip", opts.ip);
  if (opts?.code) q.set("code", opts.code);
  const qs = q.toString() ? `?${q.toString()}` : "";
  const res = await portalFetch(`${apiBase()}/v1/portal/${encodeURIComponent(cleanSlug)}/session/stats${qs}`, {
    cache: "no-store",
  });
  if (!res.ok) {
    if (res.status === 404) {
      throw new Error("Hotspot or router not found");
    }
    throw new Error(`stats ${res.status}`);
  }
  return res.json();
}

export async function createIntent(body: {
  package_id: string;
  router_slug: string;
  provider?: string;
  phone?: string;
  email?: string;
  mac_address?: string;
  client_ip?: string;
  link_login?: string;
  dst?: string;
  fulfillment?: "session" | "voucher";
  promo_code?: string;
}) {
  const res = await portalFetch(`${apiBase()}/v1/portal/intents`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    let msg = `intent ${res.status}`;
    try {
      const j = await res.json();
      msg = j?.error?.message || j?.message || msg;
    } catch {
      /* keep */
    }
    throw new Error(msg);
  }
  const data = await res.json();
  if (data?.id && data?.claim_token) { storeGuestClaim(String(data.id), String(data.claim_token)); }
  if (data?.id && data?.handoff_token) {
    storeHandoff(String(data.id), String(data.handoff_token));
  }
  return data;
}

function handoffHeaders(id: string): HeadersInit {
  const tok = loadHandoff(id);
  return tok ? { "X-Handoff-Token": tok } : {};
}

export async function confirmIntent(id: string) {
  const res = await portalFetch(`${apiBase()}/v1/portal/intents/${id}/confirm`, {
    method: "POST",
    headers: handoffHeaders(id),
  });
  if (!res.ok) {
    const t = await res.text();
    throw new Error(t || `confirm ${res.status}`);
  }
  return res.json();
}

/** Redeem an agent-issued voucher code on the captive portal. */
export async function redeemVoucher(body: {
  code: string;
  router_slug: string;
  mac_address?: string;
}): Promise<{
  entitlement_id: string;
  status: string;
  username?: string;
  password?: string;
  ready?: boolean;
  restored?: boolean;
  restore_token?: string;
}> {
  const res = await portalFetch(`${apiBase()}/v1/portal/redeem`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    let msg = `redeem ${res.status}`;
    let code: string | undefined;
    try {
      const j = await res.json();
      code = j?.error?.code;
      msg = j?.error?.message || j?.message || msg;
    } catch {
      /* keep */
    }
    const err = new Error(msg) as Error & { code?: string };
    err.code = code;
    throw err;
  }
  return res.json();
}

export type RestoreSessionResult = {
  entitlement_id: string;
  status: string;
  restored?: boolean;
  source?: string;
  hotspot_login?: { username: string; password: string };
};

export async function redeemRestoreToken(body: {
  token: string;
  mac_address?: string;
}): Promise<RestoreSessionResult> {
  const res = await portalFetch(`${apiBase()}/v1/portal/restore`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    let msg = `restore ${res.status}`;
    let code: string | undefined;
    try {
      const j = await res.json();
      code = j?.error?.code;
      msg = j?.error?.message || j?.message || msg;
    } catch {
      /* keep */
    }
    const err = new Error(msg) as Error & { code?: string };
    err.code = code;
    throw err;
  }
  return res.json();
}

export async function fetchHotspotLogin(
  entitlementId: string,
  opts?: { proofCode?: string },
): Promise<{
  username?: string;
  password?: string;
  restore_token?: string | null;
  hotspot_login?: { username: string; password: string };
}> {
  const res = await portalFetch(
    `${apiBase()}/v1/portal/entitlements/${entitlementId}/hotspot_login`,
    {
      cache: "no-store",
      headers: opts?.proofCode
        ? { "X-Proof-Code": opts.proofCode }
        : undefined,
    },
  );
  if (!res.ok) {
    throw new Error(`credentials ${res.status}`);
  }
  return res.json();
}

export type PhoneRecoverResult = {
  intent_id?: string;
  entitlement_id?: string;
  fulfillment?: string;
  voucher_code?: string;
  voucher_hint?: string;
  restore_token?: string;
  hotspot_login?: { username: string; password: string };
};

async function postPhoneRecover(url: string, phone: string): Promise<PhoneRecoverResult> {
  const res = await portalFetch(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ phone }),
  });
  if (!res.ok) {
    let msg = "Could not restore that payment";
    let code: string | undefined;
    try {
      const j = await res.json();
      code = j?.error?.code;
      msg = j?.error?.message || j?.message || msg;
    } catch {
      /* keep */
    }
    const err = new Error(msg) as Error & { code?: string };
    err.code = code;
    throw err;
  }
  return res.json();
}

/** Checkout phone fallback when the bank app did not return the handoff token. */
export function recoverIntentLogin(intentId: string, phone: string) {
  return postPhoneRecover(`${apiBase()}/v1/portal/intents/${intentId}/recover`, phone);
}

/** Newest paid session on this hotspot for the phone used at checkout. */
export function recoverRouterLogin(slug: string, phone: string) {
  return postPhoneRecover(`${apiBase()}/v1/portal/${slug}/recover`, phone);
}

export async function getIntent(id: string) {
  const res = await portalFetch(`${apiBase()}/v1/portal/intents/${id}`, {
    cache: "no-store",
    headers: handoffHeaders(id),
  });
  if (!res.ok) {
    throw new Error(`intent ${res.status}`);
  }
  return res.json();
}

export function formatNaira(kobo: number) {
  return new Intl.NumberFormat("en-NG", {
    style: "currency",
    currency: "NGN",
    minimumFractionDigits: 0,
  }).format(kobo / 100);
}

export function formatDuration(sec: number): string {
  if (sec < 60) return `${sec}s`;
  if (sec < 3600) return `${Math.round(sec / 60)}m`;
  if (sec < 86400) return `${Math.round(sec / 3600)}h`;
  return `${Math.round(sec / 86400)}d`;
}

export function formatDurationDetailed(sec: number): string {
  if (sec <= 0) return "0s";
  const days = Math.floor(sec / 86400);
  const hours = Math.floor((sec % 86400) / 3600);
  const mins = Math.floor((sec % 3600) / 60);
  const secs = Math.floor(sec % 60);
  const parts: string[] = [];
  if (days > 0) parts.push(`${days}d`);
  if (hours > 0) parts.push(`${hours}h`);
  if (mins > 0) parts.push(`${mins}m`);
  if (secs > 0 && days === 0) parts.push(`${secs}s`);
  return parts.slice(0, 2).join(" ") || `${secs}s`;
}

export function formatTimeComponents(sec: number): {
  days: number;
  hours: number;
  minutes: number;
  seconds: number;
} {
  const total = Math.max(0, Math.floor(sec));
  return {
    days: Math.floor(total / 86400),
    hours: Math.floor((total % 86400) / 3600),
    minutes: Math.floor((total % 3600) / 60),
    seconds: Math.floor(total % 60),
  };
}

export function formatBytes(bytes: number | null | undefined): string {
  if (bytes == null || bytes <= 0) return "—";
  const gb = bytes / (1024 * 1024 * 1024);
  if (gb >= 1) return `${gb.toFixed(gb >= 10 ? 0 : 1)} GB`;
  const mb = bytes / (1024 * 1024);
  if (mb >= 1) return `${mb.toFixed(mb >= 10 ? 0 : 1)} MB`;
  return `${Math.round(bytes / 1024)} KB`;
}

/** Fetch router online status for many routers with bounded concurrency. */
// EN-18: onboarding artifact metadata for a router, newest generation first.
export async function fetchBootstrapArtifacts(
  token: string,
  routerId: string,
): Promise<BootstrapArtifactRow[]> {
  const res = await authFetch(`/v1/routers/${routerId}/bootstrap-artifacts`, token);
  if (!res.ok) {
    throw new Error(`Failed to load bootstrap artifacts (${res.status})`);
  }
  return (await res.json()) as BootstrapArtifactRow[];
}

export async function fetchRouterStatuses(
  token: string,
  routerIds: string[],
  concurrency = 5,
): Promise<Map<string, RouterStatus>> {
  const result = new Map<string, RouterStatus>();
  let index = 0;

  async function worker() {
    while (index < routerIds.length) {
      const i = index++;
      const id = routerIds[i];
      try {
        const res = await authFetch(`/v1/routers/${id}/status`, token);
        if (res.ok) {
          const body = (await res.json()) as RouterStatus;
          result.set(id, {
            router_id: id,
            status: body.status,
            last_handshake_at: body.last_handshake_at,
            wg_allowed_ip: body.wg_allowed_ip,
            online: Boolean(body.online ?? body.status === "online"),
            cpu_load_pct: body.cpu_load_pct ?? null,
            memory_used_pct: body.memory_used_pct ?? null,
            uptime_sec: body.uptime_sec ?? null,
            temperature_c: body.temperature_c ?? null,
            tx_bps: body.tx_bps ?? null,
            rx_bps: body.rx_bps ?? null,
            disk_used_pct: body.disk_used_pct ?? null,
            telemetry_at: body.telemetry_at ?? null,
            live: Boolean(body.live),
            stale: Boolean(body.stale),
          });
        } else {
          result.set(id, { router_id: id, online: false, status: "unknown" });
        }
      } catch {
        result.set(id, { router_id: id, online: false, status: "unknown" });
      }
    }
  }

  const workers = Array.from(
    { length: Math.min(concurrency, Math.max(routerIds.length, 1)) },
    () => worker(),
  );
  await Promise.all(workers);
  return result;
}

export function newIdempotencyKey(prefix: string): string {
  return `${prefix}-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}
