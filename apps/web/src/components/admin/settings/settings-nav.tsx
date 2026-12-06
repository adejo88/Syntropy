"use client";

import Link from "next/link";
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
}

const TAB_LABEL: Record<SettingsTabId, string> = {
  general: "General",
  billing: "Billing",
  team: "Team & access",
  account: "Your account",
  payments: "Payment providers",
  grace: "Payment grace",
  portal: "Portal appearance",
  notifications: "Notifications",
};

export const SETTINGS_TABS: SettingsTabItem[] = SETTINGS_TAB_IDS.map((id) => ({
  id,
  label: TAB_LABEL[id],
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
      <div className="settings-compact-nav space-y-2 pb-4">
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
      <nav
        aria-label="Settings"
        className="settings-tabbar -mx-1 overflow-x-auto border-b"
      >
        <div className="flex min-w-max">
          {SETTINGS_TABS.map((tab) => {
            const selected = active === tab.id;
            return (
              <Link
                key={tab.id}
                href={href(tab.id)}
                scroll={false}
                aria-current={selected ? "page" : undefined}
                className={cn(
                  "-mb-px inline-flex min-h-11 items-center whitespace-nowrap border-b-2 px-3 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-ring",
                  selected
                    ? "border-primary text-foreground"
                    : "border-transparent text-muted-foreground hover:text-foreground",
                )}
              >
                {tab.label}
              </Link>
            );
          })}
        </div>
      </nav>
    </div>
  );
}
