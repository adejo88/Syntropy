import { authFetch } from "@/lib/api";
import type { BillingView } from "./billing";

async function billingError(response: Response): Promise<Error> {
  const body = (await response.json().catch(() => ({}))) as {
    error?: { message?: string };
  };
  return new Error(
    body.error?.message || "Could not complete this billing request. Try again.",
  );
}

export async function loadBilling(
  token: string,
  signal?: AbortSignal,
): Promise<BillingView> {
  const response = await authFetch("/v1/orgs/me/billing", token, { signal });
  if (!response.ok) throw await billingError(response);
  return response.json() as Promise<BillingView>;
}

export async function startCheckout(
  token: string,
  planCode: string,
): Promise<{ authorization_url: string; reference: string }> {
  const response = await authFetch("/v1/orgs/me/billing/checkout", token, {
    method: "POST",
    body: JSON.stringify({ plan_code: planCode }),
  });
  if (!response.ok) throw await billingError(response);
  return response.json() as Promise<{
    authorization_url: string;
    reference: string;
  }>;
}

export async function cancelRenewal(token: string): Promise<void> {
  const response = await authFetch("/v1/orgs/me/billing/cancel", token, {
    method: "POST",
  });
  if (!response.ok) throw await billingError(response);
}
