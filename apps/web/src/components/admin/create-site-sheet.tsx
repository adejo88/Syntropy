"use client";

import { useState } from "react";
import { Building2, Loader2, Plus } from "lucide-react";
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

const siteSchema = z.object({
  name: z.string().min(2, "Site name must be at least 2 characters"),
  timezone: z.string().min(1, "Timezone is required"),
});

export function CreateSiteSheet({
  token,
  onSuccess,
}: {
  token: string;
  onSuccess: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [timezone, setTimezone] = useState("Africa/Lagos");
  const [errors, setErrors] = useState<{ name?: string; timezone?: string }>({});
  const [apiError, setApiError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();

    const validation = siteSchema.safeParse({ name: name.trim(), timezone: timezone.trim() });
    if (!validation.success) {
      const fieldErrors = validation.error.flatten().fieldErrors;
      setErrors({
        name: fieldErrors.name?.[0],
        timezone: fieldErrors.timezone?.[0],
      });
      return;
    }

    setErrors({});
    setApiError(null);
    setLoading(true);

    try {
      const res = await authFetch("/v1/sites", token, {
        method: "POST",
        body: JSON.stringify(validation.data),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setApiError(body.error?.message || body.message || `Failed to create site (${res.status})`);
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
          Add Site
        </Button>
      </SheetTrigger>
      <SheetContent side="right" className="w-full sm:max-w-md flex flex-col justify-between p-8 bg-background border-l border-border">
        <form onSubmit={handleSubmit} className="flex flex-col h-full justify-between space-y-6">
          <div className="space-y-6">
            <SheetHeader className="space-y-2 border-b border-border/40 pb-5 text-left p-0">
              <div className="flex items-center gap-3">
                <div className="rounded-lg bg-primary/10 p-2 text-primary">
                  <Building2 className="size-5" />
                </div>
                <div>
                  <SheetTitle className="text-base font-bold tracking-wider uppercase text-foreground">
                    ADD PHYSICAL SITE
                  </SheetTitle>
                  <SheetDescription className="text-xs text-muted-foreground">
                    Create a new physical or logical location for your hotspot router fleet.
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
                <Label htmlFor="site-name-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  SITE NAME <span className="text-destructive">*</span>
                </Label>
                <Input
                  id="site-name-input"
                  placeholder="e.g. Campus Main Gate, Hostel Block A"
                  value={name}
                  onChange={(e) => {
                    setName(e.target.value);
                    if (errors.name) setErrors((prev) => ({ ...prev, name: undefined }));
                  }}
                  className={formInputStyle}
                />
                <p className="text-[11px] text-muted-foreground/80 pt-1">
                  Enter a clear name to identify this location in reporting and router mapping.
                </p>
                {errors.name && <p className="text-xs text-destructive pt-1">{errors.name}</p>}
              </div>

              <div className="space-y-2">
                <Label htmlFor="site-tz-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  TIMEZONE <span className="text-destructive">*</span>
                </Label>
                <Input
                  id="site-tz-input"
                  value={timezone}
                  onChange={(e) => {
                    setTimezone(e.target.value);
                    if (errors.timezone) setErrors((prev) => ({ ...prev, timezone: undefined }));
                  }}
                  placeholder="Africa/Lagos"
                  className={formInputStyle}
                />
                <p className="text-[11px] text-muted-foreground/80 pt-1">
                  IANA timezone string used for midnight resetting and daily revenue aggregation.
                </p>
                {errors.timezone && <p className="text-xs text-destructive pt-1">{errors.timezone}</p>}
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
              {loading ? "SAVING..." : "SAVE SITE"}
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
