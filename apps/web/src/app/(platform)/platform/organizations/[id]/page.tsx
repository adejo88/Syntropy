"use client";

import { use, useEffect, useState } from "react";
import Link from "next/link";
import { useSearchParams, useRouter } from "next/navigation";
import {
  AlertTriangle,
  ArrowLeft,
  Building2,
  Check,
  Copy,
  CreditCard,
  Download,
  ExternalLink,
  LifeBuoy,
  Radio,
  Shield,
  ShieldAlert,
  ShieldCheck,
  Trash2,
  Users,
} from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformRole, usePlatformSession } from "@/components/platform/use-platform-session";
import {
  OrgMembersPanel,
  OrgUndeletePanel,
  OrgUsagePanel,
} from "@/components/platform/org-lifecycle-panels";
import {
  authFailed,
  clearSupportSession,
  currentSupport,
  endSupport,
  exportOrg,
  formatKobo,
  formatNaira,
  formatWhen,
  getOrg,
  getSubscription,
  isProtectedOrg,
  message,
  openSupport,
  setOrgStatus,
  type OrgRow,
  type OrgSubscription,
  type SupportView,
} from "@/lib/platform-api";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";

type DetailTab = "overview" | "billing" | "members" | "lifecycle";

function sellWord(org: OrgRow, sub: OrgSubscription | null): string {
  if (org.deleted_at || org.purged_at || org.status === "deleted") return "Cannot sell";
  if (org.status === "suspended") return "Cannot sell";
  const subStatus = (sub?.status ?? org.subscription_status ?? "").toLowerCase();
  if (subStatus === "past_due" || subStatus === "suspended" || subStatus === "pending") return "Blocked";
  if (subStatus === "active" || subStatus === "trialing") return "Can sell";
  return "Subscription unknown";
}

export default function PlatformOrgDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = use(params);
  const { token, logout } = usePlatformSession();

  return (
    <PlatformShell
      title="Organization"
      subtitle="Can this company sell, and what is blocking it"
      onLogout={logout}
    >
      <OrgDetailContent
        id={id}
        token={token ?? ""}
        onForbidden={() => logout("Session expired or unauthorized")}
      />
    </PlatformShell>
  );
}

function OrgDetailContent({
  id,
  token,
  onForbidden,
}: {
  id: string;
  token: string;
  onForbidden: () => void;
}) {
  const searchParams = useSearchParams();
  const router = useRouter();
  const initialTab = (searchParams.get("tab") as DetailTab) || "overview";
  const [activeTab, setActiveTab] = useState<DetailTab>(
    ["overview", "billing", "members", "lifecycle"].includes(initialTab)
      ? initialTab
      : "overview",
  );

  const [org, setOrg] = useState<OrgRow | null>(null);
  const [sub, setSub] = useState<OrgSubscription | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [support, setSupport] = useState<SupportView | null>(null);
  const [copiedId, setCopiedId] = useState(false);

  // Dialog states for confirmations
  const [actionModal, setActionModal] = useState<
    "suspend" | "restore" | "delete" | null
  >(null);
  const [confirmExport, setConfirmExport] = useState(false);
  const [confirmName, setConfirmName] = useState("");
  const [confirmDelete, setConfirmDelete] = useState("");

  const protectedOrg = isProtectedOrg(id);
  const { canWrite } = usePlatformRole();

  useEffect(() => {
    let cancel = false;
    if (!token) return;

    Promise.all([
      getOrg(id, token),
      getSubscription(id, token).catch(() => null),
    ])
      .then(([orgData, subData]) => {
        if (!cancel) {
          setOrg(orgData);
          if (subData) setSub(subData);
          setLoading(false);
        }
      })
      .catch((err: unknown) => {
        if (cancel) return;
        setLoading(false);
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load the organization."));
      });

    return () => {
      cancel = true;
      const open = currentSupport();
      if (open?.orgID === id) {
        void endSupport(id, token).catch(() => clearSupportSession());
      }
    };
  }, [id, token, onForbidden]);

  // Handle auto-support query trigger if requested via URL
  useEffect(() => {
    if (searchParams.get("support") === "1" && !support && token && org && !busy) {
      void handleStartSupport();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [org, searchParams]);

  const copyId = () => {
    navigator.clipboard.writeText(id);
    setCopiedId(true);
    setTimeout(() => setCopiedId(false), 2000);
  };

  const handleTabChange = (newTab: DetailTab) => {
    setActiveTab(newTab);
    const params = new URLSearchParams(searchParams.toString());
    params.set("tab", newTab);
    router.replace(`?${params.toString()}`, { scroll: false });
  };

  async function handleDownloadExport() {
    setBusy(true);
    setError(null);
    try {
      await exportOrg(id, token);
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not export the organization."));
    } finally {
      setBusy(false);
    }
  }

  async function handleExecuteAction(action: "suspend" | "restore" | "delete") {
    if (!org) return;
    if (confirmName !== org.name) {
      setError("Type the exact organization name to confirm.");
      return;
    }
    if (action === "delete" && confirmDelete !== "delete") {
      setError('Type "delete" as the second confirmation.');
      return;
    }

    setBusy(true);
    setError(null);
    try {
      await setOrgStatus(
        id,
        action,
        confirmName,
        token,
        action === "delete" ? confirmDelete : undefined,
      );
      const refreshed = await getOrg(id, token);
      setOrg(refreshed);
      setActionModal(null);
      setConfirmName("");
      setConfirmDelete("");
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not update the organization."));
    } finally {
      setBusy(false);
    }
  }

  async function handleStartSupport() {
    setBusy(true);
    setError(null);
    try {
      const data = await openSupport(id, token);
      setSupport(data);
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not open a support session."));
    } finally {
      setBusy(false);
    }
  }

  async function handleStopSupport() {
    setBusy(true);
    setError(null);
    try {
      await endSupport(id, token);
      setSupport(null);
    } catch (err) {
      clearSupportSession();
      setSupport(null);
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not end the support session."));
    } finally {
      setBusy(false);
    }
  }

  async function reloadOrg() {
    const refreshed = await getOrg(id, token);
    setOrg(refreshed);
    const refreshedSub = await getSubscription(id, token).catch(() => null);
    if (refreshedSub) setSub(refreshedSub);
  }

  const subscriptionStatusDetails = (status: string) => {
    switch (status.toLowerCase()) {
      case "active":
        return {
          title: "Operating Normally",
          desc: "Subscription is current. The company can enroll routers, configure sites, and issue vouchers inside their plan quotas.",
          badgeClass: "border-emerald-500/40 text-emerald-500 bg-emerald-500/10",
        };
      case "trialing":
        return {
          title: "Trial Period Active",
          desc: "Trial window is running. The company has access to configure sites, enroll hardware, and test captive vouchers.",
          badgeClass: "border-amber-500/40 text-amber-500 bg-amber-500/10",
        };
      case "past_due":
        return {
          title: "Past Due (Grace Period)",
          desc: "Payment renewal failed. Tenant is in grace period (7 days). Existing sites remain active, but adding new sites or routers is blocked.",
          badgeClass: "border-amber-500/40 text-amber-500",
        };
      case "suspended":
        return {
          title: "Suspended For Non-Payment",
          desc: "Grace period expired or payment processor subscription cancelled. Tenant owner can only access billing to renew.",
          badgeClass: "border-destructive/40 text-destructive bg-destructive/10",
        };
      case "pending":
        return {
          title: "Pending Activation",
          desc: "Account created but subscription checkout has not completed.",
          badgeClass: "border-muted-foreground/40 text-muted-foreground",
        };
      default:
        return {
          title: status,
          desc: "Subscription record present.",
          badgeClass: "",
        };
    }
  };

  const subDetails = subscriptionStatusDetails(sub?.status ?? org?.subscription_status ?? "unknown");

  return (
    <div className="space-y-6">
      {/* Back Link */}
      <div>
        <Link
          href="/platform/organizations"
          className="inline-flex items-center gap-1.5 text-xs font-semibold tracking-wider uppercase text-muted-foreground hover:text-foreground transition-colors"
        >
          <ArrowLeft className="size-3" />
          <span>Organizations Directory</span>
        </Link>
      </div>

      {/* Main Tenant Header */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between border-b border-border pb-6">
        <div>
          <div className="flex flex-wrap items-center gap-2.5 mb-2">
            <h1 className="text-2xl font-semibold tracking-tight">
              {loading ? (
                <Skeleton className="h-8 w-48 inline-block" />
              ) : (
                org?.name ?? "Organization"
              )}
            </h1>
            {org?.status && (
              <Badge
                variant={org.status === "active" ? "outline" : "destructive"}
                className={
                  org.status === "active"
                    ? "border-emerald-500/40 text-emerald-500 bg-emerald-500/10 uppercase text-xs"
                    : "uppercase text-xs"
                }
              >
                {org.status}
              </Badge>
            )}
            {protectedOrg && (
              <Badge variant="outline" className="border-amber-500/40 text-amber-500 gap-1 text-xs">
                <Shield className="size-3" />
                <span>Protected Record</span>
              </Badge>
            )}
            {org?.deleted_at && !org.purged_at ? (
              <Badge variant="destructive" className="text-xs">
                Soft-Deleted
              </Badge>
            ) : null}
          </div>

          <div className="flex items-center gap-2 text-xs text-muted-foreground font-mono">
            <span>UUID: {id}</span>
            <button
              type="button"
              onClick={copyId}
              className="text-muted-foreground hover:text-foreground p-0.5 transition-colors"
              title="Copy UUID"
            >
              {copiedId ? (
                <Check className="size-3 text-emerald-500" />
              ) : (
                <Copy className="size-3" />
              )}
            </button>
            {org?.owner_email && (
              <>
                <span className="text-border">·</span>
                <span>Owner: {org.owner_email}</span>
              </>
            )}
          </div>
        </div>

        {/* Global Action Toolbar */}
        <div className="flex flex-wrap items-center gap-2.5">
          <Link
            href={`/platform/fleet?org_id=${id}`}
            className={cn(buttonVariants({ variant: "outline", size: "sm" }), "gap-1.5 h-8 text-xs")}
          >
            <Radio className="size-3.5" />
            <span>Fleet Routers</span>
          </Link>

          {!protectedOrg && canWrite && (
            <Button
              variant="outline"
              size="sm"
              onClick={() => setConfirmExport(true)}
              disabled={busy || loading}
              className="gap-1.5 h-8 text-xs"
            >
              <Download className="size-3.5" />
              <span>Export</span>
            </Button>
          )}

          {support ? (
            <Button
              variant="default"
              size="sm"
              onClick={handleStopSupport}
              disabled={busy}
              className="gap-1.5 h-8 text-xs bg-emerald-600 hover:bg-emerald-700 text-white"
            >
              <LifeBuoy className="size-3.5" />
              <span>End Support Session</span>
            </Button>
          ) : (
            <Button
              variant="outline"
              size="sm"
              onClick={handleStartSupport}
              disabled={busy || loading}
              className="gap-1.5 h-8 text-xs"
            >
              <LifeBuoy className="size-3.5 text-primary" />
              <span>Support Session</span>
            </Button>
          )}
        </div>
      </div>

      {protectedOrg && (
        <Alert variant="destructive">
          <ShieldAlert className="size-4" />
          <AlertTitle>Protected Production Organization</AlertTitle>
          <AlertDescription className="text-xs">
            This organization ID is permanently locked against abuse suspension, soft-deletion, and
            export. Changes to status or deletion are rejected by the API with 409
            Conflict (LIVE_ORG_PROTECTED).
          </AlertDescription>
        </Alert>
      )}

      {error ? (
        <Alert variant="destructive">
          <ShieldAlert className="size-4" />
          <AlertTitle>Operation Notice</AlertTitle>
          <AlertDescription className="text-xs">{error}</AlertDescription>
        </Alert>
      ) : null}

      {/* Soft-delete Banner if applicable */}
      {org ? (
        <OrgUndeletePanel
          org={org}
          token={token}
          canWrite={canWrite}
          onForbidden={onForbidden}
          onChanged={() => void reloadOrg()}
        />
      ) : null}

      {!loading && org ? (
        <div className="rounded-lg border border-border p-4">
          <p className="text-sm font-medium">
            {sellWord(org, sub)}
          </p>
          <p className="mt-1 text-sm text-muted-foreground">{subDetails.desc}</p>
          <p className="mt-2 text-sm">
            Plan {org.plan_name || org.plan_code || "none"} · {org.sites_count ?? 0}
            {org.max_sites != null ? `/${org.max_sites}` : ""} sites · {org.routers_count ?? 0}
            {org.max_routers != null ? `/${org.max_routers}` : ""} routers
          </p>
        </div>
      ) : null}

      {/* Command Center Tabs */}
      <div className="flex gap-2 overflow-x-auto border-b border-border">
        {(
          [
            { id: "overview", label: "Status", icon: Building2 },
            { id: "billing", label: "Subscription", icon: CreditCard },
            { id: "members", label: "Members", icon: Users },
            { id: "lifecycle", label: "Suspend or delete", icon: ShieldCheck },
          ] as const
        ).map((tab) => {
          const active = activeTab === tab.id;
          const Icon = tab.icon;
          return (
            <button
              key={tab.id}
              type="button"
              onClick={() => handleTabChange(tab.id)}
              className={`-mb-px flex items-center gap-2 border-b-2 px-3 py-2 text-sm transition-colors ${
                active
                  ? "border-primary text-primary"
                  : "border-transparent text-muted-foreground hover:text-foreground hover:border-border"
              }`}
            >
              <Icon className="size-3.5" />
              <span>{tab.label}</span>
            </button>
          );
        })}
      </div>

      {/* TAB 1: OVERVIEW & FOOTPRINT */}
      {activeTab === "overview" && (
        <div className="space-y-6">
          <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
            <Card>
              <CardHeader>
                <CardTitle className="text-base uppercase tracking-wider font-semibold">
                  Organization Posture
                </CardTitle>
                <CardDescription>
                  Registration and operational baseline
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-4 text-xs">
                <div className="flex items-center justify-between border-b border-border pb-3">
                  <span className="uppercase tracking-wider text-muted-foreground">
                    Current Status
                  </span>
                  <Badge
                    variant={
                      org?.status === "active"
                        ? "outline"
                        : org?.status === "suspended"
                          ? "destructive"
                          : "secondary"
                    }
                    className={
                      org?.status === "active"
                        ? "border-emerald-500/40 text-emerald-500 font-mono text-xs uppercase"
                        : "font-mono text-xs uppercase"
                    }
                  >
                    {org?.status ?? "—"}
                  </Badge>
                </div>

                <div className="flex items-center justify-between border-b border-border pb-3">
                  <span className="uppercase tracking-wider text-muted-foreground">
                    Subscription Tier
                  </span>
                  <div className="flex items-center gap-2">
                    <Badge
                      variant="outline"
                      className="border-primary/40 text-primary font-mono text-xs uppercase"
                    >
                      {org?.plan_name || org?.plan_code || "No Plan"}
                    </Badge>
                    <Badge
                      variant="outline"
                      className={`font-mono text-xs uppercase ${subDetails.badgeClass}`}
                    >
                      {org?.subscription_status ?? "none"}
                    </Badge>
                  </div>
                </div>

                <div className="flex items-center justify-between border-b border-border pb-3">
                  <span className="uppercase tracking-wider text-muted-foreground">
                    Billing Source
                  </span>
                  <span className="font-mono uppercase font-medium">
                    {org?.billing_source === "operator"
                      ? "Operator Comped (Internal)"
                      : org?.billing_source ?? "Direct"}
                  </span>
                </div>

                {(org?.owner_name || org?.owner_email) && (
                  <div className="flex items-center justify-between border-b border-border pb-3">
                    <span className="uppercase tracking-wider text-muted-foreground">
                      Primary Owner
                    </span>
                    <span className="font-mono text-foreground truncate max-w-[220px]">
                      {org.owner_name ? `${org.owner_name} · ` : ""}
                      {org.owner_email}
                    </span>
                  </div>
                )}

                <div className="flex items-center justify-between border-b border-border pb-3">
                  <span className="uppercase tracking-wider text-muted-foreground">
                    Edge Quotas
                  </span>
                  <span className="font-mono font-medium">
                    {org?.sites_count ?? 0}/{org?.max_sites ?? "∞"} sites · {org?.routers_count ?? 0}/{org?.max_routers ?? "∞"} routers
                  </span>
                </div>

                <div className="flex items-center justify-between">
                  <span className="uppercase tracking-wider text-muted-foreground">
                    Created On
                  </span>
                  <span className="font-mono">
                    {formatWhen(org?.created_at)}
                  </span>
                </div>
              </CardContent>
            </Card>

            {/* Support Session Cockpit */}
            <Card>
              <CardHeader>
                <CardTitle className="text-base uppercase tracking-wider font-semibold flex items-center gap-2">
                  <LifeBuoy className="size-4 text-primary" />
                  <span>Ephemeral Support Session</span>
                </CardTitle>
                <CardDescription>
                  Isolated, read-only inspection of tenant venue infrastructure
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-4">
                <p className="text-xs text-muted-foreground leading-relaxed">
                  Open an ephemeral session to inspect this company&apos;s sites,
                  venues, and router operational state. Support sessions never reveal
                  customer passwords and are logged in cryptographic audit chains.
                </p>

                {support ? (
                  <div className="border border-emerald-500/30 bg-emerald-500/5 p-4 space-y-4">
                    <div className="flex items-center justify-between">
                      <div className="flex items-center gap-2">
                        <span className="relative flex size-2">
                          <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                          <span className="relative inline-flex size-2 rounded-full bg-emerald-500" />
                        </span>
                        <span className="text-xs font-semibold uppercase tracking-wider text-emerald-500">
                          Support Session Active
                        </span>
                      </div>
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={handleStopSupport}
                        disabled={busy}
                        className="h-7 text-xs"
                      >
                        End Support
                      </Button>
                    </div>

                    <div className="space-y-3 pt-2 text-xs">
                      <div>
                        <span className="font-semibold text-muted-foreground uppercase text-[10px] tracking-wider block mb-1">
                          Sites ({support.sites.length})
                        </span>
                        {support.sites.length === 0 ? (
                          <p className="text-muted-foreground italic">
                            No sites provisioned yet.
                          </p>
                        ) : (
                          <div className="space-y-1">
                            {support.sites.map((s) => (
                              <div
                                key={s.id}
                                className="flex items-center justify-between py-1 border-b border-border/50 font-mono text-[11px]"
                              >
                                <span className="font-sans font-medium">{s.name}</span>
                                <span className="text-muted-foreground">
                                  {s.id.slice(0, 8)}…
                                </span>
                              </div>
                            ))}
                          </div>
                        )}
                      </div>

                      <div>
                        <span className="font-semibold text-muted-foreground uppercase text-[10px] tracking-wider block mb-1">
                          Enrolled Routers ({support.routers.length})
                        </span>
                        {support.routers.length === 0 ? (
                          <p className="text-muted-foreground italic">
                            No routers enrolled yet.
                          </p>
                        ) : (
                          <div className="space-y-1">
                            {support.routers.map((r) => (
                              <div
                                key={r.id}
                                className="flex items-center justify-between py-1 border-b border-border/50 font-mono text-[11px]"
                              >
                                <span className="font-sans font-medium">{r.name}</span>
                                <Badge
                                  variant="outline"
                                  className={
                                    r.status === "online"
                                      ? "border-emerald-500/40 text-emerald-500 text-[10px]"
                                      : "text-[10px]"
                                  }
                                >
                                  {r.status}
                                </Badge>
                              </div>
                            ))}
                          </div>
                        )}
                      </div>
                    </div>
                  </div>
                ) : (
                  <Button
                    variant="outline"
                    className="w-full gap-2 uppercase tracking-wider text-xs"
                    onClick={handleStartSupport}
                    disabled={busy || loading}
                  >
                    <LifeBuoy className="size-4 text-primary" />
                    <span>Open Read-Only Support View</span>
                  </Button>
                )}
              </CardContent>
            </Card>
          </div>

          {/* Usage and Limits Panel */}
          {org ? (
            <OrgUsagePanel
              org={org}
              token={token}
              canWrite={canWrite && !org.deleted_at && !org.purged_at}
              onForbidden={onForbidden}
              onChanged={() => void reloadOrg()}
            />
          ) : null}
        </div>
      )}

      {/* TAB 2: SUBSCRIPTION & BILLING */}
      {activeTab === "billing" && (
        <div className="space-y-6">
          <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
            <Card>
              <CardHeader>
                <CardTitle className="text-base uppercase tracking-wider font-semibold">
                  Billing Contract & Status
                </CardTitle>
                <CardDescription>
                  Platform subscription fee state and renewal timeline
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-4 text-xs">
                <div className="flex items-center justify-between border-b border-border pb-3">
                  <span className="uppercase tracking-wider text-muted-foreground">
                    Subscription State
                  </span>
                  <Badge
                    variant="outline"
                    className={`font-mono text-xs uppercase ${subDetails.badgeClass}`}
                  >
                    {sub?.status ?? org?.subscription_status ?? "none"}
                  </Badge>
                </div>

                <div className="flex items-center justify-between border-b border-border pb-3">
                  <span className="uppercase tracking-wider text-muted-foreground">
                    Billing Source
                  </span>
                  <span className="font-mono uppercase font-semibold">
                    {sub?.billing_source ?? org?.billing_source ?? "direct"}
                  </span>
                </div>

                <div className="flex items-center justify-between border-b border-border pb-3">
                  <span className="uppercase tracking-wider text-muted-foreground">
                    Plan Amount
                  </span>
                  <span className="font-mono text-sm font-semibold">
                    {sub?.amount_kobo != null
                      ? `${formatNaira(sub.amount_kobo)} (${formatKobo(sub.amount_kobo)})`
                      : org?.amount_kobo != null
                        ? `${formatNaira(org.amount_kobo)}`
                        : "—"}
                  </span>
                </div>

                <div className="flex items-center justify-between border-b border-border pb-3">
                  <span className="uppercase tracking-wider text-muted-foreground">
                    Trial Ends At
                  </span>
                  <span className="font-mono">
                    {formatWhen(sub?.trial_ends_at ?? org?.trial_ends_at)}
                  </span>
                </div>

                <div className="flex items-center justify-between">
                  <span className="uppercase tracking-wider text-muted-foreground">
                    Past Due Grace Deadline
                  </span>
                  <span className="font-mono">
                    {formatWhen(sub?.past_due_until)}
                  </span>
                </div>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle className="text-base uppercase tracking-wider font-semibold flex items-center gap-2">
                  <CreditCard className="size-4 text-primary" />
                  <span>{subDetails.title}</span>
                </CardTitle>
                <CardDescription>
                  Operational impact on tenant network and hardware
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-4 text-xs leading-relaxed text-muted-foreground">
                <p>{subDetails.desc}</p>
                <div className="border border-border bg-muted/30 p-3.5 space-y-2 font-mono text-[11px]">
                  <div className="flex justify-between">
                    <span>Hotspot Vouchers:</span>
                    <span className="text-foreground font-semibold">
                      {sub?.status === "suspended" ? "Blocked" : "Enabled"}
                    </span>
                  </div>
                  <div className="flex justify-between">
                    <span>Hardware Enrollment:</span>
                    <span className="text-foreground font-semibold">
                      {sub?.status === "active" || sub?.status === "trialing" || !sub?.status
                        ? "Quota Governed"
                        : "Locked"}
                    </span>
                  </div>
                  <div className="flex justify-between">
                    <span>Tenant Admin Console:</span>
                    <span className="text-foreground font-semibold">
                      {sub?.status === "suspended" ? "Billing Only" : "Full Access"}
                    </span>
                  </div>
                </div>
              </CardContent>
            </Card>
          </div>

          <Alert>
            <ShieldCheck className="size-4 text-primary" />
            <AlertTitle className="text-xs uppercase tracking-wider">
              Platform Subscription Policy & Revenue Isolation
            </AlertTitle>
            <AlertDescription className="text-xs leading-relaxed mt-1">
              Platform subscriptions are billed via Syntropy&apos;s Paystack merchant
              account directly to the organization owner. They do not mix with guest
              voucher revenues or the tenant&apos;s customer journals.
            </AlertDescription>
          </Alert>
        </div>
      )}

      {/* TAB 3: MEMBERS & ACCESS */}
      {activeTab === "members" && org && (
        <div className="space-y-6">
          <OrgMembersPanel
            org={org}
            token={token}
            canWrite={canWrite && !org.deleted_at && !org.purged_at}
            onForbidden={onForbidden}
            onChanged={() => void reloadOrg()}
          />
        </div>
      )}

      {/* TAB 4: LIFECYCLE & GOVERNANCE */}
      {activeTab === "lifecycle" && (
        <div className="space-y-6">
          {!protectedOrg && canWrite && !org?.deleted_at && !org?.purged_at ? (
            <Card className="border-destructive/40">
              <CardHeader>
                <CardTitle className="text-base uppercase tracking-wider font-semibold text-destructive flex items-center gap-2">
                  <AlertTriangle className="size-4" />
                  <span>Abuse & Lifecycle Actions</span>
                </CardTitle>
                <CardDescription>
                  High-privilege mutations affecting network availability and tenant access
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-4">
                <p className="text-xs text-muted-foreground leading-relaxed">
                  Suspending an organization immediately terminates active member
                  sessions and denies hotspot RADIUS queries for the company&apos;s sites.
                  Deletion initiates a 30-day soft-delete grace window; after that, a worker purge removes tenant records permanently.
                </p>

                <div className="flex flex-wrap items-center gap-3 pt-2">
                  {org?.status === "suspended" ? (
                    <Button
                      variant="outline"
                      onClick={() => setActionModal("restore")}
                      disabled={busy}
                      className="gap-1.5 text-xs uppercase tracking-wider"
                    >
                      <ShieldCheck className="size-3.5 text-emerald-500" />
                      <span>Restore Organization</span>
                    </Button>
                  ) : (
                    <Button
                      variant="outline"
                      onClick={() => setActionModal("suspend")}
                      disabled={busy}
                      className="border-destructive/40 text-destructive hover:bg-destructive/10 gap-1.5 text-xs uppercase tracking-wider"
                    >
                      <ShieldAlert className="size-3.5" />
                      <span>Suspend Organization</span>
                    </Button>
                  )}

                  <Button
                    variant="destructive"
                    onClick={() => setActionModal("delete")}
                    disabled={busy}
                    className="gap-1.5 text-xs uppercase tracking-wider"
                  >
                    <Trash2 className="size-3.5" />
                    <span>Delete Organization</span>
                  </Button>
                </div>
              </CardContent>
            </Card>
          ) : protectedOrg ? (
            <Alert>
              <Shield className="size-4 text-amber-500" />
              <AlertTitle className="text-xs uppercase tracking-wider">
                Protected Organization
              </AlertTitle>
              <AlertDescription className="text-xs">
                This organization is flagged as a protected system tenant. Suspension and deletion controls are disabled.
              </AlertDescription>
            </Alert>
          ) : (
            <p className="text-sm text-muted-foreground">
              Suspend, restore, delete, and export need a superadmin. This sign-in can read the company.
            </p>
          )}
        </div>
      )}

      <Dialog open={confirmExport} onOpenChange={setConfirmExport}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Export this organization?</DialogTitle>
            <DialogDescription>
              The download happens once. This browser does not keep the file after it saves.
              Export does not change the company&apos;s status.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" size="sm" onClick={() => setConfirmExport(false)}>
              Cancel
            </Button>
            <Button
              size="sm"
              disabled={busy}
              onClick={() => {
                setConfirmExport(false);
                void handleDownloadExport();
              }}
            >
              {busy ? "Exporting…" : "Download export"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Action Confirmation Modal */}
      <Dialog
        open={actionModal !== null}
        onOpenChange={(open) => {
          if (!open) {
            setActionModal(null);
            setConfirmName("");
            setConfirmDelete("");
          }
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle className="uppercase font-semibold tracking-wider">
              {actionModal === "suspend" && "Confirm Organization Suspension"}
              {actionModal === "restore" && "Confirm Organization Restoration"}
              {actionModal === "delete" && "Delete organization (30-day restore window)"}
            </DialogTitle>
            <DialogDescription className="text-xs leading-relaxed pt-2">
              {actionModal === "suspend" &&
                `Suspending "${org?.name}" will freeze tenant logins and drop RADIUS hotspot traffic across their venues.`}
              {actionModal === "restore" &&
                `Restoring "${org?.name}" will re-enable tenant operator access and router authorization.`}
              {actionModal === "delete" &&
                `Deleting "${org?.name}" puts it in a 30-day soft-delete window. All active RADIUS authentication will halt immediately.`}
            </DialogDescription>
          </DialogHeader>

          <div className="space-y-4 py-2">
            <div>
              <label className="block text-xs font-semibold uppercase tracking-wider text-muted-foreground mb-1.5">
                Type the company name &quot;{org?.name}&quot; to confirm:
              </label>
              <input
                type="text"
                value={confirmName}
                onChange={(e) => setConfirmName(e.target.value)}
                placeholder={org?.name}
                className="w-full border border-input bg-card px-3 py-2 text-sm placeholder:text-muted-foreground outline-none focus:border-primary"
              />
            </div>

            {actionModal === "delete" && (
              <div>
                <label className="block text-xs font-semibold uppercase tracking-wider text-destructive mb-1.5">
                  Type &quot;delete&quot; to confirm soft-deletion:
                </label>
                <input
                  type="text"
                  value={confirmDelete}
                  onChange={(e) => setConfirmDelete(e.target.value)}
                  placeholder="delete"
                  className="w-full border border-destructive/40 bg-card px-3 py-2 text-sm placeholder:text-muted-foreground outline-none focus:border-destructive"
                />
              </div>
            )}
          </div>

          <DialogFooter>
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                setActionModal(null);
                setConfirmName("");
                setConfirmDelete("");
              }}
            >
              Cancel
            </Button>
            <Button
              variant={actionModal === "delete" ? "destructive" : "default"}
              size="sm"
              disabled={
                busy ||
                confirmName !== org?.name ||
                (actionModal === "delete" && confirmDelete !== "delete")
              }
              onClick={() => {
                if (actionModal) void handleExecuteAction(actionModal);
              }}
            >
              {busy ? "Processing…" : "Confirm Action"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
