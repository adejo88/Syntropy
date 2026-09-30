"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import {
  SettingsNav,
  isSettingsTab,
  type SettingsTabId,
  type SettingsBadgeStatus,
} from "@/components/admin/settings/settings-nav";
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
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";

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
      setError("Could not load organization settings. Please verify connectivity to Syntropy Core.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const t = window.setTimeout(() => void loadData(), 0);
    return () => window.clearTimeout(t);
  }, [loadData]);

  const paymentsReady = providers.some((p) => p.enabled && p.configured);

  const badges = useMemo<Partial<Record<SettingsTabId, SettingsBadgeStatus>>>(() => {
    return {
      general: "ok",
      payments: paymentsReady ? "ok" : "warn",
      notifications:
        comms?.termii_configured ||
        comms?.whatsapp_configured ||
        comms?.telegram_configured
          ? "ok"
          : "off",
      portal: siteCount > 0 ? "ok" : "warn",
      team: members.length > 0 ? "ok" : "off",
      grace: org?.grace_policy?.enabled ? "ok" : "off",
    };
  }, [paymentsReady, comms, siteCount, members.length, org?.grace_policy?.enabled]);

  return (
    <AdminShell
      title="Settings"
      subtitle="Organization configuration & network policies"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        {error && (
          <Alert variant="destructive">
            <AlertTitle>Connection Notice</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        {/* Responsive Layout: Sidebar Navigation Rail on Desktop, Tab Bar on Mobile */}
        <div className="flex flex-col lg:grid lg:grid-cols-[260px_1fr] lg:gap-8 items-start">
          {/* Navigation Component */}
          <aside className="w-full lg:sticky lg:top-6 mb-6 lg:mb-0">
            <SettingsNav
              active={activeTab}
              onChange={setTab}
              badges={badges}
            />
          </aside>

          {/* Active Panel Content Surface */}
          <main className="w-full min-w-0 flex-1">
            {loading ? (
              <div className="space-y-4">
                <Skeleton className="h-28 w-full" />
                <Skeleton className="h-48 w-full" />
                <Skeleton className="h-48 w-full" />
              </div>
            ) : (
              <>
                {activeTab === "general" && (
                  <OrgGeneralPanel
                    org={org}
                    token={token}
                    paystackConfigured={paymentsReady}
                    commsConfigured={Boolean(
                      comms?.termii_configured ||
                        comms?.whatsapp_configured ||
                        comms?.telegram_configured,
                    )}
                    siteCount={siteCount}
                    onGoTab={setTab}
                    onOrgUpdated={(updated) => setOrg(updated)}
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
              </>
            )}
          </main>
        </div>
      </div>
    </AdminShell>
  );
}
