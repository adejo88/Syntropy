"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import {
  AlertTriangle,
  Building2,
  Check,
  Copy,
  CreditCard,
  ExternalLink,
  LifeBuoy,
  Plus,
  Radio,
  RefreshCw,
  Search,
  ShieldAlert,
  TrendingUp,
  User,
  X,
} from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformRole, usePlatformSession } from "@/components/platform/use-platform-session";
import {
  authFailed,
  formatNaira,
  formatTrialRemaining,
  formatWhen,
  isProtectedOrg,
  listOrgs,
  message,
  purgeDaysLeft,
  type OrgRow,
} from "@/lib/platform-api";
import {
  Card,
  CardAction,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button, buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { Skeleton } from "@/components/ui/skeleton";

type FilterTab = "all" | "active" | "trialing" | "paying" | "operator" | "suspended" | "past_due" | "deleted";

function isFilterTab(value: string | null): value is FilterTab {
  return (
    value === "all" ||
    value === "active" ||
    value === "trialing" ||
    value === "paying" ||
    value === "operator" ||
    value === "suspended" ||
    value === "past_due" ||
    value === "deleted"
  );
}

export default function PlatformOrganizationsPage() {
  const { token, logout } = usePlatformSession();

  return (
    <PlatformShell
      title="Organizations"
      subtitle="Who can sell, who is blocked, and who to open next"
      onLogout={logout}
    >
      <OrganizationsContent
        token={token ?? ""}
        onForbidden={() => logout("Session expired or unauthorized")}
      />
    </PlatformShell>
  );
}

function OrganizationsContent({
  token,
  onForbidden,
}: {
  token: string;
  onForbidden: () => void;
}) {
  const { canWrite } = usePlatformRole();
  const searchParams = useSearchParams();
  const initialTab = searchParams.get("status");
  const [rows, setRows] = useState<OrgRow[] | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [activeTab, setActiveTab] = useState<FilterTab>(isFilterTab(initialTab) ? initialTab : "all");
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const fetchDirectory = useCallback(
    (isRefresh = false) => {
      if (!token) return;
      if (isRefresh) setRefreshing(true);
      else setLoading(true);
      setError(null);

      listOrgs(token)
        .then((orgs) => {
          setRows(orgs);
          setLoading(false);
          setRefreshing(false);
        })
        .catch((err: unknown) => {
          setLoading(false);
          setRefreshing(false);
          if (authFailed(err)) {
            onForbidden();
            return;
          }
          setError(message(err, "Could not load organizations."));
        });
    },
    [token, onForbidden, setRefreshing, setLoading, setError, setRows],
  );

  useEffect(() => {
    const t = window.setTimeout(() => {
      fetchDirectory(false);
    }, 0);
    return () => window.clearTimeout(t);
  }, [fetchDirectory]);

  const copyId = (id: string) => {
    navigator.clipboard.writeText(id);
    setCopiedId(id);
    setTimeout(() => setCopiedId(null), 2000);
  };

  const metrics = useMemo(() => {
    if (!rows) {
      return {
        total: 0,
        active: 0,
        suspended: 0,
        subscribed: 0,
        trialing: 0,
        operator: 0,
        pastDue: 0,
        totalSites: 0,
        totalRouters: 0,
        totalMrrKobo: 0,
      };
    }

    const total = rows.length;
    const active = rows.filter((r) => r.status === "active").length;
    const suspended = rows.filter((r) => r.status === "suspended").length;
    const trialing = rows.filter((r) => r.subscription_status === "trialing").length;
    const pastDue = rows.filter((r) => r.subscription_status === "past_due").length;
    const operator = rows.filter((r) => r.billing_source === "operator").length;
    const subscribed = rows.filter(
      (r) => r.subscription_status === "active" || r.subscription_status === "trialing",
    ).length;
    const totalSites = rows.reduce((sum, r) => sum + (r.sites_count ?? 0), 0);
    const totalRouters = rows.reduce((sum, r) => sum + (r.routers_count ?? 0), 0);
    const totalMrrKobo = rows
      .filter((r) => r.subscription_status === "active" || r.subscription_status === "trialing")
      .reduce((sum, r) => sum + (r.amount_kobo ?? 0), 0);

    return {
      total,
      active,
      suspended,
      subscribed,
      trialing,
      operator,
      pastDue,
      totalSites,
      totalRouters,
      totalMrrKobo,
    };
  }, [rows]);

  const tabCounts = useMemo(() => {
    if (!rows) {
      return {
        all: 0,
        active: 0,
        trialing: 0,
        paying: 0,
        operator: 0,
        suspended: 0,
        past_due: 0,
        deleted: 0,
      };
    }
    return {
      all: rows.length,
      active: rows.filter((r) => r.status === "active").length,
      trialing: rows.filter((r) => r.subscription_status === "trialing").length,
      paying: rows.filter(
        (r) => r.subscription_status === "active" && r.billing_source !== "operator",
      ).length,
      operator: rows.filter((r) => r.billing_source === "operator").length,
      suspended: rows.filter((r) => r.status === "suspended").length,
      past_due: rows.filter((r) => r.subscription_status === "past_due").length,
      deleted: rows.filter((r) => r.status === "deleted" || Boolean(r.deleted_at)).length,
    };
  }, [rows]);

  const filteredRows = useMemo(() => {
    if (!rows) return [];
    return rows.filter((row) => {
      const q = search.trim().toLowerCase();
      const matchesSearch =
        q === "" ||
        row.name.toLowerCase().includes(q) ||
        row.id.toLowerCase().includes(q) ||
        (row.owner_email && row.owner_email.toLowerCase().includes(q)) ||
        (row.owner_name && row.owner_name.toLowerCase().includes(q)) ||
        (row.plan_name && row.plan_name.toLowerCase().includes(q)) ||
        (row.plan_code && row.plan_code.toLowerCase().includes(q));

      let matchesFilter = true;
      if (activeTab === "active") matchesFilter = row.status === "active";
      else if (activeTab === "trialing") matchesFilter = row.subscription_status === "trialing";
      else if (activeTab === "paying") {
        matchesFilter = row.subscription_status === "active" && row.billing_source !== "operator";
      } else if (activeTab === "operator") matchesFilter = row.billing_source === "operator";
      else if (activeTab === "suspended") matchesFilter = row.status === "suspended";
      else if (activeTab === "past_due") matchesFilter = row.subscription_status === "past_due";
      else if (activeTab === "deleted") matchesFilter = row.status === "deleted" || Boolean(row.deleted_at);

      return matchesSearch && matchesFilter;
    });
  }, [rows, search, activeTab]);

  return (
    <div className="space-y-6">
      {/* Page Header */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <p className="max-w-2xl text-sm text-muted-foreground">
          Open a company to see whether it can sell. Suspended is abuse. Past due is billing.
        </p>
        <div className="flex items-center gap-2">
          {canWrite ? (
            <Link
              href="/platform/organizations/new"
              className={cn(buttonVariants({ size: "sm" }), "h-9 px-3 gap-1.5")}
            >
              <Plus className="size-3.5" />
              <span>New organization</span>
            </Link>
          ) : null}
          <Button
            variant="outline"
            size="sm"
            onClick={() => fetchDirectory(true)}
            disabled={loading || refreshing}
            className="h-9 px-3 gap-1.5"
          >
            <RefreshCw
              className={`size-3.5 ${refreshing ? "animate-spin" : ""}`}
            />
            <span>Refresh</span>
          </Button>
        </div>
      </div>

      {/* KPI Summary Cards */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Card>
          <CardHeader>
            <CardDescription>Total Tenants</CardDescription>
            <CardTitle className="font-mono text-2xl font-semibold tabular-nums">
              {loading && !rows ? <Skeleton className="h-8 w-16" /> : metrics.total}
            </CardTitle>
            <CardAction>
              <div className="border border-border/80 bg-muted/60 p-2 text-foreground">
                <Building2 className="size-4" />
              </div>
            </CardAction>
          </CardHeader>
        </Card>

        <Card>
          <CardHeader>
            <CardDescription>Active Subscriptions</CardDescription>
            <CardTitle className="font-mono text-2xl font-semibold tabular-nums text-emerald-500">
              {loading && !rows ? (
                <Skeleton className="h-8 w-16" />
              ) : (
                `${metrics.subscribed} / ${metrics.total}`
              )}
            </CardTitle>
            <CardAction>
              <div className="border border-emerald-500/20 bg-emerald-500/10 p-2 text-emerald-500">
                <CreditCard className="size-4" />
              </div>
            </CardAction>
          </CardHeader>
        </Card>

        <Card>
          <CardHeader>
            <CardDescription>Edge Infrastructure</CardDescription>
            <CardTitle className="font-mono text-xl font-semibold tabular-nums text-primary">
              {loading && !rows ? (
                <Skeleton className="h-8 w-24" />
              ) : (
                `${metrics.totalSites} Sites · ${metrics.totalRouters} Routers`
              )}
            </CardTitle>
            <CardAction>
              <div className="border border-primary/20 bg-primary/10 p-2 text-primary">
                <Radio className="size-4" />
              </div>
            </CardAction>
          </CardHeader>
        </Card>

        <Card>
          <CardHeader>
            <CardDescription>Monthly Run-Rate (MRR)</CardDescription>
            <CardTitle className="font-mono text-2xl font-semibold tabular-nums text-foreground">
              {loading && !rows ? (
                <Skeleton className="h-8 w-24" />
              ) : (
                formatNaira(metrics.totalMrrKobo)
              )}
            </CardTitle>
            <CardAction>
              <div className="border border-border/80 bg-muted/60 p-2 text-foreground">
                <TrendingUp className="size-4" />
              </div>
            </CardAction>
          </CardHeader>
        </Card>
      </div>

      {/* Operational Warnings / Attention Notice */}
      {metrics.suspended > 0 || metrics.pastDue > 0 ? (
        <div className="flex items-center gap-3 border border-amber-500/30 bg-amber-500/10 px-4 py-2.5 text-xs text-amber-500">
          <AlertTriangle className="size-4 shrink-0" />
          <span className="font-medium">
            Attention required: {metrics.suspended} organization{metrics.suspended === 1 ? "" : "s"} suspended
            {metrics.pastDue > 0 ? ` and ${metrics.pastDue} past due` : ""}.
          </span>
          <button
            type="button"
            onClick={() => setActiveTab(metrics.suspended > 0 ? "suspended" : "past_due")}
            className="ml-auto text-sm font-medium underline"
          >
            Show them
          </button>
        </div>
      ) : null}

      {error ? (
        <Alert variant="destructive">
          <ShieldAlert className="size-4" />
          <AlertTitle>Directory Fetch Failed</AlertTitle>
          <AlertDescription className="flex items-center justify-between gap-4 mt-1">
            <span>{error}</span>
            <Button
              variant="outline"
              size="sm"
              onClick={() => fetchDirectory(false)}
              className="border-destructive/40 hover:bg-destructive/10 text-xs shrink-0"
            >
              Retry
            </Button>
          </AlertDescription>
        </Alert>
      ) : null}

      {/* Search and Filter Tabs */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between border-b border-border pb-4">
        <div className="relative flex-1 max-w-md">
          <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 size-4 text-muted-foreground pointer-events-none" />
          <input
            type="text"
            placeholder="Search by company name, owner email, plan code, or UUID…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="w-full border border-input bg-card pl-8 pr-8 py-1.5 text-xs placeholder:text-muted-foreground outline-none transition-colors focus:border-primary"
          />
          {search ? (
            <button
              type="button"
              onClick={() => setSearch("")}
              className="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
            >
              <X className="size-3.5" />
            </button>
          ) : null}
        </div>

        <div className="flex flex-wrap items-center gap-1">
          {(
            [
              { id: "all", label: "All", count: tabCounts.all },
              { id: "active", label: "Active", count: tabCounts.active },
              { id: "trialing", label: "Trialing", count: tabCounts.trialing },
              { id: "paying", label: "Paid", count: tabCounts.paying },
              { id: "operator", label: "Operator", count: tabCounts.operator },
              { id: "suspended", label: "Suspended", count: tabCounts.suspended },
              { id: "past_due", label: "Past due", count: tabCounts.past_due },
              { id: "deleted", label: "Deleted", count: tabCounts.deleted },
            ] as const
          ).map((tab) => {
            const active = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => setActiveTab(tab.id)}
                className={`px-3 py-1.5 text-xs font-semibold uppercase tracking-wider transition-colors border flex items-center gap-1.5 ${
                  active
                    ? "border-primary bg-primary/10 text-primary"
                    : "border-transparent text-muted-foreground hover:text-foreground hover:bg-muted/40"
                }`}
              >
                <span>{tab.label}</span>
                <span className="font-mono text-[10px] opacity-75">
                  ({tab.count})
                </span>
              </button>
            );
          })}
        </div>
      </div>

      {/* Loading Skeleton */}
      {loading && !rows ? (
        <div className="border border-border bg-card p-6 space-y-4">
          <Skeleton className="h-6 w-1/3" />
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </div>
      ) : null}

      {/* Empty State */}
      {!loading && !error && rows && filteredRows.length === 0 ? (
        <div className="border border-border bg-card p-12 text-center space-y-3">
          <Building2 className="mx-auto size-8 text-muted-foreground" />
          <p className="text-sm font-medium text-foreground">
            No organizations found
          </p>
          <p className="text-xs text-muted-foreground max-w-sm mx-auto">
            {search || activeTab !== "all"
              ? "Nothing matches this filter."
              : "No organizations yet."}
          </p>
          {(search || activeTab !== "all") && (
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                setSearch("");
                setActiveTab("all");
              }}
              className="mt-2 text-xs"
            >
              Reset Filters
            </Button>
          )}
        </div>
      ) : null}

      {/* Organizations Directory Table */}
      {!loading && rows && filteredRows.length > 0 ? (
        <div className="border border-border bg-card overflow-x-auto">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="min-w-[240px]">Organization & Owner</TableHead>
                <TableHead>Subscription Tier</TableHead>
                <TableHead>Billing State</TableHead>
                <TableHead>Edge Footprint</TableHead>
                <TableHead>Account Posture</TableHead>
                <TableHead>Registered</TableHead>
                <TableHead className="text-right min-w-[200px]">Actions</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filteredRows.map((org) => {
                const isSuspended = org.status === "suspended";
                const isActive = org.status === "active";
                const isProtected = isProtectedOrg(org.id);
                const subStatus = org.subscription_status ?? "none";
                const isTrialing = subStatus === "trialing";
                const isSubActive = subStatus === "active";
                const isPastDue = subStatus === "past_due";
                const trialRemaining = isTrialing
                  ? formatTrialRemaining(org.trial_ends_at)
                  : "";

                const planTitle = org.plan_name
                  ? org.plan_name
                  : org.plan_code
                    ? org.plan_code
                    : "No Plan";

                const isSoftDeleted = Boolean(org.deleted_at) && !org.purged_at;
                const isPurged = Boolean(org.purged_at);

                return (
                  <TableRow key={org.id} className="group hover:bg-muted/30 transition-colors">
                    <TableCell>
                      <div className="space-y-1">
                        <div className="flex items-center gap-2">
                          <Link
                            href={`/platform/organizations/${org.id}`}
                            className="font-semibold text-foreground hover:text-primary transition-colors inline-flex items-center gap-1.5"
                          >
                            <span>{org.name}</span>
                            <ExternalLink className="size-3 text-muted-foreground opacity-0 group-hover:opacity-100 transition-opacity" />
                          </Link>
                          {isProtected ? (
                            <Badge variant="outline" className="border-amber-500/40 text-amber-500 text-[10px] px-1 py-0">
                              Protected
                            </Badge>
                          ) : null}
                          {isSoftDeleted ? (
                            <Badge variant="outline" className="border-destructive/40 text-destructive text-[10px] px-1 py-0">
                              Restore ({purgeDaysLeft(org.purge_after) ?? "—"}d)
                            </Badge>
                          ) : null}
                          {isPurged ? (
                            <Badge variant="destructive" className="text-[10px] px-1 py-0">
                              Purged
                            </Badge>
                          ) : null}
                        </div>

                        {(org.owner_name || org.owner_email) && (
                          <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                            <User className="size-3 shrink-0 text-muted-foreground/70" />
                            <span className="font-medium text-foreground/80">
                              {org.owner_name || "Owner"}
                            </span>
                            {org.owner_email && (
                              <>
                                <span className="text-border">·</span>
                                <span className="font-mono text-[11px] truncate max-w-[200px]" title={org.owner_email}>
                                  {org.owner_email}
                                </span>
                              </>
                            )}
                          </div>
                        )}

                        <div className="flex items-center gap-1 text-[11px] font-mono text-muted-foreground">
                          <span>{org.id.slice(0, 8)}…{org.id.slice(-4)}</span>
                          <button
                            type="button"
                            onClick={() => copyId(org.id)}
                            className="text-muted-foreground hover:text-foreground p-0.5 transition-colors"
                            title="Copy organization UUID"
                          >
                            {copiedId === org.id ? (
                              <Check className="size-3 text-emerald-500" />
                            ) : (
                              <Copy className="size-3" />
                            )}
                          </button>
                        </div>
                      </div>
                    </TableCell>

                    <TableCell>
                      <div className="space-y-1">
                        <div className="flex items-center gap-1.5">
                          <span className="font-semibold text-xs tracking-wide uppercase">
                            {planTitle}
                          </span>
                          {org.billing_source === "operator" ? (
                            <Badge
                              variant="outline"
                              className="border-primary/40 bg-primary/5 text-primary text-[10px] uppercase font-mono px-1.5 py-0"
                            >
                              Operator
                            </Badge>
                          ) : (
                            <Badge
                              variant="outline"
                              className="border-muted-foreground/30 text-muted-foreground text-[10px] uppercase font-mono px-1.5 py-0"
                            >
                              {org.billing_source ?? "Direct"}
                            </Badge>
                          )}
                        </div>
                        <div className="font-mono text-xs text-muted-foreground">
                          {org.billing_source === "operator"
                            ? "Comped (Internal)"
                            : org.amount_kobo != null
                              ? `${formatNaira(org.amount_kobo)} / mo`
                              : "—"}
                        </div>
                      </div>
                    </TableCell>

                    <TableCell>
                      <div className="space-y-1">
                        {isTrialing ? (
                          <div className="flex items-center gap-1.5">
                            <Badge
                              variant="outline"
                              className="border-amber-500/40 bg-amber-500/10 text-amber-500 text-xs font-mono uppercase"
                            >
                              Trialing
                            </Badge>
                            {trialRemaining && (
                              <span className="font-mono text-[11px] text-amber-500 font-medium">
                                {trialRemaining}
                              </span>
                            )}
                          </div>
                        ) : isSubActive ? (
                          <Badge
                            variant="outline"
                            className="border-emerald-500/40 bg-emerald-500/10 text-emerald-500 text-xs font-mono uppercase"
                          >
                            Active
                          </Badge>
                        ) : isPastDue ? (
                          <Badge
                            variant="destructive"
                            className="text-xs font-mono uppercase"
                          >
                            Past Due
                          </Badge>
                        ) : (
                          <Badge
                            variant="secondary"
                            className="text-xs font-mono uppercase"
                          >
                            {subStatus}
                          </Badge>
                        )}
                      </div>
                    </TableCell>

                    <TableCell>
                      <div className="font-mono text-xs space-y-0.5">
                        <div className="flex items-center gap-1.5 text-foreground">
                          <span className="font-semibold">{org.sites_count ?? 0}</span>
                          <span className="text-muted-foreground">/</span>
                          <span className="text-muted-foreground">
                            {org.max_sites != null ? org.max_sites : "∞"} sites
                          </span>
                        </div>
                        <div className="flex items-center gap-1.5 text-muted-foreground">
                          <span className="font-semibold text-foreground/80">
                            {org.routers_count ?? 0}
                          </span>
                          <span>/</span>
                          <span>
                            {org.max_routers != null ? org.max_routers : "∞"} routers
                          </span>
                        </div>
                      </div>
                    </TableCell>

                    <TableCell>
                      <Badge
                        variant={
                          isActive
                            ? "outline"
                            : isSuspended
                              ? "destructive"
                              : "secondary"
                        }
                        className={
                          isActive
                            ? "border-emerald-500/40 text-emerald-500 uppercase text-xs"
                            : "uppercase text-xs"
                        }
                      >
                        {org.status}
                      </Badge>
                    </TableCell>

                    <TableCell>
                      <span className="font-mono text-xs text-muted-foreground whitespace-nowrap">
                        {formatWhen(org.created_at)}
                      </span>
                    </TableCell>

                    <TableCell className="text-right">
                      <div className="flex items-center justify-end gap-1.5">
                        <Link
                          href={`/platform/organizations/${org.id}`}
                          className={cn(
                            buttonVariants({ variant: "ghost", size: "sm" }),
                            "h-8 px-2 text-sm",
                          )}
                        >
                          Open
                        </Link>
                        <Link
                          href={`/platform/organizations/${org.id}?tab=billing`}
                          className={cn(
                            buttonVariants({ variant: "outline", size: "sm" }),
                            "h-8 px-2 text-sm",
                          )}
                        >
                          Subscription
                        </Link>
                        <Link
                          href={`/platform/organizations/${org.id}?tab=overview&support=1`}
                          className={cn(
                            buttonVariants({ variant: "outline", size: "sm" }),
                            "h-8 px-2 gap-1 text-sm",
                          )}
                        >
                          <LifeBuoy className="size-3" />
                          <span>Support</span>
                        </Link>
                      </div>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </div>
      ) : null}
    </div>
  );
}
