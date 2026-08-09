"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";
import {
  LayoutDashboard,
  LogOut,
  Package,
  Radio,
  Receipt,
  BookOpen,
  Wallet,
  Settings,
  Users,
  Menu,
  UserCheck,
  CreditCard,
  Activity,
  History,
  Database,
  ScrollText,
} from "lucide-react";
import { ThemeToggle } from "@/components/theme-toggle";
import { Button, buttonVariants } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { Separator } from "@/components/ui/separator";
import { cn } from "@/lib/utils";
import { apiBase } from "@/lib/api";
import { OrgSwitcher } from "@/components/admin/org-switcher";
import { useAdminSession } from "@/components/admin/use-admin-session";

const nav = [
  { href: "/admin", label: "Overview", icon: LayoutDashboard, exact: true },
  { href: "/admin/sites", label: "Sites & routers", icon: Radio },
  { href: "/admin/sessions", label: "Live sessions", icon: Activity },
  { href: "/admin/packages", label: "Packages", icon: Package },
  { href: "/admin/vouchers", label: "Vouchers", icon: CreditCard },
  { href: "/admin/entitlements", label: "Subscribers", icon: UserCheck },
  { href: "/admin/radius/radcheck", label: "RADIUS users", icon: Database },
  { href: "/admin/radius/radacct", label: "RADIUS accounting", icon: ScrollText },
  { href: "/admin/pnl", label: "Financial P&L", icon: Receipt },
  { href: "/admin/agents", label: "Agents & POS", icon: Users },
  { href: "/admin/settings", label: "Settings", icon: Settings },
  { href: "/admin/audit", label: "Audit log", icon: History },
  { href: "/agent", label: "Agent desk", icon: Wallet },
];

function AdminNavLinks({
  pathname,
  onNavigate,
}: {
  pathname: string;
  onNavigate?: () => void;
}) {
  return (
    <nav className="flex flex-col gap-1 p-3" aria-label="Admin">
      {nav.map((item) => {
        const active = item.exact
          ? pathname === item.href
          : pathname === item.href || pathname.startsWith(item.href + "/");
        const Icon = item.icon;
        return (
          <Link
            key={item.href}
            href={item.href}
            onClick={onNavigate}
            className={cn(
              "flex h-10 items-center gap-2.5 rounded-none px-3 text-sm transition-colors",
              active
                ? "bg-sidebar-accent font-semibold text-sidebar-primary shadow-xs"
                : "text-muted-foreground hover:bg-sidebar-accent/60 hover:text-foreground",
            )}
          >
            <Icon className="size-4 shrink-0" aria-hidden />
            {item.label}
          </Link>
        );
      })}
      <Separator className="my-2" />
      <a
        href={`${apiBase()}/docs`}
        target="_blank"
        rel="noreferrer"
        className="flex h-10 items-center gap-2.5 rounded-none px-3 text-sm text-muted-foreground transition-colors hover:bg-sidebar-accent/60 hover:text-foreground"
      >
        <BookOpen className="size-4 shrink-0" aria-hidden />
        API docs
      </a>
    </nav>
  );
}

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
  const pathname = usePathname();
  const { token } = useAdminSession();

  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground md:flex-row">
      <aside className="hidden border-r border-sidebar-border bg-sidebar text-sidebar-foreground md:flex md:w-60 md:flex-col">
        <div className="flex h-14 items-center justify-between border-b border-sidebar-border px-4 sm:h-16">
          <Link href="/admin" className="flex items-center gap-2 font-semibold tracking-tight">
            <span
              className="inline-flex size-2.5 rounded-full bg-primary shadow-[0_0_10px_var(--primary)]"
              aria-hidden
            />
            <span className="text-base">Syntropy</span>
          </Link>
          <Badge variant="outline" className="font-mono text-[10px] font-semibold text-primary uppercase rounded-none">
            Pulse
          </Badge>
        </div>
        <AdminNavLinks pathname={pathname} />
      </aside>

      <div className="flex flex-1 flex-col">
        <header className="flex h-14 items-center justify-between gap-3 border-b border-border px-4 sm:h-16 sm:px-6">
          <div className="flex min-w-0 items-center gap-2">
            <Sheet>
              <SheetTrigger
                className={cn(
                  buttonVariants({ variant: "outline", size: "icon-sm" }),
                  "md:hidden rounded-none",
                )}
                aria-label="Open menu"
              >
                <Menu className="size-4" />
              </SheetTrigger>
              <SheetContent side="left" className="w-[min(100%,18rem)] p-0">
                <SheetHeader className="border-b border-border px-4 py-4">
                  <SheetTitle className="normal-case tracking-tight text-left">
                    Syntropy Pulse
                  </SheetTitle>
                </SheetHeader>
                <AdminNavLinks pathname={pathname} />
              </SheetContent>
            </Sheet>
            <div className="flex items-center gap-2.5 min-w-0">
              <div className="inline-flex items-center gap-2 rounded-none bg-primary/10 border border-primary/30 px-3 py-1.5 text-primary shadow-xs">
                <span className="size-2 rounded-full bg-primary animate-pulse shrink-0" />
                <h1 className="truncate text-sm sm:text-base font-bold tracking-wide uppercase text-foreground">
                  {title}
                </h1>
              </div>
              {subtitle ? (
                <span className="hidden md:inline-block text-xs font-medium text-muted-foreground border-l border-border/80 pl-3 truncate">
                  {subtitle}
                </span>
              ) : null}
            </div>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            {token ? <OrgSwitcher token={token} /> : null}
            <ThemeToggle />
            <Button type="button" variant="outline" size="sm" onClick={onLogout}>
              <LogOut className="size-4" aria-hidden />
              <span className="hidden sm:inline">Log out</span>
            </Button>
          </div>
        </header>
        <main className="flex-1 p-4 sm:p-6 lg:p-8 w-full">{children}</main>
      </div>
    </div>
  );
}
