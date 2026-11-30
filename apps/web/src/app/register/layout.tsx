import type { Metadata } from "next";
import type { ReactNode } from "react";

export const metadata: Metadata = {
  title: "Register your company · Syntropy",
  description: "Apply to run your Wi-Fi hotspot business on Syntropy.",
};

export default function RegisterLayout({ children }: { children: ReactNode }) {
  return children;
}
