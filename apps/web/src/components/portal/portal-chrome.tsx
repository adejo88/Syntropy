"use client";

import type { ReactNode } from "react";
import {
  Check,
  Lock,
  Megaphone,
  Radio,
  ShieldCheck,
  Wifi,
  Zap,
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

export function portalAccent(color?: string | null): string {
  const c = color?.trim();
  if (!c) return SYNTHROPY_BRAND.teal;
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
  const accent = portalAccent(accentColor);
  const operatorLogo = brandingAssetUrl(logoUrl);
  const venueTitle = siteName?.trim() || "Wi‑Fi Hotspot";
  const banner = brandingAssetUrl(bannerUrl);
  const wallpaper = brandingAssetUrl(backgroundUrl);

  return (
    <div
      className="relative min-h-dvh antialiased text-slate-900 selection:bg-teal-500 selection:text-white"
      style={{
        backgroundColor: "#F8FAFC",
        backgroundImage: wallpaper
          ? `linear-gradient(to bottom, rgba(248, 250, 252, 0.92), rgba(241, 245, 249, 0.98)), url(${wallpaper})`
          : "radial-gradient(ellipse at 50% -20%, rgba(0, 184, 169, 0.08) 0%, rgba(248, 250, 252, 1) 65%)",
        backgroundSize: "cover",
        backgroundPosition: "center",
        backgroundAttachment: "fixed",
      }}
    >
      {/* Top Ambient Glow / Header Bar */}
      <div
        className="h-1.5 w-full transition-colors duration-300"
        style={{ backgroundColor: accent }}
      />

      {/* Optional Top Announcement Banner */}
      {announcement && (
        <aside
          role="region"
          aria-label="Venue announcement"
          className="relative overflow-hidden border-b border-black/5 px-4 py-2 text-center text-xs font-semibold text-white shadow-xs transition-all"
          style={{ backgroundColor: accent }}
        >
          <div className="mx-auto flex max-w-md items-center justify-center gap-1.5">
            <Megaphone className="size-3.5 shrink-0" />
            <span className="truncate">{announcement}</span>
          </div>
        </aside>
      )}

      {/* Main Glass Shell Container */}
      <div
        className={cn(
          "mx-auto w-full max-w-md",
          compact
            ? "px-2.5 pt-2 pb-3"
            : "px-3.5 sm:px-4 pt-3 pb-[max(3.5rem,env(safe-area-inset-bottom))]",
        )}
      >
        {/* Venue Header Card */}
        <header className="overflow-hidden rounded-none border border-slate-200/80 bg-white/90 shadow-sm backdrop-blur-md transition-all">
          {/* Optional Banner Image */}
          {banner && (
            <div
              className={cn(
                "relative w-full overflow-hidden bg-slate-900/10",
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

          <div className={cn("p-4 sm:p-5", bannerUrl ? "pt-3" : "pt-4")}>
            {/* Top Row: Venue Identity + Network Status Live Badge */}
            <div className="flex items-center justify-between gap-3">
              <div className="flex min-w-0 items-center gap-3">
                {operatorLogo ? (
                  <span className="flex size-12 shrink-0 items-center justify-center overflow-hidden rounded-2xl bg-slate-50 ring-1 ring-black/10 shadow-xs">
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img
                      src={operatorLogo}
                      alt={venueTitle}
                      width={48}
                      height={48}
                      className="size-11 object-contain p-1"
                      decoding="async"
                    />
                  </span>
                ) : (
                  <span
                    className="flex size-12 shrink-0 items-center justify-center rounded-2xl text-white shadow-xs"
                    style={{ backgroundColor: accent }}
                  >
                    <Wifi className="size-6" />
                  </span>
                )}

                <div className="min-w-0">
                  <div className="flex items-center gap-1.5">
                    <h1 className="truncate text-base font-extrabold tracking-tight text-slate-900">
                      {venueTitle}
                    </h1>
                  </div>
                  <p className="text-xs font-medium text-slate-500 flex items-center gap-1">
                    <span>High-Speed Guest Wi‑Fi</span>
                  </p>
                </div>
              </div>

              {/* Live Signal Pulse Badge */}
              <div className="shrink-0 flex items-center gap-1.5 rounded-full bg-emerald-500/10 border border-emerald-500/20 px-2.5 py-1 text-[11px] font-semibold text-emerald-700">
                <span className="relative flex size-2">
                  <span className="absolute inline-flex size-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                  <span className="relative inline-flex size-2 rounded-full bg-emerald-500" />
                </span>
                <span>Online</span>
              </div>
            </div>

            {/* Title & Subtitle */}
            <div className="mt-4 border-t border-slate-100 pt-3.5">
              <h2 className="text-lg sm:text-xl font-black tracking-tight text-slate-900">
                {title}
              </h2>
              {subtitle && (
                <p className="mt-1 text-xs sm:text-sm leading-relaxed text-slate-600">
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
                      className="inline-flex items-center gap-1 rounded-none bg-slate-100/90 px-2 py-0.5 text-[11px] font-medium text-slate-700"
                    >
                      <Icon className="size-3" />
                      <span>{label}</span>
                    </span>
                  );
                })}
              </div>
            )}

            {/* Location / Attendant Note */}
            {locationNote && (
              <div className="mt-3 rounded-xl bg-amber-500/10 border border-amber-500/20 px-3 py-2 text-xs font-medium text-amber-900 flex items-start gap-2">
                <Radio className="size-4 text-amber-600 shrink-0 mt-0.5" />
                <span>{locationNote}</span>
              </div>
            )}
          </div>
        </header>

        {/* Dynamic Page Content Slot */}
        <main className="mt-3.5">{children}</main>

        {/* Portal Footer & Trust Assurances */}
        <footer className={cn("space-y-4 text-center", compact ? "mt-4" : "mt-8")}>
          {/* Trust Value Badges */}
          <div className="grid grid-cols-3 gap-2 rounded-none border border-slate-200/80 bg-white/70 p-2.5 text-slate-600 backdrop-blur-xs">
            <div className="flex flex-col items-center justify-center gap-1 text-[10px] font-medium">
              <Lock className="size-3.5 text-slate-400" />
              <span>256-bit Secure</span>
            </div>
            <div className="flex flex-col items-center justify-center gap-1 text-[10px] font-medium border-x border-slate-200">
              <Zap className="size-3.5 text-amber-500" />
              <span>Instant Access</span>
            </div>
            <div className="flex flex-col items-center justify-center gap-1 text-[10px] font-medium">
              <ShieldCheck className="size-3.5 text-emerald-500" />
              <span>Zero Ads</span>
            </div>
          </div>

          {/* NDPA Privacy Note */}
          {showNdpaBadge && (
            <p className="text-[11px] leading-relaxed text-slate-400 px-2">
              Phone number and MAC address are used solely to establish your session
              and maintained in compliance with the Nigeria Data Protection Act (NDPA).
            </p>
          )}

          {/* Platform Lockup */}
          <div className="flex items-center justify-center gap-2 pt-1 text-xs text-slate-400">
            <span>Powered by</span>
            <SyntropyLockup size={20} compact className="gap-1.5" />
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
        "text-center text-[11px] leading-relaxed text-slate-400",
        className,
      )}
    >
      Phone and device identifiers are used only to provide this session and are
      kept in compliance with the Nigeria Data Protection Act (NDPA).
    </p>
  );
}
