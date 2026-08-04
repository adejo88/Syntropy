"use client";

import { useState } from "react";
import { Loader2 } from "lucide-react";
import { toast } from "sonner";
import { AdminLogin } from "@/components/admin/admin-login";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { authFetch, formatNaira } from "@/lib/api";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

type PnL = {
  revenue_kobo: number;
  expenses_kobo: number;
  profit_kobo: number;
};

export default function AdminPnLPage() {
  const { token, login, logout, isAuthed } = useAdminSession();
  const [pnl, setPnl] = useState<PnL | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function loadPnL() {
    setError(null);
    setLoading(true);
    try {
      const res = await authFetch("/v1/reports/pnl", token);
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      setPnl(await res.json());
      toast.success("Report updated");
    } catch {
      setError("Failed to load P&L.");
    } finally {
      setLoading(false);
    }
  }

  if (!isAuthed) {
    return <AdminLogin onSuccess={login} />;
  }

  return (
    <AdminShell title="Financial P&L" subtitle="Ledger" onLogout={logout}>
      <div className="mx-auto max-w-4xl space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight">
              Performance
            </h2>
            <p className="text-sm text-muted-foreground">
              Revenue, expenses, and net profit in kobo.
            </p>
          </div>
          <Button
            type="button"
            onClick={loadPnL}
            disabled={loading}
            aria-busy={loading}
          >
            {loading ? (
              <>
                <Loader2 className="size-4 animate-spin" aria-hidden />
                Refreshing…
              </>
            ) : (
              "Refresh P&L"
            )}
          </Button>
        </div>

        {error && (
          <Alert variant="destructive">
            <AlertTitle>Report error</AlertTitle>
            <AlertDescription className="break-all text-xs">
              {error}
            </AlertDescription>
          </Alert>
        )}

        {loading && !pnl && (
          <div className="grid gap-4 sm:grid-cols-3">
            <Skeleton className="h-28 w-full" />
            <Skeleton className="h-28 w-full" />
            <Skeleton className="h-28 w-full" />
          </div>
        )}

        {pnl && (
          <div className="grid gap-4 sm:grid-cols-3">
            <Metric label="Gross revenue" value={pnl.revenue_kobo} />
            <Metric label="Expenses" value={pnl.expenses_kobo} tone="muted" />
            <Metric label="Net profit" value={pnl.profit_kobo} tone="primary" />
          </div>
        )}

        {!pnl && !loading && !error && (
          <Card size="sm">
            <CardHeader>
              <CardTitle className="normal-case tracking-tight text-base">
                No data yet
              </CardTitle>
              <CardDescription>
                Load the P&L report to see org totals from payments and expenses.
              </CardDescription>
            </CardHeader>
          </Card>
        )}
      </div>
    </AdminShell>
  );
}

function Metric({
  label,
  value,
  tone = "default",
}: {
  label: string;
  value: number;
  tone?: "default" | "muted" | "primary";
}) {
  return (
    <Card size="sm">
      <CardHeader>
        <CardDescription className="text-xs font-semibold tracking-widest uppercase">
          {label}
        </CardDescription>
        <CardTitle
          className={cn(
            "font-mono text-2xl font-bold tracking-normal normal-case tabular-nums",
            tone === "primary" && "text-primary",
            tone === "muted" && "text-muted-foreground",
          )}
        >
          {formatNaira(value)}
        </CardTitle>
        <p className="font-mono text-xs text-muted-foreground">
          {value.toLocaleString()} kobo
        </p>
      </CardHeader>
    </Card>
  );
}
