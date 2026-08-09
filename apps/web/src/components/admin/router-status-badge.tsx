"use client";

import { Badge } from "@/components/ui/badge";
import type { RouterStatus } from "@/lib/api";
import { cn } from "@/lib/utils";

export function RouterStatusBadge({
  status,
  className,
}: {
  status?: RouterStatus | null;
  className?: string;
}) {
  if (!status) {
    return (
      <Badge variant="outline" className={cn("text-[10px] uppercase", className)}>
        Unknown
      </Badge>
    );
  }

  if (status.online) {
    return (
      <Badge
        variant="outline"
        className={cn(
          "border-emerald-500/40 text-emerald-500 text-[10px] uppercase",
          className,
        )}
      >
        Online
      </Badge>
    );
  }

  const label =
    status.status && status.status !== "unknown" ? status.status : "Offline";

  return (
    <Badge
      variant="outline"
      className={cn(
        "border-destructive/40 text-destructive text-[10px] uppercase",
        className,
      )}
    >
      {label}
    </Badge>
  );
}

export function formatHandshake(at?: string | null): string {
  if (!at) return "No handshake";
  try {
    const d = new Date(at);
    if (Number.isNaN(d.getTime())) return at;
    return d.toLocaleString();
  } catch {
    return at;
  }
}
