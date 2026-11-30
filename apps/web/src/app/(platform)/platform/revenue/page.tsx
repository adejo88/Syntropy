"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import {
  RefreshCw,
  ShieldAlert,
} from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import {
  authFailed,
  formatWhen,
  getRevenueAnalytics,
  message,
  type RevenueAnalytics,
} from "@/lib/platform-api";
import { formatNaira } from "@/lib/platform-api";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";

export default function PlatformRevenuePage() {
  const { token, logout } = usePlatformSession();

  return (
      <PlatformShell
        title="Revenue & Metrics"
        subtitle="Global platform financial performance and subscription analytics"
        onLogout={logout}
      >
        <RevenueContent
          token={token ?? ""}
          onForbidden={() => logout("Session expired or unauthorized")}
        />
      </PlatformShell>
  );
}

function RevenueContent({
  token,
  onForbidden,
}: {
  token: string;
  onForbidden: () => void;
}) {
  const [data, setData] = useState<RevenueAnalytics | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [refreshTick, setRefreshTick] = useState(0);

  useEffect(() => {
    let cancel = false;
    if (!token) return;

    getRevenueAnalytics(token)
      .then((res) => {
        if (!cancel) {
          setData(res);
          setLoading(false);
          setRefreshing(false);
        }
      })
      .catch((err: unknown) => {
        if (cancel) return;
        setLoading(false);
        setRefreshing(false);
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load revenue analytics."));
      });

    return () => {
      cancel = true;
    };
  }, [token, refreshTick, onForbidden]);

  const handleRefresh = () => {
    setRefreshing(true);
    setError(null);
    setRefreshTick((t) => t + 1);
  };

  if (loading && !data) {
    return (
      <div className="space-y-6">
        <div className="flex items-center justify-between">
          <Skeleton className="h-8 w-64" />
          <Skeleton className="h-9 w-28" />
        </div>
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="h-28 w-full" />
          ))}
        </div>
        <Skeleton className="h-64 w-full" />
      </div>
    );
  }

  if (error || !data) {
    return (
      <div className="space-y-6">
        <Alert variant="destructive">
          <ShieldAlert className="size-4" />
          <AlertTitle>Analytics Fetch Failed</AlertTitle>
          <AlertDescription className="flex items-center justify-between gap-4 mt-1">
            <span>{error || "Could not load revenue telemetry data."}</span>
            <Button
              variant="outline"
              size="sm"
              onClick={handleRefresh}
              className="border-destructive/40 hover:bg-destructive/10 text-xs shrink-0"
            >
              Retry
            </Button>
          </AlertDescription>
        </Alert>
      </div>
    );
  }

  return (
    <div className="space-y-8">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h2 className="text-xl font-semibold tracking-tight uppercase">
            Platform Financial Performance
          </h2>
          <p className="mt-1 text-xs text-muted-foreground">
            Aggregate subscription metrics across all tenant organizations.
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          onClick={handleRefresh}
          disabled={refreshing}
          className="h-9 px-3 gap-1.5"
        >
          <RefreshCw
            className={`size-3.5 ${refreshing ? "animate-spin" : ""}`}
          />
          <span>Refresh</span>
        </Button>
      </div>

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Card>
          <CardHeader>
            <CardDescription>Monthly Recurring Revenue (MRR)</CardDescription>
            <CardTitle className="font-mono text-2xl font-semibold tabular-nums text-emerald-500">
              {formatNaira(data.total_mrr_kobo)}
            </CardTitle>
          </CardHeader>
          <CardContent>
            <p className="text-[11px] text-muted-foreground">
              Contracted monthly revenue from active subscriptions
            </p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardDescription>Projected Annual Run-Rate (ARR)</CardDescription>
            <CardTitle className="font-mono text-2xl font-semibold tabular-nums text-primary">
              {formatNaira(data.projected_arr_kobo)}
            </CardTitle>
          </CardHeader>
          <CardContent>
            <p className="text-[11px] text-muted-foreground">
              Annualized run-rate (12 &times; current MRR)
            </p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardDescription>Active Subscriptions</CardDescription>
            <CardTitle className="font-mono text-2xl font-semibold tabular-nums">
              {data.active_subscriptions}
            </CardTitle>
          </CardHeader>
          <CardContent>
            <p className="text-[11px] text-muted-foreground">
              {data.trialing_subscriptions} trialing &middot; {data.past_due_subscriptions} past due
            </p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardDescription>Avg Revenue Per Org (ARPU)</CardDescription>
            <CardTitle className="font-mono text-2xl font-semibold tabular-nums">
              {formatNaira(data.arpu_kobo)}
            </CardTitle>
          </CardHeader>
          <CardContent>
            <p className="text-[11px] text-muted-foreground">
              Across {data.total_organizations} registered tenant organizations
            </p>
          </CardContent>
        </Card>
      </div>

      {/* Plan Breakdown */}
      <Card>
        <CardHeader>
          <CardTitle className="text-base uppercase tracking-wider font-semibold">
            Plan Distribution &amp; MRR Contribution
          </CardTitle>
          <CardDescription>
            Active subscriptions segmented by subscription tier
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Plan</TableHead>
                <TableHead>Interval</TableHead>
                <TableHead>Price</TableHead>
                <TableHead className="text-right">Subscribers</TableHead>
                  <TableHead className="text-right">Paying</TableHead>
                <TableHead className="text-right">Total MRR</TableHead>
                <TableHead className="text-right">Quotas</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.plan_breakdown.map((pb) => (
                <TableRow key={pb.plan_id}>
                  <TableCell className="font-medium font-mono">
                    {pb.code}
                  </TableCell>
                  <TableCell className="text-xs uppercase text-muted-foreground">
                    {pb.interval}
                  </TableCell>
                  <TableCell className="font-mono text-xs">
                    {formatNaira(pb.amount_kobo)}
                  </TableCell>
                  <TableCell className="text-right font-mono text-xs tabular-nums">
                    {pb.subscriber_count}
                  </TableCell>
                  <TableCell className="text-right font-mono">
                    {pb.paying_count}
                  </TableCell>
                  <TableCell className="text-right font-mono text-xs tabular-nums font-semibold text-emerald-500">
                    {formatNaira(pb.total_mrr_kobo)}
                  </TableCell>
                  <TableCell className="text-right font-mono text-[11px] text-muted-foreground">
                    {pb.max_sites} sites &middot; {pb.max_routers} routers
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </CardContent>
      </Card>

      {/* Monthly Trend & Recent Activity */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <Card>
          <CardHeader>
            <CardTitle className="text-base uppercase tracking-wider font-semibold">
              Monthly Revenue Trend
            </CardTitle>
            <CardDescription>Historical monthly billing volume</CardDescription>
          </CardHeader>
          <CardContent>
            {data.monthly_trend.length === 0 ? (
              <p className="text-xs text-muted-foreground py-4 italic">
                No historical trend periods recorded yet.
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Month</TableHead>
                    <TableHead className="text-right">Revenue</TableHead>
                    <TableHead className="text-right">Paying</TableHead>
                    <TableHead className="text-right">Total Tenants</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {data.monthly_trend.map((m) => (
                    <TableRow key={m.month_name}>
                      <TableCell className="font-medium text-xs">
                        {m.month_name}
                      </TableCell>
                      <TableCell className="text-right font-mono text-xs tabular-nums font-semibold text-emerald-500">
                        {formatNaira(m.revenue_kobo)}
                      </TableCell>
                      <TableCell className="text-right font-mono text-xs tabular-nums">
                        {m.paying_count}
                      </TableCell>
                      <TableCell className="text-right font-mono text-xs tabular-nums text-muted-foreground">
                        {m.total_tenants}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-base uppercase tracking-wider font-semibold">
              Recent Billing Activity
            </CardTitle>
            <CardDescription>
              Latest subscription state changes across tenants
            </CardDescription>
          </CardHeader>
          <CardContent>
            {data.recent_activity.length === 0 ? (
              <p className="text-xs text-muted-foreground py-4 italic">
                No recent subscription events recorded.
              </p>
            ) : (
              <div className="space-y-3">
                {data.recent_activity.map((act) => (
                  <div
                    key={`${act.org_id}-${act.updated_at}`}
                    className="flex items-center justify-between border-b border-border/60 pb-2 text-xs"
                  >
                    <div>
                      <Link
                        href={`/platform/organizations/${act.org_id}`}
                        className="font-medium hover:text-primary transition-colors"
                      >
                        {act.org_name}
                      </Link>
                      <div className="flex items-center gap-2 text-[10px] text-muted-foreground font-mono mt-0.5">
                        <span>{act.plan_code}</span>
                        <span>&middot;</span>
                        <span>{formatWhen(act.updated_at)}</span>
                      </div>
                    </div>
                    <div className="text-right">
                      <Badge
                        variant="outline"
                        className={
                          act.status === "active"
                            ? "border-emerald-500/40 text-emerald-600 text-[10px]"
                            : "text-[10px]"
                        }
                      >
                        {act.status}
                      </Badge>
                      <div className="font-mono text-[11px] text-muted-foreground mt-0.5">
                        {formatNaira(act.amount_kobo)}
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
