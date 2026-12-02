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

const STATUS_STAGES: { key: string; label: string }[] = [
  { key: "pending_paste", label: "Paste" },
  { key: "connected", label: "Connected" },
  { key: "configuring", label: "Configuring" },
  { key: "ready", label: "Ready" },
];

export function StageRail({
  stage,
  provisionStatus,
  online,
  detail,
  lastUpdate,
}: {
  stage?: string | null;
  /** Staged bootstrap rail (pending_paste → ready). When set, this wins over provision_stage. */
  provisionStatus?: string | null;
  /** Tunnel live flag — drives the Online node independently of the stage. */
  online?: boolean;
  detail?: string | null;
  lastUpdate?: string | null;
}) {
  if (provisionStatus) {
    const failed = provisionStatus === "failed";
    const rank: Record<string, number> = {
      pending_paste: 1,
      connected: 2,
      configuring: 3,
      ready: 4,
      failed: 3,
    };
    const current = rank[provisionStatus] ?? 1;
    const line =
      detail ||
      (failed
        ? "Configuration failed. Fix the cause in the form and apply again. The Connect command does not need to be pasted again while the tunnel is up."
        : provisionStatus === "pending_paste"
          ? "Paste the Connect command in New Terminal (Winbox MAC works on a wiped board). Factory LAN stays reachable when present. On no-defaults, rollback restores the empty config."
          : provisionStatus === "connected"
            ? "Tunnel is up. Review Configuration and apply when the ports look right."
            : provisionStatus === "configuring"
              ? "Applying the guest network, RADIUS, and hotspot in small verified steps."
              : "Router is ready.");
    return (
      <div className="rounded-none border border-border bg-card/40 p-4">
        <ol className="flex items-start" aria-label="Provisioning progress">
          {STATUS_STAGES.map((s, i) => {
            const done = !failed && current >= i + 1 && i + 1 < current;
            const isActive = (failed && i === 2) || (!failed && current === i + 1);
            const readyDone = !failed && provisionStatus === "ready" && i === 3;
            return (
              <li key={s.key} className={"flex items-start" + (i < STATUS_STAGES.length - 1 ? " flex-1" : "")}>
                <div className="flex flex-col items-center gap-1.5">
                  <span
                    className={cn(
                      "flex size-7 items-center justify-center rounded-none border text-[11px] font-bold",
                      readyDone || done
                        ? "border-emerald-500 bg-emerald-500 text-white"
                        : failed && isActive
                          ? "border-destructive bg-destructive/10 text-destructive"
                          : isActive
                            ? "animate-pulse border-primary bg-primary/10 text-primary"
                            : "border-border bg-muted text-muted-foreground",
                    )}
                  >
                    {readyDone || done ? <Check className="size-3.5" /> : isActive ? <Loader2 className="size-3.5 animate-spin" /> : i + 1}
                  </span>
                  <span className={cn("text-[10px] font-bold uppercase tracking-wider", done || isActive || readyDone ? "text-foreground" : "text-muted-foreground")}>
                    {s.label}
                  </span>
                </div>
                {i < STATUS_STAGES.length - 1 ? (
                  <span aria-hidden className={cn("mx-1 mt-3.5 h-0.5 flex-1", current > i + 1 && !failed ? "bg-emerald-500" : "bg-border")} />
                ) : null}
              </li>
            );
          })}
        </ol>
        <p aria-live="polite" className="mt-3 text-[11px] text-muted-foreground">
          {line}
          {lastUpdate ? <span className="ml-1 font-mono">· updated {new Date(lastUpdate).toLocaleTimeString()}</span> : null}
        </p>
      </div>
    );
  }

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
