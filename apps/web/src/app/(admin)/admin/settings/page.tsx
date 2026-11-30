"use client";

import { useEffect, useRef, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { AdminShell } from "@/components/admin/admin-shell";
import {
  getTokenClaims,
  useAdminSession,
} from "@/components/admin/use-admin-session";
import {
  SettingsNav,
  isSettingsTab,
  type SettingsTabId,
} from "@/components/admin/settings/settings-nav";
import {
  SettingsChangeGuard,
  useSettingsEdit,
} from "@/components/admin/settings/settings-change-guard";
import { OrgGeneralPanel } from "@/components/admin/settings/org-general-panel";
import { BillingPanel } from "@/components/admin/settings/billing-panel";
import { PaymentsPanel } from "@/components/admin/settings/payments-panel";
import { GracePolicyPanel } from "@/components/admin/settings/grace-policy-panel";
import { PortalBrandingPanel } from "@/components/admin/settings/portal-branding-panel";
import { CommsPanel } from "@/components/admin/settings/comms-panel";
import { TeamPanel } from "@/components/admin/settings/team-panel";
import { AccountPanel } from "@/components/admin/settings/account-panel";
import { settingsHref } from "@/lib/settings";
import { PlatformBillingBanner } from "@/components/admin/settings/platform-billing-banner";

function SettingsContent({ token }: { token: string }) {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const tab = params.get("tab");
  const requestedTab = isSettingsTab(tab) ? tab : "general";
  const [active, setActive] = useState<SettingsTabId>(requestedTab);
  const previous = useRef(active);
  const request = useSettingsEdit(false);
  // Keep the current editor mounted while a legacy browser's popstate guard
  // restores history. A URL change alone must never unmount a dirty draft.
  useEffect(() => {
    if (requestedTab === active) return;
    const timer = window.setTimeout(
      () => request(() => setActive(requestedTab)),
      0,
    );
    return () => window.clearTimeout(timer);
  }, [requestedTab, active, request]);
  const role = getTokenClaims(token)?.role;
  const canWrite = role === "owner" || role === "admin";
  const href = (id: SettingsTabId) =>
    settingsHref(pathname, params.toString(), id);
  useEffect(() => {
    if (previous.current !== active)
      document.getElementById("settings-heading")?.focus();
    previous.current = active;
  }, [active]);
  return (
    <div className="settings-workspace @container/settings w-full pb-6">
      <div className="settings-layout grid min-w-0 gap-7">
        <aside className="settings-navigation">
          <SettingsNav
            active={active}
            href={href}
            onChange={(id) =>
              request(() => router.push(href(id), { scroll: false }))
            }
          />
        </aside>
        <div className="settings-content min-w-0 max-w-5xl">
          {role === "owner" && (
            <PlatformBillingBanner token={token} role={role} />
          )}
          {!canWrite && active !== "billing" && active !== "account" && (
            <p className="mb-6 rounded-md border bg-muted/30 p-4 text-sm text-muted-foreground">
              Settings are read-only for your role. An owner or admin can make
              changes.
            </p>
          )}
          {active === "general" && (
            <OrgGeneralPanel token={token} canWrite={canWrite} />
          )}
          {active === "billing" && <BillingPanel token={token} />}
          {active === "team" && <TeamPanel token={token} canWrite={canWrite} />}
          {active === "account" && <AccountPanel token={token} />}
          {active === "payments" && (
            <PaymentsPanel token={token} canWrite={canWrite} />
          )}
          {active === "grace" && (
            <GracePolicyPanel token={token} canWrite={canWrite} />
          )}
          {active === "portal" && (
            <PortalBrandingPanel token={token} canWrite={canWrite} />
          )}
          {active === "notifications" && (
            <CommsPanel token={token} canWrite={canWrite} />
          )}
        </div>
      </div>
    </div>
  );
}

function SettingsShell() {
  const { token, logout } = useAdminSession();
  const request = useSettingsEdit(false);
  return (
    <AdminShell
      title="Settings"
      subtitle="Organization configuration"
      onLogout={() => request(logout)}
    >
      <SettingsContent token={token} />
    </AdminShell>
  );
}

export default function AdminSettingsPage() {
  return (
    <SettingsChangeGuard>
      <SettingsShell />
    </SettingsChangeGuard>
  );
}
