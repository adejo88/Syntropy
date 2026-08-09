"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";

/** Bookmark redirect — branding lives under Settings → Portal. */
export default function BrandingRedirectPage() {
  const router = useRouter();
  useEffect(() => {
    router.replace("/admin/settings?tab=portal");
  }, [router]);
  return null;
}
