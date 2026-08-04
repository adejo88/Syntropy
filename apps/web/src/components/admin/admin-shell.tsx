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
  Menu,
} from "lucide-react";
import { ThemeToggle } from "@/components/theme-toggle";
import { Button, buttonVariants } from "@/components/ui/button";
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

const nav = [
  { href: "/admin", label: "Overview", icon: LayoutDashboard, exact: true },
  { href: "/admin/pnl", label: "P&L", icon: Receipt },
  { href: "/admin/sites", label: "Sites & routers", icon: Radio },
  { href: "/admin/packages", label: "Packages", icon: Package },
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
              "flex h-10 items-center gap-2 px-3 text-sm transition-colors",
              active
                ? "bg-sidebar-accent font-semibold text-sidebar-primary"
                : "text-muted-foreground hover:bg-sidebar-accent hover:text-foreground",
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
        className="flex h-10 items-center gap-2 px-3 text-sm text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-foreground"
      >
        <BookOpen className="size-4" aria-hidden />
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

  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground md:flex-row">
      <aside className="hidden border-r border-sidebar-border bg-sidebar text-sidebar-foreground md:flex md:w-56 md:flex-col">
        <div className="flex h-14 items-center gap-2 border-b border-sidebar-border px-4 sm:h-16">
          <span
            className="inline-flex size-2.5 rounded-full bg-sidebar-primary shadow-[0_0_10px_var(--sidebar-primary)]"
            aria-hidden
          />
          <span className="font-semibold tracking-tight">Syntropy</span>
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
                  "md:hidden",
                )}
                aria-label="Open menu"
              >
                <Menu className="size-4" />
              </SheetTrigger>
              <SheetContent side="left" className="w-[min(100%,18rem)] p-0">
                <SheetHeader className="border-b border-border px-4 py-4">
                  <SheetTitle className="normal-case tracking-tight">
                    Pulse
                  </SheetTitle>
                </SheetHeader>
                <AdminNavLinks pathname={pathname} />
              </SheetContent>
            </Sheet>
            <div className="min-w-0">
              <p className="font-mono text-[10px] font-semibold tracking-widest text-primary uppercase">
                Pulse
              </p>
              <h1 className="truncate text-base font-semibold tracking-tight">
                {title}
              </h1>
              {subtitle ? (
                <p className="truncate text-xs text-muted-foreground">
                  {subtitle}
                </p>
              ) : null}
            </div>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            <ThemeToggle />
            <Button type="button" variant="outline" size="sm" onClick={onLogout}>
              <LogOut className="size-4" aria-hidden />
              <span className="hidden sm:inline">Log out</span>
            </Button>
          </div>
        </header>
        <main className="flex-1 p-4 sm:p-8">{children}</main>
      </div>
    </div>
  );
}
