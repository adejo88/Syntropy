"use client";

import { useMemo, useState, useSyncExternalStore } from "react";
import { useRouter } from "next/navigation";
import {
  ChevronDown,
  HardDrive,
  Loader2,
  RefreshCw,
  Ticket,
  Wifi,
} from "lucide-react";
import {
  createIntent,
  formatBytes,
  formatDuration,
  formatNaira,
  type PortalPackage,
  type PortalPaymentMethod,
} from "@/lib/api";
import {
  groupPackages,
  packageGroup,
  PackageCard,
} from "@/components/portal/package-card";
import { isDefaultOrDarkAccent } from "@/components/portal/portal-chrome";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
} from "@/components/ui/sheet";
import { cn } from "@/lib/utils";

const PHONE_STORAGE_KEY = "syntropy_portal_phone";

function phoneDigits(raw: string): string {
  return raw.replace(/\D/g, "").slice(0, 11);
}

export type PlansCatalogProps = {
  slug: string;
  items: PortalPackage[];
  methods: PortalPaymentMethod[];
  loading?: boolean;
  loadError?: boolean;
  onRetry?: () => void;
  accent?: string;
  mac?: string;
  ip?: string;
  linkLogin?: string;
  dst?: string;
  onSelectVoucherTab?: () => void;
};

const noopSubscribe = () => () => {};

function readSavedPhone(): string {
  try {
    const saved = localStorage.getItem(PHONE_STORAGE_KEY);
    return saved && saved.length === 11 ? saved : "";
  } catch {
    return ""; /* private mode */
  }
}

export function PlansCatalog({
  slug,
  items,
  methods,
  loading = false,
  loadError = false,
  onRetry,
  accent,
  mac,
  ip,
  linkLogin,
  dst,
  onSelectVoucherTab,
}: PlansCatalogProps) {
  const router = useRouter();
  const isCustomAccent = Boolean(accent && !isDefaultOrDarkAccent(accent));

  const [selected, setSelected] = useState<PortalPackage | null>(null);
  const [checkoutOpen, setCheckoutOpen] = useState(false);
  // null = not edited yet; fall back to the number saved on this device
  // (read as an external store so SSR renders "" without an effect).
  const [phoneInput, setPhone] = useState<string | null>(null);
  const savedPhone = useSyncExternalStore(noopSubscribe, readSavedPhone, () => "");
  const phone = phoneInput ?? savedPhone;
  const [phoneTouched, setPhoneTouched] = useState(false);
  const [fulfillment, setFulfillment] = useState<"session" | "voucher">("session");
  const [chosenProvider, setProvider] = useState("");
  // Default to the first payment method until the user picks one.
  const provider = chosenProvider || methods[0]?.provider || "";
  const [promoOpen, setPromoOpen] = useState(false);
  const [promoCode, setPromoCode] = useState("");
  const [buying, setBuying] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [activeCategory, setActiveCategory] = useState<string>("all");

  const groups = useMemo(() => groupPackages(items), [items]);

  const availableCategories = useMemo(() => {
    const set = new Set<string>();
    for (const p of items) {
      set.add(packageGroup(p).id);
    }
    const cats: { id: string; label: string }[] = [{ id: "all", label: "All Plans" }];
    if (set.has("hourly")) cats.push({ id: "hourly", label: "Hourly" });
    if (set.has("daily")) cats.push({ id: "daily", label: "Daily" });
    if (set.has("weekly")) cats.push({ id: "weekly", label: "Weekly" });
    if (set.has("monthly")) cats.push({ id: "monthly", label: "Monthly" });
    if (set.has("broadband")) cats.push({ id: "broadband", label: "Broadband" });
    return cats;
  }, [items]);

  const displayedGroups = useMemo(() => {
    if (activeCategory === "all") return groups;
    return groups.filter((g) => g.group.id === activeCategory);
  }, [groups, activeCategory]);

  const digits = phoneDigits(phone);
  const phoneOk = digits.length === 11 && digits.startsWith("0");
  const phoneHint =
    phoneTouched && !phoneOk
      ? digits.length === 0
        ? "Phone number is required"
        : !digits.startsWith("0")
          ? "Must start with 0 (e.g. 080...)"
          : `Needs 11 digits (${digits.length}/11)`
      : null;

  async function pay() {
    if (!selected) return;
    setPhoneTouched(true);
    if (!phoneOk) return;

    try {
      localStorage.setItem(PHONE_STORAGE_KEY, digits);
    } catch {
      /* private mode */
    }

    setBuying(selected.id);
    setError(null);

    try {
      const intent = await createIntent({
        router_slug: slug,
        package_id: selected.id,
        provider: provider || undefined,
        phone: digits,
        mac_address: mac || undefined,
        client_ip: ip || undefined,
        link_login: linkLogin || undefined,
        dst: dst || undefined,
        fulfillment,
        promo_code: promoCode.trim() || undefined,
      });

      const next = `/p/${slug}/intent/${intent.id}${typeof window !== "undefined" ? window.location.search : ""}`;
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

  return (
    <div className="w-full space-y-4">
      {error && !selected && (
        <div
          role="alert"
          className="rounded-none bg-destructive/10 border border-destructive/20 p-3.5 text-xs font-mono text-destructive"
        >
          {error}
        </div>
      )}

      {loading ? (
        <div className="space-y-3" aria-hidden>
          {[0, 1, 2].map((i) => (
            <div
              key={i}
              className="h-32 rounded-none bg-card border border-border/60 animate-pulse"
            />
          ))}
        </div>
      ) : loadError ? (
        <div className="rounded-none bg-card border border-border/80 p-6 text-center space-y-3 shadow-none">
          <p className="text-sm font-medium text-foreground">
            Could not load plans. Check your connection.
          </p>
          {onRetry && (
            <Button
              type="button"
              onClick={onRetry}
              className="h-10 rounded-none bg-primary text-primary-foreground text-xs font-mono uppercase tracking-wider gap-1.5"
            >
              <RefreshCw className="size-3.5" aria-hidden />
              <span>Retry</span>
            </Button>
          )}
        </div>
      ) : items.length === 0 ? (
        <div className="rounded-none bg-card border border-border/80 p-6 text-center space-y-3 shadow-none">
          <Ticket className="mx-auto size-7 text-muted-foreground" aria-hidden />
          <div className="space-y-1">
            <p className="text-sm font-bold text-foreground">
              No online plans are currently on sale.
            </p>
            <p className="text-xs text-muted-foreground">
              You can purchase or ask for a voucher ticket at the counter.
            </p>
          </div>
          {onSelectVoucherTab && (
            <Button
              type="button"
              onClick={onSelectVoucherTab}
              variant="outline"
              className="h-10 text-xs font-mono uppercase tracking-wider rounded-none gap-2 cursor-pointer"
            >
              <Ticket className="size-3.5" />
              <span>Redeem a Voucher Slip</span>
            </Button>
          )}
        </div>
      ) : (
        <div className="space-y-5">
          {/* Category Filter Tabs (Single row with highlight color) */}
          {availableCategories.length > 1 && (
            <div className="flex items-center gap-2 overflow-x-auto pb-1 no-scrollbar">
              {availableCategories.map((cat) => {
                const count =
                  cat.id === "all"
                    ? items.length
                    : items.filter((p) => packageGroup(p).id === cat.id).length;
                const isActive = activeCategory === cat.id;
                return (
                  <button
                    key={cat.id}
                    type="button"
                    onClick={() => setActiveCategory(cat.id)}
                    className={cn(
                      "inline-flex shrink-0 items-center gap-2 px-3.5 py-2 text-xs font-mono uppercase tracking-wider font-semibold transition-all rounded-none cursor-pointer border select-none",
                      isActive
                        ? "bg-primary text-primary-foreground border-primary shadow-xs ring-1 ring-primary/40"
                        : "bg-card border-border/80 text-muted-foreground hover:text-foreground hover:bg-muted/40 hover:border-foreground/30",
                    )}
                    style={
                      isActive && isCustomAccent
                        ? {
                            backgroundColor: accent,
                            borderColor: accent,
                            color: "#ffffff",
                          }
                        : undefined
                    }
                  >
                    <span>{cat.label}</span>
                    <span
                      className={cn(
                        "rounded-none px-1.5 py-0.5 text-[10px] font-mono font-bold",
                        isActive
                          ? "bg-primary-foreground/20 text-primary-foreground"
                          : "bg-muted/70 text-muted-foreground/80 border border-border/40",
                      )}
                    >
                      {count}
                    </span>
                  </button>
                );
              })}
            </div>
          )}

          {/* Complete Packages List by Group */}
          {displayedGroups.map(({ group, items: groupItems }) => (
            <section key={group.id} className="space-y-2.5">
              <div className="flex items-center justify-between px-0.5">
                <h3 className="text-xs font-mono font-bold tracking-wider uppercase text-muted-foreground">
                  {group.label} Plans
                </h3>
                <span className="text-[11px] font-mono text-muted-foreground/80">
                  {groupItems.length} {groupItems.length === 1 ? "plan" : "plans"}
                </span>
              </div>

              <div className="grid grid-cols-1 gap-3">
                {groupItems.map((pkg, idx) => (
                  <PackageCard
                    key={pkg.id}
                    pkg={pkg}
                    featured={idx === 0 && group.id === "daily"}
                    accent={accent}
                    selected={selected?.id === pkg.id}
                    onSelect={(p) => {
                      setSelected(p);
                      setCheckoutOpen(true);
                      setError(null);
                    }}
                  />
                ))}
              </div>
            </section>
          ))}

        </div>
      )}

      {/* Modal Bottom Sheet for Payment */}
      <Sheet
        open={checkoutOpen && Boolean(selected)}
        onOpenChange={(open) => {
          setCheckoutOpen(open);
          if (!open) {
            setError(null);
            setPromoOpen(false);
          }
        }}
      >
        <SheetContent
          side="bottom"
          className="max-h-[90dvh] gap-0 overflow-y-auto rounded-none border-t border-border bg-card p-0 shadow-2xl pb-[max(1.5rem,env(safe-area-inset-bottom))]"
        >
          {/* Subtle Mobile Grab Handle */}
          <div className="mx-auto mt-2.5 h-1 w-12 rounded-none bg-muted-foreground/30" />

          {/* Sheet Header with Plan Price & Spec Lockup */}
          <div className="flex items-center justify-between border-b border-border/60 px-6 py-4">
            <div className="space-y-0.5">
              <SheetTitle className="text-base font-bold font-sans tracking-tight text-foreground">
                {selected?.name}
              </SheetTitle>
              <SheetDescription className="text-xs font-mono text-muted-foreground">
                {formatDuration(selected?.duration_sec ?? 0)} ·{" "}
                {selected?.data_bytes
                  ? formatBytes(selected.data_bytes)
                  : "Unlimited Data"}
              </SheetDescription>
            </div>
            <div className="text-right">
              <span className="font-mono text-lg font-bold text-foreground">
                {formatNaira(selected?.price_kobo ?? 0)}
              </span>
            </div>
          </div>

          <div className="space-y-5 px-6 pt-4 pb-4">
            {/* Phone Number Field */}
            <div className="space-y-1.5">
              <label
                htmlFor="buy-phone"
                className="block text-xs font-mono font-semibold tracking-wider uppercase text-foreground"
              >
                Phone Number (for receipt & login recovery)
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
                className={cn(
                  "h-12 w-full rounded-none border bg-background px-3.5 text-sm font-mono tracking-widest text-foreground outline-none transition-all",
                  phoneTouched && !phoneOk
                    ? "border-destructive focus:ring-1 focus:ring-destructive"
                    : "border-border focus:border-primary focus:ring-1 focus:ring-primary",
                )}
              />
              <p
                id="buy-phone-hint"
                className={cn(
                  "text-[11px] font-mono",
                  phoneHint
                    ? "font-medium text-destructive"
                    : "text-muted-foreground",
                )}
              >
                {phoneHint ||
                  "Access credentials and receipt will be associated with this number."}
              </p>
            </div>

            {/* Delivery / Fulfillment Selector */}
            <fieldset className="space-y-1.5">
              <legend className="text-xs font-mono font-semibold tracking-wider uppercase text-foreground">
                Fulfillment Mode
              </legend>
              <div className="grid grid-cols-2 gap-2">
                {[
                  {
                    id: "session" as const,
                    label: "This Device",
                    note: "Connects right here immediately",
                  },
                  {
                    id: "voucher" as const,
                    label: "As a Voucher",
                    note: "Receive a code to use or share",
                  },
                ].map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => setFulfillment(item.id)}
                    aria-pressed={fulfillment === item.id}
                    className={cn(
                      "flex min-h-12 flex-col items-start gap-0.5 rounded-none border p-3 text-left transition-all cursor-pointer active:scale-[0.99]",
                      fulfillment === item.id
                        ? "border-primary bg-primary/10 ring-1 ring-primary"
                        : "border-border/60 bg-muted/20 hover:bg-muted/40",
                    )}
                  >
                    <span className="text-xs font-mono font-semibold uppercase tracking-wider text-foreground">
                      {item.label}
                    </span>
                    <span className="text-[10px] font-mono text-muted-foreground">
                      {item.note}
                    </span>
                  </button>
                ))}
              </div>
            </fieldset>

            {/* Payment Provider Chooser (if multiple) */}
            {methods.length > 1 && (
              <div className="space-y-1.5">
                <p className="text-xs font-mono font-semibold tracking-wider uppercase text-foreground">
                  Payment Method
                </p>
                <div className="flex flex-wrap gap-2">
                  {methods.map((m) => (
                    <button
                      key={m.provider}
                      type="button"
                      onClick={() => setProvider(m.provider)}
                      aria-pressed={provider === m.provider}
                      className={cn(
                        "min-h-10 rounded-none border px-3.5 text-xs font-mono font-semibold uppercase tracking-wider transition-all cursor-pointer active:scale-[0.99]",
                        provider === m.provider
                          ? "border-primary bg-primary/10 text-foreground ring-1 ring-primary"
                          : "border-border/60 bg-muted/20 text-muted-foreground hover:text-foreground hover:bg-muted/40",
                      )}
                    >
                      {m.label}
                    </button>
                  ))}
                </div>
              </div>
            )}

            {/* Collapsible Promo Code */}
            {!promoOpen ? (
              <button
                type="button"
                onClick={() => setPromoOpen(true)}
                aria-expanded={false}
                className="inline-flex min-h-9 items-center gap-1.5 text-xs font-mono text-muted-foreground hover:text-foreground transition-colors cursor-pointer"
              >
                <ChevronDown className="size-3.5" aria-hidden />
                <span>Have a discount promo code?</span>
              </button>
            ) : (
              <div className="space-y-1.5">
                <label
                  htmlFor="buy-promo"
                  className="block text-xs font-mono font-semibold tracking-wider uppercase text-foreground"
                >
                  Promo Code
                </label>
                <input
                  id="buy-promo"
                  type="text"
                  autoCapitalize="characters"
                  spellCheck={false}
                  value={promoCode}
                  onChange={(e) => setPromoCode(e.target.value.toUpperCase())}
                  placeholder="OPTIONAL CODE"
                  className="h-10 w-full rounded-none border border-border bg-background px-3 text-xs font-mono tracking-wider uppercase text-foreground outline-none focus:border-primary focus:ring-1 focus:ring-primary"
                />
              </div>
            )}

            {/* Error Message */}
            {error && (
              <div
                role="alert"
                className="rounded-none bg-destructive/10 border border-destructive/20 p-3 text-xs font-mono text-destructive"
              >
                {error}
              </div>
            )}

            {/* Action Buttons */}
            <div className="space-y-2 pt-2">
              <Button
                type="button"
                onClick={() => void pay()}
                disabled={!phoneOk || buying !== null}
                className="h-12 w-full rounded-none text-xs font-mono uppercase tracking-wider font-semibold flex items-center justify-center gap-2 cursor-pointer shadow-none active:scale-[0.99] transition-all"
              >
                {buying ? (
                  <>
                    <Loader2 className="size-4 animate-spin" aria-hidden />
                    <span>Preparing Checkout…</span>
                  </>
                ) : (
                  <>
                    <Wifi className="size-4 stroke-[2.25]" aria-hidden />
                    <span>
                      Pay {formatNaira(selected?.price_kobo ?? 0)}
                    </span>
                  </>
                )}
              </Button>

              <button
                type="button"
                onClick={() => setCheckoutOpen(false)}
                className="flex min-h-10 w-full items-center justify-center text-xs font-mono uppercase tracking-wider text-muted-foreground hover:text-foreground transition-colors cursor-pointer"
              >
                Cancel
              </button>
            </div>
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
