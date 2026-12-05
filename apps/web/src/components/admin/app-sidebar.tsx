"use client";

import type { ComponentProps } from "react";
import Link from "next/link";
import {
  Activity,
  CreditCard,
  Database,
  History,
  KeyRound,
  LayoutDashboard,
  LifeBuoy,
  Package,
  Radio,
  Receipt,
  ScrollText,
  Settings,
  UserCheck,
  Users,
  Wallet,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import { NavMain } from "@/components/admin/nav-main";
import { NavSecondary } from "@/components/admin/nav-secondary";
import { NavUser } from "@/components/admin/nav-user";
import { SyntropyIcon } from "@/components/brand/syntropy-logo";

const navGroups = [
  {
    label: "Operations",
    items: [
      { href: "/admin", label: "Overview", icon: LayoutDashboard, exact: true },
      { href: "/admin/sites", label: "Sites & routers", icon: Radio },
      { href: "/admin/sessions", label: "Live sessions", icon: Activity },
      { href: "/admin/support", label: "Support cases", icon: LifeBuoy },
    ],
  },
  {
    label: "Commerce",
    items: [
      { href: "/admin/packages", label: "Packages", icon: Package },
      { href: "/admin/vouchers", label: "Vouchers", icon: CreditCard },
      { href: "/admin/customers", label: "Customers", icon: UserCheck },
      { href: "/admin/entitlements", label: "Entitlements", icon: KeyRound },
      { href: "/admin/agents", label: "Agents & POS", icon: Users },
    ],
  },
  {
    label: "RADIUS",
    items: [
      { href: "/admin/radius/radcheck", label: "RADIUS users", icon: Database },
      {
        href: "/admin/radius/radacct",
        label: "RADIUS accounting",
        icon: ScrollText,
      },
    ],
  },
  {
    label: "Finance",
    items: [{ href: "/admin/pnl", label: "Finance & reporting", icon: Receipt }],
  },
];

const navSecondary = [
  { href: "/admin/settings", label: "Settings", icon: Settings },
  { href: "/admin/audit", label: "Audit log", icon: History },
  { href: "/agent", label: "Agent desk", icon: Wallet },
];

export function AppSidebar({
  token,
  onLogout,
  ...props
}: ComponentProps<typeof Sidebar> & {
  token: string | null;
  onLogout: () => void;
}) {
  // Platform administration lives on the admin host, never in tenant nav.
  const groups = navGroups;

  return (
    <Sidebar collapsible="offcanvas" {...props}>
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton
              size="lg"
              render={<Link href="/admin" />}
              className="data-[slot=sidebar-menu-button]:p-1.5!"
            >
              <SyntropyIcon size={20} />
              <span className="text-base font-semibold">Syntropy</span>
              <Badge
                variant="outline"
                className="ml-auto rounded-none font-mono text-[10px] font-semibold uppercase text-primary"
              >
                Pulse
              </Badge>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>
        <NavMain groups={groups} />
        <NavSecondary items={navSecondary} className="mt-auto" />
      </SidebarContent>
      <SidebarFooter>
        <NavUser token={token} onLogout={onLogout} />
      </SidebarFooter>
    </Sidebar>
  );
}
