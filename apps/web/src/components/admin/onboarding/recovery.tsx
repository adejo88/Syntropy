"use client";

import { useEffect, useState } from "react";
import {
  AlertCircle,
  Clock,
  Copy,
  ExternalLink,
  Loader2,
} from "lucide-react";
import { toast } from "sonner";
import {
  fetchBootstrapArtifacts,
  type BootstrapArtifactRow,
} from "@/lib/api";
import {
  STUCK_CHECKS,
  type InstallDiagnosis,
} from "@/lib/install-diagnostics";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { copyToClipboard } from "@/lib/clipboard";

// P3 (onboarding-ux-redesign §3): failure cards rendered in place of the
// stage rail's current node, plus the B5 recovery drawer. Every failure
// states what happened, why, and ONE next action — never a dead end.

const RUNBOOK_HREF =
  "https://github.com/salanium/syntropy/blob/main/docs/ops/router-debug-runbook.md";

export function copyDiagnostics(text: string) {
  void copyToClipboard(text).then((ok) => {
    if (ok) toast.success("Copied");
  });
}

/** The failure card rendered inside the Install step when diagnosis ≠ ok. */
export function RecoveryCard({
  diagnosis,
  onReissue,
  busy = false,
}: {
  diagnosis: InstallDiagnosis;
  onReissue: () => void;
  busy?: boolean;
}) {
  if (diagnosis.kind === "ok") return null;
  const runbook = () => window.open(RUNBOOK_HREF, "_blank");

  if (diagnosis.kind === "token-expired") {
    return (
      <div className="rounded-none border border-amber-500/50 bg-amber-500/5 p-4">
        <p className="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-amber-600 dark:text-amber-400">
          <Clock className="size-4" />
          Token expired — that&apos;s fine
        </p>
        <p className="mt-1.5 text-xs text-muted-foreground">
          Reissue and re-run the command on the router. Nothing else changes.
        </p>
        <Button type="button" variant="outline" size="xs" className="mt-3" disabled={busy} onClick={onReissue}>
          Reissue token &amp; new command
        </Button>
      </div>
    );
  }

  if (diagnosis.kind === "hub-peer") {
    return (
      <div className="rounded-none border border-destructive/50 bg-destructive/5 p-4">
        <p className="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-destructive">
          <AlertCircle className="size-4" />
          Router enrolled, but the hub couldn&apos;t register its tunnel
        </p>
        <p className="mt-1.5 text-xs text-muted-foreground">
          This is on our side, not yours — support can clear it.
        </p>
        <div className="mt-3 flex gap-2">
          <Button type="button" variant="outline" size="xs" onClick={() => copyDiagnostics(diagnosis.detail)}>
            <Copy className="size-3" />
            Copy diagnostics
          </Button>
          <Button type="button" variant="ghost" size="xs" onClick={runbook}>
            <ExternalLink className="size-3" />
            Runbook
          </Button>
        </div>
      </div>
    );
  }

  if (diagnosis.kind === "enroll-rejected") {
    return (
      <div className="rounded-none border border-destructive/50 bg-destructive/5 p-4">
        <p className="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-destructive">
          <AlertCircle className="size-4" />
          Enrollment rejected
        </p>
        <p className="mt-1.5 text-xs text-muted-foreground">
          The token didn&apos;t match this router (or was already used). Reissue to get a fresh command.
        </p>
        <div className="mt-3 flex flex-wrap gap-2">
          <Button type="button" variant="outline" size="xs" disabled={busy} onClick={onReissue}>
            Reissue token &amp; new command
          </Button>
          <Button type="button" variant="ghost" size="xs" onClick={runbook}>
            <ExternalLink className="size-3" />
            Runbook
          </Button>
        </div>
      </div>
    );
  }

  // stuck-seeding
  return (
    <div className="rounded-none border border-amber-500/50 bg-amber-500/5 p-4">
      <p className="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-amber-600 dark:text-amber-400">
        <Clock className="size-4" />
        Still waiting to enroll… ({diagnosis.detail})
      </p>
      <p className="mt-1.5 text-xs text-muted-foreground">
        The router hasn&apos;t reached us yet. Check, in order:
      </p>
      <ol className="mt-2 space-y-1 text-xs">
        {STUCK_CHECKS.map((c) => (
          <li key={c.n} className="flex items-center justify-between gap-2">
            <span>
              <span className="mr-1.5 font-bold text-foreground">{c.n}.</span>
              {c.label}
            </span>
            {c.command ? (
              <Button
                type="button"
                variant="ghost"
                size="icon-xs"
                aria-label={`Copy: ${c.command}`}
                onClick={() => copyDiagnostics(c.command!)}
              >
                <Copy className="size-3" />
              </Button>
            ) : null}
          </li>
        ))}
      </ol>
      <div className="mt-3 flex flex-wrap gap-2">
        <Button type="button" variant="outline" size="xs" disabled={busy} onClick={onReissue}>
          Reissue token &amp; new command
        </Button>
        <Button type="button" variant="ghost" size="xs" onClick={runbook}>
          <ExternalLink className="size-3" />
          Full runbook
        </Button>
      </div>
    </div>
  );
}

/** B5 recovery drawer: ordered checks + artifact supersession + reissue. */
export function RecoveryDrawer({
  open,
  onOpenChange,
  token,
  routerId,
  routerName,
  stage,
  stageDetail,
  onReissue,
  reissueBusy = false,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  token: string;
  routerId: string;
  routerName: string;
  stage?: string | null;
  stageDetail?: string | null;
  onReissue: () => void;
  reissueBusy?: boolean;
}) {
  const [arts, setArts] = useState<BootstrapArtifactRow[] | null>(null);
  const loading = open && arts === null;

  useEffect(() => {
    if (!open) return;
    let ignore = false;
    fetchBootstrapArtifacts(token, routerId)
      .then((data) => {
        if (!ignore) setArts(data);
      })
      .catch(() => {
        if (!ignore) setArts([]);
      });
    return () => {
      ignore = true;
    };
  }, [open, token, routerId]);

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side="right"
        className="w-full overflow-y-auto rounded-none border-l border-border bg-background p-6 sm:max-w-md"
      >
        <SheetHeader className="space-y-1 border-b border-border/40 pb-4 p-0 text-left">
          <SheetTitle className="text-sm font-bold uppercase tracking-wider">
            {routerName} — recovery
          </SheetTitle>
          <SheetDescription className="text-xs text-muted-foreground">
            Stage: {stage || "not started"}
            {stageDetail ? ` · ${stageDetail}` : ""}
          </SheetDescription>
        </SheetHeader>

        <p className="mt-5 text-[11px] font-bold uppercase tracking-wider text-muted-foreground">
          Checks, in order
        </p>
        <ol className="mt-2 space-y-2 text-xs">
          {STUCK_CHECKS.map((c) => (
            <li
              key={c.n}
              className="flex items-center justify-between gap-2 border-b border-border/40 pb-2"
            >
              <span>
                <span className="mr-1.5 font-bold text-foreground">{c.n}.</span>
                {c.label}
              </span>
              {c.command ? (
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-xs"
                  aria-label={`Copy: ${c.command}`}
                  onClick={() => copyDiagnostics(c.command!)}
                >
                  <Copy className="size-3" />
                </Button>
              ) : null}
            </li>
          ))}
        </ol>

        <p className="mt-5 text-[11px] font-bold uppercase tracking-wider text-muted-foreground">
          Artifacts
        </p>
        {loading ? (
          <Loader2 className="mt-2 size-4 animate-spin text-muted-foreground" />
        ) : arts && arts.length > 0 ? (
          <ul className="mt-2 space-y-1.5 text-xs">
            {arts.map((a) => (
              <li
                key={a.id}
                className="flex items-center justify-between gap-2 border-b border-border/40 pb-1.5"
              >
                <span className="font-mono">
                  gen {a.generation} · {a.kind}
                </span>
                <span
                  className={
                    a.superseded
                      ? "text-destructive"
                      : "text-emerald-600 dark:text-emerald-400"
                  }
                >
                  {a.superseded ? "⚠ superseded — do not import" : "active"}
                </span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="mt-2 text-xs text-muted-foreground">
            No bootstrap artifacts on record.
          </p>
        )}

        <div className="mt-6 flex flex-col gap-2">
          <Button
            type="button"
            size="sm"
            disabled={reissueBusy}
            onClick={onReissue}
            className="gap-1.5"
          >
            {reissueBusy ? <Loader2 className="size-4 animate-spin" /> : null}
            Reissue token &amp; new kit
          </Button>
          <Button type="button" variant="outline" size="sm" onClick={runbookOpen}>
            <ExternalLink className="size-3.5" />
            Open full runbook
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  );
}

function runbookOpen() {
  window.open(RUNBOOK_HREF, "_blank");
}
