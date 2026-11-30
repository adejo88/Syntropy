"use client";

import { createContext, useCallback, useContext, useSyncExternalStore } from "react";
import { toast } from "sonner";
import {
  decodeClaims,
  getPlatformToken,
  platformLogout,
  platformReady,
  subscribePlatform,
} from "@/lib/platform-session";

/**
 * Platform console session: in-memory access token, cookie refresh. Separate
 * from the tenant console's useAdminSession (localStorage) by design.
 */
export function usePlatformSession() {
  const token = useSyncExternalStore(subscribePlatform, getPlatformToken, () => null);
  const ready = useSyncExternalStore(subscribePlatform, platformReady, () => false);
  const logout = useCallback((reason?: string) => {
    void platformLogout();
    if (reason) toast.info(reason);
  }, []);
  return { token, ready, logout, claims: decodeClaims(token) };
}

export type PlatformRoleState = {
  /** Live role from GET /v1/platform/me; null while loading. */
  role: string | null;
  email: string;
  /** Only superadmins may write; support admins get read-only screens. */
  canWrite: boolean;
};

export const PlatformRoleContext = createContext<PlatformRoleState>({
  role: null,
  email: "",
  canWrite: false,
});

export function usePlatformRole(): PlatformRoleState {
  return useContext(PlatformRoleContext);
}
