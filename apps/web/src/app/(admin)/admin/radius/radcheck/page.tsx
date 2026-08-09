"use client";

import { useCallback, useEffect, useState } from "react";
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
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";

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
            {loading && items.length === 0 ? (
              <Skeleton className="h-32 w-full" />
            ) : items.length === 0 ? (
              <p className="text-xs text-muted-foreground py-6 text-center">
                No radcheck rows yet. Redeem a voucher or complete a payment so
                the worker can provision RADIUS.
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>User</TableHead>
                    <TableHead>Attribute</TableHead>
                    <TableHead>Op</TableHead>
                    <TableHead>Value</TableHead>
                    <TableHead>Package</TableHead>
                    <TableHead>Status</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((r) => (
                    <TableRow key={r.id}>
                      <TableCell>
                        <p className="text-sm font-semibold">{r.display_name}</p>
                        <p className="font-mono text-[10px] text-muted-foreground">
                          {r.username}
                        </p>
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        {r.attribute}
                      </TableCell>
                      <TableCell className="font-mono text-xs">{r.op}</TableCell>
                      <TableCell className="font-mono text-xs">
                        {r.sensitive ? (
                          <Badge variant="outline" className="text-[10px]">
                            redacted
                          </Badge>
                        ) : (
                          r.value_preview
                        )}
                      </TableCell>
                      <TableCell className="text-xs">
                        {r.package_name || "—"}
                      </TableCell>
                      <TableCell>
                        <Badge
                          variant="outline"
                          className="uppercase text-[10px]"
                        >
                          {r.entitlement_status || "—"}
                        </Badge>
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
