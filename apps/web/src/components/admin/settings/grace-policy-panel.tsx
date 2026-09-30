"use client";

import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  AlertCircle,
  ArrowRight,
  CheckCircle2,
  Clock,
  HelpCircle,
  Info,
  Loader2,
  Save,
  ShieldCheck,
  Sparkles,
  Timer,
  Wifi,
  Zap,
} from "lucide-react";
import { toast } from "sonner";
import { authFetch, type GracePolicy, type OrgProfile } from "@/lib/api";
import {
  gracePolicySchema,
  type GracePolicyValues,
} from "@/lib/validation/settings";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { cn } from "@/lib/utils";

const CLOCK_1_PRESETS = [
  { label: "3 min", value: 180 },
  { label: "5 min (Recommended)", value: 300 },
  { label: "10 min", value: 600 },
  { label: "15 min", value: 900 },
];

const CLOCK_2_PRESETS = [
  { label: "30 min", value: 1800 },
  { label: "1 hr (Recommended)", value: 3600 },
  { label: "2 hrs", value: 7200 },
  { label: "24 hrs", value: 86400 },
];

const CLOCK_3_PRESETS = [
  { label: "3 days", value: 3 },
  { label: "7 days (Recommended)", value: 7 },
  { label: "14 days", value: 14 },
  { label: "30 days", value: 30 },
];

function formatDuration(sec: number): string {
  if (sec < 60) return `${sec}s`;
  if (sec < 3600) return `${Math.round(sec / 60)} minutes`;
  return `${(sec / 3600).toFixed(1).replace(".0", "")} hours`;
}

export function GracePolicyPanel({
  token,
  org,
  onSaved,
}: {
  token: string;
  org: OrgProfile | null;
  onSaved: (org: OrgProfile) => void;
}) {
  const form = useForm<GracePolicyValues>({
    resolver: zodResolver(gracePolicySchema),
    defaultValues: {
      enabled: true,
      max_duration_sec: 300,
      payment_intent_ttl_sec: 3600,
      late_fulfill_days: 7,
    },
  });

  const enabled = form.watch("enabled");
  const maxSec = form.watch("max_duration_sec") ?? 300;
  const intentTtl = form.watch("payment_intent_ttl_sec") ?? 3600;
  const lateDays = form.watch("late_fulfill_days") ?? 7;
  const saving = form.formState.isSubmitting;

  useEffect(() => {
    const gp = org?.grace_policy;
    if (!gp) return;
    const t = window.setTimeout(() => {
      form.reset({
        enabled: gp.enabled ?? true,
        max_duration_sec: gp.max_duration_sec ?? 300,
        payment_intent_ttl_sec: gp.payment_intent_ttl_sec ?? 3600,
        late_fulfill_days: gp.late_fulfill_days ?? 7,
      });
    }, 0);
    return () => window.clearTimeout(t);
  }, [org?.grace_policy, form]);

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    const ok = await form.trigger();
    if (!ok) return;
    const values = form.getValues();
    try {
      const grace_policy: GracePolicy = {
        enabled: values.enabled,
        max_duration_sec: values.max_duration_sec,
        payment_intent_ttl_sec: values.payment_intent_ttl_sec,
        late_fulfill_days: values.late_fulfill_days,
      };
      const res = await authFetch("/v1/orgs/me", token, {
        method: "PATCH",
        body: JSON.stringify({ grace_policy }),
      });
      if (!res.ok) {
        toast.error("Failed to update settlement grace policy");
        return;
      }
      const body = await res.json();
      onSaved(body);
      toast.success("Settlement grace policy saved and deployed to RADIUS");
    } catch {
      toast.error("Network error while updating grace policy");
    }
  };

  return (
    <div className="space-y-6 w-full max-w-5xl">
      {/* Header */}
      <div>
        <h3 className="text-lg font-bold tracking-tight flex items-center gap-2">
          <Timer className="size-5 text-primary" />
          Bank Transfer Grace Policy (3 Clocks)
        </h3>
        <p className="text-sm text-muted-foreground mt-1 max-w-2xl">
          Solves the "Catch-22" of network commerce: Customers with no internet data need temporary bandwidth to open
          their banking app and complete a transfer without dropping offline.
        </p>
      </div>

      {/* Visual 3-Clock Lifecycle Timeline */}
      <Card size="sm" className="overflow-hidden border-border/80 bg-card/60">
        <CardHeader className="pb-2">
          <div className="flex items-center justify-between">
            <span className="text-xs font-bold uppercase tracking-wider text-muted-foreground">
              Lifecycle Architecture
            </span>
            <Badge variant="outline" className="font-mono text-[10px] uppercase">
              RADIUS CoCoA Enforcement
            </Badge>
          </div>
          <CardTitle className="text-sm font-bold tracking-tight normal-case">
            How the 3-Clock Window Works
          </CardTitle>
        </CardHeader>
        <CardContent className="pt-2">
          <div className="grid gap-3 sm:grid-cols-3">
            {/* Clock 1 Step */}
            <div className="relative flex flex-col justify-between rounded-lg border border-primary/30 bg-primary/5 p-3.5 space-y-2">
              <div>
                <div className="flex items-center justify-between">
                  <span className="rounded bg-primary/20 px-1.5 py-0.5 font-mono text-[10px] font-bold text-primary uppercase">
                    Clock 1
                  </span>
                  <span className="font-mono text-xs font-bold text-foreground">
                    {formatDuration(maxSec)}
                  </span>
                </div>
                <h5 className="mt-2 text-xs font-bold text-foreground">
                  Instant Grace Access
                </h5>
                <p className="text-[11px] text-muted-foreground mt-0.5">
                  Temporary throttled connection given instantly when the customer clicks "Pay with Transfer".
                </p>
              </div>
              <div className="flex items-center gap-1.5 text-[10px] text-primary font-semibold">
                <Wifi className="size-3" />
                <span>Enables banking app load</span>
              </div>
            </div>

            {/* Clock 2 Step */}
            <div className="relative flex flex-col justify-between rounded-lg border border-border bg-muted/20 p-3.5 space-y-2">
              <div>
                <div className="flex items-center justify-between">
                  <span className="rounded bg-muted px-1.5 py-0.5 font-mono text-[10px] font-bold text-muted-foreground uppercase">
                    Clock 2
                  </span>
                  <span className="font-mono text-xs font-bold text-foreground">
                    {formatDuration(intentTtl)}
                  </span>
                </div>
                <h5 className="mt-2 text-xs font-bold text-foreground">
                  Payment Intent Expiry
                </h5>
                <p className="text-[11px] text-muted-foreground mt-0.5">
                  Virtual account / transfer reference remains valid for this duration waiting for NIBSS webhook.
                </p>
              </div>
              <div className="flex items-center gap-1.5 text-[10px] text-muted-foreground font-semibold">
                <Clock className="size-3" />
                <span>Webhooks match automatically</span>
              </div>
            </div>

            {/* Clock 3 Step */}
            <div className="relative flex flex-col justify-between rounded-lg border border-border bg-muted/20 p-3.5 space-y-2">
              <div>
                <div className="flex items-center justify-between">
                  <span className="rounded bg-muted px-1.5 py-0.5 font-mono text-[10px] font-bold text-muted-foreground uppercase">
                    Clock 3
                  </span>
                  <span className="font-mono text-xs font-bold text-foreground">
                    {lateDays} Day{lateDays === 1 ? "" : "s"}
                  </span>
                </div>
                <h5 className="mt-2 text-xs font-bold text-foreground">
                  Late Fulfillment Safety
                </h5>
                <p className="text-[11px] text-muted-foreground mt-0.5">
                  If the customer&apos;s bank delays confirmation overnight, ledger still fulfills their voucher without dispute.
                </p>
              </div>
              <div className="flex items-center gap-1.5 text-[10px] text-emerald-500 font-semibold">
                <ShieldCheck className="size-3" />
                <span>Zero lost customer payments</span>
              </div>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Main Configuration Form */}
      <form onSubmit={save} className="space-y-6">
        {/* Master Switch */}
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 rounded-lg border border-border bg-card p-4">
          <div className="space-y-0.5">
            <div className="flex items-center gap-2">
              <Label htmlFor="grace-toggle" className="text-sm font-bold text-foreground cursor-pointer">
                Enable Bank Transfer Grace Access
              </Label>
              <Badge
                variant="outline"
                className={cn(
                  "font-mono text-[9px] font-bold uppercase",
                  enabled
                    ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-500"
                    : "border-muted text-muted-foreground",
                )}
              >
                {enabled ? "Active" : "Disabled"}
              </Badge>
            </div>
            <p className="text-xs text-muted-foreground">
              {enabled
                ? "Customers receive instantaneous throttled internet to complete transfers via USSD or banking apps."
                : "Strict mode: Customers receive 0 bytes until payment webhook is confirmed by the bank."}
            </p>
          </div>

          <label className="relative inline-flex items-center cursor-pointer">
            <input
              id="grace-toggle"
              type="checkbox"
              className="sr-only peer"
              checked={enabled}
              onChange={(e) => form.setValue("enabled", e.target.checked)}
            />
            <div className="w-11 h-6 bg-muted peer-focus:outline-hidden rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-[2px] after:left-[2px] after:bg-white after:border-gray-300 after:border after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-primary"></div>
          </label>
        </div>

        {/* 3 Clock Configuration Cards */}
        <div className="grid gap-4 sm:grid-cols-3">
          {/* Clock 1: Grace Window */}
          <Card size="sm" className="flex flex-col justify-between">
            <CardHeader className="pb-2">
              <div className="flex items-center justify-between">
                <span className="font-mono text-[10px] font-bold text-primary uppercase tracking-wider">
                  Clock 1
                </span>
                <span className="text-xs font-mono text-muted-foreground">
                  {maxSec}s
                </span>
              </div>
              <CardTitle className="text-sm font-bold tracking-tight normal-case flex items-center gap-1.5">
                <Clock className="size-4 text-primary" />
                Grace Window
              </CardTitle>
              <CardDescription className="text-xs">
                Temporary access window after checkout intent creation.
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-3 pt-2">
              <div className="space-y-1">
                <Label htmlFor="c1-input" className="text-xs">
                  Duration (seconds)
                </Label>
                <Input
                  id="c1-input"
                  type="number"
                  min={60}
                  max={900}
                  step={30}
                  value={maxSec}
                  onChange={(e) =>
                    form.setValue("max_duration_sec", Number(e.target.value) || 0, {
                      shouldValidate: true,
                    })
                  }
                  className="font-mono text-sm"
                />
              </div>

              {/* Quick Presets */}
              <div className="space-y-1.5">
                <span className="text-[10px] font-semibold text-muted-foreground uppercase tracking-wider">
                  Presets
                </span>
                <div className="flex flex-wrap gap-1">
                  {CLOCK_1_PRESETS.map((p) => (
                    <button
                      key={p.value}
                      type="button"
                      onClick={() =>
                        form.setValue("max_duration_sec", p.value, {
                          shouldValidate: true,
                        })
                      }
                      className={cn(
                        "rounded px-2 py-1 text-[11px] font-medium transition-colors border",
                        maxSec === p.value
                          ? "border-primary bg-primary/15 text-primary font-bold"
                          : "border-border bg-muted/30 text-muted-foreground hover:bg-muted",
                      )}
                    >
                      {p.label}
                    </button>
                  ))}
                </div>
              </div>
            </CardContent>
          </Card>

          {/* Clock 2: Payment Intent TTL */}
          <Card size="sm" className="flex flex-col justify-between">
            <CardHeader className="pb-2">
              <div className="flex items-center justify-between">
                <span className="font-mono text-[10px] font-bold text-primary uppercase tracking-wider">
                  Clock 2
                </span>
                <span className="text-xs font-mono text-muted-foreground">
                  {intentTtl}s
                </span>
              </div>
              <CardTitle className="text-sm font-bold tracking-tight normal-case flex items-center gap-1.5">
                <Timer className="size-4 text-primary" />
                Intent Expiry
              </CardTitle>
              <CardDescription className="text-xs">
                How long the virtual account accepts transfer funds.
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-3 pt-2">
              <div className="space-y-1">
                <Label htmlFor="c2-input" className="text-xs">
                  TTL (seconds)
                </Label>
                <Input
                  id="c2-input"
                  type="number"
                  min={300}
                  max={86400}
                  step={300}
                  value={intentTtl}
                  onChange={(e) =>
                    form.setValue("payment_intent_ttl_sec", Number(e.target.value) || 0, {
                      shouldValidate: true,
                    })
                  }
                  className="font-mono text-sm"
                />
              </div>

              {/* Quick Presets */}
              <div className="space-y-1.5">
                <span className="text-[10px] font-semibold text-muted-foreground uppercase tracking-wider">
                  Presets
                </span>
                <div className="flex flex-wrap gap-1">
                  {CLOCK_2_PRESETS.map((p) => (
                    <button
                      key={p.value}
                      type="button"
                      onClick={() =>
                        form.setValue("payment_intent_ttl_sec", p.value, {
                          shouldValidate: true,
                        })
                      }
                      className={cn(
                        "rounded px-2 py-1 text-[11px] font-medium transition-colors border",
                        intentTtl === p.value
                          ? "border-primary bg-primary/15 text-primary font-bold"
                          : "border-border bg-muted/30 text-muted-foreground hover:bg-muted",
                      )}
                    >
                      {p.label}
                    </button>
                  ))}
                </div>
              </div>
            </CardContent>
          </Card>

          {/* Clock 3: Late Fulfillment */}
          <Card size="sm" className="flex flex-col justify-between">
            <CardHeader className="pb-2">
              <div className="flex items-center justify-between">
                <span className="font-mono text-[10px] font-bold text-primary uppercase tracking-wider">
                  Clock 3
                </span>
                <span className="text-xs font-mono text-muted-foreground">
                  {lateDays} days
                </span>
              </div>
              <CardTitle className="text-sm font-bold tracking-tight normal-case flex items-center gap-1.5">
                <ShieldCheck className="size-4 text-primary" />
                Late Fulfill
              </CardTitle>
              <CardDescription className="text-xs">
                Days to accept and honor delayed bank confirmations.
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-3 pt-2">
              <div className="space-y-1">
                <Label htmlFor="c3-input" className="text-xs">
                  Window (days)
                </Label>
                <Input
                  id="c3-input"
                  type="number"
                  min={1}
                  max={30}
                  step={1}
                  value={lateDays}
                  onChange={(e) =>
                    form.setValue("late_fulfill_days", Number(e.target.value) || 0, {
                      shouldValidate: true,
                    })
                  }
                  className="font-mono text-sm"
                />
              </div>

              {/* Quick Presets */}
              <div className="space-y-1.5">
                <span className="text-[10px] font-semibold text-muted-foreground uppercase tracking-wider">
                  Presets
                </span>
                <div className="flex flex-wrap gap-1">
                  {CLOCK_3_PRESETS.map((p) => (
                    <button
                      key={p.value}
                      type="button"
                      onClick={() =>
                        form.setValue("late_fulfill_days", p.value, {
                          shouldValidate: true,
                        })
                      }
                      className={cn(
                        "rounded px-2 py-1 text-[11px] font-medium transition-colors border",
                        lateDays === p.value
                          ? "border-primary bg-primary/15 text-primary font-bold"
                          : "border-border bg-muted/30 text-muted-foreground hover:bg-muted",
                      )}
                    >
                      {p.label}
                    </button>
                  ))}
                </div>
              </div>
            </CardContent>
          </Card>
        </div>

        {/* Submit Button */}
        <div className="flex items-center justify-between border-t border-border pt-4">
          <p className="text-xs text-muted-foreground">
            Changes take effect on all routers in real time via RADIUS accounting daemon.
          </p>
          <Button type="submit" disabled={saving}>
            {saving ? (
              <Loader2 className="size-4 animate-spin mr-1" />
            ) : (
              <Save className="size-4 mr-1" />
            )}
            Save Grace Policy
          </Button>
        </div>
      </form>
    </div>
  );
}
