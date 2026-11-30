import { BUSINESS_TYPES, HEARD_FROM, ROUTER_BUCKETS, SITE_BUCKETS } from "./registration.ts";

const lookup = (list: readonly { value: string; label: string }[]) => (v: string | null | undefined) =>
  list.find((o) => o.value === v)?.label ?? v ?? "";

export const businessTypeLabel = lookup(BUSINESS_TYPES);
export const sitesLabel = lookup(SITE_BUCKETS);
export const routersLabel = lookup(ROUTER_BUCKETS);
export const heardFromLabel = lookup(HEARD_FROM);

export function statusVariant(status: string): "default" | "secondary" | "destructive" | "outline" {
  if (status === "pending_review") return "default";
  if (status === "rejected") return "destructive";
  if (status === "approved") return "secondary";
  return "outline";
}
