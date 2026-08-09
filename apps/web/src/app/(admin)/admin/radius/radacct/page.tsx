"use client";

import { useCallback, useEffect, useState } from "react";
import { Loader2, RefreshCw, ScrollText } from "lucide-react";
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
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";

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

function formatUptime(sec?: number | null): string {
  if (sec == null || sec < 0) return "—";
  if (sec < 60) return `${sec}s`;
  if (sec < 3600) return `${Math.floor(sec / 60)}m ${sec % 60}s`;
  return `${Math.floor(sec / 3600)}h ${Math.floor((sec % 3600) / 60)}m`;
}

export default function AdminRadacctPage() {
  const { token, logout } = useAdminSession();
  const [items, setItems] = useState<AcctRow[]>([]);
  const [activeOnly, setActiveOnly] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const qs = new URLSearchParams({ limit: "200" });
      if (activeOnly) qs.set("active", "1");
      const res = await authFetch(`/v1/radius/radacct?${qs}`, token);
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const body = await res.json();
      setItems(body.items ?? []);
    } catch {
      setError("Could not load radacct.");
    } finally {
      setLoading(false);
    }
  }, [token, activeOnly]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  const online = items.filter((i) => i.online).length;

  return (
    <AdminShell
      title="RADIUS accounting (radacct)"
      subtitle="Session start/stop, data used, and time consumed"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">radacct</h2>
            <p className="text-sm text-muted-foreground">
              <strong className="font-mono text-primary">{online}</strong> open
              sessions · {items.length} rows shown
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button
              type="button"
              size="sm"
              variant={activeOnly ? "default" : "outline"}
              onClick={() => setActiveOnly((v) => !v)}
            >
              {activeOnly ? "Live only" : "All history"}
            </Button>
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
              <ScrollText className="size-4 text-primary" />
              Accounting sessions
            </CardTitle>
            <CardDescription>
              Data comes from FreeRADIUS interim/stop accounting over UDP 1813.
              Empty rows usually mean the router is not sending accounting yet.
            </CardDescription>
          </CardHeader>
          <CardContent>
            {loading && items.length === 0 ? (
              <Skeleton className="h-32 w-full" />
            ) : items.length === 0 ? (
              <p className="text-xs text-muted-foreground py-6 text-center">
                No accounting rows. Confirm Hotspot radius-accounting=yes and
                shared secret matches FreeRADIUS.
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>User</TableHead>
                    <TableHead>Link</TableHead>
                    <TableHead>Time</TableHead>
                    <TableHead>Data</TableHead>
                    <TableHead>Started</TableHead>
                    <TableHead>Status</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((r) => (
                    <TableRow key={r.radacctid}>
                      <TableCell>
                        <p className="text-sm font-semibold">{r.display_name}</p>
                        <p className="font-mono text-[10px] text-muted-foreground">
                          {r.username}
                        </p>
                        <p className="text-[10px] text-muted-foreground">
                          {r.package_name || r.router_name || ""}
                        </p>
                      </TableCell>
                      <TableCell className="font-mono text-[10px]">
                        <div>{r.framed_ip || "—"}</div>
                        <div className="text-muted-foreground">
                          {r.calling_station_id || ""}
                        </div>
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        {formatUptime(r.acct_session_time)}
                      </TableCell>
                      <TableCell className="font-mono text-[10px]">
                        ↓{formatBytes(r.acct_input_octets)} · ↑
                        {formatBytes(r.acct_output_octets)}
                        <div className="text-muted-foreground">
                          Σ {formatBytes(r.total_octets)}
                        </div>
                      </TableCell>
                      <TableCell className="font-mono text-[10px]">
                        {r.acct_start_time
                          ? new Date(r.acct_start_time).toLocaleString()
                          : "—"}
                      </TableCell>
                      <TableCell>
                        <Badge
                          variant={r.online ? "default" : "outline"}
                          className="text-[10px] uppercase"
                        >
                          {r.online ? "online" : "stopped"}
                        </Badge>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      </div>
    </AdminShell>
  );
}
