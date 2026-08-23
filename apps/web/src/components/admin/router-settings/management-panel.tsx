"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import {
  Activity,
  Copy,
  Loader2,
  Power,
  PowerOff,
  RotateCcw,
  ShieldBan,
  Trash2,
} from "lucide-react";
import { toast } from "sonner";
import {
  authFetch,
  type Router,
} from "@/lib/api";
import { RouterBootstrapDialog } from "@/components/admin/router-bootstrap-dialog";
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

export function RouterManagementPanel({
  token,
  router,
  onSaved,
}: {
  token: string;
  router: Router;
  onSaved: () => void;
}) {
  const nav = useRouter();
  const disabled = router.status === "disabled";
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
  const [confirmDelete, setConfirmDelete] = useState(false);

  async function patchStatus(status: "disabled" | "offline") {
    setBusy(status);
    try {
      const res = await authFetch(`/v1/routers/${router.id}`, token, {
        method: "PATCH",
        body: JSON.stringify({ status }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Could not update status");
        return;
      }
      toast.success(status === "disabled" ? "Router disabled" : "Router enabled");
      onSaved();
    } catch {
      toast.error("Network error");
    } finally {
      setBusy(null);
    }
  }

  async function openScript(kind: "tether" | "metrics" | "reboot", apply = false) {
    setLoadingScript(true);
    setScript({ title: kind, rsc: "" });
    setPush(null);
    const path =
      kind === "tether"
        ? `/v1/routers/${router.id}/tether-enable-rsc`
        : kind === "metrics"
          ? `/v1/routers/${router.id}/metrics-enable-rsc`
          : `/v1/routers/${router.id}/reboot-rsc`;
    const titles = {
      tether: "Block tethering",
      metrics: "Enable live metrics",
      reboot: "Reboot router",
    };
    try {
      const res = await authFetch(apply ? `${path}?apply=true` : path, token);
      if (!res.ok) {
        toast.error("Could not generate script");
        setScript(null);
        return;
      }
      const body = await res.json();
      setScript({ title: titles[kind], rsc: body.rsc || "" });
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
      setConfirmDelete(false);
    } catch {
      toast.error("Network error");
    } finally {
      setBusy(null);
    }
  }

  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <Card size="sm">
        <CardHeader>
          <CardTitle className="normal-case tracking-tight text-base">
            Lifecycle
          </CardTitle>
          <CardDescription>
            Disable hides the captive portal for this NAS. Delete is only
            allowed when the router has never sold access.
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
              {busy === "offline" ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <Power className="size-4" />
              )}
              Enable
            </Button>
          ) : (
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={busy !== null}
              onClick={() => void patchStatus("disabled")}
            >
              {busy === "disabled" ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <PowerOff className="size-4" />
              )}
              Disable
            </Button>
          )}
          <Button
            type="button"
            variant="destructive"
            size="sm"
            disabled={busy !== null}
            onClick={() => setConfirmDelete(true)}
          >
            <Trash2 className="size-4" />
            Delete
          </Button>
          <RouterBootstrapDialog
            token={token}
            routerId={router.id}
            routerName={router.name}
            portalSlug={router.portal_slug}
          />
        </CardContent>
      </Card>

      <Card size="sm">
        <CardHeader>
          <CardTitle className="normal-case tracking-tight text-base">
            Scripts
          </CardTitle>
          <CardDescription>
            Paste in MikroTik New Terminal over WireGuard. Reboot does not
            factory-reset.
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-wrap gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void openScript("tether")}
          >
            <ShieldBan className="size-4" />
            Block tethering
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void openScript("metrics")}
          >
            <Activity className="size-4" />
            Enable metrics
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void openScript("reboot")}
          >
            <RotateCcw className="size-4" />
            Reboot script
          </Button>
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
                      void openScript(
                        script?.title === "Block tethering"
                          ? "tether"
                          : script?.title === "Reboot router"
                            ? "reboot"
                            : "metrics",
                        true,
                      )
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

      <Dialog open={confirmDelete} onOpenChange={setConfirmDelete}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Delete {router.name}?</DialogTitle>
            <DialogDescription>
              Permanent. Fails if this NAS has entitlements or payments — use
              Disable instead.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setConfirmDelete(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={busy === "delete"}
              onClick={() => void hardDelete()}
            >
              {busy === "delete" ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <Trash2 className="size-4" />
              )}
              Delete
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
