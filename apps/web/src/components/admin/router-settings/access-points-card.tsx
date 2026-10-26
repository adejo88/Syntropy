"use client";

import { useCallback, useEffect, useState } from "react";
import { Loader2, RadioTower, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { authFetch } from "@/lib/api";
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
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

type AccessPoint = {
  id: string;
  name: string;
  mac_address: string;
  uplink_port: string;
  address?: string;
  vlan_id: number;
  lease_applied: boolean;
  bypass_present: boolean;
};

export function RouterAccessPointsCard({
  token,
  routerId,
  online,
}: {
  token: string;
  routerId: string;
  online: boolean;
}) {
  const [points, setPoints] = useState<AccessPoint[]>([]);
  const [loading, setLoading] = useState(true);
  const [name, setName] = useState("");
  const [mac, setMac] = useState("");
  const [uplink, setUplink] = useState("");
  const [busy, setBusy] = useState<string | null>(null);
  const [removing, setRemoving] = useState<AccessPoint | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await authFetch(`/v1/routers/${routerId}/access-points`, token);
      if (!res.ok) {
        setPoints([]);
        return;
      }
      const body = (await res.json()) as { access_points?: AccessPoint[] };
      setPoints(body.access_points ?? []);
    } catch {
      setPoints([]);
    } finally {
      setLoading(false);
    }
  }, [routerId, token]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  async function addPoint() {
    setBusy("add");
    try {
      const res = await authFetch(`/v1/routers/${routerId}/access-points`, token, {
        method: "POST",
        body: JSON.stringify({
          name: name.trim(),
          mac_address: mac.trim(),
          uplink_port: uplink.trim(),
        }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        toast.error(body.error?.message || "Could not add the access point");
        return;
      }
      setName("");
      setMac("");
      setUplink("");
      const address = body.access_point?.address as string | undefined;
      if (body.applied) {
        toast.success(
          address
            ? `Access point added. Management address ${address} on VLAN 88.`
            : "Access point added. Management lease is on VLAN 88.",
        );
      } else {
        toast.warning(
          body.reason || "Saved. The management lease installs when the router is online.",
        );
      }
      await load();
    } catch {
      toast.error("Network error");
    } finally {
      setBusy(null);
    }
  }

  async function install(ap: AccessPoint) {
    setBusy(ap.id);
    try {
      const res = await authFetch(
        `/v1/routers/${routerId}/access-points/${ap.id}/install`,
        token,
        { method: "POST" },
      );
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        toast.error(body.error?.message || "Could not install the management lease");
        return;
      }
      if (body.applied) toast.success("Management lease installed on the router");
      else toast.warning(body.reason || "Router did not accept the management lease yet");
      await load();
    } catch {
      toast.error("Network error");
    } finally {
      setBusy(null);
    }
  }

  async function clearBypass(ap: AccessPoint) {
    setBusy(`bypass-${ap.id}`);
    try {
      const res = await authFetch(
        `/v1/routers/${routerId}/access-points/${ap.id}/clear-bypass`,
        token,
        { method: "POST" },
      );
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        toast.error(body.error?.message || "Could not remove the old bypass");
        return;
      }
      if (body.applied) toast.success("Old hotspot bypass removed");
      else toast.warning(body.reason || "Router did not remove the old bypass yet");
      await load();
    } catch {
      toast.error("Network error");
    } finally {
      setBusy(null);
    }
  }

  async function remove(ap: AccessPoint) {
    setBusy(ap.id);
    try {
      const res = await authFetch(
        `/v1/routers/${routerId}/access-points/${ap.id}`,
        token,
        { method: "DELETE" },
      );
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        toast.error(body.error?.message || "Could not remove the access point");
        return;
      }
      toast.success(`${ap.name} removed`);
      setRemoving(null);
      await load();
    } catch {
      toast.error("Network error");
    } finally {
      setBusy(null);
    }
  }

  const canAdd = name.trim() !== "" && mac.trim() !== "" && uplink.trim() !== "";

  return (
    <Card size="sm" className="lg:col-span-2">
      <CardHeader>
        <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
          <RadioTower className="size-4" />
          Access points
        </CardTitle>
        <CardDescription>
          Each access point gets a static address on management VLAN 88. Phones
          on its Wi-Fi stay untagged on guest VLAN 100 and still see the portal.
          {online ? "" : " The router is offline, so a new access point is saved and installed when it reconnects."}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <ul className="list-disc space-y-1 pl-5 text-sm text-muted-foreground">
          <li>Put the access point in bridge mode. Turn its DHCP server and NAT off.</li>
          <li>Set its management VLAN to 88 and leave the guest SSID untagged (PVID 100).</li>
          <li>Plug it into the Ethernet port you enter below. That port becomes a trunk.</li>
        </ul>

        <form
          className="grid gap-3 sm:grid-cols-2 lg:grid-cols-[1fr_1fr_9rem_auto] lg:items-end"
          onSubmit={(event) => {
            event.preventDefault();
            void addPoint();
          }}
        >
          <div className="space-y-1.5">
            <Label htmlFor="ap-name">Name</Label>
            <Input
              id="ap-name"
              value={name}
              onChange={(event) => setName(event.target.value)}
              placeholder="Hall Huawei"
              maxLength={40}
              required
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="ap-mac">AP MAC address</Label>
            <Input
              id="ap-mac"
              value={mac}
              onChange={(event) => setMac(event.target.value)}
              placeholder="AA:BB:CC:DD:EE:FF"
              autoCapitalize="characters"
              spellCheck={false}
              required
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="ap-uplink">Uplink port</Label>
            <Input
              id="ap-uplink"
              value={uplink}
              onChange={(event) => setUplink(event.target.value)}
              placeholder="ether3"
              spellCheck={false}
              required
            />
          </div>
          <Button type="submit" disabled={busy !== null || !canAdd}>
            {busy === "add" ? <Loader2 className="size-4 animate-spin" /> : null}
            Add access point
          </Button>
        </form>

        {loading ? (
          <p className="text-sm text-muted-foreground">Loading access points…</p>
        ) : points.length === 0 ? (
          <p className="text-sm text-muted-foreground">No access points on this router yet.</p>
        ) : (
          <ul className="divide-y divide-border border border-border">
            {points.map((ap) => (
              <li key={ap.id} className="flex flex-wrap items-center justify-between gap-3 px-3 py-2.5">
                <div className="min-w-0">
                  <p className="text-sm font-semibold text-foreground">{ap.name}</p>
                  <p className="font-mono text-xs text-muted-foreground">
                    {ap.mac_address}
                    {ap.uplink_port ? ` · ${ap.uplink_port}` : ""}
                    {ap.address ? ` · ${ap.address}` : ""}
                    {` · VLAN ${ap.vlan_id || 88}`}
                  </p>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-xs font-medium text-muted-foreground">
                    {ap.lease_applied ? "Management lease installed" : "Not on the router yet"}
                    {ap.bypass_present ? " · old bypass still present" : ""}
                  </span>
                  {!ap.lease_applied ? (
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={busy !== null}
                      onClick={() => void install(ap)}
                    >
                      {busy === ap.id ? <Loader2 className="size-4 animate-spin" /> : null}
                      Install management
                    </Button>
                  ) : null}
                  {ap.lease_applied && ap.bypass_present ? (
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={busy !== null}
                      onClick={() => void clearBypass(ap)}
                    >
                      {busy === `bypass-${ap.id}` ? <Loader2 className="size-4 animate-spin" /> : null}
                      Remove old bypass
                    </Button>
                  ) : null}
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    disabled={busy !== null}
                    onClick={() => setRemoving(ap)}
                  >
                    <Trash2 className="size-3.5" />
                    Remove
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </CardContent>

      <Dialog open={removing !== null} onOpenChange={(open) => !open && setRemoving(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Remove {removing?.name}?</DialogTitle>
            <DialogDescription>
              The management lease comes off VLAN 88. If no other access point
              uses {removing?.uplink_port || "that port"}, it goes back to a guest
              access port. Phones already on its Wi-Fi stay on the guest network.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setRemoving(null)}>
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={busy !== null || !removing}
              onClick={() => removing && void remove(removing)}
            >
              {busy && removing && busy === removing.id ? (
                <Loader2 className="size-4 animate-spin" />
              ) : null}
              Remove access point
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Card>
  );
}
