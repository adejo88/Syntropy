"use client";

import { DollarSign, Radio, TrendingUp, Wallet, Zap } from "lucide-react";
import {
  Card,
  CardAction,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { formatNaira } from "@/lib/api";

export type OverviewTelemetry = {
  revenueKobo: number;
  voucherSalesKobo: number;
  activeEntitlementsCount: number;
  routersTotal: number;
  routersOnline: number;
  provisionedUsers?: number;
  accepts24h?: number;
  rejects24h?: number;
  asOf?: string;
};

export function SectionCards({
  telemetry,
  loading,
}: {
  telemetry: OverviewTelemetry | null;
  loading: boolean;
}) {
  const pending = loading && !telemetry;
  return (
    <div className="grid grid-cols-1 gap-4 *:data-[slot=card]:bg-linear-to-t *:data-[slot=card]:from-primary/5 *:data-[slot=card]:to-card *:data-[slot=card]:shadow-xs @xl/main:grid-cols-2 @5xl/main:grid-cols-4 dark:*:data-[slot=card]:bg-card">
      <Card className="@container/card">
        <CardHeader>
          <CardDescription>Earned Revenue</CardDescription>
          <CardTitle className="font-mono text-2xl font-semibold tabular-nums @[250px]/card:text-3xl">
            {pending ? <Skeleton className="h-8 w-28" /> : formatNaira(telemetry?.revenueKobo ?? 0)}
          </CardTitle>
          <CardAction>
            <div className="rounded-md bg-primary/10 p-1.5 text-primary">
              <DollarSign className="size-4" />
            </div>
          </CardAction>
        </CardHeader>
        <CardFooter className="flex-col items-start gap-1 text-sm">
          <div className="flex items-center gap-1 font-medium text-emerald-500">
            <TrendingUp className="size-3.5" />
            Service delivered this month
          </div>
        </CardFooter>
      </Card>

      <Card className="@container/card">
        <CardHeader>
          <CardDescription>Voucher Card Sales</CardDescription>
          <CardTitle className="font-mono text-2xl font-semibold tabular-nums @[250px]/card:text-3xl">
            {pending ? (
              <Skeleton className="h-8 w-28" />
            ) : (
              formatNaira(telemetry?.voucherSalesKobo ?? 0)
            )}
          </CardTitle>
          <CardAction>
            <div className="rounded-md bg-indigo-500/10 p-1.5 text-indigo-500">
              <Wallet className="size-4" />
            </div>
          </CardAction>
        </CardHeader>
        <CardFooter className="flex-col items-start gap-1 text-sm">
          <div className="flex items-center gap-1 font-medium text-indigo-500">
            <TrendingUp className="size-3.5" />
            Printed cards sold this month
          </div>
        </CardFooter>
      </Card>

      <Card className="@container/card">
        <CardHeader>
          <CardDescription>Active Sessions</CardDescription>
          <CardTitle className="font-mono text-2xl font-semibold tabular-nums @[250px]/card:text-3xl">
            {pending ? (
              <Skeleton className="h-8 w-16" />
            ) : (
              telemetry?.activeEntitlementsCount ?? 0
            )}
          </CardTitle>
          <CardAction>
            <div className="rounded-md bg-amber-500/10 p-1.5 text-amber-500">
              <Zap className="size-4" />
            </div>
          </CardAction>
        </CardHeader>
        <CardFooter className="text-sm text-muted-foreground">
          Live RADIUS accounting
          {telemetry?.provisionedUsers != null ? (
            <span className="ml-1">
              · {telemetry.provisionedUsers} credentials
            </span>
          ) : null}
        </CardFooter>
      </Card>

      <Card className="@container/card">
        <CardHeader>
          <CardDescription>NAS Online</CardDescription>
          <CardTitle className="font-mono text-2xl font-semibold tabular-nums @[250px]/card:text-3xl">
            {pending ? (
              <Skeleton className="h-8 w-20" />
            ) : (
              <>
                {telemetry?.routersOnline ?? 0}
                <span className="ml-1 text-sm font-normal text-muted-foreground">
                  / {telemetry?.routersTotal ?? 0}
                </span>
              </>
            )}
          </CardTitle>
          <CardAction>
            <div className="rounded-md bg-emerald-500/10 p-1.5 text-emerald-500">
              <Radio className="size-4" />
            </div>
          </CardAction>
        </CardHeader>
        <CardFooter className="text-sm text-muted-foreground">
          WireGuard peers
        </CardFooter>
      </Card>
    </div>
  );
}
