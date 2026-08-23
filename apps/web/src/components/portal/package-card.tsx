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
  accent = "#00B8A9",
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
        "group relative flex flex-col justify-between overflow-hidden rounded-2xl border bg-white p-3.5 sm:p-4 text-left transition-all duration-200 cursor-pointer select-none",
        "hover:shadow-md hover:border-slate-300 active:scale-[0.99]",
        featured
          ? "ring-2 shadow-xs border-transparent bg-gradient-to-br from-white via-white to-slate-50"
          : "border-slate-200/90 shadow-xs",
        selected && "ring-2 ring-offset-1",
        disabled && "opacity-60 cursor-not-allowed",
      )}
      style={{
        borderColor: featured || selected ? accent : undefined,
        boxShadow: featured ? `0 4px 14px -3px ${accent}25` : undefined,
      }}
    >
      {/* Featured / Popular Badge */}
      {featured && (
        <span
          className="absolute -top-px right-4 inline-flex items-center gap-1 rounded-b-lg px-2.5 py-0.5 text-[10px] font-black uppercase tracking-wider text-white shadow-xs"
          style={{ backgroundColor: accent }}
        >
          <BadgeCheck className="size-2.5" />
          Best value
        </span>
      )}

      {/* Top Header: Plan Name & Price */}
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0 pr-1">
          <h3 className="text-base font-extrabold tracking-tight text-slate-900 group-hover:text-slate-950">
            {pkg.name}
          </h3>
          <div className="mt-1 flex flex-wrap items-center gap-1.5 text-xs text-slate-500 font-medium">
            <span className="inline-flex items-center gap-1">
              <Clock className="size-3 text-slate-400" />
              {durationLabel}
            </span>
            <span>·</span>
            <span className="inline-flex items-center gap-1">
              <HardDrive className="size-3 text-slate-400" />
              {dataLabel}
            </span>
          </div>
        </div>

        {/* Big Price Display in Naira */}
        <div className="shrink-0 text-right">
          <div
            className="text-lg sm:text-xl font-black tabular-nums tracking-tight"
            style={{ color: accent }}
          >
            {formatNaira(pkg.price_kobo)}
          </div>
        </div>
      </div>

      {/* Middle Specs Badges Grid */}
      <div className="mt-3 flex flex-wrap items-center gap-1.5 pt-2 border-t border-slate-100">
        <span className="inline-flex items-center gap-1 rounded-md bg-slate-100 px-2 py-0.5 text-[11px] font-semibold text-slate-700">
          <Zap className="size-3 text-amber-500" />
          {speedLabel}
        </span>

        {devices > 1 ? (
          <span className="inline-flex items-center gap-1 rounded-md bg-teal-50 px-2 py-0.5 text-[11px] font-semibold text-teal-700 border border-teal-200/50">
            <Smartphone className="size-3 text-teal-600" />
            {devices} Devices
          </span>
        ) : (
          <span className="inline-flex items-center gap-1 rounded-md bg-slate-50 px-2 py-0.5 text-[11px] font-medium text-slate-500 border border-slate-200/60">
            <Smartphone className="size-3 text-slate-400" />
            1 Device
          </span>
        )}

        {isUnlimitedData && (
          <span className="inline-flex items-center gap-0.5 rounded-md bg-emerald-50 px-2 py-0.5 text-[11px] font-semibold text-emerald-700 border border-emerald-200/50">
            No Data Cap
          </span>
        )}
      </div>

      {/* Bottom CTA Action Button */}
      <div className="mt-3.5">
        <button
          type="button"
          disabled={buying || disabled}
          onClick={(e) => {
            e.stopPropagation();
            onBuy(pkg);
          }}
          className={cn(
            "flex h-10 w-full items-center justify-center gap-2 rounded-xl text-xs sm:text-sm font-bold text-white shadow-xs transition-all duration-150",
            "active:scale-[0.98] disabled:opacity-50",
          )}
          style={{ backgroundColor: accent }}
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
