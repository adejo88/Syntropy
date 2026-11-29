"use client";

import { useState, type FormEvent } from "react";
import { Loader2 } from "lucide-react";
import { platformLogin } from "@/lib/platform-session";
import { AuthShell } from "@/components/auth/auth-shell";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { PasswordInput } from "@/components/ui/password-input";

/**
 * Platform admin sign-in. Lives only on the admin host. The API mints the
 * plat claim because the browser's Origin is the admin origin; the tenant
 * login cannot obtain it.
 */
export function PlatformLogin() {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [totp, setTotp] = useState("");
  const [needTotp, setNeedTotp] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!email || !password || (needTotp && !totp)) return;
    setBusy(true);
    setError(null);
    const r = await platformLogin(email, password, needTotp ? totp : undefined);
    setBusy(false);
    if (r.ok) return;
    if ("mfa" in r) {
      setNeedTotp(true);
      setTotp("");
      setError(r.mfa === "invalid" ? "That authenticator code is wrong or already used." : null);
      return;
    }
    setError(r.error);
  }

  return (
    <AuthShell title="Platform admin sign in" description="Syntropy platform console">
      <form onSubmit={submit} className="space-y-5" noValidate>
        <div className="space-y-2">
          <Label htmlFor="platform-email">Email</Label>
          <Input
            id="platform-email"
            type="email"
            autoComplete="username"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            disabled={needTotp || busy}
            required
          />
        </div>
        <div className="space-y-2">
          <Label htmlFor="platform-password">Password</Label>
          <PasswordInput
            id="platform-password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            disabled={needTotp || busy}
            required
          />
        </div>
        {needTotp && (
          <div className="space-y-2">
            <Label htmlFor="platform-totp">Authenticator code</Label>
            <Input
              id="platform-totp"
              inputMode="numeric"
              autoComplete="one-time-code"
              pattern="[0-9 ]*"
              maxLength={8}
              autoFocus
              value={totp}
              onChange={(e) => setTotp(e.target.value)}
              aria-describedby="platform-totp-help"
              required
            />
            <p id="platform-totp-help" className="text-xs text-muted-foreground">
              Enter the 6-digit code from your authenticator app.
            </p>
          </div>
        )}
        {error && (
          <Alert variant="destructive" role="alert">
            <AlertTitle>Sign-in failed</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}
        <Button type="submit" className="w-full" size="lg" disabled={busy} aria-busy={busy}>
          {busy ? (
            <>
              <Loader2 className="size-4 animate-spin" aria-hidden />
              Signing in…
            </>
          ) : needTotp ? (
            "Verify"
          ) : (
            "Sign in"
          )}
        </Button>
        {needTotp && (
          <Button
            type="button"
            variant="ghost"
            className="w-full"
            onClick={() => {
              setNeedTotp(false);
              setTotp("");
              setError(null);
            }}
          >
            Use a different account
          </Button>
        )}
      </form>
    </AuthShell>
  );
}
