import type { Metadata } from "next";
import { Suspense, type ReactNode } from "react";
import { PlatformGate } from "@/components/platform/platform-gate";

// Rendered per request so Next can stamp the CSP nonce from proxy.ts onto
// its scripts, and so nothing from the platform console is ever cached.
export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: { default: "Platform console", template: "%s · Syntropy platform" },
  robots: { index: false, follow: false },
};

export default function PlatformLayout({ children }: { children: ReactNode }) {
  return (
    <PlatformGate>
      <Suspense fallback={null}>{children}</Suspense>
    </PlatformGate>
  );
}
