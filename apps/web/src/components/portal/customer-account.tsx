"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import {
  ArrowLeft,
  CheckCircle2,
  Clock,
  HardDrive,
  Loader2,
  LogOut,
  Monitor,
  Phone,
  RefreshCw,
  Smartphone,
  Ticket,
  User,
  Wifi,
} from "lucide-react";
import {
  fetchPackages,
  formatBytes,
  formatNaira,
  type PortalBranding,
} from "@/lib/api";
import { hotspotLoginFallback } from "@/lib/hotspot-login";
import {
  accountContext,
  accountRead,
  accountResult,
  accountWrite,
  forgetGuestClaim,
  guestClaims,
  portalFetch,
  type AccountContext,
  type AccountOrder,
  type AccountPlan,
  type AccountSession,
} from "@/lib/customer-account";
import { ActivationCard } from "@/components/portal/activation-card";
import {
  isDefaultOrDarkAccent,
  portalAccent,
  PortalChrome,
} from "@/components/portal/portal-chrome";
import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { AccountAccessForm } from "./account-access-form";
import { AccountPrivacy } from "./account-privacy";

export function CustomerAccount({ slug }: { slug: string }) {
  const nav = useRouter();
  const search = useSearchParams();
  const carried = new URLSearchParams();
  for (const k of ["mac", "ip", "link-login", "dst", "link-orig"]) {
    const v = search.get(k);
    if (v) carried.set(k, v);
  }
  const back = `/p/${encodeURIComponent(slug)}${carried.size ? `?${carried}` : ""}`;
  const buy = `/p/${encodeURIComponent(slug)}/buy${carried.size ? `?${carried}` : ""}`;

  const [context, setContext] = useState<AccountContext | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [phone, setPhone] = useState("");
  const [plans, setPlans] = useState<AccountPlan[]>([]);
  const [planCursor, setPlanCursor] = useState("");
  const [orders, setOrders] = useState<AccountOrder[]>([]);
  const [orderCursor, setOrderCursor] = useState("");
  const [sessions, setSessions] = useState<AccountSession[]>([]);
  const [claims, setClaims] = useState<{ id: string; token: string }[]>([]);
  const [observedAt, setObservedAt] = useState(0);

  const [site, setSite] = useState("");
  const [branding, setBranding] = useState<PortalBranding | null>(null);
  const [hosts, setHosts] = useState<string[]>([]);
  const [fallback, setFallback] = useState<string | null>(null);
  const [access, setAccess] = useState<{
    username: string;
    password: string;
  } | null>(null);

  const accent = portalAccent(branding?.primary_color || branding?.accent_color);
  const isCustomAccent = Boolean(accent && !isDefaultOrDarkAccent(accent));

  const refresh = useCallback(async () => {
    const ctx = await accountContext(slug);
    setObservedAt(Date.now());
    setContext(ctx);
    setClaims(guestClaims());
    if (!ctx.authenticated) {
      setPlans([]);
      setOrders([]);
      setSessions([]);
      setAccess(null);
      return;
    }
    const [me, p, o, s] = await Promise.all([
      accountRead<{ phone: string }>(slug, "/me"),
      accountRead<{ items: AccountPlan[]; next_cursor: string }>(
        slug,
        "/entitlements",
      ),
      accountRead<{ items: AccountOrder[]; next_cursor: string }>(
        slug,
        "/orders",
      ),
      accountRead<{ items: AccountSession[] }>(slug, "/sessions"),
    ]);
    setPhone(me.phone);
    setPlans(p.items);
    setPlanCursor(p.next_cursor);
    setOrders(o.items);
    setOrderCursor(o.next_cursor);
    setSessions(s.items);
  }, [slug]);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      void refresh().catch((e) => setError(e.message));
    }, 0);
    return () => window.clearTimeout(timer);
  }, [refresh]);

  useEffect(() => {
    const canonical = context?.router_slug;
    if (!canonical || canonical === slug) return;
    const q = search.toString();
    nav.replace(
      `/p/${encodeURIComponent(canonical)}/account${q ? `?${q}` : ""}`,
    );
  }, [context, slug, search, nav]);

  useEffect(() => {
    let alive = true;
    void fetchPackages(slug)
      .then((data) => {
        if (!alive) return;
        setSite(data.site_name || "");
        setBranding(data.branding || null);
        setHosts(data.hotspot_login_hosts || []);
        setFallback(
          hotspotLoginFallback(
            data.hotspot_dns_name,
            data.hotspot_login_base_url,
          ),
        );
      })
      .catch(() => {
        /* account login remains usable if catalog is unavailable */
      });
    return () => {
      alive = false;
    };
  }, [slug]);

  async function run(action: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await action();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Please try again");
    } finally {
      setBusy(false);
    }
  }

  return (
    <PortalChrome
      siteName={site}
      logoUrl={branding?.show_logo !== false ? branding?.logo_url : null}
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
        {/* Top Breadcrumb Navigation */}
        <div className="flex items-center justify-between border-b border-border/70 pb-3">
          <Link
            href={back}
            className="inline-flex items-center gap-2 text-xs font-mono font-semibold uppercase tracking-wider text-muted-foreground hover:text-foreground transition-colors group cursor-pointer"
          >
            <ArrowLeft className="size-3.5 group-hover:-translate-x-0.5 transition-transform" />
            <span>Back to hotspot</span>
          </Link>
          <span className="text-xs font-mono font-semibold uppercase tracking-wider text-muted-foreground">
            {context?.authenticated ? "Connected" : "Customer Portal"}
          </span>
        </div>

        {/* Section Heading */}
        <div className="space-y-1">
          <h2 className="text-base font-bold font-mono uppercase tracking-wide text-foreground">
            Hotspot Account
          </h2>
          <p className="text-xs text-muted-foreground leading-relaxed">
            Keep your plans together and reconnect when you return.
          </p>
        </div>

        {/* Error Alert */}
        {error && (
          <div
            role="alert"
            className="rounded-none border border-destructive/40 bg-destructive/10 p-3.5 text-xs font-mono text-destructive space-y-2"
          >
            <p className="font-semibold">{error}</p>
            <div className="flex items-center gap-3 pt-1">
              {!context && /password|sign in|signed in/i.test(error) && (
                <button
                  type="button"
                  className="underline hover:text-destructive/80 cursor-pointer"
                  disabled={busy}
                  onClick={() =>
                    void run(async () => {
                      await accountResult(
                        await portalFetch("/v1/portal/account-session/logout", {
                          method: "POST",
                          body: "{}",
                        }),
                      );
                      await refresh();
                    })
                  }
                >
                  Sign out of current account
                </button>
              )}
              <button
                type="button"
                className="underline hover:text-destructive/80 cursor-pointer font-bold"
                onClick={() => void run(refresh)}
                disabled={busy}
              >
                Refresh
              </button>
            </div>
          </div>
        )}

        {/* Success / Status Notice */}
        {notice && (
          <div
            role="status"
            className="rounded-none border border-primary/30 bg-primary/10 p-3.5 text-xs font-mono text-primary flex items-center gap-2"
          >
            <CheckCircle2 className="size-4 shrink-0" aria-hidden="true" />
            <span>{notice}</span>
          </div>
        )}

        {/* Loading State */}
        {!context && !error && (
          <div className="rounded-none border border-border/80 bg-card p-8 text-center space-y-2">
            <Loader2 className="mx-auto size-5 animate-spin text-primary" />
            <p className="text-xs font-mono uppercase tracking-wider text-muted-foreground">
              Loading account…
            </p>
          </div>
        )}

        {/* Unauthenticated Access Form */}
        {context && !context.authenticated && (
          <AccountAccessForm
            slug={slug}
            busy={busy}
            run={run}
            refresh={refresh}
            setNotice={setNotice}
            context={context}
            accent={accent}
          />
        )}

        {/* Authenticated Dashboard */}
        {context?.authenticated && (
          <div className="space-y-4">
            {/* Account Profile Card */}
            <section className="rounded-none border border-border/80 bg-card p-4 sm:p-5 shadow-none space-y-3">
              <div className="flex items-center justify-between gap-3">
                <div className="flex items-center gap-2.5">
                  <div className="size-9 rounded-none bg-primary/10 border border-primary/30 flex items-center justify-center text-primary shrink-0">
                    <User className="size-4" />
                  </div>
                  <div>
                    <div className="text-[10px] font-mono uppercase tracking-wider text-muted-foreground">
                      Account Profile
                    </div>
                    <div className="text-sm font-mono font-bold text-foreground">
                      {phone}
                    </div>
                  </div>
                </div>

                <button
                  type="button"
                  disabled={busy}
                  onClick={() =>
                    void run(async () => {
                      await accountWrite(slug, "/logout");
                      await refresh();
                    })
                  }
                  className={cn(
                    buttonVariants({ variant: "outline", size: "sm" }),
                    "h-9 rounded-none text-xs font-mono uppercase tracking-wider gap-1.5 cursor-pointer border-border/80",
                  )}
                >
                  <LogOut className="size-3.5" />
                  <span>Sign Out</span>
                </button>
              </div>

              {context.purchases_enabled && (
                <Link
                  href={buy}
                  className={cn(
                    buttonVariants({ variant: "default", size: "lg" }),
                    "w-full rounded-none text-xs font-mono uppercase tracking-widest font-bold shadow-none cursor-pointer justify-center h-11 gap-2",
                    !isCustomAccent && "bg-primary text-primary-foreground hover:bg-primary/90",
                  )}
                  style={isCustomAccent ? { backgroundColor: accent, color: "#ffffff" } : undefined}
                >
                  <Wifi className="size-4 stroke-[2.25]" />
                  <span>Buy a New Plan</span>
                </Link>
              )}
            </section>

            {/* Current Active Connection Credentials */}
            {access && (
              <ActivationCard
                slug={slug}
                mac={search.get("mac") || undefined}
                ip={search.get("ip") || undefined}
                phase="ready"
                username={access.username}
                password={access.password}
                restored
                onRetry={() => void run(refresh)}
                linkLogin={search.get("link-login")}
                dst={search.get("dst")}
                loginHosts={hosts}
                fallbackLogin={fallback}
              />
            )}

            {/* Active Plans Section */}
            <section className="rounded-none border border-border/80 bg-card p-4 sm:p-5 shadow-none space-y-3.5">
              <div className="flex items-center justify-between">
                <h3 className="text-xs font-mono font-bold uppercase tracking-wider text-muted-foreground flex items-center gap-1.5">
                  <Wifi className="size-3.5 text-primary" />
                  <span>Your Plans</span>
                </h3>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => void run(refresh)}
                  className="text-[11px] font-mono text-muted-foreground hover:text-foreground inline-flex items-center gap-1 cursor-pointer"
                >
                  <RefreshCw className="size-3" />
                  <span>Refresh</span>
                </button>
              </div>

              {plans.length === 0 ? (
                <div className="p-4 text-center border border-dashed border-border/80 rounded-none space-y-1">
                  <Ticket className="mx-auto size-5 text-muted-foreground" />
                  <p className="text-xs font-mono text-muted-foreground">
                    No active plans yet. Purchases and vouchers will appear here.
                  </p>
                </div>
              ) : (
                <div className="space-y-3">
                  {plans.map((plan) => {
                    const isActive = ["active", "grace"].includes(plan.status);
                    const canConnect =
                      isActive &&
                      plan.service_type === "hotspot" &&
                      new Date(plan.expires_at).getTime() > observedAt &&
                      (plan.bytes_limit == null ||
                        plan.bytes_limit === 0 ||
                        plan.bytes_used < plan.bytes_limit);

                    return (
                      <article
                        key={plan.id}
                        className="rounded-none border border-border/80 bg-background/50 p-3.5 space-y-2.5"
                      >
                        <div className="flex items-start justify-between gap-2">
                          <div>
                            <h4 className="text-sm font-bold font-sans text-foreground">
                              {plan.name}
                            </h4>
                            <div className="flex items-center gap-2 mt-0.5 text-xs font-mono text-muted-foreground">
                              <span className="inline-flex items-center gap-1">
                                <HardDrive className="size-3" />
                                <span>
                                  {formatBytes(plan.bytes_used)} used
                                  {plan.bytes_limit
                                    ? ` / ${formatBytes(plan.bytes_limit)}`
                                    : " (Unlimited)"}
                                </span>
                              </span>
                            </div>
                          </div>

                          <span
                            className={cn(
                              "px-2 py-0.5 text-[10px] font-mono font-bold uppercase tracking-wider rounded-none",
                              isActive
                                ? "bg-primary/10 text-primary border border-primary/30"
                                : "bg-muted text-muted-foreground border border-border/60",
                            )}
                          >
                            {plan.status.replaceAll("_", " ")}
                          </span>
                        </div>

                        <div className="text-[11px] font-mono text-muted-foreground/80 flex items-center gap-1">
                          <Clock className="size-3" />
                          <span>Expires {new Date(plan.expires_at).toLocaleString()}</span>
                        </div>

                        {canConnect &&
                          (plan.router_slug === slug ? (
                            <button
                              type="button"
                              className={cn(
                                buttonVariants({ variant: "default", size: "sm" }),
                                "w-full h-10 rounded-none text-xs font-mono uppercase tracking-wider font-semibold cursor-pointer",
                                !isCustomAccent && "bg-primary text-primary-foreground hover:bg-primary/90",
                              )}
                              style={isCustomAccent ? { backgroundColor: accent, color: "#ffffff" } : undefined}
                              disabled={busy}
                              onClick={() =>
                                void run(async () => {
                                  const result = await accountWrite<{
                                    hotspot_login: {
                                      username: string;
                                      password: string;
                                    };
                                  }>(slug, `/entitlements/${plan.id}/connect`, {
                                    mac_address: search.get("mac") || "",
                                  });
                                  setAccess(result.hotspot_login);
                                })
                              }
                            >
                              Connect to this Plan
                            </button>
                          ) : (
                            <p className="text-[11px] font-mono text-muted-foreground">
                              Return to this plan’s hotspot router to connect.
                            </p>
                          ))}
                      </article>
                    );
                  })}
                </div>
              )}

              {planCursor && (
                <button
                  type="button"
                  className={cn(
                    buttonVariants({ variant: "outline", size: "sm" }),
                    "w-full h-9 rounded-none text-xs font-mono uppercase tracking-wider cursor-pointer border-border/80",
                  )}
                  disabled={busy}
                  onClick={() =>
                    void run(async () => {
                      const p = await accountRead<{
                        items: AccountPlan[];
                        next_cursor: string;
                      }>(
                        slug,
                        `/entitlements?cursor=${encodeURIComponent(planCursor)}`,
                      );
                      setPlans((old) => [...old, ...p.items]);
                      setPlanCursor(p.next_cursor);
                    })
                  }
                >
                  Load Older Plans
                </button>
              )}
            </section>

            {/* Unclaimed Guest Purchases */}
            {claims.length > 0 && (
              <section className="rounded-none border border-border/80 bg-card p-4 sm:p-5 shadow-none space-y-3">
                <h3 className="text-xs font-mono font-bold uppercase tracking-wider text-muted-foreground">
                  Recent Guest Purchases
                </h3>
                <p className="text-xs font-mono text-muted-foreground leading-relaxed">
                  Save a recent guest purchase made in this browser to your account.
                </p>
                <div className="space-y-2">
                  {claims.map((claim) => (
                    <div
                      key={claim.id}
                      className="flex items-center justify-between gap-3 p-2.5 border border-border/60 bg-background/50"
                    >
                      <span className="font-mono text-xs text-foreground font-semibold">
                        Receipt: {claim.id.slice(0, 8)}
                      </span>
                      <button
                        type="button"
                        className={cn(
                          buttonVariants({ variant: "outline", size: "sm" }),
                          "h-8 rounded-none text-xs font-mono uppercase tracking-wider cursor-pointer border-border/80",
                        )}
                        disabled={busy}
                        onClick={() =>
                          void run(async () => {
                            await accountWrite(slug, "/claims", {
                              claim_token: claim.token,
                            });
                            forgetGuestClaim(claim.id);
                            await refresh();
                            setNotice("Purchase saved to your account.");
                          })
                        }
                      >
                        Save Purchase
                      </button>
                    </div>
                  ))}
                </div>
              </section>
            )}

            {/* Purchase History */}
            <section className="rounded-none border border-border/80 bg-card p-4 sm:p-5 shadow-none space-y-3">
              <h3 className="text-xs font-mono font-bold uppercase tracking-wider text-muted-foreground">
                Purchase History
              </h3>

              {orders.length === 0 ? (
                <p className="text-xs font-mono text-muted-foreground">
                  No account purchase receipts yet.
                </p>
              ) : (
                <div className="space-y-2">
                  {orders.map((order) => (
                    <div
                      key={order.id}
                      className="p-3 border border-border/60 bg-background/50 space-y-1.5"
                    >
                      <div className="flex items-baseline justify-between gap-2">
                        <span className="text-xs font-bold font-sans text-foreground">
                          {order.name}
                        </span>
                        <span className="text-xs font-mono font-bold text-foreground">
                          {formatNaira(order.amount_kobo)}
                        </span>
                      </div>
                      <div className="flex items-center justify-between text-[11px] font-mono text-muted-foreground">
                        <span>
                          {order.status.replaceAll("_", " ")} ·{" "}
                          {new Date(order.created_at).toLocaleDateString()}
                        </span>
                        <Link
                          className="text-primary hover:underline font-semibold"
                          href={`/p/${encodeURIComponent(slug)}/intent/${order.id}${carried.size ? `?${carried}` : ""}`}
                        >
                          View Receipt
                        </Link>
                      </div>
                    </div>
                  ))}
                </div>
              )}

              {orderCursor && (
                <button
                  type="button"
                  className={cn(
                    buttonVariants({ variant: "outline", size: "sm" }),
                    "w-full h-9 rounded-none text-xs font-mono uppercase tracking-wider cursor-pointer border-border/80",
                  )}
                  disabled={busy}
                  onClick={() =>
                    void run(async () => {
                      const o = await accountRead<{
                        items: AccountOrder[];
                        next_cursor: string;
                      }>(
                        slug,
                        `/orders?cursor=${encodeURIComponent(orderCursor)}`,
                      );
                      setOrders((old) => [...old, ...o.items]);
                      setOrderCursor(o.next_cursor);
                    })
                  }
                >
                  Older Purchases
                </button>
              )}
            </section>

            {/* Signed-in Device Sessions */}
            <section className="rounded-none border border-border/80 bg-card p-4 sm:p-5 shadow-none space-y-3">
              <h3 className="text-xs font-mono font-bold uppercase tracking-wider text-muted-foreground flex items-center gap-1.5">
                <Monitor className="size-3.5 text-primary" />
                <span>Active Browsers &amp; Devices</span>
              </h3>

              <div className="space-y-2">
                {sessions.map((session) => (
                  <div
                    key={session.id}
                    className="p-3 border border-border/60 bg-background/50 space-y-2"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        {session.current ? (
                          <Smartphone className="size-3.5 text-primary" />
                        ) : (
                          <Monitor className="size-3.5 text-muted-foreground" />
                        )}
                        <span className="text-xs font-mono font-semibold text-foreground">
                          {session.current
                            ? "This browser (Current)"
                            : session.device_label || "Other browser"}
                        </span>
                      </div>
                      <span className="text-[10px] font-mono text-muted-foreground">
                        {new Date(session.last_seen_at).toLocaleDateString()}
                      </span>
                    </div>

                    {!session.current && (
                      <button
                        type="button"
                        className={cn(
                          buttonVariants({ variant: "outline", size: "sm" }),
                          "h-8 rounded-none text-xs font-mono uppercase tracking-wider cursor-pointer border-border/80",
                        )}
                        disabled={busy}
                        onClick={() =>
                          void run(async () => {
                            await accountWrite(
                              slug,
                              `/sessions/${session.id}`,
                              {},
                              "DELETE",
                            );
                            await refresh();
                          })
                        }
                      >
                        Sign Out This Device
                      </button>
                    )}
                  </div>
                ))}
              </div>

              <button
                type="button"
                className={cn(
                  buttonVariants({ variant: "outline", size: "sm" }),
                  "w-full h-9 rounded-none text-xs font-mono uppercase tracking-wider cursor-pointer border-border/80",
                )}
                disabled={busy}
                onClick={() =>
                  void run(async () => {
                    await accountWrite(slug, "/logout-all");
                    await refresh();
                  })
                }
              >
                Sign Out All Browsers
              </button>
            </section>

            {/* Privacy & Password Controls */}
            <AccountPrivacy
              slug={slug}
              busy={busy}
              run={run}
              refresh={refresh}
              setNotice={setNotice}
            />
          </div>
        )}
      </div>
    </PortalChrome>
  );
}
