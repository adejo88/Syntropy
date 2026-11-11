"use client";

import { useEffect, useState, type ReactNode } from "react";
import { usePathname } from "next/navigation";
import { Loader2 } from "lucide-react";
import { getPlatformMe } from "@/lib/platform-api";
import { getPlatformToken, platformReady, refreshPlatform } from "@/lib/platform-session";
import { PlatformLogin } from "@/components/platform/platform-login";
import {
  PlatformRoleContext,
  usePlatformSession,
  type PlatformRoleState,
} from "@/components/platform/use-platform-session";

function RoleProvider({ token, children }: { token: string; children: ReactNode }) {
  const [state, setState] = useState<PlatformRoleState>({ role: null, email: "", canWrite: false });
  useEffect(() => {
    let live = true;
    getPlatformMe(token)
      .then((me) => {
        if (live) setState({ role: me.role, email: me.email, canWrite: me.role === "superadmin" });
      })
      .catch(() => {
        if (live) setState({ role: "", email: "", canWrite: false });
      });
    return () => {
      live = false;
    };
    // The role is re-read when the user changes, not on every token rotation.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token.split(".")[1]?.slice(0, 64)]);
  return <PlatformRoleContext.Provider value={state}>{children}</PlatformRoleContext.Provider>;
}

/**
 * Gates /platform/** (except /platform/setup) behind the platform login.
 * On load it tries one silent cookie refresh; there is no stored token.
 */
export function PlatformGate({ children }: { children: ReactNode }) {
  const pathname = usePathname() ?? "";
  const isSetup = pathname === "/platform/setup" || pathname.startsWith("/platform/setup/");
  const { token, ready } = usePlatformSession();

  useEffect(() => {
    if (!isSetup && !getPlatformToken() && !platformReady()) void refreshPlatform();
  }, [isSetup]);

  if (isSetup) return <>{children}</>;
  if (!ready) {
    return (
      <div className="flex min-h-dvh items-center justify-center" role="status" aria-live="polite">
        <Loader2 className="size-6 animate-spin text-muted-foreground" aria-hidden />
        <span className="sr-only">Checking your session…</span>
      </div>
    );
  }
  if (!token) return <PlatformLogin />;
  return <RoleProvider token={token}>{children}</RoleProvider>;
}
