"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import {
  AlertTriangle,
  Check,
  CheckCircle2,
  ChevronRight,
  Copy,
  Download,
  FileCode2,
  Loader2,
  Network,
  Radio,
  RefreshCw,
  Shield,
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
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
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

  // Details form
  const [name, setName] = useState(routerName);
  const [location, setLocation] = useState("");
  const [description, setDescription] = useState("");
  const [hotspotDns, setHotspotDns] = useState(
    portalSlug ? `${portalSlug}.wifi` : "",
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
  // Open captive SSID on the router radio (same role as Ethernet LAN ports).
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
          ? "Script stored — zero-touch ready"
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
      setIfaceMsg(body.message || `Found ${(body.items || []).length} interfaces`);
      toast.success(
        `Ports detected — Found ${(body.items || []).length} interfaces`,
      );
      // Pre-select non-WAN running ports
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
      toast.success("Router configured!", {
        description: lines.slice(0, 4).join(" · "),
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

  const steps: { id: Step; label: string; hint: string }[] = useMemo(
    () => [
      {
        id: "details",
        label: "1. Details",
        hint: "Enter router information — saved automatically when you continue",
      },
      {
        id: "provisioning",
        label: "2. Provisioning",
        hint: "Run this script in your MikroTik terminal",
      },
      {
        id: "network",
        label: "3. Hotspot & PPPoE",
        hint: "Configure network services on the router",
      },
    ],
    [],
  );

  const goNextFromDetails = async () => {
    const ok = await saveDetails();
    if (!ok) return;
    setStep("provisioning");
  };

  const goNextFromProvisioning = () => {
    if (!canNetwork) {
      toast.message("Wait until the router is Online", {
        description:
          "Paste the zero-touch command on the MikroTik first. Status refreshes every 5s.",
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
      <DialogTrigger>
        <Button type="button" variant="default" size="xs">
          <FileCode2 className="size-3.5" />
          Setup
        </Button>
      </DialogTrigger>
      <DialogContent
        className={cn(
          "flex max-h-[min(92vh,920px)] w-full flex-col gap-0 overflow-hidden p-0",
          "sm:max-w-5xl lg:max-w-6xl",
        )}
      >
        <DialogHeader className="shrink-0 space-y-2 border-b border-border px-6 py-5 pr-14 text-left">
          <div className="flex flex-wrap items-center gap-2">
            <DialogTitle className="normal-case tracking-tight text-lg">
              Router Setup
            </DialogTitle>
            <Badge variant="outline" className="font-mono text-[10px]">
              {name || routerName}
            </Badge>
            {portalSlug ? (
              <Badge variant="secondary" className="font-mono text-[10px]">
                /p/{portalSlug}
              </Badge>
            ) : null}
            {setup?.setup_state ? (
              <Badge variant="outline" className="text-[10px]">
                {setup.setup_state}
              </Badge>
            ) : null}
          </div>
          <DialogDescription className="text-xs max-w-3xl">
            Guided MikroTik onboarding: save details, establish the management
            tunnel, then apply Hotspot/PPPoE, bridge ports, DHCP, and security.
          </DialogDescription>
          <nav className="flex gap-1 pt-2" aria-label="Wizard steps">
            {steps.map((s) => {
              const locked =
                s.id === "network" && !canNetwork && step !== "network";
              return (
                <button
                  key={s.id}
                  type="button"
                  disabled={locked}
                  title={locked ? "Router must be online first" : s.hint}
                  onClick={() => {
                    if (s.id === "network" && !canNetwork) return;
                    setStep(s.id);
                  }}
                  className={cn(
                    "flex-1 text-[11px] font-medium py-2 border-b-2 transition-colors text-left px-1",
                    step === s.id
                      ? "border-primary text-primary"
                      : "border-transparent text-muted-foreground hover:text-foreground",
                    locked && "opacity-40 cursor-not-allowed",
                  )}
                >
                  <div>{s.label}</div>
                  <div className="text-[9px] font-normal opacity-70 line-clamp-1">
                    {s.hint}
                  </div>
                </button>
              );
            })}
          </nav>
        </DialogHeader>

        <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
          {error && (
            <Alert variant="destructive" className="mb-4">
              <AlertTitle>Error</AlertTitle>
              <AlertDescription className="text-xs">{error}</AlertDescription>
            </Alert>
          )}

          {step === "details" && (
            <div className="grid gap-6 lg:grid-cols-2">
              <div className="space-y-4">
                <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  Router information
                </p>
                <div className="space-y-2">
                  <Label htmlFor="rs-name">
                    Business / Router Name <span className="text-destructive">*</span>
                  </Label>
                  <Input
                    id="rs-name"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="My Router Kampala R1"
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="rs-loc">Location</Label>
                  <Input
                    id="rs-loc"
                    value={location}
                    onChange={(e) => setLocation(e.target.value)}
                    placeholder="Optional site label"
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="rs-dns">
                    Hotspot DNS / Portal Domain{" "}
                    <span className="text-destructive">*</span>
                  </Label>
                  <Input
                    id="rs-dns"
                    value={hotspotDns}
                    onChange={(e) => setHotspotDns(e.target.value)}
                    placeholder="myhotspot.wifi"
                  />
                  <p className="text-[11px] text-muted-foreground">
                    Used as the MikroTik hotspot dns-name. Customers hit this
                    after connecting to your Wi‑Fi.
                  </p>
                </div>
                <div className="space-y-2">
                  <Label htmlFor="rs-desc">Description</Label>
                  <Input
                    id="rs-desc"
                    value={description}
                    onChange={(e) => setDescription(e.target.value)}
                    placeholder="Optional notes"
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="rs-wan">WAN interface</Label>
                  <Input
                    id="rs-wan"
                    value={wanIface}
                    onChange={(e) => setWanIface(e.target.value)}
                    className="font-mono"
                    placeholder="ether1"
                  />
                  <p className="text-[11px] text-muted-foreground">
                    Interface that faces the internet. Wrong choice breaks
                    zero-touch. Never put this on the customer bridge.
                  </p>
                </div>
              </div>
              <div className="space-y-4">
                <div className="border border-border bg-card/40 p-4 space-y-3">
                  <p className="text-xs font-semibold flex items-center gap-2">
                    <Shield className="size-3.5 text-primary" />
                    What you will do
                  </p>
                  <ol className="text-[11px] text-muted-foreground space-y-2 list-decimal list-inside">
                    <li>Save identity and portal DNS for this site.</li>
                    <li>
                      Generate a secure script and paste it into MikroTik New
                      Terminal.
                    </li>
                    <li>
                      Wait until status is <strong className="text-foreground">Online</strong>.
                    </li>
                    <li>
                      Detect ports, enable Hotspot/PPPoE, Apply configuration.
                    </li>
                  </ol>
                </div>
                <label className="flex items-start gap-2 text-xs border border-border p-3 cursor-pointer">
                  <input
                    type="checkbox"
                    className="mt-0.5"
                    checked={allowOffline}
                    onChange={(e) => setAllowOffline(e.target.checked)}
                  />
                  <span>
                    <span className="font-medium">Allow offline config (advanced)</span>
                    <span className="block text-muted-foreground mt-0.5">
                      Unlocks Hotspot &amp; PPPoE before the tunnel is online.
                      Prefer waiting for Online in production.
                    </span>
                  </span>
                </label>
              </div>
            </div>
          )}

          {step === "provisioning" && (
            <div className="grid gap-6 lg:grid-cols-5">
              <div className="lg:col-span-2 space-y-4">
                <div className="space-y-2">
                  <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                    Setup profile
                  </p>
                  <ProfileCard
                    active={mode === "full"}
                    title="Full fleet setup"
                    description="WireGuard, firewall, RADIUS, CoA, hotspot bridge, DNS/NTP, walled garden."
                    recommended
                    onClick={() => setMode("full")}
                  />
                  <ProfileCard
                    active={mode === "vpn_only"}
                    title="Management tunnel only"
                    description="WireGuard + hardening when hotspot is already configured."
                    onClick={() => setMode("vpn_only")}
                  />
                </div>

                <div className="flex items-center justify-between border border-border p-4 bg-card/40">
                  <div>
                    <p className="text-xs font-semibold">Tunnel status</p>
                    <p className="text-[10px] text-muted-foreground font-mono">
                      Auto-refresh every 5s
                    </p>
                  </div>
                  <RouterStatusBadge status={status} />
                </div>

                {online ? (
                  <div className="flex items-center gap-2 text-sm text-emerald-500 font-medium border border-emerald-500/30 bg-emerald-500/5 p-3">
                    <CheckCircle2 className="size-4" />
                    Router online — management tunnel established. Continue to
                    Hotspot &amp; PPPoE.
                  </div>
                ) : (
                  <div className="space-y-3">
                    <div className="relative overflow-hidden border border-amber-500/40 bg-amber-500/5 p-4">
                      <div className="absolute inset-x-0 top-0 h-0.5 bg-gradient-to-r from-transparent via-amber-400 to-transparent animate-pulse" />
                      <div className="flex items-start gap-3">
                        <div className="relative mt-0.5 flex size-9 shrink-0 items-center justify-center rounded-full border border-amber-500/40 bg-amber-500/10">
                          <Loader2 className="size-4 animate-spin text-amber-500" />
                          <span className="absolute inset-0 animate-ping rounded-full bg-amber-500/20" />
                        </div>
                        <div className="min-w-0 flex-1 space-y-1.5">
                          <p className="text-xs font-semibold text-amber-200 flex items-center gap-2">
                            Waiting for router…
                            <Badge variant="outline" className="text-[9px] font-mono">
                              polling 5s
                            </Badge>
                          </p>
                          <p className="text-[11px] text-muted-foreground leading-relaxed">
                            Status turns <strong className="text-foreground">Online</strong> when
                            the WireGuard handshake succeeds (after you import the script).
                            Keep this dialog open.
                          </p>
                          <div className="flex flex-wrap gap-2 pt-1 text-[10px] font-mono text-muted-foreground">
                            <span className="inline-flex items-center gap-1.5 rounded border border-border px-2 py-0.5">
                              <span
                                className={cn(
                                  "size-1.5 rounded-full",
                                  status?.online
                                    ? "bg-emerald-500"
                                    : "bg-amber-400 animate-pulse",
                                )}
                              />
                              tunnel: {status?.status || "offline"}
                            </span>
                            <span className="inline-flex items-center gap-1.5 rounded border border-border px-2 py-0.5">
                              handshake:{" "}
                              {status?.last_handshake_at
                                ? new Date(status.last_handshake_at).toLocaleTimeString()
                                : "none yet"}
                            </span>
                          </div>
                        </div>
                      </div>
                    </div>

                    <Alert className="border-border bg-card/40">
                      <Terminal className="size-4" />
                      <AlertTitle className="text-xs">
                        On the MikroTik (after import)
                      </AlertTitle>
                      <AlertDescription className="text-[11px] space-y-2">
                        <ul className="list-disc list-inside text-muted-foreground space-y-1">
                          <li>
                            WAN IP:{" "}
                            <code className="text-foreground">/ip dhcp-client print</code>
                          </li>
                          <li>
                            Reach hub:{" "}
                            <code className="text-foreground">/ping 1.1.1.1</code>
                          </li>
                          <li>
                            Tunnel:{" "}
                            <code className="text-foreground">
                              /interface wireguard print
                            </code>{" "}
                            — look for last-handshake
                          </li>
                          <li>
                            Hub UDP <strong className="text-foreground">51820</strong> must not
                            be blocked by ISP/firewall
                          </li>
                        </ul>
                      </AlertDescription>
                    </Alert>

                    <Alert className="border-destructive/40 bg-destructive/5">
                      <Shield className="size-4 text-destructive" />
                      <AlertTitle className="text-xs">
                        &quot;not allowed by device-mode&quot; / fetch blocked
                      </AlertTitle>
                      <AlertDescription className="text-[11px] space-y-2 text-muted-foreground">
                        <p>
                          RouterOS 7.13+ <strong className="text-foreground">device-mode</strong>{" "}
                          can block <code className="text-foreground">/tool fetch</code>,{" "}
                          scheduler, or packages. Fix once on the router:
                        </p>
                        <pre className="overflow-auto border border-border bg-[#070A0F] p-2 font-mono text-[10px] text-cyan-300/95 whitespace-pre-wrap">
{`/system/device-mode/print
# If restricted, enable router features (requires physical confirmation / reboot):
/system/device-mode/update routerboard=yes
# Then reboot. Prefer pasting the full .rsc below if fetch stays blocked.`}
                        </pre>
                        <p>
                          Prefer <strong className="text-foreground">Copy</strong> on the full
                          .rsc and paste into New Terminal when zero-touch fetch fails.
                        </p>
                      </AlertDescription>
                    </Alert>
                  </div>
                )}

                <div className="border border-border bg-card/40 p-4 space-y-2">
                  <p className="text-xs font-semibold flex items-center gap-2">
                    <Zap className="size-3.5 text-primary" />
                    How Syntropy helps
                  </p>
                  <ul className="text-[11px] text-muted-foreground space-y-1 list-disc list-inside">
                    {(
                      setup?.guidance || [
                        "We store the script and give a one-time download link.",
                        "We watch WireGuard handshakes so you know when setup worked.",
                        "Local Winbox fallback stays available if the tunnel fails.",
                      ]
                    ).map((g) => (
                      <li key={g}>{g}</li>
                    ))}
                  </ul>
                </div>
              </div>

              <div className="lg:col-span-3 space-y-3">
                {!data && (
                  <div className="border border-dashed border-border p-8 text-center space-y-3">
                    <Terminal className="size-8 mx-auto text-muted-foreground" />
                    <p className="text-sm text-muted-foreground">
                      Generate a RouterOS script for this router. Secrets are
                      shown only once.
                    </p>
                    <Button
                      type="button"
                      size="sm"
                      disabled={loading}
                      onClick={() => void generate()}
                    >
                      {loading ? (
                        <Loader2 className="size-4 animate-spin" />
                      ) : (
                        <FileCode2 className="size-4" />
                      )}
                      Generate &amp; store script
                    </Button>
                  </div>
                )}

                {data?.zero_touch && (
                  <div className="border border-primary/40 bg-primary/5 p-4 space-y-3">
                    <p className="text-xs font-semibold flex items-center gap-2">
                      <Zap className="size-3.5 text-primary" />
                      Zero-touch command (needs /tool fetch)
                    </p>
                    <p className="text-[11px] text-muted-foreground">
                      On the MikroTik: open{" "}
                      <strong className="text-foreground">New Terminal</strong>,
                      paste this script, press Enter. It brings up WAN DHCP and DNS
                      on a clean router, downloads the bootstrap, then imports it.
                      Watch the <code className="text-foreground">SYNTROPY:</code> lines.
                      If you see <em>not allowed by device-mode</em>, use the full .rsc
                      copy below instead.
                    </p>
                    <pre className="max-h-48 overflow-auto border border-border bg-[#070A0F] p-3 font-mono text-[10px] leading-relaxed text-cyan-300/95 whitespace-pre-wrap break-all select-all">
                      {data.zero_touch.command}
                    </pre>
                    <Button
                      type="button"
                      size="sm"
                      onClick={() =>
                        void copyText(data.zero_touch!.command, "zt")
                      }
                    >
                      {copied === "zt" ? (
                        <Check className="size-4 text-emerald-500" />
                      ) : (
                        <Copy className="size-4" />
                      )}
                      Copy zero-touch command
                    </Button>
                  </div>
                )}

                {data?.rsc && (
                  <div>
                    <div className="flex items-center justify-between border border-b-0 border-border bg-muted px-3 py-2">
                      <span className="font-mono text-[10px] text-muted-foreground flex items-center gap-1.5">
                        <Terminal className="size-3" />
                        Full .rsc (fallback)
                      </span>
                      <div className="flex gap-1">
                        <Button
                          type="button"
                          variant="ghost"
                          size="xs"
                          onClick={() => void copyText(data.rsc, "rsc")}
                        >
                          <Copy className="size-3.5" />
                          Copy
                        </Button>
                        <Button
                          type="button"
                          variant="outline"
                          size="xs"
                          onClick={() =>
                            downloadScript(
                              data.rsc,
                              `syntropy-${data.portal_slug}-bootstrap.rsc`,
                            )
                          }
                        >
                          <Download className="size-3.5" />
                          .rsc
                        </Button>
                      </div>
                    </div>
                    <pre className="max-h-[min(40vh,320px)] overflow-auto border border-border bg-[#070A0F] p-3 font-mono text-[10px] leading-relaxed text-emerald-400/90 select-all">
                      <code>{data.rsc}</code>
                    </pre>
                    <p className="text-[10px] text-muted-foreground mt-1.5">
                      Recommended if zero-touch fails: Copy → New Terminal → paste entire script → Enter.
                    </p>
                  </div>
                )}
              </div>
            </div>
          )}

          {step === "network" && (
            <div className="space-y-6">
              {!canNetwork && (
                <Alert variant="destructive">
                  <AlertTitle className="text-xs">Router offline</AlertTitle>
                  <AlertDescription className="text-[11px]">
                    Go back to Provisioning and wait for Online, or enable
                    “Allow offline config” in Details.
                  </AlertDescription>
                </Alert>
              )}

              <section className="space-y-3 border border-border p-4">
                <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground flex items-center gap-2">
                  <Network className="size-3.5" /> Services
                </p>
                <div className="flex flex-wrap gap-4 text-sm">
                  <label className="flex items-center gap-2 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={enableHotspot}
                      onChange={(e) => setEnableHotspot(e.target.checked)}
                    />
                    Hotspot (captive portal)
                  </label>
                  <label className="flex items-center gap-2 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={enablePppoe}
                      onChange={(e) => setEnablePppoe(e.target.checked)}
                    />
                    PPPoE Server
                  </label>
                </div>
              </section>

              <section className="space-y-3 border border-border p-4">
                <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  Hotspot settings
                </p>
                <label className="flex items-center gap-2 text-sm cursor-pointer">
                  <input
                    type="checkbox"
                    checked={antiSharing}
                    onChange={(e) => setAntiSharing(e.target.checked)}
                  />
                  <span>
                    Block Personal Hotspot / tethering
                    <span className="block text-[11px] text-muted-foreground">
                      Sets TTL=1 toward clients and drops tethered hops so a
                      paid phone cannot share internet with a second device.
                    </span>
                  </span>
                </label>
                <label className="flex items-center gap-2 text-sm cursor-pointer">
                  <input
                    type="checkbox"
                    checked={customSubnet}
                    onChange={(e) => setCustomSubnet(e.target.checked)}
                  />
                  <span>
                    Use Custom Subnet (campus 10.54.0.0/16)
                    <span className="block text-[11px] text-muted-foreground">
                      Default is 10.10.0.0/24 — switch for high concurrent
                      devices.
                    </span>
                  </span>
                </label>
                {customSubnet && (
                  <div className="grid sm:grid-cols-2 gap-3 pt-1">
                    <div className="space-y-1">
                      <Label className="text-[11px]">Gateway CIDR</Label>
                      <Input
                        className="font-mono text-xs"
                        value={gatewayCidr}
                        onChange={(e) => setGatewayCidr(e.target.value)}
                      />
                    </div>
                    <div className="space-y-1">
                      <Label className="text-[11px]">DHCP pool</Label>
                      <Input
                        className="font-mono text-xs"
                        value={poolRanges}
                        onChange={(e) => setPoolRanges(e.target.value)}
                      />
                    </div>
                  </div>
                )}
              </section>

              <section className="space-y-3 border border-border p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                    Bridge ports
                  </p>
                  <Button
                    type="button"
                    size="xs"
                    variant="outline"
                    disabled={detecting}
                    onClick={() => void detectPorts()}
                  >
                    {detecting ? (
                      <Loader2 className="size-3.5 animate-spin" />
                    ) : (
                      <RefreshCw className="size-3.5" />
                    )}
                    Detect Ports from Router
                  </Button>
                </div>
                <p className="text-[11px] text-muted-foreground">
                  Ports to add to bridge.{" "}
                  <strong className="text-foreground">
                    Never select WAN ({wanIface})
                  </strong>
                  .
                </p>
                {ifaceMsg && (
                  <p className="text-[11px] text-emerald-500">{ifaceMsg}</p>
                )}
                <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-2">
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
                          "flex items-center gap-2 text-sm border border-border px-3 py-2",
                          isWan
                            ? "opacity-50 cursor-not-allowed"
                            : "cursor-pointer hover:border-primary/50",
                          checked && !isWan && "border-primary/60 bg-primary/5",
                        )}
                      >
                        <input
                          type="checkbox"
                          disabled={Boolean(isWan)}
                          checked={isWan ? true : checked}
                          onChange={() => togglePort(ifc.name)}
                        />
                        <span className="font-mono text-xs">{ifc.name}</span>
                        {isWan && (
                          <Badge variant="secondary" className="text-[9px]">
                            WAN
                          </Badge>
                        )}
                      </label>
                    );
                  })}
                </div>
                <div className="flex items-center gap-2 pt-1">
                  <Input
                    className="font-mono text-xs max-w-xs h-8"
                    placeholder="Custom port (e.g. sfp-sfpplus1, ether24)"
                    value={customPortName}
                    onChange={(e) => setCustomPortName(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") {
                        e.preventDefault();
                        addCustomPort();
                      }
                    }}
                  />
                  <Button
                    type="button"
                    size="xs"
                    variant="outline"
                    onClick={addCustomPort}
                  >
                    Add Port
                  </Button>
                </div>
              </section>

              <section className="space-y-3 border border-border p-4">
                <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground flex items-center gap-2">
                  <Wifi className="size-3.5" /> WiFi
                </p>
                <label className="flex items-center gap-2 text-sm cursor-pointer">
                  <input
                    type="checkbox"
                    checked={wifiEnabled}
                    onChange={(e) => setWifiEnabled(e.target.checked)}
                  />
                  <span>
                    This router has a WiFi interface
                    <span className="block text-[11px] text-muted-foreground">
                      Enable to configure wlan1 as an open (no-password)
                      captive network.
                    </span>
                  </span>
                </label>
                {wifiEnabled && (
                  <div className="space-y-1">
                    <Label htmlFor="rs-ssid">
                      WiFi Network Name (SSID){" "}
                      <span className="text-destructive">*</span>
                    </Label>
                    <Input
                      id="rs-ssid"
                      value={wifiSsid}
                      onChange={(e) => setWifiSsid(e.target.value)}
                      placeholder="Syntropy WIFI"
                    />
                  </div>
                )}
              </section>

              {applyJob?.result_report && applyJob.result_report.length > 0 && (
                <div className="border border-emerald-500/40 bg-emerald-500/5 p-4 space-y-2">
                  <p className="text-xs font-semibold text-emerald-500 flex items-center gap-2">
                    <CheckCircle2 className="size-4" /> Router configured!
                  </p>
                  <ul className="text-[11px] space-y-1">
                    {applyJob.result_report.map((r) => (
                      <li key={r.code + r.message} className="flex gap-2">
                        <span>{r.ok ? "✓" : "·"}</span>
                        <span>{r.message}</span>
                      </li>
                    ))}
                  </ul>
                  {applyJob.zero_touch?.command && (
                    <div className="pt-2 space-y-2">
                      <p className="text-[11px] text-muted-foreground">
                        Optional: re-import on the router if hub push was
                        deferred.
                      </p>
                      <Button
                        type="button"
                        size="xs"
                        variant="outline"
                        onClick={() =>
                          void copyText(
                            applyJob.zero_touch!.command,
                            "applyzt",
                          )
                        }
                      >
                        <Copy className="size-3.5" />
                        Copy Phase-B zero-touch
                      </Button>
                    </div>
                  )}
                </div>
              )}

              {confirmApply && (
                <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4">
                  <div className="w-full max-w-md border border-border bg-background p-6 space-y-4 shadow-xl">
                    <div className="flex justify-center">
                      <div className="rounded-full bg-amber-500/15 p-3 text-amber-500">
                        <AlertTriangle className="size-6" />
                      </div>
                    </div>
                    <h3 className="text-center text-base font-semibold">
                      Apply to MikroTik?
                    </h3>
                    <p className="text-center text-xs text-muted-foreground">
                      This will push the bridge, IP pool, DHCP, and selected
                      services to the router. Ensure the router is online.
                    </p>
                    <div className="flex gap-2 justify-center">
                      <Button
                        type="button"
                        variant="outline"
                        onClick={() => setConfirmApply(false)}
                      >
                        Cancel
                      </Button>
                      <Button
                        type="button"
                        className="bg-emerald-600 hover:bg-emerald-500"
                        disabled={loading}
                        onClick={() => void applyConfig()}
                      >
                        {loading ? (
                          <Loader2 className="size-4 animate-spin" />
                        ) : (
                          <Radio className="size-4" />
                        )}
                        Apply Now
                      </Button>
                    </div>
                  </div>
                </div>
              )}
            </div>
          )}
        </div>

        <DialogFooter className="shrink-0 border-t border-border px-6 py-4 sm:justify-between gap-2">
          {step === "details" && (
            <>
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={loading}
                onClick={() => void saveDetails()}
              >
                Save changes
              </Button>
              <Button
                type="button"
                size="sm"
                disabled={loading || !name.trim()}
                onClick={() => void goNextFromDetails()}
              >
                Next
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
                  onClick={() => {
                    if (
                      confirm(
                        "Rotate regenerates WireGuard keys and re-shows secrets. Continue?",
                      )
                    ) {
                      void generate({ rotate: true });
                    }
                  }}
                >
                  Rotate keys
                </Button>
                {!data && (
                  <Button
                    type="button"
                    size="sm"
                    disabled={loading}
                    onClick={() => void generate()}
                  >
                    {loading ? (
                      <Loader2 className="size-4 animate-spin" />
                    ) : null}
                    Generate script
                  </Button>
                )}
              </div>
              <Button
                type="button"
                size="sm"
                disabled={!canNetwork}
                title={
                  !canNetwork
                    ? "Wait until Online or allow offline config"
                    : undefined
                }
                onClick={goNextFromProvisioning}
              >
                Next: Hotspot &amp; PPPoE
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
                  className="bg-emerald-600 hover:bg-emerald-500"
                  disabled={loading || !canNetwork}
                  onClick={() => setConfirmApply(true)}
                >
                  <Zap className="size-4" />
                  Apply Configuration to Router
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
        "w-full text-left border p-3 transition-colors",
        active
          ? "border-primary bg-primary/10"
          : "border-border hover:border-primary/40",
      )}
    >
      <div className="flex items-center gap-2">
        <span className="text-sm font-medium">{title}</span>
        {recommended && (
          <Badge variant="secondary" className="text-[9px]">
            Recommended
          </Badge>
        )}
      </div>
      <p className="text-[11px] text-muted-foreground mt-1">{description}</p>
    </button>
  );
}
