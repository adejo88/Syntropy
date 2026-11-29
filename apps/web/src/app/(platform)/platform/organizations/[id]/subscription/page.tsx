"use client";

import { use, useEffect } from "react";
import { useRouter } from "next/navigation";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import { Skeleton } from "@/components/ui/skeleton";

export default function PlatformOrgSubscriptionPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = use(params);
  const router = useRouter();
  const { logout } = usePlatformSession();

  useEffect(() => {
    // Redirect to unified organization command center billing tab
    router.replace(`/platform/organizations/${id}?tab=billing`);
  }, [id, router]);

  return (
    <PlatformShell
      title="Tenant Subscription"
      subtitle="Opening the organization"
      onLogout={logout}
    >
      <div className="space-y-4 border border-border bg-card p-8">
        <Skeleton className="h-6 w-48" />
        <Skeleton className="h-10 w-full" />
        <Skeleton className="h-32 w-full" />
      </div>
    </PlatformShell>
  );
}
