"use client";

import { useEffect, useRef, useState } from "react";
import {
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
  buildHotspotLogin,
  resolveHotspotLogin,
} from "@/lib/hotspot-login";
import { cn } from "@/lib/utils";

const NO_HOSTS: readonly string[] = [];

function appendField(form: HTMLFormElement, name: string, value: string) {
  const input = document.createElement("input");
  input.name = name;
  input.value = value;
  form.append(input);
}

function autoLoginKey(): string {
  if (typeof window === "undefined") return "";
  return `syntropy_hs_login_${window.location.pathname}`;
}

function autoLoginAlreadyAttempted(): boolean {
  const key = autoLoginKey();
  if (!key) return false;
  try {
    return sessionStorage.getItem(key) === "1";
  } catch {
    return false;
  }
}

function markAutoLoginAttempted() {
  const key = autoLoginKey();
  if (!key) return;
  try {
    sessionStorage.setItem(key, "1");
  } catch {
    /* private mode */
  }
}

/**
 * Log the device in on the MikroTik hotspot.
 *
 * HTTPS portals cannot form-POST to the router's plain-HTTP /login endpoint:
 * browsers block that as mixed content with no JS-visible error, which used
 * to leave users stuck on the portal despite "Active" credentials. Navigating
 * the top-level frame to the same HTTP URL is permitted, so in that context we
 * submit PAP/CHAP credentials as GET query parameters (RouterOS http-pap
 * accepts both verbs). Same-scheme contexts keep the POST form so credentials
 * stay out of URLs and router logs.
 *
 * Never send popup=true: CNA mini-browsers block MikroTik's alogin window.open
 * and bounce the user back to Gate with no internet.
 */
export function submitHotspotLogin(
  target: string,
  username: string,
  password: string,
  dstOverride?: string | null,
  chap?: { chapId?: string | null; chapChallenge?: string | null },
) {
  const origin =
    typeof window !== "undefined" ? window.location.origin : undefined;
  const req = buildHotspotLogin({
    target,
    username,
    password,
    dst: dstOverride,
    chapId: chap?.chapId,
    chapChallenge: chap?.chapChallenge,
    portalOrigin: origin,
  });
  const insecureHop =
    typeof window !== "undefined" &&
    window.location.protocol === "https:" &&
    new URL(req.action, origin).protocol === "http:";

  if (!insecureHop && typeof window !== "undefined") {
    const form = document.createElement("form");
    form.method = "POST";
    form.action = req.action;
    form.style.display = "none";
    appendField(form, "username", req.fields.username);
    appendField(form, "password", req.fields.password);
    if (req.fields.dst) appendField(form, "dst", req.fields.dst);
    if (req.fields["chap-id"]) appendField(form, "chap-id", req.fields["chap-id"]);
    if (req.fields["chap-challenge"]) {
      appendField(form, "chap-challenge", req.fields["chap-challenge"]);
    }
    document.body.appendChild(form);
    form.submit();
    return;
  }

  const q = new URLSearchParams();
  q.set("username", req.fields.username);
  q.set("password", req.fields.password);
  if (req.fields.dst) q.set("dst", req.fields.dst);
  if (req.fields["chap-id"]) q.set("chap-id", req.fields["chap-id"]);
  if (req.fields["chap-challenge"]) {
    q.set("chap-challenge", req.fields["chap-challenge"]);
  }
  window.location.href = `${req.action}?${q.toString()}`;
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
  /** MikroTik CHAP challenge from login.html (?chap-id= / ?chap-challenge=). */
  chapId?: string | null;
  chapChallenge?: string | null;
  autoConnect?: boolean;
};

export function CredentialsCard({
  title = "You’re Ready to Connect",
  description = "Your Wi‑Fi session is active. Tap Connect below or enter these credentials on the login screen.",
  username,
  password,
  restoreToken,
  framedPool,
  accent = "#00B8A9",
  linkLogin,
  loginHosts,
  fallbackLogin,
  dst,
  chapId,
  chapChallenge,
  autoConnect = true,
}: CredentialsCardProps) {
  const extraHosts = loginHosts ?? NO_HOSTS;
  const loginURL = resolveHotspotLogin(linkLogin, extraHosts, fallbackLogin);
  const [copiedField, setCopiedField] = useState<string | null>(null);
  const [countdown, setCountdown] = useState(3);
  const autoOnce = useRef(false);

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
    markAutoLoginAttempted();
    submitHotspotLogin(loginURL, username, password, dst, {
      chapId,
      chapChallenge,
    });
  }

  useEffect(() => {
    if (!autoConnect || autoOnce.current) return;
    if (!loginURL || !username || !password) return;
    if (autoLoginAlreadyAttempted()) {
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
            markAutoLoginAttempted();
            submitHotspotLogin(loginURL, username, password, dst, {
              chapId,
              chapChallenge,
            });
          }
          return 0;
        }
        return prev - 1;
      });
    }, 800);

    return () => clearInterval(interval);
  }, [autoConnect, loginURL, username, password, dst, chapId, chapChallenge]);

  return (
    <div className="overflow-hidden rounded-2xl border border-emerald-200/80 bg-white p-4 sm:p-5 shadow-sm">
      {/* Header with Success Glow */}
      <div className="flex items-start gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-emerald-500 text-white shadow-xs">
          <Wifi className="size-5" />
        </span>
        <div className="min-w-0">
          <div className="flex items-center gap-1.5">
            <h2 className="text-base font-extrabold text-slate-900">{title}</h2>
            <span className="inline-flex items-center gap-1 rounded-full bg-emerald-100 px-2 py-0.5 text-[10px] font-bold text-emerald-800">
              Active
            </span>
          </div>
          <p className="mt-0.5 text-xs leading-relaxed text-slate-600">
            {description}
          </p>
        </div>
      </div>

      {/* Auto-Connect CTA Button */}
      {username && password && !loginURL && (
        <div
          role="alert"
          className="mt-4 rounded-xl border border-amber-300 bg-amber-50 p-3 text-xs font-semibold text-amber-900"
        >
          We could not reach the router login page automatically. Open any
          website — the Wi-Fi sign-in page will appear — then enter the
          credentials below to start your session.
        </div>
      )}
      {loginURL && username && password && (
        <div className="mt-4 pt-1">
          <Button
            type="button"
            className="h-12 w-full rounded-xl text-sm font-bold text-white shadow-sm transition-all active:scale-[0.98] flex items-center justify-center gap-2"
            style={{ backgroundColor: accent }}
            onClick={onConnectClick}
          >
            <span>Finish Connection on Router</span>
            <ArrowRight className="size-4" />
          </Button>
          {autoConnect && countdown > 0 && (
            <p className="mt-1.5 text-center text-[11px] font-medium text-slate-500">
              Auto-submitting credentials in {countdown}s…
            </p>
          )}
        </div>
      )}

      {/* Credentials Details Box */}
      <div className="mt-4 space-y-2.5 rounded-xl border border-slate-200 bg-slate-50/70 p-3">
        <CredRow
          icon={<User className="size-3.5 text-slate-400" />}
          label="Username"
          value={username}
          copied={copiedField === "Username"}
          onCopy={() => copy(username, "Username")}
          accent={accent}
        />
        <CredRow
          icon={<KeyRound className="size-3.5 text-slate-400" />}
          label="Password"
          value={password}
          copied={copiedField === "Password"}
          onCopy={() => copy(password, "Password")}
          accent={accent}
        />
        {framedPool && (
          <CredRow
            icon={<Radio className="size-3.5 text-slate-400" />}
            label="Framed Pool"
            value={framedPool}
            copied={copiedField === "Framed Pool"}
            onCopy={() => copy(framedPool, "Framed Pool")}
            accent={accent}
          />
        )}
        {restoreToken && (
          <CredRow
            icon={<KeyRound className="size-3.5 text-slate-400" />}
            label="Restore Token"
            value={restoreToken}
            copied={copiedField === "Restore Token"}
            onCopy={() => copy(restoreToken, "Restore Token")}
            accent={accent}
          />
        )}
      </div>

      <p className="mt-3 text-center text-[11px] text-slate-500">
        💡 Save these credentials. If this page stays open, browse to any site
        and sign in there with them.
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
        <div className="flex items-center gap-1 text-[10px] font-bold uppercase tracking-wider text-slate-500">
          {icon}
          <span>{label}</span>
        </div>
        <code className="mt-0.5 block truncate font-mono text-sm font-bold text-slate-900">
          {value}
        </code>
      </div>
      <button
        type="button"
        onClick={onCopy}
        className={cn(
          "inline-flex h-8 items-center gap-1 rounded-lg border px-2.5 text-xs font-semibold shadow-2xs transition-all",
          copied
            ? "border-emerald-300 bg-emerald-50 text-emerald-700"
            : "border-slate-300 bg-white text-slate-700 hover:bg-slate-50 hover:text-slate-900",
        )}
      >
        {copied ? (
          <>
            <Check className="size-3.5 text-emerald-600" />
            <span>Copied</span>
          </>
        ) : (
          <>
            <Copy className="size-3.5 text-slate-500" />
            <span>Copy</span>
          </>
        )}
      </button>
    </div>
  );
}
