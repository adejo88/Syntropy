"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { Loader2 } from "lucide-react";

/** Payments live under Settings → Payments (SaaS pattern). */
export default function AdminPaymentsRedirect() {
  const router = useRouter();
  useEffect(() => {
    router.replace("/admin/settings?tab=payments");
  }, [router]);
  return (
    <div className="flex min-h-dvh items-center justify-center text-muted-foreground">
      <Loader2 className="size-5 animate-spin" />
      <span className="ml-2 text-sm">Opening payment settings…</span>
    </div>
  );
}
