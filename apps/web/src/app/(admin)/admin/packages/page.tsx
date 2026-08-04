"use client";

import { useCallback, useEffect, useState } from "react";
import { Loader2, Plus, RefreshCw } from "lucide-react";
import { toast } from "sonner";
import { AdminLogin } from "@/components/admin/admin-login";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { authFetch, formatNaira } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";

type Pkg = {
  id: string;
  name: string;
  service_type: string;
  price_kobo: number;
  duration_sec: number;
  rate_limit: string;
  active: boolean;
  framed_pool?: string | null;
};

export default function AdminPackagesPage() {
  const { token, login, logout, isAuthed } = useAdminSession();
  const [items, setItems] = useState<Pkg[]>([]);
  const [loading, setLoading] = useState(false);
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [name, setName] = useState("1 Hour");
  const [serviceType, setServiceType] = useState<"hotspot" | "pppoe">("hotspot");
  const [priceKobo, setPriceKobo] = useState(50000);
  const [durationSec, setDurationSec] = useState(3600);
  const [rateLimit, setRateLimit] = useState("2M/5M");
  const [framedPool, setFramedPool] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await authFetch("/v1/packages", token);
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const body = await res.json();
      setItems(body.items ?? []);
    } catch {
      setError("Could not reach API.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    if (!isAuthed) return;
    const t = window.setTimeout(() => {
      void load();
    }, 0);
    return () => window.clearTimeout(t);
  }, [isAuthed, load]);

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setCreating(true);
    setError(null);
    try {
      const res = await authFetch("/v1/packages", token, {
        method: "POST",
        body: JSON.stringify({
          name,
          service_type: serviceType,
          price_kobo: priceKobo,
          duration_sec: durationSec,
          rate_limit: rateLimit,
          shared_users: 1,
          framed_pool:
            serviceType === "pppoe" && framedPool ? framedPool : undefined,
        }),
      });
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      toast.success("Package created");
      await load();
    } catch {
      setError("Create failed.");
    } finally {
      setCreating(false);
    }
  }

  if (!isAuthed) {
    return <AdminLogin onSuccess={login} />;
  }

  return (
    <AdminShell title="Packages" subtitle="Catalog" onLogout={logout}>
      <div className="mx-auto max-w-5xl space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight">Catalog</h2>
            <p className="text-sm text-muted-foreground">
              Hotspot and PPPoE packages sold via Gate and agents.
            </p>
          </div>
          <Button
            type="button"
            variant="outline"
            onClick={() => void load()}
            disabled={loading}
          >
            {loading ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <RefreshCw className="size-4" />
            )}
            Refresh
          </Button>
        </div>

        {error && (
          <Alert variant="destructive">
            <AlertTitle>Error</AlertTitle>
            <AlertDescription className="break-all text-xs">
              {error}
            </AlertDescription>
          </Alert>
        )}

        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2 normal-case tracking-tight text-base">
              <Plus className="size-4 text-primary" aria-hidden />
              Create package
            </CardTitle>
            <CardDescription>
              Min price ₦50 (5000 kobo). PPPoE can set framed pool.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <form
              onSubmit={create}
              className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3"
            >
              <div className="space-y-2">
                <Label htmlFor="name">Name</Label>
                <Input
                  id="name"
                  required
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="svc">Service type</Label>
                <select
                  id="svc"
                  className="h-10 w-full border-b border-input bg-transparent text-sm outline-none focus-visible:border-ring"
                  value={serviceType}
                  onChange={(e) =>
                    setServiceType(e.target.value as "hotspot" | "pppoe")
                  }
                >
                  <option value="hotspot">hotspot</option>
                  <option value="pppoe">pppoe</option>
                </select>
              </div>
              <div className="space-y-2">
                <Label htmlFor="price">Price (kobo)</Label>
                <Input
                  id="price"
                  type="number"
                  min={5000}
                  required
                  value={priceKobo}
                  onChange={(e) => setPriceKobo(Number(e.target.value))}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="dur">Duration (sec)</Label>
                <Input
                  id="dur"
                  type="number"
                  min={60}
                  required
                  value={durationSec}
                  onChange={(e) => setDurationSec(Number(e.target.value))}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="rate">Rate limit</Label>
                <Input
                  id="rate"
                  required
                  value={rateLimit}
                  onChange={(e) => setRateLimit(e.target.value)}
                  className="font-mono"
                />
              </div>
              {serviceType === "pppoe" && (
                <div className="space-y-2">
                  <Label htmlFor="pool">Framed pool</Label>
                  <Input
                    id="pool"
                    value={framedPool}
                    onChange={(e) => setFramedPool(e.target.value)}
                    placeholder="pppoe-pool"
                    className="font-mono"
                  />
                </div>
              )}
              <div className="flex items-end sm:col-span-2 lg:col-span-3">
                <Button type="submit" disabled={creating} aria-busy={creating}>
                  {creating ? (
                    <>
                      <Loader2 className="size-4 animate-spin" />
                      Creating…
                    </>
                  ) : (
                    "Create package"
                  )}
                </Button>
              </div>
            </form>
          </CardContent>
        </Card>

        <Card size="sm">
          <CardHeader>
            <CardTitle className="normal-case tracking-tight text-base">
              Active packages
            </CardTitle>
          </CardHeader>
          <CardContent>
            {loading && items.length === 0 ? (
              <Skeleton className="h-24 w-full" />
            ) : items.length === 0 ? (
              <p className="text-sm text-muted-foreground">No packages yet.</p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Name</TableHead>
                    <TableHead>Type</TableHead>
                    <TableHead>Price</TableHead>
                    <TableHead>Duration</TableHead>
                    <TableHead>Rate</TableHead>
                    <TableHead>Status</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((p) => (
                    <TableRow key={p.id}>
                      <TableCell className="font-medium">{p.name}</TableCell>
                      <TableCell>
                        <Badge variant="secondary">{p.service_type}</Badge>
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        {formatNaira(p.price_kobo)}
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        {Math.round(p.duration_sec / 60)}m
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        {p.rate_limit}
                      </TableCell>
                      <TableCell>
                        <Badge variant={p.active ? "default" : "outline"}>
                          {p.active ? "active" : "off"}
                        </Badge>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      </div>
    </AdminShell>
  );
}
