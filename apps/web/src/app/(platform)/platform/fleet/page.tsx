"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import {
  AlertTriangle,
  Building2,
  ExternalLink,
  Radio,
  RefreshCw,
  Search,
  Server,
  Shield,
  Wifi,
  WifiOff,
  X,
} from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import { usePlatformSearch } from "@/components/platform/use-platform-search";
import { PlatformPager } from "@/components/platform/platform-pager";
import { PlatformEmpty, PlatformError, PlatformSkeletonRows } from "@/components/platform/platform-states";
import {
  authFailed,
  fleetFilters,
  formatWhen,
  isFleetFilter,
  listRouters,
  message,
  parsePageParams,
  type FleetFilter,
  type FleetRouter,
  type Page,
} from "@/lib/platform-api";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  Card,
  CardAction,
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
import { cn } from "@/lib/utils";

export default function PlatformFleetPage() {
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell
      title="Fleet"
      subtitle="Read-only. Which routers are online, offline, or failed to apply"
      onLogout={logout}
    >
      <FleetContent token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function FleetContent({ token, onForbidden }: { token: string; onForbidden: () => void }) {
  const { searchParams, setParams } = usePlatformSearch();
  const rawStatus = searchParams.get("status") ?? "";
  const status: FleetFilter = isFleetFilter(rawStatus) ? rawStatus : "";
  const orgID = searchParams.get("org_id") ?? "";
  const { limit, offset } = parsePageParams(searchParams);
  const [q, setQ] = useState("");
  const [page, setPage] = useState<Page<FleetRouter> | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [tick, setTick] = useState(0);

  useEffect(() => {
    if (!token) return;
    let cancel = false;
    listRouters(token, { status, org_id: orgID || undefined, limit, offset })
      .then((data) => {
        if (!cancel) {
          setPage(data);
          setLoading(false);
        }
      })
      .catch((err: unknown) => {
        if (cancel) return;
        setLoading(false);
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load routers."));
      });
    return () => {
      cancel = true;
    };
  }, [token, status, orgID, limit, offset, onForbidden, tick]);

  const rows = useMemo(() => {
    const items = page?.items ?? [];
    const needle = q.trim().toLowerCase();
    if (!needle) return items;
    return items.filter((r) =>
      [r.name, r.org_name, r.site_name, r.nas_identifier, r.board_name, r.setup_state].some((v) =>
        (v ?? "").toLowerCase().includes(needle),
      ),
    );
  }, [page, q]);

  // Derived telemetry metrics for visible page
  const stats = useMemo(() => {
    if (!page) return { total: 0, online: 0, offline: 0, frozen: 0 };
    const items = page.items;
    const online = items.filter((r) => r.online).length;
    const offline = items.filter((r) => !r.online).length;
    const frozen = items.filter((r) => r.bootstrap_frozen).length;
    return {
      total: page.total,
      online,
      offline,
      frozen,
    };
  }, [page]);

  return (
    <div className="space-y-6">
      {/* Top Header */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <p className="max-w-2xl text-sm text-muted-foreground">
            Open a router to see why it is offline. This page cannot bootstrap, enroll, or change RADIUS.
          </p>
        </div>
        <div className="flex items-center gap-2">
          {orgID ? (
            <Button
              variant="outline"
              size="sm"
              onClick={() => setParams({ org_id: undefined }, { resetOffset: true })}
              className="h-9 px-3 text-xs gap-1.5"
            >
              <X className="size-3.5" />
              <span>Clear Org Filter</span>
            </Button>
          ) : null}
          <Button
            variant="outline"
            size="sm"
            onClick={() => setTick((n) => n + 1)}
            disabled={loading}
            className="h-9 px-3 gap-1.5"
          >
            <RefreshCw className={`size-3.5 ${loading ? "animate-spin" : ""}`} />
            <span>Refresh</span>
          </Button>
        </div>
      </div>

      {/* Fleet KPI Summary Cards */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Card>
          <CardHeader>
            <CardDescription>Total Gateways</CardDescription>
            <CardTitle className="font-mono text-2xl font-semibold tabular-nums">
              {loading && !page ? <PlatformSkeletonRows /> : stats.total}
            </CardTitle>
            <CardAction>
              <div className="border border-border/80 bg-muted/60 p-2 text-foreground">
                <Server className="size-4" />
              </div>
            </CardAction>
          </CardHeader>
        </Card>

        <Card>
          <CardHeader>
            <CardDescription>Online Gateways</CardDescription>
            <CardTitle className="font-mono text-2xl font-semibold tabular-nums text-emerald-500">
              {loading && !page ? "—" : stats.online}
            </CardTitle>
            <CardAction>
              <div className="border border-emerald-500/20 bg-emerald-500/10 p-2 text-emerald-500">
                <Wifi className="size-4" />
              </div>
            </CardAction>
          </CardHeader>
        </Card>

        <Card>
          <CardHeader>
            <CardDescription>Offline / Unreachable</CardDescription>
            <CardTitle className="font-mono text-2xl font-semibold tabular-nums text-muted-foreground">
              {loading && !page ? "—" : stats.offline}
            </CardTitle>
            <CardAction>
              <div className="border border-border/80 bg-muted/60 p-2 text-muted-foreground">
                <WifiOff className="size-4" />
              </div>
            </CardAction>
          </CardHeader>
        </Card>

        <Card>
          <CardHeader>
            <CardDescription>Bootstrap Frozen</CardDescription>
            <CardTitle className="font-mono text-2xl font-semibold tabular-nums text-amber-500">
              {loading && !page ? "—" : stats.frozen}
            </CardTitle>
            <CardAction>
              <div className="border border-amber-500/20 bg-amber-500/10 p-2 text-amber-500">
                <AlertTriangle className="size-4" />
              </div>
            </CardAction>
          </CardHeader>
        </Card>
      </div>

      {/* Filter and Search Bar */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between border-b border-border pb-4">
        <div className="relative flex-1 max-w-md">
          <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 size-4 text-muted-foreground pointer-events-none" />
          <input
            type="text"
            placeholder="Filter routers by name, site, org, or board model…"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            className="w-full border border-input bg-card pl-8 pr-8 py-1.5 text-xs placeholder:text-muted-foreground outline-none transition-colors focus:border-primary"
          />
          {q ? (
            <button
              type="button"
              onClick={() => setQ("")}
              className="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
            >
              <X className="size-3.5" />
            </button>
          ) : null}
        </div>

        <div className="flex flex-wrap items-center gap-1">
          {fleetFilters.map((f) => {
            const active = (f.value === "" && status === "") || status === f.value;
            return (
              <button
                key={f.value || "all"}
                type="button"
                onClick={() => setParams({ status: f.value || undefined }, { resetOffset: true })}
                className={`px-3 py-1.5 text-xs font-semibold uppercase tracking-wider transition-colors border flex items-center gap-1.5 ${
                  active
                    ? "border-primary bg-primary/10 text-primary"
                    : "border-transparent text-muted-foreground hover:text-foreground hover:bg-muted/40"
                }`}
              >
                <span>{f.label}</span>
              </button>
            );
          })}
        </div>
      </div>

      {error ? <PlatformError message={error} onRetry={() => setTick((n) => n + 1)} /> : null}

      {loading && !page ? <PlatformSkeletonRows /> : null}

      {!loading && page && page.total === 0 ? (
        <PlatformEmpty>No routers match the selected filter parameters.</PlatformEmpty>
      ) : null}

      {page && page.items.length > 0 ? (
        <div className="overflow-x-auto border border-border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="min-w-[200px]">Router &amp; Site</TableHead>
                <TableHead>Organization</TableHead>
                <TableHead>Connection Status</TableHead>
                <TableHead>Hardware &amp; OS</TableHead>
                <TableHead>Setup State</TableHead>
                <TableHead>Last Heartbeat</TableHead>
                <TableHead className="text-right">Actions</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((r) => {
                const isOnline = Boolean(r.online);

                return (
                  <TableRow key={r.id} className="group hover:bg-muted/30 transition-colors">
                    {/* Router & Site */}
                    <TableCell>
                      <div className="space-y-1">
                        <div className="flex items-center gap-2">
                          <Link
                            href={`/platform/fleet/${r.id}`}
                            className="font-semibold text-foreground hover:text-primary transition-colors inline-flex items-center gap-1.5"
                          >
                            <span>{r.name}</span>
                            <ExternalLink className="size-3 text-muted-foreground opacity-0 group-hover:opacity-100 transition-opacity" />
                          </Link>
                          {r.bootstrap_frozen ? (
                            <Badge variant="outline" className="border-amber-500/40 text-amber-500 text-[10px] px-1 py-0">
                              Frozen
                            </Badge>
                          ) : null}
                        </div>
                        <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                          <span className="font-medium text-foreground/80">{r.site_name ?? "Unassigned Site"}</span>
                          {r.nas_identifier && (
                            <>
                              <span className="text-border">·</span>
                              <span className="font-mono text-[11px] text-muted-foreground">
                                NAS: {r.nas_identifier}
                              </span>
                            </>
                          )}
                        </div>
                      </div>
                    </TableCell>

                    {/* Organization */}
                    <TableCell>
                      <Link
                        href={`/platform/organizations/${r.org_id}`}
                        className="inline-flex items-center gap-1 text-xs font-medium text-foreground hover:text-primary transition-colors"
                      >
                        <Building2 className="size-3 text-muted-foreground shrink-0" />
                        <span>{r.org_name}</span>
                      </Link>
                    </TableCell>

                    {/* Connection Status with pulse */}
                    <TableCell>
                      <div className="flex items-center gap-2">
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
                          "font-mono text-xs uppercase font-medium",
                          isOnline ? "text-emerald-500" : "text-muted-foreground"
                        )}>
                          {isOnline ? "Online" : "Offline"}
                        </span>
                      </div>
                    </TableCell>

                    {/* Hardware & OS */}
                    <TableCell>
                      <div className="space-y-0.5 text-xs font-mono">
                        <span className="font-semibold text-foreground">
                          {r.board_name ?? "MikroTik"}
                        </span>
                        {r.os_version && (
                          <div className="text-[11px] text-muted-foreground">
                            RouterOS v{r.os_version}
                          </div>
                        )}
                      </div>
                    </TableCell>

                    {/* Setup State */}
                    <TableCell>
                      <Badge
                        variant="outline"
                        className="text-[10px] uppercase font-mono tracking-wider"
                      >
                        {r.setup_state ?? r.status ?? "unknown"}
                      </Badge>
                    </TableCell>

                    {/* Last Heartbeat */}
                    <TableCell>
                      <span className="font-mono text-xs text-muted-foreground whitespace-nowrap">
                        {formatWhen(r.last_seen_at)}
                      </span>
                    </TableCell>

                    {/* Actions */}
                    <TableCell className="text-right">
                      <Link
                        href={`/platform/fleet/${r.id}`}
                        className={cn(
                          buttonVariants({ variant: "outline", size: "sm" }),
                          "h-7 px-2.5 text-xs font-semibold tracking-wider uppercase",
                        )}
                      >
                        Inspect
                      </Link>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </div>
      ) : null}

      {rows.length === 0 && page && page.items.length > 0 ? (
        <PlatformEmpty>No routers on this page match &ldquo;{q}&rdquo;.</PlatformEmpty>
      ) : null}

      {page ? (
        <PlatformPager
          total={page.total}
          limit={page.limit}
          offset={page.offset}
          disabled={loading}
          onOffset={(next) => setParams({ offset: next === 0 ? undefined : next })}
        />
      ) : null}

      {!page && !loading && !error ? (
        <p className="flex items-center gap-2 text-sm text-muted-foreground">
          <Radio className="size-4" aria-hidden />
          Sign in to load the fleet.
        </p>
      ) : null}
    </div>
  );
}
