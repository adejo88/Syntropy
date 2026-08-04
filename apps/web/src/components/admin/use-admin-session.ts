"use client";

import { useState, useSyncExternalStore } from "react";
import { toast } from "sonner";
import {
  getAdminToken,
  setAdminToken,
  subscribeStorage,
} from "@/lib/auth-storage";

export function useAdminSession() {
  const stored = useSyncExternalStore(subscribeStorage, getAdminToken, () => "");
  const [sessionToken, setSessionToken] = useState<string | null>(null);
  const token = sessionToken ?? stored;

  function login(token: string) {
    setAdminToken(token);
    setSessionToken(token);
  }

  function logout() {
    setAdminToken("");
    setSessionToken("");
    toast.info("Signed out");
  }

  return { token, login, logout, isAuthed: Boolean(token) };
}
