"use client";

import * as React from "react";
import { Area, AreaChart, CartesianGrid, XAxis } from "recharts";
import { authFetch, formatNaira } from "@/lib/api";
import { useIsMobile } from "@/hooks/use-mobile";
import {
  Card,
  CardAction,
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
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  ToggleGroup,
  ToggleGroupItem,
} from "@/components/ui/toggle-group";

const chartConfig = {
  amount: { label: "Earned revenue", color: "var(--primary)" },
} satisfies ChartConfig;

function isoDate(d: Date): string {
  return d.toISOString().slice(0, 10);
}

export function RevenueChart({ token }: { token: string }) {
  const isMobile = useIsMobile();
  const [timeRange, setTimeRange] = React.useState("30d");
  const [rows, setRows] = React.useState<Array<{ date: string; amount: number }>>(
    [],
  );
  const [error, setError] = React.useState<string | null>(null);

  React.useEffect(() => {
    if (!isMobile) return;
    const t = window.setTimeout(() => setTimeRange("7d"), 0);
    return () => window.clearTimeout(t);
  }, [isMobile]);

  React.useEffect(() => {
    const to = new Date();
    const from = new Date();
    from.setDate(to.getDate() - 90);
    const qs = `from=${isoDate(from)}&to=${isoDate(to)}&group_by=day`;
    const t = window.setTimeout(() => {
      void (async () => {
        try {
          const res = await authFetch(`/v1/reports/revenue?${qs}`, token);
          if (!res.ok) {
            setError("Could not load revenue series");
            return;
          }
          const body = await res.json();
          const next = ((body.rows ?? []) as Array<{
            key: string;
            amount_kobo: number;
          }>).map((r) => ({
            date: r.key,
            amount: (r.amount_kobo ?? 0) / 100,
          }));
          setRows(next);
          setError(null);
        } catch {
          setError("Could not reach revenue API");
        }
      })();
    }, 0);
    return () => window.clearTimeout(t);
  }, [token]);

  const filtered = React.useMemo(() => {
    const days = timeRange === "7d" ? 7 : timeRange === "30d" ? 30 : 90;
    const start = new Date();
    start.setDate(start.getDate() - days);
    const startKey = isoDate(start);
    return rows.filter((r) => r.date >= startKey);
  }, [rows, timeRange]);

  return (
    <Card className="@container/card">
      <CardHeader>
        <CardTitle className="normal-case tracking-tight">Earned revenue</CardTitle>
        <CardDescription>
          {error
            ? error
            : timeRange === "7d"
              ? "Last 7 days"
              : timeRange === "30d"
                ? "Last 30 days"
                : "Last 3 months"}
        </CardDescription>
        <CardAction>
          <ToggleGroup
            value={[timeRange]}
            onValueChange={(v) => {
              const next = Array.isArray(v) ? v[0] : v;
              if (next) setTimeRange(next);
            }}
            variant="outline"
            className="hidden *:data-[slot=toggle-group-item]:px-4! @[767px]/card:flex"
          >
            <ToggleGroupItem value="90d">Last 3 months</ToggleGroupItem>
            <ToggleGroupItem value="30d">Last 30 days</ToggleGroupItem>
            <ToggleGroupItem value="7d">Last 7 days</ToggleGroupItem>
          </ToggleGroup>
          <Select
            value={timeRange}
            onValueChange={(v) => {
              if (typeof v === "string") setTimeRange(v);
            }}
            items={[
              { label: "Last 3 months", value: "90d" },
              { label: "Last 30 days", value: "30d" },
              { label: "Last 7 days", value: "7d" },
            ]}
          >
            <SelectTrigger
              className="flex w-40 @[767px]/card:hidden"
              size="sm"
              aria-label="Select range"
            >
              <SelectValue placeholder="Last 30 days" />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                <SelectItem value="90d">Last 3 months</SelectItem>
                <SelectItem value="30d">Last 30 days</SelectItem>
                <SelectItem value="7d">Last 7 days</SelectItem>
              </SelectGroup>
            </SelectContent>
          </Select>
        </CardAction>
      </CardHeader>
      <CardContent className="px-2 pt-4 sm:px-6 sm:pt-6">
        {filtered.length === 0 ? (
          <div className="flex h-[250px] items-center justify-center text-sm text-muted-foreground">
            No earned revenue in this window
          </div>
        ) : (
          <ChartContainer config={chartConfig} className="aspect-auto h-[250px] w-full">
            <AreaChart data={filtered}>
              <defs>
                <linearGradient id="fillRevenue" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="5%" stopColor="var(--primary)" stopOpacity={0.8} />
                  <stop offset="95%" stopColor="var(--primary)" stopOpacity={0.05} />
                </linearGradient>
              </defs>
              <CartesianGrid vertical={false} />
              <XAxis
                dataKey="date"
                tickLine={false}
                axisLine={false}
                tickMargin={8}
                minTickGap={32}
                tickFormatter={(value) => {
                  const date = new Date(value);
                  return date.toLocaleDateString(undefined, {
                    month: "short",
                    day: "numeric",
                  });
                }}
              />
              <ChartTooltip
                cursor={false}
                content={
                  <ChartTooltipContent
                    labelFormatter={(value) =>
                      new Date(String(value)).toLocaleDateString(undefined, {
                        month: "short",
                        day: "numeric",
                      })
                    }
                    formatter={(value) =>
                      formatNaira(Math.round(Number(value) * 100))
                    }
                    indicator="dot"
                  />
                }
              />
              <Area
                dataKey="amount"
                type="natural"
                fill="url(#fillRevenue)"
                stroke="var(--primary)"
              />
            </AreaChart>
          </ChartContainer>
        )}
      </CardContent>
    </Card>
  );
}
