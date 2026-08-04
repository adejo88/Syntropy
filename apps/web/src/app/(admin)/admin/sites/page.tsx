"use client";

import { useCallback, useEffect, useState } from "react";
import { Loader2, RefreshCw } from "lucide-react";
import { AdminLogin } from "@/components/admin/admin-login";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { authFetch } from "@/lib/api";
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

type Site = { id: string; name: string };
type Router = {
  id: string;
  name: string;
  portal_slug: string;
  nas_identifier: string;
  enforcement_mode: string;
  site_id?: string;
};

export default function AdminSitesPage() {
  const { token, login, logout, isAuthed } = useAdminSession();
  const [sites, setSites] = useState<Site[]>([]);
  const [routers, setRouters] = useState<Router[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [sRes, rRes] = await Promise.all([
        authFetch("/v1/sites", token),
        authFetch("/v1/routers", token),
      ]);
      if (!sRes.ok || !rRes.ok) {
        setError("Failed to load fleet data.");
        return;
      }
      const sBody = await sRes.json();
      const rBody = await rRes.json();
      setSites(sBody.items ?? sBody ?? []);
      setRouters(rBody.items ?? rBody ?? []);
    } catch {
      setError("Could not reach API.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  // Defer so first paint is stable; then fetch fleet data.
  useEffect(() => {
    if (!isAuthed) return;
    const t = window.setTimeout(() => {
      void load();
    }, 0);
    return () => window.clearTimeout(t);
  }, [isAuthed, load]);

  if (!isAuthed) {
    return <AdminLogin onSuccess={login} />;
  }

  return (
    <AdminShell
      title="Sites & routers"
      subtitle="Fleet"
      onLogout={logout}
    >
      <div className="mx-auto max-w-5xl space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight">Fleet</h2>
            <p className="text-sm text-muted-foreground">
              Enforcement mode: <code className="font-mono">radius</code> or{" "}
              <code className="font-mono">socket</code> (Phase 4).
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
            <AlertTitle>Load failed</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        <div className="grid gap-4 md:grid-cols-2">
          <Card size="sm">
            <CardHeader>
              <CardTitle className="normal-case tracking-tight text-base">
                Sites
              </CardTitle>
              <CardDescription>Physical or logical locations.</CardDescription>
            </CardHeader>
            <CardContent>
              {loading && sites.length === 0 ? (
                <Skeleton className="h-20 w-full" />
              ) : sites.length === 0 ? (
                <p className="text-sm text-muted-foreground">No sites yet.</p>
              ) : (
                <ul className="space-y-2">
                  {sites.map((s) => (
                    <li
                      key={s.id}
                      className="flex items-center justify-between border border-border px-3 py-2 text-sm"
                    >
                      <span className="font-medium">{s.name}</span>
                      <span className="font-mono text-xs text-muted-foreground">
                        {s.id.slice(0, 8)}…
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </CardContent>
          </Card>

          <Card size="sm" className="md:col-span-2">
            <CardHeader>
              <CardTitle className="normal-case tracking-tight text-base">
                Routers
              </CardTitle>
              <CardDescription>
                NAS identity, portal slug, and enforcement.
              </CardDescription>
            </CardHeader>
            <CardContent>
              {loading && routers.length === 0 ? (
                <Skeleton className="h-24 w-full" />
              ) : routers.length === 0 ? (
                <p className="text-sm text-muted-foreground">No routers yet.</p>
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Name</TableHead>
                      <TableHead>Portal</TableHead>
                      <TableHead>NAS</TableHead>
                      <TableHead>Mode</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {routers.map((r) => (
                      <TableRow key={r.id}>
                        <TableCell className="font-medium">{r.name}</TableCell>
                        <TableCell className="font-mono text-xs">
                          {r.portal_slug}
                        </TableCell>
                        <TableCell className="font-mono text-xs">
                          {r.nas_identifier}
                        </TableCell>
                        <TableCell>
                          <Badge
                            variant={
                              r.enforcement_mode === "socket"
                                ? "default"
                                : "secondary"
                            }
                          >
                            {r.enforcement_mode}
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
      </div>
    </AdminShell>
  );
}
