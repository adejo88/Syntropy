"use client";

import { Check } from "lucide-react";
import {
  PortalChrome,
  resolvePortalAccent,
} from "@/components/portal/portal-chrome";
import { PackageCard } from "@/components/portal/package-card";
import { brandingAssetUrl, type PortalBranding } from "@/lib/api";
import { portalTabs } from "@/lib/amenities";
import { cn } from "@/lib/utils";

const SAMPLE_PACKAGE = {
  id: "preview",
  name: "Daily Unlimited",
  service_type: "hotspot",
  price_kobo: 50000,
  duration_sec: 86400,
  data_bytes: null as number | null,
  rate_limit: "10M/10M",
  shared_users: 1,
  active: true,
};

export function PortalPreview({
  branding,
  siteName,
  previewState,
  onPreviewState,
  dirty = false,
}: {
  dirty?: boolean;
  branding: PortalBranding;
  siteName: string;
  previewState: "plans" | "voucher" | "connected";
  onPreviewState: (s: "plans" | "voucher" | "connected") => void;
}) {
  const accent = resolvePortalAccent(
    branding.primary_color || branding.accent_color,
    branding.theme_preset,
  );
  const tabs = portalTabs(branding);
  const showLogo = branding.show_logo !== false;

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
          {dirty ? "Sample preview · unsaved changes" : "Sample preview"}
        </p>
        <div className="flex border border-border bg-muted/40 p-0.5 text-xs font-semibold">
          {(
            [
              ["plans", "Buy", tabs.showPlans],
              ["voucher", "Voucher", true],
              ["connected", "Online", true],
            ] as const
          )
            .filter(([, , on]) => on)
            .map(([id, label]) => (
              <button
                key={id}
                type="button"
                aria-pressed={previewState === id}
                onClick={() => onPreviewState(id)}
                className={cn(
                  "min-h-11 px-3 py-2 transition-colors focus-visible:outline-2 focus-visible:outline-ring",
                  previewState === id
                    ? "bg-background text-foreground"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                {label}
              </button>
            ))}
        </div>
      </div>

      <div
        role="img"
        aria-label={`Sample guest portal for ${siteName}, ${previewState} view`}
        className="settings-portal-sample relative mx-auto w-full max-w-[340px] overflow-hidden border-[8px] border-zinc-900 bg-zinc-900 shadow-xl"
      >
        <div className="pointer-events-none absolute top-2 left-1/2 z-20 h-4 w-24 -translate-x-1/2 bg-zinc-900" />
        <div
          inert
          className="max-h-[560px] overflow-y-auto bg-background text-left"
        >
          <PortalChrome
            compact
            siteName={siteName}
            logoUrl={
              showLogo ? brandingAssetUrl(branding.logo_url) || null : null
            }
            bannerUrl={brandingAssetUrl(branding.banner_url) || null}
            backgroundUrl={brandingAssetUrl(branding.background_url) || null}
            accentColor={accent}
            themePreset={branding.theme_preset}
            title={branding.welcome_message || "Connect to Wi‑Fi"}
            subtitle={branding.tagline || undefined}
            showNdpaBadge={branding.show_ndpa_badge !== false}
          >
            {previewState === "connected" ? (
              <div className="border border-border bg-card p-4">
                <div className="flex items-center gap-2 text-emerald-600 dark:text-emerald-400">
                  <Check className="size-4" />
                  <span className="text-sm font-semibold">You’re online</span>
                </div>
                <p className="mt-2 font-mono text-[11px] text-muted-foreground">
                  Session is active on this device.
                </p>
              </div>
            ) : (
              <div className="space-y-3">
                {previewState === "voucher" || !tabs.showPlans ? (
                  <div className="border border-border bg-card p-4 space-y-2">
                    <p className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">
                      Voucher code
                    </p>
                    <div className="flex h-11 items-center justify-center border border-border bg-muted font-mono text-sm font-semibold tracking-widest text-foreground">
                      AB12-CD34
                    </div>
                    <div
                      className={cn(
                        "flex h-11 items-center justify-center text-sm font-semibold rounded-none",
                        !accent && "bg-primary text-primary-foreground",
                      )}
                      style={accent ? { backgroundColor: accent, color: "#ffffff" } : undefined}
                    >
                      Connect to Wi‑Fi
                    </div>
                    {tabs.showPlans && (
                      <div className="flex h-11 items-center justify-center border border-primary/50 bg-primary/10 text-xs font-bold uppercase tracking-widest text-primary rounded-none">
                        Buy Data Plan
                      </div>
                    )}
                  </div>
                ) : (
                  <PackageCard
                    pkg={SAMPLE_PACKAGE}
                    accent={accent}
                    onSelect={() => undefined}
                    selected={true}
                  />
                )}
              </div>
            )}
          </PortalChrome>
        </div>
      </div>
    </div>
  );
}
