"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  ChevronDown,
  ChevronRight,
  Loader2,
  MapPin,
  RefreshCw,
  Server,
} from "lucide-react";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { CreateSiteSheet } from "@/components/admin/create-site-sheet";
import { AddRouterModal } from "@/components/admin/add-router-modal";
import { RouterResumeActions } from "@/components/admin/router-resume-actions";
import { RouterSetupDialog } from "@/components/admin/router-setup-dialog";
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
import {
  RouterMetricCard,
  type FleetRouterRow,
} from "@/components/admin/router-fleet-card";

export default function AdminSitesPage() {
  const { token, logout } = useAdminSession();
  const [addRouterSite, setAddRouterSite] = useState<string | null>(null);
  const [setupRouterId, setSetupRouterId] = useState<string | null>(null);
  const setupReturnFocus = useRef<HTMLElement | null>(null);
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

  useEffect(() => {
    if (routers.length === 0) return;
    const tick = window.setInterval(() => {
      void fetchRouterStatuses(
        token,
        routers.map((r) => r.id),
      ).then(setStatusById);
    }, 15000);
    return () => window.clearInterval(tick);
  }, [token, routers]);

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
      subtitle="Expand a site to see its live router grid. Use Block tethering on each NAS so a paid phone cannot share Personal Hotspot."
      onLogout={logout}
    >
      <AddRouterModal
        token={token}
        sites={sites}
        defaultSiteId={addRouterSite ?? undefined}
        open={addRouterSite !== null}
        onOpenChange={(o: boolean) => {
          if (!o) setAddRouterSite(null);
        }}
        onCreated={(routerId) => setSetupRouterId(routerId)}
      />
      <RouterSetupDialog
        token={token}
        routerId={setupRouterId}
        open={setupRouterId !== null}
        onOpenChange={(next) => {
          if (!next) setSetupRouterId(null);
        }}
        returnFocusRef={setupReturnFocus}
      />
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
            {sites.length > 0 ? (
              <Button
                type="button"
                size="sm"
                onClick={(event) => {
                  setupReturnFocus.current = event.currentTarget;
                  setAddRouterSite("");
                }}
              >
                Add router
              </Button>
            ) : null}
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
                        <Button
                          type="button"
                          variant="outline"
                          size="xs"
                          onClick={(event) => {
                            setupReturnFocus.current = event.currentTarget;
                            setAddRouterSite(site.id);
                          }}
                        >
                          Add router
                        </Button>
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
                            <Button
                              type="button"
                              size="sm"
                              onClick={(event) => {
                                setupReturnFocus.current = event.currentTarget;
                                setAddRouterSite(site.id);
                              }}
                            >
                              Register first router
                            </Button>
                          </div>
                        ) : (
                          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3">
                            {siteRouters.map((r) => {
                              const row: FleetRouterRow = {
                                router: r,
                                status: statusById.get(r.id) ?? null,
                              };
                              return (
                                <RouterMetricCard
                                  key={r.id}
                                  row={row}
                                  token={token}
                                  footer={
                                    <RouterResumeActions
                                      token={token}
                                      router={r}
                                      status={statusById.get(r.id) ?? null}
                                      onResume={(opener) => {
                                        setupReturnFocus.current = opener;
                                        setSetupRouterId(r.id);
                                      }}
                                    />
                                  }
                                />
                              );
                            })}
                          </div>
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
                  <CardContent>
                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3">
                      {routersBySite.orphan.map((r) => {
                        const row: FleetRouterRow = {
                          router: r,
                          status: statusById.get(r.id) ?? null,
                        };
                        return (
                          <RouterMetricCard
                            key={r.id}
                            row={row}
                            token={token}
                            footer={
                              <RouterResumeActions
                                token={token}
                                router={r}
                                status={statusById.get(r.id) ?? null}
                                onResume={(opener) => {
                                  setupReturnFocus.current = opener;
                                  setSetupRouterId(r.id);
                                }}
                              />
                            }
                          />
                        );
                      })}
                    </div>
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
