"use client";

import { Check, Ticket } from "lucide-react";
import {
  PortalChrome,
  portalAccent,
} from "@/components/portal/portal-chrome";
import { PackageCard } from "@/components/portal/package-card";
import { brandingAssetUrl, type PortalBranding } from "@/lib/api";
import { portalTabs, stripEmoji } from "@/lib/amenities";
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
}: {
  branding: PortalBranding;
  siteName: string;
  previewState: "plans" | "voucher" | "connected";
  onPreviewState: (s: "plans" | "voucher" | "connected") => void;
}) {
  const accent = portalAccent(
    branding.primary_color || branding.accent_color,
  );
  const tabs = portalTabs(branding);
  const showLogo = branding.show_logo !== false;
  const amenities = (branding.amenities ?? []).map(stripEmoji);

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <p className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
          Live preview
        </p>
        <div className="flex border border-border bg-muted/40 p-0.5 text-[10px] font-semibold">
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
                onClick={() => onPreviewState(id)}
                className={cn(
                  "px-2 py-1 transition-colors",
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

      <div className="relative mx-auto w-full max-w-[340px] overflow-hidden border-[8px] border-zinc-900 bg-zinc-900 shadow-xl">
        <div className="pointer-events-none absolute top-2 left-1/2 z-20 h-4 w-24 -translate-x-1/2 bg-zinc-900" />
        <div className="max-h-[560px] overflow-y-auto bg-slate-50 text-left">
          <PortalChrome
            compact
            siteName={siteName}
            logoUrl={
              showLogo
                ? brandingAssetUrl(branding.logo_url) || null
                : null
            }
            bannerUrl={brandingAssetUrl(branding.banner_url) || null}
            backgroundUrl={brandingAssetUrl(branding.background_url) || null}
            accentColor={accent}
            announcement={branding.announcement_banner}
            amenities={amenities}
            locationNote={branding.location_note}
            title={branding.welcome_message || "Connect to Wi‑Fi"}
            subtitle={branding.tagline || undefined}
            showNdpaBadge={branding.show_ndpa_badge !== false}
          >
            {previewState === "connected" ? (
              <div className="border border-emerald-200 bg-white p-4">
                <div className="flex items-center gap-2 text-emerald-700">
                  <Check className="size-4" />
                  <span className="text-sm font-semibold">You’re online</span>
                </div>
                <p className="mt-2 font-mono text-[11px] text-slate-600">
                  Session is active on this device.
                </p>
              </div>
            ) : (
              <div className="space-y-3">
                {previewState === "voucher" || !tabs.showPlans ? (
                  <div className="border border-slate-200 bg-white p-4 space-y-2">
                    <p className="text-[11px] font-semibold uppercase tracking-wide text-slate-500">
                      Voucher code
                    </p>
                    <div className="flex h-11 items-center justify-center border border-slate-200 bg-slate-50 font-mono text-sm font-semibold tracking-widest text-slate-700">
                      AB12-CD34
                    </div>
                    <div
                      className="flex h-11 items-center justify-center gap-2 text-sm font-semibold text-white"
                      style={{ backgroundColor: accent }}
                    >
                      <Ticket className="size-4" />
                      Connect to Wi‑Fi
                    </div>
                    {tabs.showPlans && (
                      <div className="space-y-1 pt-1">
                        <p className="text-[11px] text-slate-500">
                          No ticket at the counter?
                        </p>
                        <div className="flex h-11 items-center justify-center gap-1.5 border border-slate-300 bg-white text-xs font-bold uppercase tracking-widest text-slate-800">
                          Buy a Wi‑Fi plan
                        </div>
                      </div>
                    )}
                  </div>
                ) : (
                  <PackageCard
                    pkg={SAMPLE_PACKAGE}
                    buying={false}
                    accent={accent}
                    onBuy={() => undefined}
                    payLabel="Pay & Connect"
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
