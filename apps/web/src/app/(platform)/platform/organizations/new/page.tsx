"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import { PlatformLoading } from "@/components/platform/platform-states";

/**
 * Create organization moved to a modal on the organizations directory.
 * Keep this route so old bookmarks land on the list with the dialog open.
 */
export default function CreateOrganizationRedirectPage() {
  const router = useRouter();
  const { logout } = usePlatformSession();

  useEffect(() => {
    router.replace("/platform/organizations?create=1");
  }, [router]);

  return (
    <PlatformShell title="Create organization" subtitle="Opening…" onLogout={logout}>
      <PlatformLoading label="Opening create dialog…" />
    </PlatformShell>
  );
}
