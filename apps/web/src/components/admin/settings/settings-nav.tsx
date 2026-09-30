"use client";

import {
  Bell,
  Building2,
  CreditCard,
  Palette,
  Timer,
  Users,
  type LucideIcon,
} from "lucide-react";
import { cn } from "@/lib/utils";

export type SettingsTabId =
  | "general"
  | "team"
  | "payments"
  | "grace"
  | "portal"
  | "notifications";

export interface SettingsTabItem {
  id: SettingsTabId;
  label: string;
  shortLabel?: string;
  category: "Workspace" | "Finance & Commerce" | "Guest Experience";
  description: string;
  icon: LucideIcon;
}

export const SETTINGS_TABS: SettingsTabItem[] = [
  // Category 1: Workspace
  {
    id: "general",
    label: "General Profile",
    shortLabel: "General",
    category: "Workspace",
    description: "Workspace identity & operational readiness",
    icon: Building2,
  },
  {
    id: "team",
    label: "Team & Access",
    shortLabel: "Team",
    category: "Workspace",
    description: "Members, roles & operator permissions",
    icon: Users,
  },

  // Category 2: Finance & Commerce
  {
    id: "payments",
    label: "Payment Gateways",
    shortLabel: "Payments",
    category: "Finance & Commerce",
    description: "Paystack, Monnify, OPay & webhooks",
    icon: CreditCard,
  },
  {
    id: "grace",
    label: "Settlement Grace",
    shortLabel: "Grace",
    category: "Finance & Commerce",
    description: "3-clock NIBSS transfer policies",
    icon: Timer,
  },

  // Category 3: Guest Experience
  {
    id: "portal",
    label: "Captive Portal",
    shortLabel: "Branding",
    category: "Guest Experience",
    description: "Splash screen theme, copy & live preview",
    icon: Palette,
  },
  {
    id: "notifications",
    label: "Alerts & Comms",
    shortLabel: "Alerts",
    category: "Guest Experience",
    description: "Termii SMS, WhatsApp & Telegram ops bot",
    icon: Bell,
  },
];

export const SETTINGS_CATEGORIES: Array<{
  name: "Workspace" | "Finance & Commerce" | "Guest Experience";
  items: SettingsTabItem[];
}> = [
  {
    name: "Workspace",
    items: SETTINGS_TABS.filter((t) => t.category === "Workspace"),
  },
  {
    name: "Finance & Commerce",
    items: SETTINGS_TABS.filter((t) => t.category === "Finance & Commerce"),
  },
  {
    name: "Guest Experience",
    items: SETTINGS_TABS.filter((t) => t.category === "Guest Experience"),
  },
];

export function isSettingsTab(v: string | null): v is SettingsTabId {
  return SETTINGS_TABS.some((t) => t.id === v);
}

export type SettingsBadgeStatus = "ok" | "warn" | "off";

export function SettingsNav({
  active,
  onChange,
  badges,
  className,
}: {
  active: SettingsTabId;
  onChange: (id: SettingsTabId) => void;
  badges?: Partial<Record<SettingsTabId, SettingsBadgeStatus>>;
  className?: string;
}) {
  return (
    <div className={cn("w-full", className)}>
      {/* Mobile / Tablet Horizontal Navigation Bar (< lg screens) */}
      <div className="lg:hidden w-full border-b border-border bg-card/60 backdrop-blur-xs">
        <nav
          aria-label="Settings categories"
          className="flex w-full items-center gap-1.5 overflow-x-auto p-1.5 no-scrollbar"
        >
          {SETTINGS_TABS.map((tab) => {
            const Icon = tab.icon;
            const badge = badges?.[tab.id];
            const isSelected = active === tab.id;

            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => onChange(tab.id)}
                className={cn(
                  "flex shrink-0 items-center gap-2 rounded-md px-3 py-2 text-xs font-semibold tracking-tight transition-all",
                  isSelected
                    ? "bg-primary text-primary-foreground shadow-xs"
                    : "bg-muted/40 text-muted-foreground hover:bg-muted hover:text-foreground",
                )}
              >
                <Icon className="size-3.5 shrink-0" />
                <span className="whitespace-nowrap">{tab.shortLabel || tab.label}</span>
                {badge === "ok" && (
                  <span
                    className={cn(
                      "size-1.5 rounded-full shrink-0",
                      isSelected ? "bg-primary-foreground" : "bg-emerald-500",
                    )}
                  />
                )}
                {badge === "warn" && (
                  <span
                    className={cn(
                      "size-1.5 rounded-full shrink-0 animate-pulse",
                      isSelected ? "bg-primary-foreground" : "bg-amber-500",
                    )}
                  />
                )}
              </button>
            );
          })}
        </nav>
      </div>

      {/* Desktop Vertical Navigation Rail (lg+ screens) */}
      <nav
        aria-label="Settings navigation rail"
        className="hidden lg:flex flex-col gap-6 w-full"
      >
        {SETTINGS_CATEGORIES.map((cat) => (
          <div key={cat.name} className="space-y-1.5">
            <h4 className="px-3 text-[11px] font-bold uppercase tracking-widest text-muted-foreground/80">
              {cat.name}
            </h4>
            <div className="space-y-1">
              {cat.items.map((tab) => {
                const Icon = tab.icon;
                const badge = badges?.[tab.id];
                const isSelected = active === tab.id;

                return (
                  <button
                    key={tab.id}
                    type="button"
                    onClick={() => onChange(tab.id)}
                    className={cn(
                      "group relative flex w-full items-start gap-3 rounded-lg px-3 py-2.5 text-left transition-all",
                      isSelected
                        ? "bg-card border border-border shadow-xs text-foreground"
                        : "text-muted-foreground hover:bg-muted/50 hover:text-foreground border border-transparent",
                    )}
                  >
                    <div
                      className={cn(
                        "mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-md border transition-colors",
                        isSelected
                          ? "border-primary/40 bg-primary/10 text-primary"
                          : "border-border/60 bg-muted/30 text-muted-foreground group-hover:border-border group-hover:text-foreground",
                      )}
                    >
                      <Icon className="size-4" />
                    </div>

                    <div className="min-w-0 flex-1">
                      <div className="flex items-center justify-between gap-1">
                        <span
                          className={cn(
                            "text-sm font-semibold tracking-tight truncate",
                            isSelected ? "text-foreground" : "text-muted-foreground group-hover:text-foreground",
                          )}
                        >
                          {tab.label}
                        </span>

                        {/* Status Badge */}
                        {badge === "ok" && (
                          <span
                            className="inline-flex items-center gap-1 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-1.5 py-0.2 text-[9px] font-bold uppercase tracking-wider text-emerald-500"
                            title="Active & healthy"
                          >
                            <span className="size-1 rounded-full bg-emerald-500" />
                            Ready
                          </span>
                        )}
                        {badge === "warn" && (
                          <span
                            className="inline-flex items-center gap-1 rounded-full border border-amber-500/30 bg-amber-500/10 px-1.5 py-0.2 text-[9px] font-bold uppercase tracking-wider text-amber-500 animate-pulse"
                            title="Needs configuration"
                          >
                            <span className="size-1 rounded-full bg-amber-500" />
                            Setup
                          </span>
                        )}
                      </div>
                      <p className="line-clamp-1 text-[11px] text-muted-foreground/80">
                        {tab.description}
                      </p>
                    </div>
                  </button>
                );
              })}
            </div>
          </div>
        ))}
      </nav>
    </div>
  );
}
