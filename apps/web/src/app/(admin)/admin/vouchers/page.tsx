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
  type Router,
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
import { Checkbox } from "@/components/ui/checkbox";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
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
  shared_users?: number;
  active?: boolean;
};

type Charset = "crockford" | "alphanumeric" | "letters" | "digits";

type VoucherRow = {
  id: string;
  code_hint: string;
  status: string;
  price_kobo: number;
  package_name: string;
  duration_sec?: number;
  rate_limit?: string;
  expires_at?: string | null;
  redeem_by?: string | null;
  redeemed_at?: string | null;
  created_at: string;
  batch_id?: string | null;
  reprintable?: boolean;
  max_redemptions?: number;
  shared_users?: number;
};

type Issued = {
  id: string;
  code: string;
  code_hint: string;
  price_kobo: number;
  package_name?: string;
};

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
  const [batchMax, setBatchMax] = useState(1);
  const [codeLen, setCodeLen] = useState(10);
  const [charset, setCharset] = useState<Charset>("crockford");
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
  const [printLayout, setPrintLayout] = useState<PrintLayout>("a4-compact-24");
  const [printPrice, setPrintPrice] = useState(true);
  const [printBarcode, setPrintBarcode] = useState(false);
  const [printQr, setPrintQr] = useState(true);
  const [printQrTarget, setPrintQrTarget] = useState<"portal" | "code-only" | "gateway">("portal");
  const [printCopies, setPrintCopies] = useState(1);
  const [printQueue, setPrintQueue] = useState<Issued[]>([]);
  const [reprinting, setReprinting] = useState<string | null>(null);
  // Site the printed QR deep-links into (/p/<portal_slug>). Vouchers are
  // org-scoped, so the operator picks which hotspot's portal the card opens.
  const [routers, setRouters] = useState<Router[]>([]);
  const [printSlug, setPrintSlug] = useState("");
  const [orgName, setOrgName] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [vRes, pRes, rRes, oRes] = await Promise.all([
        authFetch("/v1/vouchers", token),
        authFetch("/v1/packages", token),
        authFetch("/v1/routers", token),
        authFetch("/v1/orgs/me", token),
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
      if (rRes.ok) {
        const body = await rRes.json();
        // Disabled routers are excluded server-side on redeem, so a QR that
        // points at one would land on a portal the API refuses.
        const list = (body.items ?? []).filter(
          (r: Router) => r.status !== "disabled",
        ) as Router[];
        setRouters(list);
        if (!printSlug && list[0]) {
          setPrintSlug(list[0].portal_slug);
        }
      }
      if (oRes.ok) {
        const body = await oRes.json();
        if (typeof body.name === "string") setOrgName(body.name);
      }
    } catch {
      setError("Network error");
    } finally {
      setLoading(false);
    }
  }, [token, pkgId, printSlug]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  async function issue() {
    const parsed = issueVoucherBatchSchema.safeParse({
      package_id: pkgId,
      quantity: qty,
      max_redemptions: batchMax,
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
          max_redemptions: parsed.data.max_redemptions,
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
    // A reprint carries the plan its own codes were issued against; the
    // package selected in the create form belongs to the next batch, not this one.
    const pkg = packages.find((p) => p.id === pkgId);
    openVoucherPrintWindow(
      codes.map((c) => {
        const fromBatch = Boolean(c.package_name);
        const row = fromBatch ? items.find((r) => r.id === c.id) : undefined;
        const durationSec = fromBatch
          ? row?.duration_sec
          : pkg?.duration_sec;
        return {
          code: c.code,
          price_kobo: c.price_kobo,
          package_name: c.package_name || pkg?.name,
          duration_label: durationSec
            ? formatDuration(durationSec)
            : undefined,
          expires_label: (row?.redeem_by ?? row?.expires_at)
            ? new Date((row.redeem_by ?? row.expires_at) as string).toLocaleDateString()
            : "90 days",
          shared_users: fromBatch
            ? row?.shared_users
            : pkg?.shared_users,
          max_redemptions: fromBatch
            ? row?.max_redemptions
            : batchMax,
        };
      }),
      {
        brand: orgName,
        layout: printLayout,
        showPrice: printPrice,
        showBarcode: printBarcode,
        showQr: printQr,
        qrTarget: printQrTarget,
        slug: printQrTarget === "portal" ? printSlug || undefined : undefined,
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
        package_name?: string;
      }>)
        .filter((r) => r.code)
        .map((r) => ({
          id: r.id,
          code: r.code as string,
          code_hint: r.code_hint,
          price_kobo: r.price_kobo,
          package_name: r.package_name,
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

  const pkg = packages.find((p) => p.id === pkgId);
  const qrSiteOptions = routers.map((r) => ({
    value: r.portal_slug,
    label: r.name || r.portal_slug,
    detail: `/p/${r.portal_slug}`,
  }));
  const sample = sampleCode({
    length: codeLen,
    charset,
    casing,
    prefix,
    group: groupCodes,
  });

  return (
    <AdminShell title="Vouchers" subtitle="Generate, print, and track access codes" onLogout={logout}>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">Voucher inventory</h2>
            <p className="text-sm text-muted-foreground">
              Print creates inventory — not revenue. Funded vouchers earn revenue as service is delivered over their validity period. Agent top-ups create prepaid balances. Unfunded owner-issued vouchers do not create financial revenue.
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
                    <DataTableColumnHeader column={column} title="Redeem-by" />
                  ),
                  cell: ({ row }) => (
                    <span className="text-xs text-muted-foreground">
                      {(row.original.redeem_by ?? row.original.expires_at)
                        ? new Date((row.original.redeem_by ?? row.original.expires_at) as string).toLocaleDateString()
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
              <Label htmlFor="gen-pkg">Package</Label>
              <Dropdown
                id="gen-pkg"
                value={pkgId}
                onChange={setPkgId}
                options={packages.map((p) => ({
                  value: p.id,
                  label: p.name,
                  detail: `${formatDuration(p.duration_sec)} · ${formatNaira(p.price_kobo)}${p.active === false ? " · unpublished" : ""}`,
                }))}
              />
              <p className="text-xs text-muted-foreground">
                {pkg
                  ? `${formatNaira(pkg.price_kobo)} per code × ${qty} = ${formatNaira(pkg.price_kobo * qty)} of access sold at list price.`
                  : "Pick the plan each code unlocks."}
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="qty">Quantity</Label>
              <IntField id="qty" value={qty} min={1} max={500} onCommit={setQty} />
              <p className="text-xs text-muted-foreground">
                1–500 codes per batch.
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="batch-max">Devices that can use this code</Label>
              <IntField
                id="batch-max"
                value={batchMax}
                min={1}
                max={10000}
                onCommit={setBatchMax}
              />
              <p className="text-xs text-muted-foreground">
                Each device redeems the code once. Used count is
                redemptions_used.
              </p>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-2">
                <Label htmlFor="len">Code length</Label>
                <IntField
                  id="len"
                  value={codeLen}
                  min={charset === "digits" ? 7 : 6}
                  max={16}
                  onCommit={setCodeLen}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="charset">Characters</Label>
                <Dropdown
                  id="charset"
                  value={charset}
                  onChange={(v) => setCharset(v as Charset)}
                  options={CHARSET_OPTIONS}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="casing">Letter case</Label>
                <Dropdown
                  id="casing"
                  value={casing}
                  onChange={(v) => setCasing(v === "lower" ? "lower" : "upper")}
                  options={CASING_OPTIONS}
                />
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
            <div className="space-y-1.5 border-b border-b-input pb-2.5">
              <div className="flex items-baseline justify-between gap-3">
                <span className="text-xs font-medium tracking-wider text-muted-foreground uppercase">
                  Example code
                </span>
                <span className="font-mono text-sm">{sample}</span>
              </div>
              <p className="text-xs text-muted-foreground">
                {charset === "digits"
                  ? "Numeric codes need 7+ characters — shorter ones are guessable. The prefix sits in front of the random part."
                  : "Length covers the random part only; the prefix is added in front of it."}
              </p>
            </div>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                checked={groupCodes}
                onCheckedChange={(v) => setGroupCodes(v === true)}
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
              <Label htmlFor="sp-pkg">Package</Label>
              <Dropdown
                id="sp-pkg"
                value={pkgId}
                onChange={setPkgId}
                options={packages.map((p) => ({
                  value: p.id,
                  label: p.name,
                  detail: `${formatDuration(p.duration_sec)} · ${formatNaira(p.price_kobo)}`,
                }))}
              />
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
              <Label htmlFor="sp-max">Devices that can use this code</Label>
              <IntField
                id="sp-max"
                value={specialMax}
                min={1}
                max={10000}
                onCommit={setSpecialMax}
              />
              <p className="text-xs text-muted-foreground">
                Each device redeems the code once. Used count is
                redemptions_used.
              </p>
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
              <Label htmlFor="layout">Layout</Label>
              <Dropdown
                id="layout"
                value={printLayout}
                onChange={(v) => setPrintLayout(v as PrintLayout)}
                options={LAYOUT_OPTIONS}
              />
              <p className="text-xs text-muted-foreground">
                {printQueue.length} codes · {printCopies} cop
                {printCopies === 1 ? "y" : "ies"} each.
              </p>
            </div>
            <div className="flex flex-wrap gap-x-6 gap-y-2">
              <label className="flex items-center gap-2 text-sm">
                <Checkbox
                  checked={printQr}
                  onCheckedChange={(v) => setPrintQr(v === true)}
                />
                Show QR code
              </label>
              <label className="flex items-center gap-2 text-sm">
                <Checkbox
                  checked={printPrice}
                  onCheckedChange={(v) => setPrintPrice(v === true)}
                />
                Show price
              </label>
              <label className="flex items-center gap-2 text-sm">
                <Checkbox
                  checked={printBarcode}
                  onCheckedChange={(v) => setPrintBarcode(v === true)}
                />
                Show barcode
              </label>
            </div>
            {printQr && (
              <div className="space-y-1.5">
                <Label htmlFor="qr-target" className="text-xs">QR code content</Label>
                <Dropdown
                  id="qr-target"
                  value={printQrTarget}
                  onChange={(v) => setPrintQrTarget(v as "portal" | "code-only" | "gateway")}
                  options={QR_TARGET_OPTIONS}
                />
              </div>
            )}
            {printQr && printQrTarget === "portal" && (
              <div className="space-y-1.5">
                <Label htmlFor="qr-site" className="text-xs">QR portal site</Label>
                {qrSiteOptions.length > 0 ? (
                  <>
                    <Dropdown
                      id="qr-site"
                      value={printSlug}
                      onChange={setPrintSlug}
                      options={qrSiteOptions}
                    />
                    <p className="text-xs text-muted-foreground">
                      Scanning opens this hotspot&apos;s portal with the code prefilled.
                    </p>
                  </>
                ) : (
                  <p className="text-xs text-muted-foreground">
                    No hotspot found — the QR will encode the code only until a
                    router with a portal is provisioned.
                  </p>
                )}
              </div>
            )}
            <div className="space-y-2">
              <Label htmlFor="copies">Copies</Label>
              <IntField
                id="copies"
                value={printCopies}
                min={1}
                max={5}
                onCommit={setPrintCopies}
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

// A number input you can actually edit. Coercing on every keystroke
// (`Number(e.target.value) || 1`) makes the field impossible to clear: an empty
// input parses to 0, the fallback snaps it back to 1, and the next digit lands
// *after* that 1, so typing 5 yields 15. The typed text is held while focused
// and only clamped into the numeric state on blur.
function IntField({
  id,
  value,
  min,
  max,
  onCommit,
}: {
  id: string;
  value: number;
  min: number;
  max: number;
  onCommit: (n: number) => void;
}) {
  const [draft, setDraft] = useState<string | null>(null);
  return (
    <Input
      id={id}
      type="number"
      inputMode="numeric"
      min={min}
      max={max}
      value={draft ?? String(value)}
      onChange={(e) => setDraft(e.target.value)}
      onBlur={() => {
        const n = Number.parseInt(draft ?? "", 10);
        setDraft(null);
        if (!Number.isNaN(n)) onCommit(Math.min(max, Math.max(min, n)));
      }}
    />
  );
}

type DropdownOption = { value: string; label: string; detail?: string };

// One node for both the closed trigger and the open row: the label carries the
// choice, the muted tail carries what the choice means.
function dropdownLabel(o: DropdownOption) {
  if (!o.detail) return o.label;
  return (
    <span className="flex w-full items-baseline justify-between gap-2">
      <span className="truncate">{o.label}</span>
      <span className="shrink-0 text-xs text-muted-foreground">{o.detail}</span>
    </span>
  );
}

function Dropdown({
  id,
  value,
  onChange,
  options,
}: {
  id: string;
  value: string;
  onChange: (v: string) => void;
  options: DropdownOption[];
}) {
  return (
    <Select
      value={value}
      onValueChange={(v) => onChange(String(v))}
      items={options.map((o) => ({ value: o.value, label: dropdownLabel(o) }))}
    >
      <SelectTrigger id={id} className="w-full">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectGroup>
          {options.map((o) => (
            <SelectItem key={o.value} value={o.value}>
              {dropdownLabel(o)}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  );
}

const CHARSET_OPTIONS: DropdownOption[] = [
  { value: "crockford", label: "Easy to read", detail: "no 0 O 1 I" },
  { value: "alphanumeric", label: "Letters + digits", detail: "A–Z 0–9" },
  { value: "letters", label: "Letters only", detail: "A–Z" },
  { value: "digits", label: "Digits only", detail: "0–9" },
];

const CASING_OPTIONS: DropdownOption[] = [
  { value: "upper", label: "UPPERCASE", detail: "reads at a distance" },
  { value: "lower", label: "lowercase", detail: "quieter" },
];

const LAYOUT_OPTIONS: DropdownOption[] = [
  { value: "a4-compact-24", label: "A4 · 24 vouchers (Compact Eco)", detail: "3×8 grid · 67% paper saving" },
  { value: "a4-micro-28", label: "A4 · 28 vouchers (Micro)", detail: "4×7 grid · maximum density" },
  { value: "a4-card-10", label: "A4 · 10 vouchers (Cards)", detail: "2×5 luxury business cards" },
  { value: "roll-58-eco", label: "58 mm POS (Eco)", detail: "35 mm ticket · low paper use" },
  { value: "roll-80-eco", label: "80 mm POS (Eco)", detail: "34 mm ticket · low paper use" },
  { value: "a4-2x4", label: "A4 · 8 vouchers (Legacy)", detail: "large format" },
  { value: "a4-3x3", label: "A4 · 9 vouchers (Legacy)", detail: "square format" },
  { value: "roll-58", label: "58 mm thermal (Standard)", detail: "receipt roll" },
  { value: "roll-80", label: "80 mm thermal (Standard)", detail: "receipt roll" },
];

const QR_TARGET_OPTIONS: DropdownOption[] = [
  { value: "portal", label: "Captive portal link", detail: "Camera opens portal with code auto-filled" },
  { value: "code-only", label: "Voucher code only", detail: "Camera shows text & copy button" },
  { value: "gateway", label: "Router gateway IP", detail: "http://10.10.0.1/login direct" },
];

// Kept in step with agents.CodeFormat's alphabets so the preview cannot promise
// a character the generator would never emit.
const ALPHABETS: Record<Charset, string> = {
  crockford: "ABCDEFGHJKLMNPQRSTUVWXYZ23456789",
  alphanumeric: "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789",
  letters: "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
  digits: "0123456789",
};

// Mirrors CodeFormat.Generate: `length` random symbols, prefix in front, then
// grouping over the whole normalised code, then casing. Deterministic on
// purpose — a random sample would change on every keystroke.
function sampleCode(f: {
  length: number;
  charset: Charset;
  casing: string;
  prefix: string;
  group: boolean;
}) {
  const alpha = ALPHABETS[f.charset];
  const min = f.charset === "digits" ? 7 : 6;
  const len = Math.min(16, Math.max(min, f.length));
  let body = "";
  for (let i = 0; i < len; i++) body += alpha[(i * 7 + 3) % alpha.length];
  let code = (f.prefix + body).toUpperCase().replace(/[^A-Z0-9]/g, "");
  if (f.group) code = groupCode(code);
  return f.casing === "lower" ? code.toLowerCase() : code;
}

function groupCode(code: string) {
  const n = code.length;
  if (n <= 4) return code;
  if (n === 10) return `${code.slice(0, 5)}-${code.slice(5)}`;
  if (n % 4 === 0) return joinEvery(code, 4);
  if (n % 3 === 0) return joinEvery(code, 3);
  if (n % 2 === 0) return `${code.slice(0, n / 2)}-${code.slice(n / 2)}`;
  return code;
}

function joinEvery(code: string, size: number) {
  const parts: string[] = [];
  for (let i = 0; i < code.length; i += size) parts.push(code.slice(i, i + size));
  return parts.join("-");
}
