"use client";

import { useState } from "react";
import {
  Copy,
  Eye,
  EyeOff,
  MessageSquare,
  MessageCircle,
  Send,
} from "lucide-react";
import { authFetch, type CommsCredentialsPublic } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@/components/ui/sheet";
import {
  SettingsSection,
  SettingsLoadState,
  SettingsSaveBar,
} from "./settings-section";
import { settingsResponse, copySetting } from "./settings-api";
import { useSettingsResource } from "./use-settings-resource";
import { useSettingsEdit } from "./settings-change-guard";

type ChannelId = "sms" | "whatsapp" | "telegram";
const CHANNELS = [
  {
    id: "sms",
    label: "SMS",
    icon: MessageSquare,
    description: "Termii credentials and sender identity",
    configured: "termii_configured",
    fields: [
      { key: "termii_sender_id", label: "Sender ID", secret: false },
      { key: "termii_api_key", label: "API key", secret: true },
    ],
  },
  {
    id: "whatsapp",
    label: "WhatsApp",
    icon: MessageCircle,
    description: "API endpoint and access token",
    configured: "whatsapp_configured",
    fields: [
      { key: "whatsapp_api_url", label: "API URL", secret: false },
      { key: "whatsapp_token", label: "Access token", secret: true },
    ],
  },
  {
    id: "telegram",
    label: "Telegram",
    icon: Send,
    description: "Bot credentials and destination chat",
    configured: "telegram_configured",
    fields: [
      { key: "telegram_chat_id", label: "Chat or group ID", secret: false },
      { key: "telegram_bot_token", label: "Bot token", secret: true },
    ],
  },
] as const;
type Channel = (typeof CHANNELS)[number];
async function loadComms(token: string, signal: AbortSignal) {
  const response = await authFetch("/v1/orgs/me/comms", token, { signal });
  if (response.status === 404) return {};
  return settingsResponse<CommsCredentialsPublic>(response);
}

export function CommsPanel({
  token,
  canWrite,
}: {
  token: string;
  canWrite: boolean;
}) {
  const resource = useSettingsResource(token, loadComms);
  const [editing, setEditing] = useState<ChannelId | null>(null);
  const [message, setMessage] = useState("");
  return (
    <SettingsSection
      title="Notifications"
      description="Configure your organization's messaging channels. Stored credentials indicate configuration; they do not confirm that a message has been delivered."
    >
      <SettingsLoadState {...resource} retry={() => void resource.reload()} />
      {message && (
        <p role="status" className="text-sm">
          {message}
        </p>
      )}
      {!resource.loading && !resource.error && (
        <div className="divide-y overflow-hidden rounded-none border">
          {CHANNELS.map((channel) => {
            const Icon = channel.icon;
            const configured = !!resource.data?.[channel.configured];
            return (
              <div
                key={channel.id}
                className="flex flex-wrap items-center justify-between gap-4 p-5"
              >
                <div className="flex items-start gap-3">
                  <Icon
                    aria-hidden
                    className="mt-1 size-5 text-muted-foreground"
                  />
                  <div>
                    <h3 className="text-base font-semibold">{channel.label}</h3>
                    <p className="mt-1 text-sm text-muted-foreground">
                      {channel.description}
                    </p>
                    <p className="mt-2 text-sm">
                      {configured ? "Configured" : "Not configured"}
                    </p>
                  </div>
                </div>
                <Button
                  variant="outline"
                  onClick={() => setEditing(channel.id)}
                >
                  {canWrite
                    ? configured
                      ? "Edit channel"
                      : "Configure"
                    : "View channel"}
                </Button>
              </div>
            );
          })}
        </div>
      )}
      {editing && resource.data && (
        <ChannelEditor
          key={editing}
          channel={CHANNELS.find((channel) => channel.id === editing)!}
          current={resource.data}
          token={token}
          canWrite={canWrite}
          onClose={() => setEditing(null)}
          onSaved={(current) => {
            resource.setData(current);
            setMessage(
              `${CHANNELS.find((channel) => channel.id === editing)!.label} settings saved.`,
            );
            setEditing(null);
          }}
        />
      )}
    </SettingsSection>
  );
}

function ChannelEditor({
  channel,
  current,
  token,
  canWrite,
  onClose,
  onSaved,
}: {
  channel: Channel;
  current: CommsCredentialsPublic;
  token: string;
  canWrite: boolean;
  onClose: () => void;
  onSaved: (current: CommsCredentialsPublic) => void;
}) {
  const defaults = Object.fromEntries(
    channel.fields.map((field) => [
      field.key,
      !field.secret && field.key in current
        ? String(current[field.key as keyof CommsCredentialsPublic] ?? "")
        : "",
    ]),
  );
  const [values, setValues] = useState(defaults);
  const [visible, setVisible] = useState<Record<string, boolean>>({});
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const dirty = JSON.stringify(values) !== JSON.stringify(defaults);
  const request = useSettingsEdit(dirty, saving);
  const save = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!dirty || saving || !canWrite) return;
    const invalid: Record<string, string> = {};
    const configured = current[channel.configured];
    if (!configured)
      channel.fields.forEach((field) => {
        if (!values[field.key]?.trim())
          invalid[field.key] = `Enter ${field.label.toLowerCase()}.`;
      });
    if (
      channel.id === "whatsapp" &&
      values.whatsapp_api_url &&
      !/^https:\/\//i.test(values.whatsapp_api_url.trim())
    )
      invalid.whatsapp_api_url = "Enter an HTTPS API URL.";
    setErrors(invalid);
    if (Object.keys(invalid).length) {
      document.getElementById(`channel-${Object.keys(invalid)[0]}`)?.focus();
      return;
    }
    const body: Record<string, string> = {};
    channel.fields.forEach((field) => {
      const value = values[field.key].trim();
      if (field.secret ? !!value : value !== defaults[field.key])
        body[field.key] = value;
    });
    if (!Object.keys(body).length) return;
    setSaving(true);
    setError(null);
    try {
      const result = await settingsResponse<CommsCredentialsPublic>(
        await authFetch("/v1/orgs/me/comms", token, {
          method: "PUT",
          body: JSON.stringify(body),
        }),
      );
      setValues(defaults);
      onSaved(result);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Could not save channel settings.",
      );
    } finally {
      setSaving(false);
    }
  };
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) request(onClose);
      }}
    >
      <SheetContent className="settings-editor w-full overflow-y-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>{channel.label}</SheetTitle>
          <SheetDescription>
            Blank secret fields keep the stored credentials. Secret values are
            not displayed after saving.
          </SheetDescription>
        </SheetHeader>
        <form onSubmit={save} className="space-y-6 px-6 pb-6">
          <fieldset disabled={!canWrite || saving} className="space-y-5">
            {channel.fields.map((field) => (
              <div key={field.key} className="space-y-2">
                <Label htmlFor={`channel-${field.key}`}>{field.label}</Label>
                <div className="flex gap-2">
                  <Input
                    id={`channel-${field.key}`}
                    type={
                      field.secret && !visible[field.key]
                        ? "password"
                        : field.key === "whatsapp_api_url"
                          ? "url"
                          : "text"
                    }
                    autoComplete="off"
                    value={values[field.key]}
                    placeholder={
                      field.secret && current[channel.configured]
                        ? "Stored · leave blank to keep"
                        : undefined
                    }
                    onChange={(event) =>
                      setValues({ ...values, [field.key]: event.target.value })
                    }
                    aria-invalid={!!errors[field.key]}
                    aria-describedby={`channel-${field.key}-error`}
                    className="font-mono"
                  />
                  {field.secret && (
                    <Button
                      type="button"
                      size="icon"
                      variant="outline"
                      aria-label={`${visible[field.key] ? "Hide" : "Show"} ${field.label.toLowerCase()}`}
                      onClick={() =>
                        setVisible({
                          ...visible,
                          [field.key]: !visible[field.key],
                        })
                      }
                    >
                      {visible[field.key] ? (
                        <EyeOff className="size-4" />
                      ) : (
                        <Eye className="size-4" />
                      )}
                    </Button>
                  )}
                </div>
                <p
                  id={`channel-${field.key}-error`}
                  className="text-sm text-destructive"
                >
                  {errors[field.key]}
                </p>
              </div>
            ))}
          </fieldset>
          {channel.id === "telegram" && current.telegram_webhook_url && (
            <div className="space-y-2 rounded-none border p-4">
              <div className="flex items-center justify-between">
                <h3 className="text-sm font-medium">Telegram webhook URL</h3>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label="Copy Telegram webhook URL"
                  onClick={() =>
                    void copySetting(
                      current.telegram_webhook_url!,
                      "Telegram webhook URL",
                    )
                  }
                >
                  <Copy className="size-4" />
                </Button>
              </div>
              <code className="block break-all text-sm">
                {current.telegram_webhook_url}
              </code>
            </div>
          )}
          {canWrite && (
            <SettingsSaveBar
              dirty={dirty}
              saving={saving}
              error={error}
              onDiscard={() => {
                setValues(defaults);
                setErrors({});
                setError(null);
              }}
            />
          )}
        </form>
      </SheetContent>
    </Sheet>
  );
}
