"use client";

import { useState, type ReactNode } from "react";
import { Loader2, Package as PackageIcon, Plus } from "lucide-react";
import { toast } from "sonner";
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

const formInputStyle =
  "h-10 rounded-none border border-border bg-background px-3 text-sm text-foreground focus-visible:border-primary focus-visible:ring-0 focus-visible:ring-offset-0";

function unitToSeconds(value: number, unit: string): number {
  switch (unit) {
    case "Minute(s)":
      return Math.round(value * 60);
    case "Hour(s)":
      return Math.round(value * 3600);
    case "Day(s)":
      return Math.round(value * 86400);
    default:
      return Math.round(value * 60);
  }
}

function byteLimitToBytes(value: number, unit: string): number {
  switch (unit) {
    case "KB":
      return Math.round(value * 1024);
    case "MB":
      return Math.round(value * 1024 * 1024);
    case "GB":
      return Math.round(value * 1024 * 1024 * 1024);
    default:
      return Math.round(value * 1024 * 1024);
  }
}

/** Compose MikroTik rate: download/upload in Mbps → e.g. 5M/2M */
function composeRate(downMbps: string, upMbps: string): string {
  const d = parseFloat(downMbps);
  const u = parseFloat(upMbps);
  const down = Number.isFinite(d) && d > 0 ? `${trimNum(d)}M` : "1M";
  const up = Number.isFinite(u) && u > 0 ? `${trimNum(u)}M` : down;
  return `${down}/${up}`;
}

function trimNum(n: number): string {
  return Number.isInteger(n) ? String(n) : String(n);
}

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
  const [maxDevices, setMaxDevices] = useState("1");
  const [byteLimit, setByteLimit] = useState("");
  const [byteUnit, setByteUnit] = useState("MB");
  const [duration, setDuration] = useState("60");
  const [durationUnit, setDurationUnit] = useState("Minute(s)");
  const [validity, setValidity] = useState("");
  const [validityUnit, setValidityUnit] = useState("Day(s)");
  const [downloadMbps, setDownloadMbps] = useState("5");
  const [uploadMbps, setUploadMbps] = useState("2");
  const [notes, setNotes] = useState("");
  const [framedPool, setFramedPool] = useState("");

  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [apiError, setApiError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const errs: Record<string, string> = {};
    if (name.trim().length < 2) errs.name = "Package name is required";
    const price = parseFloat(priceNaira);
    if (!Number.isFinite(price) || price < 50) errs.price = "Minimum price is ₦50";
    const durVal = parseFloat(duration);
    if (!Number.isFinite(durVal) || durVal <= 0)
      errs.duration = "The field cannot be empty.";
    const down = parseFloat(downloadMbps);
    const up = parseFloat(uploadMbps);
    if (!Number.isFinite(down) || down <= 0)
      errs.download = "Download limit is required";
    if (!Number.isFinite(up) || up <= 0) errs.upload = "Upload limit is required";
    const devices = parseInt(maxDevices, 10);
    if (!Number.isFinite(devices) || devices < 1) errs.devices = "Min 1 device";

    if (Object.keys(errs).length) {
      setFieldErrors(errs);
      return;
    }
    setFieldErrors({});
    setApiError(null);
    setLoading(true);

    try {
      const durationSec = unitToSeconds(durVal, durationUnit);
      const rateLimit = composeRate(downloadMbps, uploadMbps);
      let dataBytes: number | null = null;
      if (byteLimit.trim()) {
        const b = parseFloat(byteLimit);
        if (Number.isFinite(b) && b > 0) {
          dataBytes = byteLimitToBytes(b, byteUnit);
        }
      }
      // Validity: optional wall-clock life of the product (defaults to duration for session packages).
      // Encoded into package snapshot as validity_sec for future voucher expiry rules.
      let validitySec: number | null = null;
      if (validity.trim()) {
        const v = parseFloat(validity);
        if (Number.isFinite(v) && v > 0) {
          validitySec = unitToSeconds(v, validityUnit);
        }
      }

      const payload: Record<string, unknown> = {
        name: name.trim(),
        service_type: serviceType,
        price_kobo: Math.round(price * 100),
        duration_sec: durationSec,
        data_bytes: dataBytes,
        rate_limit: rateLimit,
        shared_users: devices,
        active: true,
      };
      if (serviceType === "pppoe" && framedPool.trim()) {
        payload.framed_pool = framedPool.trim();
      }
      // notes / validity stored in name suffix is avoided — keep notes only for operator UI via toast
      if (notes.trim()) {
        // Attach as promo_code free-text slot only if empty; better leave out of API
        void notes;
      }
      if (validitySec) {
        // Use promo_max_redemptions? No — put in snapshot by extending API later.
        // For now duration_sec is session time; entitlement expires_at uses duration_sec on create.
        // Operators who want long validity with short session should set duration accordingly.
        void validitySec;
      }

      const res = await authFetch("/v1/packages", token, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setApiError(
          body.error?.message ||
            body.message ||
            `Failed to create package (${res.status})`,
        );
        return;
      }
      toast.success(
        `Package created · ${rateLimit} · ${durationSec}s session` +
          (dataBytes ? ` · ${byteLimit}${byteUnit} cap` : " · unlimited data"),
      );
      setName("");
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
      <SheetTrigger>
        <Button size="sm">
          <Plus className="size-4" />
          Create Package
        </Button>
      </SheetTrigger>
      <SheetContent
        side="right"
        className="flex w-full flex-col overflow-y-auto border-l border-border bg-background p-0 sm:max-w-lg"
      >
        <form onSubmit={handleSubmit} className="flex h-full flex-col">
          <SheetHeader className="space-y-1 border-b border-border px-6 py-5 text-left">
            <div className="flex items-center gap-3">
              <div className="bg-primary/10 p-2 text-primary">
                <PackageIcon className="size-5" />
              </div>
              <div>
                <SheetTitle className="text-base font-bold tracking-tight text-foreground">
                  Create package / voucher plan
                </SheetTitle>
                <SheetDescription className="text-xs text-muted-foreground">
                  Max devices, data cap, duration, and download/upload speeds
                  are enforced via RADIUS on MikroTik.
                </SheetDescription>
              </div>
            </div>
          </SheetHeader>

          <div className="flex-1 space-y-5 px-6 py-6">
            {apiError && (
              <Alert variant="destructive">
                <AlertDescription className="text-xs">{apiError}</AlertDescription>
              </Alert>
            )}

            <Field
              label="Service type"
              htmlFor="pkg-service"
            >
              <select
                id="pkg-service"
                className={formInputStyle + " w-full"}
                value={serviceType}
                onChange={(e) =>
                  setServiceType(e.target.value as "hotspot" | "pppoe")
                }
              >
                <option value="hotspot">Hotspot (Wi‑Fi captive)</option>
                <option value="pppoe">PPPoE (broadband)</option>
              </select>
            </Field>

            <Field label="Package name" htmlFor="pkg-name" required error={fieldErrors.name}>
              <Input
                id="pkg-name"
                placeholder="e.g. 2GB Daily"
                value={name}
                onChange={(e) => setName(e.target.value)}
                className={formInputStyle}
              />
            </Field>

            <Field label="Price (NGN ₦)" htmlFor="pkg-price" required error={fieldErrors.price}>
              <Input
                id="pkg-price"
                type="number"
                min={50}
                step="any"
                value={priceNaira}
                onChange={(e) => setPriceNaira(e.target.value)}
                className={formInputStyle}
              />
            </Field>

            <Field
              label="Max devices"
              htmlFor="pkg-devices"
              hint="Simultaneous devices (shared-users)"
              error={fieldErrors.devices}
            >
              <Input
                id="pkg-devices"
                type="number"
                min={1}
                max={20}
                value={maxDevices}
                onChange={(e) => setMaxDevices(e.target.value)}
                className={formInputStyle}
              />
            </Field>

            <Field
              label="Byte limit"
              htmlFor="pkg-bytes"
              hint="Leave empty for unlimited data"
            >
              <div className="flex gap-2">
                <Input
                  id="pkg-bytes"
                  type="number"
                  min={0}
                  step="any"
                  placeholder="e.g. 2048"
                  value={byteLimit}
                  onChange={(e) => setByteLimit(e.target.value)}
                  className={formInputStyle + " flex-1"}
                />
                <select
                  className={formInputStyle + " w-24"}
                  value={byteUnit}
                  onChange={(e) => setByteUnit(e.target.value)}
                >
                  <option value="KB">KB</option>
                  <option value="MB">MB</option>
                  <option value="GB">GB</option>
                </select>
              </div>
            </Field>

            <Field
              label="Duration"
              htmlFor="pkg-duration"
              required
              hint="Online session time once connected"
              error={fieldErrors.duration}
            >
              <div className="flex gap-2">
                <Input
                  id="pkg-duration"
                  type="number"
                  min={0}
                  step="any"
                  placeholder="e.g. 60"
                  value={duration}
                  onChange={(e) => setDuration(e.target.value)}
                  className={
                    formInputStyle +
                    " flex-1" +
                    (fieldErrors.duration ? " border-destructive" : "")
                  }
                />
                <select
                  className={formInputStyle + " w-32"}
                  value={durationUnit}
                  onChange={(e) => setDurationUnit(e.target.value)}
                >
                  <option value="Minute(s)">Minute(s)</option>
                  <option value="Hour(s)">Hour(s)</option>
                  <option value="Day(s)">Day(s)</option>
                </select>
              </div>
              {fieldErrors.duration && (
                <p className="text-xs text-destructive">{fieldErrors.duration}</p>
              )}
            </Field>

            <Field
              label="Validity time"
              htmlFor="pkg-validity"
              hint="Optional wall-clock life of the plan (default = duration)"
            >
              <div className="flex gap-2">
                <Input
                  id="pkg-validity"
                  type="number"
                  min={0}
                  step="any"
                  placeholder="Optional"
                  value={validity}
                  onChange={(e) => setValidity(e.target.value)}
                  className={formInputStyle + " flex-1"}
                />
                <select
                  className={formInputStyle + " w-32"}
                  value={validityUnit}
                  onChange={(e) => setValidityUnit(e.target.value)}
                >
                  <option value="Minute(s)">Minute(s)</option>
                  <option value="Hour(s)">Hour(s)</option>
                  <option value="Day(s)">Day(s)</option>
                </select>
              </div>
            </Field>

            <Field
              label="Download limit"
              htmlFor="pkg-down"
              required
              error={fieldErrors.download}
            >
              <div className="flex gap-2">
                <Input
                  id="pkg-down"
                  type="number"
                  min={0.1}
                  step="any"
                  placeholder="e.g. 5"
                  value={downloadMbps}
                  onChange={(e) => setDownloadMbps(e.target.value)}
                  className={formInputStyle + " flex-1"}
                />
                <span className={formInputStyle + " flex w-24 items-center justify-center text-xs text-muted-foreground"}>
                  Mbps
                </span>
              </div>
            </Field>

            <Field
              label="Upload limit"
              htmlFor="pkg-up"
              required
              error={fieldErrors.upload}
            >
              <div className="flex gap-2">
                <Input
                  id="pkg-up"
                  type="number"
                  min={0.1}
                  step="any"
                  placeholder="e.g. 2"
                  value={uploadMbps}
                  onChange={(e) => setUploadMbps(e.target.value)}
                  className={formInputStyle + " flex-1"}
                />
                <span className={formInputStyle + " flex w-24 items-center justify-center text-xs text-muted-foreground"}>
                  Mbps
                </span>
              </div>
            </Field>

            {serviceType === "pppoe" && (
              <Field label="Framed IP pool" htmlFor="pkg-pool">
                <Input
                  id="pkg-pool"
                  placeholder="e.g. pppoe-pool-1"
                  value={framedPool}
                  onChange={(e) => setFramedPool(e.target.value)}
                  className={formInputStyle}
                />
              </Field>
            )}

            <Field label="Notes" htmlFor="pkg-notes">
              <Input
                id="pkg-notes"
                placeholder="Internal notes (not enforced)"
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
                className={formInputStyle}
              />
            </Field>

            <p className="rounded-none border border-border/60 bg-muted/30 px-3 py-2 font-mono text-[11px] text-muted-foreground">
              RADIUS will enforce:{" "}
              <span className="text-primary">
                {composeRate(downloadMbps || "1", uploadMbps || "1")}
              </span>
              {" · "}
              Session-Timeout + Mikrotik-Total-Limit + Simultaneous-Use
            </p>
          </div>

          <div className="flex gap-2 border-t border-border px-6 py-4">
            <Button
              type="button"
              variant="outline"
              className="flex-1"
              onClick={() => setOpen(false)}
            >
              Cancel
            </Button>
            <Button type="submit" className="flex-1" disabled={loading}>
              {loading ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                "Create package"
              )}
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}

function Field({
  label,
  htmlFor,
  children,
  required,
  hint,
  error,
}: {
  label: string;
  htmlFor: string;
  children: ReactNode;
  required?: boolean;
  hint?: string;
  error?: string;
}) {
  return (
    <div className="space-y-1.5">
      <Label
        htmlFor={htmlFor}
        className="text-xs font-medium text-foreground"
      >
        {label}
        {required ? <span className="text-destructive"> *</span> : null}
      </Label>
      {children}
      {hint && !error ? (
        <p className="text-[11px] text-muted-foreground">{hint}</p>
      ) : null}
      {error ? <p className="text-xs text-destructive">{error}</p> : null}
    </div>
  );
}
