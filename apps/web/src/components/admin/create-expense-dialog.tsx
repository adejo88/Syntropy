"use client";

import { useState } from "react";
import { Loader2, Plus } from "lucide-react";
import { authFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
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

export function CreateExpenseDialog({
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
  const [expenseDate, setExpenseDate] = useState(
    new Date().toISOString().split("T")[0],
  );
  const [notes, setNotes] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!title.trim() || !amountNaira) return;

    setLoading(true);
    setError(null);
    try {
      const amountKobo = Math.round(parseFloat(amountNaira) * 100);

      const res = await authFetch("/v1/expenses", token, {
        method: "POST",
        body: JSON.stringify({
          category,
          title: title.trim(),
          amount_kobo: amountKobo,
          expense_date: expenseDate,
          notes: notes.trim(),
        }),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setError(body.error?.message || body.message || `Failed (${res.status})`);
        return;
      }

      setTitle("");
      setAmountNaira("");
      setNotes("");
      setOpen(false);
      onSuccess();
    } catch {
      setError("Network error. Could not record expense.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger>
        <Button size="sm" variant="outline">
          <Plus className="size-4" />
          Log Expense
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>Log Operational Expense</DialogTitle>
            <DialogDescription>
              Record network OPEX for financial P&L net profit accounting.
            </DialogDescription>
          </DialogHeader>

          {error && (
            <Alert variant="destructive" className="my-4">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}

          <div className="space-y-4 py-4">
            <div className="space-y-2">
              <Label htmlFor="exp-category">Expense Category</Label>
              <select
                id="exp-category"
                className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background focus:outline-hidden focus:ring-2 focus:ring-ring"
                value={category}
                onChange={(e) => setCategory(e.target.value)}
              >
                {CATEGORIES.map((c) => (
                  <option key={c.value} value={c.value}>
                    {c.label}
                  </option>
                ))}
              </select>
            </div>

            <div className="space-y-2">
              <Label htmlFor="exp-title">Title / Description</Label>
              <Input
                id="exp-title"
                placeholder="e.g. Main IXP Fiber Transit - August"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                required
              />
            </div>

            <div className="grid grid-cols-2 gap-4">
              <div className="space-y-2">
                <Label htmlFor="exp-amount">Amount (NGN ₦)</Label>
                <Input
                  id="exp-amount"
                  type="number"
                  min="1"
                  step="100"
                  placeholder="250000"
                  value={amountNaira}
                  onChange={(e) => setAmountNaira(e.target.value)}
                  required
                />
              </div>

              <div className="space-y-2">
                <Label htmlFor="exp-date">Date</Label>
                <Input
                  id="exp-date"
                  type="date"
                  value={expenseDate}
                  onChange={(e) => setExpenseDate(e.target.value)}
                  required
                />
              </div>
            </div>

            <div className="space-y-2">
              <Label htmlFor="exp-notes">Notes (Optional)</Label>
              <Input
                id="exp-notes"
                placeholder="Reference number or invoice details"
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
              />
            </div>
          </div>

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setOpen(false)}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={loading || !title.trim() || !amountNaira}>
              {loading && <Loader2 className="size-4 animate-spin" />}
              Save Expense
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
