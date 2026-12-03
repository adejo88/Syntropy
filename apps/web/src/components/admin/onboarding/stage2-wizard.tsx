"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useRouter as useNavRouter } from "next/navigation";
import {
  AlertCircle,
  ChevronLeft,
  ChevronRight,
  Loader2,
  Sparkles,
} from "lucide-react";
import { toast } from "sonner";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import {
  STAGE2_STEPS,
  acceptDefaultsSpec,
  applyStage2Spec,
  fetchStage2Wizard,
  previewStage2Spec,
  saveStage2Spec,
  serviceLabel,
  verifyStage2Guest,
  type RouterIface,
  type Stage2Preview,
  type Stage2Service,
  type Stage2Spec,
  type Stage2StepId,
  type Stage2WANType,
  type Stage2WizardView,
} from "@/lib/stage2";
import { cn } from "@/lib/utils";

const inputStyle =
  "h-10 rounded-none border-0 border-b border-border/60 bg-transparent px-0 text-sm text-foreground placeholder:text-muted-foreground/50 focus-visible:border-b-primary focus-visible:ring-0 focus:outline-none shadow-none";
const labelStyle =
  "text-[11px] font-bold uppercase tracking-wider text-muted-foreground";

const TIMEZONES = [
  "Africa/Lagos",
  "Africa/Accra",
  "Africa/Nairobi",
  "Africa/Johannesburg",
  "Africa/Cairo",
  "UTC",
  "Europe/London",
];

export function Stage2Wizard({
  token,
  routerId,
  onApplied,
}: {
  token: string;
  routerId: string;
  onApplied?: () => void;
}) {
  const nav = useNavRouter();
  const [view, setView] = useState<Stage2WizardView | null>(null);
  const [spec, setSpec] = useState<Stage2Spec | null>(null);
  const [step, setStep] = useState<Stage2StepId>("identity");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [preview, setPreview] = useState<Stage2Preview | null>(null);
  const [applyMsg, setApplyMsg] = useState<string | null>(null);
  const [confirmWAN, setConfirmWAN] = useState(false);

  const load = useCallback(async () => {
    setError(null);
    const next = await fetchStage2Wizard(token, routerId);
    setView(next);
    setSpec(next.spec);
    return next;
  }, [token, routerId]);

  useEffect(() => {
    let cancelled = false;
    const timer = window.setTimeout(() => {
      void load()
        .catch((e: unknown) => {
          if (!cancelled) setError(e instanceof Error ? e.message : "Could not load Configuration");
        })
        .finally(() => {
          if (!cancelled) setLoading(false);
        });
    }, 0);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [load]);

  // Poll while waiting for enroll or while applying.
  useEffect(() => {
    if (!view) return;
    const waitEnroll = !view.wizard_ready;
    const applying = view.provision_status === "configuring" && view.last_apply?.status !== "configured_unverified";
    if (!waitEnroll && !applying) return;
    const t = window.setInterval(() => {
      void load().catch(() => undefined);
    }, 2500);
    return () => window.clearInterval(t);
  }, [view, load]);

  const locked = useMemo(() => lockedNames(spec), [spec]);

  function patch(partial: Partial<Stage2Spec>) {
    setSpec((s) => (s ? { ...s, ...partial } : s));
    setPreview(null);
  }

  function patchService(mode: string, partial: Partial<Stage2Service>) {
    setSpec((s) => {
      if (!s) return s;
      const services = (s.services ?? []).map((svc) =>
        svc.mode === mode ? { ...svc, ...partial } : svc,
      );
      return { ...s, services };
    });
    setPreview(null);
  }

  async function onAcceptDefaults() {
    if (!view) return;
    const next = acceptDefaultsSpec(view.defaults);
    if (spec?.wan_pppoe_password_set) {
      next.wan_pppoe_password_set = true;
    }
    setSpec(next);
    setStep("preview");
    setBusy(true);
    setError(null);
    try {
      const p = await previewStage2Spec(token, routerId, next);
      setPreview(p);
      if (!p.valid) {
        toast.message("Defaults need a quick review", {
          description: "Check the highlighted issues before applying.",
        });
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "Preview failed");
    } finally {
      setBusy(false);
    }
  }

  async function goPreview() {
    if (!spec) return;
    setBusy(true);
    setError(null);
    try {
      const p = await previewStage2Spec(token, routerId, spec);
      setPreview(p);
      setStep("preview");
      if (!p.valid) {
        const first = p.issues.find((i) => i.severity === "error");
        if (first) toast.error(first.message);
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "Preview failed");
    } finally {
      setBusy(false);
    }
  }

  async function onSave() {
    if (!spec) return;
    setBusy(true);
    setError(null);
    try {
      const next = await saveStage2Spec(token, routerId, spec);
      setView(next);
      setSpec(next.spec);
      toast.success("Configuration saved");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Save failed");
    } finally {
      setBusy(false);
    }
  }

  async function onApply() {
    if (!spec) return;
    setBusy(true);
    setError(null);
    setApplyMsg(null);
    try {
      const result = await applyStage2Spec(token, routerId, {
        spec,
        confirmWanChange: wanChanged && confirmWAN,
      });
      setApplyMsg(result.apply_id ? `${result.message} Apply ID: ${result.apply_id}` : result.message);
      toast.success("Configuration queued. Watch this page for Ready.");
      setConfirmWAN(false);
      const next = await load();
      onApplied?.();
      if (next.provision_status === "ready") {
        nav.push(`/admin/routers/${routerId}`);
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "Apply failed");
    } finally {
      setBusy(false);
    }
  }

  async function onGuestVerified(method: "android" | "ios" | "manual") {
    setBusy(true);
    setError(null);
    try {
      await verifyStage2Guest(token, routerId, method);
      toast.success("Guest portal verification recorded");
      await load();
      onApplied?.();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Guest verification failed");
    } finally {
      setBusy(false);
    }
  }

  if (loading && !view) {
    return <Skeleton className="h-72 w-full" />;
  }
  if (!view || !spec) {
    return (
      <Alert variant="destructive">
        <AlertCircle className="size-4" />
        <AlertTitle>Could not load the wizard</AlertTitle>
        <AlertDescription>{error ?? "Unknown error"}</AlertDescription>
      </Alert>
    );
  }

  if (!view.wizard_ready) {
    return (
      <div className="space-y-4">
        <StatusStrip view={view} />
        <div className="rounded-none border border-border bg-card/40 p-6">
          <p className="text-sm font-semibold text-foreground">Waiting for enroll</p>
          <p className="mt-2 text-xs text-muted-foreground">
            {view.wizard_blocked_reason ||
              "Paste the Connect command. This form opens after the router enrolls and reports its interfaces."}
          </p>
        </div>
      </div>
    );
  }

  const applied = view.applied;
  const wanChanged = Boolean(
    view.day2 &&
      applied &&
      ((spec.wan_interface ?? "") !== (applied.wan_interface ?? "") ||
        (spec.wan_type ?? "dhcp") !== (applied.wan_type ?? "dhcp")),
  );
  const hsOn = Boolean(spec.services?.find((s) => s.mode === "hotspot" && s.enabled));
  const stepOrder = hsOn
    ? STAGE2_STEPS
    : STAGE2_STEPS.filter((s) => s.id !== "portal");
  const idx = stepOrder.findIndex((s) => s.id === step);
  const isLast = step === "preview";

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <StatusStrip view={view} />
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={busy}
          onClick={() => void onAcceptDefaults()}
        >
          <Sparkles className="size-3.5" />
          Accept defaults
        </Button>
      </div>

      {view.last_apply?.status === "configured_unverified" ? (
        <div className="space-y-3 rounded-none border border-amber-500/40 bg-amber-500/5 p-4">
          <p className="text-xs font-semibold text-foreground">Configuration verified — guest test required</p>
          <p className="text-xs text-muted-foreground">
            Join the hotspot as an unauthenticated guest, open the portal, and complete a voucher login.
            Record the result only after that real test passes.
          </p>
          <div className="flex flex-wrap gap-2">
            <Button type="button" size="sm" disabled={busy} onClick={() => void onGuestVerified("android")}>
              Android verified
            </Button>
            <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => void onGuestVerified("ios")}>
              iOS verified
            </Button>
            <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => void onGuestVerified("manual")}>
              Manual verification
            </Button>
          </div>
        </div>
      ) : null}

      {view.day2 ? (
        <p className="text-[11px] text-muted-foreground">
          Day-2 edit — changes are previewed against the last applied configuration.
          Changing the WAN type or interface can drop the tunnel; keep Winbox MAC
          or the factory LAN as a fallback.
        </p>
      ) : null}

      {error ? (
        <Alert variant="destructive">
          <AlertCircle className="size-4" />
          <AlertTitle className="text-xs">Error</AlertTitle>
          <AlertDescription className="text-xs">{error}</AlertDescription>
        </Alert>
      ) : null}

      <ol className="flex flex-wrap gap-1 text-[10px] font-bold uppercase tracking-wider">
        {stepOrder.map((s, i) => (
          <li key={s.id}>
            <button
              type="button"
              onClick={() => setStep(s.id)}
              className={cn(
                "rounded-none border px-2 py-1",
                s.id === step
                  ? "border-primary bg-primary/10 text-foreground"
                  : "border-border text-muted-foreground hover:text-foreground",
              )}
            >
              {i + 1}. {s.label}
            </button>
          </li>
        ))}
      </ol>

      {step === "identity" ? (
        <IdentityStep spec={spec} view={view} patch={patch} />
      ) : null}
      {step === "wan" ? (
        <WANStep
          spec={spec}
          view={view}
          patch={patch}
          wanChanged={wanChanged}
          confirmWAN={confirmWAN}
          onConfirmWAN={setConfirmWAN}
        />
      ) : null}
      {step === "services" ? (
        <ServicesStep
          spec={spec}
          view={view}
          locked={locked}
          patchService={patchService}
        />
      ) : null}
      {step === "addressing" ? (
        <AddressingStep spec={spec} patchService={patchService} />
      ) : null}
      {step === "portal" && hsOn ? (
        <PortalStep spec={spec} patchService={patchService} />
      ) : null}
      {step === "ops" ? (
        <OpsStep spec={spec} view={view} patch={patch} />
      ) : null}
      {step === "preview" ? (
        <PreviewStep
          view={view}
          preview={preview}
          applyMsg={applyMsg}
          busy={busy}
          onBuildPreview={() => void goPreview()}
        />
      ) : null}

      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border pt-3">
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={idx <= 0 || busy}
          onClick={() => setStep(stepOrder[Math.max(0, idx - 1)]?.id ?? "identity")}
        >
          <ChevronLeft className="size-4" />
          Back
        </Button>
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => void onSave()}>
            Save draft
          </Button>
          {isLast ? (
            <>
              <Button
                type="button"
                size="sm"
                disabled={busy || (wanChanged && !confirmWAN) || (!view.can_apply && view.provision_status !== "connected" && view.provision_status !== "failed" && view.provision_status !== "ready" && view.provision_status !== "configuring")}
                onClick={() => void onApply()}
              >
                {busy ? <Loader2 className="size-4 animate-spin" /> : null}
                Apply
              </Button>
            </>
          ) : (
            <Button
              type="button"
              size="sm"
              disabled={busy}
              onClick={() => {
                if (stepOrder[idx + 1]?.id === "preview") {
                  void goPreview();
                  return;
                }
                setStep(stepOrder[idx + 1]?.id ?? "preview");
              }}
            >
              Next
              <ChevronRight className="size-4" />
            </Button>
          )}
        </div>
      </div>
      {!view.can_apply && step === "preview" ? (
        <p className="text-[11px] text-muted-foreground">
          {view.online
            ? view.provision_status === "pending_paste"
              ? "Apply is enabled once the portal shows Connected."
              : view.day2 && (view.diff?.length ?? 0) === 0
                ? "No changes to apply."
                : "Review issues above before applying."
            : "The management tunnel must be online to apply. You can still save a draft and preview the change."}
        </p>
      ) : null}
    </div>
  );
}

function StatusStrip({ view }: { view: Stage2WizardView }) {
  const bits = [
    view.provision_status || "pending",
    view.online ? "tunnel online" : "tunnel offline",
    view.board_name,
    view.os_version ? `ROS ${view.os_version}` : null,
    view.day2 ? "day-2" : null,
    view.last_apply ? `apply ${view.last_apply.status}` : null,
    view.health?.config_ready ? "config verified" : null,
    view.health?.portal_ready ? "guest verified" : null,
  ].filter(Boolean);
  return (
    <div className="flex flex-wrap items-center gap-2 text-[11px] text-muted-foreground">
      {bits.map((b) => (
        <Badge key={String(b)} variant="outline" className="rounded-none font-mono text-[10px]">
          {b}
        </Badge>
      ))}
    </div>
  );
}

function IdentityStep({
  spec,
  view,
  patch,
}: {
  spec: Stage2Spec;
  view: Stage2WizardView;
  patch: (p: Partial<Stage2Spec>) => void;
}) {
  return (
    <div className="space-y-4 rounded-none border border-border bg-card/30 p-4">
      <Field label="Site">
        <select
          className={inputStyle}
          value={spec.site_id ?? ""}
          onChange={(e) => patch({ site_id: e.target.value })}
        >
          {(view.sites ?? []).map((s) => (
            <option key={s.id} value={s.id}>
              {s.name}
              {s.timezone ? ` (${s.timezone})` : ""}
            </option>
          ))}
        </select>
      </Field>
      <Field label="Display name">
        <Input
          className={inputStyle}
          value={spec.display_name ?? ""}
          onChange={(e) => patch({ display_name: e.target.value })}
        />
      </Field>
      <Field label="RouterOS identity" hint="2–64 characters: A–Z, a–z, 0–9, dot, underscore, hyphen">
        <Input
          className={inputStyle}
          value={spec.identity ?? ""}
          onChange={(e) => patch({ identity: e.target.value })}
        />
      </Field>
    </div>
  );
}

function WANStep({
  spec,
  view,
  patch,
  wanChanged,
  confirmWAN,
  onConfirmWAN,
}: {
  spec: Stage2Spec;
  view: Stage2WizardView;
  patch: (p: Partial<Stage2Spec>) => void;
  wanChanged: boolean;
  confirmWAN: boolean;
  onConfirmWAN: (v: boolean) => void;
}) {
  const type = (spec.wan_type ?? "dhcp") as Stage2WANType;
  return (
    <div className="space-y-4 rounded-none border border-border bg-card/30 p-4">
      {wanChanged ? (
        <div className="space-y-2 rounded-none border border-amber-500/40 bg-amber-500/5 p-3">
          <p className="text-xs text-amber-700 dark:text-amber-400">
            Changing the WAN interface or WAN type can drop the management tunnel.
            Preview the diff and keep Winbox MAC or the factory LAN reachable.
          </p>
          <label className="flex items-center gap-2 text-xs">
            <Checkbox
              checked={confirmWAN}
              onCheckedChange={(v) => onConfirmWAN(v === true)}
            />
            I understand this can drop the management tunnel
          </label>
        </div>
      ) : null}
      <Field label="WAN interface">
        <IfaceSelect
          inventory={view.inventory}
          value={spec.wan_interface}
          onChange={(v) => patch({ wan_interface: v })}
        />
      </Field>
      <Field label="WAN type">
        <select
          className={inputStyle}
          value={type}
          onChange={(e) => patch({ wan_type: e.target.value as Stage2WANType })}
        >
          <option value="dhcp">DHCP client (default)</option>
          <option value="static">Static address</option>
          <option value="pppoe_client">PPPoE client (uplink)</option>
        </select>
      </Field>
      {type === "static" ? (
        <>
          <Field label="WAN address (CIDR)">
            <Input
              className={inputStyle}
              placeholder="192.0.2.10/24"
              value={spec.wan_address ?? ""}
              onChange={(e) => patch({ wan_address: e.target.value })}
            />
          </Field>
          <Field label="Gateway">
            <Input
              className={inputStyle}
              value={spec.wan_gateway ?? ""}
              onChange={(e) => patch({ wan_gateway: e.target.value })}
            />
          </Field>
          <Field label="DNS servers">
            <Input
              className={inputStyle}
              placeholder="1.1.1.1,8.8.8.8"
              value={spec.wan_dns ?? ""}
              onChange={(e) => patch({ wan_dns: e.target.value })}
            />
          </Field>
        </>
      ) : null}
      {type === "pppoe_client" ? (
        <>
          <Field label="PPPoE username">
            <Input
              className={inputStyle}
              value={spec.wan_pppoe_user ?? ""}
              onChange={(e) => patch({ wan_pppoe_user: e.target.value })}
            />
          </Field>
          <Field label="PPPoE password">
            <Input
              className={inputStyle}
              type="password"
              autoComplete="new-password"
              placeholder={spec.wan_pppoe_password_set ? "unchanged" : ""}
              value={spec.wan_pppoe_password ?? ""}
              onChange={(e) => patch({ wan_pppoe_password: e.target.value })}
            />
          </Field>
        </>
      ) : null}
      <Field label="Out-of-band / management port" hint="Left on the factory LAN; never used as a customer port">
        <IfaceSelect
          inventory={view.inventory}
          value={spec.mgmt_port ?? ""}
          onChange={(v) => patch({ mgmt_port: v })}
          allowEmpty="None reserved"
        />
      </Field>
    </div>
  );
}

function ServicesStep({
  spec,
  view,
  locked,
  patchService,
}: {
  spec: Stage2Spec;
  view: Stage2WizardView;
  locked: Record<string, string>;
  patchService: (mode: string, partial: Partial<Stage2Service>) => void;
  patch?: (p: Partial<Stage2Spec>) => void;
}) {
  return (
    <div className="space-y-4">
      <p className="text-xs text-muted-foreground">
        Choose the hotspot interfaces or VLAN. WAN, the management tunnel, and a
        reserved OOB port cannot be customer ports. Device sharing and speed come from
        the voucher or plan via RADIUS — not from this form.
      </p>
      {(spec.services ?? []).filter((svc) => svc.mode === "hotspot").map((svc) => (
        <div key={svc.mode} className="space-y-3 rounded-none border border-border bg-card/30 p-4">
          <label className="flex items-center gap-3 text-sm">
            <Checkbox
              checked={svc.enabled}
              onCheckedChange={(v) => patchService(svc.mode, { enabled: v === true })}
            />
            <span className="font-semibold">{serviceLabel(svc.mode)}</span>
          </label>
          {svc.enabled ? (
            <>
              <Field label="Customer interfaces">
                <IfaceChecks
                  inventory={view.inventory}
                  locked={locked}
                  selected={svc.interfaces ?? []}
                  onChange={(interfaces) => patchService(svc.mode, { interfaces, complete_site_kit: false })}
                />
              </Field>
              <label className="flex items-center gap-2 text-xs">
                <Checkbox
                  checked={Boolean(svc.complete_site_kit)}
                  onCheckedChange={(v) =>
                    patchService(svc.mode, { complete_site_kit: v === true })
                  }
                />
                Complete site kit (leftover Ethernet except WAN and management)
              </label>
              <Field label="Optional VLAN ID" hint="Leave empty for an untagged guest bridge">
                <Input
                  className={inputStyle}
                  inputMode="numeric"
                  placeholder="none"
                  value={svc.vlan_id ? String(svc.vlan_id) : ""}
                  onChange={(e) =>
                    patchService(svc.mode, {
                      vlan_id: e.target.value ? Number(e.target.value) : 0,
                    })
                  }
                />
              </Field>
            </>
          ) : null}
        </div>
      ))}
      <p className="text-[11px] text-muted-foreground">
        Locked: {Object.entries(locked).map(([n, r]) => `${n} (${r})`).join(", ") || "none"}
      </p>
    </div>
  );
}

function AddressingStep({
  spec,
  patchService,
}: {
  spec: Stage2Spec;
  patchService: (mode: string, partial: Partial<Stage2Service>) => void;
}) {
  const enabled = (spec.services ?? []).filter((s) => s.enabled && s.mode === "hotspot");
  if (!enabled.length) {
    return (
      <p className="text-xs text-muted-foreground">
        Enable the hotspot first. Defaults use 10.20.0.0/16, allocated as a unique /24
        per router, staying clear of 192.168.88.0/24, the WireGuard tunnel, and CGNAT
        100.64.0.0/10.
      </p>
    );
  }
  return (
    <div className="space-y-4">
      <p className="text-xs text-muted-foreground">
        RFC1918 per-service subnets. They must not overlap the factory LAN
        (192.168.88.0/24), the management tunnel, CGNAT 100.64.0.0/10, or another
        router in this organization.
      </p>
      {enabled.map((svc) => (
        <div key={svc.mode} className="space-y-3 rounded-none border border-border bg-card/30 p-4">
          <p className="text-xs font-bold uppercase tracking-wider">{serviceLabel(svc.mode)}</p>
          <Field label="Gateway CIDR">
            <Input
              className={inputStyle}
              value={svc.gateway_cidr ?? ""}
              onChange={(e) => patchService(svc.mode, { gateway_cidr: e.target.value })}
            />
          </Field>
          <Field label="Address pool">
            <Input
              className={inputStyle}
              value={svc.pool_ranges ?? ""}
              onChange={(e) => patchService(svc.mode, { pool_ranges: e.target.value })}
            />
          </Field>
        </div>
      ))}
    </div>
  );
}

function PortalStep({
  spec,
  patchService,
}: {
  spec: Stage2Spec;
  patchService: (mode: string, partial: Partial<Stage2Service>) => void;
}) {
  const hs = spec.services?.find((s) => s.mode === "hotspot");
  if (!hs) return null;
  const httpsOn = Boolean(hs.https && hs.certificate);
  return (
    <div className="space-y-4 rounded-none border border-border bg-card/30 p-4">
      <Field label="Hotspot DNS name" hint="Default login.hotspot — used by the captive portal">
        <Input
          className={inputStyle}
          value={hs.dns_name ?? "login.hotspot"}
          onChange={(e) => patchService("hotspot", { dns_name: e.target.value })}
        />
      </Field>
      <Field
        label="TLS certificate name on the board"
        hint="HTTPS login is enabled automatically when a certificate is set. Do not use a self-signed default — it breaks captive-portal detection. Leave empty for HTTP-only login.hotspot."
      >
        <Input
          className={inputStyle}
          placeholder="none (HTTP only)"
          value={hs.certificate ?? ""}
          onChange={(e) =>
            patchService("hotspot", {
              certificate: e.target.value,
              https: e.target.value.trim().length > 0,
            })
          }
        />
      </Field>
      <p className="text-[11px] text-muted-foreground">
        HTTPS login: {httpsOn ? "on (certificate configured)" : "off (HTTP login.hotspot)"}
      </p>
      <Field label="Extra walled-garden hosts" hint="Comma-separated. Portal host is added automatically.">
        <Input
          className={inputStyle}
          placeholder="pay.example.com, otp.example.com"
          value={(hs.walled_garden ?? []).join(", ")}
          onChange={(e) =>
            patchService("hotspot", {
              walled_garden: e.target.value
                .split(",")
                .map((s) => s.trim())
                .filter(Boolean),
            })
          }
        />
      </Field>
      <Field label="Welcome / branding note" hint="Optional. Org branding already applies to the portal.">
        <Input
          className={inputStyle}
          value={hs.branding ?? ""}
          onChange={(e) => patchService("hotspot", { branding: e.target.value })}
        />
      </Field>
    </div>
  );
}

function OpsStep({
  spec,
  view,
  patch,
}: {
  spec: Stage2Spec;
  view: Stage2WizardView;
  patch: (p: Partial<Stage2Spec>) => void;
}) {
  return (
    <div className="space-y-4 rounded-none border border-border bg-card/30 p-4">
      <Field label="Timezone">
        <select
          className={inputStyle}
          value={spec.timezone ?? "Africa/Lagos"}
          onChange={(e) => patch({ timezone: e.target.value })}
        >
          {Array.from(new Set([spec.timezone, view.site_timezone, ...TIMEZONES].filter(Boolean))).map(
            (tz) => (
              <option key={tz} value={tz}>
                {tz}
              </option>
            ),
          )}
        </select>
      </Field>
      <Field label="NTP servers" hint="Use-peer-NTP from WAN DHCP is already on; this is the fallback.">
        <Input
          className={inputStyle}
          value={spec.ntp_servers ?? "time.cloudflare.com"}
          onChange={(e) => patch({ ntp_servers: e.target.value })}
        />
      </Field>
      {view.wireless || spec.wifi ? (
        <>
          <label className="flex items-center gap-2 text-sm">
            <Checkbox
              checked={Boolean(spec.wifi?.enabled)}
              onCheckedChange={(v) =>
                patch({
                  wifi: { ...(spec.wifi ?? { ssid: "", iface: "" }), enabled: v === true },
                })
              }
            />
            Configure Wi-Fi SSID
          </label>
          {spec.wifi?.enabled ? (
            <>
              <Field label="SSID">
                <Input
                  className={inputStyle}
                  value={spec.wifi?.ssid ?? ""}
                  onChange={(e) =>
                    patch({ wifi: { ...(spec.wifi ?? { enabled: true }), ssid: e.target.value, enabled: true } })
                  }
                />
              </Field>
              <Field label="Radio">
                <IfaceSelect
                  inventory={view.inventory.filter((i) => /wifi|wlan|wireless/i.test(`${i.type} ${i.name}`))}
                  value={spec.wifi?.iface ?? ""}
                  onChange={(v) =>
                    patch({ wifi: { ...(spec.wifi ?? { enabled: true, ssid: "" }), iface: v, enabled: true } })
                  }
                />
              </Field>
              <Field label="Country (optional)">
                <Input
                  className={inputStyle}
                  placeholder="NG"
                  value={spec.wifi?.country ?? ""}
                  onChange={(e) =>
                    patch({
                      wifi: { ...(spec.wifi ?? { enabled: true, ssid: "" }), country: e.target.value, enabled: true },
                    })
                  }
                />
              </Field>
            </>
          ) : null}
        </>
      ) : (
        <p className="text-xs text-muted-foreground">No wireless radio was reported at enroll.</p>
      )}
      <p className="text-[11px] text-muted-foreground">
        Speeds and how many devices a voucher may share are set on the package, not here.
        They are pushed as RADIUS attributes (Mikrotik-Rate-Limit, Simultaneous-Use).
      </p>
    </div>
  );
}

function PreviewStep({
  view,
  preview,
  applyMsg,
  busy,
  onBuildPreview,
}: {
  view: Stage2WizardView;
  preview: Stage2Preview | null;
  applyMsg: string | null;
  busy: boolean;
  onBuildPreview: () => void;
}) {
  const issues = preview?.issues ?? view.issues ?? [];
  const warnings = preview?.warnings ?? view.warnings ?? [];
  const diff = preview?.diff ?? view.diff ?? [];
  const steps = preview?.plan.steps ?? [];
  return (
    <div className="space-y-4">
      {!preview ? (
        <Button type="button" variant="outline" size="sm" disabled={busy} onClick={onBuildPreview}>
          Build preview
        </Button>
      ) : null}
      {applyMsg ? (
        <div className="rounded-none border border-emerald-500/40 bg-emerald-500/5 p-3 text-xs">{applyMsg}</div>
      ) : null}
      {issues.filter((i) => i.severity === "error").length ? (
        <Alert variant="destructive">
          <AlertTitle className="text-xs">Needs attention</AlertTitle>
          <AlertDescription>
            <ul className="mt-1 list-disc space-y-1 pl-4 text-xs">
              {issues
                .filter((i) => i.severity === "error")
                .map((i) => (
                  <li key={i.field + i.code}>{i.message}</li>
                ))}
            </ul>
          </AlertDescription>
        </Alert>
      ) : null}
      {warnings.length ? (
        <div className="rounded-none border border-border bg-card/40 p-3 text-[11px] text-muted-foreground">
          <p className="font-bold uppercase tracking-wider text-foreground">Notes</p>
          <ul className="mt-1 list-disc space-y-1 pl-4">
            {warnings.map((w) => (
              <li key={w.slice(0, 48)}>{w}</li>
            ))}
          </ul>
        </div>
      ) : null}
      <div className="rounded-none border border-border bg-card/30 p-4">
        <p className="text-xs font-bold uppercase tracking-wider">Diff vs last applied</p>
        {diff.length === 0 ? (
          <p className="mt-2 text-xs text-muted-foreground">
            {view.day2 ? "No changes since the last apply." : "This will be the first apply."}
          </p>
        ) : (
          <ul className="mt-2 space-y-1 font-mono text-[11px]">
            {diff.map((d) => (
              <li key={d.field}>
                <span className="text-muted-foreground">{d.field}:</span>{" "}
                <span className="line-through opacity-60">{d.before || "—"}</span>
                {" → "}
                <span>{d.after || "—"}</span>
              </li>
            ))}
          </ul>
        )}
      </div>
      <div className="rounded-none border border-border bg-card/30 p-4">
        <p className="text-xs font-bold uppercase tracking-wider">RouterOS steps</p>
        {steps.length === 0 ? (
          <p className="mt-2 text-xs text-muted-foreground">Build the preview to see the plan.</p>
        ) : (
          <ol className="mt-2 space-y-1 text-xs">
            {steps.map((s, i) => (
              <li key={s.id} className="flex items-center gap-2">
                <span className="font-mono text-muted-foreground">{i + 1}.</span>
                <span>{s.name}</span>
                {s.beta ? (
                  <Badge variant="outline" className="rounded-none text-[10px] uppercase">
                    Beta
                  </Badge>
                ) : null}
                <span className="font-mono text-[10px] text-muted-foreground">{s.op_count} ops</span>
              </li>
            ))}
          </ol>
        )}
      </div>
    </div>
  );
}

function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: React.ReactNode;
}) {
  return (
    <div className="space-y-1">
      <Label className={labelStyle}>{label}</Label>
      {children}
      {hint ? <p className="text-[11px] text-muted-foreground">{hint}</p> : null}
    </div>
  );
}

function IfaceSelect({
  inventory,
  value,
  onChange,
  allowEmpty,
}: {
  inventory: RouterIface[];
  value: string;
  onChange: (v: string) => void;
  allowEmpty?: string;
}) {
  return (
    <select className={inputStyle} value={value} onChange={(e) => onChange(e.target.value)}>
      {allowEmpty ? <option value="">{allowEmpty}</option> : null}
      {inventory.map((i) => (
        <option key={i.name} value={i.name}>
          {i.name}
          {i.type ? ` (${i.type})` : ""}
          {i.is_wan_candidate ? " — WAN candidate" : ""}
        </option>
      ))}
    </select>
  );
}

function IfaceChecks({
  inventory,
  locked,
  selected,
  onChange,
}: {
  inventory: RouterIface[];
  locked: Record<string, string>;
  selected: string[];
  onChange: (names: string[]) => void;
}) {
  return (
    <ul className="grid gap-2 sm:grid-cols-2">
      {inventory.map((i) => {
        const reason = customerPortLock(i.name, locked);
        const checked = selected.includes(i.name) && !reason;
        return (
          <li key={i.name}>
            <label
              className={cn(
                "flex items-start gap-2 text-xs",
                reason ? "cursor-not-allowed opacity-50" : "",
              )}
            >
              <Checkbox
                checked={checked}
                disabled={Boolean(reason)}
                onCheckedChange={(v) => {
                  if (reason) return;
                  if (v === true) onChange([...selected, i.name]);
                  else onChange(selected.filter((n) => n !== i.name));
                }}
                className="mt-0.5"
              />
              <span>
                <span className="font-medium">{i.name}</span>
                {i.type ? <span className="text-muted-foreground"> · {i.type}</span> : null}
                {reason ? (
                  <span className="block text-[10px] text-muted-foreground">Locked: {reason}</span>
                ) : null}
              </span>
            </label>
          </li>
        );
      })}
    </ul>
  );
}

function customerPortLock(name: string, locked: Record<string, string>): string | undefined {
  const n = name.toLowerCase();
  if (locked[n]) return locked[n];
  if (
    n === "lo" ||
    n.startsWith("bridge") ||
    n.startsWith("vlan") ||
    n.startsWith("wg") ||
    n.startsWith("gre") ||
    n.startsWith("ovpn")
  ) {
    return "not a customer port";
  }
  return undefined;
}

function lockedNames(spec: Stage2Spec | null): Record<string, string> {
  const out: Record<string, string> = { "wg-syntropy": "management tunnel" };
  if (!spec) return out;
  if (spec.wan_interface) out[spec.wan_interface.toLowerCase()] = "WAN uplink";
  if (spec.mgmt_port) out[spec.mgmt_port.toLowerCase()] = "management / OOB port";
  return out;
}

