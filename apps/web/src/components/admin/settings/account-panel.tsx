"use client";

import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { ShieldCheck, ShieldOff } from "lucide-react";
import { toast } from "sonner";
import { authFetch } from "@/lib/api";
import { generateQrSvg } from "@/lib/qr-svg";
import {
  changePasswordSchema,
  profileSchema,
  type ChangePasswordValues,
  type ProfileValues,
} from "@/lib/validation/settings";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent } from "@/components/ui/card";
import {
  SettingsSection,
  SettingsLoadState,
  SettingsSaveBar,
} from "./settings-section";
import { settingsResponse, copySetting } from "./settings-api";
import { useSettingsResource } from "./use-settings-resource";

type Profile = {
  id: string;
  email: string;
  display_name?: string | null;
  mfa_enabled: boolean;
  created_at: string;
  last_login_at?: string | null;
};

type MfaStatus = { enabled: boolean; pending: boolean };

type Session = {
  id: string;
  created_at: string;
  expires_at: string;
  current: boolean;
};

async function loadProfile(token: string, signal: AbortSignal) {
  return settingsResponse<Profile>(await authFetch("/v1/me", token, { signal }));
}

async function loadMfa(token: string, signal: AbortSignal) {
  return settingsResponse<MfaStatus>(
    await authFetch("/v1/me/mfa", token, { signal }),
  );
}

async function loadSessions(token: string, signal: AbortSignal) {
  const result = await settingsResponse<{ items: Session[] }>(
    await authFetch("/v1/me/sessions", token, { signal }),
  );
  return result.items ?? [];
}

function formatWhen(value: string | null | undefined): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleString([], {
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function AccountPanel({ token }: { token: string }) {
  return (
    <div className="space-y-10">
      <ProfileSection token={token} />
      <PasswordSection token={token} />
      <MfaSection token={token} />
      <SessionsSection token={token} />
    </div>
  );
}

function ProfileSection({ token }: { token: string }) {
  const resource = useSettingsResource(token, loadProfile);
  return (
    <SettingsSection title="Your account">
      <SettingsLoadState {...resource} retry={() => void resource.reload()} />
      {resource.data && !resource.loading && !resource.error && (
        <ProfileForm
          token={token}
          profile={resource.data}
          onSaved={(next) => {
            resource.setData(next);
            toast.success("Account updated");
          }}
        />
      )}
    </SettingsSection>
  );
}

function ProfileForm({
  token,
  profile,
  onSaved,
}: {
  token: string;
  profile: Profile;
  onSaved: (profile: Profile) => void;
}) {
  const form = useForm<ProfileValues>({
    resolver: zodResolver(profileSchema),
    mode: "onBlur",
    defaultValues: {
      display_name: profile.display_name ?? "",
      email: profile.email,
      current_password: "",
    },
  });
  const [error, setError] = useState<string | null>(null);
  const emailChanged =
    form.watch("email").trim().toLowerCase() !== profile.email.toLowerCase();
  return (
    <form
      onSubmit={form.handleSubmit(async (values) => {
        setError(null);
        try {
          const next = await settingsResponse<Profile>(
            await authFetch("/v1/me", token, {
              method: "PATCH",
              body: JSON.stringify({
                display_name: values.display_name,
                email: values.email,
                current_password: emailChanged
                  ? values.current_password
                  : undefined,
              }),
            }),
          );
          form.reset({
            display_name: next.display_name ?? "",
            email: next.email,
            current_password: "",
          });
          onSaved(next);
        } catch (err) {
          setError(err instanceof Error ? err.message : "Could not update your account.");
        }
      })}
      className="max-w-lg space-y-6"
    >
      <Card className="shadow-none">
        <CardContent className="space-y-5">
          <div className="space-y-2">
            <Label htmlFor="display-name">Display name</Label>
            <Input
              id="display-name"
              autoComplete="name"
              {...form.register("display_name")}
            />
            <p className="text-sm text-destructive">
              {form.formState.errors.display_name?.message}
            </p>
          </div>
          <div className="space-y-2">
            <Label htmlFor="account-email">Email</Label>
            <Input
              id="account-email"
              type="email"
              autoComplete="email"
              {...form.register("email")}
            />
            <p className="text-sm text-muted-foreground">
              Changing your email requires your current password.
            </p>
            <p className="text-sm text-destructive">
              {form.formState.errors.email?.message}
            </p>
          </div>
          {emailChanged && (
            <div className="space-y-2">
              <Label htmlFor="email-password">Current password</Label>
              <Input
                id="email-password"
                type="password"
                autoComplete="current-password"
                {...form.register("current_password")}
              />
            </div>
          )}
        </CardContent>
      </Card>
      <SettingsSaveBar
        label="Save account"
        dirty={form.formState.isDirty}
        saving={form.formState.isSubmitting}
        error={error}
        onDiscard={() => {
          form.reset();
          setError(null);
        }}
      />
    </form>
  );
}

function PasswordSection({ token }: { token: string }) {
  const form = useForm<ChangePasswordValues>({
    resolver: zodResolver(changePasswordSchema),
    mode: "onBlur",
    defaultValues: { current_password: "", new_password: "", confirm: "" },
  });
  const [error, setError] = useState<string | null>(null);
  return (
    <SettingsSection
      title="Password"
      description="Choose a new password. Other signed-in sessions are signed out, except this one."
    >
      <form
        onSubmit={form.handleSubmit(async (values) => {
          setError(null);
          try {
            await settingsResponse(
              await authFetch("/v1/me/password", token, {
                method: "POST",
                body: JSON.stringify({
                  current_password: values.current_password,
                  new_password: values.new_password,
                }),
              }),
            );
            form.reset();
            toast.success("Password changed");
          } catch (err) {
            setError(err instanceof Error ? err.message : "Could not change your password.");
          }
        })}
        className="max-w-lg space-y-6"
      >
        <Card className="shadow-none">
          <CardContent className="space-y-5">
            <div className="space-y-2">
              <Label htmlFor="current-password">Current password</Label>
              <Input
                id="current-password"
                type="password"
                autoComplete="current-password"
                {...form.register("current_password")}
              />
              <p className="text-sm text-destructive">
                {form.formState.errors.current_password?.message}
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="new-password">New password</Label>
              <Input
                id="new-password"
                type="password"
                autoComplete="new-password"
                {...form.register("new_password")}
              />
              <p className="text-sm text-muted-foreground">
                At least 10 characters.
              </p>
              <p className="text-sm text-destructive">
                {form.formState.errors.new_password?.message}
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="confirm-password">Confirm new password</Label>
              <Input
                id="confirm-password"
                type="password"
                autoComplete="new-password"
                {...form.register("confirm")}
              />
              <p className="text-sm text-destructive">
                {form.formState.errors.confirm?.message}
              </p>
            </div>
          </CardContent>
        </Card>
        <SettingsSaveBar
          label="Change password"
          dirty={form.formState.isDirty}
          saving={form.formState.isSubmitting}
          error={error}
          onDiscard={() => {
            form.reset();
            setError(null);
          }}
        />
      </form>
    </SettingsSection>
  );
}

function MfaSection({ token }: { token: string }) {
  const resource = useSettingsResource(token, loadMfa);
  const [enrol, setEnrol] = useState<{ secret: string; otpauth_uri: string } | null>(null);
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const status = resource.data;

  const start = async () => {
    setBusy(true);
    setError(null);
    try {
      const next = await settingsResponse<{ secret: string; otpauth_uri: string }>(
        await authFetch("/v1/me/mfa/enroll", token, { method: "POST" }),
      );
      setEnrol(next);
      setCode("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not start MFA setup.");
    } finally {
      setBusy(false);
    }
  };

  const submit = async (enabled: boolean) => {
    if (!code.trim()) return;
    setBusy(true);
    setError(null);
    try {
      await settingsResponse(
        await authFetch(enabled ? "/v1/me/mfa/disable" : "/v1/me/mfa/confirm", token, {
          method: "POST",
          body: JSON.stringify({ code }),
        }),
      );
      toast.success(enabled ? "Two-step sign-in turned off" : "Two-step sign-in is on");
      setEnrol(null);
      setCode("");
      await resource.reload();
    } catch (err) {
      setError(err instanceof Error ? err.message : "That code did not work.");
    } finally {
      setBusy(false);
    }
  };

  const qr = enrol
    ? `data:image/svg+xml;utf8,${encodeURIComponent(
        generateQrSvg(enrol.otpauth_uri, {
          size: 192,
          title: "Authenticator QR code",
        }),
      )}`
    : "";

  return (
    <SettingsSection
      title="Two-step sign-in"
      description="When this is on, signing in also needs a code from your authenticator app."
    >
      <SettingsLoadState {...resource} retry={() => void resource.reload()} />
      {status && !resource.loading && !resource.error && (
        <div className="max-w-lg space-y-4">
          <div className="flex items-center gap-2">
            {status.enabled ? (
              <Badge>
                <ShieldCheck className="size-3" aria-hidden /> On
              </Badge>
            ) : (
              <Badge variant="outline">
                <ShieldOff className="size-3" aria-hidden /> Off
              </Badge>
            )}
          </div>
          {!status.enabled && !enrol && (
            <Button type="button" onClick={() => void start()} disabled={busy} aria-busy={busy}>
              {status.pending ? "Restart setup" : "Set up authenticator"}
            </Button>
          )}
          {enrol && (
            <div className="space-y-3">
              <p className="text-sm">
                Scan this with your authenticator app, or type the key by hand.
              </p>
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={qr}
                alt="QR code for your authenticator app"
                width={192}
                height={192}
                className="border bg-white"
              />
              <div className="flex items-start gap-2">
                <p className="break-all font-mono text-xs" aria-label="Setup key">
                  {enrol.secret}
                </p>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={() => void copySetting(enrol.secret, "Setup key")}
                >
                  Copy key
                </Button>
              </div>
            </div>
          )}
          {(enrol || status.enabled) && (
            <div className="space-y-2">
              <Label htmlFor="account-mfa-code">
                {status.enabled ? "Current code (to turn it off)" : "Code from the app"}
              </Label>
              <div className="flex gap-2">
                <Input
                  id="account-mfa-code"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  maxLength={8}
                  value={code}
                  onChange={(e) => setCode(e.target.value)}
                  className="max-w-40"
                />
                <Button
                  type="button"
                  variant={status.enabled ? "destructive" : "default"}
                  disabled={busy || !code.trim()}
                  onClick={() => void submit(status.enabled)}
                >
                  {status.enabled ? "Turn off" : "Turn on"}
                </Button>
              </div>
            </div>
          )}
          {error && (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          )}
        </div>
      )}
    </SettingsSection>
  );
}

function SessionsSection({ token }: { token: string }) {
  const resource = useSettingsResource(token, loadSessions);
  const [busy, setBusy] = useState<string | null>(null);

  const revoke = async (id: string | "others") => {
    setBusy(id);
    try {
      if (id === "others") {
        const result = await settingsResponse<{ revoked: number }>(
          await authFetch("/v1/me/sessions/revoke-others", token, { method: "POST" }),
        );
        toast.success(
          result.revoked === 1
            ? "Signed out 1 other session"
            : `Signed out ${result.revoked} other sessions`,
        );
      } else {
        await settingsResponse(
          await authFetch(`/v1/me/sessions/${id}`, token, { method: "DELETE" }),
        );
        toast.success("Session signed out");
      }
      await resource.reload();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Could not sign out that session.");
    } finally {
      setBusy(null);
    }
  };

  const sessions = resource.data ?? [];
  const others = sessions.filter((s) => !s.current).length;

  return (
    <SettingsSection
      title="Signed-in sessions"
      description="Each session is a device or browser that can stay signed in. You can sign others out without affecting this one."
    >
      <SettingsLoadState {...resource} retry={() => void resource.reload()} />
      {!resource.loading && !resource.error && (
        <div className="space-y-4">
          {sessions.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              No other sessions are recorded. This sign-in is held in this
              browser until you sign out.
            </p>
          ) : (
            <ul className="divide-y rounded-none border">
              {sessions.map((session) => (
                <li
                  key={session.id}
                  className="flex flex-wrap items-center justify-between gap-3 p-4"
                >
                  <div>
                    <p className="text-sm font-medium">
                      {session.current ? "This session" : "Other session"}
                    </p>
                    <p className="text-sm text-muted-foreground">
                      Started {formatWhen(session.created_at)} · expires{" "}
                      {formatWhen(session.expires_at)}
                    </p>
                  </div>
                  {!session.current && (
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      disabled={busy !== null}
                      onClick={() => void revoke(session.id)}
                    >
                      Sign out
                    </Button>
                  )}
                </li>
              ))}
            </ul>
          )}
          {others > 0 && (
            <Button
              type="button"
              variant="outline"
              disabled={busy !== null}
              onClick={() => void revoke("others")}
            >
              Sign out all other sessions
            </Button>
          )}
        </div>
      )}
    </SettingsSection>
  );
}
