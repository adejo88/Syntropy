"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { toast } from "sonner";
import {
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
  if (!token) return null;
  try {
    const parts = token.split(".");
    if (parts.length !== 3) return null;
    const payload = JSON.parse(atob(parts[1]));
    return payload;
  } catch {
    return null;
  }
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

  const isValidToken = Boolean(token) && !isTokenExpired(token);

  // Platform authority rides in the access token itself, so the sidebar can
  // gate platform surfaces client-side; the API still enforces the claim.
  const isPlatformAdmin =
    isValidToken && Boolean(getTokenClaims(token ?? "")?.plat);

  return { token, login, logout, isAuthed: isValidToken, isPlatformAdmin };
}

