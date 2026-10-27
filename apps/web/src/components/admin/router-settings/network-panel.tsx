"use client";

import { useMemo, useState } from "react";
import { Loader2, RefreshCw, ShieldBan, Wifi } from "lucide-react";
import { toast } from "sonner";
import {
  authFetch,
  type ApplyReportItem,
  type NetworkConfigJob,
  type Router,
  type RouterInterface,
} from "@/lib/api";
import { copyToClipboard } from "@/lib/clipboard";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { cn } from "@/lib/utils";

type Desired = {
  services?: { hotspot?: boolean; pppoe?: boolean };
  hotspot?: {
    anti_sharing?: boolean;
    dns_name?: string;
    gateway_cidr?: string;
    pool_ranges?: string;
    custom_subnet?: boolean;
    lease_time?: string;
  };
  bridge?: { name?: string; ports?: string[] };
  wifi?: { enabled?: boolean; ssid?: string; interface?: string };
  pppoe?: { enabled?: boolean };
  wan_interface?: string;
};

export function RouterNetworkPanel({
  token,
  router,
  online,
  onSaved,
}: {
  token: string;
  router: Router;
  online: boolean;
  onSaved: () => void;
}) {
  const desired = (router.desired_network_config ?? {}) as Desired;
  const [enableHotspot, setEnableHotspot] = useState(
    desired.services?.hotspot !== false,
  );
  const [enablePppoe, setEnablePppoe] = useState(
    Boolean(desired.services?.pppoe || desired.pppoe?.enabled),
  );
  const [antiSharing, setAntiSharing] = useState(
    desired.hotspot?.anti_sharing ?? router.anti_sharing ?? true,
  );
  const [customSubnet, setCustomSubnet] = useState(
    Boolean(desired.hotspot?.custom_subnet),
  );
  const [gatewayCidr, setGatewayCidr] = useState(
    desired.hotspot?.gateway_cidr || "10.10.0.1/24",
  );
  const [poolRanges, setPoolRanges] = useState(
    desired.hotspot?.pool_ranges || "10.10.0.10-10.10.0.250",
  );
  const [dnsName, setDnsName] = useState(
    desired.hotspot?.dns_name || router.hotspot_dns_name || "",
  );
  const [wifiEnabled, setWifiEnabled] = useState(
    desired.wifi?.enabled ?? true,
  );
  const [wifiSsid, setWifiSsid] = useState(
    desired.wifi?.ssid || "Syntropy WiFi",
  );
  const [wifiIface, setWifiIface] = useState(desired.wifi?.interface || "");
  const [ports, setPorts] = useState<string[]>(() => {
    const wanName = router.wan_interface || desired.wan_interface || "ether1";
    return (desired.bridge?.ports ?? []).filter((name) => isCustomerPort(name, wanName));
  });
  const [ifaces, setIfaces] = useState<RouterInterface[]>([]);
  const [detecting, setDetecting] = useState(false);
  const [applying, setApplying] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [lastJob, setLastJob] = useState<NetworkConfigJob | null>(null);
  const wan = router.wan_interface || desired.wan_interface || "ether1";

  const selectable = useMemo(
    () => ifaces.filter((i) => isCustomerPort(i.name, wan) && !i.is_wan_candidate),
    [ifaces, wan],
  );

  async function detectPorts() {
    setDetecting(true);
    setError(null);
    try {
      const res = await authFetch(`/v1/routers/${router.id}/interfaces`, token);
      if (!res.ok) {
        setError("Could not detect ports. Is the router online?");
        return;
      }
      const body = await res.json();
      const items = (body.items ?? []) as RouterInterface[];
      setIfaces(items);
      const radio = firstRadio(items);
      if (radio) setWifiIface(radio);
      if (ports.length === 0) {
        setPorts(
          items
            .filter((i) => !i.disabled && !i.is_wan_candidate && isCustomerPort(i.name, wan))
            .map((i) => i.name),
        );
      }
      toast.success(`Found ${items.length} interfaces`);
    } catch {
      setError("Network error detecting ports");
    } finally {
      setDetecting(false);
    }
  }

  async function apply() {
    if (!online) {
      toast.message("Router is offline", {
        description: "Wait until the tunnel is online, or use Setup to copy a script.",
      });
      return;
    }
    if (ports.length === 0) {
      setError("Select at least one LAN port. Detect lists the live ether, SFP, and radio ports.");
      return;
    }
    setApplying(true);
    setError(null);
    try {
      const res = await authFetch(
        `/v1/routers/${router.id}/network-config`,
        token,
        {
          method: "POST",
          body: JSON.stringify({
            services: { hotspot: enableHotspot, pppoe: enablePppoe },
            hotspot: {
              anti_sharing: antiSharing,
              dns_name: dnsName.trim(),
              gateway_cidr: gatewayCidr.trim(),
              pool_ranges: poolRanges.trim(),
              custom_subnet: customSubnet,
              lease_time: "1h",
            },
            bridge: { name: "bridge-syntropy-hs", ports },
            wifi: {
              enabled: wifiEnabled,
              interface: wifiIface,
              ssid: wifiSsid.trim(),
            },
            pppoe: {
              enabled: enablePppoe,
              service_name: "syntropy",
              interface: "bridge-syntropy-hs",
            },
            wan_interface: wan,
          }),
        },
      );
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setError(body.error?.message || "Apply failed");
        return;
      }
      const job = (await res.json()) as NetworkConfigJob;
      const failures = (job.result_report || []).filter((r) => !r.ok);
      if (job.status === "failed") {
        setError(
          job.error_message ||
            failures[0]?.message ||
            "Push failed on the router",
        );
        toast.error("Config push failed", {
          description: "Use the zero-touch command below as a fallback.",
          duration: 8000,
        });
      } else if (job.status === "pending_zero_touch") {
        toast.message("Router not pushed", {
          description:
            job.error_message ||
            "Live push unavailable — copy the zero-touch command into the router.",
          duration: 8000,
        });
      } else {
        toast.success("Network config applied to router");
      }
      setLastJob(job);
      onSaved();
    } catch {
      setError("Network error applying configuration");
    } finally {
      setApplying(false);
    }
  }

  function togglePort(name: string) {
    if (name === wan) return;
    setPorts((prev) =>
      prev.includes(name) ? prev.filter((p) => p !== name) : [...prev, name],
    );
  }

  return (
    <div className="grid gap-4 lg:grid-cols-5">
      <Card
        size="sm"
        className={cn(
          "lg:col-span-2",
          antiSharing
            ? "border-emerald-500/40"
            : "border-amber-500/40",
        )}
      >
        <CardHeader>
          <CardTitle className="flex items-center gap-2 normal-case tracking-tight text-base">
            <ShieldBan className="size-4 text-primary" />
            Anti-hotspot sharing
          </CardTitle>
          <CardDescription>
            Stops a paid phone from sharing Personal Hotspot. RADIUS
            shared-users cannot see NAT behind one MAC — this uses TTL=1 toward
            clients.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3">
          <label className="flex items-start gap-3 text-sm">
            <Checkbox
              checked={antiSharing}
              onCheckedChange={(v) => setAntiSharing(v === true)}
              className="mt-0.5"
            />
            <span>
              <span className="font-semibold">Block tethering</span>
              <span className="mt-0.5 block text-xs text-muted-foreground">
                Applied when you push network config. Does not kick current
                sessions by itself.
              </span>
            </span>
          </label>
        </CardContent>
      </Card>

      <Card size="sm" className="lg:col-span-3">
        <CardHeader>
          <CardTitle className="normal-case tracking-tight text-base">
            Hotspot &amp; PPPoE
          </CardTitle>
          <CardDescription>
            Push bridge, DHCP, and services to the live router.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          {error ? (
            <Alert variant="destructive">
              <AlertTitle>Apply failed</AlertTitle>
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          ) : null}
          {lastJob && lastJob.status !== "succeeded" ? (
            <JobFallbackBlock job={lastJob} failures={(lastJob.result_report || []).filter((r) => !r.ok)} />
          ) : null}
          <div className="flex flex-wrap gap-4">
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                checked={enableHotspot}
                onCheckedChange={(v) => setEnableHotspot(v === true)}
              />
              Hotspot
            </label>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                checked={enablePppoe}
                onCheckedChange={(v) => setEnablePppoe(v === true)}
              />
              PPPoE
            </label>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                checked={customSubnet}
                onCheckedChange={(v) => setCustomSubnet(v === true)}
              />
              Custom subnet
            </label>
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="hs-dns">Hotspot DNS</Label>
              <Input
                id="hs-dns"
                className="font-mono"
                value={dnsName}
                onChange={(e) => setDnsName(e.target.value)}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="hs-gw">Gateway CIDR</Label>
              <Input
                id="hs-gw"
                className="font-mono"
                value={gatewayCidr}
                onChange={(e) => setGatewayCidr(e.target.value)}
              />
            </div>
            <div className="space-y-2 sm:col-span-2">
              <Label htmlFor="hs-pool">IP pool</Label>
              <Input
                id="hs-pool"
                className="font-mono"
                value={poolRanges}
                onChange={(e) => setPoolRanges(e.target.value)}
              />
            </div>
          </div>
          <label className="flex items-center gap-2 text-sm">
            <Checkbox
              checked={wifiEnabled}
              onCheckedChange={(v) => setWifiEnabled(v === true)}
            />
            <Wifi className="size-3.5" />
            Guest SSID
          </label>
          {wifiEnabled ? (
            <Input
              value={wifiSsid}
              onChange={(e) => setWifiSsid(e.target.value)}
              placeholder="SSID"
            />
          ) : null}

          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <Label>Bridge ports</Label>
              <Button
                type="button"
                variant="outline"
                size="xs"
                onClick={() => void detectPorts()}
                disabled={detecting}
              >
                {detecting ? (
                  <Loader2 className="size-3.5 animate-spin" />
                ) : (
                  <RefreshCw className="size-3.5" />
                )}
                Detect
              </Button>
            </div>
            {selectable.length === 0 && ports.length === 0 ? (
              <p className="text-xs text-muted-foreground">
                Detect ports from the live router. Apply stays off until a LAN
                port is selected. The WAN, loopback, bridges, and the tunnel
                are left off the list.
              </p>
            ) : (
              <div className="flex flex-wrap gap-2">
                {(selectable.length > 0
                  ? selectable.map((i) => i.name)
                  : ports
                ).map((name) => (
                  <label
                    key={name}
                    className="inline-flex items-center gap-1.5 border border-border px-2 py-1 text-xs font-mono"
                  >
                    <Checkbox
                      checked={ports.includes(name)}
                      onCheckedChange={() => togglePort(name)}
                    />
                    {name}
                  </label>
                ))}
              </div>
            )}
          </div>

          <Button
            type="button"
            onClick={() => void apply()}
            disabled={applying || ports.length === 0}
          >
            {applying ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <ShieldBan className="size-4" />
            )}
            Apply to router
          </Button>
        </CardContent>
      </Card>
    </div>
  );
}

// JobFallbackBlock renders the per-op failure report and the zero-touch
// command only when the live push failed or was not attempted.
function isCustomerPort(name: string, wan: string): boolean {
  const n = name.trim();
  if (n === "" || n === wan) return false;
  return /^(ether|sfp|qsfp|combo|wifi|wlan)\d+$/i.test(n);
}

function firstRadio(items: RouterInterface[]): string {
  const names = new Set(items.map((i) => i.name));
  for (const candidate of ["wifi1", "wlan1", "wifi2", "wlan2"]) {
    if (names.has(candidate)) return candidate;
  }
  return "";
}

function JobFallbackBlock({
  job,
  failures,
}: {
  job: NetworkConfigJob;
  failures: ApplyReportItem[];
}) {
  const failed = job.status === "failed";
  return (
    <Alert variant={failed ? "destructive" : undefined} className="lg:col-span-5">
      <AlertTitle>
        {failed ? "Push failed — router may be partially configured" : "Zero-touch required"}
      </AlertTitle>
      <AlertDescription>
        <div className="space-y-2">
          {job.error_message ? <p className="font-mono text-xs">{job.error_message}</p> : null}
          {failures.length > 0 ? (
            <ul className="list-disc pl-4 font-mono text-xs">
              {failures.map((f, i) => (
                <li key={`${f.code}-${i}`}>
                  {f.code}: {f.message}
                </li>
              ))}
            </ul>
          ) : null}
          {job.zero_touch?.command ? (
            <>
              <p className="text-xs">
                Fallback: paste this zero-touch command into MikroTik New Terminal to converge
                the configuration.
              </p>
              <pre className="max-h-56 overflow-auto border bg-muted/40 p-2 font-mono text-[11px] leading-relaxed whitespace-pre-wrap">
                {job.zero_touch.command}
              </pre>
              <Button
                type="button"
                variant="outline"
                size="xs"
                onClick={() => {
                  void copyToClipboard(job.zero_touch!.command).then((ok) => {
                    if (ok) toast.success("Command copied");
                  });
                }}
              >
                Copy command
              </Button>
            </>
          ) : null}
          </div>
      </AlertDescription>
    </Alert>
  );
}
