"use client";

import Link from "next/link";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import {
  Activity,
  ChevronDown,
  HeadphonesIcon,
  HelpCircle,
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
import {
  codeFromCarriedUrl,
  hotspotLoginFallback,
} from "@/lib/hotspot-login";
import {
  PortalChrome,
  portalAccent,
} from "@/components/portal/portal-chrome";
import { toWhatsAppHref } from "@/components/portal/social-footer";
import { portalTabs } from "@/lib/amenities";
import { trackPortalEvent } from "@/lib/portal-telemetry";
import {
  clearRestoreToken,
  readRestoreToken,
  writeRestoreToken,
} from "@/lib/session-restore";
import { cn } from "@/lib/utils";

/** Splash/QR params that must survive navigation to the buy page. */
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
  // redeem form instead of the marketing shell.
  const qrCode = search.get("code") || codeFromCarriedUrl(dst);
  // Explicit guest choice beats the site-level plans-first default.
  const forcedVoucher = search.get("tab") === "voucher";

  const [site, setSite] = useState("");
  const [branding, setBranding] = useState<PortalBranding | null>(null);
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
  const [faqOpen, setFaqOpen] = useState<string | null>(null);

  const carried = CARRY_PARAMS.map((p) =>
    search.get(p) ? `${p}=${encodeURIComponent(search.get(p)!)}` : null,
  )
    .filter(Boolean)
    .join("&");
  const buyHref = `/p/${slug}/buy${carried ? `?${carried}` : ""}`;

  // Site-level landing opt-in (branding.default_tab === "plans" lands on /buy)
  // and legacy ?tab=plans bookmarks — both are visible redirects, never
  // guest-level surprises.
  const redirected = useRef(false);
  useEffect(() => {
    if (redirected.current || !slug) return;
    if (search.get("tab") === "plans") {
      redirected.current = true;
      router.replace(buyHref);
    }
  }, [slug, search, router, buyHref]);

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

  // Branding + site chrome. Package lists and payment methods are the buy
  // page's concern; this fetch only shapes the header and buy-link visibility.
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const data = await fetchPackages(slug);
        if (cancelled) return;
        setSite(data.site_name || "");
        setBranding(data.branding ?? null);
        setLoginHosts(data.hotspot_login_hosts ?? []);
        setHotspotDns(data.hotspot_dns_name ?? "");
        setLoginBaseURL(data.hotspot_login_base_url ?? null);
        if (
          !redirected.current &&
          !qrCode &&
          !forcedVoucher &&
          portalTabs(data.branding ?? null).defaultTab === "plans"
        ) {
          redirected.current = true;
          router.replace(buyHref);
          return;
        }
      } catch {
        if (cancelled) return;
        setSite("");
        setBranding(null);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [slug, router, buyHref, qrCode, forcedVoucher]);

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
    const started = Date.now();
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
  const welcome =
    branding?.tagline?.trim() ||
    branding?.welcome_message?.trim() ||
    "High-speed Wi‑Fi at your fingertips.";
  const showPlans = branding ? portalTabs(branding).showPlans : true;
  const showLogo = branding?.show_logo !== false;
  const activating = Boolean(access || provisioning || activationTimedOut);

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
      title={branding?.welcome_message || "Connect to Wi‑Fi"}
      subtitle={welcome}
      showNdpaBadge={branding?.show_ndpa_badge !== false}
    >
      <div className="space-y-4">
        {/* RFC 8908 seamless-return banner with link to stats */}
        {!activating && captive?.captive === false && (
          <div
            className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 rounded-none border border-border bg-card p-4 text-[13px] font-bold uppercase tracking-wider text-foreground shadow-2xs"
            data-testid="captive-state-banner"
          >
            <div className="flex items-center gap-2.5 min-w-0">
              <span className="relative flex size-2 shrink-0" aria-hidden>
                <span className="absolute inline-flex size-full animate-ping rounded-full bg-emerald-400 opacity-75 motion-reduce:animate-none" />
                <span className="relative inline-flex size-2 rounded-full bg-emerald-500" />
              </span>
              <span className="truncate">{captiveBannerText(captive)}</span>
            </div>

            <Link
              href={`/p/${slug}/stats${typeof window !== "undefined" ? window.location.search : ""}`}
              className="inline-flex h-10 items-center justify-center gap-2 rounded-none bg-primary text-primary-foreground hover:bg-primary/90 px-4 text-xs font-bold uppercase tracking-widest transition-colors shrink-0 shadow-xs"
            >
              <Activity className="size-3.5" aria-hidden />
              <span>View data stats</span>
            </Link>
          </div>
        )}

        {/* Activation: one card, three visible stages, replaces the form */}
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
          <VoucherRedeem
            slug={slug}
            mac={mac}
            accent={accent}
            initialCode={qrCode || undefined}
            buyHref={showPlans ? buyHref : null}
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
        )}

        {/* Attendant & Support Card */}
        <ContactHelp
          accent={accent}
          siteName={site}
          phone={branding?.support_phone}
          whatsapp={branding?.support_whatsapp}
        />

        {/* Self-Service FAQ — two answers, both point at the one action */}
        {!activating && (
        <div className="border border-border bg-card p-4 shadow-xs space-y-2">
          <div className="flex items-center gap-1.5 pb-1">
            <HelpCircle className="size-3.5 text-muted-foreground" aria-hidden />
            <h4 className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              Frequently asked questions
            </h4>
          </div>
          <div className="divide-y divide-border">
            {[
              {
                id: "connect",
                q: "How do I connect?",
                a: "Enter the code from your ticket and tap Connect to Wi‑Fi. Keep this page open until the Wi‑Fi icon goes live.",
              },
              {
                id: "failed",
                q: "My code doesn't work.",
                a: "Just type what you see — capitals, spaces and dashes don't matter. If it still fails, the attendant at the counter can reissue, or you can buy a plan yourself.",
              },
            ].map((faq) => {
              const isOpen = faqOpen === faq.id;
              return (
                <div key={faq.id} className="py-2.5">
                  <button
                    type="button"
                    onClick={() => setFaqOpen((prev) => (prev === faq.id ? null : faq.id))}
                    aria-expanded={isOpen}
                    className="flex w-full items-center justify-between gap-3 text-left text-sm font-bold text-foreground hover:text-foreground/80 transition-colors"
                  >
                    <span>{faq.q}</span>
                    <ChevronDown
                      className={cn(
                        "size-4 shrink-0 text-muted-foreground transition-transform duration-200 motion-reduce:transition-none",
                        isOpen && "rotate-180 text-foreground",
                      )}
                      aria-hidden
                    />
                  </button>
                  {isOpen && (
                    <p className="mt-2 text-[13px] leading-relaxed text-muted-foreground pl-0.5">
                      {faq.a}
                    </p>
                  )}
                </div>
              );
            })}
          </div>
        </div>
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

function ContactHelp({
  accent,
  siteName,
  phone,
  whatsapp,
}: {
  accent: string;
  siteName?: string;
  phone?: string | null;
  whatsapp?: string | null;
}) {
  const display = phone || whatsapp;
  if (!display) {
    return (
      <div className="rounded-none border border-dashed border-border bg-card p-4 text-center text-[13px] text-muted-foreground">
        <HeadphonesIcon className="mx-auto mb-1 size-4 text-muted-foreground" aria-hidden />
        <span>Need assistance? Ask the attendant at the counter.</span>
      </div>
    );
  }
  const tel = display.replace(/\s+/g, "");
  return (
    <div className="border border-border bg-card p-4 shadow-xs">
      <div className="flex items-center justify-between">
        <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
          Need help or cash voucher?
        </p>
        <span className="inline-flex items-center gap-1 bg-muted px-2 py-0.5 text-[11px] font-semibold text-muted-foreground">
          <HeadphonesIcon className="size-3" aria-hidden />
          Attendant desk
        </span>
      </div>
      <p className="mt-1 text-[13px] text-muted-foreground">
        Need assistance or want to buy a voucher with cash? Call or message the attendant.
      </p>

      <div className="mt-3 grid grid-cols-2 gap-2">
        <a
          href={`tel:${tel}`}
          className="inline-flex h-11 items-center justify-center gap-2 border border-border bg-muted/30 text-xs font-bold uppercase tracking-wider text-foreground hover:bg-muted/60 transition-colors"
        >
          <Phone className="size-3.5" style={{ color: accent }} aria-hidden />
          <span>Call desk</span>
        </a>
        {whatsapp ? (
          <a
            href={toWhatsAppHref(whatsapp, siteName)}
            target="_blank"
            rel="noreferrer"
            className="inline-flex h-11 items-center justify-center gap-2 bg-[#25D366] text-xs font-bold uppercase tracking-wider text-white hover:bg-[#20bd5a] transition-colors shadow-2xs"
          >
            <WhatsAppMark />
            <span>WhatsApp</span>
          </a>
        ) : (
          <a
            href={`sms:${tel}?body=${encodeURIComponent("Please send me a Wi-Fi voucher code")}`}
            className="inline-flex h-11 items-center justify-center gap-2 border border-border bg-muted/30 text-xs font-bold uppercase tracking-wider text-foreground hover:bg-muted/60 transition-colors"
          >
            <span>SMS message</span>
          </a>
        )}
      </div>
    </div>
  );
}

function WhatsAppMark() {
  return (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden>
      <path
        fill="#25D366"
        d="M12.04 2C6.58 2 2.15 6.4 2.15 11.83c0 1.74.46 3.45 1.34 4.95L2 22l5.39-1.4a10.1 10.1 0 0 0 4.65 1.14h.01c5.46 0 9.89-4.4 9.89-9.83C21.94 6.4 17.5 2 12.04 2Z"
      />
      <path
        fill="#fff"
        d="M17.2 14.37c-.27-.14-1.6-.79-1.85-.88-.25-.09-.43-.14-.61.14-.18.27-.7.88-.86 1.06-.16.18-.32.2-.59.07-.27-.14-1.13-.42-2.16-1.33-.8-.71-1.34-1.59-1.5-1.86-.16-.27-.02-.42.12-.55.12-.12.27-.32.41-.48.14-.16.18-.27.27-.45.09-.18.05-.34-.02-.48-.07-.14-.61-1.47-.84-2.01-.22-.53-.45-.46-.61-.46h-.52c-.18 0-.48.07-.73.34-.25.27-.96.94-.96 2.29 0 1.35.98 2.66 1.12 2.84.14.18 1.93 2.95 4.68 4.14.65.28 1.16.45 1.56.58.65.21 1.25.18 1.72.11.52-.08 1.6-.65 1.83-1.28.23-.63.23-1.17.16-1.28-.07-.11-.25-.18-.52-.32Z"
      />
    </svg>
  );
}
