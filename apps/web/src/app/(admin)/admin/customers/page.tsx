"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Loader2, Plus, RefreshCw, UserRound } from "lucide-react";
import { toast } from "sonner";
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
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { DataTable } from "@/components/data-table/data-table";
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header";
import { createDataTableColumns } from "@/components/data-table/features";

type Customer = {
  id: string;
  phone: string;
  name?: string | null;
  email?: string | null;
  status: string;
  active_entitlements?: number;
  updated_at: string;
};

const cols = createDataTableColumns<Customer>();

export default function AdminCustomersPage() {
  const { token, logout } = useAdminSession();
  const [items, setItems] = useState<Customer[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [open, setOpen] = useState(false);
  const [phone, setPhone] = useState("");
  const [name, setName] = useState("");
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await authFetch("/v1/customers", token);
      if (!res.ok) {
        setError("Could not load customers.");
        return;
      }
      const body = await res.json();
      setItems(body.items ?? []);
    } catch {
      setError("Network error");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  async function create() {
    if (!phone.trim()) {
      toast.error("Enter a phone number");
      return;
    }
    setSaving(true);
    try {
      const res = await authFetch("/v1/customers", token, {
        method: "POST",
        body: JSON.stringify({ phone: phone.trim(), name: name.trim() }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Could not create customer");
        return;
      }
      toast.success("Customer saved");
      setOpen(false);
      setPhone("");
      setName("");
      void load();
    } finally {
      setSaving(false);
    }
  }

  return (
    <AdminShell
      title="Customers"
      subtitle="People known by phone. Access grants stay on entitlements."
      onLogout={logout}
    >
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">Customers</h2>
            <p className="text-sm text-muted-foreground">
              Lookup by phone. Creating a customer does not grant Wi-Fi.
            </p>
          </div>
          <div className="flex gap-2">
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
            <Button type="button" size="sm" onClick={() => setOpen(true)}>
              <Plus className="size-4" />
              Add customer
            </Button>
          </div>
        </div>

        {error ? (
          <Alert variant="destructive">
            <AlertTitle>Error</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        ) : null}

        <Card size="sm">
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base normal-case tracking-tight">
              <UserRound className="size-4 text-primary" />
              Directory ({items.length})
            </CardTitle>
            <CardDescription>
              Hotspot guests without a phone stay on Subscribers only.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <DataTable
              columns={cols.columns([
                cols.accessor("phone", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Phone" />
                  ),
                  cell: ({ row }) => (
                    <Link
                      href={`/admin/customers/${row.original.id}`}
                      className="font-mono text-sm font-semibold text-primary hover:underline"
                    >
                      {row.original.phone}
                    </Link>
                  ),
                }),
                cols.accessor("name", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Name" />
                  ),
                  cell: ({ row }) => (
                    <span className="text-sm">{row.original.name || "—"}</span>
                  ),
                }),
                cols.accessor("status", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Status" />
                  ),
                  cell: ({ row }) => (
                    <Badge
                      variant="outline"
                      className="uppercase text-[10px]"
                    >
                      {row.original.status}
                    </Badge>
                  ),
                }),
                cols.accessor("active_entitlements", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Active" />
                  ),
                  cell: ({ row }) => (
                    <span className="font-mono text-xs">
                      {row.original.active_entitlements ?? 0}
                    </span>
                  ),
                }),
              ])}
              data={items}
              loading={loading && items.length === 0}
              searchKeys={["phone", "name", "status"]}
              searchPlaceholder="Search phone or name…"
              facets={[
                {
                  columnId: "status",
                  title: "Status",
                  options: [
                    { label: "Active", value: "active" },
                    { label: "Blocked", value: "blocked" },
                  ],
                },
              ]}
              getRowId={(c) => c.id}
              emptyMessage="No customers yet. They appear when a phone is collected at checkout, or you add one here."
            />
          </CardContent>
        </Card>
      </div>

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Add customer</DialogTitle>
            <DialogDescription>
              Phone is the lookup key. This does not create network access.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-3">
            <div className="space-y-2">
              <Label htmlFor="c-phone">Phone</Label>
              <Input
                id="c-phone"
                className="font-mono"
                value={phone}
                onChange={(e) => setPhone(e.target.value)}
                placeholder="08031234567"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="c-name">Name (optional)</Label>
              <Input
                id="c-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </div>
          </div>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setOpen(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              onClick={() => void create()}
              disabled={saving}
            >
              {saving ? <Loader2 className="size-4 animate-spin" /> : null}
              Save
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </AdminShell>
  );
}
