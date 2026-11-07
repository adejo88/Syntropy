"use client";

import { useEffect, useState } from "react";
import { authFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";

type BillingView = {
  status?: string;
};

// Owner-only. Hidden when platform billing is off (404) or the price is not
// configured (503). The checkout URL is the only thing the API returns.
export function PlatformBillingBanner({
  token,
  role,
}: {
  token: string;
  role?: string;
}) {
  const [status, setStatus] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (role !== "owner") return;
    let cancel = false;
    (async () => {
      try {
        const res = await authFetch("/v1/platform/billing", token);
        if (cancel || res.status === 404 || res.status === 503 || !res.ok) {
          return;
        }
        const body = (await res.json()) as BillingView;
        if (!cancel) setStatus(body.status ?? null);
      } catch {
        if (!cancel) setStatus(null);
      }
    })();
    return () => {
      cancel = true;
    };
  }, [token, role]);

  if (role !== "owner" || (status !== "past_due" && status !== "suspended")) {
    return null;
  }

  async function checkout() {
    setBusy(true);
    setError("");
    try {
      const res = await authFetch("/v1/platform/billing/checkout", token, {
        method: "POST",
        body: "{}",
      });
      if (!res.ok) {
        setError("Checkout could not start.");
        return;
      }
      const body = (await res.json()) as { authorization_url?: string };
      if (!body.authorization_url) {
        setError("Checkout could not start.");
        return;
      }
      window.location.assign(body.authorization_url);
    } catch {
      setError("Checkout could not start.");
    } finally {
      setBusy(false);
    }
  }

  const title =
    status === "suspended" ? "Subscription suspended" : "Payment past due";
  return (
    <div className="mb-6 rounded-md border border-amber-300 bg-amber-50 p-4 text-sm dark:border-amber-900 dark:bg-amber-950/40">
      <p className="font-medium">{title}</p>
      <p className="mt-1 text-muted-foreground">
        Renew the Syntropy plan for this company to keep selling and enrolling.
      </p>
      <Button
        className="mt-3"
        type="button"
        disabled={busy}
        onClick={() => void checkout()}
      >
        {busy ? "Starting checkout…" : "Continue to checkout"}
      </Button>
      {error ? <p className="mt-2 text-destructive">{error}</p> : null}
    </div>
  );
}
