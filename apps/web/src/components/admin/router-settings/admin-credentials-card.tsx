"use client";

import { useState } from "react";
import { Copy, Eye, EyeOff, KeyRound, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { authFetch } from "@/lib/api";
import { copyToClipboard } from "@/lib/clipboard";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";

type Creds = { username: string; password: string };

// Owner-only reveal of the named router admin created at bootstrap. The
// credential is fetched on click (audited server-side), kept only in this
// component's state, masked by default, and dropped on Hide.
export function RouterAdminCredentialsCard({
  token,
  routerId,
}: {
  token: string;
  routerId: string;
}) {
  const [creds, setCreds] = useState<Creds | null>(null);
  const [shown, setShown] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function reveal() {
    setBusy(true);
    setError(null);
    try {
      const res = await authFetch(
        `/v1/routers/${routerId}/admin-credentials/reveal`,
        token,
        { method: "POST", cache: "no-store" },
      );
      if (!res.ok) {
        const msg =
          res.status === 403
            ? "Only the organisation owner can view router admin credentials."
            : res.status === 409
              ? "No admin credential yet. Bootstrap the router first."
              : res.status === 429
                ? "Too many reveals. Try again in a few minutes."
                : res.status === 404
                  ? "Router not found."
                  : "Could not load credentials.";
        setError(msg);
        return;
      }
      setCreds((await res.json()) as Creds);
      setShown(false);
    } catch {
      setError("Could not load credentials.");
    } finally {
      setBusy(false);
    }
  }

  function hide() {
    setCreds(null);
    setShown(false);
  }

  async function copy(v: string, what: string) {
    if (await copyToClipboard(v)) toast.success(`${what} copied`);
  }

  return (
    <Card size="sm">
      <CardHeader>
        <CardTitle className="normal-case tracking-tight text-base">
          Router admin login
        </CardTitle>
        <CardDescription>
          Named Winbox/SSH admin created at bootstrap. Owner only; every reveal
          is recorded in the audit log.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        {!creds ? (
          <Button
            variant="outline"
            onClick={reveal}
            disabled={busy}
            data-testid="reveal-router-admin"
          >
            {busy ? (
              <Loader2 className="mr-2 size-4 animate-spin" />
            ) : (
              <KeyRound className="mr-2 size-4" />
            )}
            Reveal credentials
          </Button>
        ) : (
          <div className="space-y-2 text-sm">
            <div className="flex items-center gap-2">
              <span className="w-20 text-muted-foreground">Username</span>
              <code className="rounded bg-muted px-2 py-1">{creds.username}</code>
              <Button
                size="icon"
                variant="ghost"
                aria-label="Copy username"
                onClick={() => copy(creds.username, "Username")}
              >
                <Copy className="size-4" />
              </Button>
            </div>
            <div className="flex items-center gap-2">
              <span className="w-20 text-muted-foreground">Password</span>
              <code className="rounded bg-muted px-2 py-1" data-testid="router-admin-password">
                {shown ? creds.password : "••••••••••••"}
              </code>
              <Button
                size="icon"
                variant="ghost"
                aria-label={shown ? "Hide password" : "Show password"}
                onClick={() => setShown((s) => !s)}
              >
                {shown ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
              </Button>
              <Button
                size="icon"
                variant="ghost"
                aria-label="Copy password"
                onClick={() => copy(creds.password, "Password")}
              >
                <Copy className="size-4" />
              </Button>
            </div>
            <Button variant="ghost" size="sm" onClick={hide}>
              Hide
            </Button>
          </div>
        )}
        {error ? <p className="text-sm text-destructive">{error}</p> : null}
      </CardContent>
    </Card>
  );
}
