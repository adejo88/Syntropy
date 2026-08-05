"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { toast } from "sonner";
import {
  getAdminToken,
  setAdminToken,
  isTokenExpired,
  subscribeStorage,
} from "@/lib/auth-storage";

export function useAdminSession() {
  const stored = useSyncExternalStore(subscribeStorage, getAdminToken, () => "");
  const [sessionToken, setSessionToken] = useState<string | null>(null);
  const token = sessionToken ?? stored;

  function logout(reason = "Signed out") {
    setAdminToken("");
    setSessionToken("");
    toast.info(reason);
  }

  function login(newToken: string) {
    setAdminToken(newToken);
    setSessionToken(newToken);
  }

  useEffect(() => {
    if (!token) return;

    if (isTokenExpired(token)) {
      logout("Session expired. Please log in again.");
      return;
    }

    const interval = setInterval(() => {
      if (isTokenExpired(token)) {
        logout("Session expired. Please log in again.");
      }
    }, 10000);

    const handleExpiredEvent = () => {
      logout("Session expired or unauthorized. Please log in again.");
    };

    window.addEventListener("syntropy_auth_expired", handleExpiredEvent);

    return () => {
      clearInterval(interval);
      window.removeEventListener("syntropy_auth_expired", handleExpiredEvent);
    };
  }, [token]);

  const isValidToken = Boolean(token) && !isTokenExpired(token);

  return { token, login, logout, isAuthed: isValidToken };
}
