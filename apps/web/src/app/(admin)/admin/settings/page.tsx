"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { History, Loader2, RefreshCw } from "lucide-react";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import {
  SettingsTabs,
  isSettingsTab,
  type SettingsTabId,
} from "@/components/admin/settings/settings-tabs";
import { OrgGeneralPanel } from "@/components/admin/settings/org-general-panel";
import { PaymentsPanel } from "@/components/admin/settings/payments-panel";
import { GracePolicyPanel } from "@/components/admin/settings/grace-policy-panel";
import { PortalBrandingPanel } from "@/components/admin/settings/portal-branding-panel";
import { CommsPanel } from "@/components/admin/settings/comms-panel";
import { TeamPanel } from "@/components/admin/settings/team-panel";
import {
  authFetch,
  type CommsCredentialsPublic,
  type OrgMember,
  type OrgProfile,
  type PaymentProviderPublic,
} from "@/lib/api";
import { Button, buttonVariants } from "@/components/ui/button";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { cn } from "@/lib/utils";

export default function AdminSettingsPage() {
  const { token, logout } = useAdminSession();
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();

  const tabParam = searchParams.get("tab");
  const activeTab: SettingsTabId = isSettingsTab(tabParam)
    ? tabParam
    : "general";

  const [org, setOrg] = useState<OrgProfile | null>(null);
  const [members, setMembers] = useState<OrgMember[]>([]);
  const [comms, setComms] = useState<CommsCredentialsPublic | null>(null);
  const [providers, setProviders] = useState<PaymentProviderPublic[]>([]);
  const [siteCount, setSiteCount] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const setTab = (id: SettingsTabId) => {
    const q = new URLSearchParams(searchParams.toString());
    q.set("tab", id);
    router.replace(`${pathname}?${q.toString()}`, { scroll: false });
  };

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [oRes, mRes, cRes, pRes, sRes] = await Promise.all([
        authFetch("/v1/orgs/me", token),
        authFetch("/v1/orgs/me/members", token),
        authFetch("/v1/orgs/me/comms", token),
        authFetch("/v1/orgs/me/payment-providers", token),
        authFetch("/v1/sites", token),
      ]);

      if (oRes.ok) setOrg(await oRes.json());
      if (mRes.ok) {
        const m = await mRes.json();
        setMembers(m.items ?? m ?? []);
      }
      if (cRes.ok) setComms(await cRes.json());
      if (pRes.ok) {
        const body = await pRes.json();
        setProviders(body.items ?? []);
      } else if (pRes.status === 404) {
        const legacy = await authFetch("/v1/orgs/me/paystack", token);
        if (legacy.ok) {
          const p = await legacy.json();
          setProviders([
            {
              provider: "paystack",
              enabled: true,
              environment: "test",
              public_config: { public_key: p.public_key },
              webhook_url: p.webhook_url,
              configured: Boolean(p.public_key),
            },
          ]);
        } else {
          setProviders([]);
        }
      }
      if (sRes.ok) {
        const s = await sRes.json();
        const items = s.items ?? s ?? [];
        setSiteCount(Array.isArray(items) ? items.length : 0);
      }
    } catch {
      setError("Could not load organization settings.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const t = window.setTimeout(() => void loadData(), 0);
    return () => window.clearTimeout(t);
  }, [loadData]);

  const paymentsReady = providers.some((p) => p.enabled && p.configured);

  const badges = useMemo(() => {
    return {
      payments: paymentsReady ? ("ok" as const) : ("off" as const),
      notifications:
        comms?.termii_configured ||
        comms?.whatsapp_configured ||
        comms?.telegram_configured
          ? ("ok" as const)
          : ("off" as const),
      portal: siteCount > 0 ? ("ok" as const) : ("warn" as const),
      team: members.length > 0 ? ("ok" as const) : ("off" as const),
    };
  }, [paymentsReady, comms, siteCount, members.length]);

  return (
    <AdminShell
      title="Settings"
      subtitle="Organization configuration"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        {/* Header Title + Action Controls */}
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <div className="flex items-center gap-2">
              <h2 className="text-2xl font-bold tracking-tight">
                {org?.name || "Organization Settings"}
              </h2>
              {org?.status && (
                <span className="rounded-none border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 font-mono text-[10px] font-semibold text-emerald-500 uppercase">
                  {org.status}
                </span>
              )}
            </div>
            <p className="mt-1 text-sm text-muted-foreground">
              Manage payment gateways, portal branding, operator team access, and RADIUS policies.
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Link
              href="/admin/audit"
              className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
            >
              <History className="size-4" />
              Audit Log
            </Link>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => void loadData()}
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

        {/* Quick Health & Integration Summary Bar */}
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4 border border-border bg-card/40 p-3.5">
          <div className="flex items-center justify-between gap-2 border-r border-border/40 pr-3 last:border-0">
            <span className="text-xs text-muted-foreground">Payments</span>
            <span
              className={cn(
                "font-mono text-xs font-semibold px-2 py-0.5 border",
                paymentsReady
                  ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-500"
                  : "border-amber-500/30 bg-amber-500/10 text-amber-500",
              )}
            >
              {paymentsReady ? "Configured" : "Pending Setup"}
            </span>
          </div>

          <div className="flex items-center justify-between gap-2 border-r border-border/40 pr-3 last:border-0">
            <span className="text-xs text-muted-foreground">Sites Fleet</span>
            <span className="font-mono text-xs font-semibold text-foreground">
              {siteCount} Site{siteCount === 1 ? "" : "s"}
            </span>
          </div>

          <div className="flex items-center justify-between gap-2 border-r border-border/40 pr-3 last:border-0">
            <span className="text-xs text-muted-foreground">Alerts</span>
            <span
              className={cn(
                "font-mono text-xs font-semibold px-2 py-0.5 border",
                comms?.termii_configured || comms?.whatsapp_configured || comms?.telegram_configured
                  ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-500"
                  : "border-muted bg-muted/30 text-muted-foreground",
              )}
            >
              {comms?.termii_configured || comms?.whatsapp_configured || comms?.telegram_configured
                ? "Active"
                : "Disabled"}
            </span>
          </div>

          <div className="flex items-center justify-between gap-2">
            <span className="text-xs text-muted-foreground">Team Size</span>
            <span className="font-mono text-xs font-semibold text-foreground">
              {members.length} Member{members.length === 1 ? "" : "s"}
            </span>
          </div>
        </div>

        {error && (
          <Alert variant="destructive">
            <AlertTitle>Error</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        {/* Clean Single Horizontal Tab Navigation Bar (No double sidebar!) */}
        <SettingsTabs
          active={activeTab}
          onChange={setTab}
          badges={badges}
        />

        {/* Full-Width Focused Content Area */}
        <section className="w-full pt-2">
          {activeTab === "general" && (
            <OrgGeneralPanel
              org={org}
              paystackConfigured={paymentsReady}
              commsConfigured={Boolean(
                comms?.termii_configured ||
                  comms?.whatsapp_configured ||
                  comms?.telegram_configured,
              )}
              siteCount={siteCount}
              onGoTab={setTab}
            />
          )}
          {activeTab === "payments" && <PaymentsPanel token={token} />}
          {activeTab === "grace" && (
            <GracePolicyPanel
              token={token}
              org={org}
              onSaved={(o) => setOrg(o)}
            />
          )}
          {activeTab === "portal" && <PortalBrandingPanel token={token} />}
          {activeTab === "notifications" && <CommsPanel token={token} />}
          {activeTab === "team" && (
            <TeamPanel
              token={token}
              members={members}
              loading={loading}
              onChanged={() => void loadData()}
            />
          )}
        </section>
      </div>
    </AdminShell>
  );
}
