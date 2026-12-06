"use client";

import { useState } from "react";
import { Loader2, Save } from "lucide-react";
import { toast } from "sonner";
import { authFetch, type Router } from "@/lib/api";
import { routerDetailsSchema } from "@/lib/validation/router";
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
import { Alert, AlertDescription } from "@/components/ui/alert";

export function RouterDetailsPanel({
  token,
  router,
  onSaved,
}: {
  token: string;
  router: Router;
  onSaved: () => void;
}) {
  const [name, setName] = useState(router.name);
  const [portalSlug, setPortalSlug] = useState(router.portal_slug);
  const [location, setLocation] = useState(router.location ?? "");
  const [description, setDescription] = useState(router.description ?? "");
  const [hotspotDns, setHotspotDns] = useState(router.hotspot_dns_name ?? "");
  const [wan, setWan] = useState(router.wan_interface || "ether1");
  const [mode, setMode] = useState<"radius" | "socket">(
    router.enforcement_mode === "socket" ? "socket" : "radius",
  );
  const [loginUrl, setLoginUrl] = useState(
    router.hotspot_login_base_url || "http://10.10.0.1/login",
  );
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function save() {
    const parsed = routerDetailsSchema.safeParse({
      name: name.trim(),
      portalSlug: portalSlug.trim().toLowerCase(),
      enforcementMode: mode,
      hotspotDns: hotspotDns.trim() || undefined,
      location: location.trim() || undefined,
      description: description.trim() || undefined,
      wanInterface: wan.trim(),
      hotspotLoginUrl: loginUrl.trim() || undefined,
    });
    if (!parsed.success) {
      toast.error(parsed.error.issues[0]?.message ?? "Invalid details");
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const res = await authFetch(`/v1/routers/${router.id}`, token, {
        method: "PATCH",
        body: JSON.stringify({
          name: parsed.data.name,
          portal_slug: parsed.data.portalSlug,
          enforcement_mode: parsed.data.enforcementMode,
          hotspot_dns_name: parsed.data.hotspotDns ?? "",
          location: parsed.data.location ?? "",
          description: parsed.data.description ?? "",
          wan_interface: parsed.data.wanInterface,
          hotspot_login_base_url: parsed.data.hotspotLoginUrl,
        }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setError(body.error?.message || "Could not save details");
        return;
      }
      toast.success("Router details saved");
      onSaved();
    } catch {
      setError("Network error");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="max-w-2xl space-y-4">
    <Card size="sm">
      <CardHeader>
        <CardTitle className="normal-case tracking-tight text-base">
          Router details
        </CardTitle>
        <CardDescription>
          Identity and portal hostname. NAS-Identifier does not change after
          create.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {error ? (
          <Alert variant="destructive">
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        ) : null}
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="space-y-2">
            <Label htmlFor="rt-name">Name</Label>
            <Input
              id="rt-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="rt-slug">Portal slug</Label>
            <Input
              id="rt-slug"
              value={portalSlug}
              onChange={(e) => setPortalSlug(e.target.value)}
              className="font-mono"
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="rt-dns">Hotspot DNS</Label>
            <Input
              id="rt-dns"
              value={hotspotDns}
              onChange={(e) => setHotspotDns(e.target.value)}
              placeholder="shop.wifi"
              className="font-mono"
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="rt-wan">WAN interface</Label>
            <Input
              id="rt-wan"
              value={wan}
              onChange={(e) => setWan(e.target.value)}
              className="font-mono"
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="rt-loc">Location</Label>
            <Input
              id="rt-loc"
              value={location}
              onChange={(e) => setLocation(e.target.value)}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="rt-mode">Enforcement</Label>
            <select
              id="rt-mode"
              className="flex h-10 w-full rounded-none border border-input bg-background px-3 text-sm"
              value={mode}
              onChange={(e) =>
                setMode(e.target.value === "socket" ? "socket" : "radius")
              }
            >
              <option value="radius">RADIUS</option>
              <option value="socket">Socket (RouterOS API)</option>
            </select>
          </div>
        </div>
        <div className="space-y-2">
          <Label htmlFor="rt-desc">Description</Label>
          <Input
            id="rt-desc"
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />
        </div>
        <div className="space-y-2">
          <Label htmlFor="rt-login">Hotspot login URL</Label>
          <Input
            id="rt-login"
            value={loginUrl}
            onChange={(e) => setLoginUrl(e.target.value)}
            className="font-mono"
          />
        </div>
        <p className="font-mono text-[11px] text-muted-foreground">
          NAS-ID {router.nas_identifier}
        </p>
        <Button type="button" onClick={() => void save()} disabled={saving}>
          {saving ? (
            <Loader2 className="size-4 animate-spin" />
          ) : (
            <Save className="size-4" />
          )}
          Save details
        </Button>
      </CardContent>
    </Card>
    <RouterAdminInstallCard token={token} routerId={router.id} />
    </div>
  );
}

function RouterAdminInstallCard({
  token,
  routerId,
}: {
  token: string;
  routerId: string;
}) {
  const username = `synops-${routerId.slice(0, 8)}`;
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function install() {
    setBusy(true);
    setError(null);
    setMessage(null);
    try {
      const res = await authFetch(
        `/v1/routers/${routerId}/admin-credentials/install`,
        token,
        { method: "POST" },
      );
      const body = (await res.json().catch(() => ({}))) as {
        error?: { message?: string };
        installed?: boolean;
        factory_admin_disabled?: boolean;
        reason?: string;
      };
      if (!res.ok) {
        const msg =
          res.status === 403
            ? "Only the organisation owner can install the router admin."
            : res.status === 409
              ? "No admin credential yet. Bootstrap the router first."
              : res.status === 429
                ? "Too many installs. Try again in a few minutes."
                : body.error?.message || "Could not install the router admin.";
        setError(msg);
        return;
      }
      if (body.installed && body.factory_admin_disabled) {
        setMessage(`${username} is on the router and the factory admin is disabled.`);
        toast.success("Router admin installed");
        return;
      }
      if (body.installed) {
        setMessage(
          body.reason ||
            `${username} is on the router. The factory admin is still enabled.`,
        );
        return;
      }
      setError(body.reason || "The router admin was not installed.");
    } catch {
      setError("Could not install the router admin.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card size="sm">
      <CardHeader>
        <CardTitle className="normal-case tracking-tight text-base">
          Router admin
        </CardTitle>
        <CardDescription>
          Installs {username} over the tunnel, then disables the factory admin
          once that login works.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        {error ? (
          <Alert variant="destructive">
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        ) : null}
        {message ? <p className="text-sm">{message}</p> : null}
        <Button type="button" variant="outline" onClick={() => void install()} disabled={busy}>
          {busy ? <Loader2 className="mr-2 size-4 animate-spin" /> : null}
          Install on router
        </Button>
      </CardContent>
    </Card>
  );
}
