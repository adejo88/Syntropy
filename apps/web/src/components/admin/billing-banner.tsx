"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { loadBilling } from "@/lib/billing-client";
import type { BillingView } from "@/lib/billing";

export function BillingBanner({ token }: { token: string | null }) {
  const pathname = usePathname();
  const params = useSearchParams();
  const [view, setView] = useState<BillingView | null>(null);
  const onBilling =
    pathname === "/admin/settings" && params.get("tab") === "billing";

  useEffect(() => {
    if (!token || onBilling) return;
    const request = new AbortController();
    const timer = window.setTimeout(() => {
      void loadBilling(token, request.signal)
        .then((next) => {
          if (!request.signal.aborted) setView(next);
        })
        .catch(() => {
          /* A missing billing route leaves the rest of the console usable. */
        });
    }, 0);
    return () => {
      window.clearTimeout(timer);
      request.abort();
    };
  }, [onBilling, token]);

  if (!view || view.subscription.billing_source !== "paystack") return null;
  const status = view.subscription.status;
  if (status !== "past_due" && status !== "suspended" && status !== "pending") {
    return null;
  }
  const text =
    status === "suspended"
      ? "The Syntropy subscription is suspended. Selling and new routers stay off until the owner pays."
      : status === "past_due"
        ? "The Syntropy renewal is past due. Selling can continue. New sites and routers wait until it is paid."
        : "The Syntropy subscription is waiting for payment.";
  return (
    <div
      role="status"
      className="flex flex-wrap items-center justify-between gap-3 border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm"
    >
      <p>{text}</p>
      <Link
        href="/admin/settings?tab=billing"
        className="inline-flex min-h-11 items-center font-medium underline"
      >
        Open billing
      </Link>
    </div>
  );
}
