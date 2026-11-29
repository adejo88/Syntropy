"use client";

import { useCallback, useEffect, useState } from "react";
import {
  Activity,
  CheckCircle2,
  Database,
  Radio,
  RefreshCw,
  Server,
  ShieldAlert,
  Terminal,
  Wifi,
  Workflow,
} from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import { PlatformError, PlatformLoading } from "@/components/platform/platform-states";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  authFailed,
  formatWhen,
  getPlatformHealth,
  message,
  type PlatformHealth,
} from "@/lib/platform-api";
import { cn } from "@/lib/utils";

const expected = ["api", "worker", "outbox", "radius", "wireguard"];
const INTERVAL_MS = 30_000;

function detailText(detail: Record<string, unknown> | undefined): string {
  if (!detail) return "—";
  const parts = Object.entries(detail).map(([k, v]) => {
    const label = k.replace(/_/g, " ");
    if (v == null) return `${label}: —`;
    if (typeof v === "string" && /^\d{4}-\d\d-\d\dT/.test(v)) return `${label}: ${formatWhen(v)}`;
    return `${label}: ${String(v)}`;
  });
  return parts.join(" · ") || "—";
}

function getComponentIcon(name: string) {
  switch (name) {
    case "database":
      return Database;
    case "api":
      return Server;
    case "worker":
      return Workflow;
    case "outbox":
      return Activity;
    case "radius":
      return Radio;
    case "wireguard":
      return Wifi;
    default:
      return Server;
  }
}

export default function PlatformHealthPage() {
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell
      title="Health"
      subtitle="Last report from each subsystem. A missing report is not marked healthy"
      onLogout={logout}
    >
      <HealthContent token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function HealthContent({ token, onForbidden }: { token: string; onForbidden: () => void }) {
  const [data, setData] = useState<PlatformHealth | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [updated, setUpdated] = useState<Date | null>(null);

  const load = useCallback(
    (isRefresh = false) => {
      if (!token) return;
      if (isRefresh) setRefreshing(true);
      else setLoading(true);
      setError(null);

      getPlatformHealth(token)
        .then((row) => {
          setData(row);
          setUpdated(new Date());
          setLoading(false);
          setRefreshing(false);
        })
        .catch((err: unknown) => {
          setLoading(false);
          setRefreshing(false);
          if (authFailed(err)) {
            onForbidden();
            return;
          }
          setError(message(err, "Could not load health telemetry."));
        });
    },
    [token, onForbidden],
  );

  useEffect(() => {
    const id = window.setTimeout(() => load(false), 0);
    return () => window.clearTimeout(id);
  }, [load]);

  useEffect(() => {
    function onVis() {
      if (document.visibilityState === "visible") load(true);
    }
    const id = window.setInterval(() => {
      if (document.visibilityState === "visible") load(true);
    }, INTERVAL_MS);
    document.addEventListener("visibilitychange", onVis);
    return () => {
      window.clearInterval(id);
      document.removeEventListener("visibilitychange", onVis);
    };
  }, [load]);

  const allHealthy =
    data &&
    data.db.status === "ok" &&
    expected.every((name) => {
      const c = data.components.find((comp) => comp.component === name);
      return c && c.status === "ok";
    });

  return (
    <div className="space-y-6">
      {/* Top Header */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <div className="flex items-center gap-3">
            {data ? (
              <Badge
                variant="outline"
                className={cn(
                  "gap-1.5 py-0.5 text-xs",
                  allHealthy
                    ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400"
                    : "border-destructive/40 bg-destructive/10 text-destructive",
                )}
              >
                {allHealthy ? "All reported OK" : "Needs attention"}
              </Badge>
            ) : null}
          </div>
          <p className="mt-1 max-w-2xl text-sm text-muted-foreground">
            Heartbeats polled every 30 seconds. This page does not contact routers.
          </p>
        </div>

        <div className="flex items-center gap-2">
          {updated && (
            <span className="text-[11px] font-mono text-muted-foreground mr-1">
              Polled {updated.toLocaleTimeString()}
            </span>
          )}
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => load(true)}
            disabled={refreshing}
            className="h-9 px-3 gap-1.5 text-xs"
          >
            <RefreshCw className={`size-3.5 ${refreshing ? "animate-spin" : ""}`} />
            <span>Refresh</span>
          </Button>
        </div>
      </div>

      {error ? <PlatformError message={error} onRetry={() => load(false)} /> : null}

      {loading && !data ? <PlatformLoading label="Checking subsystem heartbeats…" /> : null}

      {data ? (
        <>
          {/* Subsystem Health Cards Grid */}
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {/* Database Card */}
            <Card>
              <CardHeader className="pb-3">
                <CardDescription className="uppercase tracking-wider text-[11px] font-semibold flex items-center justify-between">
                  <span>PostgreSQL Database</span>
                  <Database className="size-4 text-primary" />
                </CardDescription>
                <CardTitle className="flex items-center gap-2 text-lg font-mono">
                  <Badge
                    variant={data.db.status === "ok" ? "outline" : "destructive"}
                    className={
                      data.db.status === "ok"
                        ? "border-emerald-500/40 text-emerald-500 uppercase text-xs"
                        : "uppercase text-xs"
                    }
                  >
                    {data.db.status}
                  </Badge>
                  <span className="text-xs text-muted-foreground font-normal">
                    Schema v{data.db.migration_version ?? "—"}
                  </span>
                </CardTitle>
              </CardHeader>
              <CardContent className="space-y-1 text-xs font-mono text-muted-foreground">
                <div className="flex justify-between">
                  <span>Dirty Flag:</span>
                  <span className={data.db.migration_dirty ? "text-destructive font-bold" : "text-foreground"}>
                    {data.db.migration_dirty ? "DIRTY" : "Clean"}
                  </span>
                </div>
                <div className="flex justify-between">
                  <span>Checked:</span>
                  <span>{formatWhen(data.checked_at ?? updated?.toISOString())}</span>
                </div>
              </CardContent>
            </Card>

            {/* Other Expected Components */}
            {expected.map((name) => {
              const comp = data.components.find((c) => c.component === name);
              const Icon = getComponentIcon(name);
              const ok = comp?.status === "ok";

              return (
                <Card key={name}>
                  <CardHeader className="pb-3">
                    <CardDescription className="uppercase tracking-wider text-[11px] font-semibold flex items-center justify-between">
                      <span>{name} Subsystem</span>
                      <Icon className="size-4 text-primary" />
                    </CardDescription>
                    <CardTitle className="flex items-center gap-2 text-lg font-mono">
                      <Badge
                        variant={ok ? "outline" : "destructive"}
                        className={
                          ok
                            ? "border-emerald-500/40 text-emerald-500 uppercase text-xs"
                            : "uppercase text-xs"
                        }
                      >
                        {comp ? comp.status : "missing"}
                      </Badge>
                    </CardTitle>
                  </CardHeader>
                  <CardContent className="space-y-1 text-xs font-mono text-muted-foreground">
                    <div className="flex justify-between">
                      <span>Reported:</span>
                      <span>{comp?.reported_at ? formatWhen(comp.reported_at) : "Never"}</span>
                    </div>
                    <div className="truncate text-[11px] pt-1 text-muted-foreground" title={detailText(comp?.detail)}>
                      {detailText(comp?.detail)}
                    </div>
                  </CardContent>
                </Card>
              );
            })}
          </div>

          {/* Full Telemetry Table */}
          <div className="overflow-x-auto border border-border bg-card">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="min-w-[160px]">Subsystem Component</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Last Heartbeat</TableHead>
                  <TableHead>Diagnostic Payload</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {/* Database Row */}
                <TableRow className="hover:bg-muted/30">
                  <TableCell className="font-semibold uppercase text-xs tracking-wider flex items-center gap-2">
                    <Database className="size-3.5 text-primary" />
                    <span>PostgreSQL Database</span>
                  </TableCell>
                  <TableCell>
                    <Badge
                      variant={data.db.status === "ok" ? "outline" : "destructive"}
                      className={
                        data.db.status === "ok"
                          ? "border-emerald-500/40 text-emerald-500 uppercase text-xs"
                          : "uppercase text-xs"
                      }
                    >
                      {data.db.status}
                    </Badge>
                  </TableCell>
                  <TableCell className="font-mono text-xs text-muted-foreground">
                    {formatWhen(data.checked_at ?? updated?.toISOString())}
                  </TableCell>
                  <TableCell className="font-mono text-xs text-muted-foreground">
                    migration {data.db.migration_version ?? "—"}
                    {data.db.migration_dirty ? " (dirty)" : " (clean)"}
                  </TableCell>
                </TableRow>

                {/* Subsystem Components Rows */}
                {expected.map((name) => {
                  const c = data.components.find((item) => item.component === name);
                  const Icon = getComponentIcon(name);
                  const ok = c?.status === "ok";

                  return (
                    <TableRow key={name} className="hover:bg-muted/30">
                      <TableCell className="font-semibold uppercase text-xs tracking-wider flex items-center gap-2">
                        <Icon className="size-3.5 text-primary" />
                        <span>{name}</span>
                      </TableCell>
                      <TableCell>
                        {c ? (
                          <Badge
                            variant={ok ? "outline" : "destructive"}
                            className={
                              ok
                                ? "border-emerald-500/40 text-emerald-500 uppercase text-xs"
                                : "uppercase text-xs"
                            }
                          >
                            {c.status}
                          </Badge>
                        ) : (
                          <Badge variant="destructive" className="uppercase text-xs">
                            Never Reported
                          </Badge>
                        )}
                      </TableCell>
                      <TableCell className="font-mono text-xs text-muted-foreground">
                        {c?.reported_at ? formatWhen(c.reported_at) : "—"}
                      </TableCell>
                      <TableCell className="font-mono text-xs text-muted-foreground">
                        {c ? detailText(c.detail) : "—"}
                      </TableCell>
                    </TableRow>
                  );
                })}
              </TableBody>
            </Table>
          </div>
        </>
      ) : null}
    </div>
  );
}
