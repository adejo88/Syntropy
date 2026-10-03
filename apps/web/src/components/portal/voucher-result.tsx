"use client";

import { useEffect, useState } from "react";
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

export function VoucherResult({
  code,
  hint,
  planName,
  accent = "#18181b",
  slug,
}: VoucherResultProps) {
  const [copied, setCopied] = useState(false);
  const [kept, setKept] = useState("");
  const [connectHref, setConnectHref] = useState("");

  useEffect(() => {
    if (!slug) return;
    const q = new URLSearchParams(window.location.search);
    const carry = CARRY_PARAMS.map((p) =>
      q.get(p) ? `${p}=${encodeURIComponent(q.get(p)!)}` : null,
    )
      .filter(Boolean)
      .join("&");
    setConnectHref(`/p/${slug}${carry ? `?${carry}` : ""}`);
  }, [slug]);

  useEffect(() => {
    if (code) {
      setKept(code);
      try {
        sessionStorage.setItem(storageKey(hint || code), code);
      } catch {
        /* private mode */
      }
      return;
    }
    if (hint) {
      try {
        const prev = sessionStorage.getItem(storageKey(hint));
        if (prev) setKept(prev);
      } catch {
        /* ignore */
      }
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
    <div className="overflow-hidden rounded-none border border-border bg-card p-5 sm:p-6 shadow-xs space-y-4">
      {/* Top Banner */}
      <div className="flex items-start gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-none border border-border bg-muted/60 text-foreground shadow-2xs">
          <Ticket className="size-5" />
        </span>
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <h2 className="text-sm sm:text-base font-bold uppercase tracking-wider text-foreground">
              Digital Wi‑Fi Voucher
            </h2>
            <span className="inline-flex items-center gap-1 rounded-none border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 text-[9px] font-bold uppercase tracking-widest text-emerald-400">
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

      {/* Ticket Pass Cutout Display (Sera Style) */}
      <div className="relative overflow-hidden rounded-none border border-dashed border-border bg-muted/40 p-5 text-center space-y-1">
        <p className="text-[10px] font-bold uppercase tracking-widest text-muted-foreground">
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
              className="flex h-12 items-center justify-center gap-2 rounded-none bg-primary px-3 text-sm font-bold uppercase tracking-widest text-primary-foreground shadow-xs transition-colors hover:bg-primary/90"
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
              "flex h-11 items-center justify-center gap-1.5 rounded-none border px-3 text-xs font-bold uppercase tracking-wider shadow-2xs transition-colors",
              copied
                ? "border-emerald-500 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400"
                : "border-border bg-card text-foreground hover:bg-muted/40",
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

          <button
            type="button"
            onClick={() => void share()}
            className="flex h-11 items-center justify-center gap-1.5 rounded-none border border-border bg-card px-3 text-xs font-bold uppercase tracking-wider text-foreground shadow-2xs transition-colors hover:bg-muted/40"
          >
            <Share2 className="size-3.5 text-muted-foreground" />
            <span>Share</span>
          </button>

          <a
            href={wa}
            target="_blank"
            rel="noreferrer"
            className="flex h-11 items-center justify-center gap-1.5 rounded-none bg-[#25D366] px-3 text-xs font-bold uppercase tracking-wider text-white shadow-2xs transition-colors hover:bg-[#20bd5a]"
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
      <div className="rounded-none bg-muted/40 border border-border p-3.5 text-[11px] leading-relaxed text-muted-foreground space-y-1">
        <p className="font-bold uppercase tracking-wider text-foreground">How to connect on your phone or laptop:</p>
        <ol className="list-decimal pl-4 space-y-0.5">
          <li>Connect to this Wi‑Fi network.</li>
          <li>When the login page opens, enter the code above (or tap Use it now).</li>
          <li>Tap <strong>Connect to Wi‑Fi</strong> and keep this page open until the Wi‑Fi icon goes live.</li>
        </ol>
      </div>
    </div>
  );
}
