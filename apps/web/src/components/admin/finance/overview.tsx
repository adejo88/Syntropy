"use client";

import { Fragment } from "react";
import {
  ArrowDownLeft,
  Landmark,
  ShieldCheck,
  TrendingUp,
  Scale,
  CheckCircle2,
  AlertCircle,
  Clock,
  ArrowRight,
  Layers,
  Banknote,
  Percent,
} from "lucide-react";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { financeTime, money, type FinanceReport, type AccountBalance } from "@/lib/finance";

export function FinanceOverview({
  report: r,
  onAccount,
}: {
  report: FinanceReport;
  onAccount: (account: string) => void;
}) {
  // Margin calculation
  const marginPercent =
    r.revenue_kobo > 0
      ? Math.round((r.profit_kobo / r.revenue_kobo) * 100)
      : 0;

  const kpis = [
    {
      name: "Earned Service Revenue",
      value: r.revenue_kobo,
      detail: "Delivered Wi-Fi access recognized straight-line over validity",
      icon: TrendingUp,
      accent: "text-primary",
      badge: "Operating Income",
      badgeVariant: "default" as const,
    },
    {
      name: "Net Operating Result",
      value: r.profit_kobo,
      detail: `Operating surplus after ₦${(r.expenses_kobo / 100).toLocaleString()} expenses & ₦${(r.fees_kobo / 100).toLocaleString()} fees`,
      icon: ShieldCheck,
      accent: r.profit_kobo >= 0 ? "text-emerald-400" : "text-destructive",
      badge: `${marginPercent}% margin`,
      badgeVariant: "secondary" as const,
    },
    {
      name: "Gateway Collections",
      value: r.collections_kobo,
      detail: "Gross cash verified across Paystack, Monnify, OPay in this period",
      icon: ArrowDownLeft,
      accent: "text-cyan-400",
      badge: "Cash Inflow",
      badgeVariant: "outline" as const,
    },
    {
      name: "Evidenced Bank Receipts",
      value: r.bank_kobo,
      detail: "Reconciled bank deposits less documented supplier payments",
      icon: Landmark,
      accent: "text-blue-400",
      badge: "Liquid Cash",
      badgeVariant: "outline" as const,
    },
  ];

  return (
    <div className="space-y-6">
      {/* 4 Executive KPI Cards */}
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        {kpis.map((kpi) => (
          <Card key={kpi.name} className="relative overflow-hidden border-border/80 bg-card/60 backdrop-blur-xs transition-colors hover:border-primary/40">
            <CardHeader className="flex flex-row items-center justify-between pb-2">
              <CardTitle className="text-xs font-semibold tracking-wider text-muted-foreground uppercase">
                {kpi.name}
              </CardTitle>
              <div className={`p-1.5 rounded-none border border-border/40 bg-muted/20 ${kpi.accent}`}>
                <kpi.icon className="size-4" aria-hidden="true" />
              </div>
            </CardHeader>
            <CardContent className="space-y-2">
              <div className="flex items-baseline justify-between gap-2">
                <span className="text-2xl font-bold tracking-tight tabular-nums font-mono">
                  {money(kpi.value)}
                </span>
                <Badge variant={kpi.badgeVariant} className="text-[10px] tracking-wider uppercase font-mono">
                  {kpi.badge}
                </Badge>
              </div>
              <p className="text-xs text-muted-foreground leading-relaxed">
                {kpi.detail}
              </p>
            </CardContent>
          </Card>
        ))}
      </div>

      {/* Two Financial Statements: P&L Statement & Balance Sheet Snapshot */}
      <div className="grid gap-6 lg:grid-cols-2">
        {/* Income Statement (P&L Breakdown) */}
        <Card className="border-border/80 bg-card/60">
          <CardHeader className="border-b border-border/40 pb-4">
            <div className="flex items-center justify-between">
              <div>
                <CardTitle className="text-sm font-semibold tracking-wider uppercase">
                  Statement of Operating Income (P&L)
                </CardTitle>
                <CardDescription className="text-xs text-muted-foreground mt-0.5">
                  Accounting recognition of delivered connectivity vs operating costs
                </CardDescription>
              </div>
              <Badge variant="outline" className="font-mono text-[10px] uppercase text-primary">
                Performance
              </Badge>
            </div>
          </CardHeader>
          <CardContent className="pt-4">
            <div className="space-y-3 font-mono text-sm">
              {/* Gross Earned Service */}
              <div className="flex items-center justify-between py-2 border-b border-border/30">
                <button
                  type="button"
                  onClick={() => onAccount("service_revenue")}
                  className="flex items-center gap-1.5 text-left text-foreground hover:text-primary transition-colors cursor-pointer group"
                >
                  <span className="font-sans font-medium text-xs">Gross Earned Service</span>
                  <ArrowRight className="size-3 opacity-0 group-hover:opacity-100 transition-opacity text-primary" />
                </button>
                <span className="tabular-nums font-semibold text-foreground">
                  {money(r.earned_revenue_kobo)}
                </span>
              </div>

              {/* Less: Sales Returns */}
              <div className="flex items-center justify-between py-2 border-b border-border/30 text-muted-foreground">
                <button
                  type="button"
                  onClick={() => onAccount("sales_returns")}
                  className="flex items-center gap-1.5 text-left hover:text-primary transition-colors cursor-pointer group"
                >
                  <span className="font-sans text-xs">Less: Refunds of Earned Service</span>
                  <ArrowRight className="size-3 opacity-0 group-hover:opacity-100 transition-opacity text-primary" />
                </button>
                <span className="tabular-nums text-destructive">
                  - {money(r.sales_returns_kobo)}
                </span>
              </div>

              {/* Net Revenue Subtotal */}
              <div className="flex items-center justify-between py-2.5 bg-muted/20 px-3 border border-border/40 font-semibold">
                <span className="font-sans text-xs uppercase tracking-wider text-primary">
                  Net Service Revenue
                </span>
                <span className="tabular-nums text-foreground">
                  {money(r.revenue_kobo)}
                </span>
              </div>

              {/* Less: Gateway Provider Fees */}
              <div className="flex items-center justify-between py-2 border-b border-border/30 text-muted-foreground">
                <button
                  type="button"
                  onClick={() => onAccount("gateway_fees")}
                  className="flex items-center gap-1.5 text-left hover:text-primary transition-colors cursor-pointer group"
                >
                  <span className="font-sans text-xs">Less: Payment Gateway Fees</span>
                  <ArrowRight className="size-3 opacity-0 group-hover:opacity-100 transition-opacity text-primary" />
                </button>
                <span className="tabular-nums text-destructive">
                  - {money(r.fees_kobo)}
                </span>
              </div>

              {/* Less: Operating Expenses */}
              <div className="flex items-center justify-between py-2 border-b border-border/30 text-muted-foreground">
                <button
                  type="button"
                  onClick={() => onAccount("operating_expense")}
                  className="flex items-center gap-1.5 text-left hover:text-primary transition-colors cursor-pointer group"
                >
                  <span className="font-sans text-xs">Less: Operating Expenses (OPEX)</span>
                  <ArrowRight className="size-3 opacity-0 group-hover:opacity-100 transition-opacity text-primary" />
                </button>
                <span className="tabular-nums text-destructive">
                  - {money(r.expenses_kobo)}
                </span>
              </div>

              {/* Net Operating Result */}
              <div className="flex items-center justify-between py-3 px-3 bg-card border-2 border-primary/40 font-bold mt-2">
                <span className="font-sans text-xs uppercase tracking-wider text-foreground">
                  Net Operating Surplus / Result
                </span>
                <span className={`tabular-nums text-base ${r.profit_kobo >= 0 ? "text-emerald-400" : "text-destructive"}`}>
                  {money(r.profit_kobo)}
                </span>
              </div>
            </div>
            <p className="mt-4 text-[11px] text-muted-foreground leading-relaxed">
              Revenue is calculated on an accrual basis. Select any account name to view the underlying double-entry journal transactions.
            </p>
          </CardContent>
        </Card>

        {/* Working Capital & Transit Liabilities */}
        <Card className="border-border/80 bg-card/60">
          <CardHeader className="border-b border-border/40 pb-4">
            <div className="flex items-center justify-between">
              <div>
                <CardTitle className="text-sm font-semibold tracking-wider uppercase">
                  Working Capital & Liabilities Snapshot
                </CardTitle>
                <CardDescription className="text-xs text-muted-foreground mt-0.5">
                  Deferred service, prepaid agent float, clearing, and transit balances
                </CardDescription>
              </div>
              <Badge variant="outline" className="font-mono text-[10px] uppercase text-cyan-400">
                Balance Sheet
              </Badge>
            </div>
          </CardHeader>
          <CardContent className="pt-4">
            <div className="space-y-3 font-mono text-sm">
              {[
                {
                  label: "Undelivered Prepaid Service (Deferred)",
                  value: r.deferred_revenue_kobo,
                  account: "deferred_revenue",
                  desc: "Collected funds awaiting straight-line time/data delivery",
                  badge: "Customer Liability",
                },
                {
                  label: "Agent Prepaid Float",
                  value: r.agent_credit_kobo,
                  account: "agent_credit",
                  desc: "Agent wallet deposits awaiting voucher sales",
                  badge: "Agent Liability",
                },
                {
                  label: "Customer Prepaid Balances",
                  value: r.customer_credit_kobo,
                  account: "customer_credit",
                  desc: "Customer account deposits awaiting plan purchase",
                  badge: "Customer Wallet",
                },
                {
                  label: "Gateway Provider Clearing",
                  value: r.provider_clearing_kobo,
                  account: "provider_clearing",
                  desc: "Verified collections held by gateways awaiting payout",
                  badge: "Clearing Asset",
                },
                {
                  label: "Settlement Awaiting Bank Match",
                  value: r.settlement_transit_kobo,
                  account: "settlement_transit",
                  desc: "Provider payout batch in transit to bank account",
                  badge: "In Transit",
                },
                {
                  label: "Unallocated Customer Receipts",
                  value: r.unallocated_kobo,
                  account: "unallocated_receipts",
                  desc: "Received funds without matching voucher or plan entitlement",
                  badge: r.unallocated_kobo > 0 ? "Review Needed" : "Zero",
                },
                {
                  label: "Voucher Card Cash Sales",
                  value: r.voucher_cash_kobo,
                  account: "voucher_cash",
                  desc: "Org-issued vouchers sold for cash, evidenced at redemption",
                  badge: "Offline Cash",
                },
                {
                  label: "Unverified Legacy Funding",
                  value: r.unverified_funding_kobo,
                  account: "unverified_funding",
                  desc: "Legacy/manual wallet movements lacking bank evidence",
                  badge: r.unverified_funding_kobo > 0 ? "Audit Exception" : "Clean",
                },
                {
                  label: "Operating Expenses Payable",
                  value: r.expense_payable_kobo,
                  account: "expense_payable",
                  desc: "Recorded invoices or bills awaiting cash payment",
                  badge: "Payable",
                },
              ].map((item) => (
                <div
                  key={item.account}
                  className="flex items-center justify-between py-2 border-b border-border/30 last:border-b-0 hover:bg-muted/10 px-2 transition-colors -mx-2"
                >
                  <div className="space-y-0.5">
                    <button
                      type="button"
                      onClick={() => onAccount(item.account)}
                      className="flex items-center gap-1.5 text-left text-foreground hover:text-primary transition-colors cursor-pointer group"
                    >
                      <span className="font-sans font-medium text-xs">{item.label}</span>
                      <ArrowRight className="size-3 opacity-0 group-hover:opacity-100 transition-opacity text-primary" />
                    </button>
                    <p className="font-sans text-[11px] text-muted-foreground">{item.desc}</p>
                  </div>
                  <div className="text-right shrink-0 ml-4">
                    <span className="tabular-nums font-semibold block text-foreground">
                      {money(item.value)}
                    </span>
                    <span className="text-[10px] text-muted-foreground font-mono">
                      {item.badge}
                    </span>
                  </div>
                </div>
              ))}
            </div>
          </CardContent>
        </Card>
      </div>

      {/* Accounting Integrity & Governance Footer */}
      <div className="rounded-none border border-border/80 bg-card/40 p-5 font-mono text-xs text-muted-foreground space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border/30 pb-3">
          <div className="flex items-center gap-2">
            <Scale className="size-4 text-primary" />
            <span className="font-sans font-semibold text-foreground uppercase tracking-wider text-xs">
              Ledger Integrity & Recognition Governance
            </span>
          </div>
          <div className="flex items-center gap-3">
            <span className="inline-flex items-center gap-1.5 text-emerald-400">
              <CheckCircle2 className="size-3.5" />
              <span>Balanced Double-Entry Engine</span>
            </span>
            <span>·</span>
            <span>Policy: Straight-Line v1</span>
          </div>
        </div>

        <div className="grid gap-3 sm:grid-cols-3 pt-1">
          <div>
            <span className="text-foreground font-semibold block mb-0.5 font-sans text-xs">
              Recognition Heartbeat
            </span>
            <span>
              {r.last_recognition_at
                ? financeTime(r.last_recognition_at)
                : "Awaiting first service batch"}
            </span>
          </div>
          <div>
            <span className="text-foreground font-semibold block mb-0.5 font-sans text-xs">
              Period Accounting Lock
            </span>
            <span>
              {r.closed_through ? `Locked through ${r.closed_through}` : "Period open for postings"}
            </span>
          </div>
          <div>
            <span className="text-foreground font-semibold block mb-0.5 font-sans text-xs">
              Agent & Refund Movements
            </span>
            <span>
              Agent Top-ups: <strong className="text-foreground font-mono">{money(r.agent_topups_kobo)}</strong> · Refunds:{" "}
              <strong className="text-foreground font-mono">{money(r.refunds_kobo)}</strong>
            </span>
          </div>
        </div>
      </div>
    </div>
  );
}

export function TrialBalance({
  report,
  onAccount,
}: {
  report: FinanceReport;
  onAccount: (account: string) => void;
}) {
  // Group accounts by standard accounting classification
  const groups: {
    category: string;
    classCode: string;
    kind: string;
    accounts: AccountBalance[];
  }[] = [
    {
      category: "Assets (1000s)",
      classCode: "1000",
      kind: "asset",
      accounts: report.trial_balance.filter((a) => a.kind === "asset"),
    },
    {
      category: "Liabilities (2000s)",
      classCode: "2000",
      kind: "liability",
      accounts: report.trial_balance.filter((a) => a.kind === "liability"),
    },
    {
      category: "Equity (3000s)",
      classCode: "3000",
      kind: "equity",
      accounts: report.trial_balance.filter((a) => a.kind === "equity"),
    },
    {
      category: "Operating Revenue (4000s)",
      classCode: "4000",
      kind: "revenue",
      accounts: report.trial_balance.filter((a) => a.kind === "revenue"),
    },
    {
      category: "Operating Expenses & Fees (5000s)",
      classCode: "5000",
      kind: "expense",
      accounts: report.trial_balance.filter((a) => a.kind === "expense"),
    },
  ];

  // Calculate grand totals across all trial balance entries
  const totalDebits = report.trial_balance.reduce((sum, a) => sum + a.debit_kobo, 0);
  const totalCredits = report.trial_balance.reduce((sum, a) => sum + a.credit_kobo, 0);

  return (
    <div className="space-y-6">
      {/* Integrity banner */}
      <div className="flex flex-wrap items-center justify-between gap-4 p-4 border border-border/80 bg-card/60 rounded-none">
        <div className="flex items-center gap-3">
          <div className={`p-2 border ${report.balanced ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-400" : "border-destructive/40 bg-destructive/10 text-destructive"}`}>
            {report.balanced ? <CheckCircle2 className="size-5" /> : <AlertCircle className="size-5" />}
          </div>
          <div>
            <h3 className="font-semibold text-sm">
              {report.balanced ? "Ledger in Exact Mathematical Equilibrium" : "Trial Balance Unbalanced — Investigation Required"}
            </h3>
            <p className="text-xs text-muted-foreground mt-0.5">
              Opening and closing balances use standard debit-positive convention. Period debits match period credits.
            </p>
          </div>
        </div>

        <div className="flex items-center gap-3 font-mono text-xs">
          <div className="px-3 py-1.5 border border-border/60 bg-muted/20">
            <span className="text-muted-foreground mr-2">Total Debits:</span>
            <strong className="text-foreground">{money(totalDebits)}</strong>
          </div>
          <div className="px-3 py-1.5 border border-border/60 bg-muted/20">
            <span className="text-muted-foreground mr-2">Total Credits:</span>
            <strong className="text-foreground">{money(totalCredits)}</strong>
          </div>
          <Badge variant={report.balanced ? "default" : "destructive"} className="uppercase font-mono text-[10px]">
            {report.balanced ? "Balanced" : "Discrepancy"}
          </Badge>
        </div>
      </div>

      {/* Grouped Table */}
      <div className="border border-border/80 bg-card/60 overflow-x-auto rounded-none">
        <table className="w-full text-left text-sm font-mono border-collapse">
          <thead className="bg-muted/40 border-b border-border/60 text-xs font-semibold text-muted-foreground uppercase tracking-wider">
            <tr>
              <th className="py-3 px-4 w-2/5 font-sans">Account Specification</th>
              <th className="py-3 px-4 text-right">Opening Balance</th>
              <th className="py-3 px-4 text-right text-emerald-400/90">Period Debit</th>
              <th className="py-3 px-4 text-right text-cyan-400/90">Period Credit</th>
              <th className="py-3 px-4 text-right">Closing Balance</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border/30">
            {groups.map((group) => {
              if (group.accounts.length === 0) return null;
              const groupOpen = group.accounts.reduce((s, a) => s + a.opening_kobo, 0);
              const groupDebit = group.accounts.reduce((s, a) => s + a.debit_kobo, 0);
              const groupCredit = group.accounts.reduce((s, a) => s + a.credit_kobo, 0);
              const groupClose = group.accounts.reduce((s, a) => s + a.closing_kobo, 0);

              return (
                <Fragment key={group.category}>
                  {/* Category Header Row */}
                  <tr className="bg-muted/20 border-t-2 border-border/60 font-sans text-xs font-bold text-primary tracking-wider uppercase">
                    <td colSpan={5} className="py-2.5 px-4">
                      {group.category}
                    </td>
                  </tr>

                  {/* Account Rows */}
                  {group.accounts.map((a) => (
                    <tr key={a.code} className="hover:bg-muted/20 transition-colors">
                      <td className="py-2.5 px-4 font-sans">
                        <button
                          type="button"
                          onClick={() => onAccount(a.code)}
                          className="font-medium text-foreground hover:text-primary transition-colors text-left flex items-center gap-1.5 cursor-pointer group"
                        >
                          <span>{a.name}</span>
                          <span className="font-mono text-[10px] text-muted-foreground font-normal">
                            ({a.code})
                          </span>
                          <ArrowRight className="size-3 opacity-0 group-hover:opacity-100 transition-opacity text-primary" />
                        </button>
                      </td>
                      <td className="py-2.5 px-4 text-right tabular-nums text-muted-foreground">
                        {money(a.opening_kobo)}
                      </td>
                      <td className="py-2.5 px-4 text-right tabular-nums text-foreground">
                        {a.debit_kobo > 0 ? money(a.debit_kobo) : "—"}
                      </td>
                      <td className="py-2.5 px-4 text-right tabular-nums text-foreground">
                        {a.credit_kobo > 0 ? money(a.credit_kobo) : "—"}
                      </td>
                      <td className="py-2.5 px-4 text-right tabular-nums font-semibold text-foreground">
                        {money(a.closing_kobo)}
                      </td>
                    </tr>
                  ))}

                  {/* Group Subtotal Row */}
                  <tr className="bg-muted/10 border-t border-border/40 font-semibold text-xs text-muted-foreground">
                    <td className="py-2 px-4 font-sans italic text-[11px]">
                      Subtotal — {group.category}
                    </td>
                    <td className="py-2 px-4 text-right tabular-nums">{money(groupOpen)}</td>
                    <td className="py-2 px-4 text-right tabular-nums">{money(groupDebit)}</td>
                    <td className="py-2 px-4 text-right tabular-nums">{money(groupCredit)}</td>
                    <td className="py-2 px-4 text-right tabular-nums text-foreground">{money(groupClose)}</td>
                  </tr>
                </Fragment>
              );
            })}

            {/* Grand Total Row */}
            <tr className="bg-muted/30 border-t-2 border-primary/50 font-bold text-sm">
              <td className="py-4 px-4 font-sans uppercase tracking-wider text-foreground">
                Grand Total Equilibrium
              </td>
              <td className="py-4 px-4 text-right tabular-nums">
                {money(report.trial_balance.reduce((s, a) => s + a.opening_kobo, 0))}
              </td>
              <td className="py-4 px-4 text-right tabular-nums text-emerald-400">
                {money(totalDebits)}
              </td>
              <td className="py-4 px-4 text-right tabular-nums text-cyan-400">
                {money(totalCredits)}
              </td>
              <td className="py-4 px-4 text-right tabular-nums text-primary font-bold">
                {money(report.trial_balance.reduce((s, a) => s + a.closing_kobo, 0))}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  );
}
