"use client";

import Link from "next/link";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import {
  ArrowLeft,
  ChevronDown,
  Loader2,
  RefreshCw,
  Ticket,
  Wifi,
} from "lucide-react";
import {
  createIntent,
  fetchPackages,
  fetchPaymentMethods,
  type PortalBranding,
  type PortalPackage,
  type PortalPaymentMethod,
} from "@/lib/api";
import {
  groupPackages,
  PackageCard,
} from "@/components/portal/package-card";
import {
  PortalChrome,
  portalAccent,
} from "@/components/portal/portal-chrome";
import { SocialFooter } from "@/components/portal/social-footer";
import { trackPortalEvent } from "@/lib/portal-telemetry";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
} from "@/components/ui/sheet";
import { cn } from "@/lib/utils";

/** Same splash/QR params the voucher page carries — checkout needs them too. */
const CARRY_PARAMS = ["mac", "ip", "link-login", "dst", "link-orig"] as const;

const PHONE_STORAGE_KEY = "syntropy_portal_phone";

function phoneDigits(raw: string): string {
  return raw.replace(/\D/g, "").slice(0, 11);
}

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

  const [site, setSite] = useState("");
  const [branding, setBranding] = useState<PortalBranding | null>(null);
  const [items, setItems] = useState<PortalPackage[]>([]);
  const [methods, setMethods] = useState<PortalPaymentMethod[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState(false);
  const [retryKey, setRetryKey] = useState(0);

  // Step 2 sheet state
  const [selected, setSelected] = useState<PortalPackage | null>(null);
  const [phone, setPhone] = useState("");
  const [phoneTouched, setPhoneTouched] = useState(false);
  const [fulfillment, setFulfillment] = useState<"session" | "voucher">("session");
  const [provider, setProvider] = useState("");
  const [promoOpen, setPromoOpen] = useState(false);
  const [promoCode, setPromoCode] = useState("");
  const [buying, setBuying] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [showAll, setShowAll] = useState(false);

  useEffect(() => {
    try {
      const saved = localStorage.getItem(PHONE_STORAGE_KEY);
      if (saved && saved.length === 11) setPhone(saved);
    } catch {
      /* private browsing */
    }
  }, []);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      setLoading(true);
      setLoadError(false);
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
        setItems(
          (data.items ?? [])
            .filter((p) => p.active !== false)
            .sort((a, b) => a.duration_sec - b.duration_sec || a.price_kobo - b.price_kobo),
        );
        const m = pm.items ?? [];
        setMethods(m);
        setProvider(m[0]?.provider ?? "");
      } catch {
        if (cancelled) return;
        setLoadError(true);
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [slug, retryKey]);

  const groups = useMemo(() => groupPackages(items), [items]);

  const visibleGroups = useMemo(() => {
    if (showAll) return groups;
    // Show the cheapest (first) group, capped at 3 cards total.
    const out: typeof groups = [];
    let count = 0;
    for (const g of groups) {
      if (count >= 3) break;
      const take = g.items.slice(0, 3 - count);
      out.push({ ...g, items: take });
      count += take.length;
    }
    return out;
  }, [groups, showAll]);

  const hiddenCount = items.length - visibleGroups.reduce((n, g) => n + g.items.length, 0);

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

  function openSheet(pkg: PortalPackage) {
    if (methods.length === 0) {
      setError(
        "Online payment isn't enabled here yet. Ask the counter for a voucher ticket.",
      );
      return;
    }
    trackPortalEvent("plan_selected", { slug, package_id: pkg.id });
    setSelected(pkg);
    setError(null);
  }

  async function pay() {
    if (!selected) return;
    setPhoneTouched(true);
    const digits = phoneDigits(phone);
    if (digits.length !== 11 || !digits.startsWith("0")) return;
    trackPortalEvent("step2_completed", {
      slug,
      package_id: selected.id,
      fulfillment,
      has_promo: Boolean(promoCode.trim()),
    });
    try {
      localStorage.setItem(PHONE_STORAGE_KEY, digits);
    } catch {
      /* ignore */
    }
    setBuying(selected.id);
    setError(null);
    try {
      const intent = await createIntent({
        package_id: selected.id,
        router_slug: slug,
        provider: provider || methods[0]?.provider,
        phone: digits,
        mac_address: mac || undefined,
        client_ip: clientIp || undefined,
        link_login: linkLogin || undefined,
        dst: dst || undefined,
        fulfillment,
        promo_code: promoCode.trim() || undefined,
      });
      const next = `/p/${slug}/intent/${intent.id}${window.location.search || ""}`;
      const checkout = String(intent.checkout_url ?? intent.authorization_url ?? "");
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

  const accent = portalAccent(branding?.primary_color || branding?.accent_color);
  const welcome =
    branding?.tagline?.trim() ||
    branding?.welcome_message?.trim() ||
    "High-speed Wi‑Fi at your fingertips.";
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
      title="Buy a Wi‑Fi plan"
      subtitle={welcome}
      showNdpaBadge={branding?.show_ndpa_badge !== false}
    >
      <div className="space-y-4">
        {/* Visible, reversible escape back to the voucher screen */}
        <Link
          href={voucherHref}
          className="inline-flex min-h-11 items-center gap-1.5 text-sm font-semibold text-muted-foreground hover:text-foreground transition-colors"
        >
          <ArrowLeft className="size-4" aria-hidden />
          <span>Enter voucher code</span>
        </Link>

        {error && !selected && (
          <div
            role="alert"
            className="rounded-none border border-destructive/30 bg-destructive/5 p-3.5 text-[13px] font-medium text-destructive shadow-xs"
          >
            {error}
          </div>
        )}

        {loading ? (
          <div className="space-y-3" aria-hidden>
            {[0, 1, 2].map((i) => (
              <div
                key={i}
                className="h-36 rounded-none border border-border bg-card animate-pulse motion-reduce:animate-none"
              />
            ))}
          </div>
        ) : loadError ? (
          <div className="rounded-none border border-border bg-card p-6 text-center space-y-4 shadow-xs">
            <p className="text-sm font-medium text-foreground">
              Couldn't load plans. Check your connection.
            </p>
            <Button
              type="button"
              onClick={() => setRetryKey((k) => k + 1)}
              className="h-11 rounded-none bg-primary text-primary-foreground text-xs font-bold uppercase tracking-widest"
            >
              <RefreshCw className="size-3.5 mr-1.5" aria-hidden />
              Retry
            </Button>
          </div>
        ) : items.length === 0 ? (
          <div className="rounded-none border border-border bg-card p-6 text-center space-y-2 shadow-xs">
            <Ticket className="mx-auto size-6 text-muted-foreground" aria-hidden />
            <p className="text-sm font-bold text-foreground">
              No plans are on sale here right now.
            </p>
            <p className="text-[13px] text-muted-foreground">
              Ask the counter for a voucher ticket.
            </p>
            <Link
              href={voucherHref}
              className="inline-flex min-h-11 items-center text-sm font-semibold text-foreground underline underline-offset-4"
            >
              Enter voucher code
            </Link>
          </div>
        ) : (
          <div className="space-y-4">
            {methods.length === 0 && (
              <div
                role="status"
                className="rounded-none border border-border bg-muted/70 p-3.5 text-[13px] font-medium text-foreground shadow-xs"
              >
                Online payment isn't enabled here yet. Ask the counter for a voucher
                ticket.
              </div>
            )}

            {visibleGroups.map((g) => (
              <section key={g.group.id} className="space-y-2">
                <h2 className="text-xs font-bold uppercase tracking-widest text-muted-foreground">
                  {g.group.label}
                </h2>
                <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                  {g.items.map((pkg) => (
                    <PackageCard
                      key={pkg.id}
                      pkg={pkg}
                      buying={buying === pkg.id}
                      accent={accent}
                      onBuy={openSheet}
                      disabled={methods.length === 0}
                      payLabel="Pay & connect"
                    />
                  ))}
                </div>
              </section>
            ))}

            {hiddenCount > 0 && !showAll && (
              <button
                type="button"
                onClick={() => setShowAll(true)}
                className="flex w-full min-h-11 items-center justify-center gap-1.5 rounded-none border border-border bg-card text-xs font-bold uppercase tracking-widest text-foreground hover:bg-muted/40 transition-colors"
              >
                <ChevronDown className="size-3.5" aria-hidden />
                <span>Show all ({items.length} plans)</span>
              </button>
            )}
          </div>
        )}

        {/* Multi-device answer — the one question buying raises beyond price */}
        {!loading && !loadError && items.length > 0 && (
          <div className="rounded-none border border-border bg-card p-4 text-[13px] leading-relaxed text-muted-foreground space-y-1 shadow-xs">
            <p className="font-bold uppercase tracking-wider text-foreground">
              Can I use it on more than one device?
            </p>
            <p>
              Each plan shows how many devices it allows. One code per device — buy a
              plan &ldquo;as a voucher&rdquo; to hand a code to someone else.
            </p>
          </div>
        )}

        <SocialFooter
          whatsapp={branding?.support_whatsapp}
          facebook={branding?.facebook_url}
          instagram={branding?.instagram_url}
          tiktok={branding?.tiktok_url}
          x={branding?.x_url}
          website={branding?.website_url}
        />
      </div>

      {/* Step 2 — single sheet: phone → delivery → method → promo → pay */}
      <Sheet
        open={Boolean(selected)}
        onOpenChange={(open) => {
          if (!open) {
            setSelected(null);
            setError(null);
            setPromoOpen(false);
          }
        }}
      >
        <SheetContent
          side="bottom"
          className="max-h-[92dvh] gap-0 overflow-y-auto rounded-t-none border-t border-border bg-card p-0 sm:max-w-none"
        >
          <div className="px-6 pt-6 pb-2 space-y-1">
            <SheetTitle className="text-base font-bold uppercase tracking-wider">
              {selected?.name}
            </SheetTitle>
            <SheetDescription className="text-[13px]">
              Enter your phone number to receive the credentials by SMS and WhatsApp.
            </SheetDescription>
          </div>

          <div className="space-y-5 px-6 pb-8 pt-4">
            <div className="space-y-2">
              <label
                htmlFor="buy-phone"
                className="block text-xs font-bold tracking-widest uppercase text-foreground"
              >
                Phone number
              </label>
              <input
                id="buy-phone"
                type="tel"
                inputMode="numeric"
                autoComplete="tel-national"
                maxLength={11}
                placeholder="08012345678"
                value={phone}
                onChange={(e) => {
                  setPhone(phoneDigits(e.target.value));
                  setError(null);
                }}
                onBlur={() => setPhoneTouched(true)}
                aria-invalid={phoneTouched && !phoneOk}
                aria-describedby="buy-phone-hint"
                className="h-12 w-full border-0 border-b border-border bg-transparent px-0 py-2.5 text-base font-mono tracking-widest text-foreground rounded-none shadow-none focus:border-foreground focus:outline-none transition-colors"
              />
              <p
                id="buy-phone-hint"
                className={cn(
                  "text-[13px]",
                  phoneHint ? "font-medium text-destructive" : "text-muted-foreground",
                )}
              >
                {phoneHint || "Receipt and session restore go to this number."}
              </p>
            </div>

            <fieldset className="space-y-2">
              <legend className="text-xs font-bold tracking-widest uppercase text-foreground">
                How do you want it?
              </legend>
              <div className="grid grid-cols-2 gap-2">
                {(
                  [
                    ["session", "This device", "Connects right here, right now."],
                    ["voucher", "As a voucher", "A code you can share or sell."],
                  ] as const
                ).map(([id, label, note]) => (
                  <button
                    key={id}
                    type="button"
                    onClick={() => setFulfillment(id)}
                    aria-pressed={fulfillment === id}
                    className={cn(
                      "flex min-h-11 flex-col items-start gap-0.5 rounded-none border p-3 text-left transition-colors",
                      fulfillment === id
                        ? "border-foreground bg-muted/60 ring-1 ring-foreground"
                        : "border-border bg-card hover:bg-muted/40",
                    )}
                  >
                    <span className="text-xs font-bold uppercase tracking-wider text-foreground">
                      {label}
                    </span>
                    <span className="text-[11px] text-muted-foreground">{note}</span>
                  </button>
                ))}
              </div>
            </fieldset>

            {methods.length > 1 && (
              <div className="space-y-2">
                <p className="text-xs font-bold tracking-widest uppercase text-foreground">
                  Pay with
                </p>
                <div className="flex flex-wrap gap-2">
                  {methods.map((m) => (
                    <button
                      key={m.provider}
                      type="button"
                      onClick={() => setProvider(m.provider)}
                      aria-pressed={provider === m.provider}
                      className={cn(
                        "min-h-11 rounded-none border px-4 text-xs font-bold uppercase tracking-wider transition-colors",
                        provider === m.provider
                          ? "border-foreground bg-muted/60 text-foreground ring-1 ring-foreground"
                          : "border-border bg-card text-muted-foreground hover:text-foreground",
                      )}
                    >
                      {m.label}
                    </button>
                  ))}
                </div>
              </div>
            )}

            {!promoOpen ? (
              <button
                type="button"
                onClick={() => setPromoOpen(true)}
                aria-expanded={false}
                className="inline-flex min-h-11 items-center gap-1.5 text-sm font-semibold text-muted-foreground hover:text-foreground transition-colors"
              >
                <ChevronDown className="size-4" aria-hidden />
                <span>Have a promo code? Add it</span>
              </button>
            ) : (
              <div className="space-y-2">
                <label
                  htmlFor="buy-promo"
                  className="block text-xs font-bold tracking-widest uppercase text-foreground"
                >
                  Promo code
                </label>
                <input
                  id="buy-promo"
                  type="text"
                  autoCapitalize="characters"
                  spellCheck={false}
                  value={promoCode}
                  onChange={(e) => setPromoCode(e.target.value.toUpperCase())}
                  placeholder="OPTIONAL"
                  className="h-11 w-full border-0 border-b border-border bg-transparent px-0 py-2 text-base font-mono tracking-widest uppercase text-foreground rounded-none shadow-none focus:border-foreground focus:outline-none"
                />
              </div>
            )}

            {error && (
              <div
                role="alert"
                className="rounded-none border border-destructive/30 bg-destructive/5 p-3.5 text-[13px] font-medium text-destructive"
              >
                {error}
              </div>
            )}

            <div className="space-y-2 pt-1">
              <Button
                type="button"
                onClick={() => void pay()}
                disabled={!phoneOk || buying !== null}
                className="h-12 w-full rounded-none bg-primary text-primary-foreground text-sm font-bold uppercase tracking-widest"
              >
                {buying ? (
                  <>
                    <Loader2 className="size-4 animate-spin mr-1.5" aria-hidden />
                    <span>Preparing checkout…</span>
                  </>
                ) : (
                  <>
                    <Wifi className="size-4 mr-1.5" aria-hidden />
                    <span>Pay now</span>
                  </>
                )}
              </Button>
              <button
                type="button"
                onClick={() => setSelected(null)}
                className="flex min-h-11 w-full items-center justify-center text-sm font-semibold text-muted-foreground hover:text-foreground transition-colors"
              >
                Cancel
              </button>
            </div>
          </div>
        </SheetContent>
      </Sheet>
    </PortalChrome>
  );
}
