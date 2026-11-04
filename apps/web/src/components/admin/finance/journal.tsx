"use client";

import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import {
  financeRequest,
  financeTime,
  money,
  type JournalPage,
  type Journal,
} from "@/lib/finance";
import {
  BookOpen,
  ChevronDown,
  ChevronRight,
  ChevronLeft,
  CheckCircle2,
  Calendar,
  User,
  Hash,
  Database,
  ArrowRight,
  FileCode,
} from "lucide-react";

export function FinanceJournal({
  token,
  query,
  account,
}: {
  token: string;
  query: string;
  account: string;
}) {
  const [page, setPage] = useState<JournalPage>({ items: [] });
  const [cursor, setCursor] = useState("");
  // Loading is derived: true until the response for the current inputs lands,
  // so the effect never has to set it synchronously.
  const [loadedKey, setLoadedKey] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});

  const fetchKey = JSON.stringify([token, query, account, cursor]);
  const loading = loadedKey !== fetchKey;

  useEffect(() => {
    let active = true;
    financeRequest<JournalPage>(
      token,
      `/v1/finance/journals?${query}&account=${encodeURIComponent(account)}&cursor=${encodeURIComponent(cursor)}`,
    )
      .then((data) => {
        if (active) {
          setPage(data);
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
  }, [token, fetchKey, query, account, cursor]);

  const toggleExpand = (id: string) => {
    setExpanded((prev) => ({ ...prev, [id]: !prev[id] }));
  };

  const formatEventType = (type: string) => {
    switch (type) {
      case "gateway_collection":
        return { label: "Collection", variant: "default" as const, color: "text-cyan-400" };
      case "service_delivery":
        return { label: "Recognition", variant: "secondary" as const, color: "text-emerald-400" };
      case "expense_recorded":
        return { label: "Expense", variant: "destructive" as const, color: "text-destructive" };
      case "expense_paid":
        return { label: "Expense Payout", variant: "outline" as const, color: "text-amber-400" };
      case "agent_topup":
        return { label: "Agent Topup", variant: "default" as const, color: "text-purple-400" };
      case "settlement_payout":
        return { label: "Settlement", variant: "outline" as const, color: "text-blue-400" };
      default:
        return { label: type.replaceAll("_", " "), variant: "outline" as const, color: "text-muted-foreground" };
    }
  };

  return (
    <div className="space-y-4">
      {/* Header Info */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border/60 pb-3">
        <div className="space-y-0.5">
          <div className="flex items-center gap-2">
            <BookOpen className="size-4 text-primary" />
            <h2 className="text-sm font-semibold tracking-wider uppercase text-foreground">
              General Journal Entries
              {account && (
                <span className="text-primary font-mono ml-2 font-normal">
                  / {account}
                </span>
              )}
            </h2>
          </div>
          <p className="text-xs text-muted-foreground">
            Immutable, balanced double-entry ledger with source evidence linkage
          </p>
        </div>

        {account && (
          <Badge variant="outline" className="font-mono text-xs uppercase tracking-wider">
            Filtered: {account}
          </Badge>
        )}
      </div>

      {error ? (
        <div className="p-4 border border-destructive/40 bg-destructive/10 text-destructive text-sm font-mono">
          {error}
        </div>
      ) : loading ? (
        <div className="py-16 text-center text-xs text-muted-foreground font-mono space-y-2 border border-border/60 bg-card/40">
          <div className="inline-block size-5 border-2 border-primary border-t-transparent animate-spin" />
          <p>Retrieving ledger journal stream…</p>
        </div>
      ) : page.items.length === 0 ? (
        <div className="py-12 text-center border border-dashed border-border/80 bg-card/30 p-8 space-y-1.5">
          <p className="text-sm font-medium text-foreground">No Journal Entries Recorded</p>
          <p className="text-xs text-muted-foreground">
            No economic transactions matched the selected date window and account filter.
          </p>
        </div>
      ) : (
        <div className="space-y-3">
          {page.items.map((j) => {
            const isExpanded = Boolean(expanded[j.id]);
            const badgeInfo = formatEventType(j.event_type);
            const totalDebit = j.lines.reduce((s, l) => s + l.debit_kobo, 0);
            const totalCredit = j.lines.reduce((s, l) => s + l.credit_kobo, 0);
            const isBalanced = totalDebit === totalCredit;

            return (
              <Card
                key={j.id}
                className="border-border/80 bg-card/60 transition-colors hover:border-primary/40 rounded-none overflow-hidden"
              >
                {/* Entry Header Accordion Trigger */}
                <button
                  type="button"
                  onClick={() => toggleExpand(j.id)}
                  className="w-full text-left p-4 flex flex-wrap items-center justify-between gap-3 hover:bg-muted/20 transition-colors cursor-pointer select-none"
                >
                  <div className="flex items-start gap-3">
                    <div className="mt-0.5 text-muted-foreground">
                      {isExpanded ? <ChevronDown className="size-4 text-primary" /> : <ChevronRight className="size-4" />}
                    </div>
                    <div className="space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <Badge variant="outline" className={`font-mono text-[10px] uppercase ${badgeInfo.color}`}>
                          {badgeInfo.label}
                        </Badge>
                        <span className="font-semibold text-sm text-foreground">
                          {j.description}
                        </span>
                        <span className="text-[10px] font-mono text-muted-foreground">
                          ({j.environment})
                        </span>
                      </div>
                      <div className="flex flex-wrap items-center gap-3 text-xs text-muted-foreground font-mono">
                        <span className="flex items-center gap-1">
                          <Calendar className="size-3" />
                          <span>{financeTime(j.effective_at)}</span>
                        </span>
                        <span>·</span>
                        <span className="text-[11px] truncate max-w-xs">ID: {j.id}</span>
                      </div>
                    </div>
                  </div>

                  <div className="text-right font-mono">
                    <div className="flex items-center gap-2">
                      <span className="text-xs text-muted-foreground">Amount:</span>
                      <strong className="text-foreground text-sm font-bold tabular-nums">
                        {money(totalDebit)}
                      </strong>
                    </div>
                    <span className="inline-flex items-center gap-1 text-[10px] text-emerald-400">
                      <CheckCircle2 className="size-3" />
                      <span>Balanced</span>
                    </span>
                  </div>
                </button>

                {/* Expanded Details Panel */}
                {isExpanded && (
                  <div className="border-t border-border/40 p-4 bg-muted/10 space-y-4">
                    {/* Source Evidence Meta Strip */}
                    <div className="grid gap-2 sm:grid-cols-3 text-xs font-mono p-3 bg-card border border-border/40">
                      <div>
                        <span className="text-muted-foreground block text-[10px] uppercase tracking-wider">
                          Source Key
                        </span>
                        <strong className="text-foreground break-all">{j.source_key}</strong>
                      </div>
                      <div>
                        <span className="text-muted-foreground block text-[10px] uppercase tracking-wider">
                          Recorded Timestamp
                        </span>
                        <span className="text-foreground">{financeTime(j.recorded_at)}</span>
                      </div>
                      <div>
                        <span className="text-muted-foreground block text-[10px] uppercase tracking-wider">
                          Author / Actor
                        </span>
                        <span className="text-foreground">{j.actor_id || "System Engine"}</span>
                      </div>
                    </div>

                    {/* Double-Entry Ledger Lines Table */}
                    <div className="border border-border/60 bg-card overflow-x-auto">
                      <table className="w-full text-xs font-mono text-left">
                        <thead className="bg-muted/40 border-b border-border/40 text-[10px] uppercase text-muted-foreground font-semibold">
                          <tr>
                            <th className="py-2.5 px-3 w-1/2">Account / Subject Identity</th>
                            <th className="py-2.5 px-3 text-right">Debit (₦)</th>
                            <th className="py-2.5 px-3 text-right">Credit (₦)</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-border/30">
                          {j.lines.map((l, idx) => (
                            <tr key={idx} className="hover:bg-muted/10">
                              <td className="py-2 px-3">
                                <span className="font-semibold text-foreground block">
                                  {l.account.replaceAll("_", " ")}
                                </span>
                                {l.subject_id && (
                                  <span className="text-[10px] text-muted-foreground font-mono block break-all">
                                    Subject: {l.subject_id}
                                  </span>
                                )}
                              </td>
                              <td className="py-2 px-3 text-right tabular-nums text-foreground">
                                {l.debit_kobo > 0 ? money(l.debit_kobo) : "—"}
                              </td>
                              <td className="py-2 px-3 text-right tabular-nums text-foreground">
                                {l.credit_kobo > 0 ? money(l.credit_kobo) : "—"}
                              </td>
                            </tr>
                          ))}
                          <tr className="bg-muted/20 border-t border-border/60 font-bold">
                            <td className="py-2 px-3 text-[11px] uppercase tracking-wider text-muted-foreground">
                              Entry Balance
                            </td>
                            <td className="py-2 px-3 text-right tabular-nums text-emerald-400">
                              {money(totalDebit)}
                            </td>
                            <td className="py-2 px-3 text-right tabular-nums text-cyan-400">
                              {money(totalCredit)}
                            </td>
                          </tr>
                        </tbody>
                      </table>
                    </div>

                    {/* Structured Metadata Inspector */}
                    {j.metadata && Object.keys(j.metadata).length > 0 && (
                      <div className="space-y-1.5 text-xs font-mono">
                        <div className="flex items-center gap-1.5 text-muted-foreground text-[11px] uppercase font-sans font-semibold">
                          <FileCode className="size-3.5 text-primary" />
                          <span>Audit Evidence & Payload Parameters</span>
                        </div>
                        <div className="grid gap-2 sm:grid-cols-2 p-3 bg-card border border-border/40 text-[11px]">
                          {Object.entries(j.metadata).map(([key, val]) => (
                            <div key={key} className="break-all">
                              <span className="text-muted-foreground mr-1.5 font-sans font-medium">
                                {key}:
                              </span>
                              <span className="text-foreground font-mono">
                                {typeof val === "object" ? JSON.stringify(val) : String(val)}
                              </span>
                            </div>
                          ))}
                        </div>
                      </div>
                    )}
                  </div>
                )}
              </Card>
            );
          })}
        </div>
      )}

      {/* Pagination Controls */}
      <div className="flex items-center justify-between gap-3 border-t border-border/60 pt-4">
        <Button
          variant="outline"
          size="sm"
          disabled={!cursor || loading}
          onClick={() => {
            setCursor("");
          }}
          className="text-xs uppercase tracking-wider font-mono"
        >
          <ChevronLeft className="size-3.5 mr-1" />
          First Page
        </Button>

        {page.next_cursor && (
          <Button
            variant="outline"
            size="sm"
            disabled={loading}
            onClick={() => {
              setCursor(page.next_cursor || "");
            }}
            className="text-xs uppercase tracking-wider font-mono"
          >
            Next Page
            <ChevronRight className="size-3.5 ml-1" />
          </Button>
        )}
      </div>
    </div>
  );
}
