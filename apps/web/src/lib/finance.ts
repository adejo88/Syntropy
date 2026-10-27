import { authFetch } from "./api";

export type AccountBalance = {
  code: string;
  name: string;
  kind: string;
  opening_kobo: number;
  debit_kobo: number;
  credit_kobo: number;
  closing_kobo: number;
};
export type FinanceReport = {
  from: string;
  to: string;
  currency: string;
  timezone: string;
  revenue_policy: string;
  earned_revenue_kobo: number;
  sales_returns_kobo: number;
  revenue_kobo: number;
  expenses_kobo: number;
  fees_kobo: number;
  profit_kobo: number;
  collections_kobo: number;
  agent_topups_kobo: number;
  refunds_kobo: number;
  deferred_revenue_kobo: number;
  agent_credit_kobo: number;
  customer_credit_kobo: number;
  unallocated_kobo: number;
  unverified_funding_kobo: number;
  voucher_cash_kobo: number;
  provider_clearing_kobo: number;
  settlement_transit_kobo: number;
  bank_kobo: number;
  expense_payable_kobo: number;
  trial_balance: AccountBalance[];
  balanced: boolean;
  last_recognition_at: string | null;
  closed_through: string | null;
  legacy_entries: number;
  unscheduled_legacy_grants: number;
  generated_at: string;
};
export type JournalLine = {
  account: string;
  subject_id?: string;
  debit_kobo: number;
  credit_kobo: number;
};
export type Journal = {
  id: string;
  source_key: string;
  event_type: string;
  environment: string;
  effective_at: string;
  recorded_at: string;
  description: string;
  actor_id: string | null;
  metadata: Record<string, unknown>;
  lines: JournalLine[];
};
export type JournalPage = { items: Journal[]; next_cursor?: string };
export type FinanceException = {
  kind: string;
  subject_id: string;
  amount_kobo: number;
  since: string;
  detail: string;
};
export type Receipt = {
  id: string;
  intent_id: string;
  provider: string;
  provider_account_id: string | null;
  environment: string;
  reference: string;
  amount_kobo: number;
  refunded_kobo: number;
  paid_at: string;
  settled: boolean;
};
export type Settlement = {
  id: string;
  provider: string;
  provider_account_id: string;
  reference: string;
  gross_kobo: number;
  fee_kobo: number;
  net_kobo: number;
  settlement_date: string;
  evidence_reference: string;
  payment_ids: string[];
  bank_matched: boolean;
  recorded_at: string;
};
export async function financeRequest<T>(
  token: string,
  path: string,
  init?: RequestInit,
): Promise<T> {
  const response = await authFetch(path, token, init);
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new Error(
      body?.error?.message || `Financial request failed (${response.status})`,
    );
  }
  return response.status === 204 ? (undefined as T) : response.json();
}
export const financeDate = (date = new Date()) =>
  new Intl.DateTimeFormat("en-CA", {
    timeZone: "Africa/Lagos",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(date);
export const financeTime = (value: string) =>
  new Intl.DateTimeFormat("en-NG", {
    timeZone: "Africa/Lagos",
    dateStyle: "medium",
    timeStyle: "short",
  }).format(new Date(value));
export const money = (kobo: number) =>
  new Intl.NumberFormat("en-NG", {
    style: "currency",
    currency: "NGN",
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(kobo / 100);
