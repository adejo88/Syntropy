"use client";

import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import { apiBase, formatNaira, getIntent } from "@/lib/api";

type Intent = {
  id: string;
  status: string;
  amount_kobo: number;
  paystack_reference: string;
  authorization_url?: string;
  public_key?: string;
  entitlement_id?: string;
  hotspot_login?: { username: string; password: string };
};

export default function IntentStatusPage() {
  const params = useParams<{ slug: string; intentId: string }>();
  const [intent, setIntent] = useState<Intent | null>(null);
  const [login, setLogin] = useState<{ username: string; password: string } | null>(
    null,
  );
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    const tick = async () => {
      try {
        const data = await getIntent(params.intentId);
        if (cancelled) return;
        setIntent(data);
        if (
          (data.status === "fulfilled" || data.status === "fulfillment_pending") &&
          data.entitlement_id
        ) {
          // reveal credentials once available
          const res = await fetch(
            `${apiBase()}/v1/portal/entitlements/${data.entitlement_id}/hotspot_login`,
          );
          if (res.ok) {
            const body = await res.json();
            if (body.hotspot_login?.password) {
              setLogin(body.hotspot_login);
            }
          }
        }
      } catch (e) {
        if (!cancelled) setError(e instanceof Error ? e.message : "poll failed");
      }
    };
    tick();
    const id = setInterval(tick, 2000);
    return () => {
      cancelled = true;
      clearInterval(id);
    };
  }, [params.intentId]);

  return (
    <main className="mx-auto min-h-full w-full max-w-lg px-4 py-10">
      <p className="font-mono text-[10px] uppercase tracking-[0.25em] text-cyan-400">
        Syntropy Gate
      </p>
      <h1 className="mt-2 text-2xl font-semibold">Payment status</h1>

      {error && (
        <p className="mt-4 text-sm text-red-300">{error}</p>
      )}

      {intent && (
        <div className="mt-6 space-y-3 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 text-sm">
          <Row label="Status" value={intent.status} />
          <Row label="Amount" value={formatNaira(intent.amount_kobo)} />
          <Row label="Reference" value={intent.paystack_reference} mono />
          {intent.authorization_url && (
            <a
              className="block text-cyan-400 underline"
              href={intent.authorization_url}
            >
              Open Paystack checkout
            </a>
          )}
        </div>
      )}

      {login && (
        <div className="mt-6 rounded-xl border border-cyan-900/40 bg-cyan-950/30 p-4">
          <p className="text-sm font-medium text-cyan-200">Hotspot login</p>
          <p className="mt-2 font-mono text-xs text-zinc-300">
            user: {login.username}
          </p>
          <p className="font-mono text-xs text-zinc-300">pass: {login.password}</p>
          <p className="mt-3 text-xs text-zinc-500">
            Use these on the MikroTik login page, or wait for captive redirect.
            Password is shown once.
          </p>
        </div>
      )}

      <p className="mt-8 text-xs text-zinc-600">
        Lab tip: simulate Paystack webhook with{" "}
        <code className="font-mono">scripts/phase1-demo.sh</code>.
      </p>
    </main>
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
      <span className="text-zinc-500">{label}</span>
      <span className={mono ? "font-mono text-xs text-zinc-200" : "text-zinc-200"}>
        {value}
      </span>
    </div>
  );
}
