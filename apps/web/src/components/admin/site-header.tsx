"use client";

import { Separator } from "@/components/ui/separator";
import { SidebarTrigger } from "@/components/ui/sidebar";
import { OrgSwitcher } from "@/components/admin/org-switcher";
import { ThemeToggle } from "@/components/theme-toggle";

export function SiteHeader({
  title,
  subtitle,
  token,
}: {
  title: string;
  subtitle?: string;
  token: string | null;
}) {
  return (
    <header className="flex h-(--header-height) shrink-0 items-center gap-2 border-b bg-card transition-[width,height] ease-linear group-has-data-[collapsible=icon]/sidebar-wrapper:h-(--header-height)">
      <div className="flex w-full items-center gap-1 px-4 lg:gap-2 lg:px-6">
        <SidebarTrigger className="-ml-1" />
        <Separator
          orientation="vertical"
          className="mx-2 h-4 data-vertical:self-auto"
        />
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <h1 className="truncate text-base font-semibold tracking-tight">
            {title}
          </h1>
          {subtitle ? (
            <span className="hidden truncate text-xs text-muted-foreground md:inline">
              {subtitle}
            </span>
          ) : null}
        </div>
        <div className="flex shrink-0 items-center gap-2">
          {token ? <OrgSwitcher token={token} /> : null}
          <ThemeToggle />
        </div>
      </div>
    </header>
  );
}
