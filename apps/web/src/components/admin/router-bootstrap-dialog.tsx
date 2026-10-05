"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import {
  AlertCircle,
  AlertTriangle,
  ArrowRight,
  Check,
  CheckCircle2,
  ChevronRight,
  Copy,
  Cpu,
  Download,
  ExternalLink,
  FileCode2,
  Globe,
  HardDrive,
  HelpCircle,
  Info,
  Layers,
  Loader2,
  Lock,
  Network,
  Radio,
  RefreshCw,
  Server,
  Shield,
  ShieldCheck,
  Terminal,
  Wifi,
  Zap,
} from "lucide-react";
import { toast } from "sonner";
import {
  authFetch,
  fetchRouterStatuses,
  type NetworkConfigJob,
  type RouterBootstrap,
  type RouterInterface,
  type RouterSetupState,
  type RouterStatus,
} from "@/lib/api";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { cn } from "@/lib/utils";
import { RouterStatusBadge } from "@/components/admin/router-status-badge";
import { copyToClipboard } from "@/lib/clipboard";

type Step = "details" | "provisioning" | "network";

export function RouterBootstrapDialog({
  token,
  routerId,
  routerName,
  portalSlug,
}: {
  token: string;
  routerId: string;
  routerName: string;
  portalSlug?: string;
}) {
  const [open, setOpen] = useState(false);
  const [step, setStep] = useState<Step>("details");
  const [mode, setMode] = useState<"full" | "vpn_only">("full");
  const [data, setData] = useState<RouterBootstrap | null>(null);
  const [setup, setSetup] = useState<RouterSetupState | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState<string | null>(null);
  const [status, setStatus] = useState<RouterStatus | null>(null);
  const [activeCodeTab, setActiveCodeTab] = useState<"zero_touch" | "full_rsc">("zero_touch");
  const [showDeviceModeHelp, setShowDeviceModeHelp] = useState(false);

  // Details form
  const [name, setName] = useState(routerName);
  const [location, setLocation] = useState("");
  const [description, setDescription] = useState("");
  const [hotspotDns, setHotspotDns] = useState(
    portalSlug ? `${portalSlug}.wifi` : "login.hotspot",
  );
  const [wanIface, setWanIface] = useState("ether1");
  const [allowOffline, setAllowOffline] = useState(false);

  // Network form
  const [enableHotspot, setEnableHotspot] = useState(true);
  const [enablePppoe, setEnablePppoe] = useState(false);
  const [antiSharing, setAntiSharing] = useState(true);
  const [customSubnet, setCustomSubnet] = useState(false);
  const [gatewayCidr, setGatewayCidr] = useState("10.10.0.1/24");
  const [poolRanges, setPoolRanges] = useState("10.10.0.10-10.10.0.250");
  const [ports, setPorts] = useState<string[]>([]);
  const [ifaces, setIfaces] = useState<RouterInterface[]>([]);
  const [ifaceMsg, setIfaceMsg] = useState<string | null>(null);
  const [wifiEnabled, setWifiEnabled] = useState(true);
  const [wifiSsid, setWifiSsid] = useState("Syntropy WIFI");
  const [customPortName, setCustomPortName] = useState("");
  const [applyJob, setApplyJob] = useState<NetworkConfigJob | null>(null);
  const [confirmApply, setConfirmApply] = useState(false);
  const [detecting, setDetecting] = useState(false);

  const online = Boolean(status?.online || setup?.online);
  const canNetwork = online || allowOffline || setup?.allow_offline_config;

  const pollStatus = useCallback(async () => {
    try {
      const map = await fetchRouterStatuses(token, [routerId], 1);
      setStatus(map.get(routerId) ?? null);
    } catch {
      /* ignore */
    }
  }, [token, routerId]);

  const loadSetup = useCallback(async () => {
    try {
      const res = await authFetch(`/v1/routers/${routerId}/setup-state`, token);
      if (!res.ok) return;
      const body: RouterSetupState = await res.json();
      setSetup(body);
      setName(body.name || routerName);
      if (body.location) setLocation(body.location);
      if (body.description) setDescription(body.description);
      if (body.hotspot_dns_name) setHotspotDns(body.hotspot_dns_name);
      if (body.wan_interface) setWanIface(body.wan_interface);
      setAllowOffline(Boolean(body.allow_offline_config));
      return body;
    } catch {
      return null;
    }
  }, [token, routerId, routerName]);

  useEffect(() => {
    if (!open) return;
    void loadSetup().then((s) => {
      if (!s) return;
      if (s.step_hint === "network" || s.step_hint === "done") setStep("network");
      else if (s.step_hint === "provisioning") setStep("provisioning");
      else setStep("details");
    });
  }, [open, loadSetup]);

  useEffect(() => {
    if (!open || step !== "provisioning") return;
    const t = window.setTimeout(() => void pollStatus(), 0);
    const id = window.setInterval(() => void pollStatus(), 5000);
    return () => {
      window.clearTimeout(t);
      window.clearInterval(id);
    };
  }, [open, step, pollStatus]);

  useEffect(() => {
    if (!open || step !== "network") return;
    void pollStatus();
  }, [open, step, pollStatus]);

  useEffect(() => {
    if (customSubnet) {
      setGatewayCidr("10.54.0.1/16");
      setPoolRanges("10.54.0.10-10.54.255.250");
    } else {
      setGatewayCidr("10.10.0.1/24");
      setPoolRanges("10.10.0.10-10.10.0.250");
    }
  }, [customSubnet]);

  const saveDetails = async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await authFetch(`/v1/routers/${routerId}`, token, {
        method: "PATCH",
        body: JSON.stringify({
          name: name.trim(),
          location: location.trim(),
          description: description.trim(),
          hotspot_dns_name: hotspotDns.trim(),
          wan_interface: wanIface.trim() || "ether1",
          allow_offline_config: allowOffline,
        }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setError(body.error?.message || `Save failed (${res.status})`);
        return false;
      }
      await loadSetup();
      toast.success("Router details saved");
      return true;
    } catch {
      setError("Network error saving details.");
      return false;
    } finally {
      setLoading(false);
    }
  };

  const generate = async (opts?: { rotate?: boolean }) => {
    setLoading(true);
    setError(null);
    try {
      const res = await authFetch(`/v1/routers/${routerId}/bootstrap`, token, {
        method: "POST",
        body: JSON.stringify({
          wifi_enabled: wifiEnabled,
          wifi_ssid: wifiSsid.trim() || undefined,
          mode,
          rotate: Boolean(opts?.rotate),
          wan_interface: wanIface.trim() || "ether1",
          hotspot_dns_name: hotspotDns.trim(),
        }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setError(
          body.error?.message || `Failed to generate script (${res.status})`,
        );
        return;
      }
      const body: RouterBootstrap = await res.json();
      setData(body);
      await loadSetup();
      toast.success(
        body.zero_touch?.command
          ? "Bootstrap script generated & stored"
          : "Script generated",
      );
    } catch {
      setError("Network error generating bootstrap script.");
    } finally {
      setLoading(false);
    }
  };

  const detectPorts = async () => {
    setDetecting(true);
    setIfaceMsg(null);
    try {
      const res = await authFetch(`/v1/routers/${routerId}/interfaces`, token);
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setError(body.error?.message || "Detect ports failed");
        return;
      }
      const body = await res.json();
      setIfaces(body.items || []);
      setIfaceMsg(
        body.message ||
          `Detected ${(body.items || []).length} interfaces from router.`,
      );
      const pre = (body.items as RouterInterface[])
        .filter((i) => !i.is_wan_candidate && !i.disabled)
        .map((i) => i.name);
      if (ports.length === 0) setPorts(pre.filter((p) => p !== wanIface));
    } catch {
      setError("Network error detecting ports.");
    } finally {
      setDetecting(false);
    }
  };

  const applyConfig = async () => {
    setLoading(true);
    setError(null);
    setConfirmApply(false);
    try {
      const res = await authFetch(
        `/v1/routers/${routerId}/network-config`,
        token,
        {
          method: "POST",
          body: JSON.stringify({
            services: { hotspot: enableHotspot, pppoe: enablePppoe },
            hotspot: {
              anti_sharing: antiSharing,
              dns_name: hotspotDns.trim(),
              gateway_cidr: gatewayCidr.trim(),
              pool_ranges: poolRanges.trim(),
              custom_subnet: customSubnet,
              lease_time: "1h",
            },
            bridge: {
              name: "bridge-syntropy-hs",
              ports,
            },
            wifi: {
              enabled: wifiEnabled,
              interface: "wlan1",
              ssid: wifiSsid.trim(),
            },
            pppoe: {
              enabled: enablePppoe,
              service_name: "syntropy",
              interface: "bridge-syntropy-hs",
            },
            wan_interface: wanIface.trim() || "ether1",
          }),
        },
      );
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setError(body.error?.message || `Apply failed (${res.status})`);
        return;
      }
      const job: NetworkConfigJob = await res.json();
      setApplyJob(job);
      await loadSetup();
      const lines = (job.result_report || []).map((r) => r.message);
      toast.success("Router configured successfully!", {
        description: lines.slice(0, 3).join(" · "),
        duration: 8000,
      });
    } catch {
      setError("Network error applying configuration.");
    } finally {
      setLoading(false);
    }
  };

  const handleOpenChange = (next: boolean) => {
    setOpen(next);
    if (!next) {
      setError(null);
      setConfirmApply(false);
    }
  };

  const copyText = async (text: string, key: string) => {
    const ok = await copyToClipboard(text);
    if (!ok) {
      toast.error("Copy failed — select the text and copy manually (Ctrl/Cmd+C)");
      return;
    }
    setCopied(key);
    toast.success("Copied to clipboard");
    setTimeout(() => setCopied(null), 2000);
  };

  const downloadScript = (content: string, filename: string) => {
    const blob = new Blob([content], { type: "text/plain" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    a.click();
    URL.revokeObjectURL(url);
  };

  const steps: { id: Step; number: number; label: string; hint: string }[] = useMemo(
    () => [
      {
        id: "details",
        number: 1,
        label: "Details",
        hint: "Identity & uplink interface",
      },
      {
        id: "provisioning",
        number: 2,
        label: "Provisioning",
        hint: "Zero-touch script & tunnel connection",
      },
      {
        id: "network",
        number: 3,
        label: "Services & Ports",
        hint: "Hotspot, PPPoE & bridge ports",
      },
    ],
    [],
  );

  const goNextFromDetails = async () => {
    const ok = await saveDetails();
    if (!ok) return;
    setStep("provisioning");
    if (!data) {
      void generate();
    }
  };

  const goNextFromProvisioning = () => {
    if (!canNetwork) {
      toast.message("Wait until the router is Online", {
        description:
          "Paste the zero-touch command into MikroTik New Terminal. The tunnel status updates automatically.",
      });
      return;
    }
    setStep("network");
    if (ifaces.length === 0) void detectPorts();
  };

  const togglePort = (name: string) => {
    if (name === wanIface) return;
    setPorts((prev) =>
      prev.includes(name) ? prev.filter((p) => p !== name) : [...prev, name],
    );
  };

  const addCustomPort = () => {
    const p = customPortName.trim();
    if (!p) return;
    if (!ifaces.some((i) => i.name === p)) {
      setIfaces((prev) => [
        ...prev,
        {
          name: p,
          type: "other",
          running: true,
          is_wan_candidate: false,
          disabled: false,
          source: "manual",
        },
      ]);
    }
    if (!ports.includes(p) && p !== wanIface) {
      setPorts((prev) => [...prev, p]);
    }
    setCustomPortName("");
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger
        render={
          <Button type="button" variant="default" size="xs" className="gap-1.5 shadow-sm" />
        }
      >
        <FileCode2 className="size-3.5" />
        Router Setup
      </DialogTrigger>
      <DialogContent
        className={cn(
          "flex max-h-[min(94vh,940px)] w-full flex-col gap-0 overflow-hidden p-0",
          "sm:max-w-4xl lg:max-w-5xl border-border shadow-2xl",
        )}
      >
        {/* Header with Stepper */}
        <DialogHeader className="shrink-0 space-y-3 border-b border-border bg-card/60 px-6 py-5 pr-14 text-left">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <div className="flex size-7 items-center justify-center rounded-lg bg-primary/10 text-primary">
                <Server className="size-4" />
              </div>
              <DialogTitle className="text-base font-semibold tracking-tight text-foreground">
                Router Onboarding Wizard
              </DialogTitle>
              <Badge variant="outline" className="font-mono text-[11px] bg-background">
                {name || routerName}
              </Badge>
              {portalSlug ? (
                <Badge variant="secondary" className="font-mono text-[11px]">
                  /p/{portalSlug}
                </Badge>
              ) : null}
            </div>
            <div className="flex items-center gap-2">
              <RouterStatusBadge status={status} />
            </div>
          </div>

          {/* Stepper Navigation */}
          <nav className="grid grid-cols-3 gap-2 pt-2" aria-label="Wizard steps">
            {steps.map((s) => {
              const isActive = step === s.id;
              const isPassed =
                (step === "provisioning" && s.id === "details") ||
                (step === "network" && (s.id === "details" || s.id === "provisioning"));
              const isLocked = s.id === "network" && !canNetwork && step !== "network";

              return (
                <button
                  key={s.id}
                  type="button"
                  disabled={isLocked}
                  onClick={() => {
                    if (s.id === "network" && !canNetwork) return;
                    setStep(s.id);
                  }}
                  className={cn(
                    "group relative flex items-center gap-3 rounded-lg border p-2.5 text-left transition-all",
                    isActive
                      ? "border-primary bg-primary/10 shadow-sm"
                      : isPassed
                      ? "border-emerald-500/30 bg-emerald-500/5 hover:border-emerald-500/50"
                      : "border-border bg-background/50 hover:border-muted-foreground/30",
                    isLocked && "opacity-40 cursor-not-allowed",
                  )}
                >
                  <div
                    className={cn(
                      "flex size-6 shrink-0 items-center justify-center rounded-full text-xs font-semibold transition-colors",
                      isActive
                        ? "bg-primary text-primary-foreground"
                        : isPassed
                        ? "bg-emerald-500 text-white"
                        : "bg-muted text-muted-foreground",
                    )}
                  >
                    {isPassed ? <Check className="size-3.5" /> : s.number}
                  </div>
                  <div className="min-w-0 flex-1">
                    <p
                      className={cn(
                        "text-xs font-semibold leading-none",
                        isActive
                          ? "text-primary"
                          : isPassed
                          ? "text-foreground"
                          : "text-muted-foreground",
                      )}
                    >
                      {s.label}
                    </p>
                    <p className="mt-1 truncate text-[10px] text-muted-foreground">
                      {s.hint}
                    </p>
                  </div>
                </button>
              );
            })}
          </nav>
        </DialogHeader>

        {/* Content Body */}
        <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
          {error && (
            <Alert variant="destructive" className="mb-4">
              <AlertCircle className="size-4" />
              <AlertTitle>Error</AlertTitle>
              <AlertDescription className="text-xs">{error}</AlertDescription>
            </Alert>
          )}

          {/* STEP 1: DETAILS */}
          {step === "details" && (
            <div className="grid gap-6 lg:grid-cols-2">
              {/* Card 1: Identity */}
              <div className="space-y-4 rounded-xl border border-border bg-card/40 p-5">
                <div className="flex items-center gap-2 border-b border-border/60 pb-3">
                  <Server className="size-4 text-primary" />
                  <h3 className="text-xs font-semibold uppercase tracking-wider text-foreground">
                    Router Identity &amp; Location
                  </h3>
                </div>
                <div className="space-y-2">
                  <Label htmlFor="rs-name" className="text-xs font-medium">
                    Business / Router Name <span className="text-destructive">*</span>
                  </Label>
                  <Input
                    id="rs-name"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="e.g. Campus Hub MikroTik 1"
                    className="text-xs"
                  />
                  <p className="text-[11px] text-muted-foreground">
                    Identifies this router in the Syntropy fleet and RADIUS logs.
                  </p>
                </div>
                <div className="space-y-2">
                  <Label htmlFor="rs-loc" className="text-xs font-medium">Site / Location</Label>
                  <Input
                    id="rs-loc"
                    value={location}
                    onChange={(e) => setLocation(e.target.value)}
                    placeholder="e.g. Building A - 2nd Floor Server Room"
                    className="text-xs"
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="rs-desc" className="text-xs font-medium">Notes &amp; Description</Label>
                  <Input
                    id="rs-desc"
                    value={description}
                    onChange={(e) => setDescription(e.target.value)}
                    placeholder="Optional hardware details or notes"
                    className="text-xs"
                  />
                </div>
              </div>

              {/* Card 2: Network & Captive Discovery */}
              <div className="space-y-4 rounded-xl border border-border bg-card/40 p-5">
                <div className="flex items-center gap-2 border-b border-border/60 pb-3">
                  <Globe className="size-4 text-primary" />
                  <h3 className="text-xs font-semibold uppercase tracking-wider text-foreground">
                    Captive Portal &amp; Uplink
                  </h3>
                </div>
                <div className="space-y-2">
                  <Label htmlFor="rs-dns" className="text-xs font-medium">
                    Hotspot DNS / Portal Domain <span className="text-destructive">*</span>
                  </Label>
                  <Input
                    id="rs-dns"
                    value={hotspotDns}
                    onChange={(e) => setHotspotDns(e.target.value)}
                    placeholder="login.hotspot"
                    className="font-mono text-xs"
                  />
                  <div className="flex items-center gap-1.5 pt-1 text-[11px] text-muted-foreground">
                    <span>Redirect URL:</span>
                    <Badge variant="outline" className="font-mono text-[10px] text-primary">
                      http://{hotspotDns || "login.hotspot"}/login
                    </Badge>
                  </div>
                </div>

                <div className="space-y-2">
                  <Label htmlFor="rs-wan" className="text-xs font-medium">
                    Internet WAN Interface <span className="text-destructive">*</span>
                  </Label>
                  <Input
                    id="rs-wan"
                    value={wanIface}
                    onChange={(e) => setWanIface(e.target.value)}
                    className="font-mono text-xs"
                    placeholder="ether1"
                  />
                  <p className="text-[11px] text-muted-foreground">
                    Uplink interface facing the ISP modem. Never attached to the customer bridge.
                  </p>
                </div>

                <div className="pt-2">
                  <label className="flex items-start gap-2.5 rounded-lg border border-border/80 bg-background/60 p-3 text-xs cursor-pointer hover:border-border transition-colors">
                    <input
                      type="checkbox"
                      className="mt-0.5"
                      checked={allowOffline}
                      onChange={(e) => setAllowOffline(e.target.checked)}
                    />
                    <span>
                      <span className="font-semibold text-foreground">Allow offline configuration</span>
                      <span className="block text-[11px] text-muted-foreground mt-0.5">
                        Enables configuring services before the WireGuard tunnel is confirmed online.
                      </span>
                    </span>
                  </label>
                </div>
              </div>
            </div>
          )}

          {/* STEP 2: PROVISIONING */}
          {step === "provisioning" && (
            <div className="grid gap-6 lg:grid-cols-5">
              {/* Left Column: Profile & Live Status */}
              <div className="lg:col-span-2 space-y-4">
                <div className="space-y-2">
                  <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                    Setup Profile
                  </p>
                  <ProfileCard
                    active={mode === "full"}
                    title="Full Fleet Hotspot"
                    description="WireGuard, FreeRADIUS AAA, MikroTik Hotspot, Walled Garden, Anti-Tethering."
                    recommended
                    onClick={() => {
                      setMode("full");
                      if (data) void generate();
                    }}
                  />
                  <ProfileCard
                    active={mode === "vpn_only"}
                    title="Management Tunnel Only"
                    description="WireGuard management tunnel and service hardening only."
                    onClick={() => {
                      setMode("vpn_only");
                      if (data) void generate();
                    }}
                  />
                </div>

                {/* Tunnel Connection Hub */}
                <div className="space-y-3 rounded-xl border border-border bg-card/40 p-4">
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-semibold text-foreground">Tunnel Monitor</span>
                    <Badge variant="outline" className="text-[10px] font-mono">
                      Auto-refresh: 5s
                    </Badge>
                  </div>

                  {online ? (
                    <div className="flex items-center gap-3 rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3.5 text-emerald-500">
                      <CheckCircle2 className="size-5 shrink-0" />
                      <div className="min-w-0 flex-1">
                        <p className="text-xs font-semibold">Router Online</p>
                        <p className="text-[11px] text-emerald-600 dark:text-emerald-400">
                          WireGuard tunnel is connected and authenticated.
                        </p>
                      </div>
                    </div>
                  ) : (
                    <div className="relative overflow-hidden rounded-lg border border-amber-500/40 bg-amber-500/5 p-3.5">
                      <div className="flex items-start gap-3">
                        <div className="relative mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-full bg-amber-500/10">
                          <Loader2 className="size-4 animate-spin text-amber-500" />
                        </div>
                        <div className="min-w-0 flex-1 space-y-1">
                          <p className="text-xs font-semibold text-amber-500">
                            Waiting for WireGuard Handshake…
                          </p>
                          <p className="text-[11px] text-muted-foreground leading-relaxed">
                            Paste the Zero-Touch command into MikroTik New Terminal. Status will turn green automatically.
                          </p>
                          <div className="pt-1 text-[10px] font-mono text-muted-foreground flex gap-2">
                            <span>Status: {status?.status || "offline"}</span>
                            <span>·</span>
                            <span>Handshake: {status?.last_handshake_at ? new Date(status.last_handshake_at).toLocaleTimeString() : "none"}</span>
                          </div>
                        </div>
                      </div>
                    </div>
                  )}
                </div>

                {/* Quick Help Accordion */}
                <div className="rounded-xl border border-border bg-card/30 p-3.5 space-y-2 text-xs">
                  <button
                    type="button"
                    onClick={() => setShowDeviceModeHelp((prev) => !prev)}
                    className="flex w-full items-center justify-between font-semibold text-muted-foreground hover:text-foreground"
                  >
                    <span className="flex items-center gap-1.5">
                      <HelpCircle className="size-3.5 text-primary" />
                      RouterOS 7.13+ Device-Mode Troubleshooting
                    </span>
                    <ChevronRight className={cn("size-3.5 transition-transform", showDeviceModeHelp && "rotate-90")} />
                  </button>
                  {showDeviceModeHelp && (
                    <div className="pt-2 text-[11px] text-muted-foreground space-y-2">
                      <p>
                        If <code className="text-foreground">/tool fetch</code> fails with <em>not allowed by device-mode</em>, run on router:
                      </p>
                      <pre className="rounded border border-border bg-[#070A0F] p-2 font-mono text-[10px] text-cyan-300 whitespace-pre-wrap">
{`/system/device-mode/update routerboard=yes`}
                      </pre>
                      <p>Or if <code className="text-foreground">/tool fetch</code> stays blocked: download the <strong>.rsc</strong> file and drag it into Winbox &rarr; <strong>Files</strong>, then import it (see the Full .rsc Script tab).</p>
                    </div>
                  )}
                </div>
              </div>

              {/* Right Column: Script Generator & Terminal Box */}
              <div className="lg:col-span-3 space-y-3">
                {!data ? (
                  <div className="flex flex-col items-center justify-center rounded-xl border border-dashed border-border p-12 text-center space-y-4">
                    <div className="flex size-12 items-center justify-center rounded-full bg-primary/10 text-primary">
                      <Terminal className="size-6" />
                    </div>
                    <div className="space-y-1">
                      <h4 className="text-sm font-semibold text-foreground">Generate Bootstrap Script</h4>
                      <p className="text-xs text-muted-foreground max-w-sm">
                        Creates an idempotent RouterOS script with WireGuard credentials, RADIUS secret, and network rules.
                      </p>
                    </div>
                    <Button
                      type="button"
                      size="sm"
                      disabled={loading}
                      onClick={() => void generate()}
                      className="gap-2"
                    >
                      {loading ? <Loader2 className="size-4 animate-spin" /> : <Zap className="size-4" />}
                      Generate Script
                    </Button>
                  </div>
                ) : (
                  <div className="space-y-3">
                    <Tabs
                      value={activeCodeTab}
                      onValueChange={(v) => setActiveCodeTab(v as "zero_touch" | "full_rsc")}
                      className="w-full"
                    >
                      <div className="flex items-center justify-between border-b border-border pb-2">
                        <TabsList className="h-8">
                          <TabsTrigger value="zero_touch" className="text-xs gap-1.5">
                            <Zap className="size-3.5 text-primary" />
                            Zero-Touch Command
                          </TabsTrigger>
                          <TabsTrigger value="full_rsc" className="text-xs gap-1.5">
                            <FileCode2 className="size-3.5" />
                            Full .rsc Script
                          </TabsTrigger>
                        </TabsList>
                        <div className="flex items-center gap-1.5">
                          <Button
                            type="button"
                            variant="ghost"
                            size="xs"
                            onClick={() => {
                              if (
                                confirm(
                                  "Rotate will generate new WireGuard keys and invalidate previous scripts. Continue?",
                                )
                              ) {
                                void generate({ rotate: true });
                              }
                            }}
                            className="text-[11px] text-muted-foreground"
                          >
                            <RefreshCw className="size-3 mr-1" />
                            Rotate Keys
                          </Button>
                        </div>
                      </div>

                      {/* Tab 1: Zero-Touch Command */}
                      <TabsContent value="zero_touch" className="mt-3 space-y-3">
                        <div className="rounded-xl border border-primary/30 bg-primary/5 p-4 space-y-3">
                          <div className="flex items-center justify-between">
                            <span className="text-xs font-semibold text-foreground flex items-center gap-1.5">
                              <Terminal className="size-4 text-primary" />
                              Paste into MikroTik New Terminal
                            </span>
                            <Button
                              type="button"
                              size="xs"
                              onClick={() => void copyText(data.zero_touch?.command || "", "zt")}
                              className="gap-1.5"
                            >
                              {copied === "zt" ? <Check className="size-3.5 text-emerald-400" /> : <Copy className="size-3.5" />}
                              Copy Command
                            </Button>
                          </div>
                          <pre className="max-h-40 overflow-auto rounded-lg border border-border bg-[#070A0F] p-3 font-mono text-[11px] leading-relaxed text-cyan-300 whitespace-pre-wrap break-all select-all">
                            {data.zero_touch?.command}
                          </pre>
                          <div className="text-[11px] text-muted-foreground flex items-center gap-2">
                            <Info className="size-3.5 text-primary shrink-0" />
                            <span>This command enables WAN &amp; DNS, fetches the setup script, and executes it automatically.</span>
                          </div>
                        </div>
                      </TabsContent>

                      {/* Tab 2: Full RSC Script */}
                      <TabsContent value="full_rsc" className="mt-3 space-y-3">
                        <div className="rounded-xl border border-border bg-card/40 p-4 space-y-3">
                          <div className="flex items-center justify-between">
                            <span className="text-xs font-semibold text-foreground flex items-center gap-1.5">
                              <FileCode2 className="size-4" />
                              Complete RouterOS Configuration Script
                            </span>
                            <div className="flex gap-1.5">
                              <Button
                                type="button"
                                variant="outline"
                                size="xs"
                                onClick={() => void copyText(data.rsc, "rsc")}
                                className="gap-1.5"
                              >
                                {copied === "rsc" ? <Check className="size-3.5 text-emerald-400" /> : <Copy className="size-3.5" />}
                                Copy
                              </Button>
                              <Button
                                type="button"
                                variant="secondary"
                                size="xs"
                                onClick={() => downloadScript(data.rsc, `syntropy-${data.portal_slug}-setup.rsc`)}
                                className="gap-1.5"
                              >
                                <Download className="size-3.5" />
                                Download .rsc
                              </Button>
                            </div>
                          </div>
                          <div className="rounded-lg border border-amber-500/40 bg-amber-500/5 p-3 text-[11px] text-muted-foreground space-y-2">
                            <p className="flex items-start gap-2">
                              <AlertTriangle className="mt-0.5 size-3.5 shrink-0 text-amber-500" />
                              <span>
                                <strong className="text-foreground">Import this file — don&apos;t paste it.</strong>{" "}
                                Pasting the script body into the terminal echoes every line (walls of colored text).
                                Importing prints only the <code className="text-foreground">SYNTROPY:</code> progress lines.
                              </span>
                            </p>
                            <ol className="list-decimal space-y-1 pl-5">
                              <li>Download .rsc (button above).</li>
                              <li>
                                Drag the file into Winbox &rarr; <strong>Files</strong> (or upload via FTP/SFTP).
                              </li>
                              <li>
                                Run in New Terminal:
                                <pre className="mt-1 rounded border border-border bg-[#070A0F] p-2 font-mono text-[10px] text-cyan-300 whitespace-pre-wrap">
{`/import file-name=syntropy-${data.portal_slug}-setup.rsc verbose=no`}
                                </pre>
                              </li>
                            </ol>
                            <p>
                              Re-run with <code className="text-foreground">verbose=yes</code> only to debug a failed import —
                              it echoes every command.
                            </p>
                          </div>
                          <pre className="max-h-72 overflow-auto rounded-lg border border-border bg-[#070A0F] p-3 font-mono text-[10px] leading-relaxed text-emerald-400 select-all">
                            <code>{data.rsc}</code>
                          </pre>
                        </div>
                      </TabsContent>
                    </Tabs>
                  </div>
                )}
              </div>
            </div>
          )}

          {/* STEP 3: NETWORK & SERVICES */}
          {step === "network" && (
            <div className="space-y-5">
              {!canNetwork && (
                <Alert variant="destructive">
                  <AlertTriangle className="size-4" />
                  <AlertTitle className="text-xs">Router Offline</AlertTitle>
                  <AlertDescription className="text-[11px]">
                    Go back to Provisioning and wait for Online status, or enable &ldquo;Allow offline configuration&rdquo; in Details.
                  </AlertDescription>
                </Alert>
              )}

              {/* Services Selection Card */}
              <div className="rounded-xl border border-border bg-card/40 p-4 space-y-3">
                <div className="flex items-center gap-2 border-b border-border/60 pb-2.5">
                  <Network className="size-4 text-primary" />
                  <h4 className="text-xs font-semibold uppercase tracking-wider text-foreground">
                    Enabled Services
                  </h4>
                </div>
                <div className="grid sm:grid-cols-2 gap-3">
                  <label
                    className={cn(
                      "flex items-start gap-3 rounded-lg border p-3 cursor-pointer transition-all",
                      enableHotspot
                        ? "border-primary/60 bg-primary/5"
                        : "border-border bg-background/50 hover:border-border",
                    )}
                  >
                    <input
                      type="checkbox"
                      className="mt-0.5"
                      checked={enableHotspot}
                      onChange={(e) => setEnableHotspot(e.target.checked)}
                    />
                    <div className="space-y-0.5">
                      <span className="text-xs font-semibold text-foreground flex items-center gap-1.5">
                        <Wifi className="size-3.5 text-primary" />
                        Hotspot (Captive Portal)
                      </span>
                      <p className="text-[11px] text-muted-foreground">
                        Intercepts unauthenticated guests and prompts voucher/online payment.
                      </p>
                    </div>
                  </label>

                  <label
                    className={cn(
                      "flex items-start gap-3 rounded-lg border p-3 cursor-pointer transition-all",
                      enablePppoe
                        ? "border-primary/60 bg-primary/5"
                        : "border-border bg-background/50 hover:border-border",
                    )}
                  >
                    <input
                      type="checkbox"
                      className="mt-0.5"
                      checked={enablePppoe}
                      onChange={(e) => setEnablePppoe(e.target.checked)}
                    />
                    <div className="space-y-0.5">
                      <span className="text-xs font-semibold text-foreground flex items-center gap-1.5">
                        <Layers className="size-3.5 text-primary" />
                        PPPoE Server
                      </span>
                      <p className="text-[11px] text-muted-foreground">
                        Enables fixed broadband PPPoE authentication over customer bridge.
                      </p>
                    </div>
                  </label>
                </div>
              </div>

              {/* Bridge Ports Matrix Card */}
              <div className="rounded-xl border border-border bg-card/40 p-4 space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border/60 pb-2.5">
                  <div className="flex items-center gap-2">
                    <HardDrive className="size-4 text-primary" />
                    <h4 className="text-xs font-semibold uppercase tracking-wider text-foreground">
                      Customer Bridge Ports
                    </h4>
                    <Badge variant="outline" className="text-[10px]">
                      {ports.length} selected
                    </Badge>
                  </div>
                  <Button
                    type="button"
                    size="xs"
                    variant="outline"
                    disabled={detecting}
                    onClick={() => void detectPorts()}
                    className="gap-1.5 text-[11px]"
                  >
                    {detecting ? <Loader2 className="size-3.5 animate-spin" /> : <RefreshCw className="size-3.5" />}
                    Detect Interfaces
                  </Button>
                </div>

                <p className="text-[11px] text-muted-foreground">
                  Select Ethernet and Wi-Fi ports attached to customer Access Points. WAN port ({wanIface}) is protected.
                </p>

                {ifaceMsg && <p className="text-[11px] text-emerald-500 font-medium">{ifaceMsg}</p>}

                <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 gap-2">
                  {(ifaces.length
                    ? ifaces
                    : [
                        { name: "ether2", is_wan_candidate: false, disabled: false },
                        { name: "ether3", is_wan_candidate: false, disabled: false },
                        { name: "ether4", is_wan_candidate: false, disabled: false },
                        { name: "ether5", is_wan_candidate: false, disabled: false },
                        { name: "ether6", is_wan_candidate: false, disabled: false },
                        { name: "ether7", is_wan_candidate: false, disabled: false },
                        { name: "ether8", is_wan_candidate: false, disabled: false },
                        { name: "ether9", is_wan_candidate: false, disabled: false },
                        { name: "ether10", is_wan_candidate: false, disabled: false },
                        { name: "sfp1", is_wan_candidate: false, disabled: false },
                        { name: "wlan1", is_wan_candidate: false, disabled: false },
                        { name: "wlan2", is_wan_candidate: false, disabled: false },
                        { name: "wifi1", is_wan_candidate: false, disabled: false },
                        { name: "wifi2", is_wan_candidate: false, disabled: false },
                      ]
                  ).map((ifc) => {
                    const isWan =
                      ifc.name === wanIface ||
                      ("is_wan_candidate" in ifc && ifc.is_wan_candidate);
                    const checked = ports.includes(ifc.name);

                    return (
                      <label
                        key={ifc.name}
                        className={cn(
                          "flex items-center justify-between rounded-lg border px-3 py-2 text-xs transition-all",
                          isWan
                            ? "border-destructive/30 bg-destructive/5 opacity-60 cursor-not-allowed"
                            : checked
                            ? "border-primary/60 bg-primary/10 text-foreground cursor-pointer shadow-sm"
                            : "border-border bg-background/50 hover:border-border cursor-pointer text-muted-foreground",
                        )}
                      >
                        <div className="flex items-center gap-2">
                          <input
                            type="checkbox"
                            disabled={Boolean(isWan)}
                            checked={isWan ? false : checked}
                            onChange={() => togglePort(ifc.name)}
                          />
                          <span className="font-mono text-xs font-medium">{ifc.name}</span>
                        </div>
                        {isWan ? (
                          <Badge variant="destructive" className="text-[9px] px-1 py-0">
                            WAN
                          </Badge>
                        ) : checked ? (
                          <Check className="size-3 text-primary" />
                        ) : null}
                      </label>
                    );
                  })}
                </div>

                <div className="flex items-center gap-2 pt-1">
                  <Input
                    className="font-mono text-xs max-w-xs h-8"
                    placeholder="Custom port (e.g. sfp-sfpplus1)"
                    value={customPortName}
                    onChange={(e) => setCustomPortName(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") {
                        e.preventDefault();
                        addCustomPort();
                      }
                    }}
                  />
                  <Button type="button" size="xs" variant="outline" onClick={addCustomPort}>
                    Add Port
                  </Button>
                </div>
              </div>

              {/* Security & Subnet Card */}
              <div className="rounded-xl border border-border bg-card/40 p-4 space-y-3">
                <div className="flex items-center gap-2 border-b border-border/60 pb-2.5">
                  <ShieldCheck className="size-4 text-primary" />
                  <h4 className="text-xs font-semibold uppercase tracking-wider text-foreground">
                    Anti-Tethering &amp; Subnet
                  </h4>
                </div>
                <div className="space-y-3">
                  <label className="flex items-start gap-2.5 text-xs cursor-pointer">
                    <input
                      type="checkbox"
                      className="mt-0.5"
                      checked={antiSharing}
                      onChange={(e) => setAntiSharing(e.target.checked)}
                    />
                    <div>
                      <span className="font-semibold text-foreground">Block Personal Hotspot / Tethering</span>
                      <p className="text-[11px] text-muted-foreground mt-0.5">
                        Sets TTL=1 toward clients so a connected smartphone cannot re-share internet to secondary devices.
                      </p>
                    </div>
                  </label>

                  <label className="flex items-start gap-2.5 text-xs cursor-pointer">
                    <input
                      type="checkbox"
                      className="mt-0.5"
                      checked={customSubnet}
                      onChange={(e) => setCustomSubnet(e.target.checked)}
                    />
                    <div>
                      <span className="font-semibold text-foreground">Use Campus Subnet (10.54.0.0/16)</span>
                      <p className="text-[11px] text-muted-foreground mt-0.5">
                        Expands DHCP pool for high-concurrency environments (default is 10.10.0.0/24).
                      </p>
                    </div>
                  </label>

                  {customSubnet && (
                    <div className="grid sm:grid-cols-2 gap-3 pt-2">
                      <div className="space-y-1">
                        <Label className="text-[11px]">Gateway CIDR</Label>
                        <Input
                          className="font-mono text-xs"
                          value={gatewayCidr}
                          onChange={(e) => setGatewayCidr(e.target.value)}
                        />
                      </div>
                      <div className="space-y-1">
                        <Label className="text-[11px]">DHCP Pool</Label>
                        <Input
                          className="font-mono text-xs"
                          value={poolRanges}
                          onChange={(e) => setPoolRanges(e.target.value)}
                        />
                      </div>
                    </div>
                  )}
                </div>
              </div>

              {/* Wi-Fi Radio Card */}
              <div className="rounded-xl border border-border bg-card/40 p-4 space-y-3">
                <div className="flex items-center gap-2 border-b border-border/60 pb-2.5">
                  <Wifi className="size-4 text-primary" />
                  <h4 className="text-xs font-semibold uppercase tracking-wider text-foreground">
                    On-Board Wi-Fi Radio
                  </h4>
                </div>
                <label className="flex items-start gap-2.5 text-xs cursor-pointer">
                  <input
                    type="checkbox"
                    className="mt-0.5"
                    checked={wifiEnabled}
                    onChange={(e) => setWifiEnabled(e.target.checked)}
                  />
                  <div>
                    <span className="font-semibold text-foreground">Enable Open Wi-Fi on Router Radio</span>
                    <p className="text-[11px] text-muted-foreground mt-0.5">
                      Configures the on-board wireless interface (wlan1) as an open captive network.
                    </p>
                  </div>
                </label>
                {wifiEnabled && (
                  <div className="space-y-1 pt-1 max-w-sm">
                    <Label htmlFor="rs-ssid" className="text-xs">Wi-Fi SSID Name</Label>
                    <Input
                      id="rs-ssid"
                      value={wifiSsid}
                      onChange={(e) => setWifiSsid(e.target.value)}
                      placeholder="Syntropy WIFI"
                      className="text-xs font-medium"
                    />
                  </div>
                )}
              </div>

              {/* Apply Report Result */}
              {applyJob?.result_report && applyJob.result_report.length > 0 && (
                <div className="rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-4 space-y-2">
                  <p className="text-xs font-semibold text-emerald-500 flex items-center gap-2">
                    <CheckCircle2 className="size-4" /> Configuration Applied Successfully
                  </p>
                  <ul className="text-[11px] space-y-1 text-emerald-600 dark:text-emerald-400">
                    {applyJob.result_report.map((r, i) => (
                      <li key={r.code + i} className="flex gap-2 items-center">
                        <Check className="size-3" />
                        <span>{r.message}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              )}

              {/* Confirmation Modal */}
              {confirmApply && (
                <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
                  <div className="w-full max-w-md rounded-xl border border-border bg-background p-6 space-y-4 shadow-2xl">
                    <div className="flex justify-center">
                      <div className="rounded-full bg-primary/15 p-3 text-primary">
                        <Zap className="size-6" />
                      </div>
                    </div>
                    <div className="text-center space-y-1">
                      <h3 className="text-base font-semibold text-foreground">Apply Network Configuration?</h3>
                      <p className="text-xs text-muted-foreground">
                        This will push Hotspot, bridge ports ({ports.length} ports), DHCP pool, and security policies to the MikroTik router.
                      </p>
                    </div>
                    <div className="flex gap-2 justify-center pt-2">
                      <Button type="button" variant="outline" onClick={() => setConfirmApply(false)}>
                        Cancel
                      </Button>
                      <Button
                        type="button"
                        className="bg-emerald-600 hover:bg-emerald-500 gap-1.5"
                        disabled={loading}
                        onClick={() => void applyConfig()}
                      >
                        {loading ? <Loader2 className="size-4 animate-spin" /> : <Check className="size-4" />}
                        Apply to Router
                      </Button>
                    </div>
                  </div>
                </div>
              )}
            </div>
          )}
        </div>

        {/* Footer Navigation */}
        <DialogFooter className="shrink-0 border-t border-border bg-card/40 px-6 py-4 sm:justify-between gap-2">
          {step === "details" && (
            <>
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={loading}
                onClick={() => void saveDetails()}
              >
                Save Draft
              </Button>
              <Button
                type="button"
                size="sm"
                disabled={loading || !name.trim()}
                onClick={() => void goNextFromDetails()}
                className="gap-1.5"
              >
                Next: Provisioning
                <ChevronRight className="size-4" />
              </Button>
            </>
          )}
          {step === "provisioning" && (
            <>
              <div className="flex gap-2">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setStep("details")}
                >
                  Back
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={loading}
                  onClick={() => void generate()}
                >
                  {loading ? <Loader2 className="size-4 animate-spin mr-1" /> : null}
                  Regenerate
                </Button>
              </div>
              <Button
                type="button"
                size="sm"
                disabled={!canNetwork}
                onClick={goNextFromProvisioning}
                className="gap-1.5"
              >
                Next: Services &amp; Ports
                <ChevronRight className="size-4" />
              </Button>
            </>
          )}
          {step === "network" && (
            <>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => setStep("provisioning")}
              >
                Back
              </Button>
              <div className="flex gap-2">
                <Button
                  type="button"
                  size="sm"
                  className="bg-emerald-600 hover:bg-emerald-500 gap-1.5"
                  disabled={loading || !canNetwork}
                  onClick={() => setConfirmApply(true)}
                >
                  <Zap className="size-4" />
                  Apply Configuration
                </Button>
                <Button type="button" size="sm" variant="secondary" onClick={() => setOpen(false)}>
                  Done
                </Button>
              </div>
            </>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function ProfileCard({
  active,
  title,
  description,
  recommended,
  onClick,
}: {
  active: boolean;
  title: string;
  description: string;
  recommended?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        "w-full text-left rounded-lg border p-3 transition-all",
        active
          ? "border-primary bg-primary/10 shadow-sm"
          : "border-border bg-background/50 hover:border-primary/40",
      )}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-semibold text-foreground">{title}</span>
        {recommended && (
          <Badge variant="secondary" className="text-[9px] font-semibold bg-primary/20 text-primary">
            Recommended
          </Badge>
        )}
      </div>
      <p className="text-[11px] text-muted-foreground mt-1 leading-relaxed">{description}</p>
    </button>
  );
}
