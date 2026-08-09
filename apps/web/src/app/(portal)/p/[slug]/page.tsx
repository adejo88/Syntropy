"use client";

import { useParams, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState, type ComponentType } from "react";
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
import { PackageCard } from "@/components/portal/package-card";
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
  const [phone, setPhone] = useState("");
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

  async function buy(pkg: PortalPackage) {
    if (methods.length === 0) {
      setError(
        "No payment method configured. Use a voucher, or ask the owner to connect a gateway in Settings → Payments.",
      );
      setTab("voucher");
      return;
    }
    setBuying(pkg.id);
    setError(null);
    try {
      const intent = await createIntent({
        package_id: pkg.id,
        router_slug: slug,
        provider: provider || methods[0]?.provider,
        phone: phone || undefined,
        mac_address: mac || undefined,
        client_ip: clientIp || undefined,
      });
      const checkout = String(
        intent.checkout_url ?? intent.authorization_url ?? "",
      );
      if (checkout && !checkout.includes("/mock/")) {
        window.location.assign(checkout);
        return;
      }
      router.push(`/p/${slug}/intent/${intent.id}`);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Checkout failed");
    } finally {
      setBuying(null);
    }
  }

  async function onVoucherSuccess(entitlementId: string) {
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
                    onSuccess={(id) => void onVoucherSuccess(id)}
                  />
                </div>
              ) : (
                <div className="space-y-4">
                  <div className="space-y-2">
                    <Label htmlFor="phone" className="text-sm font-semibold text-zinc-800">
                      Phone <span className="font-normal text-zinc-400">(optional)</span>
                    </Label>
                    <div className="relative">
                      <Phone className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-zinc-400" />
                      <Input
                        id="phone"
                        type="tel"
                        inputMode="tel"
                        placeholder="0803 000 0000"
                        value={phone}
                        onChange={(e) => setPhone(e.target.value)}
                        className="h-12 rounded-xl border-zinc-200 bg-white pl-10 text-base"
                      />
                    </div>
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
                    <div className="space-y-3">
                      <div className="h-44 animate-pulse rounded-2xl bg-zinc-200" />
                      <div className="h-44 animate-pulse rounded-2xl bg-zinc-200" />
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
                    <ul className="flex flex-col gap-3">
                      {items.map((pkg) => (
                        <li key={pkg.id}>
                          <PackageCard
                            pkg={pkg}
                            buying={buying === pkg.id}
                            featured={pkg.id === featuredId}
                            accent={accent}
                            onBuy={buy}
                            disabled={methods.length === 0}
                          />
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              )}
            </div>
          </>
        )}

        <footer className="mt-12 space-y-2 border-t border-zinc-200 pt-6 text-center text-xs text-zinc-500">
          {(branding?.support_phone || branding?.support_whatsapp) && (
            <p className="inline-flex items-center gap-2">
              <HeadphonesIcon className="size-3.5" />
              {branding.support_phone}
              {branding.support_whatsapp ? ` · WA ${branding.support_whatsapp}` : ""}
            </p>
          )}
          <p className="text-zinc-400">Powered by Syntropy</p>
        </footer>
      </main>
    </div>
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
