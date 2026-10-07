"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { Loader2, Server } from "lucide-react";
import { toast } from "sonner";
import { authFetch, type Site } from "@/lib/api";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

// B3 Step 1 as a modal: register the router here. The parent opens the
// setup dialog in place; without onCreated, the setup route does that.

const inputStyle =
  "h-10 rounded-none border-0 border-b border-border/60 bg-transparent px-0 text-sm text-foreground placeholder:text-muted-foreground/50 focus-visible:border-b-primary focus-visible:ring-0 focus:outline-none shadow-none";
const labelStyle =
  "text-[11px] font-bold uppercase tracking-wider text-muted-foreground";

export function AddRouterModal({
  token,
  sites,
  defaultSiteId,
  open,
  onOpenChange,
  onCreated,
}: {
  token: string;
  sites: Site[];
  defaultSiteId?: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** When set, the parent opens setup in place instead of leaving the page. */
  onCreated?: (routerId: string) => void;
}) {
  const nav = useRouter();
  const [siteId, setSiteId] = useState(defaultSiteId ?? "");
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [slugTouched, setSlugTouched] = useState(false);
  const [loading, setLoading] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const errs: Record<string, string> = {};
    if (!siteId) errs.siteId = "Pick the site.";
    if (name.trim().length < 2) errs.name = "Give the router a name.";
    if (!/^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$/.test(slug))
      errs.slug = "Lowercase letters, numbers and dashes.";
    setErrors(errs);
    if (Object.keys(errs).length > 0) return;

    setLoading(true);
    try {
      const res = await authFetch("/v1/routers", token, {
        method: "POST",
        body: JSON.stringify({
          site_id: siteId,
          name: name.trim(),
          portal_slug: slug,
          enforcement_mode: "radius",
          hotspot_login_base_url: "http://10.10.0.1/login",
        }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        const msg = body.error?.message || `Registration failed (${res.status})`;
        if (res.status === 409 || /unique|duplicate|exists/i.test(msg)) {
          setErrors({ slug: "That portal URL is taken across all of Syntropy — pick another." });
        } else {
          setErrors({ slug: msg });
        }
        return;
      }
      const created = (await res.json()) as { id: string };
      toast.success(
        onCreated ? "Router registered" : "Router registered — continuing to install",
      );
      onOpenChange(false);
      if (onCreated) onCreated(created.id);
      else nav.push(`/admin/routers/${created.id}/setup`);
    } catch {
      setErrors({ slug: "Network error. Could not reach Syntropy API." });
    } finally {
      setLoading(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="rounded-none sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2 text-sm font-bold uppercase tracking-wider">
            <Server className="size-4 text-primary" />
            Register router
          </DialogTitle>
          <DialogDescription className="text-xs">
            Step 1 of 3 — next: the install kit (one command, no secrets) and the live stage rail.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="space-y-5">
          <div className="space-y-2">
            <Label htmlFor="arm-site" className={labelStyle}>
              Site <span className="text-destructive">*</span>
            </Label>
            <select
              id="arm-site"
              className="h-10 w-full rounded-none border-0 border-b border-border/60 bg-transparent px-0 py-2 text-sm focus:border-b-primary focus:outline-none"
              value={siteId}
              onChange={(e) => setSiteId(e.target.value)}
            >
              <option value="">Select a site…</option>
              {sites.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
            {errors.siteId ? <p className="text-xs text-destructive">{errors.siteId}</p> : null}
          </div>
          <div className="space-y-2">
            <Label htmlFor="arm-name" className={labelStyle}>
              Router name <span className="text-destructive">*</span>
            </Label>
            <Input
              id="arm-name"
              className={inputStyle}
              value={name}
              onChange={(e) => {
                setName(e.target.value);
                if (!slugTouched)
                  setSlug(
                    e.target.value.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, ""),
                  );
              }}
              placeholder="e.g. Gate Router"
            />
            {errors.name ? <p className="text-xs text-destructive">{errors.name}</p> : null}
          </div>
          <div className="space-y-2">
            <Label htmlFor="arm-slug" className={labelStyle}>
              Portal slug <span className="text-destructive">*</span>
            </Label>
            <Input
              id="arm-slug"
              className={`${inputStyle} font-mono`}
              value={slug}
              onChange={(e) => {
                setSlugTouched(true);
                setSlug(e.target.value);
              }}
              placeholder="gate-router"
            />
            <p className="text-[11px] text-muted-foreground">
              Public URL <span className="font-mono text-primary">/p/{slug || "…"}</span> · unique across
              all of Syntropy
            </p>
            {errors.slug ? <p className="text-xs text-destructive">{errors.slug}</p> : null}
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={loading}>
              {loading ? <Loader2 className="size-4 animate-spin" /> : null}
              Continue to install
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
