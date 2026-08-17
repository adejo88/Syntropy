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
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { DataTable } from "@/components/data-table/data-table";
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header";
import { createDataTableColumns } from "@/components/data-table/features";

type RevenueRow = {
  key: string;
  amount_kobo: number;
  count: number;
};

const revCols = createDataTableColumns<RevenueRow>();
const expCols = createDataTableColumns<Expense>();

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

  const revenueRows = revenue?.rows ?? [];
  const maxRowAmount = Math.max(1, ...revenueRows.map((r) => r.amount_kobo));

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
            <DataTable
              columns={revCols.columns([
                revCols.accessor("key", {
                  header: ({ column }) => (
                    <DataTableColumnHeader
                      column={column}
                      title={`Key (${groupBy})`}
                    />
                  ),
                  cell: ({ row }) => (
                    <span className="font-mono text-xs">{row.original.key}</span>
                  ),
                }),
                revCols.accessor("count", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Count" />
                  ),
                  cell: ({ row }) => (
                    <span className="font-mono text-xs">{row.original.count}</span>
                  ),
                }),
                revCols.display({
                  id: "share",
                  header: () => "Share",
                  enableSorting: false,
                  cell: ({ row }) => (
                    <div className="h-2 overflow-hidden rounded-full bg-muted">
                      <div
                        className="h-full bg-primary/80"
                        style={{
                          width: `${Math.max(4, (row.original.amount_kobo / maxRowAmount) * 100)}%`,
                        }}
                      />
                    </div>
                  ),
                }),
                revCols.accessor("amount_kobo", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Amount" />
                  ),
                  cell: ({ row }) => (
                    <span className="font-mono text-xs font-semibold text-primary">
                      {formatNaira(row.original.amount_kobo)}
                    </span>
                  ),
                }),
              ])}
              data={revenueRows}
              loading={loading && !revenue}
              searchKeys={["key"]}
              searchPlaceholder="Search revenue key…"
              getRowId={(r) => r.key}
              emptyMessage="No revenue rows for this range / group."
            />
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
            <DataTable
              columns={expCols.columns([
                expCols.accessor("expense_date", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Date" />
                  ),
                  cell: ({ row }) => (
                    <span
                      className={cn(
                        "font-mono text-xs",
                        row.original.voided_at && "opacity-40 line-through",
                      )}
                    >
                      {row.original.expense_date}
                    </span>
                  ),
                }),
                expCols.accessor("category", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Category" />
                  ),
                  cell: ({ row }) => (
                    <Badge
                      variant="outline"
                      className={cn(
                        "capitalize text-[10px]",
                        row.original.voided_at && "opacity-40",
                      )}
                    >
                      {row.original.category.replace(/_/g, " ")}
                    </Badge>
                  ),
                }),
                expCols.accessor("title", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Title / Notes" />
                  ),
                  cell: ({ row }) => (
                    <div
                      className={cn(
                        "font-medium",
                        row.original.voided_at && "opacity-40 line-through",
                      )}
                    >
                      <p>{row.original.title}</p>
                      {row.original.notes ? (
                        <p className="text-[11px] font-normal text-muted-foreground">
                          {row.original.notes}
                        </p>
                      ) : null}
                    </div>
                  ),
                }),
                expCols.accessor("amount_kobo", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Amount (NGN)" />
                  ),
                  cell: ({ row }) => (
                    <span
                      className={cn(
                        "font-mono text-xs font-semibold text-destructive",
                        row.original.voided_at && "opacity-40 line-through",
                      )}
                    >
                      {formatNaira(row.original.amount_kobo)}
                    </span>
                  ),
                }),
                expCols.display({
                  id: "actions",
                  header: () => <div className="text-right">Action</div>,
                  enableSorting: false,
                  enableHiding: false,
                  cell: ({ row }) =>
                    row.original.voided_at ? null : (
                      <div className="text-right">
                        <Button
                          variant="ghost"
                          size="xs"
                          onClick={() => void voidExpense(row.original.id)}
                          className="text-muted-foreground hover:text-destructive"
                        >
                          <Trash2 className="size-3.5" />
                        </Button>
                      </div>
                    ),
                }),
              ])}
              data={expenses}
              loading={loading && expenses.length === 0}
              searchKeys={["title", "category"]}
              searchPlaceholder="Search expense title or category…"
              getRowId={(e) => e.id}
              emptyMessage="No operating expenses recorded yet."
            />
          </CardContent>
        </Card>
      </div>
    </AdminShell>
  );
}
