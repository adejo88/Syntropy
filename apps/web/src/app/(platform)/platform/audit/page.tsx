"use client";

import { useEffect, useState, type FormEvent } from "react";
import Link from "next/link";
import {
  Building2,
  Calendar,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  Filter,
  History,
  RefreshCw,
  Search,
  ShieldAlert,
  ShieldCheck,
  User,
  X,
} from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import { usePlatformSearch } from "@/components/platform/use-platform-search";
import { PlatformPager } from "@/components/platform/platform-pager";
import { PlatformEmpty, PlatformError, PlatformSkeletonRows } from "@/components/platform/platform-states";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  authFailed,
  formatWhen,
  listAudit,
  message,
  parsePageParams,
  toISOFromLocal,
  verifyAuditChain,
  type AuditChain,
  type AuditRow,
  type Page,
} from "@/lib/platform-api";
import { cn } from "@/lib/utils";

export default function PlatformAuditPage() {
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell
      title="Audit"
      subtitle="What platform operators did, newest first"
      onLogout={logout}
    >
      <AuditContent token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function AuditContent({ token, onForbidden }: { token: string; onForbidden: () => void }) {
  const { searchParams, setParams } = usePlatformSearch();
  const { limit, offset } = parsePageParams(searchParams);
  const action = searchParams.get("action") ?? "";
  const actor = searchParams.get("actor") ?? "";
  const orgID = searchParams.get("org_id") ?? "";
  const from = searchParams.get("from") ?? "";
  const to = searchParams.get("to") ?? "";
  const [page, setPage] = useState<Page<AuditRow> | null>(null);
  const [chain, setChain] = useState<AuditChain | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [tick, setTick] = useState(0);
  const [openDetailId, setOpenDetailId] = useState<string | null>(null);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [filtersOpen, setFiltersOpen] = useState(false);

  useEffect(() => {
    if (!token) return;
    let cancel = false;
    Promise.all([
      listAudit(
        {
          action: action || undefined,
          actor: actor || undefined,
          org_id: orgID || undefined,
          from: from || undefined,
          to: to || undefined,
          limit,
          offset,
        },
        token,
      ),
      verifyAuditChain(token).catch(() => null),
    ])
      .then(([data, verified]) => {
        if (cancel) return;
        setPage(data);
        if (verified) setChain(verified);
        setLoading(false);
      })
      .catch((err: unknown) => {
        if (cancel) return;
        setLoading(false);
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load the audit log."));
      });
    return () => {
      cancel = true;
    };
  }, [token, action, actor, orgID, from, to, limit, offset, onForbidden, tick]);

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const text = (key: string) => String(form.get(key) ?? "").trim();
    setParams(
      {
        action: text("action") || undefined,
        actor: text("actor") || undefined,
        org_id: text("org_id") || undefined,
        from: toISOFromLocal(String(form.get("from") ?? "")),
        to: toISOFromLocal(String(form.get("to") ?? "")),
      },
      { resetOffset: true },
    );
  }

  const copyMetadata = (id: string, metadata: unknown) => {
    navigator.clipboard.writeText(JSON.stringify(metadata, null, 2));
    setCopiedId(id);
    setTimeout(() => setCopiedId(null), 2000);
  };

  const hasActiveFilters = Boolean(action || actor || orgID || from || to);

  return (
    <div className="space-y-6">
      {/* Header and Chain Badge */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <div className="flex items-center gap-3">
            <h2 className="text-xl font-semibold tracking-tight uppercase">
              Platform Audit Stream
            </h2>
            {chain && (
              <Badge
                variant="outline"
                className={cn(
                  "font-mono text-xs uppercase gap-1.5 py-0.5",
                  chain.ok
                    ? "border-emerald-500/40 text-emerald-500 bg-emerald-500/10"
                    : "border-destructive/40 text-destructive bg-destructive/10",
                )}
              >
                {chain.ok ? (
                  <>
                    <ShieldCheck className="size-3.5 text-emerald-500" />
                    <span>Cryptographic Chain Intact ({chain.total} verified)</span>
                  </>
                ) : (
                  <>
                    <ShieldAlert className="size-3.5 text-destructive" />
                    <span>Chain Integrity Broken ({chain.broken} invalid)</span>
                  </>
                )}
              </Badge>
            )}
          </div>
          <p className="mt-1 text-xs text-muted-foreground max-w-2xl">
            Immutable forensic log of all administrative interventions, plan updates, and tenant lifecycle mutations.
            Entries cannot be altered or purged.
          </p>
        </div>

        <div className="flex items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setFiltersOpen(!filtersOpen)}
            className={cn("h-9 px-3 gap-1.5 text-xs", hasActiveFilters && "border-primary text-primary")}
          >
            <Filter className="size-3.5" />
            <span>Filter Logs</span>
            {hasActiveFilters && (
              <span className="size-2 rounded-full bg-primary" />
            )}
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setTick((n) => n + 1)}
            disabled={loading}
            className="h-9 px-3 gap-1.5 text-xs"
          >
            <RefreshCw className={`size-3.5 ${loading ? "animate-spin" : ""}`} />
            <span>Refresh</span>
          </Button>
        </div>
      </div>

      {/* Filter Drawer / Card */}
      {filtersOpen && (
        <Card className="border-border bg-card">
          <CardHeader className="pb-3">
            <div className="flex items-center justify-between">
              <CardTitle className="text-xs uppercase tracking-wider font-semibold">
                Search &amp; Filter Audit Events
              </CardTitle>
              <button
                type="button"
                onClick={() => setFiltersOpen(false)}
                className="text-muted-foreground hover:text-foreground"
              >
                <X className="size-4" />
              </button>
            </div>
          </CardHeader>
          <CardContent>
            <form className="grid grid-cols-1 gap-3 md:grid-cols-6" onSubmit={onSubmit}>
              <div className="grid gap-1.5 md:col-span-2">
                <Label htmlFor="audit-action" className="text-xs">Action Prefix</Label>
                <Input
                  id="audit-action"
                  name="action"
                  defaultValue={action}
                  placeholder="e.g. platform.org, platform.plan"
                  className="font-mono text-xs"
                  autoComplete="off"
                />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="audit-actor" className="text-xs">Actor ID</Label>
                <Input
                  id="audit-actor"
                  name="actor"
                  defaultValue={actor}
                  placeholder="UUID"
                  className="font-mono text-xs"
                  autoComplete="off"
                />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="audit-org" className="text-xs">Tenant Org ID</Label>
                <Input
                  id="audit-org"
                  name="org_id"
                  defaultValue={orgID}
                  placeholder="UUID"
                  className="font-mono text-xs"
                  autoComplete="off"
                />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="audit-from" className="text-xs">From Date</Label>
                <Input
                  id="audit-from"
                  name="from"
                  type="datetime-local"
                  defaultValue={from ? from.slice(0, 16) : ""}
                  className="text-xs"
                />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="audit-to" className="text-xs">To Date</Label>
                <Input
                  id="audit-to"
                  name="to"
                  type="datetime-local"
                  defaultValue={to ? to.slice(0, 16) : ""}
                  className="text-xs"
                />
              </div>
              <div className="flex items-center gap-2 md:col-span-6 pt-2">
                <Button type="submit" size="sm" className="h-8 text-xs">
                  Apply Filters
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="h-8 text-xs"
                  onClick={() => {
                    setParams(
                      { action: undefined, actor: undefined, org_id: undefined, from: undefined, to: undefined },
                      { resetOffset: true },
                    );
                    setFiltersOpen(false);
                  }}
                >
                  Reset All
                </Button>
              </div>
            </form>
          </CardContent>
        </Card>
      )}

      {error ? <PlatformError message={error} onRetry={() => setTick((n) => n + 1)} /> : null}

      {loading && !page ? <PlatformSkeletonRows /> : null}

      {page && page.items.length === 0 ? (
        <PlatformEmpty>No audit log entries match these search filters.</PlatformEmpty>
      ) : null}

      {page && page.items.length > 0 ? (
        <div className="border border-border bg-card divide-y divide-border">
          {page.items.map((row) => {
            const isOpen = openDetailId === row.id;
            const hasMetadata = Boolean(row.metadata && JSON.stringify(row.metadata) !== "{}");

            return (
              <div key={row.id} className="p-4 transition-colors hover:bg-muted/20">
                <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge variant="outline" className="font-mono text-xs font-semibold uppercase">
                      {row.action}
                    </Badge>
                    {row.outcome && (
                      <Badge
                        variant={row.outcome === "success" ? "outline" : "destructive"}
                        className={
                          row.outcome === "success"
                            ? "border-emerald-500/40 text-emerald-500 text-[10px] uppercase font-mono"
                            : "text-[10px] uppercase font-mono"
                        }
                      >
                        {row.outcome}
                      </Badge>
                    )}
                    {row.entity_type && (
                      <span className="text-xs font-mono text-muted-foreground">
                        {row.entity_type} {row.entity_id ? `(${row.entity_id.slice(0, 8)}…)` : ""}
                      </span>
                    )}
                  </div>

                  <span className="font-mono text-xs text-muted-foreground whitespace-nowrap">
                    {formatWhen(row.created_at)}
                  </span>
                </div>

                <div className="flex flex-wrap items-center gap-3 mt-2 text-xs text-muted-foreground">
                  <div className="flex items-center gap-1.5">
                    <User className="size-3 text-muted-foreground/70" />
                    <span className="text-foreground font-medium">
                      {row.actor_email ?? row.actor_type ?? "system"}
                    </span>
                  </div>

                  {row.org_id && (
                    <>
                      <span className="text-border">·</span>
                      <Link
                        href={`/platform/organizations/${row.org_id}`}
                        className="inline-flex items-center gap-1 text-primary hover:underline font-medium"
                      >
                        <Building2 className="size-3" />
                        <span>{row.org_name ?? row.org_id}</span>
                      </Link>
                    </>
                  )}
                </div>

                {hasMetadata && (
                  <div className="mt-3">
                    <button
                      type="button"
                      onClick={() => setOpenDetailId(isOpen ? null : row.id)}
                      className="inline-flex items-center gap-1 text-xs text-primary font-medium hover:underline"
                    >
                      {isOpen ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}
                      <span>{isOpen ? "Hide Payload" : "View Payload"}</span>
                    </button>

                    {isOpen && (
                      <div className="mt-2 relative">
                        <pre className="overflow-x-auto border border-border bg-muted/40 p-3 text-xs font-mono text-foreground leading-relaxed rounded-none">
                          {JSON.stringify(row.metadata, null, 2)}
                        </pre>
                        <button
                          type="button"
                          onClick={() => copyMetadata(row.id, row.metadata)}
                          className="absolute top-2 right-2 border border-border bg-card p-1 text-muted-foreground hover:text-foreground text-xs"
                          title="Copy JSON Payload"
                        >
                          {copiedId === row.id ? (
                            <Check className="size-3 text-emerald-500" />
                          ) : (
                            <Copy className="size-3" />
                          )}
                        </button>
                      </div>
                    )}
                  </div>
                )}
              </div>
            );
          })}
        </div>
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
    </div>
  );
}
