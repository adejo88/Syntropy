"use client";

import { Suspense, useCallback, useEffect, useMemo, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import {
  AlertCircle,
  Check,
  ChevronLeft,
  ChevronRight,
  Globe,
  Loader2,
  Server,
} from "lucide-react";
import { toast } from "sonner";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { WizardShell } from "@/components/admin/onboarding/wizard-shell";
import { InstallStepBody } from "@/components/admin/onboarding/install-step";
import { FinishStepBody } from "@/components/admin/onboarding/finish-step";
import { Stage2Wizard } from "@/components/admin/onboarding/stage2-wizard";
import {
  authFetch,
  fetchBootstrapArtifacts,
  fetchRouterStatuses,
  type BootstrapArtifactRow,
  type Router,
  type RouterBootstrap,
  type RouterStatus,
  type Site,
} from "@/lib/api";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { toast as sonner } from "sonner";

// B3 — Add Router wizard (onboarding-ux-redesign §3): identity → install ★ →
// finish. Replaces the register-sheet + bootstrap-dialog handoff. The
// install state (artifact + stage) lives server-side, so Save & exit is
// honest: the fleet card resumes it until B4 lands.

type StepId = "identity" | "install" | "configure" | "finish";

const STEPS = [
  { id: "identity", label: "Identity", hint: "Name, portal URL, uplink" },
  { id: "install", label: "Install", hint: "One command, wire per map, watch stages" },
  { id: "configure", label: "Configure", hint: "Interfaces, services, preview & apply" },
  { id: "finish", label: "Finish", hint: "Readiness after Configuration" },
] as const;

// Sera form style — same underline input language as create sheets.
const inputStyle =
  "h-10 rounded-none border-0 border-b border-border/60 bg-transparent px-0 text-sm text-foreground placeholder:text-muted-foreground/50 focus-visible:border-b-primary focus-visible:ring-0 focus:outline-none shadow-none";

const labelStyle =
  "text-[11px] font-bold uppercase tracking-wider text-muted-foreground";

function WizardInner() {
  const nav = useRouter();
  const params = useSearchParams();
  const { token, logout } = useAdminSession();
  const preselectedSite = params.get("site") ?? "";

  const [step, setStep] = useState<StepId>("identity");
  const [sites, setSites] = useState<Site[]>([]);
  const [siteId, setSiteId] = useState(preselectedSite);
  const [siteName, setSiteName] = useState("");

  // Step 1 fields
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [slugTouched, setSlugTouched] = useState(false);
  const [hotspotDns, setHotspotDns] = useState("");
  const [wan, setWan] = useState("ether1");
  const [advanced, setAdvanced] = useState(false);
  const [mgmtPort, setMgmtPort] = useState("");
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});

  // Step 2/3 state
  const [router, setRouter] = useState<Router | null>(null);
  const [boot, setBoot] = useState<RouterBootstrap | null>(null);
  const [status, setStatus] = useState<RouterStatus | null>(null);
  const [mode, setMode] = useState<"seed" | "full">("seed");
  const [keyedDoor, setKeyedDoor] = useState(false);
  const [artifacts, setArtifacts] = useState<BootstrapArtifactRow[] | null>(null);
  const [tick, setTick] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (step !== "install" || !router) return;
    const id = window.setInterval(() => setTick((t) => t + 1), 1000);
    return () => window.clearInterval(id);
  }, [step, router]);

  useEffect(() => {
    let ignore = false;
    authFetch("/v1/sites", token)
      .then(async (res) => {
        if (!res.ok) return;
        const body = await res.json();
        if (ignore) return;
        const list: Site[] = body.items ?? body ?? [];
        setSites(list);
        const sel = list.find((s) => s.id === (preselectedSite || siteId));
        if (sel) setSiteName(sel.name);
      })
      .catch(() => {});
    return () => {
      ignore = true;
    };
  }, [token, preselectedSite, siteId]);

  const pollStatus = useCallback(async () => {
    if (!router) return;
    try {
      const map = await fetchRouterStatuses(token, [router.id], 1);
      setStatus(map.get(router.id) ?? null);
    } catch {
      /* ignore */
    }
  }, [token, router]);

  useEffect(() => {
    if (step !== "install" || !router) return;
    const t = window.setTimeout(() => void pollStatus(), 0);
    const id = window.setInterval(() => void pollStatus(), 5000);
    return () => {
      window.clearTimeout(t);
      window.clearInterval(id);
    };
  }, [step, router, pollStatus]);

  const loadArtifacts = useCallback(async () => {
    if (!router) return;
    try {
      setArtifacts(await fetchBootstrapArtifacts(token, router.id));
    } catch {
      /* banner is advisory */
    }
  }, [token, router]);

  useEffect(() => {
    if (step !== "install" || !router) return;
    let ignore = false;
    fetchBootstrapArtifacts(token, router.id)
      .then((data) => {
        if (!ignore) setArtifacts(data);
      })
      .catch(() => {});
    return () => {
      ignore = true;
    };
  }, [step, router, token]);

  const autoSlug = (v: string) =>
    v
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-|-$/g, "");

  const derivedDns = slug ? `${slug}.wifi` : "login.hotspot";

  const submitIdentity = async () => {
    const errs: Record<string, string> = {};
    if (!siteId) errs.siteId = "Pick the site where this router is installed.";
    if (name.trim().length < 2) errs.name = "Give the router a name.";
    if (!/^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$/.test(slug))
      errs.slug = "Lowercase letters, numbers and dashes (2–64 chars).";
    if (!/^[a-z0-9][a-z0-9-]*\.[a-z0-9][a-z0-9-]*$/.test(hotspotDns || derivedDns))
      errs.hotspotDns = "Needs a dot, e.g. login.hotspot or main.wifi.";
    if (!/^[a-zA-Z0-9]+$/.test(wan.trim())) errs.wan = "Interface name, e.g. ether1.";
    setFieldErrors(errs);
    if (Object.keys(errs).length > 0) return;

    setLoading(true);
    setError(null);
    try {
      const res = await authFetch("/v1/routers", token, {
        method: "POST",
        body: JSON.stringify({
          site_id: siteId,
          name: name.trim(),
          portal_slug: slug,
          enforcement_mode: "radius",
          hotspot_login_base_url: "http://10.10.0.1/login",
        }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        const msg = body.error?.message || `Registration failed (${res.status})`;
        if (res.status === 409 || /unique|duplicate|exists/i.test(msg)) {
          setFieldErrors({ slug: "That portal URL is taken across all of Syntropy — pick another." });
          return;
        }
        setError(msg);
        return;
      }
      const created = (await res.json()) as Router;
      setRouter(created);
      setStep("install");
      void generateSeed(created);
    } catch {
      setError("Network error. Could not reach Syntropy API.");
    } finally {
      setLoading(false);
    }
  };

  const generateSeed = useCallback(
    async (r: Router, opts?: { rotate?: boolean; keyed?: boolean }) => {
      setLoading(true);
      setError(null);
      try {
        const res = await authFetch(`/v1/routers/${r.id}/bootstrap`, token, {
          method: "POST",
          body: JSON.stringify({
            mode: opts?.keyed ? "full" : "seed",
            rotate: Boolean(opts?.rotate),
            wan_interface: wan.trim() || "ether1",
            hotspot_dns_name: hotspotDns.trim() || derivedDns,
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
        void loadArtifacts();
      } catch {
        setError("Network error while generating the script.");
      } finally {
        setLoading(false);
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps -- derived dns is stable per slug
    [token, wan, hotspotDns, derivedDns, loadArtifacts],
  );

  const downloadRsc = () => {
    if (!boot?.rsc) return;
    const blob = new Blob([boot.rsc], { type: "text/plain" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `syntropy-${slug}-setup.rsc`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const superseded = useMemo(
    () =>
      Boolean(
        boot?.artifact_id &&
          artifacts?.some((a) => !a.superseded && a.id !== boot.artifact_id),
      ),
    [boot, artifacts],
  );

  // eslint-disable-next-line react-hooks/purity -- display-only token age
  const nowMs = Date.now() + tick * 0; // re-rendered by the 1s tick
  const siteLabel = siteName || sites.find((s) => s.id === siteId)?.name || "";

  return (
    <AdminShell
      title="Add router"
      subtitle={siteLabel ? `Install a router at ${siteLabel}` : undefined}
      onLogout={logout}
    >
      <Suspense fallback={null}>
        <WizardWrapped
          step={step}
          setStep={setStep}
          steps={STEPS}
          siteLabel={siteLabel}
        >
          {error ? (
            <Alert variant="destructive" className="mb-4">
              <AlertCircle className="size-4" />
              <AlertTitle className="text-xs">Error</AlertTitle>
              <AlertDescription className="text-xs">{error}</AlertDescription>
            </Alert>
          ) : null}

          {step === "identity" ? (
            <IdentityStep
              sites={sites}
              siteId={siteId}
              setSiteId={(v) => {
                setSiteId(v);
                setSiteName(sites.find((s) => s.id === v)?.name ?? "");
              }}
              name={name}
              setName={(v) => {
                setName(v);
                if (!slugTouched) setSlug(autoSlug(v));
              }}
              slug={slug}
              setSlug={(v) => {
                setSlugTouched(true);
                setSlug(v);
              }}
              hotspotDns={hotspotDns}
              setHotspotDns={setHotspotDns}
              derivedDns={derivedDns}
              wan={wan}
              setWan={setWan}
              advanced={advanced}
              setAdvanced={setAdvanced}
              mgmtPort={mgmtPort}
              setMgmtPort={setMgmtPort}
              errors={fieldErrors}
              loading={loading}
              onSubmit={() => void submitIdentity()}
            />
          ) : null}

          {step === "install" && router ? (
            <InstallStepBody
              router={router}
              boot={boot}
              status={status}
              mode={mode}
              portalSlug={slug}
              superseded={superseded}
              nowMs={nowMs}
              busy={loading}
              onGenerate={(opts) => void generateSeed(router, opts)}
              onDownload={downloadRsc}
              keyedDoor={keyedDoor}
              setKeyedDoor={setKeyedDoor}
            />
          ) : null}

          {step === "install" && !router ? (
            <Skeleton className="h-64 w-full" />
          ) : null}

          {step === "configure" && router ? (
            <Stage2Wizard
              token={token}
              routerId={router.id}
              onApplied={() => {
                sonner.success("Configuration update recorded");
              }}
            />
          ) : null}

          {step === "configure" && !router ? (
            <Skeleton className="h-64 w-full" />
          ) : null}

          {step === "finish" && router ? (
            <FinishStepBody
              router={router}
              status={status}
              token={token}
              onRouterUpdated={(r) => {
                setRouter(r);
                sonner.success("Router updated");
              }}
            />
          ) : null}
        </WizardWrapped>
      </Suspense>
    </AdminShell>
  );
}

// Presentational wrapper: keeps the WizardShell in one place.
function WizardWrapped({
  children,
  ...rest
}: {
  step: StepId;
  setStep: (s: StepId) => void;
  steps: readonly { id: string; label: string; hint: string }[];
  siteLabel: string;
  children: React.ReactNode;
}) {
  return (
    <WizardShell
      siteName={rest.siteLabel}
      steps={[...rest.steps]}
      current={rest.step}
      onStepClick={(id) => rest.setStep(id as StepId)}
      exitHref="/admin/sites"
      footer={
        <>
          {rest.step !== "identity" ? (
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() =>
                rest.setStep(
                  rest.step === "finish"
                    ? "configure"
                    : rest.step === "configure"
                      ? "install"
                      : "identity",
                )
              }
            >
              <ChevronLeft className="size-4" />
              Back
            </Button>
          ) : (
            <span />
          )}
          {rest.step === "install" ? (
            <Button type="button" size="sm" onClick={() => rest.setStep("configure")}>
              Next: Configure
              <ChevronRight className="size-4" />
            </Button>
          ) : null}
          {rest.step === "configure" ? (
            <Button type="button" size="sm" variant="outline" onClick={() => rest.setStep("finish")}>
              Next: Finish
              <ChevronRight className="size-4" />
            </Button>
          ) : null}
        </>
      }
    >
      {children}
    </WizardShell>
  );
}

function ReadyItem({
  done,
  label,
  hint,
}: {
  done: boolean;
  label: string;
  hint?: string;
}) {
  return (
    <li className="flex items-center gap-2">
      <span
        className={`flex size-4 items-center justify-center rounded-none text-[10px] font-bold ${
          done ? "bg-emerald-500 text-white" : "border border-border bg-muted text-muted-foreground"
        }`}
      >
        {done ? <Check className="size-3" /> : ""}
      </span>
      <span className={done ? "text-foreground" : "text-muted-foreground"}>
        {label}
        {hint && !done ? <span className="text-muted-foreground/70"> — {hint}</span> : null}
      </span>
    </li>
  );
}

function IdentityStep(props: {
  sites: Site[];
  siteId: string;
  setSiteId: (v: string) => void;
  name: string;
  setName: (v: string) => void;
  slug: string;
  setSlug: (v: string) => void;
  hotspotDns: string;
  setHotspotDns: (v: string) => void;
  derivedDns: string;
  wan: string;
  setWan: (v: string) => void;
  advanced: boolean;
  setAdvanced: (v: boolean) => void;
  mgmtPort: string;
  setMgmtPort: (v: string) => void;
  errors: Record<string, string>;
  loading: boolean;
  onSubmit: () => void;
}) {
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        props.onSubmit();
      }}
      className="space-y-5"
    >
      <div className="rounded-none border border-border bg-card/40 p-5">
        <p className="flex items-center gap-2 border-b border-border/60 pb-3 text-xs font-bold uppercase tracking-wider text-foreground">
          <Server className="size-4 text-primary" />
          Router identity
        </p>
        <div className="mt-4 grid gap-5 sm:grid-cols-2">
          <div className="space-y-2">
            <Label htmlFor="w-name" className={labelStyle}>
              Router name <span className="text-destructive">*</span>
            </Label>
            <Input
              id="w-name"
              className={inputStyle}
              value={props.name}
              onChange={(e) => props.setName(e.target.value)}
              placeholder="e.g. Gate Router"
              autoFocus
            />
            {props.errors.name ? <p className="text-xs text-destructive">{props.errors.name}</p> : null}
          </div>
          <div className="space-y-2">
            <Label htmlFor="w-slug" className={labelStyle}>
              Portal slug <span className="text-destructive">*</span>
            </Label>
            <Input
              id="w-slug"
              className={`${inputStyle} font-mono`}
              value={props.slug}
              onChange={(e) => props.setSlug(e.target.value)}
              placeholder="gate-router"
            />
            <p className="text-[11px] text-muted-foreground">
              Public URL: <span className="font-mono text-primary">/p/{props.slug || "…"}</span> · unique
              across all of Syntropy
            </p>
            {props.errors.slug ? <p className="text-xs text-destructive">{props.errors.slug}</p> : null}
          </div>
          <div className="space-y-2 sm:col-span-2">
            <Label htmlFor="w-site" className={labelStyle}>
              Site <span className="text-destructive">*</span>
            </Label>
            <select
              id="w-site"
              className="h-10 w-full rounded-none border-0 border-b border-border/60 bg-transparent px-0 py-2 text-sm focus:border-b-primary focus:outline-none"
              value={props.siteId}
              onChange={(e) => props.setSiteId(e.target.value)}
            >
              <option value="">Select a site…</option>
              {props.sites.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
            {props.errors.siteId ? <p className="text-xs text-destructive">{props.errors.siteId}</p> : null}
          </div>
        </div>
      </div>

      <div className="rounded-none border border-border bg-card/40 p-5">
        <p className="flex items-center gap-2 border-b border-border/60 pb-3 text-xs font-bold uppercase tracking-wider text-foreground">
          <Globe className="size-4 text-primary" />
          Captive portal &amp; uplink
        </p>
        <div className="mt-4 grid gap-5 sm:grid-cols-2">
          <div className="space-y-2">
            <Label htmlFor="w-dns" className={labelStyle}>
              Hotspot login domain <span className="text-destructive">*</span>
            </Label>
            <Input
              id="w-dns"
              className={`${inputStyle} font-mono`}
              value={props.hotspotDns}
              onChange={(e) => props.setHotspotDns(e.target.value)}
              placeholder={props.derivedDns}
            />
            <p className="text-[11px] text-muted-foreground">
              On-site only — resolves to 10.10.0.1 via the router. Default:{" "}
              <span className="font-mono">{props.derivedDns}</span>
            </p>
            {props.errors.hotspotDns ? (
              <p className="text-xs text-destructive">{props.errors.hotspotDns}</p>
            ) : null}
          </div>
          <div className="space-y-2">
            <Label htmlFor="w-wan" className={labelStyle}>
              WAN uplink <span className="text-destructive">*</span>
            </Label>
            <Input
              id="w-wan"
              className={`${inputStyle} font-mono`}
              value={props.wan}
              onChange={(e) => props.setWan(e.target.value)}
              placeholder="ether1"
            />
            <p className="text-[11px] text-muted-foreground">
              The port your internet comes in on.
            </p>
            {props.errors.wan ? <p className="text-xs text-destructive">{props.errors.wan}</p> : null}
          </div>
        </div>
      </div>

      <div className="rounded-none border border-border bg-card/30 p-4">
        <button
          type="button"
          onClick={() => props.setAdvanced(!props.advanced)}
          className="flex w-full items-center justify-between text-xs font-bold uppercase tracking-wider text-muted-foreground hover:text-foreground"
        >
          Advanced
          <ChevronRight className={`size-3.5 transition-transform ${props.advanced ? "rotate-90" : ""}`} />
        </button>
        {props.advanced ? (
          <div className="mt-4 space-y-4">
            <div className="space-y-2">
              <Label htmlFor="w-mgmt" className={labelStyle}>
                Management port (OOB)
              </Label>
              <Input
                id="w-mgmt"
                className={`${inputStyle} font-mono`}
                value={props.mgmtPort}
                onChange={(e) => props.setMgmtPort(e.target.value)}
                placeholder="Auto — first free ether port"
              />
              <p className="text-[11px] text-muted-foreground">
                Reserves one port for out-of-band access at 192.168.88.1. Leave blank to auto-pick.
              </p>
            </div>
          </div>
        ) : null}
      </div>

      <div className="flex justify-end">
        <Button type="submit" size="sm" disabled={props.loading} className="gap-2">
          {props.loading ? <Loader2 className="size-4 animate-spin" /> : null}
          Continue to install
          <ChevronRight className="size-4" />
        </Button>
      </div>
    </form>
  );
}

export default function AddRouterPage() {
  return (
    <Suspense fallback={<Skeleton className="h-64 w-full" />}>
      <WizardInner />
    </Suspense>
  );
}
