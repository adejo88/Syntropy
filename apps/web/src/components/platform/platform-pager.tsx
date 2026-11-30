"use client";

import { ChevronLeft, ChevronRight } from "lucide-react";
import { Button } from "@/components/ui/button";

type PlatformPagerProps = {
  total: number;
  limit: number;
  offset: number;
  onOffset: (offset: number) => void;
  disabled?: boolean;
};

/** Server-side page controls. Offset is URL-synced by the caller. */
export function PlatformPager({ total, limit, offset, onOffset, disabled }: PlatformPagerProps) {
  if (total <= limit && offset === 0) return null;
  const from = total === 0 ? 0 : offset + 1;
  const to = Math.min(offset + limit, total);
  const prev = Math.max(0, offset - limit);
  const next = offset + limit;
  return (
    <nav
      className="flex flex-wrap items-center justify-between gap-3 pt-2 text-sm text-muted-foreground"
      aria-label="Pagination"
    >
      <p aria-live="polite">
        {total === 0 ? "No results" : `Showing ${from}–${to} of ${total}`}
      </p>
      <div className="flex items-center gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={disabled || offset <= 0}
          onClick={() => onOffset(prev)}
          aria-label="Previous page"
        >
          <ChevronLeft className="size-4" aria-hidden />
          Previous
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={disabled || next >= total}
          onClick={() => onOffset(next)}
          aria-label="Next page"
        >
          Next
          <ChevronRight className="size-4" aria-hidden />
        </Button>
      </div>
    </nav>
  );
}
