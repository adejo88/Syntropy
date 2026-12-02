"use client";

import { Check, Copy, Download, Info } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { copyToClipboard } from "@/lib/clipboard";

// B3 Step 2, card ① (onboarding-ux-redesign §3): the install command and the
// equal-alternative .rsc download — dual delivery always visible, no tabs.
// The secrets line is mode-honest: seed files carry no credentials.

export function InstallKitCard({
  command,
  rsc,
  portalSlug,
  mode,
  onDownload,
}: {
  command?: string;
  rsc?: string;
  portalSlug: string;
  mode: "seed" | "full" | "vpn_only";
  onDownload?: () => void;
}) {
  const [copied, setCopied] = useState(false);
  const seed = mode === "seed";

  return (
    <div className="rounded-none border border-primary/30 bg-primary/5 p-4">
      <div className="flex items-center justify-between gap-2">
        <p className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-foreground">
          1 · Run this on the router
        </p>
        <Button
          type="button"
          size="xs"
          disabled={!command}
          onClick={() =>
            void copyToClipboard(command ?? "").then((ok) => {
              if (ok) {
                setCopied(true);
                toast.success("Command copied");
                setTimeout(() => setCopied(false), 2000);
              }
            })
          }
          className="gap-1.5"
        >
          {copied ? <Check className="size-3.5 text-emerald-400" /> : <Copy className="size-3.5" />}
          Copy command
        </Button>
      </div>

      <pre className="mt-3 max-h-40 select-all overflow-auto rounded-none border border-border bg-[#070A0F] p-3 font-mono text-[11px] leading-relaxed whitespace-pre-wrap break-all text-cyan-300">
        {command || "Generate the seed script to get the install command."}
      </pre>

      <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
        <p className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
          <Info className="size-3.5 shrink-0 text-primary" />
          {seed
            ? "One line: brings up WAN DHCP on ether1 if needed (no-op when it already exists), fetches a single-use 30-minute script, and imports it in the background. You can close the terminal after pasting; watch this portal for Connected, then Configuring. Factory LAN is left alone until the tunnel is up. On a wiped (no-defaults) board, the rollback backup is the empty config — reconnect via Winbox MAC if it fires."
            : "This file contains credentials. Treat it as a password; store offline."}
        </p>
        {rsc ? (
          <Button
            type="button"
            variant="outline"
            size="xs"
            onClick={() =>
              onDownload
                ? onDownload()
                : (() => {
                    const blob = new Blob([rsc], { type: "text/plain" });
                    const url = URL.createObjectURL(blob);
                    const a = document.createElement("a");
                    a.href = url;
                    a.download = `syntropy-${portalSlug}-setup.rsc`;
                    a.click();
                    URL.revokeObjectURL(url);
                  })()
            }
            className="gap-1.5"
          >
            <Download className="size-3.5" />
            Download .rsc
          </Button>
        ) : null}
      </div>
    </div>
  );
}
