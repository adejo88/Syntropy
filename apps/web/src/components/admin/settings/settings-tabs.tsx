"use client";

import {
  Bell,
  Building2,
  Clock,
  CreditCard,
  Palette,
  Users,
  type LucideIcon,
} from "lucide-react";
import { cn } from "@/lib/utils";

export type SettingsTabId =
  | "general"
  | "payments"
  | "grace"
  | "portal"
  | "notifications"
  | "team";

export const SETTINGS_TABS: {
  id: SettingsTabId;
  label: string;
  shortLabel?: string;
  description: string;
  icon: LucideIcon;
}[] = [
  {
    id: "general",
    label: "General",
    description: "Organization identity & setup health",
    icon: Building2,
  },
  {
    id: "payments",
    label: "Payments",
    description: "Paystack, Monnify, OPay & webhooks",
    icon: CreditCard,
  },
  {
    id: "grace",
    label: "Grace",
    description: "Unpaid settlement window policies",
    icon: Clock,
  },
  {
    id: "portal",
    label: "Branding",
    description: "Gate captive portal look & feel",
    icon: Palette,
  },
  {
    id: "notifications",
    label: "Alerts",
    description: "Termii SMS, WhatsApp & Telegram",
    icon: Bell,
  },
  {
    id: "team",
    label: "Team",
    description: "Members, roles & invitations",
    icon: Users,
  },
];

export function isSettingsTab(v: string | null): v is SettingsTabId {
  return SETTINGS_TABS.some((t) => t.id === v);
}

export function SettingsTabs({
  active,
  onChange,
  badges,
}: {
  active: SettingsTabId;
  onChange: (id: SettingsTabId) => void;
  badges?: Partial<Record<SettingsTabId, "ok" | "warn" | "off">>;
}) {
  return (
    <div className="w-full border-b border-border/80 bg-background/50">
      <nav
        aria-label="Settings navigation"
        className="flex w-full overflow-x-auto no-scrollbar gap-1 pt-1"
      >
        {SETTINGS_TABS.map((tab) => {
          const Icon = tab.icon;
          const badge = badges?.[tab.id];
          const selected = active === tab.id;

          return (
            <button
              key={tab.id}
              type="button"
              title={tab.description}
              onClick={() => onChange(tab.id)}
              className={cn(
                "group relative flex shrink-0 items-center gap-2 border-b-2 px-4 py-3 text-sm font-medium transition-colors duration-150",
                selected
                  ? "border-primary bg-primary/5 text-foreground"
                  : "border-transparent text-muted-foreground hover:border-border hover:text-foreground",
              )}
            >
              <Icon
                className={cn(
                  "size-4 shrink-0 transition-colors",
                  selected
                    ? "text-primary"
                    : "text-muted-foreground group-hover:text-foreground",
                )}
              />
              <span className="whitespace-nowrap">{tab.label}</span>

              {/* Status Dot */}
              {badge === "ok" && (
                <span
                  className="size-1.5 shrink-0 rounded-full bg-emerald-500"
                  title="Configured & active"
                />
              )}
              {badge === "warn" && (
                <span
                  className="size-1.5 shrink-0 rounded-full bg-amber-500 animate-pulse"
                  title="Needs configuration"
                />
              )}
              {badge === "off" && (
                <span
                  className="size-1.5 shrink-0 rounded-full bg-muted-foreground/30"
                  title="Not set"
                />
              )}
            </button>
          );
        })}
      </nav>
    </div>
  );
}


