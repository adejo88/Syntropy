"use client";

import { useParams, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState, type ComponentType, type ReactNode } from "react";
import {
  CreditCard,
  HeadphonesIcon,
  Loader2,
  Phone,
  Ticket,
  Wifi,
} from "lucide-react";
import {
  createIntent,
  fetchHotspotLogin,
  fetchPackages,
  fetchPaymentMethods,
  type PortalBranding,
  type PortalPackage,
  type PortalPaymentMethod,
} from "@/lib/api";
import { groupPackages, PackageCard } from "@/components/portal/package-card";
import { VoucherRedeem } from "@/components/portal/voucher-redeem";
import { CredentialsCard } from "@/components/portal/credentials-card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { cn } from "@/lib/utils";

type Tab = "plans" | "voucher";
const DEFAULT_ACCENT = "#0f766e";

export default function PortalPackagesPage() {
  const params = useParams<{ slug: string }>();
  const search = useSearchParams();
  const router = useRouter();
  const slug = params.slug;

  const mac = search.get("mac") || "";
  const clientIp = search.get("ip") || "";
  const linkLogin = search.get("link-login") || "";

  const [site, setSite] = useState("");
  const [branding, setBranding] = useState<PortalBranding | null>(null);
  const [items, setItems] = useState<PortalPackage[]>([]);
  const [methods, setMethods] = useState<PortalPaymentMethod[]>([]);
  const [provider, setProvider] = useState("");
  const [fulfillment, setFulfillment] = useState<"session" | "voucher">(
    "session",
  );
  const [phone, setPhone] = useState("");
  const [phoneTouched, setPhoneTouched] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [buying, setBuying] = useState<string | null>(null);
  const [tab, setTab] = useState<Tab>("plans");
  const [access, setAccess] = useState<{
    username: string;
    password: string;
    restore?: string | null;
  } | null>(null);
  const [provisioning, setProvisioning] = useState(false);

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
            : "Could not load plans for this hotspot",
        );
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [slug]);

  function phoneDigits(raw: string): string {
    return raw.replace(/\D/g, "").slice(0, 11);
  }

  const phoneOk = phoneDigits(phone).length === 11 && phoneDigits(phone).startsWith("0");
  const phoneHint = !phoneTouched
    ? null
    : phoneDigits(phone).length === 0
      ? "Enter your 11-digit phone number."
      : !phoneDigits(phone).startsWith("0")
        ? "Number must start with 0 (for example 08012345678)."
        : phoneDigits(phone).length !== 11
          ? `${phoneDigits(phone).length} of 11 digits`
          : null;

  async function buy(pkg: PortalPackage) {
    if (methods.length === 0) {
      setError(
        "Payments are not set up. Use a voucher, or ask the attendant.",
      );
      setTab("voucher");
      return;
    }
    setPhoneTouched(true);
    const digits = phoneDigits(phone);
    if (digits.length !== 11 || !digits.startsWith("0")) {
      setError("Enter an 11-digit phone number like 08012345678.");
      return;
    }
    setBuying(pkg.id);
    setError(null);
    try {
      const intent = await createIntent({
        package_id: pkg.id,
        router_slug: slug,
        provider: provider || methods[0]?.provider,
        phone,
        mac_address: mac || undefined,
        client_ip: clientIp || undefined,
        link_login: linkLogin || undefined,
        fulfillment,
      });
      const checkout = String(
        intent.checkout_url ?? intent.authorization_url ?? "",
      );
      const next = `/p/${slug}/intent/${intent.id}${window.location.search || ""}`;
      if (checkout && !checkout.includes("/mock/")) {
        window.location.assign(checkout);
        return;
      }
      router.push(next);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Checkout failed");
    } finally {
      setBuying(null);
    }
  }

  async function onVoucherSuccess(
    entitlementId: string,
    username?: string,
    password?: string,
  ) {
    if (username && password) {
      setAccess({ username, password });
      setError(null);
      return;
    }
    setProvisioning(true);
    setError(null);
    setAccess(null);
    for (let i = 0; i < 15; i++) {
      try {
        const body = await fetchHotspotLogin(entitlementId);
        const user = body.hotspot_login?.username ?? body.username;
        const pass = body.hotspot_login?.password ?? body.password;
        if (user && pass) {
          setAccess({
            username: user,
            password: pass,
            restore: body.restore_token,
          });
          setProvisioning(false);
          return;
        }
      } catch {
        /* retry */
      }
      await new Promise((r) => setTimeout(r, 1200));
    }
    setProvisioning(false);
    setError(
      "Voucher accepted. Access is still activating — wait a moment and open the hotspot login again.",
    );
  }

  const accent = branding?.primary_color || DEFAULT_ACCENT;
  const welcome =
    branding?.welcome_message || "Buy a plan or enter a voucher code.";
  const showChooser = methods.length > 1;
  const featuredId = useMemo(() => {
    if (items.length >= 2) return items[1].id;
    return items[0]?.id;
  }, [items]);

  return (
    <div className="min-h-dvh bg-[#fafafa] text-zinc-900 antialiased">
      <header
        className="sticky top-0 z-10 border-b border-black/5 text-white"
        style={{ backgroundColor: accent }}
      >
        <div className="mx-auto flex max-w-md items-center gap-3 px-4 py-4">
          <div className="flex size-11 shrink-0 items-center justify-center rounded-xl bg-white/15">
            {branding?.logo_url ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img src={branding.logo_url} alt="" className="size-8 object-contain" />
            ) : (
              <Wifi className="size-5 text-white" aria-hidden />
            )}
          </div>
          <div className="min-w-0">
            <p className="text-[10px] font-bold uppercase tracking-[0.2em] text-white/75">
              Free Wi‑Fi
            </p>
            <h1 className="truncate text-lg font-bold leading-tight">
              {site || "Get online"}
            </h1>
          </div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-md px-4 pb-16 pt-5">
        <p className="text-[15px] leading-relaxed text-zinc-600">{welcome}</p>

        {!loading && (
          <div className="mt-4">
            <ContactHelp
              accent={accent}
              phone={branding?.support_phone}
              whatsapp={branding?.support_whatsapp}
            />
          </div>
        )}

        {access && (
          <div className="mt-5 space-y-3">
            <CredentialsCard
              title="You’re online"
              description="Tap Connect to finish on the router, or use the username/password below."
              username={access.username}
              password={access.password}
              restoreToken={access.restore}
              accent={accent}
              linkLogin={linkLogin || null}
            />
          </div>
        )}

        {provisioning && (
          <div className="mt-5 flex items-center gap-2 rounded-xl border border-zinc-200 bg-white px-4 py-3 text-sm">
            <Loader2 className="size-4 animate-spin" style={{ color: accent }} />
            Activating access…
          </div>
        )}

        {!access && (
          <>
            <div
              className="mt-5 grid grid-cols-2 gap-1 rounded-2xl bg-zinc-200/80 p-1"
              role="tablist"
            >
              <TabButton
                active={tab === "plans"}
                onClick={() => setTab("plans")}
                accent={accent}
                icon={CreditCard}
                label="Buy plan"
              />
              <TabButton
                active={tab === "voucher"}
                onClick={() => setTab("voucher")}
                accent={accent}
                icon={Ticket}
                label="Voucher"
              />
            </div>

            <div className="mt-5">
              {tab === "voucher" ? (
                <div className="rounded-2xl border border-zinc-200 bg-white p-5 shadow-sm">
                  <VoucherRedeem
                    slug={slug}
                    accent={accent}
                    onSuccess={(id, user, pass) => void onVoucherSuccess(id, user, pass)}
                  />
                </div>
              ) : (
                <div className="space-y-4">
                  <div className="space-y-2 rounded-2xl border border-zinc-200 bg-white p-4 shadow-sm">
                    <Label htmlFor="phone" className="text-sm font-semibold text-zinc-800">
                      Your phone
                    </Label>
                    <div className="relative">
                      <Phone className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-zinc-400" />
                      <Input
                        id="phone"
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
                        aria-describedby="phone-hint"
                        className={cn(
                          "h-12 rounded-xl bg-white pl-10 font-mono text-base tracking-wide",
                          phoneTouched && !phoneOk
                            ? "border-red-400 focus-visible:ring-red-300"
                            : phoneOk
                              ? "border-emerald-400"
                              : "border-zinc-200",
                        )}
                        aria-required
                      />
                    </div>
                    <p
                      id="phone-hint"
                      className={cn(
                        "text-xs",
                        phoneHint ? "font-medium text-red-600" : "text-zinc-500",
                      )}
                    >
                      {phoneHint || "Exactly 11 digits. Example: 08012345678"}
                    </p>
                  </div>

                  <div className="grid grid-cols-2 gap-2">
                    <FulfillTile
                      active={fulfillment === "session"}
                      accent={accent}
                      title="This phone"
                      hint="Go online after you pay"
                      onClick={() => setFulfillment("session")}
                    />
                    <FulfillTile
                      active={fulfillment === "voucher"}
                      accent={accent}
                      title="Buy a voucher"
                      hint="Code for another device"
                      onClick={() => setFulfillment("voucher")}
                    />
                  </div>

                  {showChooser && (
                    <div className="space-y-2">
                      <Label className="text-sm font-semibold">Pay with</Label>
                      <div className="grid gap-2">
                        {methods.map((m) => {
                          const selected = provider === m.provider;
                          return (
                            <button
                              key={m.provider}
                              type="button"
                              onClick={() => setProvider(m.provider)}
                              className={cn(
                                "flex h-12 items-center gap-3 rounded-xl border px-3 text-left text-sm font-semibold",
                                selected
                                  ? "border-transparent text-white"
                                  : "border-zinc-200 bg-white text-zinc-800",
                              )}
                              style={selected ? { backgroundColor: accent } : undefined}
                            >
                              <CreditCard className="size-4" />
                              {m.label}
                            </button>
                          );
                        })}
                      </div>
                    </div>
                  )}

                  {!loading && methods.length === 1 && (
                    <p className="text-xs text-zinc-500">
                      Paying with <strong className="text-zinc-800">{methods[0].label}</strong>
                    </p>
                  )}

                  {error && (
                    <div role="alert" className="rounded-xl border border-red-200 bg-red-50 px-3 py-2.5 text-sm text-red-800">
                      {error}
                    </div>
                  )}

                  {loading && (
                    <div className="space-y-2">
                      <div className="h-14 animate-pulse rounded-xl bg-zinc-200" />
                      <div className="h-14 animate-pulse rounded-xl bg-zinc-200" />
                      <div className="h-14 animate-pulse rounded-xl bg-zinc-200" />
                    </div>
                  )}

                  {!loading && items.length === 0 && (
                    <div className="rounded-2xl border border-dashed border-zinc-300 bg-white px-4 py-12 text-center">
                      <p className="text-sm font-semibold">No plans published</p>
                      <p className="mt-1 text-xs text-zinc-500">
                        Use a voucher code if you have one.
                      </p>
                      <button
                        type="button"
                        className="mt-4 text-sm font-bold underline"
                        style={{ color: accent }}
                        onClick={() => setTab("voucher")}
                      >
                        Enter voucher
                      </button>
                    </div>
                  )}

                  {!loading && items.length > 0 && (
                    <div className="space-y-5">
                      {groupPackages(items).map(({ group, items: pkgs }) => (
                        <section key={group.id} aria-labelledby={`pkg-${group.id}`}>
                          <h2
                            id={`pkg-${group.id}`}
                            className="mb-2 text-[11px] font-bold uppercase tracking-[0.16em] text-zinc-500"
                          >
                            {group.label}
                          </h2>
                          <ul className="flex flex-col gap-2">
                            {pkgs.map((pkg) => (
                              <li key={pkg.id}>
                                <PackageCard
                                  pkg={pkg}
                                  buying={buying === pkg.id}
                                  featured={pkg.id === featuredId}
                                  accent={accent}
                                  onBuy={buy}
                                  disabled={methods.length === 0 || !phoneOk}
                                  payLabel="Pay"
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
            </div>
          </>
        )}

        <footer className="mt-10 space-y-4">
          <SocialFooter
            whatsapp={branding?.support_whatsapp}
            facebook={branding?.facebook_url}
            instagram={branding?.instagram_url}
            x={branding?.x_url}
          />
          <p className="text-center text-[11px] leading-relaxed text-zinc-400">
            Phone and device identifiers are used only to provide this session
            and are kept for 90 days (Nigeria Data Protection Act 2023). Ask
            the operator to erase your data.
          </p>
          <p className="text-center text-xs text-zinc-400">Powered by Syntropy</p>
        </footer>
      </main>
    </div>
  );
}

function toWhatsAppHref(raw: string): string {
  const d = raw.replace(/\D/g, "");
  const n = d.length === 11 && d.startsWith("0") ? `234${d.slice(1)}` : d;
  return `https://wa.me/${n}`;
}

function FulfillTile({
  active,
  accent,
  title,
  hint,
  onClick,
}: {
  active: boolean;
  accent: string;
  title: string;
  hint: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        "min-h-[72px] rounded-2xl border px-3 py-3 text-left",
        active ? "text-white" : "border-zinc-200 bg-white text-zinc-800",
      )}
      style={active ? { backgroundColor: accent, borderColor: accent } : undefined}
    >
      <p className="text-sm font-bold">{title}</p>
      <p className={cn("mt-0.5 text-[11px]", active ? "text-white/80" : "text-zinc-500")}>
        {hint}
      </p>
    </button>
  );
}

function prettyPhone(raw: string): string {
  const d = raw.replace(/\D/g, "");
  if (d.length === 11) return `${d.slice(0, 4)} ${d.slice(4, 7)} ${d.slice(7)}`;
  if (d.length === 13 && d.startsWith("234")) {
    return `0${d.slice(3, 6)} ${d.slice(6, 9)} ${d.slice(9)}`;
  }
  return raw.trim();
}

function ContactHelp({
  accent,
  phone,
  whatsapp,
}: {
  accent: string;
  phone?: string | null;
  whatsapp?: string | null;
}) {
  const display = phone || whatsapp;
  if (!display) {
    return (
      <div className="rounded-2xl border border-dashed border-zinc-200 bg-white px-4 py-4 text-center text-xs text-zinc-500">
        <HeadphonesIcon className="mx-auto mb-1 size-4 text-zinc-400" />
        Need a voucher? Ask the attendant at this hotspot.
      </div>
    );
  }
  const tel = display.replace(/\s+/g, "");
  return (
    <div className="rounded-2xl border border-zinc-200 bg-white p-4 shadow-sm">
      <p className="text-[11px] font-bold uppercase tracking-[0.14em] text-zinc-500">
        Need a voucher?
      </p>
      <p className="mt-1 text-sm leading-relaxed text-zinc-600">
        No account? Call or send a message and we will generate a voucher and
        send it to you.
      </p>
      <a
        href={`tel:${tel}`}
        className="mt-3 block text-[1.65rem] font-extrabold leading-none tracking-tight"
        style={{ color: accent }}
      >
        {prettyPhone(display)}
      </a>
      <div className="mt-3 grid grid-cols-2 gap-2">
        <a
          href={`tel:${tel}`}
          className="inline-flex h-11 items-center justify-center gap-2 rounded-xl border border-zinc-200 text-sm font-semibold text-zinc-800"
        >
          <Phone className="size-4" style={{ color: accent }} />
          Call
        </a>
        {whatsapp ? (
          <a
            href={toWhatsAppHref(whatsapp)}
            target="_blank"
            rel="noreferrer"
            className="inline-flex h-11 items-center justify-center gap-2 rounded-xl text-sm font-semibold text-white"
            style={{ backgroundColor: "#25D366" }}
          >
            <WhatsAppMark />
            Message
          </a>
        ) : (
          <a
            href={`sms:${tel}?body=${encodeURIComponent("Please send me a Wi-Fi voucher")}`}
            className="inline-flex h-11 items-center justify-center gap-2 rounded-xl border border-zinc-200 text-sm font-semibold text-zinc-800"
          >
            Message
          </a>
        )}
      </div>
    </div>
  );
}

function SocialFooter({
  whatsapp,
  facebook,
  instagram,
  x,
}: {
  whatsapp?: string | null;
  facebook?: string | null;
  instagram?: string | null;
  x?: string | null;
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
    x ? { href: x, label: "X", icon: <XMark /> } : null,
  ].filter(Boolean) as { href: string; label: string; icon: ReactNode }[];

  if (socials.length === 0) return null;
  return (
    <nav aria-label="Social" className="flex items-center justify-center gap-3">
      {socials.map((s) => (
        <a
          key={s.label}
          href={s.href}
          target="_blank"
          rel="noreferrer"
          aria-label={s.label}
          className="flex size-11 items-center justify-center rounded-full border border-zinc-200 bg-white"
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

function TabButton({
  active,
  onClick,
  accent,
  icon: Icon,
  label,
}: {
  active: boolean;
  onClick: () => void;
  accent: string;
  icon: ComponentType<{ className?: string }>;
  label: string;
}) {
  return (
    <button
      type="button"
      role="tab"
      aria-selected={active}
      onClick={onClick}
      className={cn(
        "flex h-11 items-center justify-center gap-1.5 rounded-xl text-sm font-bold transition",
        active ? "bg-white text-zinc-900 shadow-sm" : "text-zinc-600",
      )}
      style={active ? { color: accent } : undefined}
    >
      <Icon className="size-4" />
      {label}
    </button>
  );
}
