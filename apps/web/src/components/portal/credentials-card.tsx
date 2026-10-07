"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import {
  Activity,
  ArrowRight,
  Check,
  Copy,
  KeyRound,
  Radio,
  User,
  Wifi,
} from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import {
  allowedHotspotLogin,
  buildHotspotConnectHref,
  resolveHotspotLogin,
} from "@/lib/hotspot-login";
import { cn } from "@/lib/utils";

const NO_HOSTS: readonly string[] = [];

function autoLoginKey(target: string, username: string): string {
  if (typeof window === "undefined") return "";
  // Key on WHAT is being attempted: a path-only key suppressed every improved
  // retry within the same tab (device-verified 2026-10-05 — the bench phone
  // sat on /p/<slug> all session and new credentials never auto-fired).
  return `syntropy_hs_login_${window.location.pathname}_${target}_${username}`;
}

function autoLoginAlreadyAttempted(target: string, username: string): boolean {
  const key = autoLoginKey(target, username);
  if (!key) return false;
  try {
    return sessionStorage.getItem(key) === "1";
  } catch {
    return false;
  }
}

function markAutoLoginAttempted(target: string, username: string) {
  const key = autoLoginKey(target, username);
  if (!key) return;
  try {
    sessionStorage.setItem(key, "1");
  } catch {
    /* private mode */
  }
}

/**
 * Hand the phone to the router-hosted connect page.
 *
 * HTTPS Gate cannot POST to the NAS HTTP /login (mixed content, silent
 * failure → "session restored", no internet). Top-level navigation to
 * http://{nas}/connect.html is allowed; that page same-origin POSTs PAP.
 */
export function submitHotspotLogin(
  target: string,
  username: string,
  password: string,
  dstOverride?: string | null,
  slug?: string,
) {
  if (typeof window === "undefined") return;
  const href = buildHotspotConnectHref({
    target,
    username,
    password,
    dst: dstOverride,
    portalOrigin: window.location.origin,
    slug,
  });
  try {
    window.location.replace(href);
  } catch {
    window.location.href = href;
  }
}

type CredentialsCardProps = {
  title?: string;
  description?: string;
  username: string;
  password: string;
  restoreToken?: string | null;
  framedPool?: string | null;
  accent?: string;
  /** MikroTik Hotspot login URL from captive redirect (?link-login=) */
  linkLogin?: string | null;
  /** First-party hosts from the router (dns-name, login base URL). */
  loginHosts?: readonly string[] | null;
  /** Trusted NAS login URL when the query param is missing or not allowed. */
  fallbackLogin?: string | null;
  /** Post-login landing page carried from the captive redirect (?dst=). */
  dst?: string | null;
  autoConnect?: boolean;
  slug?: string;
  mac?: string;
  /** Fired when the browser is sent to the router login page. */
  onConnect?: () => void;
};

export function CredentialsCard({
  title = "You’re Ready to Connect",
  description = "Your Wi‑Fi session is active. Tap Connect below or enter these credentials on the login screen.",
  username,
  password,
  restoreToken,
  framedPool,
  accent = "#18181b",
  linkLogin,
  loginHosts,
  fallbackLogin,
  dst,
  autoConnect = true,
  slug,
  mac,
  onConnect,
}: CredentialsCardProps) {
  const extraHosts = loginHosts ?? NO_HOSTS;
  const loginURL = resolveHotspotLogin(linkLogin, extraHosts, fallbackLogin);
  const [copiedField, setCopiedField] = useState<string | null>(null);
  const [countdown, setCountdown] = useState(3);
  const autoOnce = useRef(false);
  const onConnectRef = useRef(onConnect);
  onConnectRef.current = onConnect;

  function copy(text: string, label: string) {
    void import("@/lib/clipboard")
      .then(({ copyToClipboard }) => copyToClipboard(text))
      .then((ok) => {
        if (!ok) return;
        setCopiedField(label);
        toast.success(`${label} copied to clipboard`);
        setTimeout(() => setCopiedField(null), 2000);
      });
  }

  function onConnectClick() {
    if (!username || !password) return;
    if (!loginURL) {
      toast.error("Hotspot login URL is not available");
      return;
    }
    try { sessionStorage.removeItem(autoLoginKey(loginURL, username)); } catch { /* private mode */ }
    markAutoLoginAttempted(loginURL, username);
    onConnectRef.current?.();
    submitHotspotLogin(loginURL, username, password, dst);
  }

  useEffect(() => {
    if (!autoConnect || autoOnce.current) return;
    if (!loginURL || !username || !password) return;
    if (autoLoginAlreadyAttempted(loginURL, username)) {
      autoOnce.current = true;
      setCountdown(0);
      return;
    }

    const interval = setInterval(() => {
      setCountdown((prev) => {
        if (prev <= 1) {
          clearInterval(interval);
          if (!autoOnce.current) {
            autoOnce.current = true;
            markAutoLoginAttempted(loginURL, username);
            onConnectRef.current?.();
            submitHotspotLogin(loginURL, username, password, dst);
          }
          return 0;
        }
        return prev - 1;
      });
    }, 1000);

    return () => clearInterval(interval);
  }, [autoConnect, loginURL, username, password, dst]);

  return (
    <div className="overflow-hidden rounded-none border border-border bg-card p-5 sm:p-6 shadow-xs space-y-4">
      {/* Header */}
      <div className="flex items-start gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-none border border-border bg-muted/60 text-foreground shadow-2xs">
          <Wifi className="size-5" />
        </span>
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <h2 className="text-sm sm:text-base font-bold uppercase tracking-wider text-foreground">{title}</h2>
            <span className="inline-flex items-center gap-1 rounded-none border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 text-[9px] font-bold uppercase tracking-widest text-emerald-400">
              Active
            </span>
          </div>
          <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
            {description}
          </p>
        </div>
      </div>

      {/* Auto-Connect CTA Button */}
      {username && password && !loginURL && (
        <div
          role="alert"
          className="rounded-none border border-amber-500/30 bg-amber-500/10 p-3 text-xs font-semibold text-amber-400"
        >
          We could not reach the router login page automatically. Open any
          website — the Wi-Fi sign-in page will appear — then enter the
          credentials below to start your session.
        </div>
      )}
      {loginURL && username && password && (
        <div className="pt-1">
          <Button
            type="button"
            className="h-11 w-full rounded-none bg-primary text-primary-foreground hover:bg-primary/90 text-xs font-bold uppercase tracking-widest shadow-xs transition-colors flex items-center justify-center gap-2"
            onClick={onConnectClick}
          >
            <span>Connect to Wi-Fi</span>
            <ArrowRight className="size-4" />
          </Button>
          {autoConnect && countdown > 0 && (
            <p className="mt-1.5 text-center text-[11px] font-mono text-muted-foreground">
              Auto-submitting credentials in {countdown}s…
            </p>
          )}
        </div>
      )}

      {/* Credentials Details Box */}
      <div className="space-y-3 rounded-none border border-border bg-muted/40 p-4">
        <CredRow
          icon={<User className="size-3.5 text-muted-foreground" />}
          label="Username"
          value={username}
          copied={copiedField === "Username"}
          onCopy={() => copy(username, "Username")}
          accent={accent}
        />
        <CredRow
          icon={<KeyRound className="size-3.5 text-muted-foreground" />}
          label="Password"
          value={password}
          copied={copiedField === "Password"}
          onCopy={() => copy(password, "Password")}
          accent={accent}
        />
        {framedPool && (
          <CredRow
            icon={<Radio className="size-3.5 text-muted-foreground" />}
            label="Framed Pool"
            value={framedPool}
            copied={copiedField === "Framed Pool"}
            onCopy={() => copy(framedPool, "Framed Pool")}
            accent={accent}
          />
        )}
        {restoreToken && (
          <CredRow
            icon={<KeyRound className="size-3.5 text-muted-foreground" />}
            label="Restore Token"
            value={restoreToken}
            copied={copiedField === "Restore Token"}
            onCopy={() => copy(restoreToken, "Restore Token")}
            accent={accent}
          />
        )}
      </div>

      {slug && (
        <div className="pt-2 border-t border-border text-center">
          <Link
            href={`/p/${encodeURIComponent(slug)}/stats?${new URLSearchParams({
              ...(mac ? { mac } : {}),
              ...(restoreToken ? { token: restoreToken } : {}),
            }).toString()}`}
            className="inline-flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-foreground hover:underline transition-colors"
          >
            <Activity className="size-3.5" />
            <span>View Live Data & Session Stats &rarr;</span>
          </Link>
        </div>
      )}

      <p className="text-center text-[11px] text-muted-foreground">
        If Wi-Fi does not start, tap Connect again. Keep this page until the
        router confirms you are online.
      </p>
    </div>
  );
}

export { allowedHotspotLogin };

function CredRow({
  icon,
  label,
  value,
  copied,
  onCopy,
}: {
  icon: React.ReactNode;
  label: string;
  value: string;
  copied: boolean;
  onCopy: () => void;
  accent: string;
}) {
  return (
    <div className="flex items-center justify-between gap-2">
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-1 text-[10px] font-bold uppercase tracking-widest text-muted-foreground">
          {icon}
          <span>{label}</span>
        </div>
        <code className="mt-0.5 block truncate font-mono text-sm font-bold text-foreground">
          {value}
        </code>
      </div>
      <button
        type="button"
        onClick={onCopy}
        className={cn(
          "inline-flex h-8 items-center gap-1 rounded-none border border-border px-3 text-xs font-bold uppercase tracking-wider shadow-2xs transition-colors",
          copied
            ? "border-emerald-500 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400"
            : "bg-card text-foreground hover:bg-muted/40",
        )}
      >
        {copied ? (
          <>
            <Check className="size-3.5 text-emerald-700 dark:text-emerald-400" />
            <span>Copied</span>
          </>
        ) : (
          <>
            <Copy className="size-3.5 text-muted-foreground" />
            <span>Copy</span>
          </>
        )}
      </button>
    </div>
  );
}
