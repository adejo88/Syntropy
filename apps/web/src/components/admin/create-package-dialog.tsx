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

export function CreatePackageDialog({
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
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim() || !priceNaira || !durationHours) return;

    setLoading(true);
    setError(null);
    try {
      const priceKobo = Math.round(parseFloat(priceNaira) * 100);
      const durationSec = Math.round(parseFloat(durationHours) * 3600);
      const dataBytes = dataLimitGb ? Math.round(parseFloat(dataLimitGb) * 1024 * 1024 * 1024) : null;

      const res = await authFetch("/v1/packages", token, {
        method: "POST",
        body: JSON.stringify({
          name: name.trim(),
          service_type: serviceType,
          price_kobo: priceKobo,
          duration_sec: durationSec,
          data_bytes: dataBytes,
          rate_limit: rateLimit.trim() || "2M/5M",
          shared_users: parseInt(sharedUsers, 10) || 1,
          active: true,
        }),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setError(body.error?.message || body.message || `Failed (${res.status})`);
        return;
      }

      setName("");
      setOpen(false);
      onSuccess();
    } catch {
      setError("Network error. Could not create package.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button size="sm" />}>
        <Plus className="size-4" />
        Create Package
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>Create Package Tariff</DialogTitle>
            <DialogDescription>
              Define internet plan pricing, duration, and MikroTik speed limits.
            </DialogDescription>
          </DialogHeader>

          {error && (
            <Alert variant="destructive" className="my-4">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}

          <div className="space-y-4 py-4">
            <div className="grid grid-cols-2 gap-4">
              <div className="space-y-2">
                <Label htmlFor="pkg-type">Service Type</Label>
                <select
                  id="pkg-type"
                  className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background focus:outline-hidden focus:ring-2 focus:ring-ring"
                  value={serviceType}
                  onChange={(e) => setServiceType(e.target.value as "hotspot" | "pppoe")}
                >
                  <option value="hotspot">Hotspot (WiFi)</option>
                  <option value="pppoe">PPPoE (Fiber/Fixed)</option>
                </select>
              </div>

              <div className="space-y-2">
                <Label htmlFor="pkg-name">Package Name</Label>
                <Input
                  id="pkg-name"
                  placeholder="e.g. 1 Hour 5M, 1 Day Unlimited"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  required
                />
              </div>
            </div>

            <div className="grid grid-cols-2 gap-4">
              <div className="space-y-2">
                <Label htmlFor="pkg-price">Price (NGN ₦)</Label>
                <Input
                  id="pkg-price"
                  type="number"
                  min={50}
                  step="any"
                  inputMode="decimal"
                  placeholder="500"
                  value={priceNaira}
                  onChange={(e) => setPriceNaira(e.target.value)}
                  required
                />
              </div>

              <div className="space-y-2">
                <Label htmlFor="pkg-duration">Duration (Hours)</Label>
                <Input
                  id="pkg-duration"
                  type="number"
                  min={0.01}
                  step="any"
                  inputMode="decimal"
                  placeholder="1"
                  value={durationHours}
                  onChange={(e) => setDurationHours(e.target.value)}
                  required
                />
              </div>
            </div>

            <div className="grid grid-cols-2 gap-4">
              <div className="space-y-2">
                <Label htmlFor="pkg-rate">Rate Limit (Upload/Download)</Label>
                <Input
                  id="pkg-rate"
                  placeholder="2M/5M"
                  value={rateLimit}
                  onChange={(e) => setRateLimit(e.target.value)}
                />
              </div>

              <div className="space-y-2">
                <Label htmlFor="pkg-quota">Data Quota (GB, optional)</Label>
                <Input
                  id="pkg-quota"
                  type="number"
                  min={0}
                  step="any"
                  inputMode="decimal"
                  placeholder="Unlimited if empty"
                  value={dataLimitGb}
                  onChange={(e) => setDataLimitGb(e.target.value)}
                />
              </div>
            </div>

            <div className="space-y-2">
              <Label htmlFor="pkg-users">Simultaneous devices</Label>
              <Input
                id="pkg-users"
                type="number"
                min="1"
                max="10"
                value={sharedUsers}
                onChange={(e) => setSharedUsers(e.target.value)}
              />
              <p className="text-xs text-muted-foreground">
                1 = this login cannot be shared. Raise only if several devices
                may stay online on the same grant.
              </p>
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
            <Button type="submit" disabled={loading || !name.trim() || !priceNaira}>
              {loading && <Loader2 className="size-4 animate-spin" />}
              Save Package
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
