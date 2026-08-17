"use client";

import { useCallback, useEffect, useState } from "react";
import {
  KeyRound,
  Loader2,
  RefreshCw,
  ShieldOff,
  UserCheck,
} from "lucide-react";
import { toast } from "sonner";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { ExtendEntitlementSheet } from "@/components/admin/extend-entitlement-sheet";
import {
  authFetch,
  formatBytes,
  type Entitlement,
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
import { DataTable } from "@/components/data-table/data-table";
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header";
import { createDataTableColumns } from "@/components/data-table/features";

const cols = createDataTableColumns<Entitlement>();

function statusVariant(
  status: string,
): "default" | "secondary" | "outline" | "destructive" {
  if (status === "active") return "default";
  if (status === "grace") return "secondary";
  if (status === "revoked") return "destructive";
  return "outline";
}

export default function AdminEntitlementsPage() {
  const { token, logout } = useAdminSession();
  const [items, setItems] = useState<Entitlement[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await authFetch("/v1/entitlements?limit=200", token);
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const body = await res.json();
      setItems(body.items ?? body ?? []);
    } catch {
      setError("Could not load entitlements.");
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

  const handleRevoke = async (id: string) => {
    if (!confirm("Revoke this entitlement and disconnect the session?")) return;
    setBusyId(id);
    try {
      const res = await authFetch(`/v1/entitlements/${id}/revoke`, token, {
        method: "POST",
        body: JSON.stringify({ reason: "admin_manual" }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Revoke failed");
        return;
      }
      toast.success("Entitlement revoked");
      void load();
    } catch {
      toast.error("Network error");
    } finally {
      setBusyId(null);
    }
  };

  const handleRegen = async (id: string) => {
    if (!confirm("Rotate credentials for this entitlement?")) return;
    setBusyId(id);
    try {
      const res = await authFetch(
        `/v1/entitlements/${id}/regenerate-credentials`,
        token,
        { method: "POST" },
      );
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Regenerate failed");
        return;
      }
      toast.success("Credentials rotated; user can re-reveal via portal");
      void load();
    } catch {
      toast.error("Network error");
    } finally {
      setBusyId(null);
    }
  };

  return (
    <AdminShell
      title="Subscribers & Entitlements"
      subtitle="Manual grant overrides, extend, revoke, and credential rotation"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">Subscribers</h2>
            <p className="text-sm text-muted-foreground">
              Hotspot and PPPoE entitlements with owner service actions.
            </p>
          </div>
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

        {error && (
          <Alert variant="destructive">
            <AlertTitle>Error</AlertTitle>
            <AlertDescription className="break-all text-xs">
              {error}
            </AlertDescription>
          </Alert>
        )}

        <Card size="sm">
          <CardHeader>
            <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
              <UserCheck className="size-4 text-primary" />
              Entitlements ({items.length})
            </CardTitle>
            <CardDescription>
              Immutable package snapshots; extend and revoke trigger RADIUS side
              effects via the Core API.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <DataTable
              columns={cols.columns([
                cols.accessor("display_name", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Subscriber" />
                  ),
                  cell: ({ row }) => {
                    const ent = row.original;
                    return (
                      <div>
                        <p className="text-sm font-semibold">
                          {ent.display_name ||
                            ent.phone ||
                            ent.pppoe_username ||
                            ent.id.slice(0, 8)}
                        </p>
                        <p className="font-mono text-[10px] text-muted-foreground">
                          {ent.radius_username || ent.id.slice(0, 8)}
                        </p>
                      </div>
                    );
                  },
                }),
                cols.accessor("service_type", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Type" />
                  ),
                  cell: ({ row }) => (
                    <Badge variant="outline" className="uppercase text-[10px]">
                      {row.original.service_type || "—"}
                    </Badge>
                  ),
                }),
                cols.accessor("source", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Source" />
                  ),
                  cell: ({ row }) => (
                    <span className="font-mono text-xs">
                      {row.original.source || "—"}
                    </span>
                  ),
                }),
                cols.accessor("status", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Status" />
                  ),
                  cell: ({ row }) => (
                    <Badge
                      variant={statusVariant(String(row.original.status))}
                      className="uppercase text-[10px]"
                    >
                      {row.original.status}
                    </Badge>
                  ),
                }),
                cols.accessor("package_name", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Package" />
                  ),
                  cell: ({ row }) => (
                    <span className="text-xs">
                      {row.original.package_name ||
                        row.original.package_snapshot?.name ||
                        "—"}
                    </span>
                  ),
                }),
                cols.accessor("expires_at", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Expires" />
                  ),
                  cell: ({ row }) => (
                    <span className="font-mono text-[10px]">
                      {row.original.expires_at
                        ? new Date(row.original.expires_at).toLocaleString()
                        : "—"}
                    </span>
                  ),
                }),
                cols.accessor("bytes_used", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Data" />
                  ),
                  cell: ({ row }) => (
                    <span className="font-mono text-[10px]">
                      {formatBytes(row.original.bytes_used)} /{" "}
                      {formatBytes(row.original.bytes_limit)}
                    </span>
                  ),
                }),
                cols.display({
                  id: "actions",
                  header: () => <div className="text-right">Actions</div>,
                  enableSorting: false,
                  enableHiding: false,
                  cell: ({ row }) => {
                    const ent = row.original;
                    if (ent.status !== "active" && ent.status !== "grace") {
                      return null;
                    }
                    return (
                      <div className="flex items-center justify-end gap-1">
                        <ExtendEntitlementSheet
                          token={token}
                          entitlementId={ent.id}
                          onSuccess={() => void load()}
                        />
                        <Button
                          type="button"
                          variant="ghost"
                          size="xs"
                          disabled={busyId === ent.id}
                          onClick={() => void handleRegen(ent.id)}
                          title="Regenerate credentials"
                        >
                          <KeyRound className="size-3.5" />
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          size="xs"
                          disabled={busyId === ent.id}
                          onClick={() => void handleRevoke(ent.id)}
                          className="text-muted-foreground hover:text-destructive"
                          title="Revoke"
                        >
                          <ShieldOff className="size-3.5" />
                        </Button>
                      </div>
                    );
                  },
                }),
              ])}
              data={items}
              loading={loading && items.length === 0}
              searchKeys={[
                "display_name",
                "phone",
                "pppoe_username",
                "radius_username",
                "package_name",
                "source",
              ]}
              searchPlaceholder="Search subscriber, phone, package…"
              facets={[
                {
                  columnId: "status",
                  title: "Status",
                  options: [
                    { label: "Active", value: "active" },
                    { label: "Pending", value: "pending_fulfillment" },
                    { label: "Expired", value: "expired" },
                    { label: "Revoked", value: "revoked" },
                    { label: "Grace", value: "grace" },
                  ],
                },
                {
                  columnId: "source",
                  title: "Source",
                  options: [
                    { label: "Payment", value: "payment" },
                    { label: "Voucher", value: "voucher" },
                    { label: "Grace", value: "grace" },
                    { label: "Admin", value: "admin" },
                    { label: "Recharge", value: "recharge" },
                  ],
                },
              ]}
              getRowId={(ent) => ent.id}
              emptyMessage="No entitlements match this filter."
            />
          </CardContent>
        </Card>
      </div>
    </AdminShell>
  );
}
