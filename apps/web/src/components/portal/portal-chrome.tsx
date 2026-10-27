"use client";

import type { ReactNode } from "react";
import { SyntropyLogo } from "@/components/brand/syntropy-logo";
import { SyntropyLockup } from "@/components/portal/syntropy-mark";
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
  /** Theme preset from portal branding (e.g. 'syntropy', 'emerald', 'royal') */
  themePreset?: string | null;
  /** Title on splash header */
  title?: string | null;
  /** Subtitle / welcome tagline */
  subtitle?: string | null;
  /** Toggle NDPA compliance note */
  showNdpaBadge?: boolean;
  /** Tighter padding for the admin phone preview. */
  compact?: boolean;
  /** Vertical alignment of main content: 'center' (default for splash/voucher entry) or 'start' (for subpages with top back navigation) */
  align?: "center" | "start";
};

export const PORTAL_THEME_PRESETS: Record<
  string,
  { name: string; primary: string; onPrimary?: string }
> = {
  syntropy: { name: "Syntropy (brand blue)", primary: "#0069A8", onPrimary: "#FFFFFF" },
  emerald: { name: "Emerald", primary: "#10B981", onPrimary: "#FFFFFF" },
  royal: { name: "Royal Blue", primary: "#3B82F6", onPrimary: "#FFFFFF" },
  solar: { name: "Amber", primary: "#F59E0B", onPrimary: "#070A0F" },
  violet: { name: "Violet", primary: "#8B5CF6", onPrimary: "#FFFFFF" },
  stealth: { name: "Slate", primary: "#334155", onPrimary: "#FFFFFF" },
};

export function isDefaultOrDarkAccent(color?: string | null): boolean {
  if (!color) return true;
  const c = color.trim().toLowerCase();
  if (
    c === "" ||
    c === "default" ||
    c === "syntropy" ||
    c === "#00b8a9" ||
    c === "00b8a9" ||
    c === "#0069a8" ||
    c === "0069a8" ||
    c === "#22d3ee" ||
    c === "22d3ee" ||
    c === "#18181b" ||
    c === "18181b" ||
    c === "#070a0f" ||
    c === "070a0f" ||
    c === "#09090b" ||
    c === "09090b" ||
    c === "#000" ||
    c === "#000000" ||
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

export function portalAccent(color?: string | null): string | undefined {
  if (!color || isDefaultOrDarkAccent(color)) {
    return undefined; // Fallback to shadcn base-sera theme --primary
  }
  const c = color.trim();
  return c.startsWith("#") || c.startsWith("rgb") || c.startsWith("hsl")
    ? c
    : `#${c}`;
}

/**
 * Single source of truth for the effective portal accent, shared by PortalChrome
 * and the admin preview so what settings shows is what guests get.
 * `undefined` means "use the .portal-theme --primary fallback".
 */
export function resolvePortalAccent(
  color?: string | null,
  themePreset?: string | null,
): string | undefined {
  const custom = portalAccent(color);
  if (custom) return custom;
  const presetKey =
    themePreset && themePreset in PORTAL_THEME_PRESETS ? themePreset : "syntropy";
  return presetKey !== "syntropy" ? PORTAL_THEME_PRESETS[presetKey]?.primary : undefined;
}

export function PortalChrome({
  children,
  siteName,
  logoUrl,
  bannerUrl,
  backgroundUrl,
  accentColor,
  themePreset,
  title,
  subtitle,
  showNdpaBadge = true,
  compact = false,
  align = "center",
}: PortalChromeProps) {
  const isCustomAccent = Boolean(accentColor && !isDefaultOrDarkAccent(accentColor));
  const accent = resolvePortalAccent(accentColor, themePreset);

  const onPrimary = accent
    ? (isCustomAccent
        ? "#FFFFFF"
        : PORTAL_THEME_PRESETS[
            themePreset && themePreset in PORTAL_THEME_PRESETS ? themePreset : "syntropy"
          ]?.onPrimary || "#FFFFFF")
    : undefined;

  const operatorLogo = brandingAssetUrl(logoUrl);
  const venueTitle = siteName?.trim() || "Wi‑Fi Hotspot";
  const banner = brandingAssetUrl(bannerUrl);
  const wallpaper = brandingAssetUrl(backgroundUrl);

  return (
    <div
      className="portal-theme relative min-h-dvh antialiased text-foreground selection:bg-foreground selection:text-background bg-background w-full overflow-x-hidden"
      style={{
        backgroundColor: "var(--background)",
        backgroundImage: wallpaper
          ? `var(--portal-wallpaper-gradient), url(${wallpaper})`
          : undefined,
        backgroundSize: "cover",
        backgroundPosition: "center",
        backgroundAttachment: "fixed",
        ...(accent
          ? {
              ["--primary" as string]: accent,
              ["--primary-foreground" as string]: onPrimary || "#ffffff",
              ["--ring" as string]: accent,
            }
          : {}),
      }}
    >
      {/* Ambient cyber-glow matching shadcn base-sera */}
      <div
        className="pointer-events-none absolute inset-x-0 top-0 h-96 bg-[radial-gradient(ellipse_at_top,_var(--tw-gradient-stops))] from-primary/10 via-background/40 to-transparent"
        aria-hidden
      />

      {/* Top Ambient Header Accent Bar */}
      <div
        className={cn(
          "h-1 w-full transition-colors duration-300",
          !accent && "bg-gradient-to-r from-primary via-primary/80 to-primary/60",
        )}
        style={accent ? { backgroundColor: accent } : undefined}
      />

      {/* Main Container - Balanced full viewport height distribution */}
      <div
        className={cn(
          "mx-auto w-full max-w-md flex flex-col min-h-dvh justify-between",
          compact
            ? "px-4 py-3"
            : "px-5 pt-5 sm:pt-6 pb-[max(1.5rem,env(safe-area-inset-bottom))]",
        )}
      >
        {/* Top App Header: Syntropy Logo */}
        <header className="w-full shrink-0">
          <div className="w-full flex items-center justify-center pb-3 mb-4 border-b border-border/70">
            <SyntropyLogo
              height={compact ? 24 : 32}
              className="object-contain"
            />
          </div>

          {/* Optional Banner Image */}
          {banner && (
            <div
              className={cn(
                "relative w-full overflow-hidden rounded-none bg-muted/40 mb-4 border border-border/60",
                compact ? "h-20" : "h-28 sm:h-32",
              )}
            >
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={banner}
                alt=""
                className="size-full object-cover"
                decoding="async"
              />
              <div className="absolute inset-0 bg-gradient-to-t from-black/50 via-transparent to-transparent" />
            </div>
          )}

          <div className="flex flex-col items-center text-center">
            {/* Venue Identity Avatar / Logo (only if uploaded) */}
            {operatorLogo && (
              <span
                className={cn(
                  "flex shrink-0 items-center justify-center overflow-hidden rounded-none bg-card border border-border/80 shadow-xs mb-1",
                  compact ? "size-12" : "size-16 sm:size-18",
                )}
              >
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src={operatorLogo}
                  alt={venueTitle}
                  width={compact ? 36 : 52}
                  height={compact ? 36 : 52}
                  className="size-full object-contain p-2"
                  decoding="async"
                />
              </span>
            )}

            {/* Venue Title */}
            <h1
              className={cn(
                "font-bold tracking-tight text-foreground truncate max-w-full px-2",
                compact ? "text-base mt-1" : "text-xl sm:text-2xl mt-2",
              )}
            >
              {venueTitle}
            </h1>

            {/* Live Network Status Indicator */}
            <div
              className={cn(
                "mt-2.5 inline-flex items-center gap-2 rounded-none px-2.5 py-0.5 text-[10px] font-mono font-semibold uppercase tracking-wider",
                !accent && "bg-primary/10 text-primary border border-primary/30",
              )}
              style={
                accent
                  ? {
                      backgroundColor: `${accent}1a`,
                      borderColor: `${accent}4d`,
                      color: accent,
                      borderWidth: 1,
                      borderStyle: "solid",
                    }
                  : undefined
              }
            >
              <span className="relative flex size-2">
                <span
                  className={cn(
                    "absolute inline-flex size-full animate-ping rounded-full opacity-75",
                    !accent && "bg-primary",
                  )}
                  style={accent ? { backgroundColor: accent } : undefined}
                />
                <span
                  className={cn(
                    "relative inline-flex size-2 rounded-full",
                    !accent && "bg-primary",
                  )}
                  style={accent ? { backgroundColor: accent } : undefined}
                />
              </span>
              <span>Online · High-Speed Wi‑Fi</span>
            </div>

            {/* Optional Title / Subtitle if passed */}
            {(title || subtitle) && (
              <div className="mt-3.5 space-y-1">
                {title && !/^welcome$/i.test(title.trim()) && title.trim().toLowerCase() !== venueTitle.trim().toLowerCase() && (
                  <h2 className="text-sm sm:text-base font-semibold text-foreground">
                    {title}
                  </h2>
                )}
                {subtitle && subtitle.trim().toLowerCase() !== venueTitle.trim().toLowerCase() && (
                  <p className="text-xs leading-relaxed text-muted-foreground max-w-xs mx-auto">
                    {subtitle}
                  </p>
                )}
              </div>
            )}

          </div>
        </header>

        {/* Dynamic Page Content Slot - Centered on splash, top-aligned on subpages */}
        <main
          className={cn(
            "w-full flex-1 flex flex-col",
            align === "center"
              ? "justify-center my-auto py-4 sm:py-6"
              : "justify-start pt-2.5 sm:pt-3 pb-6 sm:pb-8",
            compact && (align === "center" ? "py-3" : "pt-2 pb-4"),
          )}
        >
          {children}
        </main>

        {/* Portal Footer - Anchored to absolute bottom of viewport */}
        <footer className={cn("w-full shrink-0 text-center mt-auto space-y-2.5", compact ? "pt-2" : "pt-4")}>
          {/* NDPA Privacy Note */}
          {showNdpaBadge && (
            <p className="text-[11px] leading-relaxed text-muted-foreground/80 px-2">
              Phone number and MAC address are used solely to establish your session
              and maintained in compliance with the Nigeria Data Protection Act (NDPA).
            </p>
          )}

          {/* Platform Lockup */}
          <div className="flex items-center justify-center gap-2 pt-0.5 text-xs text-muted-foreground">
            <span className="text-[11px] font-mono uppercase tracking-wider text-muted-foreground/70">
              Powered by
            </span>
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
