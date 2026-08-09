"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import {
  CheckCircle2,
  DollarSign,
  Radio,
  TrendingUp,
  Wallet,
  Zap,
  CreditCard,
} from "lucide-react";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { CreateSiteSheet } from "@/components/admin/create-site-sheet";
import { CreateRouterSheet } from "@/components/admin/create-router-sheet";
import { CreatePackageSheet } from "@/components/admin/create-package-sheet";
import { CreateExpenseSheet } from "@/components/admin/create-expense-sheet";
import {
  RouterFleetCard,
  type FleetRouterRow,
} from "@/components/admin/router-fleet-card";
import {
  authFetch,
  fetchRouterStatuses,
  formatNaira,
  type Router,
  type Site,
} from "@/lib/api";
import { buttonVariants } from "@/components/ui/button";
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
import { cn } from "@/lib/utils";

type TelemetryData = {
  revenueKobo: number;
  activeEntitlementsCount: number;
  routersTotal: number;
  routersOnline: number;
  agentFloatKobo: number;
};

type RecentPayment = {
  id: string;
  status: string;
  amount_kobo: number;
  currency: string;
  provider: string;
  package_name: string;
  phone?: string | null;
  created_at: string;
  paid_at?: string | null;
};

export default function AdminHome() {
  const { token, logout } = useAdminSession();
  const [telemetry, setTelemetry] = useState<TelemetryData | null>(null);
  const [fleet, setFleet] = useState<FleetRouterRow[]>([]);
  const [payments, setPayments] = useState<RecentPayment[]>([]);
  const [sites, setSites] = useState<Site[]>([]);
  const [orgName, setOrgName] = useState<string>("Lab WISP");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [orgRes, pnlRes, routersRes, sitesRes, agentsRes, entRes, payRes] =
        await Promise.all([
          authFetch("/v1/orgs/me", token),
          authFetch("/v1/reports/pnl", token),
          authFetch("/v1/routers", token),
          authFetch("/v1/sites", token),
          authFetch("/v1/agents", token),
          authFetch("/v1/entitlements?status=active", token),
          authFetch("/v1/payments/recent", token),
        ]);

      if (orgRes.ok) {
        const oData = await orgRes.json();
        if (oData.name) setOrgName(oData.name);
      }

      let revKobo = 0;
      if (pnlRes.ok) {
        const pnl = await pnlRes.json();
        revKobo = pnl.revenue_kobo ?? 0;
      }

      let rTotal = 0;
      let rOnline = 0;
      let fleetRows: FleetRouterRow[] = [];
      if (routersRes.ok) {
        const rData = await routersRes.json();
        const items = (rData.items ?? rData ?? []) as Router[];
        rTotal = items.length;
        if (items.length > 0) {
          const statuses = await fetchRouterStatuses(
            token,
            items.map((r) => r.id),
          );
          rOnline = [...statuses.values()].filter((s) => s.online).length;
          fleetRows = items.map((router) => ({
            router,
            status: statuses.get(router.id) ?? null,
          }));
        }
      }
      setFleet(fleetRows);

      if (sitesRes.ok) {
        const sData = await sitesRes.json();
        setSites(sData.items ?? sData ?? []);
      }

      let floatKobo = 0;
      if (agentsRes.ok) {
        const aData = await agentsRes.json();
        const agentsList = aData.items ?? aData ?? [];
        floatKobo = agentsList.reduce(
          (acc: number, ag: { wallet_balance_kobo?: number }) =>
            acc + (ag.wallet_balance_kobo ?? 0),
          0,
        );
      }

      let activeEnts = 0;
      if (entRes.ok) {
        const eData = await entRes.json();
        activeEnts = (eData.items ?? eData ?? []).length;
      }

      if (payRes.ok) {
        const p = await payRes.json();
        setPayments(p.items ?? []);
      }

      setTelemetry({
        revenueKobo: revKobo,
        activeEntitlementsCount: activeEnts,
        routersTotal: rTotal,
        routersOnline: rOnline,
        agentFloatKobo: floatKobo,
      });
    } catch {
      setError("Could not reach Syntropy Core API.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const t = window.setTimeout(() => void loadData(), 0);
    const interval = setInterval(() => void loadData(), 5000);
    return () => {
      window.clearTimeout(t);
      clearInterval(interval);
    };
  }, [loadData]);

  function payStatusBadge(s: string) {
    const ok = ["fulfilled", "paid", "success"].includes(s);
    const pending = ["pending", "awaiting_payment", "fulfillment_pending"].includes(s);
    return (
      <Badge
        variant="outline"
        className={cn(
          "font-mono text-[10px] uppercase",
          ok && "border-emerald-500/40 text-emerald-600",
          pending && "border-amber-500/40 text-amber-600",
          !ok && !pending && "text-muted-foreground",
        )}
      >
        {s}
      </Badge>
    );
  }

  return (
    <AdminShell
      title={orgName}
      subtitle="Real-time Telemetry & Operations"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        <div className="flex w-full flex-wrap items-center justify-end gap-2.5 border-b border-border pb-4">
          <Link
            href="/admin/entitlements"
            className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
          >
            Subscribers
          </Link>
          <Link
            href="/admin/vouchers"
            className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
          >
            Vouchers
          </Link>
          <CreateSiteSheet token={token} onSuccess={() => void loadData()} />
          <CreateRouterSheet
            token={token}
            sites={sites}
            onSuccess={() => void loadData()}
          />
          <CreatePackageSheet token={token} onSuccess={() => void loadData()} />
          <CreateExpenseSheet token={token} onSuccess={() => void loadData()} />
        </div>

        {error && (
          <Alert variant="destructive">
            <AlertTitle>API Error</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <Card size="sm" className="border-primary/30 bg-card/60">
            <CardHeader className="flex flex-row items-center justify-between pb-2">
              <CardTitle className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                Gross Revenue
              </CardTitle>
              <div className="rounded-md bg-primary/10 p-1.5 text-primary">
                <DollarSign className="size-4" />
              </div>
            </CardHeader>
            <CardContent>
              {loading && !telemetry ? (
                <Skeleton className="h-8 w-28" />
              ) : (
                <div className="font-mono text-2xl font-bold tracking-tight">
                  {formatNaira(telemetry?.revenueKobo ?? 0)}
                </div>
              )}
              <div className="mt-2 flex items-center text-xs font-medium text-emerald-500">
                <TrendingUp className="mr-1 size-3" />
                All gateways
              </div>
            </CardContent>
          </Card>

          <Card size="sm" className="bg-card/60">
            <CardHeader className="flex flex-row items-center justify-between pb-2">
              <CardTitle className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                Active Sessions
              </CardTitle>
              <div className="rounded-md bg-amber-500/10 p-1.5 text-amber-500">
                <Zap className="size-4" />
              </div>
            </CardHeader>
            <CardContent>
              {loading && !telemetry ? (
                <Skeleton className="h-8 w-20" />
              ) : (
                <div className="font-mono text-2xl font-bold tracking-tight">
                  {telemetry?.activeEntitlementsCount ?? 0}
                </div>
              )}
              <p className="mt-2 text-xs text-muted-foreground">Subscribers online</p>
            </CardContent>
          </Card>

          <Card size="sm" className="bg-card/60">
            <CardHeader className="flex flex-row items-center justify-between pb-2">
              <CardTitle className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                NAS Online
              </CardTitle>
              <div className="rounded-md bg-emerald-500/10 p-1.5 text-emerald-500">
                <Radio className="size-4" />
              </div>
            </CardHeader>
            <CardContent>
              {loading && !telemetry ? (
                <Skeleton className="h-8 w-24" />
              ) : (
                <div className="flex items-baseline gap-2 font-mono">
                  <span className="text-2xl font-bold">
                    {telemetry?.routersOnline ?? 0}
                  </span>
                  <span className="text-xs text-muted-foreground">
                    / {telemetry?.routersTotal ?? 0}
                  </span>
                </div>
              )}
              <p className="mt-2 text-xs text-muted-foreground">WireGuard peers</p>
            </CardContent>
          </Card>

          <Card size="sm" className="bg-card/60">
            <CardHeader className="flex flex-row items-center justify-between pb-2">
              <CardTitle className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                Agent Float
              </CardTitle>
              <div className="rounded-md bg-indigo-500/10 p-1.5 text-indigo-500">
                <Wallet className="size-4" />
              </div>
            </CardHeader>
            <CardContent>
              {loading && !telemetry ? (
                <Skeleton className="h-8 w-28" />
              ) : (
                <div className="font-mono text-2xl font-bold tracking-tight">
                  {formatNaira(telemetry?.agentFloatKobo ?? 0)}
                </div>
              )}
              <p className="mt-2 text-xs text-muted-foreground">Prepaid agent capital</p>
            </CardContent>
          </Card>
        </div>

        <RouterFleetCard
          rows={fleet}
          loading={loading && fleet.length === 0}
          token={token}
          onRefresh={() => void loadData()}
        />

        {/* Recent payments only — no audit/health clutter */}
        <Card size="sm">
          <CardHeader className="flex flex-row items-start justify-between gap-3">
            <div>
              <CardTitle className="flex items-center gap-2 text-base font-semibold normal-case tracking-tight">
                <CreditCard className="size-4 text-primary" />
                Recent payments
              </CardTitle>
              <CardDescription>
                Live checkout activity across Paystack, Monnify, and OPay
              </CardDescription>
            </div>
            <Link
              href="/admin/settings?tab=payments"
              className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
            >
              Gateways
            </Link>
          </CardHeader>
          <CardContent>
            {loading && payments.length === 0 ? (
              <Skeleton className="h-32 w-full" />
            ) : payments.length === 0 ? (
              <div className="flex flex-col items-center py-10 text-center">
                <CheckCircle2 className="size-8 text-muted-foreground/40" />
                <p className="mt-3 text-sm font-medium">No payments yet</p>
                <p className="mt-1 max-w-sm text-xs text-muted-foreground">
                  When customers buy plans on the captive portal, intents appear
                  here with status, amount, and provider.
                </p>
              </div>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Plan</TableHead>
                    <TableHead>Amount</TableHead>
                    <TableHead>Provider</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead className="text-right">When</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {payments.map((p) => (
                    <TableRow key={p.id}>
                      <TableCell className="text-sm font-medium">
                        {p.package_name || "—"}
                        {p.phone ? (
                          <span className="mt-0.5 block font-mono text-[11px] text-muted-foreground">
                            {p.phone}
                          </span>
                        ) : null}
                      </TableCell>
                      <TableCell className="font-mono text-sm">
                        {formatNaira(p.amount_kobo)}
                      </TableCell>
                      <TableCell className="font-mono text-xs uppercase">
                        {p.provider}
                      </TableCell>
                      <TableCell>{payStatusBadge(p.status)}</TableCell>
                      <TableCell className="text-right font-mono text-xs text-muted-foreground">
                        {new Date(p.created_at).toLocaleString([], {
                          month: "short",
                          day: "numeric",
                          hour: "2-digit",
                          minute: "2-digit",
                        })}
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
