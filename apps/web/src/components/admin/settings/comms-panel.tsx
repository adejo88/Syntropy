"use client";

import { useCallback, useEffect, useState } from "react";
import { Loader2, MessageSquare, Send } from "lucide-react";
import { toast } from "sonner";
import { authFetch, type CommsCredentialsPublic } from "@/lib/api";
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

export function CommsPanel({ token }: { token: string }) {
  const [current, setCurrent] = useState<CommsCredentialsPublic | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [apiError, setApiError] = useState<string | null>(null);

  const [termiiKey, setTermiiKey] = useState("");
  const [termiiSender, setTermiiSender] = useState("");
  const [whatsappUrl, setWhatsappUrl] = useState("");
  const [whatsappToken, setWhatsappToken] = useState("");
  const [telegramToken, setTelegramToken] = useState("");
  const [telegramChatId, setTelegramChatId] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await authFetch("/v1/orgs/me/comms", token);
      if (res.ok) {
        const pub = (await res.json()) as CommsCredentialsPublic;
        setCurrent(pub);
        setTermiiSender(pub.termii_sender_id ?? "");
        setTelegramChatId(pub.telegram_chat_id ?? "");
      }
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setApiError(null);
    setSaving(true);
    try {
      const body: Record<string, string> = {};
      if (termiiKey.trim()) body.termii_api_key = termiiKey.trim();
      if (termiiSender.trim()) body.termii_sender_id = termiiSender.trim();
      if (whatsappUrl.trim()) body.whatsapp_api_url = whatsappUrl.trim();
      if (whatsappToken.trim()) body.whatsapp_token = whatsappToken.trim();
      if (telegramToken.trim()) body.telegram_bot_token = telegramToken.trim();
      if (telegramChatId.trim()) body.telegram_chat_id = telegramChatId.trim();

      if (Object.keys(body).length === 0) {
        setApiError("Enter at least one field to update.");
        setSaving(false);
        return;
      }

      const res = await authFetch("/v1/orgs/me/comms", token, {
        method: "PUT",
        body: JSON.stringify(body),
      });
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        setApiError(err.error?.message || "Save failed");
        return;
      }
      const pub = (await res.json()) as CommsCredentialsPublic;
      setCurrent(pub);
      setTermiiKey("");
      setWhatsappToken("");
      setTelegramToken("");
      toast.success("Notification channels updated");
    } catch {
      setApiError("Network error");
    } finally {
      setSaving(false);
    }
  };

  if (loading) return <Skeleton className="h-64 w-full" />;

  return (
    <div className="space-y-6 w-full max-w-5xl">
      <div>
        <h3 className="text-lg font-semibold tracking-tight flex items-center gap-2">
          <MessageSquare className="size-5 text-primary" />
          Notifications & ops alerts
        </h3>
        <p className="text-sm text-muted-foreground mt-1">
          Receipts, credentials, and optional Telegram ops pings. Secrets are
          encrypted and never re-displayed.
        </p>
      </div>

      <div className="flex flex-wrap gap-2">
        <StatusBadge
          label="Termii SMS"
          on={Boolean(current?.termii_configured)}
        />
        <StatusBadge
          label="WhatsApp"
          on={Boolean(current?.whatsapp_configured)}
        />
        <StatusBadge
          label="Telegram"
          on={Boolean(current?.telegram_configured)}
        />
      </div>

      <form onSubmit={save} className="space-y-4">
        {apiError && (
          <Alert variant="destructive">
            <AlertDescription className="text-xs">{apiError}</AlertDescription>
          </Alert>
        )}

        <Card size="sm">
          <CardHeader>
            <CardTitle className="normal-case text-base tracking-tight">
              Termii (SMS)
            </CardTitle>
            <CardDescription>
              DND-friendly SMS for receipts and credentials in Nigeria.
            </CardDescription>
          </CardHeader>
          <CardContent className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label>API key</Label>
              <Input
                type="password"
                autoComplete="off"
                placeholder={
                  current?.termii_configured
                    ? "Leave blank to keep existing"
                    : "Termii API key"
                }
                value={termiiKey}
                onChange={(e) => setTermiiKey(e.target.value)}
              />
            </div>
            <div className="space-y-2">
              <Label>Sender ID</Label>
              <Input
                value={termiiSender}
                onChange={(e) => setTermiiSender(e.target.value)}
                placeholder="e.g. Syntropy"
              />
            </div>
          </CardContent>
        </Card>

        <Card size="sm">
          <CardHeader>
            <CardTitle className="normal-case text-base tracking-tight">
              WhatsApp
            </CardTitle>
            <CardDescription>
              Business API endpoint for rich receipts (optional).
            </CardDescription>
          </CardHeader>
          <CardContent className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label>API URL</Label>
              <Input
                value={whatsappUrl}
                onChange={(e) => setWhatsappUrl(e.target.value)}
                placeholder="https://…"
              />
            </div>
            <div className="space-y-2">
              <Label>Token</Label>
              <Input
                type="password"
                autoComplete="off"
                placeholder={
                  current?.whatsapp_configured
                    ? "Leave blank to keep existing"
                    : "Token"
                }
                value={whatsappToken}
                onChange={(e) => setWhatsappToken(e.target.value)}
              />
            </div>
          </CardContent>
        </Card>

        <Card size="sm">
          <CardHeader>
            <CardTitle className="normal-case text-base tracking-tight flex items-center gap-2">
              <Send className="size-4" />
              Telegram ops
            </CardTitle>
            <CardDescription>
              Sales pings and outage alerts to an ops chat.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <div className="space-y-2">
                <Label>Bot token</Label>
                <Input
                  type="password"
                  autoComplete="off"
                  placeholder={
                    current?.telegram_configured
                      ? "Leave blank to keep existing"
                      : "123456:ABC…"
                  }
                  value={telegramToken}
                  onChange={(e) => setTelegramToken(e.target.value)}
                />
              </div>
              <div className="space-y-2">
                <Label>Chat ID</Label>
                <Input
                  value={telegramChatId}
                  onChange={(e) => setTelegramChatId(e.target.value)}
                  placeholder="-100…"
                />
              </div>
            </div>
            {current?.telegram_webhook_url && (
              <p className="font-mono text-[10px] text-muted-foreground break-all">
                Webhook: {current.telegram_webhook_url}
              </p>
            )}
          </CardContent>
        </Card>

        <Button type="submit" disabled={saving}>
          {saving && <Loader2 className="size-4 animate-spin" />}
          Save notification settings
        </Button>
      </form>
    </div>
  );
}

function StatusBadge({ label, on }: { label: string; on: boolean }) {
  return (
    <Badge variant={on ? "default" : "outline"} className="text-[10px]">
      {label}: {on ? "on" : "off"}
    </Badge>
  );
}
