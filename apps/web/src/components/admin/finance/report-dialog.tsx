"use client";

import { useState } from "react";
import {
  Calendar,
  SlidersHorizontal,
  Download,
  Check,
  Clock,
  ShieldCheck,
  Filter,
} from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Badge } from "@/components/ui/badge";
import { financeDate } from "@/lib/finance";
import { cn } from "@/lib/utils";

export type ReportDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  period: { from: string; to: string };
  activePreset: string;
  account: string;
  trialBalance: { code: string; name: string }[];
  onApply: (params: {
    from: string;
    to: string;
    preset: string;
    account: string;
  }) => void;
  onExport: (params: { from: string; to: string; account: string }) => void;
  loading?: boolean;
};

export function computePresetRange(preset: string): { from: string; to: string } {
  const now = new Date();
  const todayStr = financeDate(now);
  const year = parseInt(todayStr.slice(0, 4), 10);
  const month = parseInt(todayStr.slice(5, 7), 10);

  if (preset === "today") {
    return { from: todayStr, to: todayStr };
  }
  if (preset === "7d") {
    const d = new Date(now.getTime() - 6 * 86400000);
    return { from: financeDate(d), to: todayStr };
  }
  if (preset === "mtd") {
    return { from: `${todayStr.slice(0, 7)}-01`, to: todayStr };
  }
  if (preset === "last_month") {
    const lastMonthStart = new Date(year, month - 2, 1);
    const lastMonthEnd = new Date(year, month - 1, 0);
    return {
      from: financeDate(lastMonthStart),
      to: financeDate(lastMonthEnd),
    };
  }
  if (preset === "qtd") {
    const currentQuarter = Math.floor((month - 1) / 3);
    const quarterStartMonth = currentQuarter * 3 + 1;
    const qStartStr = `${year}-${String(quarterStartMonth).padStart(2, "0")}-01`;
    return { from: qStartStr, to: todayStr };
  }
  if (preset === "ytd") {
    return { from: `${year}-01-01`, to: todayStr };
  }
  return { from: `${todayStr.slice(0, 7)}-01`, to: todayStr };
}

export function formatPeriodLabel(from: string, to: string, preset: string) {
  if (preset === "today" || from === to) return `Today`;
  if (preset === "7d") return `Last 7 Days`;
  if (preset === "mtd") return `This Month (MTD)`;
  if (preset === "last_month") return `Last Month`;
  if (preset === "qtd") return `Quarter to Date (QTD)`;
  if (preset === "ytd") return `Year to Date (YTD)`;
  return `Custom Range`;
}

export function ReportDialog({
  open,
  onOpenChange,
  period,
  activePreset,
  account,
  trialBalance,
  onApply,
  onExport,
  loading,
}: ReportDialogProps) {
  const [tempFrom, setTempFrom] = useState(period.from);
  const [tempTo, setTempTo] = useState(period.to);
  const [tempPreset, setTempPreset] = useState(activePreset);
  const [tempAccount, setTempAccount] = useState(account);
  const [basis, setBasis] = useState<"accrual" | "cash">("accrual");

  // Reset the draft whenever the dialog opens (or its inputs change while
  // open). Adjusting state during render avoids a cascading effect render.
  const syncKey = open
    ? JSON.stringify([period.from, period.to, activePreset, account])
    : null;
  const [syncedKey, setSyncedKey] = useState(syncKey);
  if (syncKey !== syncedKey) {
    setSyncedKey(syncKey);
    if (open) {
      setTempFrom(period.from);
      setTempTo(period.to);
      setTempPreset(activePreset);
      setTempAccount(account);
    }
  }

  const handleSelectPreset = (presetKey: string) => {
    setTempPreset(presetKey);
    const range = computePresetRange(presetKey);
    setTempFrom(range.from);
    setTempTo(range.to);
  };

  const handleApply = () => {
    onApply({
      from: tempFrom,
      to: tempTo,
      preset: tempPreset,
      account: tempAccount,
    });
    onOpenChange(false);
  };

  const handleExport = () => {
    onExport({
      from: tempFrom,
      to: tempTo,
      account: tempAccount,
    });
  };

  // Calculate day difference
  const daysDiff = Math.max(
    1,
    Math.round(
      (new Date(tempTo).getTime() - new Date(tempFrom).getTime()) / 86400000,
    ) + 1,
  );

  const presets = [
    { id: "today", label: "Today" },
    { id: "7d", label: "Last 7 Days" },
    { id: "mtd", label: "This Month (MTD)" },
    { id: "last_month", label: "Last Month" },
    { id: "qtd", label: "Quarter to Date" },
    { id: "ytd", label: "Year to Date" },
  ];

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg bg-card border-border p-6 rounded-none space-y-6">
        <DialogHeader className="px-0 pb-2 border-b border-border/60">
          <div className="flex items-center gap-2">
            <div className="size-7 rounded-none bg-primary/10 border border-primary/20 flex items-center justify-center text-primary">
              <SlidersHorizontal className="size-4" />
            </div>
            <div>
              <DialogTitle className="text-base font-bold font-sans tracking-wide">
                Financial Report Parameters
              </DialogTitle>
              <DialogDescription className="text-xs text-muted-foreground mt-0.5">
                Configure accounting period window, ledger scope, and recognition basis
              </DialogDescription>
            </div>
          </div>
        </DialogHeader>

        <div className="space-y-5">
          {/* Section 1: Period Presets */}
          <div className="space-y-2">
            <Label className="text-xs font-mono uppercase tracking-wider text-muted-foreground">
              Period Preset
            </Label>
            <div className="grid grid-cols-3 gap-1.5">
              {presets.map((p) => {
                const isSelected = tempPreset === p.id;
                return (
                  <Button
                    key={p.id}
                    type="button"
                    variant={isSelected ? "default" : "outline"}
                    size="sm"
                    onClick={() => handleSelectPreset(p.id)}
                    className={cn(
                      "h-8 text-xs font-mono rounded-none transition-colors cursor-pointer",
                      isSelected
                        ? "bg-primary text-primary-foreground font-semibold"
                        : "hover:bg-muted/30 text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {p.label}
                  </Button>
                );
              })}
            </div>
          </div>

          {/* Section 2: Date Range Controls */}
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <Label className="text-xs font-mono uppercase tracking-wider text-muted-foreground">
                Date Range Window
              </Label>
              <span className="text-[11px] font-mono text-primary font-semibold">
                {daysDiff} {daysDiff === 1 ? "day" : "days"} selected
              </span>
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1">
                <span className="text-[10px] font-mono text-muted-foreground block uppercase">
                  Start Date (From)
                </span>
                <div className="relative">
                  <Input
                    type="date"
                    value={tempFrom}
                    onChange={(e) => {
                      setTempFrom(e.target.value);
                      setTempPreset("custom");
                    }}
                    className="h-9 text-xs font-mono rounded-none bg-background border-border"
                    required
                  />
                </div>
              </div>

              <div className="space-y-1">
                <span className="text-[10px] font-mono text-muted-foreground block uppercase">
                  End Date (To)
                </span>
                <div className="relative">
                  <Input
                    type="date"
                    value={tempTo}
                    min={tempFrom}
                    onChange={(e) => {
                      setTempTo(e.target.value);
                      setTempPreset("custom");
                    }}
                    className="h-9 text-xs font-mono rounded-none bg-background border-border"
                    required
                  />
                </div>
              </div>
            </div>

            {/* Range Context Pill */}
            <div className="flex items-center gap-2 p-2.5 bg-muted/20 border border-border/40 text-[11px] font-mono text-muted-foreground">
              <Clock className="size-3 text-primary shrink-0" />
              <span>
                Standard Lagos accounting window (00:00:00 to 23:59:59 WAT)
              </span>
            </div>
          </div>

          {/* Section 3: Ledger Account Scope */}
          <div className="space-y-2">
            <Label className="text-xs font-mono uppercase tracking-wider text-muted-foreground">
              Ledger Account Scope
            </Label>
            <Select
              value={tempAccount || "all"}
              onValueChange={(val) =>
                setTempAccount(val === "all" ? "" : (val ?? ""))
              }
              items={[
                {
                  value: "all",
                  label: "All Accounts (Consolidated General Ledger)",
                },
                ...trialBalance.map((a) => ({
                  value: a.code,
                  label: `${a.code} — ${a.name}`,
                })),
              ]}
            >
              <SelectTrigger className="w-full h-9 rounded-none border border-border bg-background px-3 text-xs font-mono text-foreground focus:outline-primary cursor-pointer justify-between">
                <SelectValue placeholder="All Accounts (Consolidated General Ledger)" />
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
                    All Accounts (Consolidated General Ledger)
                  </SelectItem>
                  {trialBalance.map((a) => (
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
          </div>

          {/* Section 4: Accounting Basis */}
          <div className="space-y-2">
            <Label className="text-xs font-mono uppercase tracking-wider text-muted-foreground">
              Accounting Basis
            </Label>
            <div className="grid grid-cols-2 gap-2">
              <button
                type="button"
                onClick={() => setBasis("accrual")}
                className={cn(
                  "p-2.5 text-left border text-xs font-mono transition-colors cursor-pointer rounded-none",
                  basis === "accrual"
                    ? "border-primary bg-primary/10 text-foreground"
                    : "border-border bg-background text-muted-foreground hover:bg-muted/20",
                )}
              >
                <div className="font-semibold text-foreground flex items-center justify-between">
                  <span>Accrual Basis</span>
                  {basis === "accrual" && (
                    <Check className="size-3.5 text-primary" />
                  )}
                </div>
                <p className="text-[10px] text-muted-foreground mt-0.5 leading-tight">
                  Straight-line recognition over active service validity
                </p>
              </button>

              <button
                type="button"
                onClick={() => setBasis("cash")}
                className={cn(
                  "p-2.5 text-left border text-xs font-mono transition-colors cursor-pointer rounded-none",
                  basis === "cash"
                    ? "border-primary bg-primary/10 text-foreground"
                    : "border-border bg-background text-muted-foreground hover:bg-muted/20",
                )}
              >
                <div className="font-semibold text-foreground flex items-center justify-between">
                  <span>Cash Basis</span>
                  {basis === "cash" && (
                    <Check className="size-3.5 text-primary" />
                  )}
                </div>
                <p className="text-[10px] text-muted-foreground mt-0.5 leading-tight">
                  Collections and cash settlement receipts only
                </p>
              </button>
            </div>
          </div>
        </div>

        <DialogFooter className="px-0 pt-3 border-t border-border/60 flex flex-wrap items-center justify-between gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={handleExport}
            className="text-xs font-mono uppercase tracking-wider rounded-none gap-1.5 cursor-pointer"
          >
            <Download className="size-3.5" />
            <span>Export CSV</span>
          </Button>

          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => onOpenChange(false)}
              className="text-xs font-mono rounded-none cursor-pointer"
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="default"
              size="sm"
              onClick={handleApply}
              disabled={loading}
              className="text-xs font-mono uppercase tracking-wider rounded-none gap-1.5 cursor-pointer bg-primary text-primary-foreground font-semibold"
            >
              <Check className="size-3.5" />
              <span>Apply & Generate</span>
            </Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
