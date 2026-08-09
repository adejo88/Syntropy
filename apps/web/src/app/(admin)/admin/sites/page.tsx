"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import {
  ChevronDown,
  ChevronRight,
  Cpu,
  Loader2,
  MapPin,
  RefreshCw,
  Server,
} from "lucide-react";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { CreateSiteSheet } from "@/components/admin/create-site-sheet";
import { CreateRouterSheet } from "@/components/admin/create-router-sheet";
import { RouterBootstrapDialog } from "@/components/admin/router-bootstrap-dialog";
import {
  RouterStatusBadge,
  formatHandshake,
} from "@/components/admin/router-status-badge";
import {
  authFetch,
  fetchRouterStatuses,
  type Router,
  type RouterStatus,
  type Site,
} from "@/lib/api";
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
import { cn } from "@/lib/utils";

export default function AdminSitesPage() {
  const { token, logout } = useAdminSession();
  const [sites, setSites] = useState<Site[]>([]);
  const [routers, setRouters] = useState<Router[]>([]);
  const [statusById, setStatusById] = useState<Map<string, RouterStatus>>(
    () => new Map(),
  );
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set());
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
      const nextSites: Site[] = sBody.items ?? sBody ?? [];
      const nextRouters: Router[] = rBody.items ?? rBody ?? [];
      setSites(nextSites);
      setRouters(nextRouters);

      // Expand all sites by default when first loaded empty expand set with data
      setExpanded((prev) => {
        if (prev.size > 0) return prev;
        return new Set(nextSites.map((s) => s.id));
      });

      if (nextRouters.length > 0) {
        const statuses = await fetchRouterStatuses(
          token,
          nextRouters.map((r) => r.id),
        );
        setStatusById(statuses);
      } else {
        setStatusById(new Map());
      }
    } catch {
      setError("Could not reach API.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const t = window.setTimeout(() => {
      void load();
    }, 0);
    return () => window.clearTimeout(t);
  }, [load]);

  const routersBySite = useMemo(() => {
    const map = new Map<string, Router[]>();
    for (const s of sites) map.set(s.id, []);
    const orphan: Router[] = [];
    for (const r of routers) {
      const sid = r.site_id;
      if (sid && map.has(sid)) {
        map.get(sid)!.push(r);
      } else if (sid) {
        const list = map.get(sid) ?? [];
        list.push(r);
        map.set(sid, list);
      } else {
        orphan.push(r);
      }
    }
    return { map, orphan };
  }, [sites, routers]);

  const onlineCount = [...statusById.values()].filter((s) => s.online).length;

  const toggle = (siteId: string) => {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(siteId)) next.delete(siteId);
      else next.add(siteId);
      return next;
    });
  };

  return (
    <AdminShell
      title="Sites & routers"
      subtitle="Locations own NAS routers — expand a site to manage its fleet"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">Fleet</h2>
            <p className="text-sm text-muted-foreground">
              <strong className="text-primary font-mono">
                {sites.length}
              </strong>{" "}
              sites ·{" "}
              <strong className="text-primary font-mono">
                {onlineCount}/{routers.length}
              </strong>{" "}
              routers online
            </p>
          </div>
          <div className="flex items-center gap-2">
            <CreateSiteSheet token={token} onSuccess={() => void load()} />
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

        {loading && sites.length === 0 ? (
          <div className="space-y-3">
            <Skeleton className="h-24 w-full" />
            <Skeleton className="h-24 w-full" />
          </div>
        ) : sites.length === 0 ? (
          <Card size="sm">
            <CardHeader>
              <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
                <MapPin className="size-4 text-primary" />
                No sites yet
              </CardTitle>
              <CardDescription>
                Create a physical or logical location first. Routers are always
                registered under a site.
              </CardDescription>
            </CardHeader>
            <CardContent>
              <CreateSiteSheet token={token} onSuccess={() => void load()} />
            </CardContent>
          </Card>
        ) : (
          <ul className="space-y-3">
            {sites.map((site) => {
              const siteRouters = routersBySite.map.get(site.id) ?? [];
              const siteOnline = siteRouters.filter(
                (r) => statusById.get(r.id)?.online,
              ).length;
              const isOpen = expanded.has(site.id);

              return (
                <li key={site.id}>
                  <Card size="sm" className="overflow-hidden">
                    <div className="flex flex-wrap items-center gap-2 border-b border-border/60 px-4 py-3">
                      <button
                        type="button"
                        onClick={() => toggle(site.id)}
                        className="flex min-w-0 flex-1 items-center gap-2 text-left hover:opacity-90"
                        aria-expanded={isOpen}
                      >
                        {isOpen ? (
                          <ChevronDown className="size-4 shrink-0 text-muted-foreground" />
                        ) : (
                          <ChevronRight className="size-4 shrink-0 text-muted-foreground" />
                        )}
                        <MapPin className="size-4 shrink-0 text-primary" />
                        <div className="min-w-0">
                          <p className="font-semibold tracking-tight truncate">
                            {site.name}
                          </p>
                          <p className="text-[11px] text-muted-foreground font-mono">
                            {site.timezone || "Africa/Lagos"} ·{" "}
                            {siteOnline}/{siteRouters.length} routers online
                          </p>
                        </div>
                      </button>
                      <div className="flex items-center gap-2 shrink-0">
                        <Badge variant="outline" className="font-mono text-[10px]">
                          {siteRouters.length} NAS
                        </Badge>
                        <CreateRouterSheet
                          token={token}
                          sites={sites}
                          defaultSiteId={site.id}
                          triggerLabel="Add router"
                          triggerVariant="outline"
                          triggerSize="xs"
                          onSuccess={() => void load()}
                        />
                      </div>
                    </div>

                    {isOpen && (
                      <CardContent className="pt-4 pb-4">
                        {siteRouters.length === 0 ? (
                          <div className="rounded-none border border-dashed border-border px-4 py-8 text-center">
                            <Server className="size-8 mx-auto text-muted-foreground/50 mb-2" />
                            <p className="text-sm text-muted-foreground mb-3">
                              No routers at this site yet.
                            </p>
                            <CreateRouterSheet
                              token={token}
                              sites={sites}
                              defaultSiteId={site.id}
                              triggerLabel="Register first router"
                              onSuccess={() => void load()}
                            />
                          </div>
                        ) : (
                          <ul className="space-y-2">
                            {siteRouters.map((r) => {
                              const st = statusById.get(r.id);
                              return (
                                <li
                                  key={r.id}
                                  className={cn(
                                    "flex flex-col gap-3 border border-border/70 bg-card/40 p-3 sm:flex-row sm:items-center sm:justify-between",
                                  )}
                                >
                                  <div className="min-w-0 space-y-1">
                                    <div className="flex flex-wrap items-center gap-2">
                                      <Server className="size-3.5 text-emerald-500 shrink-0" />
                                      <p className="font-medium text-sm">
                                        {r.name}
                                      </p>
                                      <RouterStatusBadge status={st} />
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
                                    </div>
                                    <p className="font-mono text-[10px] text-muted-foreground pl-5">
                                      portal{" "}
                                      <span className="text-primary">
                                        /p/{r.portal_slug}
                                      </span>{" "}
                                      · NAS {r.nas_identifier} ·{" "}
                                      {formatHandshake(st?.last_handshake_at)}
                                    </p>
                                    {(st?.cpu_load_pct != null ||
                                      st?.memory_used_pct != null) && (
                                      <p className="font-mono text-[10px] text-muted-foreground pl-5 flex items-center gap-1">
                                        <Cpu className="size-3" />
                                        CPU{" "}
                                        {st.cpu_load_pct != null
                                          ? `${st.cpu_load_pct.toFixed(0)}%`
                                          : "—"}{" "}
                                        · MEM{" "}
                                        {st.memory_used_pct != null
                                          ? `${st.memory_used_pct.toFixed(0)}%`
                                          : "—"}
                                        {st.temperature_c != null
                                          ? ` · ${st.temperature_c.toFixed(0)}°C`
                                          : ""}
                                      </p>
                                    )}
                                  </div>
                                  <div className="flex items-center gap-2 shrink-0 sm:pl-4">
                                    <RouterBootstrapDialog
                                      token={token}
                                      routerId={r.id}
                                      routerName={r.name}
                                      portalSlug={r.portal_slug}
                                    />
                                  </div>
                                </li>
                              );
                            })}
                          </ul>
                        )}
                      </CardContent>
                    )}
                  </Card>
                </li>
              );
            })}

            {routersBySite.orphan.length > 0 && (
              <li>
                <Card size="sm">
                  <CardHeader>
                    <CardTitle className="normal-case text-base">
                      Unassigned routers
                    </CardTitle>
                    <CardDescription>
                      Routers without a matching site record.
                    </CardDescription>
                  </CardHeader>
                  <CardContent className="space-y-2">
                    {routersBySite.orphan.map((r) => (
                      <div
                        key={r.id}
                        className="flex items-center justify-between border border-border p-3 text-sm"
                      >
                        <span>{r.name}</span>
                        <RouterBootstrapDialog
                          token={token}
                          routerId={r.id}
                          routerName={r.name}
                          portalSlug={r.portal_slug}
                        />
                      </div>
                    ))}
                  </CardContent>
                </Card>
              </li>
            )}
          </ul>
        )}
      </div>
    </AdminShell>
  );
}
