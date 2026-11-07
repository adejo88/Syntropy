"use client";

import { useRef, useState } from "react";
import { useRouter } from "next/navigation";
import {
  Activity,
  Copy,
  Info,
  Loader2,
  Power,
  PowerOff,
  RotateCcw,
  ShieldBan,
  ShieldCheck,
  Trash2,
} from "lucide-react";
import { toast } from "sonner";
import {
  authFetch,
  type Router,
  type RouterStatus,
} from "@/lib/api";
import {
  ROUTER_ACTIONS,
  actionGate,
  type RouterActionId,
} from "@/lib/router-actions";
import { Wrench } from "lucide-react";
import { RouterSetupDialog } from "@/components/admin/router-setup-dialog";
import { RouterAccessPointsCard } from "@/components/admin/router-settings/access-points-card";
import { RouterAdminCredentialsCard } from "@/components/admin/router-settings/admin-credentials-card";
import { ConfirmActionDialog } from "@/components/admin/confirm-action-dialog";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";
import { copyToClipboard } from "@/lib/clipboard";

// UI-10/11/13: every action renders from the ROUTER_ACTIONS table and passes
// the same gate (online + fresh tunnel for tunnel-pushed class C, typed
// confirmation for class D). Two-phase applies keep the house pattern:
// preview script -> apply over tunnel -> honest per-op report -> script
// fallback when the push is unavailable.

type ScriptKind = "tether" | "metrics" | "reboot";

const SCRIPT_FOR_ACTION: Partial<Record<RouterActionId, ScriptKind>> = {
  tether: "tether",
  metrics: "metrics",
  reboot: "reboot",
};

const SCRIPT_TITLES: Record<ScriptKind, string> = {
  tether: ROUTER_ACTIONS.tether.label,
  metrics: ROUTER_ACTIONS.metrics.label,
  reboot: ROUTER_ACTIONS.reboot.label,
};

export function RouterManagementPanel({
  token,
  router,
  status,
  onSaved,
}: {
  token: string;
  router: Router;
  /** Live status: gates class C/D on tunnel reachability (UI-10). */
  status?: RouterStatus | null;
  onSaved: () => void;
}) {
  const nav = useRouter();
  const disabled = router.status === "disabled";
  const online = Boolean(status?.online);
  const [busy, setBusy] = useState<string | null>(null);
  const [script, setScript] = useState<{ title: string; rsc: string } | null>(
    null,
  );
  const [push, setPush] = useState<{
    applied?: boolean;
    attempted?: boolean;
    reason?: string;
    report?: { index: number; menu?: string; action?: string; ok: boolean; error?: string; note?: string }[];
  } | null>(null);
  const [loadingScript, setLoadingScript] = useState(false);
  const [confirming, setConfirming] = useState<RouterActionId | "delete" | null>(
    null,
  );
  const [setupOpen, setSetupOpen] = useState(false);
  const setupReturnFocus = useRef<HTMLElement | null>(null);

  // Gate freshness recomputes on every poll-driven re-render (15s) — the
  // same display-staleness pattern as the fleet card.
  // eslint-disable-next-line react-hooks/purity -- display-only gate age
  const now = Date.now();
  const gate = (id: RouterActionId) =>
    actionGate(ROUTER_ACTIONS[id], {
      online,
      lastHandshakeAt: status?.last_handshake_at,
      telemetryAt: status?.telemetry_at,
      disabled,
      now,
    });

  // Gated actions render wrapped in a native-title span: tooltips must work
  // on disabled buttons, which suppress pointer events.
  function renderGated(id: RouterActionId, node: React.ReactNode) {
    const g = gate(id);
    if (g.allowed) return node;
    return (
      <span title={g.reason} className="inline-flex cursor-not-allowed">
        {node}
      </span>
    );
  }

  async function patchStatus(next: "disabled" | "offline") {
    const action = next === "disabled" ? ROUTER_ACTIONS.disable : ROUTER_ACTIONS.enable;
    setBusy(action.id);
    try {
      const res = await authFetch(`/v1/routers/${router.id}`, token, {
        method: "PATCH",
        body: JSON.stringify({ status: next }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Could not update status");
        return;
      }
      toast.success(action.label + " — " + action.impact.split(".")[0].toLowerCase() + ".");
      onSaved();
    } catch {
      toast.error("Network error");
    } finally {
      setBusy(null);
    }
  }

  async function openScript(kind: ScriptKind, apply = false) {
    setLoadingScript(true);
    setScript({ title: SCRIPT_TITLES[kind], rsc: "" });
    setPush(null);
    const path =
      kind === "tether"
        ? `/v1/routers/${router.id}/tether-enable-rsc`
        : kind === "metrics"
          ? `/v1/routers/${router.id}/metrics-enable-rsc`
          : `/v1/routers/${router.id}/reboot-rsc`;
    try {
      const res = await authFetch(apply ? `${path}?apply=true` : path, token);
      if (!res.ok) {
        toast.error("Could not generate script");
        setScript(null);
        return;
      }
      const body = await res.json();
      setScript({ title: SCRIPT_TITLES[kind], rsc: body.rsc || "" });
      if (apply) {
        setPush({
          applied: body.applied,
          attempted: body.attempted,
          reason: body.reason,
          report: body.report,
        });
        if (body.applied) {
          toast.success(`Pushed to ${router.name}`);
        } else {
          toast.error(
            body.reason || "Could not push — use the script fallback below.",
          );
        }
      }
    } finally {
      setLoadingScript(false);
    }
  }

  /** UI-11: run a class C action as preview -> confirmed apply -> report. */
  async function runAction(id: RouterActionId) {
    const kind = SCRIPT_FOR_ACTION[id];
    if (!kind) return;
    setConfirming(null);
    await openScript(kind, true);
  }

  async function hardDelete() {
    setBusy("delete");
    try {
      const res = await authFetch(`/v1/routers/${router.id}`, token, {
        method: "DELETE",
      });
      if (res.status === 204) {
        toast.success("Router removed");
        nav.push("/admin/sites");
        return;
      }
      const body = await res.json().catch(() => ({}));
      toast.error(
        body.error?.message ||
          "Cannot delete — disable it instead if it has sales or access history.",
      );
      setConfirming(null);
    } catch {
      toast.error("Network error");
    } finally {
      setBusy(null);
    }
  }

  const scriptKindForTitle = (title: string): ScriptKind =>
    title === SCRIPT_TITLES.tether ? "tether" : title === SCRIPT_TITLES.reboot ? "reboot" : "metrics";

  const confirmedAction =
    confirming === "delete" ? ROUTER_ACTIONS.delete : confirming ? ROUTER_ACTIONS[confirming] : null;

  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <RouterAccessPointsCard token={token} routerId={router.id} online={online} />
      <RouterAdminCredentialsCard token={token} routerId={router.id} />
      <Card size="sm">
        <CardHeader>
          <CardTitle className="normal-case tracking-tight text-base">
            Lifecycle
          </CardTitle>
          <CardDescription>
            Disable hides the captive portal for this NAS and pauses new sales —
            reversible. Delete is permanent and only succeeds when the router
            has never sold access.
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-wrap gap-2">
          {disabled ? (
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={busy !== null}
              onClick={() => void patchStatus("offline")}
            >
              {busy === ROUTER_ACTIONS.enable.id ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <Power className="size-4" />
              )}
              {ROUTER_ACTIONS.enable.label}
            </Button>
          ) : (
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={busy !== null}
              onClick={() => void patchStatus("disabled")}
            >
              {busy === ROUTER_ACTIONS.disable.id ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <PowerOff className="size-4" />
              )}
              {ROUTER_ACTIONS.disable.label}
            </Button>
          )}
          {renderGated(
            "delete",
            <Button
              type="button"
              variant="destructive"
              size="sm"
              disabled={busy !== null || !gate("delete").allowed}
              onClick={() => setConfirming("delete")}
            >
              <Trash2 className="size-4" />
              Delete
            </Button>,
          )}
          <button
            type="button"
            onClick={(event) => {
              setupReturnFocus.current = event.currentTarget;
              setSetupOpen(true);
            }}
            className="inline-flex h-8 items-center gap-1.5 rounded-none border border-border bg-background px-3 text-xs font-semibold hover:border-primary hover:text-primary"
          >
            <Wrench className="size-3.5" />
            Resume setup
          </button>
        </CardContent>
      </Card>

      <Card size="sm">
        <CardHeader>
          <CardTitle className="normal-case tracking-tight text-base">
            Router operations
          </CardTitle>
          <CardDescription>
            {online
              ? "Pushed over the WireGuard tunnel after you confirm the impact."
              : "Tunnel is down: operations are gated. Generate the script and apply it on the router instead."}
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-wrap gap-2">
          {renderGated(
            "reboot",
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={!gate("reboot").allowed || busy !== null}
              onClick={() => setConfirming("reboot")}
            >
              <RotateCcw className="size-4" />
              {ROUTER_ACTIONS.reboot.label}
            </Button>,
          )}
          {renderGated(
            "hardening",
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={!gate("hardening").allowed || busy !== null}
              onClick={() => setConfirming("hardening")}
            >
              <ShieldCheck className="size-4" />
              {ROUTER_ACTIONS.hardening.label}
            </Button>,
          )}
          {renderGated(
            "metrics",
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={!gate("metrics").allowed || busy !== null}
              onClick={() => setConfirming("metrics")}
            >
              <Activity className="size-4" />
              {ROUTER_ACTIONS.metrics.label}
            </Button>,
          )}
          {renderGated(
            "tether",
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={!gate("tether").allowed || busy !== null}
              onClick={() => setConfirming("tether")}
            >
              <ShieldBan className="size-4" />
              {ROUTER_ACTIONS.tether.label}
            </Button>,
          )}
          <p className="mt-1 flex w-full items-start gap-1.5 text-[11px] text-muted-foreground">
            <Info className="mt-0.5 size-3 shrink-0" />
            Reboot keeps all configuration. Rebooting never factory-resets the router.
          </p>
        </CardContent>
      </Card>

      <Dialog
        open={script != null}
        onOpenChange={(open) => {
          if (!open) setScript(null);
        }}
      >
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{script?.title}</DialogTitle>
            <DialogDescription>
              {push?.applied
                ? "Applied to the router over WireGuard."
                : "Copy and paste into the MikroTik terminal, or apply over WireGuard."}
            </DialogDescription>
          </DialogHeader>
          {loadingScript ? (
            <Skeleton className="h-40 w-full" />
          ) : (
            <>
              {push ? (
                <div className="space-y-1 text-xs">
                  {push.report?.length ? (
                    <ul className="space-y-0.5 font-mono">
                      {push.report.map((r) => (
                        <li key={r.index} className={r.ok ? "text-emerald-600" : "text-destructive"}>
                          #{r.index} {r.menu} {r.action}:{" "}
                          {r.ok ? (r.note || "ok") : r.error}
                        </li>
                      ))}
                    </ul>
                  ) : null}
                  {!push.applied && push.reason ? (
                    <p className="text-destructive font-mono">{push.reason}</p>
                  ) : null}
                </div>
              ) : null}
              {!push?.applied ? (
                <pre className="max-h-[50vh] overflow-auto border bg-muted/40 p-3 font-mono text-[11px] leading-relaxed">
                  {script?.rsc}
                </pre>
              ) : null}
              {!push ? (
                <DialogFooter>
                  <Button
                    type="button"
                    variant="outline"
                    disabled={!script?.rsc}
                    onClick={() =>
                      void openScript(scriptKindForTitle(script?.title ?? ""), true)
                    }
                  >
                    Apply over WireGuard
                  </Button>
                </DialogFooter>
              ) : !push.applied && script?.rsc ? (
                <DialogFooter>
                  <Button
                    type="button"
                    disabled={!script?.rsc}
                    onClick={() => {
                      if (!script?.rsc) return;
                      void copyToClipboard(script.rsc).then((ok) => {
                        if (ok) toast.success("Script copied");
                      });
                    }}
                  >
                    <Copy className="size-4" />
                    Copy
                  </Button>
                </DialogFooter>
              ) : null}
            </>
          )}
        </DialogContent>
      </Dialog>

      <RouterSetupDialog
        token={token}
        routerId={router.id}
        open={setupOpen}
        onOpenChange={setSetupOpen}
        returnFocusRef={setupReturnFocus}
      />

      <ConfirmActionDialog
        open={confirmedAction != null}
        onOpenChange={(open) => {
          if (!open) setConfirming(null);
        }}
        action={confirmedAction ?? ROUTER_ACTIONS.reboot}
        routerName={router.name}
        busy={busy !== null}
        confirmLabel={confirming === "delete" ? "Delete permanently" : undefined}
        onConfirm={() => {
          if (confirming === "delete") void hardDelete();
          else if (confirming) void runAction(confirming);
        }}
      />
    </div>
  );
}
