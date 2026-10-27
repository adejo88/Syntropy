import type { ReactNode } from "react";

/**
 * Captive portal layout.
 * Adaptive theme supporting both Light and Dark modes with WCAG AA compliance,
 * responsive to device preference (prefers-color-scheme) and manual toggle.
 */
export default function PortalLayout({ children }: { children: ReactNode }) {
  return (
    <div className="min-h-dvh bg-background text-foreground portal-theme antialiased w-full overflow-x-hidden selection:bg-primary/20 selection:text-primary">
      {children}
    </div>
  );
}


