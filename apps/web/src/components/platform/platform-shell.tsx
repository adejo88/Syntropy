"use client";

import type { CSSProperties, ReactNode } from "react";
import Link from "next/link";
import {
  Building2,
  HeartPulse,
  KeyRound,
  Layers,
  LayoutDashboard,
  Lock,
  LogOut,
  Mail,
  Radio,
  ShieldAlert,
  ShieldCheck,
  TrendingUp,
  Users,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarTrigger,
} from "@/components/ui/sidebar";
import { NavMain } from "@/components/admin/nav-main";
import { SyntropyIcon } from "@/components/brand/syntropy-logo";
import { usePlatformRole, usePlatformSession } from "@/components/platform/use-platform-session";

const groups = [
  {
    label: "Now",
    items: [{ href: "/platform", label: "Overview", icon: LayoutDashboard, exact: true }],
  },
  {
    label: "Tenants",
    items: [
      { href: "/platform/organizations", label: "Organizations", icon: Building2 },
      { href: "/platform/fleet", label: "Fleet", icon: Radio },
      { href: "/platform/users", label: "Users", icon: Users },
    ],
  },
  {
    label: "Commercial",
    items: [
      { href: "/platform/plans", label: "Plans", icon: Layers },
      { href: "/platform/activation-codes", label: "Activation codes", icon: KeyRound },
      { href: "/platform/revenue", label: "Revenue", icon: TrendingUp },
    ],
  },
  {
    label: "Record",
    items: [
      { href: "/platform/health", label: "Health", icon: HeartPulse },
      { href: "/platform/audit", label: "Audit", icon: ShieldAlert },
      { href: "/platform/emails", label: "Email", icon: Mail },
    ],
  },
  {
    label: "Access",
    items: [
      { href: "/platform/admins", label: "Admins", icon: ShieldCheck },
      { href: "/platform/security", label: "Security", icon: Lock },
    ],
  },
];

type PlatformShellProps = {
  title: string;
  subtitle?: string;
  onLogout?: () => void;
  actions?: ReactNode;
  children: ReactNode;
};

/** Platform console chrome. High-density, professional multi-tenant platform workspace. */
export function PlatformShell({ title, subtitle, onLogout, actions, children }: PlatformShellProps) {
  const { claims, logout } = usePlatformSession();
  const { role, email } = usePlatformRole();
  const who = email || claims?.email || "Platform admin";
  const initials = who
    .split("@")[0]
    .split(/[._-]/)
    .slice(0, 2)
    .map((s) => s[0]?.toUpperCase() ?? "")
    .join("") || "PA";
  const roleLabel = role === "superadmin" ? "Superadmin" : role === "support" ? "Support (Read-only)" : "Platform Admin";

  return (
    <SidebarProvider
      style={
        {
          "--sidebar-width": "calc(var(--spacing) * 64)",
          "--header-height": "calc(var(--spacing) * 14)",
        } as CSSProperties
      }
    >
      <Sidebar collapsible="offcanvas" variant="inset" aria-label="Platform navigation">
        <SidebarHeader className="border-b border-sidebar-border px-3 py-3">
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton size="lg" render={<Link href="/platform" />} className="data-[slot=sidebar-menu-button]:p-1.5!">
                <div className="flex size-8 items-center justify-center rounded-lg bg-primary/10 text-primary">
                  <SyntropyIcon size={20} />
                </div>
                <div className="flex flex-col gap-0.5 leading-none">
                  <span className="font-semibold tracking-tight text-sidebar-foreground">Syntropy</span>
                  <span className="text-xs text-muted-foreground">Platform console</span>
                </div>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarHeader>

        <SidebarContent className="px-2 py-3">
          <NavMain groups={groups} />
        </SidebarContent>

        <SidebarFooter className="border-t border-sidebar-border p-2">
          <div className="flex items-center gap-2.5 rounded-lg bg-sidebar-accent/40 p-2">
            <div className="flex size-8 shrink-0 items-center justify-center rounded-full bg-primary/15 font-mono text-xs font-semibold text-primary">
              {initials}
            </div>
            <div className="grid min-w-0 flex-1 text-xs leading-tight">
              <span className="truncate font-medium text-sidebar-foreground" title={who}>
                {who}
              </span>
              <span className="truncate text-[10px] text-muted-foreground">
                {roleLabel}
              </span>
            </div>
            <Button
              variant="ghost"
              size="icon"
              className="size-7 text-muted-foreground hover:bg-destructive/10 hover:text-destructive"
              aria-label="Sign out"
              title="Sign out of Platform Console"
              onClick={() => (onLogout ? onLogout() : logout("Signed out"))}
            >
              <LogOut className="size-3.5" aria-hidden />
            </Button>
          </div>
        </SidebarFooter>
      </Sidebar>

      <SidebarInset>
        <header className="sticky top-0 z-10 flex h-(--header-height) shrink-0 items-center justify-between gap-4 border-b bg-background/95 px-4 backdrop-blur supports-[backdrop-filter]:bg-background/60 lg:px-6">
          <div className="flex min-w-0 items-center gap-3">
            <SidebarTrigger className="-ml-1" aria-label="Toggle navigation" />
            <div className="h-4 w-px bg-border" />
            <div className="min-w-0">
              <h1 className="truncate text-base font-semibold tracking-tight">{title}</h1>
              {subtitle && <p className="truncate text-xs text-muted-foreground">{subtitle}</p>}
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-2.5">{actions}</div>
        </header>

        <main className="flex flex-1 flex-col gap-5 px-4 py-5 md:px-6 md:py-6">{children}</main>
      </SidebarInset>
    </SidebarProvider>
  );
}
