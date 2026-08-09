"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import {
  ChevronDown,
  ChevronRight,
  Filter,
  History,
  KeyRound,
  Loader2,
  Package,
  RefreshCw,
  Search,
  Settings2,
  Shield,
  User,
  Wallet,
  Wifi,
} from "lucide-react";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { authFetch, type AuditLog } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";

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

function dayKey(iso: string): string {
  const d = new Date(iso);
  const today = new Date();
  const yday = new Date();
  yday.setDate(today.getDate() - 1);
  if (d.toDateString() === today.toDateString()) return "Today";
  if (d.toDateString() === yday.toDateString()) return "Yesterday";
  return d.toLocaleDateString(undefined, {
    weekday: "short",
    month: "short",
    day: "numeric",
    year: d.getFullYear() !== today.getFullYear() ? "numeric" : undefined,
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

function shortId(id?: string): string {
  if (!id) return "—";
  if (id.length <= 12) return id;
  return `${id.slice(0, 8)}…${id.slice(-4)}`;
}

export default function AdminAuditPage() {
  const { token, logout } = useAdminSession();
  const [logs, setLogs] = useState<AuditLog[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [typeFilter, setTypeFilter] = useState<string>("all");
  const [limit, setLimit] = useState(50);
  const [expanded, setExpanded] = useState<string | null>(null);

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

  const entityTypeOf = (l: AuditLog) =>
    l.entity_type || l.target_type || "";
  const entityIdOf = (l: AuditLog) => l.entity_id || l.target_id || "";
  const actorOf = (l: AuditLog) => l.actor_user_id || "";
  const metaOf = (l: AuditLog) => l.metadata ?? l.details ?? null;

  const targetTypes = useMemo(() => {
    const set = new Set<string>();
    for (const l of logs) {
      const t = entityTypeOf(l);
      if (t) set.add(t);
    }
    return Array.from(set).sort();
  }, [logs]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return logs.filter((l) => {
      const et = entityTypeOf(l);
      if (typeFilter !== "all" && et !== typeFilter) return false;
      if (!q) return true;
      return (
        l.action.toLowerCase().includes(q) ||
        et.toLowerCase().includes(q) ||
        actorOf(l).toLowerCase().includes(q) ||
        entityIdOf(l).toLowerCase().includes(q) ||
        JSON.stringify(metaOf(l) ?? {}).toLowerCase().includes(q)
      );
    });
  }, [logs, query, typeFilter]);

  const grouped = useMemo(() => {
    const map = new Map<string, AuditLog[]>();
    for (const log of filtered) {
      const key = dayKey(log.created_at);
      const list = map.get(key) ?? [];
      list.push(log);
      map.set(key, list);
    }
    return Array.from(map.entries());
  }, [filtered]);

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
              Who changed keys, packages, wallets, and fleet — for compliance
              and support.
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

        {/* Filters bar */}
        <div className="flex flex-col gap-3 border border-border p-3 sm:flex-row sm:items-end sm:justify-between">
          <div className="flex min-w-0 flex-1 flex-col gap-3 sm:flex-row sm:items-end">
            <div className="min-w-0 flex-1 space-y-1.5">
              <label className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
                Search
              </label>
              <div className="relative">
                <Search className="pointer-events-none absolute left-0 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
                <Input
                  className="pl-6 text-sm"
                  placeholder="Action, actor, target…"
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                />
              </div>
            </div>
            <div className="space-y-1.5">
              <label className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
                Target type
              </label>
              <div className="relative">
                <Filter className="pointer-events-none absolute left-0 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
                <select
                  className="h-10 w-full min-w-[10rem] appearance-none border-0 border-b border-b-input bg-transparent pl-6 pr-2 text-sm outline-none focus:border-b-primary"
                  value={typeFilter}
                  onChange={(e) => setTypeFilter(e.target.value)}
                >
                  <option value="all">All types</option>
                  {targetTypes.map((t) => (
                    <option key={t} value={t}>
                      {t}
                    </option>
                  ))}
                </select>
              </div>
            </div>
            <div className="space-y-1.5">
              <label className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
                Load
              </label>
              <select
                className="h-10 appearance-none border-0 border-b border-b-input bg-transparent pr-6 text-sm outline-none focus:border-b-primary"
                value={limit}
                onChange={(e) => setLimit(parseInt(e.target.value, 10))}
              >
                <option value={25}>25 events</option>
                <option value={50}>50 events</option>
                <option value={100}>100 events</option>
              </select>
            </div>
          </div>
          <p className="text-xs text-muted-foreground sm:pb-2">
            {filtered.length}
            {query || typeFilter !== "all"
              ? ` shown · ${logs.length} loaded`
              : " events"}
          </p>
        </div>

        {error && (
          <Alert variant="destructive">
            <AlertTitle>Error</AlertTitle>
            <AlertDescription className="break-all text-xs">
              {error}
            </AlertDescription>
          </Alert>
        )}

        {loading && logs.length === 0 ? (
          <div className="space-y-3">
            <Skeleton className="h-16 w-full" />
            <Skeleton className="h-16 w-full" />
            <Skeleton className="h-16 w-full" />
          </div>
        ) : filtered.length === 0 ? (
          <div className="flex flex-col items-center justify-center border border-dashed border-border py-16 text-center">
            <History className="mb-3 size-8 text-muted-foreground/50" />
            <p className="text-sm font-medium">No matching activity</p>
            <p className="mt-1 max-w-sm text-xs text-muted-foreground">
              {logs.length === 0
                ? "Administrative actions will appear here as your team manages this organization."
                : "Try a different search or clear filters."}
            </p>
            {(query || typeFilter !== "all") && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="mt-4"
                onClick={() => {
                  setQuery("");
                  setTypeFilter("all");
                }}
              >
                Clear filters
              </Button>
            )}
          </div>
        ) : (
          <div className="space-y-8">
            {grouped.map(([day, dayLogs]) => (
              <section key={day}>
                <h3 className="mb-3 text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  {day}
                </h3>
                <ol className="relative space-y-0 border-l border-border ml-3">
                  {dayLogs.map((log) => {
                    const Icon = actionIcon(log.action);
                    const open = expanded === log.id;
                    const meta = metaOf(log);
                    const hasDetails =
                      meta != null &&
                      typeof meta === "object" &&
                      Object.keys(meta).length > 0;
                    const entityType = entityTypeOf(log) || "system";
                    return (
                      <li key={log.id} className="relative pl-6 pb-5 last:pb-0">
                        <span
                          className={cn(
                            "absolute -left-[13px] top-0 flex size-6 items-center justify-center border",
                            actionTone(log.action),
                          )}
                        >
                          <Icon className="size-3" />
                        </span>
                        <div className="border border-border bg-card/40">
                          <button
                            type="button"
                            className="flex w-full items-start justify-between gap-3 p-3 text-left transition-colors hover:bg-muted/30"
                            onClick={() =>
                              setExpanded(open ? null : log.id)
                            }
                            disabled={!hasDetails}
                          >
                            <div className="min-w-0 flex-1">
                              <div className="flex flex-wrap items-center gap-2">
                                <p className="text-sm font-medium">
                                  {humanAction(log.action)}
                                </p>
                                <Badge
                                  variant="outline"
                                  className="text-[10px]"
                                >
                                  {entityType}
                                </Badge>
                              </div>
                              <p className="mt-1 text-xs text-muted-foreground">
                                <span className="font-mono">
                                  {shortId(actorOf(log) || undefined)}
                                </span>
                                {entityIdOf(log) ? (
                                  <>
                                    {" · "}
                                    target{" "}
                                    <span className="font-mono">
                                      {shortId(entityIdOf(log))}
                                    </span>
                                  </>
                                ) : null}
                              </p>
                            </div>
                            <div className="flex shrink-0 items-center gap-2">
                              <time
                                className="whitespace-nowrap text-[11px] text-muted-foreground"
                                dateTime={log.created_at}
                                title={new Date(
                                  log.created_at,
                                ).toLocaleString()}
                              >
                                {relativeTime(log.created_at)}
                              </time>
                              {hasDetails &&
                                (open ? (
                                  <ChevronDown className="size-4 text-muted-foreground" />
                                ) : (
                                  <ChevronRight className="size-4 text-muted-foreground" />
                                ))}
                            </div>
                          </button>
                          {open && hasDetails && (
                            <div className="border-t border-border bg-muted/20 p-3">
                              <p className="mb-2 text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
                                Metadata
                              </p>
                              <pre className="overflow-x-auto font-mono text-[11px] leading-relaxed text-muted-foreground">
                                {JSON.stringify(meta, null, 2)}
                              </pre>
                              <p className="mt-3 font-mono text-[10px] text-muted-foreground/80">
                                {new Date(log.created_at).toLocaleString()} · id{" "}
                                {log.id}
                              </p>
                            </div>
                          )}
                        </div>
                      </li>
                    );
                  })}
                </ol>
              </section>
            ))}
          </div>
        )}
      </div>
    </AdminShell>
  );
}
