"use client";

import { useParams, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { Wifi } from "lucide-react";
import {
  createIntent,
  fetchPackages,
  type PortalPackage,
} from "@/lib/api";
import { PackageCard } from "@/components/portal/package-card";
import {
  Card,
  CardContent,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";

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
        if (!cancelled)
          setError(e instanceof Error ? e.message : "Failed to load packages");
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
    <div className="mx-auto flex min-h-dvh w-full max-w-lg flex-col bg-background px-4 py-8 text-foreground">
      <div className="mb-8 flex items-start gap-3">
        <div className="flex size-11 shrink-0 items-center justify-center border border-primary/30 bg-primary/10">
          <Wifi className="size-5 text-primary" aria-hidden />
        </div>
        <div>
          <p className="font-mono text-[10px] font-semibold tracking-widest text-primary uppercase">
            Gate
          </p>
          <h1 className="text-2xl font-semibold tracking-tight">
            {site || "WiFi access"}
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">
            Choose a package to get online.
          </p>
        </div>
      </div>

      <div className="mb-6 space-y-2">
        <Label htmlFor="phone">Phone (optional)</Label>
        <Input
          id="phone"
          type="tel"
          inputMode="tel"
          autoComplete="tel"
          placeholder="23480…"
          value={phone}
          onChange={(e) => setPhone(e.target.value)}
        />
        <p className="text-xs text-muted-foreground">
          Used for receipts and restore links when configured.
        </p>
      </div>

      {loading && (
        <div className="space-y-3" aria-busy="true" aria-label="Loading packages">
          <Skeleton className="h-32 w-full" />
          <Skeleton className="h-32 w-full" />
        </div>
      )}

      {error && (
        <Alert variant="destructive" className="mb-4">
          <AlertTitle>Could not continue</AlertTitle>
          <AlertDescription className="break-words">{error}</AlertDescription>
        </Alert>
      )}

      <ul className="flex flex-col gap-3">
        {items.map((pkg) => (
          <li key={pkg.id}>
            <PackageCard
              pkg={pkg}
              buying={buying === pkg.id}
              onBuy={buy}
            />
          </li>
        ))}
      </ul>

      {!loading && items.length === 0 && !error && (
        <Card>
          <CardContent className="py-8 text-center text-sm text-muted-foreground">
            No active packages for this site.
          </CardContent>
        </Card>
      )}
    </div>
  );
}
