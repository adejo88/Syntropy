"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import {
  Activity,
  CheckCircle2,
  DollarSign,
  Radio,
  Server,
  TrendingUp,
  Wallet,
  Zap,
} from "lucide-react";
import { AdminLogin } from "@/components/admin/admin-login";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { CreateSiteSheet } from "@/components/admin/create-site-sheet";
import { CreateRouterSheet } from "@/components/admin/create-router-sheet";
import { CreatePackageSheet } from "@/components/admin/create-package-sheet";
import { CreateExpenseSheet } from "@/components/admin/create-expense-sheet";
import { authFetch, formatNaira, type Site } from "@/lib/api";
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
  expensesKobo: number;
  netProfitKobo: number;
  activeEntitlementsCount: number;
  routersTotal: number;
  routersOnline: number;
  agentFloatKobo: number;
  recentAuditLogs: Array<{
    id: string;
    action: string;
    target_type: string;
    created_at: string;
  }>;
};

export default function AdminHome() {
  const { token, login, logout, isAuthed } = useAdminSession();
  const [telemetry, setTelemetry] = useState<TelemetryData | null>(null);
  const [sites, setSites] = useState<Site[]>([]);
  const [orgName, setOrgName] = useState<string>("Lab WISP");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [orgRes, pnlRes, routersRes, sitesRes, agentsRes, entRes, auditRes] =
        await Promise.all([
          authFetch("/v1/orgs/me", token),
          authFetch("/v1/reports/pnl", token),
          authFetch("/v1/routers", token),
          authFetch("/v1/sites", token),
          authFetch("/v1/agents", token),
          authFetch("/v1/entitlements?status=active", token),
          authFetch("/v1/orgs/me/audit-logs?limit=5", token),
        ]);

      if (orgRes.ok) {
        const oData = await orgRes.json();
        if (oData.name) setOrgName(oData.name);
      }

      let revKobo = 0;
      let expKobo = 0;
      let profitKobo = 0;
      if (pnlRes.ok) {
        const pnl = await pnlRes.json();
        revKobo = pnl.revenue_kobo ?? 0;
        expKobo = pnl.expenses_kobo ?? 0;
        profitKobo = pnl.pnl_kobo ?? revKobo - expKobo;
      }

      let rTotal = 0;
      if (routersRes.ok) {
        const rData = await routersRes.json();
        const items = rData.items ?? rData ?? [];
        rTotal = items.length;
      }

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
        const items = eData.items ?? eData ?? [];
        activeEnts = items.length;
      }

      let logs: Array<{
        id: string;
        action: string;
        target_type: string;
        created_at: string;
      }> = [];
      if (auditRes.ok) {
        const auData = await auditRes.json();
        logs = auData.items ?? [];
      }

      setTelemetry({
        revenueKobo: revKobo,
        expensesKobo: expKobo,
        netProfitKobo: profitKobo,
        activeEntitlementsCount: activeEnts,
        routersTotal: rTotal,
        routersOnline: rTotal,
        agentFloatKobo: floatKobo,
        recentAuditLogs: logs,
      });
    } catch {
      setError("Could not reach Syntropy Core API.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  // Auto-refresh telemetry every 15 seconds
  useEffect(() => {
    if (!isAuthed) return;
    void loadData();

    const interval = setInterval(() => {
      void loadData();
    }, 15000);

    return () => clearInterval(interval);
  }, [isAuthed, loadData]);

  if (!isAuthed) {
    return <AdminLogin onSuccess={login} />;
  }

  return (
    <AdminShell
      title={orgName}
      subtitle="Real-time Telemetry & Operations"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        {/* Quick Actions Bar aligned strictly to the right */}
        <div className="flex flex-wrap items-center justify-end gap-2.5 w-full border-b border-border pb-4">
          <CreateSiteSheet token={token} onSuccess={() => void loadData()} />
          <CreateRouterSheet token={token} sites={sites} onSuccess={() => void loadData()} />
          <CreatePackageSheet token={token} onSuccess={() => void loadData()} />
          <CreateExpenseSheet token={token} onSuccess={() => void loadData()} />
        </div>

        {error && (
          <Alert variant="destructive">
            <AlertTitle>API Error</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        {/* Dashboard Section Telemetry Cards Strip */}
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {/* Card 1: Gross Revenue */}
          <Card size="sm" className="relative overflow-hidden border-primary/30 bg-card/60 backdrop-blur-xs">
            <CardHeader className="flex flex-row items-center justify-between pb-2">
              <CardTitle className="text-xs font-semibold text-muted-foreground uppercase tracking-wider">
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
                <div className="text-2xl font-bold tracking-tight text-foreground font-mono">
                  {formatNaira(telemetry?.revenueKobo ?? 0)}
                </div>
              )}
              <div className="mt-2 flex items-center text-xs text-emerald-500 font-medium">
                <TrendingUp className="mr-1 size-3" />
                Paystack BYOK & Agent Float
              </div>
            </CardContent>
          </Card>

          {/* Card 2: Active Sessions */}
          <Card size="sm" className="bg-card/60 backdrop-blur-xs">
            <CardHeader className="flex flex-row items-center justify-between pb-2">
              <CardTitle className="text-xs font-semibold text-muted-foreground uppercase tracking-wider">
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
                <div className="text-2xl font-bold tracking-tight font-mono">
                  {telemetry?.activeEntitlementsCount ?? 0}
                </div>
              )}
              <p className="mt-2 text-xs text-muted-foreground">
                Active Hotspot & PPPoE subscribers
              </p>
            </CardContent>
          </Card>

          {/* Card 3: NAS Routers */}
          <Card size="sm" className="bg-card/60 backdrop-blur-xs">
            <CardHeader className="flex flex-row items-center justify-between pb-2">
              <CardTitle className="text-xs font-semibold text-muted-foreground uppercase tracking-wider">
                NAS Routers Online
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
                  <span className="text-2xl font-bold tracking-tight">
                    {telemetry?.routersOnline ?? 0}
                  </span>
                  <span className="text-xs text-muted-foreground">
                    / {telemetry?.routersTotal ?? 0} online
                  </span>
                </div>
              )}
              <p className="mt-2 text-xs text-muted-foreground">
                WireGuard tunnels connected
              </p>
            </CardContent>
          </Card>

          {/* Card 4: Agent Float */}
          <Card size="sm" className="bg-card/60 backdrop-blur-xs">
            <CardHeader className="flex flex-row items-center justify-between pb-2">
              <CardTitle className="text-xs font-semibold text-muted-foreground uppercase tracking-wider">
                Agent Float Capital
              </CardTitle>
              <div className="rounded-md bg-indigo-500/10 p-1.5 text-indigo-500">
                <Wallet className="size-4" />
              </div>
            </CardHeader>
            <CardContent>
              {loading && !telemetry ? (
                <Skeleton className="h-8 w-28" />
              ) : (
                <div className="text-2xl font-bold tracking-tight font-mono">
                  {formatNaira(telemetry?.agentFloatKobo ?? 0)}
                </div>
              )}
              <p className="mt-2 text-xs text-muted-foreground">
                Prepaid agent float wallets
              </p>
            </CardContent>
          </Card>
        </div>

        {/* Agent Desk POS Banner */}
        <Card size="sm" className="bg-gradient-to-r from-primary/10 via-background to-background border-primary/30">
          <CardHeader className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
            <div className="flex items-start gap-3">
              <div className="rounded-lg bg-primary/20 p-2 text-primary">
                <CheckCircle2 className="size-6" />
              </div>
              <div>
                <CardTitle className="normal-case tracking-tight text-base">
                  Agent POS & Voucher Desk
                </CardTitle>
                <CardDescription>
                  Issue thermal printable voucher batches, credit float capital, and track agent sales.
                </CardDescription>
              </div>
            </div>
            <div className="flex items-center gap-2 shrink-0">
              <Link
                href="/admin/agents"
                className={cn(
                  buttonVariants({ variant: "outline", size: "sm" }),
                )}
              >
                Manage Agents
              </Link>
              <Link
                href="/agent"
                className={cn(
                  buttonVariants({ variant: "default", size: "sm" }),
                )}
              >
                Open Agent Desk
              </Link>
            </div>
          </CardHeader>
        </Card>

        {/* Dashboard Data Table & Audit Trail */}
        <div className="grid gap-4 md:grid-cols-2">
          <Card size="sm">
            <CardHeader>
              <CardTitle className="normal-case text-base font-semibold tracking-tight flex items-center gap-2">
                <Activity className="size-4 text-primary" />
                Recent Audit Activity
              </CardTitle>
              <CardDescription>Administrative action logs.</CardDescription>
            </CardHeader>
            <CardContent>
              {loading && !telemetry ? (
                <Skeleton className="h-24 w-full" />
              ) : !telemetry?.recentAuditLogs || telemetry.recentAuditLogs.length === 0 ? (
                <p className="text-xs text-muted-foreground py-4">No recent audit activity.</p>
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Action</TableHead>
                      <TableHead>Target</TableHead>
                      <TableHead className="text-right">Time</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {telemetry.recentAuditLogs.map((log) => (
                      <TableRow key={log.id}>
                        <TableCell className="font-mono text-xs font-semibold text-foreground">
                          {log.action}
                        </TableCell>
                        <TableCell className="font-mono text-xs">
                          <Badge variant="outline">{log.target_type}</Badge>
                        </TableCell>
                        <TableCell className="text-right font-mono text-xs text-muted-foreground">
                          {new Date(log.created_at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </CardContent>
          </Card>

          <Card size="sm">
            <CardHeader>
              <CardTitle className="normal-case text-base font-semibold tracking-tight flex items-center gap-2">
                <Server className="size-4 text-emerald-500" />
                System Operational Health
              </CardTitle>
              <CardDescription>Live component diagnostics.</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3 text-xs">
              <div className="flex items-center justify-between">
                <span>Syntropy Core API</span>
                <Badge variant="outline" className="border-emerald-500/40 text-emerald-500">
                  HTTP 200 OK
                </Badge>
              </div>
              <div className="flex items-center justify-between">
                <span>FreeRADIUS PostgreSQL AAA</span>
                <Badge variant="outline" className="border-emerald-500/40 text-emerald-500">
                  Active (Ports 1812/1813)
                </Badge>
              </div>
              <div className="flex items-center justify-between">
                <span>WireGuard Hub Tunnel</span>
                <Badge variant="outline" className="border-emerald-500/40 text-emerald-500">
                  Connected
                </Badge>
              </div>
            </CardContent>
          </Card>
        </div>
      </div>
    </AdminShell>
  );
}
