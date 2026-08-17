"use client";

import { useCallback, useEffect, useState } from "react";
import { Loader2, Package as PackageIcon, RefreshCw, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { CreatePackageSheet } from "@/components/admin/create-package-sheet";
import { EditPackageSheet } from "@/components/admin/edit-package-sheet";
import {
  authFetch,
  formatDuration,
  formatNaira,
  type PortalPackage,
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

const cols = createDataTableColumns<PortalPackage>();

export default function AdminPackagesPage() {
  const { token, logout } = useAdminSession();
  const [items, setItems] = useState<PortalPackage[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await authFetch("/v1/packages", token);
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const body = await res.json();
      setItems(body.items ?? body ?? []);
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

  const handleDelete = async (pkgId: string) => {
    if (!confirm("Are you sure you want to deactivate or remove this package?"))
      return;
    try {
      const res = await authFetch(`/v1/packages/${pkgId}`, token, {
        method: "DELETE",
      });
      if (res.ok) {
        toast.success("Package updated");
        void load();
      } else {
        toast.error("Could not remove package");
      }
    } catch {
      toast.error("Network error");
    }
  };

  return (
    <AdminShell
      title="Package & Tariff Catalog"
      subtitle="Hotspot & PPPoE Plans"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">Package Catalog</h2>
            <p className="text-sm text-muted-foreground">
              Hotspot and PPPoE plans offered on captive portal Gate and agent
              POS desks.
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <CreatePackageSheet token={token} onSuccess={() => void load()} />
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
            <AlertTitle>Error</AlertTitle>
            <AlertDescription className="break-all text-xs">
              {error}
            </AlertDescription>
          </Alert>
        )}

        <Card size="sm">
          <CardHeader>
            <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
              <PackageIcon className="size-4 text-primary" />
              Active Tariffs & Plans ({items.length})
            </CardTitle>
            <CardDescription>
              Edits do not alter pending payment intent price snapshots.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <DataTable
              columns={cols.columns([
                cols.accessor("name", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Package Name" />
                  ),
                  cell: ({ row }) => {
                    const p = row.original;
                    return (
                      <div>
                        <p className="font-medium">{p.name}</p>
                        {/daily|week|month/i.test(p.name) &&
                        p.duration_sec <
                          (/month/i.test(p.name) ? 14 * 86400 : /week/i.test(p.name) ? 6 * 86400 : 20 * 3600) ? (
                          <p className="text-[11px] font-medium text-amber-600">
                            Name says a longer period than the duration (
                            {formatDuration(p.duration_sec)}).
                          </p>
                        ) : null}
                        <div className="mt-0.5 flex flex-wrap gap-1">
                          {p.framed_pool ? (
                            <span className="font-mono text-[10px] text-muted-foreground">
                              pool: {p.framed_pool}
                            </span>
                          ) : null}
                          {p.fup_rate_limit ? (
                            <Badge variant="outline" className="text-[9px]">
                              FUP {p.fup_rate_limit}
                            </Badge>
                          ) : null}
                          {p.promo_code ? (
                            <Badge variant="secondary" className="text-[9px]">
                              {p.promo_code}
                              {p.promo_percent != null
                                ? ` −${p.promo_percent}%`
                                : ""}
                            </Badge>
                          ) : null}
                        </div>
                      </div>
                    );
                  },
                }),
                cols.accessor("service_type", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Type" />
                  ),
                  cell: ({ row }) => (
                    <Badge
                      variant={
                        row.original.service_type === "pppoe"
                          ? "default"
                          : "secondary"
                      }
                      className="text-[10px] uppercase"
                    >
                      {row.original.service_type}
                    </Badge>
                  ),
                }),
                cols.accessor("price_kobo", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Price (NGN)" />
                  ),
                  cell: ({ row }) => (
                    <span className="font-mono text-xs font-semibold text-primary">
                      {formatNaira(row.original.price_kobo)}
                    </span>
                  ),
                }),
                cols.accessor("duration_sec", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Duration" />
                  ),
                  cell: ({ row }) => (
                    <span className="font-mono text-xs">
                      {formatDuration(row.original.duration_sec)}
                    </span>
                  ),
                }),
                cols.accessor("rate_limit", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Speed Limit" />
                  ),
                  cell: ({ row }) => (
                    <Badge variant="outline" className="font-mono">
                      {row.original.rate_limit}
                    </Badge>
                  ),
                }),
                cols.accessor("active", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Status" />
                  ),
                  cell: ({ row }) => (
                    <Badge
                      variant={row.original.active !== false ? "default" : "outline"}
                      className="text-[10px]"
                    >
                      {row.original.active !== false ? "Active" : "Disabled"}
                    </Badge>
                  ),
                }),
                cols.display({
                  id: "actions",
                  header: () => <div className="text-right">Action</div>,
                  enableSorting: false,
                  enableHiding: false,
                  cell: ({ row }) => (
                    <div className="flex items-center justify-end gap-1">
                      <EditPackageSheet
                        token={token}
                        pkg={row.original}
                        onSuccess={() => void load()}
                      />
                      <Button
                        variant="ghost"
                        size="xs"
                        onClick={() => void handleDelete(row.original.id)}
                        className="text-muted-foreground hover:text-destructive"
                      >
                        <Trash2 className="size-3.5" />
                      </Button>
                    </div>
                  ),
                }),
              ])}
              data={items}
              loading={loading && items.length === 0}
              searchKeys={["name", "service_type", "rate_limit"]}
              searchPlaceholder="Search packages…"
              facets={[
                {
                  columnId: "service_type",
                  title: "Type",
                  options: [
                    { label: "Hotspot", value: "hotspot" },
                    { label: "PPPoE", value: "pppoe" },
                  ],
                },
              ]}
              getRowId={(p) => p.id}
              emptyMessage="No package tariffs created yet. Click Create Package to define your first plan."
            />
          </CardContent>
        </Card>
      </div>
    </AdminShell>
  );
}
