"use client";

import { useState } from "react";
import { Loader2, Plus } from "lucide-react";
import { authFetch, type Site } from "@/lib/api";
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

export function CreateRouterDialog({
  token,
  sites,
  onSuccess,
}: {
  token: string;
  sites: Site[];
  onSuccess: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [portalSlug, setPortalSlug] = useState("");
  const [siteId, setSiteId] = useState("");
  const [enforcementMode, setEnforcementMode] = useState<"radius" | "socket">("radius");
  const [hotspotLoginUrl, setHotspotLoginUrl] = useState("http://10.10.0.1/login");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim() || !portalSlug.trim() || !siteId) return;

    setLoading(true);
    setError(null);
    try {
      const res = await authFetch("/v1/routers", token, {
        method: "POST",
        body: JSON.stringify({
          name: name.trim(),
          portal_slug: portalSlug.trim().toLowerCase(),
          site_id: siteId,
          enforcement_mode: enforcementMode,
          hotspot_login_base_url: hotspotLoginUrl.trim() || "http://10.10.0.1/login",
        }),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setError(body.error?.message || body.message || `Failed (${res.status})`);
        return;
      }

      setName("");
      setPortalSlug("");
      setOpen(false);
      onSuccess();
    } catch {
      setError("Network error. Could not register router.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        render={
          <Button size="sm" disabled={sites.length === 0} />
        }
      >
        <Plus className="size-4" />
        Add Router
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>Register NAS Router</DialogTitle>
            <DialogDescription>
              Add a MikroTik router or access gateway to your site.
            </DialogDescription>
          </DialogHeader>

          {error && (
            <Alert variant="destructive" className="my-4">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}

          <div className="space-y-4 py-4">
            <div className="space-y-2">
              <Label htmlFor="router-site">Site</Label>
              <select
                id="router-site"
                className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background focus:outline-hidden focus:ring-2 focus:ring-ring"
                value={siteId}
                onChange={(e) => setSiteId(e.target.value)}
                required
              >
                <option value="">Select a site...</option>
                {sites.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.name}
                  </option>
                ))}
              </select>
            </div>

            <div className="space-y-2">
              <Label htmlFor="router-name">Router Name</Label>
              <Input
                id="router-name"
                placeholder="e.g. Gate AP, Core Router 1"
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
                required
              />
            </div>

            <div className="space-y-2">
              <Label htmlFor="router-slug">Portal Slug (URL path segment)</Label>
              <Input
                id="router-slug"
                placeholder="e.g. main-gate"
                value={portalSlug}
                onChange={(e) => setPortalSlug(e.target.value)}
                required
              />
            </div>

            <div className="space-y-2">
              <Label htmlFor="enforcement">Enforcement Mode</Label>
              <select
                id="enforcement"
                className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background focus:outline-hidden focus:ring-2 focus:ring-ring"
                value={enforcementMode}
                onChange={(e) => setEnforcementMode(e.target.value as "radius" | "socket")}
              >
                <option value="radius">RADIUS (FreeRADIUS SQL)</option>
                <option value="socket">Socket / WireGuard direct (Phase 4)</option>
              </select>
            </div>

            <div className="space-y-2">
              <Label htmlFor="hotspot-url">Hotspot Login Base URL</Label>
              <Input
                id="hotspot-url"
                placeholder="http://10.10.0.1/login"
                value={hotspotLoginUrl}
                onChange={(e) => setHotspotLoginUrl(e.target.value)}
              />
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
            <Button type="submit" disabled={loading || !name || !portalSlug || !siteId}>
              {loading && <Loader2 className="size-4 animate-spin" />}
              Register Router
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
