"use client";

import type { ComponentType } from "react";
import { CreditCard, Ticket } from "lucide-react";
import { cn } from "@/lib/utils";

export function PortalTabStrip({
  tab,
  onChange,
  accent,
  showPlans,
}: {
  tab: "plans" | "voucher";
  onChange: (t: "plans" | "voucher") => void;
  accent: string;
  showPlans: boolean;
}) {
  if (!showPlans) {
    return (
      <div className="flex h-11 items-center justify-center gap-2 rounded-none border border-slate-200 bg-white text-sm font-semibold text-slate-800">
        <Ticket className="size-4" style={{ color: accent }} />
        Redeem voucher
      </div>
    );
  }
  return (
    <div
      className="grid grid-cols-2 gap-1 rounded-none bg-slate-200/80 p-1"
      role="tablist"
    >
      <PortalTabButton
        active={tab === "plans"}
        onClick={() => onChange("plans")}
        accent={accent}
        icon={CreditCard}
        label="Buy plan"
      />
      <PortalTabButton
        active={tab === "voucher"}
        onClick={() => onChange("voucher")}
        accent={accent}
        icon={Ticket}
        label="Voucher"
      />
    </div>
  );
}

export function PortalTabButton({
  active,
  onClick,
  accent,
  icon: Icon,
  label,
}: {
  active: boolean;
  onClick: () => void;
  accent: string;
  icon: ComponentType<{ className?: string }>;
  label: string;
}) {
  return (
    <button
      type="button"
      role="tab"
      aria-selected={active}
      onClick={onClick}
      className={cn(
        "flex min-h-11 items-center justify-center gap-2 rounded-none px-3 text-sm font-semibold transition-colors duration-150",
        active
          ? "bg-white text-slate-900 shadow-sm"
          : "text-slate-500 hover:text-slate-800",
      )}
      style={active ? { color: accent } : undefined}
    >
      <Icon className="size-4 shrink-0" />
      <span>{label}</span>
    </button>
  );
}
