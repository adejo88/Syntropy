"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { toast } from "sonner";
import {
  decodeJwtPayload,
  getAdminMember,
  getAdminToken,
  setAdminToken,
  isTokenExpired,
  subscribeStorage,
} from "@/lib/auth-storage";

export function getTokenClaims(token: string): {
  sub?: string;
  email?: string;
  role?: string;
  plat?: boolean;
} | null {
  const payload = decodeJwtPayload(token);
  const member = getAdminMember();
  const role = member?.role || (typeof payload?.role === "string" ? payload.role : undefined);
  const email = member?.email || (typeof payload?.email === "string" ? payload.email : undefined);
  return {
    sub: typeof payload?.sub === "string" ? payload.sub : undefined,
    email: email || undefined,
    role: role || undefined,
    plat: payload?.plat === true,
  };
}

export function useAdminSession() {
  const stored = useSyncExternalStore(subscribeStorage, getAdminToken, () => "");
  const [sessionToken, setSessionToken] = useState<string | null>(null);
  const token = sessionToken ?? stored;

  function logout(reason = "Signed out") {
    setAdminToken("");
    setSessionToken("");
    toast.info(reason);
    if (typeof window !== "undefined") {
      window.location.href = "/admin";
    }
  }

  function login(newToken: string) {
    setAdminToken(newToken);
    setSessionToken(newToken);
  }

  useEffect(() => {
    if (!token) return;

    const checkExpired = () => {
      if (isTokenExpired(token)) {
        logout("Session expired. Please log in again.");
      }
    };

    // Defer initial expiry check so setState is not sync inside the effect body.
    const t = window.setTimeout(checkExpired, 0);

    const interval = setInterval(checkExpired, 10000);

    const handleExpiredEvent = () => {
      logout("Session expired or unauthorized. Please log in again.");
    };

    window.addEventListener("syntropy_auth_expired", handleExpiredEvent);

    return () => {
      window.clearTimeout(t);
      clearInterval(interval);
      window.removeEventListener("syntropy_auth_expired", handleExpiredEvent);
    };
  }, [token]);

  // A platform (plat) token never belongs in tenant-site storage. The API no
  // longer mints one for this host; drop any left from the old design.
  const isPlatformToken = Boolean(token) && Boolean(getTokenClaims(token ?? "")?.plat);
  useEffect(() => {
    if (isPlatformToken) setAdminToken("");
  }, [isPlatformToken]);

  const isValidToken = Boolean(token) && !isTokenExpired(token) && !isPlatformToken;

  return { token: isPlatformToken ? "" : token, login, logout, isAuthed: isValidToken };
}

