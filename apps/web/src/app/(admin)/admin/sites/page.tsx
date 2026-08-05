"use client";

import { useCallback, useEffect, useState } from "react";
import { Loader2, Radio, RefreshCw, Server } from "lucide-react";
import { AdminLogin } from "@/components/admin/admin-login";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { CreateSiteSheet } from "@/components/admin/create-site-sheet";
import { CreateRouterSheet } from "@/components/admin/create-router-sheet";
import { RouterBootstrapDialog } from "@/components/admin/router-bootstrap-dialog";
import { authFetch, type Router, type Site } from "@/lib/api";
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
      title="Sites & Routers Command"
      subtitle="Fleet hierarchy, NAS identification, and MikroTik RouterOS deployment scripts"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">Fleet Inventory</h2>
            <p className="text-sm text-muted-foreground">
              Enforcement mode: <code className="font-mono text-xs text-primary bg-primary/10 px-1 py-0.5 rounded">radius</code> (FreeRADIUS SQL) or{" "}
              <code className="font-mono text-xs text-primary bg-primary/10 px-1 py-0.5 rounded">socket</code> (Direct WG tunnel).
            </p>
          </div>
          <div className="flex items-center gap-2">
            <CreateSiteSheet token={token} onSuccess={() => void load()} />
            <CreateRouterSheet token={token} sites={sites} onSuccess={() => void load()} />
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
            <AlertTitle>Load failed</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        <div className="grid gap-6 md:grid-cols-3">
          {/* Sites Card */}
          <Card size="sm" className="md:col-span-1">
            <CardHeader>
              <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
                <Radio className="size-4 text-primary" />
                Physical Sites ({sites.length})
              </CardTitle>
              <CardDescription>Logical or geographical network regions.</CardDescription>
            </CardHeader>
            <CardContent>
              {loading && sites.length === 0 ? (
                <Skeleton className="h-20 w-full" />
              ) : sites.length === 0 ? (
                <p className="text-xs text-muted-foreground py-4">No sites created yet.</p>
              ) : (
                <ul className="space-y-2">
                  {sites.map((s) => (
                    <li
                      key={s.id}
                      className="flex items-center justify-between border border-border/70 rounded-none p-3 text-sm bg-card/40"
                    >
                      <div className="space-y-0.5">
                        <p className="font-medium text-foreground">{s.name}</p>
                        <p className="font-mono text-[10px] text-muted-foreground">
                          TZ: {s.timezone || "Africa/Lagos"}
                        </p>
                      </div>
                      <Badge variant="outline" className="font-mono text-[10px]">
                        {s.id.slice(0, 6)}…
                      </Badge>
                    </li>
                  ))}
                </ul>
              )}
            </CardContent>
          </Card>

          {/* Routers Table Card */}
          <Card size="sm" className="md:col-span-2">
            <CardHeader>
              <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
                <Server className="size-4 text-emerald-500" />
                NAS Routers ({routers.length})
              </CardTitle>
              <CardDescription>
                MikroTik NAS identifiers, portal slugs, and RouterOS `.rsc` bootstrap scripts.
              </CardDescription>
            </CardHeader>
            <CardContent>
              {loading && routers.length === 0 ? (
                <Skeleton className="h-32 w-full" />
              ) : routers.length === 0 ? (
                <p className="text-xs text-muted-foreground py-6 text-center">
                  No NAS routers registered yet. Click &quot;Add Router&quot; above to register your first gateway.
                </p>
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Router Name</TableHead>
                      <TableHead>Portal Slug</TableHead>
                      <TableHead>NAS Identifier</TableHead>
                      <TableHead>Enforcement</TableHead>
                      <TableHead className="text-right">Action</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {routers.map((r) => (
                      <TableRow key={r.id}>
                        <TableCell className="font-medium">{r.name}</TableCell>
                        <TableCell className="font-mono text-xs text-primary">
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
                            className="uppercase text-[10px]"
                          >
                            {r.enforcement_mode}
                          </Badge>
                        </TableCell>
                        <TableCell className="text-right">
                          <RouterBootstrapDialog
                            token={token}
                            routerId={r.id}
                            routerName={r.name}
                          />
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
