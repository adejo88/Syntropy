"use client";

import { use, useEffect, useState } from "react";
import Link from "next/link";
import {
  Activity,
  AlertTriangle,
  ArrowLeft,
  Building2,
  Cpu,
  HardDrive,
  Network,
  RefreshCw,
  Terminal,
} from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import { PlatformError, PlatformLoading } from "@/components/platform/platform-states";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  authFailed,
  formatWhen,
  getRouter,
  message,
  type RouterDetail,
} from "@/lib/platform-api";
import { cn } from "@/lib/utils";

function asString(val: unknown, fallback = "—"): string {
  if (val == null || val === "") return fallback;
  return String(val);
}

function asNumber(val: unknown): number | null {
  if (typeof val === "number" && !isNaN(val)) return val;
  if (typeof val === "string") {
    const num = Number(val);
    if (!isNaN(num)) return num;
  }
  return null;
}

function asDateStr(val: unknown): string | undefined {
  if (typeof val === "string") return val;
  return undefined;
}

function formatUptime(seconds: unknown): string {
  const num = asNumber(seconds);
  if (num == null || num <= 0) return "—";
  const days = Math.floor(num / 86400);
  const hours = Math.floor((num % 86400) / 3600);
  const minutes = Math.floor((num % 3600) / 60);
  if (days > 0) return `${days}d ${hours}h ${minutes}m`;
  if (hours > 0) return `${hours}h ${minutes}m`;
  return `${minutes}m`;
}

export default function PlatformRouterPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell
      title="Router"
      subtitle="Read-only. No bootstrap, enroll, or RADIUS actions from this console"
      onLogout={logout}
    >
      <RouterContent id={id} token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function RouterContent({ id, token, onForbidden }: { id: string; token: string; onForbidden: () => void }) {
  const [data, setData] = useState<RouterDetail | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [tick, setTick] = useState(0);

  useEffect(() => {
    if (!token) return;
    let cancel = false;
    getRouter(id, token)
      .then((row) => {
        if (!cancel) {
          setData(row);
          setLoading(false);
          setRefreshing(false);
        }
      })
      .catch((err: unknown) => {
        if (cancel) return;
        setLoading(false);
        setRefreshing(false);
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load the router."));
      });
    return () => {
      cancel = true;
    };
  }, [id, token, onForbidden, tick]);

  const isOnline = data?.status === "online";
  const cpuLoad = asNumber(data?.cpu_load_pct);
  const memUsed = asNumber(data?.memory_used_pct);
  const siteName = asString(data?.site_name, "Unassigned Site");
  const wgAddress = asString(data?.wg_address, "—");
  const nasId = asString(data?.nas_identifier, "—");
  const setupState = asString(data?.setup_state, "—");
  const provisionStage = asString(data?.provision_stage, "—");
  const enforcementMode = asString(data?.enforcement_mode, "—");
  const bootstrapMode = asString(data?.bootstrap_mode, "—");
  const boardName = asString(data?.board_name, "MikroTik");
  const osVersion = asString(data?.os_version, "—");
  const firmware = asString(data?.firmware, "—");

  return (
    <div className="space-y-6">
      {/* Back link */}
      <div>
        <Link
          href="/platform/fleet"
          className="inline-flex items-center gap-1.5 text-xs font-semibold tracking-wider uppercase text-muted-foreground hover:text-foreground transition-colors"
        >
          <ArrowLeft className="size-3" />
          <span>Back to Fleet</span>
        </Link>
      </div>

      {loading && !data ? <PlatformLoading label="Loading router diagnostics…" /> : null}
      {error ? <PlatformError message={error} onRetry={() => setTick((n) => n + 1)} /> : null}

      {data ? (
        <>
          {/* Main Router Header */}
          <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between border-b border-border pb-6">
            <div>
              <div className="flex flex-wrap items-center gap-2.5 mb-2">
                <h1 className="text-2xl font-semibold tracking-tight uppercase">
                  {data.name}
                </h1>
                <div className="flex items-center gap-1.5 border border-border bg-card px-2.5 py-0.5 rounded-none text-xs font-mono">
                  <span className="relative flex size-2">
                    {isOnline ? (
                      <>
                        <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                        <span className="relative inline-flex size-2 rounded-full bg-emerald-500" />
                      </>
                    ) : (
                      <span className="relative inline-flex size-2 rounded-full bg-muted-foreground/60" />
                    )}
                  </span>
                  <span className={cn(
                    "uppercase font-medium",
                    isOnline ? "text-emerald-500" : "text-muted-foreground"
                  )}>
                    {isOnline ? "Online" : "Offline"}
                  </span>
                </div>
                {Boolean(data.bootstrap_frozen) ? (
                  <Badge variant="outline" className="border-amber-500/40 text-amber-500 text-xs">
                    Bootstrap Frozen
                  </Badge>
                ) : null}
              </div>

              <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                <span className="font-medium text-foreground">
                  Site: {siteName}
                </span>
                <span className="text-border">·</span>
                <Link
                  href={`/platform/organizations/${data.org_id}`}
                  className="inline-flex items-center gap-1 text-primary hover:underline font-medium"
                >
                  <Building2 className="size-3" />
                  <span>{data.org_name}</span>
                </Link>
                <span className="text-border">·</span>
                <span className="font-mono text-[11px]">ID: {data.id}</span>
              </div>
            </div>

            <div className="flex items-center gap-2">
              <Button
                variant="outline"
                size="sm"
                onClick={() => {
                  setRefreshing(true);
                  setTick((n) => n + 1);
                }}
                disabled={refreshing}
                className="h-8 text-xs gap-1.5"
              >
                <RefreshCw className={`size-3.5 ${refreshing ? "animate-spin" : ""}`} />
                <span>Refresh Telemetry</span>
              </Button>
            </div>
          </div>

          {Boolean(data.bootstrap_frozen) ? (
            <Alert variant="destructive">
              <AlertTriangle className="size-4" />
              <AlertTitle>Bootstrap is frozen</AlertTitle>
              <AlertDescription className="text-xs">
                The console cannot re-bootstrap or unfreeze this router. All RADIUS configuration remains locked.
              </AlertDescription>
            </Alert>
          ) : null}

          {/* Telemetry Metrics Strip */}
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <Card>
              <CardHeader className="pb-2">
                <CardDescription className="text-xs font-semibold uppercase tracking-wider flex items-center justify-between">
                  <span>CPU Load</span>
                  <Cpu className="size-3.5 text-muted-foreground" />
                </CardDescription>
                <CardTitle className="font-mono text-2xl font-bold tabular-nums">
                  {cpuLoad != null ? `${cpuLoad}%` : "—"}
                </CardTitle>
              </CardHeader>
              <CardContent>
                <div className="h-1.5 w-full bg-muted/60 overflow-hidden">
                  <div
                    className={cn(
                      "h-full transition-all",
                      (cpuLoad ?? 0) > 80
                        ? "bg-destructive"
                        : (cpuLoad ?? 0) > 50
                          ? "bg-amber-500"
                          : "bg-emerald-500",
                    )}
                    style={{ width: `${Math.min(cpuLoad ?? 0, 100)}%` }}
                  />
                </div>
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="pb-2">
                <CardDescription className="text-xs font-semibold uppercase tracking-wider flex items-center justify-between">
                  <span>Memory Usage</span>
                  <HardDrive className="size-3.5 text-muted-foreground" />
                </CardDescription>
                <CardTitle className="font-mono text-2xl font-bold tabular-nums">
                  {memUsed != null ? `${memUsed}%` : "—"}
                </CardTitle>
              </CardHeader>
              <CardContent>
                <div className="h-1.5 w-full bg-muted/60 overflow-hidden">
                  <div
                    className={cn(
                      "h-full transition-all",
                      (memUsed ?? 0) > 85
                        ? "bg-destructive"
                        : "bg-primary",
                    )}
                    style={{ width: `${Math.min(memUsed ?? 0, 100)}%` }}
                  />
                </div>
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="pb-2">
                <CardDescription className="text-xs font-semibold uppercase tracking-wider flex items-center justify-between">
                  <span>System Uptime</span>
                  <Activity className="size-3.5 text-muted-foreground" />
                </CardDescription>
                <CardTitle className="font-mono text-xl font-bold tabular-nums">
                  {formatUptime(data.uptime_sec)}
                </CardTitle>
              </CardHeader>
              <CardContent>
                <p className="text-[11px] text-muted-foreground font-mono">
                  {data.uptime_sec != null ? `${Number(data.uptime_sec).toLocaleString()} seconds` : "No uptime data"}
                </p>
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="pb-2">
                <CardDescription className="text-xs font-semibold uppercase tracking-wider flex items-center justify-between">
                  <span>Tunnel Address</span>
                  <Network className="size-3.5 text-primary" />
                </CardDescription>
                <CardTitle className="font-mono text-sm font-bold truncate">
                  {wgAddress}
                </CardTitle>
              </CardHeader>
              <CardContent>
                <p className="text-[11px] text-muted-foreground font-mono">
                  Handshake: {formatWhen(asDateStr(data.last_handshake_at))}
                </p>
              </CardContent>
            </Card>
          </div>

          {/* Diagnostic Details Grid */}
          <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
            <Card>
              <CardHeader>
                <CardTitle className="text-base uppercase tracking-wider font-semibold">
                  Network &amp; Radius Configuration
                </CardTitle>
                <CardDescription>
                  Access controller and tunnel parameters
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-3 text-xs">
                <div className="flex justify-between border-b border-border pb-2.5">
                  <span className="text-muted-foreground uppercase tracking-wider">NAS Identifier</span>
                  <span className="font-mono font-medium">{nasId}</span>
                </div>
                <div className="flex justify-between border-b border-border pb-2.5">
                  <span className="text-muted-foreground uppercase tracking-wider">WireGuard IP</span>
                  <span className="font-mono font-medium">{wgAddress}</span>
                </div>
                <div className="flex justify-between border-b border-border pb-2.5">
                  <span className="text-muted-foreground uppercase tracking-wider">Setup State</span>
                  <Badge variant="outline" className="font-mono text-[10px] uppercase">
                    {setupState}
                  </Badge>
                </div>
                <div className="flex justify-between border-b border-border pb-2.5">
                  <span className="text-muted-foreground uppercase tracking-wider">Provision Stage</span>
                  <span className="font-mono">{provisionStage}</span>
                </div>
                <div className="flex justify-between border-b border-border pb-2.5">
                  <span className="text-muted-foreground uppercase tracking-wider">Enforcement Mode</span>
                  <span className="font-mono">{enforcementMode}</span>
                </div>
                <div className="flex justify-between">
                  <span className="text-muted-foreground uppercase tracking-wider">Bootstrap Mode</span>
                  <span className="font-mono">{bootstrapMode}</span>
                </div>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle className="text-base uppercase tracking-wider font-semibold">
                  Hardware Profile &amp; Firmware
                </CardTitle>
                <CardDescription>
                  Physical board information and RouterOS release
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-3 text-xs">
                <div className="flex justify-between border-b border-border pb-2.5">
                  <span className="text-muted-foreground uppercase tracking-wider">Board Model</span>
                  <span className="font-mono font-medium text-foreground">{boardName}</span>
                </div>
                <div className="flex justify-between border-b border-border pb-2.5">
                  <span className="text-muted-foreground uppercase tracking-wider">RouterOS Version</span>
                  <span className="font-mono font-medium">{osVersion}</span>
                </div>
                <div className="flex justify-between border-b border-border pb-2.5">
                  <span className="text-muted-foreground uppercase tracking-wider">Firmware</span>
                  <span className="font-mono">{firmware}</span>
                </div>
                <div className="flex justify-between border-b border-border pb-2.5">
                  <span className="text-muted-foreground uppercase tracking-wider">Last Telemetry</span>
                  <span className="font-mono">{formatWhen(asDateStr(data.telemetry_at))}</span>
                </div>
                <div className="flex justify-between border-b border-border pb-2.5">
                  <span className="text-muted-foreground uppercase tracking-wider">Setup Completed</span>
                  <span className="font-mono">{formatWhen(asDateStr(data.setup_completed_at))}</span>
                </div>
                <div className="flex justify-between">
                  <span className="text-muted-foreground uppercase tracking-wider">Enrolled On</span>
                  <span className="font-mono">{formatWhen(asDateStr(data.created_at))}</span>
                </div>
              </CardContent>
            </Card>
          </div>

          {/* Last Apply Report */}
          {data.last_apply_report ? (
            <Card>
              <CardHeader>
                <CardTitle className="text-base uppercase tracking-wider font-semibold flex items-center gap-2">
                  <Terminal className="size-4 text-primary" />
                  <span>Configuration Apply Report</span>
                </CardTitle>
                <CardDescription>
                  Script generation and provisioning execution output
                </CardDescription>
              </CardHeader>
              <CardContent>
                <pre className="overflow-x-auto border border-border bg-muted/40 p-4 text-xs font-mono text-foreground leading-relaxed rounded-none">
                  {JSON.stringify(data.last_apply_report, null, 2)}
                </pre>
              </CardContent>
            </Card>
          ) : null}
        </>
      ) : null}
    </div>
  );
}
