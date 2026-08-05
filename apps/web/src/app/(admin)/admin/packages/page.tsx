"use client";

import { useCallback, useEffect, useState } from "react";
import { Loader2, Package as PackageIcon, RefreshCw, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { AdminLogin } from "@/components/admin/admin-login";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { CreatePackageSheet } from "@/components/admin/create-package-sheet";
import { authFetch, formatDuration, formatNaira, type PortalPackage } from "@/lib/api";
import { Button } from "@/components/ui/button";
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

export default function AdminPackagesPage() {
  const { token, login, logout, isAuthed } = useAdminSession();
  const [items, setItems] = useState<PortalPackage[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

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
      setItems(body.items ?? body ?? []);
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

  const handleDelete = async (pkgId: string) => {
    if (!confirm("Are you sure you want to deactivate or remove this package?")) return;
    try {
      const res = await authFetch(`/v1/packages/${pkgId}`, token, {
        method: "DELETE",
      });
      if (res.ok) {
        toast.success("Package updated");
        void load();
      } else {
        toast.error("Could not remove package");
      }
    } catch {
      toast.error("Network error");
    }
  };

  if (!isAuthed) {
    return <AdminLogin onSuccess={login} />;
  }

  return (
    <AdminShell title="Package & Tariff Catalog" subtitle="Hotspot & PPPoE Plans" onLogout={logout}>
      <div className="w-full space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">Package Catalog</h2>
            <p className="text-sm text-muted-foreground">
              Hotspot and PPPoE plans offered on captive portal Gate and agent POS desks.
            </p>
          </div>
          <div className="flex items-center gap-2">
            <CreatePackageSheet token={token} onSuccess={() => void load()} />
            <Button
              type="button"
              variant="outline"
              size="sm"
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
        </div>

        {error && (
          <Alert variant="destructive">
            <AlertTitle>Error</AlertTitle>
            <AlertDescription className="break-all text-xs">
              {error}
            </AlertDescription>
          </Alert>
        )}

        <Card size="sm">
          <CardHeader>
            <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
              <PackageIcon className="size-4 text-primary" />
              Active Tariffs & Plans ({items.length})
            </CardTitle>
            <CardDescription>
              Configured speed limits, duration, pricing in Naira, and RADIUS rate attributes.
            </CardDescription>
          </CardHeader>
          <CardContent>
            {loading && items.length === 0 ? (
              <Skeleton className="h-32 w-full" />
            ) : items.length === 0 ? (
              <p className="text-xs text-muted-foreground py-6 text-center">
                No package tariffs created yet. Click &quot;Create Package&quot; above to define your first tariff plan.
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Package Name</TableHead>
                    <TableHead>Type</TableHead>
                    <TableHead>Price (NGN)</TableHead>
                    <TableHead>Duration</TableHead>
                    <TableHead>Speed Limit</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead className="text-right">Action</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((p) => (
                    <TableRow key={p.id}>
                      <TableCell className="font-medium">{p.name}</TableCell>
                      <TableCell>
                        <Badge
                          variant={p.service_type === "pppoe" ? "default" : "secondary"}
                          className="uppercase text-[10px]"
                        >
                          {p.service_type}
                        </Badge>
                      </TableCell>
                      <TableCell className="font-mono text-xs font-semibold text-primary">
                        {formatNaira(p.price_kobo)}
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        {formatDuration(p.duration_sec)}
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        <Badge variant="outline" className="font-mono">
                          {p.rate_limit}
                        </Badge>
                      </TableCell>
                      <TableCell>
                        <Badge variant={p.active !== false ? "default" : "outline"} className="text-[10px]">
                          {p.active !== false ? "Active" : "Disabled"}
                        </Badge>
                      </TableCell>
                      <TableCell className="text-right">
                        <Button
                          variant="ghost"
                          size="xs"
                          onClick={() => void handleDelete(p.id)}
                          className="text-muted-foreground hover:text-destructive"
                        >
                          <Trash2 className="size-3.5" />
                        </Button>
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
