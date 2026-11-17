import type { Metadata } from "next";
import type { ReactNode } from "react";

// The one-time token is in the URL until the page strips it: do not leak it
// through Referer, and keep the page out of search results.
export const metadata: Metadata = {
  title: "Confirm your email · Syntropy",
  referrer: "no-referrer",
  robots: { index: false, follow: false },
};

export default function VerifyLayout({ children }: { children: ReactNode }) {
  return children;
}
