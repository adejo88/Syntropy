"use client";

import { useState } from "react";
import { Loader2, Pencil, Package as PackageIcon } from "lucide-react";
import { z } from "zod";
import { toast } from "sonner";
import { authFetch, type PortalPackage } from "@/lib/api";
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
  "h-10 rounded-none border border-border bg-background px-3 text-sm text-foreground focus-visible:border-primary focus-visible:ring-0 focus-visible:ring-offset-0";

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
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger>
        <Button type="button" variant="ghost" size="xs">
          <Pencil className="size-3.5" />
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-2xl border border-border bg-background p-6 shadow-2xl">
        <form onSubmit={handleSubmit} className="space-y-6">
          <DialogHeader className="space-y-1.5 border-b border-border pb-4 text-left">
            <div className="flex items-center gap-3">
              <div className="bg-primary/10 p-2.5 text-primary border border-primary/20">
                <PackageIcon className="size-5" />
              </div>
              <div>
                <DialogTitle className="text-base font-bold tracking-wider uppercase text-foreground">
                  Edit Package Tariff
                </DialogTitle>
                <DialogDescription className="text-xs text-muted-foreground">
                  Pending payment intents keep immutable snapshots; edits apply to new sales only.
                </DialogDescription>
              </div>
            </div>
          </DialogHeader>

          {apiError && (
            <Alert variant="destructive">
              <AlertDescription className="text-xs">{apiError}</AlertDescription>
            </Alert>
          )}

          <div className="grid gap-5 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label className="text-xs font-semibold tracking-wider uppercase text-foreground">
                Service Type
              </Label>
              <div className="flex h-10 items-center border border-border bg-muted/30 px-3 font-mono text-xs uppercase font-semibold text-foreground">
                {pkg.service_type}
              </div>
            </div>

            <div className="space-y-1.5">
              <Label
                htmlFor="edit-pkg-name"
                className="text-xs font-semibold tracking-wider uppercase text-foreground"
              >
                Package Name *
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

            <div className="space-y-1.5">
              <Label
                htmlFor="edit-pkg-price"
                className="text-xs font-semibold tracking-wider uppercase text-foreground"
              >
                Price (NGN ₦) *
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
                <p className="text-xs text-destructive">{errors.priceNaira}</p>
              )}
            </div>

            <div className="space-y-1.5">
              <Label
                htmlFor="edit-pkg-dur"
                className="text-xs font-semibold tracking-wider uppercase text-foreground"
              >
                Duration (Hours) *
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
                <p className="text-xs text-destructive">{errors.durationHours}</p>
              )}
            </div>

            <div className="space-y-1.5">
              <Label
                htmlFor="edit-pkg-rate"
                className="text-xs font-semibold tracking-wider uppercase text-foreground"
              >
                Rate Limit *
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

            <div className="space-y-1.5">
              <Label
                htmlFor="edit-pkg-data"
                className="text-xs font-semibold tracking-wider uppercase text-foreground"
              >
                Data Quota (GB)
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

            <div className="space-y-1.5">
              <Label
                htmlFor="edit-pkg-users"
                className="text-xs font-semibold tracking-wider uppercase text-foreground"
              >
                Max Concurrent Devices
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

            {pkg.service_type === "pppoe" && (
              <div className="space-y-1.5">
                <Label
                  htmlFor="edit-pkg-pool"
                  className="text-xs font-semibold tracking-wider uppercase text-foreground"
                >
                  Framed IP Pool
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
          </div>

          <div className="grid gap-4 sm:grid-cols-2 border-t border-border pt-4">
            <div className="space-y-1.5">
              <Label className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                FUP Rate
              </Label>
              <Input
                value={fupRate}
                onChange={(e) => setFupRate(e.target.value)}
                placeholder="512k/512k"
                className={formInputStyle}
              />
            </div>
            <div className="space-y-1.5">
              <Label className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                FUP After GB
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
            <div className="space-y-1.5">
              <Label className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                Promo Code
              </Label>
              <Input
                value={promoCode}
                onChange={(e) => setPromoCode(e.target.value)}
                className={formInputStyle}
              />
            </div>
            <div className="space-y-1.5">
              <Label className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                Promo Discount %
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
              className="text-xs font-semibold uppercase text-foreground"
            >
              Active on portal
            </Label>
            <input
              id="edit-pkg-active"
              type="checkbox"
              className="size-4 accent-primary cursor-pointer"
              checked={active}
              onChange={(e) => setActive(e.target.checked)}
            />
          </div>

          <DialogFooter className="flex gap-3 border-t border-border pt-4 sm:justify-end">
            <Button
              type="button"
              variant="outline"
              onClick={() => setOpen(false)}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={loading}>
              {loading && <Loader2 className="size-4 animate-spin" />}
              Save Package
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

// Export alias EditPackageModal for semantic usage
export { EditPackageSheet as EditPackageModal };

