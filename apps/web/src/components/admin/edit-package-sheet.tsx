"use client";

import { useState } from "react";
import { Loader2, Pencil } from "lucide-react";
import { z } from "zod";
import { toast } from "sonner";
import {
  authFetch,
  formatDuration,
  formatNaira,
  type PortalPackage,
} from "@/lib/api";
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
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Alert, AlertDescription } from "@/components/ui/alert";

const packageSchema = z.object({
  name: z.string().min(2, "Package name must be at least 2 characters"),
  priceNaira: z.number().min(50, "Minimum price is ₦50"),
  durationHours: z.number().min(0.01, "Duration must be greater than 0"),
  rateLimit: z.string().min(1, "Rate limit string is required"),
  dataLimitGb: z.number().nullable().optional(),
  sharedUsers: z.number().min(1).max(10).default(1),
  framedPool: z.string().optional(),
  active: z.boolean(),
});

function fieldsFromPackage(pkg: PortalPackage) {
  return {
    name: pkg.name,
    priceNaira: String(pkg.price_kobo / 100),
    durationHours: String(pkg.duration_sec / 3600),
    dataLimitGb: pkg.data_bytes
      ? String(pkg.data_bytes / (1024 * 1024 * 1024))
      : "",
    rateLimit: pkg.rate_limit,
    sharedUsers: String(pkg.shared_users ?? 1),
    framedPool: pkg.framed_pool ?? "",
    active: pkg.active !== false,
  };
}

export function EditPackageSheet({
  token,
  pkg,
  onSuccess,
}: {
  token: string;
  pkg: PortalPackage;
  onSuccess: () => void;
}) {
  const initial = fieldsFromPackage(pkg);
  const [open, setOpen] = useState(false);
  const [name, setName] = useState(initial.name);
  const [priceNaira, setPriceNaira] = useState(initial.priceNaira);
  const [durationHours, setDurationHours] = useState(initial.durationHours);
  const [dataLimitGb, setDataLimitGb] = useState(initial.dataLimitGb);
  const [rateLimit, setRateLimit] = useState(initial.rateLimit);
  const [sharedUsers, setSharedUsers] = useState(initial.sharedUsers);
  const [framedPool, setFramedPool] = useState(initial.framedPool);
  const [active, setActive] = useState(initial.active);
  const [fupRate, setFupRate] = useState(pkg.fup_rate_limit ?? "");
  const [fupGb, setFupGb] = useState(
    pkg.fup_threshold_bytes
      ? String(pkg.fup_threshold_bytes / (1024 * 1024 * 1024))
      : "",
  );
  const [promoCode, setPromoCode] = useState(pkg.promo_code ?? "");
  const [promoPercent, setPromoPercent] = useState(
    pkg.promo_percent != null ? String(pkg.promo_percent) : "",
  );

  const [errors, setErrors] = useState<Record<string, string>>({});
  const [apiError, setApiError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleOpenChange = (next: boolean) => {
    setOpen(next);
    if (next) {
      const f = fieldsFromPackage(pkg);
      setName(f.name);
      setPriceNaira(f.priceNaira);
      setDurationHours(f.durationHours);
      setDataLimitGb(f.dataLimitGb);
      setRateLimit(f.rateLimit);
      setSharedUsers(f.sharedUsers);
      setFramedPool(f.framedPool);
      setActive(f.active);
      setFupRate(pkg.fup_rate_limit ?? "");
      setFupGb(
        pkg.fup_threshold_bytes
          ? String(pkg.fup_threshold_bytes / (1024 * 1024 * 1024))
          : "",
      );
      setPromoCode(pkg.promo_code ?? "");
      setPromoPercent(
        pkg.promo_percent != null ? String(pkg.promo_percent) : "",
      );
      setErrors({});
      setApiError(null);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const validation = packageSchema.safeParse({
      name: name.trim(),
      priceNaira: parseFloat(priceNaira) || 0,
      durationHours: parseFloat(durationHours) || 0,
      rateLimit: rateLimit.trim(),
      dataLimitGb: dataLimitGb ? parseFloat(dataLimitGb) : null,
      sharedUsers: parseInt(sharedUsers, 10) || 1,
      framedPool: framedPool.trim(),
      active,
    });

    if (!validation.success) {
      const fieldErrors = validation.error.flatten().fieldErrors;
      setErrors({
        name: fieldErrors.name?.[0] || "",
        priceNaira: fieldErrors.priceNaira?.[0] || "",
        durationHours: fieldErrors.durationHours?.[0] || "",
        rateLimit: fieldErrors.rateLimit?.[0] || "",
      });
      return;
    }

    setErrors({});
    setApiError(null);
    setLoading(true);

    try {
      const priceKobo = Math.round(validation.data.priceNaira * 100);
      const durationSec = Math.round(validation.data.durationHours * 3600);
      const dataBytes = validation.data.dataLimitGb
        ? Math.round(validation.data.dataLimitGb * 1024 * 1024 * 1024)
        : null;

      const body: Record<string, unknown> = {
        name: validation.data.name,
        price_kobo: priceKobo,
        duration_sec: durationSec,
        data_bytes: dataBytes,
        rate_limit: validation.data.rateLimit,
        shared_users: validation.data.sharedUsers,
        active: validation.data.active,
      };
      if (pkg.service_type === "pppoe") {
        body.framed_pool = validation.data.framedPool || null;
      }
      body.fup_rate_limit = fupRate.trim() || null;
      body.fup_threshold_bytes = fupGb
        ? Math.round(parseFloat(fupGb) * 1024 * 1024 * 1024)
        : null;
      body.promo_code = promoCode.trim() || null;
      body.promo_percent = promoPercent
        ? parseInt(promoPercent, 10)
        : null;

      const res = await authFetch(`/v1/packages/${pkg.id}`, token, {
        method: "PATCH",
        body: JSON.stringify(body),
      });

      if (!res.ok) {
        const errBody = await res.json().catch(() => ({}));
        setApiError(
          errBody.error?.message ||
            errBody.message ||
            `Failed to update package (${res.status})`,
        );
        return;
      }

      toast.success("Package updated");
      setOpen(false);
      onSuccess();
    } catch {
      setApiError("Network error. Could not reach Syntropy API.");
    } finally {
      setLoading(false);
    }
  };

  const listed = [
    name.trim() || "Untitled plan",
    formatNaira(Math.round((parseFloat(priceNaira) || 0) * 100)),
    formatDuration(Math.round((parseFloat(durationHours) || 0) * 3600)),
    rateLimit.trim(),
  ]
    .filter(Boolean)
    .join(" · ");

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger render={<Button type="button" variant="ghost" size="xs" />}>
        <Pencil className="size-3.5" />
        <span className="sr-only">Edit {pkg.name}</span>
      </DialogTrigger>
      <DialogContent className="sm:max-w-2xl">
        <form onSubmit={handleSubmit} className="space-y-6">
          <DialogHeader className="space-y-1.5 border-b border-border pb-4 text-left">
            <DialogTitle>Edit package tariff</DialogTitle>
            <DialogDescription className="text-xs">
              Pending payment intents keep immutable snapshots; edits apply to
              new sales only.
            </DialogDescription>
          </DialogHeader>

          {apiError && (
            <Alert variant="destructive">
              <AlertDescription className="text-xs">{apiError}</AlertDescription>
            </Alert>
          )}

          <div className="flex items-baseline justify-between gap-3 border-b border-b-input pb-2.5">
            <span className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
              Portal shows
            </span>
            <span className="font-mono text-sm">{listed}</span>
          </div>

          <div className="grid gap-5 sm:grid-cols-2">
            <div className="space-y-1.5">
              <span className="flex items-center gap-2 text-xs font-semibold tracking-wide uppercase">
                Service type
              </span>
              <p className="py-2 font-mono text-sm uppercase">{pkg.service_type}</p>
              <p className="text-xs text-muted-foreground">
                Fixed when the router is onboarded. Create a package to sell the
                other service.
              </p>
            </div>

            <TextField
              id="edit-pkg-name"
              label="Package name"
              required
              value={name}
              onChange={setName}
              error={errors.name}
            />
            <TextField
              id="edit-pkg-price"
              label="Price"
              required
              type="number"
              min={50}
              step="any"
              inputMode="decimal"
              value={priceNaira}
              onChange={setPriceNaira}
              hint="Naira, charged per code. ₦50 minimum."
              error={errors.priceNaira}
            />
            <TextField
              id="edit-pkg-dur"
              label="Duration"
              required
              type="number"
              min={0.01}
              step="any"
              inputMode="decimal"
              value={durationHours}
              onChange={setDurationHours}
              hint="Hours. 0.25 gives a 15-minute pass."
              error={errors.durationHours}
            />
            <TextField
              id="edit-pkg-rate"
              label="Rate limit"
              required
              mono
              value={rateLimit}
              onChange={setRateLimit}
              hint="RouterOS download/upload, e.g. 10M/10M."
              error={errors.rateLimit}
            />
            <TextField
              id="edit-pkg-data"
              label="Data quota"
              type="number"
              min={0}
              step="any"
              inputMode="decimal"
              placeholder="Unlimited"
              value={dataLimitGb}
              onChange={setDataLimitGb}
              hint="Gigabytes before the pass ends. Empty means unlimited."
            />
            <TextField
              id="edit-pkg-users"
              label="Simultaneous devices"
              type="number"
              min={1}
              max={10}
              step={1}
              inputMode="numeric"
              value={sharedUsers}
              onChange={setSharedUsers}
              hint="1 = this login cannot be shared. Raise only if several devices may stay online on the same grant."
            />
            {pkg.service_type === "pppoe" && (
              <TextField
                id="edit-pkg-pool"
                label="Framed IP pool"
                mono
                placeholder="pppoe-pool-1"
                value={framedPool}
                onChange={setFramedPool}
                hint="Address pool the router assigns from."
              />
            )}
          </div>

          <div className="space-y-4 border-t border-border pt-4">
            <span className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
              Fair use and promo
            </span>
            <div className="grid gap-5 sm:grid-cols-2">
              <TextField
                id="edit-pkg-fup-rate"
                label="FUP rate"
                mono
                placeholder="512k/512k"
                value={fupRate}
                onChange={setFupRate}
                hint="Speed after the cap. Empty leaves it uncapped."
              />
              <TextField
                id="edit-pkg-fup-gb"
                label="FUP after GB"
                type="number"
                min={0}
                step="any"
                inputMode="decimal"
                placeholder="No cap"
                value={fupGb}
                onChange={setFupGb}
                hint="How much data before the FUP rate applies."
              />
              <TextField
                id="edit-pkg-promo-code"
                label="Promo code"
                mono
                placeholder="LAUNCH10"
                value={promoCode}
                onChange={setPromoCode}
                hint="Customers type this at checkout."
              />
              <TextField
                id="edit-pkg-promo-pct"
                label="Promo discount %"
                type="number"
                min={1}
                max={100}
                step={1}
                inputMode="numeric"
                placeholder="10"
                value={promoPercent}
                onChange={setPromoPercent}
                hint="Needs a promo code above to do anything."
              />
            </div>
          </div>

          <div className="border-t border-border pt-4">
            <label className="flex items-start gap-3 text-sm">
              <Checkbox
                checked={active}
                onCheckedChange={(v) => setActive(v === true)}
                className="mt-0.5"
              />
              <span>
                <span className="block">Active on portal</span>
                <span className="block text-xs text-muted-foreground">
                  Unpublishing hides the plan from buyers. Codes already sold
                  keep working.
                </span>
              </span>
            </label>
          </div>

          <DialogFooter className="gap-3 sm:justify-end">
            <Button
              type="button"
              variant="outline"
              onClick={() => setOpen(false)}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={loading}>
              {loading && <Loader2 className="size-4 animate-spin" />}
              Save package
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function TextField({
  id,
  label,
  value,
  onChange,
  hint,
  error,
  required,
  type = "text",
  min,
  max,
  step,
  inputMode,
  placeholder,
  mono,
}: {
  id: string;
  label: string;
  value: string;
  onChange: (v: string) => void;
  hint?: string;
  error?: string;
  required?: boolean;
  type?: "text" | "number";
  min?: number;
  max?: number;
  step?: number | string;
  inputMode?: "numeric" | "decimal" | "text";
  placeholder?: string;
  mono?: boolean;
}) {
  const describedBy = error
    ? `${id}-error`
    : hint
      ? `${id}-hint`
      : undefined;
  return (
    <div className="space-y-1.5">
      <Label htmlFor={id}>
        {label}
        {required && (
          <span className="text-destructive" aria-hidden>
            *
          </span>
        )}
      </Label>
      <Input
        id={id}
        type={type}
        min={min}
        max={max}
        step={step}
        inputMode={inputMode}
        placeholder={placeholder}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        className={mono ? "font-mono" : undefined}
      />
      {error ? (
        <p id={`${id}-error`} className="text-xs text-destructive">
          {error}
        </p>
      ) : (
        hint && (
          <p id={`${id}-hint`} className="text-xs text-muted-foreground">
            {hint}
          </p>
        )
      )}
    </div>
  );
}

// Export alias EditPackageModal for semantic usage
export { EditPackageSheet as EditPackageModal };
