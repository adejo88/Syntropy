"use client";

import type { ComponentType } from "react";
import { CreditCard, Ticket } from "lucide-react";
import { cn } from "@/lib/utils";

export function PortalTabStrip({
  tab,
  onChange,
  accent = "#18181b",
  showPlans,
}: {
  tab: "plans" | "voucher";
  onChange: (t: "plans" | "voucher") => void;
  accent?: string;
  showPlans: boolean;
}) {
  if (!showPlans) {
    return (
      <div className="flex h-11 items-center justify-center gap-2 rounded-none border border-border bg-card text-xs font-bold uppercase tracking-widest text-foreground shadow-2xs">
        <Ticket className="size-3.5" />
        <span>Voucher Access</span>
      </div>
    );
  }
  return (
    <div
      className="grid grid-cols-2 gap-1 rounded-none border border-border bg-muted/60 p-1"
      role="tablist"
      aria-label="Wi-Fi Access Options"
    >
      <PortalTabButton
        active={tab === "voucher"}
        onClick={() => onChange("voucher")}
        accent={accent}
        icon={Ticket}
        label="Voucher"
      />
      <PortalTabButton
        active={tab === "plans"}
        onClick={() => onChange("plans")}
        accent={accent}
        icon={CreditCard}
        label="Buy Plan"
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
  accent?: string;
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
        "flex h-10 items-center justify-center gap-2 rounded-none border px-3 text-xs font-bold uppercase tracking-widest transition-all select-none",
        active
          ? "border-border bg-card text-foreground shadow-xs font-bold"
          : "border-transparent text-muted-foreground hover:text-foreground hover:bg-muted/40",
      )}
    >
      <Icon className="size-3.5 shrink-0" />
      <span>{label}</span>
    </button>
  );
}

