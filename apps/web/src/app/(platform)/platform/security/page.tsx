"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Loader2, ShieldCheck, ShieldOff } from "lucide-react";
import { toast } from "sonner";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import {
  authFailed,
  confirmMfa,
  disableMfa,
  enrollMfa,
  getMfaStatus,
  message,
  type MfaStatus,
} from "@/lib/platform-api";
import { generateQrSvg } from "@/lib/qr-svg";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

export default function PlatformSecurityPage() {
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell title="Security" subtitle="Two-step sign-in for your platform account">
      <MfaPanel token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function MfaPanel({ token, onForbidden }: { token: string; onForbidden: () => void }) {
  const [status, setStatus] = useState<MfaStatus | null>(null);
  const [enrol, setEnrol] = useState<{ secret: string; otpauth_uri: string } | null>(null);
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      setStatus(await getMfaStatus(token));
    } catch (err) {
      if (authFailed(err)) onForbidden();
      else setError(message(err, "Could not read MFA state."));
    }
  }, [token, onForbidden]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void load();
  }, [load]);

  async function start() {
    setBusy(true);
    setError(null);
    try {
      setEnrol(await enrollMfa(token));
      setCode("");
    } catch (err) {
      setError(message(err, "Could not start enrolment."));
    } finally {
      setBusy(false);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!code.trim()) return;
    setBusy(true);
    setError(null);
    try {
      if (status?.enabled) {
        await disableMfa(code, token);
        toast.success("Two-step sign-in turned off");
      } else {
        await confirmMfa(code, token);
        toast.success("Two-step sign-in is on");
      }
      setEnrol(null);
      setCode("");
      await load();
    } catch (err) {
      setError(message(err, "That code did not work."));
    } finally {
      setBusy(false);
    }
  }

  if (!status) {
    return error ? (
      <Alert variant="destructive" role="alert">
        <AlertDescription>{error}</AlertDescription>
      </Alert>
    ) : (
      <Loader2 className="size-5 animate-spin text-muted-foreground" aria-label="Loading" />
    );
  }

  const qr = enrol ? `data:image/svg+xml;utf8,${encodeURIComponent(generateQrSvg(enrol.otpauth_uri, { size: 192, title: "Authenticator QR code" }))}` : "";

  return (
    <Card className="max-w-xl">
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          Authenticator app (TOTP)
          {status.enabled ? (
            <Badge>
              <ShieldCheck className="size-3" aria-hidden /> On
            </Badge>
          ) : (
            <Badge variant="outline">
              <ShieldOff className="size-3" aria-hidden /> Off
            </Badge>
          )}
        </CardTitle>
        <CardDescription>
          With this on, signing in to the platform console needs a code from your authenticator app as well as your password.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {!status.enabled && !enrol && (
          <Button onClick={start} disabled={busy} aria-busy={busy}>
            {busy && <Loader2 className="size-4 animate-spin" aria-hidden />}
            {status.pending ? "Restart setup" : "Set up authenticator"}
          </Button>
        )}
        {enrol && (
          <div className="space-y-3">
            <p className="text-sm">Scan this with your authenticator app, or type the key by hand.</p>
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={qr} alt="QR code for your authenticator app" width={192} height={192} className="rounded border bg-white" />
            <p className="font-mono text-xs break-all" aria-label="Setup key">
              {enrol.secret}
            </p>
          </div>
        )}
        {(enrol || status.enabled) && (
          <form onSubmit={submit} className="space-y-2">
            <Label htmlFor="mfa-code">{status.enabled ? "Current code (to turn it off)" : "Code from the app"}</Label>
            <div className="flex gap-2">
              <Input
                id="mfa-code"
                inputMode="numeric"
                autoComplete="one-time-code"
                maxLength={8}
                value={code}
                onChange={(e) => setCode(e.target.value)}
                className="max-w-40"
              />
              <Button type="submit" variant={status.enabled ? "destructive" : "default"} disabled={busy || !code.trim()} aria-busy={busy}>
                {status.enabled ? "Turn off" : "Turn on"}
              </Button>
            </div>
          </form>
        )}
        {error && (
          <Alert variant="destructive" role="alert">
            <AlertTitle>Not changed</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}
      </CardContent>
    </Card>
  );
}
