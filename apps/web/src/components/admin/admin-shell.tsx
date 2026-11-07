"use client";

import type { CSSProperties, ReactNode } from "react";
import { Suspense } from "react";
import { SidebarInset, SidebarProvider } from "@/components/ui/sidebar";
import { AppSidebar } from "@/components/admin/app-sidebar";
import { BillingBanner } from "@/components/admin/billing-banner";
import { SiteHeader } from "@/components/admin/site-header";
import { useAdminSession } from "@/components/admin/use-admin-session";

type AdminShellProps = {
  title: string;
  subtitle?: string;
  onLogout: () => void;
  children: ReactNode;
};

export function AdminShell({
  title,
  subtitle,
  onLogout,
  children,
}: AdminShellProps) {
  const { token } = useAdminSession();

  return (
    <SidebarProvider
      style={
        {
          "--sidebar-width": "calc(var(--spacing) * 64)",
          "--header-height": "calc(var(--spacing) * 12)",
        } as CSSProperties
      }
    >
      <AppSidebar variant="inset" token={token} onLogout={onLogout} />
      <SidebarInset>
        <SiteHeader title={title} subtitle={subtitle} token={token} />
        <div className="flex flex-1 flex-col">
          <div className="@container/main flex flex-1 flex-col gap-2">
            <div className="flex flex-col gap-4 px-4 py-4 md:gap-6 md:px-6 md:py-6">
              <Suspense fallback={null}>
                <BillingBanner token={token} />
              </Suspense>
              {children}
            </div>
          </div>
        </div>
      </SidebarInset>
    </SidebarProvider>
  );
}
