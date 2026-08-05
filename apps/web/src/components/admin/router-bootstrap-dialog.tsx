"use client";

import { useState } from "react";
import { Check, Copy, Download, FileCode2, Loader2 } from "lucide-react";
import { authFetch, type RouterBootstrap } from "@/lib/api";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";

export function RouterBootstrapDialog({
  token,
  routerId,
  routerName,
}: {
  token: string;
  routerId: string;
  routerName: string;
}) {
  const [open, setOpen] = useState(false);
  const [data, setData] = useState<RouterBootstrap | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  const fetchBootstrap = async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await authFetch(`/v1/routers/${routerId}/bootstrap`, token, {
        method: "POST",
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setError(body.error?.message || `Failed to fetch bootstrap (${res.status})`);
        return;
      }
      const body: RouterBootstrap = await res.json();
      setData(body);
    } catch {
      setError("Network error fetching bootstrap script.");
    } finally {
      setLoading(false);
    }
  };

  const handleOpenChange = (nextOpen: boolean) => {
    setOpen(nextOpen);
    if (nextOpen && !data && !loading) {
      void fetchBootstrap();
    }
  };

  const copyScript = async () => {
    if (!data?.rsc) return;
    await navigator.clipboard.writeText(data.rsc);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  const downloadScript = () => {
    if (!data?.rsc) return;
    const blob = new Blob([data.rsc], { type: "text/plain" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `syntropy-${data.portal_slug}-bootstrap.rsc`;
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger>
        <Button variant="outline" size="xs" className="h-7 text-xs">
          <FileCode2 className="size-3.5" />
          Bootstrap .rsc
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <div className="flex items-center justify-between gap-2">
            <DialogTitle>MikroTik RouterOS Bootstrap Script</DialogTitle>
            <Badge variant="secondary" className="font-mono text-xs">
              {routerName}
            </Badge>
          </div>
          <DialogDescription>
            Paste this script into RouterOS terminal (`/terminal`) to connect WireGuard, configure RADIUS authentication, and setup the captive portal redirect rules.
          </DialogDescription>
        </DialogHeader>

        {loading && (
          <div className="flex items-center justify-center py-12">
            <Loader2 className="size-8 animate-spin text-primary" />
          </div>
        )}

        {error && (
          <Alert variant="destructive">
            <AlertTitle>Bootstrap Error</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        {data && (
          <div className="space-y-4">
            <div className="grid grid-cols-2 gap-3 text-xs">
              <div className="rounded-md border border-border p-2.5 bg-muted/30">
                <p className="font-semibold text-muted-foreground uppercase text-[10px]">NAS Identifier</p>
                <p className="font-mono text-sm font-medium">{data.nas_identifier}</p>
              </div>
              <div className="rounded-md border border-border p-2.5 bg-muted/30">
                <p className="font-semibold text-muted-foreground uppercase text-[10px]">Portal Slug</p>
                <p className="font-mono text-sm font-medium">{data.portal_slug}</p>
              </div>
            </div>

            {data.warnings && data.warnings.length > 0 && (
              <Alert variant="default" className="border-amber-500/50 bg-amber-500/10 text-amber-900 dark:text-amber-200">
                <AlertDescription className="text-xs">
                  {data.warnings.join(" ")}
                </AlertDescription>
              </Alert>
            )}

            <div className="relative">
              <div className="flex items-center justify-between rounded-t-md bg-muted px-4 py-2 border border-b-0 border-border">
                <span className="font-mono text-xs text-muted-foreground">
                  syntropy-{data.portal_slug}.rsc
                </span>
                <div className="flex items-center gap-2">
                  <Button variant="ghost" size="xs" onClick={copyScript}>
                    {copied ? <Check className="size-3.5 text-green-500" /> : <Copy className="size-3.5" />}
                    {copied ? "Copied!" : "Copy"}
                  </Button>
                  <Button variant="outline" size="xs" onClick={downloadScript}>
                    <Download className="size-3.5" />
                    Download
                  </Button>
                </div>
              </div>
              <pre className="max-h-80 overflow-auto rounded-b-md border border-border bg-black/90 p-4 font-mono text-xs text-green-400">
                <code>{data.rsc}</code>
              </pre>
            </div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
