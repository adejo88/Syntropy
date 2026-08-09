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
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";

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
    if (
      !confirm(
        "Kick this session? This enqueues RADIUS CoA disconnect and revokes the entitlement.",
      )
    ) {
      return;
    }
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
      toast.success("CoA disconnect enqueued");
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

        <Card size="sm">
          <CardHeader>
            <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
              <Activity className="size-4 text-primary" />
              Session monitor
            </CardTitle>
            <CardDescription>
              Kick sends outbox <code className="font-mono text-xs">coa_disconnect</code>{" "}
              via hub-agent over WireGuard.
            </CardDescription>
          </CardHeader>
          <CardContent>
            {loading && items.length === 0 ? (
              <Skeleton className="h-32 w-full" />
            ) : items.length === 0 ? (
              <p className="text-xs text-muted-foreground py-6 text-center">
                No active or grace entitlements right now.
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>User</TableHead>
                    <TableHead>Link</TableHead>
                    <TableHead>Site / Router</TableHead>
                    <TableHead>Uptime</TableHead>
                    <TableHead>Traffic</TableHead>
                    <TableHead>Expires</TableHead>
                    <TableHead className="text-right">Action</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((s) => (
                    <TableRow key={s.entitlement_id}>
                      <TableCell>
                        <div className="space-y-0.5">
                          <p className="text-sm font-semibold">
                            {s.display_name ||
                              s.phone ||
                              s.package_name ||
                              "Guest"}
                          </p>
                          <p className="font-mono text-[10px] text-muted-foreground">
                            {s.radius_username || "—"}
                          </p>
                          <div className="flex flex-wrap gap-1">
                            <Badge
                              variant="outline"
                              className="uppercase text-[10px]"
                            >
                              {s.service_type || "—"}
                            </Badge>
                            {s.package_name ? (
                              <Badge
                                variant="secondary"
                                className="text-[10px] normal-case"
                              >
                                {s.package_name}
                              </Badge>
                            ) : null}
                            <Badge
                              variant={s.online ? "default" : "outline"}
                              className="text-[10px]"
                            >
                              {s.online ? "online" : s.status}
                            </Badge>
                          </div>
                        </div>
                      </TableCell>
                      <TableCell className="font-mono text-[10px]">
                        <div>{s.framed_ip || "—"}</div>
                        <div className="text-muted-foreground">
                          {s.mac_address || ""}
                        </div>
                      </TableCell>
                      <TableCell className="text-xs">
                        <p>{s.site_name || "—"}</p>
                        <p className="text-muted-foreground font-mono text-[10px]">
                          {s.router_name || s.nas_identifier || ""}
                        </p>
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        {formatUptime(s.session_time_sec)}
                      </TableCell>
                      <TableCell className="font-mono text-[10px]">
                        ↓{formatBytes(s.input_octets)} · ↑
                        {formatBytes(s.output_octets)}
                        <div className="text-muted-foreground">
                          Σ {formatBytes(s.total_octets ?? s.bytes_used)}
                        </div>
                      </TableCell>
                      <TableCell className="font-mono text-[10px]">
                        {s.expires_at
                          ? new Date(s.expires_at).toLocaleString()
                          : "—"}
                      </TableCell>
                      <TableCell className="text-right">
                        <Button
                          type="button"
                          variant="ghost"
                          size="xs"
                          disabled={kicking === s.entitlement_id}
                          className="text-muted-foreground hover:text-destructive"
                          onClick={() => void kick(s.entitlement_id)}
                        >
                          {kicking === s.entitlement_id ? (
                            <Loader2 className="size-3.5 animate-spin" />
                          ) : (
                            <ShieldOff className="size-3.5" />
                          )}
                          Kick
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>

        <p className="text-xs text-muted-foreground flex items-center gap-2">
          <Wifi className="size-3.5" />
          Auto-refreshes every 15s while this page is open.
        </p>
      </div>
    </AdminShell>
  );
}
