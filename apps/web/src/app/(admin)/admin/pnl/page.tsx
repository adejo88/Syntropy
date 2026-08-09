"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import {
  DollarSign,
  Loader2,
  Receipt,
  RefreshCw,
  Trash2,
  TrendingUp,
} from "lucide-react";
import { toast } from "sonner";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import Link from "next/link";
import { CreateExpenseSheet } from "@/components/admin/create-expense-sheet";
import {
  authFetch,
  formatNaira,
  type Expense,
  type PnlReport,
  type RevenueGroupBy,
  type RevenueReport,
} from "@/lib/api";
import { Button, buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

function monthBounds(): { from: string; to: string } {
  const now = new Date();
  const from = new Date(now.getFullYear(), now.getMonth(), 1);
  const to = new Date(now.getFullYear(), now.getMonth() + 1, 0);
  const fmt = (d: Date) => d.toISOString().slice(0, 10);
  return { from: fmt(from), to: fmt(to) };
}

export default function AdminPnLPage() {
  const { token, logout } = useAdminSession();
  const defaults = useMemo(() => monthBounds(), []);
  const [from, setFrom] = useState(defaults.from);
  const [to, setTo] = useState(defaults.to);
  const [groupBy, setGroupBy] = useState<RevenueGroupBy>("day");
  const [pnl, setPnl] = useState<PnlReport | null>(null);
  const [revenue, setRevenue] = useState<RevenueReport | null>(null);
  const [expenses, setExpenses] = useState<Expense[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const qs = `from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`;
      const [pnlRes, expRes, revRes] = await Promise.all([
        authFetch(`/v1/reports/pnl?${qs}`, token),
        authFetch("/v1/expenses", token),
        authFetch(
          `/v1/reports/revenue?${qs}&group_by=${encodeURIComponent(groupBy)}`,
          token,
        ),
      ]);

      if (pnlRes.ok) {
        setPnl(await pnlRes.json());
      } else {
        setPnl(null);
      }
      if (expRes.ok) {
        const expData = await expRes.json();
        setExpenses(expData.items ?? expData ?? []);
      }
      if (revRes.ok) {
        setRevenue(await revRes.json());
      } else {
        setRevenue(null);
      }
    } catch {
      setError("Failed to load P&L financial data.");
    } finally {
      setLoading(false);
    }
  }, [token, from, to, groupBy]);

  useEffect(() => {
    const t = window.setTimeout(() => {
      void loadData();
    }, 0);
    return () => window.clearTimeout(t);
  }, [loadData]);

  const voidExpense = async (expenseId: string) => {
    if (!confirm("Are you sure you want to void this expense?")) return;
    try {
      const res = await authFetch(`/v1/expenses/${expenseId}`, token, {
        method: "DELETE",
      });
      if (res.ok) {
        toast.success("Expense voided");
        void loadData();
      } else {
        toast.error("Could not void expense");
      }
    } catch {
      toast.error("Network error");
    }
  };

  const profitKobo = pnl
    ? (pnl.pnl_kobo ?? pnl.revenue_kobo - pnl.expenses_kobo)
    : 0;
  const marginPct =
    pnl && pnl.revenue_kobo > 0
      ? Math.round((profitKobo / pnl.revenue_kobo) * 100)
      : 0;

  const maxRowAmount = Math.max(
    1,
    ...(revenue?.rows ?? []).map((r) => r.amount_kobo),
  );

  return (
    <AdminShell
      title="Financial P&L & Expenses"
      subtitle="Revenue, OPEX tracking, and Net Profitability"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">
              Financial Performance
            </h2>
            <p className="text-sm text-muted-foreground">
              Gateway + agent top-ups + owner voucher redemptions − expenses.
            </p>
          </div>
          <div className="flex flex-wrap items-end gap-3">
            <div className="space-y-1">
              <Label htmlFor="pnl-from" className="text-xs">
                From
              </Label>
              <Input
                id="pnl-from"
                type="date"
                value={from}
                onChange={(e) => setFrom(e.target.value)}
                className="h-9 w-36"
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="pnl-to" className="text-xs">
                To
              </Label>
              <Input
                id="pnl-to"
                type="date"
                value={to}
                onChange={(e) => setTo(e.target.value)}
                className="h-9 w-36"
              />
            </div>
            <CreateExpenseSheet token={token} onSuccess={() => void loadData()} />
            <Link
              href="/admin/settings?tab=payments"
              className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
            >
              Paystack settings
            </Link>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => void loadData()}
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
            <AlertTitle>Report error</AlertTitle>
            <AlertDescription className="break-all text-xs">
              {error}
            </AlertDescription>
          </Alert>
        )}

        <div className="grid gap-4 sm:grid-cols-4">
          <Card size="sm" className="border-primary/20">
            <CardHeader className="pb-2">
              <CardDescription className="text-xs font-semibold tracking-widest text-muted-foreground uppercase">
                Gross Revenue
              </CardDescription>
              <CardTitle className="text-2xl font-bold font-mono tracking-tight text-foreground">
                {formatNaira(pnl?.revenue_kobo ?? 0)}
              </CardTitle>
              <p className="text-[11px] text-muted-foreground flex items-center gap-1">
                <DollarSign className="size-3 text-primary" />
                Gate {formatNaira(pnl?.gateway_revenue_kobo ?? 0)} · Agent{" "}
                {formatNaira(pnl?.agent_topup_kobo ?? 0)} · Voucher{" "}
                {formatNaira(pnl?.voucher_redeemed_kobo ?? 0)}
              </p>
            </CardHeader>
          </Card>

          <Card size="sm">
            <CardHeader className="pb-2">
              <CardDescription className="text-xs font-semibold tracking-widest text-muted-foreground uppercase">
                Total Expenses
              </CardDescription>
              <CardTitle className="text-2xl font-bold font-mono tracking-tight text-destructive">
                {formatNaira(pnl?.expenses_kobo ?? 0)}
              </CardTitle>
              <p className="text-[11px] text-muted-foreground flex items-center gap-1">
                <Receipt className="size-3 text-destructive" />
                Network OPEX
              </p>
            </CardHeader>
          </Card>

          <Card size="sm" className="border-emerald-500/30 bg-emerald-500/5">
            <CardHeader className="pb-2">
              <CardDescription className="text-xs font-semibold tracking-widest text-emerald-600 dark:text-emerald-400 uppercase">
                Net Profit
              </CardDescription>
              <CardTitle className="text-2xl font-bold font-mono tracking-tight text-emerald-600 dark:text-emerald-400">
                {formatNaira(profitKobo)}
              </CardTitle>
              <p className="text-[11px] text-emerald-600/80 dark:text-emerald-400/80 flex items-center gap-1">
                <TrendingUp className="size-3" />
                Revenue minus OPEX
              </p>
            </CardHeader>
          </Card>

          <Card size="sm">
            <CardHeader className="pb-2">
              <CardDescription className="text-xs font-semibold tracking-widest text-muted-foreground uppercase">
                Profit Margin
              </CardDescription>
              <CardTitle className="text-2xl font-bold font-mono tracking-tight">
                {marginPct}%
              </CardTitle>
              <p className="text-[11px] text-muted-foreground">
                Margin percentage
              </p>
            </CardHeader>
          </Card>
        </div>

        <Card size="sm">
          <CardHeader className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
            <div>
              <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
                <TrendingUp className="size-4 text-primary" />
                Revenue breakdown
              </CardTitle>
              <CardDescription>
                Total{" "}
                <strong className="font-mono text-foreground">
                  {formatNaira(revenue?.total_kobo ?? 0)}
                </strong>
              </CardDescription>
            </div>
            <div className="flex flex-wrap gap-1">
              {(["day", "site", "package", "channel"] as RevenueGroupBy[]).map(
                (g) => (
                  <Button
                    key={g}
                    type="button"
                    size="xs"
                    variant={groupBy === g ? "default" : "outline"}
                    onClick={() => setGroupBy(g)}
                    className="uppercase"
                  >
                    {g}
                  </Button>
                ),
              )}
            </div>
          </CardHeader>
          <CardContent>
            {loading && !revenue ? (
              <Skeleton className="h-24 w-full" />
            ) : !revenue?.rows || revenue.rows.length === 0 ? (
              <p className="text-xs text-muted-foreground py-6 text-center">
                No revenue rows for this range / group.
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Key ({groupBy})</TableHead>
                    <TableHead>Count</TableHead>
                    <TableHead>Share</TableHead>
                    <TableHead className="text-right">Amount</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {revenue.rows.map((row) => (
                    <TableRow key={row.key}>
                      <TableCell className="font-mono text-xs">
                        {row.key}
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        {row.count}
                      </TableCell>
                      <TableCell className="w-[40%]">
                        <div className="h-2 rounded-full bg-muted overflow-hidden">
                          <div
                            className="h-full bg-primary/80"
                            style={{
                              width: `${Math.max(4, (row.amount_kobo / maxRowAmount) * 100)}%`,
                            }}
                          />
                        </div>
                      </TableCell>
                      <TableCell className="text-right font-mono text-xs font-semibold text-primary">
                        {formatNaira(row.amount_kobo)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>

        <Card size="sm">
          <CardHeader>
            <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
              <Receipt className="size-4 text-destructive" />
              Recorded Operating Expenses ({expenses.length})
            </CardTitle>
            <CardDescription>
              Log transit bandwidth, generator fuel, site rent, and maintenance.
            </CardDescription>
          </CardHeader>
          <CardContent>
            {loading && expenses.length === 0 ? (
              <Skeleton className="h-32 w-full" />
            ) : expenses.length === 0 ? (
              <p className="text-xs text-muted-foreground py-6 text-center">
                No operating expenses recorded yet.
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Date</TableHead>
                    <TableHead>Category</TableHead>
                    <TableHead>Title / Notes</TableHead>
                    <TableHead className="text-right">Amount (NGN)</TableHead>
                    <TableHead className="text-right">Action</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {expenses.map((e) => (
                    <TableRow
                      key={e.id}
                      className={e.voided_at ? "opacity-40 line-through" : ""}
                    >
                      <TableCell className="font-mono text-xs">
                        {e.expense_date}
                      </TableCell>
                      <TableCell>
                        <Badge
                          variant="outline"
                          className="capitalize text-[10px]"
                        >
                          {e.category.replace(/_/g, " ")}
                        </Badge>
                      </TableCell>
                      <TableCell className="font-medium">
                        <div>
                          <p>{e.title}</p>
                          {e.notes && (
                            <p className="text-[11px] text-muted-foreground font-normal">
                              {e.notes}
                            </p>
                          )}
                        </div>
                      </TableCell>
                      <TableCell className="text-right font-mono text-xs font-semibold text-destructive">
                        {formatNaira(e.amount_kobo)}
                      </TableCell>
                      <TableCell className="text-right">
                        {!e.voided_at && (
                          <Button
                            variant="ghost"
                            size="xs"
                            onClick={() => void voidExpense(e.id)}
                            className="text-muted-foreground hover:text-destructive"
                          >
                            <Trash2 className="size-3.5" />
                          </Button>
                        )}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      </div>
    </AdminShell>
  );
}
