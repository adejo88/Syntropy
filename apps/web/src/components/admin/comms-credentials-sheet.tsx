"use client";

import { useState } from "react";
import { Loader2, MessageSquare } from "lucide-react";
import { toast } from "sonner";
import { authFetch, type CommsCredentialsPublic } from "@/lib/api";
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
import { Badge } from "@/components/ui/badge";

const formInputStyle =
  "h-10 rounded-none border-0 border-b border-border/60 bg-transparent px-0 text-sm text-foreground placeholder:text-muted-foreground/50 focus-visible:border-b-primary focus-visible:ring-0 focus-visible:ring-offset-0 focus:outline-none shadow-none";

export function CommsCredentialsSheet({
  token,
  current,
  onSuccess,
}: {
  token: string;
  current?: CommsCredentialsPublic | null;
  onSuccess: (publicConfig: CommsCredentialsPublic) => void;
}) {
  const [open, setOpen] = useState(false);
  const [termiiKey, setTermiiKey] = useState("");
  const [termiiSender, setTermiiSender] = useState("");
  const [whatsappUrl, setWhatsappUrl] = useState("");
  const [whatsappToken, setWhatsappToken] = useState("");
  const [telegramToken, setTelegramToken] = useState("");
  const [telegramChatId, setTelegramChatId] = useState("");
  const [apiError, setApiError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleOpenChange = (next: boolean) => {
    setOpen(next);
    if (next) {
      setTermiiSender(current?.termii_sender_id ?? "");
      setTelegramChatId(current?.telegram_chat_id ?? "");
      setTermiiKey("");
      setWhatsappUrl("");
      setWhatsappToken("");
      setTelegramToken("");
      setApiError(null);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setApiError(null);
    setLoading(true);
    try {
      const body: Record<string, string> = {};
      if (termiiKey.trim()) body.termii_api_key = termiiKey.trim();
      if (termiiSender.trim()) body.termii_sender_id = termiiSender.trim();
      if (whatsappUrl.trim()) body.whatsapp_api_url = whatsappUrl.trim();
      if (whatsappToken.trim()) body.whatsapp_token = whatsappToken.trim();
      if (telegramToken.trim()) body.telegram_bot_token = telegramToken.trim();
      if (telegramChatId.trim()) body.telegram_chat_id = telegramChatId.trim();

      if (Object.keys(body).length === 0) {
        setApiError("Enter at least one credential field to update.");
        setLoading(false);
        return;
      }

      const res = await authFetch("/v1/orgs/me/comms", token, {
        method: "PUT",
        body: JSON.stringify(body),
      });

      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        setApiError(
          err.error?.message || err.message || `Save failed (${res.status})`,
        );
        return;
      }

      const pub = (await res.json()) as CommsCredentialsPublic;
      toast.success("Comms credentials saved");
      setOpen(false);
      onSuccess(pub);
    } catch {
      setApiError("Network error. Could not reach Syntropy API.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <Sheet open={open} onOpenChange={handleOpenChange}>
      <SheetTrigger
        render={
          <Button type="button" variant="outline" size="sm" />
        }
      >
        <MessageSquare className="size-4" />
        Configure comms
      </SheetTrigger>
      <SheetContent
        side="right"
        className="w-full sm:max-w-md flex flex-col p-8 bg-background border-l border-border overflow-y-auto"
      >
        <form onSubmit={handleSubmit} className="flex flex-col h-full space-y-6">
          <SheetHeader className="space-y-2 border-b border-border/40 pb-5 text-left p-0">
            <div className="flex items-center gap-3">
              <div className="rounded-lg bg-indigo-500/10 p-2 text-indigo-500">
                <MessageSquare className="size-5" />
              </div>
              <div>
                <SheetTitle className="text-base font-bold tracking-wider uppercase">
                  Comms Channels
                </SheetTitle>
                <SheetDescription className="text-xs">
                  Termii SMS, WhatsApp, and Telegram for receipts and alerts.
                  Secrets are stored encrypted server-side.
                </SheetDescription>
              </div>
            </div>
          </SheetHeader>

          {current && (
            <div className="flex flex-wrap gap-2">
              <Badge variant={current.termii_configured ? "default" : "outline"}>
                Termii {current.termii_configured ? "on" : "off"}
              </Badge>
              <Badge
                variant={current.whatsapp_configured ? "default" : "outline"}
              >
                WhatsApp {current.whatsapp_configured ? "on" : "off"}
              </Badge>
              <Badge
                variant={current.telegram_configured ? "default" : "outline"}
              >
                Telegram {current.telegram_configured ? "on" : "off"}
              </Badge>
            </div>
          )}

          {apiError && (
            <Alert variant="destructive">
              <AlertDescription className="text-xs">{apiError}</AlertDescription>
            </Alert>
          )}

          <div className="space-y-5">
            <div className="space-y-2">
              <Label className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                Termii API key
              </Label>
              <Input
                type="password"
                autoComplete="off"
                placeholder="Leave blank to keep existing"
                value={termiiKey}
                onChange={(e) => setTermiiKey(e.target.value)}
                className={formInputStyle}
              />
            </div>
            <div className="space-y-2">
              <Label className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                Termii sender ID
              </Label>
              <Input
                value={termiiSender}
                onChange={(e) => setTermiiSender(e.target.value)}
                className={formInputStyle}
              />
            </div>
            <div className="space-y-2">
              <Label className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                WhatsApp API URL
              </Label>
              <Input
                value={whatsappUrl}
                onChange={(e) => setWhatsappUrl(e.target.value)}
                className={formInputStyle}
              />
            </div>
            <div className="space-y-2">
              <Label className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                WhatsApp token
              </Label>
              <Input
                type="password"
                autoComplete="off"
                placeholder="Leave blank to keep existing"
                value={whatsappToken}
                onChange={(e) => setWhatsappToken(e.target.value)}
                className={formInputStyle}
              />
            </div>
            <div className="space-y-2">
              <Label className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                Telegram bot token
              </Label>
              <Input
                type="password"
                autoComplete="off"
                placeholder="Leave blank to keep existing"
                value={telegramToken}
                onChange={(e) => setTelegramToken(e.target.value)}
                className={formInputStyle}
              />
            </div>
            <div className="space-y-2">
              <Label className="text-xs font-semibold tracking-wider uppercase text-muted-foreground">
                Telegram chat ID
              </Label>
              <Input
                value={telegramChatId}
                onChange={(e) => setTelegramChatId(e.target.value)}
                className={formInputStyle}
              />
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3.5 mt-auto pt-6 border-t border-border/40">
            <Button
              type="button"
              variant="secondary"
              onClick={() => setOpen(false)}
              className="h-11 font-semibold tracking-wider uppercase text-xs"
            >
              Cancel
            </Button>
            <Button
              type="submit"
              disabled={loading}
              className="h-11 font-semibold tracking-wider uppercase text-xs"
            >
              {loading && <Loader2 className="size-4 animate-spin" />}
              Save
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
