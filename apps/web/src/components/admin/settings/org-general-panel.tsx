"use client";

import { useState, useEffect } from "react";
import Link from "next/link";
import {
  ArrowRight,
  Bell,
  Building2,
  Check,
  CheckCircle2,
  Copy,
  CreditCard,
  History,
  Loader2,
  MapPin,
  Palette,
  Save,
  ShieldCheck,
  Sparkles,
  Users,
} from "lucide-react";
import { toast } from "sonner";
import { authFetch, type OrgProfile } from "@/lib/api";
import { Button, buttonVariants } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { cn } from "@/lib/utils";
import type { SettingsTabId } from "@/components/admin/settings/settings-nav";

export function OrgGeneralPanel({
  org,
  token,
  paystackConfigured,
  commsConfigured,
  siteCount,
  onGoTab,
  onOrgUpdated,
}: {
  org: OrgProfile | null;
  token: string;
  paystackConfigured: boolean;
  commsConfigured: boolean;
  siteCount: number;
  onGoTab: (tab: SettingsTabId) => void;
  onOrgUpdated?: (org: OrgProfile) => void;
}) {
  const [copied, setCopied] = useState(false);
  const [orgName, setOrgName] = useState(org?.name ?? "");
  const [savingName, setSavingName] = useState(false);

  useEffect(() => {
    if (org?.name) {
      setOrgName(org.name);
    }
  }, [org?.name]);

  const copyId = async () => {
    if (!org?.id) return;
    await navigator.clipboard.writeText(org.id);
    setCopied(true);
    toast.success("Organization ID copied to clipboard");
    setTimeout(() => setCopied(false), 2000);
  };

  const handleSaveName = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!orgName.trim() || orgName.trim() === org?.name) return;

    setSavingName(true);
    try {
      const res = await authFetch("/v1/orgs/me", token, {
        method: "PATCH",
        body: JSON.stringify({ name: orgName.trim() }),
      });
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        toast.error(err?.error?.message || "Failed to update organization name");
        return;
      }
      const updated = (await res.json()) as OrgProfile;
      onOrgUpdated?.(updated);
      toast.success("Workspace name updated");
    } catch {
      toast.error("Network error while updating workspace name");
    } finally {
      setSavingName(false);
    }
  };

  // Calculate readiness score
  const readinessItems = [
    { key: "payments", ok: paystackConfigured, label: "Payment Gateways" },
    { key: "sites", ok: siteCount > 0, label: "Venues Provisioned" },
    { key: "comms", ok: commsConfigured, label: "Customer SMS & Comms" },
  ];
  const completedCount = readinessItems.filter((i) => i.ok).length;
  const totalCount = readinessItems.length;
  const readinessPercentage = Math.round((completedCount / totalCount) * 100);

  return (
    <div className="space-y-6 w-full max-w-5xl">
      {/* Section Header */}
      <div>
        <h3 className="text-lg font-bold tracking-tight flex items-center gap-2">
          <Building2 className="size-5 text-primary" />
          General Profile & Operational Readiness
        </h3>
        <p className="text-sm text-muted-foreground mt-1">
          Workspace identity, tenant credentials, and core service readiness for this organization.
        </p>
      </div>

      {/* Operational Readiness Command Banner */}
      <Card size="sm" className="relative overflow-hidden border-primary/20 bg-gradient-to-br from-card via-card to-primary/5">
        <CardHeader className="pb-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2">
              <span className="flex size-7 items-center justify-center rounded-md bg-primary/10 text-primary">
                <Sparkles className="size-4" />
              </span>
              <div>
                <CardTitle className="text-sm font-bold tracking-tight normal-case">
                  Operational Readiness Center
                </CardTitle>
                <CardDescription className="text-xs mt-0.5">
                  {completedCount === totalCount
                    ? "All core infrastructure capabilities are active and operational."
                    : `${totalCount - completedCount} configuration ${totalCount - completedCount === 1 ? "step" : "steps"} needed to reach 100% production readiness.`}
                </CardDescription>
              </div>
            </div>

            <div className="flex items-center gap-2">
              <span className="font-mono text-xs font-bold text-foreground">
                {readinessPercentage}% Ready
              </span>
              <div className="h-2 w-24 overflow-hidden rounded-full bg-muted/60">
                <div
                  className={cn(
                    "h-full transition-all duration-500",
                    readinessPercentage === 100
                      ? "bg-emerald-500"
                      : readinessPercentage >= 50
                        ? "bg-primary"
                        : "bg-amber-500",
                  )}
                  style={{ width: `${readinessPercentage}%` }}
                />
              </div>
            </div>
          </div>
        </CardHeader>

        <CardContent className="pt-2">
          <div className="grid gap-3 sm:grid-cols-3">
            {/* Payments Readiness */}
            <div
              className={cn(
                "flex flex-col justify-between rounded-lg border p-3.5 transition-colors",
                paystackConfigured
                  ? "border-emerald-500/30 bg-emerald-500/5"
                  : "border-amber-500/30 bg-amber-500/5",
              )}
            >
              <div>
                <div className="flex items-center justify-between">
                  <span className="flex items-center gap-1.5 text-xs font-bold">
                    <CreditCard className={cn("size-3.5", paystackConfigured ? "text-emerald-500" : "text-amber-500")} />
                    Payment Gateways
                  </span>
                  <Badge
                    variant="outline"
                    className={cn(
                      "text-[9px] uppercase font-bold",
                      paystackConfigured
                        ? "border-emerald-500/40 text-emerald-500"
                        : "border-amber-500/40 text-amber-500",
                    )}
                  >
                    {paystackConfigured ? "Connected" : "Action Needed"}
                  </Badge>
                </div>
                <p className="mt-2 text-xs text-muted-foreground">
                  {paystackConfigured
                    ? "Paystack, Monnify or OPay configured for captive portal purchases."
                    : "Connect your payment keys to allow guests to purchase plans online."}
                </p>
              </div>
              <button
                type="button"
                onClick={() => onGoTab("payments")}
                className="mt-3 inline-flex items-center gap-1 text-xs font-semibold text-primary hover:underline"
              >
                {paystackConfigured ? "Manage gateways" : "Connect payment gateway"}
                <ArrowRight className="size-3" />
              </button>
            </div>

            {/* Sites / Fleet Readiness */}
            <div
              className={cn(
                "flex flex-col justify-between rounded-lg border p-3.5 transition-colors",
                siteCount > 0
                  ? "border-emerald-500/30 bg-emerald-500/5"
                  : "border-amber-500/30 bg-amber-500/5",
              )}
            >
              <div>
                <div className="flex items-center justify-between">
                  <span className="flex items-center gap-1.5 text-xs font-bold">
                    <MapPin className={cn("size-3.5", siteCount > 0 ? "text-emerald-500" : "text-amber-500")} />
                    Venue Fleet
                  </span>
                  <Badge
                    variant="outline"
                    className={cn(
                      "text-[9px] uppercase font-bold",
                      siteCount > 0
                        ? "border-emerald-500/40 text-emerald-500"
                        : "border-amber-500/40 text-amber-500",
                    )}
                  >
                    {siteCount > 0 ? `${siteCount} Active` : "None"}
                  </Badge>
                </div>
                <p className="mt-2 text-xs text-muted-foreground">
                  {siteCount > 0
                    ? `${siteCount} venue location${siteCount === 1 ? "" : "s"} provisioned with routers & RADIUS.`
                    : "Create at least one venue site to attach MikroTik routers and portal."}
                </p>
              </div>
              <Link
                href="/admin/sites"
                className="mt-3 inline-flex items-center gap-1 text-xs font-semibold text-primary hover:underline"
              >
                {siteCount > 0 ? "Inspect venues" : "Create first site"}
                <ArrowRight className="size-3" />
              </Link>
            </div>

            {/* Notifications Readiness */}
            <div
              className={cn(
                "flex flex-col justify-between rounded-lg border p-3.5 transition-colors",
                commsConfigured
                  ? "border-emerald-500/30 bg-emerald-500/5"
                  : "border-border bg-card/40",
              )}
            >
              <div>
                <div className="flex items-center justify-between">
                  <span className="flex items-center gap-1.5 text-xs font-bold">
                    <Bell className={cn("size-3.5", commsConfigured ? "text-emerald-500" : "text-muted-foreground")} />
                    Alerts & SMS
                  </span>
                  <Badge
                    variant="outline"
                    className={cn(
                      "text-[9px] uppercase font-bold",
                      commsConfigured
                        ? "border-emerald-500/40 text-emerald-500"
                        : "border-muted text-muted-foreground",
                    )}
                  >
                    {commsConfigured ? "Active" : "Optional"}
                  </Badge>
                </div>
                <p className="mt-2 text-xs text-muted-foreground">
                  {commsConfigured
                    ? "SMS receipts via Termii, WhatsApp API, and Telegram ops alerts ready."
                    : "Configure SMS delivery for customer receipts and Telegram for ops alerts."}
                </p>
              </div>
              <button
                type="button"
                onClick={() => onGoTab("notifications")}
                className="mt-3 inline-flex items-center gap-1 text-xs font-semibold text-primary hover:underline"
              >
                {commsConfigured ? "Manage alerts" : "Setup notifications"}
                <ArrowRight className="size-3" />
              </button>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Workspace Profile & Editable Identity Card */}
      <Card size="sm">
        <CardHeader>
          <CardTitle className="text-base font-bold tracking-tight normal-case">
            Workspace Profile
          </CardTitle>
          <CardDescription>
            Display name and branding identity seen across admin reports and tenant communications.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <form onSubmit={handleSaveName} className="space-y-4">
            <div className="space-y-1.5 max-w-lg">
              <Label htmlFor="org-name-input">Organization Name</Label>
              <div className="flex gap-2">
                <Input
                  id="org-name-input"
                  value={orgName}
                  onChange={(e) => setOrgName(e.target.value)}
                  placeholder="e.g. MetroFiber Hotspots Ltd"
                  className="font-medium"
                />
                <Button
                  type="submit"
                  disabled={savingName || !orgName.trim() || orgName.trim() === org?.name}
                  size="sm"
                >
                  {savingName ? (
                    <Loader2 className="size-4 animate-spin" />
                  ) : (
                    <Save className="size-4" />
                  )}
                  Save
                </Button>
              </div>
              <p className="text-[11px] text-muted-foreground">
                Appears on receipts, team invitations, and executive reports.
              </p>
            </div>
          </form>

          {/* Technical Tenant Specs Matrix */}
          <div className="mt-4 rounded-lg border border-border bg-muted/20 p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border/60 pb-3">
              <div>
                <span className="text-xs font-semibold text-foreground">Workspace Status</span>
                <p className="text-[11px] text-muted-foreground">Tenant state on the Syntropy Core control plane</p>
              </div>
              <Badge
                variant="outline"
                className="border-emerald-500/30 bg-emerald-500/10 font-mono text-[10px] font-bold uppercase text-emerald-500"
              >
                <CheckCircle2 className="size-3 mr-1" />
                {org?.status || "active"}
              </Badge>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border/60 pb-3">
              <div>
                <span className="text-xs font-semibold text-foreground">Tenant ID</span>
                <p className="text-[11px] text-muted-foreground">Unique identifier used for API keys and RADIUS NAS links</p>
              </div>
              <div className="flex items-center gap-2">
                <code className="rounded border border-border bg-background px-2.5 py-1 font-mono text-xs font-semibold text-foreground">
                  {org?.id || "—"}
                </code>
                <Button
                  type="button"
                  variant="outline"
                  size="icon-xs"
                  onClick={copyId}
                  disabled={!org?.id}
                  title="Copy Org ID"
                >
                  {copied ? (
                    <Check className="size-3.5 text-emerald-500" />
                  ) : (
                    <Copy className="size-3.5" />
                  )}
                </Button>
              </div>
            </div>

            {org?.owner_email && (
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border/60 pb-3">
                <div>
                  <span className="text-xs font-semibold text-foreground">Owner Account</span>
                  <p className="text-[11px] text-muted-foreground">Primary billing owner and root supervisor</p>
                </div>
                <span className="font-mono text-xs text-foreground font-medium">
                  {org.owner_email}
                </span>
              </div>
            )}

            <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
              <div>
                <span className="text-xs font-semibold text-foreground">Data Protection & Privacy</span>
                <p className="text-[11px] text-muted-foreground">Compliant with NDPA (Nigeria Data Protection Act 2023)</p>
              </div>
              <Badge variant="outline" className="text-[10px] font-mono text-muted-foreground">
                <ShieldCheck className="size-3 mr-1 text-emerald-500" />
                NDPA Verified
              </Badge>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Quick Governance & Navigation Shortcuts */}
      <div className="grid gap-4 sm:grid-cols-2">
        <Card size="sm" className="hover:border-primary/40 transition-colors">
          <CardHeader className="pb-2">
            <CardTitle className="text-sm font-bold tracking-tight normal-case flex items-center gap-2">
              <History className="size-4 text-primary" />
              Audit Trail & Compliance
            </CardTitle>
            <CardDescription className="text-xs">
              Review immutable activity logs for all router changes, payment fulfillments, and admin logins.
            </CardDescription>
          </CardHeader>
          <CardContent className="pt-2">
            <Link
              href="/admin/audit"
              className={cn(buttonVariants({ variant: "outline", size: "sm" }), "w-full justify-between")}
            >
              <span>View Audit Logs</span>
              <ArrowRight className="size-4" />
            </Link>
          </CardContent>
        </Card>

        <Card size="sm" className="hover:border-primary/40 transition-colors">
          <CardHeader className="pb-2">
            <CardTitle className="text-sm font-bold tracking-tight normal-case flex items-center gap-2">
              <Users className="size-4 text-primary" />
              Team & Operator Privileges
            </CardTitle>
            <CardDescription className="text-xs">
              Manage operators, grant cashier access for voucher generation, and review active sessions.
            </CardDescription>
          </CardHeader>
          <CardContent className="pt-2">
            <button
              type="button"
              onClick={() => onGoTab("team")}
              className={cn(buttonVariants({ variant: "outline", size: "sm" }), "w-full justify-between")}
            >
              <span>Manage Team Members</span>
              <ArrowRight className="size-4" />
            </button>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
