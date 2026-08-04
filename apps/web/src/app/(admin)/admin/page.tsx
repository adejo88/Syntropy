"use client";

import Link from "next/link";
import { CheckCircle2, Package, Radio, Receipt } from "lucide-react";
import { AdminLogin } from "@/components/admin/admin-login";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { buttonVariants } from "@/components/ui/button";
import {
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { cn } from "@/lib/utils";

const cards = [
  {
    href: "/admin/pnl",
    title: "Financial P&L",
    desc: "Revenue, expenses, and net profit in kobo.",
    icon: Receipt,
  },
  {
    href: "/admin/sites",
    title: "Sites & routers",
    desc: "Fleet inventory and enforcement mode (radius / socket).",
    icon: Radio,
  },
  {
    href: "/admin/packages",
    title: "Packages",
    desc: "Hotspot and PPPoE catalog for Gate and agents.",
    icon: Package,
  },
];

export default function AdminHome() {
  const { token, login, logout, isAuthed } = useAdminSession();

  if (!isAuthed) {
    return <AdminLogin onSuccess={login} />;
  }

  return (
    <AdminShell
      title="Operator console"
      subtitle="Overview"
      onLogout={logout}
    >
      <div className="mx-auto max-w-4xl space-y-6">
        <div>
          <h2 className="text-2xl font-semibold tracking-tight">
            Welcome back
          </h2>
          <p className="text-sm text-muted-foreground">
            Manage fleet commerce, packages, and financial reports.
          </p>
        </div>

        <div className="grid gap-4 sm:grid-cols-3">
          {cards.map((c) => (
            <Link key={c.href} href={c.href} className="group block">
              <Card
                size="sm"
                className="h-full transition-colors group-hover:ring-primary/40"
              >
                <CardHeader>
                  <c.icon className="mb-2 size-5 text-primary" aria-hidden />
                  <CardTitle className="normal-case tracking-tight text-base">
                    {c.title}
                  </CardTitle>
                  <CardDescription>{c.desc}</CardDescription>
                </CardHeader>
              </Card>
            </Link>
          ))}
        </div>

        <Card size="sm">
          <CardHeader className="flex flex-row items-center justify-between gap-4">
            <div className="flex items-start gap-3">
              <CheckCircle2
                className="mt-0.5 size-5 text-primary"
                aria-hidden
              />
              <div>
                <CardTitle className="normal-case tracking-tight text-base">
                  Issue WiFi vouchers
                </CardTitle>
                <CardDescription>
                  Open the agent POS desk to print or generate codes.
                </CardDescription>
              </div>
            </div>
            <Link
              href="/agent"
              className={cn(
                buttonVariants({ variant: "default", size: "sm" }),
                "shrink-0",
              )}
            >
              Agent desk
            </Link>
          </CardHeader>
        </Card>

        <p className="font-mono text-xs text-muted-foreground">
          Session token present · {token.slice(0, 12)}…
        </p>
      </div>
    </AdminShell>
  );
}
