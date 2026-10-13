import type { PortalBranding } from "./api";

export function portalTabs(branding?: Pick<
  PortalBranding,
  "enable_online_payment" | "default_tab"
> | null): { showPlans: boolean; defaultTab: "plans" | "voucher" } {
  const showPlans = branding?.enable_online_payment !== false;
  if (!showPlans) {
    return { showPlans: false, defaultTab: "voucher" };
  }
  return {
    showPlans: true,
    defaultTab: branding?.default_tab === "plans" ? "plans" : "voucher",
  };
}
