"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { ChevronRight } from "lucide-react";
import { accountContext } from "@/lib/customer-account";
import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";

export function AccountEntry({
  slug,
  carried = "",
}: {
  slug: string;
  carried?: string;
}) {
  const [visible, setVisible] = useState(false);
  const [signedIn, setSignedIn] = useState(false);
  useEffect(() => {
    let alive = true;
    void accountContext(slug)
      .then((context) => {
        if (alive) {
          setVisible(true);
          setSignedIn(context.authenticated);
        }
      })
      .catch(() => {
        if (alive) setVisible(true);
      });
    return () => {
      alive = false;
    };
  }, [slug]);
  if (!visible) return null;
  return (
    <Link
      href={`/p/${encodeURIComponent(slug)}/account${carried ? `?${carried}` : ""}`}
      className={cn(
        buttonVariants({ variant: "outline", size: "lg" }),
        "relative w-full cursor-pointer justify-center border-border/80 bg-card hover:bg-muted/40 font-mono text-xs uppercase tracking-wider font-semibold rounded-none h-11",
      )}
    >
      <span>{signedIn ? "My Account & Plans" : "Sign In or Register"}</span>
      <ChevronRight
        className="absolute right-4 size-4 text-muted-foreground transition-transform group-hover/button:translate-x-0.5"
        aria-hidden="true"
      />
    </Link>
  );
}
