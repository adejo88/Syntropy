"use client";

import { useState } from "react";
import { KeyRound, Loader2 } from "lucide-react";
import { redeemRestoreToken } from "@/lib/api";
import { sessionErrorMessage } from "@/lib/session-restore";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

export function ResumeSession({
  mac,
  accent,
  onRestored,
}: {
  mac?: string;
  accent: string;
  onRestored: (
    username: string,
    password: string,
    entitlementId: string,
    restoreToken: string,
  ) => void;
}) {
  const [open, setOpen] = useState(false);
  const [token, setToken] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit() {
    setError(null);
    setBusy(true);
    try {
      const res = await redeemRestoreToken({
        token: token.trim(),
        mac_address: mac || undefined,
      });
      const user = res.hotspot_login?.username;
      const pass = res.hotspot_login?.password;
      if (!user || !pass) {
        setError("Session found but credentials are not available. Enter your voucher code instead.");
        return;
      }
      onRestored(user, pass, res.entitlement_id, token.trim());
    } catch (e) {
      const code = (e as Error & { code?: string }).code;
      setError(sessionErrorMessage(code, e instanceof Error ? e.message : undefined));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="border border-slate-200 bg-white p-4">
      <button
        type="button"
        className="flex w-full items-center gap-2 text-left text-sm font-semibold text-slate-800"
        onClick={() => setOpen((v) => !v)}
      >
        <KeyRound className="size-4" style={{ color: accent }} />
        Already have a session?
      </button>
      <p className="mt-1 text-xs text-slate-500">
        Enter the same voucher code above, or paste a restore code from last time.
      </p>
      {open ? (
        <div className="mt-3 space-y-2">
          <Label htmlFor="restore-token">Restore code</Label>
          <Input
            id="restore-token"
            className="font-mono"
            value={token}
            onChange={(e) => setToken(e.target.value)}
            placeholder="Paste restore code"
          />
          {error ? (
            <p className="text-xs font-medium text-red-600">{error}</p>
          ) : null}
          <Button
            type="button"
            size="sm"
            disabled={busy || token.trim().length < 8}
            onClick={() => void submit()}
            style={{ backgroundColor: accent }}
          >
            {busy ? <Loader2 className="size-4 animate-spin" /> : <KeyRound className="size-4" />}
            Resume session
          </Button>
        </div>
      ) : null}
    </div>
  );
}
