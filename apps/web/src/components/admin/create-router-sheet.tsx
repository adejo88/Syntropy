"use client";

import { useState } from "react";
import { Loader2, Plus, Server } from "lucide-react";
import { z } from "zod";
import { authFetch, type Site } from "@/lib/api";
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

const routerSchema = z.object({
  siteId: z.string().min(1, "Please select a site"),
  name: z.string().min(2, "Router name must be at least 2 characters"),
  portalSlug: z
    .string()
    .min(2, "Portal slug must be at least 2 characters")
    .regex(/^[a-z0-9-]+$/, "Slug must contain only lowercase letters, numbers, and hyphens"),
  enforcementMode: z.enum(["radius", "socket"]),
  hotspotLoginUrl: z.string().url("Must be a valid HTTP URL").default("http://10.10.0.1/login"),
});

export function CreateRouterSheet({
  token,
  sites,
  onSuccess,
  defaultSiteId,
  triggerLabel,
  triggerVariant = "default",
  triggerSize = "sm",
}: {
  token: string;
  sites: Site[];
  onSuccess: () => void;
  /** Pre-select site when adding a router under a specific site. */
  defaultSiteId?: string;
  triggerLabel?: string;
  triggerVariant?: "default" | "outline" | "secondary" | "ghost";
  triggerSize?: "default" | "sm" | "xs" | "lg" | "icon" | "icon-sm";
}) {
  const [open, setOpen] = useState(false);
  const [siteId, setSiteId] = useState(defaultSiteId ?? "");
  const [name, setName] = useState("");
  const [portalSlug, setPortalSlug] = useState("");
  const [enforcementMode, setEnforcementMode] = useState<"radius" | "socket">("radius");
  const [hotspotLoginUrl, setHotspotLoginUrl] = useState("http://10.10.0.1/login");

  const [errors, setErrors] = useState<Record<string, string>>({});
  const [apiError, setApiError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();

    const validation = routerSchema.safeParse({
      siteId,
      name: name.trim(),
      portalSlug: portalSlug.trim().toLowerCase(),
      enforcementMode,
      hotspotLoginUrl: hotspotLoginUrl.trim() || "http://10.10.0.1/login",
    });

    if (!validation.success) {
      const fieldErrors = validation.error.flatten().fieldErrors;
      setErrors({
        siteId: fieldErrors.siteId?.[0] || "",
        name: fieldErrors.name?.[0] || "",
        portalSlug: fieldErrors.portalSlug?.[0] || "",
        hotspotLoginUrl: fieldErrors.hotspotLoginUrl?.[0] || "",
      });
      return;
    }

    setErrors({});
    setApiError(null);
    setLoading(true);

    try {
      const res = await authFetch("/v1/routers", token, {
        method: "POST",
        body: JSON.stringify({
          site_id: validation.data.siteId,
          name: validation.data.name,
          portal_slug: validation.data.portalSlug,
          enforcement_mode: validation.data.enforcementMode,
          hotspot_login_base_url: validation.data.hotspotLoginUrl,
        }),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setApiError(body.error?.message || body.message || `Failed to register router (${res.status})`);
        return;
      }

      setName("");
      setPortalSlug("");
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
    <Sheet
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (next && defaultSiteId) setSiteId(defaultSiteId);
      }}
    >
      <SheetTrigger>
        <Button
          size={triggerSize}
          variant={triggerVariant}
          disabled={sites.length === 0}
        >
          <Plus className="size-4" />
          {triggerLabel ?? "Add router"}
        </Button>
      </SheetTrigger>
      <SheetContent side="right" className="w-full sm:max-w-md flex flex-col justify-between p-8 bg-background border-l border-border overflow-y-auto">
        <form onSubmit={handleSubmit} className="flex flex-col h-full justify-between space-y-6">
          <div className="space-y-6">
            <SheetHeader className="space-y-2 border-b border-border/40 pb-5 text-left p-0">
              <div className="flex items-center gap-3">
                <div className="rounded-lg bg-emerald-500/10 p-2 text-emerald-500">
                  <Server className="size-5" />
                </div>
                <div>
                  <SheetTitle className="text-base font-bold tracking-wider uppercase text-foreground">
                    REGISTER NAS ROUTER
                  </SheetTitle>
                  <SheetDescription className="text-xs text-muted-foreground">
                    Connect a MikroTik router or access gateway to your network site.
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
                <Label htmlFor="router-site-select" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  TARGET SITE <span className="text-destructive">*</span>
                </Label>
                <select
                  id="router-site-select"
                  className="w-full rounded-none border-0 border-b border-border/60 bg-transparent px-0 py-2 text-sm text-foreground focus:border-b-primary focus:outline-none"
                  value={siteId}
                  onChange={(e) => setSiteId(e.target.value)}
                >
                  <option value="" className="bg-background text-foreground">Select a site...</option>
                  {sites.map((s) => (
                    <option key={s.id} value={s.id} className="bg-background text-foreground">
                      {s.name}
                    </option>
                  ))}
                </select>
                <p className="text-[11px] text-muted-foreground/80 pt-1">
                  Select the physical or campus site where this router is installed.
                </p>
                {errors.siteId && <p className="text-xs text-destructive pt-1">{errors.siteId}</p>}
              </div>

              <div className="space-y-2">
                <Label htmlFor="router-name-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  ROUTER NAME <span className="text-destructive">*</span>
                </Label>
                <Input
                  id="router-name-input"
                  placeholder="e.g. Gate Access Point, Core Mikrotik"
                  value={name}
                  onChange={(e) => {
                    setName(e.target.value);
                    if (!portalSlug) {
                      setPortalSlug(
                        e.target.value
                          .toLowerCase()
                          .replace(/[^a-z0-9]+/g, "-")
                          .replace(/^-|-$/g, ""),
                      );
                    }
                  }}
                  className={formInputStyle}
                />
                <p className="text-[11px] text-muted-foreground/80 pt-1">
                  Internal human-readable label for this gateway.
                </p>
                {errors.name && <p className="text-xs text-destructive pt-1">{errors.name}</p>}
              </div>

              <div className="space-y-2">
                <Label htmlFor="router-slug-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  PORTAL SLUG <span className="text-destructive">*</span>
                </Label>
                <Input
                  id="router-slug-input"
                  placeholder="e.g. main-gate"
                  value={portalSlug}
                  onChange={(e) => setPortalSlug(e.target.value)}
                  className={formInputStyle}
                />
                <p className="text-[11px] text-muted-foreground/80 pt-1">
                  URL path segment for captive portal landing page (e.g. <code className="font-mono text-primary">/p/main-gate</code>).
                </p>
                {errors.portalSlug && <p className="text-xs text-destructive pt-1">{errors.portalSlug}</p>}
              </div>

              <div className="space-y-2">
                <Label htmlFor="enforcement-select" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  AAA ENFORCEMENT MODE
                </Label>
                <select
                  id="enforcement-select"
                  className="w-full rounded-none border-0 border-b border-border/60 bg-transparent px-0 py-2 text-sm text-foreground focus:border-b-primary focus:outline-none"
                  value={enforcementMode}
                  onChange={(e) => setEnforcementMode(e.target.value as "radius" | "socket")}
                >
                  <option value="radius" className="bg-background text-foreground">RADIUS (FreeRADIUS SQL)</option>
                  <option value="socket" className="bg-background text-foreground">Socket Direct (Phase 4)</option>
                </select>
              </div>

              <div className="space-y-2">
                <Label htmlFor="hotspot-url-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  HOTSPOT LOGIN BASE URL
                </Label>
                <Input
                  id="hotspot-url-input"
                  placeholder="http://10.10.0.1/login"
                  value={hotspotLoginUrl}
                  onChange={(e) => setHotspotLoginUrl(e.target.value)}
                  className={formInputStyle}
                />
                <p className="text-[11px] text-muted-foreground/80 pt-1">
                  MikroTik Hotspot PAP login URL used to automatically submit authenticated PAP credentials.
                </p>
                {errors.hotspotLoginUrl && <p className="text-xs text-destructive pt-1">{errors.hotspotLoginUrl}</p>}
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
              {loading ? "SAVING..." : "REGISTER ROUTER"}
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
