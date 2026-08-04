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
  framed_pool?: string | null;
};

export async function authFetch(
  path: string,
  token: string,
  init?: RequestInit,
) {
  const res = await fetch(`${apiBase()}${path}`, {
    ...init,
    headers: {
      Authorization: `Bearer ${token}`,
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
  });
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
