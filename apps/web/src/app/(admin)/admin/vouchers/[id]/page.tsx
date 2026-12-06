"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import {
  AlertCircle,
  ArrowLeft,
  Ban,
  Check,
  Copy,
  ExternalLink,
  Info,
  Loader2,
  Printer,
  RefreshCw,
  Router,
  Unplug,
} from "lucide-react";
import { toast } from "sonner";
import { AdminShell } from "@/components/admin/admin-shell";
import {
  getTokenClaims,
  useAdminSession,
} from "@/components/admin/use-admin-session";
import { authFetch, formatBytes, formatDuration, formatNaira } from "@/lib/api";
import { copyToClipboard } from "@/lib/clipboard";
import { openVoucherPrintWindow } from "@/lib/voucher-print";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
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
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

type PackageSnapshot = {
  name?: string;
  service_type?: string;
  price_kobo?: number;
  list_price_kobo?: number;
  duration_sec?: number;
  data_bytes?: number | null;
  rate_limit?: string | null;
  shared_users?: number;
  fup_rate_limit?: string | null;
  fup_threshold_bytes?: number | null;
};

type CodeFormat = {
  kind?: string;
  charset?: string;
  length?: number;
  prefix?: string;
  group?: boolean;
  casing?: string;
};

type VoucherUsage = {
  entitlement_id?: string;
  network_session_id?: string;
  phone?: string | null;
  customer_id?: string | null;
  router_name?: string | null;
  bytes_used?: number;
  bytes_limit?: number | null;
  entitlement_status?: string;
  mac_address?: string | null;
  redeemed_at?: string | null;
  open_sessions?: number;
  usage_as_of?: string | null;
};

type VoucherDetail = {
  id: string;
  code_hint: string;
  kind: string;
  status: string;
  price_kobo: number;
  package_name: string;
  package_snapshot?: PackageSnapshot;
  batch_id?: string | null;
  note?: string | null;
  max_redemptions: number;
  redemptions_used: number;
  expires_at?: string | null;
  redeem_by?: string | null;
  redeemed_at?: string | null;
  created_at: string;
  reprintable?: boolean;
  format?: CodeFormat;
  usage?: VoucherUsage;
  grants?: VoucherUsage[];
};

const CHARSET_LABELS: Record<string, string> = {
  digits: "Digits",
  letters: "Letters",
  alphanumeric: "Letters + Digits",
  crockford: "Crockford Base32",
};

export default function VoucherDetailPage() {
  const { id } = useParams<{ id: string }>();
  const { token, logout } = useAdminSession();
  const [item, setItem] = useState<VoucherDetail | null>(null);
  const [checkedAt, setCheckedAt] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [confirmVoid, setConfirmVoid] = useState(false);
  const [confirmKick, setConfirmKick] = useState(false);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [orgName, setOrgName] = useState("");

  const role = token ? getTokenClaims(token)?.role : undefined;
  const canWrite = role === "owner" || role === "admin";

  const load = useCallback(async () => {
    if (!id) return;
    setError(null);
    try {
      const [res, orgRes] = await Promise.all([
        authFetch(`/v1/vouchers/${id}`, token),
        authFetch("/v1/orgs/me", token),
      ]);
      if (!res.ok) {
        setError("Voucher not found.");
        setItem(null);
        return;
      }
      setItem((await res.json()) as VoucherDetail);
      setCheckedAt(Date.now());
      if (orgRes.ok) {
        const body = await orgRes.json();
        if (typeof body.name === "string") setOrgName(body.name);
      }
    } catch {
      setError("Could not load voucher details.");
    } finally {
      setLoading(false);
    }
  }, [id, token]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  async function handleCopy(key: string, text: string, label: string) {
    const ok = await copyToClipboard(text);
    if (ok) {
      setCopiedKey(key);
      toast.success(`${label} copied`);
      setTimeout(() => {
        setCopiedKey((curr) => (curr === key ? null : curr));
      }, 2000);
    } else {
      toast.error("Could not copy");
    }
  }

  async function voidCode() {
    if (!item) return;
    setBusy("void");
    try {
      const res = await authFetch(`/v1/vouchers/${item.id}/void`, token, {
        method: "POST",
      });
      if (res.status === 409) {
        toast.error("Only unused codes can be voided — this voucher has already been redeemed.");
      } else if (!res.ok) {
        toast.error("Could not void this voucher.");
      } else {
        toast.success("Voucher voided");
        setConfirmVoid(false);
        void load();
      }
    } finally {
      setBusy(null);
    }
  }

  async function kickSession() {
    const entitlementId = item?.usage?.entitlement_id;
    if (!entitlementId) return;
    setBusy("kick");
    try {
      const res = await authFetch(`/v1/sessions/${entitlementId}/kick`, token, {
        method: "POST",
        body: JSON.stringify({
          reason: "admin_voucher_detail",
          acct_unique_id: item.usage?.network_session_id || undefined,
        }),
      });
      if (!res.ok) {
        toast.error("Could not enqueue disconnect.");
      } else {
        toast.success("Disconnect queued — NAS drops session within seconds.");
        setConfirmKick(false);
        void load();
      }
    } finally {
      setBusy(null);
    }
  }

  async function printThisCode() {
    if (!item?.batch_id) return;
    setBusy("print");
    try {
      const res = await authFetch(
        `/v1/voucher-batches/${item.batch_id}/print`,
        token,
      );
      if (!res.ok) {
        toast.error("Could not retrieve printable code.");
        return;
      }
      const body = await res.json();
      const rows = (body.items ?? []) as Array<{
        id: string;
        code?: string;
        price_kobo: number;
      }>;
      const row = rows.find((r) => r.id === item.id && r.code);
      if (!row?.code) {
        toast.message(
          "No printable plaintext for this code — it is either already redeemed or predates encryption at issue.",
        );
        return;
      }
      const snap = item.package_snapshot;
      const opened = openVoucherPrintWindow(
        [
          {
            code: row.code,
            price_kobo: row.price_kobo,
            package_name: snap?.name || item.package_name,
            duration_label: snap?.duration_sec
              ? formatDuration(snap.duration_sec)
              : undefined,
            expires_label: (item.redeem_by ?? item.expires_at)
              ? new Date((item.redeem_by ?? item.expires_at) as string).toLocaleDateString()
              : undefined,
            shared_users: snap?.shared_users,
            max_redemptions: item.max_redemptions,
          },
        ],
        {
          brand: orgName,
          layout: "a4-compact-24",
          showPrice: true,
          showQr: true,
          showBarcode: false,
          copies: 1,
        },
      );
      if (!opened) toast.error("The browser blocked the print pop-up window.");
    } finally {
      setBusy(null);
    }
  }

  const snap = item?.package_snapshot;
  const soldAt = item?.price_kobo;
  const listAt = snap?.list_price_kobo ?? snap?.price_kobo;
  const discounted =
    soldAt != null && listAt != null && listAt > 0 && soldAt < listAt;
  const discountPct =
    discounted && listAt ? Math.round(((listAt - soldAt) / listAt) * 100) : 0;
  const seatsLeft = (item?.max_redemptions ?? 1) - (item?.redemptions_used ?? 0);
  const pastExpiry =
    item?.status === "unused" &&
    !!(item?.redeem_by ?? item?.expires_at) &&
    new Date((item.redeem_by ?? item.expires_at) as string).getTime() < checkedAt;
  const canPrint =
    canWrite &&
    item?.status === "unused" &&
    !!item?.batch_id &&
    item?.reprintable === true;

  return (
    <AdminShell
      title="Voucher Detail"
      subtitle="Usage, network session, and lifecycle for one code"
      onLogout={logout}
    >
      <div className="space-y-6">
        {/* Navigation & Clean Hero Header */}
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <Link
              href="/admin/vouchers"
              className={cn(
                buttonVariants({ variant: "ghost", size: "sm" }),
                "-ml-2 gap-1.5 text-muted-foreground hover:text-foreground",
              )}
            >
              <ArrowLeft className="size-4" />
              <span>Back to Vouchers</span>
            </Link>

            <div className="flex flex-wrap items-center gap-2">
              {canPrint ? (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={busy !== null}
                  onClick={() => void printThisCode()}
                  className="gap-1.5"
                >
                  {busy === "print" ? (
                    <Loader2 className="size-3.5 animate-spin" />
                  ) : (
                    <Printer className="size-3.5" />
                  )}
                  <span>Print Code</span>
                </Button>
              ) : null}

              {canWrite && item?.status === "unused" ? (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={busy !== null}
                  onClick={() => setConfirmVoid(true)}
                  className="gap-1.5 text-destructive hover:border-destructive/40 hover:bg-destructive/10 hover:text-destructive"
                >
                  <Ban className="size-3.5" />
                  <span>Void</span>
                </Button>
              ) : null}

              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={loading}
                onClick={() => {
                  setLoading(true);
                  void load();
                }}
                className="gap-1.5"
              >
                <RefreshCw
                  className={cn("size-3.5", loading && "animate-spin")}
                />
                <span className="hidden sm:inline">Refresh</span>
              </Button>
            </div>
          </div>

          {/* Clean Main Voucher Identity */}
          {item ? (
            <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
              <div>
                <div className="flex flex-wrap items-center gap-3">
                  <span className="font-mono text-2xl font-bold tracking-wider text-foreground sm:text-3xl">
                    {item.code_hint}
                  </span>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-xs"
                    onClick={() =>
                      void handleCopy("hint", item.code_hint, "Code hint")
                    }
                    aria-label="Copy code hint"
                    className="text-muted-foreground hover:text-foreground"
                  >
                    {copiedKey === "hint" ? (
                      <Check className="size-4 text-emerald-500" />
                    ) : (
                      <Copy className="size-4" />
                    )}
                  </Button>
                  <StatusBadge status={item.status} pastExpiry={pastExpiry} />
                </div>

                <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                  <span className="font-semibold text-foreground">
                    {snap?.name || item.package_name}
                  </span>
                  <span>•</span>
                  <span className="font-mono font-medium text-primary">
                    {formatNaira(item.price_kobo)}
                  </span>
                  <span>•</span>
                  <span>
                    Issued {relativeFromNow(item.created_at, checkedAt) ?? "recently"}
                  </span>
                  {item.batch_id ? (
                    <>
                      <span>•</span>
                      <span className="font-mono">
                        Batch {item.batch_id.slice(0, 8)}
                      </span>
                    </>
                  ) : null}
                </div>
              </div>
            </div>
          ) : null}
        </div>

        {/* Error Alert */}
        {error ? (
          <Alert variant="destructive">
            <AlertCircle className="size-4" />
            <AlertTitle>Error loading voucher</AlertTitle>
            <AlertDescription className="flex items-center justify-between gap-3 pt-1">
              <span>{error}</span>
              <Button
                type="button"
                variant="outline"
                size="xs"
                onClick={() => {
                  setLoading(true);
                  void load();
                }}
              >
                <RefreshCw className="size-3" />
                Retry
              </Button>
            </AlertDescription>
          </Alert>
        ) : null}

        {/* Loading Skeletons */}
        {loading && !item ? (
          <div className="space-y-6">
            <Skeleton className="h-20 w-full rounded-lg" />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
              <Skeleton className="h-72 w-full lg:col-span-7" />
              <Skeleton className="h-72 w-full lg:col-span-5" />
            </div>
          </div>
        ) : null}

        {item ? (
          <>
            {/* Warning Alert if Expired Unused */}
            {pastExpiry ? (
              <Alert className="border-amber-500/30 bg-amber-500/5 text-amber-600 dark:text-amber-400">
                <AlertCircle className="size-4 text-amber-600 dark:text-amber-400" />
                <AlertTitle className="text-sm font-semibold">
                  Expired Unused
                </AlertTitle>
                <AlertDescription className="text-xs text-muted-foreground">
                  Redeem-by {relativeFromNow(item.redeem_by ?? item.expires_at, checkedAt) ?? "has passed"}. This unused code can no longer grant access. Existing grants keep their access expiry.
                </AlertDescription>
              </Alert>
            ) : null}

            {/* Seamless 4-Metric Summary Ribbon (No separate cards!) */}
            <div className="grid grid-cols-2 divide-y divide-border/60 rounded-lg border border-border/70 bg-card/60 sm:grid-cols-4 sm:divide-x sm:divide-y-0">
              <div className="p-4">
                <div className="text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
                  Lifecycle
                </div>
                <div className="mt-1 font-semibold text-foreground">
                  {pastExpiry
                    ? "Expired Unused"
                    : item.status === "redeemed"
                      ? "Redeemed"
                      : item.status === "void"
                        ? "Voided"
                        : "Unused"}
                </div>
                <div className="text-xs text-muted-foreground">
                  {item.redemptions_used} of {item.max_redemptions} used
                  {seatsLeft > 0 ? ` (${seatsLeft} left)` : ""}
                </div>
              </div>

              <div className="p-4">
                <div className="text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
                  Tariff
                </div>
                <div className="mt-1 font-mono font-semibold text-foreground">
                  {formatNaira(item.price_kobo)}
                </div>
                <div className="text-xs text-muted-foreground">
                  {snap?.duration_sec
                    ? formatDuration(snap.duration_sec)
                    : "No time limit"}
                  {snap?.rate_limit ? ` • ${snap.rate_limit}` : ""}
                </div>
              </div>

              <div className="p-4">
                <div className="text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
                  Data Transferred
                </div>
                <div className="mt-1 font-mono font-semibold text-foreground">
                  {dataUsed(item.usage?.bytes_used)}
                </div>
                <div className="text-xs text-muted-foreground">
                  {item.usage?.bytes_limit
                    ? `of ${formatBytes(item.usage.bytes_limit)} cap`
                    : "Unlimited quota"}
                </div>
              </div>

              <div className="p-4">
                <div className="text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
                  Network Session
                </div>
                <div className="mt-1 truncate font-semibold text-foreground">
                  {item.usage?.router_name || (item.status === "unused" ? "Awaiting login" : "None")}
                </div>
                <div className="truncate font-mono text-xs text-muted-foreground">
                  {item.usage?.mac_address
                    ? item.usage.mac_address.toUpperCase()
                    : item.status === "unused"
                      ? "No MAC bound"
                      : "—"}
                </div>
              </div>
            </div>

            {/* Two Clean Columns: Left (Usage + Credential), Right (Tariff Contract) */}
            <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-12">
              {/* Left Column (7/12 width) */}
              <div className="space-y-6 lg:col-span-7">
                {/* Session & Telemetry Card */}
                <Card size="sm">
                  <CardHeader className="flex flex-row items-center justify-between border-b border-border/50 pb-3">
                    <div>
                      <CardTitle className="text-base font-semibold normal-case tracking-tight">
                        Session & Network Activity
                      </CardTitle>
                      <CardDescription className="text-xs">
                        Subscriber edge connection, device binding, and live accounting
                      </CardDescription>
                    </div>

                    {item.usage?.entitlement_status ? (
                      <Badge
                        variant="outline"
                        className={cn(
                          "text-[10px] uppercase",
                          item.usage.entitlement_status === "active" &&
                            "border-emerald-500/40 text-emerald-500",
                          item.usage.entitlement_status === "revoked" &&
                            "border-destructive/40 text-destructive",
                        )}
                      >
                        {item.usage.entitlement_status}
                      </Badge>
                    ) : null}
                  </CardHeader>

                  <CardContent className="space-y-4 pt-4 text-sm">
                    {item.usage?.entitlement_id ? (
                      <>
                        <Row label="Edge Router">
                          <span className="font-semibold text-foreground">
                            {item.usage.router_name || "—"}
                          </span>
                        </Row>

                        <Row label="Device MAC">
                          {item.usage.mac_address ? (
                            <div className="flex items-center justify-end gap-1.5 font-mono text-xs">
                              <span>{item.usage.mac_address.toUpperCase()}</span>
                              <button
                                type="button"
                                className="inline-flex text-muted-foreground transition-colors hover:text-foreground"
                                onClick={() =>
                                  void handleCopy(
                                    "mac",
                                    item.usage!.mac_address!.toUpperCase(),
                                    "MAC address",
                                  )
                                }
                                aria-label="Copy MAC"
                              >
                                {copiedKey === "mac" ? (
                                  <Check className="size-3 text-emerald-500" />
                                ) : (
                                  <Copy className="size-3" />
                                )}
                              </button>
                            </div>
                          ) : (
                            "—"
                          )}
                        </Row>

                        <Row label="Subscriber Phone">
                          {item.usage.phone || "Walk-in Guest (No phone)"}
                        </Row>

                        <Row label="Data Transferred">
                          <div className="space-y-1 text-right">
                            <span className="font-mono text-xs font-semibold">
                              {dataUsed(item.usage.bytes_used)}
                              {item.usage.bytes_limit
                                ? ` / ${formatBytes(item.usage.bytes_limit)}`
                                : " · Unlimited"}
                            </span>
                            {item.usage.bytes_limit ? (
                              <div className="w-48 pt-0.5">
                                <UsageBar
                                  used={item.usage.bytes_used ?? 0}
                                  limit={item.usage.bytes_limit}
                                />
                              </div>
                            ) : null}
                          </div>
                        </Row>

                        <Row label="Open Network Sessions">
                          <span className="font-mono text-xs">
                            {item.usage.open_sessions ?? 0}
                          </span>
                        </Row>

                        <Row label="Usage Last Updated">
                          {item.usage.usage_as_of ? (
                            <TimeDisplay iso={item.usage.usage_as_of} now={checkedAt} />
                          ) : (
                            "No accounting observations"
                          )}
                        </Row>

                        <Row label="Redeemed At">
                          {item.usage.redeemed_at ? (
                            <TimeDisplay
                              iso={item.usage.redeemed_at}
                              now={checkedAt}
                            />
                          ) : (
                            "—"
                          )}
                        </Row>

                        {/* Action Toolbar */}
                        <div className="flex flex-wrap items-center gap-2 pt-2 border-t border-border/40">
                          {item.usage.customer_id ? (
                            <Link
                              href={`/admin/customers/${item.usage.customer_id}`}
                              className={cn(
                                buttonVariants({
                                  variant: "outline",
                                  size: "xs",
                                }),
                                "gap-1",
                              )}
                            >
                              <ExternalLink className="size-3" />
                              <span>Customer Profile</span>
                            </Link>
                          ) : null}

                          <Link
                            href="/admin/entitlements"
                            className={cn(
                              buttonVariants({
                                variant: "outline",
                                size: "xs",
                              }),
                              "gap-1",
                            )}
                          >
                            <Router className="size-3" />
                            <span>Entitlements</span>
                          </Link>

                          {canWrite && item.usage.network_session_id ? (
                            <Button
                              type="button"
                              variant="outline"
                              size="xs"
                              disabled={busy !== null}
                              onClick={() => setConfirmKick(true)}
                              className="gap-1 text-destructive hover:border-destructive/40 hover:bg-destructive/10 hover:text-destructive"
                            >
                              <Unplug className="size-3" />
                              <span>Kick Session</span>
                            </Button>
                          ) : null}
                        </div>
                      </>
                    ) : item.status === "void" ? (
                      <p className="text-xs text-muted-foreground">
                        This voucher was voided before redemption. No network session was initiated.
                      </p>
                    ) : (
                      <p className="text-xs leading-relaxed text-muted-foreground">
                        Not redeemed yet. Anyone holding the printed code can redeem it on the captive portal; router name, device MAC address, subscriber phone, and live data telemetry appear here after the first redemption.
                      </p>
                    )}
                  </CardContent>
                </Card>

                {(item.grants?.length ?? 0) > 0 && (
                  <Card size="sm">
                    <CardHeader className="border-b border-border/50 pb-3">
                      <CardTitle className="text-base font-semibold normal-case tracking-tight">
                        Grants ({item.grants?.length})
                      </CardTitle>
                      <CardDescription className="text-xs">
                        Every redemption remains visible with its own commercial quota and network usage.
                      </CardDescription>
                    </CardHeader>
                    <CardContent className="divide-y divide-border/40 px-4">
                      {item.grants?.map((grant) => (
                        <div key={grant.entitlement_id} className="flex flex-wrap items-center justify-between gap-3 py-3 text-xs">
                          <div>
                            <p className="font-semibold text-foreground">
                              {grant.phone || grant.router_name || grant.entitlement_id?.slice(0, 8)}
                            </p>
                            <p className="mt-0.5 text-muted-foreground">
                              {grant.entitlement_status || "unknown"} · {grant.open_sessions ?? 0} open sessions
                            </p>
                          </div>
                          <div className="text-right">
                            <p className="font-mono font-semibold">
                              {formatBytes(grant.bytes_used ?? 0)}
                              {grant.bytes_limit ? ` / ${formatBytes(grant.bytes_limit)}` : ""}
                            </p>
                            <p className="mt-0.5 text-muted-foreground">
                              {grant.usage_as_of
                                ? `Usage as of ${new Date(grant.usage_as_of).toLocaleString()}`
                                : "Usage timestamp unavailable"}
                            </p>
                          </div>
                        </div>
                      ))}
                    </CardContent>
                  </Card>
                )}

                {/* Voucher Specifications Card */}
                <Card size="sm">
                  <CardHeader className="border-b border-border/50 pb-3">
                    <CardTitle className="text-base font-semibold normal-case tracking-tight">
                      Voucher Credential
                    </CardTitle>
                    <CardDescription className="text-xs">
                      Hashed at rest · Masked hint display · AES-GCM vault
                    </CardDescription>
                  </CardHeader>
                  <CardContent className="space-y-2 pt-3 text-sm">
                    <Row label="Code Hint">
                      <div className="flex items-center justify-end gap-1.5">
                        <span className="font-mono font-bold text-foreground">
                          {item.code_hint}
                        </span>
                        <button
                          type="button"
                          className="inline-flex text-muted-foreground transition-colors hover:text-foreground"
                          onClick={() =>
                            void handleCopy("hint", item.code_hint, "Code hint")
                          }
                          aria-label="Copy code hint"
                        >
                          {copiedKey === "hint" ? (
                            <Check className="size-3 text-emerald-500" />
                          ) : (
                            <Copy className="size-3" />
                          )}
                        </button>
                      </div>
                    </Row>

                    <Row label="Voucher ID">
                      <div className="flex items-center justify-end gap-1.5 font-mono text-xs">
                        <span>{item.id.slice(0, 14)}...</span>
                        <button
                          type="button"
                          className="inline-flex text-muted-foreground transition-colors hover:text-foreground"
                          onClick={() =>
                            void handleCopy("id", item.id, "Voucher ID")
                          }
                          aria-label="Copy voucher ID"
                        >
                          {copiedKey === "id" ? (
                            <Check className="size-3 text-emerald-500" />
                          ) : (
                            <Copy className="size-3" />
                          )}
                        </button>
                      </div>
                    </Row>

                    {item.batch_id ? (
                      <Row label="Batch Reference">
                        <div className="flex items-center justify-end gap-1.5 font-mono text-xs">
                          <span>{item.batch_id.slice(0, 8)}</span>
                          <button
                            type="button"
                            className="inline-flex text-muted-foreground transition-colors hover:text-foreground"
                            onClick={() =>
                              void handleCopy("batch", item.batch_id!, "Batch ID")
                            }
                            aria-label="Copy batch ID"
                          >
                            {copiedKey === "batch" ? (
                              <Check className="size-3 text-emerald-500" />
                            ) : (
                              <Copy className="size-3" />
                            )}
                          </button>
                          <Link
                            href="/admin/vouchers"
                            className="inline-flex text-muted-foreground transition-colors hover:text-primary"
                            title="View batch in inventory"
                          >
                            <ExternalLink className="size-3" />
                          </Link>
                        </div>
                      </Row>
                    ) : null}

                    <Row label="Generation Kind">
                      {item.kind === "special"
                        ? "Operator-chosen vanity code"
                        : "Random batch token"}
                    </Row>

                    {describeFormat(item.format) ? (
                      <Row label="Format">
                        {describeFormat(item.format)}
                      </Row>
                    ) : null}

                    <Row label="Issued At">
                      <TimeDisplay iso={item.created_at} now={checkedAt} />
                    </Row>

                    <Row label="Redeem-by (shelf life)">
                      {(item.redeem_by ?? item.expires_at) ? (
                        <TimeDisplay
                          iso={(item.redeem_by ?? item.expires_at) as string}
                          now={checkedAt}
                          dateOnly
                        />
                      ) : (
                        "No shelf life set"
                      )}
                      <span className="ml-1.5 text-xs text-muted-foreground">
                        Enforced at first redeem
                      </span>
                    </Row>

                    <Row label="Devices that can use this code">
                      {item.redemptions_used} of {item.max_redemptions} used
                      <span className="ml-1.5 text-xs text-muted-foreground">
                        {seatsLeft > 0 ? `(${seatsLeft} left)` : "(fully redeemed)"}
                      </span>
                    </Row>

                    {item.note ? (
                      <Row label="Operator Note">{item.note}</Row>
                    ) : null}
                  </CardContent>
                </Card>
              </div>

              {/* Right Column (5/12 width) */}
              <div className="space-y-6 lg:col-span-5">
                {/* Plan & Tariff Specification */}
                <Card size="sm">
                  <CardHeader className="border-b border-border/50 pb-3">
                    <div className="flex items-center justify-between gap-3">
                      <div>
                        <CardTitle className="text-base font-semibold normal-case tracking-tight">
                          {snap?.name || item.package_name || "Tariff"}
                        </CardTitle>
                        <CardDescription className="text-xs">
                          Immutable tariff captured when code was issued
                        </CardDescription>
                      </div>
                      <span className="font-mono text-base font-bold text-primary">
                        {formatNaira(item.price_kobo)}
                      </span>
                    </div>
                  </CardHeader>

                  <CardContent className="space-y-2 pt-3 text-sm">
                    {snap ? (
                      <>
                        <Row label="Service Type">
                          <span className="font-mono text-xs uppercase">
                            {snap.service_type || "hotspot"}
                          </span>
                        </Row>

                        <Row label="Duration">
                          {snap.duration_sec
                            ? formatDuration(snap.duration_sec)
                            : "Unlimited"}
                        </Row>

                        <Row label="Bandwidth Speed">
                          {snap.rate_limit || "Uncapped"}
                        </Row>

                        <Row label="Data Volume">
                          {snap.data_bytes
                            ? formatBytes(snap.data_bytes)
                            : "Unlimited (No Quota)"}
                        </Row>

                        <Row label="Simultaneous devices">
                          {snap.shared_users === 1
                            ? "1 device online at a time"
                            : `${snap.shared_users ?? 1} online at the same time`}
                        </Row>

                        <Row label="Fair Usage Policy">
                          {snap.fup_rate_limit
                            ? `Steps down to ${snap.fup_rate_limit} after ${formatBytes(snap.fup_threshold_bytes)}`
                            : "No step-down"}
                        </Row>

                        {discounted ? (
                          <Row label="List Price">
                            <span className="text-muted-foreground line-through">
                              {formatNaira(listAt ?? 0)}
                            </span>
                            <span className="ml-1.5 text-xs text-emerald-500 font-semibold">
                              ({discountPct}% off)
                            </span>
                          </Row>
                        ) : null}

                        <p className="pt-2 text-xs leading-relaxed text-muted-foreground">
                          Captured tariff snapshot cannot be modified by editing packages after issue.
                        </p>
                      </>
                    ) : (
                      <p className="text-xs text-muted-foreground">
                        No tariff snapshot was preserved for this voucher code.
                      </p>
                    )}
                  </CardContent>
                </Card>

                {/* Security Note */}
                <div className="rounded-lg border border-border/50 bg-muted/15 p-4 text-xs leading-relaxed text-muted-foreground">
                  <div className="flex items-center gap-1.5 font-semibold text-foreground">
                    <Info className="size-3.5 text-primary" />
                    <span>Cryptographic Protection</span>
                  </div>
                  <p className="mt-1">
                    Plaintext codes are hashed with HMAC-SHA256 at rest and verified by RADIUS AAA. Printing is the only way to read a live code once issued.
                  </p>
                </div>
              </div>
            </div>
          </>
        ) : null}
      </div>

      {/* Confirmation Dialog: Void Voucher */}
      <Dialog open={confirmVoid} onOpenChange={setConfirmVoid}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2 text-base font-semibold normal-case tracking-tight text-destructive">
              <Ban className="size-5" />
              Void Voucher {item?.code_hint}?
            </DialogTitle>
            <DialogDescription className="space-y-2 pt-2 text-xs leading-relaxed text-muted-foreground">
              <p>
                This operation is <span className="font-semibold text-foreground">irreversible</span>.
              </p>
              <p>
                The voucher will stop working immediately at the captive portal and its encrypted copy will be deleted from the vault. Only unused codes can be voided.
              </p>
            </DialogDescription>
          </DialogHeader>
          <DialogFooter className="gap-2 sm:gap-0">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setConfirmVoid(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              size="sm"
              disabled={busy === "void"}
              onClick={() => void voidCode()}
              className="gap-1.5"
            >
              {busy === "void" ? (
                <Loader2 className="size-3.5 animate-spin" />
              ) : (
                <Ban className="size-3.5" />
              )}
              Void Voucher
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Confirmation Dialog: Disconnect Session */}
      <Dialog open={confirmKick} onOpenChange={setConfirmKick}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2 text-base font-semibold normal-case tracking-tight">
              <Unplug className="size-5 text-destructive" />
              Disconnect Subscriber Session?
            </DialogTitle>
            <DialogDescription className="space-y-2 pt-2 text-xs leading-relaxed text-muted-foreground">
              <p>
                Transmits a RADIUS Disconnect-Request (RFC 3576 / 5176) to router <span className="font-mono text-foreground">{item?.usage?.router_name || "NAS"}</span>.
              </p>
              <p>
                The entitlement stays paid and active — the device can reconnect until its plan duration or quota expires.
              </p>
            </DialogDescription>
          </DialogHeader>
          <DialogFooter className="gap-2 sm:gap-0">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setConfirmKick(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              size="sm"
              disabled={busy === "kick"}
              onClick={() => void kickSession()}
              className="gap-1.5"
            >
              {busy === "kick" ? (
                <Loader2 className="size-3.5 animate-spin" />
              ) : (
                <Unplug className="size-3.5" />
              )}
              Disconnect Session
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </AdminShell>
  );
}

/* Helper Components */

function StatusBadge({
  status,
  pastExpiry,
}: {
  status: string;
  pastExpiry?: boolean;
}) {
  if (pastExpiry) {
    return (
      <Badge
        variant="outline"
        className="gap-1.5 border-amber-500/40 text-amber-600 text-[10px] uppercase dark:text-amber-400"
      >
        <span className="size-1.5 rounded-full bg-amber-500" />
        <span>Expired Unused</span>
      </Badge>
    );
  }
  if (status === "void") {
    return (
      <Badge
        variant="outline"
        className="gap-1.5 border-destructive/40 text-destructive text-[10px] uppercase"
      >
        <span className="size-1.5 rounded-full bg-destructive" />
        <span>Void</span>
      </Badge>
    );
  }
  if (status === "redeemed") {
    return (
      <Badge
        variant="outline"
        className="gap-1.5 border-primary/40 text-primary text-[10px] uppercase"
      >
        <span className="size-1.5 rounded-full bg-primary" />
        <span>Redeemed</span>
      </Badge>
    );
  }
  return (
    <Badge
      variant="outline"
      className="gap-1.5 border-emerald-500/40 text-emerald-500 text-[10px] uppercase"
    >
      <span className="size-1.5 animate-pulse rounded-full bg-emerald-500" />
      <span>Unused</span>
    </Badge>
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
    <div className="flex items-center justify-between gap-3 border-b border-border/40 py-2.5 last:border-0">
      <span className="text-muted-foreground">{label}</span>
      <div className="text-right text-foreground">{children}</div>
    </div>
  );
}

function UsageBar({ used, limit }: { used: number; limit: number }) {
  const pct = limit > 0 ? Math.min(100, (used / limit) * 100) : 0;
  return (
    <div
      className="h-1.5 w-full overflow-hidden rounded-full bg-muted"
      role="progressbar"
      aria-valuenow={Math.round(pct)}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-label="Data used against quota"
    >
      <div
        className={cn(
          "h-full transition-all duration-300",
          pct >= 100 ? "bg-destructive" : "bg-primary",
        )}
        style={{ width: `${pct}%` }}
      />
    </div>
  );
}

function TimeDisplay({
  iso,
  now,
  dateOnly,
}: {
  iso: string;
  now: number;
  dateOnly?: boolean;
}) {
  const d = new Date(iso);
  const abs = dateOnly ? d.toLocaleDateString() : d.toLocaleString();
  const rel = relativeFromNow(iso, now);
  return (
    <span className="flex flex-col items-end gap-0.5">
      <span className="font-medium text-foreground">{abs}</span>
      {rel ? <span className="text-[11px] text-muted-foreground">{rel}</span> : null}
    </span>
  );
}

function dataUsed(bytes: number | null | undefined): string {
  const s = formatBytes(bytes);
  return s === "—" ? "0 B" : s;
}

function describeFormat(f?: CodeFormat): string | null {
  if (!f) return null;
  if (f.kind === "special") return "Operator vanity code";
  const parts: string[] = [];
  const charset = CHARSET_LABELS[f.charset ?? ""] ?? f.charset;
  if (charset && f.length) {
    parts.push(`${f.prefix ? `${f.prefix} + ` : ""}${f.length} ${charset}`);
  }
  if (f.group) parts.push("grouped");
  if (f.casing === "lower") parts.push("lowercase");
  return parts.length ? parts.join(" • ") : null;
}

function relativeFromNow(
  iso: string | null | undefined,
  now: number,
): string | null {
  if (!iso || !now) return null;
  const t = new Date(iso).getTime();
  if (Number.isNaN(t)) return null;
  const diff = t - now;
  const abs = Math.abs(diff);
  const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: "auto" });
  const minute = 60_000;
  const hour = 60 * minute;
  const day = 24 * hour;
  const month = 30 * day;
  const year = 365 * day;
  if (abs < minute) return rtf.format(Math.round(diff / 1000), "second");
  if (abs < hour) return rtf.format(Math.round(diff / minute), "minute");
  if (abs < day) return rtf.format(Math.round(diff / hour), "hour");
  if (abs < month) return rtf.format(Math.round(diff / day), "day");
  if (abs < year) return rtf.format(Math.round(diff / month), "month");
  return rtf.format(Math.round(diff / year), "year");
}
