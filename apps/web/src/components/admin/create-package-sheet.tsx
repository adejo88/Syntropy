"use client";

import { useState } from "react";
import { Loader2, Package as PackageIcon, Plus } from "lucide-react";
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

const packageSchema = z.object({
  name: z.string().min(2, "Package name must be at least 2 characters"),
  serviceType: z.enum(["hotspot", "pppoe"]),
  priceNaira: z.number().min(50, "Minimum price is ₦50"),
  durationHours: z.number().min(0.01, "Duration must be greater than 0"),
  rateLimit: z.string().min(1, "Rate limit string is required"),
  dataLimitGb: z.number().nullable().optional(),
  sharedUsers: z.number().min(1).max(10).default(1),
});

export function CreatePackageSheet({
  token,
  onSuccess,
}: {
  token: string;
  onSuccess: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [serviceType, setServiceType] = useState<"hotspot" | "pppoe">("hotspot");
  const [priceNaira, setPriceNaira] = useState("500");
  const [durationHours, setDurationHours] = useState("1");
  const [dataLimitGb, setDataLimitGb] = useState("");
  const [rateLimit, setRateLimit] = useState("2M/5M");
  const [sharedUsers, setSharedUsers] = useState("1");

  const [errors, setErrors] = useState<Record<string, string>>({});
  const [apiError, setApiError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();

    const validation = packageSchema.safeParse({
      name: name.trim(),
      serviceType,
      priceNaira: parseFloat(priceNaira) || 0,
      durationHours: parseFloat(durationHours) || 0,
      rateLimit: rateLimit.trim(),
      dataLimitGb: dataLimitGb ? parseFloat(dataLimitGb) : null,
      sharedUsers: parseInt(sharedUsers, 10) || 1,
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

      const res = await authFetch("/v1/packages", token, {
        method: "POST",
        body: JSON.stringify({
          name: validation.data.name,
          service_type: validation.data.serviceType,
          price_kobo: priceKobo,
          duration_sec: durationSec,
          data_bytes: dataBytes,
          rate_limit: validation.data.rateLimit,
          shared_users: validation.data.sharedUsers,
          active: true,
        }),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setApiError(body.error?.message || body.message || `Failed to create package (${res.status})`);
        return;
      }

      setName("");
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
        <Button size="sm">
          <Plus className="size-4" />
          Create Package
        </Button>
      </SheetTrigger>
      <SheetContent side="right" className="w-full sm:max-w-md flex flex-col justify-between p-8 bg-background border-l border-border overflow-y-auto">
        <form onSubmit={handleSubmit} className="flex flex-col h-full justify-between space-y-6">
          <div className="space-y-6">
            <SheetHeader className="space-y-2 border-b border-border/40 pb-5 text-left p-0">
              <div className="flex items-center gap-3">
                <div className="rounded-lg bg-amber-500/10 p-2 text-amber-500">
                  <PackageIcon className="size-5" />
                </div>
                <div>
                  <SheetTitle className="text-base font-bold tracking-wider uppercase text-foreground">
                    CREATE PACKAGE TARIFF
                  </SheetTitle>
                  <SheetDescription className="text-xs text-muted-foreground">
                    Define internet plan pricing, speed limits, and durations for customers.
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
                <Label htmlFor="pkg-service-select" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  SERVICE TYPE <span className="text-destructive">*</span>
                </Label>
                <select
                  id="pkg-service-select"
                  className="w-full rounded-none border-0 border-b border-border/60 bg-transparent px-0 py-2 text-sm text-foreground focus:border-b-primary focus:outline-none"
                  value={serviceType}
                  onChange={(e) => setServiceType(e.target.value as "hotspot" | "pppoe")}
                >
                  <option value="hotspot" className="bg-background text-foreground">Hotspot (WiFi PAP Login)</option>
                  <option value="pppoe" className="bg-background text-foreground">PPPoE (Fiber / Fixed Wireless)</option>
                </select>
              </div>

              <div className="space-y-2">
                <Label htmlFor="pkg-name-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  PACKAGE NAME <span className="text-destructive">*</span>
                </Label>
                <Input
                  id="pkg-name-input"
                  placeholder="e.g. 1 Hour 5M, 1 Day Unlimited"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className={formInputStyle}
                />
                <p className="text-[11px] text-muted-foreground/80 pt-1">
                  Public display name shown on captive portal and voucher printouts.
                </p>
                {errors.name && <p className="text-xs text-destructive pt-1">{errors.name}</p>}
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div className="space-y-2">
                  <Label htmlFor="pkg-price-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                    PRICE (NGN ₦) <span className="text-destructive">*</span>
                  </Label>
                  <Input
                    id="pkg-price-input"
                    type="number"
                    min="50"
                    step="50"
                    placeholder="500"
                    value={priceNaira}
                    onChange={(e) => setPriceNaira(e.target.value)}
                    className={formInputStyle}
                  />
                  {errors.priceNaira && <p className="text-xs text-destructive pt-1">{errors.priceNaira}</p>}
                </div>

                <div className="space-y-2">
                  <Label htmlFor="pkg-dur-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                    DURATION (HOURS) <span className="text-destructive">*</span>
                  </Label>
                  <Input
                    id="pkg-dur-input"
                    type="number"
                    min="0.1"
                    step="0.5"
                    placeholder="1"
                    value={durationHours}
                    onChange={(e) => setDurationHours(e.target.value)}
                    className={formInputStyle}
                  />
                  {errors.durationHours && <p className="text-xs text-destructive pt-1">{errors.durationHours}</p>}
                </div>
              </div>

              <div className="space-y-2">
                <Label htmlFor="pkg-rate-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  RATE LIMIT (UP/DOWN) <span className="text-destructive">*</span>
                </Label>
                <Input
                  id="pkg-rate-input"
                  placeholder="2M/5M"
                  value={rateLimit}
                  onChange={(e) => setRateLimit(e.target.value)}
                  className={formInputStyle}
                />
                <p className="text-[11px] text-muted-foreground/80 pt-1">
                  MikroTik RADIUS rate limit string (e.g. <code className="font-mono text-primary">2M/5M</code>).
                </p>
                {errors.rateLimit && <p className="text-xs text-destructive pt-1">{errors.rateLimit}</p>}
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div className="space-y-2">
                  <Label htmlFor="pkg-data-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                    DATA QUOTA (GB)
                  </Label>
                  <Input
                    id="pkg-data-input"
                    type="number"
                    min="0.1"
                    step="0.5"
                    placeholder="Unlimited if empty"
                    value={dataLimitGb}
                    onChange={(e) => setDataLimitGb(e.target.value)}
                    className={formInputStyle}
                  />
                </div>

                <div className="space-y-2">
                  <Label htmlFor="pkg-users-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                    SHARED DEVICES
                  </Label>
                  <Input
                    id="pkg-users-input"
                    type="number"
                    min="1"
                    max="10"
                    value={sharedUsers}
                    onChange={(e) => setSharedUsers(e.target.value)}
                    className={formInputStyle}
                  />
                </div>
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
              {loading ? "SAVING..." : "SAVE PACKAGE"}
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
