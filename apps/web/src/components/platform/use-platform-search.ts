"use client";

import { useCallback } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { replaceSearch } from "@/lib/platform-api";

/** URL-synced query updates that reset offset when filters change. */
export function usePlatformSearch() {
  const router = useRouter();
  const pathname = usePathname() ?? "";
  const searchParams = useSearchParams();

  const setParams = useCallback(
    (updates: Record<string, string | number | undefined | null>, opts?: { resetOffset?: boolean }) => {
      const next = replaceSearch(
        new URLSearchParams(searchParams.toString()),
        opts?.resetOffset ? { ...updates, offset: undefined } : updates,
      );
      router.replace(next ? `${pathname}?${next}` : pathname, { scroll: false });
    },
    [pathname, router, searchParams],
  );

  return { searchParams, setParams };
}
