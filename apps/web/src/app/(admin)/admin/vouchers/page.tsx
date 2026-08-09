"use client";

import { useCallback, useEffect, useState } from "react";
import {
  Loader2,
  Plus,
  Printer,
  Ticket,
  RefreshCw,
} from "lucide-react";
import { toast } from "sonner";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import {
  authFetch,
  formatDuration,
  formatNaira,
  newIdempotencyKey,
} from "@/lib/api";
import { openVoucherPrintWindow } from "@/lib/voucher-print";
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
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

type Pkg = {
  id: string;
  name: string;
  price_kobo: number;
  duration_sec: number;
  rate_limit?: string;
  active?: boolean;
};

type VoucherRow = {
  id: string;
  code_hint: string;
  status: string;
  price_kobo: number;
  package_name: string;
  duration_sec?: number;
  rate_limit?: string;
  expires_at?: string | null;
  redeemed_at?: string | null;
  created_at: string;
};

type Issued = { id: string; code: string; code_hint: string; price_kobo: number };

export default function AdminVouchersPage() {
  const { token, logout } = useAdminSession();
  const [items, setItems] = useState<VoucherRow[]>([]);
  const [packages, setPackages] = useState<Pkg[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [open, setOpen] = useState(false);
  const [pkgId, setPkgId] = useState("");
  const [qty, setQty] = useState(10);
  const [issuing, setIssuing] = useState(false);
  const [lastIssued, setLastIssued] = useState<Issued[]>([]);
  const [filter, setFilter] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [vRes, pRes] = await Promise.all([
        authFetch(`/v1/vouchers${filter ? `?status=${filter}` : ""}`, token),
        authFetch("/v1/packages", token),
      ]);
      if (vRes.ok) {
        const body = await vRes.json();
        setItems(body.items ?? []);
      } else {
        setError("Could not load vouchers");
      }
      if (pRes.ok) {
        const body = await pRes.json();
        const list = (body.items ?? body ?? []) as Pkg[];
        setPackages(list.filter((p) => p.active !== false));
        if (!pkgId && list[0]) setPkgId(list[0].id);
      }
    } catch {
      setError("Network error");
    } finally {
      setLoading(false);
    }
  }, [token, filter, pkgId]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  async function issue() {
    if (!pkgId) {
      toast.error("Select a package");
      return;
    }
    setIssuing(true);
    try {
      const res = await authFetch("/v1/vouchers/batches", token, {
        method: "POST",
        headers: { "Idempotency-Key": newIdempotencyKey("vch") },
        body: JSON.stringify({
          package_id: pkgId,
          quantity: qty,
          unit_price_kobo: 0, // server uses package price
        }),
      });
      if (!res.ok) {
        const t = await res.text();
        toast.error(t || "Issue failed");
        return;
      }
      const body = await res.json();
      const codes = (body.vouchers ?? []) as Issued[];
      setLastIssued(codes);
      toast.success(`Issued ${codes.length} vouchers`);
      setOpen(false);
      void load();
    } catch {
      toast.error("Issue failed");
    } finally {
      setIssuing(false);
    }
  }

  function printLast() {
    if (lastIssued.length === 0) {
      toast.message("Issue a batch first to print full codes");
      return;
    }
    const pkg = packages.find((p) => p.id === pkgId);
    openVoucherPrintWindow(
      lastIssued.map((c) => ({
        code: c.code,
        price_kobo: c.price_kobo,
        package_name: pkg?.name,
        duration_label: pkg ? formatDuration(pkg.duration_sec) : undefined,
        expires_label: "90 days from issue",
      })),
    );
  }

  function statusBadge(s: string) {
    const map: Record<string, string> = {
      unused: "border-emerald-500/40 text-emerald-600",
      redeemed: "border-sky-500/40 text-sky-600",
      expired: "border-amber-500/40 text-amber-600",
      void: "border-border text-muted-foreground",
    };
    return (
      <Badge variant="outline" className={cn("font-mono text-[10px] uppercase", map[s] || "")}>
        {s}
      </Badge>
    );
  }

  return (
    <AdminShell title="Vouchers" subtitle="Generate, print, and track access codes" onLogout={logout}>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">Voucher inventory</h2>
            <p className="text-sm text-muted-foreground">
              Print creates inventory — not revenue. Owner-issued vouchers count as
              revenue when redeemed. Agent wallet top-ups are cash-in from resellers
              (agent-sold codes are not counted again on redeem). Full codes are shown
              only once at print time.
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button type="button" variant="outline" size="sm" onClick={() => void load()}>
              <RefreshCw className="size-4" />
              Refresh
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={printLast}
              disabled={lastIssued.length === 0}
            >
              <Printer className="size-4" />
              Print last batch
            </Button>
            <Button type="button" size="sm" onClick={() => setOpen(true)}>
              <Plus className="size-4" />
              Generate vouchers
            </Button>
          </div>
        </div>

        {error && (
          <Alert variant="destructive">
            <AlertTitle>Error</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        {lastIssued.length > 0 && (
          <Card size="sm" className="border-primary/30 bg-primary/5">
            <CardHeader className="pb-2">
              <CardTitle className="text-sm normal-case">
                Last batch ready to print ({lastIssued.length})
              </CardTitle>
              <CardDescription>
                Codes are not stored in plain text after this session. Print now.
              </CardDescription>
            </CardHeader>
            <CardContent>
              <Button type="button" size="sm" onClick={printLast}>
                <Printer className="size-4" />
                Premium print layout
              </Button>
            </CardContent>
          </Card>
        )}

        <div className="flex flex-wrap gap-2">
          {["", "unused", "redeemed", "expired", "void"].map((s) => (
            <Button
              key={s || "all"}
              type="button"
              size="sm"
              variant={filter === s ? "default" : "outline"}
              onClick={() => setFilter(s)}
            >
              {s || "All"}
            </Button>
          ))}
        </div>

        <Card size="sm">
          <CardContent className="pt-4">
            {loading ? (
              <Skeleton className="h-40 w-full" />
            ) : items.length === 0 ? (
              <div className="py-12 text-center">
                <Ticket className="mx-auto size-8 text-muted-foreground/50" />
                <p className="mt-3 text-sm font-medium">No vouchers yet</p>
                <p className="mt-1 text-xs text-muted-foreground">
                  Generate a batch from an active package.
                </p>
              </div>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Code</TableHead>
                    <TableHead>Plan</TableHead>
                    <TableHead>Price</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead>Expires</TableHead>
                    <TableHead className="text-right">Created</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((v) => (
                    <TableRow key={v.id}>
                      <TableCell className="font-mono text-xs font-semibold">
                        {v.code_hint}
                      </TableCell>
                      <TableCell className="text-sm">
                        {v.package_name || "—"}
                        {v.duration_sec ? (
                          <span className="ml-1 text-xs text-muted-foreground">
                            · {formatDuration(v.duration_sec)}
                          </span>
                        ) : null}
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        {formatNaira(v.price_kobo)}
                      </TableCell>
                      <TableCell>{statusBadge(v.status)}</TableCell>
                      <TableCell className="text-xs text-muted-foreground">
                        {v.expires_at
                          ? new Date(v.expires_at).toLocaleDateString()
                          : "—"}
                      </TableCell>
                      <TableCell className="text-right text-xs text-muted-foreground">
                        {new Date(v.created_at).toLocaleString()}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      </div>

      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="sm:max-w-md">
          <SheetHeader>
            <SheetTitle>Generate vouchers</SheetTitle>
            <SheetDescription>
              Creates unused codes for this organization (no agent float debit).
            </SheetDescription>
          </SheetHeader>
          <div className="mt-6 space-y-4 px-1">
            <div className="space-y-2">
              <Label>Package</Label>
              <select
                className="flex h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
                value={pkgId}
                onChange={(e) => setPkgId(e.target.value)}
              >
                {packages.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name} · {formatNaira(p.price_kobo)} ·{" "}
                    {formatDuration(p.duration_sec)}
                  </option>
                ))}
              </select>
            </div>
            <div className="space-y-2">
              <Label htmlFor="qty">Quantity</Label>
              <Input
                id="qty"
                type="number"
                min={1}
                max={200}
                value={qty}
                onChange={(e) => setQty(Number(e.target.value) || 1)}
              />
            </div>
          </div>
          <SheetFooter className="mt-6">
            <Button type="button" variant="outline" onClick={() => setOpen(false)}>
              Cancel
            </Button>
            <Button type="button" onClick={() => void issue()} disabled={issuing}>
              {issuing ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <Ticket className="size-4" />
              )}
              Issue
            </Button>
          </SheetFooter>
        </SheetContent>
      </Sheet>
    </AdminShell>
  );
}
