"use client";

import { useEffect, useRef } from "react";
import { CheckCircle2, Copy } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";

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
  autoConnect?: boolean;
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
  autoConnect,
}: CredentialsCardProps) {
  function copy(text: string, label: string) {
    void import("@/lib/clipboard")
      .then(({ copyToClipboard }) => copyToClipboard(text))
      .then((ok) => {
        if (!ok) return;
        toast.success(`${label} copied`);
      });
  }

  const autoOnce = useRef(false);

  /** Auto-login to MikroTik Hotspot (http-pap) via link-login URL */
  function connectHotspot() {
    if (!linkLogin || !username || !password) return;
    if (!allowedHotspotLogin(linkLogin)) {
      toast.error("Hotspot login URL is not allowed");
      return;
    }
    const base = linkLogin.split("?")[0];
    const u = new URL(
      base,
      typeof window !== "undefined" ? window.location.origin : "http://10.10.0.1",
    );
    const form = document.createElement("form");
    form.method = "POST";
    form.action = `${u.origin}${u.pathname}`;
    form.style.display = "none";
    const user = document.createElement("input");
    user.name = "username";
    user.value = username;
    const pass = document.createElement("input");
    pass.name = "password";
    pass.value = password;
    form.append(user, pass);
    document.body.appendChild(form);
    form.submit();
  }

  useEffect(() => {
    if (!autoConnect || autoOnce.current) return;
    if (!linkLogin || !username || !password) return;
    autoOnce.current = true;
    const t = window.setTimeout(() => connectHotspot(), 400);
    return () => window.clearTimeout(t);
  }, [autoConnect, linkLogin, username, password]);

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

export function allowedHotspotLogin(raw: string): boolean {
  try {
    const u = new URL(raw, "http://10.10.0.1");
    if (u.protocol !== "http:" && u.protocol !== "https:") return false;
    const host = u.hostname.toLowerCase();
    if (host === "login.hotspot" || host === "hotspot.local") return true;
    const parts = host.split(".").map(Number);
    if (parts.length !== 4 || parts.some((n) => Number.isNaN(n))) return false;
    const [a, b] = parts;
    if (a === 10) return true;
    if (a === 192 && b === 168) return true;
    if (a === 172 && b >= 16 && b <= 31) return true;
    if (a === 127) return true;
    return false;
  } catch {
    return false;
  }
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
