"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Activity, Building2, Radio, Ticket } from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformRole, usePlatformSession } from "@/components/platform/use-platform-session";
import { PlatformError, PlatformSkeletonRows } from "@/components/platform/platform-states";
import { Card, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { authFailed, formatWhen, getPlatformStats, message, type PlatformStats } from "@/lib/platform-api";

export default function PlatformDashboardPage() {
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell title="Platform" subtitle="Health of tenants, fleet and recent usage" onLogout={logout}>
      <DashboardContent token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function count(map: Record<string, number> | undefined, ...keys: string[]) {
  if (!map) return 0;
  return keys.reduce((sum, k) => sum + (Number(map[k]) || 0), 0);
}

function DashboardContent({ token, onForbidden }: { token: string; onForbidden: () => void }) {
  const { canWrite } = usePlatformRole();
  const [stats, setStats] = useState<PlatformStats | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    if (!token) return;
    let cancel = false;
    getPlatformStats(token)
      .then((row) => {
        if (cancel) return;
        setStats(row);
        setLoading(false);
      })
      .catch((err: unknown) => {
        if (cancel) return;
        setLoading(false);
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load platform stats."));
      });
    return () => {
      cancel = true;
    };
  }, [token, onForbidden]);

  const orgs = stats?.orgs_by_status ?? {};
  const cards = stats
    ? [
        {
          href: "/platform/organizations",
          label: "Organizations",
          value: Object.values(orgs).reduce((a, b) => a + Number(b || 0), 0),
          detail: `${count(orgs, "active")} active · ${count(orgs, "suspended")} suspended · ${count(orgs, "deleted")} deleted`,
          icon: Building2,
        },
        {
          href: "/platform/fleet",
          label: "Routers",
          value: stats.routers_total,
          detail: `${stats.routers_online} online · ${stats.routers_apply_failed} apply failed`,
          icon: Radio,
        },
        {
          href: "/platform/organizations",
          label: "Vouchers sold",
          value: stats.vouchers_sold_30d,
          detail: `${stats.vouchers_sold_24h} in the last 24 hours`,
          icon: Ticket,
        },
        {
          href: "/platform/health",
          label: "Active sessions",
          value: stats.active_sessions,
          detail: `Computed ${formatWhen(stats.computed_at)}`,
          icon: Activity,
        },
      ]
    : [];

  return (
    <div className="space-y-6">
      {error ? <PlatformError message={error} /> : null}
      {loading && !stats ? <PlatformSkeletonRows rows={2} /> : null}
      {stats ? (
        <>
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            {cards.map((c) => (
              <Link key={c.label} href={c.href} className="block">
                <Card className="h-full transition-colors hover:border-primary/40">
                  <CardHeader>
                    <CardDescription className="flex items-center gap-2">
                      <c.icon className="size-4" aria-hidden />
                      {c.label}
                    </CardDescription>
                    <CardTitle className="font-mono text-2xl tabular-nums">{c.value}</CardTitle>
                    <p className="text-xs text-muted-foreground">{c.detail}</p>
                  </CardHeader>
                </Card>
              </Link>
            ))}
          </div>
          <div className="flex flex-wrap gap-2">
            {canWrite ? (
              <Link href="/platform/organizations/new" className={cn(buttonVariants())}>
                Create organization
              </Link>
            ) : null}
            <Link href="/platform/fleet" className={cn(buttonVariants({ variant: "outline" }))}>
              View fleet
            </Link>
            <Link href="/platform/audit" className={cn(buttonVariants({ variant: "outline" }))}>
              Audit log
            </Link>
            <Link href="/platform/health" className={cn(buttonVariants({ variant: "outline" }))}>
              System health
            </Link>
          </div>
        </>
      ) : null}
    </div>
  );
}
