"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { Check, Copy, MessageCircle, Share2, Ticket } from "lucide-react";
import { toast } from "sonner";
import { cn } from "@/lib/utils";

type VoucherResultProps = {
  code?: string | null;
  hint?: string | null;
  planName?: string | null;
  accent?: string;
  /** Portal slug — enables the "Use it now" deep link with ?code= prefill. */
  slug?: string;
};

/** Splash params that must survive the jump back to the voucher screen. */
const CARRY_PARAMS = ["mac", "ip", "link-login", "dst", "link-orig"] as const;

function storageKey(codeHint: string) {
  return `syntropy_voucher_${codeHint}`;
}

const noopSubscribe = () => () => {};

function connectHrefFor(slug: string, search: string): string {
  const q = new URLSearchParams(search);
  const carry = CARRY_PARAMS.map((p) =>
    q.get(p) ? `${p}=${encodeURIComponent(q.get(p)!)}` : null,
  )
    .filter(Boolean)
    .join("&");
  return `/p/${slug}${carry ? `?${carry}` : ""}`;
}

function readStored(key: string): string {
  try {
    return sessionStorage.getItem(key) || "";
  } catch {
    return "";
  }
}

export function VoucherResult({
  code,
  hint,
  planName,
  accent = "#18181b",
  slug,
}: VoucherResultProps) {
  const [copied, setCopied] = useState(false);
  // Derived from the URL and sessionStorage (external stores, "" on the
  // server) rather than copied into state from effects.
  const connectHref = useSyncExternalStore(
    noopSubscribe,
    () => (slug ? connectHrefFor(slug, window.location.search) : ""),
    () => "",
  );
  const storedForHint = useSyncExternalStore(
    noopSubscribe,
    () => (hint ? readStored(storageKey(hint)) : ""),
    () => "",
  );
  const kept = code || storedForHint;

  // Remember a freshly issued code for this tab (side effect only).
  useEffect(() => {
    if (!code) return;
    try {
      sessionStorage.setItem(storageKey(hint || code), code);
    } catch {
      /* private mode */
    }
  }, [code, hint]);

  const display = kept || code || "";
  const visible = display || hint || "";

  async function copy() {
    if (!display) return;
    try {
      await navigator.clipboard.writeText(display);
      setCopied(true);
      toast.success("Voucher code copied!");
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      toast.error("Could not copy to clipboard");
    }
  }

  async function share() {
    if (!display) return;
    const text = planName
      ? `Here is your Wi‑Fi voucher for ${planName}: ${display}`
      : `Here is your Wi‑Fi voucher code: ${display}`;
    if (typeof navigator.share === "function") {
      try {
        await navigator.share({ title: "Wi‑Fi Access Voucher", text });
        return;
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
      }
    }
    await copy();
  }

  const wa = display
    ? `https://wa.me/?text=${encodeURIComponent(
        planName
          ? `Here is your Wi‑Fi voucher for ${planName}: ${display}\nOpen the Wi-Fi portal and enter this code under "Voucher".`
          : `Here is your Wi‑Fi voucher: ${display}\nOpen the Wi-Fi portal and enter this code under "Voucher".`,
      )}`
    : "";

  return (
    <div className="rounded-none border border-border/80 bg-card/60 p-5 sm:p-6 space-y-4">
      {/* Top Banner */}
      <div className="flex items-start gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-none border border-border/60 bg-muted/40 text-foreground">
          <Ticket className="size-5 text-emerald-500" />
        </span>
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <h2 className="text-base font-semibold text-foreground">
              Digital Wi‑Fi Voucher
            </h2>
            <span className="inline-flex items-center gap-1 rounded-none border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 text-[10px] font-semibold text-emerald-600 dark:text-emerald-400">
              <Check className="size-2.5" />
              Ready
            </span>
          </div>
          <p className="text-xs text-muted-foreground mt-0.5">
            {planName ? `${planName} · ` : ""}
            Share this code or redeem it on your device.
          </p>
        </div>
      </div>

      {/* Ticket Pass Display */}
      <div className="relative overflow-hidden rounded-none border border-border/70 bg-card/80 p-5 text-center space-y-1">
        <p className="text-xs font-medium text-muted-foreground">
          Voucher Code
        </p>
        <p
          className={cn(
            "select-all break-all font-mono font-bold tracking-widest text-foreground",
            display ? "text-2xl sm:text-3xl" : "text-lg text-muted-foreground",
          )}
        >
          {visible || "Code issued"}
        </p>
      </div>

      {/* Share / Copy Action Bar */}
      {display ? (
        <div className="grid gap-2 pt-1">
          {slug && connectHref && (
            <a
              href={`${connectHref}${connectHref.includes("?") ? "&" : "?"}code=${encodeURIComponent(display)}`}
              className="flex h-12 items-center justify-center gap-2 rounded-none bg-emerald-600 hover:bg-emerald-500 px-4 text-sm font-semibold normal-case text-white shadow-none transition-colors"
            >
              <Ticket className="size-4" aria-hidden />
              <span>Use it now</span>
            </a>
          )}

          <div className="grid grid-cols-3 gap-2">
            <button
              type="button"
              onClick={() => void copy()}
              className={cn(
                "flex h-11 items-center justify-center gap-1.5 rounded-none border px-3 text-xs font-medium transition-colors",
                copied
                  ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400"
                  : "border-border/40 bg-background/80 text-foreground hover:bg-muted/50",
              )}
            >
              {copied ? (
                <>
                  <Check className="size-3.5 text-emerald-600 dark:text-emerald-400" />
                  <span>Copied</span>
                </>
              ) : (
                <>
                  <Copy className="size-3.5 text-muted-foreground" />
                  <span>Copy</span>
                </>
              )}
            </button>

            <button
              type="button"
              onClick={() => void share()}
              className="flex h-11 items-center justify-center gap-1.5 rounded-none border border-border/40 bg-background/80 px-3 text-xs font-medium text-foreground hover:bg-muted/50 transition-colors"
            >
              <Share2 className="size-3.5 text-muted-foreground" />
              <span>Share</span>
            </button>

            <a
              href={wa}
              target="_blank"
              rel="noreferrer"
              className="flex h-11 items-center justify-center gap-1.5 rounded-none bg-[#25D366] px-3 text-xs font-semibold normal-case text-white hover:bg-[#20bd5a] transition-colors"
            >
              <MessageCircle className="size-3.5" />
              <span>WhatsApp</span>
            </a>
          </div>
        </div>
      ) : (
        <p className="text-xs text-muted-foreground">
          This voucher was already used or is no longer available.
        </p>
      )}

      {/* Instructions */}
      <div className="rounded-none bg-muted/20 border border-border/60 p-4 text-xs leading-relaxed text-muted-foreground space-y-1">
        <p className="font-semibold text-foreground">How to connect on your phone or laptop:</p>
        <ol className="list-decimal pl-4 space-y-0.5">
          <li>Connect to this Wi‑Fi network.</li>
          <li>When the login page opens, enter the code above (or tap Use it now).</li>
          <li>Tap <strong>Connect to Wi‑Fi</strong> and keep this page open until the Wi‑Fi icon goes live.</li>
        </ol>
      </div>
    </div>
  );
}
