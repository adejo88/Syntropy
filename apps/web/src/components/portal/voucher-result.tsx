"use client";

import { useEffect, useState } from "react";
import { Check, Copy, MessageCircle, Share2 } from "lucide-react";
import { cn } from "@/lib/utils";

type VoucherResultProps = {
  code?: string | null;
  hint?: string | null;
  planName?: string | null;
  accent?: string;
};

function storageKey(codeHint: string) {
  return `syntropy_voucher_${codeHint}`;
}

export function VoucherResult({
  code,
  hint,
  planName,
  accent = "#0f766e",
}: VoucherResultProps) {
  const [copied, setCopied] = useState(false);
  const [kept, setKept] = useState("");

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
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      /* ignore */
    }
  }

  async function share() {
    if (!display) return;
    const text = planName
      ? `Wi‑Fi voucher for ${planName}: ${display}`
      : `Wi‑Fi voucher: ${display}`;
    if (typeof navigator.share === "function") {
      try {
        await navigator.share({ title: "Wi‑Fi voucher", text });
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
          ? `Your Wi‑Fi voucher for ${planName} is ${display}`
          : `Your Wi‑Fi voucher is ${display}`,
      )}`
    : "";

  return (
    <div className="rounded-2xl border border-zinc-200 bg-white p-5 shadow-sm">
      <div className="flex items-center gap-2">
        <span
          className="flex size-8 items-center justify-center rounded-full text-white"
          style={{ backgroundColor: accent }}
        >
          <Check className="size-4" aria-hidden />
        </span>
        <div>
          <h2 className="text-base font-bold text-zinc-900">Your voucher</h2>
          <p className="text-xs text-zinc-500">
            {planName ? `${planName} · ` : ""}
            Not a Wi‑Fi login — redeem it on the other phone
          </p>
        </div>
      </div>

      <p
        className={cn(
          "mt-5 break-all rounded-xl bg-zinc-50 px-3 py-4 text-center font-mono font-extrabold tracking-[0.18em] text-zinc-900",
          display ? "text-2xl" : "text-lg tracking-normal",
        )}
      >
        {visible || "Issued"}
      </p>

      {display ? (
        <div className="mt-3 grid grid-cols-3 gap-2">
          <button
            type="button"
            onClick={() => void copy()}
            className="flex h-11 items-center justify-center gap-1.5 rounded-xl border border-zinc-200 text-sm font-semibold text-zinc-800"
          >
            {copied ? (
              <Check className="size-4" style={{ color: accent }} />
            ) : (
              <Copy className="size-4" />
            )}
            {copied ? "Copied" : "Copy"}
          </button>
          <button
            type="button"
            onClick={() => void share()}
            className="flex h-11 items-center justify-center gap-1.5 rounded-xl border border-zinc-200 text-sm font-semibold text-zinc-800"
          >
            <Share2 className="size-4" />
            Share
          </button>
          <a
            href={wa}
            target="_blank"
            rel="noreferrer"
            className="flex h-11 items-center justify-center gap-1.5 rounded-xl border border-zinc-200 text-sm font-semibold text-zinc-800"
          >
            <MessageCircle className="size-4" />
            WhatsApp
          </a>
        </div>
      ) : (
        <p className="mt-3 text-sm text-zinc-600">
          This voucher was already used or is no longer available. Ask the
          attendant if you still need a code.
        </p>
      )}

      <p className="mt-4 text-xs leading-relaxed text-zinc-500">
        On the other phone open this Wi‑Fi page → Voucher, then enter the code.
        The code is not a hotspot username until it is redeemed. Save or share it
        before you leave this page.
      </p>
    </div>
  );
}
