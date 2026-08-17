"use client";

import { Loader2 } from "lucide-react";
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
  if (/\b(daily|day)\b/.test(n)) {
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
  accent = "#0f766e",
  onBuy,
  disabled,
  payLabel,
}: PackageCardProps) {
  const devices = pkg.shared_users && pkg.shared_users > 0 ? pkg.shared_users : 1;
  const dataLabel =
    pkg.data_bytes == null || pkg.data_bytes <= 0
      ? "Unlimited"
      : formatBytes(pkg.data_bytes);
  const specs = [
    formatDuration(pkg.duration_sec),
    dataLabel,
    pkg.rate_limit || "Best effort",
    devices > 1 ? `${devices} devices` : null,
  ]
    .filter(Boolean)
    .join(" · ");

  return (
    <button
      type="button"
      disabled={buying || disabled}
      onClick={() => onBuy(pkg)}
      className={cn(
        "relative flex min-h-14 w-full items-center gap-3 rounded-xl border bg-white px-3 py-2.5 text-left transition",
        "active:scale-[0.99] disabled:opacity-60",
        featured ? "border-2" : "border-zinc-200",
      )}
      style={featured ? { borderColor: accent } : undefined}
    >
      {featured && (
        <span
          className="absolute -top-2 left-3 rounded-full px-1.5 py-px text-[9px] font-bold uppercase tracking-wide text-white"
          style={{ backgroundColor: accent }}
        >
          Popular
        </span>
      )}
      <div className="min-w-0 flex-1">
        <h3 className="truncate text-sm font-bold text-zinc-900">{pkg.name}</h3>
        <p className="mt-0.5 truncate text-[11px] text-zinc-500">{specs}</p>
      </div>
      <div className="shrink-0 text-right">
        <p
          className="text-sm font-extrabold tabular-nums leading-none"
          style={{ color: accent }}
        >
          {formatNaira(pkg.price_kobo)}
        </p>
        <span
          className="mt-1 inline-flex h-7 min-w-[3.25rem] items-center justify-center rounded-lg px-2 text-[11px] font-bold text-white"
          style={{ backgroundColor: accent }}
        >
          {buying ? (
            <Loader2 className="size-3.5 animate-spin" aria-hidden />
          ) : (
            payLabel || "Pay"
          )}
        </span>
      </div>
    </button>
  );
}
