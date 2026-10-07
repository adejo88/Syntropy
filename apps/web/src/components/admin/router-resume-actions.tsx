"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { LifeBuoy, Wrench } from "lucide-react";
import type { Router, RouterStatus } from "@/lib/api";
import { isStuck } from "@/lib/provisioning";
import { RecoveryDrawer } from "@/components/admin/onboarding/recovery";
import { Button } from "@/components/ui/button";

// B4 readiness-strip actions: Resume setup opens the setup dialog when the
// parent provides onResume, otherwise the setup route. Recovery opens the
// B5 drawer when the router is pre-managed and stalled.

export function RouterResumeActions({
  token,
  router: r,
  status,
  onResume,
}: {
  token: string;
  router: Router;
  status: RouterStatus | null;
  /** Opens setup in a dialog on the current page. Falls back to the setup route. */
  onResume?: (opener: HTMLElement) => void;
}) {
  // eslint-disable-next-line react-hooks/purity -- display-only staleness
  const now = Date.now();
  const stage = status?.provision_stage ?? "";
  const stuck = isStuck(status?.telemetry_at, now) && stage !== "managed";
  const needsRecovery = (stuck || stage === "failed") && r.status !== "disabled";
  const nav = useRouter();
  const [drawer, setDrawer] = useState(false);

  return (
    <div className="flex items-center gap-1.5">
      {onResume ? (
        <button
          type="button"
          onClick={(event) => onResume(event.currentTarget)}
          className="inline-flex h-7 items-center gap-1 rounded-none border border-border bg-background px-2.5 text-[11px] font-semibold hover:border-primary hover:text-primary"
        >
          <Wrench className="size-3" />
          {stage === "managed" || stage === "hardened" ? "Setup" : "Resume setup"}
        </button>
      ) : (
        <Link
          href={`/admin/routers/${r.id}/setup`}
          className="inline-flex h-7 items-center gap-1 rounded-none border border-border bg-background px-2.5 text-[11px] font-semibold hover:border-primary hover:text-primary"
        >
          <Wrench className="size-3" />
          {stage === "managed" || stage === "hardened" ? "Setup" : "Resume setup"}
        </Link>
      )}
      {needsRecovery ? (
        <Button
          type="button"
          variant="outline"
          size="xs"
          className="gap-1 border-amber-500/50 text-amber-600 dark:text-amber-400"
          onClick={() => setDrawer(true)}
        >
          <LifeBuoy className="size-3" />
          Recovery
        </Button>
      ) : null}
      <RecoveryDrawer
        open={drawer}
        onOpenChange={setDrawer}
        token={token}
        routerId={r.id}
        routerName={r.name}
        stage={stage}
        stageDetail={status?.stage_detail}
        onReissue={() => {
          setDrawer(false);
          if (onResume) {
            const opener = document.activeElement instanceof HTMLElement ? document.activeElement : document.body;
            onResume(opener);
            return;
          }
          nav.push(`/admin/routers/${r.id}/setup`);
        }}
      />
    </div>
  );
}
