"use client";

import { useCallback, useEffect, useState } from "react";
import { DollarSign, Loader2, Receipt, RefreshCw, Trash2, TrendingUp } from "lucide-react";
import { toast } from "sonner";
import { AdminLogin } from "@/components/admin/admin-login";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { CreateExpenseSheet } from "@/components/admin/create-expense-sheet";
import { PaystackKeySheet } from "@/components/admin/paystack-key-sheet";
import { authFetch, formatNaira, type Expense, type PnlReport } from "@/lib/api";
import { Button } from "@/components/ui/button";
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

export default function AdminPnLPage() {
  const { token, login, logout, isAuthed } = useAdminSession();
  const [pnl, setPnl] = useState<PnlReport | null>(null);
  const [expenses, setExpenses] = useState<Expense[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [pnlRes, expRes] = await Promise.all([
        authFetch("/v1/reports/pnl", token),
        authFetch("/v1/expenses", token),
      ]);

      if (pnlRes.ok) {
        setPnl(await pnlRes.json());
      }
      if (expRes.ok) {
        const expData = await expRes.json();
        setExpenses(expData.items ?? expData ?? []);
      }
    } catch {
      setError("Failed to load P&L financial data.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    if (!isAuthed) return;
    const t = window.setTimeout(() => {
      void loadData();
    }, 0);
    return () => window.clearTimeout(t);
  }, [isAuthed, loadData]);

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

  if (!isAuthed) {
    return <AdminLogin onSuccess={login} />;
  }

  const profitKobo = pnl ? pnl.pnl_kobo ?? (pnl.revenue_kobo - pnl.expenses_kobo) : 0;
  const marginPct = pnl && pnl.revenue_kobo > 0 ? Math.round((profitKobo / pnl.revenue_kobo) * 100) : 0;

  return (
    <AdminShell
      title="Financial P&L & Expenses"
      subtitle="Revenue, OPEX tracking, and Net Profitability"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">Financial Performance</h2>
            <p className="text-sm text-muted-foreground">
              Gross revenue from Paystack/agents minus operating expenses (bandwidth, diesel, rent).
            </p>
          </div>
          <div className="flex items-center gap-2">
            <CreateExpenseSheet token={token} onSuccess={() => void loadData()} />
            <PaystackKeySheet token={token} onSuccess={() => void loadData()} />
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

        {/* P&L Board Strip */}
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
                Total collections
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

        {/* Expenses Table Card */}
        <Card size="sm">
          <CardHeader>
            <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
              <Receipt className="size-4 text-destructive" />
              Recorded Operating Expenses ({expenses.length})
            </CardTitle>
            <CardDescription>
              Log transit bandwidth, generator fuel, site rent, and maintenance expenses for profit calculation.
            </CardDescription>
          </CardHeader>
          <CardContent>
            {loading && expenses.length === 0 ? (
              <Skeleton className="h-32 w-full" />
            ) : expenses.length === 0 ? (
              <p className="text-xs text-muted-foreground py-6 text-center">
                No operating expenses recorded yet. Click &quot;Log Expense&quot; above to add your bandwidth or fuel cost.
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
                    <TableRow key={e.id} className={e.voided_at ? "opacity-40 line-through" : ""}>
                      <TableCell className="font-mono text-xs">{e.expense_date}</TableCell>
                      <TableCell>
                        <Badge variant="outline" className="capitalize text-[10px]">
                          {e.category.replace(/_/g, " ")}
                        </Badge>
                      </TableCell>
                      <TableCell className="font-medium">
                        <div>
                          <p>{e.title}</p>
                          {e.notes && <p className="text-[11px] text-muted-foreground font-normal">{e.notes}</p>}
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
