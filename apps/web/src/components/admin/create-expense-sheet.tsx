"use client";

import { useState } from "react";
import { Loader2, Plus, Receipt } from "lucide-react";
import { z } from "zod";
import { authFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Alert, AlertDescription } from "@/components/ui/alert";

const CATEGORIES = [
  { value: "bandwidth_transit", label: "Bandwidth & Internet Transit" },
  { value: "power_diesel", label: "Power & Generator Fuel" },
  { value: "site_rent", label: "Site Rent & Co-location" },
  { value: "maintenance", label: "Hardware & Maintenance" },
  { value: "commission", label: "Agent Commission" },
  { value: "other", label: "Other OPEX" },
];

const expenseSchema = z.object({
  category: z.string().min(1, "Please select a category"),
  title: z.string().min(2, "Description must be at least 2 characters"),
  amountNaira: z.number().min(1, "Amount must be at least ₦1"),
  expenseDate: z.string().min(1, "Date is required"),
  notes: z.string().optional(),
});

export function CreateExpenseSheet({
  token,
  onSuccess,
}: {
  token: string;
  onSuccess: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [category, setCategory] = useState("bandwidth_transit");
  const [title, setTitle] = useState("");
  const [amountNaira, setAmountNaira] = useState("");
  const [expenseDate, setExpenseDate] = useState(new Date().toISOString().split("T")[0]);
  const [notes, setNotes] = useState("");

  const [errors, setErrors] = useState<Record<string, string>>({});
  const [apiError, setApiError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();

    const validation = expenseSchema.safeParse({
      category,
      title: title.trim(),
      amountNaira: parseFloat(amountNaira) || 0,
      expenseDate,
      notes: notes.trim(),
    });

    if (!validation.success) {
      const fieldErrors = validation.error.flatten().fieldErrors;
      setErrors({
        title: fieldErrors.title?.[0] || "",
        amountNaira: fieldErrors.amountNaira?.[0] || "",
        expenseDate: fieldErrors.expenseDate?.[0] || "",
      });
      return;
    }

    setErrors({});
    setApiError(null);
    setLoading(true);

    try {
      const amountKobo = Math.round(validation.data.amountNaira * 100);

      const res = await authFetch("/v1/expenses", token, {
        method: "POST",
        body: JSON.stringify({
          category: validation.data.category,
          title: validation.data.title,
          amount_kobo: amountKobo,
          expense_date: validation.data.expenseDate,
          notes: validation.data.notes,
        }),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setApiError(body.error?.message || body.message || `Failed to record expense (${res.status})`);
        return;
      }

      setTitle("");
      setAmountNaira("");
      setNotes("");
      setOpen(false);
      onSuccess();
    } catch {
      setApiError("Network error. Could not reach Syntropy API.");
    } finally {
      setLoading(false);
    }
  };

  const formInputStyle =
    "h-10 rounded-none border-0 border-b border-border/60 bg-transparent px-0 text-sm text-foreground placeholder:text-muted-foreground/50 focus-visible:border-b-primary focus-visible:ring-0 focus-visible:ring-offset-0 focus:outline-none shadow-none";

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger>
        <Button size="sm" variant="outline">
          <Plus className="size-4" />
          Log Expense
        </Button>
      </SheetTrigger>
      <SheetContent side="right" className="w-full sm:max-w-md flex flex-col justify-between p-8 bg-background border-l border-border overflow-y-auto">
        <form onSubmit={handleSubmit} className="flex flex-col h-full justify-between space-y-6">
          <div className="space-y-6">
            <SheetHeader className="space-y-2 border-b border-border/40 pb-5 text-left p-0">
              <div className="flex items-center gap-3">
                <div className="rounded-lg bg-destructive/10 p-2 text-destructive">
                  <Receipt className="size-5" />
                </div>
                <div>
                  <SheetTitle className="text-base font-bold tracking-wider uppercase text-foreground">
                    LOG OPERATIONAL EXPENSE
                  </SheetTitle>
                  <SheetDescription className="text-xs text-muted-foreground">
                    Record network OPEX costs to compute accurate net P&L performance.
                  </SheetDescription>
                </div>
              </div>
            </SheetHeader>

            {apiError && (
              <Alert variant="destructive">
                <AlertDescription className="text-xs">{apiError}</AlertDescription>
              </Alert>
            )}

            <div className="space-y-6 pt-2">
              <div className="space-y-2">
                <Label htmlFor="exp-cat-select" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  EXPENSE CATEGORY <span className="text-destructive">*</span>
                </Label>
                <select
                  id="exp-cat-select"
                  className="w-full rounded-none border-0 border-b border-border/60 bg-transparent px-0 py-2 text-sm text-foreground focus:border-b-primary focus:outline-none"
                  value={category}
                  onChange={(e) => setCategory(e.target.value)}
                >
                  {CATEGORIES.map((c) => (
                    <option key={c.value} value={c.value} className="bg-background text-foreground">
                      {c.label}
                    </option>
                  ))}
                </select>
              </div>

              <div className="space-y-2">
                <Label htmlFor="exp-title-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  TITLE / DESCRIPTION <span className="text-destructive">*</span>
                </Label>
                <Input
                  id="exp-title-input"
                  placeholder="e.g. Main IXP Fiber Transit - August"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  className={formInputStyle}
                />
                <p className="text-[11px] text-muted-foreground/80 pt-1">
                  Provide a short title describing this operational payment or vendor bill.
                </p>
                {errors.title && <p className="text-xs text-destructive pt-1">{errors.title}</p>}
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div className="space-y-2">
                  <Label htmlFor="exp-amount-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                    AMOUNT (NGN ₦) <span className="text-destructive">*</span>
                  </Label>
                  <Input
                    id="exp-amount-input"
                    type="number"
                    min="1"
                    step="100"
                    placeholder="250000"
                    value={amountNaira}
                    onChange={(e) => setAmountNaira(e.target.value)}
                    className={formInputStyle}
                  />
                  {errors.amountNaira && <p className="text-xs text-destructive pt-1">{errors.amountNaira}</p>}
                </div>

                <div className="space-y-2">
                  <Label htmlFor="exp-date-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                    TRANSACTION DATE <span className="text-destructive">*</span>
                  </Label>
                  <Input
                    id="exp-date-input"
                    type="date"
                    value={expenseDate}
                    onChange={(e) => setExpenseDate(e.target.value)}
                    className={formInputStyle}
                  />
                  {errors.expenseDate && <p className="text-xs text-destructive pt-1">{errors.expenseDate}</p>}
                </div>
              </div>

              <div className="space-y-2">
                <Label htmlFor="exp-notes-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  NOTES (OPTIONAL)
                </Label>
                <Input
                  id="exp-notes-input"
                  placeholder="Invoice reference or receipt details"
                  value={notes}
                  onChange={(e) => setNotes(e.target.value)}
                  className={formInputStyle}
                />
              </div>
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3.5 w-full pt-6 border-t border-border/40 mt-auto">
            <Button
              type="button"
              variant="secondary"
              onClick={() => setOpen(false)}
              className="h-11 w-full font-semibold tracking-wider uppercase text-xs"
            >
              DISCARD
            </Button>
            <Button
              type="submit"
              disabled={loading}
              className="h-11 w-full font-semibold tracking-wider uppercase text-xs"
            >
              {loading && <Loader2 className="size-4 animate-spin" />}
              {loading ? "SAVING..." : "SAVE EXPENSE"}
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
