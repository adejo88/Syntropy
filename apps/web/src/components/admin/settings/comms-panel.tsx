"use client";

import { useCallback, useEffect, useState } from "react";
import {
  Bell,
  Check,
  Copy,
  ExternalLink,
  Eye,
  EyeOff,
  HelpCircle,
  Info,
  Loader2,
  Lock,
  MessageCircle,
  MessageSquare,
  Radio,
  Save,
  Send,
  ShieldCheck,
  Smartphone,
  Zap,
} from "lucide-react";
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
import { cn } from "@/lib/utils";

export function CommsPanel({ token }: { token: string }) {
  const [current, setCurrent] = useState<CommsCredentialsPublic | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [apiError, setApiError] = useState<string | null>(null);
  const [copiedWebhook, setCopiedWebhook] = useState(false);

  // Form states
  const [termiiKey, setTermiiKey] = useState("");
  const [termiiSender, setTermiiSender] = useState("");
  const [whatsappUrl, setWhatsappUrl] = useState("");
  const [whatsappToken, setWhatsappToken] = useState("");
  const [telegramToken, setTelegramToken] = useState("");
  const [telegramChatId, setTelegramChatId] = useState("");

  // Visibility toggles
  const [showTermiiKey, setShowTermiiKey] = useState(false);
  const [showWhatsappToken, setShowWhatsappToken] = useState(false);
  const [showTelegramToken, setShowTelegramToken] = useState(false);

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
        setApiError("Enter at least one key or ID to update settings.");
        setSaving(false);
        return;
      }

      const res = await authFetch("/v1/orgs/me/comms", token, {
        method: "PUT",
        body: JSON.stringify(body),
      });
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        setApiError(err.error?.message || "Failed to update notification settings");
        return;
      }
      const pub = (await res.json()) as CommsCredentialsPublic;
      setCurrent(pub);
      setTermiiKey("");
      setWhatsappToken("");
      setTelegramToken("");
      toast.success("Notification and ops channels updated successfully");
    } catch {
      setApiError("Network error while updating communications");
    } finally {
      setSaving(false);
    }
  };

  const copyWebhook = async () => {
    if (!current?.telegram_webhook_url) return;
    await navigator.clipboard.writeText(current.telegram_webhook_url);
    setCopiedWebhook(true);
    toast.success("Telegram webhook copied");
    setTimeout(() => setCopiedWebhook(false), 2000);
  };

  if (loading) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-28 w-full" />
        <Skeleton className="h-48 w-full" />
        <Skeleton className="h-48 w-full" />
      </div>
    );
  }

  return (
    <div className="space-y-6 w-full max-w-5xl">
      {/* Header */}
      <div>
        <h3 className="text-lg font-bold tracking-tight flex items-center gap-2">
          <Bell className="size-5 text-primary" />
          Communications & Operations Alerts
        </h3>
        <p className="text-sm text-muted-foreground mt-1 max-w-2xl">
          Automate transaction receipts and credentials delivery for customers, and route real-time operational pings
          to your engineering Telegram channel.
        </p>
      </div>

      {/* Channel Status Overview Bar */}
      <div className="grid gap-3 sm:grid-cols-3">
        {/* Termii SMS */}
        <div className="flex items-center justify-between rounded-lg border border-border bg-card p-3 shadow-xs">
          <div className="flex items-center gap-2.5">
            <div className="flex size-8 items-center justify-center rounded-md bg-primary/10 text-primary">
              <MessageSquare className="size-4" />
            </div>
            <div>
              <span className="text-xs font-bold text-foreground">Termii SMS</span>
              <p className="text-[10px] text-muted-foreground">Receipts & PINs</p>
            </div>
          </div>
          <Badge
            variant="outline"
            className={cn(
              "font-mono text-[9px] font-bold uppercase",
              current?.termii_configured
                ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-500"
                : "border-muted text-muted-foreground",
            )}
          >
            {current?.termii_configured ? "Active" : "Not Set"}
          </Badge>
        </div>

        {/* WhatsApp */}
        <div className="flex items-center justify-between rounded-lg border border-border bg-card p-3 shadow-xs">
          <div className="flex items-center gap-2.5">
            <div className="flex size-8 items-center justify-center rounded-md bg-emerald-500/10 text-emerald-500">
              <MessageCircle className="size-4" />
            </div>
            <div>
              <span className="text-xs font-bold text-foreground">WhatsApp Business</span>
              <p className="text-[10px] text-muted-foreground">Rich receipts</p>
            </div>
          </div>
          <Badge
            variant="outline"
            className={cn(
              "font-mono text-[9px] font-bold uppercase",
              current?.whatsapp_configured
                ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-500"
                : "border-muted text-muted-foreground",
            )}
          >
            {current?.whatsapp_configured ? "Active" : "Optional"}
          </Badge>
        </div>

        {/* Telegram Ops */}
        <div className="flex items-center justify-between rounded-lg border border-border bg-card p-3 shadow-xs">
          <div className="flex items-center gap-2.5">
            <div className="flex size-8 items-center justify-center rounded-md bg-sky-500/10 text-sky-500">
              <Send className="size-4" />
            </div>
            <div>
              <span className="text-xs font-bold text-foreground">Telegram Bot</span>
              <p className="text-[10px] text-muted-foreground">Sales & outage pings</p>
            </div>
          </div>
          <Badge
            variant="outline"
            className={cn(
              "font-mono text-[9px] font-bold uppercase",
              current?.telegram_configured
                ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-500"
                : "border-muted text-muted-foreground",
            )}
          >
            {current?.telegram_configured ? "Active" : "Not Set"}
          </Badge>
        </div>
      </div>

      <form onSubmit={save} className="space-y-6">
        {apiError && (
          <Alert variant="destructive">
            <AlertDescription className="text-xs">{apiError}</AlertDescription>
          </Alert>
        )}

        {/* Channel 1: Termii SMS */}
        <Card size="sm">
          <CardHeader>
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2">
                <MessageSquare className="size-4 text-primary" />
                <CardTitle className="text-sm font-bold tracking-tight normal-case">
                  Termii SMS Gateway
                </CardTitle>
              </div>
              <a
                href="https://accounts.termii.com/#/developer"
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1 text-xs text-primary hover:underline font-semibold"
              >
                <span>Termii Dashboard</span>
                <ExternalLink className="size-3" />
              </a>
            </div>
            <CardDescription className="text-xs">
              Direct-to-telco routing in Nigeria with automated DND (Do-Not-Disturb) bypass for financial receipts.
            </CardDescription>
          </CardHeader>
          <CardContent className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label className="text-xs">API Key</Label>
              <div className="relative">
                <Input
                  type={showTermiiKey ? "text" : "password"}
                  autoComplete="off"
                  placeholder={
                    current?.termii_configured
                      ? "•••••••••••••••• (Leave blank to keep current)"
                      : "Paste Termii API Key"
                  }
                  value={termiiKey}
                  onChange={(e) => setTermiiKey(e.target.value)}
                  className="font-mono text-xs pr-10"
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  className="absolute right-0 top-1/2 -translate-y-1/2"
                  onClick={() => setShowTermiiKey((s) => !s)}
                  aria-label="Toggle key visibility"
                >
                  {showTermiiKey ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                </Button>
              </div>
            </div>

            <div className="space-y-1.5">
              <Label className="text-xs">Registered Sender ID</Label>
              <Input
                value={termiiSender}
                onChange={(e) => setTermiiSender(e.target.value)}
                placeholder="e.g. Syntropy or YourBrand"
                className="font-mono text-xs"
              />
              <p className="text-[10px] text-muted-foreground">
                Must match an approved Sender ID on your Termii account.
              </p>
            </div>
          </CardContent>
        </Card>

        {/* Channel 2: WhatsApp Business API */}
        <Card size="sm">
          <CardHeader>
            <div className="flex items-center gap-2">
              <MessageCircle className="size-4 text-emerald-500" />
              <CardTitle className="text-sm font-bold tracking-tight normal-case">
                WhatsApp Business API (Optional)
              </CardTitle>
            </div>
            <CardDescription className="text-xs">
              Deliver rich interactive voucher receipts and self-service account links directly via WhatsApp.
            </CardDescription>
          </CardHeader>
          <CardContent className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label className="text-xs">API Endpoint URL</Label>
              <Input
                value={whatsappUrl}
                onChange={(e) => setWhatsappUrl(e.target.value)}
                placeholder="https://graph.facebook.com/v19.0/…"
                className="font-mono text-xs"
              />
            </div>

            <div className="space-y-1.5">
              <Label className="text-xs">Permanent Access Token</Label>
              <div className="relative">
                <Input
                  type={showWhatsappToken ? "text" : "password"}
                  autoComplete="off"
                  placeholder={
                    current?.whatsapp_configured
                      ? "•••••••••••••••• (Leave blank to keep current)"
                      : "Bearer token"
                  }
                  value={whatsappToken}
                  onChange={(e) => setWhatsappToken(e.target.value)}
                  className="font-mono text-xs pr-10"
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  className="absolute right-0 top-1/2 -translate-y-1/2"
                  onClick={() => setShowWhatsappToken((s) => !s)}
                  aria-label="Toggle token visibility"
                >
                  {showWhatsappToken ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                </Button>
              </div>
            </div>
          </CardContent>
        </Card>

        {/* Channel 3: Telegram Operations Bot */}
        <Card size="sm">
          <CardHeader>
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2">
                <Send className="size-4 text-sky-500" />
                <CardTitle className="text-sm font-bold tracking-tight normal-case">
                  Telegram Operations & Alerting Bot
                </CardTitle>
              </div>
              <Badge variant="outline" className="text-[10px] font-mono">
                Real-time Ops
              </Badge>
            </div>
            <CardDescription className="text-xs">
              Receive immediate push notifications when vouchers are sold, payments fulfill, or MikroTik routers go offline.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <div className="space-y-1.5">
                <Label className="text-xs">Bot Token</Label>
                <div className="relative">
                  <Input
                    type={showTelegramToken ? "text" : "password"}
                    autoComplete="off"
                    placeholder={
                      current?.telegram_configured
                        ? "•••••••••••••••• (Leave blank to keep current)"
                        : "e.g. 123456789:ABCdefGhIJKlmNoPqR"
                    }
                    value={telegramToken}
                    onChange={(e) => setTelegramToken(e.target.value)}
                    className="font-mono text-xs pr-10"
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    className="absolute right-0 top-1/2 -translate-y-1/2"
                    onClick={() => setShowTelegramToken((s) => !s)}
                    aria-label="Toggle token visibility"
                  >
                    {showTelegramToken ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                  </Button>
                </div>
                <p className="text-[10px] text-muted-foreground">
                  Obtained from @BotFather on Telegram.
                </p>
              </div>

              <div className="space-y-1.5">
                <Label className="text-xs">Chat ID / Group ID</Label>
                <Input
                  value={telegramChatId}
                  onChange={(e) => setTelegramChatId(e.target.value)}
                  placeholder="e.g. -100123456789 or 987654321"
                  className="font-mono text-xs"
                />
                <p className="text-[10px] text-muted-foreground">
                  Add bot to group, then use @userinfobot to find Chat ID.
                </p>
              </div>
            </div>

            {current?.telegram_webhook_url && (
              <div className="rounded-lg border border-border bg-muted/20 p-3 space-y-1.5">
                <div className="flex items-center justify-between">
                  <span className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                    Inbound Bot Webhook URL
                  </span>
                  <Button
                    type="button"
                    size="icon-xs"
                    variant="ghost"
                    onClick={copyWebhook}
                  >
                    {copiedWebhook ? (
                      <Check className="size-3 text-emerald-500" />
                    ) : (
                      <Copy className="size-3" />
                    )}
                  </Button>
                </div>
                <code className="block break-all font-mono text-[10px] text-foreground bg-background p-2 border border-border select-all">
                  {current.telegram_webhook_url}
                </code>
              </div>
            )}
          </CardContent>
        </Card>

        {/* Submit */}
        <div className="flex items-center justify-between border-t border-border pt-4">
          <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
            <Lock className="size-3.5 text-emerald-500" />
            <span>Encrypted with hardware-backed control plane KMS at rest.</span>
          </div>
          <Button type="submit" disabled={saving}>
            {saving ? (
              <Loader2 className="size-4 animate-spin mr-1" />
            ) : (
              <Save className="size-4 mr-1" />
            )}
            Save Notification Settings
          </Button>
        </div>
      </form>
    </div>
  );
}
