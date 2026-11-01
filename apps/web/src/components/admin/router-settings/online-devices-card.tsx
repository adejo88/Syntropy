"use client";

import { useEffect, useState } from "react";
import { authFetch, formatBytes } from "@/lib/api";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";

export type OnlineDevice = {
  radacct_id: number;
  username: string;
  mac_address: string;
  ip_address: string;
  started_at: string | null;
  session_time_sec: number;
  total_octets: number;
  package_name: string | null;
};

/** Devices with an open RADIUS accounting session on this router. */
export function RouterOnlineDevicesCard({ token, routerId }: { token: string; routerId: string }) {
  const [devices, setDevices] = useState<OnlineDevice[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    const load = async () => {
      try {
        const res = await authFetch(`/v1/routers/${routerId}/online-devices`, token);
        if (!res.ok) throw new Error(String(res.status));
        const body = (await res.json()) as { devices?: OnlineDevice[] };
        if (alive) {
          setDevices(body.devices ?? []);
          setError(null);
        }
      } catch {
        if (alive) setError("Could not load online devices");
      }
    };
    void load();
    const t = setInterval(load, 30_000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, [routerId, token]);

  return (
    <Card size="sm" className="lg:col-span-3">
      <CardHeader>
        <CardTitle className="normal-case tracking-tight text-base">
          Online devices{devices ? ` (${devices.length})` : ""}
        </CardTitle>
        <CardDescription>Open RADIUS sessions on this router, refreshed every 30s.</CardDescription>
      </CardHeader>
      <CardContent>
        {error ? (
          <p className="text-sm text-destructive">{error}</p>
        ) : devices == null ? (
          <p className="text-sm text-muted-foreground">Loading…</p>
        ) : devices.length === 0 ? (
          <p className="text-sm text-muted-foreground">No devices online.</p>
        ) : (
          <ul className="divide-y divide-border text-xs">
            {devices.map((d) => (
              <li key={d.radacct_id} className="flex flex-wrap items-center justify-between gap-2 py-2">
                <span className="font-mono">{d.mac_address || d.username}</span>
                <span className="font-mono text-muted-foreground">{d.ip_address}</span>
                <span>{d.package_name ?? "—"}</span>
                <span className="text-muted-foreground">
                  {Math.floor(d.session_time_sec / 60)}m · {formatBytes(d.total_octets)}
                </span>
              </li>
            ))}
          </ul>
        )}
      </CardContent>
    </Card>
  );
}
