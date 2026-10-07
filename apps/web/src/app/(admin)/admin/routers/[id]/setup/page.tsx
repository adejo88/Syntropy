"use client";

import { useParams, useRouter } from "next/navigation";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { RouterSetupDialog } from "@/components/admin/router-setup-dialog";

// Deep link for resume setup. The task itself is a modal so closing returns
// to the fleet. In-app entry points open the same dialog without this route.

export default function RouterSetupPage() {
  const { id } = useParams<{ id: string }>();
  const nav = useRouter();
  const { token, logout } = useAdminSession();

  return (
    <AdminShell
      title="Router setup"
      subtitle="Install the kit, then finish services and ports."
      onLogout={logout}
    >
      <RouterSetupDialog
        token={token}
        routerId={id}
        open
        onOpenChange={(next) => {
          if (!next) nav.push("/admin/sites");
        }}
      />
    </AdminShell>
  );
}
