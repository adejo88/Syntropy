"use client";

import { ArrowRight, CheckCheck, ShieldAlert } from "lucide-react";
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@/components/ui/chart";
import { Skeleton } from "@/components/ui/skeleton";
import type { AuditLog } from "@/lib/api";
import { buildAuditBuckets, type AuditWindow } from "@/lib/audit-volume";

const chartConfig = {
  success: { label: "Success", color: "var(--chart-2)" },
  denied: { label: "Denied", color: "var(--color-amber-500)" },
  failure: { label: "Failed", color: "var(--destructive)" },
} satisfies ChartConfig;

type OverviewRow = AuditLog & { actor_label: string };

export function AuditOverview({
  rows,
  window,
  loading,
  onSelect,
  onReview,
}: {
  rows: OverviewRow[];
  window: AuditWindow;
  loading: boolean;
  onSelect: (row: OverviewRow) => void;
  onReview: () => void;
}) {
  const denied = rows.filter((row) => row.outcome === "denied");
  const counts = {
    success: rows.filter((row) => row.outcome === "success").length,
    denied: denied.length,
    failure: rows.filter((row) => row.outcome === "failure").length,
  };
  const buckets = buildAuditBuckets(rows, window);
  const actorCount = new Set(
    rows.map(
      (row) =>
        row.actor_user_id ||
        row.actor_agent_id ||
        row.actor_device_id ||
        `${row.actor_type}:${row.actor_label}`,
    ),
  ).size;
  const deniedActors = new Set(
    denied.map(
      (row) =>
        row.actor_user_id ||
        row.actor_agent_id ||
        row.actor_device_id ||
        `${row.actor_type}:${row.actor_label}`,
    ),
  ).size;
  const formatTick = (value: number) =>
    new Date(value).toLocaleString(
      undefined,
      window.hours <= 24
        ? { hour: "2-digit", minute: "2-digit", timeZone: "UTC" }
        : { month: "short", day: "numeric", timeZone: "UTC" },
    );

  return (
    <div className="grid min-w-0 gap-4 xl:grid-cols-[minmax(0,1.65fr)_minmax(0,1fr)]">
      <Card size="sm" className="min-w-0 border shadow-none ring-0">
        <CardHeader className="border-b">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <CardTitle className="text-base">Event volume</CardTitle>
              <CardDescription>
                {window.hours <= 1
                  ? "5-minute"
                  : window.hours <= 24
                    ? "Hourly"
                    : window.hours <= 168
                      ? "6-hour"
                      : "Daily"}{" "}
                buckets · UTC
              </CardDescription>
            </div>
            <div className="flex flex-wrap gap-2" aria-label="Event outcomes">
              {Object.entries(counts).map(([key, count]) => (
                <span
                  key={key}
                  className="inline-flex items-center gap-2 text-xs"
                >
                  <span
                    className="size-2 rounded-full"
                    style={{
                      backgroundColor:
                        chartConfig[key as keyof typeof chartConfig].color,
                    }}
                    aria-hidden="true"
                  />
                  {chartConfig[key as keyof typeof chartConfig].label}
                  <span className="font-semibold tabular-nums">
                    {loading ? "—" : count}
                  </span>
                </span>
              ))}
            </div>
          </div>
        </CardHeader>
        <CardContent>
          {loading ? (
            <Skeleton className="h-10 w-44" />
          ) : (
            <div className="mb-5 flex flex-wrap items-baseline gap-x-3 gap-y-1">
              <span className="text-3xl font-semibold tracking-tight tabular-nums">
                {rows.length.toLocaleString()}
              </span>
              <span className="text-sm text-muted-foreground">
                loaded events
              </span>
              <span className="text-xs text-muted-foreground">
                {actorCount} actors ·{" "}
                {rows.length
                  ? ((denied.length / rows.length) * 100).toFixed(1)
                  : "0"}
                % denied
              </span>
            </div>
          )}
          {loading ? (
            <Skeleton className="mt-5 h-52 w-full" />
          ) : rows.length === 0 ? (
            <div className="flex h-52 flex-col items-center justify-center gap-2 text-center">
              <CheckCheck className="size-7 text-muted-foreground" />
              <p className="font-medium">No events in this period</p>
              <p className="text-sm text-muted-foreground">
                Try a longer time range to see earlier activity.
              </p>
            </div>
          ) : (
            <ChartContainer
              config={chartConfig}
              className="h-52 w-full"
              aria-label={`Audit event volume: ${counts.success} successful, ${counts.denied} denied, ${counts.failure} failed events`}
            >
              <BarChart
                data={buckets}
                accessibilityLayer
                barCategoryGap="25%"
                margin={{ left: -20, right: 4, top: 8 }}
              >
                <CartesianGrid vertical={false} strokeDasharray="3 3" />
                <XAxis
                  dataKey="time"
                  tickFormatter={formatTick}
                  minTickGap={36}
                  tickLine={false}
                  axisLine={false}
                  tickMargin={10}
                />
                <YAxis
                  allowDecimals={false}
                  tickLine={false}
                  axisLine={false}
                />
                <ChartTooltip
                  content={
                    <ChartTooltipContent
                      labelFormatter={(_, payload) =>
                        payload?.length
                          ? new Date(
                              Number(payload[0].payload.time),
                            ).toLocaleString(undefined, { timeZone: "UTC" }) +
                            " UTC"
                          : ""
                      }
                    />
                  }
                />
                <Bar
                  dataKey="success"
                  stackId="events"
                  fill="var(--color-success)"
                  maxBarSize={28}
                  isAnimationActive={false}
                />
                <Bar
                  dataKey="denied"
                  stackId="events"
                  fill="var(--color-denied)"
                  maxBarSize={28}
                  isAnimationActive={false}
                />
                <Bar
                  dataKey="failure"
                  stackId="events"
                  fill="var(--color-failure)"
                  maxBarSize={28}
                  isAnimationActive={false}
                />
              </BarChart>
            </ChartContainer>
          )}
        </CardContent>
      </Card>

      <Card size="sm" className="min-w-0 border shadow-none ring-0">
        <CardHeader className="border-b">
          <div className="flex items-center justify-between gap-3">
            <div>
              <CardTitle className="text-base">Denied attempts</CardTitle>
              <CardDescription>
                Recent access and permission denials
              </CardDescription>
            </div>
            <Button
              variant="outline"
              className="min-h-11"
              onClick={onReview}
              disabled={loading || !denied.length}
            >
              View all <ArrowRight className="size-4" />
            </Button>
          </div>
        </CardHeader>
        <CardContent>
          {loading ? (
            <div className="space-y-4">
              {[0, 1, 2, 3].map((i) => (
                <Skeleton key={i} className="h-12 w-full" />
              ))}
            </div>
          ) : (
            <>
              <div className="mb-4 flex items-baseline gap-2">
                <span className="text-3xl font-semibold tracking-tight tabular-nums">
                  {denied.length}
                </span>
                <span className="text-sm text-muted-foreground">
                  denied · {deniedActors} actors
                </span>
              </div>
              {denied.length ? (
                <div className="space-y-1">
                  {denied.slice(0, 4).map((row) => (
                    <Button
                      variant="ghost"
                      key={row.id}
                      type="button"
                      className="h-auto w-full items-start justify-start gap-3 px-0 py-3 text-left font-normal normal-case tracking-normal"
                      onClick={() => onSelect(row)}
                    >
                      <span className="flex size-8 shrink-0 items-center justify-center text-muted-foreground">
                        <ShieldAlert className="size-4" />
                      </span>
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-sm font-medium">
                          {row.actor_label}
                        </span>
                        <span className="block truncate font-mono text-xs text-muted-foreground">
                          {row.action}
                        </span>
                        <span className="block truncate text-xs text-muted-foreground">
                          {row.reason?.replaceAll("_", " ").toLowerCase() ||
                            row.entity_type ||
                            row.target_type ||
                            "Access denied"}
                        </span>
                      </span>
                      <time
                        dateTime={row.created_at}
                        className="shrink-0 pt-0.5 text-xs text-muted-foreground"
                        title={new Date(row.created_at).toLocaleString()}
                      >
                        {new Date(row.created_at).toLocaleDateString(
                          undefined,
                          { month: "short", day: "numeric" },
                        )}
                      </time>
                    </Button>
                  ))}
                </div>
              ) : (
                <div className="flex min-h-40 flex-col items-center justify-center gap-2 text-center">
                  <CheckCheck className="size-7 text-muted-foreground" />
                  <p className="font-medium">No denied attempts</p>
                  <p className="text-sm text-muted-foreground">
                    No denials in the loaded events for this period.
                  </p>
                </div>
              )}
            </>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
