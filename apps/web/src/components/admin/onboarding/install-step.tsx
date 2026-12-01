"use client";

import { ChevronRight } from "lucide-react";
import type { EnrollIssue, Router, RouterBootstrap, RouterStatus } from "@/lib/api";
import { diagnoseInstall } from "@/lib/install-diagnostics";
import { StageRail } from "@/components/admin/onboarding/stage-rail";
import { InstallKitCard } from "@/components/admin/onboarding/install-kit-card";
import { PortMapCard } from "@/components/admin/onboarding/port-map-card";
import { TokenCountdown } from "@/components/admin/onboarding/token-countdown";
import { RecoveryCard } from "@/components/admin/onboarding/recovery";
import { Button } from "@/components/ui/button";

// B3 Step 2 body, shared by the new-router wizard and the resume route.

export function InstallStepBody({
  router,
  boot,
  status,
  mode,
  portalSlug,
  superseded,
  nowMs,
  busy,
  onGenerate,
  onDownload,
  setKeyedDoor,
  keyedDoor,
}: {
  router: Router;
  boot: RouterBootstrap | null;
  status: RouterStatus | null;
  mode: "seed" | "full";
  portalSlug: string;
  superseded: boolean;
  nowMs: number;
  busy: boolean;
  onGenerate: (opts?: { rotate?: boolean; keyed?: boolean }) => void;
  onDownload: () => void;
  keyedDoor: boolean;
  setKeyedDoor: (v: boolean) => void;
}) {
  const online = Boolean(status?.online);
  const diagnosis = diagnoseInstall({
    stage: status?.provision_stage,
    stageDetail: status?.stage_detail,
    online,
    tokenExpiresAt: (boot?.enrollment as EnrollIssue | undefined)?.expires_at ?? null,
    telemetryAt: status?.telemetry_at,
    now: nowMs,
  });
  const enrollRemaining = boot?.enrollment
    ? Math.max(0, Date.parse(boot.enrollment.expires_at) - nowMs)
    : 0;

  return (
    <div className="space-y-4">
      <StageRail
        stage={status?.provision_stage}
        provisionStatus={status?.provision_status}
        online={online}
        detail={status?.stage_detail}
        lastUpdate={status?.stage_updated_at ?? status?.telemetry_at}
      />
      <RecoveryCard
        diagnosis={diagnosis}
        busy={busy}
        onReissue={() => onGenerate({ rotate: true })}
      />
      {superseded ? (
        <div className="rounded-none border border-destructive/50 bg-destructive/5 p-4 text-xs">
          <p className="font-bold uppercase tracking-wider text-destructive">
            This file was superseded — do not import it
          </p>
          <p className="mt-1 text-muted-foreground">
            A newer bootstrap artifact exists for this router. Regenerate before installing.
          </p>
        </div>
      ) : null}
      {boot?.enrollment && !online ? (
        <TokenCountdown
          expiresAt={boot.enrollment.expires_at}
          now={nowMs}
          busy={busy}
          onReissue={() => onGenerate({ rotate: true })}
        />
      ) : null}
      {enrollRemaining > 0 && online ? (
        <p className="text-[11px] text-muted-foreground">
          Enrolled — the seed token is spent. Telemetry and hardening arrive over the tunnel.
        </p>
      ) : null}
      <div className="grid gap-4 lg:grid-cols-2">
        <InstallKitCard
          command={boot?.zero_touch?.command}
          rsc={boot?.rsc}
          portalSlug={portalSlug}
          mode={mode}
          onDownload={onDownload}
        />
        {boot?.port_map ? (
          <PortMapCard
            wan={boot.port_map.wan}
            oob={boot.port_map.oob}
            hotspot={boot.port_map.hotspot}
          />
        ) : (
          <div className="rounded-none border border-border bg-card/40 p-4 text-xs text-muted-foreground">
            Port map appears with the generated script.
          </div>
        )}
      </div>

      <div className="rounded-none border border-border bg-card/30 p-4">
        <button
          type="button"
          onClick={() => setKeyedDoor(!keyedDoor)}
          className="flex w-full items-center justify-between text-xs font-bold uppercase tracking-wider text-muted-foreground hover:text-foreground"
        >
          Advanced: keyed bootstrap (offline installs)
          <ChevronRight className={`size-3.5 transition-transform ${keyedDoor ? "rotate-90" : ""}`} />
        </button>
        {keyedDoor ? (
          <div className="mt-3 space-y-2 text-[11px] text-muted-foreground">
            <p>
              Legacy mode — embeds the WireGuard key, RADIUS secret and router password in the file.
              Only for sites with no internet at install time.{" "}
              <span className="font-semibold text-foreground">Treat the file as a password.</span>
            </p>
            <Button
              type="button"
              variant="outline"
              size="xs"
              disabled={busy}
              onClick={() => onGenerate({ keyed: true })}
            >
              Switch to keyed bootstrap
            </Button>
            {mode === "full" ? (
              <p className="text-amber-600 dark:text-amber-400">
                Keyed script generated — the token countdown does not apply to this file.
              </p>
            ) : null}
          </div>
        ) : null}
      </div>
    </div>
  );
}
