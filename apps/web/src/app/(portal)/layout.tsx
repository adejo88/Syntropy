import type { ReactNode } from "react";

/** Captive portal is always light — CNA mini-browsers and outdoor glare. */
export default function PortalLayout({ children }: { children: ReactNode }) {
  return (
    <div className="light min-h-dvh" style={{ colorScheme: "light" }}>
      {children}
    </div>
  );
}
