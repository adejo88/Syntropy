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
  applied: boolean;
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
        body: JSON.stringify({ name: name.trim(), mac_address: mac.trim() }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        toast.error(body.error?.message || "Could not add the access point");
        return;
      }
      setName("");
      setMac("");
      if (body.applied) {
        toast.success("Access point added. It can use the internet. Phones on it still see the portal.");
      } else {
        toast.warning(
          body.reason || "Saved. The bypass installs when the router is online.",
        );
      }
      await load();
    } catch {
      toast.error("Network error");
    } finally {
      setBusy(null);
    }
  }

  async function retry(ap: AccessPoint) {
    setBusy(ap.id);
    try {
      const res = await authFetch(
        `/v1/routers/${routerId}/access-points/${ap.id}/bypass`,
        token,
        { method: "POST" },
      );
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        toast.error(body.error?.message || "Could not install the bypass");
        return;
      }
      if (body.applied) toast.success("Bypass installed on the router");
      else toast.warning(body.reason || "Router did not accept the bypass yet");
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

  return (
    <Card size="sm" className="lg:col-span-2">
      <CardHeader>
        <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
          <RadioTower className="size-4" />
          Access points
        </CardTitle>
        <CardDescription>
          Plug the AP into a hotspot port in bridge mode, with its own DHCP and
          portal turned off. Adding it here lets that AP reach the internet.
          Phones on its Wi-Fi still get the Syntropy portal.
          {online ? "" : " The router is offline, so a new AP is saved and installed when it reconnects."}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <form
          className="grid gap-3 sm:grid-cols-[1fr_1fr_auto] sm:items-end"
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
          <Button type="submit" disabled={busy !== null || !name.trim() || !mac.trim()}>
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
                  <p className="font-mono text-xs text-muted-foreground">{ap.mac_address}</p>
                </div>
                <div className="flex items-center gap-2">
                  <span className="text-xs font-medium text-muted-foreground">
                    {ap.applied ? "Bypass installed" : "Not on the router yet"}
                  </span>
                  {!ap.applied ? (
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={busy !== null}
                      onClick={() => void retry(ap)}
                    >
                      {busy === ap.id ? <Loader2 className="size-4 animate-spin" /> : null}
                      Install bypass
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
              The access point goes back onto the captive portal, so it may lose
              its own internet. Phones already on its Wi-Fi keep using the hotspot.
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
