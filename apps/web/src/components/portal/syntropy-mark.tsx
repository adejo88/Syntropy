import { cn } from "@/lib/utils";
import { SyntropyIcon } from "@/components/brand/syntropy-logo";

/** Official brand tokens from the Syntropy brand specifications. */
export const SYNTHROPY_BRAND = {
  name: "Syntropy",
  tagline: "WiFi and Hotspot",
  primary: "#0069A8",
  navy: "#082F49",
  white: "#FFFFFF",
  dark: "#070A0F",
} as const;

type MarkProps = {
  size?: number;
  className?: string;
  /** Decorative when paired with visible "Syntropy" text. */
  decorative?: boolean;
};

export function SyntropyMark({
  size = 40,
  className,
  decorative = true,
}: MarkProps) {
  return (
    <SyntropyIcon
      size={size}
      alt={decorative ? "" : "Syntropy"}
      className={className}
    />
  );
}

export function SyntropyLockup({
  size = 40,
  compact = false,
  className,
}: {
  size?: number;
  compact?: boolean;
  className?: string;
}) {
  return (
    <div className={cn("flex min-w-0 items-center gap-2.5", className)}>
      <SyntropyMark size={size} decorative />
      <div className="min-w-0 leading-tight">
        <p
          className={cn(
            "truncate font-bold tracking-tight text-foreground",
            compact ? "text-base" : "text-lg",
          )}
        >
          {SYNTHROPY_BRAND.name}
        </p>
        {!compact && (
          <p className="mt-0.5 truncate text-[10px] font-semibold uppercase tracking-[0.16em] text-muted-foreground">
            {SYNTHROPY_BRAND.tagline}
          </p>
        )}
      </div>
    </div>
  );
}
