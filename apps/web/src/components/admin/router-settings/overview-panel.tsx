"use client";

import Link from "next/link";
import {
  Activity,
  Copy,
  Database,
  HardDrive,
  Radio,
  Thermometer,
  Timer,
} from "lucide-react";
import { toast } from "sonner";
import type { ApplyReportItem, Router, RouterStatus } from "@/lib/api";
import { stageLabel, stageViewState } from "@/lib/provisioning";
import { tunnelFresh } from "@/lib/router-actions";
import { ProvisionStageBadge } from "@/components/admin/provision-stage-badge";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { copyToClipboard } from "@/lib/clipboard";
import { cn } from "@/lib/utils";

function formatUptime(sec?: number | null): string {
  if (sec == null || sec <= 0) return "—";
  if (sec < 3600) return `${Math.floor(sec / 60)}m`;
  if (sec < 86400) return `${Math.floor(sec / 3600)}h`;
  return `${Math.floor(sec / 86400)}d`;
}

export function RouterOverviewPanel({
  router,
  status,
}: {
  router: Router;
  status: RouterStatus | null;
}) {
  const online = Boolean(status?.online);
  const ip = (status?.wg_allowed_ip || router.wg_allowed_ip || "—").replace(
    "/32",
    "",
  );
  const anti = Boolean(router.anti_sharing);
  // UI-12: cached device state always shows its age; the stage badge shows
  // onboarding progress; firmware line makes RouterOS staleness visible.
  // eslint-disable-next-line react-hooks/purity -- display-only data age
  const now = Date.now();
  const { stuck } = stageViewState(status ?? undefined, now);
  const freshHandshake = tunnelFresh(status?.last_handshake_at, now);
  const handshakeAge = status?.last_handshake_at
    ? Math.max(0, Math.round((now - Date.parse(status.last_handshake_at)) / 1000))
    : null;
  const handshakeLabel =
    handshakeAge == null
      ? "never"
      : handshakeAge < 60
        ? `${handshakeAge}s ago`
        : handshakeAge < 3600
          ? `${Math.floor(handshakeAge / 60)}m ago`
          : `${Math.floor(handshakeAge / 3600)}h ago`;
  const firmware =
    [status?.os_version, status?.firmware].filter(Boolean).join(" · ") || null;

  const stats: { label: string; value: string; icon: typeof Radio }[] = [
    {
      label: "CPU",
      value:
        online && status?.cpu_load_pct != null
          ? `${Math.round(status.cpu_load_pct)}%`
          : "—",
      icon: Activity,
    },
    {
      label: "RAM",
      value:
        online && status?.memory_used_pct != null
          ? `${Math.round(status.memory_used_pct)}%`
          : "—",
      icon: HardDrive,
    },
    {
      label: "Disk",
      value:
        online && status?.disk_used_pct != null
          ? `${Math.round(status.disk_used_pct)}%`
          : "—",
      icon: Database,
    },
    {
      label: "Temp",
      value:
        online && status?.temperature_c != null
          ? `${status.temperature_c.toFixed(0)}°`
          : "—",
      icon: Thermometer,
    },
    {
      label: "Uptime",
      value: online ? formatUptime(status?.uptime_sec) : "—",
      icon: Timer,
    },
  ];

  const report: ApplyReportItem[] = router.last_apply_report ?? [];

  return (
    <div className="grid gap-4 lg:grid-cols-3">
      <Card size="sm" className="lg:col-span-2">
        <CardHeader>
          <div className="flex flex-wrap items-start justify-between gap-2">
            <div>
              <CardTitle className="normal-case tracking-tight text-base">
                {router.name}
              </CardTitle>
              <CardDescription className="font-mono text-[11px]">
                {router.nas_identifier} · {ip}
              </CardDescription>
            </div>
            <div className="flex flex-wrap gap-1.5">
              <Badge
                variant="outline"
                className={cn(
                  "font-mono text-[10px] uppercase",
                  router.status === "disabled"
                    ? "text-muted-foreground"
                    : online
                      ? "border-emerald-500/40 text-emerald-600 dark:text-emerald-400"
                      : "text-muted-foreground",
                )}
              >
                {router.status === "disabled"
                  ? "Disabled"
                  : online
                    ? "Online"
                    : "Down"}
              </Badge>
              <ProvisionStageBadge stage={status?.provision_stage} stuck={stuck} />
              <Badge
                variant="outline"
                className={cn(
                  "font-mono text-[10px] uppercase",
                  status?.stale
                    ? "border-amber-500/50 text-amber-600 dark:text-amber-400"
                    : "border-emerald-500/40 text-emerald-600 dark:text-emerald-400",
                )}
                title={
                  status?.telemetry_at
                    ? `Last telemetry ${new Date(status.telemetry_at).toLocaleString()}`
                    : "No telemetry received yet"
                }
              >
                {status?.stale ? "Stale data" : status?.live ? "Live data" : "Data age unknown"}
              </Badge>
              <Badge
                variant="outline"
                className={cn(
                  "font-mono text-[10px] uppercase",
                  anti
                    ? "border-emerald-500/40 text-emerald-600 dark:text-emerald-400"
                    : "text-amber-600 dark:text-amber-400",
                )}
              >
                {anti ? "Anti-sharing on" : "Anti-sharing off"}
              </Badge>
            </div>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-5">
            {stats.map((s) => (
              <div
                key={s.label}
                className="rounded-none border border-border/70 bg-muted/30 px-3 py-2"
              >
                <div className="flex items-center gap-1 text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">
                  <s.icon className="size-3" />
                  {s.label}
                </div>
                <p className="mt-0.5 font-mono text-sm font-semibold tabular-nums">
                  {s.value}
                </p>
              </div>
            ))}
          </div>
          <dl className="grid gap-2 text-sm sm:grid-cols-2">
            <div className="flex justify-between gap-2 border-b border-border/50 py-2">
              <dt className="text-muted-foreground">Portal</dt>
              <dd>
                <Link
                  href={`/p/${router.portal_slug}`}
                  className="font-mono text-xs text-primary hover:underline"
                >
                  /p/{router.portal_slug}
                </Link>
              </dd>
            </div>
            <div className="flex justify-between gap-2 border-b border-border/50 py-2">
              <dt className="text-muted-foreground">Enforcement</dt>
              <dd className="font-mono text-xs uppercase">
                {router.enforcement_mode}
              </dd>
            </div>
            <div className="flex justify-between gap-2 border-b border-border/50 py-2">
              <dt className="text-muted-foreground">Hotspot DNS</dt>
              <dd className="font-mono text-xs">
                {router.hotspot_dns_name || "—"}
              </dd>
            </div>
            <div className="flex items-center justify-between gap-2 border-b border-border/50 py-2">
              <dt className="text-muted-foreground">Last handshake</dt>
              <dd className="flex items-center gap-1.5">
                <span
                  className={cn(
                    "size-1.5 rounded-full",
                    freshHandshake ? "bg-emerald-500" : "bg-amber-500",
                  )}
                />
                <span className="font-mono text-xs">{handshakeLabel}</span>
              </dd>
            </div>
            {firmware ? (
              <div className="flex items-center justify-between gap-2 border-b border-border/50 py-2">
                <dt className="text-muted-foreground">RouterOS / firmware</dt>
                <dd className="font-mono text-xs">
                  {firmware}
                  {status?.board_name ? (
                    <span className="text-muted-foreground"> · {status.board_name}</span>
                  ) : null}
                </dd>
              </div>
            ) : null}
            <div className="flex items-center justify-between gap-2 border-b border-border/50 py-2">
              <dt className="text-muted-foreground">Provisioning</dt>
              <dd className="font-mono text-xs">
                {stageLabel(status?.provision_stage)}
                {status?.stage_detail ? (
                  <span className="text-destructive"> · {status.stage_detail}</span>
                ) : null}
              </dd>
            </div>
            <div className="flex items-center justify-between gap-2 border-b border-border/50 py-2">
              <dt className="text-muted-foreground">Tunnel IP</dt>
              <dd className="flex items-center gap-1">
                <span className="font-mono text-xs">{ip}</span>
                {ip !== "—" ? (
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-xs"
                    onClick={() => {
                      void copyToClipboard(ip).then((ok) => {
                        if (ok) toast.success("Copied");
                      });
                    }}
                  >
                    <Copy className="size-3" />
                  </Button>
                ) : null}
              </dd>
            </div>
          </dl>
        </CardContent>
      </Card>

      <Card size="sm">
        <CardHeader>
          <CardTitle className="normal-case tracking-tight text-base">
            Last apply
          </CardTitle>
          <CardDescription>
            What the router received the last time network config was pushed.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {report.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              No network config has been applied yet. Use the Network tab.
            </p>
          ) : (
            <ul className="space-y-1.5">
              {report.map((item) => (
                <li
                  key={item.code}
                  className="flex items-start gap-2 text-xs"
                >
                  <span
                    className={cn(
                      "mt-1 size-1.5 shrink-0 rounded-full",
                      item.ok ? "bg-emerald-500" : "bg-destructive",
                    )}
                  />
                  <span className={item.ok ? "" : "text-destructive"}>
                    {item.message}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
