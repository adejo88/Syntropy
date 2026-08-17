"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Loader2, Palette, Save } from "lucide-react";
import { toast } from "sonner";
import {
  authFetch,
  type PortalBranding,
  type Site,
} from "@/lib/api";
import { brandingSchema } from "@/lib/validation/settings";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

const emptyBranding: PortalBranding = {
  logo_url: "",
  primary_color: "#22D3EE",
  welcome_message: "Welcome",
  support_phone: "",
  support_whatsapp: "",
  facebook_url: "",
  instagram_url: "",
  x_url: "",
  terms_url: "",
  background_url: "",
};

function normalizeBranding(raw: unknown): PortalBranding {
  if (!raw || typeof raw !== "object") return { ...emptyBranding };
  const b = raw as Record<string, unknown>;
  return {
    logo_url: String(b.logo_url ?? ""),
    primary_color: String(b.primary_color ?? "#22D3EE"),
    welcome_message: String(b.welcome_message ?? "Welcome"),
    support_phone: String(b.support_phone ?? ""),
    support_whatsapp: String(b.support_whatsapp ?? ""),
    facebook_url: String(b.facebook_url ?? ""),
    instagram_url: String(b.instagram_url ?? ""),
    x_url: String(b.x_url ?? ""),
    terms_url: String(b.terms_url ?? ""),
    background_url: String(b.background_url ?? ""),
  };
}

export function PortalBrandingPanel({ token }: { token: string }) {
  const [sites, setSites] = useState<Site[]>([]);
  const [siteId, setSiteId] = useState("");
  const [branding, setBranding] = useState<PortalBranding>(emptyBranding);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadSites = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await authFetch("/v1/sites", token);
      if (!res.ok) {
        setError("Failed to load sites");
        return;
      }
      const body = await res.json();
      const list: Site[] = body.items ?? body ?? [];
      setSites(list);
      if (list.length === 0) {
        setSiteId("");
        return;
      }
      setSiteId((prev) => {
        const id = prev && list.some((s) => s.id === prev) ? prev : list[0].id;
        const s = list.find((x) => x.id === id);
        if (s) setBranding(normalizeBranding(s.branding));
        return id;
      });
    } catch {
      setError("Could not reach API");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const t = window.setTimeout(() => void loadSites(), 0);
    return () => window.clearTimeout(t);
  }, [loadSites]);

  const onSelectSite = (id: string) => {
    setSiteId(id);
    const s = sites.find((x) => x.id === id);
    setBranding(normalizeBranding(s?.branding));
  };

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!siteId) return;
    const parsed = brandingSchema.safeParse(branding);
    if (!parsed.success) {
      toast.error(parsed.error.issues[0]?.message ?? "Check branding fields");
      return;
    }
    setSaving(true);
    try {
      const res = await authFetch(`/v1/sites/${siteId}/branding`, token, {
        method: "PUT",
        body: JSON.stringify({
          logo_url: branding.logo_url || null,
          primary_color: branding.primary_color || "#22D3EE",
          welcome_message: branding.welcome_message || "Welcome",
          support_phone: branding.support_phone || null,
          support_whatsapp: branding.support_whatsapp || null,
          facebook_url: branding.facebook_url || null,
          instagram_url: branding.instagram_url || null,
          x_url: branding.x_url || null,
          terms_url: branding.terms_url || null,
          background_url: branding.background_url || null,
        }),
      });
      if (!res.ok) {
        toast.error("Save failed");
        return;
      }
      toast.success("Portal branding saved");
      void loadSites();
    } catch {
      toast.error("Network error");
    } finally {
      setSaving(false);
    }
  };

  const primary = branding.primary_color || "#22D3EE";

  if (loading) return <Skeleton className="h-64 w-full" />;

  if (sites.length === 0) {
    return (
      <Card size="sm" className="max-w-lg">
        <CardHeader>
          <CardTitle className="normal-case text-base tracking-tight flex items-center gap-2">
            <Palette className="size-4 text-primary" />
            No sites yet
          </CardTitle>
          <CardDescription>
            Branding is per site (location). Create a site first, then style its
            captive portal splash.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Link
            href="/admin/sites"
            className={cn(buttonVariants({ size: "sm" }))}
          >
            Go to Sites & routers
          </Link>
        </CardContent>
      </Card>
    );
  }

  return (
    <div className="space-y-6">
      <div>
        <h3 className="text-lg font-semibold tracking-tight flex items-center gap-2">
          <Palette className="size-5 text-primary" />
          Captive portal branding
        </h3>
        <p className="text-sm text-muted-foreground mt-1">
          Theme shown on Gate <code className="font-mono text-xs">/p/[slug]</code>{" "}
          for routers under each site.
        </p>
      </div>

      {error && (
        <Alert variant="destructive">
          <AlertTitle>Error</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      <div className="grid gap-6 lg:grid-cols-2">
        <Card size="sm">
          <CardHeader>
            <CardTitle className="normal-case text-base tracking-tight">
              Editor
            </CardTitle>
            <CardDescription>Pick a site, edit, save.</CardDescription>
          </CardHeader>
          <CardContent>
            <form onSubmit={save} className="space-y-4">
              <div className="space-y-2">
                <Label htmlFor="brand-site">Site</Label>
                <select
                  id="brand-site"
                  className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                  value={siteId}
                  onChange={(e) => onSelectSite(e.target.value)}
                >
                  {sites.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.name}
                    </option>
                  ))}
                </select>
              </div>
              <div className="space-y-2">
                <Label htmlFor="welcome">Welcome message</Label>
                <Input
                  id="welcome"
                  value={branding.welcome_message ?? ""}
                  onChange={(e) =>
                    setBranding((b) => ({
                      ...b,
                      welcome_message: e.target.value,
                    }))
                  }
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-2">
                  <Label htmlFor="color">Primary color</Label>
                  <Input
                    id="color"
                    type="color"
                    value={primary}
                    onChange={(e) =>
                      setBranding((b) => ({
                        ...b,
                        primary_color: e.target.value,
                      }))
                    }
                    className="h-10 p-1"
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="color-hex">Hex</Label>
                  <Input
                    id="color-hex"
                    value={primary}
                    onChange={(e) =>
                      setBranding((b) => ({
                        ...b,
                        primary_color: e.target.value,
                      }))
                    }
                    className="font-mono text-xs"
                  />
                </div>
              </div>
              <div className="space-y-2">
                <Label htmlFor="logo">Logo URL</Label>
                <Input
                  id="logo"
                  placeholder="https://…"
                  value={branding.logo_url ?? ""}
                  onChange={(e) =>
                    setBranding((b) => ({ ...b, logo_url: e.target.value }))
                  }
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="bg">Background image URL</Label>
                <Input
                  id="bg"
                  value={branding.background_url ?? ""}
                  onChange={(e) =>
                    setBranding((b) => ({
                      ...b,
                      background_url: e.target.value,
                    }))
                  }
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-2">
                  <Label htmlFor="phone">Support phone</Label>
                  <Input
                    id="phone"
                    value={branding.support_phone ?? ""}
                    onChange={(e) =>
                      setBranding((b) => ({
                        ...b,
                        support_phone: e.target.value,
                      }))
                    }
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="wa">WhatsApp</Label>
                  <Input
                    id="wa"
                    placeholder="23480…"
                    value={branding.support_whatsapp ?? ""}
                    onChange={(e) =>
                      setBranding((b) => ({
                        ...b,
                        support_whatsapp: e.target.value,
                      }))
                    }
                  />
                </div>
              </div>
              <div className="grid gap-3 sm:grid-cols-3">
                <div className="space-y-2">
                  <Label htmlFor="fb">Facebook URL</Label>
                  <Input
                    id="fb"
                    placeholder="https://facebook.com/…"
                    value={branding.facebook_url ?? ""}
                    onChange={(e) =>
                      setBranding((b) => ({ ...b, facebook_url: e.target.value }))
                    }
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="ig">Instagram URL</Label>
                  <Input
                    id="ig"
                    placeholder="https://instagram.com/…"
                    value={branding.instagram_url ?? ""}
                    onChange={(e) =>
                      setBranding((b) => ({
                        ...b,
                        instagram_url: e.target.value,
                      }))
                    }
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="xurl">X URL</Label>
                  <Input
                    id="xurl"
                    placeholder="https://x.com/…"
                    value={branding.x_url ?? ""}
                    onChange={(e) =>
                      setBranding((b) => ({ ...b, x_url: e.target.value }))
                    }
                  />
                </div>
              </div>
              <div className="space-y-2">
                <Label htmlFor="terms">Terms URL</Label>
                <Input
                  id="terms"
                  value={branding.terms_url ?? ""}
                  onChange={(e) =>
                    setBranding((b) => ({ ...b, terms_url: e.target.value }))
                  }
                />
              </div>
              <Button type="submit" disabled={saving || !siteId}>
                {saving ? (
                  <Loader2 className="size-4 animate-spin" />
                ) : (
                  <Save className="size-4" />
                )}
                Save branding
              </Button>
            </form>
          </CardContent>
        </Card>

        <Card size="sm" className="overflow-hidden">
          <CardHeader>
            <CardTitle className="normal-case text-base tracking-tight">
              Live preview
            </CardTitle>
            <CardDescription>Approximate Gate splash look.</CardDescription>
          </CardHeader>
          <CardContent>
            <div
              className="border border-border p-6 min-h-[280px]"
              style={{
                background: branding.background_url
                  ? `linear-gradient(rgba(7,10,15,0.85), rgba(7,10,15,0.9)), url(${branding.background_url}) center/cover`
                  : undefined,
              }}
            >
              <div className="flex items-start gap-3 mb-6">
                <div
                  className="flex size-11 shrink-0 items-center justify-center border"
                  style={{
                    borderColor: `${primary}55`,
                    background: `${primary}22`,
                    color: primary,
                  }}
                >
                  {branding.logo_url ? (
                    // eslint-disable-next-line @next/next/no-img-element
                    <img
                      src={branding.logo_url}
                      alt=""
                      className="size-8 object-contain"
                    />
                  ) : (
                    <span className="text-xs font-bold">WiFi</span>
                  )}
                </div>
                <div>
                  <p
                    className="text-lg font-semibold"
                    style={{ color: primary }}
                  >
                    {branding.welcome_message || "Welcome"}
                  </p>
                  <p className="text-xs text-muted-foreground">
                    {sites.find((s) => s.id === siteId)?.name || "Site"}
                  </p>
                </div>
              </div>
              <div
                className="h-10 w-full border text-center text-sm leading-10 font-semibold"
                style={{
                  background: primary,
                  color: "#070A0F",
                  borderColor: primary,
                }}
              >
                Choose a package
              </div>
              {(branding.support_phone || branding.support_whatsapp) && (
                <p className="mt-4 text-[11px] text-muted-foreground">
                  Support: {branding.support_phone}
                  {branding.support_whatsapp
                    ? ` · WA ${branding.support_whatsapp}`
                    : ""}
                </p>
              )}
            </div>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
