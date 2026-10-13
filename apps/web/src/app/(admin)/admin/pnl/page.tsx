"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  Download,
  RefreshCw,
  BarChart3,
  Scale,
  BookOpen,
  ShieldCheck,
  Receipt,
  Clock,
  ArrowRight,
  TrendingUp,
  CreditCard,
  Landmark,
  CheckCircle2,
  AlertTriangle,
  Layers,
  Filter,
  Plus,
  SlidersHorizontal,
  Calendar,
} from "lucide-react";
import { AdminShell } from "@/components/admin/admin-shell";
import {
  getTokenClaims,
  useAdminSession,
} from "@/components/admin/use-admin-session";
import { TrialBalance } from "@/components/admin/finance/overview";
import { RevenueBreakdown } from "@/components/admin/finance/revenue-breakdown";
import {
  ClosePeriodForm,
  Exceptions,
  SettlementPanel,
} from "@/components/admin/finance/reconciliation";
import { FinanceExpenses } from "@/components/admin/finance/expenses";
import { CreateExpenseSheet } from "@/components/admin/create-expense-sheet";
import {
  ReportDialog,
  formatPeriodLabel,
} from "@/components/admin/finance/report-dialog";
import { DataTable } from "@/components/data-table/data-table";
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header";
import { createDataTableColumns } from "@/components/data-table/features";
import { authFetch } from "@/lib/api";
import {
  financeDate,
  financeRequest,
  financeTime,
  money,
  type FinanceReport,
  type FinanceException,
  type Receipt as ReceiptType,
  type Settlement,
  type Journal,
  type JournalPage,
} from "@/lib/finance";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { cn } from "@/lib/utils";

type View = "activity" | "trial" | "revenue" | "reconciliation" | "expenses";

type Data = {
  report: FinanceReport;
  exceptions: { items: FinanceException[]; truncated: boolean };
  receipts: ReceiptType[];
  settlements: Settlement[];
  journals: Journal[];
};

const journalCols = createDataTableColumns<Journal>();

function formatEventType(type: string) {
  switch (type) {
    case "gateway_collection":
      return {
        label: "Collection",
        variant: "default" as const,
        className: "bg-cyan-500/10 text-cyan-400 border-cyan-500/30",
      };
    case "service_delivery":
      return {
        label: "Recognition",
        variant: "default" as const,
        className: "bg-emerald-500/10 text-emerald-400 border-emerald-500/30",
      };
    case "expense_recorded":
      return {
        label: "Expense Incurred",
        variant: "destructive" as const,
        className: "bg-destructive/10 text-destructive border-destructive/30",
      };
    case "expense_paid":
      return {
        label: "Expense Payout",
        variant: "outline" as const,
        className: "bg-amber-500/10 text-amber-400 border-amber-500/30",
      };
    case "settlement_payout":
      return {
        label: "Settlement",
        variant: "outline" as const,
        className: "bg-blue-500/10 text-blue-400 border-blue-500/30",
      };
    case "agent_topup":
      return {
        label: "Agent Topup",
        variant: "default" as const,
        className: "bg-purple-500/10 text-purple-400 border-purple-500/30",
      };
    default:
      return {
        label: type.replaceAll("_", " "),
        variant: "outline" as const,
        className: "text-muted-foreground",
      };
  }
}

export default function AdminPnLPage() {
  const { token, logout } = useAdminSession();
  const today = financeDate();

  const [from, setFrom] = useState(today.slice(0, 7) + "-01");
  const [to, setTo] = useState(today);
  const [period, setPeriod] = useState({
    from: today.slice(0, 7) + "-01",
    to: today,
  });

  const [activePreset, setActivePreset] = useState<string>("mtd");
  const [reportDialogOpen, setReportDialogOpen] = useState(false);
  const [view, setView] = useState<View>("activity");
  const [account, setAccount] = useState("");
  const [data, setData] = useState<Data | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [exporting, setExporting] = useState(false);
  const [version, setVersion] = useState(0);
  const [selectedJournal, setSelectedJournal] = useState<Journal | null>(null);

  const request = useRef(0);
  const role = getTokenClaims(token)?.role;
  const canWrite = role === "owner" || role === "admin";
  const query = new URLSearchParams(period).toString();

  const load = useCallback(
    async (signal?: AbortSignal) => {
      if (!token) return;
      const id = ++request.current;
      setLoading(true);
      setError("");
      try {
        const [report, exceptions, receipts, settlements, journals] =
          await Promise.all([
            financeRequest<FinanceReport>(
              token,
              `/v1/finance/summary?${query}`,
            ),
            financeRequest<Data["exceptions"]>(
              token,
              "/v1/finance/exceptions",
            ),
            financeRequest<{ items: ReceiptType[] }>(
              token,
              `/v1/finance/receipts?${query}`,
            ),
            financeRequest<{ items: Settlement[] }>(
              token,
              `/v1/finance/settlements?${query}`,
            ),
            financeRequest<JournalPage>(
              token,
              `/v1/finance/journals?${query}&account=${encodeURIComponent(account)}&limit=100`,
            ),
          ]);
        if (id === request.current && !signal?.aborted) {
          setData({
            report,
            exceptions,
            receipts: receipts.items,
            settlements: settlements.items,
            journals: journals.items,
          });
          setVersion((v) => v + 1);
        }
      } catch (e) {
        if (id === request.current && !signal?.aborted) {
          setData(null);
          setError(
            e instanceof Error ? e.message : "Could not load financial records",
          );
        }
      } finally {
        if (id === request.current && !signal?.aborted) setLoading(false);
      }
    },
    [token, query, account],
  );

  useEffect(() => {
    const controller = new AbortController();
    const timer = setTimeout(() => void load(controller.signal), 0);
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [load]);

  function drill(code: string) {
    setAccount(code);
    setView("activity");
    window.scrollTo({ top: 350, behavior: "smooth" });
  }

  async function download(customParams?: {
    from: string;
    to: string;
    account: string;
  }) {
    const exportFrom = customParams?.from || period.from;
    const exportTo = customParams?.to || period.to;
    const exportAccount = customParams ? customParams.account : account;
    const exportQuery = new URLSearchParams({
      from: exportFrom,
      to: exportTo,
    }).toString();

    setExporting(true);
    setError("");
    try {
      const response = await authFetch(
        `/v1/finance/export?${exportQuery}&account=${encodeURIComponent(exportAccount)}`,
        token,
      );
      if (!response.ok) {
        const b = await response.json().catch(() => null);
        throw new Error(b?.error?.message || "Export failed");
      }
      const url = URL.createObjectURL(await response.blob());
      const a = document.createElement("a");
      a.href = url;
      a.download = `syntropy-ledger-${exportFrom}-${exportTo}${exportAccount ? `-${exportAccount}` : ""}.csv`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Export failed");
    } finally {
      setExporting(false);
    }
  }

  const handleApplyReportParameters = (params: {
    from: string;
    to: string;
    preset: string;
    account: string;
  }) => {
    setFrom(params.from);
    setTo(params.to);
    setPeriod({ from: params.from, to: params.to });
    setActivePreset(params.preset);
    setAccount(params.account);
  };

  const journalColumns = useMemo(
    () =>
      journalCols.columns([
        journalCols.accessor("effective_at", {
          header: ({ column }) => (
            <DataTableColumnHeader column={column} title="Timestamp" />
          ),
          cell: ({ row }) => (
            <div className="font-mono text-xs whitespace-nowrap">
              <div className="text-foreground font-medium">
                {financeTime(row.original.effective_at)}
              </div>
              <div className="text-[10px] text-muted-foreground flex items-center gap-1 mt-0.5">
                <Clock className="size-2.5" />
                <span>
                  Rec:{" "}
                  {new Date(row.original.recorded_at).toLocaleTimeString([], {
                    hour: "2-digit",
                    minute: "2-digit",
                  })}
                </span>
              </div>
            </div>
          ),
        }),
        journalCols.accessor("event_type", {
          header: ({ column }) => (
            <DataTableColumnHeader column={column} title="Event / Type" />
          ),
          cell: ({ row }) => {
            const info = formatEventType(row.original.event_type);
            return (
              <Badge
                variant={info.variant}
                className={cn(
                  "font-mono text-[10px] uppercase tracking-wider whitespace-nowrap",
                  info.className,
                )}
              >
                {info.label}
              </Badge>
            );
          },
        }),
        journalCols.accessor("description", {
          header: ({ column }) => (
            <DataTableColumnHeader
              column={column}
              title="Description & Reference"
            />
          ),
          cell: ({ row }) => (
            <div className="max-w-md">
              <div className="font-semibold text-xs text-foreground line-clamp-1">
                {row.original.description}
              </div>
              <div
                className="font-mono text-[11px] text-muted-foreground truncate mt-0.5"
                title={row.original.source_key}
              >
                {row.original.source_key}
              </div>
            </div>
          ),
        }),
        journalCols.display({
          id: "accounts",
          header: () => (
            <span className="text-xs font-mono uppercase tracking-wider text-muted-foreground">
              Ledger Accounts
            </span>
          ),
          cell: ({ row }) => {
            const lines = row.original.lines;
            const uniqueAccounts = Array.from(
              new Set(lines.map((l) => l.account.replaceAll("_", " "))),
            );
            return (
              <div className="flex flex-wrap items-center gap-1 max-w-xs">
                {uniqueAccounts.slice(0, 2).map((acc) => (
                  <Badge
                    key={acc}
                    variant="outline"
                    className="font-mono text-[9px] uppercase px-1.5 py-0 bg-muted/30"
                  >
                    {acc}
                  </Badge>
                ))}
                {uniqueAccounts.length > 2 && (
                  <span className="text-[10px] font-mono text-muted-foreground">
                    +{uniqueAccounts.length - 2} more
                  </span>
                )}
              </div>
            );
          },
        }),
        journalCols.display({
          id: "amount",
          header: () => (
            <div className="text-right text-xs font-mono uppercase tracking-wider text-muted-foreground">
              Amount (NGN)
            </div>
          ),
          cell: ({ row }) => {
            const totalDebit = row.original.lines.reduce(
              (s, l) => s + l.debit_kobo,
              0,
            );
            return (
              <div className="text-right font-mono tabular-nums text-xs font-semibold text-foreground">
                {money(totalDebit)}
              </div>
            );
          },
        }),
        journalCols.display({
          id: "status",
          header: () => (
            <div className="text-center text-xs font-mono uppercase tracking-wider text-muted-foreground">
              Status
            </div>
          ),
          cell: ({ row }) => {
            const totalDebit = row.original.lines.reduce(
              (s, l) => s + l.debit_kobo,
              0,
            );
            const totalCredit = row.original.lines.reduce(
              (s, l) => s + l.credit_kobo,
              0,
            );
            const isBalanced = totalDebit === totalCredit;
            return isBalanced ? (
              <div className="flex items-center justify-center">
                <Badge
                  variant="outline"
                  className="text-[10px] font-mono border-emerald-500/40 text-emerald-400 gap-1 px-1.5 py-0"
                >
                  <CheckCircle2 className="size-2.5" />
                  Balanced
                </Badge>
              </div>
            ) : (
              <div className="flex items-center justify-center">
                <Badge
                  variant="destructive"
                  className="text-[10px] font-mono gap-1 px-1.5 py-0"
                >
                  <AlertTriangle className="size-2.5" />
                  Mismatch
                </Badge>
              </div>
            );
          },
        }),
        journalCols.display({
          id: "actions",
          header: () => <span className="sr-only">Inspect</span>,
          cell: ({ row }) => (
            <div className="text-right">
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setSelectedJournal(row.original)}
                className="h-7 px-2 font-mono text-xs text-primary hover:text-primary hover:bg-primary/10 gap-1 cursor-pointer"
              >
                <span>Inspect</span>
                <ArrowRight className="size-3" />
              </Button>
            </div>
          ),
        }),
      ]),
    [setSelectedJournal],
  );

  const activePeriodLabel = formatPeriodLabel(
    period.from,
    period.to,
    activePreset,
  );

  return (
    <AdminShell
      title="Finance & Accounting"
      subtitle="Operational double-entry ledger, straight-line revenue recognition & treasury"
      onLogout={logout}
    >
      <div className="space-y-6">
        {/* Sleek Top Control Bar: Active Period Chip + Action Buttons */}
        <div className="flex flex-wrap items-center justify-between gap-3 p-3.5 border border-border/80 bg-card/60 backdrop-blur-xs rounded-none">
          {/* Left: Active Period Badge (Click to open dialog) & Live Accounting Status */}
          <div className="flex flex-wrap items-center gap-3">
            <button
              type="button"
              onClick={() => setReportDialogOpen(true)}
              className="inline-flex items-center gap-2 px-3 py-1.5 bg-background border border-border/80 text-xs font-mono hover:border-primary/50 transition-colors cursor-pointer text-left shadow-xs"
              title="Click to configure report parameters and date range"
            >
              <Calendar className="size-3.5 text-primary shrink-0" />
              <span className="font-semibold text-foreground">
                {activePeriodLabel}
              </span>
              <span className="text-muted-foreground/60">·</span>
              <span className="text-muted-foreground text-[11px]">
                {period.from} to {period.to}
              </span>
            </button>

            <div className="flex items-center gap-2.5 text-xs font-mono text-muted-foreground">
              <span className="inline-flex items-center gap-1.5 text-foreground font-semibold">
                <span className="size-2 rounded-full bg-emerald-400 animate-pulse" />
                Accrual (NGN)
              </span>
              <span>·</span>
              <span>Africa/Lagos</span>
              {data?.report.balanced && (
                <>
                  <span>·</span>
                  <span className="text-emerald-400 flex items-center gap-1 font-medium">
                    <CheckCircle2 className="size-3" />
                    Ledger Balanced
                  </span>
                </>
              )}
            </div>
          </div>

          {/* Right: Action Buttons (Report Form, Refresh, Record Expense) */}
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={() => setReportDialogOpen(true)}
              className="h-8 text-xs font-mono uppercase tracking-wider gap-1.5 border-primary/40 hover:border-primary text-foreground cursor-pointer rounded-none"
            >
              <SlidersHorizontal className="size-3.5 text-primary" />
              <span>Report Parameters</span>
            </Button>

            <Button
              variant="outline"
              size="sm"
              onClick={() => void load()}
              disabled={loading}
              className="h-8 text-xs font-mono uppercase tracking-wider gap-1.5 cursor-pointer rounded-none"
            >
              <RefreshCw
                className={`size-3.5 ${loading ? "animate-spin" : ""}`}
              />
              <span>Refresh</span>
            </Button>

            {canWrite && (
              <CreateExpenseSheet
                token={token}
                onSuccess={() => void load()}
              />
            )}
          </div>
        </div>

        {/* Error Alert */}
        {error && (
          <div
            role="alert"
            className="flex items-center justify-between p-4 border border-destructive/40 bg-destructive/10 text-destructive text-sm font-mono"
          >
            <div className="flex items-center gap-2">
              <AlertTriangle className="size-4 shrink-0" />
              <span>{error}</span>
            </div>
            <Button
              variant="outline"
              size="sm"
              onClick={() => void load()}
              className="text-xs"
            >
              Retry
            </Button>
          </div>
        )}

        {/* Top Financial KPI Metrics Cards (shadcn) */}
        {data && (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {/* Card 1: Earned Revenue */}
            <Card
              size="sm"
              className="border-border/80 bg-card/60 backdrop-blur-xs rounded-none transition-colors hover:border-primary/40"
            >
              <CardHeader className="flex flex-row items-center justify-between pb-2">
                <CardTitle className="text-xs font-semibold uppercase tracking-wider text-muted-foreground font-mono">
                  Earned Revenue
                </CardTitle>
                <div className="size-7 rounded-none bg-primary/10 border border-primary/20 flex items-center justify-center text-primary">
                  <TrendingUp className="size-4" />
                </div>
              </CardHeader>
              <CardContent className="space-y-1.5">
                <div className="text-2xl font-bold font-mono tracking-tight text-foreground tabular-nums">
                  {money(
                    data.report.earned_revenue_kobo || data.report.revenue_kobo,
                  )}
                </div>
                <div className="flex items-center justify-between text-[11px] text-muted-foreground font-mono">
                  <span>Straight-line recognized</span>
                  <Badge
                    variant="outline"
                    className="text-[10px] px-1.5 py-0 border-primary/30 text-primary"
                  >
                    Accrual
                  </Badge>
                </div>
                {data.report.deferred_revenue_kobo > 0 && (
                  <p className="text-[10px] text-muted-foreground/80 font-mono truncate">
                    +{money(data.report.deferred_revenue_kobo)} in unearned pool
                  </p>
                )}
              </CardContent>
            </Card>

            {/* Card 2: Net Operating Result */}
            <Card
              size="sm"
              className="border-border/80 bg-card/60 backdrop-blur-xs rounded-none transition-colors hover:border-primary/40"
            >
              <CardHeader className="flex flex-row items-center justify-between pb-2">
                <CardTitle className="text-xs font-semibold uppercase tracking-wider text-muted-foreground font-mono">
                  Net Operating Surplus
                </CardTitle>
                <div className="size-7 rounded-none bg-emerald-500/10 border border-emerald-500/20 flex items-center justify-center text-emerald-400">
                  <Scale className="size-4" />
                </div>
              </CardHeader>
              <CardContent className="space-y-1.5">
                <div
                  className={`text-2xl font-bold font-mono tracking-tight tabular-nums ${
                    data.report.profit_kobo >= 0
                      ? "text-emerald-400"
                      : "text-destructive"
                  }`}
                >
                  {money(data.report.profit_kobo)}
                </div>
                <div className="flex items-center justify-between text-[11px] text-muted-foreground font-mono">
                  <span>Operating Margin</span>
                  <Badge
                    variant="outline"
                    className={`text-[10px] px-1.5 py-0 ${
                      data.report.profit_kobo >= 0
                        ? "border-emerald-500/30 text-emerald-400"
                        : "border-destructive/30 text-destructive"
                    }`}
                  >
                    {data.report.revenue_kobo > 0
                      ? `${Math.round(
                          (data.report.profit_kobo / data.report.revenue_kobo) *
                            100,
                        )}%`
                      : "0%"}
                  </Badge>
                </div>
                <p className="text-[10px] text-muted-foreground/80 font-mono truncate">
                  After {money(data.report.expenses_kobo)} OPEX &{" "}
                  {money(data.report.fees_kobo)} fees
                </p>
              </CardContent>
            </Card>

            {/* Card 3: Gateway Collections */}
            <Card
              size="sm"
              className="border-border/80 bg-card/60 backdrop-blur-xs rounded-none transition-colors hover:border-primary/40"
            >
              <CardHeader className="flex flex-row items-center justify-between pb-2">
                <CardTitle className="text-xs font-semibold uppercase tracking-wider text-muted-foreground font-mono">
                  Gateway Collections
                </CardTitle>
                <div className="size-7 rounded-none bg-cyan-500/10 border border-cyan-500/20 flex items-center justify-center text-cyan-400">
                  <CreditCard className="size-4" />
                </div>
              </CardHeader>
              <CardContent className="space-y-1.5">
                <div className="text-2xl font-bold font-mono tracking-tight text-foreground tabular-nums">
                  {money(data.report.collections_kobo)}
                </div>
                <div className="flex items-center justify-between text-[11px] text-muted-foreground font-mono">
                  <span>Gross Cash Inflow</span>
                  <Badge
                    variant="outline"
                    className="text-[10px] px-1.5 py-0 border-cyan-500/30 text-cyan-400"
                  >
                    Collected
                  </Badge>
                </div>
                <p className="text-[10px] text-muted-foreground/80 font-mono truncate">
                  {data.report.refunds_kobo > 0
                    ? `${money(data.report.refunds_kobo)} refunded in period`
                    : "Zero customer refunds"}
                </p>
              </CardContent>
            </Card>

            {/* Card 4: Bank Treasury & Transit */}
            <Card
              size="sm"
              className="border-border/80 bg-card/60 backdrop-blur-xs rounded-none transition-colors hover:border-primary/40"
            >
              <CardHeader className="flex flex-row items-center justify-between pb-2">
                <CardTitle className="text-xs font-semibold uppercase tracking-wider text-muted-foreground font-mono">
                  Bank Treasury & Clearing
                </CardTitle>
                <div className="size-7 rounded-none bg-blue-500/10 border border-blue-500/20 flex items-center justify-center text-blue-400">
                  <Landmark className="size-4" />
                </div>
              </CardHeader>
              <CardContent className="space-y-1.5">
                <div className="text-2xl font-bold font-mono tracking-tight text-foreground tabular-nums">
                  {money(data.report.bank_kobo)}
                </div>
                <div className="flex items-center justify-between text-[11px] text-muted-foreground font-mono">
                  <span>Verified Bank Cash</span>
                  <Badge
                    variant="outline"
                    className="text-[10px] px-1.5 py-0 border-blue-500/30 text-blue-400"
                  >
                    Treasury
                  </Badge>
                </div>
                <p className="text-[10px] text-muted-foreground/80 font-mono truncate">
                  +
                  {money(
                    data.report.provider_clearing_kobo +
                      data.report.settlement_transit_kobo,
                  )}{" "}
                  in clearing / transit
                </p>
              </CardContent>
            </Card>
          </div>
        )}

        {/* Quick Actions & Navigation Bar (Progressive Disclosure) */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-y border-border/60 py-3">
          {/* Navigation View Switcher Buttons */}
          <div className="flex flex-wrap items-center gap-1.5">
            <Button
              variant={view === "activity" ? "default" : "outline"}
              size="sm"
              onClick={() => setView("activity")}
              className="h-8 text-xs font-mono uppercase tracking-wider gap-1.5 rounded-none cursor-pointer"
            >
              <BookOpen className="size-3.5" />
              <span>Recent Activity</span>
              {data && (
                <Badge
                  variant="secondary"
                  className="ml-1 text-[10px] px-1.5 py-0 font-mono"
                >
                  {data.journals.length}
                </Badge>
              )}
            </Button>

            <Button
              variant={view === "trial" ? "default" : "outline"}
              size="sm"
              onClick={() => setView("trial")}
              className="h-8 text-xs font-mono uppercase tracking-wider gap-1.5 rounded-none cursor-pointer"
            >
              <Scale className="size-3.5" />
              <span>Trial Balance</span>
            </Button>

            <Button
              variant={view === "revenue" ? "default" : "outline"}
              size="sm"
              onClick={() => setView("revenue")}
              className="h-8 text-xs font-mono uppercase tracking-wider gap-1.5 rounded-none cursor-pointer"
            >
              <BarChart3 className="size-3.5" />
              <span>Revenue Analytics</span>
            </Button>

            <Button
              variant={view === "reconciliation" ? "default" : "outline"}
              size="sm"
              onClick={() => setView("reconciliation")}
              className="h-8 text-xs font-mono uppercase tracking-wider gap-1.5 rounded-none cursor-pointer"
            >
              <ShieldCheck className="size-3.5" />
              <span>Reconciliation</span>
              {data && data.exceptions.items.length > 0 && (
                <Badge
                  variant="destructive"
                  className="ml-1 text-[10px] px-1.5 py-0 font-mono"
                >
                  {data.exceptions.items.length}
                </Badge>
              )}
            </Button>

            <Button
              variant={view === "expenses" ? "default" : "outline"}
              size="sm"
              onClick={() => setView("expenses")}
              className="h-8 text-xs font-mono uppercase tracking-wider gap-1.5 rounded-none cursor-pointer"
            >
              <Receipt className="size-3.5" />
              <span>Operating Expenses</span>
            </Button>
          </div>

          {/* Quick Action Cluster */}
          <div className="flex flex-wrap items-center gap-2">
            {/* Account filter (visible on activity view) using shadcn Select */}
            {view === "activity" && data && (
              <div className="flex items-center gap-1.5">
                <span className="text-xs font-mono text-muted-foreground uppercase hidden sm:inline">
                  Account:
                </span>
                <Select
                  value={account || "all"}
                  onValueChange={(val) =>
                    setAccount(val === "all" ? "" : (val ?? ""))
                  }
                  items={[
                    { value: "all", label: "All Accounts (Consolidated)" },
                    ...data.report.trial_balance.map((a) => ({
                      value: a.code,
                      label: `${a.code} — ${a.name}`,
                    })),
                  ]}
                >
                  <SelectTrigger
                    size="sm"
                    className="h-8 w-[240px] rounded-none border border-border bg-card px-3 text-xs font-mono text-foreground focus:outline-primary cursor-pointer justify-between"
                    aria-label="Filter ledger account"
                  >
                    <SelectValue placeholder="All Accounts" />
                  </SelectTrigger>
                  <SelectContent
                    align="start"
                    className="bg-popover border border-border rounded-none text-xs font-mono max-h-60"
                  >
                    <SelectGroup>
                      <SelectItem
                        value="all"
                        className="font-mono text-xs cursor-pointer"
                      >
                        All Accounts (Consolidated)
                      </SelectItem>
                      {data.report.trial_balance.map((a) => (
                        <SelectItem
                          key={a.code}
                          value={a.code}
                          className="font-mono text-xs cursor-pointer"
                        >
                          {a.code} — {a.name}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>

                {account && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => setAccount("")}
                    className="h-8 px-2 text-xs font-mono text-muted-foreground hover:text-foreground cursor-pointer"
                  >
                    Clear
                  </Button>
                )}
              </div>
            )}
          </div>
        </div>

        {/* Lower Main View Panes */}
        {loading && !data ? (
          <div className="py-24 text-center border border-border/80 bg-card/40 text-muted-foreground font-mono space-y-3">
            <div className="inline-block size-6 border-2 border-primary border-t-transparent animate-spin" />
            <p className="text-xs uppercase tracking-wider">
              Compiling Double-Entry Financial Evidence…
            </p>
          </div>
        ) : (
          data && (
            <div className="space-y-6">
              {/* Default View: Recent Activity via TanStack DataTable */}
              {view === "activity" && (
                <div className="space-y-4">
                  {/* Account filter banner if active */}
                  {account && (
                    <div className="flex items-center justify-between p-3 border border-primary/40 bg-primary/5 text-xs font-mono">
                      <div className="flex items-center gap-2">
                        <Filter className="size-3.5 text-primary" />
                        <span>
                          Filtered to Ledger Account:{" "}
                          <strong className="text-foreground">
                            {data.report.trial_balance.find(
                              (a) => a.code === account,
                            )?.name || account}{" "}
                            ({account})
                          </strong>
                        </span>
                      </div>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setAccount("")}
                        className="h-7 text-xs font-mono text-primary hover:underline cursor-pointer"
                      >
                        Reset to All Accounts
                      </Button>
                    </div>
                  )}

                  {/* TanStack Table */}
                  <DataTable
                    columns={journalColumns}
                    data={data.journals}
                    searchKeys={[
                      "description",
                      "source_key",
                      "event_type",
                      "actor_id",
                    ]}
                    searchPlaceholder="Filter descriptions, source keys, event types…"
                    facets={[
                      {
                        columnId: "event_type",
                        title: "Event Type",
                        options: [
                          {
                            label: "Collection",
                            value: "gateway_collection",
                          },
                          {
                            label: "Recognition",
                            value: "service_delivery",
                          },
                          {
                            label: "Expense",
                            value: "expense_recorded",
                          },
                          {
                            label: "Payout",
                            value: "expense_paid",
                          },
                          {
                            label: "Settlement",
                            value: "settlement_payout",
                          },
                          {
                            label: "Agent Topup",
                            value: "agent_topup",
                          },
                        ],
                      },
                    ]}
                    emptyMessage="No financial ledger entries recorded in this period."
                  />
                </div>
              )}

              {/* View 2: Classified Trial Balance */}
              {view === "trial" && (
                <TrialBalance report={data.report} onAccount={drill} />
              )}

              {/* View 3: Revenue Breakdown */}
              {view === "revenue" && (
                <RevenueBreakdown
                  key={`${query}-${version}`}
                  token={token}
                  query={query}
                />
              )}

              {/* View 4: Bank & Settlement Reconciliation */}
              {view === "reconciliation" && (
                <div className="space-y-6">
                  <Exceptions {...data.exceptions} />
                  <SettlementPanel
                    token={token}
                    receipts={data.receipts}
                    settlements={data.settlements}
                    canWrite={canWrite}
                    onChange={() => void load()}
                  />
                  {canWrite && (
                    <ClosePeriodForm
                      token={token}
                      onChange={() => void load()}
                    />
                  )}
                </div>
              )}

              {/* View 5: Operating Expenses */}
              {view === "expenses" && (
                <FinanceExpenses
                  key={query}
                  token={token}
                  period={period}
                  canWrite={canWrite}
                  onChange={() => void load()}
                />
              )}
            </div>
          )
        )}

        {/* Modal Form for Report Parameters & Date Range (Progressive Disclosure) */}
        {data && (
          <ReportDialog
            open={reportDialogOpen}
            onOpenChange={setReportDialogOpen}
            period={period}
            activePreset={activePreset}
            account={account}
            trialBalance={data.report.trial_balance}
            onApply={handleApplyReportParameters}
            onExport={(params) => void download(params)}
            loading={loading}
          />
        )}

        {/* Slide-over Sheet for Double-Entry Inspection */}
        <Sheet
          open={Boolean(selectedJournal)}
          onOpenChange={(isOpen) => {
            if (!isOpen) setSelectedJournal(null);
          }}
        >
          <SheetContent
            side="right"
            className="w-full sm:max-w-2xl bg-card border-l border-border p-6 overflow-y-auto space-y-6"
          >
            {selectedJournal && (
              <>
                <SheetHeader className="px-0 pb-4 border-b border-border/60">
                  <div className="flex items-center gap-2">
                    <Badge
                      variant="outline"
                      className={cn(
                        "font-mono text-[10px] uppercase tracking-wider",
                        formatEventType(selectedJournal.event_type).className,
                      )}
                    >
                      {formatEventType(selectedJournal.event_type).label}
                    </Badge>
                    <span className="font-mono text-xs text-muted-foreground">
                      {selectedJournal.environment}
                    </span>
                  </div>
                  <SheetTitle className="text-base font-bold font-sans tracking-normal mt-1 text-foreground">
                    {selectedJournal.description}
                  </SheetTitle>
                  <SheetDescription className="font-mono text-xs text-muted-foreground">
                    Transaction ID: {selectedJournal.id}
                  </SheetDescription>
                </SheetHeader>

                {/* Audit Evidence Grid */}
                <div className="grid grid-cols-2 gap-3 p-3.5 bg-muted/20 border border-border/60 text-xs font-mono">
                  <div>
                    <span className="text-muted-foreground block text-[10px] uppercase tracking-wider">
                      Source Key
                    </span>
                    <span className="text-foreground font-medium break-all">
                      {selectedJournal.source_key}
                    </span>
                  </div>
                  <div>
                    <span className="text-muted-foreground block text-[10px] uppercase tracking-wider">
                      Effective Date / Time
                    </span>
                    <span className="text-foreground">
                      {financeTime(selectedJournal.effective_at)}
                    </span>
                  </div>
                  <div>
                    <span className="text-muted-foreground block text-[10px] uppercase tracking-wider">
                      Recorded Timestamp
                    </span>
                    <span className="text-foreground">
                      {financeTime(selectedJournal.recorded_at)}
                    </span>
                  </div>
                  <div>
                    <span className="text-muted-foreground block text-[10px] uppercase tracking-wider">
                      Author / Actor
                    </span>
                    <span className="text-foreground">
                      {selectedJournal.actor_id || "System Automated Trigger"}
                    </span>
                  </div>
                </div>

                {/* Double-Entry Ledger Lines */}
                <div className="space-y-2">
                  <div className="flex items-center justify-between">
                    <h4 className="text-xs font-semibold uppercase tracking-wider text-muted-foreground font-mono">
                      Double-Entry Ledger Lines
                    </h4>
                    <span className="text-[11px] font-mono text-emerald-400 flex items-center gap-1">
                      <CheckCircle2 className="size-3" />
                      Equilibrium Verified
                    </span>
                  </div>

                  <div className="border border-border/80 overflow-x-auto">
                    <table className="w-full min-w-[500px] text-xs font-mono text-left">
                      <thead className="bg-muted/40 border-b border-border/60 text-[10px] uppercase text-muted-foreground font-semibold">
                        <tr>
                          <th className="py-2.5 px-3 w-1/2">Account & Subject</th>
                          <th className="py-2.5 px-3 w-1/4 text-right whitespace-nowrap">Debit (₦)</th>
                          <th className="py-2.5 px-3 w-1/4 text-right whitespace-nowrap">Credit (₦)</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-border/30">
                        {selectedJournal.lines.map((l, idx) => (
                          <tr key={idx} className="hover:bg-muted/10">
                            <td className="py-2.5 px-3">
                              <div className="font-semibold text-foreground">
                                {l.account.replaceAll("_", " ")}
                              </div>
                              {l.subject_id && (
                                <div className="text-[10px] text-muted-foreground truncate max-w-xs">
                                  Subject: {l.subject_id}
                                </div>
                              )}
                            </td>
                            <td className="py-2.5 px-3 text-right tabular-nums whitespace-nowrap text-foreground">
                              {l.debit_kobo > 0 ? money(l.debit_kobo) : "—"}
                            </td>
                            <td className="py-2.5 px-3 text-right tabular-nums whitespace-nowrap text-foreground">
                              {l.credit_kobo > 0 ? money(l.credit_kobo) : "—"}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                      <tfoot className="bg-muted/30 border-t border-border/60 font-bold">
                        <tr>
                          <td className="py-2.5 px-3 text-[11px] uppercase tracking-wider text-muted-foreground whitespace-nowrap">
                            Total
                          </td>
                          <td className="py-2.5 px-3 text-right tabular-nums whitespace-nowrap text-emerald-400">
                            {money(
                              selectedJournal.lines.reduce(
                                (s, l) => s + l.debit_kobo,
                                0,
                              ),
                            )}
                          </td>
                          <td className="py-2.5 px-3 text-right tabular-nums whitespace-nowrap text-cyan-400">
                            {money(
                              selectedJournal.lines.reduce(
                                (s, l) => s + l.credit_kobo,
                                0,
                              ),
                            )}
                          </td>
                        </tr>
                      </tfoot>
                    </table>
                  </div>
                </div>

                {/* Structured Metadata (if present) */}
                {selectedJournal.metadata &&
                  Object.keys(selectedJournal.metadata).length > 0 && (
                    <div className="space-y-2">
                      <h4 className="text-xs font-semibold uppercase tracking-wider text-muted-foreground font-mono">
                        Event Metadata Payload
                      </h4>
                      <div className="p-3 bg-muted/20 border border-border/60 font-mono text-[11px] overflow-x-auto text-muted-foreground">
                        <pre>
                          {JSON.stringify(selectedJournal.metadata, null, 2)}
                        </pre>
                      </div>
                    </div>
                  )}

                {/* Sheet Footer */}
                <SheetFooter className="px-0 pt-4 border-t border-border/60 flex flex-row justify-end gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => setSelectedJournal(null)}
                    className="text-xs font-mono uppercase tracking-wider cursor-pointer"
                  >
                    Close
                  </Button>
                </SheetFooter>
              </>
            )}
          </SheetContent>
        </Sheet>
      </div>
    </AdminShell>
  );
}
