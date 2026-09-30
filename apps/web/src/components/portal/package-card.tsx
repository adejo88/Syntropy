"use client";

import { BadgeCheck, Clock, HardDrive, Loader2, Smartphone, Zap } from "lucide-react";
import {
  formatBytes,
  formatDuration,
  formatNaira,
  type PortalPackage,
} from "@/lib/api";
import { cn } from "@/lib/utils";

type PackageCardProps = {
  pkg: PortalPackage;
  buying: boolean;
  featured?: boolean;
  accent?: string;
  onBuy: (pkg: PortalPackage) => void;
  disabled?: boolean;
  payLabel?: string;
  selected?: boolean;
};

export type PackageGroup = {
  id: string;
  label: string;
  order: number;
};

export function packageGroup(pkg: PortalPackage): PackageGroup {
  if (pkg.service_type === "pppoe") {
    return { id: "broadband", label: "Broadband", order: 50 };
  }
  const n = pkg.name.toLowerCase();
  if (/\b(month|monthly|30\s*days?)\b/.test(n)) {
    return { id: "monthly", label: "Monthly", order: 40 };
  }
  if (/\b(week|weekly|7\s*days?)\b/.test(n)) {
    return { id: "weekly", label: "Weekly", order: 30 };
  }
  if (/\b(daily|day|24\s*hours?)\b/.test(n)) {
    return { id: "daily", label: "Daily", order: 20 };
  }
  const s = pkg.duration_sec;
  if (s > 0 && s < 2 * 3600) {
    return { id: "hourly", label: "Hourly", order: 10 };
  }
  if (s < 2 * 86400) {
    return { id: "daily", label: "Daily", order: 20 };
  }
  if (s < 14 * 86400) {
    return { id: "weekly", label: "Weekly", order: 30 };
  }
  return { id: "monthly", label: "Monthly", order: 40 };
}

export function groupPackages(items: PortalPackage[]): {
  group: PackageGroup;
  items: PortalPackage[];
}[] {
  const map = new Map<string, { group: PackageGroup; items: PortalPackage[] }>();
  for (const pkg of items) {
    const group = packageGroup(pkg);
    const cur = map.get(group.id);
    if (cur) cur.items.push(pkg);
    else map.set(group.id, { group, items: [pkg] });
  }
  return [...map.values()].sort((a, b) => a.group.order - b.group.order);
}

export function PackageCard({
  pkg,
  buying,
  featured,
  accent = "#18181b",
  onBuy,
  disabled,
  payLabel = "Pay & Connect",
  selected = false,
}: PackageCardProps) {
  const devices = pkg.shared_users && pkg.shared_users > 0 ? pkg.shared_users : 1;
  const isUnlimitedData = pkg.data_bytes == null || pkg.data_bytes <= 0;
  const dataLabel = isUnlimitedData ? "Unlimited Data" : formatBytes(pkg.data_bytes);
  const durationLabel = formatDuration(pkg.duration_sec);
  const speedLabel = pkg.rate_limit ? `${pkg.rate_limit}` : "High Speed";

  return (
    <div
      role="button"
      tabIndex={0}
      onClick={() => {
        if (!buying && !disabled) onBuy(pkg);
      }}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          if (!buying && !disabled) onBuy(pkg);
        }
      }}
      className={cn(
        "group relative flex flex-col justify-between rounded-none border bg-card p-4 sm:p-5 text-left transition-all duration-150 cursor-pointer select-none shadow-xs",
        selected
          ? "border-foreground ring-1 ring-foreground"
          : "border-border hover:border-foreground/50",
        disabled && "opacity-60 cursor-not-allowed",
      )}
    >
      {/* Featured / Best Value Badge */}
      {featured && (
        <span className="absolute top-0 right-0 inline-flex items-center gap-1 rounded-none px-2.5 py-0.5 text-[9px] font-bold uppercase tracking-widest bg-foreground text-background shadow-2xs">
          <BadgeCheck className="size-2.5" />
          Best Value
        </span>
      )}

      {/* Top Header: Plan Name & Price */}
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0 pr-1">
          <h3 className="text-sm font-bold uppercase tracking-wider text-foreground">
            {pkg.name}
          </h3>
          <div className="mt-1 flex flex-wrap items-center gap-1.5 text-xs font-mono text-muted-foreground">
            <span className="inline-flex items-center gap-1">
              <Clock className="size-3" />
              {durationLabel}
            </span>
            <span>·</span>
            <span className="inline-flex items-center gap-1">
              <HardDrive className="size-3" />
              {dataLabel}
            </span>
          </div>
        </div>

        {/* Big Price Display in Naira */}
        <div className="shrink-0 text-right">
          <div className="text-base sm:text-lg font-bold font-mono tracking-tight text-foreground">
            {formatNaira(pkg.price_kobo)}
          </div>
        </div>
      </div>

      {/* Middle Specs Badges Grid */}
      <div className="mt-3.5 flex flex-wrap items-center gap-1.5 pt-3 border-t border-border">
        <span className="inline-flex items-center gap-1 rounded-none border border-border bg-muted/60 px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
          <Zap className="size-3" />
          {speedLabel}
        </span>

        {devices > 1 ? (
          <span className="inline-flex items-center gap-1 rounded-none border border-border bg-muted/60 px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
            <Smartphone className="size-3" />
            {devices} Devices
          </span>
        ) : (
          <span className="inline-flex items-center gap-1 rounded-none border border-border bg-muted/60 px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
            <Smartphone className="size-3" />
            1 Device
          </span>
        )}

        {isUnlimitedData && (
          <span className="inline-flex items-center gap-0.5 rounded-none border border-border bg-muted/60 px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
            No Data Cap
          </span>
        )}
      </div>

      {/* Bottom CTA Action Button (Default Shadcn Black Theme) */}
      <div className="mt-4">
        <button
          type="button"
          disabled={buying || disabled}
          onClick={(e) => {
            e.stopPropagation();
            onBuy(pkg);
          }}
          className={cn(
            "flex h-11 w-full items-center justify-center gap-2 rounded-none bg-primary text-primary-foreground hover:bg-primary/90 text-xs font-bold uppercase tracking-widest shadow-xs transition-colors active:translate-y-px",
            "disabled:opacity-50",
          )}
        >
          {buying ? (
            <>
              <Loader2 className="size-4 animate-spin" />
              <span>Preparing Checkout…</span>
            </>
          ) : (
            <span>{payLabel}</span>
          )}
        </button>
      </div>
    </div>
  );
}
