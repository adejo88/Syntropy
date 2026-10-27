"use client";

import { BadgeCheck, Check, Clock, HardDrive, Smartphone, Zap } from "lucide-react";
import {
  formatBytes,
  formatDuration,
  formatNaira,
  type PortalPackage,
} from "@/lib/api";
import { isDefaultOrDarkAccent } from "@/components/portal/portal-chrome";
import { cn } from "@/lib/utils";

type PackageCardProps = {
  pkg: PortalPackage;
  buying?: boolean;
  featured?: boolean;
  accent?: string;
  onSelect?: (pkg: PortalPackage) => void;
  onBuy?: (pkg: PortalPackage) => void;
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
  featured = false,
  accent,
  onSelect,
  onBuy,
  disabled = false,
  selected = false,
}: PackageCardProps) {
  const handleSelect = onSelect || onBuy;
  const isCustomAccent = Boolean(accent && !isDefaultOrDarkAccent(accent));
  const devices = pkg.shared_users && pkg.shared_users > 0 ? pkg.shared_users : 1;
  const isUnlimitedData = pkg.data_bytes == null || pkg.data_bytes <= 0;
  const dataLabel = isUnlimitedData ? "Unlimited Data" : formatBytes(pkg.data_bytes);
  const durationLabel = formatDuration(pkg.duration_sec);
  const speedLabel = pkg.rate_limit ? `${pkg.rate_limit}` : "High Speed";

  return (
    <div
      role="radio"
      aria-checked={selected}
      tabIndex={0}
      onClick={() => {
        if (!disabled && handleSelect) handleSelect(pkg);
      }}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          if (!disabled && handleSelect) handleSelect(pkg);
        }
      }}
      className={cn(
        "group relative flex flex-col justify-between rounded-none bg-card p-4 sm:p-5 text-left transition-all duration-150 cursor-pointer select-none",
        "hover:border-primary/50 hover:bg-card/90",
        selected
          ? "border-2 border-primary ring-2 ring-primary/20 bg-primary/[0.04] shadow-sm"
          : "border border-border/80 shadow-none",
        featured && !selected && "border-primary/40",
        disabled && "opacity-60 cursor-not-allowed",
      )}
      style={
        selected && isCustomAccent
          ? {
              borderColor: accent,
              borderWidth: 2,
              outline: `2px solid ${accent}`,
              outlineOffset: "0px",
              backgroundColor: `${accent}0d`,
            }
          : undefined
      }
    >
      {/* Eyebrow row: Best Value Badge + Selected indicator badge */}
      {(featured || selected) && (
        <div className="mb-2.5 flex items-center justify-between gap-2">
          {featured ? (
            <span
              className={cn(
                "inline-flex items-center gap-1.5 px-2.5 py-0.5 text-[10px] font-mono font-semibold uppercase tracking-wider rounded-none",
                !isCustomAccent
                  ? "bg-primary/10 text-primary border border-primary/30"
                  : undefined,
              )}
              style={
                isCustomAccent
                  ? {
                      backgroundColor: `${accent}1a`,
                      borderColor: `${accent}4d`,
                      color: accent,
                      borderWidth: 1,
                      borderStyle: "solid",
                    }
                  : undefined
              }
            >
              <BadgeCheck className="size-3" aria-hidden="true" />
              <span>Best Value</span>
            </span>
          ) : (
            <span />
          )}

          {selected && (
            <span
              className={cn(
                "inline-flex items-center gap-1 px-2 py-0.5 text-[10px] font-mono font-bold uppercase tracking-wider rounded-none shadow-xs",
                !isCustomAccent
                  ? "bg-primary text-primary-foreground border border-primary"
                  : undefined,
              )}
              style={
                isCustomAccent
                  ? { backgroundColor: accent, color: "#ffffff", borderColor: accent }
                  : undefined
              }
            >
              <Check className="size-3 stroke-[3]" aria-hidden="true" />
              <span>Selected</span>
            </span>
          )}
        </div>
      )}

      {/* Top Row: Plan Title & High-Contrast Price + Selection Radio Circle */}
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0 flex-1">
          <h3 className="text-base sm:text-lg font-bold font-sans tracking-tight text-foreground truncate">
            {pkg.name}
          </h3>
          <div className="mt-1 flex flex-wrap items-center gap-1.5 text-xs font-mono text-muted-foreground">
            <span className="inline-flex items-center gap-1">
              <Clock className="size-3 text-muted-foreground/80 shrink-0" aria-hidden="true" />
              <span>{durationLabel}</span>
            </span>
            <span className="text-muted-foreground/50">·</span>
            <span className="inline-flex items-center gap-1">
              <HardDrive className="size-3 text-muted-foreground/80 shrink-0" aria-hidden="true" />
              <span>{dataLabel}</span>
            </span>
          </div>
        </div>

        {/* Big High-Contrast Price Display & Selection Radio Circle */}
        <div className="shrink-0 flex items-center gap-2.5 text-right">
          <div className="text-xl sm:text-2xl font-bold font-mono tracking-tight text-foreground">
            {formatNaira(pkg.price_kobo)}
          </div>
          <div
            className={cn(
              "size-5 rounded-full border-2 flex items-center justify-center transition-all shrink-0",
              selected
                ? "border-primary bg-primary text-primary-foreground shadow-xs"
                : "border-muted-foreground/30 bg-transparent group-hover:border-primary/50",
            )}
            style={
              selected && isCustomAccent
                ? { backgroundColor: accent, borderColor: accent, color: "#ffffff" }
                : undefined
            }
            aria-hidden="true"
          >
            {selected && <Check className="size-3 stroke-[3]" />}
          </div>
        </div>
      </div>

      {/* Technical Specs Badges */}
      <div className="mt-3.5 flex flex-wrap items-center gap-1.5 pt-0.5">
        <span className="inline-flex items-center gap-1.5 rounded-none bg-muted/60 border border-border/70 px-2.5 py-1 text-[10px] font-mono font-medium uppercase tracking-wider text-muted-foreground">
          <Zap className="size-3 text-primary shrink-0" aria-hidden="true" />
          <span>{speedLabel}</span>
        </span>

        <span className="inline-flex items-center gap-1.5 rounded-none bg-muted/60 border border-border/70 px-2.5 py-1 text-[10px] font-mono font-medium uppercase tracking-wider text-muted-foreground">
          <Smartphone className="size-3 text-primary shrink-0" aria-hidden="true" />
          <span>{devices} {devices > 1 ? "Devices" : "Device"}</span>
        </span>

        {isUnlimitedData && (
          <span className="inline-flex items-center gap-1 rounded-none bg-muted/60 border border-border/70 px-2.5 py-1 text-[10px] font-mono font-medium uppercase tracking-wider text-muted-foreground">
            <span>No Data Cap</span>
          </span>
        )}
      </div>
    </div>
  );
}
