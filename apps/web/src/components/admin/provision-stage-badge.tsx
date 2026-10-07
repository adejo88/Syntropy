"use client";

import { Badge } from "@/components/ui/badge";
import type { ProvisionStage } from "@/lib/api";
import { stageLabel } from "@/lib/provisioning";
import { cn } from "@/lib/utils";

// EN-27: onboarding-progress badge, separate from the liveness
// RouterStatusBadge. Colors follow the EN-plan semantics: muted (not
// started) → blue (seed) → amber (enrolled) → emerald (hardened) → violet
// (managed) → destructive (failed). Stuck sites get the stalled treatment.
const STAGE_CLASSES: Record<ProvisionStage, string> = {
  "": "border-muted-foreground/40 text-muted-foreground",
  seeding: "border-sky-500/40 text-sky-500",
  enrolled: "border-amber-500/40 text-amber-600 dark:text-amber-400",
  hardened: "border-emerald-500/40 text-emerald-500",
  managed: "border-violet-500/40 text-violet-500",
  failed: "border-destructive/50 text-destructive",
};

export function ProvisionStageBadge({
  stage,
  stuck = false,
  className,
}: {
  stage?: ProvisionStage | string | null;
  stuck?: boolean;
  className?: string;
}) {
  const key = (stage ?? "") as ProvisionStage;
  const label = key === "failed" ? "Failed" : stageLabel(key);
  return (
    <Badge
      variant="outline"
      title={stuck ? "No recent telemetry — provisioning may be stalled" : undefined}
      className={cn(
        "text-[10px] uppercase",
        key === "" && !stuck && "hidden",
        STAGE_CLASSES[key],
        stuck && key !== "" && key !== "managed" && "border-amber-500/60 text-amber-600 dark:text-amber-400",
        className,
      )}
    >
      {stuck && key !== "" && key !== "managed" ? `${label} · stalled` : label}
    </Badge>
  );
}
