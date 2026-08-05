"use client";

import { useState } from "react";
import { Check, CreditCard, Key, Loader2 } from "lucide-react";
import { z } from "zod";
import { authFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Alert, AlertDescription } from "@/components/ui/alert";

const paystackSchema = z.object({
  publicKey: z
    .string()
    .min(5, "Public key is required")
    .startsWith("pk_", "Paystack public key must start with pk_test_ or pk_live_"),
  secretKey: z
    .string()
    .min(5, "Secret key is required")
    .startsWith("sk_", "Paystack secret key must start with sk_test_ or sk_live_"),
});

export function PaystackKeySheet({
  token,
  onSuccess,
}: {
  token: string;
  onSuccess: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [publicKey, setPublicKey] = useState("");
  const [secretKey, setSecretKey] = useState("");
  const [webhookUrl, setWebhookUrl] = useState("");

  const [errors, setErrors] = useState<Record<string, string>>({});
  const [apiError, setApiError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [copied, setCopied] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();

    const validation = paystackSchema.safeParse({
      publicKey: publicKey.trim(),
      secretKey: secretKey.trim(),
    });

    if (!validation.success) {
      const fieldErrors = validation.error.flatten().fieldErrors;
      setErrors({
        publicKey: fieldErrors.publicKey?.[0] || "",
        secretKey: fieldErrors.secretKey?.[0] || "",
      });
      return;
    }

    setErrors({});
    setApiError(null);
    setLoading(true);

    try {
      const res = await authFetch("/v1/orgs/me/paystack", token, {
        method: "PUT",
        body: JSON.stringify({
          public_key: validation.data.publicKey,
          secret: validation.data.secretKey,
        }),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setApiError(body.error?.message || body.message || `Failed to update Paystack keys (${res.status})`);
        return;
      }

      const body = await res.json();
      if (body.webhook_url) {
        setWebhookUrl(body.webhook_url);
      }

      setPublicKey("");
      setSecretKey("");
      onSuccess();
    } catch {
      setApiError("Network error updating Paystack credentials.");
    } finally {
      setLoading(false);
    }
  };

  const copyWebhook = async () => {
    if (!webhookUrl) return;
    await navigator.clipboard.writeText(webhookUrl);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  const formInputStyle =
    "h-10 rounded-none border-0 border-b border-border/60 bg-transparent px-0 text-sm text-foreground placeholder:text-muted-foreground/50 focus-visible:border-b-primary focus-visible:ring-0 focus-visible:ring-offset-0 focus:outline-none shadow-none font-mono";

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger>
        <Button size="sm" variant="outline">
          <Key className="size-4" />
          Setup Paystack BYOK
        </Button>
      </SheetTrigger>
      <SheetContent side="right" className="w-full sm:max-w-md flex flex-col justify-between p-8 bg-background border-l border-border overflow-y-auto">
        <form onSubmit={handleSubmit} className="flex flex-col h-full justify-between space-y-6">
          <div className="space-y-6">
            <SheetHeader className="space-y-2 border-b border-border/40 pb-5 text-left p-0">
              <div className="flex items-center gap-3">
                <div className="rounded-lg bg-primary/10 p-2 text-primary">
                  <CreditCard className="size-5" />
                </div>
                <div>
                  <SheetTitle className="text-base font-bold tracking-wider uppercase text-foreground">
                    PAYSTACK GATEWAY SETUP
                  </SheetTitle>
                  <SheetDescription className="text-xs text-muted-foreground">
                    Connect your Paystack account to receive direct deposits to your bank account.
                  </SheetDescription>
                </div>
              </div>
            </SheetHeader>

            {apiError && (
              <Alert variant="destructive">
                <AlertDescription className="text-xs">{apiError}</AlertDescription>
              </Alert>
            )}

            <div className="space-y-6 pt-2">
              <div className="space-y-2">
                <Label htmlFor="paystack-pk-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  PAYSTACK PUBLIC KEY <span className="text-destructive">*</span>
                </Label>
                <Input
                  id="paystack-pk-input"
                  placeholder="pk_test_xxxxxxxx or pk_live_xxxxxxxx"
                  value={publicKey}
                  onChange={(e) => setPublicKey(e.target.value)}
                  className={formInputStyle}
                />
                <p className="text-[11px] text-muted-foreground/80 pt-1">
                  Found in Paystack Dashboard &gt; Settings &gt; API Keys & Webhooks.
                </p>
                {errors.publicKey && <p className="text-xs text-destructive pt-1">{errors.publicKey}</p>}
              </div>

              <div className="space-y-2">
                <Label htmlFor="paystack-sk-input" className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                  PAYSTACK SECRET KEY <span className="text-destructive">*</span>
                </Label>
                <Input
                  id="paystack-sk-input"
                  type="password"
                  placeholder="sk_test_xxxxxxxx or sk_live_xxxxxxxx"
                  value={secretKey}
                  onChange={(e) => setSecretKey(e.target.value)}
                  className={formInputStyle}
                />
                <p className="text-[11px] text-muted-foreground/80 pt-1">
                  Encrypted via KMS envelope encryption and never returned over the API.
                </p>
                {errors.secretKey && <p className="text-xs text-destructive pt-1">{errors.secretKey}</p>}
              </div>

              {webhookUrl && (
                <div className="rounded-lg border border-primary/30 bg-primary/5 p-4 space-y-2">
                  <p className="text-xs font-semibold text-primary uppercase tracking-wider">Paystack Webhook URL</p>
                  <p className="text-[11px] text-muted-foreground">
                    Paste this URL into your Paystack Dashboard &gt; Webhooks settings:
                  </p>
                  <div className="flex items-center gap-2">
                    <Input
                      readOnly
                      value={webhookUrl}
                      className="h-8 font-mono text-xs bg-background rounded border border-border px-2"
                    />
                    <Button type="button" size="xs" variant="outline" onClick={copyWebhook}>
                      {copied ? <Check className="size-3 text-green-500" /> : "Copy"}
                    </Button>
                  </div>
                </div>
              )}
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3.5 w-full pt-6 border-t border-border/40 mt-auto">
            <Button
              type="button"
              variant="secondary"
              onClick={() => setOpen(false)}
              className="h-11 w-full font-semibold tracking-wider uppercase text-xs"
            >
              DISCARD
            </Button>
            <Button
              type="submit"
              disabled={loading}
              className="h-11 w-full font-semibold tracking-wider uppercase text-xs"
            >
              {loading && <Loader2 className="size-4 animate-spin" />}
              {loading ? "SAVING..." : "SAVE KEYS"}
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
