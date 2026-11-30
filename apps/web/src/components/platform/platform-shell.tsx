"use client";

import { useEffect, useState, type CSSProperties, type ReactNode } from "react";
import Link from "next/link";
import {
  Activity,
  Building2,
  ClipboardList,
  ClipboardSignature,
  HeartPulse,
  KeyRound,
  Layers,
  LogOut,
  Mail,
  Radio,
  ShieldCheck,
  ShieldEllipsis,
  TrendingUp,
  Users,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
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
import { NavMain, type NavItem } from "@/components/admin/nav-main";
import { getRegistrationCounts, reviewBadge } from "@/lib/platform-api";
import { SyntropyIcon } from "@/components/brand/syntropy-logo";
import { usePlatformRole, usePlatformSession } from "@/components/platform/use-platform-session";

const groups: { label: string; items: NavItem[] }[] = [
  {
    label: "Operate",
    items: [
      { href: "/platform", label: "Overview", icon: Activity, exact: true },
      { href: "/platform/registrations", label: "Registrations", icon: ClipboardSignature },
      { href: "/platform/organizations", label: "Organizations", icon: Building2 },
      { href: "/platform/fleet", label: "Fleet", icon: Radio },
      { href: "/platform/users", label: "Users", icon: Users },
      { href: "/platform/audit", label: "Audit log", icon: ClipboardList },
      { href: "/platform/health", label: "Health", icon: HeartPulse },
      { href: "/platform/emails", label: "Emails", icon: Mail },
    ],
  },
  {
    label: "Access",
    items: [
      { href: "/platform/admins", label: "Platform admins", icon: ShieldCheck },
      { href: "/platform/security", label: "Security (MFA)", icon: ShieldEllipsis },
    ],
  },
  {
    label: "Billing",
    items: [
      { href: "/platform/revenue", label: "Revenue & metrics", icon: TrendingUp },
      { href: "/platform/plans", label: "Plans", icon: Layers },
      { href: "/platform/activation-codes", label: "Activation codes", icon: KeyRound },
    ],
  },
];

type PlatformShellProps = {
  title: string;
  subtitle?: string;
  onLogout?: () => void;
  children: ReactNode;
};

/** Applications waiting for review, refreshed every minute while the console is open. */
function useReviewQueue(token: string | null): number | null {
  const [n, setN] = useState<number | null>(null);
  useEffect(() => {
    if (!token) return;
    let cancel = false;
    const load = () =>
      getRegistrationCounts(token)
        .then((c) => !cancel && setN(c.pending_review))
        .catch(() => undefined);
    void load();
    const t = window.setInterval(load, 60_000);
    return () => {
      cancel = true;
      window.clearInterval(t);
    };
  }, [token]);
  return n;
}

/** Platform console chrome. No tenant navigation, no tenant API calls. */
export function PlatformShell({ title, subtitle, onLogout, children }: PlatformShellProps) {
  const { claims, logout, token } = usePlatformSession();
  const queue = useReviewQueue(token);
  const badge = reviewBadge(queue);
  const navGroups = groups.map((g) => ({
    ...g,
    items: g.items.map((item) =>
      item.href === "/platform/registrations"
        ? { ...item, badge, badgeLabel: `${queue} waiting for review` }
        : item,
    ),
  }));
  const { role, email } = usePlatformRole();
  const who = email || claims?.email || "Platform admin";
  const roleLabel = role === "superadmin" ? "Superadmin" : role === "support" ? "Support (read-only)" : "…";

  return (
    <SidebarProvider
      style={
        {
          "--sidebar-width": "calc(var(--spacing) * 64)",
          "--header-height": "calc(var(--spacing) * 12)",
        } as CSSProperties
      }
    >
      <Sidebar collapsible="offcanvas" variant="inset" aria-label="Platform navigation">
        <SidebarHeader>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton size="lg" render={<Link href="/platform" />} className="data-[slot=sidebar-menu-button]:p-1.5!">
                <SyntropyIcon size={20} />
                <span className="text-base font-semibold">Syntropy</span>
                <Badge
                  variant="outline"
                  className="ml-auto rounded-none font-mono text-[10px] font-semibold uppercase text-primary"
                >
                  Platform
                </Badge>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarHeader>
        <SidebarContent>
          <NavMain groups={navGroups} />
        </SidebarContent>
        <SidebarFooter>
          <div className="flex items-center gap-2 px-2 py-1.5">
            <div className="grid min-w-0 flex-1 text-sm leading-tight">
              <span className="truncate font-medium">{who}</span>
              <span className="truncate font-mono text-[10px] uppercase tracking-wider text-muted-foreground">
                {roleLabel}
              </span>
            </div>
            <Button
              variant="ghost"
              size="icon"
              aria-label="Sign out"
              title="Sign out"
              onClick={() => (onLogout ? onLogout() : logout("Signed out"))}
            >
              <LogOut className="size-4" aria-hidden />
            </Button>
          </div>
        </SidebarFooter>
      </Sidebar>
      <SidebarInset>
        <header className="flex h-(--header-height) shrink-0 items-center gap-2 border-b px-4 lg:px-6">
          <SidebarTrigger className="-ml-1" aria-label="Toggle navigation" />
          <div className="min-w-0">
            <h1 className="truncate text-base font-medium">{title}</h1>
            {subtitle && <p className="truncate text-xs text-muted-foreground">{subtitle}</p>}
          </div>
        </header>
        <main className="flex flex-1 flex-col gap-4 px-4 py-4 md:gap-6 md:px-6 md:py-6">{children}</main>
      </SidebarInset>
    </SidebarProvider>
  );
}
