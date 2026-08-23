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
};

function storageKey(codeHint: string) {
  return `syntropy_voucher_${codeHint}`;
}

export function VoucherResult({
  code,
  hint,
  planName,
  accent = "#00B8A9",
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
    <div className="overflow-hidden rounded-2xl border border-slate-200/90 bg-white p-4 sm:p-5 shadow-sm">
      {/* Top Banner */}
      <div className="flex items-start gap-3">
        <span
          className="flex size-10 shrink-0 items-center justify-center rounded-xl text-white shadow-xs"
          style={{ backgroundColor: accent }}
        >
          <Ticket className="size-5" />
        </span>
        <div className="min-w-0">
          <div className="flex items-center gap-1.5">
            <h2 className="text-base font-extrabold text-slate-900">
              Digital Wi‑Fi Voucher
            </h2>
            <span className="inline-flex items-center gap-0.5 rounded-full bg-emerald-100 px-2 py-0.5 text-[10px] font-bold text-emerald-800">
              <Check className="size-2.5" />
              Ready
            </span>
          </div>
          <p className="text-xs text-slate-500 mt-0.5">
            {planName ? `${planName} · ` : ""}
            Share this code or redeem it on your other device.
          </p>
        </div>
      </div>

      {/* Ticket Pass Cutout Display */}
      <div className="relative mt-4 overflow-hidden rounded-2xl border border-dashed border-slate-300 bg-slate-50 p-4 text-center">
        <p className="text-[10px] font-bold uppercase tracking-widest text-slate-400">
          Voucher Code
        </p>
        <p
          className={cn(
            "mt-1 select-all break-all font-mono font-black tracking-widest text-slate-900",
            display ? "text-2xl sm:text-3xl" : "text-lg text-slate-400",
          )}
        >
          {visible || "Code issued"}
        </p>
      </div>

      {/* Share / Copy Action Bar */}
      {display ? (
        <div className="mt-4 grid grid-cols-3 gap-2">
          <button
            type="button"
            onClick={() => void copy()}
            className={cn(
              "flex h-11 items-center justify-center gap-1.5 rounded-xl border text-xs sm:text-sm font-bold shadow-2xs transition-all",
              copied
                ? "border-emerald-300 bg-emerald-50 text-emerald-700"
                : "border-slate-300 bg-white text-slate-700 hover:bg-slate-50",
            )}
          >
            {copied ? (
              <>
                <Check className="size-4 text-emerald-600" />
                <span>Copied</span>
              </>
            ) : (
              <>
                <Copy className="size-4 text-slate-500" />
                <span>Copy</span>
              </>
            )}
          </button>

          <button
            type="button"
            onClick={() => void share()}
            className="flex h-11 items-center justify-center gap-1.5 rounded-xl border border-slate-300 bg-white text-xs sm:text-sm font-bold text-slate-700 shadow-2xs transition-all hover:bg-slate-50"
          >
            <Share2 className="size-4 text-slate-500" />
            <span>Share</span>
          </button>

          <a
            href={wa}
            target="_blank"
            rel="noreferrer"
            className="flex h-11 items-center justify-center gap-1.5 rounded-xl bg-[#25D366] text-xs sm:text-sm font-bold text-white shadow-2xs transition-all hover:bg-[#20bd5a]"
          >
            <MessageCircle className="size-4" />
            <span>WhatsApp</span>
          </a>
        </div>
      ) : (
        <p className="mt-3 text-xs text-slate-500">
          This voucher was already used or is no longer available.
        </p>
      )}

      {/* Instructions */}
      <div className="mt-4 rounded-xl bg-slate-50 border border-slate-100 p-3 text-[11px] leading-relaxed text-slate-600">
        <p className="font-bold text-slate-800 mb-1">How to connect on another phone / laptop:</p>
        <ol className="list-decimal pl-4 space-y-0.5">
          <li>Connect to this Wi‑Fi network.</li>
          <li>When the login page opens, tap the <strong>Voucher</strong> tab.</li>
          <li>Enter the code above and tap <strong>Connect</strong>.</li>
        </ol>
      </div>
    </div>
  );
}
