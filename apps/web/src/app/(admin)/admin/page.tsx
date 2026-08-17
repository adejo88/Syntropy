"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";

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
} from "@/lib/api";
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
  const [payments, setPayments] = useState<RecentPayment[]>([]);
  const [orgName, setOrgName] = useState<string>("Lab WISP");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const paymentsLoaded = useRef(false);

  const loadData = useCallback(async (silent = false) => {
    if (!silent) setLoading(true);
    setError(null);
    try {
      const [orgRes, pnlRes, routersRes, agentsRes, aaaRes, payRes] =
        await Promise.all([
          authFetch("/v1/orgs/me", token),
          authFetch("/v1/reports/pnl", token),
          authFetch("/v1/routers", token),
          authFetch("/v1/agents", token),
          authFetch("/v1/aaa/overview", token),
          paymentsLoaded.current
            ? Promise.resolve(null)
            : authFetch("/v1/payments/recent", token),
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
        }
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
      let provisioned = 0;
      let accepts24h = 0;
      let rejects24h = 0;
      let asOf: string | undefined;
      if (aaaRes.ok) {
        const aaa = await aaaRes.json();
        activeEnts = aaa.online_sessions ?? 0;
        provisioned = aaa.provisioned_users ?? 0;
        accepts24h = aaa.accepts_24h ?? 0;
        rejects24h = aaa.rejects_24h ?? 0;
        asOf = aaa.as_of;
      }

      if (payRes && payRes.ok) {
        const p = await payRes.json();
        setPayments(p.items ?? []);
        paymentsLoaded.current = true;
      }

      setTelemetry({
        revenueKobo: revKobo,
        activeEntitlementsCount: activeEnts,
        routersTotal: rTotal,
        routersOnline: rOnline,
        agentFloatKobo: floatKobo,
        provisionedUsers: provisioned,
        accepts24h,
        rejects24h,
        asOf,
      });
    } catch {
      setError("Could not reach Syntropy Core API.");
    } finally {
      if (!silent) setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const t = window.setTimeout(() => void loadData(false), 0);
    const interval = setInterval(() => void loadData(true), 15000);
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
        />
      </div>
    </AdminShell>
  );
}
