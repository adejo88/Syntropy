"use client";

import { useCallback, useEffect, useSyncExternalStore } from "react";
import { toast } from "sonner";
import {
  ADMIN_REFRESH_SKEW_SEC,
  refreshAdminAccess,
  revokeAdminRefreshToken,
} from "@/lib/admin-session";
import {
  decodeJwtPayload,
  getAdminToken,
  getRefreshToken,
  isTokenExpired,
  setAdminToken,
  subscribeStorage,
  tokenExpiryMs,
} from "@/lib/auth-storage";

const MAX_TIMEOUT_MS = 2_147_483_647;
const TRANSIENT_RETRY_MS = 15_000;

export function getTokenClaims(token: string): {
  sub?: string;
  email?: string;
  role?: string;
  plat?: boolean;
} | null {
  return decodeJwtPayload<{
    sub?: string;
    email?: string;
    role?: string;
    plat?: boolean;
  }>(token);
}

export function useAdminSession() {
  const token = useSyncExternalStore(subscribeStorage, getAdminToken, () => "");
  const refresh = useSyncExternalStore(subscribeStorage, getRefreshToken, () => "");

  const logout = useCallback((reason = "Signed out") => {
    const refreshToRevoke = getRefreshToken();
    setAdminToken("");
    if (refreshToRevoke) {
      void revokeAdminRefreshToken(refreshToRevoke);
    }
    toast.info(reason);
    if (typeof window !== "undefined") {
      window.location.href = "/admin";
    }
  }, []);

  const login = useCallback((newToken: string) => {
    setAdminToken(newToken);
  }, []);

  // A platform (plat) token never belongs in tenant-site storage. The API no
  // longer mints one for this host; drop any left from the old design.
  const isPlatformToken = Boolean(token) && Boolean(getTokenClaims(token)?.plat);
  useEffect(() => {
    if (isPlatformToken) setAdminToken("");
  }, [isPlatformToken]);

  useEffect(() => {
    if (isPlatformToken) return;
    if (!token && !refresh) return;

    let cancelled = false;
    let timer: number | undefined;

    const attemptRefresh = async () => {
      const outcome = await refreshAdminAccess(token || undefined);
      if (cancelled) return;
      if (outcome.rejected) {
        logout("Session expired. Please log in again.");
        return;
      }
      if (!outcome.token) {
        timer = window.setTimeout(() => void attemptRefresh(), TRANSIENT_RETRY_MS);
      }
    };

    const scheduleRefresh = () => {
      window.clearTimeout(timer);
      if (!token || isTokenExpired(token, ADMIN_REFRESH_SKEW_SEC)) {
        timer = window.setTimeout(() => void attemptRefresh(), 0);
        return;
      }
      const expMs = tokenExpiryMs(token);
      if (expMs === null) return;
      const delay = Math.max(
        0,
        Math.min(MAX_TIMEOUT_MS, expMs - Date.now() - ADMIN_REFRESH_SKEW_SEC * 1000),
      );
      timer = window.setTimeout(() => void attemptRefresh(), delay);
    };

    const onVisibilityOrFocus = () => {
      if (typeof document !== "undefined" && document.visibilityState === "hidden") {
        return;
      }
      scheduleRefresh();
    };

    const handleExpiredEvent = () => {
      logout("Session expired or unauthorized. Please log in again.");
    };

    scheduleRefresh();
    window.addEventListener("syntropy_auth_expired", handleExpiredEvent);
    window.addEventListener("focus", onVisibilityOrFocus);
    document.addEventListener("visibilitychange", onVisibilityOrFocus);

    return () => {
      cancelled = true;
      window.clearTimeout(timer);
      window.removeEventListener("syntropy_auth_expired", handleExpiredEvent);
      window.removeEventListener("focus", onVisibilityOrFocus);
      document.removeEventListener("visibilitychange", onVisibilityOrFocus);
    };
  }, [token, refresh, isPlatformToken, logout]);

  const hasRefresh = Boolean(refresh);
  const isValidToken = Boolean(token) && !isTokenExpired(token) && !isPlatformToken;
  const isAuthed = !isPlatformToken && (isValidToken || hasRefresh);

  return {
    token: isPlatformToken ? "" : token,
    login,
    logout,
    isAuthed,
  };
}
