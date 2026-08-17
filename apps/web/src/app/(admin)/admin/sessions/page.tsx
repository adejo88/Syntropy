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
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import {
  authFetch,
  formatBytes,
  type LiveSession,
} from "@/lib/api";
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

export default function AdminSessionsPage() {
  const { token, logout } = useAdminSession();
  const [items, setItems] = useState<LiveSession[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [kicking, setKicking] = useState<string | null>(null);
  const [kickTarget, setKickTarget] = useState<LiveSession | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await authFetch("/v1/sessions", token);
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const body = await res.json();
      setItems(body.items ?? []);
    } catch {
      setError("Could not load live sessions.");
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

  const kick = async (entitlementId: string) => {
    setKicking(entitlementId);
    try {
      const res = await authFetch(
        `/v1/sessions/${entitlementId}/kick`,
        token,
        {
          method: "POST",
          body: JSON.stringify({ reason: "admin_coa_kick" }),
        },
      );
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Kick failed");
        return;
      }
      toast.success("User disconnected");
      setKickTarget(null);
      void load();
    } catch {
      toast.error("Network error");
    } finally {
      setKicking(null);
    }
  };

  const onlineCount = items.filter((s) => s.online).length;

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
              <strong className="text-primary font-mono">{onlineCount}</strong>{" "}
              online in radacct · {items.length} active entitlements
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

        <div className="grid gap-3 sm:grid-cols-3">
          <Card size="sm">
            <CardHeader className="pb-2">
              <CardDescription>Online now</CardDescription>
              <CardTitle className="font-mono text-2xl normal-case">
                {onlineCount}
              </CardTitle>
            </CardHeader>
          </Card>
          <Card size="sm">
            <CardHeader className="pb-2">
              <CardDescription>In this list</CardDescription>
              <CardTitle className="font-mono text-2xl normal-case">
                {items.length}
              </CardTitle>
            </CardHeader>
          </Card>
          <Card size="sm">
            <CardHeader className="pb-2">
              <CardDescription>Data used</CardDescription>
              <CardTitle className="font-mono text-2xl normal-case">
                {formatBytes(
                  items.reduce(
                    (a, s) => a + (s.total_octets ?? s.bytes_used ?? 0),
                    0,
                  ),
                )}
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
                sessionCols.accessor("online", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Status" />
                  ),
                  cell: ({ row }) => (
                    <span className="inline-flex items-center gap-1.5 text-sm">
                      <span
                        className={
                          row.original.online
                            ? "size-2 rounded-full bg-emerald-500"
                            : "size-2 rounded-full bg-zinc-400"
                        }
                      />
                      {row.original.online ? "Online" : "Idle"}
                    </span>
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
                  columnId: "online",
                  title: "Status",
                  options: [
                    { label: "Online", value: "true" },
                    { label: "Idle", value: "false" },
                  ],
                },
              ]}
              getRowId={(s) => s.entitlement_id}
              emptyMessage="No one is online."
            />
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
              will lose Wi‑Fi until they pay or redeem again.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setKickTarget(null)}>
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={!kickTarget || kicking === kickTarget.entitlement_id}
              onClick={() => kickTarget && void kick(kickTarget.entitlement_id)}
            >
              Disconnect
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </AdminShell>
  );
}
