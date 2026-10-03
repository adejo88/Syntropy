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
import {
  openVoucherPrintWindow,
  type PrintLayout,
} from "@/lib/voucher-print";
import Link from "next/link";
import {
  issueVoucherBatchSchema,
  specialVoucherSchema,
} from "@/lib/validation/voucher";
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
import { cn } from "@/lib/utils";
import { DataTable } from "@/components/data-table/data-table";
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header";
import { createDataTableColumns } from "@/components/data-table/features";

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
  batch_id?: string | null;
  reprintable?: boolean;
};

type Issued = { id: string; code: string; code_hint: string; price_kobo: number };

const cols = createDataTableColumns<VoucherRow>();

export default function AdminVouchersPage() {
  const { token, logout } = useAdminSession();
  const [items, setItems] = useState<VoucherRow[]>([]);
  const [packages, setPackages] = useState<Pkg[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [open, setOpen] = useState(false);
  const [pkgId, setPkgId] = useState("");
  const [qty, setQty] = useState(10);
  const [codeLen, setCodeLen] = useState(10);
  const [charset, setCharset] = useState<
    "crockford" | "alphanumeric" | "letters" | "digits"
  >("crockford");
  const [casing, setCasing] = useState<"upper" | "lower">("upper");
  const [prefix, setPrefix] = useState("");
  const [groupCodes, setGroupCodes] = useState(true);
  const [specialOpen, setSpecialOpen] = useState(false);
  const [specialCode, setSpecialCode] = useState("");
  const [specialMax, setSpecialMax] = useState(1);
  const [specialNote, setSpecialNote] = useState("");
  const [issuing, setIssuing] = useState(false);
  const [lastIssued, setLastIssued] = useState<Issued[]>([]);
  const [printOpen, setPrintOpen] = useState(false);
  const [printLayout, setPrintLayout] = useState<PrintLayout>("a4-2x4");
  const [printPrice, setPrintPrice] = useState(true);
  const [printBarcode, setPrintBarcode] = useState(true);
  const [printCopies, setPrintCopies] = useState(1);
  const [printQueue, setPrintQueue] = useState<Issued[]>([]);
  const [reprinting, setReprinting] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [vRes, pRes] = await Promise.all([
        authFetch("/v1/vouchers", token),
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
        setPackages(list);
        if (!pkgId && list[0]) {
          const firstActive = list.find((p) => p.active !== false);
          setPkgId((firstActive ?? list[0]).id);
        }
      }
    } catch {
      setError("Network error");
    } finally {
      setLoading(false);
    }
  }, [token, pkgId]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  async function issue() {
    const parsed = issueVoucherBatchSchema.safeParse({
      package_id: pkgId,
      quantity: qty,
      format: {
        length: codeLen,
        charset,
        casing,
        prefix,
        group: groupCodes,
      },
    });
    if (!parsed.success) {
      toast.error(parsed.error.issues[0]?.message ?? "Select a package");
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
          unit_price_kobo: 0,
          format: parsed.data.format,
        }),
      });
      if (!res.ok) {
        let msg = "Could not generate vouchers";
        try {
          const j = (await res.json()) as {
            error?: { message?: string; code?: string };
          };
          msg = j.error?.message || msg;
        } catch {
          /* keep */
        }
        toast.error(msg);
        return;
      }
      const body = await res.json();
      const codes = (body.vouchers ?? []) as Issued[];
      setLastIssued(codes);
      setPrintQueue(codes);
      toast.success(`Issued ${codes.length} vouchers`);
      setOpen(false);
      setPrintOpen(true);
      void load();
    } catch {
      toast.error("Issue failed");
    } finally {
      setIssuing(false);
    }
  }

  async function issueSpecial() {
    const parsed = specialVoucherSchema.safeParse({
      package_id: pkgId,
      code: specialCode,
      max_redemptions: specialMax,
      note: specialNote,
    });
    if (!parsed.success) {
      toast.error(parsed.error.issues[0]?.message ?? "Invalid special code");
      return;
    }
    setIssuing(true);
    try {
      const res = await authFetch("/v1/vouchers/special", token, {
        method: "POST",
        body: JSON.stringify(parsed.data),
      });
      if (!res.ok) {
        const j = (await res.json().catch(() => ({}))) as {
          error?: { message?: string };
        };
        toast.error(j.error?.message || "Could not create special code");
        return;
      }
      const body = (await res.json()) as Issued;
      setLastIssued([body]);
      setPrintQueue([body]);
      toast.success("Special voucher created");
      setSpecialOpen(false);
      setPrintOpen(true);
      void load();
    } catch {
      toast.error("Issue failed");
    } finally {
      setIssuing(false);
    }
  }

  function runPrint(codes: Issued[]) {
    if (codes.length === 0) {
      toast.message("No full codes to print");
      return;
    }
    const pkg = packages.find((p) => p.id === pkgId);
    openVoucherPrintWindow(
      codes.map((c) => ({
        code: c.code,
        price_kobo: c.price_kobo,
        package_name: pkg?.name,
        duration_label: pkg ? formatDuration(pkg.duration_sec) : undefined,
        expires_label: "90 days from issue",
      })),
      {
        layout: printLayout,
        showPrice: printPrice,
        showBarcode: printBarcode,
        copies: printCopies,
      },
    );
  }

  function printLast() {
    if (lastIssued.length === 0) {
      toast.message("Issue a batch first, or reprint unused from the table");
      return;
    }
    setPrintQueue(lastIssued);
    setPrintOpen(true);
  }

  async function reprintBatch(batchId: string) {
    setReprinting(batchId);
    try {
      const res = await authFetch(`/v1/voucher-batches/${batchId}/print`, token);
      if (!res.ok) {
        toast.error("Could not load codes for reprint");
        return;
      }
      const body = await res.json();
      const codes = ((body.items ?? []) as Array<{
        code?: string;
        code_hint: string;
        price_kobo: number;
        id: string;
      }>)
        .filter((r) => r.code)
        .map((r) => ({
          id: r.id,
          code: r.code as string,
          code_hint: r.code_hint,
          price_kobo: r.price_kobo,
        }));
      if (codes.length === 0) {
        toast.message(
          "This batch is not reprintable. Codes issued before encryption cannot be recovered — void and generate a new batch.",
        );
        return;
      }
      setPrintQueue(codes);
      setPrintOpen(true);
    } finally {
      setReprinting(null);
    }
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
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setSpecialOpen(true)}
            >
              Special code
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

        <Card size="sm">
          <CardHeader>
            <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
              <Ticket className="size-4 text-primary" />
              Vouchers ({items.length})
            </CardTitle>
            <CardDescription>
              Search and filter inventory. Full codes appear only at print time.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <DataTable
              columns={cols.columns([
                cols.accessor("code_hint", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Code" />
                  ),
                  cell: ({ row }) => (
                    <Link
                      href={`/admin/vouchers/${row.original.id}`}
                      className="font-mono text-xs font-semibold text-primary hover:underline"
                    >
                      {row.original.code_hint}
                    </Link>
                  ),
                }),
                cols.accessor("package_name", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Plan" />
                  ),
                  cell: ({ row }) => (
                    <span className="text-sm">
                      {row.original.package_name || "—"}
                      {row.original.duration_sec ? (
                        <span className="ml-1 text-xs text-muted-foreground">
                          · {formatDuration(row.original.duration_sec)}
                        </span>
                      ) : null}
                    </span>
                  ),
                }),
                cols.accessor("price_kobo", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Price" />
                  ),
                  cell: ({ row }) => (
                    <span className="font-mono text-xs">
                      {formatNaira(row.original.price_kobo)}
                    </span>
                  ),
                }),
                cols.accessor("status", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Status" />
                  ),
                  cell: ({ row }) => statusBadge(row.original.status),
                }),
                cols.accessor("expires_at", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Expires" />
                  ),
                  cell: ({ row }) => (
                    <span className="text-xs text-muted-foreground">
                      {row.original.expires_at
                        ? new Date(row.original.expires_at).toLocaleDateString()
                        : "—"}
                    </span>
                  ),
                }),
                cols.accessor("created_at", {
                  header: ({ column }) => (
                    <DataTableColumnHeader column={column} title="Created" />
                  ),
                  cell: ({ row }) => (
                    <span className="text-xs text-muted-foreground">
                      {new Date(row.original.created_at).toLocaleString()}
                    </span>
                  ),
                }),
                cols.display({
                  id: "reprint",
                  header: () => <span className="sr-only">Reprint</span>,
                  enableSorting: false,
                  cell: ({ row }) =>
                    row.original.status === "unused" && row.original.batch_id ? (
                      row.original.reprintable ? (
                        <Button
                          type="button"
                          variant="outline"
                          size="sm"
                          disabled={reprinting === row.original.batch_id}
                          onClick={() => void reprintBatch(row.original.batch_id!)}
                        >
                          <Printer className="size-3.5" />
                          Reprint
                        </Button>
                      ) : (
                        <span className="text-[11px] text-muted-foreground">
                          Not reprintable
                        </span>
                      )
                    ) : null,
                }),
              ])}
              data={items}
              loading={loading && items.length === 0}
              searchKeys={["code_hint", "package_name", "status"]}
              searchPlaceholder="Search code, plan, status…"
              facets={[
                {
                  columnId: "status",
                  title: "Status",
                  options: [
                    { label: "Unused", value: "unused" },
                    { label: "Redeemed", value: "redeemed" },
                    { label: "Expired", value: "expired" },
                    { label: "Void", value: "void" },
                  ],
                },
              ]}
              getRowId={(v) => v.id}
              emptyMessage="No vouchers yet. Generate a batch from an active package."
            />
          </CardContent>
        </Card>
      </div>

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Generate vouchers</DialogTitle>
            <DialogDescription>
              Creates unused codes. Print immediately — you can reprint unused
              codes later.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4">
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
                    {p.active === false ? " · unpublished" : ""}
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
            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-2">
                <Label htmlFor="len">Code length</Label>
                <Input
                  id="len"
                  type="number"
                  min={charset === "digits" ? 7 : 6}
                  max={16}
                  value={codeLen}
                  onChange={(e) => setCodeLen(Number(e.target.value) || 10)}
                />
              </div>
              <div className="space-y-2">
                <Label>Characters</Label>
                <select
                  className="flex h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
                  value={charset}
                  onChange={(e) =>
                    setCharset(e.target.value as typeof charset)
                  }
                >
                  <option value="crockford">Easy (no 0/O/1/I)</option>
                  <option value="alphanumeric">Letters + digits</option>
                  <option value="letters">Letters only</option>
                  <option value="digits">Digits only</option>
                </select>
              </div>
              <div className="space-y-2">
                <Label>Letter case</Label>
                <select
                  className="flex h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
                  value={casing}
                  onChange={(e) =>
                    setCasing(e.target.value === "lower" ? "lower" : "upper")
                  }
                >
                  <option value="upper">UPPERCASE</option>
                  <option value="lower">lowercase</option>
                </select>
              </div>
              <div className="space-y-2">
                <Label htmlFor="pfx">Prefix</Label>
                <Input
                  id="pfx"
                  value={prefix}
                  maxLength={6}
                  className="font-mono"
                  onChange={(e) => setPrefix(e.target.value.toUpperCase())}
                  placeholder="optional"
                />
              </div>
            </div>
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={groupCodes}
                onChange={(e) => setGroupCodes(e.target.checked)}
              />
              Group with dashes (easier to type)
            </label>
          </div>
          <DialogFooter>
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
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={specialOpen} onOpenChange={setSpecialOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Special voucher code</DialogTitle>
            <DialogDescription>
              You choose the exact code (for example WELCOME2026). Default is
              one redeem.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4">
            <div className="space-y-2">
              <Label>Package</Label>
              <select
                className="flex h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
                value={pkgId}
                onChange={(e) => setPkgId(e.target.value)}
              >
                {packages.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name} · {formatNaira(p.price_kobo)}
                  </option>
                ))}
              </select>
            </div>
            <div className="space-y-2">
              <Label htmlFor="sp-code">Code</Label>
              <Input
                id="sp-code"
                className="font-mono uppercase"
                value={specialCode}
                onChange={(e) => setSpecialCode(e.target.value.toUpperCase())}
                placeholder="WELCOME2026"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="sp-max">Max redemptions</Label>
              <Input
                id="sp-max"
                type="number"
                min={1}
                max={10000}
                value={specialMax}
                onChange={(e) => setSpecialMax(Number(e.target.value) || 1)}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="sp-note">Note</Label>
              <Input
                id="sp-note"
                value={specialNote}
                onChange={(e) => setSpecialNote(e.target.value)}
                placeholder="Launch promo"
              />
            </div>
          </div>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setSpecialOpen(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              onClick={() => void issueSpecial()}
              disabled={issuing}
            >
              {issuing ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <Ticket className="size-4" />
              )}
              Create
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={printOpen} onOpenChange={setPrintOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Print vouchers</DialogTitle>
            <DialogDescription>
              {printQueue.length} unused code{printQueue.length === 1 ? "" : "s"}
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-3">
            <div className="space-y-2">
              <Label>Layout</Label>
              <select
                className="flex h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
                value={printLayout}
                onChange={(e) => setPrintLayout(e.target.value as PrintLayout)}
              >
                <option value="a4-2x4">A4 · large cards</option>
                <option value="a4-3x3">A4 · dense grid</option>
                <option value="roll-58">58mm thermal</option>
                <option value="roll-80">80mm thermal</option>
              </select>
            </div>
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={printPrice}
                onChange={(e) => setPrintPrice(e.target.checked)}
              />
              Show price
            </label>
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={printBarcode}
                onChange={(e) => setPrintBarcode(e.target.checked)}
              />
              Show barcode
            </label>
            <div className="space-y-2">
              <Label htmlFor="copies">Copies</Label>
              <Input
                id="copies"
                type="number"
                min={1}
                max={5}
                value={printCopies}
                onChange={(e) => setPrintCopies(Number(e.target.value) || 1)}
              />
            </div>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setPrintOpen(false)}>
              Cancel
            </Button>
            <Button
              type="button"
              onClick={() => {
                runPrint(printQueue);
                setPrintOpen(false);
              }}
            >
              <Printer className="size-4" />
              Print
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </AdminShell>
  );
}
