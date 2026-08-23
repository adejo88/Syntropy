import { cn } from "@/lib/utils";

/** Official brand tokens from the Syntropy identity board. */
export const SYNTHROPY_BRAND = {
  name: "Syntropy",
  tagline: "WiFi Billing System",
  navy: "#0F1D2D",
  teal: "#00B8A9",
  lime: "#8DC63F",
  mist: "#F2F7F5",
  slate: "#64748B",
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
    // Official raster mark — reserved box prevents CLS on CNA / slow captive links.
    // eslint-disable-next-line @next/next/no-img-element
    <img
      src="/brand/syntropy-mark.png"
      alt={decorative ? "" : "Syntropy"}
      width={size}
      height={size}
      decoding="async"
      className={cn("shrink-0 object-contain", className)}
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
            "truncate font-bold tracking-tight",
            compact ? "text-base" : "text-lg",
          )}
          style={{ color: SYNTHROPY_BRAND.navy }}
        >
          {SYNTHROPY_BRAND.name}
        </p>
        {!compact && (
          <p
            className="mt-0.5 truncate text-[10px] font-semibold uppercase tracking-[0.16em]"
            style={{ color: SYNTHROPY_BRAND.slate }}
          >
            {SYNTHROPY_BRAND.tagline}
          </p>
        )}
      </div>
    </div>
  );
}
