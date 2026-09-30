"use client";

import Link from "next/link";
import { useParams, useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import {
  AlertCircle,
  ArrowRight,
  Check,
  CheckCircle2,
  ExternalLink,
  Loader2,
  RefreshCw,
  Wifi,
} from "lucide-react";
import {
  apiBase,
  confirmIntent,
  fetchPackages,
  formatNaira,
  getIntent,
} from "@/lib/api";
import { hotspotLoginFallback } from "@/lib/hotspot-login";
import { loadHandoff } from "@/lib/handoff";
import { PortalChrome } from "@/components/portal/portal-chrome";
import { SYNTHROPY_BRAND } from "@/components/portal/syntropy-mark";
import { CredentialsCard } from "@/components/portal/credentials-card";
import { VoucherResult } from "@/components/portal/voucher-result";
import { cn } from "@/lib/utils";

function handoffHeaders(intentId: string): HeadersInit {
  const tok = loadHandoff(intentId);
  return tok ? { "X-Handoff-Token": tok } : {};
}

type Intent = {
  id: string;
  status: string;
  amount_kobo: number;
  provider?: string;
  provider_reference?: string;
  paystack_reference: string;
  authorization_url?: string;
  checkout_url?: string;
  entitlement_id?: string;
  service_type?: string;
  fulfillment?: string;
  voucher_code?: string;
  voucher_hint?: string;
  package_snapshot?: { service_type?: string; name?: string };
};

const ACCENT = "#18181b";

function providerLabel(id?: string): string {
  switch (id) {
    case "monnify":
      return "Monnify";
    case "opay":
      return "OPay";
    case "paystack":
    default:
      return id ? id.charAt(0).toUpperCase() + id.slice(1) : "Paystack";
  }
}

function statusLabel(s: string): string {
  switch (s) {
    case "fulfilled":
      return "Ready";
    case "fulfillment_pending":
    case "paid":
      return "Activating Access";
    case "pending":
    case "awaiting_payment":
    case "awaiting_customer_payment":
      return "Awaiting Payment";
    case "failed":
    case "expired":
      return "Payment Failed";
    default:
      return s;
  }
}

export default function IntentStatusPage() {
  const params = useParams<{ slug: string; intentId: string }>();
  const search = useSearchParams();
  const linkLogin = search.get("link-login") || "";
  const dst = search.get("dst") || search.get("link-orig") || "";
  const [loginHosts, setLoginHosts] = useState<string[]>([]);
  const [fallbackLogin, setFallbackLogin] = useState<string | null>(null);
  const [intent, setIntent] = useState<Intent | null>(null);
  const [login, setLogin] = useState<{
    username: string;
    password: string;
    kind: "hotspot" | "pppoe";
    framed_pool?: string | null;
  } | null>(() => {
    if (typeof window === "undefined") return null;
    try {
      const saved = sessionStorage.getItem(`syntropy_login_${params.intentId}`);
      return saved ? JSON.parse(saved) : null;
    } catch {
      return null;
    }
  });
  const [restore, setRestore] = useState<string | null>(() => {
    if (typeof window === "undefined") return null;
    try {
      return sessionStorage.getItem(`syntropy_restore_${params.intentId}`);
    } catch {
      return null;
    }
  });
  const [error, setError] = useState<string | null>(null);
  const confirmed = useRef(false);
  const [pollingStopped, setPollingStopped] = useState(false);

  useEffect(() => {
    let cancelled = false;
    void fetchPackages(params.slug)
      .then((data) => {
        if (cancelled) return;
        setLoginHosts(data.hotspot_login_hosts ?? []);
        setFallbackLogin(
          hotspotLoginFallback(
            data.hotspot_dns_name,
            data.hotspot_login_base_url,
          ),
        );
      })
      .catch(() => {
        /* voucher/session still works without auto-login */
      });
    const apply = async (data: Intent) => {
      if (cancelled) return;
      setIntent((prev) => {
        if (data.voucher_code || !prev?.voucher_code) return data;
        return { ...data, voucher_code: prev.voucher_code };
      });
      if (
        (data.status === "fulfilled" ||
          data.status === "fulfillment_pending" ||
          data.status === "paid") &&
        data.entitlement_id
      ) {
        const svc =
          data.service_type ||
          data.package_snapshot?.service_type ||
          "hotspot";
        if (svc === "pppoe") {
          const res = await fetch(
            `${apiBase()}/v1/portal/pppoe/credentials/${data.entitlement_id}`,
            { headers: handoffHeaders(params.intentId) },
          );
          if (res.ok) {
            const body = await res.json();
            if (body.password) {
              const creds = {
                username: body.username,
                password: body.password,
                kind: "pppoe" as const,
                framed_pool: body.framed_pool,
              };
              setLogin(creds);
              try {
                sessionStorage.setItem(`syntropy_login_${params.intentId}`, JSON.stringify(creds));
              } catch {}
            }
          }
        } else {
          const res = await fetch(
            `${apiBase()}/v1/portal/entitlements/${data.entitlement_id}/hotspot_login`,
            { headers: handoffHeaders(params.intentId) },
          );
          if (res.ok) {
            const body = await res.json();
            if (body.hotspot_login?.password) {
              const creds = {
                username: body.hotspot_login.username,
                password: body.hotspot_login.password,
                kind: "hotspot" as const,
              };
              setLogin(creds);
              try {
                sessionStorage.setItem(`syntropy_login_${params.intentId}`, JSON.stringify(creds));
              } catch {}
            }
            if (body.restore_token) {
              setRestore(body.restore_token);
              try {
                sessionStorage.setItem(`syntropy_restore_${params.intentId}`, body.restore_token);
              } catch {}
            }
          }
        }
      }
    };

    const tick = async () => {
      try {
        if (!confirmed.current) {
          confirmed.current = true;
          try {
            const data = await confirmIntent(params.intentId);
            await apply(data);
            return;
          } catch {
            /* fall through to GET */
          }
        }
        const data = await getIntent(params.intentId);
        await apply(data);
      } catch (e) {
        if (!cancelled)
          setError(e instanceof Error ? e.message : "Could not load transaction status");
      }
    };
    void tick();
    const id = setInterval(() => void tick(), 2000);
    // Bug #9: increased from 120s to 300s so slow webhook/provisioner don't strand users.
    const stop = setTimeout(() => { clearInterval(id); setPollingStopped(true); }, 300_000);
    return () => {
      cancelled = true;
      clearInterval(id);
      clearTimeout(stop);
    };
  }, [params.intentId, params.slug]);

  const done =
    intent?.status === "fulfilled" ||
    intent?.status === "fulfillment_pending" ||
    intent?.status === "paid";
  const failed =
    intent?.status === "failed" || intent?.status === "expired";
  const activating =
    intent?.status === "paid" || intent?.status === "fulfillment_pending";

  return (
    <PortalChrome
      title="Connection Status"
      subtitle="Stay on this page while we activate your high-speed access."
    >
      <div className="space-y-4">
        {/* Error Alert */}
        {error && (
          <div
            role="alert"
            className="flex items-start gap-2.5 rounded-none border border-destructive/30 bg-destructive/5 p-3.5 text-xs font-medium text-destructive shadow-xs"
          >
            <AlertCircle className="size-4 shrink-0 text-destructive mt-0.5" />
            <span>{error}</span>
          </div>
        )}

        {/* 3-Step Visual Progress Stepper */}
        <div className="overflow-hidden rounded-none border border-border bg-card p-5 sm:p-6 shadow-xs space-y-4">
          <h3 className="text-xs font-bold uppercase tracking-wider text-foreground">
            Access Activation
          </h3>

          <div className="grid grid-cols-3 gap-2 text-center text-[11px] font-bold uppercase tracking-wider">
            {/* Step 1: Payment */}
            <div className="flex flex-col items-center gap-1.5">
              <span
                className={cn(
                  "flex size-7 items-center justify-center rounded-none text-xs font-bold transition-all",
                  done || activating
                    ? "bg-emerald-600 text-white"
                    : failed
                      ? "bg-destructive text-white"
                      : "bg-muted text-foreground animate-pulse",
                )}
              >
                {done || activating ? (
                  <Check className="size-4" />
                ) : (
                  <span>1</span>
                )}
              </span>
              <span className={done || activating ? "text-emerald-700" : "text-muted-foreground"}>
                Payment
              </span>
            </div>

            {/* Step 2: Provisioning */}
            <div className="flex flex-col items-center gap-1.5">
              <span
                className={cn(
                  "flex size-7 items-center justify-center rounded-none text-xs font-bold transition-all",
                  done && (login || intent?.fulfillment === "voucher")
                    ? "bg-emerald-600 text-white"
                    : activating || (done && !login)
                      ? "bg-amber-500 text-white"
                      : "bg-muted text-muted-foreground",
                )}
              >
                {done && (login || intent?.fulfillment === "voucher") ? (
                  <Check className="size-4" />
                ) : activating || (done && !login) ? (
                  <Loader2 className="size-3.5 animate-spin" />
                ) : (
                  <span>2</span>
                )}
              </span>
              <span
                className={
                  done && (login || intent?.fulfillment === "voucher")
                    ? "text-emerald-700 font-bold"
                    : activating || (done && !login)
                      ? "text-amber-700 font-bold"
                      : "text-muted-foreground"
                }
              >
                RADIUS Auth
              </span>
            </div>

            {/* Step 3: Online */}
            <div className="flex flex-col items-center gap-1.5">
              <span
                className={cn(
                  "flex size-7 items-center justify-center rounded-none text-xs font-bold transition-all",
                  done && (login || intent?.fulfillment === "voucher")
                    ? "bg-emerald-600 text-white shadow-2xs"
                    : "bg-muted text-muted-foreground",
                )}
              >
                <Wifi className="size-3.5" />
              </span>
              <span
                className={
                  done && (login || intent?.fulfillment === "voucher")
                    ? "text-emerald-700 font-bold"
                    : "text-muted-foreground"
                }
              >
                Connected
              </span>
            </div>
          </div>
        </div>

        {/* Order Details Summary Card */}
        <div className="overflow-hidden rounded-none border border-border bg-card p-5 sm:p-6 shadow-xs space-y-4">
          <div className="flex items-center justify-between gap-2 border-b border-border pb-3">
            <h3 className="text-sm font-bold uppercase tracking-wider text-foreground">Order Summary</h3>
            {intent ? (
              <span
                className={cn(
                  "rounded-none px-2.5 py-0.5 text-[9px] font-bold uppercase tracking-widest text-white shadow-2xs",
                  done
                    ? "bg-emerald-600"
                    : failed
                      ? "bg-destructive"
                      : "bg-foreground text-background",
                )}
              >
                {statusLabel(intent.status)}
              </span>
            ) : (
              <Loader2 className="size-4 animate-spin text-muted-foreground" />
            )}
          </div>

          {intent && (
            <dl className="space-y-2.5 text-xs">
              {intent.package_snapshot?.name && (
                <Row label="Plan Selected" value={intent.package_snapshot.name} />
              )}
              <Row label="Amount Paid" value={formatNaira(intent.amount_kobo)} highlight />
              <Row label="Payment Method" value={providerLabel(intent.provider)} />
              <Row
                label="Transaction Ref"
                value={
                  intent.provider_reference ||
                  intent.paystack_reference ||
                  "—"
                }
                mono
              />

              {/* Checkout Re-open CTA if user closed payment window */}
              {(intent.checkout_url || intent.authorization_url) &&
                !done &&
                !failed && (
                  <div className="pt-2">
                    <a
                      href={intent.checkout_url || intent.authorization_url}
                      className="flex h-11 w-full items-center justify-center gap-2 rounded-none bg-primary text-primary-foreground hover:bg-primary/90 text-xs font-bold uppercase tracking-widest shadow-xs transition-colors"
                    >
                      <span>Complete {providerLabel(intent.provider)} Payment</span>
                      <ExternalLink className="size-3.5" />
                    </a>
                  </div>
                )}
            </dl>
          )}

          {/* Polling feedback */}
          {intent && !done && !login && !failed && (
            <div className="flex items-center justify-center gap-2 rounded-none bg-muted/60 p-3 text-xs text-muted-foreground">
              <Loader2 className="size-3.5 animate-spin text-foreground" />
              <span>Verifying transaction with {providerLabel(intent.provider)}…</span>
            </div>
          )}

          {/* Bug #9: manual refresh after polling stops */}
          {pollingStopped && !done && !failed && (
            <div className="pt-1">
              <button
                type="button"
                className="flex h-10 w-full items-center justify-center gap-2 rounded-none border border-border bg-card text-xs font-bold uppercase tracking-wider text-foreground shadow-2xs hover:bg-muted/40 transition-colors"
                onClick={() => {
                  setPollingStopped(false);
                  void getIntent(params.intentId).then((data) => setIntent(data)).catch(() => {});
                }}
              >
                <RefreshCw className="size-3.5" />
                <span>Still waiting? Tap to check again</span>
              </button>
            </div>
          )}

          {/* Retry Button on failure */}
          {failed && (
            <div className="pt-2">
              <Link
                href={`/p/${params.slug}${typeof window !== "undefined" ? window.location.search : ""}`}
                className="flex h-11 w-full items-center justify-center gap-2 rounded-none bg-primary text-primary-foreground hover:bg-primary/90 text-xs font-bold uppercase tracking-widest shadow-xs transition-colors"
              >
                <RefreshCw className="size-4" />
                <span>Try Again</span>
              </Link>
            </div>
          )}
        </div>

        {/* Voucher Fulfillment Display */}
        {intent?.fulfillment === "voucher" && done && (
          <VoucherResult
            code={intent.voucher_code}
            hint={intent.voucher_hint}
            planName={intent.package_snapshot?.name}
            accent={ACCENT}
          />
        )}

        {/* Session Fulfillment Display with Credentials & Auto-Connect */}
        {login && intent?.fulfillment !== "voucher" && (
          <CredentialsCard
            title={
              login.kind === "pppoe" ? "PPPoE Credentials" : "You’re Online!"
            }
            description={
              login.kind === "pppoe"
                ? "Password is shown once. Configure on your router or dialer."
                : linkLogin
                  ? "Connecting your phone to high-speed internet…"
                  : "Use these details on the hotspot login page."
            }
            username={login.username}
            password={login.password}
            restoreToken={login.kind === "pppoe" ? restore : null}
            framedPool={login.kind === "pppoe" ? login.framed_pool : null}
            accent={ACCENT}
            linkLogin={linkLogin || null}
            dst={dst || null}
            loginHosts={loginHosts}
            fallbackLogin={fallbackLogin}
            autoConnect={login.kind !== "pppoe"}
          />
        )}
      </div>
    </PortalChrome>
  );
}

function Row({
  label,
  value,
  mono,
  highlight,
}: {
  label: string;
  value: string;
  mono?: boolean;
  highlight?: boolean;
}) {
  return (
    <div className="flex items-center justify-between gap-3">
      <dt className="text-muted-foreground font-medium">{label}</dt>
      <dd
        className={cn(
          "text-right font-bold text-foreground",
          mono && "font-mono text-[11px] text-muted-foreground break-all",
          highlight && "text-sm text-foreground font-mono",
        )}
      >
        {value}
      </dd>
    </div>
  );
}
