"use client";

import { Check, Loader2 } from "lucide-react";
import { cn } from "@/lib/utils";

// B3 Step 2 heartbeat (onboarding-ux-redesign §3, Install): the five-stage
// live rail. Advance-only backend (stage_rank) means a stale poll can never
// move it backwards. aria-live polite: transitions announce.

const STAGES: { key: string; label: string }[] = [
  { key: "seeding", label: "Seeded" },
  { key: "enrolled", label: "Enrolled" },
  { key: "online", label: "Online" },
  { key: "hardened", label: "Hardened" },
  { key: "managed", label: "Managed" },
];

export function StageRail({
  stage,
  online,
  detail,
  lastUpdate,
}: {
  stage?: string | null;
  /** Tunnel live flag — drives the Online node independently of the stage. */
  online?: boolean;
  detail?: string | null;
  lastUpdate?: string | null;
}) {
  const rank: Record<string, number> = {
    "": 0,
    seeding: 1,
    enrolled: 2,
    hardened: 3,
    managed: 4,
  };
  const current = rank[stage ?? ""] ?? 0;
  // Online node lights when the tunnel is up even if the stage label lags.
  const reached = (i: number) => {
    if (i === 2) return current >= 2 || Boolean(online);
    return current >= i + 1;
  };
  const activeIdx = online && current < 2 ? 2 : Math.min(current, 4);
  const line =
    detail
      ? detail
      : current === 0
        ? "Waiting for the seed script to run on the router…"
        : online
          ? "Tunnel is up — hardening and telemetry arrive automatically."
          : "Waiting for the router to check in…";

  return (
    <div className="rounded-none border border-border bg-card/40 p-4">
      <ol className="flex items-start" aria-label="Provisioning progress">
        {STAGES.map((s, i) => {
          const done = reached(i) && i !== activeIdx;
          const isActive = i === activeIdx || (i === 2 && online && current < 3);
          return (
            <li key={s.key} className={cn("flex items-start", i < STAGES.length - 1 && "flex-1")}>
              <div className="flex flex-col items-center gap-1.5">
                <span
                  className={cn(
                    "flex size-7 items-center justify-center rounded-none border text-[11px] font-bold",
                    done
                      ? "border-emerald-500 bg-emerald-500 text-white"
                      : isActive
                        ? "animate-pulse border-primary bg-primary/10 text-primary"
                        : "border-border bg-muted text-muted-foreground",
                  )}
                >
                  {done ? <Check className="size-3.5" /> : isActive ? <Loader2 className="size-3.5 animate-spin" /> : i + 1}
                </span>
                <span
                  className={cn(
                    "text-[10px] font-bold uppercase tracking-wider",
                    done || isActive ? "text-foreground" : "text-muted-foreground",
                  )}
                >
                  {s.label}
                </span>
              </div>
              {i < STAGES.length - 1 ? (
                <span
                  aria-hidden
                  className={cn(
                    "mx-1 mt-3.5 h-0.5 flex-1",
                    reached(i + 1) || (i + 1 === 2 && online) ? "bg-emerald-500" : "bg-border",
                  )}
                />
              ) : null}
            </li>
          );
        })}
      </ol>
      <p aria-live="polite" className="mt-3 text-[11px] text-muted-foreground">
        {line}
        {lastUpdate ? (
          <span className="ml-1 font-mono">
            · updated {new Date(lastUpdate).toLocaleTimeString()}
          </span>
        ) : null}
      </p>
    </div>
  );
}
