"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import {
  ArrowLeft,
  Loader2,
  Radio,
  RefreshCw,
  Settings2,
  ShieldBan,
  Wrench,
} from "lucide-react";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { RouterOverviewPanel } from "@/components/admin/router-settings/overview-panel";
import { RouterDetailsPanel } from "@/components/admin/router-settings/details-panel";
import { RouterNetworkPanel } from "@/components/admin/router-settings/network-panel";
import { RouterManagementPanel } from "@/components/admin/router-settings/management-panel";
import {
  authFetch,
  fetchRouterStatuses,
  type Router,
  type RouterStatus,
} from "@/lib/api";
import { Button, buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { RouterOnlineDevicesCard } from "@/components/admin/router-settings/online-devices-card";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Skeleton } from "@/components/ui/skeleton";

export default function RouterSettingsPage() {
  const { id } = useParams<{ id: string }>();
  const { token, logout } = useAdminSession();
  const [router, setRouter] = useState<Router | null>(null);
  const [status, setStatus] = useState<RouterStatus | null>(null);
  const [tab, setTab] = useState("overview");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    if (!id) return;
    setError(null);
    try {
      const res = await authFetch(`/v1/routers/${id}`, token);
      if (!res.ok) {
        setError("Router not found.");
        setRouter(null);
        return;
      }
      const body = (await res.json()) as Router;
      setRouter(body);
      const map = await fetchRouterStatuses(token, [id]);
      setStatus(map.get(id) ?? null);
    } catch {
      setError("Could not load router.");
    } finally {
      setLoading(false);
    }
  }, [id, token]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  useEffect(() => {
    if (!id) return;
    const tick = window.setInterval(() => {
      void fetchRouterStatuses(token, [id]).then((map) =>
        setStatus(map.get(id) ?? null),
      );
    }, 15000);
    return () => window.clearInterval(tick);
  }, [id, token]);

  return (
    <AdminShell
      title={router?.name ? `${router.name} settings` : "Router settings"}
      subtitle="Details, anti-sharing, and management for this NAS"
      onLogout={logout}
    >
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <Link
            href="/admin/sites"
            className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
          >
            <ArrowLeft className="size-4" />
            Fleet
          </Link>
          {id ? (
            <Link
              href={`/admin/routers/${id}/configure`}
              className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
            >
              <Wrench className="size-4" />
              Stage 2 wizard
            </Link>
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

        {error ? (
          <Alert variant="destructive">
            <AlertTitle>Error</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        ) : null}

        {loading && !router ? (
          <Skeleton className="h-64 w-full" />
        ) : router ? (
          <Tabs value={tab} onValueChange={setTab}>
            <TabsList variant="line" className="h-11 w-full justify-start">
              <TabsTrigger value="overview" className="min-h-9 gap-2 px-4">
                <Radio className="size-3.5" />
                Overview
              </TabsTrigger>
              <TabsTrigger value="details" className="min-h-9 gap-2 px-4">
                <Settings2 className="size-3.5" />
                Details
              </TabsTrigger>
              <TabsTrigger value="network" className="min-h-9 gap-2 px-4">
                <ShieldBan className="size-3.5" />
                Network
              </TabsTrigger>
              <TabsTrigger value="management" className="min-h-9 gap-2 px-4">
                <Wrench className="size-3.5" />
                Management
              </TabsTrigger>
            </TabsList>
            <TabsContent value="overview" className="mt-4">
              <RouterOverviewPanel router={router} status={status} />
              <div className="mt-4">
                <RouterOnlineDevicesCard token={token} routerId={router.id} />
              </div>
            </TabsContent>
            <TabsContent value="details" className="mt-4">
              <RouterDetailsPanel
                key={`${router.name}-${router.portal_slug}-${router.status ?? ""}`}
                token={token}
                router={router}
                onSaved={() => void load()}
              />
            </TabsContent>
            <TabsContent value="network" className="mt-4">
              <RouterNetworkPanel
                key={router.anti_sharing ? "anti-on" : "anti-off"}
                token={token}
                router={router}
                online={Boolean(status?.online)}
                onSaved={() => void load()}
              />
            </TabsContent>
            <TabsContent value="management" className="mt-4">
              <RouterManagementPanel
                token={token}
                router={router}
                status={status}
                onSaved={() => void load()}
              />
            </TabsContent>
          </Tabs>
        ) : null}
      </div>
    </AdminShell>
  );
}
