"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { Database, Loader2, RefreshCw } from "lucide-react";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { authFetch } from "@/lib/api";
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

type CheckRow = {
  id: number;
  username: string;
  display_name: string;
  attribute: string;
  op: string;
  value_preview: string;
  sensitive: boolean;
  entitlement_id?: string;
  package_name?: string;
  phone?: string | null;
  entitlement_status?: string;
};

const cols = createDataTableColumns<CheckRow>();

export default function AdminRadcheckPage() {
  const { token, logout } = useAdminSession();
  const [items, setItems] = useState<CheckRow[]>([]);
  const [note, setNote] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await authFetch("/v1/radius/radcheck?limit=200", token);
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const body = await res.json();
      setItems(body.items ?? []);
      setNote(body.note ?? "");
    } catch {
      setError("Could not load radcheck.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  const attributeFacets = useMemo(() => {
    const set = new Set<string>();
    for (const row of items) {
      if (row.attribute) set.add(row.attribute);
    }
    return Array.from(set)
      .sort()
      .map((value) => ({ label: value, value }));
  }, [items]);

  return (
    <AdminShell
      title="RADIUS users (radcheck)"
      subtitle="Org-scoped FreeRADIUS auth attributes — passwords never leave the API"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">radcheck</h2>
            <p className="text-sm text-muted-foreground">
              FreeRADIUS authentication rows for this organization only.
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

        {note && (
          <Alert>
            <AlertTitle>Security</AlertTitle>
            <AlertDescription className="text-xs">{note}</AlertDescription>
          </Alert>
        )}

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
              <Database className="size-4 text-primary" />
              Auth attributes ({items.length})
            </CardTitle>
            <CardDescription>
              Display names are human-friendly; technical RADIUS usernames stay
              available for debugging.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <DataTable
              columns={cols.columns([
                cols.accessor("username", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="User" />
                  ),
                  cell: ({ row }) => (
                    <div>
                      <p className="text-sm font-semibold">
                        {row.original.display_name}
                      </p>
                      <p className="font-mono text-[10px] text-muted-foreground">
                        {row.original.username}
                      </p>
                    </div>
                  ),
                }),
                cols.accessor("attribute", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Attribute" />
                  ),
                  cell: ({ row }) => (
                    <span className="font-mono text-xs">
                      {row.original.attribute}
                    </span>
                  ),
                }),
                cols.accessor("op", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Op" />
                  ),
                  cell: ({ row }) => (
                    <span className="font-mono text-xs">{row.original.op}</span>
                  ),
                }),
                cols.accessor("value_preview", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Value" />
                  ),
                  cell: ({ row }) =>
                    row.original.sensitive ? (
                      <Badge variant="outline" className="text-[10px]">
                        redacted
                      </Badge>
                    ) : (
                      <span className="font-mono text-xs">
                        {row.original.value_preview}
                      </span>
                    ),
                }),
                cols.accessor("package_name", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Package" />
                  ),
                  cell: ({ row }) => (
                    <span className="text-xs">
                      {row.original.package_name || "—"}
                    </span>
                  ),
                }),
                cols.accessor("entitlement_status", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Status" />
                  ),
                  cell: ({ row }) => (
                    <Badge variant="outline" className="uppercase text-[10px]">
                      {row.original.entitlement_status || "—"}
                    </Badge>
                  ),
                }),
              ])}
              data={items}
              loading={loading && items.length === 0}
              searchKeys={["username", "attribute", "package_name"]}
              searchPlaceholder="Search user, attribute, package…"
              facets={
                attributeFacets.length
                  ? [
                      {
                        columnId: "attribute",
                        title: "Attribute",
                        options: attributeFacets,
                      },
                    ]
                  : undefined
              }
              getRowId={(r) => String(r.id)}
              emptyMessage="No radcheck rows yet. Redeem a voucher or complete a payment so the worker can provision RADIUS."
            />
          </CardContent>
        </Card>
      </div>
    </AdminShell>
  );
}
