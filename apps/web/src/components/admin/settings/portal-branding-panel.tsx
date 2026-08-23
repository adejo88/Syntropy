"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import {
  Building2,
  Check,
  Globe,
  HeadphonesIcon,
  Image as ImageIcon,
  Loader2,
  Palette,
  Save,
  Ticket,
  Upload,
  Wifi,
} from "lucide-react";
import { toast } from "sonner";
import { authFetch, type PortalBranding, type Site } from "@/lib/api";
import { AMENITY_CATALOG, stripEmoji } from "@/lib/amenities";
import { brandingSchema } from "@/lib/validation/settings";
import { PortalPreview } from "@/components/admin/settings/portal-preview";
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
import { Checkbox } from "@/components/ui/checkbox";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

export const THEME_PRESETS = [
  { id: "syntropy", name: "Syntropy teal", primary: "#00B8A9", description: "Default high-contrast teal" },
  { id: "emerald", name: "Emerald", primary: "#10B981", description: "Fast fiber green" },
  { id: "royal", name: "Royal", primary: "#3B82F6", description: "Corporate blue" },
  { id: "solar", name: "Solar", primary: "#F59E0B", description: "High-visibility amber" },
  { id: "violet", name: "Violet", primary: "#8B5CF6", description: "Lounge purple" },
  { id: "stealth", name: "Stealth", primary: "#0F172A", description: "Monochrome" },
];

const emptyBranding: PortalBranding = {
  logo_url: "",
  banner_url: "",
  background_url: "",
  primary_color: "#00B8A9",
  accent_color: "#00B8A9",
  secondary_color: "",
  theme_preset: "syntropy",
  welcome_message: "Welcome to Wi‑Fi",
  tagline: "Pay and connect in seconds",
  announcement_banner: "",
  amenities: ["100 Mbps Fiber", "Power Outlets"],
  default_tab: "plans",
  support_phone: "",
  support_whatsapp: "",
  location_note: "",
  facebook_url: "",
  instagram_url: "",
  tiktok_url: "",
  x_url: "",
  website_url: "",
  terms_url: "",
  custom_terms_text: "",
  show_ndpa_badge: true,
  show_logo: true,
  enable_online_payment: true,
};

function normalizeBranding(raw: unknown): PortalBranding {
  if (!raw || typeof raw !== "object") return { ...emptyBranding };
  const b = raw as Record<string, unknown>;
  const amenities = Array.isArray(b.amenities)
    ? b.amenities.map((x) => stripEmoji(String(x)))
    : emptyBranding.amenities;
  return {
    ...emptyBranding,
    logo_url: String(b.logo_url ?? ""),
    banner_url: String(b.banner_url ?? ""),
    background_url: String(b.background_url ?? ""),
    primary_color: String(b.primary_color ?? "#00B8A9"),
    accent_color: String(b.accent_color ?? b.primary_color ?? "#00B8A9"),
    secondary_color: String(b.secondary_color ?? ""),
    theme_preset: String(b.theme_preset ?? "syntropy"),
    welcome_message: String(b.welcome_message ?? emptyBranding.welcome_message),
    tagline: String(b.tagline ?? emptyBranding.tagline),
    announcement_banner: String(b.announcement_banner ?? ""),
    amenities,
    default_tab: String(b.default_tab ?? "plans"),
    support_phone: String(b.support_phone ?? ""),
    support_whatsapp: String(b.support_whatsapp ?? ""),
    location_note: String(b.location_note ?? ""),
    facebook_url: String(b.facebook_url ?? ""),
    instagram_url: String(b.instagram_url ?? ""),
    tiktok_url: String(b.tiktok_url ?? ""),
    x_url: String(b.x_url ?? ""),
    website_url: String(b.website_url ?? ""),
    terms_url: String(b.terms_url ?? ""),
    custom_terms_text: String(b.custom_terms_text ?? ""),
    show_ndpa_badge: b.show_ndpa_badge !== false,
    show_logo: b.show_logo !== false,
    enable_online_payment: b.enable_online_payment !== false,
  };
}

type SectionId = "theme" | "identity" | "media" | "behavior" | "support" | "legal";

const SECTIONS: { id: SectionId; label: string; icon: typeof Palette }[] = [
  { id: "theme", label: "Theme", icon: Palette },
  { id: "identity", label: "Identity", icon: Building2 },
  { id: "media", label: "Media", icon: ImageIcon },
  { id: "behavior", label: "Behavior", icon: Ticket },
  { id: "support", label: "Support", icon: HeadphonesIcon },
  { id: "legal", label: "Legal", icon: Globe },
];

export function PortalBrandingPanel({ token }: { token: string }) {
  const [sites, setSites] = useState<Site[]>([]);
  const [siteId, setSiteId] = useState("");
  const [branding, setBranding] = useState<PortalBranding>(emptyBranding);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [section, setSection] = useState<SectionId>("theme");
  const [previewState, setPreviewState] = useState<"plans" | "voucher" | "connected">("plans");
  const [showUrlFallback, setShowUrlFallback] = useState(false);
  const [newAmenity, setNewAmenity] = useState("");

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

  const uploadLogo = async (file: File) => {
    if (!siteId) return;
    setUploading(true);
    try {
      const fd = new FormData();
      fd.append("file", file);
      const res = await authFetch(`/v1/sites/${siteId}/media/logo`, token, {
        method: "POST",
        body: fd,
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Upload failed");
        return;
      }
      const body = (await res.json()) as { url: string };
      setBranding((b) => ({ ...b, logo_url: body.url, show_logo: true }));
      toast.success("Logo uploaded");
    } catch {
      toast.error("Upload failed");
    } finally {
      setUploading(false);
    }
  };

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!siteId) return;
    const payload = {
      ...branding,
      logo_url: branding.logo_url?.trim() || null,
      banner_url: branding.banner_url?.trim() || null,
      background_url: branding.background_url?.trim() || null,
      amenities: (branding.amenities ?? []).map(stripEmoji).filter(Boolean),
      show_logo: branding.show_logo !== false,
      enable_online_payment: branding.enable_online_payment !== false,
    };
    const parsed = brandingSchema.safeParse(payload);
    if (!parsed.success) {
      toast.error(parsed.error.issues[0]?.message ?? "Check form values");
      return;
    }
    setSaving(true);
    try {
      const res = await authFetch(`/v1/sites/${siteId}/branding`, token, {
        method: "PUT",
        body: JSON.stringify(parsed.data),
      });
      if (!res.ok) {
        toast.error("Failed to save branding");
        return;
      }
      toast.success("Branding published");
      void loadSites();
    } catch {
      toast.error("Network error");
    } finally {
      setSaving(false);
    }
  };

  const primary = branding.primary_color || "#00B8A9";
  const siteName = sites.find((s) => s.id === siteId)?.name || "Venue";

  if (loading) return <Skeleton className="h-96 w-full" />;

  if (sites.length === 0) {
    return (
      <Card size="sm" className="max-w-lg">
        <CardHeader>
          <CardTitle className="text-base tracking-tight flex items-center gap-2">
            <Palette className="size-4 text-primary" />
            No sites yet
          </CardTitle>
          <CardDescription>
            Branding is per venue. Create a site first.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Link href="/admin/sites" className={cn(buttonVariants({ size: "sm" }))}>
            Create a site
          </Link>
        </CardContent>
      </Card>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-4">
        <div>
          <h3 className="text-lg font-semibold tracking-tight">Captive portal</h3>
          <p className="text-sm text-muted-foreground">
            What guests see at `/p/[slug]` after joining Wi‑Fi.
          </p>
        </div>
        <div className="space-y-1">
          <Label htmlFor="brand-site" className="text-xs">
            Site
          </Label>
          <select
            id="brand-site"
            className="h-10 border border-input bg-background px-3 text-sm"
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
      </div>

      {error ? (
        <Alert variant="destructive">
          <AlertTitle>Error</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}

      <div className="grid items-start gap-6 xl:grid-cols-12">
        <div className="space-y-4 xl:col-span-7">
          <div className="flex gap-1 overflow-x-auto border-b border-border">
            {SECTIONS.map((s) => {
              const Icon = s.icon;
              const on = section === s.id;
              return (
                <button
                  key={s.id}
                  type="button"
                  onClick={() => setSection(s.id)}
                  className={cn(
                    "flex shrink-0 items-center gap-1.5 border-b-2 px-3 py-2 text-sm font-medium",
                    on
                      ? "border-primary text-foreground"
                      : "border-transparent text-muted-foreground hover:text-foreground",
                  )}
                >
                  <Icon className="size-3.5" />
                  {s.label}
                </button>
              );
            })}
          </div>

          <form onSubmit={save} className="space-y-4">
            {section === "theme" && (
              <Card size="sm">
                <CardHeader>
                  <CardTitle className="text-base normal-case tracking-tight">
                    Colors
                  </CardTitle>
                  <CardDescription>
                    Buttons and highlights on the splash screen.
                  </CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                  <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                    {THEME_PRESETS.map((preset) => {
                      const selected = branding.primary_color === preset.primary;
                      return (
                        <button
                          key={preset.id}
                          type="button"
                          onClick={() =>
                            setBranding((b) => ({
                              ...b,
                              primary_color: preset.primary,
                              accent_color: preset.primary,
                              theme_preset: preset.id,
                            }))
                          }
                          className={cn(
                            "flex items-center gap-2 border p-2.5 text-left text-sm",
                            selected
                              ? "border-primary bg-primary/5"
                              : "border-border hover:bg-muted/40",
                          )}
                        >
                          <span
                            className="size-4 shrink-0"
                            style={{ backgroundColor: preset.primary }}
                          />
                          {preset.name}
                        </button>
                      );
                    })}
                  </div>
                  <div className="flex items-center gap-2">
                    <Input
                      type="color"
                      value={primary}
                      onChange={(e) =>
                        setBranding((b) => ({
                          ...b,
                          primary_color: e.target.value,
                          accent_color: e.target.value,
                        }))
                      }
                      className="h-10 w-14 cursor-pointer p-1"
                    />
                    <Input
                      value={primary}
                      onChange={(e) =>
                        setBranding((b) => ({
                          ...b,
                          primary_color: e.target.value,
                          accent_color: e.target.value,
                        }))
                      }
                      className="font-mono text-sm uppercase"
                    />
                  </div>
                </CardContent>
              </Card>
            )}

            {section === "identity" && (
              <Card size="sm">
                <CardHeader>
                  <CardTitle className="text-base normal-case tracking-tight">
                    Welcome copy
                  </CardTitle>
                </CardHeader>
                <CardContent className="space-y-3">
                  <div className="space-y-1.5">
                    <Label htmlFor="welcome">Heading</Label>
                    <Input
                      id="welcome"
                      value={branding.welcome_message ?? ""}
                      onChange={(e) =>
                        setBranding((b) => ({ ...b, welcome_message: e.target.value }))
                      }
                    />
                  </div>
                  <div className="space-y-1.5">
                    <Label htmlFor="tagline">Tagline</Label>
                    <Input
                      id="tagline"
                      value={branding.tagline ?? ""}
                      onChange={(e) =>
                        setBranding((b) => ({ ...b, tagline: e.target.value }))
                      }
                    />
                  </div>
                  <div className="space-y-1.5">
                    <Label htmlFor="announce">Announcement bar</Label>
                    <Input
                      id="announce"
                      value={branding.announcement_banner ?? ""}
                      onChange={(e) =>
                        setBranding((b) => ({
                          ...b,
                          announcement_banner: e.target.value,
                        }))
                      }
                    />
                  </div>
                </CardContent>
              </Card>
            )}

            {section === "media" && (
              <Card size="sm">
                <CardHeader>
                  <CardTitle className="text-base normal-case tracking-tight">
                    Logo
                  </CardTitle>
                  <CardDescription>
                    PNG, JPEG, or WebP. Max 512 KB. SVG is not allowed.
                  </CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                  <label className="flex cursor-pointer flex-col items-center justify-center gap-2 border border-dashed border-border px-4 py-8 text-sm text-muted-foreground hover:bg-muted/30">
                    {uploading ? (
                      <Loader2 className="size-5 animate-spin" />
                    ) : (
                      <Upload className="size-5" />
                    )}
                    <span>Click to upload logo</span>
                    <input
                      type="file"
                      accept="image/png,image/jpeg,image/webp"
                      className="sr-only"
                      onChange={(e) => {
                        const f = e.target.files?.[0];
                        if (f) void uploadLogo(f);
                        e.target.value = "";
                      }}
                    />
                  </label>
                  <label className="flex items-center gap-2 text-sm">
                    <Checkbox
                      checked={branding.show_logo !== false}
                      onCheckedChange={(v) =>
                        setBranding((b) => ({ ...b, show_logo: v === true }))
                      }
                    />
                    Show logo on the portal
                  </label>
                  <button
                    type="button"
                    className="text-xs text-primary hover:underline"
                    onClick={() => setShowUrlFallback((x) => !x)}
                  >
                    {showUrlFallback ? "Hide URL field" : "Use an HTTPS URL instead"}
                  </button>
                  {showUrlFallback ? (
                    <Input
                      placeholder="https://…"
                      value={branding.logo_url ?? ""}
                      onChange={(e) =>
                        setBranding((b) => ({ ...b, logo_url: e.target.value }))
                      }
                    />
                  ) : null}
                  <div className="space-y-1.5">
                    <Label htmlFor="banner">Banner URL (optional)</Label>
                    <Input
                      id="banner"
                      value={branding.banner_url ?? ""}
                      onChange={(e) =>
                        setBranding((b) => ({ ...b, banner_url: e.target.value }))
                      }
                    />
                  </div>
                </CardContent>
              </Card>
            )}

            {section === "behavior" && (
              <Card size="sm">
                <CardHeader>
                  <CardTitle className="text-base normal-case tracking-tight">
                    Checkout & perks
                  </CardTitle>
                </CardHeader>
                <CardContent className="space-y-4">
                  <label className="flex items-start gap-3 text-sm">
                    <Checkbox
                      checked={branding.enable_online_payment !== false}
                      onCheckedChange={(v) =>
                        setBranding((b) => ({
                          ...b,
                          enable_online_payment: v === true,
                          default_tab: v === true ? b.default_tab : "voucher",
                        }))
                      }
                      className="mt-0.5"
                    />
                    <span>
                      <span className="font-medium">Online payment (Buy plan)</span>
                      <span className="mt-0.5 block text-xs text-muted-foreground">
                        Card, USSD, and bank transfer. Off = voucher redeem only.
                      </span>
                    </span>
                  </label>
                  {branding.enable_online_payment !== false ? (
                    <div className="grid grid-cols-2 gap-2">
                      <button
                        type="button"
                        onClick={() =>
                          setBranding((b) => ({ ...b, default_tab: "plans" }))
                        }
                        className={cn(
                          "flex h-11 items-center justify-center gap-2 border text-sm font-medium",
                          branding.default_tab !== "voucher"
                            ? "border-primary bg-primary/10"
                            : "border-border",
                        )}
                      >
                        <Wifi className="size-4" />
                        Buy plan first
                      </button>
                      <button
                        type="button"
                        onClick={() =>
                          setBranding((b) => ({ ...b, default_tab: "voucher" }))
                        }
                        className={cn(
                          "flex h-11 items-center justify-center gap-2 border text-sm font-medium",
                          branding.default_tab === "voucher"
                            ? "border-primary bg-primary/10"
                            : "border-border",
                        )}
                      >
                        <Ticket className="size-4" />
                        Voucher first
                      </button>
                    </div>
                  ) : null}
                  <div className="space-y-2">
                    <Label>Amenities</Label>
                    <div className="flex flex-wrap gap-1.5">
                      {AMENITY_CATALOG.map((a) => {
                        const Icon = a.icon;
                        const selected = (branding.amenities ?? []).includes(a.label);
                        return (
                          <button
                            key={a.id}
                            type="button"
                            onClick={() =>
                              setBranding((b) => {
                                const list = b.amenities ?? [];
                                return {
                                  ...b,
                                  amenities: selected
                                    ? list.filter((x) => x !== a.label)
                                    : [...list, a.label],
                                };
                              })
                            }
                            className={cn(
                              "inline-flex items-center gap-1.5 border px-2.5 py-1 text-xs font-medium",
                              selected
                                ? "border-primary bg-primary text-primary-foreground"
                                : "border-border text-muted-foreground",
                            )}
                          >
                            {selected ? <Check className="size-3" /> : <Icon className="size-3" />}
                            {a.label}
                          </button>
                        );
                      })}
                    </div>
                    <div className="flex gap-2">
                      <Input
                        placeholder="Custom perk"
                        value={newAmenity}
                        onChange={(e) => setNewAmenity(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter") {
                            e.preventDefault();
                            if (!newAmenity.trim()) return;
                            setBranding((b) => ({
                              ...b,
                              amenities: [...(b.amenities ?? []), stripEmoji(newAmenity)],
                            }));
                            setNewAmenity("");
                          }
                        }}
                      />
                    </div>
                  </div>
                </CardContent>
              </Card>
            )}

            {section === "support" && (
              <Card size="sm">
                <CardHeader>
                  <CardTitle className="text-base normal-case tracking-tight">
                    Attendant
                  </CardTitle>
                </CardHeader>
                <CardContent className="grid gap-3 sm:grid-cols-2">
                  <div className="space-y-1.5">
                    <Label htmlFor="sphone">Phone</Label>
                    <Input
                      id="sphone"
                      className="font-mono"
                      value={branding.support_phone ?? ""}
                      onChange={(e) =>
                        setBranding((b) => ({ ...b, support_phone: e.target.value }))
                      }
                    />
                  </div>
                  <div className="space-y-1.5">
                    <Label htmlFor="swa">WhatsApp</Label>
                    <Input
                      id="swa"
                      className="font-mono"
                      value={branding.support_whatsapp ?? ""}
                      onChange={(e) =>
                        setBranding((b) => ({
                          ...b,
                          support_whatsapp: e.target.value,
                        }))
                      }
                    />
                  </div>
                  <div className="space-y-1.5 sm:col-span-2">
                    <Label htmlFor="loc">Desk note</Label>
                    <Input
                      id="loc"
                      value={branding.location_note ?? ""}
                      onChange={(e) =>
                        setBranding((b) => ({ ...b, location_note: e.target.value }))
                      }
                    />
                  </div>
                </CardContent>
              </Card>
            )}

            {section === "legal" && (
              <Card size="sm">
                <CardHeader>
                  <CardTitle className="text-base normal-case tracking-tight">
                    Social & terms
                  </CardTitle>
                </CardHeader>
                <CardContent className="grid gap-3 sm:grid-cols-2">
                  {(
                    [
                      ["instagram_url", "Instagram"],
                      ["facebook_url", "Facebook"],
                      ["tiktok_url", "TikTok"],
                      ["website_url", "Website"],
                      ["terms_url", "Terms URL"],
                    ] as const
                  ).map(([key, label]) => (
                    <div key={key} className="space-y-1.5">
                      <Label>{label}</Label>
                      <Input
                        value={String(branding[key] ?? "")}
                        onChange={(e) =>
                          setBranding((b) => ({ ...b, [key]: e.target.value }))
                        }
                      />
                    </div>
                  ))}
                  <label className="flex items-center gap-2 text-sm sm:col-span-2">
                    <Checkbox
                      checked={branding.show_ndpa_badge !== false}
                      onCheckedChange={(v) =>
                        setBranding((b) => ({ ...b, show_ndpa_badge: v === true }))
                      }
                    />
                    Show NDPA privacy note
                  </label>
                </CardContent>
              </Card>
            )}

            <div className="flex items-center justify-between gap-3">
              <p className="text-xs text-muted-foreground">
                Applies to all routers at {siteName}.
              </p>
              <Button type="submit" disabled={saving || !siteId}>
                {saving ? (
                  <Loader2 className="size-4 animate-spin" />
                ) : (
                  <Save className="size-4" />
                )}
                Publish
              </Button>
            </div>
          </form>
        </div>

        <div className="xl:col-span-5 xl:sticky xl:top-4">
          <PortalPreview
            branding={branding}
            siteName={siteName}
            previewState={
              branding.enable_online_payment === false && previewState === "plans"
                ? "voucher"
                : previewState
            }
            onPreviewState={setPreviewState}
          />
        </div>
      </div>
    </div>
  );
}
