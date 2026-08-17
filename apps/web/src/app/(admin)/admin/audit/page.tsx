"use client";

import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import {
  Copy,
  History,
  KeyRound,
  Loader2,
  Package,
  RefreshCw,
  Settings2,
  Shield,
  User,
  Wallet,
  Wifi,
} from "lucide-react";
import { toast } from "sonner";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { authFetch, type AuditLog } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { cn } from "@/lib/utils";
import { DataTable } from "@/components/data-table/data-table";
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header";
import { createDataTableColumns } from "@/components/data-table/features";

type AuditRow = AuditLog & {
  action_family: string;
  actor_label: string;
  target_label: string;
  metadata_text: string;
  metadata_summary: string;
};

const cols = createDataTableColumns<AuditRow>();

function relativeTime(iso: string): string {
  const d = new Date(iso);
  const diff = Date.now() - d.getTime();
  const sec = Math.round(diff / 1000);
  if (sec < 45) return "just now";
  const min = Math.round(sec / 60);
  if (min < 60) return `${min}m ago`;
  const hr = Math.round(min / 60);
  if (hr < 24) return `${hr}h ago`;
  const day = Math.round(hr / 24);
  if (day < 7) return `${day}d ago`;
  return d.toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
    year: d.getFullYear() !== new Date().getFullYear() ? "numeric" : undefined,
  });
}

function actionIcon(action: string) {
  const a = action.toLowerCase();
  if (a.includes("paystack") || a.includes("payment") || a.includes("provider"))
    return KeyRound;
  if (a.includes("wallet") || a.includes("topup") || a.includes("voucher"))
    return Wallet;
  if (a.includes("package")) return Package;
  if (a.includes("router") || a.includes("site") || a.includes("bootstrap"))
    return Wifi;
  if (a.includes("member") || a.includes("invite") || a.includes("user"))
    return User;
  if (a.includes("grace") || a.includes("policy") || a.includes("org"))
    return Settings2;
  if (a.includes("login") || a.includes("auth")) return Shield;
  return History;
}

function actionFamily(action: string): string {
  const a = action.toLowerCase();
  if (a.includes("paystack") || a.includes("payment") || a.includes("provider"))
    return "payment";
  if (a.includes("wallet") || a.includes("topup") || a.includes("voucher"))
    return "wallet";
  if (a.includes("package")) return "package";
  if (a.includes("router") || a.includes("site") || a.includes("bootstrap"))
    return "fleet";
  if (a.includes("member") || a.includes("invite") || a.includes("user"))
    return "users";
  if (a.includes("grace") || a.includes("policy") || a.includes("org"))
    return "policy";
  if (a.includes("login") || a.includes("auth")) return "auth";
  return "other";
}

function actionTone(action: string): string {
  const a = action.toLowerCase();
  if (a.includes("delete") || a.includes("revoke") || a.includes("void"))
    return "text-destructive bg-destructive/10 border-destructive/20";
  if (a.includes("create") || a.includes("invite") || a.includes("topup"))
    return "text-emerald-500 bg-emerald-500/10 border-emerald-500/20";
  if (a.includes("update") || a.includes("patch") || a.includes("rotate"))
    return "text-primary bg-primary/10 border-primary/20";
  return "text-muted-foreground bg-muted/50 border-border";
}

function humanAction(action: string): string {
  return action
    .replace(/[._]/g, " ")
    .replace(/\b\w/g, (c) => c.toUpperCase());
}

function shortId(id?: string | null): string {
  if (!id) return "—";
  if (id.length <= 12) return id;
  return `${id.slice(0, 8)}…${id.slice(-4)}`;
}

function metaRecord(log: AuditLog): Record<string, unknown> {
  const raw = log.metadata ?? log.details;
  if (raw && typeof raw === "object" && !Array.isArray(raw)) return raw;
  return {};
}

function formatMetaValue(value: unknown): string {
  if (value == null) return "—";
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "boolean") return String(value);
  try {
    return JSON.stringify(value);
  } catch {
    return String(value);
  }
}

function summarizeMeta(meta: Record<string, unknown>): string {
  const entries = Object.entries(meta);
  if (entries.length === 0) return "";
  return entries
    .slice(0, 3)
    .map(([k, v]) => `${k.replace(/_/g, " ")} ${formatMetaValue(v)}`)
    .join(" · ");
}

function actorLabel(log: AuditLog): string {
  if (log.actor_name?.trim()) return log.actor_name.trim();
  if (log.actor_email?.trim()) return log.actor_email.trim();
  if (log.actor_agent_name?.trim()) return log.actor_agent_name.trim();
  if (log.actor_type === "system") return "System";
  if (log.actor_type === "agent") return "Agent";
  return log.actor_user_id ? shortId(log.actor_user_id) : "Unknown";
}

function copyText(label: string, value: string) {
  void navigator.clipboard.writeText(value).then(
    () => toast.success(`${label} copied`),
    () => toast.error("Could not copy"),
  );
}

export default function AdminAuditPage() {
  const { token, logout } = useAdminSession();
  const [logs, setLogs] = useState<AuditLog[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [limit, setLimit] = useState(50);
  const [selected, setSelected] = useState<AuditRow | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await authFetch(
        `/v1/orgs/me/audit-logs?limit=${limit}`,
        token,
      );
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const body = await res.json();
      setLogs(body.items ?? []);
    } catch {
      setError("Could not load audit logs.");
    } finally {
      setLoading(false);
    }
  }, [token, limit]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  const rows = useMemo<AuditRow[]>(
    () =>
      logs.map((log) => {
        const meta = metaRecord(log);
        const type = log.entity_type || log.target_type || "system";
        const id = log.entity_id || log.target_id || "";
        return {
          ...log,
          action_family: actionFamily(log.action),
          actor_label: actorLabel(log),
          target_label: id ? `${type} ${id}` : type,
          metadata_text: JSON.stringify(meta),
          metadata_summary: summarizeMeta(meta),
        };
      }),
    [logs],
  );

  return (
    <AdminShell
      title="Audit log"
      subtitle="Immutable record of administrative actions"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">Activity</h2>
            <p className="mt-1 text-sm text-muted-foreground">
              Who did what, when, to which record — with request details for
              support and compliance.
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <select
              className="h-9 rounded-md border border-input bg-background px-2 text-sm"
              value={limit}
              onChange={(e) => setLimit(parseInt(e.target.value, 10))}
              aria-label="Load"
            >
              <option value={25}>25 events</option>
              <option value={50}>50 events</option>
              <option value={100}>100 events</option>
              <option value={200}>200 events</option>
            </select>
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
              <History className="size-4 text-primary" />
              Audit events ({logs.length})
            </CardTitle>
            <CardDescription>
              Search by actor, email, action, target, IP, or details. Open a
              row for the full record.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <DataTable
              columns={cols.columns([
                cols.accessor("created_at", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="When" />
                  ),
                  cell: ({ row }) => {
                    const iso = row.original.created_at;
                    const abs = new Date(iso).toLocaleString();
                    return (
                      <button
                        type="button"
                        className="text-left"
                        onClick={() => setSelected(row.original)}
                      >
                        <time
                          className="block whitespace-nowrap text-sm font-medium"
                          dateTime={iso}
                          title={abs}
                        >
                          {relativeTime(iso)}
                        </time>
                        <span className="block text-[11px] text-muted-foreground">
                          {abs}
                        </span>
                      </button>
                    );
                  },
                }),
                cols.accessor("actor_label", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Actor" />
                  ),
                  cell: ({ row }) => {
                    const log = row.original;
                    return (
                      <button
                        type="button"
                        className="max-w-[16rem] text-left"
                        onClick={() => setSelected(log)}
                      >
                        <span className="block truncate text-sm font-medium">
                          {log.actor_label}
                        </span>
                        <span className="mt-0.5 flex flex-wrap items-center gap-1.5">
                          <Badge variant="outline" className="text-[10px] capitalize">
                            {log.actor_type || "user"}
                          </Badge>
                          {log.actor_email &&
                          log.actor_email !== log.actor_label ? (
                            <span className="truncate text-[11px] text-muted-foreground">
                              {log.actor_email}
                            </span>
                          ) : null}
                        </span>
                      </button>
                    );
                  },
                }),
                cols.accessor("action", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Action" />
                  ),
                  cell: ({ row }) => {
                    const Icon = actionIcon(row.original.action);
                    return (
                      <button
                        type="button"
                        className="flex items-start gap-2 text-left"
                        onClick={() => setSelected(row.original)}
                      >
                        <span
                          className={cn(
                            "mt-0.5 flex size-6 shrink-0 items-center justify-center border",
                            actionTone(row.original.action),
                          )}
                        >
                          <Icon className="size-3" />
                        </span>
                        <span>
                          <span className="block text-sm font-medium">
                            {humanAction(row.original.action)}
                          </span>
                          <span className="block font-mono text-[10px] text-muted-foreground">
                            {row.original.action}
                          </span>
                        </span>
                      </button>
                    );
                  },
                }),
                cols.accessor("target_label", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Target" />
                  ),
                  cell: ({ row }) => {
                    const type =
                      row.original.entity_type ||
                      row.original.target_type ||
                      "system";
                    const id =
                      row.original.entity_id || row.original.target_id || "";
                    return (
                      <button
                        type="button"
                        className="text-left"
                        onClick={() => setSelected(row.original)}
                      >
                        <Badge variant="outline" className="text-[10px]">
                          {type}
                        </Badge>
                        {id ? (
                          <p className="mt-0.5 font-mono text-[10px] text-muted-foreground">
                            {shortId(id)}
                          </p>
                        ) : null}
                      </button>
                    );
                  },
                }),
                cols.accessor("metadata_summary", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Details" />
                  ),
                  cell: ({ row }) => (
                    <button
                      type="button"
                      className="max-w-[18rem] text-left"
                      onClick={() => setSelected(row.original)}
                    >
                      <p className="truncate text-xs text-muted-foreground">
                        {row.original.metadata_summary || "No extra fields"}
                      </p>
                      {row.original.ip ? (
                        <p className="mt-0.5 font-mono text-[10px] text-muted-foreground">
                          {row.original.ip}
                        </p>
                      ) : null}
                    </button>
                  ),
                }),
              ])}
              data={rows}
              loading={loading && logs.length === 0}
              searchKeys={[
                "action",
                "actor_label",
                "actor_email",
                "actor_user_id",
                "entity_type",
                "target_label",
                "ip",
                "metadata_text",
              ]}
              searchPlaceholder="Search actor, email, action, target, IP…"
              facets={[
                {
                  columnId: "action_family",
                  title: "Action",
                  options: [
                    { label: "Payment", value: "payment" },
                    { label: "Wallet", value: "wallet" },
                    { label: "Package", value: "package" },
                    { label: "Fleet", value: "fleet" },
                    { label: "Users", value: "users" },
                    { label: "Policy", value: "policy" },
                    { label: "Auth", value: "auth" },
                    { label: "Other", value: "other" },
                  ],
                },
                {
                  columnId: "actor_type",
                  title: "Actor",
                  options: [
                    { label: "User", value: "user" },
                    { label: "Agent", value: "agent" },
                    { label: "System", value: "system" },
                  ],
                },
              ]}
              getRowId={(log) => log.id}
              emptyMessage="No matching activity. Administrative actions will appear here as your team manages this organization."
            />
          </CardContent>
        </Card>
      </div>

      <Sheet open={!!selected} onOpenChange={(open) => !open && setSelected(null)}>
        <SheetContent side="right" className="flex w-full flex-col sm:max-w-md">
          <SheetHeader className="space-y-1 border-b border-border/40 p-6 pb-4 text-left">
            <SheetTitle className="normal-case tracking-tight">
              {selected ? humanAction(selected.action) : "Event"}
            </SheetTitle>
            <SheetDescription>
              Full audit record. Events are append-only and cannot be edited.
            </SheetDescription>
          </SheetHeader>
          {selected && (
            <div className="flex-1 space-y-5 overflow-y-auto p-6">
              <DetailRow label="When">
                {new Date(selected.created_at).toLocaleString()}
                <span className="ml-2 text-muted-foreground">
                  ({relativeTime(selected.created_at)})
                </span>
              </DetailRow>
              <DetailRow label="Actor">
                <p className="font-medium">{selected.actor_label}</p>
                {selected.actor_email ? (
                  <p className="text-muted-foreground">{selected.actor_email}</p>
                ) : null}
                {selected.actor_agent_name ? (
                  <p className="text-muted-foreground">
                    Agent {selected.actor_agent_name}
                  </p>
                ) : null}
                <p className="mt-1 capitalize text-muted-foreground">
                  Type: {selected.actor_type || "user"}
                </p>
                {selected.actor_user_id ? (
                  <CopyLine label="User ID" value={selected.actor_user_id} />
                ) : null}
              </DetailRow>
              <DetailRow label="Action">
                <p className="font-medium">{humanAction(selected.action)}</p>
                <p className="font-mono text-[11px] text-muted-foreground">
                  {selected.action}
                </p>
              </DetailRow>
              <DetailRow label="Target">
                <p className="capitalize">
                  {selected.entity_type || selected.target_type || "system"}
                </p>
                {(selected.entity_id || selected.target_id) && (
                  <CopyLine
                    label="Target ID"
                    value={selected.entity_id || selected.target_id || ""}
                  />
                )}
              </DetailRow>
              <DetailRow label="Source IP">
                {selected.ip || "Not recorded"}
              </DetailRow>
              <DetailRow label="Event ID">
                <CopyLine label="Event ID" value={selected.id} />
              </DetailRow>
              <div>
                <p className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">
                  Metadata
                </p>
                {Object.keys(metaRecord(selected)).length === 0 ? (
                  <p className="mt-1 text-sm text-muted-foreground">
                    No additional fields
                  </p>
                ) : (
                  <dl className="mt-2 space-y-2">
                    {Object.entries(metaRecord(selected)).map(([k, v]) => (
                      <div key={k} className="rounded-md border bg-muted/40 px-3 py-2">
                        <dt className="text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
                          {k.replace(/_/g, " ")}
                        </dt>
                        <dd className="mt-0.5 break-all font-mono text-xs">
                          {formatMetaValue(v)}
                        </dd>
                      </div>
                    ))}
                  </dl>
                )}
              </div>
            </div>
          )}
        </SheetContent>
      </Sheet>
    </AdminShell>
  );
}

function DetailRow({
  label,
  children,
}: {
  label: string;
  children: ReactNode;
}) {
  return (
    <div>
      <p className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">
        {label}
      </p>
      <div className="mt-1 text-sm">{children}</div>
    </div>
  );
}

function CopyLine({ label, value }: { label: string; value: string }) {
  return (
    <button
      type="button"
      className="mt-1 inline-flex max-w-full items-center gap-1 font-mono text-[11px] text-muted-foreground hover:text-foreground"
      onClick={() => copyText(label, value)}
    >
      <Copy className="size-3 shrink-0" />
      <span className="truncate">{value}</span>
    </button>
  );
}
