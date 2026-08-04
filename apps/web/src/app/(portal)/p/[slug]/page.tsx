"use client";

import { useParams, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import {
  createIntent,
  fetchPackages,
  formatNaira,
  type PortalPackage,
} from "@/lib/api";

export default function PortalPackagesPage() {
  const params = useParams<{ slug: string }>();
  const router = useRouter();
  const slug = params.slug;
  const [site, setSite] = useState("");
  const [items, setItems] = useState<PortalPackage[]>([]);
  const [phone, setPhone] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [buying, setBuying] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const data = await fetchPackages(slug);
        if (!cancelled) {
          setSite(data.site_name);
          setItems(data.items);
        }
      } catch (e) {
        if (!cancelled) setError(e instanceof Error ? e.message : "Failed to load");
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [slug]);

  async function buy(pkg: PortalPackage) {
    setBuying(pkg.id);
    setError(null);
    try {
      const intent = await createIntent({
        package_id: pkg.id,
        router_slug: slug,
        phone: phone || undefined,
      });
      // Mock/lab: open Paystack URL if present, then poll status page
      const authURL = String(intent.authorization_url ?? "");
      if (authURL && !authURL.includes("/mock/")) {
        window.location.assign(authURL);
        return;
      }
      router.push(`/p/${slug}/intent/${intent.id}`);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Checkout failed");
    } finally {
      setBuying(null);
    }
  }

  return (
    <main className="mx-auto min-h-full w-full max-w-lg px-4 py-10">
      <p className="font-mono text-[10px] uppercase tracking-[0.25em] text-cyan-400">
        Syntropy Gate
      </p>
      <h1 className="mt-2 text-2xl font-semibold tracking-tight">
        {site || "WiFi access"}
      </h1>
      <p className="mt-1 text-sm text-zinc-500">Choose a package to get online.</p>

      <label className="mt-6 block text-xs text-zinc-500">
        Phone (optional)
        <input
          className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-2 text-sm text-zinc-100 outline-none focus:border-cyan-500"
          placeholder="23480…"
          value={phone}
          onChange={(e) => setPhone(e.target.value)}
        />
      </label>

      {loading && <p className="mt-8 text-sm text-zinc-500">Loading packages…</p>}
      {error && (
        <p className="mt-4 rounded-lg border border-red-900/50 bg-red-950/40 px-3 py-2 text-sm text-red-300">
          {error}
        </p>
      )}

      <ul className="mt-6 space-y-3">
        {items.map((pkg) => (
          <li
            key={pkg.id}
            className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4"
          >
            <div className="flex items-start justify-between gap-3">
              <div>
                <p className="font-medium text-zinc-100">{pkg.name}</p>
                <p className="mt-1 font-mono text-xs text-zinc-500">
                  {Math.round(pkg.duration_sec / 60)} min · {pkg.rate_limit}
                </p>
              </div>
              <p className="text-cyan-300">{formatNaira(pkg.price_kobo)}</p>
            </div>
            <button
              type="button"
              disabled={buying === pkg.id}
              onClick={() => buy(pkg)}
              className="mt-4 w-full rounded-lg bg-cyan-500 px-4 py-2.5 text-sm font-medium text-zinc-950 transition hover:bg-cyan-400 disabled:opacity-50"
            >
              {buying === pkg.id ? "Starting…" : "Pay & connect"}
            </button>
          </li>
        ))}
      </ul>
    </main>
  );
}
