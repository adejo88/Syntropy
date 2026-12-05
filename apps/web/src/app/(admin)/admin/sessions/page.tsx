"use client";

import { useCallback, useEffect, useState } from "react";
import {
  Activity,
  Loader2,
  RefreshCw,
  ShieldOff,
  Wifi,
} from "lucide-react";
import { toast } from "sonner";
import { sessionStateLabel } from "@/lib/session-state";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import {
  authFetch,
  formatBytes,
  type LiveSession,
} from "@/lib/api";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { DataTable } from "@/components/data-table/data-table";
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header";
import { createDataTableColumns } from "@/components/data-table/features";

const sessionCols = createDataTableColumns<LiveSession>();

function formatUptime(sec?: number | null): string {
  if (sec == null || sec < 0) return "—";
  if (sec < 60) return `${sec}s`;
  if (sec < 3600) return `${Math.floor(sec / 60)}m`;
  return `${Math.floor(sec / 3600)}h ${Math.floor((sec % 3600) / 60)}m`;
}

function networkLabel(session: LiveSession): string {
  return sessionStateLabel(session.network_state, session.online);
}

function formatAccountingTime(session: LiveSession): string {
  if (session.last_accounting_at) {
    return `Accounting updated ${new Date(session.last_accounting_at).toLocaleTimeString()}`;
  }
  if (session.usage_as_of) {
    return `Final usage ${new Date(session.usage_as_of).toLocaleTimeString()}`;
  }
  return "Accounting telemetry unknown";
}

export default function AdminSessionsPage() {
  const { token, logout } = useAdminSession();
  const [items, setItems] = useState<LiveSession[]>([]);
  const [summary, setSummary] = useState<{ online_sessions: number; open_sessions: number; active_entitlements: number; stale_open_sessions?: number; usage_mismatches?: number } | null>(null);
  const [nextCursor, setNextCursor] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [kicking, setKicking] = useState<string | null>(null);
  const [kickTarget, setKickTarget] = useState<LiveSession | null>(null);

  const load = useCallback(async (cursor = "", append = false) => {
    setLoading(true);
    setError(null);
    try {
      const query = new URLSearchParams({ limit: "200" });
      if (cursor) query.set("cursor", cursor);
      const res = await authFetch(`/v1/sessions?${query}`, token);
      if (!res.ok) {
        setError(await res.text());
        setItems([]);
        setSummary(null);
        setNextCursor("");
        return;
      }
      const body = await res.json();
      const incoming = (body.items ?? []) as LiveSession[];
      setItems((current) => append ? [...current, ...incoming] : incoming);
      setSummary(body.summary ?? null);
      setNextCursor(body.next_cursor ?? "");
    } catch {
      setError("Could not load live sessions. Accounting state is unknown.");
      setItems([]);
      setSummary(null);
      setNextCursor("");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    const interval = setInterval(() => void load(), 15000);
    return () => {
      window.clearTimeout(t);
      clearInterval(interval);
    };
  }, [load]);

  const kick = async (target: LiveSession) => {
    setKicking(target.network_session_id || target.entitlement_id);
    try {
      const res = await authFetch(
        `/v1/sessions/${target.entitlement_id}/kick`,
        token,
        {
          method: "POST",
          body: JSON.stringify({
            reason: "admin_coa_kick",
            acct_unique_id: target.network_session_id || undefined,
          }),
        },
      );
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Kick failed");
        return;
      }
      toast.success("Disconnect queued");
      setKickTarget(null);
      void load();
    } catch {
      toast.error("Network error");
    } finally {
      setKicking(null);
    }
  };

  const onlineCount = summary?.online_sessions ?? 0;
  const usageByEntitlement = new Map<string, number>();
  for (const session of items) {
    if (typeof session.bytes_used === "number") {
      usageByEntitlement.set(session.entitlement_id, session.bytes_used);
    }
  }
  const usageKnown = summary !== null && items.every((session) => typeof session.bytes_used === "number");
  const dataUsed = [...usageByEntitlement.values()].reduce((total, used) => total + used, 0);

  return (
    <AdminShell
      title="Live Sessions"
      subtitle="Active AAA sessions with RADIUS CoA kick"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">
              Concurrent sessions
            </h2>
            <p className="text-sm text-muted-foreground">
              <strong className="text-primary font-mono">{summary ? onlineCount : "—"}</strong>{" "}
              online with fresh accounting · {summary?.open_sessions ?? "—"} open sessions · {summary?.active_entitlements ?? "—"} active entitlements
            </p>
          </div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void load()}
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
            <AlertTitle>Error</AlertTitle>
            <AlertDescription className="break-all text-xs">
              {error}
            </AlertDescription>
          </Alert>
        )}
        {summary && ((summary.stale_open_sessions ?? 0) > 0 || (summary.usage_mismatches ?? 0) > 0) && (
          <Alert>
            <AlertTitle>Accounting needs attention</AlertTitle>
            <AlertDescription>
              {summary.stale_open_sessions ?? 0} open sessions are past the live window
              {(summary.usage_mismatches ?? 0) > 0 ? ` · ${summary.usage_mismatches} usage mismatches versus RADIUS` : ""}.
              Worker heartbeats degrade until these return to zero.
            </AlertDescription>
          </Alert>
        )}

        <div className="grid gap-3 sm:grid-cols-3">
          <Card size="sm">
            <CardHeader className="pb-2">
              <CardDescription>Online now</CardDescription>
              <CardTitle className="font-mono text-2xl normal-case">
                {summary ? onlineCount : "—"}
              </CardTitle>
            </CardHeader>
          </Card>
          <Card size="sm">
            <CardHeader className="pb-2">
              <CardDescription>In this list</CardDescription>
              <CardTitle className="font-mono text-2xl normal-case">
                {summary ? items.length : "—"}
              </CardTitle>
            </CardHeader>
          </Card>
          <Card size="sm">
            <CardHeader className="pb-2">
              <CardDescription>Data used</CardDescription>
              <CardTitle className="font-mono text-2xl normal-case">
                {usageKnown ? formatBytes(dataUsed) : "Unknown"}
              </CardTitle>
            </CardHeader>
          </Card>
        </div>

        <Card size="sm">
          <CardHeader>
            <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
              <Activity className="size-4 text-primary" />
              Who is on Wi‑Fi
            </CardTitle>
            <CardDescription>
              Disconnect removes them from the network.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <DataTable
              columns={sessionCols.columns([
                sessionCols.accessor("display_name", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Who" />
                  ),
                  cell: ({ row }) => (
                    <p className="text-sm font-semibold">
                      {row.original.display_name ||
                        row.original.phone ||
                        "Guest"}
                    </p>
                  ),
                }),
                sessionCols.accessor("package_name", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Plan" />
                  ),
                  cell: ({ row }) => (
                    <span className="text-sm">
                      {row.original.package_name || "—"}
                    </span>
                  ),
                }),
                sessionCols.accessor("mac_address", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Device" />
                  ),
                  cell: ({ row }) => (
                    <div className="font-mono text-xs">
                      <div>{(row.original.mac_address || "—").toUpperCase()}</div>
                      <div className="text-muted-foreground">
                        {row.original.framed_ip || ""}
                      </div>
                    </div>
                  ),
                }),
                sessionCols.accessor("site_name", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Where" />
                  ),
                  cell: ({ row }) => (
                    <div className="text-sm">
                      <p>{row.original.site_name || "—"}</p>
                      <p className="text-xs text-muted-foreground">
                        {row.original.router_name || ""}
                      </p>
                    </div>
                  ),
                }),
                sessionCols.accessor("session_time_sec", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Online for" />
                  ),
                  cell: ({ row }) => (
                    <span className="font-mono text-sm tabular-nums">
                      {formatUptime(row.original.session_time_sec)}
                    </span>
                  ),
                }),
                sessionCols.accessor("total_octets", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Data" />
                  ),
                  cell: ({ row }) => (
                    <span className="font-mono text-sm tabular-nums">
                      {formatBytes(
                        row.original.total_octets ?? row.original.bytes_used,
                      )}
                    </span>
                  ),
                }),
                sessionCols.accessor("network_state", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Status" />
                  ),
                  cell: ({ row }) => (
                    <div className="space-y-1">
                      <span className="inline-flex items-center gap-1.5 text-sm">
                        <span
                          className={
                            row.original.online
                              ? "size-2 rounded-full bg-emerald-500"
                              : row.original.network_state === "accounting_delayed"
                                ? "size-2 rounded-full bg-amber-500"
                                : "size-2 rounded-full bg-zinc-400"
                          }
                        />
                        {networkLabel(row.original)}
                      </span>
                      <p className="text-xs text-muted-foreground">
                        {formatAccountingTime(row.original)}
                      </p>
                    </div>
                  ),
                }),
                sessionCols.display({
                  id: "actions",
                  header: () => <div className="text-right"> </div>,
                  enableSorting: false,
                  enableHiding: false,
                  cell: ({ row }) => (
                    <div className="text-right">
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        className="min-h-10"
                        disabled={!row.original.network_session_id}
                        onClick={() => setKickTarget(row.original)}
                      >
                        <ShieldOff className="size-3.5" />
                        Disconnect
                      </Button>
                    </div>
                  ),
                }),
              ])}
              data={items}
              loading={loading && items.length === 0}
              searchKeys={["radius_username", "display_name", "phone", "mac_address", "site_name"]}
              searchPlaceholder="Search name, phone, MAC, site…"
              facets={[
                {
                  columnId: "network_state",
                  title: "Status",
                  options: [
                    { label: "Online", value: "online" },
                    { label: "Accounting delayed", value: "accounting_delayed" },
                    { label: "Plan active", value: "plan_active" },
                  ],
                },
              ]}
              getRowId={(s) => s.network_session_id || s.entitlement_id}
              emptyMessage="No sessions or active entitlements match."
            />
            {nextCursor && (
              <div className="mt-4 flex justify-center">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={loading}
                  onClick={() => void load(nextCursor, true)}
                >
                  {loading ? <Loader2 className="size-4 animate-spin" /> : null}
                  Load more sessions
                </Button>
              </div>
            )}
          </CardContent>
        </Card>

        <p className="text-xs text-muted-foreground flex items-center gap-2">
          <Wifi className="size-3.5" />
          Updates every 15 seconds.
        </p>
      </div>

      <Dialog
        open={kickTarget != null}
        onOpenChange={(open) => {
          if (!open) setKickTarget(null);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Disconnect this user?</DialogTitle>
            <DialogDescription>
              {kickTarget?.display_name || kickTarget?.phone || "This guest"}{" "}
              will be disconnected from this network session. Any remaining valid plan can be resumed afterward.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setKickTarget(null)}>
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={!kickTarget || kicking === (kickTarget.network_session_id || kickTarget.entitlement_id)}
              onClick={() => kickTarget && void kick(kickTarget)}
            >
              Disconnect
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </AdminShell>
  );
}
