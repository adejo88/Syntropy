"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import {
  Activity,
  ArrowRight,
  Building2,
  CheckCircle2,
  Plus,
  Radio,
  ShieldAlert,
  Ticket,
  type LucideIcon,
} from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformRole, usePlatformSession } from "@/components/platform/use-platform-session";
import { PlatformError } from "@/components/platform/platform-states";
import { Badge } from "@/components/ui/badge";
import { buttonVariants } from "@/components/ui/button";
import { Card, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { cn } from "@/lib/utils";
import {
  authFailed,
  formatWhen,
  getPlatformHealth,
  getPlatformStats,
  listAudit,
  message,
  type AuditRow,
  type PlatformHealth,
  type PlatformStats,
} from "@/lib/platform-api";

export default function PlatformDashboardPage() {
  const { token, logout } = usePlatformSession();
  const { canWrite } = usePlatformRole();
  return (
    <PlatformShell
      title="Overview"
      subtitle="Counts, then what needs a person"
      onLogout={logout}
      actions={
        canWrite ? (
          <Link href="/platform/organizations/new" className={cn(buttonVariants({ size: "sm" }), "gap-1.5")}>
            <Plus className="size-3.5" />
            New organization
          </Link>
        ) : undefined
      }
    >
      <DashboardContent token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function count(map: Record<string, number> | undefined, ...keys: string[]) {
  if (!map) return 0;
  return keys.reduce((sum, k) => sum + (Number(map[k]) || 0), 0);
}

function DashboardContent({ token, onForbidden }: { token: string; onForbidden: () => void }) {
  const [stats, setStats] = useState<PlatformStats | null>(null);
  const [recentAudit, setRecentAudit] = useState<AuditRow[] | null>(null);
  const [health, setHealth] = useState<PlatformHealth | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    if (!token) return;
    let cancel = false;

    Promise.all([
      getPlatformStats(token),
      listAudit({ limit: 8 }, token).catch(() => ({ items: [], total: 0 })),
      getPlatformHealth(token).catch(() => null),
    ])
      .then(([statsRow, auditPage, healthData]) => {
        if (cancel) return;
        setStats(statsRow);
        setRecentAudit(auditPage.items);
        if (healthData) setHealth(healthData);
        setLoading(false);
      })
      .catch((err: unknown) => {
        if (cancel) return;
        setLoading(false);
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load platform telemetry."));
      });

    return () => {
      cancel = true;
    };
  }, [token, onForbidden]);

  const orgs = stats?.orgs_by_status ?? {};
  const totalOrgs = Object.values(orgs).reduce((a, b) => a + Number(b || 0), 0);
  const activeOrgs = count(orgs, "active");
  const suspendedOrgs = count(orgs, "suspended");
  const deletedOrgs = count(orgs, "deleted");

  const offlineRouters = stats ? Math.max(0, stats.routers_total - stats.routers_online) : 0;
  const pastDue = count(stats?.subscriptions_by_status, "past_due");
  const healthProblems = health
    ? [
        ...(health.db?.status && health.db.status !== "ok" ? [`Database ${health.db.status}`] : []),
        ...health.components.filter((c) => c.status !== "ok").map((c) => `${c.component} ${c.status}`),
      ]
    : [];

  const attention: Array<{ href: string; label: string }> = [];
  if (suspendedOrgs > 0) {
    attention.push({
      href: "/platform/organizations?status=suspended",
      label: `${suspendedOrgs} organization${suspendedOrgs === 1 ? "" : "s"} suspended`,
    });
  }
  if (pastDue > 0) {
    attention.push({
      href: "/platform/organizations?status=past_due",
      label: `${pastDue} subscription${pastDue === 1 ? "" : "s"} past due`,
    });
  }
  if (offlineRouters > 0) {
    attention.push({
      href: "/platform/fleet?status=offline",
      label: `${offlineRouters} router${offlineRouters === 1 ? "" : "s"} offline`,
    });
  }
  if (stats && stats.routers_apply_failed > 0) {
    attention.push({
      href: "/platform/fleet?status=apply_failed",
      label: `${stats.routers_apply_failed} router${stats.routers_apply_failed === 1 ? "" : "s"} failed to apply`,
    });
  }
  if (!loading && !health) {
    attention.push({ href: "/platform/health", label: "Health did not load" });
  }
  for (const problem of healthProblems) {
    attention.push({ href: "/platform/health", label: problem });
  }

  const routerBadge =
    !stats || stats.routers_total === 0
      ? "None enrolled"
      : stats.routers_apply_failed > 0
        ? "Apply failed"
        : offlineRouters > 0
          ? "Offline"
          : "Online";

  return (
    <div className="flex flex-col gap-6">
      {error ? <PlatformError message={error} /> : null}

      {loading && !stats ? (
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          {Array.from({ length: 4 }, (_, i) => (
            <Skeleton key={i} className="h-36" />
          ))}
        </div>
      ) : null}

      {stats ? (
        <>
          <p className="text-sm text-muted-foreground">
            Counts as of {formatWhen(stats.computed_at)}.
            {attention.length === 0 ? " Nothing needs attention." : ""}
          </p>

          {attention.length > 0 ? (
            <Card size="sm">
              <CardHeader className="border-b">
                <CardTitle className="normal-case tracking-tight">Needs attention</CardTitle>
                <CardDescription>Open a row to deal with it.</CardDescription>
              </CardHeader>
              <ul className="divide-y divide-border">
                {attention.map((item) => (
                  <li key={item.href + item.label}>
                    <Link
                      href={item.href}
                      className="flex items-center justify-between gap-3 px-(--card-spacing) py-3 text-sm hover:bg-muted/40"
                    >
                      <span className="inline-flex items-center gap-2">
                        <ShieldAlert className="size-4 text-amber-600 dark:text-amber-400" aria-hidden />
                        {item.label}
                      </span>
                      <ArrowRight className="size-4 text-muted-foreground" aria-hidden />
                    </Link>
                  </li>
                ))}
              </ul>
            </Card>
          ) : null}

          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <MetricCard
              href="/platform/organizations"
              icon={Building2}
              label="Organizations"
              value={String(totalOrgs)}
              detail={`${activeOrgs} active · ${suspendedOrgs} suspended · ${deletedOrgs} deleted`}
              badge={suspendedOrgs > 0 ? "Suspended" : "Clear"}
              badgeVariant={suspendedOrgs > 0 ? "destructive" : "secondary"}
            />
            <MetricCard
              href="/platform/fleet"
              icon={Radio}
              label="Routers"
              value={String(stats.routers_total)}
              detail={
                stats.routers_total === 0
                  ? "No routers enrolled"
                  : `${stats.routers_online} online · ${offlineRouters} offline · ${stats.routers_apply_failed} apply failed`
              }
              badge={routerBadge}
              badgeVariant={routerBadge === "Online" || routerBadge === "None enrolled" ? "secondary" : "destructive"}
            />
            <MetricCard
              href="/platform/revenue"
              icon={Ticket}
              label="Vouchers, 30 days"
              value={stats.vouchers_sold_30d.toLocaleString()}
              detail={`${stats.vouchers_sold_24h.toLocaleString()} in the last 24 hours`}
              badge="Sold"
              badgeVariant="secondary"
            />
            <MetricCard
              href="/platform/fleet"
              icon={Activity}
              label="Open sessions"
              value={stats.active_sessions.toLocaleString()}
              detail="Live RADIUS sessions"
              badge="Live"
              badgeVariant="secondary"
            />
          </div>

          <div className="grid gap-4 lg:grid-cols-3">
            <Card size="sm" className="lg:col-span-2">
              <CardHeader className="border-b">
                <div className="flex items-start justify-between gap-3">
                  <div>
                    <CardTitle className="normal-case tracking-tight">Recent audit</CardTitle>
                    <CardDescription>Latest operator actions</CardDescription>
                  </div>
                  <Link href="/platform/audit" className="inline-flex items-center gap-1 text-sm text-primary hover:underline">
                    Audit
                    <ArrowRight className="size-3.5" aria-hidden />
                  </Link>
                </div>
              </CardHeader>
              {recentAudit && recentAudit.length > 0 ? (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Action</TableHead>
                      <TableHead>Actor</TableHead>
                      <TableHead>Organization</TableHead>
                      <TableHead className="text-right">When</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {recentAudit.map((row) => (
                      <TableRow key={row.id}>
                        <TableCell className="font-mono text-xs">{row.action}</TableCell>
                        <TableCell>{row.actor_email ?? row.actor_type ?? "System"}</TableCell>
                        <TableCell className="text-muted-foreground">{row.org_name ?? "—"}</TableCell>
                        <TableCell className="text-right font-mono text-xs text-muted-foreground">
                          {formatWhen(row.created_at)}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              ) : (
                <p className="px-(--card-spacing) py-8 text-sm text-muted-foreground">No audit events yet.</p>
              )}
            </Card>

            <Card size="sm">
              <CardHeader className="border-b">
                <div className="flex items-start justify-between gap-3">
                  <div>
                    <CardTitle className="normal-case tracking-tight">Health</CardTitle>
                    <CardDescription>Last report from each subsystem</CardDescription>
                  </div>
                  <Link href="/platform/health" className="text-sm text-primary hover:underline">
                    Open
                  </Link>
                </div>
              </CardHeader>
              {health?.components ? (
                <ul className="divide-y divide-border">
                  <li className="flex items-center justify-between px-(--card-spacing) py-3 text-sm">
                    <span>Database</span>
                    <HealthWord status={health.db?.status ?? "unknown"} />
                  </li>
                  {health.components.map((c) => (
                    <li key={c.component} className="flex items-center justify-between px-(--card-spacing) py-3 text-sm">
                      <span className="capitalize">{c.component}</span>
                      <HealthWord status={c.status} />
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="px-(--card-spacing) py-8 text-sm text-muted-foreground">
                  Health did not load. Open Health to retry.
                </p>
              )}
            </Card>
          </div>
        </>
      ) : null}
    </div>
  );
}

function MetricCard({
  href,
  icon: Icon,
  label,
  value,
  detail,
  badge,
  badgeVariant,
}: {
  href: string;
  icon: LucideIcon;
  label: string;
  value: string;
  detail: string;
  badge: string;
  badgeVariant: "default" | "secondary" | "destructive";
}) {
  return (
    <Link
      href={href}
      className="group block h-full rounded-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
    >
      <Card size="sm" className="h-full bg-gradient-to-t from-primary/10 to-card transition-colors group-hover:bg-muted/30">
        <CardHeader>
          <div className="flex items-center justify-between gap-2">
            <span className="flex size-8 items-center justify-center bg-primary/10 text-primary">
              <Icon className="size-4" aria-hidden />
            </span>
            <Badge variant={badgeVariant}>{badge}</Badge>
          </div>
          <CardDescription className="pt-3">{label}</CardDescription>
          <CardTitle className="font-mono text-3xl font-semibold normal-case tracking-tight tabular-nums">{value}</CardTitle>
        </CardHeader>
        <CardFooter className="text-xs text-muted-foreground">{detail}</CardFooter>
      </Card>
    </Link>
  );
}

function HealthWord({ status }: { status: string }) {
  const ok = status === "ok";
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 text-xs font-medium",
        ok ? "text-emerald-600 dark:text-emerald-400" : "text-rose-600 dark:text-rose-400",
      )}
    >
      {ok ? <CheckCircle2 className="size-3.5" aria-hidden /> : <ShieldAlert className="size-3.5" aria-hidden />}
      {ok ? "OK" : status}
    </span>
  );
}
