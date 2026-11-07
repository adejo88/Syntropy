"use client";

import type { ReactNode } from "react";
import Link from "next/link";
import { ShieldAlert } from "lucide-react";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";

export function PlatformGuard({ children }: { children: ReactNode }) {
  const { isAuthed, isPlatformAdmin } = useAdminSession();

  if (!isAuthed || !isPlatformAdmin) {
    return (
      <div className="mx-auto max-w-2xl py-12">
        <Alert variant="destructive">
          <ShieldAlert className="size-4" />
          <AlertTitle>Platform Authority Required</AlertTitle>
          <AlertDescription className="space-y-4 pt-2">
            <p className="text-sm">
              This section is restricted to Syntropy platform administrators.
              Your current session does not hold root platform authority.
            </p>
            <Button
              variant="outline"
              size="sm"
              render={<Link href="/admin" />}
              className="mt-2"
            >
              Return to Operator Overview
            </Button>
          </AlertDescription>
        </Alert>
      </div>
    );
  }

  return <>{children}</>;
}
