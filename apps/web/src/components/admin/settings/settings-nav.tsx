"use client";

import Link from "next/link";
import {
  Bell,
  Building2,
  CircleDollarSign,
  CreditCard,
  Palette,
  Timer,
  UserRound,
  Users,
  type LucideIcon,
} from "lucide-react";
import { cn } from "@/lib/utils";
import {
  SETTINGS_TAB_IDS,
  type SettingsTabId as SettingsTabIdFromLib,
} from "@/lib/settings";

export type SettingsTabId = SettingsTabIdFromLib;
export type SettingsBadgeStatus = "ok" | "warn" | "off";
export interface SettingsTabItem {
  id: SettingsTabId;
  label: string;
  icon: LucideIcon;
}

const TAB_META: Record<
  SettingsTabId,
  { label: string; icon: LucideIcon }
> = {
  general: { label: "General", icon: Building2 },
  billing: { label: "Billing", icon: CircleDollarSign },
  team: { label: "Team & access", icon: Users },
  account: { label: "Your account", icon: UserRound },
  payments: { label: "Payment providers", icon: CreditCard },
  grace: { label: "Payment grace", icon: Timer },
  portal: { label: "Portal appearance", icon: Palette },
  notifications: { label: "Notifications", icon: Bell },
};

export const SETTINGS_TABS: SettingsTabItem[] = SETTINGS_TAB_IDS.map((id) => ({
  id,
  label: TAB_META[id].label,
  icon: TAB_META[id].icon,
}));

export function isSettingsTab(value: string | null): value is SettingsTabId {
  return SETTINGS_TABS.some((tab) => tab.id === value);
}

export function SettingsNav({
  active,
  onChange,
  href,
  className,
}: {
  active: SettingsTabId;
  onChange: (id: SettingsTabId) => void;
  href: (id: SettingsTabId) => string;
  className?: string;
}) {
  return (
    <div className={cn("w-full", className)}>
      <div className="settings-compact-nav space-y-2">
        <label htmlFor="settings-section" className="text-sm font-medium">
          Settings section
        </label>
        <select
          id="settings-section"
          value={active}
          onChange={(event) => {
            if (isSettingsTab(event.target.value)) onChange(event.target.value);
          }}
          className="h-11 w-full rounded-md border border-input bg-background px-3 text-base focus-visible:outline-2 focus-visible:outline-ring"
        >
          {SETTINGS_TABS.map((tab) => (
            <option key={tab.id} value={tab.id}>
              {tab.label}
            </option>
          ))}
        </select>
      </div>
      <nav aria-label="Settings" className="settings-rail space-y-1">
        {SETTINGS_TABS.map((tab) => {
          const Icon = tab.icon;
          return (
            <Link
              key={tab.id}
              href={href(tab.id)}
              scroll={false}
              aria-current={active === tab.id ? "page" : undefined}
              className={cn(
                "flex min-h-11 items-center gap-3 rounded-md px-3 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-ring",
                active === tab.id
                  ? "bg-muted text-foreground"
                  : "text-muted-foreground hover:bg-muted/60 hover:text-foreground",
              )}
            >
              <Icon aria-hidden="true" className="size-4 shrink-0" />
              {tab.label}
            </Link>
          );
        })}
      </nav>
    </div>
  );
}
