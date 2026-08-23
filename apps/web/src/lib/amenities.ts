import type { LucideIcon } from "lucide-react";
import {
  Check,
  Coffee,
  Gamepad2,
  Plug,
  Shield,
  Snowflake,
  Wifi,
  Zap,
} from "lucide-react";
import type { PortalBranding } from "./api";

export type AmenityDef = {
  id: string;
  label: string;
  icon: LucideIcon;
};

export const AMENITY_CATALOG: AmenityDef[] = [
  { id: "fiber", label: "100 Mbps Fiber", icon: Zap },
  { id: "cafe", label: "Cafe & Drinks", icon: Coffee },
  { id: "power", label: "Power Outlets", icon: Plug },
  { id: "gaming", label: "Low Ping Gaming", icon: Gamepad2 },
  { id: "devices", label: "Multi-Device", icon: Wifi },
  { id: "ac", label: "Air Conditioned", icon: Snowflake },
  { id: "backup", label: "24/7 Backup Power", icon: Shield },
];

/** Strip leading emoji / pictographs from stored amenity strings. */
export function stripEmoji(raw: string): string {
  return raw
    .replace(/^[\p{Extended_Pictographic}\p{Emoji_Presentation}\uFE0F\u200D]+\s*/u, "")
    .trim();
}

export function amenityIcon(label: string): LucideIcon {
  const n = stripEmoji(label).toLowerCase();
  for (const a of AMENITY_CATALOG) {
    if (n.includes(a.label.toLowerCase().split(" ")[0]!) || n.includes(a.id)) {
      return a.icon;
    }
  }
  if (n.includes("fiber") || n.includes("speed") || n.includes("fast")) return Zap;
  if (n.includes("coffee") || n.includes("cafe") || n.includes("drink")) return Coffee;
  if (n.includes("game") || n.includes("ping")) return Gamepad2;
  if (n.includes("power") || n.includes("outlet") || n.includes("plug")) return Plug;
  if (n.includes("air") || n.includes("ac")) return Snowflake;
  if (n.includes("backup") || n.includes("security")) return Shield;
  if (n.includes("wifi") || n.includes("device")) return Wifi;
  return Check;
}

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
    defaultTab: branding?.default_tab === "voucher" ? "voucher" : "plans",
  };
}
