"use client";

import { Building2, Copy, Check } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import type { OrgProfile } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import type { SettingsTabId } from "@/components/admin/settings/settings-tabs";

export function OrgGeneralPanel({
  org,
  paystackConfigured,
  commsConfigured,
  siteCount,
  onGoTab,
}: {
  org: OrgProfile | null;
  paystackConfigured: boolean;
  commsConfigured: boolean;
  siteCount: number;
  onGoTab: (tab: SettingsTabId) => void;
}) {
  const [copied, setCopied] = useState(false);

  const copyId = async () => {
    if (!org?.id) return;
    await navigator.clipboard.writeText(org.id);
    setCopied(true);
    toast.success("Org ID copied");
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div className="space-y-6 w-full max-w-5xl">
      <div>
        <h3 className="text-lg font-semibold tracking-tight flex items-center gap-2">
          <Building2 className="size-5 text-primary" />
          Organization
        </h3>
        <p className="text-sm text-muted-foreground mt-1">
          Workspace identity and setup health for this tenant.
        </p>
      </div>

      <Card size="sm">
        <CardHeader>
          <CardTitle className="normal-case text-base tracking-tight">
            {org?.name || "—"}
          </CardTitle>
          <CardDescription>Syntropy multi-tenant workspace</CardDescription>
        </CardHeader>
        <CardContent className="space-y-0 text-sm divide-y divide-border">
          <div className="flex flex-wrap items-center justify-between gap-2 py-3 first:pt-0">
            <span className="text-muted-foreground">Status</span>
            <Badge variant="outline" className="uppercase text-[10px]">
              {org?.status || "active"}
            </Badge>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-2 py-3 last:pb-0">
            <span className="text-muted-foreground">Organization ID</span>
            <div className="flex items-center gap-2">
              <code className="font-mono text-[10px]">
                {org?.id ? `${org.id.slice(0, 8)}…` : "—"}
              </code>
              <Button
                type="button"
                variant="ghost"
                size="xs"
                onClick={copyId}
                disabled={!org?.id}
              >
                {copied ? (
                  <Check className="size-3.5 text-emerald-500" />
                ) : (
                  <Copy className="size-3.5" />
                )}
              </Button>
            </div>
          </div>
        </CardContent>
      </Card>

      <Card size="sm">
        <CardHeader>
          <CardTitle className="normal-case text-base tracking-tight">
            Setup health
          </CardTitle>
          <CardDescription>
            Jump to the section that still needs configuration.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-0 divide-y divide-border p-0">
          <div className="px-4">
            <HealthRow
              ok={paystackConfigured}
              label="Payment gateways"
              actionLabel="Configure payments"
              onAction={() => onGoTab("payments")}
            />
          </div>
          <div className="px-4">
            <HealthRow
              ok={siteCount > 0}
              label="Sites registered"
              actionLabel="Open sites"
              href="/admin/sites"
            />
          </div>
          <div className="px-4">
            <HealthRow
              ok={commsConfigured}
              label="Notification channel"
              actionLabel="Configure alerts"
              onAction={() => onGoTab("notifications")}
            />
          </div>
        </CardContent>
      </Card>
    </div>
  );
}

function HealthRow({
  ok,
  label,
  actionLabel,
  onAction,
  href,
}: {
  ok: boolean;
  label: string;
  actionLabel: string;
  onAction?: () => void;
  href?: string;
}) {
  return (
    <div className="flex items-center justify-between py-3 text-sm">
      <span className="flex items-center gap-2">
        <span
          className={
            ok ? "text-emerald-500 text-xs" : "text-muted-foreground text-xs"
          }
        >
          {ok ? "✓" : "○"}
        </span>
        {label}
      </span>
      {!ok &&
        (href ? (
          <a href={href} className="text-xs text-primary hover:underline">
            {actionLabel}
          </a>
        ) : (
          <button
            type="button"
            className="text-xs text-primary hover:underline"
            onClick={onAction}
          >
            {actionLabel}
          </button>
        ))}
      {ok && (
        <Badge variant="outline" className="text-[10px]">
          Ready
        </Badge>
      )}
    </div>
  );
}
