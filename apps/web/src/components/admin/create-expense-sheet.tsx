"use client";

import { useRef, useState } from "react";
import { Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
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
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { financeDate, financeRequest } from "@/lib/finance";
import { financialRequestKey, nairaToKobo } from "@/lib/money";

const categories = [
  { value: "bandwidth_transit", label: "Bandwidth & transit" },
  { value: "electricity_fuel", label: "Electricity & fuel" },
  { value: "tower_rent", label: "Tower & site rent" },
  { value: "hardware", label: "Hardware" },
  { value: "staff_salary", label: "Staff salary" },
  { value: "other", label: "Other expenses" },
];

export function CreateExpenseSheet({
  token,
  onSuccess,
}: {
  token: string;
  onSuccess: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [category, setCategory] = useState("bandwidth_transit");
  const request = useRef<{ payload: string; key: string } | null>(null);

  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setBusy(true);
    setError("");
    const form = e.currentTarget;
    const v = new FormData(form);
    try {
      const payload = JSON.stringify({
        category: category,
        title: String(v.get("title")).trim(),
        amount_kobo: nairaToKobo(String(v.get("amount"))),
        expense_date: v.get("date"),
        evidence_reference: String(v.get("evidence")).trim(),
        notes: String(v.get("notes")).trim(),
      });
      request.current = financialRequestKey(request.current, payload);
      await financeRequest(token, "/v1/expenses", {
        method: "POST",
        headers: { "Idempotency-Key": request.current.key },
        body: payload,
      });
      request.current = null;
      form.reset();
      setCategory("bandwidth_transit");
      setOpen(false);
      onSuccess();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not record expense");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Sheet
      open={open}
      onOpenChange={(value) => {
        if (!busy) setOpen(value);
      }}
    >
      <SheetTrigger
        render={
          <Button
            variant="outline"
            size="sm"
            className="h-8 text-xs font-mono uppercase tracking-wider gap-1.5 border-primary/40 hover:border-primary text-foreground cursor-pointer rounded-none"
          />
        }
      >
        <Plus className="size-3.5 text-primary" />
        <span>Record Expense</span>
      </SheetTrigger>
      <SheetContent className="overflow-y-auto p-6 bg-card border-l border-border rounded-none">
        <SheetHeader className="px-0">
          <SheetTitle className="text-base font-bold font-sans tracking-wide">
            Record an Expense
          </SheetTitle>
          <SheetDescription className="text-xs text-muted-foreground">
            Record the cost and invoice evidence. The amount remains payable
            until you record its cash or bank payment evidence.
          </SheetDescription>
        </SheetHeader>
        <form onSubmit={submit} className="mt-6 space-y-4 font-mono text-xs">
          <fieldset disabled={busy} className="space-y-4">
            <div className="space-y-1">
              <Label className="text-xs font-mono uppercase tracking-wider text-muted-foreground block">
                Category
              </Label>
              <Select
                value={category}
                onValueChange={(val) => setCategory(val ?? "bandwidth_transit")}
                items={categories}
              >
                <SelectTrigger className="w-full h-9 rounded-none border border-border bg-background px-3 text-xs font-mono text-foreground justify-between">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent className="bg-popover border border-border rounded-none text-xs font-mono">
                  <SelectGroup>
                    {categories.map((c) => (
                      <SelectItem
                        key={c.value}
                        value={c.value}
                        className="font-mono text-xs cursor-pointer"
                      >
                        {c.label}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </div>

            <div className="space-y-1">
              <Label className="text-xs font-mono uppercase tracking-wider text-muted-foreground block">
                Description
              </Label>
              <Input
                name="title"
                required
                minLength={2}
                maxLength={250}
                placeholder="e.g. October bandwidth invoice"
                className="h-9 rounded-none bg-background border-border text-xs font-mono"
              />
            </div>

            <div className="space-y-1">
              <Label className="text-xs font-mono uppercase tracking-wider text-muted-foreground block">
                Amount (₦)
              </Label>
              <Input
                name="amount"
                inputMode="decimal"
                required
                placeholder="0.00"
                className="h-9 rounded-none bg-background border-border text-xs font-mono tabular-nums"
              />
            </div>

            <div className="space-y-1">
              <Label className="text-xs font-mono uppercase tracking-wider text-muted-foreground block">
                Expense Date
              </Label>
              <Input
                name="date"
                type="date"
                defaultValue={financeDate()}
                max={financeDate()}
                required
                className="h-9 rounded-none bg-background border-border text-xs font-mono"
              />
            </div>

            <div className="space-y-1">
              <Label className="text-xs font-mono uppercase tracking-wider text-muted-foreground block">
                Invoice or Receipt Reference
              </Label>
              <Input
                name="evidence"
                required
                minLength={3}
                maxLength={1000}
                placeholder="Document reference or evidence location"
                className="h-9 rounded-none bg-background border-border text-xs font-mono"
              />
            </div>

            <div className="space-y-1">
              <Label className="text-xs font-mono uppercase tracking-wider text-muted-foreground block">
                Notes (Optional)
              </Label>
              <Input
                name="notes"
                maxLength={2000}
                placeholder="Additional audit or operational context"
                className="h-9 rounded-none bg-background border-border text-xs font-mono"
              />
            </div>
          </fieldset>

          {error && (
            <p role="alert" className="text-xs text-destructive font-mono">
              {error}
            </p>
          )}

          <div className="flex justify-end gap-2 border-t border-border/60 pt-4">
            <Button
              type="button"
              variant="outline"
              disabled={busy}
              onClick={() => setOpen(false)}
              className="text-xs font-mono uppercase rounded-none"
            >
              Cancel
            </Button>
            <Button
              type="submit"
              disabled={busy}
              className="text-xs font-mono uppercase rounded-none bg-primary text-primary-foreground font-semibold"
            >
              {busy ? "Recording…" : "Record Expense"}
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
