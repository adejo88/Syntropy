"use client";

import { CheckCircle2, Copy } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
// Button used for Connect to internet

type CredentialsCardProps = {
  title: string;
  description: string;
  username: string;
  password: string;
  restoreToken?: string | null;
  framedPool?: string | null;
  accent?: string;
  /** MikroTik Hotspot login URL from captive redirect (?link-login=) */
  linkLogin?: string | null;
};

export function CredentialsCard({
  title,
  description,
  username,
  password,
  restoreToken,
  framedPool,
  accent = "#0f766e",
  linkLogin,
}: CredentialsCardProps) {
  function copy(text: string, label: string) {
    void import("@/lib/clipboard")
      .then(({ copyToClipboard }) => copyToClipboard(text))
      .then((ok) => {
        if (!ok) return;
        toast.success(`${label} copied`);
      });
  }

  /** Auto-login to MikroTik Hotspot (http-pap) via link-login URL */
  function connectHotspot() {
    if (!linkLogin || !username || !password) return;
    const base = linkLogin.split("?")[0];
    const u = new URL(base, typeof window !== "undefined" ? window.location.origin : "http://10.10.0.1");
    // MikroTik accepts username/password query on /login when http-pap enabled
    const target = `${u.origin}${u.pathname}?username=${encodeURIComponent(username)}&password=${encodeURIComponent(password)}`;
    window.location.assign(target);
  }

  return (
    <div className="rounded-xl border border-zinc-200 bg-white p-4 shadow-sm">
      <div className="flex items-start gap-2">
        <CheckCircle2
          className="mt-0.5 size-5 shrink-0"
          style={{ color: accent }}
          aria-hidden
        />
        <div>
          <h2 className="text-base font-bold text-zinc-900">{title}</h2>
          <p className="mt-0.5 text-sm text-zinc-600">{description}</p>
        </div>
      </div>

      {linkLogin && username && password ? (
        <Button
          type="button"
          className="mt-4 h-12 w-full rounded-xl text-base font-bold text-white"
          style={{ backgroundColor: accent }}
          onClick={connectHotspot}
        >
          Connect to internet
        </Button>
      ) : null}

      <div className="mt-4 space-y-3">
        <CredRow
          label="Username"
          value={username}
          onCopy={() => copy(username, "Username")}
          accent={accent}
        />
        <CredRow
          label="Password"
          value={password}
          onCopy={() => copy(password, "Password")}
          accent={accent}
        />
        {framedPool ? (
          <CredRow
            label="Framed pool"
            value={framedPool}
            onCopy={() => copy(framedPool, "Framed pool")}
            accent={accent}
          />
        ) : null}
        {restoreToken ? (
          <CredRow
            label="Restore token"
            value={restoreToken}
            onCopy={() => copy(restoreToken, "Restore token")}
            accent={accent}
          />
        ) : null}
      </div>
    </div>
  );
}

function CredRow({
  label,
  value,
  onCopy,
  accent,
}: {
  label: string;
  value: string;
  onCopy: () => void;
  accent: string;
}) {
  return (
    <div className="space-y-1">
      <p className="text-xs font-semibold uppercase tracking-wide text-zinc-500">
        {label}
      </p>
      <div className="flex items-center gap-2">
        <code className="min-w-0 flex-1 break-all rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2.5 font-mono text-sm text-zinc-900">
          {value}
        </code>
        <Button
          type="button"
          variant="outline"
          size="icon-lg"
          className="shrink-0 border-zinc-300 bg-white"
          style={{ color: accent }}
          onClick={onCopy}
          aria-label={`Copy ${label}`}
        >
          <Copy className="size-4" />
        </Button>
      </div>
    </div>
  );
}
