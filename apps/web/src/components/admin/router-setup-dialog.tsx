"use client";

import { useCallback, useEffect, useId, useRef, useState } from "react";
import { ChevronLeft, ChevronRight, Loader2, XIcon } from "lucide-react";
import { WizardShell } from "@/components/admin/onboarding/wizard-shell";
import { InstallStepBody } from "@/components/admin/onboarding/install-step";
import { Stage2Wizard } from "@/components/admin/onboarding/stage2-wizard";
import {
  authFetch,
  fetchBootstrapArtifacts,
  fetchRouterStatuses,
  type BootstrapArtifactRow,
  type Router,
  type RouterBootstrap,
  type RouterStatus,
} from "@/lib/api";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";

// Resume / post-register setup. Progress lives on the router, so closing
// returns to the fleet. The install command is reveal-once in this session,
// so a close while it is on screen asks first. Backdrop presses do not close:
// operators select and copy the command.

type StepId = "install" | "configure";

const STEPS = [
  { id: "install", label: "Connect", hint: "One command, wire per map, watch stages" },
  { id: "configure", label: "Configure", hint: "Interfaces, services, preview & apply" },
] as const;

export function RouterSetupDialog({
  token,
  routerId,
  open,
  onOpenChange,
  returnFocusRef,
}: {
  token: string;
  routerId: string | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  returnFocusRef?: React.RefObject<HTMLElement | null>;
}) {
  const headerRef = useRef<HTMLDivElement>(null);
  const keepOpenRef = useRef<HTMLButtonElement>(null);
  const requestRef = useRef(0);
  const titleId = useId();

  const [router, setRouter] = useState<Router | null>(null);
  const [status, setStatus] = useState<RouterStatus | null>(null);
  const [boot, setBoot] = useState<RouterBootstrap | null>(null);
  const [artifacts, setArtifacts] = useState<BootstrapArtifactRow[] | null>(null);
  const [mode, setMode] = useState<"seed" | "full">("seed");
  const [keyedDoor, setKeyedDoor] = useState(false);
  const [step, setStep] = useState<StepId>("install");
  const [tick, setTick] = useState(0);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [confirmClose, setConfirmClose] = useState(false);
  const [sessionKey, setSessionKey] = useState<string | null>(null);

  // Reset when a new router session opens. Closing keeps the last render so
  // the exit animation does not flash empty. Render-time update is the
  // supported way to adjust state when a prop changes.
  const nextSession = open && routerId ? routerId : null;
  if (nextSession !== sessionKey) {
    setSessionKey(nextSession);
    if (nextSession) {
      setLoading(true);
      setRouter(null);
      setStatus(null);
      setBoot(null);
      setArtifacts(null);
      setError(null);
      setStep("install");
      setConfirmClose(false);
      setKeyedDoor(false);
      setMode("seed");
    }
  }

  const load = useCallback(async () => {
    if (!routerId) return;
    const request = ++requestRef.current;
    const forId = routerId;
    const current = () => requestRef.current === request;
    try {
      const res = await authFetch(`/v1/routers/${forId}`, token);
      if (!current()) return;
      if (!res.ok) {
        setError("Router not found.");
        setRouter(null);
        return;
      }
      const body = (await res.json()) as Router;
      setRouter(body);
      setError(null);
      const map = await fetchRouterStatuses(token, [forId]);
      if (!current()) return;
      setStatus(map.get(forId) ?? null);
      const setup = await authFetch(`/v1/routers/${forId}/setup-state`, token);
      if (!current()) return;
      if (setup.ok) {
        const s = (await setup.json()) as { step_hint?: string };
        if (s.step_hint === "network" || s.step_hint === "done") setStep("configure");
        else setStep("install");
      }
    } catch {
      if (current()) setError("Could not load router.");
    } finally {
      if (current()) setLoading(false);
    }
  }, [routerId, token]);

  useEffect(() => {
    if (!open || !routerId) return;
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [open, routerId, load]);

  useEffect(() => {
    if (!open || !routerId) return;
    const id = routerId;
    const tickId = window.setInterval(() => {
      void fetchRouterStatuses(token, [id]).then((m) => setStatus(m.get(id) ?? null));
    }, 5000);
    const tick1s = window.setInterval(() => setTick((t) => t + 1), 1000);
    return () => {
      window.clearInterval(tickId);
      window.clearInterval(tick1s);
    };
  }, [open, routerId, token]);

  useEffect(() => {
    if (!open || !router) return;
    fetchBootstrapArtifacts(token, router.id)
      .then(setArtifacts)
      .catch(() => setArtifacts(null));
  }, [open, token, router]);

  useEffect(() => {
    if (confirmClose) keepOpenRef.current?.focus();
  }, [confirmClose]);

  const generate = useCallback(
    async (opts?: { rotate?: boolean; keyed?: boolean }) => {
      if (!router) return;
      setBusy(true);
      setError(null);
      try {
        const res = await authFetch(`/v1/routers/${router.id}/bootstrap`, token, {
          method: "POST",
          body: JSON.stringify({
            mode: opts?.keyed ? "full" : "seed",
            rotate: Boolean(opts?.rotate),
            wan_interface: router.wan_interface || "ether1",
            hotspot_dns_name: router.hotspot_dns_name || undefined,
            wifi_enabled: true,
            wifi_ssid: "Syntropy WiFi",
          }),
        });
        if (!res.ok) {
          const body = await res.json().catch(() => ({}));
          setError(body.error?.message || `Failed to generate script (${res.status})`);
          return;
        }
        const body = (await res.json()) as RouterBootstrap;
        setBoot(body);
        setMode(opts?.keyed ? "full" : "seed");
        fetchBootstrapArtifacts(token, router.id)
          .then(setArtifacts)
          .catch(() => setArtifacts(null));
      } catch {
        setError("Network error while generating the script.");
      } finally {
        setBusy(false);
      }
    },
    [token, router],
  );

  const downloadRsc = () => {
    if (!boot?.rsc) return;
    const blob = new Blob([boot.rsc], { type: "text/plain" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `syntropy-${router?.portal_slug ?? "router"}-setup.rsc`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const superseded = Boolean(
    boot?.artifact_id &&
      artifacts?.some((a) => !a.superseded && a.id !== boot.artifact_id),
  );
  // eslint-disable-next-line react-hooks/purity -- display-only token age
  const nowMs = Date.now() + tick * 0;
  const online = Boolean(status?.online);
  const applied = Boolean(router?.setup_completed_at);

  const finishClose = () => {
    setConfirmClose(false);
    onOpenChange(false);
  };

  const requestClose = () => {
    if (boot && !confirmClose) {
      setConfirmClose(true);
      return;
    }
    finishClose();
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(next, details) => {
        if (next) return;
        if (details.reason === "escape-key" && confirmClose) {
          setConfirmClose(false);
          return;
        }
        requestClose();
      }}
      onOpenChangeComplete={(isOpen) => {
        if (!isOpen) returnFocusRef?.current?.focus();
      }}
      disablePointerDismissal
    >
      <DialogContent
        showCloseButton={false}
        initialFocus={headerRef}
        aria-labelledby={titleId}
        aria-busy={loading || undefined}
        className="top-0 left-0 flex h-dvh max-h-dvh w-full max-w-none translate-x-0 translate-y-0 flex-col gap-0 overflow-hidden p-0 sm:top-1/2 sm:left-1/2 sm:h-auto sm:max-h-[min(92dvh,880px)] sm:w-full sm:max-w-5xl sm:-translate-x-1/2 sm:-translate-y-1/2"
      >
        <DialogHeader
          ref={headerRef}
          tabIndex={-1}
          className="shrink-0 gap-1 border-b border-border px-5 pt-[max(1rem,env(safe-area-inset-top))] pr-16 pb-4 outline-none sm:px-6"
        >
          <DialogTitle id={titleId} className="text-base">
            {router ? router.name : "Router setup"}
          </DialogTitle>
          <DialogDescription className="text-xs">
            Connect the router, then configure interfaces and services. Close to leave.
            Progress stays on the router.
          </DialogDescription>
          <DialogClose
            render={
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="absolute top-[max(0.75rem,env(safe-area-inset-top))] right-3 size-11 bg-secondary"
              />
            }
          >
            <XIcon />
            <span className="sr-only">Close</span>
          </DialogClose>
        </DialogHeader>

        {confirmClose ? (
          <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-b border-amber-500/40 bg-amber-500/10 px-5 py-3 sm:px-6">
            <p className="max-w-xl text-xs text-foreground">
              Closing hides the install command on this screen. Reissuing later
              replaces the current token.
            </p>
            <div className="flex gap-2">
              <Button
                ref={keepOpenRef}
                type="button"
                size="sm"
                onClick={() => setConfirmClose(false)}
              >
                Keep open
              </Button>
              <Button type="button" size="sm" variant="outline" onClick={finishClose}>
                Close anyway
              </Button>
            </div>
          </div>
        ) : null}

        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-5 py-4 sm:px-6">
          {error ? (
            <Alert variant="destructive" className="mb-4">
              <AlertTitle className="text-xs">Error</AlertTitle>
              <AlertDescription className="text-xs">
                {error}
                {router ? null : (
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    className="mt-3"
                    onClick={() => {
                      setLoading(true);
                      void load();
                    }}
                  >
                    Try again
                  </Button>
                )}
              </AlertDescription>
            </Alert>
          ) : null}

          {loading && !router ? (
            <Skeleton className="h-64 w-full" />
          ) : router ? (
            <WizardShell
              embedded
              siteName={router.name}
              steps={[...STEPS]}
              current={step}
              onStepClick={(sid) => setStep(sid as StepId)}
              exitHref="/admin/sites"
            >
              {step === "install" ? (
                <div className="space-y-4">
                  {boot === null ? (
                    <div className="rounded-none border border-dashed border-border p-8 text-center">
                      <p className="text-sm font-semibold text-foreground">
                        Generate the install kit
                      </p>
                      <p className="mx-auto mt-1 max-w-sm text-xs text-muted-foreground">
                        Issues a fresh single-use enrollment token and the matching seed script.
                        Any earlier kit for this router is superseded automatically.
                      </p>
                      <Button
                        type="button"
                        size="sm"
                        className="mt-3"
                        disabled={busy}
                        onClick={() => void generate()}
                      >
                        {busy ? <Loader2 className="size-4 animate-spin" /> : null}
                        Generate install kit
                      </Button>
                    </div>
                  ) : null}
                  <InstallStepBody
                    router={router}
                    boot={boot}
                    status={status}
                    mode={mode}
                    portalSlug={router.portal_slug}
                    superseded={superseded}
                    nowMs={nowMs}
                    busy={busy}
                    onGenerate={(opts) => void generate(opts)}
                    onDownload={downloadRsc}
                    keyedDoor={keyedDoor}
                    setKeyedDoor={setKeyedDoor}
                  />
                </div>
              ) : (
                <Stage2Wizard
                  token={token}
                  routerId={router.id}
                  onApplied={() => {
                    void authFetch(`/v1/routers/${router.id}`, token).then(async (res) => {
                      if (res.ok) setRouter((await res.json()) as Router);
                    });
                  }}
                />
              )}
              {step === "configure" ? (
                <p className="mt-4 text-xs text-muted-foreground">
                  {applied
                    ? "Configuration applied. The router converges fully once the tunnel is online."
                    : "Configure is gated on the tunnel, or on offline-config being allowed for this router."}
                </p>
              ) : null}
            </WizardShell>
          ) : null}
        </div>

        <div className="flex shrink-0 items-center justify-between gap-3 border-t border-border px-5 py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] sm:px-6">
          {step === "configure" ? (
            <Button type="button" variant="outline" size="sm" onClick={() => setStep("install")}>
              <ChevronLeft className="size-4" />
              Back
            </Button>
          ) : (
            <p className="text-xs text-muted-foreground">Progress is saved on the router.</p>
          )}
          {step === "install" ? (
            <span
              className={!online && !applied ? "inline-flex" : undefined}
              title={
                !online && !applied
                  ? "Available once the tunnel is online, or after configuration has been applied."
                  : undefined
              }
            >
              <Button
                type="button"
                size="sm"
                onClick={() => setStep("configure")}
                disabled={!online && !applied}
              >
                Next: Configure
                <ChevronRight className="size-4" />
              </Button>
            </span>
          ) : (
            <span />
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
