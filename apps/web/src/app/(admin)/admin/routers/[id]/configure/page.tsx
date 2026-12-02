"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { ArrowLeft } from "lucide-react";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { Stage2Wizard } from "@/components/admin/onboarding/stage2-wizard";
import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";

export default function RouterConfigurePage() {
  const { id } = useParams<{ id: string }>();
  const { token, logout } = useAdminSession();

  return (
    <AdminShell
      title="Configure router"
      subtitle="Choose interfaces and the hotspot, preview the change, and apply it over the management tunnel."
      onLogout={logout}
    >
      <div className="space-y-4">
        <Link
          href={`/admin/routers/${id}`}
          className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
        >
          <ArrowLeft className="size-4" />
          Router settings
        </Link>
        <Stage2Wizard token={token} routerId={id} />
      </div>
    </AdminShell>
  );
}
