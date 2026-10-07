"use client";

import Link from "next/link";
import { Check, ChevronLeft } from "lucide-react";
import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

// B3 shell (onboarding-ux-redesign §3): display-only stepper (click-back
// only — forward is gated by each step), save-and-exit, one primary action
// per step in the footer. Sera theme: sharp corners, tracked labels.

export type WizardStep = {
  id: string;
  label: string;
  hint: string;
};

export function WizardShell({
  siteName,
  routerName,
  steps,
  current,
  onStepClick,
  exitHref,
  children,
  footer,
  embedded = false,
}: {
  siteName: string;
  routerName?: string;
  steps: WizardStep[];
  current: string;
  onStepClick?: (id: string) => void;
  exitHref: string;
  children: ReactNode;
  footer?: ReactNode;
  /** Inside a dialog: no viewport height, no fixed footer, no exit link. */
  embedded?: boolean;
}) {
  const currentIndex = steps.findIndex((s) => s.id === current);
  const stepper = (
    <nav
      aria-label="Onboarding steps"
      className={cn("grid gap-2", embedded ? "mt-3" : "mt-5")}
      style={{ gridTemplateColumns: `repeat(${steps.length}, minmax(0, 1fr))` }}
    >
      {steps.map((s, i) => {
        const isActive = s.id === current;
        const isPassed = i < currentIndex;
        const clickable = isPassed && onStepClick != null;
        return (
          <button
            key={s.id}
            type="button"
            disabled={!clickable}
            onClick={() => {
              if (clickable && onStepClick) onStepClick(s.id);
            }}
            aria-current={isActive ? "step" : undefined}
            className={cn(
              "rounded-none border p-3 text-left transition-colors",
              isActive
                ? "border-primary bg-primary/5"
                : isPassed
                  ? "border-emerald-500/40 bg-emerald-500/5 hover:border-emerald-500/60"
                  : "border-border bg-card/40",
              clickable ? "cursor-pointer" : "cursor-default",
            )}
          >
            <span
              className={cn(
                "flex size-6 items-center justify-center rounded-none text-[11px] font-bold",
                isActive
                  ? "bg-primary text-primary-foreground"
                  : isPassed
                    ? "bg-emerald-500 text-white"
                    : "bg-muted text-muted-foreground",
              )}
            >
              {isPassed ? <Check className="size-3.5" /> : i + 1}
            </span>
            <p
              className={cn(
                "mt-2 text-xs font-bold uppercase tracking-wider",
                isActive ? "text-primary" : isPassed ? "text-foreground" : "text-muted-foreground",
              )}
            >
              {s.label}
            </p>
            <p className="mt-0.5 text-[11px] leading-snug text-muted-foreground">
              {s.hint}
            </p>
          </button>
        );
      })}
    </nav>
  );

  if (embedded) {
    return (
      <div>
        <p className="font-mono text-xs text-muted-foreground" aria-live="polite">
          Step {currentIndex + 1} of {steps.length}. You can close and resume anytime.
        </p>
        {stepper}
        <div className="mt-5">{children}</div>
      </div>
    );
  }

  return (
    <div className="min-h-[calc(100vh-3.5rem)] bg-background">
      <div className="mx-auto w-full max-w-5xl px-4 py-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <Link
            href={exitHref}
            className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-muted-foreground hover:text-foreground"
          >
            <ChevronLeft className="size-3.5" />
            Sites{siteName ? ` / ${siteName}` : ""}
            {routerName ? ` / ${routerName}` : ""}
          </Link>
          <span className="font-mono text-[11px] text-muted-foreground">
            Step {currentIndex + 1} of {steps.length} · you can leave and resume
            anytime
          </span>
        </div>

        {stepper}

        <div className="mt-6 pb-16">{children}</div>
      </div>

      {footer ? (
        <div className="fixed inset-x-0 bottom-0 border-t border-border bg-background/95 backdrop-blur">
          <div className="mx-auto flex w-full max-w-5xl items-center justify-between gap-3 px-4 py-3">
            {footer}
          </div>
        </div>
      ) : null}
    </div>
  );
}
