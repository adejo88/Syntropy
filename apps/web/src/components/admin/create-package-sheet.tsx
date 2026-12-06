"use client";

import { useState, type ReactNode } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Loader2, Package as PackageIcon, Plus } from "lucide-react";
import { toast } from "sonner";
import { authFetch } from "@/lib/api";
import {
  packageFormSchema,
  type PackageFormValues,
} from "@/lib/validation/package";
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
import { cn } from "@/lib/utils";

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
  const [apiError, setApiError] = useState<string | null>(null);
  const form = useForm<PackageFormValues>({
    resolver: zodResolver(packageFormSchema),
    defaultValues: {
      name: "",
      service_type: "hotspot",
      price_naira: 500,
      max_devices: 1,
      byte_limit: "",
      byte_unit: "MB",
      duration: 60,
      duration_unit: "Minute(s)",
      validity: "",
      validity_unit: "Day(s)",
      download_mbps: 5,
      upload_mbps: 2,
      notes: "",
      framed_pool: "",
    },
  });
  const name = form.watch("name");
  const serviceType = form.watch("service_type");
  const priceNaira = String(form.watch("price_naira") ?? "");
  const maxDevices = String(form.watch("max_devices") ?? "");
  const byteLimit = form.watch("byte_limit") ?? "";
  const byteUnit = form.watch("byte_unit");
  const duration = String(form.watch("duration") ?? "");
  const durationUnit = form.watch("duration_unit");
  const validity = form.watch("validity") ?? "";
  const validityUnit = form.watch("validity_unit");
  const downloadMbps = String(form.watch("download_mbps") ?? "");
  const uploadMbps = String(form.watch("upload_mbps") ?? "");
  const notes = form.watch("notes") ?? "";
  const framedPool = form.watch("framed_pool") ?? "";
  const setName = (v: string) => form.setValue("name", v, { shouldValidate: true });
  const setServiceType = (v: "hotspot" | "pppoe") =>
    form.setValue("service_type", v, { shouldValidate: true });
  const setPriceNaira = (v: string) =>
    form.setValue("price_naira", Number(v) as PackageFormValues["price_naira"], {
      shouldValidate: true,
    });
  const setMaxDevices = (v: string) =>
    form.setValue("max_devices", Number(v) as PackageFormValues["max_devices"], {
      shouldValidate: true,
    });
  const setByteLimit = (v: string) => form.setValue("byte_limit", v);
  const setByteUnit = (v: string) =>
    form.setValue("byte_unit", v as PackageFormValues["byte_unit"]);
  const setDuration = (v: string) =>
    form.setValue("duration", Number(v) as PackageFormValues["duration"], {
      shouldValidate: true,
    });
  const setDurationUnit = (v: string) =>
    form.setValue("duration_unit", v as PackageFormValues["duration_unit"]);
  const setValidity = (v: string) => form.setValue("validity", v);
  const setValidityUnit = (v: string) =>
    form.setValue("validity_unit", v as PackageFormValues["validity_unit"]);
  const setDownloadMbps = (v: string) =>
    form.setValue("download_mbps", Number(v) as PackageFormValues["download_mbps"], {
      shouldValidate: true,
    });
  const setUploadMbps = (v: string) =>
    form.setValue("upload_mbps", Number(v) as PackageFormValues["upload_mbps"], {
      shouldValidate: true,
    });
  const setNotes = (v: string) => form.setValue("notes", v);
  const setFramedPool = (v: string) => form.setValue("framed_pool", v);
  const rawErrors = form.formState.errors;
  const fieldErrors: Record<string, string> = {
    name: rawErrors.name?.message ?? "",
    price: rawErrors.price_naira?.message ?? "",
    devices: rawErrors.max_devices?.message ?? "",
    duration: rawErrors.duration?.message ?? "",
    download: rawErrors.download_mbps?.message ?? "",
    upload: rawErrors.upload_mbps?.message ?? "",
  };
  const loading = form.formState.isSubmitting;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const ok = await form.trigger();
    if (!ok) return;
    const values = form.getValues();
    setApiError(null);

    try {
      const durationSec = unitToSeconds(values.duration, values.duration_unit);
      const rateLimit = composeRate(
        String(values.download_mbps),
        String(values.upload_mbps),
      );
      let dataBytes: number | null = null;
      if (values.byte_limit?.trim()) {
        const b = parseFloat(values.byte_limit);
        if (Number.isFinite(b) && b > 0) {
          dataBytes = byteLimitToBytes(b, values.byte_unit);
        }
      }

      let validitySec: number | null = null;
      if (values.validity?.trim()) {
        const v = parseFloat(values.validity);
        if (Number.isFinite(v) && v > 0) {
          validitySec = unitToSeconds(v, values.validity_unit);
        }
      }

      const payload: Record<string, unknown> = {
        name: values.name.trim(),
        service_type: values.service_type,
        price_kobo: Math.round(values.price_naira * 100),
        duration_sec: durationSec,
        data_bytes: dataBytes,
        rate_limit: rateLimit,
        shared_users: values.max_devices,
        active: true,
      };
      if (values.service_type === "pppoe" && values.framed_pool?.trim()) {
        payload.framed_pool = values.framed_pool.trim();
      }
      if (validitySec) payload.validity_sec = validitySec;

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
          (dataBytes
            ? ` · ${values.byte_limit}${values.byte_unit} cap`
            : " · unlimited data"),
      );
      form.reset();
      setOpen(false);
      onSuccess();
    } catch {
      setApiError("Network error. Could not reach Syntropy API.");
    }
  };

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button size="sm" />}>
        <Plus className="size-4" />
        Create Package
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
                  Create Package / Voucher Plan
                </DialogTitle>
                <DialogDescription className="text-xs text-muted-foreground">
                  Max devices, data caps, duration, and download/upload speeds are enforced via RADIUS on MikroTik.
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
            {/* Service Type */}
            <Field label="Service Type" htmlFor="pkg-service">
              <select
                id="pkg-service"
                className={cn(formInputStyle, "w-full cursor-pointer")}
                value={serviceType}
                onChange={(e) =>
                  setServiceType(e.target.value as "hotspot" | "pppoe")
                }
              >
                <option value="hotspot">Hotspot (Wi-Fi captive)</option>
                <option value="pppoe">PPPoE (broadband)</option>
              </select>
            </Field>

            {/* Package Name */}
            <Field label="Package Name" htmlFor="pkg-name" required error={fieldErrors.name}>
              <Input
                id="pkg-name"
                placeholder="e.g. 2GB Daily"
                value={name}
                onChange={(e) => setName(e.target.value)}
                className={cn(formInputStyle, "w-full")}
              />
            </Field>

            {/* Price */}
            <Field label="Price (NGN ₦)" htmlFor="pkg-price" required error={fieldErrors.price}>
              <Input
                id="pkg-price"
                type="number"
                min={50}
                step="any"
                value={priceNaira}
                onChange={(e) => setPriceNaira(e.target.value)}
                className={cn(formInputStyle, "w-full")}
              />
            </Field>

            {/* Simultaneous devices (shared_users) — not seats on a voucher code */}
            <Field
              label="Simultaneous devices"
              htmlFor="pkg-devices"
              hint="1 = this login cannot be shared. Raise only if several devices may stay online on the same grant."
              error={fieldErrors.devices}
            >
              <Input
                id="pkg-devices"
                type="number"
                min={1}
                max={20}
                value={maxDevices}
                onChange={(e) => setMaxDevices(e.target.value)}
                className={cn(formInputStyle, "w-full")}
              />
            </Field>

            {/* Duration */}
            <Field
              label="Duration"
              htmlFor="pkg-duration"
              required
              hint="Online session time once connected"
              error={fieldErrors.duration}
            >
              <div className="flex items-center gap-2 w-full">
                <Input
                  id="pkg-duration"
                  type="number"
                  min={0}
                  step="any"
                  placeholder="e.g. 60"
                  value={duration}
                  onChange={(e) => setDuration(e.target.value)}
                  className={cn(formInputStyle, "flex-1 min-w-0", fieldErrors.duration && "border-destructive")}
                />
                <select
                  className={cn(formInputStyle, "w-32 shrink-0 cursor-pointer")}
                  value={durationUnit}
                  onChange={(e) => setDurationUnit(e.target.value)}
                >
                  <option value="Minute(s)">Minute(s)</option>
                  <option value="Hour(s)">Hour(s)</option>
                  <option value="Day(s)">Day(s)</option>
                </select>
              </div>
            </Field>

            {/* Byte Limit */}
            <Field
              label="Byte Limit"
              htmlFor="pkg-bytes"
              hint="Leave empty for unlimited data"
            >
              <div className="flex items-center gap-2 w-full">
                <Input
                  id="pkg-bytes"
                  type="number"
                  min={0}
                  step="any"
                  placeholder="e.g. 2048"
                  value={byteLimit}
                  onChange={(e) => setByteLimit(e.target.value)}
                  className={cn(formInputStyle, "flex-1 min-w-0")}
                />
                <select
                  className={cn(formInputStyle, "w-24 shrink-0 cursor-pointer")}
                  value={byteUnit}
                  onChange={(e) => setByteUnit(e.target.value)}
                >
                  <option value="KB">KB</option>
                  <option value="MB">MB</option>
                  <option value="GB">GB</option>
                </select>
              </div>
            </Field>

            {/* Download Limit */}
            <Field
              label="Download Limit"
              htmlFor="pkg-down"
              required
              error={fieldErrors.download}
            >
              <div className="flex items-center gap-2 w-full">
                <Input
                  id="pkg-down"
                  type="number"
                  min={0.1}
                  step="any"
                  placeholder="e.g. 5"
                  value={downloadMbps}
                  onChange={(e) => setDownloadMbps(e.target.value)}
                  className={cn(formInputStyle, "flex-1 min-w-0")}
                />
                <span className="flex h-10 w-20 shrink-0 items-center justify-center border border-border bg-muted/40 font-mono text-xs text-muted-foreground">
                  Mbps
                </span>
              </div>
            </Field>

            {/* Upload Limit */}
            <Field
              label="Upload Limit"
              htmlFor="pkg-up"
              required
              error={fieldErrors.upload}
            >
              <div className="flex items-center gap-2 w-full">
                <Input
                  id="pkg-up"
                  type="number"
                  min={0.1}
                  step="any"
                  placeholder="e.g. 2"
                  value={uploadMbps}
                  onChange={(e) => setUploadMbps(e.target.value)}
                  className={cn(formInputStyle, "flex-1 min-w-0")}
                />
                <span className="flex h-10 w-20 shrink-0 items-center justify-center border border-border bg-muted/40 font-mono text-xs text-muted-foreground">
                  Mbps
                </span>
              </div>
            </Field>

            {/* Validity Time */}
            <Field
              label="Validity Time"
              htmlFor="pkg-validity"
              hint="Optional wall-clock expiry (default = duration)"
            >
              <div className="flex items-center gap-2 w-full">
                <Input
                  id="pkg-validity"
                  type="number"
                  min={0}
                  step="any"
                  placeholder="Optional"
                  value={validity}
                  onChange={(e) => setValidity(e.target.value)}
                  className={cn(formInputStyle, "flex-1 min-w-0")}
                />
                <select
                  className={cn(formInputStyle, "w-32 shrink-0 cursor-pointer")}
                  value={validityUnit}
                  onChange={(e) => setValidityUnit(e.target.value)}
                >
                  <option value="Minute(s)">Minute(s)</option>
                  <option value="Hour(s)">Hour(s)</option>
                  <option value="Day(s)">Day(s)</option>
                </select>
              </div>
            </Field>

            {/* Notes or Framed Pool */}
            {serviceType === "pppoe" ? (
              <Field label="Framed IP Pool" htmlFor="pkg-pool">
                <Input
                  id="pkg-pool"
                  placeholder="e.g. pppoe-pool-1"
                  value={framedPool}
                  onChange={(e) => setFramedPool(e.target.value)}
                  className={cn(formInputStyle, "w-full")}
                />
              </Field>
            ) : (
              <Field label="Notes" htmlFor="pkg-notes">
                <Input
                  id="pkg-notes"
                  placeholder="Internal notes (not enforced)"
                  value={notes}
                  onChange={(e) => setNotes(e.target.value)}
                  className={cn(formInputStyle, "w-full")}
                />
              </Field>
            )}
          </div>

          {/* RADIUS Enforcement Summary Box */}
          <div className="border border-border/80 bg-muted/30 p-3 font-mono text-xs leading-relaxed text-muted-foreground">
            <span className="font-semibold text-foreground">RADIUS Enforcement: </span>
            <span className="text-primary font-bold">
              {composeRate(downloadMbps || "1", uploadMbps || "1")}
            </span>
            {" · "}
            <span>
              {duration ? `${duration} ${durationUnit}` : "0"} session
            </span>
            {byteLimit.trim() ? (
              <span> · {byteLimit} {byteUnit} cap</span>
            ) : (
              <span> · Unlimited data</span>
            )}
            <span> · {maxDevices} device(s)</span>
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
              {loading ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                "Create package"
              )}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

// Export alias CreatePackageModal for semantic usage
export { CreatePackageSheet as CreatePackageModal };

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
        className="text-xs font-semibold tracking-wider uppercase text-foreground"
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

