"use client";

import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import { Loader2, Wifi } from "lucide-react";
import { apiBase, formatNaira, getIntent } from "@/lib/api";
import { CredentialsCard } from "@/components/portal/credentials-card";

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
  package_snapshot?: { service_type?: string; name?: string };
};

const ACCENT = "#0f766e";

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
      return "Activating";
    case "pending":
    case "awaiting_payment":
      return "Awaiting payment";
    case "failed":
      return "Failed";
    default:
      return s;
  }
}

export default function IntentStatusPage() {
  const params = useParams<{ slug: string; intentId: string }>();
  const search =
    typeof window !== "undefined"
      ? new URLSearchParams(window.location.search)
      : null;
  const linkLogin = search?.get("link-login") || "";
  const [intent, setIntent] = useState<Intent | null>(null);
  const [login, setLogin] = useState<{
    username: string;
    password: string;
    kind: "hotspot" | "pppoe";
    framed_pool?: string | null;
  } | null>(null);
  const [restore, setRestore] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    const tick = async () => {
      try {
        const data = await getIntent(params.intentId);
        if (cancelled) return;
        setIntent(data);
        if (
          (data.status === "fulfilled" ||
            data.status === "fulfillment_pending") &&
          data.entitlement_id
        ) {
          const svc =
            data.service_type ||
            data.package_snapshot?.service_type ||
            "hotspot";
          if (svc === "pppoe") {
            const res = await fetch(
              `${apiBase()}/v1/portal/pppoe/credentials/${data.entitlement_id}`,
            );
            if (res.ok) {
              const body = await res.json();
              if (body.password) {
                setLogin({
                  username: body.username,
                  password: body.password,
                  kind: "pppoe",
                  framed_pool: body.framed_pool,
                });
              }
            }
          } else {
            const res = await fetch(
              `${apiBase()}/v1/portal/entitlements/${data.entitlement_id}/hotspot_login`,
            );
            if (res.ok) {
              const body = await res.json();
              if (body.hotspot_login?.password) {
                setLogin({
                  username: body.hotspot_login.username,
                  password: body.hotspot_login.password,
                  kind: "hotspot",
                });
              }
              if (body.restore_token) setRestore(body.restore_token);
            }
          }
        }
      } catch (e) {
        if (!cancelled)
          setError(e instanceof Error ? e.message : "Could not load status");
      }
    };
    tick();
    const id = setInterval(tick, 2000);
    return () => {
      cancelled = true;
      clearInterval(id);
    };
  }, [params.intentId]);

  const done =
    intent?.status === "fulfilled" || intent?.status === "fulfillment_pending";

  return (
    <div className="min-h-dvh w-full bg-zinc-100 text-zinc-900">
      <div
        className="border-b border-black/5"
        style={{ backgroundColor: ACCENT }}
      >
        <div className="mx-auto flex w-full max-w-md items-center gap-3 px-4 py-5">
          <div className="flex size-12 items-center justify-center rounded-xl bg-white/15 ring-1 ring-white/25">
            <Wifi className="size-6 text-white" aria-hidden />
          </div>
          <div className="text-white">
            <p className="text-[11px] font-semibold uppercase tracking-[0.16em] text-white/80">
              Payment
            </p>
            <h1 className="text-xl font-bold tracking-tight">Access status</h1>
          </div>
        </div>
      </div>

      <div className="mx-auto w-full max-w-md px-4 py-6">
        <p className="text-sm text-zinc-600">
          Stay on this page until your access is ready.
        </p>

        {error && (
          <div
            role="alert"
            className="mt-4 rounded-lg border border-red-200 bg-red-50 px-3 py-2.5 text-sm text-red-800"
          >
            {error}
          </div>
        )}

        <div className="mt-5 rounded-xl border border-zinc-200 bg-white p-4 shadow-sm">
          <div className="flex items-center justify-between gap-2">
            <h2 className="text-sm font-bold text-zinc-900">Order</h2>
            {intent ? (
              <span
                className="rounded-full px-2.5 py-0.5 text-[11px] font-bold uppercase tracking-wide text-white"
                style={{
                  backgroundColor: done ? ACCENT : "#a1a1aa",
                }}
              >
                {statusLabel(intent.status)}
              </span>
            ) : (
              <Loader2 className="size-4 animate-spin text-zinc-400" />
            )}
          </div>
          {intent && (
            <dl className="mt-4 space-y-2.5 text-sm">
              {intent.package_snapshot?.name && (
                <Row label="Plan" value={intent.package_snapshot.name} />
              )}
              <Row label="Amount" value={formatNaira(intent.amount_kobo)} />
              <Row label="Method" value={providerLabel(intent.provider)} />
              <Row
                label="Reference"
                value={
                  intent.provider_reference ||
                  intent.paystack_reference ||
                  "—"
                }
                mono
              />
              {(intent.checkout_url || intent.authorization_url) &&
                !done && (
                  <a
                    href={intent.checkout_url || intent.authorization_url}
                    className="mt-2 flex h-11 items-center justify-center rounded-lg text-sm font-semibold text-white"
                    style={{ backgroundColor: ACCENT }}
                  >
                    Open {providerLabel(intent.provider)} checkout
                  </a>
                )}
            </dl>
          )}
          {intent && !done && !login && (
            <p className="mt-4 flex items-center gap-2 text-xs text-zinc-500">
              <Loader2 className="size-3.5 animate-spin" aria-hidden />
              Waiting for payment confirmation…
            </p>
          )}
        </div>

        {login && (
          <div className="mt-4">
            <CredentialsCard
              title={
                login.kind === "pppoe" ? "PPPoE credentials" : "Hotspot login"
              }
              description={
                login.kind === "pppoe"
                  ? "Password is shown once. Configure on the CPE or dialer."
                  : "Tap Connect to finish authentication on the router."
              }
              username={login.username}
              password={login.password}
              restoreToken={restore}
              framedPool={login.framed_pool}
              accent={ACCENT}
              linkLogin={linkLogin || null}
            />
          </div>
        )}
      </div>
    </div>
  );
}

function Row({
  label,
  value,
  mono,
}: {
  label: string;
  value: string;
  mono?: boolean;
}) {
  return (
    <div className="flex justify-between gap-3">
      <dt className="text-zinc-500">{label}</dt>
      <dd
        className={
          mono
            ? "break-all text-right font-mono text-xs text-zinc-900"
            : "text-right font-semibold text-zinc-900"
        }
      >
        {value}
      </dd>
    </div>
  );
}
