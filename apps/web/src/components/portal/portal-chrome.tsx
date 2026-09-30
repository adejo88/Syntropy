"use client";

import type { ReactNode } from "react";
import {
  Megaphone,
  Radio,
  Wifi,
} from "lucide-react";
import { SYNTHROPY_BRAND, SyntropyLockup } from "@/components/portal/syntropy-mark";
import { amenityIcon, stripEmoji } from "@/lib/amenities";
import { brandingAssetUrl } from "@/lib/api";
import { cn } from "@/lib/utils";

export type PortalChromeProps = {
  children: ReactNode;
  /** Venue / site name from the router slug lookup. */
  siteName?: string;
  /** Operator-uploaded logo */
  logoUrl?: string | null;
  /** Operator-uploaded banner / cover image */
  bannerUrl?: string | null;
  /** Background wallpaper / pattern */
  backgroundUrl?: string | null;
  /** Primary accent color (hex) */
  accentColor?: string | null;
  /** Promotional or venue announcement banner */
  announcement?: string | null;
  /** Venue perks/amenities (e.g. Fiber, Power, Coffee, Gaming) */
  amenities?: string[] | null;
  /** Title on splash header */
  title?: string;
  /** Subtitle / welcome tagline */
  subtitle?: string;
  /** Physical desk / location instructions */
  locationNote?: string | null;
  /** Toggle NDPA compliance note */
  showNdpaBadge?: boolean;
  /** Tighter padding for the admin phone preview. */
  compact?: boolean;
};

export function isDefaultOrDarkAccent(color?: string | null): boolean {
  if (!color) return true;
  const c = color.trim().toLowerCase();
  if (
    c === "#18181b" ||
    c === "18181b" ||
    c === "#000" ||
    c === "#000000" ||
    c === "#09090b" ||
    c === "#121215" ||
    c === "#27272a"
  ) {
    return true;
  }
  if (c.startsWith("#") && (c.length === 7 || c.length === 4)) {
    const hex =
      c.length === 4
        ? c[1] + c[1] + c[2] + c[2] + c[3] + c[3]
        : c.slice(1);
    const r = parseInt(hex.substring(0, 2), 16);
    const g = parseInt(hex.substring(2, 4), 16);
    const b = parseInt(hex.substring(4, 6), 16);
    if (isNaN(r) || isNaN(g) || isNaN(b)) return false;
    const lum = (0.299 * r + 0.587 * g + 0.114 * b) / 255;
    return lum < 0.2; // very dark/black
  }
  return false;
}

export function portalAccent(color?: string | null): string {
  const c = color?.trim();
  if (!c) return "#18181b"; // Default monochrome theme
  // Ensure valid hex or css color
  return c.startsWith("#") || c.startsWith("rgb") || c.startsWith("hsl")
    ? c
    : `#${c}`;
}

export function PortalChrome({
  children,
  siteName,
  logoUrl,
  bannerUrl,
  backgroundUrl,
  accentColor,
  announcement,
  amenities,
  title = "Get Internet Access",
  subtitle,
  locationNote,
  showNdpaBadge = true,
  compact = false,
}: PortalChromeProps) {
  const isCustomAccent = Boolean(accentColor && !isDefaultOrDarkAccent(accentColor));
  const accent = portalAccent(accentColor);
  const operatorLogo = brandingAssetUrl(logoUrl);
  const venueTitle = siteName?.trim() || "Wi‑Fi Hotspot";
  const banner = brandingAssetUrl(bannerUrl);
  const wallpaper = brandingAssetUrl(backgroundUrl);

  return (
    <div
      className="relative min-h-dvh antialiased text-foreground selection:bg-foreground selection:text-background bg-background"
      style={{
        backgroundImage: wallpaper
          ? `var(--portal-wallpaper-gradient), url(${wallpaper})`
          : undefined,
        backgroundSize: "cover",
        backgroundPosition: "center",
        backgroundAttachment: "fixed",
        ...(isCustomAccent
          ? {
              ["--primary" as string]: accent,
              ["--primary-foreground" as string]: "#ffffff",
              ["--ring" as string]: accent,
            }
          : {}),
      }}
    >
      {/* Ambient background glow for visual depth */}
      <div
        className="pointer-events-none absolute inset-x-0 top-0 h-96 bg-[radial-gradient(ellipse_at_top,_var(--tw-gradient-stops))] from-zinc-200/50 dark:from-zinc-800/30 via-background/40 to-transparent"
        aria-hidden
      />

      {/* Top Ambient Header Bar */}
      <div
        className={cn(
          "h-1 w-full transition-colors duration-300",
          !isCustomAccent && "bg-gradient-to-r from-emerald-500/80 via-cyan-400/80 to-emerald-400/80",
        )}
        style={isCustomAccent ? { backgroundColor: accent } : undefined}
      />

      {/* Optional Top Announcement Banner */}
      {announcement && (
        <aside
          role="region"
          aria-label="Venue announcement"
          className="relative overflow-hidden border-b border-border px-4 py-2 text-center text-xs font-semibold uppercase tracking-wider text-white shadow-xs transition-all"
          style={{ backgroundColor: accent }}
        >
          <div className="mx-auto flex max-w-md items-center justify-center gap-2">
            <Megaphone className="size-3.5 shrink-0" />
            <span className="truncate">{announcement}</span>
          </div>
        </aside>
      )}

      {/* Main Container */}
      <div
        className={cn(
          "mx-auto w-full max-w-md",
          compact
            ? "px-2.5 pt-2 pb-3"
            : "px-3.5 sm:px-4 pt-3 pb-[max(3.5rem,env(safe-area-inset-bottom))]",
        )}
      >
        {/* Venue Header Card */}
        <header className="overflow-hidden rounded-none border border-border bg-card shadow-xs transition-all">
          {/* Optional Banner Image */}
          {banner && (
            <div
              className={cn(
                "relative w-full overflow-hidden bg-muted",
                compact ? "h-16" : "h-28",
              )}
            >
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={banner}
                alt=""
                className="size-full object-cover"
                decoding="async"
              />
              <div className="absolute inset-0 bg-gradient-to-t from-black/60 to-transparent" />
            </div>
          )}

          <div className={cn("p-5", bannerUrl ? "pt-3" : "pt-5")}>
            {/* Top Row: Venue Identity + Network Status Live Badge */}
            <div className="flex items-center justify-between gap-3">
              <div className="flex min-w-0 items-center gap-3">
                {operatorLogo ? (
                  <span className="flex size-11 shrink-0 items-center justify-center overflow-hidden rounded-none border border-border bg-muted/50 shadow-2xs">
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img
                      src={operatorLogo}
                      alt={venueTitle}
                      width={44}
                      height={44}
                      className="size-10 object-contain p-1"
                      decoding="async"
                    />
                  </span>
                ) : (
                  <span
                    className="flex size-11 shrink-0 items-center justify-center rounded-none shadow-2xs font-bold"
                    style={
                      isCustomAccent
                        ? { backgroundColor: accent, color: "#ffffff" }
                        : { backgroundColor: "var(--primary)", color: "var(--primary-foreground)" }
                    }
                  >
                    <Wifi className="size-5" />
                  </span>
                )}

                <div className="min-w-0">
                  <h1 className="truncate text-sm font-bold tracking-wider uppercase text-foreground">
                    {venueTitle}
                  </h1>
                  <p className="text-xs text-muted-foreground flex items-center gap-1 mt-0.5">
                    <span>High-Speed Guest Wi‑Fi</span>
                  </p>
                </div>
              </div>

              {/* Live Signal Pulse Badge */}
              <div className="shrink-0 flex items-center gap-1.5 rounded-none border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-1 text-[10px] font-bold uppercase tracking-wider text-emerald-700 dark:text-emerald-400">
                <span className="relative flex size-2">
                  <span className="absolute inline-flex size-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                  <span className="relative inline-flex size-2 rounded-full bg-emerald-500" />
                </span>
                <span>Online</span>
              </div>
            </div>

            {/* Title & Subtitle */}
            <div className="mt-4 border-t border-border pt-3.5">
              <h2 className="text-base font-bold tracking-wider uppercase text-foreground">
                {title}
              </h2>
              {subtitle && (
                <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
                  {subtitle}
                </p>
              )}
            </div>

            {/* Optional Venue Amenities Chips */}
            {amenities && amenities.length > 0 && (
              <div className="mt-3 flex flex-wrap gap-1.5 pt-1">
                {amenities.map((amenity, idx) => {
                  const Icon = amenityIcon(amenity);
                  const label = stripEmoji(amenity);
                  return (
                    <span
                      key={idx}
                      className="inline-flex items-center gap-1.5 rounded-none border border-border bg-muted/60 px-2.5 py-1 text-[10px] font-bold uppercase tracking-wider text-muted-foreground"
                    >
                      <Icon className="size-3" />
                      <span>{label}</span>
                    </span>
                  );
                })}
              </div>
            )}

            {/* Location / Attendant Note (Sera Box Style) */}
            {locationNote && (
              <div className="mt-3 rounded-none bg-muted/70 border border-border/70 p-3 text-xs text-foreground flex items-start gap-2.5">
                <Radio className="size-4 text-muted-foreground shrink-0 mt-0.5" />
                <span className="text-xs leading-relaxed">{locationNote}</span>
              </div>
            )}
          </div>
        </header>

        {/* Dynamic Page Content Slot */}
        <main className="mt-3.5">{children}</main>

        {/* Portal Footer */}
        <footer className={cn("space-y-4 text-center", compact ? "mt-4" : "mt-8")}>

          {/* NDPA Privacy Note */}
          {showNdpaBadge && (
            <p className="text-[11px] leading-relaxed text-muted-foreground/80 px-2">
              Phone number and MAC address are used solely to establish your session
              and maintained in compliance with the Nigeria Data Protection Act (NDPA).
            </p>
          )}

          {/* Platform Lockup */}
          <div className="flex items-center justify-center gap-2 pt-1 text-xs text-muted-foreground">
            <span className="text-[11px] uppercase tracking-wider font-medium">Powered by</span>
            <SyntropyLockup size={18} compact className="gap-1.5" />
          </div>
        </footer>
      </div>
    </div>
  );
}

export function PortalTrustNote({ className }: { className?: string }) {
  return (
    <p
      className={cn(
        "text-center text-[11px] leading-relaxed text-muted-foreground",
        className,
      )}
    >
      Phone and device identifiers are used only to provide this session and are
      kept in compliance with the Nigeria Data Protection Act (NDPA).
    </p>
  );
}
