"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import {
  Building2,
  Check,
  ExternalLink,
  Eye,
  Globe,
  HeadphonesIcon,
  Image as ImageIcon,
  Loader2,
  MapPin,
  Palette,
  Plus,
  RefreshCw,
  Save,
  ShieldCheck,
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
import { Badge } from "@/components/ui/badge";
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
  { id: "syntropy", name: "Syntropy Teal", primary: "#00B8A9", description: "Default high-contrast teal" },
  { id: "emerald", name: "Emerald Mint", primary: "#10B981", description: "Fast fiber optics green" },
  { id: "royal", name: "Royal Blue", primary: "#3B82F6", description: "Corporate enterprise blue" },
  { id: "solar", name: "Solar Amber", primary: "#F59E0B", description: "High-visibility amber" },
  { id: "violet", name: "Lounge Violet", primary: "#8B5CF6", description: "Hospitality & lounge purple" },
  { id: "stealth", name: "Stealth Void", primary: "#0F172A", description: "Dark infrastructure monochrome" },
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

const SECTIONS: { id: SectionId; label: string; icon: typeof Palette; description: string }[] = [
  { id: "theme", label: "Colors", icon: Palette, description: "Brand primary & button accents" },
  { id: "identity", label: "Copy", icon: Building2, description: "Titles, taglines & announcements" },
  { id: "media", label: "Media", icon: ImageIcon, description: "Venue logo & background banner" },
  { id: "behavior", label: "Perks", icon: Ticket, description: "Purchase modes & amenities" },
  { id: "support", label: "Support", icon: HeadphonesIcon, description: "WhatsApp, phone & desk note" },
  { id: "legal", label: "Legal", icon: Globe, description: "Terms of service & compliance" },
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
        setError("Failed to load venues");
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
      toast.success("Logo uploaded successfully");
    } catch {
      toast.error("Upload failed");
    } finally {
      setUploading(false);
    }
  };

  const save = async (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    if (!siteId) return;

    const cleanUrl = (v?: string | null) => {
      const s = v?.trim();
      return s || null;
    };

    const payload = {
      ...branding,
      logo_url: cleanUrl(branding.logo_url),
      banner_url: cleanUrl(branding.banner_url),
      background_url: cleanUrl(branding.background_url),
      facebook_url: cleanUrl(branding.facebook_url),
      instagram_url: cleanUrl(branding.instagram_url),
      tiktok_url: cleanUrl(branding.tiktok_url),
      x_url: cleanUrl(branding.x_url),
      website_url: cleanUrl(branding.website_url),
      terms_url: cleanUrl(branding.terms_url),
      amenities: (branding.amenities ?? []).map(stripEmoji).filter(Boolean),
      show_logo: branding.show_logo !== false,
      enable_online_payment: branding.enable_online_payment !== false,
    };

    const parsed = brandingSchema.safeParse(payload);
    if (!parsed.success) {
      toast.error(parsed.error.issues[0]?.message ?? "Please check input values");
      return;
    }

    setSaving(true);
    try {
      const res = await authFetch(`/v1/sites/${siteId}/branding`, token, {
        method: "PUT",
        body: JSON.stringify(parsed.data),
      });
      if (!res.ok) {
        const errData = await res.json().catch(() => ({}));
        toast.error(errData?.error?.message || "Failed to publish branding");
        return;
      }
      toast.success("Captive portal branding published live");
      void loadSites();
    } catch {
      toast.error("Network error while saving branding");
    } finally {
      setSaving(false);
    }
  };

  const primary = branding.primary_color || "#00B8A9";
  const activeSite = sites.find((s) => s.id === siteId);
  const siteName = activeSite?.name || "Venue";

  if (loading) return <Skeleton className="h-96 w-full" />;

  if (sites.length === 0) {
    return (
      <Card size="sm" className="max-w-lg border-border">
        <CardHeader>
          <CardTitle className="text-base tracking-tight flex items-center gap-2">
            <Palette className="size-4 text-primary" />
            No Venues Created Yet
          </CardTitle>
          <CardDescription>
            Captive portal branding is configured per venue location. Create your first site to attach branding and routers.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Link href="/admin/sites" className={cn(buttonVariants({ size: "sm" }))}>
            <MapPin className="size-3.5 mr-1" />
            Create a Site Location
          </Link>
        </CardContent>
      </Card>
    );
  }

  return (
    <div className="space-y-4 w-full">
      {/* Compact Studio Header & Target Venue Selector */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border/80 pb-3">
        <div className="flex flex-wrap items-center gap-2">
          <div className="flex items-center gap-2">
            <Palette className="size-4 text-primary" />
            <h3 className="text-sm font-bold tracking-tight text-foreground">
              Captive Portal Studio
            </h3>
          </div>
          <span className="text-muted-foreground/50 hidden sm:inline">•</span>
          <p className="text-xs text-muted-foreground hidden sm:inline">
            Guest splash at{" "}
            <code className="rounded bg-muted/60 px-1.5 py-0.5 font-mono text-[11px] font-semibold text-foreground">
              /p/{activeSite ? activeSite.name.toLowerCase().replace(/\s+/g, "-") : "venue"}
            </code>
          </p>
        </div>

        {/* Site Dropdown Selector & Instant Publish */}
        <div className="flex items-center gap-2">
          <div className="flex items-center gap-1.5 rounded-md border border-border bg-card px-2.5 py-1 shadow-2xs">
            <MapPin className="size-3.5 text-primary shrink-0" />
            <span className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
              Venue:
            </span>
            <select
              id="brand-site"
              aria-label="Target Venue"
              className="bg-transparent text-xs font-semibold text-foreground focus:outline-none cursor-pointer pr-1"
              value={siteId}
              onChange={(e) => onSelectSite(e.target.value)}
            >
              {sites.map((s) => (
                <option key={s.id} value={s.id} className="bg-background text-foreground">
                  {s.name}
                </option>
              ))}
            </select>
          </div>

          <Button
            type="button"
            size="sm"
            onClick={() => void save()}
            disabled={saving || !siteId}
            className="h-8 text-xs px-3"
          >
            {saving ? (
              <Loader2 className="size-3.5 animate-spin mr-1" />
            ) : (
              <Save className="size-3.5 mr-1" />
            )}
            Publish
          </Button>
        </div>
      </div>

      {error && (
        <Alert variant="destructive">
          <AlertTitle>Error</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      {/* Side-by-Side Studio: Form Controls + Sticky Live Preview */}
      <div className="grid items-start gap-8 xl:grid-cols-12">
        {/* Left Column: Form Controls (7 cols) */}
        <div className="space-y-4 xl:col-span-7">
          {/* Section Segmented Tabs Grid (Zero overflow on any screen) */}
          <div className="grid grid-cols-3 sm:grid-cols-6 gap-1 rounded-lg border border-border bg-muted/40 p-1">
            {SECTIONS.map((s) => {
              const Icon = s.icon;
              const isSelected = section === s.id;
              return (
                <button
                  key={s.id}
                  type="button"
                  onClick={() => setSection(s.id)}
                  title={s.description}
                  className={cn(
                    "flex items-center justify-center gap-1.5 rounded-md px-2 py-1.5 text-xs font-semibold transition-all",
                    isSelected
                      ? "bg-background text-foreground shadow-xs font-bold"
                      : "text-muted-foreground hover:bg-background/50 hover:text-foreground",
                  )}
                >
                  <Icon className="size-3.5 shrink-0" />
                  <span className="truncate">{s.label}</span>
                </button>
              );
            })}
          </div>

          <form onSubmit={save} className="space-y-4">
            {/* Section 1: Colors & Theme */}
            {section === "theme" && (
              <Card size="sm">
                <CardHeader>
                  <CardTitle className="text-sm font-bold tracking-tight normal-case">
                    Theme Presets & Brand Color
                  </CardTitle>
                  <CardDescription className="text-xs">
                    Primary button colors, highlights, and accent glows on the captive portal.
                  </CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                  {/* Preset Swatches */}
                  <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                    {THEME_PRESETS.map((preset) => {
                      const isSelected = branding.primary_color === preset.primary;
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
                            "flex items-center gap-2.5 rounded-lg border p-2.5 text-left text-xs font-semibold transition-all",
                            isSelected
                              ? "border-primary bg-primary/10 text-foreground ring-1 ring-primary"
                              : "border-border bg-card hover:bg-muted/40 text-muted-foreground hover:text-foreground",
                          )}
                        >
                          <span
                            className="size-4 shrink-0 rounded-full border border-black/20 shadow-xs"
                            style={{ backgroundColor: preset.primary }}
                          />
                          <span className="truncate">{preset.name}</span>
                        </button>
                      );
                    })}
                  </div>

                  {/* Custom Hex Picker */}
                  <div className="space-y-1.5 pt-2 border-t border-border">
                    <Label className="text-xs">Custom Accent Color</Label>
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
                        className="h-10 w-14 cursor-pointer p-1 rounded-md"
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
                        className="font-mono text-xs uppercase"
                        placeholder="#00B8A9"
                      />
                    </div>
                  </div>
                </CardContent>
              </Card>
            )}

            {/* Section 2: Identity & Copy */}
            {section === "identity" && (
              <Card size="sm">
                <CardHeader>
                  <CardTitle className="text-sm font-bold tracking-tight normal-case">
                    Headings & Announcement
                  </CardTitle>
                  <CardDescription className="text-xs">
                    Copy presented to guests before purchasing plans or entering vouchers.
                  </CardDescription>
                </CardHeader>
                <CardContent className="space-y-3">
                  <div className="space-y-1.5">
                    <Label htmlFor="welcome" className="text-xs">Welcome Heading</Label>
                    <Input
                      id="welcome"
                      placeholder="Welcome to High-Speed Wi‑Fi"
                      value={branding.welcome_message ?? ""}
                      onChange={(e) =>
                        setBranding((b) => ({ ...b, welcome_message: e.target.value }))
                      }
                    />
                  </div>

                  <div className="space-y-1.5">
                    <Label htmlFor="tagline" className="text-xs">Tagline / Instructions</Label>
                    <Input
                      id="tagline"
                      placeholder="Select a plan below to connect instantly"
                      value={branding.tagline ?? ""}
                      onChange={(e) =>
                        setBranding((b) => ({ ...b, tagline: e.target.value }))
                      }
                    />
                  </div>

                  <div className="space-y-1.5">
                    <Label htmlFor="announce" className="text-xs">Announcement Bar (Optional)</Label>
                    <Input
                      id="announce"
                      placeholder="e.g. Free coffee refill with every 10GB pass today!"
                      value={branding.announcement_banner ?? ""}
                      onChange={(e) =>
                        setBranding((b) => ({
                          ...b,
                          announcement_banner: e.target.value,
                        }))
                      }
                    />
                    <p className="text-[10px] text-muted-foreground">
                      Highlighted top notification bar for seasonal promos or network maintenance alerts.
                    </p>
                  </div>
                </CardContent>
              </Card>
            )}

            {/* Section 3: Media & Logo */}
            {section === "media" && (
              <Card size="sm">
                <CardHeader>
                  <CardTitle className="text-sm font-bold tracking-tight normal-case">
                    Logo & Visual Assets
                  </CardTitle>
                  <CardDescription className="text-xs">
                    PNG, JPEG, or WebP. Max 512 KB.
                  </CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                  {/* Upload Dropzone */}
                  <label className="flex cursor-pointer flex-col items-center justify-center gap-2 rounded-lg border border-dashed border-border px-4 py-8 text-xs text-muted-foreground hover:border-primary/50 hover:bg-muted/20 transition-all">
                    {uploading ? (
                      <Loader2 className="size-6 animate-spin text-primary" />
                    ) : (
                      <Upload className="size-6 text-muted-foreground" />
                    )}
                    <span className="font-semibold text-foreground">Click to upload venue logo</span>
                    <span className="text-[10px]">Recommended: Transparent PNG, 400x120px</span>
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

                  <div className="flex items-center gap-2">
                    <Checkbox
                      id="show-logo-chk"
                      checked={branding.show_logo !== false}
                      onCheckedChange={(v) =>
                        setBranding((b) => ({ ...b, show_logo: v === true }))
                      }
                    />
                    <Label htmlFor="show-logo-chk" className="text-xs cursor-pointer">
                      Display logo on captive portal header
                    </Label>
                  </div>

                  <div className="space-y-1.5 pt-2 border-t border-border">
                    <button
                      type="button"
                      className="text-xs font-semibold text-primary hover:underline"
                      onClick={() => setShowUrlFallback((x) => !x)}
                    >
                      {showUrlFallback ? "Hide custom logo URL" : "Or use an external HTTPS logo URL"}
                    </button>
                    {showUrlFallback && (
                      <Input
                        placeholder="https://cdn.example.com/logo.png"
                        value={branding.logo_url ?? ""}
                        onChange={(e) =>
                          setBranding((b) => ({ ...b, logo_url: e.target.value }))
                        }
                        className="font-mono text-xs"
                      />
                    )}
                  </div>

                  <div className="space-y-1.5">
                    <Label htmlFor="banner" className="text-xs">Banner Image URL (Optional)</Label>
                    <Input
                      id="banner"
                      placeholder="https://…"
                      value={branding.banner_url ?? ""}
                      onChange={(e) =>
                        setBranding((b) => ({ ...b, banner_url: e.target.value }))
                      }
                      className="font-mono text-xs"
                    />
                  </div>
                </CardContent>
              </Card>
            )}

            {/* Section 4: Checkout & Perks */}
            {section === "behavior" && (
              <Card size="sm">
                <CardHeader>
                  <CardTitle className="text-sm font-bold tracking-tight normal-case">
                    Checkout Modes & Venue Amenities
                  </CardTitle>
                  <CardDescription className="text-xs">
                    Choose whether guests buy data online or redeem physical vouchers, and showcase amenities.
                  </CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                  {/* Online Payment Checkbox */}
                  <div className="flex items-start gap-3 rounded-lg border border-border p-3 bg-muted/20">
                    <Checkbox
                      id="online-pay-chk"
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
                    <div>
                      <Label htmlFor="online-pay-chk" className="text-xs font-bold text-foreground cursor-pointer">
                        Enable Online Checkout (Card / USSD / Transfer)
                      </Label>
                      <p className="text-[11px] text-muted-foreground mt-0.5">
                        When disabled, the portal acts strictly as a voucher code redemption gate.
                      </p>
                    </div>
                  </div>

                  {/* Default Tab Selection */}
                  {branding.enable_online_payment !== false && (
                    <div className="space-y-1.5">
                      <Label className="text-xs">Default Initial Tab</Label>
                      <div className="grid grid-cols-2 gap-2">
                        <button
                          type="button"
                          onClick={() =>
                            setBranding((b) => ({ ...b, default_tab: "plans" }))
                          }
                          className={cn(
                            "flex h-10 items-center justify-center gap-2 rounded-lg border text-xs font-bold transition-all",
                            branding.default_tab !== "voucher"
                              ? "border-primary bg-primary/10 text-primary shadow-xs"
                              : "border-border bg-card text-muted-foreground hover:text-foreground",
                          )}
                        >
                          <Wifi className="size-3.5" />
                          Plans Tab First
                        </button>
                        <button
                          type="button"
                          onClick={() =>
                            setBranding((b) => ({ ...b, default_tab: "voucher" }))
                          }
                          className={cn(
                            "flex h-10 items-center justify-center gap-2 rounded-lg border text-xs font-bold transition-all",
                            branding.default_tab === "voucher"
                              ? "border-primary bg-primary/10 text-primary shadow-xs"
                              : "border-border bg-card text-muted-foreground hover:text-foreground",
                          )}
                        >
                          <Ticket className="size-3.5" />
                          Voucher Tab First
                        </button>
                      </div>
                    </div>
                  )}

                  {/* Amenities Multi-Selector */}
                  <div className="space-y-2 pt-2 border-t border-border">
                    <Label className="text-xs">Venue Amenities Badges</Label>
                    <div className="flex flex-wrap gap-1.5">
                      {AMENITY_CATALOG.map((a) => {
                        const Icon = a.icon;
                        const isSelected = (branding.amenities ?? []).includes(a.label);
                        return (
                          <button
                            key={a.id}
                            type="button"
                            onClick={() =>
                              setBranding((b) => {
                                const list = b.amenities ?? [];
                                return {
                                  ...b,
                                  amenities: isSelected
                                    ? list.filter((x) => x !== a.label)
                                    : [...list, a.label],
                                };
                              })
                            }
                            className={cn(
                              "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium transition-all",
                              isSelected
                                ? "border-primary bg-primary text-primary-foreground shadow-2xs font-bold"
                                : "border-border bg-muted/30 text-muted-foreground hover:text-foreground",
                            )}
                          >
                            {isSelected ? <Check className="size-3" /> : <Icon className="size-3" />}
                            {a.label}
                          </button>
                        );
                      })}
                    </div>

                    <div className="flex gap-2 pt-1">
                      <Input
                        placeholder="Add custom perk (e.g. Solar Backup)"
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
                        className="text-xs"
                      />
                      <Button
                        type="button"
                        size="sm"
                        variant="outline"
                        onClick={() => {
                          if (!newAmenity.trim()) return;
                          setBranding((b) => ({
                            ...b,
                            amenities: [...(b.amenities ?? []), stripEmoji(newAmenity)],
                          }));
                          setNewAmenity("");
                        }}
                      >
                        <Plus className="size-3.5" />
                        Add
                      </Button>
                    </div>
                  </div>
                </CardContent>
              </Card>
            )}

            {/* Section 5: Support Desk */}
            {section === "support" && (
              <Card size="sm">
                <CardHeader>
                  <CardTitle className="text-sm font-bold tracking-tight normal-case">
                    Customer Support Attendant
                  </CardTitle>
                  <CardDescription className="text-xs">
                    Contact channels displayed to guests if they have connectivity or voucher inquiries.
                  </CardDescription>
                </CardHeader>
                <CardContent className="grid gap-3 sm:grid-cols-2">
                  <div className="space-y-1.5">
                    <Label htmlFor="sphone" className="text-xs">Support Phone Number</Label>
                    <Input
                      id="sphone"
                      className="font-mono text-xs"
                      placeholder="0801 234 5678"
                      value={branding.support_phone ?? ""}
                      onChange={(e) =>
                        setBranding((b) => ({ ...b, support_phone: e.target.value }))
                      }
                    />
                  </div>

                  <div className="space-y-1.5">
                    <Label htmlFor="swa" className="text-xs">WhatsApp Support Number</Label>
                    <Input
                      id="swa"
                      className="font-mono text-xs"
                      placeholder="0801 234 5678"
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
                    <Label htmlFor="loc" className="text-xs">Physical Desk Note</Label>
                    <Input
                      id="loc"
                      placeholder="e.g. Front Reception Desk • Open 8am - 10pm daily"
                      value={branding.location_note ?? ""}
                      onChange={(e) =>
                        setBranding((b) => ({ ...b, location_note: e.target.value }))
                      }
                    />
                  </div>
                </CardContent>
              </Card>
            )}

            {/* Section 6: Legal & NDPA */}
            {section === "legal" && (
              <Card size="sm">
                <CardHeader>
                  <CardTitle className="text-sm font-bold tracking-tight normal-case">
                    Social Channels & Regulatory Compliance
                  </CardTitle>
                  <CardDescription className="text-xs">
                    Links to terms of service and Nigeria Data Protection Act compliance badge.
                  </CardDescription>
                </CardHeader>
                <CardContent className="grid gap-3 sm:grid-cols-2">
                  {(
                    [
                      ["website_url", "Official Website URL"],
                      ["terms_url", "Terms of Service URL"],
                      ["instagram_url", "Instagram Profile URL"],
                      ["facebook_url", "Facebook Page URL"],
                      ["x_url", "X (Twitter) Profile URL"],
                      ["tiktok_url", "TikTok Account URL"],
                    ] as const
                  ).map(([key, label]) => (
                    <div key={key} className="space-y-1.5">
                      <Label className="text-xs">{label}</Label>
                      <Input
                        placeholder="https://…"
                        className="text-xs font-mono"
                        value={String(branding[key] ?? "")}
                        onChange={(e) =>
                          setBranding((b) => ({ ...b, [key]: e.target.value }))
                        }
                      />
                    </div>
                  ))}

                  <div className="sm:col-span-2 flex items-center gap-2 pt-2 border-t border-border">
                    <Checkbox
                      id="ndpa-chk"
                      checked={branding.show_ndpa_badge !== false}
                      onCheckedChange={(v) =>
                        setBranding((b) => ({ ...b, show_ndpa_badge: v === true }))
                      }
                    />
                    <Label htmlFor="ndpa-chk" className="text-xs font-medium cursor-pointer">
                      Display NDPA (Nigeria Data Protection Act) verification seal in portal footer
                    </Label>
                  </div>
                </CardContent>
              </Card>
            )}

            {/* Bottom Publishing Bar */}
            <div className="flex items-center justify-between gap-3 border-t border-border pt-4">
              <p className="text-xs text-muted-foreground">
                Changes deploy instantly to all edge routers associated with {siteName}.
              </p>
              <Button type="submit" disabled={saving || !siteId}>
                {saving ? (
                  <Loader2 className="size-4 animate-spin mr-1" />
                ) : (
                  <Save className="size-4 mr-1" />
                )}
                Publish Changes
              </Button>
            </div>
          </form>
        </div>

        {/* Right Column: Sticky Live Preview (5 cols) */}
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
