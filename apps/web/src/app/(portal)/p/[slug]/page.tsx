"use client";

import Link from "next/link";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Activity,
  ChevronRight,
  Phone,
} from "lucide-react";
import {
  fetchCaptiveState,
  fetchHotspotLogin,
  fetchPackages,
  formatBytes,
  formatDuration,
  recoverRouterLogin,
  redeemRestoreToken,
  type PortalBranding,
} from "@/lib/api";
import type { CaptiveState } from "@/lib/validation/captive";
import { VoucherRedeem } from "@/components/portal/voucher-redeem";
import { ActivationCard } from "@/components/portal/activation-card";
import { AccountEntry } from "@/components/portal/account-entry";
import {
  codeFromCarriedUrl,
  hotspotLoginFallback,
} from "@/lib/hotspot-login";
import {
  PortalChrome,
  portalAccent,
} from "@/components/portal/portal-chrome";
import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { portalTabs } from "@/lib/amenities";
import { trackPortalEvent } from "@/lib/portal-telemetry";
import {
  clearRestoreToken,
  readRestoreToken,
  writeRestoreToken,
} from "@/lib/session-restore";

/** Splash/QR params that must survive navigation to checkout. */
const CARRY_PARAMS = ["mac", "ip", "link-login", "dst", "link-orig"] as const;

export default function PortalVoucherPage() {
  const params = useParams<{ slug: string }>();
  const search = useSearchParams();
  const router = useRouter();
  const rawSlug = params?.slug;
  const slug =
    typeof rawSlug === "string" ? rawSlug : Array.isArray(rawSlug) ? rawSlug[0] : "";

  const mac = search.get("mac") || "";
  const ip = search.get("ip") || "";
  const linkLogin = search.get("link-login") || "";
  const dst = search.get("dst") || search.get("link-orig") || "";
  // ?code= is the scanned-QR prefill. When a misconfigured walled garden
  // swallows that URL, the router re-delivers it inside dst/link-orig —
  // recover the code from there so the guest still lands on a prefilled
  // redeem form.
  const qrCode = search.get("code") || codeFromCarriedUrl(dst);
  // Explicit guest choice beats the site-level plans-first default.
  const forcedVoucher = search.get("tab") === "voucher";

  const [site, setSite] = useState("");
  const [branding, setBranding] = useState<PortalBranding | null>(null);
  const [hasPackages, setHasPackages] = useState(false);

  const [access, setAccess] = useState<{
    username: string;
    password: string;
    restore?: string | null;
    restored?: boolean;
  } | null>(null);
  const [provisioning, setProvisioning] = useState(false);
  const [activationTimedOut, setActivationTimedOut] = useState(false);
  const [redeemedAt, setRedeemedAt] = useState<number | undefined>();
  const lastRedeem = useRef<{
    entitlementId: string;
    code?: string;
    restoreToken?: string | null;
    restored?: boolean;
  } | null>(null);
  const [loginHosts, setLoginHosts] = useState<string[]>([]);
  const [hotspotDns, setHotspotDns] = useState("");
  const [loginBaseURL, setLoginBaseURL] = useState<string | null>(null);
  const [captive, setCaptive] = useState<CaptiveState | null>(null);

  const carried = CARRY_PARAMS.map((p) =>
    search.get(p) ? `${p}=${encodeURIComponent(search.get(p)!)}` : null,
  )
    .filter(Boolean)
    .join("&");
  const buyHref = `/p/${slug}/buy${carried ? `?${carried}` : ""}`;

  useEffect(() => {
    if (!slug) return;
    trackPortalEvent("voucher_screen_view", {
      slug,
      via_qr: Boolean(qrCode),
      had_restore_token: Boolean(readRestoreToken(slug)),
    });
  }, [slug, qrCode]);

  useEffect(() => {
    if (access?.restore) writeRestoreToken(slug, access.restore);
  }, [access?.restore, slug]);

  useEffect(() => {
    const token = readRestoreToken(slug);
    if (!token) return;
    let cancelled = false;
    void redeemRestoreToken({
      token,
      mac_address: mac || undefined,
    })
      .then((res) => {
        if (cancelled) return;
        const user = res.hotspot_login?.username;
        const pass = res.hotspot_login?.password;
        if (user && pass) {
          setAccess({
            username: user,
            password: pass,
            restore: token,
            restored: true,
          });
        }
      })
      .catch((e) => {
        const code = (e as Error & { code?: string }).code;
        if (code === "SESSION_EXPIRED" || code === "RESTORE_INVALID") {
          clearRestoreToken(slug);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [slug, mac]);

  useEffect(() => {
    if (search.get("tab") === "plans") {
      router.replace(buyHref);
    }
  }, [search, buyHref, router]);

  const loadCatalog = useCallback(() => {
    if (!slug) return Promise.resolve();
    // Promise chain (not try/catch) so no state update can run synchronously
    // inside the effect that triggers the load.
    return fetchPackages(slug).then((data) => {
      if (data.router_slug && data.router_slug !== slug) {
        const q = search.toString();
        router.replace(
          `/p/${encodeURIComponent(data.router_slug)}${q ? `?${q}` : ""}`,
        );
        return;
      }
      setSite(data.site_name || "");
      setBranding(data.branding ?? null);
      setLoginHosts(data.hotspot_login_hosts ?? []);
      setHotspotDns(data.hotspot_dns_name ?? "");
      setLoginBaseURL(data.hotspot_login_base_url ?? null);
      const activePackages = (data.items ?? []).filter((p) => p.active !== false);
      setHasPackages(activePackages.length > 0);

      // If initial tab was not forced by query param, respect default tab setting
      if (!forcedVoucher && !qrCode && search.get("tab") !== "voucher") {
        if (
          portalTabs(data.branding ?? null).defaultTab === "plans" &&
          portalTabs(data.branding ?? null).showPlans &&
          activePackages.length > 0
        ) {
          router.replace(buyHref);
        }
      }
    }, () => {
      setSite("");
      setBranding(null);
    });
  }, [slug, forcedVoucher, qrCode, search, buyHref, router]);

  useEffect(() => {
    void loadCatalog();
  }, [loadCatalog]);

  // RFC 8908 state probe: when the captive ?mac= or ?ip= is present, ask whether this
  // device already has a live session ("seamless return"). Display only —
  // never gates redeem/buy flows.
  useEffect(() => {
    let cancelled = false;
    fetchCaptiveState(slug, mac || undefined, ip || undefined)
      .then((state) => {
        if (!cancelled) setCaptive(state);
      })
      .catch(() => {
        /* banner is best-effort; ignore failures */
      });
    return () => {
      cancelled = true;
      setCaptive(null);
    };
  }, [slug, mac, ip]);

  async function recoverWithPhone(digits: string): Promise<string | null> {
    try {
      const body = await recoverRouterLogin(slug, digits);
      if (body.voucher_code) {
        return `Your voucher code is ${body.voucher_code}. Enter it above.`;
      }
      const user = body.hotspot_login?.username;
      const pass = body.hotspot_login?.password;
      if (user && pass) {
        if (body.restore_token) writeRestoreToken(slug, body.restore_token);
        setRedeemedAt(Date.now());
        setAccess({
          username: user,
          password: pass,
          restore: body.restore_token,
          restored: true,
        });
        return null;
      }
      return "Payment found. Access is still activating — try again in a few seconds.";
    } catch (e) {
      return e instanceof Error ? e.message : "Could not restore that payment";
    }
  }

  // Auto-connect only after radcheck/radreply are committed. Early POST
  // to MikroTik while RADIUS is still empty yields Access-Reject (no internet).
  async function pollActivation() {
    const l = lastRedeem.current;
    if (!l) return;
    setProvisioning(true);
    setActivationTimedOut(false);
    setAccess(null);
    for (let i = 0; i < 15; i++) {
      try {
        const body = await fetchHotspotLogin(l.entitlementId, {
          proofCode: l.code,
        });
        const user = body.hotspot_login?.username ?? body.username;
        const pass = body.hotspot_login?.password ?? body.password;
        if (user && pass) {
          if (body.restore_token) writeRestoreToken(slug, body.restore_token);
          setAccess({
            username: user,
            password: pass,
            restore: body.restore_token ?? l.restoreToken,
            restored: l.restored,
          });
          setProvisioning(false);
          return;
        }
      } catch {
        /* retry polling */
      }
      await new Promise((r) => setTimeout(r, 1200));
    }
    setProvisioning(false);
    setActivationTimedOut(true);
  }

  function onVoucherSuccess(
    entitlementId: string,
    username?: string,
    password?: string,
    ready?: boolean,
    restored?: boolean,
    restoreToken?: string | null,
    code?: string,
  ) {
    // Strip the prefilled ?code= so a reload doesn't re-offer a spent code.
    if (qrCode) {
      window.history.replaceState(
        window.history.state,
        "",
        `/p/${slug}${carried ? `?${carried}` : ""}`,
      );
    }
    if (restoreToken) writeRestoreToken(slug, restoreToken);
    setRedeemedAt(Date.now());
    lastRedeem.current = { entitlementId, code, restoreToken, restored };
    if (ready && username && password) {
      setActivationTimedOut(false);
      setAccess({ username, password, restore: restoreToken, restored });
      return;
    }
    void pollActivation();
  }

  const accent = portalAccent(branding?.primary_color || branding?.accent_color);
  const showPlans = (branding ? portalTabs(branding).showPlans : true) && hasPackages;
  const showLogo = branding?.show_logo !== false;
  const activating = Boolean(access || provisioning || activationTimedOut);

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
    >
      <div className="w-full flex flex-col space-y-4">
        {/* RFC 8908 seamless-return banner with link to stats */}
        {!activating && captive?.captive === false && (
          <div
            className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 rounded-none bg-emerald-500/10 border border-emerald-500/30 p-3.5 text-xs font-mono text-foreground shadow-xs"
            data-testid="captive-state-banner"
          >
            <div className="flex items-center gap-2.5 min-w-0">
              <span className="relative flex size-2 shrink-0" aria-hidden>
                <span className="absolute inline-flex size-full animate-ping rounded-full bg-emerald-400 opacity-75 motion-reduce:animate-none" />
                <span className="relative inline-flex size-2 rounded-full bg-emerald-500" />
              </span>
              <span className="truncate font-medium">{captiveBannerText(captive)}</span>
            </div>

            <Link
              href={`/p/${slug}/stats${typeof window !== "undefined" ? window.location.search : ""}`}
              className="inline-flex h-8 items-center justify-center gap-1.5 rounded-none bg-primary text-primary-foreground hover:opacity-90 px-3 text-[11px] font-mono font-semibold uppercase tracking-wider transition-all shrink-0 cursor-pointer shadow-none"
            >
              <Activity className="size-3" aria-hidden />
              <span>View stats</span>
            </Link>
          </div>
        )}

        {/* View Switcher: Activation Card (if connecting) OR Pure Voucher Form + Buy Data Plan Card */}
        {activating ? (
          <ActivationCard
            slug={slug}
            mac={mac}
            ip={ip}
            phase={access ? "ready" : provisioning ? "preparing" : "timeout"}
            username={access?.username}
            password={access?.password}
            restoreToken={access?.restore}
            restored={access?.restored}
            redeemedAt={redeemedAt}
            onRetry={() => void pollActivation()}
            linkLogin={linkLogin || null}
            dst={dst || null}
            loginHosts={loginHosts}
            fallbackLogin={hotspotLoginFallback(hotspotDns, loginBaseURL)}
            accent={accent}
          />
        ) : (
          <>
            <VoucherRedeem
              slug={slug}
              mac={mac}
              accent={accent}
              initialCode={qrCode || undefined}
              onSuccess={onVoucherSuccess}
              onRestored={(user, pass, _ent, token) => {
                writeRestoreToken(slug, token);
                setRedeemedAt(Date.now());
                setAccess({
                  username: user,
                  password: pass,
                  restore: token,
                  restored: true,
                });
              }}
              onPhoneRecover={recoverWithPhone}
            />

            {/* Direct Link to Dedicated Data Plans Catalog */}
            {showPlans && (
              <Link
                href={buyHref}
                className={cn(
                  buttonVariants({ variant: "outline", size: "lg" }),
                  "relative w-full cursor-pointer justify-center border-border/80 bg-card hover:bg-muted/40 font-mono text-xs uppercase tracking-wider font-semibold rounded-none h-11",
                )}
              >
                <span>Buy Data Plan</span>
                <ChevronRight className="absolute right-4 size-4 text-muted-foreground transition-transform group-hover/button:translate-x-0.5" aria-hidden="true" />
              </Link>
            )}
          </>
        )}

        {/* Customer Account Access Entry */}
        {!activating && (
          <AccountEntry slug={slug} carried={carried} />
        )}

        {/* Contact Phone */}
        {!activating && (
          <ContactPhone phone={branding?.support_phone || branding?.support_whatsapp} />
        )}
      </div>
    </PortalChrome>
  );
}

/** "You're connected — 45m left · 1.2 GB data left." Display only. */
function captiveBannerText(state: CaptiveState): string {
  const parts: string[] = [];
  const secs = state["seconds-remaining"];
  if (secs != null) parts.push(`${formatDuration(secs)} left`);
  const bytes = state["bytes-remaining"];
  if (bytes != null) parts.push(`${formatBytes(bytes)} data left`);
  return parts.length > 0
    ? `You’re connected — ${parts.join(" · ")}.`
    : "You’re connected to Wi-Fi.";
}

function ContactPhone({ phone }: { phone?: string | null }) {
  if (!phone) return null;
  const tel = phone.replace(/\s+/g, "");
  return (
    <div className="flex items-center justify-center pt-2 text-xs text-muted-foreground">
      <a
        href={`tel:${tel}`}
        className="inline-flex items-center gap-1.5 hover:text-foreground transition-colors"
      >
        <Phone className="size-3 text-primary" aria-hidden="true" />
        <span>Contact: {phone}</span>
      </a>
    </div>
  );
}
