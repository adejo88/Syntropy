"use client";

import { use, useEffect, useState } from "react";
import Link from "next/link";
import {
  AlertTriangle,
  ArrowLeft,
  Check,
  Copy,
  Download,
  ExternalLink,
  LifeBuoy,
  Shield,
  ShieldAlert,
  ShieldCheck,
  Trash2,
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
  formatWhen,
  getOrg,
  isProtectedOrg,
  message,
  openSupport,
  setOrgStatus,
  type OrgRow,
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

export default function PlatformOrgDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = use(params);
  const { token, logout } = usePlatformSession();

  return (
      <PlatformShell
        title="Organization Details"
        subtitle="Tenant configuration and platform authority controls"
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

  const [org, setOrg] = useState<OrgRow | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [support, setSupport] = useState<SupportView | null>(null);
  const [copiedId, setCopiedId] = useState(false);

  // Dialog states for confirmations
  const [actionModal, setActionModal] = useState<
    "suspend" | "restore" | "delete" | null
  >(null);
  const [confirmName, setConfirmName] = useState("");
  const [confirmDelete, setConfirmDelete] = useState("");

  const protectedOrg = isProtectedOrg(id);
  const { canWrite } = usePlatformRole();

  useEffect(() => {
    let cancel = false;
    if (!token) return;

    getOrg(id, token)
      .then((row) => {
        if (!cancel) {
          setOrg(row);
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

  const copyId = () => {
    navigator.clipboard.writeText(id);
    setCopiedId(true);
    setTimeout(() => setCopiedId(false), 2000);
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
  }

  return (
    <div className="space-y-6">
      <div>
        <Link
          href="/platform/organizations"
          className="inline-flex items-center gap-1.5 text-xs font-semibold tracking-wider uppercase text-muted-foreground hover:text-foreground transition-colors mb-2"
        >
          <ArrowLeft className="size-3" />
          <span>Organizations Directory</span>
        </Link>
      </div>

      <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between border-b border-border pb-6">
        <div>
          <div className="flex flex-wrap items-center gap-2.5 mb-2">
            <h1 className="text-2xl font-semibold tracking-tight uppercase">
              {loading ? (
                <Skeleton className="h-8 w-48 inline-block" />
              ) : (
                org?.name ?? "Organization"
              )}
            </h1>
            {protectedOrg && (
              <Badge variant="outline" className="border-amber-500/40 text-amber-600 gap-1">
                <Shield className="size-3" />
                <span>Protected Record</span>
              </Badge>
            )}
          </div>
          <div className="flex items-center gap-2 text-xs text-muted-foreground font-mono">
            <span>{id}</span>
            <button
              type="button"
              onClick={copyId}
              className="text-muted-foreground hover:text-foreground p-1 transition-colors"
              title="Copy UUID"
            >
              {copiedId ? (
                <Check className="size-3 text-emerald-500" />
              ) : (
                <Copy className="size-3" />
              )}
            </button>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-3">
          <Link
            href={`/platform/organizations/${id}/subscription`}
            className={cn(buttonVariants({ variant: "outline", size: "sm" }), "gap-1.5")}
          >
            <span>View Subscription</span>
            <ExternalLink className="size-3.5" />
          </Link>
          <Link
            href={`/platform/fleet?org_id=${id}`}
            className={cn(buttonVariants({ variant: "outline", size: "sm" }), "gap-1.5")}
          >
            <span>Fleet</span>
          </Link>

          {!protectedOrg && canWrite && (
            <Button
              variant="outline"
              size="sm"
              onClick={handleDownloadExport}
              disabled={busy || loading}
              className="gap-1.5"
            >
              <Download className="size-3.5" />
              <span>Export Record</span>
            </Button>
          )}
        </div>
      </div>

      {protectedOrg && (
        <Alert variant="destructive">
          <ShieldAlert className="size-4" />
          <AlertTitle>Protected Production Organization</AlertTitle>
          <AlertDescription>
            This organization ID is locked against abuse suspension, deletion, and
            export. Changes to status or deletion are rejected by the API with 409
            Conflict (LIVE_ORG_PROTECTED).
          </AlertDescription>
        </Alert>
      )}

      {error ? (
        <Alert variant="destructive">
          <ShieldAlert className="size-4" />
          <AlertTitle>Operation Notice</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}

      {org ? (
        <OrgUndeletePanel
          org={org}
          token={token}
          canWrite={canWrite}
          onForbidden={onForbidden}
          onChanged={() => void reloadOrg()}
        />
      ) : null}

      <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
        <Card>
          <CardHeader>
            <CardTitle className="text-base uppercase tracking-wider font-semibold">
              Organization Status
            </CardTitle>
            <CardDescription>
              Abuse posture and system registration
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="flex items-center justify-between border-b border-border pb-3">
              <span className="text-xs uppercase tracking-wider text-muted-foreground">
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
                    ? "border-emerald-500/40 text-emerald-600 font-mono text-xs uppercase"
                    : "font-mono text-xs uppercase"
                }
              >
                {org?.status ?? "—"}
              </Badge>
            </div>

            <div className="flex items-center justify-between border-b border-border pb-3">
              <span className="text-xs uppercase tracking-wider text-muted-foreground">
                Subscription State
              </span>
              <div className="flex items-center gap-2">
                <Badge
                  variant={
                    org?.subscription_status === "active" ||
                    org?.subscription_status === "trialing"
                      ? "outline"
                      : "secondary"
                  }
                  className={
                    org?.subscription_status === "active" ||
                    org?.subscription_status === "trialing"
                      ? "border-emerald-500/40 text-emerald-600 font-mono text-xs uppercase"
                      : "font-mono text-xs uppercase"
                  }
                >
                  {org?.subscription_status ?? "none"}
                </Badge>
                {org?.plan_name && (
                  <Badge variant="outline" className="text-xs font-mono uppercase">
                    {org.plan_name}
                  </Badge>
                )}
              </div>
            </div>

            <div className="flex items-center justify-between border-b border-border pb-3">
              <span className="text-xs uppercase tracking-wider text-muted-foreground">
                Billing Method
              </span>
              <span className="font-mono text-xs uppercase">
                {org?.billing_source === "operator"
                  ? "Operator Comped"
                  : org?.billing_source ?? "Direct"}
              </span>
            </div>

            {(org?.owner_name || org?.owner_email) && (
              <div className="flex items-center justify-between border-b border-border pb-3">
                <span className="text-xs uppercase tracking-wider text-muted-foreground">
                  Primary Owner
                </span>
                <span className="font-mono text-xs text-foreground truncate max-w-[220px]">
                  {org.owner_name ? `${org.owner_name} · ` : ""}
                  {org.owner_email}
                </span>
              </div>
            )}

            <div className="flex items-center justify-between border-b border-border pb-3">
              <span className="text-xs uppercase tracking-wider text-muted-foreground">
                Edge Footprint / Quota
              </span>
              <span className="font-mono text-xs">
                {org?.sites_count ?? 0}/{org?.max_sites ?? "∞"} sites · {org?.routers_count ?? 0}/{org?.max_routers ?? "∞"} routers
              </span>
            </div>

            <div className="flex items-center justify-between border-b border-border pb-3">
              <span className="text-xs uppercase tracking-wider text-muted-foreground">
                Registered On
              </span>
              <span className="font-mono text-xs">
                {formatWhen(org?.created_at)}
              </span>
            </div>

            <div className="flex items-center justify-between">
              <span className="text-xs uppercase tracking-wider text-muted-foreground">
                Identifier
              </span>
              <span className="font-mono text-xs text-muted-foreground truncate max-w-[200px]">
                {org?.id ?? "—"}
              </span>
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-base uppercase tracking-wider font-semibold flex items-center gap-2">
              <LifeBuoy className="size-4 text-primary" />
              <span>Live Support Session</span>
            </CardTitle>
            <CardDescription>
              Ephemeral read-only inspection of tenant venue infrastructure
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <p className="text-xs text-muted-foreground leading-relaxed">
              Open an isolated, read-only session to inspect this company&apos;s
              sites, venues, and router operational state. Support sessions do not
              alter customer credentials and are logged in platform audit logs.
            </p>

            {support ? (
              <div className="border border-emerald-500/30 bg-emerald-500/5 p-4 space-y-4">
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-2">
                    <span className="relative flex size-2">
                      <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                      <span className="relative inline-flex size-2 rounded-full bg-emerald-500" />
                    </span>
                    <span className="text-xs font-semibold uppercase tracking-wider text-emerald-600">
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
                            className="flex items-center justify-between py-1 border-b border-border/50 font-mono"
                          >
                            <span className="font-sans font-medium">{s.name}</span>
                            <span className="text-muted-foreground text-[10px]">
                              {s.id.slice(0, 8)}…
                            </span>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>

                  <div>
                    <span className="font-semibold text-muted-foreground uppercase text-[10px] tracking-wider block mb-1">
                      Routers ({support.routers.length})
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
                            className="flex items-center justify-between py-1 border-b border-border/50 font-mono"
                          >
                            <span className="font-sans font-medium">{r.name}</span>
                            <Badge
                              variant="outline"
                              className={
                                r.status === "online"
                                  ? "border-emerald-500/40 text-emerald-600 text-[10px]"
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
                <LifeBuoy className="size-4" />
                <span>Open Read-Only Support View</span>
              </Button>
            )}
          </CardContent>
        </Card>
      </div>

      {org ? (
        <>
          <OrgUsagePanel
            org={org}
            token={token}
            canWrite={canWrite && !org.deleted_at && !org.purged_at}
            onForbidden={onForbidden}
            onChanged={() => void reloadOrg()}
          />
          <OrgMembersPanel
            org={org}
            token={token}
            canWrite={canWrite && !org.deleted_at && !org.purged_at}
            onForbidden={onForbidden}
            onChanged={() => void reloadOrg()}
          />
        </>
      ) : null}

      {!protectedOrg && canWrite && !org?.deleted_at && !org?.purged_at && (
        <Card className="border-destructive/40">
          <CardHeader>
            <CardTitle className="text-base uppercase tracking-wider font-semibold text-destructive flex items-center gap-2">
              <AlertTriangle className="size-4" />
              <span>Abuse & Lifecycle Actions</span>
            </CardTitle>
            <CardDescription>
              Destructive mutations affecting network availability and tenant access
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <p className="text-xs text-muted-foreground leading-relaxed">
              Suspending an organization immediately terminates active member
              sessions and denies hotspot RADIUS queries for the company&apos;s sites.
              Deletion marks the organization as deleted. You can restore it for 30 days; after that it is purged.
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
      )}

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
              {actionModal === "delete" && "Delete organization (30-day restore)"}
            </DialogTitle>
            <DialogDescription className="text-xs leading-relaxed pt-2">
              {actionModal === "suspend" &&
                `Suspending "${org?.name}" will freeze tenant logins and drop RADIUS traffic across their venues.`}
              {actionModal === "restore" &&
                `Restoring "${org?.name}" will re-enable tenant operator access and router authorization.`}
              {actionModal === "delete" &&
                `Deleting "${org?.name}" is permanent and cannot be undone. All sites, packages, vouchers, and member profiles will be purged.`}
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
                className="w-full border border-input bg-transparent px-3 py-2 text-sm placeholder:text-muted-foreground outline-none focus:border-primary"
              />
            </div>

            {actionModal === "delete" && (
              <div>
                <label className="block text-xs font-semibold uppercase tracking-wider text-destructive mb-1.5">
                  Type &quot;delete&quot; to confirm permanent destruction:
                </label>
                <input
                  type="text"
                  value={confirmDelete}
                  onChange={(e) => setConfirmDelete(e.target.value)}
                  placeholder="delete"
                  className="w-full border border-destructive/40 bg-transparent px-3 py-2 text-sm placeholder:text-muted-foreground outline-none focus:border-destructive"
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
