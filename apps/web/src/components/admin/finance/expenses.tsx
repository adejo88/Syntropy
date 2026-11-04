"use client";

import { useEffect, useRef, useState } from "react";
import { CreateExpenseSheet } from "@/components/admin/create-expense-sheet";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import { financialRequestKey, nairaToKobo } from "@/lib/money";
import type { Expense } from "@/lib/api";
import { financeDate, financeRequest, money } from "@/lib/finance";
import {
  CreditCard,
  Plus,
  Receipt,
  RotateCcw,
  CheckCircle2,
  AlertCircle,
  FileText,
  DollarSign,
  Landmark,
  Wallet,
} from "lucide-react";

export function FinanceExpenses({
  token,
  period,
  canWrite,
  onChange,
}: {
  token: string;
  period: { from: string; to: string };
  canWrite: boolean;
  onChange: () => void;
}) {
  const query = new URLSearchParams(period).toString();
  const [items, setItems] = useState<Expense[]>([]);
  const [error, setError] = useState("");
  // Loading is derived: true until the response for the current inputs lands,
  // so the effect never has to set it synchronously.
  const [loadedKey, setLoadedKey] = useState<string | null>(null);
  const [version, setVersion] = useState(0);

  const fetchKey = JSON.stringify([token, version, query]);
  const loading = loadedKey !== fetchKey;

  useEffect(() => {
    let active = true;
    financeRequest<{ items: Expense[] }>(token, `/v1/expenses?${query}`)
      .then((r) => {
        if (active) {
          setItems(r.items);
          setError("");
        }
      })
      .catch((e) => {
        if (active) setError(e.message);
      })
      .finally(() => {
        if (active) setLoadedKey(fetchKey);
      });
    return () => {
      active = false;
    };
  }, [token, fetchKey, version, query]);

  const visible = items.filter(
    (e) =>
      e.expense_date.slice(0, 10) >= period.from &&
      e.expense_date.slice(0, 10) <= period.to,
  );

  const totalExpenseKobo = visible
    .filter((e) => !e.voided_at)
    .reduce((s, e) => s + e.amount_kobo, 0);

  const totalPaidKobo = visible
    .filter((e) => !e.voided_at)
    .reduce((s, e) => s + (e.paid_kobo || 0), 0);

  const totalPayableKobo = Math.max(0, totalExpenseKobo - totalPaidKobo);

  function changed() {
    setVersion((v) => v + 1);
    onChange();
  }

  return (
    <div className="space-y-6">
      {/* Expense KPI summary */}
      <div className="grid gap-4 sm:grid-cols-3">
        <Card className="border-border/80 bg-card/60 p-4 rounded-none">
          <div className="flex items-center justify-between text-xs font-mono text-muted-foreground uppercase">
            <span>Total Incurred OPEX</span>
            <Receipt className="size-4 text-primary" />
          </div>
          <div className="text-xl font-bold font-mono text-foreground mt-2 tabular-nums">
            {money(totalExpenseKobo)}
          </div>
          <p className="text-[11px] text-muted-foreground mt-1">
            Active expenses recognized in this period
          </p>
        </Card>

        <Card className="border-border/80 bg-card/60 p-4 rounded-none">
          <div className="flex items-center justify-between text-xs font-mono text-muted-foreground uppercase">
            <span>Cash / Bank Disbursed</span>
            <Landmark className="size-4 text-emerald-400" />
          </div>
          <div className="text-xl font-bold font-mono text-emerald-400 mt-2 tabular-nums">
            {money(totalPaidKobo)}
          </div>
          <p className="text-[11px] text-muted-foreground mt-1">
            Reconciled bank or cash supplier payouts
          </p>
        </Card>

        <Card className="border-border/80 bg-card/60 p-4 rounded-none">
          <div className="flex items-center justify-between text-xs font-mono text-muted-foreground uppercase">
            <span>Outstanding Payables</span>
            <AlertCircle className="size-4 text-amber-400" />
          </div>
          <div className="text-xl font-bold font-mono text-amber-400 mt-2 tabular-nums">
            {money(totalPayableKobo)}
          </div>
          <p className="text-[11px] text-muted-foreground mt-1">
            Recorded invoices awaiting cash settlement
          </p>
        </Card>
      </div>

      {/* Main Expenses Table / List */}
      <Card className="border-border/80 bg-card/60 backdrop-blur-xs rounded-none">
        <CardHeader className="border-b border-border/40 pb-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="space-y-0.5">
              <div className="flex items-center gap-2">
                <CreditCard className="size-4 text-primary" />
                <CardTitle className="text-sm font-semibold tracking-wider uppercase">
                  Recorded Operating Expenses
                </CardTitle>
              </div>
              <CardDescription className="text-xs text-muted-foreground">
                Documented ISP operating costs with audit invoice references and payout history
              </CardDescription>
            </div>

            {canWrite && <CreateExpenseSheet token={token} onSuccess={changed} />}
          </div>
        </CardHeader>

        <CardContent className="pt-4 space-y-4">
          {error && (
            <div className="p-3 border border-destructive/40 bg-destructive/10 text-destructive text-xs font-mono">
              {error}
            </div>
          )}

          {loading ? (
            <div className="py-12 text-center text-xs text-muted-foreground font-mono space-y-2">
              <div className="inline-block size-5 border-2 border-primary border-t-transparent animate-spin" />
              <p>Loading operating expense ledger…</p>
            </div>
          ) : visible.length === 0 ? (
            <div className="py-10 text-center border border-dashed border-border/60 p-6 space-y-1.5">
              <p className="text-sm font-medium text-foreground">No Recorded Expenses</p>
              <p className="text-xs text-muted-foreground">
                No operating expenses found for the selected date window.
              </p>
            </div>
          ) : (
            <div className="space-y-3">
              {visible.map((e) => {
                const paid = e.paid_kobo || 0;
                const isPaidFull = paid >= e.amount_kobo;
                const isPartiallyPaid = paid > 0 && paid < e.amount_kobo;
                const isReversed = Boolean(e.voided_at);

                return (
                  <div
                    key={e.id}
                    className={`border p-4 transition-colors space-y-3 font-mono text-xs ${
                      isReversed
                        ? "border-border/40 bg-muted/10 opacity-70"
                        : "border-border/80 bg-card hover:border-primary/40"
                    }`}
                  >
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div className="space-y-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="font-sans font-bold text-sm text-foreground">
                            {e.title}
                          </span>
                          <Badge variant="outline" className="text-[10px] uppercase font-mono">
                            {e.category.replaceAll("_", " ")}
                          </Badge>
                          {isReversed ? (
                            <Badge variant="destructive" className="text-[10px] uppercase font-mono">
                              Reversed
                            </Badge>
                          ) : isPaidFull ? (
                            <Badge variant="default" className="text-[10px] uppercase font-mono text-emerald-400">
                              Paid in Full
                            </Badge>
                          ) : isPartiallyPaid ? (
                            <Badge variant="secondary" className="text-[10px] uppercase font-mono text-amber-400">
                              Partially Paid
                            </Badge>
                          ) : (
                            <Badge variant="secondary" className="text-[10px] uppercase font-mono">
                              Unpaid Payable
                            </Badge>
                          )}
                        </div>
                        <div className="flex flex-wrap items-center gap-3 text-[11px] text-muted-foreground font-sans">
                          <span>Date: {e.expense_date.slice(0, 10)}</span>
                          <span>·</span>
                          <span>
                            Evidence:{" "}
                            <strong className="text-foreground font-mono">
                              {e.evidence_reference || "Legacy entry"}
                            </strong>
                          </span>
                          <span>·</span>
                          <span>Disbursed: {money(paid)}</span>
                        </div>
                      </div>

                      <div className="text-right">
                        <div className="text-base font-bold text-foreground tabular-nums">
                          {money(e.amount_kobo)}
                        </div>
                        {!isReversed && !isPaidFull && (
                          <div className="text-[11px] text-amber-400">
                            Due: {money(e.amount_kobo - paid)}
                          </div>
                        )}
                      </div>
                    </div>

                    {e.notes && (
                      <p className="font-sans text-xs text-muted-foreground bg-muted/20 p-2.5 border border-border/40">
                        {e.notes}
                      </p>
                    )}

                    {canWrite && !isReversed && (
                      <div className="flex flex-wrap items-center gap-3 border-t border-border/40 pt-3 font-sans">
                        {!isPaidFull && (
                          <PayExpense token={token} expense={e} onChange={changed} />
                        )}
                        <ReverseExpense token={token} expense={e} onChange={changed} />
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

function PayExpense({
  token,
  expense,
  onChange,
}: {
  token: string;
  expense: Expense;
  onChange: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [method, setMethod] = useState("bank");
  const request = useRef<{ payload: string; key: string } | null>(null);

  const due = expense.amount_kobo - (expense.paid_kobo || 0);

  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setBusy(true);
    setError("");
    const data = new FormData(e.currentTarget);
    try {
      const body = JSON.stringify({
        expense_id: expense.id,
        amount_kobo: nairaToKobo(String(data.get("amount"))),
        funding_method: method,
        payment_date: data.get("date"),
        evidence_reference: data.get("evidence"),
      });
      request.current = financialRequestKey(request.current, body);
      await financeRequest(token, "/v1/finance/expense-payments", {
        method: "POST",
        headers: { "Idempotency-Key": request.current.key },
        body,
      });
      request.current = null;
      setOpen(false);
      onChange();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not record payment");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div>
      {!open ? (
        <Button
          variant="outline"
          size="sm"
          onClick={() => setOpen(true)}
          className="text-xs uppercase font-mono tracking-wider text-emerald-400 hover:text-emerald-300"
        >
          <DollarSign className="size-3.5 mr-1" />
          Disburse Payment Evidence
        </Button>
      ) : (
        <form onSubmit={submit} className="bg-muted/10 p-3.5 border border-border/60 space-y-3 font-sans text-xs">
          <div className="flex items-center justify-between border-b border-border/30 pb-2">
            <span className="font-semibold text-xs uppercase text-foreground">
              Record Supplier Payment Evidence
            </span>
            <Button variant="ghost" size="sm" type="button" onClick={() => setOpen(false)} className="h-6 text-xs">
              Cancel
            </Button>
          </div>

          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <label className="space-y-1 block">
              <span className="text-[11px] text-muted-foreground uppercase font-semibold">Payment Amount (₦)</span>
              <Input name="amount" defaultValue={(due / 100).toFixed(2)} inputMode="decimal" required />
            </label>
            <div className="space-y-1 block">
              <span className="text-[11px] text-muted-foreground uppercase font-semibold block">Source Account</span>
              <Select
                value={method}
                onValueChange={(val) => setMethod(val ?? "bank")}
                items={[
                  { value: "bank", label: "Commercial Bank Transfer" },
                  { value: "cash", label: "Petty Cash on Hand" },
                ]}
              >
                <SelectTrigger className="w-full h-9 rounded-none border border-border bg-background px-3 text-xs font-mono justify-between">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent className="bg-popover border border-border rounded-none text-xs font-mono">
                  <SelectGroup>
                    <SelectItem value="bank" className="font-mono text-xs cursor-pointer">
                      Commercial Bank Transfer
                    </SelectItem>
                    <SelectItem value="cash" className="font-mono text-xs cursor-pointer">
                      Petty Cash on Hand
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </div>
            <label className="space-y-1 block">
              <span className="text-[11px] text-muted-foreground uppercase font-semibold">Disbursement Date</span>
              <Input name="date" type="date" defaultValue={financeDate()} max={financeDate()} required />
            </label>
            <label className="space-y-1 block">
              <span className="text-[11px] text-muted-foreground uppercase font-semibold">Payment Receipt Ref</span>
              <Input name="evidence" placeholder="e.g. Bank Debit Alert Ref #992" required minLength={3} maxLength={1000} />
            </label>
          </div>

          {error && <p role="alert" className="text-destructive font-mono text-xs">{error}</p>}

          <Button type="submit" size="sm" disabled={busy}>
            {busy ? "Posting Payout…" : "Confirm Supplier Payment"}
          </Button>
        </form>
      )}
    </div>
  );
}

function ReverseExpense({
  token,
  expense,
  onChange,
}: {
  token: string;
  expense: Expense;
  onChange: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setBusy(true);
    setError("");
    const data = new FormData(e.currentTarget);
    try {
      await financeRequest(token, `/v1/expenses/${expense.id}`, {
        method: "DELETE",
        body: JSON.stringify({ reason: data.get("reason") }),
      });
      setOpen(false);
      onChange();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not reverse expense");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div>
      {!open ? (
        <Button
          variant="ghost"
          size="sm"
          onClick={() => setOpen(true)}
          className="text-xs uppercase font-mono tracking-wider text-muted-foreground hover:text-destructive"
        >
          <RotateCcw className="size-3.5 mr-1" />
          Reverse Entry
        </Button>
      ) : (
        <form onSubmit={submit} className="bg-destructive/5 p-3.5 border border-destructive/30 space-y-3 font-sans text-xs">
          <div className="flex items-center justify-between border-b border-destructive/20 pb-2">
            <span className="font-semibold text-xs uppercase text-destructive">
              Post Accounting Reversal
            </span>
            <Button variant="ghost" size="sm" type="button" onClick={() => setOpen(false)} className="h-6 text-xs">
              Cancel
            </Button>
          </div>

          <label className="space-y-1 block">
            <span className="text-[11px] text-muted-foreground uppercase font-semibold">Audit Reason for Reversal</span>
            <Input name="reason" placeholder="e.g. Duplicate supplier invoice submitted" required minLength={5} maxLength={1000} />
          </label>

          {error && <p role="alert" className="text-destructive font-mono text-xs">{error}</p>}

          <Button variant="destructive" size="sm" type="submit" disabled={busy}>
            {busy ? "Posting Reversal…" : "Confirm Permanent Reversal"}
          </Button>
        </form>
      )}
    </div>
  );
}
