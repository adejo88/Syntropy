"use client";

import { useParams, useSearchParams } from "next/navigation";
import Link from "next/link";
import { useEffect, useState, useCallback, useRef } from "react";
import {
  ArrowLeft,
  Loader2,
  RefreshCw,
  Wifi,
} from "lucide-react";
import {
  fetchPackages,
  fetchSessionStats,
  type PortalBranding,
  type SessionStats,
} from "@/lib/api";
import {
  PortalChrome,
  portalAccent,
} from "@/components/portal/portal-chrome";
import { SessionStatsCard } from "@/components/portal/session-stats";
import { readRestoreToken } from "@/lib/session-restore";

export default function SessionStatsPage() {
  const params = useParams<{ slug: string }>();
  const search = useSearchParams();
  const slug = params.slug;

  const macParam = search.get("mac") || "";
  const tokenParam = search.get("token") || "";

  const [site, setSite] = useState("");
  const [branding, setBranding] = useState<PortalBranding | null>(null);
  const [stats, setStats] = useState<SessionStats | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [lastUpdated, setLastUpdated] = useState<Date | null>(null);
  const isMounted = useRef(true);

  // Fetch site info and branding on mount
  useEffect(() => {
    let cancelled = false;
    fetchPackages(slug)
      .then((data) => {
        if (cancelled) return;
        setSite(data.site_name || "");
        setBranding(data.branding ?? null);
      })
      .catch(() => {
        /* best effort */
      });
    return () => {
      cancelled = true;
    };
  }, [slug]);

  // Load session stats
  const loadStats = useCallback(
    async (isManualRefresh = false) => {
      if (isManualRefresh) setRefreshing(true);
      try {
        // Look up restore token from query param or localStorage
        const restoreToken = tokenParam || readRestoreToken(slug) || undefined;
        const data = await fetchSessionStats(slug, {
          mac: macParam || undefined,
          token: restoreToken,
        });
        if (isMounted.current) {
          setStats(data);
          setLastUpdated(new Date());
          setError(null);
        }
      } catch (e) {
        if (isMounted.current) {
          setError(
            e instanceof Error
              ? e.message
              : "Could not load active session stats",
          );
        }
      } finally {
        if (isMounted.current) {
          setLoading(false);
          setRefreshing(false);
        }
      }
    },
    [slug, macParam, tokenParam],
  );

  useEffect(() => {
    isMounted.current = true;
    void loadStats();

    // Auto-refresh interval (10 seconds)
    const interval = setInterval(() => {
      void loadStats();
    }, 10_000);

    return () => {
      isMounted.current = false;
      clearInterval(interval);
    };
  }, [loadStats]);

  const accent = portalAccent(branding?.primary_color || branding?.accent_color);
  const showLogo = branding?.show_logo !== false;

  return (
    <PortalChrome
      siteName={site}
      logoUrl={showLogo ? branding?.logo_url : null}
      bannerUrl={branding?.banner_url}
      backgroundUrl={branding?.background_url}
      accentColor={accent}
      announcement={branding?.announcement_banner}
      amenities={branding?.amenities}
      locationNote={branding?.location_note}
      title="Session & Data Usage"
      subtitle="Live stats for your active high-speed connection."
      showNdpaBadge={branding?.show_ndpa_badge !== false}
    >
      <div className="space-y-4">
        {/* Navigation Breadcrumb / Return Link */}
        <div className="flex items-center justify-between px-1">
          <Link
            href={`/p/${slug}${typeof window !== "undefined" ? window.location.search : ""}`}
            className="inline-flex items-center gap-1.5 text-xs font-bold text-slate-600 hover:text-slate-900 transition-colors"
          >
            <ArrowLeft className="size-3.5" />
            <span>Back to Wi‑Fi Portal</span>
          </Link>

          <button
            type="button"
            onClick={() => void loadStats(true)}
            disabled={refreshing}
            className="inline-flex items-center gap-1 text-xs font-bold text-slate-500 hover:text-slate-800 transition-colors"
          >
            <RefreshCw
              className={`size-3 ${refreshing ? "animate-spin text-teal-600" : ""}`}
            />
            <span>{refreshing ? "Updating…" : "Live"}</span>
          </button>
        </div>

        {/* Error Banner */}
        {error && (
          <div className="flex items-start gap-2.5 rounded-2xl border border-red-200 bg-red-50 p-3.5 text-xs font-semibold text-red-900 shadow-xs">
            <span>{error}</span>
          </div>
        )}

        {/* Loading Skeleton */}
        {loading && (
          <div className="space-y-4">
            <div className="flex items-center justify-center gap-3 rounded-3xl border border-slate-200/80 bg-white p-8 shadow-sm">
              <Loader2 className="size-6 animate-spin text-teal-600" />
              <span className="text-sm font-bold text-slate-700">
                Fetching live session details…
              </span>
            </div>
          </div>
        )}

        {/* Stats Dashboard Card */}
        {!loading && (
          <SessionStatsCard
            stats={stats}
            slug={slug}
            accent={accent}
            loading={refreshing}
            onRefresh={() => void loadStats(true)}
            lastUpdated={lastUpdated}
            mac={macParam}
          />
        )}
      </div>
    </PortalChrome>
  );
}
