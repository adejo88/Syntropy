import type { ComponentProps } from "react";
import Image from "next/image";
import { cn } from "@/lib/utils";

/**
 * Official Syntropy brand tokens extracted from SVG brand master specifications.
 * Primary #0069A8 · Navy #082F49 · White #FFFFFF · Dark #070A0F
 */
export const SYNTROPY_BRAND_ASSETS = {
  colors: {
    primary: "#0069A8",
    navy: "#082F49",
    white: "#FFFFFF",
    dark: "#070A0F",
  },
  icons: {
    colour: "/brand/syntropy-icon-colour.svg",
    dark: "/brand/syntropy-icon-dark.svg",
    white: "/brand/syntropy-icon-white.svg",
    mono: "/brand/syntropy-icon-mono.svg",
  },
  logos: {
    colour: "/brand/syntropy-logo-colour.svg",
    dark: "/brand/syntropy-logo-dark.svg",
    white: "/brand/syntropy-logo-white.svg",
    mono: "/brand/syntropy-logo-mono.svg",
  },
} as const;

export type LogoVariant = "auto" | "colour" | "dark" | "white" | "mono";

export type SyntropyIconProps = Omit<ComponentProps<"img">, "src" | "alt"> & {
  size?: number;
  variant?: LogoVariant;
  alt?: string;
  className?: string;
};

/**
 * Official Syntropy Vector Icon Mark.
 * In "auto" mode, gracefully switches between colour (light) and dark assets.
 */
export function SyntropyIcon({
  size = 32,
  variant = "auto",
  alt = "Syntropy",
  className,
  ...props
}: SyntropyIconProps) {
  if (variant === "auto") {
    return (
      <span
        className={cn("relative inline-flex shrink-0 items-center justify-center", className)}
        style={{ width: size, height: size }}
      >
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={SYNTROPY_BRAND_ASSETS.icons.colour}
          alt={alt}
          width={size}
          height={size}
          className="dark:hidden object-contain size-full"
          {...props}
        />
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={SYNTROPY_BRAND_ASSETS.icons.dark}
          alt={alt}
          width={size}
          height={size}
          className="hidden dark:block object-contain size-full"
          {...props}
        />
      </span>
    );
  }

  const src = SYNTROPY_BRAND_ASSETS.icons[variant];
  return (
    // eslint-disable-next-line @next/next/no-img-element
    <img
      src={src}
      alt={alt}
      width={size}
      height={size}
      className={cn("shrink-0 object-contain", className)}
      {...props}
    />
  );
}

export type SyntropyLogoProps = Omit<ComponentProps<"img">, "src" | "alt"> & {
  height?: number;
  variant?: LogoVariant;
  alt?: string;
  className?: string;
};

/**
 * Official Syntropy Horizontal Logo (Mark + Typography).
 * Aspect ratio is ~1390:465 (~2.99:1).
 */
export function SyntropyLogo({
  height = 36,
  variant = "auto",
  alt = "Syntropy WiFi and Hotspot",
  className,
  ...props
}: SyntropyLogoProps) {
  // 1390 width x 465 height = aspect ratio 2.989
  const calculatedWidth = Math.round(height * 2.989);

  if (variant === "auto") {
    return (
      <span
        className={cn("relative inline-flex shrink-0 items-center", className)}
        style={{ height, width: calculatedWidth }}
      >
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={SYNTROPY_BRAND_ASSETS.logos.colour}
          alt={alt}
          height={height}
          width={calculatedWidth}
          className="dark:hidden h-full w-auto object-contain"
          {...props}
        />
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={SYNTROPY_BRAND_ASSETS.logos.dark}
          alt={alt}
          height={height}
          width={calculatedWidth}
          className="hidden dark:block h-full w-auto object-contain"
          {...props}
        />
      </span>
    );
  }

  const src = SYNTROPY_BRAND_ASSETS.logos[variant];
  return (
    // eslint-disable-next-line @next/next/no-img-element
    <img
      src={src}
      alt={alt}
      height={height}
      width={calculatedWidth}
      className={cn("h-auto w-auto object-contain", className)}
      style={{ maxHeight: height }}
      {...props}
    />
  );
}
