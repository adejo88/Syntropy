import { toast } from "sonner";
import {
  authFetch,
  type PaymentProviderPublic,
  type OrgProfile,
} from "@/lib/api";

export async function settingsResponse<T>(response: Response): Promise<T> {
  if (!response.ok) {
    const body = await response.json().catch(() => ({}));
    throw new Error(
      response.status === 403
        ? "You need an owner or admin account to access these settings."
        : body.error?.message || "Could not complete this request. Try again.",
    );
  }
  return response.json() as Promise<T>;
}

export async function loadProviders(
  token: string,
  signal: AbortSignal,
): Promise<PaymentProviderPublic[]> {
  const response = await authFetch("/v1/orgs/me/payment-providers", token, {
    signal,
  });
  if (response.status !== 404)
    return (
      (await settingsResponse<{ items: PaymentProviderPublic[] }>(response))
        .items ?? []
    );
  const legacy = await authFetch("/v1/orgs/me/paystack", token, { signal });
  if (legacy.status === 404) return [];
  const saved = await settingsResponse<{
    public_key?: string;
    webhook_url?: string;
    updated_at?: string;
  }>(legacy);
  return [
    {
      provider: "paystack",
      configured: Boolean(saved.public_key),
      enabled: true,
      environment: saved.public_key?.startsWith("pk_live_") ? "live" : "test",
      public_config: { public_key: saved.public_key },
      webhook_url: saved.webhook_url,
      updated_at: saved.updated_at,
    },
  ];
}

export async function copySetting(value: string, label: string) {
  try {
    await navigator.clipboard.writeText(value);
    toast.success(`${label} copied`);
  } catch {
    toast.error(
      `Could not copy ${label.toLowerCase()}. Select and copy the value manually.`,
    );
  }
}

export async function loadOrganization(token: string, signal: AbortSignal) {
  return settingsResponse<OrgProfile>(
    await authFetch("/v1/orgs/me", token, { signal }),
  );
}
