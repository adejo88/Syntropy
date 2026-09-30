"use client";

import { useParams, useSearchParams } from "next/navigation";
import Link from "next/link";
import { useEffect, useState, useCallback, useRef, Suspense } from "react";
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
import { readRestoreToken, writeRestoreToken } from "@/lib/session-restore";

function SessionStatsContent() {
  const params = useParams<{ slug: string }>();
  const search = useSearchParams();

  const rawSlug = params?.slug;
  const slug = typeof rawSlug === "string" ? rawSlug : Array.isArray(rawSlug) ? rawSlug[0] : "";

  const macParam = search.get("mac") || "";
  const tokenParam = search.get("token") || "";
  const ipParam = search.get("ip") || "";
  const codeParam = search.get("code") || "";

  const [site, setSite] = useState("");
  const [branding, setBranding] = useState<PortalBranding | null>(null);
  const [stats, setStats] = useState<SessionStats | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [lastUpdated, setLastUpdated] = useState<Date | null>(null);

  const [lookupBusy, setLookupBusy] = useState(false);
  const [lookupError, setLookupError] = useState<string | null>(null);

  const isMounted = useRef(true);

  // Fetch site info and branding on mount
  useEffect(() => {
    if (!slug) return;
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
      if (!slug) return;
      if (isManualRefresh) setRefreshing(true);
      try {
        // Look up restore token from query param or localStorage
        const restoreToken = tokenParam || readRestoreToken(slug) || undefined;
        const data = await fetchSessionStats(slug, {
          mac: macParam || undefined,
          token: restoreToken,
          ip: ipParam || undefined,
          code: codeParam || undefined,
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
    [slug, macParam, tokenParam, ipParam, codeParam],
  );

  useEffect(() => {
    isMounted.current = true;
    if (slug) {
      void loadStats();
    }

    // Auto-refresh interval (15 seconds)
    const interval = setInterval(() => {
      if (slug) void loadStats();
    }, 15_000);

    return () => {
      isMounted.current = false;
      clearInterval(interval);
    };
  }, [slug, loadStats]);

  // Manual lookup handler for voucher code or restore code
  const handleManualLookup = async (codeOrToken: string) => {
    const cleaned = codeOrToken.trim();
    if (!cleaned || !slug) return;
    setLookupBusy(true);
    setLookupError(null);
    try {
      const data = await fetchSessionStats(slug, {
        code: cleaned,
        token: cleaned,
        mac: macParam || undefined,
      });
      if (!data.connected) {
        setLookupError(
          "No active session found for that voucher or restore code. Please verify the code or check if the session has expired.",
        );
        return;
      }
      setStats(data);
      setLastUpdated(new Date());
      setError(null);
      setLookupError(null);
      // Persist restore token if available
      if (data.radius_username) {
        writeRestoreToken(slug, data.radius_username);
      }
    } catch (e) {
      setLookupError(
        e instanceof Error
          ? e.message
          : "Session lookup failed. Please verify your code and try again.",
      );
    } finally {
      setLookupBusy(false);
    }
  };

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
      subtitle="Live stats for your active Wi‑Fi connection."
      showNdpaBadge={branding?.show_ndpa_badge !== false}
    >
      <div className="space-y-4">
        {/* Navigation Breadcrumb / Return Link */}
        <div className="flex items-center justify-between px-1">
          <Link
            href={`/p/${slug}${typeof window !== "undefined" ? window.location.search : ""}`}
            className="inline-flex items-center gap-1.5 text-xs font-semibold text-muted-foreground hover:text-foreground transition-colors"
          >
            <ArrowLeft className="size-3.5" />
            <span>Back to Wi‑Fi Portal</span>
          </Link>

          <button
            type="button"
            onClick={() => void loadStats(true)}
            disabled={refreshing}
            className="inline-flex items-center gap-1.5 text-xs font-semibold text-muted-foreground hover:text-foreground transition-colors"
          >
            <RefreshCw
              className={`size-3 ${refreshing ? "animate-spin text-primary" : ""}`}
            />
            <span>{refreshing ? "Updating…" : "Live"}</span>
          </button>
        </div>

        {/* Error Banner */}
        {error && (
          <div className="flex items-start gap-2.5 border border-destructive/30 bg-destructive/5 p-3.5 text-xs font-medium text-destructive">
            <span>{error}</span>
          </div>
        )}

        {/* Loading Skeleton */}
        {loading && (
          <div className="space-y-4">
            <div className="flex items-center justify-center gap-3 border border-border bg-card p-8 shadow-xs">
              <Loader2 className="size-5 animate-spin text-primary" />
              <span className="text-sm font-semibold text-foreground">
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
            onLookup={handleManualLookup}
            lookupError={lookupError}
            lookupBusy={lookupBusy}
          />
        )}
      </div>
    </PortalChrome>
  );
}

export default function SessionStatsPage() {
  return (
    <Suspense
      fallback={
        <div className="min-h-screen flex items-center justify-center bg-background">
          <div className="flex items-center gap-2 text-muted-foreground text-sm font-semibold">
            <Loader2 className="size-4 animate-spin text-primary" />
            <span>Loading session stats…</span>
          </div>
        </div>
      }
    >
      <SessionStatsContent />
    </Suspense>
  );
}
