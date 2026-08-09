"use client";

import type { ComponentType } from "react";
import {
  Clock,
  Database,
  Gauge,
  Loader2,
  Smartphone,
  Sparkles,
  Zap,
} from "lucide-react";
import {
  formatBytes,
  formatDuration,
  formatNaira,
  type PortalPackage,
} from "@/lib/api";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

type PackageCardProps = {
  pkg: PortalPackage;
  buying: boolean;
  featured?: boolean;
  accent?: string;
  onBuy: (pkg: PortalPackage) => void;
  disabled?: boolean;
};

export function PackageCard({
  pkg,
  buying,
  featured,
  accent = "#0f766e",
  onBuy,
  disabled,
}: PackageCardProps) {
  const devices = pkg.shared_users && pkg.shared_users > 0 ? pkg.shared_users : 1;
  const dataLabel =
    pkg.data_bytes == null || pkg.data_bytes <= 0
      ? "Unlimited data"
      : formatBytes(pkg.data_bytes);

  return (
    <article
      className={cn(
        "relative flex flex-col rounded-xl border bg-white p-4 shadow-sm transition",
        "active:scale-[0.995]",
        featured
          ? "border-2 shadow-md"
          : "border-zinc-200",
      )}
      style={
        featured
          ? { borderColor: accent, boxShadow: `0 8px 24px ${accent}22` }
          : undefined
      }
    >
      {featured && (
        <span
          className="absolute -top-2.5 right-3 inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide text-white"
          style={{ backgroundColor: accent }}
        >
          <Sparkles className="size-3" aria-hidden />
          Popular
        </span>
      )}

      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h3 className="text-base font-bold tracking-tight text-zinc-900">
            {pkg.name}
          </h3>
          <p className="mt-0.5 text-xs font-medium text-zinc-500">
            {pkg.service_type === "pppoe" ? "Broadband" : "Hotspot Wi‑Fi"}
            {devices > 1 ? ` · ${devices} devices` : ""}
          </p>
        </div>
        <p
          className="shrink-0 text-xl font-extrabold tabular-nums tracking-tight"
          style={{ color: accent }}
        >
          {formatNaira(pkg.price_kobo)}
        </p>
      </div>

      <dl className="mt-3 grid grid-cols-2 gap-2">
        <Spec
          icon={Clock}
          label="Duration"
          value={formatDuration(pkg.duration_sec)}
        />
        <Spec
          icon={Gauge}
          label="Speed"
          value={pkg.rate_limit || "Best effort"}
        />
        <Spec icon={Database} label="Data" value={dataLabel} />
        <Spec
          icon={Smartphone}
          label="Devices"
          value={devices === 1 ? "1 device" : `${devices} devices`}
        />
      </dl>

      <Button
        type="button"
        size="lg"
        className="mt-4 h-12 w-full rounded-lg text-base font-semibold text-white shadow-none"
        style={{ backgroundColor: accent }}
        disabled={buying || disabled}
        onClick={() => onBuy(pkg)}
      >
        {buying ? (
          <>
            <Loader2 className="size-4 animate-spin" aria-hidden />
            Processing…
          </>
        ) : (
          <>
            <Zap className="size-4" aria-hidden />
            Buy &amp; connect
          </>
        )}
      </Button>
    </article>
  );
}

function Spec({
  icon: Icon,
  label,
  value,
}: {
  icon: ComponentType<{ className?: string }>;
  label: string;
  value: string;
}) {
  return (
    <div className="rounded-lg bg-zinc-50 px-2.5 py-2">
      <dt className="flex items-center gap-1 text-[10px] font-semibold uppercase tracking-wide text-zinc-500">
        <Icon className="size-3" aria-hidden />
        {label}
      </dt>
      <dd className="mt-0.5 truncate text-sm font-semibold text-zinc-900">
        {value}
      </dd>
    </div>
  );
}
