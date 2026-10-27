"use client";

import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import {
  financeDate,
  financeRequest,
  financeTime,
  money,
  type FinanceException,
  type Receipt,
  type Settlement,
} from "@/lib/finance";
import { nairaToKobo } from "@/lib/money";
import {
  AlertTriangle,
  CheckCircle2,
  Lock,
  ArrowRight,
  Landmark,
  FileCheck,
  Receipt as ReceiptIcon,
  HelpCircle,
  ShieldAlert,
  ChevronDown,
  ChevronRight,
} from "lucide-react";

export function Exceptions({
  items,
  truncated,
}: {
  items: FinanceException[];
  truncated: boolean;
}) {
  return (
    <Card className="border-border/80 bg-card/60 backdrop-blur-xs">
      <CardHeader className="border-b border-border/40 pb-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="space-y-0.5">
            <div className="flex items-center gap-2">
              <ShieldAlert className="size-4 text-amber-400" />
              <CardTitle className="text-sm font-semibold tracking-wider uppercase">
                Reconciliation & Audit Exceptions
              </CardTitle>
            </div>
            <CardDescription className="text-xs text-muted-foreground">
              Automated ledger integrity checks across all accounting dates
            </CardDescription>
          </div>

          <Badge
            variant={items.length === 0 ? "outline" : "destructive"}
            className="font-mono text-[10px] uppercase tracking-wider"
          >
            {items.length === 0 ? "Zero Exceptions" : `${items.length} Requires Attention`}
          </Badge>
        </div>
      </CardHeader>

      <CardContent className="pt-4 space-y-4">
        {truncated && (
          <div className="p-3 border border-amber-500/40 bg-amber-500/10 text-amber-300 text-xs font-mono">
            Displaying the oldest 1,000 items. Resolve these pending items to reveal remaining ledger exceptions.
          </div>
        )}

        {items.length === 0 ? (
          <div className="py-8 text-center border border-dashed border-border/60 p-6 space-y-1.5">
            <CheckCircle2 className="size-5 text-emerald-400 mx-auto" />
            <p className="text-sm font-medium text-foreground">All Integrity Checks Passed</p>
            <p className="text-xs text-muted-foreground">
              No unallocated receipts, failed deliveries, or unverified funding detected.
            </p>
          </div>
        ) : (
          <div className="divide-y divide-border/40 border border-border/60 bg-card">
            {items.map((item, i) => (
              <div
                className="p-4 hover:bg-muted/10 transition-colors space-y-1.5 font-mono text-xs"
                key={`${item.kind}-${item.subject_id}-${i}`}
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <Badge variant="outline" className="text-amber-400 border-amber-500/30 uppercase text-[10px]">
                      {item.kind.replaceAll("_", " ")}
                    </Badge>
                    <span className="font-sans font-semibold text-foreground text-sm">
                      {item.detail}
                    </span>
                  </div>
                  <strong className="text-foreground tabular-nums text-sm">
                    {money(item.amount_kobo)}
                  </strong>
                </div>
                <div className="flex flex-wrap items-center gap-3 text-[11px] text-muted-foreground pt-1">
                  <span>Subject: <strong className="text-foreground">{item.subject_id}</strong></span>
                  <span>·</span>
                  <span>Flagged since {financeTime(item.since)}</span>
                </div>
              </div>
            ))}
          </div>
        )}
      </CardContent>
    </Card>
  );
}

export function SettlementPanel({
  token,
  receipts,
  settlements,
  canWrite,
  onChange,
}: {
  token: string;
  receipts: Receipt[];
  settlements: Settlement[];
  canWrite: boolean;
  onChange: () => void;
}) {
  const [selected, setSelected] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const chosen = receipts.filter((r) => selected.includes(r.id));
  const gross = chosen.reduce((n, r) => n + r.amount_kobo - r.refunded_kobo, 0);
  const first = chosen[0];

  async function record(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError("");
    setBusy(true);
    const form = e.currentTarget;
    const values = new FormData(form);
    try {
      const text = String(values.get("fee"));
      const fee = /^0(\.0{1,2})?$/.test(text.trim()) ? 0 : nairaToKobo(text);
      if (!first || !first.provider_account_id)
        throw new Error("Select receipts with a verified merchant account.");
      await financeRequest(token, "/v1/finance/settlements", {
        method: "POST",
        body: JSON.stringify({
          provider: first.provider,
          provider_account_id: first.provider_account_id,
          reference: values.get("reference"),
          payment_ids: selected,
          gross_kobo: gross,
          fee_kobo: fee,
          net_kobo: gross - fee,
          settlement_date: values.get("date"),
          evidence_reference: values.get("evidence"),
        }),
      });
      form.reset();
      setSelected([]);
      onChange();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not record settlement");
    } finally {
      setBusy(false);
    }
  }

  const toggleSelectAll = () => {
    if (selected.length === receipts.filter((r) => !r.settled).length) {
      setSelected([]);
    } else {
      setSelected(receipts.filter((r) => !r.settled && r.provider_account_id).map((r) => r.id));
    }
  };

  return (
    <div className="space-y-6">
      {/* 1. Receipts & Provider Settlement Batching */}
      <Card className="border-border/80 bg-card/60 backdrop-blur-xs">
        <CardHeader className="border-b border-border/40 pb-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="space-y-0.5">
              <div className="flex items-center gap-2">
                <ReceiptIcon className="size-4 text-primary" />
                <CardTitle className="text-sm font-semibold tracking-wider uppercase">
                  Gateway Settlement Reconciliation
                </CardTitle>
              </div>
              <CardDescription className="text-xs text-muted-foreground">
                Match verified customer receipts to the payment provider statement
              </CardDescription>
            </div>
            <Badge variant="outline" className="font-mono text-[10px] uppercase">
              {receipts.filter((r) => !r.settled).length} Unsettled Receipts
            </Badge>
          </div>
        </CardHeader>

        <CardContent className="pt-4 space-y-4">
          <div className="border border-border/60 bg-card overflow-x-auto">
            <table className="w-full text-xs font-mono text-left">
              <thead className="bg-muted/40 border-b border-border/60 text-[10px] uppercase text-muted-foreground font-semibold">
                <tr>
                  <th className="py-2.5 px-3 w-10 text-center">
                    <input
                      type="checkbox"
                      className="size-3.5 accent-primary cursor-pointer"
                      checked={selected.length > 0 && selected.length === receipts.filter((r) => !r.settled).length}
                      onChange={toggleSelectAll}
                    />
                  </th>
                  <th className="py-2.5 px-3">Receipt Reference / Intent</th>
                  <th className="py-2.5 px-3">Provider</th>
                  <th className="py-2.5 px-3 text-right">Collected (₦)</th>
                  <th className="py-2.5 px-3 text-right">Refunded (₦)</th>
                  <th className="py-2.5 px-3 text-center">Settlement Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border/30">
                {receipts.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="py-8 text-center text-muted-foreground font-sans text-xs">
                      No customer gateway receipts found in the selected date window.
                    </td>
                  </tr>
                ) : (
                  receipts.map((r) => (
                    <tr key={r.id} className="hover:bg-muted/20 transition-colors">
                      <td className="py-2 px-3 text-center">
                        <input
                          type="checkbox"
                          className="size-3.5 accent-primary cursor-pointer"
                          aria-label={`Select receipt ${r.reference}`}
                          checked={selected.includes(r.id)}
                          disabled={
                            !canWrite ||
                            busy ||
                            r.settled ||
                            !r.provider_account_id ||
                            r.amount_kobo <= r.refunded_kobo ||
                            Boolean(
                              first &&
                                (r.provider !== first.provider ||
                                  r.provider_account_id !== first.provider_account_id),
                            )
                          }
                          onChange={(e) => {
                            setSelected((all) =>
                              e.target.checked
                                ? [...all, r.id]
                                : all.filter((x) => x !== r.id),
                            );
                          }}
                        />
                      </td>
                      <td className="py-2 px-3">
                        <span className="font-semibold text-foreground block">{r.reference}</span>
                        <span className="text-[10px] text-muted-foreground">{financeTime(r.paid_at)}</span>
                      </td>
                      <td className="py-2 px-3">
                        <Badge variant="outline" className="text-[10px] uppercase font-mono">
                          {r.provider}
                        </Badge>
                      </td>
                      <td className="py-2 px-3 text-right tabular-nums text-foreground">
                        {money(r.amount_kobo)}
                      </td>
                      <td className="py-2 px-3 text-right tabular-nums text-muted-foreground">
                        {r.refunded_kobo > 0 ? money(r.refunded_kobo) : "—"}
                      </td>
                      <td className="py-2 px-3 text-center">
                        <Badge
                          variant={r.settled ? "default" : "secondary"}
                          className="text-[10px] uppercase font-mono"
                        >
                          {r.settled ? "Settled" : "Awaiting Match"}
                        </Badge>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>

          {/* Settlement Creation Form when receipts selected */}
          {selected.length > 0 && (
            <form onSubmit={record} className="border-2 border-primary/40 bg-card p-4 space-y-4 font-mono text-xs">
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border/40 pb-3">
                <div>
                  <h3 className="font-sans font-bold text-sm text-foreground uppercase tracking-wider">
                    Record Provider Settlement Evidence
                  </h3>
                  <p className="font-sans text-xs text-muted-foreground">
                    Selected: {selected.length} receipt{selected.length > 1 ? "s" : ""} · Gross:{" "}
                    <strong className="text-primary font-mono">{money(gross)}</strong>
                  </p>
                </div>
                <Badge variant="default" className="text-xs uppercase font-mono">
                  {first?.provider} ({first?.provider_account_id})
                </Badge>
              </div>

              <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                <label className="space-y-1 block font-sans">
                  <span className="text-[11px] text-muted-foreground uppercase font-semibold">Statement Reference</span>
                  <Input name="reference" placeholder="e.g. SETTLE-2026-10-09" required maxLength={150} />
                </label>
                <label className="space-y-1 block font-sans">
                  <span className="text-[11px] text-muted-foreground uppercase font-semibold">Evidence Attachment Ref</span>
                  <Input name="evidence" placeholder="e.g. PDF statement #402" minLength={3} maxLength={1000} required />
                </label>
                <label className="space-y-1 block font-sans">
                  <span className="text-[11px] text-muted-foreground uppercase font-semibold">Provider Fee (₦)</span>
                  <Input name="fee" defaultValue="0" inputMode="decimal" required />
                </label>
                <label className="space-y-1 block font-sans">
                  <span className="text-[11px] text-muted-foreground uppercase font-semibold">Settlement Date</span>
                  <Input type="date" name="date" defaultValue={financeDate()} max={financeDate()} required />
                </label>
              </div>

              {error && (
                <p role="alert" className="text-destructive font-mono text-xs">
                  {error}
                </p>
              )}

              <div className="flex justify-end gap-2 pt-2">
                <Button type="button" variant="outline" size="sm" onClick={() => setSelected([])}>
                  Cancel
                </Button>
                <Button type="submit" size="sm" disabled={busy}>
                  {busy ? "Recording Settlement…" : "Record Settlement Evidence"}
                </Button>
              </div>
            </form>
          )}
        </CardContent>
      </Card>

      {/* 2. Provider Settlements & Bank Matching */}
      <Card className="border-border/80 bg-card/60 backdrop-blur-xs">
        <CardHeader className="border-b border-border/40 pb-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="space-y-0.5">
              <div className="flex items-center gap-2">
                <Landmark className="size-4 text-cyan-400" />
                <CardTitle className="text-sm font-semibold tracking-wider uppercase">
                  Bank Statement Matching
                </CardTitle>
              </div>
              <CardDescription className="text-xs text-muted-foreground">
                Reconcile net provider settlements against actual commercial bank deposit receipts
              </CardDescription>
            </div>
            <Badge variant="outline" className="font-mono text-[10px] uppercase">
              {settlements.filter((s) => !s.bank_matched).length} Awaiting Bank Confirmation
            </Badge>
          </div>
        </CardHeader>

        <CardContent className="pt-4 space-y-3">
          {settlements.length === 0 ? (
            <div className="py-8 text-center border border-dashed border-border/60 p-6 space-y-1.5">
              <p className="text-sm font-medium text-foreground">No Recorded Settlements</p>
              <p className="text-xs text-muted-foreground">
                Create a settlement batch above to reconcile with your bank statement.
              </p>
            </div>
          ) : (
            settlements.map((s) => (
              <div key={s.id} className="border border-border/60 bg-card p-4 space-y-3 font-mono text-xs">
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div>
                    <div className="flex items-center gap-2">
                      <Badge variant="outline" className="text-[10px] uppercase">
                        {s.provider}
                      </Badge>
                      <span className="font-sans font-bold text-sm text-foreground">
                        {s.reference}
                      </span>
                      <span className="text-[10px] text-muted-foreground">({s.settlement_date})</span>
                    </div>
                    <p className="text-[11px] text-muted-foreground font-sans mt-0.5">
                      Evidence: {s.evidence_reference} · Receipts: {s.payment_ids.length}
                    </p>
                  </div>

                  <div className="text-right">
                    <div className="text-sm font-bold text-foreground tabular-nums">
                      Net: {money(s.net_kobo)}{" "}
                      <span className="text-[11px] font-normal text-muted-foreground">
                        (Fee: {money(s.fee_kobo)})
                      </span>
                    </div>
                    <Badge
                      variant={s.bank_matched ? "default" : "secondary"}
                      className="text-[10px] uppercase font-mono mt-1"
                    >
                      {s.bank_matched ? "Bank Matched" : "In Transit — Awaiting Bank"}
                    </Badge>
                  </div>
                </div>

                {!s.bank_matched && canWrite && (
                  <BankMatchForm token={token} settlement={s} onChange={onChange} />
                )}
              </div>
            ))
          )}
        </CardContent>
      </Card>
    </div>
  );
}

function BankMatchForm({
  token,
  settlement: s,
  onChange,
}: {
  token: string;
  settlement: Settlement;
  onChange: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setBusy(true);
    setError("");
    const data = new FormData(e.currentTarget);
    try {
      await financeRequest(token, "/v1/finance/bank-matches", {
        method: "POST",
        body: JSON.stringify({
          settlement_id: s.id,
          bank_reference: data.get("reference"),
          evidence_reference: data.get("evidence"),
          amount_kobo: nairaToKobo(String(data.get("amount"))),
          received_date: data.get("date"),
        }),
      });
      onChange();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not match bank receipt");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="border-t border-border/40 pt-3">
      {!open ? (
        <Button
          variant="outline"
          size="sm"
          onClick={() => setOpen(true)}
          className="text-xs uppercase font-mono tracking-wider"
        >
          <Landmark className="size-3.5 mr-1 text-primary" />
          Match Commercial Bank Receipt
        </Button>
      ) : (
        <form onSubmit={submit} className="bg-muted/10 p-3 border border-border/60 space-y-3">
          <div className="flex items-center justify-between border-b border-border/30 pb-2">
            <span className="font-sans font-semibold text-xs uppercase text-foreground">
              Confirm Bank Deposit Receipt
            </span>
            <Button variant="ghost" size="sm" type="button" onClick={() => setOpen(false)} className="h-6 text-xs">
              Cancel
            </Button>
          </div>

          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4 font-sans text-xs">
            <label className="space-y-1 block">
              <span className="text-[11px] text-muted-foreground uppercase font-semibold">Bank Tx Reference</span>
              <Input name="reference" placeholder="e.g. NIP/20261009/9821" required maxLength={150} />
            </label>
            <label className="space-y-1 block">
              <span className="text-[11px] text-muted-foreground uppercase font-semibold">Bank Statement Ref</span>
              <Input name="evidence" placeholder="e.g. GTB Stmt Line #882" minLength={3} maxLength={1000} required />
            </label>
            <label className="space-y-1 block">
              <span className="text-[11px] text-muted-foreground uppercase font-semibold">Exact Amount (₦)</span>
              <Input name="amount" defaultValue={(s.net_kobo / 100).toFixed(2)} inputMode="decimal" required />
            </label>
            <label className="space-y-1 block">
              <span className="text-[11px] text-muted-foreground uppercase font-semibold">Deposit Date</span>
              <Input type="date" name="date" defaultValue={financeDate()} max={financeDate()} required />
            </label>
          </div>

          {error && <p className="text-destructive font-mono text-xs">{error}</p>}

          <Button size="sm" type="submit" disabled={busy}>
            {busy ? "Confirming…" : "Post Bank Match"}
          </Button>
        </form>
      )}
    </div>
  );
}

export function ClosePeriodForm({
  token,
  onChange,
}: {
  token: string;
  onChange: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [success, setSuccess] = useState("");
  const [yesterday] = useState(() =>
    financeDate(new Date(Date.now() - 86400000)),
  );

  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setBusy(true);
    setError("");
    setSuccess("");
    const data = new FormData(e.currentTarget);
    try {
      await financeRequest(token, "/v1/finance/period-closes", {
        method: "POST",
        body: JSON.stringify({
          through_date: data.get("date"),
          reason: data.get("reason"),
        }),
      });
      setSuccess("Accounting period successfully closed and locked against backdating.");
      onChange();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not close period");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card className="border-border/80 bg-card/60 backdrop-blur-xs">
      <CardHeader className="border-b border-border/40 pb-4">
        <div className="flex items-center justify-between">
          <div className="space-y-0.5">
            <div className="flex items-center gap-2">
              <Lock className="size-4 text-primary" />
              <CardTitle className="text-sm font-semibold tracking-wider uppercase">
                Accounting Period Lock & Close Ceremony
              </CardTitle>
            </div>
            <CardDescription className="text-xs text-muted-foreground">
              Permanently lock financial history up to a verified reconciliation date
            </CardDescription>
          </div>
          <Badge variant="outline" className="font-mono text-[10px] uppercase">
            Admin Controlled
          </Badge>
        </div>
      </CardHeader>

      <CardContent className="pt-4">
        {!open ? (
          <div className="flex items-center justify-between gap-4 p-4 border border-border/60 bg-muted/10">
            <p className="text-xs text-muted-foreground">
              Period closing is permanent. Once closed, the ledger strictly forbids back-dated postings, requiring future-dated adjustments instead.
            </p>
            <Button
              variant="outline"
              size="sm"
              onClick={() => setOpen(true)}
              className="text-xs uppercase font-mono tracking-wider shrink-0"
            >
              Initiate Period Close
            </Button>
          </div>
        ) : (
          <form onSubmit={submit} className="space-y-4 font-mono text-xs">
            <div className="grid gap-3 sm:grid-cols-2 font-sans">
              <label className="space-y-1 block">
                <span className="text-[11px] text-muted-foreground uppercase font-semibold">Close Through Date</span>
                <Input type="date" name="date" required max={yesterday} />
              </label>
              <label className="space-y-1 block">
                <span className="text-[11px] text-muted-foreground uppercase font-semibold">Audit Review Reference & Reason</span>
                <Input name="reason" placeholder="e.g. Month-End Reconciliation Review 2026-09" required minLength={5} maxLength={1000} />
              </label>
            </div>

            <label className="flex items-start gap-2.5 font-sans text-xs text-foreground bg-muted/20 p-3 border border-border/40 cursor-pointer">
              <input type="checkbox" className="mt-0.5 size-4 accent-primary" required />
              <span>
                I confirm that all gateway receipts, provider statements, and bank deposits through this date have been verified and reconciled.
              </span>
            </label>

            {error && <p role="alert" className="text-destructive font-mono text-xs">{error}</p>}
            {success && <p role="status" className="text-emerald-400 font-mono text-xs">{success}</p>}

            <div className="flex justify-end gap-2">
              <Button type="button" variant="outline" size="sm" onClick={() => setOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" size="sm" disabled={busy}>
                {busy ? "Locking Period…" : "Confirm Permanent Period Close"}
              </Button>
            </div>
          </form>
        )}
      </CardContent>
    </Card>
  );
}
