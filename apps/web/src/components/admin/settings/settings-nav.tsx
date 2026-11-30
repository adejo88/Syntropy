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

export type SettingsTabId =
  | "general"
  | "billing"
  | "team"
  | "account"
  | "payments"
  | "grace"
  | "portal"
  | "notifications";
export type SettingsBadgeStatus = "ok" | "warn" | "off";
export interface SettingsTabItem {
  id: SettingsTabId;
  label: string;
  category: "Organization" | "Payments" | "Guest experience";
  description: string;
  icon: LucideIcon;
}
export const SETTINGS_TABS: SettingsTabItem[] = [
  {
    id: "general",
    label: "General",
    category: "Organization",
    description: "Name and organization details",
    icon: Building2,
  },
  {
    id: "billing",
    label: "Billing",
    category: "Organization",
    description: "Syntropy plan, invoices, and renewal",
    icon: CircleDollarSign,
  },
  {
    id: "team",
    label: "Team & access",
    category: "Organization",
    description: "Members and permissions",
    icon: Users,
  },
  {
    id: "account",
    label: "Your account",
    category: "Organization",
    description: "Name, email, password, and sessions",
    icon: UserRound,
  },
  {
    id: "payments",
    label: "Payment providers",
    category: "Payments",
    description: "Credentials and checkout availability",
    icon: CreditCard,
  },
  {
    id: "grace",
    label: "Payment grace",
    category: "Payments",
    description: "Temporary access and confirmation windows",
    icon: Timer,
  },
  {
    id: "portal",
    label: "Portal appearance",
    category: "Guest experience",
    description: "Customize the guest experience for a site",
    icon: Palette,
  },
  {
    id: "notifications",
    label: "Notifications",
    category: "Guest experience",
    description: "SMS, WhatsApp and Telegram channels",
    icon: Bell,
  },
];
export const SETTINGS_CATEGORIES = (
  ["Organization", "Payments", "Guest experience"] as const
).map((name) => ({
  name,
  items: SETTINGS_TABS.filter((tab) => tab.category === name),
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
          className="h-11 w-full rounded-none border border-input bg-background px-3 text-base focus-visible:outline-2 focus-visible:outline-ring"
        >
          {SETTINGS_CATEGORIES.map((category) => (
            <optgroup key={category.name} label={category.name}>
              {category.items.map((tab) => (
                <option key={tab.id} value={tab.id}>
                  {tab.label}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </div>
      <nav aria-label="Settings" className="settings-rail space-y-7">
        {SETTINGS_CATEGORIES.map((category) => (
          <div key={category.name} className="space-y-2">
            <p className="px-3 text-xs font-medium text-muted-foreground">
              {category.name}
            </p>
            {category.items.map((tab) => {
              const Icon = tab.icon;
              return (
                <Link
                  key={tab.id}
                  href={href(tab.id)}
                  scroll={false}
                  aria-current={active === tab.id ? "page" : undefined}
                  className={cn(
                    "flex min-h-11 items-center gap-3 rounded-none px-3 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-ring",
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
          </div>
        ))}
      </nav>
    </div>
  );
}
