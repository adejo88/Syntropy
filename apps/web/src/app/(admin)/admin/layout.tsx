"use client";

import type { ReactNode } from "react";
import { AdminLogin } from "@/components/admin/admin-login";
import { useAdminSession } from "@/components/admin/use-admin-session";

/**
 * Gates all /admin/* routes behind a single login surface.
 * Child pages still call useAdminSession() for token/logout.
 */
export default function AdminLayout({ children }: { children: ReactNode }) {
  const { login, isAuthed } = useAdminSession();

  if (!isAuthed) {
    return <AdminLogin onSuccess={login} />;
  }

  return children;
}
