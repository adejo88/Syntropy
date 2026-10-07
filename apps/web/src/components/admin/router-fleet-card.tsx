"use client";

import { useState, type ComponentType, type ReactNode } from "react";
import Link from "next/link";
import {
  Copy,
  Database,
  HardDrive,
  Radio,
  ShieldBan,
  Thermometer,
  Timer,
  Wifi,
  Activity,
} from "lucide-react";
import { toast } from "sonner";
import type { Router, RouterStatus } from "@/lib/api";
import { stageViewState } from "@/lib/provisioning";
import { ProvisionStageBadge } from "@/components/admin/provision-stage-badge";
import { authFetch } from "@/lib/api";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { cn } from "@/lib/utils";
import { copyToClipboard } from "@/lib/clipboard";

export type FleetRouterRow = {
  router: Router;
  status: RouterStatus | null;
};

function formatUptime(sec?: number | null): string {
  if (sec == null || sec <= 0) return "—";
  if (sec < 3600) return `${Math.floor(sec / 60)}m`;
  if (sec < 86400) return `${Math.floor(sec / 3600)}h`;
  return `${Math.floor(sec / 86400)}d`;
}

function formatHandshake(iso?: string | null, online?: boolean): string {
  if (!online) return "Disconnected";
  if (!iso) return "Connected";
  const t = new Date(iso).getTime();
  if (Number.isNaN(t)) return "Connected";
  const ago = Math.max(0, Math.floor((Date.now() - t) / 1000));
  if (ago < 45) return "Just now";
  if (ago < 3600) return `${Math.floor(ago / 60)}m ago`;
  return `${Math.floor(ago / 3600)}h ago`;
}

function CpuRing({
  value,
  online,
}: {
  value?: number | null;
  online: boolean;
}) {
  const has = online && value != null && !Number.isNaN(value);
  const pct = has ? Math.min(100, Math.max(0, value)) : 0;
  const r = 36;
  const c = 2 * Math.PI * r;
  const offset = c - (pct / 100) * c;
  const stroke =
    !online
      ? "stroke-zinc-400"
      : !has
        ? "stroke-muted-foreground/40"
        : pct >= 85
          ? "stroke-red-500"
          : pct >= 65
            ? "stroke-amber-500"
            : "stroke-emerald-500";

  return (
    <div className="relative mx-auto size-[104px]">
      <svg viewBox="0 0 96 96" className="size-full -rotate-90" aria-hidden>
        <circle
          cx="48"
          cy="48"
          r={r}
          fill="none"
          className="stroke-muted"
          strokeWidth="8"
        />
        <circle
          cx="48"
          cy="48"
          r={r}
          fill="none"
          className={cn("transition-all duration-700 ease-out", stroke)}
          strokeWidth="8"
          strokeLinecap="round"
          strokeDasharray={c}
          strokeDashoffset={has ? offset : c}
        />
      </svg>
      <div className="absolute inset-0 flex flex-col items-center justify-center">
        <span
          className={cn(
            "font-mono text-2xl font-bold tabular-nums tracking-tight",
            online ? "text-foreground" : "text-muted-foreground",
          )}
        >
          {has ? Math.round(pct) : "—"}
        </span>
        <span className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
          CPU %
        </span>
      </div>
    </div>
  );
}

function MiniStat({
  icon: Icon,
  label,
  value,
}: {
  icon: ComponentType<{ className?: string }>;
  label: string;
  value: string;
}) {
  return (
    <div className="rounded-lg bg-muted/50 px-2.5 py-2 text-center">
      <div className="flex items-center justify-center gap-1 text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
        <Icon className="size-3" aria-hidden />
        {label}
      </div>
      <p className="mt-0.5 font-mono text-sm font-semibold tabular-nums text-foreground">
        {value}
      </p>
    </div>
  );
}

export function RouterMetricCard({
  row,
  token,
  footer,
}: {
  row: FleetRouterRow;
  token: string;
  footer?: React.ReactNode;
}) {
  const { router: r, status: st } = row;
  const online = Boolean(st?.online);
  // Staleness is a display concern that intentionally recomputes on every
  // poll-driven re-render (5s), not a render-purity violation to fix here.
  // eslint-disable-next-line react-hooks/purity
  const { stage, stuck } = stageViewState(st ?? undefined, Date.now());
  const ip = (st?.wg_allowed_ip || r.wg_allowed_ip || "—").replace("/32", "");
  const live = Boolean(st?.live) && !st?.stale;
  const mem =
    st?.memory_used_pct != null ? `${Math.round(st.memory_used_pct)}%` : "—";
  const disk =
    st?.disk_used_pct != null ? `${Math.round(st.disk_used_pct)}%` : "—";
  const temp =
    st?.temperature_c != null ? `${st.temperature_c.toFixed(0)}°` : "—";
  const up = formatUptime(st?.uptime_sec);
  const missingMetrics = online && st?.cpu_load_pct == null;
  const [sheet, setSheet] = useState<"metrics" | "tether" | null>(null);
  const [rsc, setRsc] = useState("");
  const [loading, setLoading] = useState(false);

  async function openScript(kind: "metrics" | "tether") {
    setLoading(true);
    setSheet(kind);
    setRsc("");
    const path =
      kind === "tether"
        ? `/v1/routers/${r.id}/tether-enable-rsc`
        : `/v1/routers/${r.id}/metrics-enable-rsc`;
    try {
      const res = await authFetch(path, token);
      if (!res.ok) {
        toast.error(
          kind === "tether"
            ? "Could not generate tethering script"
            : "Could not generate metrics script",
        );
        return;
      }
      const body = await res.json();
      setRsc(body.rsc || "");
    } finally {
      setLoading(false);
    }
  }

  return (
    <>
      <Card
        size="sm"
        className={cn(
          "w-full transition-colors",
          online
            ? "border-emerald-500/30 bg-card"
            : "border-border/80 bg-muted/20 opacity-90",
        )}
      >
        <CardHeader className="space-y-1 pb-2">
          <div className="flex items-start justify-between gap-2">
            <CardTitle className="truncate text-sm font-semibold normal-case tracking-tight">
              {r.name}
            </CardTitle>
            <Badge
              variant="outline"
              className={cn(
                "shrink-0 font-mono text-[10px] uppercase",
                online
                  ? "border-emerald-500/40 text-emerald-600 dark:text-emerald-400"
                  : "text-muted-foreground",
              )}
            >
              {online ? (live ? "Live" : "Online") : "Down"}
            </Badge>
            <ProvisionStageBadge stage={stage} stuck={stuck} />
          </div>
          <CardDescription className="truncate font-mono text-[11px]">
            {ip} · {formatHandshake(st?.last_handshake_at, online)}
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3">
          <CpuRing value={st?.cpu_load_pct} online={online} />
          <div className="grid grid-cols-2 gap-1.5 sm:grid-cols-4">
            <MiniStat icon={HardDrive} label="RAM" value={online ? mem : "—"} />
            <MiniStat icon={Database} label="Disk" value={online ? disk : "—"} />
            <MiniStat icon={Thermometer} label="Temp" value={online ? temp : "—"} />
            <MiniStat icon={Timer} label="Up" value={online ? up : "—"} />
          </div>
          {!online && (
            <p className="text-center text-[11px] text-muted-foreground">
              Tunnel offline — check WireGuard
            </p>
          )}
          {missingMetrics && (
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="w-full text-xs"
              onClick={() => void openScript("metrics")}
            >
              <Activity className="size-3.5" />
              Enable live metrics
            </Button>
          )}
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="w-full text-xs"
            onClick={() => void openScript("tether")}
          >
            <ShieldBan className="size-3.5" />
            Block tethering
          </Button>
          <Link
            href={`/admin/routers/${r.id}`}
            className={cn(
              buttonVariants({ variant: "default", size: "sm" }),
              "w-full text-xs",
            )}
          >
            Settings
          </Link>
          {footer}
        </CardContent>
      </Card>

      <Sheet
        open={sheet != null}
        onOpenChange={(open) => {
          if (!open) setSheet(null);
        }}
      >
        <SheetContent className="sm:max-w-lg">
          <SheetHeader>
            <SheetTitle>
              {sheet === "tether" ? "Block tethering" : "Enable live metrics"}
            </SheetTitle>
            <SheetDescription>
              {sheet === "tether"
                ? "Paste once in MikroTik New Terminal (Winbox over WireGuard). Sets TTL=1 toward clients so a paid phone cannot share Personal Hotspot. Does not kick current sessions."
                : "Paste once in MikroTik New Terminal (Winbox over WireGuard). Creates API user + 30s telemetry push. CPU/RAM appear within ~30s."}
            </SheetDescription>
          </SheetHeader>
          <div className="mt-4 space-y-3">
            {loading ? (
              <Skeleton className="h-40 w-full" />
            ) : (
              <pre className="max-h-[50vh] overflow-auto rounded-lg border bg-muted/40 p-3 font-mono text-[11px] leading-relaxed">
                {rsc}
              </pre>
            )}
            <Button
              type="button"
              className="w-full"
              disabled={!rsc}
              onClick={() => {
                void copyToClipboard(rsc).then((ok) => {
                  if (ok) toast.success("Script copied");
                });
              }}
            >
              <Copy className="size-4" />
              Copy script
            </Button>
          </div>
        </SheetContent>
      </Sheet>
    </>
  );
}

export function RouterFleetCard({
  rows,
  loading,
  token,
}: {
  rows: FleetRouterRow[];
  loading?: boolean;
  token: string;
  onRefresh?: () => void;
}) {
  const online = rows.filter((r) => r.status?.online).length;

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="flex items-center gap-2 text-base font-semibold tracking-tight">
            <Wifi className="size-4 text-primary" aria-hidden />
            Fleet live
          </h2>
          <p className="text-xs text-muted-foreground">
            Metrics from RouterOS over WireGuard · updates every few seconds
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Badge
            variant="outline"
            className={cn(
              "font-mono",
              online > 0
                ? "border-emerald-500/40 text-emerald-600 dark:text-emerald-400"
                : "text-muted-foreground",
            )}
          >
            <Radio className="mr-1 size-3" aria-hidden />
            {online}/{rows.length} online
          </Badge>
          <Link
            href="/admin/sites"
            className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
          >
            Manage
          </Link>
        </div>
      </div>

      {loading && rows.length === 0 ? (
        <div className="flex flex-wrap gap-3">
          <Skeleton className="h-[280px] w-[280px]" />
        </div>
      ) : rows.length === 0 ? (
        <Card size="sm" className="max-w-md">
          <CardContent className="py-8 text-center text-sm text-muted-foreground">
            No routers yet. Add a site and router to see live metrics.
          </CardContent>
        </Card>
      ) : (
        <div className="flex flex-wrap gap-3">
          {rows.map((row) => (
            <RouterMetricCard key={row.router.id} row={row} token={token} />
          ))}
        </div>
      )}
    </div>
  );
}
