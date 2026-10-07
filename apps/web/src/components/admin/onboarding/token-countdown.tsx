"use client";

import { KeyRound, Timer } from "lucide-react";
import { Button } from "@/components/ui/button";

// B3 Step 2, card ③ (EN-26): single-use enrollment token countdown. Expiry
// is calm — reissue and re-run, never a modal. Amber at ≤5 minutes.

export function TokenCountdown({
  expiresAt,
  now,
  onReissue,
  busy = false,
}: {
  expiresAt: string;
  /** Pre-computed remaining ms (parent owns the 1s tick). */
  now: number;
  onReissue: () => void;
  busy?: boolean;
}) {
  const remaining = Math.max(0, Date.parse(expiresAt) - now);
  const expired = remaining <= 0;
  const amber = !expired && remaining <= 5 * 60 * 1000;
  const mm = Math.floor(remaining / 60000);
  const ss = String(Math.floor((remaining % 60000) / 1000)).padStart(2, "0");

  return (
    <div
      className={`flex items-start gap-3 rounded-none border p-4 ${
        expired
          ? "border-destructive/50 bg-destructive/5"
          : amber
            ? "border-amber-500/50 bg-amber-500/5"
            : "border-primary/40 bg-primary/5"
      }`}
    >
      <KeyRound className={`mt-0.5 size-4 shrink-0 ${expired ? "text-destructive" : "text-primary"}`} />
      <div className="min-w-0 flex-1 text-xs">
        <p className="font-bold uppercase tracking-wider text-foreground">
          Enrollment token · single-use
        </p>
        <p className="mt-0.5 text-muted-foreground">
          Embedded in the seed script above.{" "}
          {expired ? (
            <span className="text-destructive">
              Expired — nothing breaks. Reissue and re-run the command.
            </span>
          ) : (
            <>
              Expires in{" "}
              <span
                className={`font-mono font-semibold ${amber ? "text-amber-600 dark:text-amber-400" : "text-foreground"}`}
                aria-live="off"
              >
                {mm}:{ss}
              </span>
            </>
          )}
        </p>
      </div>
      <Button
        type="button"
        variant="outline"
        size="xs"
        disabled={busy}
        onClick={onReissue}
        className="shrink-0 gap-1.5"
      >
        <Timer className="size-3" />
        Reissue
      </Button>
    </div>
  );
}
