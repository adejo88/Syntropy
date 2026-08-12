"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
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
  SectionCards,
  type OverviewTelemetry,
} from "@/components/admin/section-cards";
import { RevenueChart } from "@/components/admin/revenue-chart";
import {
  authFetch,
  fetchRouterStatuses,
  formatNaira,
  type Router,
  type Site,
} from "@/lib/api";
import { buttonVariants } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { cn } from "@/lib/utils";
import { DataTable } from "@/components/data-table/data-table";
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header";
import { createDataTableColumns } from "@/components/data-table/features";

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

const paymentCols = createDataTableColumns<RecentPayment>();

function payStatusBadge(s: string) {
  const ok = ["fulfilled", "paid", "success"].includes(s);
  const pending = ["pending", "awaiting_payment", "fulfillment_pending"].includes(
    s,
  );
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

const paymentColumns = paymentCols.columns([
  paymentCols.accessor("package_name", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Plan" />
    ),
    cell: ({ row }) => (
      <div className="text-sm font-medium">
        {row.original.package_name || "—"}
        {row.original.phone ? (
          <span className="mt-0.5 block font-mono text-[11px] text-muted-foreground">
            {row.original.phone}
          </span>
        ) : null}
      </div>
    ),
  }),
  paymentCols.accessor("amount_kobo", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Amount" />
    ),
    cell: ({ row }) => (
      <span className="font-mono text-sm">
        {formatNaira(row.original.amount_kobo)}
      </span>
    ),
  }),
  paymentCols.accessor("provider", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Provider" />
    ),
    cell: ({ row }) => (
      <span className="font-mono text-xs uppercase">{row.original.provider}</span>
    ),
  }),
  paymentCols.accessor("status", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Status" />
    ),
    cell: ({ row }) => payStatusBadge(row.original.status),
  }),
  paymentCols.accessor("created_at", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="When" />
    ),
    cell: ({ row }) => (
      <span className="font-mono text-xs text-muted-foreground">
        {new Date(row.original.created_at).toLocaleString([], {
          month: "short",
          day: "numeric",
          hour: "2-digit",
          minute: "2-digit",
        })}
      </span>
    ),
  }),
]);

export default function AdminHome() {
  const { token, logout } = useAdminSession();
  const [telemetry, setTelemetry] = useState<OverviewTelemetry | null>(null);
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

  return (
    <AdminShell
      title={orgName}
      subtitle="Real-time Telemetry & Operations"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        {error && (
          <Alert variant="destructive">
            <AlertTitle>API Error</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        <SectionCards telemetry={telemetry} loading={loading} />
        <RevenueChart token={token} />
        <RouterFleetCard
          rows={fleet}
          loading={loading && fleet.length === 0}
          token={token}
          onRefresh={() => void loadData()}
        />

        <DataTable
          columns={paymentColumns}
          data={payments}
          loading={loading && payments.length === 0}
          searchKeys={["package_name", "phone", "provider", "status"]}
          searchPlaceholder="Search plan, phone, provider…"
          facets={[
            {
              columnId: "status",
              title: "Status",
              options: [
                { label: "Paid", value: "paid" },
                { label: "Fulfilled", value: "fulfilled" },
                { label: "Pending", value: "pending" },
                { label: "Success", value: "success" },
              ],
            },
            {
              columnId: "provider",
              title: "Provider",
              options: [
                { label: "Paystack", value: "paystack" },
                { label: "Monnify", value: "monnify" },
                { label: "OPay", value: "opay" },
              ],
            },
          ]}
          getRowId={(p) => p.id}
          emptyMessage="When customers buy plans on the captive portal, intents appear here."
          toolbarExtra={
            <div className="flex flex-wrap items-center gap-2">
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
          }
        />
      </div>
    </AdminShell>
  );
}
