"use client";

import { Check } from "lucide-react";
import { useRouter as useNavRouter } from "next/navigation";
import type { Router, RouterStatus } from "@/lib/api";
import { isHardened, stageLabel, stageViewState } from "@/lib/provisioning";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";

// Final readiness summary after Stage 2 Configuration. Network services are
// applied by the Configuration wizard, not here.

export function FinishStepBody({
  router,
  status,
  token: _token,
  onRouterUpdated: _onRouterUpdated,
}: {
  router: Router;
  status: RouterStatus | null;
  token: string;
  onRouterUpdated: (r: Router) => void;
}) {
  const nav = useNavRouter();
  const online = Boolean(status?.online);
  // eslint-disable-next-line react-hooks/purity -- display-only data age
  const { stuck } = stageViewState(status ?? undefined, Date.now());
  const applied = Boolean(router.setup_completed_at);

  return (
    <div className="space-y-4">
      <div className="rounded-none border border-border bg-card/40 p-4">
        <p className="text-xs font-bold uppercase tracking-wider text-foreground">Readiness</p>
        <ul className="mt-3 space-y-2 text-xs">
          <ReadyItem done label="Router registered" />
          <ReadyItem done label="Seed script generated (single-use token issued)" />
          <ReadyItem done={online} label="Tunnel online" hint={online ? undefined : "waiting for handshake"} />
          <ReadyItem
            done={stuck ? false : isHardened(status?.provision_stage)}
            label="Hardened"
            hint="automatic once the tunnel is online"
          />
          <ReadyItem done={applied} label="Network services applied" hint="apply in the Configure step" />
        </ul>
        <div className="mt-3 flex flex-wrap items-center gap-2 text-[11px] text-muted-foreground">
          <Badge variant="outline" className="rounded-none font-mono text-[10px]">
            {stageLabel(status?.provision_stage)}
          </Badge>
          <span className="font-mono">{router.nas_identifier}</span>
          <span>· FreeRADIUS shortname — copy for RADIUS clients</span>
        </div>
      </div>

      {applied ? (
        <div className="rounded-none border border-emerald-500/40 bg-emerald-500/5 p-4">
          <p className="flex items-center gap-2 text-sm font-semibold text-emerald-600 dark:text-emerald-400">
            <Check className="size-4" />
            {router.name} is live.
          </p>
          <p className="mt-1 text-xs text-muted-foreground">
            Next: create a package, then sell the first voucher at the venue.
          </p>
          <div className="mt-3 flex gap-2">
            <Button type="button" size="sm" onClick={() => nav.push("/admin/packages")}>
              Go to packages
            </Button>
            <Button type="button" size="sm" variant="outline" onClick={() => nav.push("/admin/sites")}>
              Back to sites
            </Button>
          </div>
        </div>
      ) : (
        <div className="rounded-none border border-border bg-card/30 p-4">
          <p className="text-xs text-muted-foreground">
            Go back to the Configure step to preview and apply interfaces, hotspot services, and the captive portal.
          </p>
        </div>
      )}
    </div>
  );
}

function ReadyItem({
  done,
  label,
  hint,
}: {
  done: boolean;
  label: string;
  hint?: string;
}) {
  return (
    <li className="flex items-center gap-2">
      <span
        className={`flex size-4 items-center justify-center rounded-none text-[10px] font-bold ${
          done
            ? "bg-emerald-500 text-white"
            : "border border-border bg-muted text-muted-foreground"
        }`}
      >
        {done ? <Check className="size-3" /> : ""}
      </span>
      <span className={done ? "text-foreground" : "text-muted-foreground"}>
        {label}
        {hint && !done ? <span className="text-muted-foreground/70"> — {hint}</span> : null}
      </span>
    </li>
  );
}
