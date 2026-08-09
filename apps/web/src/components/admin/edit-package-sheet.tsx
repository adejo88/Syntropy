"use client";

import { useState } from "react";
import { Loader2, Pencil, Package as PackageIcon } from "lucide-react";
import { z } from "zod";
import { toast } from "sonner";
import { authFetch, type PortalPackage } from "@/lib/api";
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

const formInputStyle =
  "h-10 rounded-none border-0 border-b border-border/60 bg-transparent px-0 text-sm text-foreground placeholder:text-muted-foreground/50 focus-visible:border-b-primary focus-visible:ring-0 focus-visible:ring-offset-0 focus:outline-none shadow-none";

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

  return (
    <Sheet open={open} onOpenChange={handleOpenChange}>
      <SheetTrigger>
        <Button type="button" variant="ghost" size="xs">
          <Pencil className="size-3.5" />
        </Button>
      </SheetTrigger>
      <SheetContent
        side="right"
        className="w-full sm:max-w-md flex flex-col justify-between p-8 bg-background border-l border-border overflow-y-auto"
      >
        <form
          onSubmit={handleSubmit}
          className="flex flex-col h-full justify-between space-y-6"
        >
          <div className="space-y-6">
            <SheetHeader className="space-y-2 border-b border-border/40 pb-5 text-left p-0">
              <div className="flex items-center gap-3">
                <div className="rounded-lg bg-amber-500/10 p-2 text-amber-500">
                  <PackageIcon className="size-5" />
                </div>
                <div>
                  <SheetTitle className="text-base font-bold tracking-wider uppercase">
                    Edit Package
                  </SheetTitle>
                  <SheetDescription className="text-xs">
                    Pending payment intents keep immutable snapshots; edits apply
                    to new sales only.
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
                <Label className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  Service type
                </Label>
                <p className="text-sm font-mono uppercase text-foreground">
                  {pkg.service_type}
                </p>
              </div>

              <div className="space-y-2">
                <Label
                  htmlFor="edit-pkg-name"
                  className="text-xs font-semibold tracking-wider uppercase text-muted-foreground"
                >
                  Package name
                </Label>
                <Input
                  id="edit-pkg-name"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className={formInputStyle}
                />
                {errors.name && (
                  <p className="text-xs text-destructive">{errors.name}</p>
                )}
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div className="space-y-2">
                  <Label
                    htmlFor="edit-pkg-price"
                    className="text-xs font-semibold tracking-wider uppercase text-muted-foreground"
                  >
                    Price (₦)
                  </Label>
                  <Input
                    id="edit-pkg-price"
                    type="number"
                    min={50}
                    step="any"
                    inputMode="decimal"
                    value={priceNaira}
                    onChange={(e) => setPriceNaira(e.target.value)}
                    className={formInputStyle}
                  />
                  {errors.priceNaira && (
                    <p className="text-xs text-destructive">
                      {errors.priceNaira}
                    </p>
                  )}
                </div>
                <div className="space-y-2">
                  <Label
                    htmlFor="edit-pkg-dur"
                    className="text-xs font-semibold tracking-wider uppercase text-muted-foreground"
                  >
                    Duration (hours)
                  </Label>
                  <Input
                    id="edit-pkg-dur"
                    type="number"
                    min={0.01}
                    step="any"
                    inputMode="decimal"
                    value={durationHours}
                    onChange={(e) => setDurationHours(e.target.value)}
                    className={formInputStyle}
                  />
                  {errors.durationHours && (
                    <p className="text-xs text-destructive">
                      {errors.durationHours}
                    </p>
                  )}
                </div>
              </div>

              <div className="space-y-2">
                <Label
                  htmlFor="edit-pkg-rate"
                  className="text-xs font-semibold tracking-wider uppercase text-muted-foreground"
                >
                  Rate limit
                </Label>
                <Input
                  id="edit-pkg-rate"
                  value={rateLimit}
                  onChange={(e) => setRateLimit(e.target.value)}
                  className={formInputStyle}
                />
                {errors.rateLimit && (
                  <p className="text-xs text-destructive">{errors.rateLimit}</p>
                )}
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div className="space-y-2">
                  <Label
                    htmlFor="edit-pkg-data"
                    className="text-xs font-semibold tracking-wider uppercase text-muted-foreground"
                  >
                    Data quota (GB)
                  </Label>
                  <Input
                    id="edit-pkg-data"
                    type="number"
                    min={0}
                    step="any"
                    inputMode="decimal"
                    placeholder="Unlimited"
                    value={dataLimitGb}
                    onChange={(e) => setDataLimitGb(e.target.value)}
                    className={formInputStyle}
                  />
                </div>
                <div className="space-y-2">
                  <Label
                    htmlFor="edit-pkg-users"
                    className="text-xs font-semibold tracking-wider uppercase text-muted-foreground"
                  >
                    Shared devices
                  </Label>
                  <Input
                    id="edit-pkg-users"
                    type="number"
                    min={1}
                    max={10}
                    step={1}
                    inputMode="numeric"
                    value={sharedUsers}
                    onChange={(e) => setSharedUsers(e.target.value)}
                    className={formInputStyle}
                  />
                </div>
              </div>

              {pkg.service_type === "pppoe" && (
                <div className="space-y-2">
                  <Label
                    htmlFor="edit-pkg-pool"
                    className="text-xs font-semibold tracking-wider uppercase text-muted-foreground"
                  >
                    Framed IP pool
                  </Label>
                  <Input
                    id="edit-pkg-pool"
                    placeholder="e.g. pppoe-pool-1"
                    value={framedPool}
                    onChange={(e) => setFramedPool(e.target.value)}
                    className={formInputStyle}
                  />
                </div>
              )}

              <div className="grid grid-cols-2 gap-4 border-t border-border pt-3">
                <div className="space-y-2">
                  <Label className="text-xs uppercase text-muted-foreground">
                    FUP rate
                  </Label>
                  <Input
                    value={fupRate}
                    onChange={(e) => setFupRate(e.target.value)}
                    placeholder="512k/512k"
                    className={formInputStyle}
                  />
                </div>
                <div className="space-y-2">
                  <Label className="text-xs uppercase text-muted-foreground">
                    FUP after GB
                  </Label>
                  <Input
                    type="number"
                    min={0}
                    step="any"
                    inputMode="decimal"
                    value={fupGb}
                    onChange={(e) => setFupGb(e.target.value)}
                    className={formInputStyle}
                  />
                </div>
                <div className="space-y-2">
                  <Label className="text-xs uppercase text-muted-foreground">
                    Promo code
                  </Label>
                  <Input
                    value={promoCode}
                    onChange={(e) => setPromoCode(e.target.value)}
                    className={formInputStyle}
                  />
                </div>
                <div className="space-y-2">
                  <Label className="text-xs uppercase text-muted-foreground">
                    Promo %
                  </Label>
                  <Input
                    type="number"
                    min={1}
                    max={100}
                    step={1}
                    inputMode="numeric"
                    value={promoPercent}
                    onChange={(e) => setPromoPercent(e.target.value)}
                    className={formInputStyle}
                  />
                </div>
              </div>

              <div className="flex items-center justify-between border-t border-border pt-3">
                <Label
                  htmlFor="edit-pkg-active"
                  className="text-xs font-semibold uppercase text-muted-foreground"
                >
                  Active on portal
                </Label>
                <input
                  id="edit-pkg-active"
                  type="checkbox"
                  className="size-4 accent-primary"
                  checked={active}
                  onChange={(e) => setActive(e.target.checked)}
                />
              </div>
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3.5 w-full pt-6 border-t border-border/40 mt-auto">
            <Button
              type="button"
              variant="secondary"
              onClick={() => setOpen(false)}
              className="h-11 font-semibold tracking-wider uppercase text-xs"
            >
              Discard
            </Button>
            <Button
              type="submit"
              disabled={loading}
              className="h-11 font-semibold tracking-wider uppercase text-xs"
            >
              {loading && <Loader2 className="size-4 animate-spin" />}
              Save
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
