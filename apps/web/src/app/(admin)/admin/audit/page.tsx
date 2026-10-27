"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Download, Loader2, RefreshCw } from "lucide-react";
import { toast } from "sonner";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { authFetch, type AuditLog } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { AuditEventDetails } from "@/components/admin/audit-event-details";
import { auditMetadata as metaRecord } from "@/lib/audit-details";
import { AuditOverview } from "@/components/admin/audit-overview";
import type { AuditWindow } from "@/lib/audit-volume";
import {
  AuditEventsTable,
  type AuditTableRow,
} from "@/components/admin/audit-events-table";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";

type AuditRow = AuditTableRow;

function actionFamily(action: string): string {
  const a = action.toLowerCase();
  if (
    a.startsWith("privacy.") ||
    a.startsWith("customer.erase") ||
    a.startsWith("customer.export")
  )
    return "privacy";
  if (a.startsWith("entitlement.") || a.startsWith("session.")) return "access";
  if (
    a.startsWith("outbox.") ||
    a.startsWith("sweep.") ||
    a.startsWith("audit.")
  )
    return "system";
  if (a.includes("paystack") || a.includes("payment") || a.includes("provider"))
    return "payment";
  if (a.includes("wallet") || a.includes("topup") || a.includes("voucher"))
    return "wallet";
  if (a.includes("package")) return "package";
  if (
    a.includes("router") ||
    a.includes("site") ||
    a.includes("bootstrap") ||
    a.includes("device")
  )
    return "fleet";
  if (
    a.includes("member") ||
    a.includes("invite") ||
    a.includes("user") ||
    a.includes("customer")
  )
    return "users";
  if (a.includes("grace") || a.includes("policy") || a.includes("org"))
    return "policy";
  if (a.includes("login") || a.includes("auth")) return "auth";
  return "other";
}

function shortId(id?: string | null): string {
  if (!id) return "—";
  if (id.length <= 12) return id;
  return `${id.slice(0, 8)}…${id.slice(-4)}`;
}

function actorLabel(log: AuditLog): string {
  if (log.actor_name?.trim()) return log.actor_name.trim();
  if (log.actor_email?.trim()) return log.actor_email.trim();
  if (log.actor_agent_name?.trim()) return log.actor_agent_name.trim();
  if (log.actor_type === "system") return "System";
  if (log.actor_type === "device")
    return log.actor_device_id
      ? `Device ${shortId(log.actor_device_id)}`
      : "Guest device";
  if (log.actor_type === "agent") return "Agent";
  return log.actor_user_id ? shortId(log.actor_user_id) : "Unknown";
}

export default function AdminAuditPage() {
  const { token, logout } = useAdminSession();
  const [logs, setLogs] = useState<AuditLog[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [hours, setHours] = useState(168);
  const [period, setPeriod] = useState<AuditWindow | null>(null);
  const [nextCursor, setNextCursor] = useState<string | null>(null);
  const [outcome, setOutcome] = useState("");
  const [selected, setSelected] = useState<AuditRow | null>(null);
  const request = useRef<AbortController | null>(null);
  const eventsRef = useRef<HTMLDivElement | null>(null);

  const load = useCallback(
    async (cursor?: string, existingPeriod?: AuditWindow) => {
      request.current?.abort();
      const controller = new AbortController();
      request.current = controller;
      setLoading(true);
      setError(null);
      const to = new Date();
      const queryPeriod = existingPeriod ?? {
        from: new Date(to.getTime() - hours * 3_600_000).toISOString(),
        to: to.toISOString(),
        hours,
      };
      if (!cursor) {
        setLogs([]);
        setNextCursor(null);
        setPeriod(queryPeriod);
      }
      try {
        const params = new URLSearchParams({
          limit: "200",
          from: queryPeriod.from,
          to: queryPeriod.to,
        });
        if (cursor) params.set("cursor", cursor);
        const res = await authFetch(`/v1/orgs/me/audit-logs?${params}`, token, {
          signal: controller.signal,
        });
        if (controller.signal.aborted) return;
        if (!res.ok) {
          setError(
            res.status === 403
              ? "Only organization owners and admins can view audit events."
              : "Could not load audit events. Please try again.",
          );
          return;
        }
        const body = await res.json();
        if (controller.signal.aborted) return;
        setLogs((previous) => {
          const items: AuditLog[] = body.items ?? [];
          const combined = cursor ? [...previous, ...items] : items;
          return Array.from(
            new Map(combined.map((item) => [item.id, item])).values(),
          );
        });
        setNextCursor(body.next_cursor ?? null);
      } catch {
        if (!controller.signal.aborted)
          setError("Could not reach the audit service. Please try again.");
      } finally {
        if (!controller.signal.aborted) setLoading(false);
      }
    },
    [token, hours],
  );

  useEffect(() => {
    if (!token) return;
    const timer = window.setTimeout(() => void load(), 0);
    return () => {
      window.clearTimeout(timer);
      request.current?.abort();
    };
  }, [load, token]);

  function exportLogs() {
    const blob = new Blob(
      [
        JSON.stringify(
          {
            period,
            has_more: !!nextCursor,
            items: logs.map((log) => ({
              ...log,
              metadata: metaRecord(log),
              details: log.details
                ? metaRecord({ ...log, metadata: log.details })
                : undefined,
            })),
          },
          null,
          2,
        ),
      ],
      { type: "application/json" },
    );
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = `syntropy-audit-${period?.to.slice(0, 10) || "events"}.json`;
    link.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    toast.success(`${logs.length} loaded events exported`);
  }

  const rows = useMemo<AuditRow[]>(
    () =>
      logs.map((log) => {
        const meta = metaRecord(log);
        const type = log.entity_type || log.target_type || "system";
        const id = log.entity_id || log.target_id || "";
        return {
          ...log,
          outcome: log.outcome || "success",
          action_family: actionFamily(log.action),
          actor_label: actorLabel(log),
          target_label: id ? `${type} ${id}` : type,
          metadata_text: JSON.stringify(meta),
        };
      }),
    [logs],
  );

  return (
    <AdminShell
      title="Audit log"
      subtitle="Every action and attempt — actor, time, resource, outcome"
      onLogout={logout}
    >
      <div className="min-w-0 w-full space-y-6">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight">
              Audit trails
            </h2>
            <p className="mt-1 text-sm text-muted-foreground">
              Trace changes, access attempts, and system activity across your
              organization.
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <ToggleGroup
              value={[String(hours)]}
              onValueChange={(values) => {
                if (values.length) setHours(Number(values[0]));
              }}
              variant="outline"
              spacing={0}
              aria-label="Time range"
            >
              {[
                [1, "1h"],
                [24, "24h"],
                [168, "7d"],
                [720, "30d"],
              ].map(([value, label]) => (
                <ToggleGroupItem key={value} value={String(value)}>
                  {label}
                </ToggleGroupItem>
              ))}
            </ToggleGroup>
            <Button
              type="button"
              variant="outline"
              className="min-h-11"
              onClick={() => void load()}
              disabled={loading}
            >
              {loading ? (
                <Loader2 className="size-4 animate-spin motion-reduce:animate-none" />
              ) : (
                <RefreshCw className="size-4" />
              )}{" "}
              Refresh
            </Button>
            <Button
              type="button"
              className="min-h-11"
              onClick={exportLogs}
              disabled={loading || !logs.length}
              title="Export all loaded events in this time range as JSON"
            >
              <Download className="size-4" /> Export JSON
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

        {!error && period && (
          <AuditOverview
            rows={rows}
            window={period}
            loading={loading && logs.length === 0}
            onSelect={(row) =>
              setSelected(rows.find((event) => event.id === row.id) ?? null)
            }
            onReview={() => {
              setOutcome("denied");
              eventsRef.current?.scrollIntoView({
                behavior: "instant",
                block: "start",
              });
              eventsRef.current?.focus({ preventScroll: true });
            }}
          />
        )}

        <div
          ref={eventsRef}
          tabIndex={-1}
          className="min-w-0 scroll-mt-16"
          aria-label="Audit events"
        >
          <Card size="sm" className="gap-4 py-0 shadow-none ring-0">
            <CardHeader className="px-0">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <CardTitle>Events</CardTitle>
                  <CardDescription>
                    {logs.length} loaded events
                    {nextCursor ? " · More events available" : ""} · Open an
                    event for its full record
                  </CardDescription>
                </div>
                <Select
                  value={outcome || "all"}
                  onValueChange={(value) =>
                    setOutcome(value === "all" ? "" : (value ?? ""))
                  }
                  items={[
                    { value: "all", label: "All events" },
                    { value: "success", label: "Successful events" },
                    { value: "denied", label: "Denied attempts" },
                    { value: "failure", label: "Failed attempts" },
                  ]}
                >
                  <SelectTrigger
                    aria-label="Event outcome"
                    className="min-w-40"
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent align="end">
                    <SelectItem value="all">All events</SelectItem>
                    <SelectItem value="success">Successful events</SelectItem>
                    <SelectItem value="denied">Denied attempts</SelectItem>
                    <SelectItem value="failure">Failed attempts</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </CardHeader>
            <CardContent className="px-0">
              <AuditEventsTable
                key={outcome || "all"}
                rows={
                  outcome ? rows.filter((row) => row.outcome === outcome) : rows
                }
                loading={loading && logs.length === 0}
                error={!!error}
                onSelect={setSelected}
              />
            </CardContent>
            {nextCursor && (
              <div className="flex flex-wrap items-center justify-between gap-3 border-t pt-4">
                <p className="text-xs text-muted-foreground">
                  Chart, search, filters, and export cover loaded events only.
                </p>
                <Button
                  variant="outline"
                  className="min-h-11"
                  disabled={loading}
                  onClick={() => period && void load(nextCursor, period)}
                >
                  {loading && (
                    <Loader2 className="size-4 animate-spin motion-reduce:animate-none" />
                  )}{" "}
                  Load more events
                </Button>
              </div>
            )}
          </Card>
        </div>
      </div>

      <AuditEventDetails
        event={selected}
        events={rows}
        onSelect={(event) =>
          setSelected(rows.find((row) => row.id === event.id) ?? null)
        }
        onClose={() => setSelected(null)}
      />
    </AdminShell>
  );
}
