"use client";

import { useState } from "react";
import { Check, CreditCard, Key, Loader2 } from "lucide-react";
import { authFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Alert, AlertDescription } from "@/components/ui/alert";

export function PaystackKeyDialog({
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
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!publicKey.trim() || !secretKey.trim()) return;

    setLoading(true);
    setError(null);
    try {
      const res = await authFetch("/v1/orgs/me/paystack", token, {
        method: "PUT",
        body: JSON.stringify({
          public_key: publicKey.trim(),
          secret: secretKey.trim(),
        }),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setError(body.error?.message || body.message || `Failed (${res.status})`);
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
      setError("Network error updating Paystack credentials.");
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

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger>
        <Button size="sm" variant="outline">
          <Key className="size-4" />
          Setup Paystack BYOK
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <CreditCard className="size-5 text-primary" />
              Paystack Gateway (BYOK)
            </DialogTitle>
            <DialogDescription>
              Connect your Paystack account. Customer payments are deposited directly into your bank account.
            </DialogDescription>
          </DialogHeader>

          {error && (
            <Alert variant="destructive" className="my-4">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}

          <div className="space-y-4 py-4">
            <div className="space-y-2">
              <Label htmlFor="pk">Public Key</Label>
              <Input
                id="pk"
                placeholder="pk_test_xxxxxxxx or pk_live_xxxxxxxx"
                value={publicKey}
                onChange={(e) => setPublicKey(e.target.value)}
                required
              />
            </div>

            <div className="space-y-2">
              <Label htmlFor="sk">Secret Key</Label>
              <Input
                id="sk"
                type="password"
                placeholder="sk_test_xxxxxxxx or sk_live_xxxxxxxx"
                value={secretKey}
                onChange={(e) => setSecretKey(e.target.value)}
                required
              />
              <p className="text-[11px] text-muted-foreground">
                Your secret key is encrypted with KMS envelope encryption and never re-displayed.
              </p>
            </div>

            {webhookUrl && (
              <div className="rounded-md border border-primary/30 bg-primary/5 p-3 space-y-1.5">
                <p className="text-xs font-semibold text-primary">Webhook URL for Paystack Dashboard</p>
                <div className="flex items-center gap-2">
                  <Input
                    readOnly
                    value={webhookUrl}
                    className="h-8 font-mono text-xs bg-background"
                  />
                  <Button type="button" size="xs" variant="outline" onClick={copyWebhook}>
                    {copied ? <Check className="size-3 text-green-500" /> : "Copy"}
                  </Button>
                </div>
              </div>
            )}
          </div>

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setOpen(false)}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={loading || !publicKey.trim() || !secretKey.trim()}>
              {loading && <Loader2 className="size-4 animate-spin" />}
              Save Paystack Keys
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
