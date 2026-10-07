"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import {
  Activity,
  ArrowRight,
  Check,
  ChevronDown,
  Copy,
  KeyRound,
  Loader2,
  User,
  Wifi,
  X,
} from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { fetchCaptiveState } from "@/lib/api";
import type { CaptiveState } from "@/lib/validation/captive";
import {
  buildHotspotConnectHref,
  resolveHotspotLogin,
} from "@/lib/hotspot-login";
import { formatBytes, formatDuration } from "@/lib/api";
import { trackPortalEvent } from "@/lib/portal-telemetry";
import { cn } from "@/lib/utils";

const NO_HOSTS: readonly string[] = [];

export type ActivationPhase = "preparing" | "ready" | "timeout";

type ActivationCardProps = {
  slug: string;
  mac?: string;
  ip?: string;
  phase: ActivationPhase;
  username?: string;
  password?: string;
  restoreToken?: string | null;
  restored?: boolean;
  /** Redeem success timestamp — for activation_ready / online_confirmed timing. */
  redeemedAt?: number;
  onRetry: () => void;
  linkLogin?: string | null;
  dst?: string | null;
  loginHosts?: readonly string[] | null;
  fallbackLogin?: string | null;
  accent?: string;
};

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

export function ActivationCard({
  slug,
  mac,
  ip,
  phase,
  username,
  password,
  restoreToken,
  restored,
  redeemedAt,
  onRetry,
  linkLogin,
  dst,
  loginHosts,
  fallbackLogin,
  accent = "#18181b",
}: ActivationCardProps) {
  const extraHosts = loginHosts ?? NO_HOSTS;
  const loginURL = resolveHotspotLogin(linkLogin, extraHosts, fallbackLogin);
  const canConnect = phase === "ready" && Boolean(username && password && loginURL);

  const alreadyAttempted = Boolean(username && loginURL && autoLoginAlreadyAttempted(loginURL, username));
  const [connecting, setConnecting] = useState(false);
  const [online, setOnline] = useState<CaptiveState | null>(null);
  const [showManual, setShowManual] = useState(false);
  const [copiedField, setCopiedField] = useState<string | null>(null);
  const autoOnce = useRef(false);
  const readyTracked = useRef(false);
  const onlineTracked = useRef(false);

  useEffect(() => {
    if (phase === "ready") {
      if (!readyTracked.current) {
        readyTracked.current = true;
        trackPortalEvent("activation_ready", {
          slug,
          ms: redeemedAt ? Date.now() - redeemedAt : null,
          restored: Boolean(restored),
        });
      }
      return;
    }
    if (phase === "timeout") {
      trackPortalEvent("activation_timeout", {
        slug,
        ms: redeemedAt ? Date.now() - redeemedAt : null,
      });
    }
  }, [phase, slug, redeemedAt, restored]);

  // Best-effort "you're online" confirmation — only from a real captive probe.
  useEffect(() => {
    if (phase !== "ready" || online) return;
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout>;
    const probe = async () => {
      try {
        const state = await fetchCaptiveState(slug, mac || undefined, ip || undefined);
        if (cancelled) return;
        if (state.captive === false) {
          setOnline(state);
          if (!onlineTracked.current) {
            onlineTracked.current = true;
            trackPortalEvent("online_confirmed", {
              slug,
              ms: redeemedAt ? Date.now() - redeemedAt : null,
            });
          }
        }
      } catch {
        /* probe is best-effort */
      }
      if (!cancelled) timer = setTimeout(probe, 4000);
    };
    void probe();
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [phase, slug, mac, ip, online, redeemedAt]);

  // Immediate auto-connect on fresh credentials. A failed login sends the phone back
  // here with the same restore token; do not navigate again or the portal
  // and the router login page bounce forever.
  useEffect(() => {
    if (!canConnect || online || autoOnce.current || alreadyAttempted) return;
    autoOnce.current = true;
    setConnecting(true);
    connect("auto");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [canConnect, online, alreadyAttempted]);

  function connect(via: "auto" | "manual") {
    if (!username || !password || !loginURL) return;
    setConnecting(true);
    // Reset connecting state after 8s fallback in case navigation is delayed or cancelled
    setTimeout(() => setConnecting(false), 8000);
    trackPortalEvent("connect_tapped", { slug, via });
    markAutoLoginAttempted(loginURL, username);
    const href = buildHotspotConnectHref({
      target: loginURL,
      username,
      password,
      dst,
      portalOrigin: window.location.origin,
      slug,
    });
    try {
      window.location.replace(href);
    } catch {
      window.location.href = href;
    }
  }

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

  if (online) {
    const parts: string[] = [];
    const secs = online["seconds-remaining"];
    if (secs != null) parts.push(`${formatDuration(secs)} left`);
    const bytes = online["bytes-remaining"];
    if (bytes != null) parts.push(`${formatBytes(bytes)} data left`);
    return (
      <div
        role="status"
        className="overflow-hidden rounded-none border border-emerald-500/40 bg-card p-6 shadow-xs space-y-3 text-center"
      >
        <span className="mx-auto flex size-14 items-center justify-center rounded-full bg-emerald-500/15">
          <Check className="size-7 text-emerald-600 dark:text-emerald-400" aria-hidden />
        </span>
        <h2 className="text-lg font-bold uppercase tracking-wider text-foreground">
          You&apos;re online
        </h2>
        <p className="text-sm text-muted-foreground">
          {parts.length > 0 ? `Enjoy — ${parts.join(" · ")}.` : "Enjoy your Wi‑Fi."}
        </p>
        {typeof navigator !== "undefined" &&
          (/iPhone|iPad|Macintosh/i.test(navigator.userAgent) ||
            /CaptiveNetworkSupport/i.test(navigator.userAgent)) && (
          <div className="rounded-none border border-emerald-500/30 bg-emerald-500/10 p-2.5 text-xs font-semibold text-emerald-700 dark:text-emerald-400">
            iPhone / iPad: Tap <strong>Done</strong> in the top-right corner to close this window.
          </div>
        )}
        <div className="flex flex-col items-center gap-3 pt-1">
          <button
            type="button"
            onClick={() => {
              try {
                window.open("", "_self");
                window.close();
              } catch {}
            }}
            className="inline-flex min-h-11 items-center justify-center gap-1.5 text-xs font-bold uppercase tracking-widest text-emerald-700 dark:text-emerald-400 underline underline-offset-4"
          >
            Done &mdash; Close Window
          </button>
          <Link
            href={`/p/${encodeURIComponent(slug)}/stats${window.location.search || ""}`}
            className="inline-flex min-h-11 items-center gap-1.5 text-xs font-bold uppercase tracking-widest text-muted-foreground hover:text-foreground underline underline-offset-4"
          >
            <Activity className="size-3.5" aria-hidden />
            <span>View data &amp; session stats</span>
          </Link>
        </div>
      </div>
    );
  }

  return (
    <div
      role="status"
      aria-live="polite"
      className="overflow-hidden rounded-none border border-border bg-card p-5 sm:p-6 shadow-xs space-y-5"
    >
      <div className="flex items-center gap-3">
        <span
          className="flex size-10 shrink-0 items-center justify-center rounded-none border border-border bg-muted/60"
          style={{ color: accent }}
        >
          <Wifi className="size-5" aria-hidden />
        </span>
        <div>
          <h2 className="text-base font-bold uppercase tracking-wider text-foreground">
            {restored ? "Session restored" : "You’re in"}
          </h2>
          <p className="text-[13px] text-muted-foreground">
            {phase === "preparing"
              ? "Setting up your session. Keep this page open."
              : phase === "timeout"
                ? "Still activating your session. This can take a few seconds."
                : "One tap and you’re on the Wi‑Fi."}
          </p>
        </div>
      </div>

      {/* Three visible stages */}
      <ol className="space-y-2.5">
        <Stage done label="Code verified" />
        <Stage
          done={phase === "ready"}
          active={phase === "preparing"}
          failed={phase === "timeout"}
          label="Preparing your session"
        />
        <Stage
          active={phase === "ready"}
          label="Connecting you to Wi‑Fi"
        />
      </ol>

      {phase === "timeout" && (
        <div className="space-y-2">
          <Button
            type="button"
            onClick={onRetry}
            className="h-12 w-full rounded-none bg-primary text-primary-foreground text-sm font-bold uppercase tracking-widest"
          >
            Try again
          </Button>
          <p className="text-[13px] text-muted-foreground">
            If it doesn&apos;t start, the attendant can help.
          </p>
        </div>
      )}

      {phase === "ready" && (
        <div className="space-y-3">
          {canConnect ? (
            <>
              {connecting ? (
                <div className="space-y-3">
                  <Button
                    type="button"
                    disabled
                    className="h-12 w-full rounded-none bg-primary text-primary-foreground text-sm font-bold uppercase tracking-widest flex items-center justify-center gap-2"
                  >
                    <Loader2 className="size-4 animate-spin" aria-hidden />
                    <span>Connecting to Wi‑Fi...</span>
                  </Button>
                  <p className="text-[13px] text-muted-foreground text-center animate-pulse">
                    Starting your session on this router.
                  </p>
                </div>
              ) : (
                <>
                  <Button
                    type="button"
                    onClick={() => connect("manual")}
                    className="h-12 w-full rounded-none bg-primary text-primary-foreground text-sm font-bold uppercase tracking-widest flex items-center justify-center gap-2"
                  >
                    <span>Connect now</span>
                    <ArrowRight className="size-4" aria-hidden />
                  </Button>
                  {alreadyAttempted && (
                    <p className="text-[13px] text-muted-foreground text-center">
                      If your Wi‑Fi didn&apos;t start automatically, tap Connect now.
                    </p>
                  )}
                </>
              )}
            </>
          ) : (
            <div
              className="rounded-none border border-amber-500/30 bg-amber-500/10 p-3.5 text-[13px] font-medium text-amber-700 dark:text-amber-400"
              role="alert"
            >
              We couldn&apos;t reach the router login page from here. Open any
              website — the Wi‑Fi sign-in page will appear — then use the
              credentials below.
            </div>
          )}

          {/* Manual fallback, collapsed by default */}
          <div className="border-t border-border pt-3">
            {!showManual ? (
              <button
                type="button"
                onClick={() => setShowManual(true)}
                aria-expanded={false}
                className="inline-flex min-h-11 items-center gap-1.5 text-[13px] font-semibold text-muted-foreground hover:text-foreground transition-colors"
              >
                <ChevronDown className="size-4" aria-hidden />
                <span>Wi‑Fi doesn&apos;t start? Enter these manually</span>
              </button>
            ) : (
              <div className="space-y-3">
                <button
                  type="button"
                  onClick={() => setShowManual(false)}
                  aria-expanded
                  className="inline-flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-muted-foreground hover:text-foreground"
                >
                  <ChevronDown className="size-3.5 rotate-180" aria-hidden />
                  <span>Hide credentials</span>
                </button>
                <div className="space-y-3 rounded-none border border-border bg-muted/40 p-4">
                  <CredRow
                    icon={<User className="size-3.5 text-muted-foreground" />}
                    label="Username"
                    value={username ?? ""}
                    copied={copiedField === "Username"}
                    onCopy={() => copy(username ?? "", "Username")}
                  />
                  <CredRow
                    icon={<KeyRound className="size-3.5 text-muted-foreground" />}
                    label="Password"
                    value={password ?? ""}
                    copied={copiedField === "Password"}
                    onCopy={() => copy(password ?? "", "Password")}
                  />
                  {restoreToken && (
                    <CredRow
                      icon={<KeyRound className="size-3.5 text-muted-foreground" />}
                      label="Session code"
                      value={restoreToken}
                      copied={copiedField === "Session code"}
                      onCopy={() => copy(restoreToken, "Session code")}
                    />
                  )}
                </div>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

function Stage({
  label,
  done,
  active,
  failed,
}: {
  label: string;
  done?: boolean;
  active?: boolean;
  failed?: boolean;
}) {
  return (
    <li className="flex items-center gap-2.5 text-sm">
      <span className="flex size-5 shrink-0 items-center justify-center">
        {done ? (
          <Check className="size-4 text-emerald-600 dark:text-emerald-400" aria-hidden />
        ) : active ? (
          <Loader2 className="size-4 animate-spin motion-reduce:animate-none text-foreground" aria-hidden />
        ) : failed ? (
          <X className="size-4 text-amber-600 dark:text-amber-400" aria-hidden />
        ) : (
          <span className="size-2 rounded-full bg-muted-foreground/40" aria-hidden />
        )}
      </span>
      <span
        className={cn(
          "font-semibold",
          done ? "text-foreground" : active ? "text-foreground" : "text-muted-foreground",
        )}
      >
        {label}
        {done ? " — done" : ""}
      </span>
    </li>
  );
}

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
            <Check className="size-3.5" />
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
