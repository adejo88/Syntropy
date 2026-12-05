"use client";

import { useCallback, useEffect, useState } from "react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import { PlatformError, PlatformLoading } from "@/components/platform/platform-states";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { authFailed, formatWhen, getPlatformHealth, message, type PlatformHealth } from "@/lib/platform-api";

const expected = ["api", "worker", "outbox", "radius", "wireguard"];
const INTERVAL_MS = 30_000;

function alertText(detail: Record<string, unknown> | undefined): string {
  const alerts = detail?.alerts;
  if (!Array.isArray(alerts) || alerts.length === 0) return "";
  return alerts.map((item) => {
    const row = item as { id?: string; owner?: string; severity?: string; message?: string; count?: number };
    return `${row.severity ?? "warning"} ${row.id ?? "alert"} (${row.owner ?? "unassigned"}): ${row.message ?? ""} [${row.count ?? 0}]`;
  }).join(" · ");
}

function detailText(detail: Record<string, unknown> | undefined): string {
  if (!detail) return "—";
  const alerts = alertText(detail);
  const parts = Object.entries(detail).filter(([k]) => k !== "alerts").map(([k, v]) => {
    const label = k.replace(/_/g, " ");
    if (v == null) return `${label}: —`;
    if (typeof v === "string" && /^\d{4}-\d\d-\d\dT/.test(v)) return `${label}: ${formatWhen(v)}`;
    return `${label}: ${String(v)}`;
  });
  if (alerts) parts.unshift(alerts);
  return parts.join(" · ") || "—";
}

function statusBadge(status: string) {
  const ok = status === "ok";
  return <Badge variant={ok ? "default" : "destructive"}>{status}</Badge>;
}

export default function PlatformHealthPage() {
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell title="System health" subtitle="Reported heartbeats. This page never contacts RADIUS, routers, or the tunnel." onLogout={logout}>
      <HealthContent token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function HealthContent({ token, onForbidden }: { token: string; onForbidden: () => void }) {
  const [data, setData] = useState<PlatformHealth | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [updated, setUpdated] = useState<Date | null>(null);

  const load = useCallback(() => {
    if (!token) return;
    getPlatformHealth(token)
      .then((row) => {
        setData(row);
        setUpdated(new Date());
        setLoading(false);
      })
      .catch((err: unknown) => {
        setLoading(false);
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load health."));
      });
  }, [token, onForbidden]);

  useEffect(() => {
    // Initial fetch; state updates happen in the promise callbacks.
    const id = window.setTimeout(() => load(), 0);
    return () => window.clearTimeout(id);
  }, [load]);

  useEffect(() => {
    function onVis() {
      if (document.visibilityState === "visible") load();
    }
    const id = window.setInterval(() => {
      if (document.visibilityState === "visible") load();
    }, INTERVAL_MS);
    document.addEventListener("visibilitychange", onVis);
    return () => {
      window.clearInterval(id);
      document.removeEventListener("visibilitychange", onVis);
    };
  }, [load]);

  const rows = data ? expected.map((name) => data.components.find((c) => c.component === name) ?? null) : [];

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-muted-foreground">
          Auto-refreshes every 30 seconds while this tab is visible. Worker detail includes accounting mismatch counts and degrades when they stay non-zero.
          {updated ? ` Last refreshed ${updated.toLocaleTimeString()}.` : ""}
        </p>
        <Button type="button" variant="outline" size="sm" onClick={load}>
          Refresh
        </Button>
      </div>
      {error ? <PlatformError message={error} onRetry={load} /> : null}
      {loading && !data ? <PlatformLoading label="Loading health…" /> : null}
      {data ? (
        <div className="overflow-x-auto border border-border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Component</TableHead>
                <TableHead>Status</TableHead>
                <TableHead>Last report</TableHead>
                <TableHead>Detail</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow>
                <TableCell className="font-medium">database</TableCell>
                <TableCell>{statusBadge(data.db.status)}</TableCell>
                <TableCell>{formatWhen(data.checked_at ?? updated?.toISOString())}</TableCell>
                <TableCell className="text-sm">
                  migration {data.db.migration_version ?? "—"}
                  {data.db.migration_dirty ? " (dirty)" : ""}
                </TableCell>
              </TableRow>
              {rows.map((c, i) => (
                <TableRow key={expected[i]}>
                  <TableCell className="font-medium">{expected[i]}</TableCell>
                  <TableCell>{c ? statusBadge(c.status) : <Badge variant="destructive">never reported</Badge>}</TableCell>
                  <TableCell>{formatWhen(c?.reported_at)}</TableCell>
                  <TableCell className="text-sm">{c ? detailText(c.detail) : "—"}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      ) : null}
    </div>
  );
}
