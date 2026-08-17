"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import {
  ArrowDownToLine,
  ArrowUpFromLine,
  Clock,
  Loader2,
  Radio,
  RefreshCw,
  Router as RouterIcon,
  ScrollText,
  Smartphone,
  Users,
} from "lucide-react";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { authFetch, formatBytes } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { DataTable } from "@/components/data-table/data-table";
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header";
import { createDataTableColumns } from "@/components/data-table/features";
import { cn } from "@/lib/utils";

type AcctRow = {
  radacctid: number;
  username: string;
  display_name: string;
  acct_session_id: string;
  nas_ip_address: string;
  framed_ip?: string | null;
  calling_station_id?: string | null;
  acct_start_time?: string | null;
  acct_stop_time?: string | null;
  acct_session_time?: number | null;
  acct_input_octets?: number | null;
  acct_output_octets?: number | null;
  total_octets: number;
  online: boolean;
  package_name?: string;
  phone?: string | null;
  router_name?: string | null;
};

const cols = createDataTableColumns<AcctRow>();

function formatUptime(sec?: number | null): string {
  if (sec == null || sec < 0) return "—";
  if (sec < 60) return `${sec}s`;
  if (sec < 3600) return `${Math.floor(sec / 60)}m ${sec % 60}s`;
  return `${Math.floor(sec / 3600)}h ${Math.floor((sec % 3600) / 60)}m`;
}

function formatMac(raw?: string | null): string {
  if (!raw) return "—";
  return raw.replace(/-/g, ":").toUpperCase();
}

function subscriberLabel(r: AcctRow): string {
  return r.display_name || r.phone || r.username || "Guest";
}

function relativeTime(iso?: string | null): string {
  if (!iso) return "—";
  const t = new Date(iso).getTime();
  if (Number.isNaN(t)) return "—";
  const sec = Math.round((Date.now() - t) / 1000);
  if (sec < 45) return "just now";
  if (sec < 3600) return `${Math.round(sec / 60)}m ago`;
  if (sec < 86400) return `${Math.round(sec / 3600)}h ago`;
  return new Date(iso).toLocaleString([], {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function StatCell({
  label,
  value,
  icon: Icon,
  mono,
}: {
  label: string;
  value: string;
  icon?: typeof Clock;
  mono?: boolean;
}) {
  return (
    <div className="min-w-0">
      <p className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
        {label}
      </p>
      <p
        className={cn(
          "mt-0.5 truncate text-sm text-foreground",
          mono && "font-mono tabular-nums",
        )}
      >
        {Icon ? <Icon className="mr-1 inline size-3.5 text-muted-foreground" /> : null}
        {value}
      </p>
    </div>
  );
}

const historyColumns = cols.columns([
  cols.accessor("display_name", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Subscriber" />
    ),
    cell: ({ row }) => {
      const r = row.original;
      return (
        <div className="min-w-0">
          <p className="text-sm font-medium">{subscriberLabel(r)}</p>
          <p className="truncate font-mono text-[11px] text-muted-foreground">
            {r.username}
          </p>
        </div>
      );
    },
  }),
  cols.accessor("calling_station_id", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Device" />
    ),
    cell: ({ row }) => (
      <div className="font-mono text-[11px]">
        <div>{formatMac(row.original.calling_station_id)}</div>
        <div className="text-muted-foreground">
          {row.original.framed_ip || "—"}
        </div>
      </div>
    ),
  }),
  cols.accessor("router_name", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="NAS" />
    ),
    cell: ({ row }) => (
      <span className="text-xs">
        {row.original.router_name || row.original.nas_ip_address || "—"}
      </span>
    ),
  }),
  cols.accessor("acct_session_time", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Duration" />
    ),
    cell: ({ row }) => (
      <span className="font-mono text-xs tabular-nums">
        {formatUptime(row.original.acct_session_time)}
      </span>
    ),
  }),
  cols.accessor("acct_input_octets", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Down" />
    ),
    cell: ({ row }) => (
      <span className="inline-flex items-center gap-1 font-mono text-xs tabular-nums">
        <ArrowDownToLine className="size-3 text-sky-500" aria-hidden />
        {formatBytes(row.original.acct_input_octets)}
      </span>
    ),
  }),
  cols.accessor("acct_output_octets", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Up" />
    ),
    cell: ({ row }) => (
      <span className="inline-flex items-center gap-1 font-mono text-xs tabular-nums">
        <ArrowUpFromLine className="size-3 text-amber-500" aria-hidden />
        {formatBytes(row.original.acct_output_octets)}
      </span>
    ),
  }),
  cols.accessor("acct_start_time", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Started" />
    ),
    cell: ({ row }) => (
      <span className="text-xs text-muted-foreground">
        {relativeTime(row.original.acct_start_time)}
      </span>
    ),
  }),
  cols.accessor("online", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Status" />
    ),
    cell: ({ row }) => (
      <Badge
        variant={row.original.online ? "default" : "outline"}
        className={cn(
          "text-[10px] uppercase",
          row.original.online && "bg-emerald-600",
        )}
      >
        {row.original.online ? "live" : "stopped"}
      </Badge>
    ),
  }),
]);

export default function AdminRadacctPage() {
  const { token, logout } = useAdminSession();
  const [items, setItems] = useState<AcctRow[]>([]);
  const [view, setView] = useState<"live" | "history">("live");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [updatedAt, setUpdatedAt] = useState<number | null>(null);
  const [now, setNow] = useState(() => Date.now());

  const load = useCallback(
    async (silent = false) => {
      if (!silent) setLoading(true);
      setError(null);
      try {
        const qs = new URLSearchParams({ limit: "200" });
        if (view === "live") qs.set("active", "1");
        const res = await authFetch(`/v1/radius/radacct?${qs}`, token);
        if (!res.ok) {
          setError(await res.text());
          return;
        }
        const body = await res.json();
        setItems(body.items ?? []);
        setUpdatedAt(Date.now());
      } catch {
        setError("Could not load radacct.");
      } finally {
        if (!silent) setLoading(false);
      }
    },
    [token, view],
  );

  useEffect(() => {
    const t = window.setTimeout(() => void load(false), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  useEffect(() => {
    if (view !== "live") return;
    const i = window.setInterval(() => void load(true), 15000);
    return () => window.clearInterval(i);
  }, [view, load]);

  useEffect(() => {
    const i = window.setInterval(() => setNow(Date.now()), 15000);
    return () => window.clearInterval(i);
  }, []);

  const online = items.filter((i) => i.online);
  const totalBytes = items.reduce((a, r) => a + (r.total_octets || 0), 0);
  const uniqueUsers = useMemo(
    () => new Set(items.map((i) => i.username)).size,
    [items],
  );

  const updatedLabel = (() => {
    if (!updatedAt) return loading ? "Loading…" : "Not loaded";
    const sec = Math.round((now - updatedAt) / 1000);
    if (sec < 20) return "Updated just now";
    if (sec < 60) return `Updated ${sec}s ago`;
    return `Updated ${Math.round(sec / 60)}m ago`;
  })();

  return (
    <AdminShell
      title="RADIUS accounting"
      subtitle="Who is online, how long, and how much data"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">Sessions</h2>
            <p className="text-sm text-muted-foreground">
              FreeRADIUS accounting (UDP 1813).{" "}
              <span className="tabular-nums">{updatedLabel}</span>
              {view === "live" ? " · live view refreshes every 15s" : null}
            </p>
          </div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void load(false)}
            disabled={loading}
          >
            {loading ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <RefreshCw className="size-4" />
            )}
            Refresh
          </Button>
        </div>

        {error && (
          <Alert variant="destructive">
            <AlertTitle>Could not load accounting</AlertTitle>
            <AlertDescription className="break-all text-xs">
              {error}
            </AlertDescription>
          </Alert>
        )}

        <div className="grid gap-3 sm:grid-cols-3">
          <Card size="sm">
            <CardHeader className="pb-2">
              <CardDescription>Open sessions</CardDescription>
              <CardTitle className="font-mono text-2xl font-semibold normal-case tabular-nums tracking-tight">
                {view === "live" ? items.length : online.length}
              </CardTitle>
            </CardHeader>
            <CardContent className="text-xs text-muted-foreground">
              <Radio className="mr-1 inline size-3.5 text-emerald-500" aria-hidden />
              Accounting start with no stop
            </CardContent>
          </Card>
          <Card size="sm">
            <CardHeader className="pb-2">
              <CardDescription>Unique users</CardDescription>
              <CardTitle className="font-mono text-2xl font-semibold normal-case tabular-nums tracking-tight">
                {uniqueUsers}
              </CardTitle>
            </CardHeader>
            <CardContent className="text-xs text-muted-foreground">
              <Users className="mr-1 inline size-3.5" aria-hidden />
              Distinct RADIUS usernames in this view
            </CardContent>
          </Card>
          <Card size="sm">
            <CardHeader className="pb-2">
              <CardDescription>Data in this view</CardDescription>
              <CardTitle className="font-mono text-2xl font-semibold normal-case tabular-nums tracking-tight">
                {formatBytes(totalBytes)}
              </CardTitle>
            </CardHeader>
            <CardContent className="text-xs text-muted-foreground">
              <ScrollText className="mr-1 inline size-3.5" aria-hidden />
              Download + upload
            </CardContent>
          </Card>
        </div>

        <Tabs
          value={view}
          onValueChange={(next) => {
            if (next === "live" || next === "history") setView(next);
          }}
        >
          <TabsList className="h-11 w-full max-w-md sm:w-auto">
            <TabsTrigger value="live" className="min-h-9 gap-2 px-5">
              <Radio className="size-3.5" aria-hidden />
              Live
              <Badge
                variant="secondary"
                className="font-mono text-[10px] tabular-nums"
              >
                {view === "live" ? items.length : online.length}
              </Badge>
            </TabsTrigger>
            <TabsTrigger value="history" className="min-h-9 gap-2 px-5">
              <ScrollText className="size-3.5" aria-hidden />
              History
            </TabsTrigger>
          </TabsList>

          <TabsContent value="live" className="mt-4">
            {loading && items.length === 0 ? (
              <Card size="sm">
                <CardContent className="py-10 text-center text-sm text-muted-foreground">
                  <Loader2 className="mx-auto mb-2 size-5 animate-spin" />
                  Loading live sessions…
                </CardContent>
              </Card>
            ) : items.length === 0 ? (
              <Card size="sm">
                <CardContent className="py-10 text-center">
                  <Radio className="mx-auto mb-2 size-8 text-muted-foreground/50" />
                  <p className="text-sm font-medium">No one is online</p>
                  <p className="mx-auto mt-1 max-w-md text-xs text-muted-foreground">
                    Confirm the router has radius-accounting=yes and the shared
                    secret matches FreeRADIUS. Switch to History for past
                    sessions.
                  </p>
                </CardContent>
              </Card>
            ) : (
              <ul className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
                {items.map((r) => (
                  <li key={r.radacctid}>
                    <Card
                      size="sm"
                      className="h-full border-emerald-500/25"
                    >
                      <CardHeader className="pb-3">
                        <div className="flex items-start justify-between gap-2">
                          <div className="min-w-0">
                            <CardTitle className="truncate text-base font-semibold normal-case tracking-tight">
                              {subscriberLabel(r)}
                            </CardTitle>
                            <CardDescription className="truncate font-mono text-[11px]">
                              {r.username}
                            </CardDescription>
                          </div>
                          <Badge className="shrink-0 bg-emerald-600 text-[10px] uppercase">
                            <span
                              className="mr-1 inline-block size-1.5 animate-pulse rounded-full bg-white"
                              aria-hidden
                            />
                            Live
                          </Badge>
                        </div>
                      </CardHeader>
                      <CardContent className="space-y-3">
                        <div className="grid grid-cols-2 gap-3">
                          <StatCell
                            label="Device"
                            value={formatMac(r.calling_station_id)}
                            icon={Smartphone}
                            mono
                          />
                          <StatCell
                            label="Online for"
                            value={formatUptime(r.acct_session_time)}
                            icon={Clock}
                            mono
                          />
                          <StatCell
                            label="Router"
                            value={r.router_name || r.nas_ip_address || "—"}
                            icon={RouterIcon}
                          />
                          <StatCell
                            label="Client IP"
                            value={r.framed_ip || "—"}
                            mono
                          />
                        </div>
                        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-border/60 pt-3 font-mono text-xs tabular-nums">
                          <span className="inline-flex items-center gap-1">
                            <ArrowDownToLine
                              className="size-3 text-sky-500"
                              aria-hidden
                            />
                            <span className="sr-only">Download </span>
                            {formatBytes(r.acct_input_octets)}
                          </span>
                          <span className="inline-flex items-center gap-1">
                            <ArrowUpFromLine
                              className="size-3 text-amber-500"
                              aria-hidden
                            />
                            <span className="sr-only">Upload </span>
                            {formatBytes(r.acct_output_octets)}
                          </span>
                          {r.package_name ? (
                            <Badge
                              variant="secondary"
                              className="text-[10px] normal-case"
                            >
                              {r.package_name}
                            </Badge>
                          ) : null}
                        </div>
                        <p className="text-[11px] text-muted-foreground">
                          Started {relativeTime(r.acct_start_time)}
                        </p>
                      </CardContent>
                    </Card>
                  </li>
                ))}
              </ul>
            )}
          </TabsContent>

          <TabsContent value="history" className="mt-4">
            <Card size="sm">
              <CardHeader>
                <CardTitle className="flex items-center gap-2 text-base font-semibold normal-case tracking-tight">
                  <ScrollText className="size-4 text-primary" aria-hidden />
                  Accounting history
                </CardTitle>
                <CardDescription>
                  Search by user, MAC, IP, or router. Newest first.
                </CardDescription>
              </CardHeader>
              <CardContent>
                <DataTable
                  columns={historyColumns}
                  data={items}
                  loading={loading && items.length === 0}
                  searchKeys={[
                    "username",
                    "display_name",
                    "phone",
                    "calling_station_id",
                    "framed_ip",
                    "router_name",
                    "package_name",
                  ]}
                  searchPlaceholder="Search user, MAC, IP, router…"
                  facets={[
                    {
                      columnId: "online",
                      title: "Status",
                      options: [
                        { label: "Live", value: "true" },
                        { label: "Stopped", value: "false" },
                      ],
                    },
                  ]}
                  getRowId={(r) => String(r.radacctid)}
                  emptyMessage="No accounting rows. Confirm Hotspot radius-accounting=yes and the shared secret matches FreeRADIUS."
                />
              </CardContent>
            </Card>
          </TabsContent>
        </Tabs>
      </div>
    </AdminShell>
  );
}
