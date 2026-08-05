import { isTokenExpired, setAdminToken } from "@/lib/auth-storage";

const API_BASE =
  process.env.NEXT_PUBLIC_SYNTROPY_API_BASE ?? "http://localhost:8080";

export function apiBase() {
  return API_BASE.replace(/\/$/, "");
}

export type PortalPackage = {
  id: string;
  name: string;
  service_type: string;
  price_kobo: number;
  currency: string;
  duration_sec: number;
  data_bytes: number | null;
  rate_limit: string;
  shared_users?: number;
  active?: boolean;
  framed_pool?: string | null;
};

export type Site = {
  id: string;
  name: string;
  timezone?: string;
};

export type Router = {
  id: string;
  site_id?: string;
  name: string;
  portal_slug: string;
  nas_identifier: string;
  enforcement_mode: "radius" | "socket";
  hotspot_login_base_url?: string;
};

export type RouterBootstrap = {
  router_id: string;
  nas_identifier: string;
  portal_slug: string;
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
  warnings?: string[];
};

export type Expense = {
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
  expenses_kobo: number;
  pnl_kobo: number;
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
  owner_email?: string;
  grace_policy?: {
    enabled: boolean;
    max_duration_sec: number;
    payment_intent_ttl_sec: number;
    late_fulfill_days: number;
  };
};

export type OrgMember = {
  user_id: string;
  org_id: string;
  role: "owner" | "manager" | "cashier" | "viewer";
  email: string;
  status: "active" | "invited" | "disabled";
};

export type AuditLog = {
  id: string;
  actor_user_id: string;
  action: string;
  target_type: string;
  target_id: string;
  created_at: string;
  details?: Record<string, unknown>;
};

export async function authFetch(
  path: string,
  token: string,
  init?: RequestInit,
) {
  if (isTokenExpired(token)) {
    setAdminToken("");
    if (typeof window !== "undefined") {
      window.dispatchEvent(new Event("syntropy_auth_expired"));
    }
    throw new Error("Session expired. Please log in again.");
  }

  const res = await fetch(`${apiBase()}${path}`, {
    ...init,
    headers: {
      Authorization: `Bearer ${token}`,
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
  });

  if (res.status === 401) {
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
  items: PortalPackage[];
}> {
  const res = await fetch(`${apiBase()}/v1/portal/${slug}/packages`, {
    cache: "no-store",
  });
  if (!res.ok) {
    throw new Error(`packages ${res.status}`);
  }
  return res.json();
}

export async function createIntent(body: {
  package_id: string;
  router_slug: string;
  phone?: string;
  email?: string;
}) {
  const res = await fetch(`${apiBase()}/v1/portal/intents`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    const t = await res.text();
    throw new Error(t || `intent ${res.status}`);
  }
  return res.json();
}

export async function getIntent(id: string) {
  const res = await fetch(`${apiBase()}/v1/portal/intents/${id}`, {
    cache: "no-store",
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
