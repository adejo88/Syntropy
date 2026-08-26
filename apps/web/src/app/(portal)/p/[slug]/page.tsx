"use client";

import Link from "next/link";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState, type ComponentType, type ReactNode } from "react";
import {
  Activity,
  AlertCircle,
  ChevronDown,
  CreditCard,
  Globe,
  HeadphonesIcon,
  HelpCircle,
  Loader2,
  Phone,
  QrCode,
  ShieldCheck,
  Smartphone,
  Ticket,
  Wifi,
} from "lucide-react";
import {
  createIntent,
  fetchCaptiveState,
  fetchHotspotLogin,
  fetchPackages,
  fetchPaymentMethods,
  formatBytes,
  formatDuration,
  redeemRestoreToken,
  type PortalBranding,
  type PortalPackage,
  type PortalPaymentMethod,
} from "@/lib/api";
import type { CaptiveState } from "@/lib/validation/captive";
import { groupPackages, PackageCard, packageGroup } from "@/components/portal/package-card";
import { VoucherRedeem } from "@/components/portal/voucher-redeem";
import { CredentialsCard } from "@/components/portal/credentials-card";
import { hotspotLoginFallback } from "@/lib/hotspot-login";
import {
  PortalChrome,
  portalAccent,
} from "@/components/portal/portal-chrome";
import { PortalTabStrip } from "@/components/portal/portal-tabs";
import { ResumeSession } from "@/components/portal/resume-session";
import { portalTabs } from "@/lib/amenities";
import {
  clearRestoreToken,
  readRestoreToken,
  writeRestoreToken,
} from "@/lib/session-restore";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { cn } from "@/lib/utils";

type Tab = "plans" | "voucher";

const PHONE_STORAGE_KEY = "syntropy_portal_phone";

export default function PortalPackagesPage() {
  const params = useParams<{ slug: string }>();
  const search = useSearchParams();
  const router = useRouter();
  const slug = params.slug;

  const mac = search.get("mac") || "";
  const clientIp = search.get("ip") || "";
  const linkLogin = search.get("link-login") || "";
  const dst =
    search.get("dst") || search.get("link-orig") || "";

  const [site, setSite] = useState("");
  const [branding, setBranding] = useState<PortalBranding | null>(null);
  const [items, setItems] = useState<PortalPackage[]>([]);
  const [methods, setMethods] = useState<PortalPaymentMethod[]>([]);
  const [provider, setProvider] = useState("");
  const [fulfillment, setFulfillment] = useState<"session" | "voucher">("session");
  const [phone, setPhone] = useState("");
  const [phoneTouched, setPhoneTouched] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [buying, setBuying] = useState<string | null>(null);
  const [tab, setTab] = useState<Tab>("plans");
  const [activeCategory, setActiveCategory] = useState<string>("all");
  const [faqOpen, setFaqOpen] = useState<string | null>(null);
  const [access, setAccess] = useState<{
    username: string;
    password: string;
    restore?: string | null;
    restored?: boolean;
  } | null>(null);
  const [provisioning, setProvisioning] = useState(false);
  const [loginHosts, setLoginHosts] = useState<string[]>([]);
  const [hotspotDns, setHotspotDns] = useState("");
  const [loginBaseURL, setLoginBaseURL] = useState<string | null>(null);
  const [captive, setCaptive] = useState<CaptiveState | null>(null);

  // Restore saved phone number from previous sessions
  useEffect(() => {
    try {
      const saved = localStorage.getItem(PHONE_STORAGE_KEY);
      if (saved && saved.length === 11) {
        setPhone(saved);
      }
    } catch {
      /* ignore private browsing */
    }
  }, []);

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
    let cancelled = false;
    (async () => {
      try {
        const [data, pm] = await Promise.all([
          fetchPackages(slug),
          fetchPaymentMethods(slug).catch(() => ({
            items: [] as PortalPaymentMethod[],
          })),
        ]);
        if (cancelled) return;
        setSite(data.site_name || "");
        setBranding(data.branding ?? null);
        setLoginHosts(data.hotspot_login_hosts ?? []);
        setHotspotDns(data.hotspot_dns_name ?? "");
        setLoginBaseURL(data.hotspot_login_base_url ?? null);
        const tabs = portalTabs(data.branding ?? null);
        setTab(tabs.defaultTab);
        setItems((data.items ?? []).filter((p) => p.active !== false));
        const m = pm.items ?? [];
        setMethods(m);
        setProvider(m[0]?.provider ?? "");
        setError(null);
      } catch (e) {
        if (cancelled) return;
        setSite("");
        setItems([]);
        setMethods([]);
        setError(
          e instanceof Error
            ? e.message
            : "Could not load plans for this hotspot. Please check your network connection.",
        );
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [slug]);

  // RFC 8908 state probe: when the captive ?mac= is present, ask whether this
  // device already has a live session ("seamless return"). Display only —
  // never gates redeem/buy flows.
  useEffect(() => {
    let cancelled = false;
    fetchCaptiveState(slug, mac || undefined)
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
  }, [slug, mac]);

  function phoneDigits(raw: string): string {
    return raw.replace(/\D/g, "").slice(0, 11);
  }

  const phoneClean = phoneDigits(phone);
  const phoneOk = phoneClean.length === 11 && phoneClean.startsWith("0");
  const phoneHint = !phoneTouched
    ? null
    : phoneClean.length === 0
      ? "Enter your 11-digit phone number."
      : !phoneClean.startsWith("0")
        ? "Number must start with 0 (e.g. 08012345678)."
        : phoneClean.length !== 11
          ? `${phoneClean.length} of 11 digits entered`
          : null;

  async function buy(pkg: PortalPackage) {
    if (methods.length === 0) {
      setError("Online payment is not enabled on this hotspot. Please use a voucher ticket.");
      setTab("voucher");
      return;
    }
    setPhoneTouched(true);
    const digits = phoneDigits(phone);
    if (digits.length !== 11 || !digits.startsWith("0")) {
      setError("Please enter a valid 11-digit Nigerian phone number (e.g. 08012345678).");
      return;
    }

    // Save phone for future convenience
    try {
      localStorage.setItem(PHONE_STORAGE_KEY, digits);
    } catch {
      /* ignore */
    }

    setBuying(pkg.id);
    setError(null);
    try {
      const intent = await createIntent({
        package_id: pkg.id,
        router_slug: slug,
        provider: provider || methods[0]?.provider,
        phone: digits,
        mac_address: mac || undefined,
        client_ip: clientIp || undefined,
        link_login: linkLogin || undefined,
        dst: dst || undefined,
        fulfillment,
      });
      const checkout = String(intent.checkout_url ?? intent.authorization_url ?? "");
      const next = `/p/${slug}/intent/${intent.id}${window.location.search || ""}`;
      if (checkout && !checkout.includes("/mock/")) {
        window.location.assign(checkout);
        return;
      }
      router.push(next);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Checkout initialization failed");
    } finally {
      setBuying(null);
    }
  }

  async function onVoucherSuccess(
    entitlementId: string,
    username?: string,
    password?: string,
    ready?: boolean,
    restored?: boolean,
    restoreToken?: string,
    code?: string,
  ) {
    // Auto-connect only after radcheck/radreply are committed. Early POST
    // to MikroTik while RADIUS is still empty yields Access-Reject (no internet).
    if (restoreToken) writeRestoreToken(slug, restoreToken);
    if (ready && username && password) {
      setAccess({ username, password, restore: restoreToken, restored });
      setError(null);
      return;
    }
    setProvisioning(true);
    setError(null);
    setAccess(null);
    for (let i = 0; i < 15; i++) {
      try {
        const body = await fetchHotspotLogin(entitlementId, {
          proofCode: code,
        });
        const user = body.hotspot_login?.username ?? body.username;
        const pass = body.hotspot_login?.password ?? body.password;
        if (user && pass) {
          if (body.restore_token) writeRestoreToken(slug, body.restore_token);
          setAccess({
            username: user,
            password: pass,
            restore: body.restore_token ?? restoreToken,
            restored,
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
    setError(
      "Voucher verified! Your access is finishing activation — please tap connect or retry in a moment.",
    );
  }

  const accent = portalAccent(branding?.primary_color || branding?.accent_color);
  const welcome = branding?.tagline?.trim() || branding?.welcome_message?.trim() || "High-speed Wi‑Fi at your fingertips.";
  const showChooser = methods.length > 1;
  const tabs = portalTabs(branding);
  const showLogo = branding?.show_logo !== false;

  // Compute package categories for filtering
  const categories = useMemo(() => {
    const set = new Set<string>();
    for (const item of items) {
      set.add(packageGroup(item).id);
    }
    return Array.from(set);
  }, [items]);

  const filteredGroups = useMemo(() => {
    const groups = groupPackages(items);
    if (activeCategory === "all") return groups;
    return groups.filter((g) => g.group.id === activeCategory);
  }, [items, activeCategory]);

  const featuredId = useMemo(() => {
    if (items.length >= 2) return items[1].id;
    return items[0]?.id;
  }, [items]);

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
        {!access && captive?.captive === false && (
          <div
            className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 rounded-2xl border bg-white/90 p-4 text-xs font-semibold text-slate-900 shadow-xs sm:text-sm"
            style={{ borderColor: `${accent}66` }}
            data-testid="captive-state-banner"
          >
            <div className="flex items-center gap-2.5 min-w-0">
              <span className="relative flex size-2 shrink-0">
                <span className="absolute inline-flex size-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                <span className="relative inline-flex size-2 rounded-full bg-emerald-500" />
              </span>
              <span className="truncate">{captiveBannerText(captive)}</span>
            </div>

            <Link
              href={`/p/${slug}/stats${typeof window !== "undefined" ? window.location.search : ""}`}
              className="inline-flex h-8 items-center justify-center gap-1.5 rounded-lg px-3 text-xs font-bold text-white shadow-2xs transition-all active:scale-95 shrink-0"
              style={{ backgroundColor: accent }}
            >
              <Activity className="size-3.5" />
              <span>View Data Stats</span>
            </Link>
          </div>
        )}

        {/* Connected Success Banner if access is granted */}
        {access && (
          <div className="space-y-3">
            <CredentialsCard
              title={access.restored ? "Session restored" : "You’re ready to go"}
              description={
                access.restored
                  ? "Connecting you on the router with your remaining time."
                  : "Connecting you on the router. Keep this page open until Wi-Fi starts."
              }
              username={access.username}
              password={access.password}
              restoreToken={access.restore}
              accent={accent}
              linkLogin={linkLogin || null}
              dst={dst || null}
              loginHosts={loginHosts}
              fallbackLogin={hotspotLoginFallback(hotspotDns, loginBaseURL)}
              autoConnect
            />
          </div>
        )}

        {/* Provisioning Loader */}
        {provisioning && (
          <div className="flex items-center gap-3 rounded-2xl border border-teal-200/80 bg-teal-50/70 p-4 text-sm font-semibold text-teal-900 shadow-xs">
            <Loader2 className="size-5 animate-spin text-teal-600" />
            <span>Activating your Wi‑Fi session…</span>
          </div>
        )}

        {!access && (
          <>
            <PortalTabStrip
              tab={tabs.showPlans ? tab : "voucher"}
              onChange={setTab}
              accent={accent}
              showPlans={tabs.showPlans}
            />

            {/* Tab 1: Redeem Voucher */}
            {(!tabs.showPlans || tab === "voucher") ? (
              <div className="overflow-hidden rounded-3xl border border-slate-200/80 bg-white p-5 shadow-sm">
                <VoucherRedeem
                  slug={slug}
                  mac={mac}
                  accent={accent}
                  onSuccess={(id, user, pass, ready, restored, token, code) =>
                    void onVoucherSuccess(id, user, pass, ready, restored, token, code)
                  }
                />
                <ResumeSession
                  mac={mac}
                  accent={accent}
                  onRestored={(user, pass, _ent, token) => {
                    writeRestoreToken(slug, token);
                    setAccess({
                      username: user,
                      password: pass,
                      restore: token,
                      restored: true,
                    });
                  }}
                />
              </div>
            ) : (
              /* Tab 2: Buy Plans */
              <div className="space-y-4">
                {/* Step 1: Customer Phone Number Input Card */}
                <div className="rounded-3xl border border-slate-200/80 bg-white p-4 sm:p-5 shadow-sm space-y-3">
                  <div className="flex items-center justify-between">
                    <Label htmlFor="phone" className="text-xs font-bold uppercase tracking-wider text-slate-700">
                      Your Phone Number
                    </Label>
                    <span className="text-[11px] font-medium text-slate-400">
                      For receipt & auto-connect
                    </span>
                  </div>

                  <div className="relative">
                    <Phone className="pointer-events-none absolute left-3.5 top-1/2 size-4 -translate-y-1/2 text-slate-400" />
                    <Input
                      id="phone"
                      type="tel"
                      inputMode="numeric"
                      autoComplete="tel-national"
                      maxLength={11}
                      placeholder="0801 234 5678"
                      value={phone}
                      onChange={(e) => {
                        setPhone(phoneDigits(e.target.value));
                        setError(null);
                      }}
                      onBlur={() => setPhoneTouched(true)}
                      aria-invalid={phoneTouched && !phoneOk}
                      aria-describedby="phone-hint"
                      className={cn(
                        "h-12 rounded-xl bg-slate-50/70 pl-10 font-mono text-base font-bold tracking-wider text-slate-900 transition-all shadow-2xs",
                        phoneTouched && !phoneOk
                          ? "border-red-400 bg-red-50/30 focus-visible:ring-red-300"
                          : phoneOk
                            ? "border-emerald-400 bg-emerald-50/30 focus-visible:ring-emerald-300"
                            : "border-slate-300",
                      )}
                      aria-required
                    />
                  </div>

                  <p
                    id="phone-hint"
                    className={cn(
                      "text-[11px] font-medium",
                      phoneHint ? "text-red-600 font-semibold" : "text-slate-500",
                    )}
                  >
                    {phoneHint || "11 digits (e.g. 08012345678). Used to deliver your session credentials."}
                  </p>
                </div>

                {/* Step 2: Fulfillment Mode (This Phone vs Buy as Voucher for Friend) */}
                <div className="grid grid-cols-2 gap-2">
                  <FulfillTile
                    active={fulfillment === "session"}
                    accent={accent}
                    icon={Smartphone}
                    title="For This Device"
                    hint="Connects phone automatically"
                    onClick={() => setFulfillment("session")}
                  />
                  <FulfillTile
                    active={fulfillment === "voucher"}
                    accent={accent}
                    icon={Ticket}
                    title="Buy as Voucher"
                    hint="Get code for another phone"
                    onClick={() => setFulfillment("voucher")}
                  />
                </div>

                {/* Optional Multi-Gateway Selector */}
                {showChooser && (
                  <div className="rounded-3xl border border-slate-200/80 bg-white p-4 shadow-sm space-y-2.5">
                    <Label className="text-xs font-bold uppercase tracking-wider text-slate-700">
                      Payment Method
                    </Label>
                    <div className="grid grid-cols-2 sm:grid-cols-3 gap-2">
                      {methods.map((m) => {
                        const selected = provider === m.provider;
                        return (
                          <button
                            key={m.provider}
                            type="button"
                            onClick={() => setProvider(m.provider)}
                            className={cn(
                              "flex h-11 items-center justify-center gap-2 rounded-xl border px-3 text-xs font-bold transition-all shadow-2xs",
                              selected
                                ? "border-transparent text-white shadow-xs"
                                : "border-slate-200 bg-slate-50/70 text-slate-700 hover:bg-slate-100",
                            )}
                            style={selected ? { backgroundColor: accent } : undefined}
                          >
                            <CreditCard className="size-3.5" />
                            <span>{m.label}</span>
                          </button>
                        );
                      })}
                    </div>
                  </div>
                )}

                {/* Error Banner */}
                {error && (
                  <div
                    role="alert"
                    className="flex items-start gap-2.5 rounded-2xl border border-red-200 bg-red-50 p-3.5 text-xs font-semibold text-red-900 shadow-xs"
                  >
                    <AlertCircle className="size-4 shrink-0 text-red-600 mt-0.5" />
                    <span>{error}</span>
                  </div>
                )}

                {/* Loading Skeleton */}
                {loading && (
                  <div className="space-y-3">
                    <div className="h-24 animate-pulse rounded-2xl bg-slate-200" />
                    <div className="h-24 animate-pulse rounded-2xl bg-slate-200" />
                    <div className="h-24 animate-pulse rounded-2xl bg-slate-200" />
                  </div>
                )}

                {/* Empty State */}
                {!loading && items.length === 0 && (
                  <div className="rounded-3xl border border-dashed border-slate-300 bg-white px-4 py-12 text-center shadow-sm">
                    <Wifi className="mx-auto size-8 text-slate-400 mb-2" />
                    <p className="text-sm font-bold text-slate-800">No active plans available</p>
                    <p className="mt-1 text-xs text-slate-500">
                      If you have a voucher ticket, you can redeem it directly.
                    </p>
                    <button
                      type="button"
                      className="mt-4 inline-flex items-center gap-1.5 text-xs font-bold underline"
                      style={{ color: accent }}
                      onClick={() => setTab("voucher")}
                    >
                      <Ticket className="size-3.5" />
                      <span>Enter Voucher Code</span>
                    </button>
                  </div>
                )}

                {/* Category Filtering Pills */}
                {!loading && items.length > 0 && categories.length > 1 && (
                  <div className="flex items-center gap-1.5 overflow-x-auto pb-1 no-scrollbar">
                    <button
                      type="button"
                      onClick={() => setActiveCategory("all")}
                      className={cn(
                        "rounded-full px-3 py-1 text-xs font-bold transition-all shadow-2xs shrink-0",
                        activeCategory === "all"
                          ? "bg-slate-900 text-white"
                          : "bg-white border border-slate-200 text-slate-600 hover:bg-slate-50",
                      )}
                    >
                      All Plans ({items.length})
                    </button>
                    {categories.map((catId) => (
                      <button
                        key={catId}
                        type="button"
                        onClick={() => setActiveCategory(catId)}
                        className={cn(
                          "rounded-full px-3 py-1 text-xs font-bold capitalize transition-all shadow-2xs shrink-0",
                          activeCategory === catId
                            ? "text-white shadow-xs"
                            : "bg-white border border-slate-200 text-slate-600 hover:bg-slate-50",
                        )}
                        style={activeCategory === catId ? { backgroundColor: accent } : undefined}
                      >
                        {catId}
                      </button>
                    ))}
                  </div>
                )}

                {/* Published Plans List */}
                {!loading && items.length > 0 && (
                  <div className="space-y-4">
                    {filteredGroups.map(({ group, items: pkgs }) => (
                      <section key={group.id} aria-labelledby={`pkg-${group.id}`}>
                        <div className="mb-2 flex items-center justify-between px-1">
                          <h3
                            id={`pkg-${group.id}`}
                            className="text-[11px] font-black uppercase tracking-[0.16em] text-slate-500"
                          >
                            {group.label} Plans
                          </h3>
                        </div>
                        <ul className="flex flex-col gap-2.5">
                          {pkgs.map((pkg) => (
                            <li key={pkg.id}>
                              <PackageCard
                                pkg={pkg}
                                buying={buying === pkg.id}
                                featured={pkg.id === featuredId}
                                accent={accent}
                                onBuy={buy}
                                disabled={methods.length === 0}
                                payLabel={
                                  !phoneOk
                                    ? "Enter phone to pay"
                                    : fulfillment === "voucher"
                                      ? "Buy as Voucher"
                                      : "Pay & Connect"
                                }
                              />
                            </li>
                          ))}
                        </ul>
                      </section>
                    ))}
                  </div>
                )}
              </div>
            )}
          </>
        )}

        {/* Attendant & Support Card */}
        {!loading && (
          <ContactHelp
            accent={accent}
            siteName={site}
            phone={branding?.support_phone}
            whatsapp={branding?.support_whatsapp}
          />
        )}

        {/* Self-Service FAQ Accordion */}
        <FAQAccordion
          openId={faqOpen}
          onToggle={(id) => setFaqOpen((prev) => (prev === id ? null : id))}
        />

        {/* Social Links Footer */}
        <SocialFooter
          whatsapp={branding?.support_whatsapp}
          facebook={branding?.facebook_url}
          instagram={branding?.instagram_url}
          tiktok={branding?.tiktok_url}
          x={branding?.x_url}
          website={branding?.website_url}
        />
      </div>
    </PortalChrome>
  );
}

function FulfillTile({
  active,
  accent,
  icon: Icon,
  title,
  hint,
  onClick,
}: {
  active: boolean;
  accent: string;
  icon: ComponentType<{ className?: string }>;
  title: string;
  hint: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        "flex min-h-[72px] flex-col justify-center rounded-2xl border p-3 text-left transition-all duration-150 shadow-2xs",
        active
          ? "text-white shadow-xs border-transparent"
          : "border-slate-200/90 bg-white text-slate-800 hover:bg-slate-50",
      )}
      style={active ? { backgroundColor: accent } : undefined}
    >
      <div className="flex items-center gap-1.5">
        <Icon className={cn("size-4", active ? "text-white" : "text-slate-500")} />
        <span className="text-xs sm:text-sm font-bold tracking-tight">{title}</span>
      </div>
      <p className={cn("mt-1 text-[10px] sm:text-[11px] leading-tight", active ? "text-white/85" : "text-slate-500")}>
        {hint}
      </p>
    </button>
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

function prettyPhone(raw: string): string {
  const d = raw.replace(/\D/g, "");
  if (d.length === 11) return `${d.slice(0, 4)} ${d.slice(4, 7)} ${d.slice(7)}`;
  if (d.length === 13 && d.startsWith("234")) {
    return `0${d.slice(3, 6)} ${d.slice(6, 9)} ${d.slice(9)}`;
  }
  return raw.trim();
}

function toWhatsAppHref(raw: string, siteName?: string): string {
  const d = raw.replace(/\D/g, "");
  const n = d.length === 11 && d.startsWith("0") ? `234${d.slice(1)}` : d;
  const msg = siteName
    ? `Hello, I am at ${siteName} Wi-Fi hotspot and need assistance with my internet connection.`
    : "Hello, I am connecting to your Wi-Fi hotspot and need assistance.";
  return `https://wa.me/${n}?text=${encodeURIComponent(msg)}`;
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
      <div className="rounded-2xl border border-dashed border-slate-200 bg-white p-4 text-center text-xs text-slate-500">
        <HeadphonesIcon className="mx-auto mb-1 size-4 text-slate-400" />
        <span>Need a paper voucher or help? Ask the attendant at the counter.</span>
      </div>
    );
  }
  const tel = display.replace(/\s+/g, "");
  return (
    <div className="overflow-hidden rounded-3xl border border-slate-200/80 bg-white p-4 sm:p-5 shadow-sm">
      <div className="flex items-center justify-between">
        <p className="text-[11px] font-black uppercase tracking-[0.14em] text-slate-500">
          Need Help or Voucher?
        </p>
        <span className="inline-flex items-center gap-1 rounded-full bg-slate-100 px-2 py-0.5 text-[10px] font-bold text-slate-600">
          <HeadphonesIcon className="size-2.5" />
          Attendant Desk
        </span>
      </div>
      <p className="mt-1.5 text-xs sm:text-sm leading-relaxed text-slate-600">
        No bank card? Call or message our venue attendant to purchase a cash voucher.
      </p>

      <div className="mt-3.5 grid grid-cols-2 gap-2">
        <a
          href={`tel:${tel}`}
          className="inline-flex h-11 items-center justify-center gap-2 rounded-xl border border-slate-300 bg-white text-xs sm:text-sm font-bold text-slate-800 shadow-2xs hover:bg-slate-50 transition-all"
        >
          <Phone className="size-3.5" style={{ color: accent }} />
          <span>Call Attendant</span>
        </a>
        {whatsapp ? (
          <a
            href={toWhatsAppHref(whatsapp, siteName)}
            target="_blank"
            rel="noreferrer"
            className="inline-flex h-11 items-center justify-center gap-2 rounded-xl bg-[#25D366] text-xs sm:text-sm font-bold text-white shadow-2xs hover:bg-[#20bd5a] transition-all"
          >
            <WhatsAppMark />
            <span>WhatsApp</span>
          </a>
        ) : (
          <a
            href={`sms:${tel}?body=${encodeURIComponent("Please send me a Wi-Fi voucher code")}`}
            className="inline-flex h-11 items-center justify-center gap-2 rounded-xl border border-slate-300 bg-white text-xs sm:text-sm font-bold text-slate-800 shadow-2xs hover:bg-slate-50 transition-all"
          >
            <span>SMS Message</span>
          </a>
        )}
      </div>
    </div>
  );
}

function FAQAccordion({
  openId,
  onToggle,
}: {
  openId: string | null;
  onToggle: (id: string) => void;
}) {
  const faqs = [
    {
      id: "connect",
      q: "How do I connect after paying?",
      a: "Once your payment completes, your browser will immediately redirect to the connection screen. Tap 'Connect to Internet' or wait for auto-connect to start browsing.",
    },
    {
      id: "devices",
      q: "Can I use my plan on multiple devices?",
      a: "Plans with multi-device support allow you to log in on laptops or tablets using your generated username and password.",
    },
    {
      id: "voucher",
      q: "How do paper vouchers work?",
      a: "Purchase a scratch card or receipt from the attendant, switch to the 'Redeem Voucher' tab above, and enter your 10-character code.",
    },
  ];

  return (
    <div className="overflow-hidden rounded-3xl border border-slate-200/80 bg-white p-4 shadow-sm space-y-2">
      <div className="flex items-center gap-1.5 pb-1">
        <HelpCircle className="size-4 text-slate-400" />
        <h4 className="text-xs font-bold uppercase tracking-wider text-slate-700">
          Frequently Asked Questions
        </h4>
      </div>
      <div className="divide-y divide-slate-100">
        {faqs.map((faq) => {
          const isOpen = openId === faq.id;
          return (
            <div key={faq.id} className="py-2">
              <button
                type="button"
                onClick={() => onToggle(faq.id)}
                className="flex w-full items-center justify-between text-left text-xs font-bold text-slate-800 hover:text-slate-950"
              >
                <span>{faq.q}</span>
                <ChevronDown
                  className={cn(
                    "size-3.5 text-slate-400 transition-transform duration-200",
                    isOpen && "rotate-180",
                  )}
                />
              </button>
              {isOpen && (
                <p className="mt-1.5 text-xs leading-relaxed text-slate-500 pl-0.5">
                  {faq.a}
                </p>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}

function SocialFooter({
  whatsapp,
  facebook,
  instagram,
  tiktok,
  x,
  website,
}: {
  whatsapp?: string | null;
  facebook?: string | null;
  instagram?: string | null;
  tiktok?: string | null;
  x?: string | null;
  website?: string | null;
}) {
  const socials = [
    whatsapp
      ? {
          href: toWhatsAppHref(whatsapp),
          label: "WhatsApp",
          icon: <WhatsAppMark />,
        }
      : null,
    facebook
      ? { href: facebook, label: "Facebook", icon: <FacebookMark /> }
      : null,
    instagram
      ? { href: instagram, label: "Instagram", icon: <InstagramMark /> }
      : null,
    tiktok
      ? { href: tiktok, label: "TikTok", icon: <TikTokMark /> }
      : null,
    x ? { href: x, label: "X", icon: <XMark /> } : null,
    website
      ? {
          href: website,
          label: "Website",
          icon: <Globe className="size-4 text-slate-700" />,
        }
      : null,
  ].filter(Boolean) as { href: string; label: string; icon: ReactNode }[];

  if (socials.length === 0) return null;
  return (
    <nav aria-label="Venue Social Links" className="flex items-center justify-center gap-2.5 pt-2">
      {socials.map((s) => (
        <a
          key={s.label}
          href={s.href}
          target="_blank"
          rel="noreferrer"
          aria-label={s.label}
          className="flex size-10 items-center justify-center rounded-full border border-slate-200 bg-white shadow-2xs hover:bg-slate-50 transition-all"
        >
          {s.icon}
        </a>
      ))}
    </nav>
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

function FacebookMark() {
  return (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden>
      <path
        fill="#1877F2"
        d="M24 12.07C24 5.41 18.63 0 12 0S0 5.41 0 12.07C0 18.1 4.39 23.09 10.13 24v-8.44H7.08v-3.49h3.05V9.41c0-3.03 1.79-4.7 4.53-4.7 1.31 0 2.68.24 2.68.24v2.97h-1.51c-1.49 0-1.95.93-1.95 1.89v2.27h3.32l-.53 3.49h-2.79V24C19.61 23.09 24 18.1 24 12.07Z"
      />
    </svg>
  );
}

function InstagramMark() {
  return (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden>
      <linearGradient id="ig" x1="0" y1="24" x2="24" y2="0">
        <stop stopColor="#f9ce34" />
        <stop offset=".5" stopColor="#ee2a7b" />
        <stop offset="1" stopColor="#6228d7" />
      </linearGradient>
      <path
        fill="url(#ig)"
        d="M12 2.16c3.2 0 3.58.01 4.85.07 3.25.15 4.77 1.69 4.92 4.92.06 1.27.07 1.65.07 4.85s-.01 3.58-.07 4.85c-.15 3.23-1.66 4.77-4.92 4.92-1.27.06-1.64.07-4.85.07s-3.58-.01-4.85-.07c-3.26-.15-4.77-1.7-4.92-4.92-.06-1.27-.07-1.64-.07-4.85s.01-3.58.07-4.85C2.38 3.92 3.9 2.38 7.15 2.23 8.42 2.17 8.8 2.16 12 2.16Zm0-2.16C8.74 0 8.33.01 7.05.07 2.7.27.27 2.69.07 7.05.01 8.33 0 8.74 0 12s.01 3.67.07 4.95c.2 4.36 2.62 6.78 6.98 6.98C8.33 23.99 8.74 24 12 24s3.67-.01 4.95-.07c4.35-.2 6.78-2.62 6.98-6.98.06-1.28.07-1.69.07-4.95s-.01-3.67-.07-4.95C23.73 2.69 21.31.27 16.95.07 15.67.01 15.26 0 12 0Z"
      />
      <circle cx="12" cy="12" r="3.2" fill="#fff" />
    </svg>
  );
}

function TikTokMark() {
  return (
    <svg viewBox="0 0 24 24" className="size-4 fill-slate-900" aria-hidden>
      <path d="M19.59 6.69a4.83 4.83 0 0 1-3.77-4.25V2h-3.45v13.67a2.89 2.89 0 0 1-5.2 1.74 2.89 2.89 0 0 1 2.31-4.64c.29 0 .58.04.85.12V9.38a6.33 6.33 0 0 0-.85-.06A6.34 6.34 0 0 0 3.14 15.7a6.34 6.34 0 0 0 10.82 4.48c.32-.32.6-.68.82-1.07V10.7a8.27 8.27 0 0 0 4.81 1.54v-3.45a4.84 4.84 0 0 1-.8-.1c-.39-.1-.78-.27-1.18-.5Z" />
    </svg>
  );
}

function XMark() {
  return (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden>
      <path
        fill="#111"
        d="M18.9 1.5h3.4l-7.4 8.5L24 22.5h-7.4l-5.8-7.6-6.6 7.6H.8l7.9-9.1L0 1.5h7.6l5.3 7 6-7Zm-1.2 18.9h1.9L6.4 3.4H4.4l13.3 17Z"
      />
    </svg>
  );
}
