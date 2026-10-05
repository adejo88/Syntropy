"use client";

import { useState } from "react";
import { Clock, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { authFetch } from "@/lib/api";
import { extendHoursSchema } from "@/lib/validation/entitlement";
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

const formInputStyle =
  "h-10 rounded-none border-0 border-b border-border/60 bg-transparent px-0 text-sm text-foreground placeholder:text-muted-foreground/50 focus-visible:border-b-primary focus-visible:ring-0 focus-visible:ring-offset-0 focus:outline-none shadow-none";

export function ExtendEntitlementSheet({
  token,
  entitlementId,
  onSuccess,
}: {
  token: string;
  entitlementId: string;
  onSuccess: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [hours, setHours] = useState("1");
  const [apiError, setApiError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const parsed = extendHoursSchema.safeParse({ hours });
    if (!parsed.success) {
      setApiError(parsed.error.issues[0]?.message ?? "Enter a valid duration");
      return;
    }
    const h = parsed.data.hours;
    const extendSec = Math.max(60, Math.round(h * 3600));
    setApiError(null);
    setLoading(true);
    try {
      const res = await authFetch(
        `/v1/entitlements/${entitlementId}/extend`,
        token,
        {
          method: "POST",
          body: JSON.stringify({ extend_sec: extendSec }),
        },
      );
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setApiError(
          body.error?.message || body.message || `Extend failed (${res.status})`,
        );
        return;
      }
      toast.success(`Extended by ${h}h`);
      setOpen(false);
      onSuccess();
    } catch {
      setApiError("Network error. Could not reach Syntropy API.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger
        render={
          <Button type="button" variant="outline" size="xs" />
        }
      >
        <Clock className="size-3.5" />
        Extend
      </SheetTrigger>
      <SheetContent
        side="right"
        className="w-full sm:max-w-md flex flex-col p-8 bg-background border-l border-border overflow-y-auto"
      >
        <form onSubmit={handleSubmit} className="flex flex-col h-full space-y-6">
          <SheetHeader className="space-y-2 border-b border-border/40 pb-5 text-left p-0">
            <div className="flex items-center gap-3">
              <div className="rounded-lg bg-primary/10 p-2 text-primary">
                <Clock className="size-5" />
              </div>
              <div>
                <SheetTitle className="text-base font-bold tracking-wider uppercase">
                  Extend Access
                </SheetTitle>
                <SheetDescription className="text-xs">
                  Add wall-clock time to this entitlement and upgrade RADIUS.
                </SheetDescription>
              </div>
            </div>
          </SheetHeader>

          {apiError && (
            <Alert variant="destructive">
              <AlertDescription className="text-xs">{apiError}</AlertDescription>
            </Alert>
          )}

          <div className="space-y-2">
            <Label
              htmlFor="extend-hours"
              className="text-xs font-semibold tracking-wider uppercase text-muted-foreground"
            >
              Hours to add
            </Label>
            <Input
              id="extend-hours"
              type="number"
              min={0.01}
              step="any"
              inputMode="decimal"
              value={hours}
              onChange={(e) => setHours(e.target.value)}
              className={formInputStyle}
            />
            <p className="text-[11px] text-muted-foreground">
              Minimum API extension is 60 seconds.
            </p>
          </div>

          <div className="grid grid-cols-2 gap-3.5 mt-auto pt-6 border-t border-border/40">
            <Button
              type="button"
              variant="secondary"
              onClick={() => setOpen(false)}
              className="h-11 font-semibold tracking-wider uppercase text-xs"
            >
              Cancel
            </Button>
            <Button
              type="submit"
              disabled={loading}
              className="h-11 font-semibold tracking-wider uppercase text-xs"
            >
              {loading && <Loader2 className="size-4 animate-spin" />}
              Extend
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
