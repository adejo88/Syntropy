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
    <div className="rounded-none border border-border/80 bg-card/60 p-4">
      <button
        type="button"
        className="flex w-full items-center gap-2 text-left text-sm font-semibold text-foreground hover:text-foreground/80 transition-colors"
        onClick={() => setOpen((v) => !v)}
      >
        <KeyRound className="size-4 text-muted-foreground" />
        <span>Already have a session?</span>
      </button>
      <p className="mt-1 text-xs text-muted-foreground">
        Enter the same voucher code above, or paste a restore code from last time.
      </p>
      {open ? (
        <div className="mt-3 space-y-2">
          <Label htmlFor="restore-token" className="text-xs font-medium text-foreground">
            Restore code
          </Label>
          <Input
            id="restore-token"
            className="rounded-none bg-background/80 border border-border/40 font-mono text-foreground"
            value={token}
            onChange={(e) => setToken(e.target.value)}
            placeholder="Paste restore code"
          />
          {error ? (
            <p className="text-xs font-medium text-destructive">{error}</p>
          ) : null}
          <Button
            type="button"
            size="sm"
            disabled={busy || token.trim().length < 8}
            onClick={() => void submit()}
            className="h-10 rounded-none bg-emerald-600 hover:bg-emerald-500 text-white text-xs font-semibold"
          >
            {busy ? <Loader2 className="size-4 animate-spin" /> : <KeyRound className="size-4" />}
            <span>Resume session</span>
          </Button>
        </div>
      ) : null}
    </div>
  );
}
