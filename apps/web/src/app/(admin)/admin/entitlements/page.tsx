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
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

const STATUS_FILTERS = [
  { value: "", label: "All" },
  { value: "active", label: "Active" },
  { value: "pending_fulfillment", label: "Pending" },
  { value: "expired", label: "Expired" },
  { value: "revoked", label: "Revoked" },
  { value: "grace", label: "Grace" },
] as const;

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
  const [statusFilter, setStatusFilter] = useState("active");
  const [phoneFilter, setPhoneFilter] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const params = new URLSearchParams();
      params.set("limit", "100");
      if (statusFilter) params.set("status", statusFilter);
      if (phoneFilter.trim()) params.set("phone", phoneFilter.trim());

      const res = await authFetch(
        `/v1/entitlements?${params.toString()}`,
        token,
      );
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
  }, [token, statusFilter, phoneFilter]);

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
          <div className="flex flex-wrap items-end gap-3">
            <div className="space-y-1">
              <Label htmlFor="ent-status" className="text-xs">
                Status
              </Label>
              <select
                id="ent-status"
                className="h-9 rounded-md border border-input bg-background px-2 text-sm"
                value={statusFilter}
                onChange={(e) => setStatusFilter(e.target.value)}
              >
                {STATUS_FILTERS.map((f) => (
                  <option key={f.value || "all"} value={f.value}>
                    {f.label}
                  </option>
                ))}
              </select>
            </div>
            <div className="space-y-1">
              <Label htmlFor="ent-phone" className="text-xs">
                Phone
              </Label>
              <Input
                id="ent-phone"
                placeholder="23480…"
                value={phoneFilter}
                onChange={(e) => setPhoneFilter(e.target.value)}
                className="h-9 w-40"
              />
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
            {loading && items.length === 0 ? (
              <Skeleton className="h-32 w-full" />
            ) : items.length === 0 ? (
              <p className="text-xs text-muted-foreground py-6 text-center">
                No entitlements match this filter.
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Subscriber</TableHead>
                    <TableHead>Type</TableHead>
                    <TableHead>Source</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead>Package</TableHead>
                    <TableHead>Expires</TableHead>
                    <TableHead>Data</TableHead>
                    <TableHead className="text-right">Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((ent) => (
                    <TableRow key={ent.id}>
                      <TableCell>
                        <p className="text-sm font-semibold">
                          {ent.display_name ||
                            ent.phone ||
                            ent.pppoe_username ||
                            ent.id.slice(0, 8)}
                        </p>
                        <p className="font-mono text-[10px] text-muted-foreground">
                          {ent.radius_username || ent.id.slice(0, 8)}
                        </p>
                      </TableCell>
                      <TableCell>
                        <Badge
                          variant="outline"
                          className="uppercase text-[10px]"
                        >
                          {ent.service_type || "—"}
                        </Badge>
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        {ent.source || "—"}
                      </TableCell>
                      <TableCell>
                        <Badge
                          variant={statusVariant(String(ent.status))}
                          className="uppercase text-[10px]"
                        >
                          {ent.status}
                        </Badge>
                      </TableCell>
                      <TableCell className="text-xs">
                        {ent.package_name ||
                          ent.package_snapshot?.name ||
                          "—"}
                      </TableCell>
                      <TableCell className="font-mono text-[10px]">
                        {ent.expires_at
                          ? new Date(ent.expires_at).toLocaleString()
                          : "—"}
                      </TableCell>
                      <TableCell className="font-mono text-[10px]">
                        {formatBytes(ent.bytes_used)} /{" "}
                        {formatBytes(ent.bytes_limit)}
                      </TableCell>
                      <TableCell className="text-right">
                        <div className="flex items-center justify-end gap-1">
                          {ent.status === "active" ||
                          ent.status === "grace" ? (
                            <>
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
                            </>
                          ) : null}
                        </div>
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
