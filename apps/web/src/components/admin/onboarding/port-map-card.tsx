"use client";

import { Network } from "lucide-react";
import { Badge } from "@/components/ui/badge";

// B3 Step 2, card ② (UI-04/EN-04): resolved physical port truth from
// BootstrapResult.port_map — the exact values the script footer prints.
// Never static text; never a diagram (screen readers get the same facts).

export function PortMapCard({
  wan,
  oob,
  hotspot,
}: {
  wan: string;
  oob?: string;
  hotspot?: string[];
}) {
  return (
    <div className="rounded-none border border-border bg-card/40 p-4">
      <p className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-foreground">
        <Network className="size-3.5 text-primary" />
        2 · Wire the ports
      </p>
      <ul className="mt-3 space-y-2 text-[11px] text-muted-foreground">
        <li className="flex items-center gap-2">
          <Badge variant="outline" className="w-16 justify-center rounded-none font-mono text-[10px]">
            {wan}
          </Badge>
          <span>
            <span className="font-semibold text-foreground">WAN uplink</span> — internet in
          </span>
        </li>
        {oob ? (
          <li className="flex items-center gap-2">
            <Badge variant="outline" className="w-16 justify-center rounded-none border-amber-500/50 font-mono text-[10px] text-amber-600 dark:text-amber-400">
              {oob}
            </Badge>
            <span>
              <span className="font-semibold text-foreground">Management</span> — laptop only ·
              192.168.88.1. Never plug customers or APs here.
            </span>
          </li>
        ) : null}
        {hotspot && hotspot.length > 0 ? (
          <li className="flex items-start gap-2">
            <Badge variant="outline" className="w-16 shrink-0 justify-center rounded-none font-mono text-[10px]">
              {hotspot.join(" ")}
            </Badge>
            <span>
              <span className="font-semibold text-foreground">AP / customer uplinks</span> — APs in
              bridge mode, AP-side DHCP off, captive portal off (this router runs the portal).
            </span>
          </li>
        ) : (
          <li>
            No hotspot bridge ports configured — attach AP uplinks after import (command in the
            script footer).
          </li>
        )}
      </ul>
    </div>
  );
}
