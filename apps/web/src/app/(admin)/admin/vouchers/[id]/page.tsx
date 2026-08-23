"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import {
  ArrowLeft,
  Ban,
  Loader2,
  RefreshCw,
  Ticket,
} from "lucide-react";
import { toast } from "sonner";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { authFetch, formatBytes, formatNaira } from "@/lib/api";
import { Button, buttonVariants } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { cn } from "@/lib/utils";

type VoucherDetail = {
  id: string;
  code_hint: string;
  kind: string;
  status: string;
  price_kobo: number;
  package_name: string;
  note?: string | null;
  max_redemptions: number;
  redemptions_used: number;
  expires_at?: string | null;
  redeemed_at?: string | null;
  created_at: string;
  reprintable?: boolean;
  usage?: {
    entitlement_id?: string;
    phone?: string | null;
    customer_id?: string | null;
    router_name?: string | null;
    bytes_used?: number;
    bytes_limit?: number | null;
    entitlement_status?: string;
    mac_address?: string | null;
    redemptions?: number;
  };
};

export default function VoucherDetailPage() {
  const { id } = useParams<{ id: string }>();
  const nav = useRouter();
  const { token, logout } = useAdminSession();
  const [item, setItem] = useState<VoucherDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    if (!id) return;
    setError(null);
    try {
      const res = await authFetch(`/v1/vouchers/${id}`, token);
      if (!res.ok) {
        setError("Voucher not found.");
        setItem(null);
        return;
      }
      setItem((await res.json()) as VoucherDetail);
    } catch {
      setError("Could not load voucher.");
    } finally {
      setLoading(false);
    }
  }, [id, token]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  async function voidCode() {
    if (!item) return;
    if (!confirm("Void this unused voucher?")) return;
    setBusy(true);
    try {
      const res = await authFetch(`/v1/vouchers/${item.id}/void`, token, {
        method: "POST",
      });
      if (!res.ok) {
        toast.error("Could not void — only unused codes can be voided");
        return;
      }
      toast.success("Voucher voided");
      void load();
    } finally {
      setBusy(false);
    }
  }

  return (
    <AdminShell
      title="Voucher"
      subtitle="Usage and status for one code"
      onLogout={logout}
    >
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <Link
            href="/admin/vouchers"
            className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
          >
            <ArrowLeft className="size-4" />
            Inventory
          </Link>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void load()}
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

        {item ? (
          <div className="grid gap-4 lg:grid-cols-2">
            <Card size="sm">
              <CardHeader>
                <CardTitle className="flex items-center gap-2 font-mono text-base normal-case tracking-tight">
                  <Ticket className="size-4 text-primary" />
                  {item.code_hint}
                </CardTitle>
                <CardDescription>
                  Full code is never stored in this view.
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-2 text-sm">
                <Row label="Status">
                  <Badge variant="outline" className="uppercase text-[10px]">
                    {item.status}
                  </Badge>
                </Row>
                <Row label="Kind">{item.kind || "random"}</Row>
                <Row label="Plan">{item.package_name || "—"}</Row>
                <Row label="Price">{formatNaira(item.price_kobo)}</Row>
                <Row label="Redemptions">
                  {item.redemptions_used ?? 0} / {item.max_redemptions ?? 1}
                </Row>
                <Row label="Created">
                  {new Date(item.created_at).toLocaleString()}
                </Row>
                <Row label="Expires">
                  {item.expires_at
                    ? new Date(item.expires_at).toLocaleDateString()
                    : "—"}
                </Row>
                {item.note ? <Row label="Note">{item.note}</Row> : null}
                {item.status === "unused" ? (
                  <Button
                    type="button"
                    variant="destructive"
                    size="sm"
                    disabled={busy}
                    onClick={() => void voidCode()}
                  >
                    <Ban className="size-4" />
                    Void
                  </Button>
                ) : null}
              </CardContent>
            </Card>

            <Card size="sm">
              <CardHeader>
                <CardTitle className="normal-case tracking-tight text-base">
                  Usage
                </CardTitle>
                <CardDescription>
                  Who redeemed this code and what they used.
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-2 text-sm">
                {item.usage?.entitlement_id ? (
                  <>
                    <Row label="Phone">{item.usage.phone || "—"}</Row>
                    <Row label="Router">{item.usage.router_name || "—"}</Row>
                    <Row label="MAC">
                      {(item.usage.mac_address || "—").toUpperCase()}
                    </Row>
                    <Row label="Data">
                      {formatBytes(item.usage.bytes_used)} /{" "}
                      {formatBytes(item.usage.bytes_limit)}
                    </Row>
                    <Row label="Access">
                      {item.usage.entitlement_status || "—"}
                    </Row>
                    {item.usage.customer_id ? (
                      <Link
                        href={`/admin/customers/${item.usage.customer_id}`}
                        className="text-xs text-primary hover:underline"
                      >
                        Open customer
                      </Link>
                    ) : (
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => nav.push("/admin/entitlements")}
                      >
                        Open entitlements
                      </Button>
                    )}
                  </>
                ) : (
                  <p className="text-muted-foreground">
                    Not redeemed yet.
                  </p>
                )}
              </CardContent>
            </Card>
          </div>
        ) : null}
      </div>
    </AdminShell>
  );
}

function Row({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex items-center justify-between gap-3 border-b border-border/50 py-2 last:border-0">
      <span className="text-muted-foreground">{label}</span>
      <span className="text-right">{children}</span>
    </div>
  );
}
