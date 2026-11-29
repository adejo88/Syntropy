"use client";

import Link from "next/link";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { ArrowLeft, User } from "lucide-react";
import {
  fetchPackages,
  fetchPaymentMethods,
  type PortalBranding,
  type PortalPackage,
  type PortalPaymentMethod,
} from "@/lib/api";
import { PlansCatalog } from "@/components/portal/plans-catalog";
import {
  PortalChrome,
  portalAccent,
} from "@/components/portal/portal-chrome";

const CARRY_PARAMS = ["mac", "ip", "link-login", "dst", "link-orig"] as const;

export default function PortalBuyPage() {
  const params = useParams<{ slug: string }>();
  const search = useSearchParams();
  const router = useRouter();
  const rawSlug = params?.slug;
  const slug =
    typeof rawSlug === "string" ? rawSlug : Array.isArray(rawSlug) ? rawSlug[0] : "";

  const mac = search.get("mac") || "";
  const clientIp = search.get("ip") || "";
  const linkLogin = search.get("link-login") || "";
  const dst = search.get("dst") || search.get("link-orig") || "";

  const carried = CARRY_PARAMS.map((p) =>
    search.get(p) ? `${p}=${encodeURIComponent(search.get(p)!)}` : null,
  )
    .filter(Boolean)
    .join("&");
  const voucherHref = `/p/${slug}?tab=voucher${carried ? `&${carried}` : ""}`;
  const accountHref = `/p/${encodeURIComponent(slug)}/account${carried ? `?${carried}` : ""}`;

  const [site, setSite] = useState("");
  const [branding, setBranding] = useState<PortalBranding | null>(null);
  const [items, setItems] = useState<PortalPackage[]>([]);
  const [methods, setMethods] = useState<PortalPaymentMethod[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState(false);

  // Fetches only; state updates happen in promise callbacks so the mount
  // effect never sets state synchronously. Retry resets the flags itself.
  const loadData = useCallback(() => {
    if (!slug) return Promise.resolve();
    return Promise.all([
      fetchPackages(slug),
      fetchPaymentMethods(slug).catch(() => ({
        items: [] as PortalPaymentMethod[],
      })),
    ])
      .then(([data, pm]) => {
        setSite(data.site_name || "");
        setBranding(data.branding ?? null);
        setItems(
          (data.items ?? [])
            .filter((p) => p.active !== false)
            .sort((a, b) => a.duration_sec - b.duration_sec || a.price_kobo - b.price_kobo),
        );
        setMethods(pm.items ?? []);
      })
      .catch(() => setLoadError(true))
      .finally(() => setLoading(false));
  }, [slug]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const accent = portalAccent(branding?.primary_color || branding?.accent_color);
  const showLogo = branding?.show_logo !== false;

  return (
    <PortalChrome
      siteName={site}
      logoUrl={showLogo ? branding?.logo_url : null}
      bannerUrl={branding?.banner_url}
      backgroundUrl={branding?.background_url}
      accentColor={accent}
      themePreset={branding?.theme_preset}
      title={null}
      subtitle={null}
      showNdpaBadge={branding?.show_ndpa_badge !== false}
      align="start"
    >
      <div className="w-full flex flex-col space-y-4">
        {/* Navigation Breadcrumb back to Voucher & Sign In */}
        <div className="flex items-center justify-between border-b border-border/70 pb-3">
          <Link
            href={voucherHref}
            className="inline-flex items-center gap-2 text-xs font-mono font-semibold uppercase tracking-wider text-muted-foreground hover:text-foreground transition-colors group cursor-pointer"
          >
            <ArrowLeft className="size-3.5 group-hover:-translate-x-0.5 transition-transform" />
            <span>Enter voucher code</span>
          </Link>

          <Link
            href={accountHref}
            className="inline-flex items-center gap-1.5 text-xs font-mono font-semibold uppercase tracking-wider text-primary hover:text-primary/80 transition-colors cursor-pointer"
          >
            <User className="size-3.5" aria-hidden="true" />
            <span>Sign In</span>
          </Link>
        </div>

        {/* Section Heading */}
        <div className="space-y-1">
          <h2 className="text-base sm:text-lg font-bold font-mono uppercase tracking-wider text-foreground">
            Buy a Wi‑Fi Plan
          </h2>
          <p className="text-xs text-muted-foreground leading-relaxed">
            Choose a plan below. Pay with bank transfer, card, or OPay to connect immediately.
          </p>
        </div>

        {/* Complete Plans Catalog with Modal Bottom Sheet */}
        <PlansCatalog
          slug={slug}
          items={items}
          methods={methods}
          loading={loading}
          loadError={loadError}
          onRetry={() => {
            setLoading(true);
            setLoadError(false);
            void loadData();
          }}
          accent={accent}
          mac={mac}
          ip={clientIp}
          linkLogin={linkLogin}
          dst={dst}
          onSelectVoucherTab={() => router.push(voucherHref)}
        />

        {/* Subtle Sign In Link at bottom */}
        <div className="flex items-center justify-center pt-2 text-xs font-mono text-muted-foreground">
          <span>Already have an account?</span>
          <Link
            href={accountHref}
            className="ml-1.5 font-semibold text-primary underline underline-offset-4 hover:text-primary/80 transition-colors cursor-pointer"
          >
            Sign in
          </Link>
        </div>
      </div>
    </PortalChrome>
  );
}
