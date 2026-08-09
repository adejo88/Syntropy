"use client";

import { useCallback, useEffect, useState } from "react";
import {
  Check,
  Copy,
  CreditCard,
  Eye,
  EyeOff,
  ExternalLink,
  KeyRound,
  Loader2,
} from "lucide-react";
import { toast } from "sonner";
import { z } from "zod";
import { authFetch, type PaystackPublic } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";

const schema = z.object({
  publicKey: z
    .string()
    .min(8)
    .refine((v) => v.startsWith("pk_"), "Must start with pk_test_ or pk_live_"),
  secretKey: z
    .string()
    .min(8)
    .refine((v) => v.startsWith("sk_"), "Must start with sk_test_ or sk_live_"),
});

function modeFromKey(pk?: string): "none" | "test" | "live" {
  if (!pk) return "none";
  if (pk.startsWith("pk_live_")) return "live";
  if (pk.startsWith("pk_test_")) return "test";
  return "none";
}

function maskKey(pk: string): string {
  if (pk.length < 12) return "••••";
  return `${pk.slice(0, 10)}…${pk.slice(-4)}`;
}

export function PaystackPanel({ token }: { token: string }) {
  const [status, setStatus] = useState<PaystackPublic | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [publicKey, setPublicKey] = useState("");
  const [secretKey, setSecretKey] = useState("");
  const [showSecret, setShowSecret] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [apiError, setApiError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await authFetch("/v1/orgs/me/paystack", token);
      if (res.status === 404) {
        setStatus(null);
        return;
      }
      if (res.ok) {
        setStatus(await res.json());
      }
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  const mode = modeFromKey(status?.public_key);
  const configured = Boolean(status?.public_key);

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    const v = schema.safeParse({
      publicKey: publicKey.trim(),
      secretKey: secretKey.trim(),
    });
    if (!v.success) {
      const f = v.error.flatten().fieldErrors;
      setErrors({
        publicKey: f.publicKey?.[0] || "",
        secretKey: f.secretKey?.[0] || "",
      });
      return;
    }
    const pkLive = v.data.publicKey.startsWith("pk_live_");
    const skLive = v.data.secretKey.startsWith("sk_live_");
    if (pkLive !== skLive) {
      setErrors({
        secretKey: "Public and secret keys must both be test or both live",
      });
      return;
    }
    setErrors({});
    setApiError(null);
    setSaving(true);
    try {
      const res = await authFetch("/v1/orgs/me/paystack", token, {
        method: "PUT",
        body: JSON.stringify({
          public_key: v.data.publicKey,
          secret: v.data.secretKey,
        }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setApiError(body.error?.message || "Failed to save keys");
        return;
      }
      const body = (await res.json()) as PaystackPublic;
      setStatus(body);
      setPublicKey("");
      setSecretKey("");
      toast.success("Paystack keys saved");
    } catch {
      setApiError("Network error");
    } finally {
      setSaving(false);
    }
  };

  const copyWebhook = async () => {
    if (!status?.webhook_url) return;
    await navigator.clipboard.writeText(status.webhook_url);
    setCopied(true);
    toast.success("Webhook URL copied");
    setTimeout(() => setCopied(false), 2000);
  };

  if (loading) {
    return <Skeleton className="h-64 w-full" />;
  }

  return (
    <div className="space-y-6 max-w-3xl">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h3 className="text-lg font-semibold tracking-tight flex items-center gap-2">
            <CreditCard className="size-5 text-primary" />
            Paystack BYOK
          </h3>
          <p className="text-sm text-muted-foreground mt-1">
            Customer payments settle in <em>your</em> Paystack account. Syntropy
            never holds funds.
          </p>
        </div>
        <Badge
          variant={mode === "live" ? "default" : mode === "test" ? "secondary" : "outline"}
          className="uppercase text-[10px]"
        >
          {mode === "none" ? "Not configured" : mode}
        </Badge>
      </div>

      <Card size="sm">
        <CardHeader>
          <CardTitle className="normal-case text-base tracking-tight">
            Connection status
          </CardTitle>
          <CardDescription>
            Public key is safe to display. Secret is never shown again after save.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-sm">
          <div className="flex flex-wrap items-center justify-between gap-2 border border-border/70 p-3">
            <span className="text-muted-foreground">Public key</span>
            <span className="font-mono text-xs">
              {status?.public_key ? maskKey(status.public_key) : "—"}
            </span>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-2 border border-border/70 p-3">
            <span className="text-muted-foreground">Secret key</span>
            <span className="text-xs">
              {configured ? "Stored encrypted (not re-displayed)" : "—"}
            </span>
          </div>
          {status?.updated_at && (
            <p className="text-[11px] text-muted-foreground font-mono">
              Updated {new Date(status.updated_at).toLocaleString()}
            </p>
          )}
        </CardContent>
      </Card>

      <Card size="sm" className="border-primary/30">
        <CardHeader>
          <CardTitle className="normal-case text-base tracking-tight">
            Webhook URL
          </CardTitle>
          <CardDescription>
            In Paystack Dashboard → Settings → API Keys &amp; Webhooks, paste this
            URL so payments fulfill automatically.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3">
          {status?.webhook_url ? (
            <>
              <code className="block break-all rounded-none border border-border bg-muted/30 p-3 font-mono text-[11px]">
                {status.webhook_url}
              </code>
              <Button type="button" size="sm" variant="outline" onClick={copyWebhook}>
                {copied ? (
                  <Check className="size-4 text-emerald-500" />
                ) : (
                  <Copy className="size-4" />
                )}
                Copy webhook URL
              </Button>
            </>
          ) : (
            <p className="text-sm text-muted-foreground">
              Save keys first — your unique webhook path is issued on save.
            </p>
          )}
        </CardContent>
      </Card>

      <Card size="sm">
        <CardHeader>
          <CardTitle className="normal-case text-base tracking-tight flex items-center gap-2">
            <KeyRound className="size-4" />
            {configured ? "Rotate keys" : "Add API keys"}
          </CardTitle>
          <CardDescription>
            From Paystack Dashboard → Settings → API Keys &amp; Webhooks.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={save} className="space-y-4">
            {apiError && (
              <Alert variant="destructive">
                <AlertDescription className="text-xs">{apiError}</AlertDescription>
              </Alert>
            )}
            <div className="space-y-2">
              <Label htmlFor="ps-pk">Public key</Label>
              <Input
                id="ps-pk"
                autoComplete="off"
                placeholder="pk_test_… or pk_live_…"
                value={publicKey}
                onChange={(e) => setPublicKey(e.target.value)}
                className="font-mono text-sm"
              />
              {errors.publicKey && (
                <p className="text-xs text-destructive">{errors.publicKey}</p>
              )}
            </div>
            <div className="space-y-2">
              <Label htmlFor="ps-sk">Secret key</Label>
              <div className="relative">
                <Input
                  id="ps-sk"
                  type={showSecret ? "text" : "password"}
                  autoComplete="off"
                  placeholder="sk_test_… or sk_live_…"
                  value={secretKey}
                  onChange={(e) => setSecretKey(e.target.value)}
                  className="font-mono text-sm pr-10"
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  className="absolute right-1 top-1/2 -translate-y-1/2"
                  onClick={() => setShowSecret((v) => !v)}
                  aria-label={showSecret ? "Hide secret" : "Show secret"}
                >
                  {showSecret ? (
                    <EyeOff className="size-4" />
                  ) : (
                    <Eye className="size-4" />
                  )}
                </Button>
              </div>
              {errors.secretKey && (
                <p className="text-xs text-destructive">{errors.secretKey}</p>
              )}
            </div>
            <Button type="submit" disabled={saving}>
              {saving && <Loader2 className="size-4 animate-spin" />}
              Save Paystack keys
            </Button>
          </form>
        </CardContent>
      </Card>

      <Card size="sm">
        <CardHeader>
          <CardTitle className="normal-case text-base tracking-tight">
            Go-live checklist
          </CardTitle>
        </CardHeader>
        <CardContent>
          <ul className="space-y-2 text-sm">
            {[
              { ok: configured, label: "API keys saved in Syntropy" },
              {
                ok: Boolean(status?.webhook_url),
                label: "Webhook URL copied into Paystack dashboard",
              },
              {
                ok: false,
                label: "Run a test purchase from Gate captive portal",
                optional: true,
              },
            ].map((item) => (
              <li key={item.label} className="flex items-start gap-2">
                <span
                  className={
                    item.ok
                      ? "text-emerald-500 mt-0.5"
                      : "text-muted-foreground mt-0.5"
                  }
                >
                  {item.ok ? "✓" : "○"}
                </span>
                <span className="text-muted-foreground">
                  {item.label}
                  {item.optional ? " (manual)" : ""}
                </span>
              </li>
            ))}
          </ul>
          <a
            href="https://dashboard.paystack.com/#/settings/developer"
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1.5 text-xs text-primary mt-4 hover:underline"
          >
            Open Paystack developer settings
            <ExternalLink className="size-3" />
          </a>
        </CardContent>
      </Card>
    </div>
  );
}
