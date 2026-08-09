"use client";

import Link from "next/link";
import { Menu } from "lucide-react";
import { ThemeToggle } from "@/components/theme-toggle";
import { buttonVariants } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { cn } from "@/lib/utils";
import { apiBase } from "@/lib/api";

const links: { href: string; label: string; external?: boolean }[] = [
  { href: "#features", label: "Platform" },
  { href: "#solutions", label: "Solutions" },
  { href: "#how", label: "How it works" },
  { href: "#suite", label: "Suite" },
  { href: "#models", label: "Models" },
  { href: "/login", label: "Operators" },
  { href: `${apiBase()}/docs`, label: "API", external: true },
];

function NavLink({
  href,
  label,
  external,
  className,
}: {
  href: string;
  label: string;
  external?: boolean;
  className?: string;
}) {
  if (external) {
    return (
      <a href={href} target="_blank" rel="noreferrer" className={className}>
        {label}
      </a>
    );
  }
  return (
    <Link href={href} className={className}>
      {label}
    </Link>
  );
}

export function SiteHeader() {
  return (
    <header className="sticky top-0 z-50 border-b border-border/80 bg-background/80 backdrop-blur-md">
      <div className="flex h-14 w-full items-center justify-between gap-4 px-6 sm:h-16 sm:px-10 lg:px-16 xl:px-24">
        <Link
          href="/"
          className="flex items-center gap-2 font-semibold tracking-tight text-foreground"
        >
          <span
            className="inline-flex size-2.5 rounded-full bg-primary shadow-[0_0_12px_var(--primary)]"
            aria-hidden
          />
          Syntropy
        </Link>

        <nav className="hidden items-center gap-5 lg:flex" aria-label="Primary">
          {links.map((l) => (
            <NavLink
              key={l.href}
              href={l.href}
              label={l.label}
              external={l.external}
              className="text-sm text-muted-foreground transition-colors duration-200 hover:text-foreground"
            />
          ))}
        </nav>

        <div className="hidden items-center gap-2 md:flex">
          <ThemeToggle />
          <Link
            href="/login"
            className={cn(
              buttonVariants({ variant: "ghost", size: "lg" }),
              "cursor-pointer",
            )}
          >
            Sign in
          </Link>
          <Link
            href="/get-started"
            className={cn(buttonVariants({ size: "lg" }), "cursor-pointer")}
          >
            Get started
          </Link>
        </div>

        <div className="flex items-center gap-1 md:hidden">
          <ThemeToggle />
          <Sheet>
            <SheetTrigger
              className={cn(
                buttonVariants({ variant: "outline", size: "icon-lg" }),
                "cursor-pointer",
              )}
              aria-label="Open menu"
            >
              <Menu className="size-5" />
            </SheetTrigger>
            <SheetContent side="right" className="w-[min(100%,20rem)]">
              <SheetHeader>
                <SheetTitle>Syntropy</SheetTitle>
              </SheetHeader>
              <nav className="mt-6 flex flex-col gap-1" aria-label="Mobile">
                {links.map((l) => (
                  <NavLink
                    key={l.href}
                    href={l.href}
                    label={l.label}
                    external={l.external}
                    className="rounded-none px-3 py-3 text-base text-foreground transition-colors hover:bg-muted"
                  />
                ))}
                <Link
                  href="/get-started"
                  className={cn(
                    buttonVariants({ size: "lg" }),
                    "mt-4 min-h-11 cursor-pointer justify-center",
                  )}
                >
                  Get started
                </Link>
              </nav>
            </SheetContent>
          </Sheet>
        </div>
      </div>
    </header>
  );
}
