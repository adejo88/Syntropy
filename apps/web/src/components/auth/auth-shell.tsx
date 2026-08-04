"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { ThemeToggle } from "@/components/theme-toggle";
import { cn } from "@/lib/utils";

type AuthShellProps = {
  title: string;
  description?: string;
  children: ReactNode;
  footer?: ReactNode;
  className?: string;
};

/** Shared auth surface for admin / agent — full-bleed, no box. */
export function AuthShell({
  title,
  description,
  children,
  footer,
  className,
}: AuthShellProps) {
  return (
    <div className="flex min-h-dvh bg-background text-foreground">
      {/* ── Brand panel (desktop only) ── */}
      <div className="relative hidden w-[42%] flex-col justify-between overflow-hidden bg-gradient-to-br from-primary/15 via-primary/5 to-background lg:flex">
        {/* Decorative grid lines */}
        <div
          className="pointer-events-none absolute inset-0 opacity-[0.03]"
          style={{
            backgroundImage:
              "linear-gradient(to right, currentColor 1px, transparent 1px), linear-gradient(to bottom, currentColor 1px, transparent 1px)",
            backgroundSize: "64px 64px",
          }}
        />

        <div className="relative z-10 p-10">
          <Link
            href="/"
            className="inline-flex items-center gap-2.5 font-semibold tracking-tight text-lg"
          >
            <span
              className="inline-flex size-3 rounded-full bg-primary shadow-[0_0_20px_var(--primary)] animate-pulse"
              aria-hidden
            />
            Syntropy
          </Link>
        </div>

        <div className="relative z-10 px-10 pb-16">
          <p className="text-2xl font-semibold leading-snug tracking-tight text-foreground/90 max-w-xs">
            Order in the network.
          </p>
          <p className="mt-3 text-sm leading-relaxed text-muted-foreground max-w-xs">
            The unified engine for network commerce — edge hardware, RADIUS, and
            payments in one control plane.
          </p>
        </div>

        {/* Ambient glow */}
        <div className="pointer-events-none absolute -bottom-32 -left-32 size-96 rounded-full bg-primary/10 blur-[120px]" />
        <div className="pointer-events-none absolute -top-24 -right-24 size-64 rounded-full bg-primary/8 blur-[100px]" />
      </div>

      {/* ── Form panel ── */}
      <div className="flex flex-1 flex-col">
        {/* Top bar */}
        <header className="flex h-16 items-center justify-between px-6 sm:px-10 lg:px-14">
          <Link
            href="/"
            className="inline-flex items-center gap-2 font-semibold tracking-tight lg:invisible"
          >
            <span
              className="inline-flex size-2.5 rounded-full bg-primary shadow-[0_0_12px_var(--primary)]"
              aria-hidden
            />
            Syntropy
          </Link>
          <ThemeToggle />
        </header>

        {/* Form content — centered vertically */}
        <main
          className={cn(
            "flex flex-1 flex-col items-center justify-center px-6 py-10 sm:px-10 lg:px-14",
            className,
          )}
        >
          <div className="w-full max-w-md">
            {/* Title */}
            <div className="mb-10">
              <h1 className="text-3xl font-semibold tracking-tight sm:text-4xl">
                {title}
              </h1>
              {description ? (
                <p className="mt-2 text-base text-muted-foreground">
                  {description}
                </p>
              ) : null}
            </div>

            {/* Form slot */}
            <div className="space-y-8">
              {children}
            </div>

            {/* Footer / legal */}
            <div className="mt-10">
              {footer ? (
                <div className="text-sm text-muted-foreground">
                  {footer}
                </div>
              ) : (
                <p className="text-sm text-muted-foreground">
                  By signing in you agree to our Terms and Privacy Policy.
                </p>
              )}
            </div>
          </div>
        </main>
      </div>
    </div>
  );
}
