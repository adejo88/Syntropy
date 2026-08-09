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

export const SETTINGS_TABS: {
  id: SettingsTabId;
  label: string;
  description: string;
  icon: LucideIcon;
}[] = [
  {
    id: "general",
    label: "General",
    description: "Workspace identity",
    icon: Building2,
  },
  {
    id: "payments",
    label: "Payments",
    description: "Gateways & webhooks",
    icon: CreditCard,
  },
  {
    id: "grace",
    label: "Grace clocks",
    description: "Unpaid access windows",
    icon: Clock,
  },
  {
    id: "portal",
    label: "Portal branding",
    description: "Gate look & feel",
    icon: Palette,
  },
  {
    id: "notifications",
    label: "Notifications",
    description: "SMS, WhatsApp, Telegram",
    icon: Bell,
  },
  {
    id: "team",
    label: "Team",
    description: "Members & roles",
    icon: Users,
  },
];

export type SettingsTabId =
  | "general"
  | "payments"
  | "grace"
  | "portal"
  | "notifications"
  | "team";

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
    <nav aria-label="Settings sections" className="space-y-1">
      {SETTINGS_TABS.map((tab) => {
        const Icon = tab.icon;
        const badge = badges?.[tab.id];
        const selected = active === tab.id;
        return (
          <button
            key={tab.id}
            type="button"
            onClick={() => onChange(tab.id)}
            className={cn(
              "flex w-full items-start gap-3 px-3 py-2.5 text-left transition-colors",
              selected
                ? "bg-primary/10 text-foreground"
                : "text-muted-foreground hover:bg-muted/50 hover:text-foreground",
            )}
          >
            <Icon
              className={cn(
                "mt-0.5 size-4 shrink-0",
                selected ? "text-primary" : "text-muted-foreground",
              )}
            />
            <span className="min-w-0 flex-1">
              <span className="flex items-center gap-2 text-sm font-medium">
                {tab.label}
                {badge === "ok" && (
                  <span
                    className="size-1.5 shrink-0 rounded-full bg-emerald-500"
                    title="Configured"
                  />
                )}
                {badge === "warn" && (
                  <span
                    className="size-1.5 shrink-0 rounded-full bg-amber-500"
                    title="Needs attention"
                  />
                )}
                {badge === "off" && (
                  <span
                    className="size-1.5 shrink-0 rounded-full bg-muted-foreground/40"
                    title="Not set"
                  />
                )}
              </span>
              <span className="mt-0.5 block text-xs text-muted-foreground">
                {tab.description}
              </span>
            </span>
          </button>
        );
      })}
    </nav>
  );
}
